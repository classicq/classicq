// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

// Package wad reads the two kinds of wad files the client uses. The WAD2
// file with the 2D pictures and the console charset (gfx.wad) is kept in
// memory. The WAD3 texture wads that Half-Life maps refer to are read lump
// by lump from disk. Turning the data into textures is up to the renderer.
// From wad.c.
package wad
