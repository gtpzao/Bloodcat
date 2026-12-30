// SPDX-License-Identifier: BSD-3-Clause
package main
/*
#include <stdint.h>
*/
import "C"
import "tailscale.com/tailcfg"
//export bc_derp_received_health
func bc_derp_received_health(id C.uint64_t,region C.int64_t) C.int32_t {
 if !runtimeEngineContext()||region<=0{return -1};systemHandles.Lock();s:=systemHandles.entries[uint64(id)];if s==nil||s.engineProgress!=5{systemHandles.Unlock();return -1};h,ok:=s.sys.HealthTracker.GetOK();systemHandles.Unlock();if !ok||h==nil{return -1};if h.GetDERPRegionReceivedTime(tailcfg.DERPRegionID(region)).IsZero(){return 0};return 1
}
