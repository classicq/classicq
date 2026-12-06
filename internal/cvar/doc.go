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

// Package cvar is the registry of console variables. A Var is declared
// with its name and default, registered once at startup in the order the
// host fixes, and read through String, Float, Int and Bool; Set runs the
// callbacks, the ruleset check and the userinfo update. The set, toggle,
// inc and cvarlist commands are here as handlers; the command registry
// registers them. From cvar.c and cvar_groups.h.
package cvar
