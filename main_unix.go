//go:build linux || darwin

package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
)

const exampleCommand = "date"

func idleCommand() ([]string, error) {
	return []string{"/bin/cat"}, nil
}

func main() {
	relay := flag.String("relay", "", "DERP hostname with optional TLS port")
	legacy := flag.Bool("upterm", false, "use the legacy Upterm relay in terminal mode (relay sees content)")
	licenses := flag.Bool("licenses", false, "print license notices and exit")
	flag.Parse()
	if *licenses {
		for _, text := range [][]byte{notice, license, notices} {
			os.Stdout.Write(text)
		}
		return
	}
	if flag.NArg() != 0 || (*legacy && *relay != "") {
		flag.Usage()
		os.Exit(2)
	}
	target := strings.TrimSpace(*relay)
	if err := start(target, *legacy); err != nil {
		fmt.Fprintln(os.Stderr, "DeskPair:", err)
		os.Exit(1)
	}
}

// Use the system utilities directly for these checks, independent of PATH
// and the user's shell. No remote argument is passed to these programs.
var checks = []check{
	{"本地时间", "date", []string{"/bin/date"}},
	{"UTC 时间", "date -u", []string{"/bin/date", "-u"}},
	{"系统与架构", "uname -sm", []string{"/usr/bin/uname", "-sm"}},
	{"内核版本", "uname -r", []string{"/usr/bin/uname", "-r"}},
	{"处理器架构", "uname -m", []string{"/usr/bin/uname", "-m"}},
	{"运行时间与负载", "uptime", []string{"/usr/bin/uptime"}},
	{"根分区空间", "df -h /", []string{"/bin/df", "-h", "/"}},
}

func (a *approvals) FixedCommand(raw string) []string {
	if c := diagnostic(raw); c != nil {
		return c.argv
	}
	return nil
}
