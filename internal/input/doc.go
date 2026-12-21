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

// Package input holds the keyboard and mouse state of the client: the key
// numbers and their names, the commands bound to keys, which keys are down,
// the mouse that turns movement into view angles, and the queue that
// translates SDL events into key events. Where key presses go (console, menu
// or game) is kept here as well; acting on it is up to the callers. From
// keys.c, mouse.c and the event loop of vid_sdl.c.
package input
