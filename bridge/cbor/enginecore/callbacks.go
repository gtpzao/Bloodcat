// SPDX-License-Identifier: BSD-3-Clause
// Generic immutable lookup snapshot for the pinned engine callbacks. Blood
// supplies the authenticated node map and the explicit route/config data.
package enginecore

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"tailscale.com/tsd"
	"tailscale.com/types/key"
	"tailscale.com/types/netmap"
	"tailscale.com/wgengine"
	"tailscale.com/wgengine/netstack"
	"tailscale.com/wgengine/wgcfg"
)

type PeerSnapshot struct {
	Map           *netmap.NetworkMap
	Configs       map[key.NodePublic]wgcfg.PeerConfig
	PacketTargets map[netip.Addr]key.NodePublic
	DefaultPeer   key.NodePublic
	Nodes         map[netip.Addr]wgengine.PeerForIP
}
type PeerCallbacks struct {
	mu   sync.RWMutex
	data *PeerSnapshot
}

func (c *PeerCallbacks) Config(k key.NodePublic) (wgcfg.PeerConfig, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.data == nil {
		return wgcfg.PeerConfig{}, false
	}
	v, ok := c.data.Configs[k]
	return v, ok
}
func (c *PeerCallbacks) ByIP(ip netip.Addr) (key.NodePublic, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.data == nil {
		return key.NodePublic{}, false
	}
	if !c.data.DefaultPeer.IsZero() {
		return c.data.DefaultPeer, true
	}
	v, ok := c.data.PacketTargets[ip]
	return v, ok
}
func (c *PeerCallbacks) ForIP(ip netip.Addr) (wgengine.PeerForIP, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.data == nil {
		return wgengine.PeerForIP{}, false
	}
	v, ok := c.data.Nodes[ip]
	return v, ok
}
func (c *PeerCallbacks) Install(sys *tsd.System) {
	e := sys.Engine.Get()
	e.SetPeerConfigFunc(c.Config)
	e.SetPeerByIPPacketFunc(c.ByIP)
	e.SetPeerForIPFunc(c.ForIP)
	// The pinned UserDial path must use the same authenticated routing snapshot
	// as the engine, rather than the host OS dialer.
	dialer := sys.Dialer.Get()
	ns, ok := sys.Netstack.Get().(*netstack.Impl)
	if !ok {
		return
	}
	dialer.UseNetstackForIP = func(ip netip.Addr) bool { _, ok := c.ByIP(ip); return ok }
	dialer.NetstackDialTCP = func(ctx context.Context, dst netip.AddrPort) (net.Conn, error) { return ns.DialContextTCP(ctx, dst) }
	dialer.NetstackDialUDP = func(ctx context.Context, dst netip.AddrPort) (net.Conn, error) {
		c.mu.RLock()
		data := c.data
		if data == nil || data.DefaultPeer.IsZero() || data.Map.SelfNode.Addresses().Len() != 1 {
			c.mu.RUnlock()
			return nil, errors.New("client UDP dial not configured")
		}
		own := data.Map.SelfNode.Addresses().At(0).Addr()
		c.mu.RUnlock()
		return ns.DialContextUDPWithBind(ctx, own, dst)
	}
}

// The dependency map installation has no error return. Hold the same lock as
// lookups, matching the original locoBackend's map/peer mutex.
func (c *PeerCallbacks) Publish(sys *tsd.System, snapshot *PeerSnapshot, initial bool) {
	c.mu.Lock()
	var removed []key.NodePublic
	if c.data != nil {
		for k := range c.data.Configs {
			if _, present := snapshot.Configs[k]; !present {
				removed = append(removed, k)
			}
		}
	}
	ApplyMap(sys, snapshot.Map, initial)
	c.data = snapshot
	c.mu.Unlock()
	// A removed, already active peer may still have an installed device
	// session. Sync after publishing the new snapshot; the dependency's
	// callback sees the peer absent and removes its active WireGuard state.
	// Never hold the callback lock during SyncDevicePeer, which re-enters Config.
	for _, k := range removed {
		sys.Engine.Get().SyncDevicePeer(k)
	}
}

// Offline snapshot fixture uses the same lookup callbacks but no engine.
func (c *PeerCallbacks) SetFixture(snapshot *PeerSnapshot) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data = snapshot
}
