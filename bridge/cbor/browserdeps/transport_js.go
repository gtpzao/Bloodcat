//go:build js && wasm

// SPDX-License-Identifier: BSD-3-Clause
// Browser adapters for the pinned transport. Blood supplies protocol decisions.
package main

import (
	"bloodcat.local/cborbridge/enginecore"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go4.org/mem"
	"io"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"syscall/js"
	"tailscale.com/net/dns"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tailscale.com/wgengine/router"
	"tailscale.com/wgengine/wgcfg"
	"time"
)

func liveBrowser(a []js.Value) (*browserSystem, *browserLiveEngine, error) {
	id, e := browserID(a[0])
	if e != nil {
		return nil, nil, e
	}
	browserSystems.Lock()
	defer browserSystems.Unlock()
	s := browserSystems.items[id]
	if s == nil || s.live == nil || s.live.progress != 5 {
		return nil, nil, fmt.Errorf("engine not started")
	}
	return s, s.live, nil
}
func jsonText(v any) (string, error) { b, e := json.Marshal(v); return string(b), e }
func browserFilter(a []js.Value) (string, error) {
	s, _, e := liveBrowser(a)
	if e != nil {
		return "", e
	}
	var req filterRequest
	if e = json.Unmarshal([]byte(a[1].String()), &req); e != nil {
		return "", e
	}
	f, e := makeFilter(req)
	if e != nil {
		return "", e
	}
	s.sys.Engine.Get().SetFilter(f)
	return "0", nil
}
func browserTransport(a []js.Value) (string, error) {
	s, l, e := liveBrowser(a)
	if e != nil {
		return "", e
	}
	raw, e := exact32(a[1])
	if e != nil {
		return "", e
	}
	var dm tailcfg.DERPMap
	if e = json.Unmarshal([]byte(a[2].String()), &dm); e != nil || len(dm.Regions) == 0 {
		return "", fmt.Errorf("invalid relay map")
	}
	pk := key.NodePrivateFromRaw32(mem.B(raw))
	if pk.IsZero() {
		return "", fmt.Errorf("zero node identity")
	}
	mc := s.sys.MagicSock.Get()
	mc.SetNetworkUp(true)
	mc.SetPrivateKey(pk)
	mc.SetDERPMap(&dm)
	l.private = pk
	l.transport = true
	return "0", nil
}
func browserPeers(a []js.Value) (string, error) {
	s, l, e := liveBrowser(a)
	if e != nil || !l.transport {
		return "", fmt.Errorf("transport not configured")
	}
	var req peerCallbackRequest
	if e = json.Unmarshal([]byte(a[1].String()), &req); e != nil {
		return "", e
	}
	secret, e := exact32(a[2])
	if e != nil {
		return "", e
	}
	var psk [32]byte
	copy(psk[:], secret)
	snap, e := decodeCallbacks(req, psk)
	if e != nil {
		return "", e
	}
	if l.callbacks == nil {
		l.callbacks = new(enginecore.PeerCallbacks)
		l.callbacks.Install(&s.sys)
	}
	l.callbacks.Publish(&s.sys, snap, l.mapValue == nil)
	l.mapValue = snap.Map
	return "0", nil
}
func browserReconfig(a []js.Value) (string, error) {
	s, l, e := liveBrowser(a)
	if e != nil || !l.transport || l.mapValue == nil {
		return "", fmt.Errorf("transport map not configured")
	}
	var q struct{ WG, Router []mapPrefix }
	if e = json.Unmarshal([]byte(a[1].String()), &q); e != nil {
		return "", e
	}
	wg, e := decodeMapPrefixes(q.WG)
	if e != nil {
		return "", e
	}
	rt, e := decodeMapPrefixes(q.Router)
	if e != nil {
		return "", e
	}
	if e = s.sys.Engine.Get().Reconfig(&wgcfg.Config{PrivateKey: l.private, Addresses: wg}, &router.Config{LocalAddrs: rt}, &dns.Config{}); e != nil {
		return "", e
	}
	s.sys.NetMon.Get().Start()
	return "0", nil
}
func browserDerpNext(a []js.Value) (string, error) {
	_, l, e := liveBrowser(a)
	if e != nil {
		return "", e
	}
	v, ok := l.derp.Next(time.Duration(a[1].Int()) * time.Millisecond)
	if !ok {
		return "null", nil
	}
	return jsonText(map[string]any{"id": strconv.FormatUint(v.ID, 10), "region": int64(v.Region), "source": v.Source.String(), "packet": hex.EncodeToString(v.Packet)})
}
func browserDerpRespond(a []js.Value) (string, error) {
	_, l, e := liveBrowser(a)
	if e != nil {
		return "", e
	}
	id, e := browserID(a[1])
	if e != nil {
		return "", e
	}
	if !l.derp.Respond(id, a[2].Bool()) {
		return "", fmt.Errorf("DERP event expired")
	}
	return "0", nil
}
func browserDerpSend(a []js.Value) (string, error) {
	s, _, e := liveBrowser(a)
	if e != nil {
		return "", e
	}
	var k key.NodePublic
	if e = k.UnmarshalText([]byte(a[2].String())); e != nil {
		return "", e
	}
	pkt, e := hexBytes(a[3], 65536)
	if e != nil {
		return "", e
	}
	sent, e := s.sys.MagicSock.Get().SendDERPPacketTo(k, tailcfg.DERPRegionID(a[1].Int()), pkt)
	if e != nil {
		return "", e
	}
	if !sent {
		return "", fmt.Errorf("DERP packet not sent")
	}
	return "0", nil
}
func browserHealth(a []js.Value) (string, error) {
	s, _, e := liveBrowser(a)
	if e != nil {
		return "", e
	}
	h := s.sys.HealthTracker.Get()
	if h.GetDERPRegionReceivedTime(tailcfg.DERPRegionID(a[1].Int())).IsZero() {
		return "0", nil
	}
	return "1", nil
}

var browserConns = struct {
	sync.Mutex
	next  uint64
	items map[uint64]net.Conn
}{items: map[uint64]net.Conn{}}

func browserConnRegister(c net.Conn) string {
	browserConns.Lock()
	defer browserConns.Unlock()
	browserConns.next++
	browserConns.items[browserConns.next] = c
	return strconv.FormatUint(browserConns.next, 10)
}
func browserConn(a js.Value) (net.Conn, uint64, error) {
	id, e := browserID(a)
	if e != nil {
		return nil, 0, e
	}
	browserConns.Lock()
	defer browserConns.Unlock()
	c := browserConns.items[id]
	if c == nil {
		return nil, id, fmt.Errorf("connection closed")
	}
	return c, id, nil
}
func browserFlowNext(a []js.Value) (string, error) {
	_, l, e := liveBrowser(a)
	if e != nil {
		return "", e
	}
	r, d, ok := l.flow.Next(time.Duration(a[1].Int()) * time.Millisecond)
	if !ok {
		return "null", nil
	}
	if r != nil {
		return jsonText(map[string]any{"kind": "route", "id": strconv.FormatUint(r.ID, 10), "udp": r.UDP, "port": r.Dst.Port(), "destination": r.Dst.String()})
	}
	if d.UDP {
		d.Conn.Close()
		if d.Release != nil {
			d.Release()
		}
		return "null", nil
	}
	return jsonText(map[string]any{"kind": "delivery", "token": strconv.FormatUint(d.Token, 10), "connection": browserConnRegister(d.Conn)})
}
func browserFlowRespond(a []js.Value) (string, error) {
	_, l, e := liveBrowser(a)
	if e != nil {
		return "", e
	}
	id, e := browserID(a[1])
	if e != nil {
		return "", e
	}
	token, e := browserID(a[2])
	if e != nil {
		return "", e
	}
	if !l.flow.Respond(id, token) {
		return "", fmt.Errorf("flow expired")
	}
	return "0", nil
}
func browserDial(a []js.Value) (string, error) {
	_, l, e := liveBrowser(a)
	if e != nil || l.callbacks == nil {
		return "", fmt.Errorf("peer transport unavailable")
	}
	ip, e := netip.ParseAddr(a[1].String())
	if e != nil {
		return "", e
	}
	peer, ok := l.callbacks.ForIP(ip)
	if !ok || peer.IsSelf {
		return "", fmt.Errorf("unknown peer")
	}
	port := a[2].Int()
	if port < 1 || port > 65535 {
		return "", fmt.Errorf("invalid port")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(a[3].Int())*time.Millisecond)
	defer cancel()
	c, e := l.ns.DialContextTCP(ctx, netip.AddrPortFrom(ip, uint16(port)))
	if e != nil {
		return "", e
	}
	return browserConnRegister(c), nil
}
func browserRead(a []js.Value) (string, error) {
	c, _, e := browserConn(a[0])
	if e != nil {
		return "", e
	}
	size := a[1].Int()
	if size < 1 || size > 65536 {
		return "", fmt.Errorf("invalid read size")
	}
	b := make([]byte, size)
	n, e := c.Read(b)
	status := 0
	if e != nil && e != io.EOF {
		status = 1
	} else if e == io.EOF {
		status = 6
	}
	return jsonText(map[string]any{"data": hex.EncodeToString(b[:n]), "status": status, "error": fmt.Sprint(e)})
}
func browserWrite(a []js.Value) (string, error) {
	c, _, e := browserConn(a[0])
	if e != nil {
		return "", e
	}
	b, e := hexBytes(a[1], 65536)
	if e != nil {
		return "", e
	}
	n, e := c.Write(b)
	if e != nil {
		return "", e
	}
	return strconv.Itoa(n), nil
}
func browserCloseWrite(a []js.Value) (string, error) {
	c, _, e := browserConn(a[0])
	if e != nil {
		return "", e
	}
	if w, ok := c.(interface{ CloseWrite() error }); ok {
		return "0", w.CloseWrite()
	}
	return "", fmt.Errorf("half-close unsupported")
}
func browserCloseConn(a []js.Value) (string, error) {
	c, id, e := browserConn(a[0])
	if e != nil {
		return "0", nil
	}
	browserConns.Lock()
	delete(browserConns.items, id)
	browserConns.Unlock()
	return "0", c.Close()
}
func registerBrowserTransport(o js.Value) {
	for _, r := range []struct {
		name string
		n    int
		f    func([]js.Value) (string, error)
	}{{"engineFilter", 2, browserFilter}, {"engineTransport", 3, browserTransport}, {"enginePeers", 3, browserPeers}, {"engineReconfig", 2, browserReconfig}, {"derpNext", 2, browserDerpNext}, {"derpRespond", 3, browserDerpRespond}, {"derpSend", 4, browserDerpSend}, {"derpHealth", 2, browserHealth}, {"flowNext", 2, browserFlowNext}, {"flowRespond", 3, browserFlowRespond}, {"dialTCP", 4, browserDial}, {"read", 2, browserRead}, {"write", 2, browserWrite}, {"closeWrite", 1, browserCloseWrite}, {"closeConnection", 1, browserCloseConn}} {
		registerAsync(o, r.name, r.n, r.f)
	}
}
