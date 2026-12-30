// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

package console

import (
	"fmt"
	"sync"

	"github.com/classicq/classicq/internal/sys"
)

var mu sync.Mutex

const maxPrint = 4096

// Redirect receives every printed line instead of the console and the log
// when it is set. The tests capture output through it.
var Redirect func(string)

// Printf prints to the console, to standard output and to the log. It may
// be called from any goroutine.
func Printf(format string, a ...any) {
	msg := fmt.Sprintf(format, a...)
	if len(msg) > maxPrint-1 {
		msg = msg[:maxPrint-1]
	}

	mu.Lock()
	defer mu.Unlock()

	if Redirect != nil {
		Redirect(msg)
		return
	}

	// also echo to debugging console
	sys.Printf("%s", msg)

	// write it to the scrollable buffer
	Print(msg)
}

// Developer reports whether DPrintf prints. The cvar package points it at
// the developer variable.
var Developer = func() bool { return false }

// DPrintf is Printf for messages shown only in developer mode.
func DPrintf(format string, a ...any) {
	if !Developer() {
		return
	}
	Printf(format, a...)
}

// ErrorPrintf is Printf with a red "Error: " in front.
func ErrorPrintf(format string, a ...any) {
	msg := fmt.Sprintf(format, a...)
	if len(msg) > maxPrint-1 {
		msg = msg[:maxPrint-1]
	}

	mu.Lock()
	defer mu.Unlock()

	if Redirect != nil {
		Redirect(msg)
		return
	}

	sys.Printf("Error: %s", msg)

	Print("&cf00Error: ")
	Print(msg)
}
