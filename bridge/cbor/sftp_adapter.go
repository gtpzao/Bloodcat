// SPDX-License-Identifier: BSD-3-Clause
// Narrow SSH/SFTP dependency adapter. No dialing or path selection here.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"github.com/pkg/sftp"
	gossh "golang.org/x/crypto/ssh"
	"io/fs"
	"sync"
	"time"
	"unsafe"
)

type fileSession struct {
	ssh     *gossh.Client
	sftp    *sftp.Client
	listing []fs.FileInfo
}

var fileSessions = struct {
	sync.Mutex
	next  uint64
	items map[uint64]fileSession
}{items: make(map[uint64]fileSession)}

func fileSessionInfo(f fs.FileInfo) map[string]any {
	return map[string]any{"name": f.Name(), "size": f.Size(), "mode": uint32(f.Mode()), "mtime": f.ModTime().UnixNano()}
}

//export bc_sftp_request
func bc_sftp_request(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || in == nil || out == nil || n == 0 || n > 65536 || cap == 0 || cap > maxInput {
		return -1
	}
	var q struct {
		Op, Path string
		Handle   uint64
		Offset   int
	}
	if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &q) != nil {
		return -1
	}
	reply := map[string]any{"error": "", "now": time.Now().UnixNano()}
	fail := func(prefix string, e error) { reply["error"] = prefix + e.Error() }
	switch q.Op {
	case "open":
		c := connLookup(q.Handle)
		if c == nil {
			return -1
		}
		_ = c.SetDeadline(time.Now().Add(30 * time.Second))
		raw, ch, req, e := gossh.NewClientConn(c, "tailcat", &gossh.ClientConfig{HostKeyCallback: gossh.InsecureIgnoreHostKey()})
		if e != nil {
			_ = c.Close()
			fail("SSH handshake: ", e)
			break
		}
		sc := gossh.NewClient(raw, ch, req)
		sf, e := sftp.NewClient(sc)
		if e != nil {
			_ = sc.Close()
			fail("opening SFTP session: ", e)
			break
		}
		fileSessions.Lock()
		fileSessions.next++
		id := fileSessions.next
		fileSessions.items[id] = fileSession{ssh: sc, sftp: sf}
		fileSessions.Unlock()
		reply["handle"] = id
	case "stat", "read_dir", "read_page", "close":
		fileSessions.Lock()
		s, ok := fileSessions.items[q.Handle]
		if q.Op == "close" {
			delete(fileSessions.items, q.Handle)
		}
		fileSessions.Unlock()
		if !ok {
			return -1
		}
		switch q.Op {
		case "stat":
			f, e := s.sftp.Stat(q.Path)
			if e != nil {
				fail(q.Path+": ", e)
			} else {
				reply["entry"] = fileSessionInfo(f)
			}
		case "read_dir":
			files, e := s.sftp.ReadDir(q.Path)
			if e != nil {
				fail(q.Path+": ", e)
			} else {
				fileSessions.Lock()
				current, found := fileSessions.items[q.Handle]
				if found {
					current.listing = files
					fileSessions.items[q.Handle] = current
				}
				fileSessions.Unlock()
				reply["count"] = len(files)
			}
		case "read_page":
			if q.Offset < 0 || q.Offset > len(s.listing) {
				return -1
			}
			end := q.Offset + 128
			if end > len(s.listing) {
				end = len(s.listing)
			}
			rows := make([]map[string]any, 0, end-q.Offset)
			for _, f := range s.listing[q.Offset:end] {
				rows = append(rows, fileSessionInfo(f))
			}
			reply["entries"] = rows
		case "close":
			_ = s.sftp.Close()
			_ = s.ssh.Close()
		}
	default:
		return -1
	}
	b, e := json.Marshal(reply)
	if e != nil || uint64(len(b)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(b)), b)
	return C.int64_t(len(b))
}
