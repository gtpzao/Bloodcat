//go:build js && wasm

// Generic callback bindings. No peer becomes known unless Blood supplies a
// published authenticated snapshot; no network access outside isolated tests.
package main

import (
	"bloodcat.local/cborbridge/enginecore"
	"encoding/json"
	"github.com/tailscale/wireguard-go/device"
	"net/netip"
	"tailscale.com/types/key"
	"tailscale.com/wgengine"
	"tailscale.com/wgengine/wgcfg"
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
