//go:build windows

package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"golang.org/x/crypto/ssh"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestYoloInvitationValidation(t *testing.T) {
	_, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	block, e := ssh.MarshalPrivateKey(priv, "synthetic")
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	node, e := json.Marshal(map[string]any{"Private": "privkey:" + strings.Repeat("a", 64), "Public": map[string]string{"ServerPublic": "nodekey:" + strings.Repeat("b", 64)}})
	if e != nil {
		t.Fatal(e)
	}
	v := &yoloInvitation{Version: 1, Expires: now.Add(time.Minute).Unix(), Address: "tcSyntheticFixture", ClientKey: node, SSHKey: pem.EncodeToMemory(block)}
	code, e := encodeYolo(v)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.HasPrefix(code, invitePrefix) {
		t.Fatal("wrong prefix")
	}
	result, e := decodeYolo(code, now)
	if e != nil || result.Address != v.Address {
		t.Fatalf("valid synthetic invitation rejected: %v", e)
	}
	v.Visual = &yoloVisual{Port: 21118, PIN: "123456"}
	visualCode, err := encodeYolo(v)
	if err != nil {
		t.Fatal(err)
	}
	result, err = decodeYolo(visualCode, now)
	if err != nil || result.Visual == nil || result.Visual.Port != 21118 {
		t.Fatal("valid visual grant rejected")
	}
	v.Visual = &yoloVisual{Port: 22, PIN: "123456"}
	visualCode, _ = encodeYolo(v)
	if _, err = decodeYolo(visualCode, now); err == nil {
		t.Fatal("invalid visual grant accepted")
	}
	v.Visual = nil
	if _, e = decodeYolo(code, now.Add(2*time.Minute)); e == nil {
		t.Fatal("expired invitation accepted")
	}
	if _, e = decodeYolo("YOLO1.bad!", now); e == nil {
		t.Fatal("malformed invite accepted")
	}
	v.Expires = now.Add(24 * time.Hour).Unix()
	code, _ = encodeYolo(v)
	if _, e = decodeYolo(code, now); e == nil {
		t.Fatal("unbounded expiry accepted")
	}
	v.Expires = now.Add(time.Minute).Unix()
	v.Address = "tcABC --flag"
	if _, e = encodeYolo(v); e == nil {
		t.Fatal("injected argument accepted")
	}
	v.Address = "tcABC"
	v.SSHKey = []byte("not key")
	code, _ = encodeYolo(v)
	if _, e = decodeYolo(code, now); e == nil {
		t.Fatal("invalid SSH key accepted")
	}
}
func TestYoloPrivateDirectory(t *testing.T) {
	root, e := privateYoloDir()
	if e != nil {
		t.Fatal(e)
	}
	defer os.Remove(root)
	f := filepath.Join(root, "client-ssh.key")
	if e = os.WriteFile(f, []byte("synthetic"), 0600); e != nil {
		t.Fatal(e)
	}
	removeYoloFiles(root)
	if _, e = os.Stat(f); !os.IsNotExist(e) {
		t.Fatal("credential not cleaned")
	}
}

func TestYoloExpiredInvitationKeepsSession(t *testing.T) {
	r := &runner{addr: "synthetic", yolo: &yoloState{mode: "host", deadline: time.Now().Add(-time.Second)}}
	p := r.poll()
	if p["running"] != true || p["invite_expired"] != true || p["address"] != "" {
		t.Fatalf("unexpected expired invite state")
	}
}
