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
