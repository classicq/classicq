// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

package input

// Dest is where key presses go.
type Dest int

// The places key presses go to.
const (
	DestGame Dest = iota
	DestConsole
	DestMessage
	DestMenu
	DestBrowser
)

// KeyDest is where key presses go now. The client, the menu, the server
// browser and the screen all read it and set it.
var KeyDest Dest
