// SPDX-License-Identifier: BSD-3-Clause
package main

import (
	"tailscale.com/tailcfg"
	"testing"
)

func TestLoopbackDERPEncodedAddrGuard(t *testing.T) {
	node := &tailcfg.DERPNode{HostName: "127.0.0.1", IPv4: "127.0.0.1", IPv6: "none", DERPPort: 12345, STUNPort: 12346}
	dm := &tailcfg.DERPMap{Regions: map[tailcfg.DERPRegionID]*tailcfg.DERPRegion{1: {RegionID: 1, Nodes: []*tailcfg.DERPNode{node}}}}
	if !loopbackDERP(dm) {
		t.Fatal("encoded loopback Addr without STUNTestIP rejected")
	}
	node.STUNTestIP = "127.0.0.1"
	if !loopbackDERP(dm) {
		t.Fatal("original local test map rejected")
	}
	node.STUNTestIP = "192.0.2.1"
	if loopbackDERP(dm) {
		t.Fatal("non-local STUN override accepted")
	}
	node.STUNTestIP = ""
	node.HostName = "example.invalid"
	if loopbackDERP(dm) {
		t.Fatal("non-local hostname accepted")
	}
	node.HostName = "127.0.0.1"
	node.IPv4 = "192.0.2.1"
	if loopbackDERP(dm) {
		t.Fatal("non-local IPv4 accepted")
	}
	node.IPv4 = "127.0.0.1"
	node.IPv6 = "2001:db8::1"
	if loopbackDERP(dm) {
		t.Fatal("non-local IPv6 accepted")
	}
	node.IPv6 = "none"
	node.STUNPort = 0
	if loopbackDERP(dm) {
		t.Fatal("invalid STUN port accepted")
	}
}
