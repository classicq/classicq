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

// Package wad reads the two kinds of wad files the client uses: the WAD2
// file with the 2D pictures and the console charset (gfx.wad), which is kept
// in memory, and the WAD3 texture wads that Half-Life maps refer to, which
// are read lump by lump from disk. Turning the data into textures is up to
// the renderer. From wad.c.
package wad
