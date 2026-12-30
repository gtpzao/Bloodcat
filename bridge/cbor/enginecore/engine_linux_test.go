//go:build linux

package enginecore

import (
	"net"
	"os"
	"tailscale.com/health"
	"tailscale.com/ipn"
	"tailscale.com/ipn/store/mem"
	"tailscale.com/net/netmon"
	"tailscale.com/net/tsdial"
	"tailscale.com/tsd"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
	"tailscale.com/util/eventbus"
	"testing"
	"time"
)

func assertLoopbackOnly(t *testing.T) {
	t.Helper()
	outer := os.Getenv("BLOODCAT_OUTER_NS")
	inner, e := os.Readlink("/proc/self/ns/net")
	if e != nil || outer == "" || inner == outer {
		t.Fatal("isolated namespace required")
	}
	interfaces, e := net.Interfaces()
	if e != nil || len(interfaces) != 1 || interfaces[0].Flags&net.FlagLoopback == 0 || interfaces[0].Flags&net.FlagUp == 0 {
		t.Fatal("loopback-only namespace required")
	}
}
func TestEngineLifecycleIsolated(t *testing.T) {
	assertLoopbackOnly(t)
	for i := 0; i < 3; i++ {
		func() {
			sys := new(tsd.System)
			bus := eventbus.New()
			sys.Set(bus)
			sys.Set(health.NewTracker(bus))
			mon := netmon.NewStatic()
			sys.Set(mon)
			dial := &tsdial.Dialer{Logf: logger.Discard}
			sys.Set(dial)
			var store ipn.StateStore = new(mem.Store)
			sys.Set(store)
			defer bus.Close()
			defer dial.Close()
			defer mon.Close()
			disco := key.NewDisco()
			conf, e := Config(sys, 0, "tailcat-server", disco, nil)
			if e != nil {
				t.Fatal(e)
			}
			if e := Create(logger.Discard, sys, conf, true); e != nil {
				t.Fatal(e)
			}
			ns, e := CreateNetstack(logger.Discard, sys, 5*time.Second)
			if e != nil {
				CloseEngine(sys, nil)
				t.Fatal(e)
			}
			defer CloseEngine(sys, ns)
			ConfigureNetstack(sys, ns, true, true)
			StartTun(sys)
			if e := StartNetstack(ns); e != nil {
				t.Fatal(e)
			}
			if !ns.ProcessLocalIPs || !ns.ProcessSubnets || sys.MagicSock.Get().DiscoPublicKey() != disco.Public() {
				t.Fatal("incorrect dependency configuration")
			}
			assertLoopbackOnly(t)
		}()
	}
}
