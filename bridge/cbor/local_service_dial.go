// SPDX-License-Identifier: BSD-3-Clause
// Generic OS dial; isolated namespace with literal loopback target only.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unsafe"
)

//export bc_local_service_dial
func bc_local_service_dial(ctxID C.uint64_t, udp C.int32_t, in *C.uint8_t, n C.uint64_t) C.uint64_t {
	if !runtimeEngineContext() || in == nil || n == 0 || n > 512 || udp < 0 || udp > 1 {
		return 0
	}
	ctx, ok := ioContext(uint64(ctxID))
	if !ok {
		return 0
	}
	text := string(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	if strings.HasPrefix(text, "unix:") {
		if udp != 0 {
			return 0
		}
		path, e := fixtureUnixSocket(text[5:])
		if e != nil {
			return 0
		}
		d := net.Dialer{Timeout: 3 * time.Second}
		c, e := d.DialContext(ctx, "unix", path)
		if e != nil {
			return 0
		}
		h := registerConn(c)
		if h == 0 {
			c.Close()
		}
		return C.uint64_t(h)
	}
	host, port, e := net.SplitHostPort(text)
	if e != nil {
		return 0
	}
	pn, e := strconv.ParseUint(port, 10, 16)
	if e != nil || pn == 0 {
		return 0
	}
	if host == "localhost" || (releaseRuntimeEnabled() && (strings.EqualFold(strings.TrimSuffix(host, "."), "localhost") || strings.HasSuffix(strings.ToLower(strings.TrimSuffix(host, ".")), ".localhost"))) {
		host = "127.0.0.1"
	}
	ip, e := netip.ParseAddr(host)
	if !releaseRuntimeEnabled() && (e != nil || !ip.IsLoopback() || ip.Zone() != "") {
		return 0
	}
	network := "tcp"
	if udp == 1 {
		network = "udp"
	}
	d := net.Dialer{Timeout: 3 * time.Second}
	targetHost := host
	if !releaseRuntimeEnabled() {
		targetHost = ip.String()
	}
	c, e := d.DialContext(ctx, network, net.JoinHostPort(targetHost, strconv.Itoa(int(pn))))
	if e != nil {
		return 0
	}
	h := registerConn(c)
	if h == 0 {
		c.Close()
	}
	return C.uint64_t(h)
}

// fixtureUnixSocket is deliberately restricted to a synthetic test root.
func fixtureUnixSocket(name string) (string, error) {
	if releaseRuntimeEnabled() {
		if !filepath.IsAbs(name) {
			return "", fmt.Errorf("socket path must be absolute")
		}
		f, e := os.Lstat(name)
		if e != nil {
			return "", e
		}
		if f.Mode()&os.ModeSocket == 0 {
			return "", fmt.Errorf("not a Unix socket")
		}
		return filepath.Clean(name), nil
	}
	root := os.Getenv("BLOODCAT_TEST_SOCKET_ROOT")
	if root == "" || !filepath.IsAbs(root) || !filepath.IsAbs(name) {
		return "", fmt.Errorf("isolated socket fixture required")
	}
	root, e := filepath.EvalSymlinks(root)
	if e != nil {
		return "", e
	}
	clean := filepath.Clean(name)
	rel, e := filepath.Rel(root, clean)
	if e != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("isolated socket fixture required")
	}
	resolved, e := filepath.EvalSymlinks(clean)
	if e != nil {
		return "", e
	}
	if resolved != clean {
		return "", fmt.Errorf("isolated socket fixture must not be symlinked")
	}
	st, e := os.Stat(clean)
	if e != nil {
		return "", e
	}
	if st.Mode().Type() != os.ModeSocket {
		return "", fmt.Errorf("%s is not a Unix-domain socket", clean)
	}
	return clean, nil
}

//export bc_local_service_socket_check
func bc_local_service_socket_check(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || in == nil || n == 0 || n > 1024 || out == nil || cap < 512 || cap > 4096 {
		return -1
	}
	name := string(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	_, e := fixtureUnixSocket(name)
	if e == nil {
		return 0
	}
	msg := e.Error()
	if uint64(len(msg)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(msg)), msg)
	return C.int64_t(len(msg))
}
