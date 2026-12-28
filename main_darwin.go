package main

import "flag"

var terminal = flag.Bool("terminal", false, "run with attended terminal prompts instead of the Mac window")

func start(relay string, legacy bool) error {
	if *terminal || legacy {
		return runConsole(relay, legacy)
	}
	runUI(relay)
	return nil
}

func init() {
	checks = append(checks, check{"macOS 版本", "sw_vers -productVersion", []string{"/usr/bin/sw_vers", "-productVersion"}})
}
