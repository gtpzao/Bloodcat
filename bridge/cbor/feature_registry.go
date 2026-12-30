// Registry adapter only: all allowlist and omit-selection policy stays in Blood.
package main

/*
#include <stdint.h>
*/
import "C"
import (
	"encoding/json"
	"sort"
	"tailscale.com/feature/featuretags"
	"unsafe"
)

type featureRecord struct {
	Name     string   `json:"name"`
	Omit     string   `json:"omit"`
	Requires []string `json:"requires"`
}

//export bc_feature_registry
func bc_feature_registry(out *C.uint8_t, cap C.uint64_t) C.int64_t {
	rows := make([]featureRecord, 0, len(featuretags.Features))
	for ft := range featuretags.Features {
		row := featureRecord{Name: string(ft)}
		if ft != "" && ft.IsOmittable() {
			row.Omit = ft.OmitTag()
		}
		for dep := range featuretags.Requires(ft) {
			row.Requires = append(row.Requires, string(dep))
		}
		sort.Strings(row.Requires)
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
	raw, e := json.Marshal(rows)
	if e != nil {
		return -1
	}
	if cap == 0 {
		return C.int64_t(len(raw))
	}
	if out == nil || uint64(len(raw)) > uint64(cap) {
		return -2
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), len(raw)), raw)
	return C.int64_t(len(raw))
}
