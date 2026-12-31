// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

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

func (clientHost) Screenshot(name string) error {
	return scr.Screenshot(name)
}

// menuHost is the menu.Host: the host and the screen as the menu calls them.
type menuHost struct{}

func (menuHost) Quit() {
	Quit()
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
	return cl.MapGroups.MapGroupName(mapName)
}

func (modelHost) PlayerSkin(pixels []byte, width, height int) {
	renderer.SetDefaultSkin(pixels, width, height)
}

func (h modelHost) LoadTexture(mod *model.Model, tx *model.Texture, mt []byte, offsets [model.MipLevels]uint32, noData bool) {
	mapName := h.MapName()
	group, _ := h.MapGroup(mapName)
	renderer.LoadModelTexture(mod, tx, mt, offsets, noData, mapName, group)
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
