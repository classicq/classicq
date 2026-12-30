// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

// Package model loads Quake maps, alias models and sprites into memory and
// keeps them by name: the geometry and the BSP tree of a map, its collision
// hulls, visibility and lighting, the frames and skins of the models. It does
// not draw. Textures go to the renderer while a file is parsed, through the
// Host the engine passes to Init, and come back as texture numbers. From
// r_model.c and r_mesh.c.
package model
