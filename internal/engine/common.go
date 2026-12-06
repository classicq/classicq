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
	"fmt"
	"math"
	"math/bits"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
)

var (
	registered = cvar.Var{Name: "registered", Default: "0"}
	mapname    = cvar.Var{Name: "mapname", Default: "", Flags: cvar.ROM}
)

var com_serveractive = false

/*
============================================================================
					BYTE ORDER FUNCTIONS
============================================================================
*/

func ShortSwap(l int16) int16 {
	return int16(bits.ReverseBytes16(uint16(l)))
}

func LongSwap(l int32) int32 {
	return int32(bits.ReverseBytes32(uint32(l)))
}

func FloatSwap(f float32) float32 {
	return math.Float32frombits(bits.ReverseBytes32(math.Float32bits(f)))
}

// The targets are all little endian.
func BigShort(x int16) int16     { return ShortSwap(x) }
func BigLong(x int32) int32      { return LongSwap(x) }
func BigFloat(x float32) float32 { return FloatSwap(x) }

func LittleShort(x int16) int16     { return x }
func LittleLong(x int32) int32      { return x }
func LittleFloat(x float32) float32 { return x }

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

// A Com_Printf that only shows up if the "developer" cvar is set
func Com_DPrintf(format string, a ...any) {
	if cvar.Developer.Float() == 0 {
		return // don't confuse non-developers with techie stuff...
	}
	console.Printf("%s", fmt.Sprintf(format, a...))
}
