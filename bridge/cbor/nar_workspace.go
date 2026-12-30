// SPDX-License-Identifier: BSD-3-Clause
// Owned temporary NAR workspace and pinned nardump library adapter.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"tailscale.com/cmd/nardump/nardump"
	"unsafe"
)

var narWorkspaceID atomic.Uint64
var narWorkspaces sync.Map

func narWorkspace(q struct {
	Op string
	ID uint64
}) map[string]any {
	if q.Op == "new" {
		root, e := os.MkdirTemp("", "bloodcat-nar-")
		if e != nil {
			return map[string]any{"error": e.Error()}
		}
		id := narWorkspaceID.Add(1)
		narWorkspaces.Store(id, root)
		return map[string]any{"id": id, "vendor": filepath.Join(root, "vendor")}
	}
	v, ok := narWorkspaces.Load(q.ID)
	if !ok {
		return map[string]any{"error": "closed workspace"}
	}
	root := v.(string)
	switch q.Op {
	case "hash":
		h, e := nardump.SRI(os.DirFS(filepath.Join(root, "vendor")))
		if e != nil {
			return map[string]any{"error": e.Error()}
		}
		return map[string]any{"sri": h}
	case "close":
		narWorkspaces.Delete(q.ID)
		e := os.RemoveAll(root)
		if e != nil {
			return map[string]any{"error": e.Error()}
		}
		return map[string]any{"ok": true}
	default:
		return map[string]any{"error": "unknown NAR workspace operation"}
	}
}

//export bc_nar_workspace
func bc_nar_workspace(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if in == nil || out == nil || n > 65536 || cap > 65536 {
		return -1
	}
	var q struct {
		Op string
		ID uint64
	}
	if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &q) != nil {
		return -1
	}
	b, e := json.Marshal(narWorkspace(q))
	if e != nil || len(b) > int(cap) {
		return -1
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), int(cap)), b)
	return C.int64_t(len(b))
}
