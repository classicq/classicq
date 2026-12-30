// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

// Package hud draws what a player reads off the screen during a game: the
// status bar with health, armor, ammunition and the inventory, the frag
// counts next to it, the scoreboards, and the screens between levels. A HUD
// reads the state of the client and draws through the renderer; when it
// draws and how tall the bar is are up to the screen. From cl_sbar.c.
package hud
