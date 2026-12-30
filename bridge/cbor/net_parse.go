// Generic Go standard library adapter. No listener creation or traffic.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"io"
	"io/fs"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"tailscale.com/tailcfg"
	"time"
	"unsafe"
)

//export bc_net_parse
func bc_net_parse(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if in == nil || n == 0 || uint64(n) > uint64(^uint(0)>>1) {
		return -1
	}
	var q struct{ Op, Network, Address, Host, Self string }
	if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &q) != nil {
		return -1
	}
	r := map[string]any{}
	switch q.Op {
	case "json_first":
		d := json.NewDecoder(strings.NewReader(q.Address))
		var raw json.RawMessage
		if e := d.Decode(&raw); e != nil {
			r["valid"] = false
			break
		}
		r["valid"] = true
		r["raw"] = string(raw)
		r["trailing"] = d.Decode(new(any)) != io.EOF
	case "derp_region_check":
		d := json.NewDecoder(strings.NewReader(q.Address))
		d.DisallowUnknownFields()
		var region *tailcfg.DERPRegion
		if e := d.Decode(&region); e != nil {
			r["valid"] = false
			if strings.HasPrefix(e.Error(), "json: unknown field ") {
				r["unknown"] = e.Error()
			}
		} else {
			r["valid"] = true
		}
	case "filemode_text":
		n, e := strconv.ParseUint(q.Address, 10, 32)
		if e != nil {
			return -1
		}
		r["text"] = fs.FileMode(n).String()
	case "time_format":
		n, e := strconv.ParseInt(q.Address, 10, 64)
		if e != nil {
			return -1
		}
		layout := q.Host
		if layout != "Jan _2 15:04" && layout != "Jan _2  2006" {
			return -1
		}
		r["text"] = time.Unix(0, n).UTC().Format(layout)
	case "dns_query", "dns_answer":
		r = localhostDNSCodec(q.Op, q.Address, q.Host)
	case "json_syntax":
		var raw json.RawMessage
		if err := json.Unmarshal([]byte(q.Address), &raw); err != nil {
			r["error"] = err.Error()
		}
	case "float_parse":
		v, err := strconv.ParseFloat(q.Address, 64)
		if err != nil {
			r["error"] = err.Error()
			break
		}
		r["text"] = strconv.FormatFloat(v, 'g', -1, 64)
	case "float_fixed":
		v, err := strconv.ParseFloat(q.Address, 64)
		if err != nil {
			return -1
		}
		prec, err := strconv.Atoi(q.Host)
		if err != nil || prec < 0 || prec > 6 {
			return -1
		}
		r["text"] = strconv.FormatFloat(v, 'f', prec, 64)
	case "duration_round_unit":
		v, err := strconv.ParseInt(q.Address, 10, 64)
		if err != nil {
			return -1
		}
		unit, err := strconv.ParseInt(q.Host, 10, 64)
		if err != nil {
			return -1
		}
		r["text"] = time.Duration(v).Round(time.Duration(unit)).String()
	case "duration_text":
		n, e := strconv.ParseInt(q.Address, 10, 64)
		if e != nil {
			return -1
		}
		r["text"] = time.Duration(n).String()
	case "duration_round":
		n, e := strconv.ParseInt(q.Address, 10, 64)
		if e != nil {
			return -1
		}
		r["text"] = time.Duration(n).Round(time.Millisecond).String()
	case "duration":
		d, e := time.ParseDuration(q.Address)
		if e != nil {
			r["error"] = e.Error()
		} else {
			r["ns"] = int64(d)
		}
	case "quote_byte":
		n, e := strconv.ParseUint(q.Address, 10, 8)
		if e != nil {
			return -1
		}
		r["quote"] = strconv.QuoteRune(rune(n))
	case "quote":
		r["quote"] = strconv.Quote(q.Address)
	case "split_raw":
		host, port, e := net.SplitHostPort(q.Address)
		if e != nil {
			r["error"] = e.Error()
			break
		}
		r["host"] = host
		r["port_text"] = port
	case "split":
		host, port, e := net.SplitHostPort(q.Address)
		if e != nil {
			r["error"] = e.Error()
			break
		}
		num, e := net.LookupPort(q.Network, port)
		if e != nil {
			r["error"] = e.Error()
			break
		}
		r["host"] = host
		r["port"] = num
	case "format":
		a, _ := netip.ParseAddr(q.Host)
		ip := net.IP(a.AsSlice())
		host := ""
		if len(ip) != 0 {
			host = ip.String()
		}
		r["text"] = net.JoinHostPort(host, q.Address)
	case "flow":
		d, err := netip.ParseAddrPort(q.Address)
		if err != nil {
			r["valid"] = false
			break
		}
		a := d.Addr()
		self, _ := netip.ParseAddr(q.Self)
		r["valid"] = true
		r["same"] = a == self
		r["port"] = d.Port()
		r["destination"] = d.String()
		r["is6"] = a.Is6()
		r["zone"] = a.Zone()
		r["bytes"] = a.As16()
	case "ip":
		a, e := netip.ParseAddr(q.Host)
		if e != nil {
			r["valid"] = false
			break
		}
		self, _ := netip.ParseAddr(q.Self)
		r["valid"] = true
		r["unspecified"] = a.IsUnspecified()
		r["legacy_loopback"] = net.ParseIP(q.Host).IsLoopback()
		r["same"] = a == self
		r["ip"] = a.String()
		r["self"] = self.String()
	default:
		return -1
	}
	raw, e := json.Marshal(r)
	if e != nil {
		return -1
	}
	if cap == 0 {
		return C.int64_t(len(raw))
	}
	if out == nil || uint64(cap) < uint64(len(raw)) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(raw)), raw)
	return C.int64_t(len(raw))
}
