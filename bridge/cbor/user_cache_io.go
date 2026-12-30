// SPDX-License-Identifier: BSD-3-Clause
// Native file substrate for the Blood release cache. No network/cache policy.
package main
/*
#include <stdint.h>
*/
import "C"
import (
 "encoding/json"
 "fmt"
 "os"
 "path/filepath"
 "strings"
 "time"
 "unsafe"
)
//export bc_user_cache_io
func bc_user_cache_io(in *C.uint8_t,n C.uint64_t,out *C.uint8_t,cap C.uint64_t) C.int64_t {
 if !releaseRuntimeEnabled() || in==nil || out==nil || n>16<<20 || cap>16<<20 {return -1}
 var q struct{Op,Stem,ETag string; Data []byte}
 if json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(in)),int(n)),&q)!=nil || !strings.HasPrefix(q.Stem,"derpmap-") || filepath.Base(q.Stem)!=q.Stem || strings.ContainsAny(q.Stem,"/\\:\x00") || len(q.Data)>8<<20 {return -1}
 result:=map[string]any{}
 err:=func()error{
  root,e:=os.UserCacheDir();if e!=nil{return e};dir:=filepath.Join(root,"bloodcat");data:=filepath.Join(dir,q.Stem+".json");etag:=filepath.Join(dir,q.Stem+".etag")
  switch q.Op {
  case "read":
   st,e:=os.Stat(data);if e!=nil{return e};if !st.Mode().IsRegular()||st.Size()>8<<20{return fmt.Errorf("invalid cache record")};raw,e:=os.ReadFile(data);if e!=nil{return e};tag,_:=os.ReadFile(etag);result["data"]=raw;result["etag"]=string(tag);result["age_ns"]=time.Since(st.ModTime()).Nanoseconds()
  case "write":
   if e:=os.MkdirAll(dir,0700);e!=nil{return e};if e:=os.WriteFile(data,q.Data,0600);e!=nil{return e};if q.ETag==""{_ = os.Remove(etag)}else if e:=os.WriteFile(etag,[]byte(q.ETag),0600);e!=nil{return e}
  default:return fmt.Errorf("unsupported cache I/O")
  };return nil
 }();result["ok"]=err==nil;if err!=nil{result["error"]=err.Error()};b,e:=json.Marshal(result);if e!=nil||uint64(len(b))>uint64(cap){return -2};copy(unsafe.Slice((*byte)(unsafe.Pointer(out)),len(b)),b);return C.int64_t(len(b))
}
