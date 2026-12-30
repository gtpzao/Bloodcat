//go:build js && wasm

// SPDX-License-Identifier: BSD-3-Clause
// Browser transport substrate: generic pinned subsystem primitives, no Tailcat policy.
package main

import (
	"fmt"
	"strconv"
	"sync"
	"syscall/js"
	"tailscale.com/health"
	"tailscale.com/ipn"
	"tailscale.com/ipn/store/mem"
	"tailscale.com/net/netmon"
	"tailscale.com/net/tsdial"
	"tailscale.com/tsd"
	"tailscale.com/types/logger"
	"tailscale.com/util/eventbus"
)

type browserSystem struct {
	sys             tsd.System
	present, closed uint32
	live            *browserLiveEngine
}

var browserSystems = struct {
	sync.Mutex
	next  uint64
	items map[uint64]*browserSystem
}{items: map[uint64]*browserSystem{}}

func browserSystemNew() string {
	browserSystems.Lock()
	defer browserSystems.Unlock()
	browserSystems.next++
	id := browserSystems.next
	browserSystems.items[id] = new(browserSystem)
	return strconv.FormatUint(id, 10)
}
func browserSystemStep(id uint64, step uint32) (int, error) {
	browserSystems.Lock()
	defer browserSystems.Unlock()
	s := browserSystems.items[id]
	if s == nil {
		return -1, fmt.Errorf("closed system")
	}
	switch step {
	case 1, 2, 3, 4, 5:
		bit := uint32(1) << (step - 1)
		if s.present&bit != 0 || s.closed != 0 || (step != 1 && s.present&1 == 0) {
			return -2, fmt.Errorf("invalid attachment order")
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
		if s.live != nil && s.live.progress > 0 && s.live.progress < 100 {
			return -2, fmt.Errorf("engine still live")
		}
		bit := map[uint32]uint32{6: 4, 7: 8, 8: 1}[step]
		if s.present&bit == 0 || s.closed&bit != 0 {
			return 0, nil
		}
		if step == 8 && s.present&12&^s.closed != 0 {
			return -2, fmt.Errorf("close monitor and dialer first")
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
		if s.live != nil && s.live.progress > 0 && s.live.progress < 100 {
			return -2, fmt.Errorf("engine still live")
		}
		if s.present&13&^s.closed != 0 {
			return -2, fmt.Errorf("live attachments remain")
		}
		delete(browserSystems.items, id)
	case 10:
		var actual uint32
		if b, ok := s.sys.Bus.GetOK(); ok && b != nil {
			actual |= 1
		}
		if b, ok := s.sys.HealthTracker.GetOK(); ok && b != nil {
			actual |= 2
		}
		if b, ok := s.sys.NetMon.GetOK(); ok && b != nil && b.InterfaceState() != nil {
			actual |= 4
		}
		if b, ok := s.sys.Dialer.GetOK(); ok && b != nil {
			actual |= 8
		}
		if b, ok := s.sys.StateStore.GetOK(); ok && b != nil {
			actual |= 16
		}
		return int(actual), nil
	default:
		return -2, fmt.Errorf("invalid system step")
	}
	return 0, nil
}
func registerBrowserSystems(obj js.Value) {
	register(obj, "systemNew", 0, func(_ []js.Value) (string, error) { return browserSystemNew(), nil })
	register(obj, "systemStep", 2, func(a []js.Value) (string, error) {
		if a[0].Type() != js.TypeString || a[1].Type() != js.TypeNumber {
			return "", fmt.Errorf("invalid system arguments")
		}
		id, e := strconv.ParseUint(a[0].String(), 10, 64)
		if e != nil {
			return "", e
		}
		v, e := browserSystemStep(id, uint32(a[1].Int()))
		return strconv.Itoa(v), e
	})
}
