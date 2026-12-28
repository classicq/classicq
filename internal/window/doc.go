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

// Package window is the window the game runs in. A Window opens and closes
// the SDL window, hands out its key events and mouse movement, holds the
// mouse for the game, and reaches the title and the clipboard. The graphics
// device that draws into it belongs to the renderer. With -nodisplay there
// is no window, only its size. From vid.c and vid_sdl.c.
package window
