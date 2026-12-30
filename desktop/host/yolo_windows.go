//go:build windows

// SPDX-License-Identifier: BSD-3-Clause
// Windows session invitation and process adapter. Consent is owned by Blood UI.
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/windows"
)

const yoloLifetime = 15 * time.Minute
const invitePrefix = "YOLO1."

type yoloInvitation struct {
	Version   int             `json:"v"`
	Expires   int64           `json:"expires"`
	Address   string          `json:"address"`
	ClientKey json.RawMessage `json:"node_key"`
	SSHKey    []byte          `json:"ssh_key"`
	Visual    *yoloVisual     `json:"visual,omitempty"`
}
type yoloState struct {
	mode       string
	invitation *yoloInvitation
	rawAddress string
	deadline   time.Time
	timer      *time.Timer
}

func privateYoloDir() (string, error) {
	root, e := os.MkdirTemp("", "bloodcat-yolo-")
	if e != nil {
		return "", e
	}
	user, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		os.Remove(root)
		return "", e
	}
	sd, e := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;" + user.User.Sid.String() + ")(A;OICI;FA;;;SY)")
	if e != nil {
		os.Remove(root)
		return "", e
	}
	acl, _, e := sd.DACL()
	if e != nil {
		os.Remove(root)
		return "", e
	}
	if e = windows.SetNamedSecurityInfo(root, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); e != nil {
		os.Remove(root)
		return "", e
	}
	return root, nil
}
func removeYoloFiles(root string) {
	if root == "" {
		return
	}
	for _, n := range []string{"client.private.json", "client-ssh.key", "authorized_keys", "address.txt"} {
		_ = os.Remove(filepath.Join(root, n))
	}
}
func isToken(s string) bool {
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return len(s) > 0
}
func validNodePublic(s string) bool {
	if !strings.HasPrefix(s, "nodekey:") || len(s) != 72 {
		return false
	}
	for _, c := range s[8:] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
func encodeYolo(v *yoloInvitation) (string, error) {
	if v == nil || v.Version != 1 || !strings.HasPrefix(v.Address, "tc") || !isToken(v.Address) || len(v.Address) > 8192 {
		return "", fmt.Errorf("invalid session address")
	}
	b, e := json.Marshal(v)
	if e != nil {
		return "", fmt.Errorf("invitation encoding failed")
	}
	return invitePrefix + base64.RawURLEncoding.EncodeToString(b), nil
}
func decodeYolo(code string, now time.Time) (*yoloInvitation, error) {
	code = strings.TrimSpace(code)
	if !strings.HasPrefix(code, invitePrefix) || len(code) > 65536 {
		return nil, fmt.Errorf("Código YOLO In inválido")
	}
	b, e := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(code, invitePrefix))
	if e != nil {
		return nil, fmt.Errorf("Código YOLO In inválido")
	}
	var v yoloInvitation
	if e = json.Unmarshal(b, &v); e != nil || v.Version != 1 || !strings.HasPrefix(v.Address, "tc") || !isToken(v.Address) || len(v.Address) > 8192 || len(v.ClientKey) > 8192 || len(v.SSHKey) > 8192 {
		return nil, fmt.Errorf("Convite inválido")
	}
	if v.Expires <= now.Unix() || v.Expires > now.Add(yoloLifetime+time.Minute).Unix() || !validVisual(v.Visual) {
		return nil, fmt.Errorf("Convite expirado ou prazo inválido")
	}
	var k struct {
		Private string
		Public  struct{ ServerPublic string }
	}
	if e = json.Unmarshal(v.ClientKey, &k); e != nil || !strings.HasPrefix(k.Private, "privkey:") || len(k.Private) != 72 || !validNodePublic(k.Public.ServerPublic) {
		return nil, fmt.Errorf("Identidade de sessão inválida")
	}
	if _, e := hex.DecodeString(strings.TrimPrefix(k.Private, "privkey:")); e != nil {
		return nil, fmt.Errorf("Identidade de sessão inválida")
	}
	if signer, e := ssh.ParsePrivateKey(v.SSHKey); e != nil || signer.PublicKey().Type() != ssh.KeyAlgoED25519 {
		return nil, fmt.Errorf("Identidade SSH inválida")
	}
	return &v, nil
}
func localBloodcat() (string, error) {
	exe, e := os.Executable()
	if e != nil {
		return "", e
	}
	path := filepath.Join(filepath.Dir(exe), "bloodcat.exe")
	if _, e = os.Stat(path); e != nil {
		return "", fmt.Errorf("bloodcat.exe not found beside GUI")
	}
	return path, nil
}
func generateYolo(visual bool) (*runner, error) {
	var grant *yoloVisual
	var companion string
	var e error
	if visual {
		companion, e = visualCompanion()
		if e != nil {
			return nil, e
		}
		grant, e = newVisualGrant()
		if e != nil {
			return nil, e
		}
	}
	root, e := privateYoloDir()
	if e != nil {
		return nil, fmt.Errorf("Não foi possível criar armazenamento privado da sessão")
	}
	ok := false
	defer func() {
		if !ok {
			removeYoloFiles(root)
			_ = os.Remove(root)
		}
	}()
	program, e := localBloodcat()
	if e != nil {
		return nil, e
	}
	keyPath := filepath.Join(root, "client.private.json")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, "genkey", "--client", "--key="+keyPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	out, e := cmd.Output()
	if e != nil {
		return nil, fmt.Errorf("Falha ao gerar identidade temporária")
	}
	nodePublic := strings.TrimSpace(string(out))
	if !validNodePublic(nodePublic) {
		return nil, fmt.Errorf("Identidade temporária inválida")
	}
	key, e := os.ReadFile(keyPath)
	if e != nil {
		return nil, fmt.Errorf("Falha ao ler identidade temporária")
	}
	_ = os.Remove(keyPath)
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		return nil, fmt.Errorf("Falha ao gerar chave SSH temporária")
	}
	sp, e := ssh.NewPublicKey(pub)
	if e != nil {
		return nil, e
	}
	block, e := ssh.MarshalPrivateKey(priv, "bloodcat-yolo")
	if e != nil {
		return nil, e
	}
	sshKey := pem.EncodeToMemory(block)
	authPath := filepath.Join(root, "authorized_keys")
	if e = os.WriteFile(authPath, ssh.MarshalAuthorizedKey(sp), 0600); e != nil {
		return nil, fmt.Errorf("Falha ao salvar autorização SSH")
	}
	deadline := time.Now().Add(yoloLifetime)
	// Authenticated SSH + SFTP and performance; other services remain explicit. No persistent key, no no-auth SSH, no public Internet listener.
	q := request{Op: "start", sshAuthUntil: deadline.Unix(), Args: []string{"serve", "--key=new", "--full-address", "--allow=" + nodePublic, "--ssh-authorized-keys=" + authPath, "ssh"}}
	r, e := startAt(q, root)
	if e != nil {
		return nil, e
	}
	if grant != nil {
		if e = startVisualHost(r, companion, grant); e != nil {
			r.cleanup()
			return nil, e
		}
	}
	state := &yoloState{mode: "host", deadline: deadline, invitation: &yoloInvitation{Version: 1, Expires: deadline.Unix(), ClientKey: json.RawMessage(key), SSHKey: sshKey, Visual: grant}}
	r.attachYolo(state)
	ok = true
	return r, nil
}
func connectYolo(code string) (*runner, error) {
	inv, e := decodeYolo(code, time.Now())
	if e != nil {
		return nil, e
	}
	root, e := privateYoloDir()
	if e != nil {
		return nil, fmt.Errorf("Não foi possível criar armazenamento privado da sessão")
	}
	ok := false
	defer func() {
		if !ok {
			removeYoloFiles(root)
			_ = os.Remove(root)
		}
	}()
	nodePath := filepath.Join(root, "client.private.json")
	sshPath := filepath.Join(root, "client-ssh.key")
	if e = os.WriteFile(nodePath, inv.ClientKey, 0600); e != nil {
		return nil, fmt.Errorf("Falha ao salvar identidade de sessão")
	}
	if e = os.WriteFile(sshPath, inv.SSHKey, 0600); e != nil {
		return nil, fmt.Errorf("Falha ao salvar identidade SSH")
	}
	program, e := localBloodcat()
	if e != nil {
		return nil, e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	check := exec.CommandContext(ctx, program, "parse", inv.Address)
	check.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if e = check.Run(); e != nil {
		return nil, fmt.Errorf("Endereço da sessão inválido")
	}
	args := []string{"ssh", "--key=" + nodePath, "-i", sshPath}
	var companion string
	var localPort uint16
	if inv.Visual != nil {
		companion, e = visualCompanion()
		if e != nil {
			return nil, e
		}
		localPort, e = ephemeralLoopbackPort()
		if e != nil {
			return nil, e
		}
		args = append(args, "--visual-forward", visualForwardSpec(localPort, inv.Visual.Port))
	}
	args = append(args, inv.Address)
	q := request{Op: "start", Args: args}
	r, e := startAt(q, root)
	if e != nil {
		return nil, e
	}
	r.attachYolo(&yoloState{mode: "client", deadline: time.Unix(inv.Expires, 0), rawAddress: inv.Address})
	if inv.Visual != nil {
		go startVisualViewer(r, companion, localPort, inv.Visual)
	}
	ok = true
	return r, nil
}
func (r *runner) attachYolo(y *yoloState) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.yolo = y
	if r.done {
		removeYoloFiles(r.temp)
		return
	}
	// Established connections remain active until stopped; the native SSH server denies new authentication after deadline.
}
