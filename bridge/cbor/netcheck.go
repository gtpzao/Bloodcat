// Generic pinned netcheck dependency. Tailcat's region selection is in Blood.
// Local-only test mode strictly restricts destinations and binds loopback.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"context"
	"encoding/json"
	"log"
	"tailscale.com/net/netcheck"
	"tailscale.com/net/netmon"
	"tailscale.com/net/netns"
	"tailscale.com/tailcfg"
	"tailscale.com/types/logger"
	"time"
	"unsafe"
)

type probeRequest struct {
	Map       *tailcfg.DERPMap
	Context   uint64
	Verbose   bool
	LocalOnly bool
}
type probeResponse struct {
	RegionLatency netcheck.RegionLatency
	Error, Stage  string
}

func probeNetcheck(q probeRequest) probeResponse {
	if !releaseRuntimeEnabled() && !q.LocalOnly { return probeResponse{Error:"isolated probe requires loopback",Stage:"report"} }
	if q.Map == nil {
		return probeResponse{Error: "missing DERP map", Stage: "report"}
	}
	// Do not allow hostname resolution or non-loopback traffic in the test seam.
	if q.LocalOnly {
		for _, r := range q.Map.Regions {
			if r == nil {
				continue
			}
			for _, n := range r.Nodes {
				if n == nil || n.HostName != "127.0.0.1" || n.IPv4 != "127.0.0.1" || n.IPv6 != "none" || n.STUNTestIP != "127.0.0.1" || n.STUNPort <= 0 {
					return probeResponse{Error: "local probe requires numeric loopback STUN endpoints", Stage: "report"}
				}
			}
		}
	}
	parent, ok := ioContext(q.Context)
	if !ok {
		return probeResponse{Error: "invalid context handle", Stage: "standalone"}
	}
	netns.SetEnabled(false)
	nc := &netcheck.Client{NetMon: netmon.NewStatic(), Verbose: q.Verbose, Logf: logger.Discard, SkipExternalNetwork: q.LocalOnly}
	if q.Verbose {
		nc.Logf = log.Printf
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	bind := ":0"
	if q.LocalOnly {
		bind = "127.0.0.1:0"
	}
	if err := nc.Standalone(ctx, bind); err != nil {
		return probeResponse{Error: err.Error(), Stage: "standalone"}
	}
	start := time.Now()
	nr, err := nc.GetReport(ctx, q.Map, &netcheck.GetReportOpts{OnlySTUN: q.LocalOnly})
	if err != nil {
		return probeResponse{Error: err.Error(), Stage: "report"}
	}
	if q.Verbose {
		log.Printf("Got netcheck after %v: %v", time.Since(start), logger.AsJSON(nr))
	}
	return probeResponse{RegionLatency: nr.RegionLatency}
}

//export bc_netcheck_report
func bc_netcheck_report(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if in == nil || out == nil || n > 8<<20 || cap > 8<<20 {
		return -1
	}
	var q probeRequest
	if err := json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &q); err != nil {
		return -1
	}
	v := probeNetcheck(q)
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
