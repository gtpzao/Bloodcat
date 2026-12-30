// SPDX-License-Identifier: BSD-3-Clause
// Generic private file IO confined to an explicit synthetic fixture root.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unsafe"
)

func keyFixturePath(path string) (string, error) {
	if releaseRuntimeEnabled() {
		return releaseKeyPath(path)
	}
	root := os.Getenv("BLOODCAT_TEST_KEY_ROOT")
	if root == "" || !filepath.IsAbs(root) {
		return "", fmt.Errorf("isolated key fixture root required")
	}
	root, e := filepath.EvalSymlinks(root)
	if e != nil {
		return "", e
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	path = filepath.Clean(path)
	rel, e := filepath.Rel(root, path)
	if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("isolated key fixture path required")
	}
	par, e := filepath.EvalSymlinks(filepath.Dir(path))
	if e != nil {
		return "", e
	}
	if par != filepath.Dir(path) {
		return "", fmt.Errorf("symlinked key path refused")
	}
	if st, e := os.Lstat(path); e == nil && st.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("symlinked key file refused")
	}
	return path, nil
}

//export bc_fixture_key_io
func bc_fixture_key_io(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) C.int64_t {
	if !runtimeEngineContext() || in == nil || n == 0 || n > 1048576 || out == nil || cap < 1024 || cap > 2097152 {
		return -1
	}
	var q struct {
		Op, Path, Text string
		Force          bool
	}
	if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)), &q) != nil {
		return -1
	}
	r := map[string]any{}
	path, e := keyFixturePath(q.Path)
	if e != nil {
		r["error"] = e.Error()
	} else {
		switch q.Op {
		case "read":
			f, e := os.Open(path)
			if e != nil {
				r["error"] = e.Error()
				break
			}
			defer f.Close()
			b, e := io.ReadAll(io.LimitReader(f, 1048577))
			if e != nil {
				r["error"] = e.Error()
			} else if len(b) > 1048576 {
				r["error"] = "key file too large"
			} else {
				r["text"] = string(b)
			}
		case "write":
			flag := os.O_WRONLY | os.O_CREATE | os.O_EXCL
			if q.Force {
				flag = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
			}
			f, e := os.OpenFile(path, flag, 0600)
			if e != nil {
				r["error"] = e.Error()
				break
			}
			if e := f.Chmod(0600); e != nil {
				f.Close()
				r["error"] = e.Error()
				break
			}
			_, e = f.WriteString(q.Text)
			ce := f.Close()
			if e != nil {
				r["error"] = e.Error()
			} else if ce != nil {
				r["error"] = ce.Error()
			}
		case "list":
			entries, e := os.ReadDir(filepath.Dir(path))
			if e != nil {
				r["error"] = e.Error()
				break
			}
			names := make([]string, 0)
			for _, entry := range entries {
				if strings.HasSuffix(entry.Name(), ".private.json") && entry.Type()&os.ModeSymlink == 0 && !entry.IsDir() {
					names = append(names, entry.Name())
				}
			}
			r["names"] = names
		case "delete":
			if !strings.HasSuffix(filepath.Base(path), ".private.json") {
				r["error"] = "invalid synthetic key name"
				break
			}
			st, e := os.Lstat(path)
			if e != nil {
				r["error"] = e.Error()
				break
			}
			if !st.Mode().IsRegular() {
				r["error"] = "synthetic key is not a regular file"
				break
			}
			if e := os.Remove(path); e != nil {
				r["error"] = e.Error()
			}
		case "stat":
			if _, e := os.Stat(path); e != nil {
				r["error"] = e.Error()
				r["missing"] = os.IsNotExist(e)
			} else {
				r["exists"] = true
			}
		default:
			r["error"] = "unsupported fixture key operation"
		}
	}
	raw, e := json.Marshal(r)
	if e != nil || uint64(len(raw)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(raw)), raw)
	return C.int64_t(len(raw))
}

func releaseKeyPath(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("key name required")
	}
	if filepath.Base(path) == path {
		root, e := os.UserConfigDir()
		if e != nil {
			return "", e
		}
		root = filepath.Join(root, "bloodcat", "keys")
		if e = os.MkdirAll(root, 0700); e != nil {
			return "", e
		}
		path = filepath.Join(root, path)
	}
	abs, e := filepath.Abs(path)
	if e != nil {
		return "", e
	}
	parent, e := filepath.EvalSymlinks(filepath.Dir(abs))
	if e != nil {
		return "", e
	}
	abs = filepath.Join(parent, filepath.Base(abs))
	if st, e := os.Lstat(abs); e == nil && st.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("symlinked key file refused")
	}
	return abs, nil
}
