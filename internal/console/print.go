// Copyright (C) 1996-1997 Id Software, Inc.
//
// This program is free software; you can redistribute it and/or
// modify it under the terms of the GNU General Public License
// as published by the Free Software Foundation; either version 2
// of the License, or (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.
//
// See the GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program; if not, write to the Free Software
// Foundation, Inc., 59 Temple Place - Suite 330, Boston, MA  02111-1307, USA.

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
