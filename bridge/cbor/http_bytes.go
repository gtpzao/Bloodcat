// Bounded binary HTTP dependency. No Tailcat-specific policy or endpoints.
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
	"time"
	"unsafe"
)

type binaryHTTPReq struct {
	URL       string
	Headers   map[string]string
	Limit     int64
	TimeoutMS int64
	Context   uint64
}
type binaryHTTPRes struct {
	Body                           []byte
	Error, Stage, HTTPStatus, ETag string
	Status                         int
}

func binaryHTTPRead(q binaryHTTPReq) binaryHTTPRes {
	parent, ok := ioContext(q.Context)
	if !ok {
		return binaryHTTPRes{Error: "invalid context handle", Stage: "request"}
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(q.TimeoutMS)*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, q.URL, nil)
	if err != nil {
		return binaryHTTPRes{Error: err.Error(), Stage: "request"}
	}
	for k, v := range q.Headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return binaryHTTPRes{Error: err.Error(), Stage: "fetch"}
	}
	defer res.Body.Close()
	result := binaryHTTPRes{Status: res.StatusCode, HTTPStatus: res.Status, ETag: res.Header.Get("Etag")}
	if res.StatusCode != http.StatusOK {
		return result
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, q.Limit))
	if err != nil {
		return binaryHTTPRes{Error: err.Error(), Stage: "read"}
	}
	result.Body = body
	return result
}

//export bc_http_get_bytes
func bc_http_get_bytes(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if in == nil || out == nil || n > maxInput || cap > 32<<20 {
		return -1
	}
	var q binaryHTTPReq
	if err := json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &q); err != nil || q.Limit < 0 || q.Limit > 8<<20 || q.TimeoutMS <= 0 || q.TimeoutMS > 60000 {
		return -1
	}
	v := binaryHTTPRead(q)
	raw, err := json.Marshal(v)
	if err != nil {
		return -1
	}
	if uint64(len(raw)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(raw)), raw)
	return C.int64_t(len(raw))
}

var monotonicEpoch = time.Now()

//export bc_clock_monotonic_ns
func bc_clock_monotonic_ns() C.int64_t { return C.int64_t(time.Since(monotonicEpoch).Nanoseconds()) }
