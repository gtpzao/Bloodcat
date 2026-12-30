// Generic engine configuration adapter. Stores the real wgengine.Config only.
// No engine startup or sockets are exposed by this ABI.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"bloodcat.local/cborbridge/enginecore"
	"go4.org/mem"
	"tailscale.com/types/key"
	"unsafe"
)

//export bc_engine_config
func bc_engine_config(id C.uint64_t, raw *C.uint8_t, n C.uint64_t, app *C.uint8_t, appn C.uint64_t, port C.uint16_t) C.int32_t {
	if raw == nil || n != 32 || app == nil || appn == 0 || appn > 128 {
		return -1
	}
	disco := key.DiscoPrivateFromRaw32(mem.B(unsafe.Slice((*byte)(unsafe.Pointer(raw)), 32)))
	name := string(unsafe.Slice((*byte)(unsafe.Pointer(app)), int(appn)))
	systemHandles.Lock()
	defer systemHandles.Unlock()
	s := systemHandles.entries[uint64(id)]
	if s == nil || s.present != 31 || s.closed != 0 {
		return -1
	}
	conf, e := enginecore.Config(&s.sys, uint16(port), name, disco, nil)
	if e != nil {
		return -2
	}
	s.engineConfig = &conf
	return 0
}

//export bc_engine_config_check
func bc_engine_config_check(id C.uint64_t, pub *C.uint8_t, n C.uint64_t, app *C.uint8_t, appn C.uint64_t, port C.uint16_t) C.int32_t {
	if pub == nil || n != 32 || app == nil || appn == 0 || appn > 128 {
		return -1
	}
	want := key.DiscoPublicFromRaw32(mem.B(unsafe.Slice((*byte)(unsafe.Pointer(pub)), 32)))
	name := string(unsafe.Slice((*byte)(unsafe.Pointer(app)), int(appn)))
	systemHandles.Lock()
	defer systemHandles.Unlock()
	s := systemHandles.entries[uint64(id)]
	if s == nil || s.closed != 0 || s.engineConfig == nil {
		return -1
	}
	c := s.engineConfig
	if c.ForceDiscoKey.Public() != want || c.DERPAppName != name || c.ListenPort != uint16(port) {
		return -2
	}
	if c.NetMon != s.sys.NetMon.Get() || c.Dialer != s.sys.Dialer.Get() || c.Metrics != s.sys.UserMetricsRegistry() || c.HealthTracker != s.sys.HealthTracker.Get() || c.EventBus != s.sys.Bus.Get() || c.SetSubsystem == nil {
		return -3
	}
	return 0
}
