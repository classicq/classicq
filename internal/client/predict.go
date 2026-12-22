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

package client

import (
	"math"

	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/pmove"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
)

var noPredict = cvar.Var{Name: "cl_nopred", Default: "0"}
var pushLatency = cvar.Var{Name: "pushlatency", Default: "-999", OnChange: pushLatencyChanged}

func pushLatencyChanged(v *cvar.Var, value string) bool {
	newvalue := qtext.ParseFloat(value)
	newvalue = min(newvalue, 0)
	v.SetFloat(newvalue)
	return true
}

func (c *Client) predictUserCmd(from, to *PlayerState, u *protocol.UserCmd) {
	// split up very long moves
	if u.Msec > 50 {
		var temp PlayerState

		split := *u
		split.Msec /= 2

		c.predictUserCmd(from, &temp, &split)
		c.predictUserCmd(&temp, to, &split)
		return
	}

	c.moveState.Origin = from.Origin
	c.moveState.Angles = u.Angles
	c.moveState.Velocity = from.Velocity

	if c.Game.zExt&protocol.ZExtPMType != 0 {
		c.moveState.JumpMsec = 0
	} else {
		c.moveState.JumpMsec = from.jumpMsec
	}
	c.moveState.JumpHeld = from.jumpHeld
	c.moveState.WaterJumpTime = from.waterJumpTime
	c.moveState.Type = pmove.Type(from.moveType)
	c.moveState.OnGround = from.onGround

	c.moveState.Cmd = *u

	c.moveState.Vars.EntGravity = c.Game.entGravity
	c.moveState.Vars.MaxSpeed = c.Game.maxSpeed
	c.moveState.Vars.BunnySpeedCap = c.Game.bunnySpeedCap

	c.moveState.Move()

	to.waterJumpTime = c.moveState.WaterJumpTime
	to.jumpHeld = c.moveState.JumpHeld
	to.jumpMsec = c.moveState.JumpMsec
	c.moveState.JumpMsec = 0

	to.Origin = c.moveState.Origin
	to.viewAngles = c.moveState.Angles
	to.Velocity = c.moveState.Velocity
	to.onGround = c.moveState.OnGround

	to.weaponFrame = from.weaponFrame
	to.moveType = from.moveType
}

// Used when noPredict is 1 to determine whether we are on ground, otherwise stepup smoothing code produces ugly jump physics
func (c *Client) categorizePosition() {
	if c.Game.Spectator != 0 && c.Game.PlayerNum == c.Game.viewPlayerNum {
		c.Game.onGround = false // in air
		return
	}
	c.moveState.Velocity = qmath.Vec3{}
	c.moveState.Origin = c.Game.simOrigin
	c.moveState.NumTouch = 0
	c.moveState.CategorizePosition()
	c.Game.onGround = c.moveState.OnGround
}

// Smooth out stair step ups.
// Called before emitEntities so that the player's lightning model origin is updated properly
func (c *Client) calcCrouch() {
	teleported := !qmath.L2Compare(c.Game.simOrigin, c.crouchOldOrigin, 48)
	c.crouchOldOrigin = c.Game.simOrigin

	if teleported {
		// possibly teleported or respawned
		c.crouchOldZ = c.Game.simOrigin[2]
		c.crouchExtra = 0
		c.crouchSpeed = 100
		c.Game.crouch = 0
		c.crouchOldOrigin = c.Game.simOrigin
		return
	}

	if c.Game.onGround && c.Game.simOrigin[2]-c.crouchOldZ > 0 {
		if c.Game.simOrigin[2]-c.crouchOldZ > 20 {
			// if on steep stairs, increase speed
			if c.crouchSpeed < 160 {
				c.crouchExtra = float32(float64(c.Game.simOrigin[2]-c.crouchOldZ) - c.Session.FrameTime*200 - 15)
				c.crouchExtra = min(c.crouchExtra, 5)
			}
			c.crouchSpeed = 160
		}

		c.crouchOldZ = float32(float64(c.crouchOldZ) + c.Session.FrameTime*float64(c.crouchSpeed))
		if c.crouchOldZ > c.Game.simOrigin[2] {
			c.crouchOldZ = c.Game.simOrigin[2]
		}

		if c.Game.simOrigin[2]-c.crouchOldZ > 15+c.crouchExtra {
			c.crouchOldZ = c.Game.simOrigin[2] - 15 - c.crouchExtra
		}
		c.crouchExtra = float32(float64(c.crouchExtra) - c.Session.FrameTime*200)
		c.crouchExtra = max(c.crouchExtra, 0)

		c.Game.crouch = c.crouchOldZ - c.Game.simOrigin[2]
	} else {
		// in air or moving down
		c.crouchOldZ = c.Game.simOrigin[2]
		c.Game.crouch = float32(float64(c.Game.crouch) + c.Session.FrameTime*150)
		if c.Game.crouch > 0 {
			c.Game.crouch = 0
		}
		c.crouchSpeed = 100
		c.crouchExtra = 0
	}
}

// INTERPOLATEDPHYSICS is always on, as in the NETQW build.

func (c *Client) lerpMove() {
	var from, to int

	seq := c.Session.NetChan.OutgoingSequence
	physframe := seq != c.lerpLastSeq

	if seq < c.lerpLastSeq || seq-c.lerpLastSeq > protocol.UpdateBackup/2 {
		c.lerpLastSeq = seq
		c.lerpTimes[0] = 0
		c.lerpTimes[1] = 0
		c.lerpTimes[2] = 0
		c.lerpLatency = 0.01
		c.lerpOff[0] = false
		c.lerpOff[1] = false
		c.lerpOffNext = false
		return
	}

	if physframe {
		c.lerpLastSeq = seq

		c.lerpTimes[2] = c.lerpTimes[1]
		c.lerpTimes[1] = c.lerpTimes[0]
		c.lerpTimes[0] = c.Game.Frames[(seq-1)&protocol.UpdateMask].sentTime

		c.lerpOrigin[2] = c.lerpOrigin[1]
		c.lerpOrigin[1] = c.lerpOrigin[0]
		c.lerpOrigin[0] = c.Game.simOrigin

		c.lerpOff[1] = c.lerpOff[0]
		c.lerpOff[0] = c.lerpOffNext
		c.lerpOffNext = false

		for i := 0; i < 3; i++ {
			if math.Abs(float64(c.lerpOrigin[0][i]-c.lerpOrigin[1][i])) > 100 {
				c.lerpOff[0] = true
				break
			}
		}
	}

	if c.lerpTimes[2] <= 0 {
		return
	}

	simtime := c.Session.RealTime - c.lerpLatency

	if simtime > c.lerpTimes[0] {
		c.lerpLatency = c.Session.RealTime - c.lerpTimes[0]
	} else if simtime < c.lerpTimes[2] {
		c.lerpLatency = c.Session.RealTime - c.lerpTimes[2]
	} else if physframe {
		c.lerpLatency -= min((c.lerpTimes[0]-c.lerpTimes[1])*0.005, 0.001)
	}

	if simtime > c.lerpTimes[1] {
		from = 1
		to = 0
	} else {
		from = 2
		to = 1
	}

	if c.lerpOff[to] {
		return
	}

	span := c.lerpTimes[to] - c.lerpTimes[from]
	if span <= 0 {
		return
	}

	for i := 0; i < 3; i++ {
		c.Game.simOrigin[i] = float32(float64(c.lerpOrigin[from][i]) +
			float64(c.lerpOrigin[to][i]-c.lerpOrigin[from][i])*qtext.Bound(0.0, (simtime-c.lerpTimes[from])/span, 1.0))
	}
}

func (c *Client) predictMoveOut() {
	c.calcCrouch()
	c.Game.waterLevel = c.moveState.WaterLevel
}

func (c *Client) predictMove() {
	if c.Game.Paused != 0 {
		return
	}

	if c.Game.Intermission != 0 {
		c.Game.crouch = 0
		return
	}

	if c.Game.ValidSequence == 0 {
		return
	}

	if c.Session.NetChan.OutgoingSequence-c.Game.ValidSequence >= protocol.UpdateBackup-1 {
		return
	}

	c.Game.simAngles = c.Game.viewAngles

	// this is the last valid frame received from the server
	to := &c.Game.Frames[c.Game.ValidSequence&protocol.UpdateMask]

	// FIXME...
	if c.Session.DemoPlayback && c.Game.Spectator != 0 && c.Game.viewPlayerNum != c.Game.PlayerNum {
		c.Game.SimVelocity = to.Players[c.Game.viewPlayerNum].Velocity
		c.Game.simOrigin = to.Players[c.Game.viewPlayerNum].Origin
		c.Game.simAngles = to.Players[c.Game.viewPlayerNum].viewAngles
		c.categorizePosition()
		c.predictMoveOut()
		return
	}

	if noPredict.Float() != 0 && !c.Session.mvdPlayback {
		c.Game.SimVelocity = to.Players[c.Game.PlayerNum].Velocity
		c.Game.simOrigin = to.Players[c.Game.PlayerNum].Origin
		c.categorizePosition()
		c.predictMoveOut()
		return
	}

	oldphysent := c.moveState.NumPhysEnts
	c.setSolidPlayers(c.Game.PlayerNum)

	// run frames until to->senttime >= playertime

	if c.Game.ValidSequence >= 0 {
		for i := c.Game.ValidSequence; i < c.Session.NetChan.OutgoingSequence-1; i++ {
			from := &c.Game.Frames[i&protocol.UpdateMask]
			to = &c.Game.Frames[(i+1)&protocol.UpdateMask]
			c.predictUserCmd(&from.Players[c.Game.PlayerNum], &to.Players[c.Game.PlayerNum], &to.cmd)
		}
	}

	to = &c.Game.Frames[(c.Session.NetChan.OutgoingSequence-1)&protocol.UpdateMask]
	c.moveState.NumPhysEnts = oldphysent
	c.Game.simOrigin = to.Players[c.Game.PlayerNum].Origin
	c.Game.SimVelocity = to.Players[c.Game.PlayerNum].Velocity
	c.Game.onGround = c.moveState.OnGround
	c.lerpMove()
	c.predictMoveOut()
}

// RegisterPrediction registers the variables of movement prediction.
func RegisterPrediction() {
	cvar.SetGroup(cvar.GroupNetwork)
	cvar.Register(&noPredict)
	cvar.Register(&pushLatency)

	cvar.ResetGroup()
}
