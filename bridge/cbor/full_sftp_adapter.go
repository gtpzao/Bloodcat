// SPDX-License-Identifier: BSD-3-Clause
// The pinned SFTP package supplies the unrestricted subsystem only when Blood
// has selected the original explicit shell capability, never for rooted mode.
package main
/*
#include <stdint.h>
*/
import "C"
import (
 "errors"
 "io"
 "os"
 "github.com/pkg/sftp"
)
//export bc_full_sftp_session
func bc_full_sftp_session(id C.uint64_t) C.int32_t {
 if !releaseRuntimeEnabled(){return -1}
 sess:=getSSHSession(uint64(id));if sess==nil{return -1}
 var opts []sftp.ServerOption
 if home,e:=os.UserHomeDir();e==nil{opts=append(opts,sftp.WithServerWorkingDirectory(home))}
 srv,e:=sftp.NewServer(sess.session,opts...);if e!=nil{return -1}
 e=srv.Serve();status:=0;if e!=nil&&!errors.Is(e,io.EOF){status=1};finishSSHSession(uint64(id),status,"");_ = srv.Close();return C.int32_t(status)
}
