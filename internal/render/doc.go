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

// Package render draws the game. A Renderer owns the window and the graphics
// device, loads the textures, and turns the Scene the client fills each frame
// into batches for the device: the world with its lightmaps, the models and
// sprites, the particles and the sky, then the 2D layer of pictures and text
// that the status bar, the menus and the console draw through it. It knows
// nothing of the client: what to draw comes in the Scene, the map in NewMap.
// Without a device a frame is recorded all the same and goes nowhere. From
// gpu_*.c, r_*.c, skin.c, vid.c and vid_sdl.c.
package render
