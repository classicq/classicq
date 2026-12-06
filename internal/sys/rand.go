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

package sys

// The generator of the Windows C runtime, kept because its exact sequence
// shows in the game.

var randSeed uint32 = 1

// Srand seeds the generator.
func Srand(seed uint32) {
	randSeed = seed
}

// Rand returns the next number of the sequence.
func Rand() int {
	randSeed = randSeed*214013 + 2531011
	return int((randSeed >> 16) & 0x7fff)
}
