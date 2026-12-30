// Generic netstack inbound TCP gate: native client accepts no inbound SYN.
// Callable only within the isolated test engine before TUN startup.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"net"
	"net/netip"
)

//export bc_engine_client_deny_inbound
func bc_engine_client_deny_inbound(id C.uint64_t) C.int32_t {
	if !runtimeEngineContext() {
		return -5
	}
	systemHandles.Lock()
	defer systemHandles.Unlock()
	s := systemHandles.entries[uint64(id)]
	if s == nil || s.engineProgress != 3 || s.netstack == nil || s.netstack.GetTCPHandlerForFlow != nil {
		return -1
	}
	s.netstack.GetTCPHandlerForFlow = func(src, dst netip.AddrPort) (func(net.Conn), bool) { return nil, true }
	return 0
}
