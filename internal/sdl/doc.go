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

// Package sdl is a thin purego binding to the SDL3 functions classicQ uses.
//
// Functions, types and constants carry the names of the SDL headers without
// the SDL_ prefix, so a name here is the name to look up in the SDL
// documentation; the constants stay in capitals for that reason. Signatures
// and struct layouts mirror the C ones.
//
// The declarations came out of the SDL 3.4 headers and are kept by hand: a
// new function goes into the variable list and into register the way the
// others are. All calls must happen on the main thread.
package sdl
