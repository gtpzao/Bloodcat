// Generic actual transport setup for the isolated fixture. Caller supplies
// exact Blood-owned filter, private key, DERP map and address config.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"go4.org/mem"
	"net/netip"
	"tailscale.com/net/dns"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tailscale.com/wgengine/router"
	"tailscale.com/wgengine/wgcfg"
	"unsafe"
)

// Addr encoding omits STUNTestIP. Empty is safe here only because HostName
// and IPv4 must both be literal loopback, IPv6 disabled, and the engine
// separately requires a loopback-only isolated namespace.
func loopbackDERP(m *tailcfg.DERPMap) bool {
	if m == nil || len(m.Regions) == 0 {
		return false
	}
	for id, r := range m.Regions {
		if r == nil || id == 0 || r.RegionID != id || len(r.Nodes) == 0 {
			return false
		}
		for _, n := range r.Nodes {
			if n == nil || n.HostName != "127.0.0.1" || n.IPv4 != "127.0.0.1" || n.IPv6 != "none" || (n.STUNTestIP != "" && n.STUNTestIP != "127.0.0.1") || n.STUNPort <= 0 || n.DERPPort <= 0 {
				return false
			}
		}
	}
	return true
}

//export bc_engine_filter_set
func bc_engine_filter_set(id C.uint64_t, in *C.uint8_t, n C.uint64_t) C.int32_t {
	if !runtimeEngineContext() {
		return -5
	}
	if in == nil || n == 0 || n > 1<<20 {
		return -1
	}
	var q filterRequest
	if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &q) != nil {
		return -2
	}
	f, e := makeFilter(q)
	if e != nil {
		return -2
	}
	systemHandles.Lock()
	defer systemHandles.Unlock()
	s := systemHandles.entries[uint64(id)]
	if s == nil || s.engineProgress < 3 || s.engineProgress >= 100 {
		return -1
	}
	s.sys.Engine.Get().SetFilter(f)
	s.filterInstalled = true
	return 0
}

//export bc_engine_transport
func bc_engine_transport(id C.uint64_t, raw *C.uint8_t, n C.uint64_t, mapraw *C.uint8_t, m C.uint64_t) C.int32_t {
	if !runtimeEngineContext() {
		return -5
	}
	if raw == nil || n != 32 || mapraw == nil || m == 0 || m > 8<<20 {
		return -1
	}
	var dm tailcfg.DERPMap
	if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(mapraw)), int(m)), &dm) != nil || (!releaseRuntimeEnabled() && !loopbackDERP(&dm)) || (releaseRuntimeEnabled() && len(dm.Regions) == 0) {
		return -2
	}
	priv := key.NodePrivateFromRaw32(mem.B(unsafe.Slice((*byte)(unsafe.Pointer(raw)), 32)))
	if priv.IsZero() {
		return -2
	}
	systemHandles.Lock()
	defer systemHandles.Unlock()
	s := systemHandles.entries[uint64(id)]
	if s == nil || s.engineProgress != 5 || !s.filterInstalled || s.transportSet {
		return -1
	}
	mc := s.sys.MagicSock.Get()
	mc.SetNetworkUp(true)
	mc.SetPrivateKey(priv)
	mc.SetDERPMap(&dm)
	s.enginePrivate = priv
	s.transportSet = true
	return 0
}

//export bc_engine_reconfig
func bc_engine_reconfig(id C.uint64_t, raw *C.uint8_t, n C.uint64_t) C.int32_t {
	if !runtimeEngineContext() {
		return -5
	}
	if raw == nil || n == 0 || n > 1<<20 {
		return -1
	}
	var q struct{ WG, Router []mapPrefix }
	if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(raw)), int(n)), &q) != nil {
		return -2
	}
	wg, e := decodeMapPrefixes(q.WG)
	if e != nil {
		return -2
	}
	rt, e := decodeMapPrefixes(q.Router)
	if e != nil {
		return -2
	}
	if len(wg) == 0 || len(rt) == 0 {
		return -2
	}
	for _, p := range q.WG {
		if !safePrefix(p) {
			return -2
		}
	}
	for _, p := range q.Router {
		if !safePrefix(p) {
			return -2
		}
	}
	systemHandles.Lock()
	defer systemHandles.Unlock()
	s := systemHandles.entries[uint64(id)]
	if s == nil || s.engineProgress != 5 || !s.transportSet || s.networkMap == nil || !s.mapApplied {
		return -1
	}
	if err := s.sys.Engine.Get().Reconfig(&wgcfg.Config{PrivateKey: s.enginePrivate, Addresses: wg}, &router.Config{LocalAddrs: rt}, &dns.Config{}); err != nil {
		return -3
	}
	s.sys.NetMon.Get().Start()
	return 0
}
func safePrefix(p mapPrefix) bool {
	var a [16]byte
	for i, b := range p.Address {
		a[i] = byte(b)
	}
	v := netip.AddrFrom16(a)
	return p.Bits == 0 && v.IsUnspecified() || p.Bits == 128 && netip.MustParsePrefix("fd7a:115c:a1e0::/48").Contains(v)
}
