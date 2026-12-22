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
	cl.V_UpdatePalette(true)
	if gamma, ok := renderer.Open(); ok {
		client.V_gamma.SetDefault(gamma)
	}

	M_VidInit()
	Sbar_Init()
	SCR_Init()
}

// Host_VideoClose frees what Host_VideoOpen loaded, the models with it, and
// closes the display.
func Host_VideoClose() {
	renderer.ShutdownSkins()
	model.Clear()
	SCR_Shutdown()
	Sbar_Shutdown()
	M_VidShutdown()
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
		if cl.Cl.Model_name[i] == "" {
			break
		}

		cl.Cl.Model_precache[i] = model.ForName(cl.Cl.Model_name[i], false)
		if cl.Cl.Model_precache[i] == nil {
			console.Printf("Unable to reload model '%s'.\n", cl.Cl.Model_name[i])
			cl.Host_EndGame()
			return
		}
	}

	if cl.Cl.Model_precache[1] != nil {
		cl.Cl.Worldmodel = cl.Cl.Model_precache[1]
		renderer.NewMap(cl.Cl.Worldmodel, cl.Cl.Model_precache[:])
		renderer.FlatNewMap(client.Mapname.String())
		cl.CL_SetSolidEntities() // cl_pmove.physents still point at the models Mod_ClearAll freed
	}

	cl.CL_ClearTEnts() /* Not the prettiest, but the safest for now... */

	renderer.Restarted()
}
