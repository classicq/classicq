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

func (c *Client) dump_modelIndex(m *model.Model) int {
	if m == nil {
		return -1
	}
	for i := range c.Cl.Model_precache {
		if c.Cl.Model_precache[i] == m {
			return i
		}
	}
	return -2
}

func (c *Client) dump_visents(name string, list []render.Entity) {
	fmt.Fprintf(dump.Writer, "R %s %d\n", name, len(list))
	for i := range list {
		e := &list[i]
		fmt.Fprintf(dump.Writer, "r %d %d %d %s %d %s %s\n",
			c.dump_modelIndex(e.Model), e.Frame, e.OldFrame, dump.Float32Hex(e.FrameLerp), e.SkinNum, hv(e.Origin), hv(e.Angles))
	}
}

// after CL_EmitEntities in CL_Frame, while the client is active
func (c *Client) Dump_Frame() {
	if dump.Writer == nil || c.Cls.State != Ca_active {
		return
	}
	w := dump.Writer

	fmt.Fprintf(w, "F %d rt=%s dt=%s ct=%s pc=%d vs=%d tr=%d ac=%d\n",
		c.Cls.Framecount, dump.Float64Hex(c.Cls.Realtime), dump.Float64Hex(c.Cls.Demotime), dump.Float64Hex(c.Cl.Time), c.Cl.Parsecount, c.Cl.Validsequence, c.Spec_track, c.Autocam)
	fmt.Fprintf(w, "V %s %s %s %s\n", hv(c.Cl.simorg), hv(c.Cl.Simvel), hv(c.Cl.simangles), hv(c.Cl.viewangles))

	fmt.Fprintf(w, "S")
	for i := 0; i < protocol.MaxStats; i++ {
		fmt.Fprintf(w, " %d", c.Cl.Stats[i])
	}
	fmt.Fprintf(w, "\n")

	pe := &c.Cl.Frames[c.Cl.Validsequence&protocol.UpdateMask].packet_entities
	fmt.Fprintf(w, "E %d\n", pe.Count)
	for i := 0; i < pe.Count; i++ {
		s := &pe.Entities[i]
		fmt.Fprintf(w, "e %d %d %d %d %d %d %s %s\n",
			s.Number, s.ModelIndex, s.Frame, s.SkinNum, s.Colormap, s.Effects, hv(s.Origin), hv(s.Angles))
	}

	frame := &c.Cl.Frames[c.Cl.Parsecount&protocol.UpdateMask]
	for i := 0; i < protocol.MaxClients; i++ {
		s := &frame.Playerstate[i]
		if s.Messagenum != c.Cl.Parsecount {
			continue
		}
		fmt.Fprintf(w, "P %d %d %d %d %d %d %d %d %d %s %s %s\n",
			i, s.Messagenum, s.Modelindex, s.Frame, s.skinnum, s.effects, s.flags, s.weaponframe, s.pm_type,
			hv(s.Origin), hv(s.Velocity), hv(s.viewangles))
	}

	c.dump_visents("first", c.Cl_scene.FirstPass)
	c.dump_visents("vis", c.Cl_scene.Entities)
	c.dump_visents("alpha", c.Cl_scene.Alpha)
}
