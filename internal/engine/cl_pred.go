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

	c.cl_pmove.Origin = from.Origin
	c.cl_pmove.Angles = u.Angles
	c.cl_pmove.Velocity = from.Velocity

	if c.Cl.z_ext&protocol.ZExtPMType != 0 {
		c.cl_pmove.JumpMsec = 0
	} else {
		c.cl_pmove.JumpMsec = from.jump_msec
	}
	c.cl_pmove.JumpHeld = from.jump_held
	c.cl_pmove.WaterJumpTime = from.waterjumptime
	c.cl_pmove.Type = pmove.Type(from.pm_type)
	c.cl_pmove.OnGround = from.onground

	c.cl_pmove.Cmd = *u

	c.cl_pmove.Vars.EntGravity = c.Cl.entgravity
	c.cl_pmove.Vars.MaxSpeed = c.Cl.maxspeed
	c.cl_pmove.Vars.BunnySpeedCap = c.Cl.bunnyspeedcap

	c.cl_pmove.Move()

	to.waterjumptime = c.cl_pmove.WaterJumpTime
	to.jump_held = c.cl_pmove.JumpHeld
	to.jump_msec = c.cl_pmove.JumpMsec
	c.cl_pmove.JumpMsec = 0

	to.Origin = c.cl_pmove.Origin
	to.viewangles = c.cl_pmove.Angles
	to.Velocity = c.cl_pmove.Velocity
	to.onground = c.cl_pmove.OnGround

	to.weaponframe = from.weaponframe
	to.pm_type = from.pm_type
}

// Used when cl_nopred is 1 to determine whether we are on ground, otherwise stepup smoothing code produces ugly jump physics
func (c *Client) CL_CategorizePosition() {
	if c.Cl.Spectator != 0 && c.Cl.Playernum == c.Cl.viewplayernum {
		c.Cl.onground = false // in air
		return
	}
	c.cl_pmove.Velocity = qmath.Vec3{}
	c.cl_pmove.Origin = c.Cl.simorg
	c.cl_pmove.NumTouch = 0
	c.cl_pmove.CategorizePosition()
	c.Cl.onground = c.cl_pmove.OnGround
}

// Smooth out stair step ups.
// Called before CL_EmitEntities so that the player's lightning model origin is updated properly
func (c *Client) CL_CalcCrouch() {
	teleported := !qmath.L2Compare(c.Cl.simorg, c.crouch_oldorigin, 48)
	c.crouch_oldorigin = c.Cl.simorg

	if teleported {
		// possibly teleported or respawned
		c.crouch_oldz = c.Cl.simorg[2]
		c.crouch_extracrouch = 0
		c.crouch_crouchspeed = 100
		c.Cl.crouch = 0
		c.crouch_oldorigin = c.Cl.simorg
		return
	}

	if c.Cl.onground && c.Cl.simorg[2]-c.crouch_oldz > 0 {
		if c.Cl.simorg[2]-c.crouch_oldz > 20 {
			// if on steep stairs, increase speed
			if c.crouch_crouchspeed < 160 {
				c.crouch_extracrouch = float32(float64(c.Cl.simorg[2]-c.crouch_oldz) - c.Cls.Frametime*200 - 15)
				c.crouch_extracrouch = min(c.crouch_extracrouch, 5)
			}
			c.crouch_crouchspeed = 160
		}

		c.crouch_oldz = float32(float64(c.crouch_oldz) + c.Cls.Frametime*float64(c.crouch_crouchspeed))
		if c.crouch_oldz > c.Cl.simorg[2] {
			c.crouch_oldz = c.Cl.simorg[2]
		}

		if c.Cl.simorg[2]-c.crouch_oldz > 15+c.crouch_extracrouch {
			c.crouch_oldz = c.Cl.simorg[2] - 15 - c.crouch_extracrouch
		}
		c.crouch_extracrouch = float32(float64(c.crouch_extracrouch) - c.Cls.Frametime*200)
		c.crouch_extracrouch = max(c.crouch_extracrouch, 0)

		c.Cl.crouch = c.crouch_oldz - c.Cl.simorg[2]
	} else {
		// in air or moving down
		c.crouch_oldz = c.Cl.simorg[2]
		c.Cl.crouch = float32(float64(c.Cl.crouch) + c.Cls.Frametime*150)
		if c.Cl.crouch > 0 {
			c.Cl.crouch = 0
		}
		c.crouch_crouchspeed = 100
		c.crouch_extracrouch = 0
	}
}

// INTERPOLATEDPHYSICS is always on, as in the NETQW build.

func (c *Client) CL_LerpMove() {
	var from, to int

	seq := c.Cls.Netchan.OutgoingSequence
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
		c.lerp_times[0] = c.Cl.Frames[(seq-1)&protocol.UpdateMask].senttime

		c.lerp_origin[2] = c.lerp_origin[1]
		c.lerp_origin[1] = c.lerp_origin[0]
		c.lerp_origin[0] = c.Cl.simorg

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

	simtime := c.Cls.Realtime - c.lerp_latency

	if simtime > c.lerp_times[0] {
		c.lerp_latency = c.Cls.Realtime - c.lerp_times[0]
	} else if simtime < c.lerp_times[2] {
		c.lerp_latency = c.Cls.Realtime - c.lerp_times[2]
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
		c.Cl.simorg[i] = float32(float64(c.lerp_origin[from][i]) +
			float64(c.lerp_origin[to][i]-c.lerp_origin[from][i])*qtext.Bound(0.0, (simtime-c.lerp_times[from])/span, 1.0))
	}
}

func (c *Client) cl_predictMoveOut() {
	c.CL_CalcCrouch()
	c.Cl.waterlevel = c.cl_pmove.WaterLevel
}

func (c *Client) CL_PredictMove() {
	if c.Cl.Paused != 0 {
		return
	}

	if c.Cl.Intermission != 0 {
		c.Cl.crouch = 0
		return
	}

	if c.Cl.Validsequence == 0 {
		return
	}

	if c.Cls.Netchan.OutgoingSequence-c.Cl.Validsequence >= protocol.UpdateBackup-1 {
		return
	}

	c.Cl.simangles = c.Cl.viewangles

	// this is the last valid frame received from the server
	to := &c.Cl.Frames[c.Cl.Validsequence&protocol.UpdateMask]

	// FIXME...
	if c.Cls.Demoplayback && c.Cl.Spectator != 0 && c.Cl.viewplayernum != c.Cl.Playernum {
		c.Cl.Simvel = to.Playerstate[c.Cl.viewplayernum].Velocity
		c.Cl.simorg = to.Playerstate[c.Cl.viewplayernum].Origin
		c.Cl.simangles = to.Playerstate[c.Cl.viewplayernum].viewangles
		c.CL_CategorizePosition()
		c.cl_predictMoveOut()
		return
	}

	if cl_nopred.Float() != 0 && !c.Cls.mvdplayback {
		c.Cl.Simvel = to.Playerstate[c.Cl.Playernum].Velocity
		c.Cl.simorg = to.Playerstate[c.Cl.Playernum].Origin
		c.CL_CategorizePosition()
		c.cl_predictMoveOut()
		return
	}

	oldphysent := c.cl_pmove.NumPhysEnts
	c.CL_SetSolidPlayers(c.Cl.Playernum)

	// run frames until to->senttime >= playertime

	if c.Cl.Validsequence >= 0 {
		for i := c.Cl.Validsequence; i < c.Cls.Netchan.OutgoingSequence-1; i++ {
			from := &c.Cl.Frames[i&protocol.UpdateMask]
			to = &c.Cl.Frames[(i+1)&protocol.UpdateMask]
			c.CL_PredictUsercmd(&from.Playerstate[c.Cl.Playernum], &to.Playerstate[c.Cl.Playernum], &to.cmd)
		}
	}

	to = &c.Cl.Frames[(c.Cls.Netchan.OutgoingSequence-1)&protocol.UpdateMask]
	c.cl_pmove.NumPhysEnts = oldphysent
	c.Cl.simorg = to.Playerstate[c.Cl.Playernum].Origin
	c.Cl.Simvel = to.Playerstate[c.Cl.Playernum].Velocity
	c.Cl.onground = c.cl_pmove.OnGround
	c.CL_LerpMove()
	c.cl_predictMoveOut()
}

func CL_CvarInitPrediction() {
	cvar.SetGroup(cvar.GroupNetwork)
	cvar.Register(&cl_nopred)
	cvar.Register(&cl_pushlatency)

	cvar.ResetGroup()
}
