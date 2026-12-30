// SPDX-License-Identifier: BSD-3-Clause
// Isolated-test introspection of the pinned netstack TIME-WAIT policy.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"time"
)

//export bc_engine_timewait_fixture
func bc_engine_timewait_fixture(id C.uint64_t, op C.int32_t) C.int64_t {
	if !isolatedEngineContext() {
		return -5
	}
	systemHandles.Lock()
	defer systemHandles.Unlock()
	s := systemHandles.entries[uint64(id)]
	if s == nil || s.closed != 0 || s.netstack == nil {
		return -1
	}
	st := drainStackOf(s.netstack)
	if st == nil {
		return -1
	}
	switch op {
	case 1:
		var opt tcpip.TCPTimeWaitTimeoutOption
		if err := st.TransportProtocolOption(tcp.ProtocolNumber, &opt); err != nil {
			return -2
		}
		return C.int64_t(time.Duration(opt))
	case 2:
		opt := tcpip.TCPTimeWaitTimeoutOption(tcp.DefaultTCPTimeWaitTimeout)
		if err := s.netstack.SetTransportProtocolOption(tcp.ProtocolNumber, &opt); err != nil {
			return -2
		}
		return C.int64_t(time.Duration(opt))
	case 3:
		var n int64
		for _, ep := range st.RegisteredEndpoints() {
			if se, ok := ep.(interface{ State() uint32 }); ok && tcp.EndpointState(se.State()) == tcp.StateTimeWait {
				n++
			}
		}
		return C.int64_t(n)
	default:
		return -3
	}
}
