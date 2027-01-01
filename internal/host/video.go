// Copyright (C) 2006-2007 Mark Olsen
// SPDX-License-Identifier: GPL-2.0-or-later

package host

import (
	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/sys"
)

// videoRestarted makes the next frame let go of the keys, as a change of
// focus does.
var videoRestarted bool

// openVideo opens the window, starts the renderer in it and has everything
// that draws load its pictures.
func openVideo() {
	if err := win.Open(); err != nil {
		sys.Fatalf("%v", err)
	}

	if gamma, ok := renderer.Open(&win); ok {
		client.Gamma.SetDefault(gamma)
	}

	menus.LoadPictures()
	statusBar.LoadPictures()
	scr.LoadPictures()
}

// closeVideo frees what openVideo loaded, the models with it, and
// closes the window.
func closeVideo() {
	renderer.ShutdownSkins()
	model.Clear()
	scr.FreePictures()
	statusBar.FreePictures()
	menus.FreePictures()
	renderer.Close()
	win.Close()
}

// restartVideo reopens the window with the current video settings and
// loads the models of the map again.
func restartVideo() {
	if !renderer.IsOpen() {
		return
	}

	closeVideo()
	openVideo()

	if err := cl.ReloadModels(); err != nil {
		console.Printf("Couldn't reload a model: %v\n", err)
		cl.EndGame()
		return
	}

	videoRestarted = true
}
