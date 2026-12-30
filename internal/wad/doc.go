// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

// Package wad reads the two kinds of wad files the client uses: the WAD2
// file with the 2D pictures and the console charset (gfx.wad), which is kept
// in memory, and the WAD3 texture wads that Half-Life maps refer to, which
// are read lump by lump from disk. Turning the data into textures is up to
// the renderer. From wad.c.
package wad
