// SPDX-License-Identifier: BSD-3-Clause
// Pinned DERP/STUN library fixture: local-debug server is strictly isolated.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"crypto/tls"
	"encoding/json"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"tailscale.com/derp/derpserver"
	"tailscale.com/net/stun"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
	"unsafe"
)

type debugRelay struct {
	derp *derpserver.Server
	http *httptest.Server
	udp  *net.UDPConn
	wg   sync.WaitGroup
}

func (d *debugRelay) close() {
	if d.udp != nil {
		d.udp.Close()
	}
	if d.derp != nil {
		d.derp.Close()
	}
	if d.http != nil {
		d.http.Close()
	}
	d.wg.Wait()
}

var debugRelays = struct {
	sync.Mutex
	next    uint64
	entries map[uint64]*debugRelay
}{entries: map[uint64]*debugRelay{}}

//export bc_debug_relay_start
func bc_debug_relay_start(out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || out == nil || cap < 1024 || cap > 8192 {
		return -1
	}
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return -2
	}
	d := &debugRelay{derp: derpserver.New(key.NewNode(), logger.Discard)}
	d.http = httptest.NewUnstartedServer(derpserver.Handler(d.derp))
	d.http.Listener.Close()
	d.http.Listener = ln
	d.http.Config.TLSNextProto = map[string]func(*http.Server, *tls.Conn, http.Handler){}
	d.http.StartTLS()
	d.udp, e = net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		d.close()
		return -3
	}
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		var buf [1500]byte
		for {
			n, src, e := d.udp.ReadFromUDPAddrPort(buf[:])
			if e != nil {
				return
			}
			txid, e := stun.ParseBindingRequest(buf[:n])
			if e == nil {
				_, _ = d.udp.WriteToUDPAddrPort(stun.Response(txid, src), src)
			}
		}
	}()
	debugRelays.Lock()
	if debugRelays.next >= math.MaxInt64 {
		debugRelays.Unlock()
		d.close()
		return -4
	}
	debugRelays.next++
	h := debugRelays.next
	debugRelays.entries[h] = d
	debugRelays.Unlock()
	// Blood constructs the region/Addr policy; bridge returns only port and handle.
	raw, e := json.Marshal(map[string]any{"handle": h, "derp_port": ln.Addr().(*net.TCPAddr).Port, "stun_port": d.udp.LocalAddr().(*net.UDPAddr).Port})
	if e != nil || uint64(len(raw)) > uint64(cap) {
		_ = bc_debug_relay_close(C.uint64_t(h))
		return -5
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(raw)), raw)
	return C.int64_t(len(raw))
}

//export bc_debug_relay_close
func bc_debug_relay_close(h C.uint64_t) C.int32_t {
	debugRelays.Lock()
	d := debugRelays.entries[uint64(h)]
	delete(debugRelays.entries, uint64(h))
	debugRelays.Unlock()
	if d == nil {
		return -1
	}
	d.close()
	return 0
}
