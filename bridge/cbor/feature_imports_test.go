// SPDX-License-Identifier: BSD-3-Clause
package main

import (
	"tailscale.com/derp/derphttp"
	"tailscale.com/feature"
	"testing"
)

func TestOriginalFeatureImportsRegistered(t *testing.T) {
	if !feature.IsRegistered("useproxy") || !feature.HookProxyFromEnvironment.IsSet() || !feature.HookProxyInvalidateCache.IsSet() || !feature.HookProxyGetAuthHeader.IsSet() || !feature.HookProxySetSelfProxy.IsSet() || !feature.HookProxySetTransportGetProxyConnectHeader.IsSet() {
		t.Fatal("original useproxy registration missing")
	}
	if !feature.IsRegistered("derpwebsocket") || !derphttp.HookUpgradeWebsocket.IsSet() {
		t.Fatal("original DERP WebSocket registration missing")
	}
}
