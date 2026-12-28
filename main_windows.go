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

// These whole expressions are the only Windows session checks. Upterm uses
// the system PowerShell executable without profiles or interactive input.
var checks = []check{
	{name: "本地时间", command: "Get-Date"},
	{name: "时区", command: "[TimeZoneInfo]::Local.Id"},
	{name: "系统版本", command: "[Environment]::OSVersion.VersionString"},
	{name: "64 位系统", command: "[Environment]::Is64BitOperatingSystem"},
	{name: "逻辑处理器数", command: "[Environment]::ProcessorCount"},
	{name: "PowerShell 版本", command: "$PSVersionTable.PSVersion"},
}
