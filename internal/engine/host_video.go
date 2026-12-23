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

package engine

import (
	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/protocol"
)

// Host_VideoOpen opens the display and has everything that draws load its
// pictures.
func Host_VideoOpen() {
	if gamma, ok := renderer.Open(); ok {
		client.Gamma.SetDefault(gamma)
	}

	menus.LoadPictures()
	statusBar.LoadPictures()
	scr.LoadPictures()
}

// Host_VideoClose frees what Host_VideoOpen loaded, the models with it, and
// closes the display.
func Host_VideoClose() {
	renderer.ShutdownSkins()
	model.Clear()
	scr.FreePictures()
	statusBar.FreePictures()
	menus.FreePictures()
	renderer.Close()
}

// Host_VideoRestart reopens the display with the current video settings and
// loads the models of the map again.
func Host_VideoRestart() {
	if !renderer.IsOpen() {
		return
	}

	Host_VideoClose()
	Host_VideoOpen()

	for i := 1; i < protocol.MaxModels; i++ {
		if cl.Game.ModelNames[i] == "" {
			break
		}

		cl.Game.Models[i] = model.ForName(cl.Game.ModelNames[i], false)
		if cl.Game.Models[i] == nil {
			console.Printf("Unable to reload model '%s'.\n", cl.Game.ModelNames[i])
			cl.EndGame()
			return
		}
	}

	if cl.Game.Models[1] != nil {
		cl.Game.WorldModel = cl.Game.Models[1]
		renderer.NewMap(cl.Game.WorldModel, cl.Game.Models[:])
		renderer.FlatNewMap(client.MapName.String())
		cl.SetSolidEntities() // cl_pmove.physents still point at the models Mod_ClearAll freed
	}

	cl.ClearTempEntities() /* Not the prettiest, but the safest for now... */

	renderer.Restarted()
}
