// Pinned Tailscale filter adapter for offline synthetic packet evaluation.
// It receives a fully specified policy; no Tailcat port selection or socket IO.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"net/netip"
	"unsafe"

	"go4.org/netipx"
	"tailscale.com/net/packet"
	"tailscale.com/net/tsaddr"
	"tailscale.com/types/ipproto"

	"tailscale.com/types/views"
	"tailscale.com/wgengine/filter"
)

type filterDst struct {
	Net         string
	First, Last uint16
}
type filterMatch struct {
	Proto uint8
	Srcs  []string
	Dsts  []filterDst
}
type filterRequest struct {
	Matches []filterMatch
	Local   []string
	LogULA  bool
	Packet  []byte
}

func makeFilter(req filterRequest) (*filter.Filter, error) {
	var matches []filter.Match
	for _, m := range req.Matches {
		x := filter.Match{IPProto: views.SliceOf([]ipproto.Proto{ipproto.Proto(m.Proto)})}
		for _, s := range m.Srcs {
			p, e := netip.ParsePrefix(s)
			if e != nil {
				return nil, e
			}
			x.Srcs = append(x.Srcs, p)
		}
		for _, d := range m.Dsts {
			p, e := netip.ParsePrefix(d.Net)
			if e != nil {
				return nil, e
			}
			x.Dsts = append(x.Dsts, filter.NetPortRange{Net: p, Ports: filter.PortRange{First: d.First, Last: d.Last}})
		}
		matches = append(matches, x)
	}
	var local, logIPs netipx.IPSetBuilder
	for _, s := range req.Local {
		p, e := netip.ParsePrefix(s)
		if e != nil {
			return nil, e
		}
		local.AddPrefix(p)
	}
	if req.LogULA {
		logIPs.AddPrefix(tsaddr.TailscaleULARange())
	}
	l, e := local.IPSet()
	if e != nil {
		return nil, e
	}
	lg, e := logIPs.IPSet()
	if e != nil {
		return nil, e
	}
	return filter.New(matches, nil, l, lg, nil, runtimeLogf), nil
}
func evalFilter(req filterRequest) (filter.Response, error) {
	f, e := makeFilter(req)
	if e != nil {
		return filter.Drop, e
	}
	var parsed packet.Parsed
	parsed.Decode(req.Packet)
	return f.RunIn(&parsed, 0), nil
}

//export bc_filter_eval
func bc_filter_eval(in *C.uint8_t, n C.uint64_t) C.int32_t {
	if in == nil || n == 0 || n > 1<<20 {
		return -1
	}
	var req filterRequest
	if e := json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &req); e != nil {
		return -1
	}
	r, e := evalFilter(req)
	if e != nil {
		return -1
	}
	return C.int32_t(r)
}
