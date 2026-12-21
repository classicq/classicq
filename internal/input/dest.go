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
