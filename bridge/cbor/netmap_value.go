// Generic pinned netmap value adapter. No magicsock/netstack calls and no sockets.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"errors"
	"net/netip"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tailscale.com/types/netmap"
	"unsafe"
)

type mapPrefix struct {
	Address []int `json:"address"`
	Bits    int   `json:"bits"`
}
type mapNode struct {
	ID        uint64      `json:"id"`
	Stable    string      `json:"stable"`
	Name      string      `json:"name"`
	User      int64       `json:"user"`
	Key       string      `json:"key"`
	Disco     string      `json:"disco"`
	Addresses []mapPrefix `json:"addresses"`
	Allowed   []mapPrefix `json:"allowed"`
	Region    int64       `json:"region"`
}
type mapDescriptor struct {
	NodeKey  string    `json:"node_key"`
	SelfNode mapNode   `json:"self_node"`
	Peers    []mapNode `json:"peers"`
}

func decodeMapPrefixes(v []mapPrefix) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, p := range v {
		if len(p.Address) != 16 || p.Bits < 0 || p.Bits > 128 {
			return nil, errors.New("invalid IPv6 prefix")
		}
		var a [16]byte
		for i, b := range p.Address {
			if b < 0 || b > 255 {
				return nil, errors.New("invalid address byte")
			}
			a[i] = byte(b)
		}
		out = append(out, netip.PrefixFrom(netip.AddrFrom16(a), p.Bits))
	}
	return out, nil
}
func decodeMapNode(v mapNode) (tailcfg.NodeView, error) {
	var k key.NodePublic
	var d key.DiscoPublic
	if err := k.UnmarshalText([]byte(v.Key)); err != nil {
		return tailcfg.NodeView{}, err
	}
	if err := d.UnmarshalText([]byte(v.Disco)); err != nil {
		return tailcfg.NodeView{}, err
	}
	a, err := decodeMapPrefixes(v.Addresses)
	if err != nil {
		return tailcfg.NodeView{}, err
	}
	p, err := decodeMapPrefixes(v.Allowed)
	if err != nil {
		return tailcfg.NodeView{}, err
	}
	if v.ID == 0 || v.ID > uint64(^uint64(0)>>1) {
		return tailcfg.NodeView{}, errors.New("invalid node ID")
	}
	n := &tailcfg.Node{ID: tailcfg.NodeID(v.ID), StableID: tailcfg.StableNodeID(v.Stable), Name: v.Name, User: tailcfg.UserID(v.User), Key: k, DiscoKey: d, Addresses: a, AllowedIPs: p, HomeDERP: tailcfg.DERPRegionID(v.Region)}
	return n.View(), nil
}
func decodeNetworkMap(raw []byte) (*netmap.NetworkMap, error) {
	var q mapDescriptor
	if err := json.Unmarshal(raw, &q); err != nil {
		return nil, err
	}
	var k key.NodePublic
	if err := k.UnmarshalText([]byte(q.NodeKey)); err != nil {
		return nil, err
	}
	self, err := decodeMapNode(q.SelfNode)
	if err != nil {
		return nil, err
	}
	if k != self.Key() {
		return nil, errors.New("self key mismatch")
	}
	m := &netmap.NetworkMap{NodeKey: k, SelfNode: self}
	ids := map[tailcfg.NodeID]bool{self.ID(): true}
	for _, p := range q.Peers {
		n, err := decodeMapNode(p)
		if err != nil {
			return nil, err
		}
		if ids[n.ID()] {
			return nil, errors.New("duplicate node ID")
		}
		ids[n.ID()] = true
		m.Peers = append(m.Peers, n)
	}
	return m, nil
}
func mapPrefixValue(p netip.Prefix) mapPrefix {
	a := p.Addr().As16()
	v := make([]int, 16)
	for i, b := range a {
		v[i] = int(b)
	}
	return mapPrefix{v, p.Bits()}
}
func mapNodeValue(n tailcfg.NodeView) mapNode {
	a, p := []mapPrefix{}, []mapPrefix{}
	for _, x := range n.Addresses().All() {
		a = append(a, mapPrefixValue(x))
	}
	for _, x := range n.AllowedIPs().All() {
		p = append(p, mapPrefixValue(x))
	}
	return mapNode{uint64(n.ID()), string(n.StableID()), n.Name(), int64(n.User()), n.Key().String(), n.DiscoKey().String(), a, p, int64(n.HomeDERP())}
}
func mapDescriptorValue(m *netmap.NetworkMap) mapDescriptor {
	v := mapDescriptor{m.NodeKey.String(), mapNodeValue(m.SelfNode), []mapNode{}}
	for _, p := range m.Peers {
		v.Peers = append(v.Peers, mapNodeValue(p))
	}
	return v
}

//export bc_netmap_set
func bc_netmap_set(id C.uint64_t, in *C.uint8_t, n C.uint64_t) C.int32_t {
	if in == nil || n == 0 || n > 8<<20 {
		return -1
	}
	m, err := decodeNetworkMap(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	if err != nil {
		return -2
	}
	systemHandles.Lock()
	defer systemHandles.Unlock()
	s := systemHandles.entries[uint64(id)]
	if s == nil || s.present != 31 || s.closed != 0 {
		return -1
	}
	s.networkMap = m
	return 0
}

//export bc_netmap_get
func bc_netmap_get(id C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	systemHandles.Lock()
	s := systemHandles.entries[uint64(id)]
	if s == nil || s.closed != 0 || s.networkMap == nil {
		systemHandles.Unlock()
		return -1
	}
	m := s.networkMap
	systemHandles.Unlock()
	raw, err := json.Marshal(mapDescriptorValue(m))
	if err != nil {
		return -1
	}
	if cap == 0 {
		return C.int64_t(len(raw))
	}
	if out == nil || uint64(cap) < uint64(len(raw)) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(raw)), raw)
	return C.int64_t(len(raw))
}
