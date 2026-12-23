// Copyright (C) 2026 classicQ contributors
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

// Package screen puts a frame together: the view of the game from the
// renderer, the status bar, the small readouts over the view, the console
// and the menu on top. It also decides where a key goes (console, chat line,
// menu, server browser or game), edits the console line with its history
// and completion, draws the console text and writes screenshots. From
// cl_screen.c, the drawing half of console.c and the console half of keys.c.
package screen
