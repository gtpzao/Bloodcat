// SPDX-License-Identifier: BSD-3-Clause
// Exact original dependency declarations from useproxy.go and
// derpwebsocket.go. Feature packages remain pinned, not reimplemented.
package main

import (
	_ "tailscale.com/feature/derpwebsocket"
	_ "tailscale.com/feature/useproxy"
)
