// Release profile is set only at link time in a separate output directory.
package main

import (
	"runtime"
	"strings"
)

var bloodcatRuntimeProfile = "isolated"

func releaseRuntimeEnabled() bool {
	return bloodcatRuntimeProfile == "release" && (runtime.GOOS == "windows" || runtime.GOOS == "linux" || runtime.GOOS == "darwin" || runtime.GOOS == "android")
}
func runtimeEngineContext() bool { return isolatedEngineContext() || releaseRuntimeEnabled() }

func runtimeArgvSafe(a []string) bool {
	if len(a) == 0 || a[0] == "" {
		return false
	}
	for _, v := range a {
		if strings.ContainsRune(v, 0) {
			return false
		}
	}
	return true
}
func runtimeEnvSafe(env []string) bool {
	for _, v := range env {
		k, _, ok := strings.Cut(v, "=")
		if !ok || k == "" || strings.ContainsRune(v, 0) {
			return false
		}
	}
	return true
}
