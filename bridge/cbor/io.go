// Generic bounded file/http input adapter; caller supplies URL, headers,
// timeout and byte limit. No server, authorization policy or network startup.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"sync"
	"time"
	"unsafe"
)

type ioRequest struct {
	Path, URL, UserAgent string
	Limit                int64
	TimeoutMS            int64
	Context              uint64
}
type ioResponse struct {
	Text, Error, Stage, HTTPStatus string
	Status                         int
	TooLarge                       bool
}

func boundedRead(r io.Reader, limit int64) (string, bool, error) {
	b, e := io.ReadAll(io.LimitReader(r, limit+1))
	return string(b), int64(len(b)) > limit, e
}
func fileRead(q ioRequest) ioResponse {
	f, e := os.Open(q.Path)
	if e != nil {
		return ioResponse{Error: e.Error(), Stage: "open"}
	}
	defer f.Close()
	s, b, e := boundedRead(f, q.Limit)
	if e != nil {
		return ioResponse{Error: e.Error(), Stage: "read"}
	}
	return ioResponse{Text: s, TooLarge: b}
}
func httpRead(q ioRequest) ioResponse {
	parent, ok := ioContext(q.Context)
	if !ok {
		return ioResponse{Error: "invalid context handle", Stage: "request"}
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(q.TimeoutMS)*time.Millisecond)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, q.URL, nil)
	if e != nil {
		return ioResponse{Error: e.Error(), Stage: "request"}
	}
	req.Header.Set("User-Agent", q.UserAgent)
	res, e := http.DefaultClient.Do(req)
	if e != nil {
		return ioResponse{Error: e.Error(), Stage: "fetch"}
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return ioResponse{Status: res.StatusCode, HTTPStatus: res.Status}
	}
	s, b, e := boundedRead(res.Body, q.Limit)
	if e != nil {
		return ioResponse{Error: e.Error(), Stage: "read"}
	}
	return ioResponse{Text: s, TooLarge: b, Status: res.StatusCode, HTTPStatus: res.Status}
}
func runIO(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t, fetch bool) C.int64_t {
	if in == nil || out == nil || n > maxInput || cap > 8*maxInput {
		return -1
	}
	var q ioRequest
	if e := json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &q); e != nil || q.Limit < 0 || q.Limit > maxInput {
		return -1
	}
	var v ioResponse
	if fetch {
		if q.TimeoutMS <= 0 || q.TimeoutMS > 60000 {
			return -1
		}
		v = httpRead(q)
	} else {
		v = fileRead(q)
	}
	raw, e := json.Marshal(v)
	if e != nil {
		return -1
	}
	if uint64(len(raw)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), int(cap)), raw)
	return C.int64_t(len(raw))
}

//export bc_read_limited
func bc_read_limited(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	return runIO(in, n, out, cap, false)
}

//export bc_http_get_limited
func bc_http_get_limited(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	return runIO(in, n, out, cap, true)
}

type ioContextEntry struct {
	ctx    context.Context
	cancel context.CancelFunc
}

var ioContexts = struct {
	sync.Mutex
	next    uint64
	entries map[uint64]ioContextEntry
}{entries: make(map[uint64]ioContextEntry)}

func ioContext(h uint64) (context.Context, bool) {
	if h == 0 {
		return context.Background(), true
	}
	ioContexts.Lock()
	defer ioContexts.Unlock()
	v, ok := ioContexts.entries[h]
	return v.ctx, ok
}

//export bc_io_context_new
func bc_io_context_new() C.uint64_t {
	ioContexts.Lock()
	defer ioContexts.Unlock()
	ioContexts.next++
	h := ioContexts.next
	ctx, cancel := context.WithCancel(context.Background())
	ioContexts.entries[h] = ioContextEntry{ctx, cancel}
	return C.uint64_t(h)
}

//export bc_io_context_cancel
func bc_io_context_cancel(h C.uint64_t) C.int32_t {
	ioContexts.Lock()
	v, ok := ioContexts.entries[uint64(h)]
	ioContexts.Unlock()
	if !ok {
		return -1
	}
	v.cancel()
	return 0
}

//export bc_io_context_close
func bc_io_context_close(h C.uint64_t) C.int32_t {
	ioContexts.Lock()
	v, ok := ioContexts.entries[uint64(h)]
	delete(ioContexts.entries, uint64(h))
	ioContexts.Unlock()
	if !ok {
		return -1
	}
	v.cancel()
	return 0
}

//export bc_io_context_timeout
func bc_io_context_timeout(parent C.uint64_t, ms C.uint64_t) C.uint64_t {
	ctx, ok := ioContext(uint64(parent))
	if !ok || ms == 0 || ms > 60000 {
		return 0
	}
	child, cancel := context.WithTimeout(ctx, time.Duration(ms)*time.Millisecond)
	ioContexts.Lock()
	defer ioContexts.Unlock()
	ioContexts.next++
	h := ioContexts.next
	ioContexts.entries[h] = ioContextEntry{child, cancel}
	return C.uint64_t(h)
}
