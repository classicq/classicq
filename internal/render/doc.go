// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

// Package render draws the game. A Renderer owns the graphics device, loads
// the textures, and turns the Scene the client fills each frame into batches
// for the device: the world with its lightmaps, the models and sprites, the
// particles and the sky, then the 2D layer of pictures and text that the
// status bar, the menus and the console draw through it. It knows nothing of
// the client: what to draw comes in the Scene, the map in NewMap, the window
// in Open. Without a device a frame is recorded all the same and goes
// nowhere. From gpu_*.c, r_*.c, skin.c and vid.c.
package render
