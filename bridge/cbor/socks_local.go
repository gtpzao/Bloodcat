// SPDX-License-Identifier: BSD-3-Clause
// Generic isolated DNS and inherited-child adapters for the Blood SOCKS policy.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"unsafe"
)

func socksAdapterJSON(out *C.uint8_t, cap C.uint64_t, v any) C.int64_t {
	b, e := json.Marshal(v)
	if e != nil || out == nil || uint64(len(b)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(b)), b)
	return C.int64_t(len(b))
}

//export bc_socks_dns_lookup
func bc_socks_dns_lookup(ctxID C.uint64_t, raw *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || raw == nil || n == 0 || n > 255 || out == nil || cap < 256 || cap > 65536 {
		return -1
	}
	ctx, ok := ioContext(uint64(ctxID))
	if !ok {
		return -1
	}
	host := string(unsafe.Slice((*byte)(unsafe.Pointer(raw)), int(n)))
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	result := map[string]any{"ips": []string{}, "error": ""}
	if err != nil {
		result["error"] = err.Error()
	} else {
		list := make([]string, 0, len(ips))
		for _, ip := range ips {
			list = append(list, ip.String())
		}
		result["ips"] = list
	}
	return socksAdapterJSON(out, cap, result)
}

type socksChild struct {
	cmd  *exec.Cmd
	done chan struct{}
	code int
	err  string
}

var socksChildren = struct {
	sync.Mutex
	next    uint64
	entries map[uint64]*socksChild
}{entries: map[uint64]*socksChild{}}

func socksChildLookup(h uint64) *socksChild {
	socksChildren.Lock()
	defer socksChildren.Unlock()
	return socksChildren.entries[h]
}
func socksFixtureChild(a []string) bool {
	if releaseRuntimeEnabled(){return runtimeArgvSafe(a)}
	if len(a) == 1 && (a[0] == "true" || a[0] == "/bin/true" || a[0] == "/usr/bin/true") {
		return true
	}
	if len(a) == 6 && strings.EqualFold(a[0], "cmd.exe") && a[1] == "/d" && a[2] == "/c" && a[3] == "exit" && a[4] == "/b" && a[5] == "0" {
		return true
	}
	return len(a) == 3 && (a[0] == "sh" || a[0] == "/bin/sh" || a[0] == "/usr/bin/sh") && a[1] == "-c" && a[2] == "printf '%s' \"$all_proxy\""
}
func localSocksProxy(s string) bool {
	const prefix = "socks5h://"
	if !strings.HasPrefix(s, prefix) {
		return false
	}
	host, port, e := net.SplitHostPort(strings.TrimPrefix(s, prefix))
	if e != nil || port == "" {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && (releaseRuntimeEnabled() || ip.IsLoopback())
}

//export bc_socks_child_start
func bc_socks_child_start(raw *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || raw == nil || n == 0 || n > 16384 || out == nil || cap < 512 || cap > 8192 {
		return -1
	}
	var req struct {
		Argv  []string
		Proxy string
	}
	if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(raw)), int(n)), &req) != nil || !socksFixtureChild(req.Argv) || !localSocksProxy(req.Proxy) {
		return -1
	}
	cmd := exec.Command(req.Argv[0], req.Argv[1:]...)
	cmd.Env = append(os.Environ(), "all_proxy="+req.Proxy)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return socksAdapterJSON(out, cap, map[string]any{"handle": 0, "error": err.Error()})
	}
	child := &socksChild{cmd: cmd, done: make(chan struct{})}
	socksChildren.Lock()
	socksChildren.next++
	h := socksChildren.next
	socksChildren.entries[h] = child
	socksChildren.Unlock()
	go func() {
		if err := cmd.Wait(); err != nil {
			if cmd.ProcessState != nil {
				child.code = cmd.ProcessState.ExitCode()
			} else {
				child.code = -1
			}
			child.err = err.Error()
		}
		close(child.done)
	}()
	return socksAdapterJSON(out, cap, map[string]any{"handle": h, "error": ""})
}

//export bc_socks_child_status
func bc_socks_child_status(h C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	child := socksChildLookup(uint64(h))
	if child == nil {
		return -1
	}
	select {
	case <-child.done:
		return socksAdapterJSON(out, cap, map[string]any{"done": true, "code": child.code, "error": child.err})
	default:
		return 0
	}
}

//export bc_socks_child_close
func bc_socks_child_close(h C.uint64_t) C.int32_t {
	socksChildren.Lock()
	child := socksChildren.entries[uint64(h)]
	delete(socksChildren.entries, uint64(h))
	socksChildren.Unlock()
	if child == nil {
		return -1
	}
	select {
	case <-child.done:
	default:
		_ = child.cmd.Process.Kill()
		<-child.done
	}
	return 0
}
