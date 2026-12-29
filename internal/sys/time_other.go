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

//go:build !windows

package sys

import "time"

var startTime = time.Now()

// Seconds returns a monotonic time in seconds. Only differences mean
// anything.
func Seconds() float64 {
	return time.Since(startTime).Seconds()
}

// Micros returns the clock of Seconds in microseconds.
func Micros() uint64 {
	return uint64(time.Since(startTime).Microseconds())
}
