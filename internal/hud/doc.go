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

// Package hud draws what a player reads off the screen during a game: the
// status bar with health, armour, ammunition and the inventory, the frag
// counts next to it, the scoreboards, and the screens between levels. A HUD
// reads the state of the client and draws through the renderer; when it
// draws and how tall the bar is are up to the screen. From cl_sbar.c.
package hud
