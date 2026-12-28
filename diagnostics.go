package main

import (
	"strings"
	"sync/atomic"
)

type decision uint8

const (
	denyCommand decision = iota
	allowOnce
	allowDiagnostics
)

// Keep the local consent text and exact request matching on one list. No
// prefix matching, normalization, tokenization or user-supplied parameters.
type check struct {
	name, command string
	argv          []string
}

func diagnostic(raw string) *check {
	for i := range checks {
		if checks[i].command == raw {
			return &checks[i]
		}
	}
	return nil
}

func diagnosticScope() string {
	lines := make([]string, 0, len(checks))
	for _, c := range checks {
		lines = append(lines, c.name+"   "+c.command)
	}
	return strings.Join(lines, "\n")
}

// One grant per DeskPair invitation. The UI may revoke concurrently with a
// request. An old revoke callback must not clear a newer grant.
type diagnosticGrant struct {
	active atomic.Bool
}

func (g *diagnosticGrant) revoke() { g.active.Store(false) }
