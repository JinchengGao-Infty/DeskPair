// DeskPair is an attended, per-command support window. It never grants a shell.
package main

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/owenthereal/upterm/host"
	"github.com/owenthereal/upterm/host/api"
	"github.com/owenthereal/upterm/host/consent"
	"github.com/owenthereal/upterm/utils"
	"golang.org/x/crypto/ssh/knownhosts"
	"golang.org/x/sys/windows"
)

//go:embed known_hosts
var authorities []byte

//go:embed THIRD_PARTY.txt
var notices []byte

//go:embed LICENSE
var license []byte

//go:embed NOTICE
var notice []byte

func showLicenses() error {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	f, err := os.CreateTemp("", "DeskPair-licenses-*.txt")
	if err != nil {
		return err
	}
	for _, part := range [][]byte{notice, license, notices} {
		if _, err := f.Write(part); err != nil {
			f.Close()
			return err
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(system, "notepad.exe"), f.Name())
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { cmd.Wait(); os.Remove(f.Name()) }()
	return nil
}

type event struct {
	kind, text, peer string
	answer           chan bool
}

type approvals struct {
	ctx    context.Context
	events chan<- event
	review sync.Mutex
	peer   string
}

func (a *approvals) send(e event) {
	select {
	case a.events <- e:
	case <-a.ctx.Done():
	}
}

func (a *approvals) ClearConnection(string) {} // No cached grants.

// Do not render a different command from the one PowerShell receives.
func displayable(s string) bool {
	if !utf8.ValidString(s) || strings.TrimSpace(s) == "" || len(s) > 1920 || len(utf16.Encode([]rune(s))) > 480 {
		return false
	}
	for _, c := range s {
		if !unicode.IsPrint(c) || unicode.Is(unicode.M, c) {
			return false
		}
	}
	return true
}

func (a *approvals) CheckPermission(ctx context.Context, op consent.Operation, client consent.ClientInfo, subjects ...string) (consent.Decision, error) {
	if op != consent.OpExec || len(subjects) != 1 || client.Fingerprint == "" || !displayable(subjects[0]) {
		return consent.Deny, consent.ErrDenied
	}
	if !a.review.TryLock() {
		return consent.Deny, consent.ErrOverloaded
	}
	defer a.review.Unlock()
	if a.peer != "" && client.Fingerprint != a.peer {
		return consent.Deny, consent.ErrDenied
	}
	answer := make(chan bool, 1)
	a.send(event{kind: "request", text: subjects[0], peer: client.Fingerprint, answer: answer})
	defer a.send(event{kind: "clear", answer: answer})
	select {
	case <-a.ctx.Done():
		return consent.Deny, a.ctx.Err()
	case <-ctx.Done():
		a.send(event{kind: "log", text: "请求已过期或取消"})
		return consent.Deny, ctx.Err()
	case ok := <-answer:
		if !ok || ctx.Err() != nil || a.ctx.Err() != nil {
			a.send(event{kind: "log", text: "已拒绝  " + subjects[0]})
			return consent.Deny, consent.ErrDenied
		}
		// Pin the first approved helper for this window. Each subsequent
		// exec still passes through this checker, even on a multiplexed link.
		a.peer = client.Fingerprint
		a.send(event{kind: "log", text: "已允许  " + subjects[0]})
		return consent.AllowConnection, nil
	}
}

func serve(parent context.Context, events chan<- event, relay string, legacy bool) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Minute)
	defer cancel()
	a := &approvals{ctx: ctx, events: events}
	err := a.run(cancel, relay, legacy)
	message := "已结束协助"
	switch {
	case parent.Err() != nil:
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		message = "30 分钟已到，协助结束"
	case ctx.Err() != nil:
		message = "中继连接已断开，请重新启动"
	case err != nil:
		message = "连接失败，" + err.Error()
	}
	events <- event{kind: "end", text: message}
}

func (a *approvals) run(stop context.CancelFunc, relay string, legacy bool) error {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	h := &host.Host{
		Logger:            slog.New(slog.DiscardHandler),
		KeepAliveDuration: 30 * time.Second,
		// Upterm requires a primary PTY. It just waits, with no attach socket.
		Command:            []string{filepath.Join(system, "cmd.exe"), "/D", "/C", "pause"},
		CommandDir:         home,
		SFTPDisabled:       true,
		ForwardingDisabled: true,
		PermissionChecker:  a,
	}
	if legacy {
		return a.upterm(h, stop)
	}
	return a.encrypted(h, stop, relay)
}

func (a *approvals) upterm(h *host.Host, stop context.CancelFunc) error {
	dir, err := os.MkdirTemp("", "dp-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	keys := filepath.Join(dir, "ca")
	if err := os.WriteFile(keys, authorities, 0600); err != nil {
		return err
	}
	verify, err := knownhosts.New(keys)
	if err != nil {
		return err
	}
	signers, err := utils.CreateSigners(nil)
	if err != nil {
		return err
	}
	h.Host = "wss://uptermd.upterm.dev:443"
	h.HostKeyCallback = verify
	h.IdentitiesOnly = true
	h.Signers = signers
	h.AdminSocketFile = filepath.Join(dir, "s")
	var invitation string
	h.SessionCreatedCallback = func(_ context.Context, s *api.GetSessionResponse) error {
		if s.GetSshUser() == "" {
			return fmt.Errorf("中继未返回 SSH 会话地址")
		}
		invitation = "ssh -T -n " + s.GetSshUser() + "@uptermd.upterm.dev Get-Date"
		return nil
	}
	h.SessionReadyCallback = func(status string) {
		if status != "ready" {
			stop()
			return
		}
		a.send(event{kind: "ready", text: invitation})
	}
	h.TunnelCallback = func(e host.TunnelEvent) {
		if !e.Up || e.RouteChanged {
			stop()
		}
	}
	h.ClientLeftCallback = func(c *api.Client) { a.send(event{kind: "log", text: "远程命令连接已关闭"}) }
	return h.Run(a.ctx)
}

func main() {
	relay := flag.String("relay", "", "DERP hostname with optional TLS port")
	flag.Parse()
	runUI(strings.TrimSpace(*relay))
}
