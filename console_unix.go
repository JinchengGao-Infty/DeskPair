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
	write("DeskPair · 终端协助 · 最长 30 分钟\n每条命令都需要你确认。输入 q 并回车或按 Ctrl+C 结束协助。\n")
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
	var pending chan bool
	var number int
	var allow string
	done := ctx.Done()
	var shutdown <-chan time.Time
	for {
		select {
		case <-done:
			pending = nil
			done = nil
			shutdown = time.After(5 * time.Second)
		case <-shutdown:
			return errors.New("等待协助连接关闭超时")
		case line := <-lines:
			if ctx.Err() != nil {
				continue
			}
			switch {
			case pending == nil:
				write("当前没有待审批的命令。输入 q 结束协助。\n")
			case line == allow || line == "n":
				pending <- line == allow
				pending = nil
			default:
				write("未授权。请核对当前请求编号，输入 %s 允许或输入 n 拒绝。\n", allow)
			}
		case e := <-events:
			if e.kind == "end" {
				if e.failed && err == nil {
					return errors.New(consoleText(e.text))
				}
				write("\n%s\n", consoleText(e.text))
				return err
			}
			if ctx.Err() != nil {
				continue
			}
			switch e.kind {
			case "ready":
				write("\n请只把下一行邀请私发给可信的协助者。首次批准前，请通过可信渠道核对 SSH 公钥指纹。\n%s\n\n", consoleText(e.text))
			case "path":
				write("端到端加密 · %s\n", e.text)
			case "log":
				write("%s\n", e.text)
			case "request":
				if pending != nil {
					e.answer <- false
					continue
				}
				// Never reuse a number, even when the previous request timed out.
				number++
				allow = fmt.Sprintf("allow %d", number)
				write("\n请求 #%d · sh\n公钥指纹  %s\n%s\n输入 %s 允许本次命令，输入 n 拒绝，输入 q 结束协助。\n", number, e.peer, e.text, allow)
				pending = e.answer
			case "clear":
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
