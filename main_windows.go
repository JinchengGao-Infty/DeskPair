package main

import (
	"flag"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const exampleCommand = "Get-Date"

func idleCommand() ([]string, error) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, err
	}
	return []string{filepath.Join(system, "cmd.exe"), "/D", "/C", "pause"}, nil
}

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

func main() {
	relay := flag.String("relay", "", "DERP hostname with optional TLS port")
	flag.Parse()
	runUI(strings.TrimSpace(*relay))
}
