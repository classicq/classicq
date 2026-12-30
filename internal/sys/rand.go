// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

package sys

var randSeed uint32 = 1

// Srand seeds Rand.
func Srand(seed uint32) {
	randSeed = seed
}

// Rand is the rand() of the Microsoft runtime, kept because its exact
// sequence shows in the game.
func Rand() int {
	randSeed = randSeed*214013 + 2531011
	return int((randSeed >> 16) & 0x7fff)
}
