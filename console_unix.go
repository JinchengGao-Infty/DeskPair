//go:build linux || darwin

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	"unicode"

	"golang.org/x/term"
)

func runConsole(relay string, legacy bool) error {
	in, err := os.Stdin.Stat()
	if err != nil {
		return err
	}
	out, err := os.Stdout.Stat()
	if err != nil {
		return err
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) || !os.SameFile(in, out) {
		return errors.New("请在同一个交互式终端中查看并审批命令，不能重定向输入或输出")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGHUP, syscall.SIGTERM, syscall.SIGTSTP)
	defer cancel()
	write := func(format string, args ...any) {
		if err != nil {
			return
		}
		if _, err = fmt.Printf(format, args...); err != nil {
			cancel()
		}
	}
	write("DeskPair · 终端协助 · 最长 30 分钟\n默认逐条确认。你可以为列出的只读检查单独授权。输入 q 并回车或按 Ctrl+C 结束协助。\n")
	if legacy {
		write("兼容模式 · Upterm 中继可查看命令和结果。\n")
	} else {
		write("端到端加密 · 正在建立连接…\n")
	}
	if err != nil {
		return err
	}

	lines := make(chan string)
	go func() {
		defer cancel()
		reader := bufio.NewReader(os.Stdin)
		for {
			line, readErr := reader.ReadSlice('\n')
			if readErr != nil { // Never accept an incomplete line on hangup.
				return
			}
			text := strings.TrimSpace(string(line))
			if text == "q" {
				return
			}
			select {
			case lines <- text:
			case <-ctx.Done():
				return
			}
		}
	}()

	events := make(chan event, 16)
	go serve(ctx, events, relay, legacy)
	var pending chan decision
	var number int
	var allow, session string
	var revoke func()
	clearGrant := func() {
		if revoke != nil {
			revoke()
			revoke = nil
		}
	}
	defer clearGrant()
	input := lines
	done := ctx.Done()
	var shutdown <-chan time.Time
	for {
		select {
		case <-done:
			clearGrant()
			pending = nil
			done = nil
			shutdown = time.After(5 * time.Second)
		case <-shutdown:
			return errors.New("等待协助连接关闭超时")
		case line := <-input:
			if ctx.Err() != nil {
				continue
			}
			if line == "revoke" {
				if revoke == nil {
					write("当前没有生效的诊断授权。\n")
				} else {
					clearGrant()
					write("已撤销本次诊断授权，后续命令恢复逐条确认。\n")
				}
				if pending != nil {
					write("请求 #%d 仍待确认。\n", number)
				}
				continue
			}
			switch {
			case pending == nil:
				write("当前没有待审批的命令。输入 q 结束协助。\n")
				continue
			case line == "n":
				pending <- denyCommand
			case line == allow:
				pending <- allowOnce
			case session != "" && line == session:
				pending <- allowDiagnostics
				// Queue an immediate "revoke" until the grant or expiry arrives.
				input = nil
			default:
				write("未授权。请核对当前请求编号，输入 %s 允许或输入 n 拒绝。\n", allow)
				continue
			}
			pending = nil
		case e := <-events:
			if e.kind == "end" {
				if e.failed && err == nil {
					return errors.New(consoleText(e.text))
				}
				write("\n%s\n", consoleText(e.text))
				return err
			}
			if ctx.Err() != nil {
				if e.kind == "granted" {
					e.revoke()
				}
				continue
			}
			switch e.kind {
			case "ready":
				write("\n请只把下一行邀请私发给可信的协助者。首次批准前，请通过可信渠道核对 SSH 公钥指纹。\n%s\n\n", consoleText(e.text))
			case "path":
				write("端到端加密 · %s\n", e.text)
			case "log":
				write("%s\n", e.text)
			case "granted":
				revoke = e.revoke
				input = lines
				write("%s\n公钥指纹  %s\n输入 revoke 随时恢复逐条确认。\n", e.text, e.peer)
			case "request":
				if pending != nil {
					e.answer <- denyCommand
					continue
				}
				// Never reuse a number, even when the previous request timed out.
				number++
				allow = fmt.Sprintf("allow %d", number)
				session = ""
				write("\n请求 #%d · sh\n公钥指纹  %s\n%s\n", number, e.peer, e.text)
				if e.scope != "" {
					session = fmt.Sprintf("session %d", number)
					write("\n可授权的只读检查范围\n%s\n\n", e.scope)
				}
				write("输入 %s 允许本次命令，输入 n 拒绝，输入 q 结束协助。\n", allow)
				if session != "" {
					write("输入 %s 允许同一公钥在本次协助中重复执行以上只读检查。其他命令仍需逐条确认，可随时输入 revoke 撤销授权。\n", session)
				}
				pending = e.answer
			case "clear":
				input = lines
				if pending == e.answer {
					pending = nil
				}
			}
		}
	}
}

// Relay-provided text must not control the terminal. Commands are already
// validated by CheckPermission and displayed verbatim.
func consoleText(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return '�'
		}
		return r
	}, s)
}
