package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>

void dpRun(const char *relay);
void dpShow(const char *kind, const char *text, const char *peer);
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
	cancel context.CancelFunc
	events chan event
	answer chan bool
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
	macSession.answer = nil
}

//export dpAnswer
func dpAnswer(allow C.int) {
	if answer := macSession.answer; answer != nil {
		macSession.answer = nil
		answer <- allow != 0
	}
}

//export dpTick
func dpTick() {
	q := macSession.events
	for n := len(q); n > 0; n-- {
		e := <-q
		switch e.kind {
		case "request":
			if macSession.cancel == nil || macSession.answer != nil {
				e.answer <- false
				continue
			}
			macSession.answer = e.answer
		case "clear":
			if macSession.answer != e.answer {
				continue
			}
			macSession.answer = nil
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
	kind, text, peer := C.CString(e.kind), C.CString(e.text), C.CString(e.peer)
	defer C.free(unsafe.Pointer(kind))
	defer C.free(unsafe.Pointer(text))
	defer C.free(unsafe.Pointer(peer))
	C.dpShow(kind, text, peer)
}
