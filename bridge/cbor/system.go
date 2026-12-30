// SPDX-License-Identifier: BSD-3-Clause
// Pinned Tailscale subsystem primitives. No engine, sockets or live monitor.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"bloodcat.local/cborbridge/enginecore"
	"bytes"
	"math"
	"sync"
	"tailscale.com/health"
	"tailscale.com/ipn"
	"tailscale.com/ipn/store/mem"
	"tailscale.com/net/netmon"
	"tailscale.com/net/tsdial"
	"tailscale.com/tsd"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
	"tailscale.com/types/netmap"
	"tailscale.com/util/eventbus"
	"tailscale.com/wgengine"
	"tailscale.com/wgengine/netstack"
)

type subsystemHandle struct {
	peerCallbacks                             *enginecore.PeerCallbacks
	enginePrivate                             key.NodePrivate
	transportSet, filterInstalled, mapApplied bool
	netstack                                  *netstack.Impl
	engineProgress                            uint32
	engineConfig                              *wgengine.Config
	networkMap                                *netmap.NetworkMap
	sys                                       tsd.System
	present                                   uint32
	closed                                    uint32
}

var systemHandles = struct {
	sync.Mutex
	next    uint64
	entries map[uint64]*subsystemHandle
}{entries: make(map[uint64]*subsystemHandle)}

//export bc_system_new
func bc_system_new() C.uint64_t {
	systemHandles.Lock()
	defer systemHandles.Unlock()
	if systemHandles.next == math.MaxUint64 {
		return 0
	}
	systemHandles.next++
	systemHandles.entries[systemHandles.next] = new(subsystemHandle)
	return C.uint64_t(systemHandles.next)
}

// systemStep is a primitive, not lifecycle policy: Blood chooses order.
// 1 bus, 2 health, 3 static monitor, 4 dialer, 5 mem store;
// 6 monitor close, 7 dialer close, 8 bus close, 9 release;
// 10 inspect live attachments, 11 isolated store roundtrip.
// No live netmon is enabled by this boundary yet.
func systemStep(id uint64, step uint32) int32 {
	systemHandles.Lock()
	defer systemHandles.Unlock()
	s := systemHandles.entries[id]
	if s == nil {
		return -1
	}
	switch step {
	case 1, 2, 3, 4, 5:
		bit := uint32(1) << (step - 1)
		if s.present&bit != 0 || s.closed != 0 || (step != 1 && s.present&1 == 0) {
			return -2
		}
		switch step {
		case 1:
			s.sys.Set(eventbus.New())
		case 2:
			s.sys.Set(health.NewTracker(s.sys.Bus.Get()))
		case 3:
			s.sys.Set(netmon.NewStatic())
		case 4:
			s.sys.Set(&tsdial.Dialer{Logf: logger.Discard})
		case 5:
			var store ipn.StateStore = new(mem.Store)
			s.sys.Set(store)
		}
		s.present |= bit
	case 6, 7, 8:
		if s.engineProgress > 0 && s.engineProgress < 100 {
			return -2
		}
		bit := map[uint32]uint32{6: 4, 7: 8, 8: 1}[step]
		if s.present&bit == 0 || s.closed&bit != 0 {
			return 0
		}
		if step == 8 && s.present&12&^s.closed != 0 {
			return -2
		}
		switch step {
		case 6:
			_ = s.sys.NetMon.Get().Close()
		case 7:
			_ = s.sys.Dialer.Get().Close()
		case 8:
			s.sys.Bus.Get().Close()
		}
		s.closed |= bit
	case 9:
		if s.engineProgress > 0 && s.engineProgress < 100 {
			return -2
		}
		if s.present&13&^s.closed != 0 {
			return -2
		}
		delete(systemHandles.entries, id)
	case 10:
		// Verify actual type attachment, not just the stage flags.
		var actual uint32
		if b, ok := s.sys.Bus.GetOK(); ok && b != nil {
			actual |= 1
		}
		if h, ok := s.sys.HealthTracker.GetOK(); ok && h != nil {
			actual |= 2
		}
		if n, ok := s.sys.NetMon.GetOK(); ok && n != nil && n.InterfaceState() != nil {
			actual |= 4
		}
		if d, ok := s.sys.Dialer.GetOK(); ok && d != nil {
			actual |= 8
		}
		if st, ok := s.sys.StateStore.GetOK(); ok && st != nil {
			actual |= 16
		}
		return int32(actual)
	case 11:
		if s.closed != 0 || s.present&16 == 0 {
			return -2
		}
		st := s.sys.StateStore.Get()
		const k ipn.StateKey = "bloodcat-fixture"
		if _, err := st.ReadState(k); err != ipn.ErrStateNotExist {
			return -3
		}
		want := []byte{0, 17, 255, 42}
		if err := st.WriteState(k, want); err != nil {
			return -3
		}
		got, err := st.ReadState(k)
		if err != nil || !bytes.Equal(want, got) {
			return -3
		}
		if err := st.WriteState(k, nil); err != nil {
			return -3
		}
		if _, err := st.ReadState(k); err != ipn.ErrStateNotExist {
			return -3
		}
	default:
		return -2
	}
	return 0
}

//export bc_system_step
func bc_system_step(h C.uint64_t, step C.uint32_t) C.int32_t {
	return C.int32_t(systemStep(uint64(h), uint32(step)))
}
