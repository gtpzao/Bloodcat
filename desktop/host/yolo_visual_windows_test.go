//go:build windows

package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestYoloVisualGrantValidation(t *testing.T) {
	for _, v := range []*yoloVisual{{Port: 21118, PIN: "123456"}, {Port: 1023, PIN: "123456"}, {Port: 21118, PIN: "12345"}, {Port: 21118, PIN: "12;456"}} {
		want := v.Port >= 1024 && v.PIN == "123456"
		if validVisual(v) != want {
			t.Fatalf("unexpected grant validation for synthetic fixture")
		}
	}
	if visualForwardSpec(55001, 21118) != "55001:21118" {
		t.Fatal("wrong loopback forwarding spec")
	}
}
func TestYoloVisualCompanionHash(t *testing.T) {
	p := filepath.Join(t.TempDir(), "synthetic")
	b := []byte("synthetic file fixture, not executable")
	if e := os.WriteFile(p, b, 0600); e != nil {
		t.Fatal(e)
	}
	want := fmt.Sprintf("%x", sha256.Sum256(b))
	if e := verifyVisualFile(p, want); e != nil {
		t.Fatal(e)
	}
	if e := verifyVisualFile(p, "bad"); e == nil {
		t.Fatal("unconfigured companion accepted")
	}
	if e := os.WriteFile(p, []byte("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := verifyVisualFile(p, want); e == nil {
		t.Fatal("mismatched companion accepted")
	}
}

func TestYoloVisualProcessFixture(t *testing.T) {
	if os.Getenv("BLOODCAT_SYNTHETIC_VISUAL_CHILD") != "1" {
		return
	}
	time.Sleep(20 * time.Second)
}

func TestYoloVisualStopsWithJob(t *testing.T) {
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	fixture := func() *exec.Cmd {
		c := exec.Command(exe, "-test.run=^TestYoloVisualProcessFixture$")
		c.Env = append(os.Environ(), "BLOODCAT_SYNTHETIC_VISUAL_CHILD=1")
		return c
	}
	first := fixture()
	if e = first.Start(); e != nil {
		t.Fatal(e)
	}
	job, e := openJob(first)
	if e != nil {
		_ = first.Process.Kill()
		_ = first.Wait()
		t.Fatal(e)
	}
	r := &runner{job: job}
	defer r.cleanup()
	childDone, e := r.attachVisualChild(fixture())
	if e != nil {
		t.Fatal(e)
	}
	firstDone := make(chan error, 1)
	go func() { firstDone <- first.Wait() }()
	r.cleanup()
	select {
	case <-childDone:
	case <-time.After(5 * time.Second):
		t.Fatal("visual child survived closing session job")
	}
	select {
	case <-firstDone:
	case <-time.After(5 * time.Second):
		t.Fatal("primary child survived closing session job")
	}
}
