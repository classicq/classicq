// Copyright (C) 2006-2007 Mark Olsen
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
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/protocol"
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

	for i := 1; i < protocol.MaxModels; i++ {
		if cl.Game.ModelNames[i] == "" {
			break
		}

		mod, err := model.ForName(cl.Game.ModelNames[i])
		if err != nil {
			console.Printf("Couldn't reload a model: %v\n", err)
			cl.EndGame()
			return
		}
		cl.Game.Models[i] = mod
	}

	if cl.Game.Models[1] != nil {
		cl.Game.WorldModel = cl.Game.Models[1]
		renderer.NewMap(cl.Game.WorldModel, cl.Game.Models[:])
		renderer.FlatNewMap(client.MapName.String())
		cl.SetSolidEntities() // they still point at the freed models
	}

	cl.ClearTempEntities() // so do the beams and explosions

	videoRestarted = true
}
