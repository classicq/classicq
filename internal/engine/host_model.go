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

package engine

import (
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/render"
)

// the client and the renderer as the model loader calls them
type modelHost struct{}

func (modelHost) FileLoaded(name string, data []byte) {
	CL_ModelFileLoaded(name, data)
}

func (modelHost) MapName() string {
	return mapname.String()
}

func (modelHost) MapGroup(mapname string) (string, bool) {
	var system bool
	group := TP_GetMapGroupName(mapname, &system)
	return group, system
}

func (modelHost) PlayerSkin(pixels []byte, width, height int) {
	renderer.Skin_SetDefault(pixels, uint(width), uint(height))
}

func (h modelHost) LoadTexture(mod *model.Model, tx *model.Texture, mt []byte, offsets [model.MipLevels]uint32, nodata int) {
	mapname := h.MapName()
	group, _ := h.MapGroup(mapname)
	renderer.R_LoadModelTexture(mod, tx, mt, offsets, nodata, mapname, group)
}

func (modelHost) LoadSkin(mod *model.Model, identifier string, width, height int, pixels []byte) (int, int) {
	return renderer.R_LoadModelSkin(mod, identifier, width, height, pixels)
}

func (modelHost) LoadSpriteFrame(mod *model.Model, identifier string, width, height int, pixels []byte) int {
	return renderer.R_LoadModelSpriteFrame(mod, identifier, width, height, pixels)
}

func (modelHost) SetSkyName(name string) {
	render.R_skyname.Set(name)
}

func (modelHost) Subdivide(mod *model.Model, surf *model.Surface) {
	render.R_SubdivideSurface(mod, surf)
}
