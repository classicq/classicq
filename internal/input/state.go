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

import (
	"github.com/classicq/classicq/internal/cvar"
)

var repeats [256]int // if > 1, it is autorepeating
var pressed [256]bool

// Down reports whether a key is held down.
func Down(key Key) bool {
	return pressed[key]
}

// SetDown records a key going down or up. It returns the repeat count of
// the key, which is above one while it autorepeats and zero once it is up.
func SetDown(key Key, down bool) int {
	pressed[key] = down
	if !down {
		repeats[key] = 0
		return 0
	}
	repeats[key]++
	return repeats[key]
}

// ClearRepeats forgets the repeat counts of all keys.
func ClearRepeats() {
	repeats = [256]int{}
}

var wheelFactor = cvar.Var{Name: "m_wheel_factor", Default: "0"}

var wheelState int

// WheelStep counts a wheel event against m_wheel_factor and reports whether
// it goes through. Other keys always do.
func WheelStep(key Key, down bool) bool {
	if key != KeyWheelDown && key != KeyWheelUp {
		return true
	}

	factor := int(wheelFactor.Float())
	if factor > 0 {
		if key == KeyWheelDown {
			if down {
				wheelState--
			}

			if wheelState > -factor {
				return false
			}
		}

		if key == KeyWheelUp {
			if down {
				wheelState++
			}

			if wheelState < factor {
				return false
			}
		}

		if !down {
			wheelState = 0
		}
	}

	return true
}
