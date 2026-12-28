package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>

void dpRun(const char *relay);
void dpShow(const char *kind, const char *text, const char *peer, const char *scope);
*/
import "C"

import (
	"context"
	"runtime"
	"unsafe"
)

func init() {
	// The goroutine that calls NSApplication.run must stay on the initial thread.
	runtime.LockOSThread()
}

func runUI(relay string) {
	value := C.CString(relay)
	defer C.free(unsafe.Pointer(value))
	C.dpRun(value)
}

// Only AppKit's main thread touches this state. The host receives its own queue
// on every reconnect, so an old approval can never carry over.
var macSession struct {
	cancel  context.CancelFunc
	events  chan event
	pending *event
	revoke  func()
}

//export dpStart
func dpStart(relay *C.char, legacy C.int) {
	ctx, cancel := context.WithCancel(context.Background())
	macSession.cancel = cancel
	macSession.events = make(chan event, 32)
	go serve(ctx, macSession.events, C.GoString(relay), legacy != 0)
}

//export dpStop
func dpStop() {
	if macSession.cancel != nil {
		macSession.cancel()
		macSession.cancel = nil
	}
	macSession.pending = nil
	dpRevoke()
}

//export dpAnswer
func dpAnswer(allow C.int) {
	if allow != 0 {
		answerMacRequest(allowOnce)
	} else {
		answerMacRequest(denyCommand)
	}
}

//export dpGrant
func dpGrant() {
	if p := macSession.pending; p != nil && p.scope != "" && macSession.revoke == nil {
		answerMacRequest(allowDiagnostics)
	}
}

func answerMacRequest(choice decision) {
	if p := macSession.pending; p != nil {
		macSession.pending = nil
		p.answer <- choice
	}
}

//export dpRevoke
func dpRevoke() {
	if revoke := macSession.revoke; revoke != nil {
		macSession.revoke = nil
		revoke()
	}
}

//export dpTick
func dpTick() {
	q := macSession.events
	for n := len(q); n > 0; n-- {
		e := <-q
		switch e.kind {
		case "request":
			if macSession.cancel == nil || macSession.pending != nil {
				e.answer <- denyCommand
				continue
			}
			macSession.pending = &e
		case "clear":
			if macSession.pending == nil || macSession.pending.answer != e.answer {
				continue
			}
			macSession.pending = nil
		case "granted":
			if macSession.cancel == nil {
				e.revoke()
				continue
			}
			macSession.revoke = e.revoke
		case "end":
			dpStop()
			macSession.events = nil
			showMacEvent(e) // This may immediately start the next session.
			return
		}
		showMacEvent(e)
	}
}

func showMacEvent(e event) {
	kind, text, peer, scope := C.CString(e.kind), C.CString(e.text), C.CString(e.peer), C.CString(e.scope)
	defer C.free(unsafe.Pointer(kind))
	defer C.free(unsafe.Pointer(text))
	defer C.free(unsafe.Pointer(peer))
	defer C.free(unsafe.Pointer(scope))
	C.dpShow(kind, text, peer, scope)
}
