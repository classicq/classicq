// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

// Package screen puts a frame together: the view of the game from the
// renderer, the status bar, the small readouts over the view, the console
// and the menu on top. It also decides where a key goes (console, chat line,
// menu, server browser or game), edits the console line with its history
// and completion, draws the console text and writes screenshots. From
// cl_screen.c, the drawing half of console.c and the console half of keys.c.
package screen
