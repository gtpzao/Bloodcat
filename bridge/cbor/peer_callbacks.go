// Generic callback bindings. No peer becomes known unless Blood supplies a
// published authenticated snapshot; no network access outside isolated tests.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"bloodcat.local/cborbridge/enginecore"
	"encoding/json"
	"github.com/tailscale/wireguard-go/device"
	"net/netip"
	"tailscale.com/types/key"
	"tailscale.com/wgengine"
	"tailscale.com/wgengine/wgcfg"
	"unsafe"
)

type peerCallbackRequest struct {
	Map     mapDescriptor `json:"map"`
	Configs []struct {
		Key     string      `json:"key"`
		Allowed []mapPrefix `json:"allowed"`
		Hybrid  bool        `json:"hybrid"`
	} `json:"configs"`
	DefaultPeer string `json:"default_peer"`
}

func decodeCallbacks(q peerCallbackRequest, psk [32]byte) (*enginecore.PeerSnapshot, error) {
	raw, _ := json.Marshal(q.Map)
	m, e := decodeNetworkMap(raw)
	if e != nil {
		return nil, e
	}
	v := &enginecore.PeerSnapshot{Map: m, Configs: map[key.NodePublic]wgcfg.PeerConfig{}, PacketTargets: map[netip.Addr]key.NodePublic{}, Nodes: map[netip.Addr]wgengine.PeerForIP{}}
	peerNodes := map[key.NodePublic]bool{}
	for _, p := range m.Peers {
		peerNodes[p.Key()] = true
	}
	for _, x := range q.Configs {
		var k key.NodePublic
		if e := k.UnmarshalText([]byte(x.Key)); e != nil {
			return nil, e
		}
		if !peerNodes[k] {
			return nil, errUnknownConfig
		}
		allowed, e := decodeMapPrefixes(x.Allowed)
		if e != nil {
			return nil, e
		}
		v.Configs[k] = wgcfg.PeerConfig{AllowedIPs: allowed, PresharedKey: device.NoisePresharedKey(psk), Hybrid: x.Hybrid}
	}
	if q.DefaultPeer != "" {
		if e := v.DefaultPeer.UnmarshalText([]byte(q.DefaultPeer)); e != nil {
			return nil, e
		}
		if _, ok := v.Configs[v.DefaultPeer]; !ok {
			return nil, errUnknownConfig
		}
	}
	for _, p := range m.Peers {
		if _, ok := v.Configs[p.Key()]; !ok {
			return nil, errUnknownConfig
		}
		for _, a := range p.Addresses().All() {
			if _, ok := v.PacketTargets[a.Addr()]; !ok {
				v.PacketTargets[a.Addr()] = p.Key()
			}
			if _, ok := v.Nodes[a.Addr()]; !ok {
				v.Nodes[a.Addr()] = wgengine.PeerForIP{Node: p}
			}
		}
	}
	for _, a := range m.SelfNode.Addresses().All() {
		v.Nodes[a.Addr()] = wgengine.PeerForIP{Node: m.SelfNode, IsSelf: true}
	}
	return v, nil
}

var errUnknownConfig = callbackError("peer/config mismatch")

type callbackError string

func (e callbackError) Error() string { return string(e) }

//export bc_peer_callbacks_set
func bc_peer_callbacks_set(id C.uint64_t, in *C.uint8_t, n C.uint64_t, secret *C.uint8_t, secretN C.uint64_t, live C.int32_t) C.int32_t {
	if live != 0 && !runtimeEngineContext() {
		return -5
	}
	if in == nil || n == 0 || n > 8<<20 || secret == nil || secretN != 32 {
		return -1
	}
	var q peerCallbackRequest
	if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &q) != nil {
		return -2
	}
	var psk [32]byte
	copy(psk[:], unsafe.Slice((*byte)(unsafe.Pointer(secret)), 32))
	snap, e := decodeCallbacks(q, psk)
	if e != nil {
		return -2
	}
	systemHandles.Lock()
	defer systemHandles.Unlock()
	s := systemHandles.entries[uint64(id)]
	if s == nil || s.present != 31 || s.closed != 0 {
		return -1
	}
	if live != 0 {
		if s.engineProgress != 5 || !s.transportSet {
			return -1
		}
		if s.peerCallbacks == nil {
			s.peerCallbacks = new(enginecore.PeerCallbacks)
			s.peerCallbacks.Install(&s.sys)
		}
		s.peerCallbacks.Publish(&s.sys, snap, !s.mapApplied)
		s.mapApplied = true
		s.networkMap = snap.Map
	} else {
		if s.engineProgress != 0 {
			return -1
		}
		if s.peerCallbacks == nil {
			s.peerCallbacks = new(enginecore.PeerCallbacks)
		}
		s.peerCallbacks.SetFixture(snap)
	}
	return 0
}

//export bc_peer_callbacks_query
func bc_peer_callbacks_query(id C.uint64_t, in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if in == nil || n == 0 || n > 1<<20 {
		return -1
	}
	var q struct {
		Key, IP string
		PSK     [32]byte
	}
	if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &q) != nil {
		return -2
	}
	var k key.NodePublic
	if k.UnmarshalText([]byte(q.Key)) != nil {
		return -2
	}
	ip, e := netip.ParseAddr(q.IP)
	if e != nil {
		return -2
	}
	systemHandles.Lock()
	s := systemHandles.entries[uint64(id)]
	if s == nil || s.peerCallbacks == nil || s.closed != 0 {
		systemHandles.Unlock()
		return -1
	}
	callbacks := s.peerCallbacks
	systemHandles.Unlock()
	r := map[string]any{"config": nil, "hybrid": false, "psk_equal": false, "packet_peer": "", "peer_for_ip": "", "is_self": false}
	if c, ok := callbacks.Config(k); ok {
		a := []mapPrefix{}
		for _, p := range c.AllowedIPs {
			a = append(a, mapPrefixValue(p))
		}
		r["config"] = a
		r["hybrid"] = c.Hybrid
		r["psk_equal"] = [32]byte(c.PresharedKey) == q.PSK
	}
	if p, ok := callbacks.ByIP(ip); ok {
		r["packet_peer"] = p.String()
	}
	if p, ok := callbacks.ForIP(ip); ok {
		r["peer_for_ip"] = p.Node.Key().String()
		r["is_self"] = p.IsSelf
	}
	raw, e := json.Marshal(r)
	if e != nil {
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
