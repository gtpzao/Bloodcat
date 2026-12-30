//go:build windows

// SPDX-License-Identifier: BSD-3-Clause
//
package main

import (
	"golang.org/x/sys/windows/registry"
	"os"
	"os/exec"
	"path/filepath"
)

func platformSSHShellMetadata() map[string]any {
	v := map[string]any{"SystemRoot": os.Getenv("SystemRoot")}
	if k, e := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\OpenSSH`, registry.QUERY_VALUE|registry.WOW64_64KEY); e == nil {
		shell, _, _ := k.GetStringValue("DefaultShell")
		k.Close()
		v["Registry"] = shell
		if found, e := exec.LookPath(shell); e == nil {
			v["RegistryFound"] = found
		}
	}
	if p, e := exec.LookPath("pwsh.exe"); e == nil {
		v["PwshFound"] = p
	}
	if p, e := exec.LookPath(filepath.Join(os.Getenv("ProgramFiles"), "PowerShell", "7", "pwsh.exe")); e == nil {
		v["ProgramFilesFound"] = p
	}
	if p, e := exec.LookPath("powershell.exe"); e == nil {
		v["PowerShellFound"] = p
	}
	return v
}
