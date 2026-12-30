// Isolated test fixture only. Uses the original pinned STUN dependency.
// Exit on stdin EOF; no public listeners or outbound traffic.
package main

import (
	"encoding/json"
	"io"
	"net"
	"net/netip"
	"os"
	"tailscale.com/net/stun"
	"tailscale.com/tailcfg"
)

func main() {
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		panic(err)
	}
	done := make(chan struct{})
	defer func() { pc.Close(); <-done }()
	port := pc.LocalAddr().(*net.UDPAddr).Port
	go func() {
		defer close(done)
		buf := make([]byte, 65536)
		for {
			n, src, e := pc.ReadFromUDPAddrPort(buf)
			if e != nil {
				return
			}
			tx, e := stun.ParseBindingRequest(buf[:n])
			if e != nil {
				continue
			}
			src = netip.AddrPortFrom(src.Addr().Unmap(), src.Port())
			pc.WriteToUDPAddrPort(stun.Response(tx, src), src)
		}
	}()
	dm := &tailcfg.DERPMap{Regions: map[tailcfg.DERPRegionID]*tailcfg.DERPRegion{1: {RegionID: 1, RegionCode: "test", Nodes: []*tailcfg.DERPNode{{Name: "t1", RegionID: 1, HostName: "127.0.0.1", IPv4: "127.0.0.1", IPv6: "none", STUNTestIP: "127.0.0.1", STUNPort: port}}}}}
	if err := json.NewEncoder(os.Stdout).Encode(dm); err != nil {
		panic(err)
	}
	io.Copy(io.Discard, os.Stdin)
}
