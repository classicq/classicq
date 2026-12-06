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
	"github.com/classicq/classicq/internal/qmath"
)

// The records that read the client state; the file and the format are in
// package dump.

func hv(v qmath.Vec3_t) string {
	return dump.Float32Hex(v[0]) + " " + dump.Float32Hex(v[1]) + " " + dump.Float32Hex(v[2])
}

func Dump_Header(demo string) {
	if dump.Writer == nil {
		return
	}
	fmt.Fprintf(dump.Writer, "H %s fps=%d seed=%d\n", demo, dump.FPS, dump.Seed)
}

// start of CL_ParseServerMessage: the netchan sequence and the message size
func Dump_Message(sequence, size int) {
	if dump.Writer == nil {
		return
	}
	fmt.Fprintf(dump.Writer, "M %d %d\n", sequence, size)
}

// every svc_* taken out of the message
func Dump_Svc(cmd int) {
	if dump.Writer == nil {
		return
	}
	fmt.Fprintf(dump.Writer, "m %d\n", cmd)
}

func dump_modelIndex(m *model_t) int {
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

func dump_visents(name string, list *visentlist_t) {
	fmt.Fprintf(dump.Writer, "R %s %d\n", name, list.count)
	for i := 0; i < list.count; i++ {
		e := &list.list[i]
		fmt.Fprintf(dump.Writer, "r %d %d %d %s %d %s %s\n",
			dump_modelIndex(e.model), e.frame, e.oldframe, dump.Float32Hex(e.framelerp), e.skinnum, hv(e.origin), hv(e.angles))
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
	for i := 0; i < MAX_CL_STATS; i++ {
		fmt.Fprintf(w, " %d", cl.stats[i])
	}
	fmt.Fprintf(w, "\n")

	pe := &cl.frames[cl.validsequence&UPDATE_MASK].packet_entities
	fmt.Fprintf(w, "E %d\n", pe.num_entities)
	for i := 0; i < pe.num_entities; i++ {
		s := &pe.entities[i]
		fmt.Fprintf(w, "e %d %d %d %d %d %d %s %s\n",
			s.number, s.modelindex, s.frame, s.skinnum, s.colormap, s.effects, hv(s.origin), hv(s.angles))
	}

	frame := &cl.frames[cl.parsecount&UPDATE_MASK]
	for i := 0; i < MAX_CLIENTS; i++ {
		s := &frame.playerstate[i]
		if s.messagenum != cl.parsecount {
			continue
		}
		fmt.Fprintf(w, "P %d %d %d %d %d %d %d %d %d %s %s %s\n",
			i, s.messagenum, s.modelindex, s.frame, s.skinnum, s.effects, s.flags, s.weaponframe, s.pm_type,
			hv(s.origin), hv(s.velocity), hv(s.viewangles))
	}

	dump_visents("first", &cl_firstpassents)
	dump_visents("vis", &cl_visents)
	dump_visents("alpha", &cl_alphaents)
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
