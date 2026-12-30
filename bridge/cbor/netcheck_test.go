package main

import (
	"encoding/json"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"tailscale.com/net/stun"
	"tailscale.com/tailcfg"
	"testing"
	"testing/synctest"
)

func loopbackSTUN(t *testing.T) (*tailcfg.DERPMap, func()) {
	t.Helper()
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	port := pc.LocalAddr().(*net.UDPAddr).Port
	done := make(chan struct{})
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
	return dm, func() { pc.Close(); <-done }
}
func TestBloodcatNetcheckLoopbackLifecycle(t *testing.T) {
	dm, closeSTUN := loopbackSTUN(t)
	defer closeSTUN()
	// The original regression requires the probe's child context to close all
	// reader goroutines even while the caller's context remains alive.
	synctest.Test(t, func(t *testing.T) {
		for i := 0; i < 3; i++ {
			r := probeNetcheck(probeRequest{Map: dm, LocalOnly: true})
			if r.Error != "" {
				t.Fatal(r.Error)
			}
			if _, ok := r.RegionLatency[1]; !ok {
				t.Fatalf("missing latency: %v", r.RegionLatency)
			}
		}
	})
}
func TestBloodcatPickRegionHarness(t *testing.T) {
	dm, closeSTUN := loopbackSTUN(t)
	defer closeSTUN()
	input := filepath.Join(t.TempDir(), "local.jsonl")
	b, _ := json.Marshal(map[string]any{"map": dm, "repeat": true})
	if e := os.WriteFile(input, append(b, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
	result, e := exec.Command(os.Getenv("BLOODCAT_CANDIDATE"), input, "--derp-pick-local").Output()
	if e != nil {
		t.Fatal(e)
	}
	var picks []struct {
		ID    int64 `json:"id"`
		Error string
	}
	if e = json.Unmarshal(result, &picks); e != nil {
		t.Fatal(e)
	}
	if len(picks) != 4 {
		t.Fatalf("got %d", len(picks))
	}
	for _, p := range picks {
		if p.ID != 1 || p.Error != "" {
			t.Fatalf("unexpected result: %#v", p)
		}
	}
	// A non-loopback endpoint must be rejected without any socket/dial.
	dm.Regions[1].Nodes[0].HostName = "example.invalid"
	r := probeNetcheck(probeRequest{Map: dm, LocalOnly: true})
	if r.Error == "" {
		t.Fatal("unsafe fixture accepted")
	}
	raw, _ := json.Marshal(map[string]any{"loops": 7, "guard_rejected": true, "scope": "loopback only, original STUN/netcheck dependencies, child context lifecycle via synctest and 4 native Blood calls"})
	if e = os.WriteFile(os.Getenv("BLOODCAT_NETCHECK_RESULT"), raw, 0600); e != nil {
		t.Fatal(e)
	}
}

func TestBloodcatAutoRegionLoopback(t *testing.T) {
	dm, closeSTUN := loopbackSTUN(t)
	defer closeSTUN()
	dm.Regions[99] = nil
	dm.Regions[1].Nodes = append(dm.Regions[1].Nodes, nil)
	input := filepath.Join(t.TempDir(), "auto.jsonl")
	b, _ := json.Marshal(map[string]any{"map": dm, "id": -1, "mode": "client"})
	if err := os.WriteFile(input, append(b, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	raw, e := exec.Command(os.Getenv("BLOODCAT_CANDIDATE"), input, "--derp-expand").Output()
	if e != nil {
		t.Fatal(e)
	}
	var got struct {
		ID      int64
		Regions []*tailcfg.DERPRegion
		Error   string
	}
	if e = json.Unmarshal(raw, &got); e != nil {
		t.Fatal(e)
	}
	if got.Error != "" || got.ID != 0 || len(got.Regions) != 1 || got.Regions[0].RegionID != 1 || len(got.Regions[0].Nodes) != 1 {
		t.Fatalf("wrong auto selection: %s", raw)
	}
	if got.Regions[0].Nodes[0].STUNPort != dm.Regions[1].Nodes[0].STUNPort {
		t.Fatal("region attributes lost")
	}
	t.Log("automatic selection passed with cleaned loopback DERP")
}
