// Generic engine lifecycle bridge with a strict isolated-test guard.
// It cannot create an engine on Windows or on a normal network namespace.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"bloodcat.local/cborbridge/enginecore"
	"net"
	"os"
	"runtime"

	"time"
)

func isolatedEngineContext() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	outer := os.Getenv("BLOODCAT_OUTER_NS")
	inner, e := os.Readlink("/proc/self/ns/net")
	if e != nil || outer == "" || inner == outer {
		return false
	}
	ifs, e := net.Interfaces()
	return e == nil && len(ifs) == 1 && ifs[0].Flags&net.FlagLoopback != 0 && ifs[0].Flags&net.FlagUp != 0
}

//export bc_engine_step
func bc_engine_step(id C.uint64_t, stage C.uint32_t, arg C.int64_t) C.int32_t {
	if stage != 6 && !runtimeEngineContext() {
		return -5
	}
	systemHandles.Lock()
	defer systemHandles.Unlock()
	s := systemHandles.entries[uint64(id)]
	if s == nil || s.present != 31 || s.closed != 0 {
		return -1
	}
	switch stage {
	case 1:
		if s.engineProgress != 0 || s.engineConfig == nil {
			return -2
		}
		if err := enginecore.Create(runtimeLogf, &s.sys, *s.engineConfig, arg != 0); err != nil {
			return -3
		}
		s.engineProgress = 1
	case 2:
		if s.engineProgress != 1 {
			return -2
		}
		ns, err := enginecore.CreateNetstack(runtimeLogf, &s.sys, time.Duration(arg))
		if err != nil {
			return -3
		}
		s.netstack = ns
		s.engineProgress = 2
	case 3:
		if s.engineProgress != 2 {
			return -2
		}
		enginecore.ConfigureNetstack(&s.sys, s.netstack, arg&1 != 0, arg&2 != 0)
		s.engineProgress = 3
	case 4:
		if s.engineProgress != 3 {
			return -2
		}
		enginecore.StartTun(&s.sys)
		s.engineProgress = 4
	case 5:
		if s.engineProgress != 4 {
			return -2
		}
		if err := enginecore.StartNetstack(s.netstack); err != nil {
			return -3
		}
		s.engineProgress = 5
	case 6:
		_ = closeEndpointSlot(uint64(id))
		if s.engineProgress > 0 && s.engineProgress < 100 {
			enginecore.CloseEngine(&s.sys, s.netstack)
			s.netstack = nil
			s.engineProgress = 100
		}
	case 7:
		if s.engineProgress != 5 || s.networkMap == nil {
			return -2
		}
		enginecore.ApplyMap(&s.sys, s.networkMap, arg != 0)
		s.mapApplied = true
	case 8:
		if s.engineProgress != 5 {
			return -2
		}
		if s.sys.MagicSock.Get().DiscoPublicKey() != s.engineConfig.ForceDiscoKey.Public() {
			return -3
		}
		if !s.netstack.ProcessLocalIPs || !s.netstack.ProcessSubnets {
			return -3
		}
	default:
		return -2
	}
	return 0
}
