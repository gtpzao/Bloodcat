// SPDX-License-Identifier: BSD-3-Clause
// Generic rooted SFTP dependency adapter. All request authorization belongs to Blood.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/pkg/sftp"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unsafe"
)

type rootedRequest struct {
	ID                                               uint64
	Method, Path, Target, Now                        string
	Read, Write, Append, Create, Truncate, Exclusive bool
	AttrValid, Permissions, Times, Size              bool
	Mode, Atime, Mtime                               uint32
	Length                                           uint64
	reply                                            chan rootedPlan
}
type rootedPlan struct {
	ID                                                                                        uint64
	Status, Action, Path, Target                                                              string
	Read, Write, Append, Create, Truncate, Exclusive, Permissions, Times, Size, DirectoryOnly bool
	Mode, Atime, Mtime                                                                        uint32
	Length                                                                                    uint64
}
type rootReply struct {
	err  error
	file *os.File
	list []os.FileInfo
	text string
}
type rootSFTPBridge struct {
	root     *os.Root
	conn     io.ReadWriteCloser
	requests chan *rootedRequest
	cancel   context.CancelFunc
	ctx      context.Context
	done     chan struct{}
	mu       sync.Mutex
	seq      uint64
	pending  map[uint64]*rootedRequest
	result   error
}

var rootSFTPRegistry = struct {
	sync.Mutex
	next     uint64
	sessions map[uint64]*rootSFTPBridge
}{sessions: map[uint64]*rootSFTPBridge{}}

func getRootSFTP(id uint64) *rootSFTPBridge {
	rootSFTPRegistry.Lock()
	defer rootSFTPRegistry.Unlock()
	return rootSFTPRegistry.sessions[id]
}
func rootSFTPStatus(s string) error {
	switch s {
	case "allowed":
		return nil
	case "denied":
		return sftp.ErrSSHFxPermissionDenied
	case "not_found":
		return sftp.ErrSSHFxNoSuchFile
	case "bad_message":
		return sftp.ErrSSHFxBadMessage
	case "unsupported":
		return sftp.ErrSSHFxOpUnsupported
	}
	return sftp.ErrSSHFxFailure
}
func (h *rootSFTPBridge) request(r *sftp.Request, method string) (rootedPlan, error) {
	return h.requestWithTarget(r, method, r.Target)
}

func (h *rootSFTPBridge) requestWithTarget(r *sftp.Request, method, target string) (rootedPlan, error) {
	q := &rootedRequest{Method: method, Path: r.Filepath, Target: target, Now: time.Now().UTC().Format("20060102150405"), reply: make(chan rootedPlan, 1)}
	f := r.Pflags()
	q.Read, q.Write, q.Append, q.Create, q.Truncate, q.Exclusive = f.Read, f.Write, f.Append, f.Creat, f.Trunc, f.Excl
	attrs := r.AttrFlags()
	q.Permissions, q.Times, q.Size = attrs.Permissions, attrs.Acmodtime, attrs.Size
	if a := r.Attributes(); a != nil {
		q.AttrValid = true
		q.Mode, q.Atime, q.Mtime, q.Length = a.Mode, a.Atime, a.Mtime, a.Size
	}
	h.mu.Lock()
	h.seq++
	q.ID = h.seq
	h.pending[q.ID] = q
	h.mu.Unlock()
	defer func() { h.mu.Lock(); delete(h.pending, q.ID); h.mu.Unlock() }()
	select {
	case h.requests <- q:
	case <-h.ctx.Done():
		return rootedPlan{}, io.EOF
	}
	select {
	case p := <-q.reply:
		return p, rootSFTPStatus(p.Status)
	case <-h.ctx.Done():
		return rootedPlan{}, io.EOF
	}
}
func (h *rootSFTPBridge) apply(p rootedPlan) rootReply {
	r := rootReply{}
	switch p.Action {
	case "open":
		flags := os.O_RDONLY
		if p.Write {
			flags = os.O_WRONLY
			if p.Read {
				flags = os.O_RDWR
			}
		}
		if p.Append {
			flags |= os.O_APPEND
		}
		if p.Create {
			flags |= os.O_CREATE
		}
		if p.Truncate {
			flags |= os.O_TRUNC
		}
		if p.Exclusive {
			flags |= os.O_EXCL
		}
		r.file, r.err = h.root.OpenFile(p.Path, flags, 0644)
	case "stat", "lstat":
		var f os.FileInfo
		if p.Action == "stat" {
			f, r.err = h.root.Stat(p.Path)
		} else {
			f, r.err = h.root.Lstat(p.Path)
		}
		if p.DirectoryOnly && (r.err != nil || !f.IsDir()) {
			r.err = sftp.ErrSSHFxNoSuchFile
		}
		if r.err == nil {
			r.list = []os.FileInfo{f}
		}
	case "list":
		f, e := h.root.Open(p.Path)
		if e != nil {
			r.err = e
			break
		}
		r.list, r.err = f.Readdir(0)
		_ = f.Close()
	case "readlink":
		r.text, r.err = h.root.Readlink(p.Path)
	case "mkdir":
		r.err = h.root.Mkdir(p.Path, 0755)
	case "rename":
		r.err = h.root.Rename(p.Path, p.Target)
	case "remove":
		r.err = h.root.Remove(p.Path)
	case "link":
		r.err = h.root.Link(p.Path, p.Target)
	case "symlink":
		r.err = h.root.Symlink(p.Path, p.Target)
	case "setstat":
		if p.Permissions {
			r.err = h.root.Chmod(p.Path, os.FileMode(p.Mode).Perm())
		}
		if r.err == nil && p.Times {
			r.err = h.root.Chtimes(p.Path, time.Unix(int64(p.Atime), 0), time.Unix(int64(p.Mtime), 0))
		}
		if r.err == nil && p.Size {
			f, e := h.root.OpenFile(p.Path, os.O_WRONLY, 0)
			if e != nil {
				r.err = e
				break
			}
			r.err = f.Truncate(int64(p.Length))
			_ = f.Close()
		}
	default:
		r.err = sftp.ErrSSHFxOpUnsupported
	}
	return r
}

// Report operations that create paths back to Blood; only Blood records ownership and selects retry paths.
func (h *rootSFTPBridge) execute(r *sftp.Request, method string) (rootReply, error) {
	p, e := h.request(r, method)
	if e != nil {
		return rootReply{}, e
	}
	reply := h.apply(p)
	if p.Action == "open" && p.Exclusive && errors.Is(reply.err, os.ErrExist) {
		retry, err := h.request(r, "OpenExists")
		if err == nil {
			p = retry
			reply = h.apply(p)
		}
	}
	if reply.err == nil && (p.Action == "mkdir" || (p.Action == "open" && p.Create && p.Exclusive)) {
		_, _ = h.requestWithTarget(r, "Created", p.Path)
	}
	return reply, reply.err
}
func (h *rootSFTPBridge) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	result, e := h.execute(r, "Get")
	return result.file, e
}
func (h *rootSFTPBridge) Filewrite(r *sftp.Request) (io.WriterAt, error) {
	result, e := h.execute(r, "Put")
	return result.file, e
}
func (h *rootSFTPBridge) Filecmd(r *sftp.Request) error { _, e := h.execute(r, r.Method); return e }

type bridgeLister []os.FileInfo

func (l bridgeLister) ListAt(dst []os.FileInfo, off int64) (int, error) {
	if off < 0 || off >= int64(len(l)) {
		return 0, io.EOF
	}
	n := copy(dst, l[off:])
	if n < len(dst) {
		return n, io.EOF
	}
	return n, nil
}
func (h *rootSFTPBridge) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	result, e := h.execute(r, r.Method)
	return bridgeLister(result.list), e
}
func (h *rootSFTPBridge) Lstat(r *sftp.Request) (sftp.ListerAt, error) {
	result, e := h.execute(r, "Lstat")
	return bridgeLister(result.list), e
}
func (h *rootSFTPBridge) Readlink(path string) (string, error) {
	result, e := h.execute(&sftp.Request{Filepath: path}, "Readlink")
	return result.text, e
}
func rootedFixturePath(path string) (string, error) {
	if releaseRuntimeEnabled() {
		if path == "" {
			return "", fmt.Errorf("file root required")
		}
		abs, e := filepath.Abs(path)
		if e != nil {
			return "", e
		}
		abs, e = filepath.EvalSymlinks(abs)
		if e != nil {
			return "", e
		}
		st, e := os.Stat(abs)
		if e != nil || !st.IsDir() {
			return "", fmt.Errorf("file root is not a directory")
		}
		return abs, nil
	}
	base := os.Getenv("BLOODCAT_TEST_FILE_ROOT")
	if base == "" || !filepath.IsAbs(base) || !filepath.IsAbs(path) {
		return "", fmt.Errorf("isolated file fixture required")
	}
	base, e := filepath.EvalSymlinks(base)
	if e != nil {
		return "", e
	}
	path, e = filepath.EvalSymlinks(path)
	if e != nil {
		return "", e
	}
	rel, e := filepath.Rel(base, path)
	if e != nil || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("isolated file root required")
	}
	return path, nil
}

//export bc_root_sftp_start
func bc_root_sftp_start(id C.uint64_t, in *C.uint8_t, n C.uint64_t) C.uint64_t {
	if !runtimeEngineContext() || in == nil || n == 0 || n > 4096 {
		return 0
	}
	c := connLookup(uint64(id))
	if c == nil {
		return 0
	}
	path, e := rootedFixturePath(string(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n))))
	if e != nil {
		return 0
	}
	return C.uint64_t(startRootSFTP(c, path, nil))
}

//export bc_root_sftp_start_session
func bc_root_sftp_start_session(id C.uint64_t, in *C.uint8_t, n C.uint64_t) C.uint64_t {
	if !runtimeEngineContext() || in == nil || n == 0 || n > 4096 {
		return 0
	}
	s := getSSHSession(uint64(id))
	if s == nil {
		return 0
	}
	path, e := rootedFixturePath(string(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n))))
	if e != nil {
		return 0
	}
	return C.uint64_t(startRootSFTP(s.session, path, func(code int) { finishSSHSession(uint64(id), code, "") }))
}
func startRootSFTP(c io.ReadWriteCloser, path string, exit func(int)) uint64 {
	root, e := os.OpenRoot(path)
	if e != nil {
		return 0
	}
	ctx, cancel := context.WithCancel(context.Background())
	h := &rootSFTPBridge{root: root, conn: c, requests: make(chan *rootedRequest, 64), ctx: ctx, cancel: cancel, done: make(chan struct{}), pending: map[uint64]*rootedRequest{}}
	srv := sftp.NewRequestServer(c, sftp.Handlers{FileGet: h, FilePut: h, FileCmd: h, FileList: h})
	rootSFTPRegistry.Lock()
	rootSFTPRegistry.next++
	handle := rootSFTPRegistry.next
	rootSFTPRegistry.sessions[handle] = h
	rootSFTPRegistry.Unlock()
	go func() {
		defer close(h.done)
		defer root.Close()
		defer srv.Close()
		e := srv.Serve()
		if exit != nil {
			code := 0
			if e != nil && !errors.Is(e, io.EOF) {
				code = 1
			}
			exit(code)
		}
		h.mu.Lock()
		h.result = e
		h.mu.Unlock()
		h.cancel()
	}()
	return handle
}

//export bc_root_sftp_next
func bc_root_sftp_next(id C.uint64_t, out *C.uint8_t, cap C.uint64_t, ms C.int32_t) C.int64_t {
	h := getRootSFTP(uint64(id))
	if h == nil || out == nil || cap < 512 || cap > maxInput || ms < 1 || ms > 500 {
		return -1
	}
	timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer timer.Stop()
	select {
	case q := <-h.requests:
		b, e := json.Marshal(q)
		if e != nil || uint64(len(b)) > uint64(cap) {
			return -2
		}
		copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(b)), b)
		return C.int64_t(len(b))
	case <-timer.C:
		return 0
	case <-h.ctx.Done():
		return -1
	}
}

//export bc_root_sftp_respond
func bc_root_sftp_respond(id C.uint64_t, in *C.uint8_t, n C.uint64_t) C.int32_t {
	h := getRootSFTP(uint64(id))
	if h == nil || in == nil || n == 0 || n > 65536 {
		return -1
	}
	var p rootedPlan
	if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &p) != nil {
		return -1
	}
	h.mu.Lock()
	q := h.pending[p.ID]
	h.mu.Unlock()
	if q == nil {
		return -1
	}
	select {
	case q.reply <- p:
		return 0
	default:
		return -1
	}
}

//export bc_root_sftp_close
func bc_root_sftp_close(id C.uint64_t) C.int32_t {
	rootSFTPRegistry.Lock()
	h := rootSFTPRegistry.sessions[uint64(id)]
	delete(rootSFTPRegistry.sessions, uint64(id))
	rootSFTPRegistry.Unlock()
	if h == nil {
		return -1
	}
	h.cancel()
	_ = h.conn.Close()
	<-h.done
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.result != nil && !errors.Is(h.result, io.EOF) && !errors.Is(h.result, net.ErrClosed) {
		return -2
	}
	return 0
}

//export bc_root_sftp_validate_path
func bc_root_sftp_validate_path(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || in == nil || n == 0 || n > 4096 || out == nil || cap < 512 || cap > 65536 {
		return -1
	}
	raw := string(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	path, e := filepath.Abs(raw)
	if e == nil {
		path, e = rootedFixturePath(path)
	}
	if e == nil {
		var f os.FileInfo
		f, e = os.Stat(path)
		if e == nil && !f.IsDir() {
			e = fmt.Errorf("%v is not a directory", path)
		}
	}
	errstr := ""
	if e != nil {
		errstr = "--files: " + e.Error()
	}
	b, e := json.Marshal(map[string]string{"path": path, "error": errstr})
	if e != nil || uint64(len(b)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(b)), b)
	return C.int64_t(len(b))
}
