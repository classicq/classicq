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

package client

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

func (c *Client) dumpModelIndex(m *model.Model) int {
	if m == nil {
		return -1
	}
	for i := range c.Game.Models {
		if c.Game.Models[i] == m {
			return i
		}
	}
	return -2
}

func (c *Client) dumpVisibleEntities(name string, list []render.Entity) {
	fmt.Fprintf(dump.Writer, "R %s %d\n", name, len(list))
	for i := range list {
		e := &list[i]
		fmt.Fprintf(dump.Writer, "r %d %d %d %s %d %s %s\n",
			c.dumpModelIndex(e.Model), e.Frame, e.OldFrame, dump.Float32Hex(e.FrameLerp), e.SkinNum, hv(e.Origin), hv(e.Angles))
	}
}

// after CL_EmitEntities in CL_Frame, while the client is active
func (c *Client) dumpFrame() {
	if dump.Writer == nil || c.Session.State != Active {
		return
	}
	w := dump.Writer

	fmt.Fprintf(w, "F %d rt=%s dt=%s ct=%s pc=%d vs=%d tr=%d ac=%d\n",
		c.Session.FrameCount, dump.Float64Hex(c.Session.RealTime), dump.Float64Hex(c.Session.DemoTime), dump.Float64Hex(c.Game.Time), c.Game.ParseCount, c.Game.ValidSequence, c.SpecTrack, c.AutoCam)
	fmt.Fprintf(w, "V %s %s %s %s\n", hv(c.Game.simOrigin), hv(c.Game.SimVelocity), hv(c.Game.simAngles), hv(c.Game.viewAngles))

	fmt.Fprintf(w, "S")
	for i := 0; i < protocol.MaxStats; i++ {
		fmt.Fprintf(w, " %d", c.Game.Stats[i])
	}
	fmt.Fprintf(w, "\n")

	pe := &c.Game.Frames[c.Game.ValidSequence&protocol.UpdateMask].packetEntities
	fmt.Fprintf(w, "E %d\n", pe.Count)
	for i := 0; i < pe.Count; i++ {
		s := &pe.Entities[i]
		fmt.Fprintf(w, "e %d %d %d %d %d %d %s %s\n",
			s.Number, s.ModelIndex, s.Frame, s.SkinNum, s.Colormap, s.Effects, hv(s.Origin), hv(s.Angles))
	}

	frame := &c.Game.Frames[c.Game.ParseCount&protocol.UpdateMask]
	for i := 0; i < protocol.MaxClients; i++ {
		s := &frame.Players[i]
		if s.MessageNum != c.Game.ParseCount {
			continue
		}
		fmt.Fprintf(w, "P %d %d %d %d %d %d %d %d %d %s %s %s\n",
			i, s.MessageNum, s.ModelIndex, s.Frame, s.skinNum, s.effects, s.flags, s.weaponFrame, s.moveType,
			hv(s.Origin), hv(s.Velocity), hv(s.viewAngles))
	}

	c.dumpVisibleEntities("first", c.Scene.FirstPass)
	c.dumpVisibleEntities("vis", c.Scene.Entities)
	c.dumpVisibleEntities("alpha", c.Scene.Alpha)
}
