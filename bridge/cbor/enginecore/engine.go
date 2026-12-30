// SPDX-License-Identifier: BSD-3-Clause
// Dependency boundary for pinned Tailscale engine APIs. Callers own policy,
// identity, lifecycle order and authorization. No engine is started at import.
package enginecore

import (
	"errors"
	"fmt"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"tailscale.com/net/netns"
	"tailscale.com/tailcfg"
	"tailscale.com/tsd"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
	"tailscale.com/types/netmap"
	"tailscale.com/wgengine"
	"tailscale.com/wgengine/netstack"
	"time"
)

type DERPRecv func(tailcfg.DERPRegionID, key.NodePublic, []byte) bool

func Config(sys *tsd.System, port uint16, app string, disco key.DiscoPrivate, onDERP DERPRecv) (wgengine.Config, error) {
	if sys == nil {
		return wgengine.Config{}, errors.New("missing system")
	}
	bus, b := sys.Bus.GetOK()
	health, h := sys.HealthTracker.GetOK()
	mon, m := sys.NetMon.GetOK()
	dialer, d := sys.Dialer.GetOK()
	if !b || !h || !m || !d || bus == nil || health == nil || mon == nil || dialer == nil {
		return wgengine.Config{}, errors.New("missing engine subsystems")
	}
	return wgengine.Config{ListenPort: port, NetMon: mon, Dialer: dialer, SetSubsystem: sys.Set, Metrics: sys.UserMetricsRegistry(), HealthTracker: health, EventBus: bus, OnDERPRecv: onDERP, DERPAppName: app, ForceDiscoKey: disco}, nil
}

// Create callers must deliberately invoke this in a runtime/test context.
// No automatic network or process-wide setting change on library load.
func Create(logf logger.Logf, sys *tsd.System, conf wgengine.Config, disableNetNS bool) error {
	if disableNetNS {
		netns.SetEnabled(false)
	}
	e, err := wgengine.NewUserspaceEngine(logf, conf)
	if err != nil {
		return err
	}
	sys.Set(e)
	sys.NetstackRouter.Set(true)
	return nil
}
func CreateNetstack(logf logger.Logf, sys *tsd.System, timeWait time.Duration) (*netstack.Impl, error) {
	ns, err := netstack.Create(logf, sys.Tun.Get(), sys.Engine.Get(), sys.MagicSock.Get(), sys.Dialer.Get(), sys.DNSManager.Get(), sys.ProxyMapper())
	if err != nil {
		return nil, err
	}
	opt := tcpip.TCPTimeWaitTimeoutOption(timeWait)
	if err := ns.SetTransportProtocolOption(tcp.ProtocolNumber, &opt); err != nil {
		ns.Close()
		return nil, fmt.Errorf("setting TCP TIME-WAIT timeout: %v", err)
	}
	return ns, nil
}
func ConfigureNetstack(sys *tsd.System, ns *netstack.Impl, local, subnet bool) {
	ns.ProcessLocalIPs = local
	ns.ProcessSubnets = subnet
	sys.Set(ns)
}
func StartTun(sys *tsd.System)              { sys.Tun.Get().Start() }
func StartNetstack(ns *netstack.Impl) error { return ns.Start(nil) }
func ApplyMap(sys *tsd.System, m *netmap.NetworkMap, initial bool) {
	sys.MagicSock.Get().SetNetworkMap(m.SelfNode, m.Peers)
	if initial {
		sys.Engine.Get().SetSelfNode(m.SelfNode)
	}
	sys.Netstack.Get().UpdateNetstackIPs(m)
}

// Close only engine/netstack. The caller must then close netmon/dialer/bus,
// in original order, once.
func CloseEngine(sys *tsd.System, ns *netstack.Impl) {
	if ns != nil {
		_ = ns.Close()
	}
	if e, ok := sys.Engine.GetOK(); ok {
		e.Close()
	}
}
