// DeskPair is an attended support window. It never grants a shell.
package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"os"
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
)

//go:embed known_hosts
var authorities []byte

//go:embed THIRD_PARTY.txt
var notices []byte

//go:embed LICENSE
var license []byte

//go:embed NOTICE
var notice []byte

type event struct {
	kind, text, peer string
	answer           chan decision
	scope            string
	revoke           func()
	failed           bool
}

type approvals struct {
	ctx    context.Context
	events chan<- event
	review sync.Mutex
	peer   string
	legacy bool
	grant  *diagnosticGrant
}

func (a *approvals) send(e event) {
	select {
	case a.events <- e:
	case <-a.ctx.Done():
	}
}

func (a *approvals) ClearConnection(string) {} // Grants are tied to the invitation and pinned key.

// Do not render a different command from the one the shell receives.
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
	raw := subjects[0]
	scope := ""
	if !a.legacy && diagnostic(raw) != nil {
		if a.peer == client.Fingerprint && a.grant != nil && a.grant.active.Load() {
			if ctx.Err() != nil || a.ctx.Err() != nil {
				return consent.Deny, consent.ErrDenied
			}
			a.send(event{kind: "log", text: "本次诊断  " + raw})
			if a.grant.active.Load() && ctx.Err() == nil && a.ctx.Err() == nil {
				return consent.AllowConnection, nil
			}
			return consent.Deny, consent.ErrDenied
		}
		scope = diagnosticScope()
	}
	answer := make(chan decision, 1)
	a.send(event{kind: "request", text: raw, peer: client.Fingerprint, answer: answer, scope: scope})
	defer a.send(event{kind: "clear", answer: answer})
	select {
	case <-a.ctx.Done():
		return consent.Deny, a.ctx.Err()
	case <-ctx.Done():
		a.send(event{kind: "log", text: "请求已过期或取消"})
		return consent.Deny, ctx.Err()
	case choice := <-answer:
		allowed := choice == allowOnce || (choice == allowDiagnostics && scope != "")
		if !allowed || ctx.Err() != nil || a.ctx.Err() != nil {
			a.send(event{kind: "log", text: "已拒绝  " + subjects[0]})
			return consent.Deny, consent.ErrDenied
		}
		// Pin the first approved helper for this window. Each subsequent
		// exec still passes through this checker, even on a multiplexed link.
		a.peer = client.Fingerprint
		if choice == allowDiagnostics {
			a.grant = new(diagnosticGrant)
			a.grant.active.Store(true)
			a.send(event{kind: "granted", text: "本次诊断已授权，清单外仍需逐条确认。", peer: a.peer, revoke: a.grant.revoke})
		}
		a.send(event{kind: "log", text: "已允许  " + raw})
		return consent.AllowConnection, nil
	}
}

func serve(parent context.Context, events chan<- event, relay string, legacy bool) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Minute)
	defer cancel()
	a := &approvals{ctx: ctx, events: events, legacy: legacy}
	err := a.run(cancel, relay, legacy)
	message := "已结束协助"
	failed := false
	switch {
	case parent.Err() != nil:
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		message = "30 分钟已到，协助结束"
	case ctx.Err() != nil:
		message = "中继连接已断开，请重新启动"
		failed = true
	case err != nil:
		message = "连接失败，" + err.Error()
		failed = true
	}
	events <- event{kind: "end", text: message, failed: failed}
}

func (a *approvals) run(stop context.CancelFunc, relay string, legacy bool) error {
	idle, err := idleCommand()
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
		Command:            idle,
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
		invitation = "ssh -T -n " + s.GetSshUser() + "@uptermd.upterm.dev " + exampleCommand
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
