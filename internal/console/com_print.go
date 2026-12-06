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

// common.c: console printing and the server-side redirect

var com_mutex sync.Mutex

const MAXPRINTMSG = 4096

var Rd_print func(string)

// Only the server ever redirects; the client build keeps these for parity.
func Com_BeginRedirect(RedirectedPrint func(string)) {
	com_mutex.Lock()
	Rd_print = RedirectedPrint
	com_mutex.Unlock()
}

func Com_EndRedirect() {
	com_mutex.Lock()
	Rd_print = nil
	com_mutex.Unlock()
}

// All console printing must go through this in order to be logged to disk
func Com_Printf(format string, a ...any) {
	msg := fmt.Sprintf(format, a...)
	if len(msg) > MAXPRINTMSG-1 {
		msg = msg[:MAXPRINTMSG-1]
	}

	com_mutex.Lock()
	defer com_mutex.Unlock()

	if Rd_print != nil {
		// add to redirected message
		Rd_print(msg)
		return
	}

	// also echo to debugging console
	sys.Sys_Printf("%s", msg)

	// write it to the scrollable buffer
	Con_Print(msg)
}

func Com_ErrorPrintf(format string, a ...any) {
	msg := fmt.Sprintf(format, a...)
	if len(msg) > MAXPRINTMSG-1 {
		msg = msg[:MAXPRINTMSG-1]
	}

	com_mutex.Lock()
	defer com_mutex.Unlock()

	if Rd_print != nil {
		Rd_print(msg)
		return
	}

	sys.Sys_Printf("Error: %s", msg)

	Con_Print("&cf00Error: ")
	Con_Print(msg)
}
