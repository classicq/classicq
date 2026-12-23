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

package host

import (
	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/render"
)

// clientHost is the client.Host: the menu and the screen as the client
// calls them.
type clientHost struct{}

func (clientHost) Quit() {
	menus.AskQuit()
}

func (clientHost) Screenshot(name string) int {
	return scr.Screenshot(name)
}

// menuHost is the menu.Host: the host and the screen as the menu calls them.
type menuHost struct{}

func (menuHost) Quit() {
	Quit()
}

func (menuHost) RestartVideo() {
	restartVideo()
}

func (menuHost) HideConsole() {
	scr.HideConsole()
}

// modelHost is the model.Host: the client and the renderer as the model
// loader calls them.
type modelHost struct{}

func (modelHost) FileLoaded(name string, data []byte) {
	cl.ModelFileLoaded(name, data)
}

func (modelHost) MapName() string {
	return client.MapName.String()
}

func (modelHost) MapGroup(mapName string) (string, bool) {
	var system bool
	group := cl.MapGroupName(mapName, &system)
	return group, system
}

func (modelHost) PlayerSkin(pixels []byte, width, height int) {
	renderer.SetDefaultSkin(pixels, width, height)
}

func (h modelHost) LoadTexture(mod *model.Model, tx *model.Texture, mt []byte, offsets [model.MipLevels]uint32, nodata int) {
	mapName := h.MapName()
	group, _ := h.MapGroup(mapName)
	renderer.LoadModelTexture(mod, tx, mt, offsets, nodata, mapName, group)
}

func (modelHost) LoadSkin(mod *model.Model, identifier string, width, height int, pixels []byte) (int, int) {
	return renderer.LoadModelSkin(mod, identifier, width, height, pixels)
}

func (modelHost) LoadSpriteFrame(mod *model.Model, identifier string, width, height int, pixels []byte) int {
	return renderer.LoadSpriteFrame(mod, identifier, width, height, pixels)
}

func (modelHost) SetSkyName(name string) {
	render.SkyName.Set(name)
}

func (modelHost) Subdivide(mod *model.Model, surf *model.Surface) {
	render.SubdivideSurface(mod, surf)
}
