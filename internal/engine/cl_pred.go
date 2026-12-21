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

package engine

import (
	"math"

	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/pmove"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
)

var cl_nopred = cvar.Var{Name: "cl_nopred", Default: "0"}
var cl_pushlatency = cvar.Var{Name: "pushlatency", Default: "-999", OnChange: OnChange_cl_pushlatency}

func OnChange_cl_pushlatency(v *cvar.Var, value string) bool {
	newvalue := qtext.ParseFloat(value)
	newvalue = min(newvalue, 0)
	v.SetFloat(newvalue)
	return true
}

func (c *Client) CL_PredictUsercmd(from, to *player_state_t, u *protocol.UserCmd) {
	// split up very long moves
	if u.Msec > 50 {
		var temp player_state_t

		split := *u
		split.Msec /= 2

		c.CL_PredictUsercmd(from, &temp, &split)
		c.CL_PredictUsercmd(&temp, to, &split)
		return
	}

	c.cl_pmove.Origin = from.origin
	c.cl_pmove.Angles = u.Angles
	c.cl_pmove.Velocity = from.velocity

	if c.cl.z_ext&protocol.ZExtPMType != 0 {
		c.cl_pmove.JumpMsec = 0
	} else {
		c.cl_pmove.JumpMsec = from.jump_msec
	}
	c.cl_pmove.JumpHeld = from.jump_held
	c.cl_pmove.WaterJumpTime = from.waterjumptime
	c.cl_pmove.Type = pmove.Type(from.pm_type)
	c.cl_pmove.OnGround = from.onground

	c.cl_pmove.Cmd = *u

	c.cl_pmove.Vars.EntGravity = c.cl.entgravity
	c.cl_pmove.Vars.MaxSpeed = c.cl.maxspeed
	c.cl_pmove.Vars.BunnySpeedCap = c.cl.bunnyspeedcap

	c.cl_pmove.Move()

	to.waterjumptime = c.cl_pmove.WaterJumpTime
	to.jump_held = c.cl_pmove.JumpHeld
	to.jump_msec = c.cl_pmove.JumpMsec
	c.cl_pmove.JumpMsec = 0

	to.origin = c.cl_pmove.Origin
	to.viewangles = c.cl_pmove.Angles
	to.velocity = c.cl_pmove.Velocity
	to.onground = c.cl_pmove.OnGround

	to.weaponframe = from.weaponframe
	to.pm_type = from.pm_type
}

// Used when cl_nopred is 1 to determine whether we are on ground, otherwise stepup smoothing code produces ugly jump physics
func (c *Client) CL_CategorizePosition() {
	if c.cl.spectator != 0 && c.cl.playernum == c.cl.viewplayernum {
		c.cl.onground = false // in air
		return
	}
	c.cl_pmove.Velocity = qmath.Vec3{}
	c.cl_pmove.Origin = c.cl.simorg
	c.cl_pmove.NumTouch = 0
	c.cl_pmove.CategorizePosition()
	c.cl.onground = c.cl_pmove.OnGround
}

// Smooth out stair step ups.
// Called before CL_EmitEntities so that the player's lightning model origin is updated properly
func (c *Client) CL_CalcCrouch() {
	teleported := !qmath.L2Compare(c.cl.simorg, c.crouch_oldorigin, 48)
	c.crouch_oldorigin = c.cl.simorg

	if teleported {
		// possibly teleported or respawned
		c.crouch_oldz = c.cl.simorg[2]
		c.crouch_extracrouch = 0
		c.crouch_crouchspeed = 100
		c.cl.crouch = 0
		c.crouch_oldorigin = c.cl.simorg
		return
	}

	if c.cl.onground && c.cl.simorg[2]-c.crouch_oldz > 0 {
		if c.cl.simorg[2]-c.crouch_oldz > 20 {
			// if on steep stairs, increase speed
			if c.crouch_crouchspeed < 160 {
				c.crouch_extracrouch = float32(float64(c.cl.simorg[2]-c.crouch_oldz) - c.cls.frametime*200 - 15)
				c.crouch_extracrouch = min(c.crouch_extracrouch, 5)
			}
			c.crouch_crouchspeed = 160
		}

		c.crouch_oldz = float32(float64(c.crouch_oldz) + c.cls.frametime*float64(c.crouch_crouchspeed))
		if c.crouch_oldz > c.cl.simorg[2] {
			c.crouch_oldz = c.cl.simorg[2]
		}

		if c.cl.simorg[2]-c.crouch_oldz > 15+c.crouch_extracrouch {
			c.crouch_oldz = c.cl.simorg[2] - 15 - c.crouch_extracrouch
		}
		c.crouch_extracrouch = float32(float64(c.crouch_extracrouch) - c.cls.frametime*200)
		c.crouch_extracrouch = max(c.crouch_extracrouch, 0)

		c.cl.crouch = c.crouch_oldz - c.cl.simorg[2]
	} else {
		// in air or moving down
		c.crouch_oldz = c.cl.simorg[2]
		c.cl.crouch = float32(float64(c.cl.crouch) + c.cls.frametime*150)
		if c.cl.crouch > 0 {
			c.cl.crouch = 0
		}
		c.crouch_crouchspeed = 100
		c.crouch_extracrouch = 0
	}
}

// INTERPOLATEDPHYSICS is always on, as in the NETQW build.

func (c *Client) CL_LerpMove() {
	var from, to int

	seq := c.cls.netchan.OutgoingSequence
	physframe := seq != c.lerp_last_seq

	if seq < c.lerp_last_seq || seq-c.lerp_last_seq > protocol.UpdateBackup/2 {
		c.lerp_last_seq = seq
		c.lerp_times[0] = 0
		c.lerp_times[1] = 0
		c.lerp_times[2] = 0
		c.lerp_latency = 0.01
		c.lerp_nolerp[0] = false
		c.lerp_nolerp[1] = false
		c.lerp_nolerp_next = false
		return
	}

	if physframe {
		c.lerp_last_seq = seq

		c.lerp_times[2] = c.lerp_times[1]
		c.lerp_times[1] = c.lerp_times[0]
		c.lerp_times[0] = c.cl.frames[(seq-1)&protocol.UpdateMask].senttime

		c.lerp_origin[2] = c.lerp_origin[1]
		c.lerp_origin[1] = c.lerp_origin[0]
		c.lerp_origin[0] = c.cl.simorg

		c.lerp_nolerp[1] = c.lerp_nolerp[0]
		c.lerp_nolerp[0] = c.lerp_nolerp_next
		c.lerp_nolerp_next = false

		for i := 0; i < 3; i++ {
			if math.Abs(float64(c.lerp_origin[0][i]-c.lerp_origin[1][i])) > 100 {
				c.lerp_nolerp[0] = true
				break
			}
		}
	}

	if c.lerp_times[2] <= 0 {
		return
	}

	simtime := c.cls.realtime - c.lerp_latency

	if simtime > c.lerp_times[0] {
		c.lerp_latency = c.cls.realtime - c.lerp_times[0]
	} else if simtime < c.lerp_times[2] {
		c.lerp_latency = c.cls.realtime - c.lerp_times[2]
	} else if physframe {
		c.lerp_latency -= min((c.lerp_times[0]-c.lerp_times[1])*0.005, 0.001)
	}

	if simtime > c.lerp_times[1] {
		from = 1
		to = 0
	} else {
		from = 2
		to = 1
	}

	if c.lerp_nolerp[to] {
		return
	}

	span := c.lerp_times[to] - c.lerp_times[from]
	if span <= 0 {
		return
	}

	for i := 0; i < 3; i++ {
		c.cl.simorg[i] = float32(float64(c.lerp_origin[from][i]) +
			float64(c.lerp_origin[to][i]-c.lerp_origin[from][i])*qtext.Bound(0.0, (simtime-c.lerp_times[from])/span, 1.0))
	}
}

func (c *Client) cl_predictMoveOut() {
	c.CL_CalcCrouch()
	c.cl.waterlevel = c.cl_pmove.WaterLevel
}

func (c *Client) CL_PredictMove() {
	if c.cl.paused != 0 {
		return
	}

	if c.cl.intermission != 0 {
		c.cl.crouch = 0
		return
	}

	if c.cl.validsequence == 0 {
		return
	}

	if c.cls.netchan.OutgoingSequence-c.cl.validsequence >= protocol.UpdateBackup-1 {
		return
	}

	c.cl.simangles = c.cl.viewangles

	// this is the last valid frame received from the server
	to := &c.cl.frames[c.cl.validsequence&protocol.UpdateMask]

	// FIXME...
	if c.cls.demoplayback && c.cl.spectator != 0 && c.cl.viewplayernum != c.cl.playernum {
		c.cl.simvel = to.playerstate[c.cl.viewplayernum].velocity
		c.cl.simorg = to.playerstate[c.cl.viewplayernum].origin
		c.cl.simangles = to.playerstate[c.cl.viewplayernum].viewangles
		c.CL_CategorizePosition()
		c.cl_predictMoveOut()
		return
	}

	if cl_nopred.Float() != 0 && !c.cls.mvdplayback {
		c.cl.simvel = to.playerstate[c.cl.playernum].velocity
		c.cl.simorg = to.playerstate[c.cl.playernum].origin
		c.CL_CategorizePosition()
		c.cl_predictMoveOut()
		return
	}

	oldphysent := c.cl_pmove.NumPhysEnts
	c.CL_SetSolidPlayers(c.cl.playernum)

	// run frames until to->senttime >= playertime

	if c.cl.validsequence >= 0 {
		for i := c.cl.validsequence; i < c.cls.netchan.OutgoingSequence-1; i++ {
			from := &c.cl.frames[i&protocol.UpdateMask]
			to = &c.cl.frames[(i+1)&protocol.UpdateMask]
			c.CL_PredictUsercmd(&from.playerstate[c.cl.playernum], &to.playerstate[c.cl.playernum], &to.cmd)
		}
	}

	to = &c.cl.frames[(c.cls.netchan.OutgoingSequence-1)&protocol.UpdateMask]
	c.cl_pmove.NumPhysEnts = oldphysent
	c.cl.simorg = to.playerstate[c.cl.playernum].origin
	c.cl.simvel = to.playerstate[c.cl.playernum].velocity
	c.cl.onground = c.cl_pmove.OnGround
	c.CL_LerpMove()
	c.cl_predictMoveOut()
}

func CL_CvarInitPrediction() {
	cvar.SetGroup(cvar.GroupNetwork)
	cvar.Register(&cl_nopred)
	cvar.Register(&cl_pushlatency)

	cvar.ResetGroup()
}
