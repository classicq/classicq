// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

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
