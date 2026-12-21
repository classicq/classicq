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

package engine

import (
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
)

var (
	registered = cvar.Var{Name: "registered", Default: "0"}
	mapname    = cvar.Var{Name: "mapname", Default: "", Flags: cvar.ROM}
)

var com_serveractive = false

func COM_CheckRegistered() {
	if fs.Exists("gfx/pop.lmp") {
		registered.Set("1")
	}
}

func COM_Init() int {
	cvar.SetGroup(cvar.GroupNone)
	cvar.Register(&cvar.Developer)
	cvar.Register(&registered)
	cvar.Register(&mapname)
	cvar.ResetGroup()
	return 1
}

func COM_Shutdown() {
}
