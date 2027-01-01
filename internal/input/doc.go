// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

// Package input holds the keyboard and mouse state of the client: the key
// numbers and their names, the commands bound to keys, the keys that are
// down, the mouse that turns movement into view angles, and the queue that
// translates SDL events into key events. Where key presses go (console, menu
// or game) is kept here as well, but acting on it is up to the callers. From
// keys.c, mouse.c and the event loop of vid_sdl.c.
package input
