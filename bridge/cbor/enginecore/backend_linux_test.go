//go:build linux

package enginecore

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"tailscale.com/tstest/integration"
	"tailscale.com/types/logger"
	"testing"
)

func TestBloodBackendStartIsolated(t *testing.T) {
	assertLoopbackOnly(t)
	candidate := os.Getenv("BLOODCAT_LINUX_CANDIDATE")
	if candidate == "" {
		t.Fatal("Blood candidate required")
	}
	dm := integration.RunDERPAndSTUN(t, logger.Discard, "127.0.0.1")
	var in bytes.Buffer
	enc := json.NewEncoder(&in)
	for i := 1; i <= 3; i++ {
		var key [32]byte
		for j := range key {
			key[j] = byte(i + 16)
		}
		if err := enc.Encode(map[string]any{"key": key, "derp": dm, "region": 1}); err != nil {
			t.Fatal(err)
		}
	}
	// Wrong relay must be rejected before any network use.
	var key [32]byte
	key[0] = 23
	if err := enc.Encode(map[string]any{"key": key, "derp": map[string]any{"Regions": map[string]any{"1": map[string]any{"RegionID": 1, "Nodes": []map[string]any{{"HostName": "192.0.2.1", "IPv4": "192.0.2.1", "IPv6": "none", "STUNTestIP": "192.0.2.1", "DERPPort": 443, "STUNPort": 3478}}}}}, "region": 1}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "input.jsonl")
	if err := os.WriteFile(path, in.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	raw, err := exec.CommandContext(t.Context(), candidate, path, "--isolated-backend").Output()
	if err != nil {
		t.Fatalf("native Blood backend failed: %v", err)
	}
	rows := bytes.Split(bytes.TrimSpace(raw), []byte("\n"))
	if len(rows) != 4 {
		t.Fatalf("unexpected rows %d", len(rows))
	}
	for i, row := range rows {
		var q struct {
			Error  string
			Closed bool
		}
		if err := json.Unmarshal(row, &q); err != nil {
			t.Fatal(err)
		}
		want := ""
		if i == 3 {
			want = "transport"
		}
		if q.Error != want || !q.Closed {
			t.Fatalf("row %d %+v want %q", i, q, want)
		}
	}
	t.Log("3 Blood backends configured, 1 non-loopback DERP rejected, all closed")
}
