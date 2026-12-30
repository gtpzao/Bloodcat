//go:build linux

package enginecore

import (
	"encoding/json"
	"go4.org/mem"
	"os"
	"os/exec"
	"path/filepath"
	"tailscale.com/tstest/integration"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
	"testing"
)

func TestBloodBackendPeerCallbacksIsolated(t *testing.T) {
	assertLoopbackOnly(t)
	candidate := os.Getenv("BLOODCAT_LINUX_CANDIDATE")
	if candidate == "" {
		t.Fatal("candidate required")
	}
	dm := integration.RunDERPAndSTUN(t, logger.Discard, "127.0.0.1")
	var own, peer, disco, psk [32]byte
	for i := 0; i < 32; i++ {
		own[i] = 19
		peer[i] = 21
		disco[i] = 22
		psk[i] = 23
	}
	pub := key.NodePublicFromRaw32(mem.B(peer[:])).String()
	ops := []map[string]any{}
	for _, c := range []struct {
		op    string
		allow bool
	}{{"meow", false}, {"meow", true}, {"meow", false}, {"disconnect", false}, {"disconnect", true}, {"meow", false}} {
		ops = append(ops, map[string]any{"op": c.op, "key": pub, "disco": disco, "allowed": c.allow})
	}
	q := map[string]any{"key": own, "psk": psk, "derp": dm, "region": 1, "hybrid": true, "ops": ops}
	raw, e := json.Marshal(q)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "input.jsonl")
	if e := os.WriteFile(path, append(raw, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
	out, e := exec.CommandContext(t.Context(), candidate, path, "--isolated-backend-peers").Output()
	if e != nil {
		t.Fatalf("Blood backend failed: %v", e)
	}
	var got struct {
		Error  string
		Closed bool
		Rows   []struct {
			Accepted bool
			Lookup   struct {
				Config     json.RawMessage
				Hybrid     bool
				PSKEqual   bool   `json:"psk_equal"`
				PacketPeer string `json:"packet_peer"`
				PeerForIP  string `json:"peer_for_ip"`
			}
		}
	}
	if e := json.Unmarshal(out, &got); e != nil {
		t.Fatal(e)
	}
	if got.Error != "" || !got.Closed || len(got.Rows) != 6 {
		t.Fatalf("bad result %+v", got)
	}
	accepted := []bool{false, true, true, true, false, false}
	known := []bool{false, true, true, false, false, false}
	for i, row := range got.Rows {
		if row.Accepted != accepted[i] {
			t.Fatalf("accepted row %d=%v", i, row.Accepted)
		}
		if known[i] {
			if row.Lookup.PacketPeer != pub || row.Lookup.PeerForIP != pub || !row.Lookup.Hybrid || !row.Lookup.PSKEqual || string(row.Lookup.Config) == "null" {
				t.Fatalf("known row %d config missing: %+v", i, row.Lookup)
			}
		} else {
			if row.Lookup.PacketPeer != "" || row.Lookup.PeerForIP != "" || string(row.Lookup.Config) != "null" {
				t.Fatalf("denied row %d lookup leaked", i)
			}
		}
	}
	t.Log("6 live callback transitions, denied/duplicate/disconnect semantics, backend closed")
}
