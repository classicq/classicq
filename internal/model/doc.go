// Copyright (C) 1996-1997 Id Software, Inc.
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

// Package model loads Quake maps, alias models and sprites into memory and
// keeps them by name: the geometry and the BSP tree of a map, its collision
// hulls, visibility and lighting, the frames and skins of the models. It does
// not draw. Textures go to the renderer while a file is parsed, through the
// Host the engine passes to Init, and come back as texture numbers. From
// r_model.c and r_mesh.c.
package model
