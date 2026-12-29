// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

package input

import (
	"github.com/classicq/classicq/internal/cvar"
)

var repeats [256]int // if > 1, it is autorepeating
var pressed [256]bool

// Down reports whether a key is held down.
func Down(k Key) bool {
	return pressed[k]
}

// SetDown records a key going down or up. It returns the repeat count of
// the key, above one while it autorepeats and zero once it is up.
func SetDown(k Key, down bool) int {
	pressed[k] = down
	if !down {
		repeats[k] = 0
		return 0
	}
	repeats[k]++
	return repeats[k]
}

// ClearRepeats forgets the repeat counts of all keys.
func ClearRepeats() {
	repeats = [256]int{}
}

var wheelFactor = cvar.Var{Name: "m_wheel_factor", Default: "0"}

var wheelState int

// WheelStep counts a wheel event against m_wheel_factor and reports whether
// it goes through. Other keys always do.
func WheelStep(k Key, down bool) bool {
	if k != KeyWheelDown && k != KeyWheelUp {
		return true
	}

	factor := int(wheelFactor.Float())
	if factor > 0 {
		if k == KeyWheelDown {
			if down {
				wheelState--
			}

			if wheelState > -factor {
				return false
			}
		}

		if k == KeyWheelUp {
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
