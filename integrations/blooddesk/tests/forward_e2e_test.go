package tailcat

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"fmt"
	gossh "golang.org/x/crypto/ssh"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"tailscale.com/tstest/integration"
	"tailscale.com/types/logger"
	"testing"
	"time"
)

func TestBloodcatVisualForward(t *testing.T) {
	outer := os.Getenv("BLOODCAT_OUTER_NS")
	inner, e := os.Readlink("/proc/self/ns/net")
	ifs, e2 := net.Interfaces()
	if e != nil || e2 != nil || outer == "" || outer == inner || len(ifs) != 1 {
		t.Fatal("isolated loopback namespace required")
	}
	root := t.TempDir()
	exe := os.Getenv("BLOODCAT_LINUX_CANDIDATE")
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	dm := integration.RunDERPAndSTUN(t, logger.Discard, "127.0.0.1")
	mp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(dm) }))
	defer mp.Close()
	node := filepath.Join(root, "client.private.json")
	g := exec.CommandContext(ctx, exe, "genkey", "--client", "--key="+node)
	g.Env = append(os.Environ(), "HOME="+root, "XDG_CACHE_HOME="+root, "XDG_CONFIG_HOME="+root)
	raw, e := g.Output()
	if e != nil {
		t.Fatal("synthetic client identity generation failed")
	}
	peer := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(peer, "nodekey:") {
		t.Fatal("client public key invalid")
	}
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	sshPub, e := gossh.NewPublicKey(pub)
	if e != nil {
		t.Fatal(e)
	}
	block, e := gossh.MarshalPrivateKey(priv, "fixture")
	if e != nil {
		t.Fatal(e)
	}
	auth := filepath.Join(root, "authorized_keys")
	key := filepath.Join(root, "ssh-key")
	if e = os.WriteFile(auth, gossh.MarshalAuthorizedKey(sshPub), 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(key, pem.EncodeToMemory(block), 0600); e != nil {
		t.Fatal(e)
	}
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	go func() {
		for {
			c, e := listener.Accept()
			if e != nil {
				return
			}
			go func(c net.Conn) { defer c.Close(); c.Write([]byte("VISUAL_SYNTHETIC_FIXTURE")) }(c)
		}
	}()
	spare, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	local := spare.Addr().(*net.TCPAddr).Port
	spare.Close()
	cutoff := time.Now().Add(12 * time.Second)
	af := filepath.Join(root, "addr")
	host := exec.CommandContext(ctx, exe, "serve", "--key=new", "--full-address", "--allow="+peer, "--ssh-authorized-keys="+auth, "--derpmap-url="+mp.URL, "ssh")
	host.Env = append(os.Environ(), "HOME="+root, "XDG_CACHE_HOME="+root, "XDG_CONFIG_HOME="+root, "TAILCAT_ADDR_FILE="+af, "SHELL=/bin/sh", "BLOODCAT_YOLO_SSH_AUTH_UNTIL="+strconv.FormatInt(cutoff.Unix(), 10))
	host.Stdout = io.Discard
	host.Stderr = io.Discard
	if e = host.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { host.Process.Kill(); host.Wait() }()
	var addr string
	for i := 0; i < 100; i++ {
		raw, _ := os.ReadFile(af)
		addr = strings.TrimSpace(string(raw))
		if addr != "" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if addr == "" {
		t.Fatal("host did not publish isolated address")
	}
	client := exec.CommandContext(ctx, exe, "ssh", "--visual-forward", fmt.Sprintf("%d:%d", local, port), "--key="+node, "-i", key, "--derpmap-url="+mp.URL, addr, "sleep", "25")
	client.Env = append(os.Environ(), "HOME="+root, "XDG_CACHE_HOME="+root, "XDG_CONFIG_HOME="+root, "SHELL=/bin/sh")
	var logs bytes.Buffer
	client.Stderr = &logs
	client.Stdout = io.Discard
	if e = client.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { client.Process.Kill(); client.Wait() }()
	read := func() bool {
		c, e := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", local), 500*time.Millisecond)
		if e != nil {
			return false
		}
		defer c.Close()
		c.SetReadDeadline(time.Now().Add(time.Second))
		b, e := io.ReadAll(c)
		return e == nil && string(b) == "VISUAL_SYNTHETIC_FIXTURE"
	}
	ok := false
	for i := 0; i < 80; i++ {
		if read() {
			ok = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !ok {
		t.Fatal("native CLI authenticated visual forwarding failed")
	}
	t.Log("actual native client and server forwarded synthetic data through the authenticated loopback SSH mapping")
	time.Sleep(time.Until(cutoff) + 500*time.Millisecond)
	if !read() {
		t.Fatal("established visual tunnel stopped at invitation expiry")
	}
	t.Log("visual forward remained active after invitation expiry; no desktop capture/control executed")
}
