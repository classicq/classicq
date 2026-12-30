// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

// Package window is the window the game runs in. A Window opens and closes
// the SDL window, hands out its key events and mouse movement, holds the
// mouse for the game, and reaches the title and the clipboard. The graphics
// device that draws into it belongs to the renderer. With -nodisplay there
// is no window, only its size. From vid.c and vid_sdl.c.
package window
