// Generic authorized-key line parser over the original pinned SSH library.
// It does not decide authorization, process files, or start any SSH server.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	gossh "golang.org/x/crypto/ssh"
	"unsafe"
)

type parsedKeyLine struct {
	Fingerprint string
	Options     int
	Trailing    bool
	Error       string
}

func parseKeyLine(raw []byte) parsedKeyLine {
	k, _, options, rest, e := gossh.ParseAuthorizedKey(raw)
	if e != nil {
		return parsedKeyLine{Error: e.Error()}
	}
	return parsedKeyLine{Fingerprint: hex.EncodeToString(k.Marshal()), Options: len(options), Trailing: len(bytes.TrimSpace(rest)) != 0}
}

//export bc_ssh_parse_key
func bc_ssh_parse_key(in *C.uint8_t, n C.uint64_t, out *C.uint8_t, cap C.uint64_t) (ret C.int64_t) {
	defer func() {
		if recover() != nil {
			ret = -1
		}
	}()
	if in == nil || out == nil || n > maxInput || cap > maxInput {
		return -1
	}
	v := parseKeyLine(unsafe.Slice((*byte)(unsafe.Pointer(in)), int(n)))
	raw, e := json.Marshal(v)
	if e != nil {
		return -1
	}
	if uint64(len(raw)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), int(cap)), raw)
	return C.int64_t(len(raw))
}
