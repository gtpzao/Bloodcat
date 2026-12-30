//go:build !windows

// SPDX-License-Identifier: BSD-3-Clause
//
package main

import (
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
)

func platformSSHShellMetadata() map[string]any {
	v := map[string]any{"EnvironmentShell": os.Getenv("SHELL"), "DSCL": ""}
	if runtime.GOOS == "darwin" {
		if u, e := user.Current(); e == nil {
			if b, e := exec.Command("dscl", ".", "-read", filepath.Join("/Users", u.Username), "UserShell").Output(); e == nil {
				v["DSCL"] = string(b)
			}
		}
	}
	return v
}
