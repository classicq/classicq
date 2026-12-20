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

package engine

import (
	"fmt"

	"github.com/classicq/classicq/internal/dump"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/render"
)

// The records that read the client state; the file and the format are in
// package dump.

func hv(v qmath.Vec3) string {
	return dump.Float32Hex(v[0]) + " " + dump.Float32Hex(v[1]) + " " + dump.Float32Hex(v[2])
}

func dump_modelIndex(m *model.Model) int {
	if m == nil {
		return -1
	}
	for i := range cl.model_precache {
		if cl.model_precache[i] == m {
			return i
		}
	}
	return -2
}

func dump_visents(name string, list []render.Entity_t) {
	fmt.Fprintf(dump.Writer, "R %s %d\n", name, len(list))
	for i := range list {
		e := &list[i]
		fmt.Fprintf(dump.Writer, "r %d %d %d %s %d %s %s\n",
			dump_modelIndex(e.Model), e.Frame, e.Oldframe, dump.Float32Hex(e.Framelerp), e.Skinnum, hv(e.Origin), hv(e.Angles))
	}
}

// after CL_EmitEntities in CL_Frame, while the client is active
func Dump_Frame() {
	if dump.Writer == nil || cls.state != ca_active {
		return
	}
	w := dump.Writer

	fmt.Fprintf(w, "F %d rt=%s dt=%s ct=%s pc=%d vs=%d tr=%d ac=%d\n",
		cls.framecount, dump.Float64Hex(cls.realtime), dump.Float64Hex(cls.demotime), dump.Float64Hex(cl.time), cl.parsecount, cl.validsequence, spec_track, autocam)
	fmt.Fprintf(w, "V %s %s %s %s\n", hv(cl.simorg), hv(cl.simvel), hv(cl.simangles), hv(cl.viewangles))

	fmt.Fprintf(w, "S")
	for i := 0; i < protocol.MaxStats; i++ {
		fmt.Fprintf(w, " %d", cl.stats[i])
	}
	fmt.Fprintf(w, "\n")

	pe := &cl.frames[cl.validsequence&protocol.UpdateMask].packet_entities
	fmt.Fprintf(w, "E %d\n", pe.Count)
	for i := 0; i < pe.Count; i++ {
		s := &pe.Entities[i]
		fmt.Fprintf(w, "e %d %d %d %d %d %d %s %s\n",
			s.Number, s.ModelIndex, s.Frame, s.SkinNum, s.Colormap, s.Effects, hv(s.Origin), hv(s.Angles))
	}

	frame := &cl.frames[cl.parsecount&protocol.UpdateMask]
	for i := 0; i < protocol.MaxClients; i++ {
		s := &frame.playerstate[i]
		if s.messagenum != cl.parsecount {
			continue
		}
		fmt.Fprintf(w, "P %d %d %d %d %d %d %d %d %d %s %s %s\n",
			i, s.messagenum, s.modelindex, s.frame, s.skinnum, s.effects, s.flags, s.weaponframe, s.pm_type,
			hv(s.origin), hv(s.velocity), hv(s.viewangles))
	}

	dump_visents("first", cl_scene.FirstPass)
	dump_visents("vis", cl_scene.Entities)
	dump_visents("alpha", cl_scene.Alpha)
}

// replaces the wall clock main loop: one frame to start the demo from the
// command line, then fixed steps until it ends
func Dump_Main() {
	dt := dump.FrameTime()

	Host_Frame(dt)
	for frames := 0; cls.demoplayback && frames < 1000000; frames++ {
		Host_Frame(dt)
	}

	dump.Close()
	Host_Quit()
}
