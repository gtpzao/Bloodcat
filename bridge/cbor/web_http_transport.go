// SPDX-License-Identifier: BSD-3-Clause
// Generic bounded HTTP request/reply bridge. Routing policy belongs to Blood.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

type webTransportRequest struct {
	Op      string
	Server  uint64
	Request uint64
	Listen  string
	Root    string
	Files   []string
	Status  int
	File    string
	Headers map[string]string
	UpstreamURL, UpstreamMode string
}
type webIncoming struct {
	id      uint64
	request *http.Request
	reply   chan webTransportRequest
}
type webTransportServer struct {
	listener net.Listener
	server   *http.Server
	root     string
	queue    chan *webIncoming
	done     chan struct{}
	pending  sync.Map
}

var webServers sync.Map
var webID atomic.Uint64

func webOpen(q webTransportRequest) map[string]any {
	root, e := filepath.EvalSymlinks(q.Root)
	if e != nil {
		return webErr("invalid distribution directory")
	}
	root, e = filepath.Abs(root)
	if e != nil {
		return webErr("invalid distribution directory")
	}
	fi, e := os.Stat(root)
	if e != nil || !fi.IsDir() {
		return webErr("invalid distribution directory")
	}
	host, _, e := net.SplitHostPort(q.Listen)
	if e != nil {
		return webErr("invalid listen address")
	}
	ip := net.ParseIP(host)
	if !releaseRuntimeEnabled() && host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return webErr("local listener required")
	}
	ln, e := net.Listen("tcp", q.Listen)
	if e != nil {
		return webErr(e.Error())
	}
	if a, ok := ln.Addr().(*net.TCPAddr); !releaseRuntimeEnabled() && (!ok || !a.IP.IsLoopback()) {
		_ = ln.Close()
		return webErr("local listener required")
	}
	s := &webTransportServer{listener: ln, root: root, queue: make(chan *webIncoming, 64), done: make(chan struct{})}
	mux := http.NewServeMux()
	mux.Handle("/", http.HandlerFunc(s.dispatch))
	s.server = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 64 << 10}
	id := webID.Add(1)
	webServers.Store(id, s)
	go func() { _ = s.server.Serve(ln); close(s.done) }()
	return map[string]any{"server": id, "address": ln.Addr().String()}
}
func webErr(msg string) map[string]any { return map[string]any{"error": msg} }
func (s *webTransportServer) dispatch(w http.ResponseWriter, r *http.Request) {
	id := webID.Add(1)
	p := &webIncoming{id: id, request: r, reply: make(chan webTransportRequest, 1)}
	s.pending.Store(id, p)
	defer s.pending.Delete(id)
	select {
	case s.queue <- p:
	case <-r.Context().Done():
		return
	case <-s.done:
		return
	default:
		http.Error(w, "busy", http.StatusServiceUnavailable)
		return
	}
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	select {
	case q := <-p.reply:
		s.serveReply(w, r, q)
	case <-r.Context().Done():
	case <-timer.C:
		http.Error(w, "request expired", http.StatusGatewayTimeout)
	}
}
func (s *webTransportServer) serveReply(w http.ResponseWriter, r *http.Request, q webTransportRequest) {
	if q.UpstreamURL!=""{webProxy(w,r,q.UpstreamURL,q.UpstreamMode);return}
	for k, v := range q.Headers {
		w.Header().Set(k, v)
	}
	if q.Status != http.StatusOK {
		if q.Status < 400 || q.Status > 599 {
			q.Status = http.StatusInternalServerError
		}
		if q.Status == http.StatusNotFound {
			http.NotFound(w, r)
			return
		}
		http.Error(w, http.StatusText(q.Status), q.Status)
		return
	}
	// Serve a single validated file beneath an explicit root, without exposing a directory.
	if q.File == "" || filepath.Base(q.File) != q.File || strings.ContainsAny(q.File, "/\\") {
		http.NotFound(w, r)
		return
	}
	target, e := filepath.EvalSymlinks(filepath.Join(s.root, q.File))
	if e != nil {
		http.NotFound(w, r)
		return
	}
	rel, e := filepath.Rel(s.root, target)
	if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		http.NotFound(w, r)
		return
	}
	f, e := os.Open(target)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	fi, e := f.Stat()
	if e != nil || !fi.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, q.File, fi.ModTime(), f)
}
func webTransportOp(q webTransportRequest) map[string]any {
	if q.Op == "open" {
		return webOpen(q)
	}
	if q.Op == "stat" {
		return webStat(q)
	}
	v, ok := webServers.Load(q.Server)
	if !ok {
		return webErr("closed server")
	}
	s := v.(*webTransportServer)
	switch q.Op {
	case "next":
		timeout := time.NewTimer(500 * time.Millisecond)
		defer timeout.Stop()
		select {
		case p := <-s.queue:
			if p.request.Context().Err() != nil {
				return map[string]any{"idle": true}
			}
			r := p.request
			return map[string]any{"request": p.id, "method": r.Method, "path": r.URL.Path, "accept_encoding": r.Header.Get("Accept-Encoding"), "tailcat_mode": r.Header.Get("Tailcat-Mode")}
		case <-s.done:
			return webErr("closed server")
		case <-timeout.C:
			return map[string]any{"idle": true}
		}
	case "reply":
		v, ok := s.pending.Load(q.Request)
		if !ok {
			return webErr("closed request")
		}
		p := v.(*webIncoming)
		select {
		case p.reply <- q:
			return map[string]any{"ok": true}
		case <-p.request.Context().Done():
			return webErr("closed request")
		default:
			return webErr("already replied")
		}
	case "close":
		webServers.Delete(q.Server)
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		e := s.server.Shutdown(ctx)
		if errors.Is(e, context.DeadlineExceeded) {
			_ = s.server.Close()
		}
		return map[string]any{"ok": true}
	default:
		return webErr("unknown transport operation")
	}
}

//export bc_web_transport
func bc_web_transport(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if in == nil || out == nil || n > 1<<20 || cap > 1<<20 {
		return -1
	}
	var q webTransportRequest
	if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &q) != nil {
		return -1
	}
	reply, e := json.Marshal(webTransportOp(q))
	if e != nil || len(reply) > int(cap) {
		return -1
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), int(cap)), reply)
	return C.int64_t(len(reply))
}

func webStat(q webTransportRequest) map[string]any {
	root, e := filepath.EvalSymlinks(q.Root)
	if e != nil {
		return webErr("invalid distribution directory")
	}
	root, e = filepath.Abs(root)
	if e != nil {
		return webErr("invalid distribution directory")
	}
	result := map[string]any{}
	if len(q.Files) > 64 {
		return webErr("too many files")
	}
	for _, name := range q.Files {
		if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, "/\\") {
			return webErr("invalid file name")
		}
		t, e := filepath.EvalSymlinks(filepath.Join(root, name))
		if e != nil {
			continue
		}
		rel, e := filepath.Rel(root, t)
		if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		fi, e := os.Stat(t)
		if e == nil && fi.Mode().IsRegular() {
			result[name] = fi.Size()
		}
	}
	return map[string]any{"sizes": result}
}
func webProxy(w http.ResponseWriter,r *http.Request,upstream,mode string){
 u,e:=url.Parse(upstream);if e!=nil||u.Host==""||(u.Scheme!="http"&&u.Scheme!="https"){http.Error(w,"invalid upstream URL",http.StatusInternalServerError);return}
 if !releaseRuntimeEnabled()&&u.Hostname()!="127.0.0.1"&&u.Hostname()!="localhost"{http.Error(w,"isolated upstream required",http.StatusForbidden);return}
 req,e:=http.NewRequestWithContext(r.Context(),http.MethodGet,upstream,nil);if e!=nil{http.Error(w,e.Error(),http.StatusInternalServerError);return};req.Header.Set("Tailcat-Mode",mode)
 client:=&http.Client{Timeout:10*time.Second,CheckRedirect:func(req *http.Request,via []*http.Request)error{if len(via)>=10{return errors.New("redirect limit")};if !releaseRuntimeEnabled()&&req.URL.Hostname()!="127.0.0.1"&&req.URL.Hostname()!="localhost"{return errors.New("isolated upstream required")};return nil}}
 res,e:=client.Do(req);if e!=nil{http.Error(w,e.Error(),http.StatusBadGateway);return};defer res.Body.Close();w.Header().Set("Content-Type","application/json");w.WriteHeader(res.StatusCode);_,_=io.Copy(w,res.Body)
}