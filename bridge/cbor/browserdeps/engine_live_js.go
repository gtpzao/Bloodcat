//go:build js && wasm

// SPDX-License-Identifier: BSD-3-Clause
// Browser transport dependency with the same pinned enginecore stages as native.
package main

import (
	"bloodcat.local/cborbridge/enginecore"
	"fmt"
	"go4.org/mem"
	"strconv"
	"syscall/js"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
	"tailscale.com/types/netmap"
	"tailscale.com/wgengine"
	"tailscale.com/wgengine/netstack"
	"time"
)

type browserLiveEngine struct {
	conf      *wgengine.Config
	ns        *netstack.Impl
	derp      *enginecore.DERPQueue
	flow      *enginecore.FlowQueue
	progress  uint32
	private   key.NodePrivate
	mapValue  *netmap.NetworkMap
	callbacks *enginecore.PeerCallbacks
	transport bool
}

func registerAsync(obj js.Value, name string, arity int, fn func([]js.Value) (string, error)) {
	f := js.FuncOf(func(_ js.Value, a []js.Value) any {
		if len(a) != arity {
			return js.Global().Get("Promise").Call("resolve", map[string]any{"error": "invalid arguments"})
		}
		args := append([]js.Value(nil), a...)
		executor := js.FuncOf(func(_ js.Value, cb []js.Value) any {
			resolve := cb[0]
			go func() {
				defer func() {
					if recover() != nil {
						resolve.Invoke(map[string]any{"error": "engine primitive failed"})
					}
				}()
				s, e := fn(args)
				if e != nil {
					resolve.Invoke(map[string]any{"error": e.Error()})
				} else {
					resolve.Invoke(map[string]any{"value": s})
				}
			}()
			return nil
		})
		p := js.Global().Get("Promise").New(executor)
		executor.Release()
		return p
	})
	keep = append(keep, f)
	obj.Set(name, f)
}
func browserID(v js.Value) (uint64, error) {
	if v.Type() != js.TypeString {
		return 0, fmt.Errorf("invalid system handle")
	}
	return strconv.ParseUint(v.String(), 10, 64)
}
func browserEngineConfig(a []js.Value) (string, error) {
	id, e := browserID(a[0])
	if e != nil {
		return "", e
	}
	d, e := exact32(a[1])
	if e != nil {
		return "", e
	}
	prefix, e := hexBytes(a[3], 32)
	if e != nil || len(prefix) == 0 {
		return "", fmt.Errorf("invalid queue prefix")
	}
	app := a[2].String()
	if len(app) == 0 || len(app) > 128 {
		return "", fmt.Errorf("invalid application name")
	}
	browserSystems.Lock()
	defer browserSystems.Unlock()
	s := browserSystems.items[id]
	if s == nil || s.present != 31 || s.closed != 0 || s.live != nil {
		return "", fmt.Errorf("invalid system state")
	}
	q := enginecore.NewDERPQueue(prefix)
	conf, e := enginecore.Config(&s.sys, 0, app, key.DiscoPrivateFromRaw32(mem.B(d)), q.Dispatch)
	if e != nil {
		q.Close()
		return "", e
	}
	s.live = &browserLiveEngine{conf: &conf, derp: q, flow: enginecore.NewFlowQueue()}
	return "0", nil
}
func browserEngineStep(a []js.Value) (string, error) {
	id, e := browserID(a[0])
	if e != nil {
		return "", e
	}
	stage, arg := a[1].Int(), a[2].Int()
	browserSystems.Lock()
	defer browserSystems.Unlock()
	s := browserSystems.items[id]
	if s == nil || s.live == nil || s.present != 31 || s.closed != 0 {
		return "", fmt.Errorf("invalid system state")
	}
	l := s.live
	fail := func() (string, error) { return "", fmt.Errorf("invalid engine stage") }
	switch stage {
	case 1:
		if l.progress != 0 {
			return fail()
		}
		if e := enginecore.Create(logger.Discard, &s.sys, *l.conf, arg != 0); e != nil {
			return "", e
		}
		l.progress = 1
	case 2:
		if l.progress != 1 {
			return fail()
		}
		ns, e := enginecore.CreateNetstack(logger.Discard, &s.sys, time.Duration(arg)*time.Millisecond)
		if e != nil {
			return "", e
		}
		l.ns = ns
		l.progress = 2
	case 3:
		if l.progress != 2 {
			return fail()
		}
		enginecore.ConfigureNetstack(&s.sys, l.ns, arg&1 != 0, arg&2 != 0)
		l.flow.Install(l.ns)
		l.progress = 3
	case 4:
		if l.progress != 3 {
			return fail()
		}
		enginecore.StartTun(&s.sys)
		l.progress = 4
	case 5:
		if l.progress != 4 {
			return fail()
		}
		if e := enginecore.StartNetstack(l.ns); e != nil {
			return "", e
		}
		l.progress = 5
	case 6:
		l.derp.Close()
		l.flow.Close()
		if l.progress > 0 && l.progress < 100 {
			enginecore.CloseEngine(&s.sys, l.ns)
			l.ns = nil
		}
		l.progress = 100
	case 8:
		if l.progress != 5 || s.sys.MagicSock.Get().DiscoPublicKey() != l.conf.ForceDiscoKey.Public() || !l.ns.ProcessLocalIPs || !l.ns.ProcessSubnets {
			return fail()
		}
	default:
		return fail()
	}
	return "0", nil
}
func registerBrowserLive(obj js.Value) {
	registerAsync(obj, "engineConfig", 4, browserEngineConfig)
	registerAsync(obj, "engineStep", 3, browserEngineStep)
	registerBrowserTransport(obj)
}
