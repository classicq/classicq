// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

package client

import (
	"math"

	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/pmove"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
)

// prediction works out where the players are between server updates. The
// player's own commands the server has not answered yet are run locally, and
// the other players are moved on by their last command.
type prediction struct {
	// stair step smoothing
	crouchOldOrigin qmath.Vec3
	crouchOldZ      float32
	crouchExtra     float32
	crouchSpeed     float32

	// interpolation between physics frames
	lerpLastSeq int
	lerpTimes   [3]float64
	lerpOrigin  [3]qmath.Vec3
	lerpOff     [2]bool
	lerpOffNext bool
	lerpLatency float64
}

var noPredict = cvar.Var{Name: "cl_nopred", Default: "0"}
var pushLatency = cvar.Var{Name: "pushlatency", Default: "-999", OnChange: pushLatencyChanged}

func pushLatencyChanged(v *cvar.Var, value string) bool {
	newValue := qtext.ParseFloat(value)
	newValue = min(newValue, 0)
	v.SetFloat(newValue)
	return true
}

func (c *Client) predictUserCmd(from, to *PlayerState, u *protocol.UserCmd) {
	// split up very long moves
	if u.Msec > 50 {
		split := *u
		split.Msec /= 2

		var temp PlayerState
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
	c.moveState.Type = from.moveType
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
	teleported := !qmath.L2Compare(&c.Game.simOrigin, &c.prediction.crouchOldOrigin, 48)
	c.prediction.crouchOldOrigin = c.Game.simOrigin

	if teleported {
		// possibly teleported or respawned
		c.prediction.crouchOldZ = c.Game.simOrigin[2]
		c.prediction.crouchExtra = 0
		c.prediction.crouchSpeed = 100
		c.Game.crouch = 0
		c.prediction.crouchOldOrigin = c.Game.simOrigin
		return
	}

	if c.Game.onGround && c.Game.simOrigin[2]-c.prediction.crouchOldZ > 0 {
		if c.Game.simOrigin[2]-c.prediction.crouchOldZ > 20 {
			// if on steep stairs, increase speed
			if c.prediction.crouchSpeed < 160 {
				c.prediction.crouchExtra = float32(float64(c.Game.simOrigin[2]-c.prediction.crouchOldZ) - c.Session.FrameTime*200 - 15)
				c.prediction.crouchExtra = min(c.prediction.crouchExtra, 5)
			}
			c.prediction.crouchSpeed = 160
		}

		c.prediction.crouchOldZ = float32(float64(c.prediction.crouchOldZ) + c.Session.FrameTime*float64(c.prediction.crouchSpeed))
		if c.prediction.crouchOldZ > c.Game.simOrigin[2] {
			c.prediction.crouchOldZ = c.Game.simOrigin[2]
		}

		if c.Game.simOrigin[2]-c.prediction.crouchOldZ > 15+c.prediction.crouchExtra {
			c.prediction.crouchOldZ = c.Game.simOrigin[2] - 15 - c.prediction.crouchExtra
		}
		c.prediction.crouchExtra = float32(float64(c.prediction.crouchExtra) - c.Session.FrameTime*200)
		c.prediction.crouchExtra = max(c.prediction.crouchExtra, 0)

		c.Game.crouch = c.prediction.crouchOldZ - c.Game.simOrigin[2]
	} else {
		// in air or moving down
		c.prediction.crouchOldZ = c.Game.simOrigin[2]
		c.Game.crouch = float32(float64(c.Game.crouch) + c.Session.FrameTime*150)
		if c.Game.crouch > 0 {
			c.Game.crouch = 0
		}
		c.prediction.crouchSpeed = 100
		c.prediction.crouchExtra = 0
	}
}

// INTERPOLATEDPHYSICS is always on, as in the NETQW build.

func (c *Client) lerpMove() {
	seq := c.Session.NetChan.OutgoingSequence
	physFrame := seq != c.prediction.lerpLastSeq

	if seq < c.prediction.lerpLastSeq || seq-c.prediction.lerpLastSeq > protocol.UpdateBackup/2 {
		c.prediction.lerpLastSeq = seq
		c.prediction.lerpTimes[0] = 0
		c.prediction.lerpTimes[1] = 0
		c.prediction.lerpTimes[2] = 0
		c.prediction.lerpLatency = 0.01
		c.prediction.lerpOff[0] = false
		c.prediction.lerpOff[1] = false
		c.prediction.lerpOffNext = false
		return
	}

	if physFrame {
		c.prediction.lerpLastSeq = seq

		c.prediction.lerpTimes[2] = c.prediction.lerpTimes[1]
		c.prediction.lerpTimes[1] = c.prediction.lerpTimes[0]
		c.prediction.lerpTimes[0] = c.Game.Frames[(seq-1)&protocol.UpdateMask].sentTime

		c.prediction.lerpOrigin[2] = c.prediction.lerpOrigin[1]
		c.prediction.lerpOrigin[1] = c.prediction.lerpOrigin[0]
		c.prediction.lerpOrigin[0] = c.Game.simOrigin

		c.prediction.lerpOff[1] = c.prediction.lerpOff[0]
		c.prediction.lerpOff[0] = c.prediction.lerpOffNext
		c.prediction.lerpOffNext = false

		for i := range 3 {
			if math.Abs(float64(c.prediction.lerpOrigin[0][i]-c.prediction.lerpOrigin[1][i])) > 100 {
				c.prediction.lerpOff[0] = true
				break
			}
		}
	}

	if c.prediction.lerpTimes[2] <= 0 {
		return
	}

	simTime := c.Session.RealTime - c.prediction.lerpLatency

	if simTime > c.prediction.lerpTimes[0] {
		c.prediction.lerpLatency = c.Session.RealTime - c.prediction.lerpTimes[0]
	} else if simTime < c.prediction.lerpTimes[2] {
		c.prediction.lerpLatency = c.Session.RealTime - c.prediction.lerpTimes[2]
	} else if physFrame {
		c.prediction.lerpLatency -= min((c.prediction.lerpTimes[0]-c.prediction.lerpTimes[1])*0.005, 0.001)
	}

	var from, to int
	if simTime > c.prediction.lerpTimes[1] {
		from = 1
		to = 0
	} else {
		from = 2
		to = 1
	}

	if c.prediction.lerpOff[to] {
		return
	}

	span := c.prediction.lerpTimes[to] - c.prediction.lerpTimes[from]
	if span <= 0 {
		return
	}

	for i := range 3 {
		c.Game.simOrigin[i] = float32(float64(c.prediction.lerpOrigin[from][i]) +
			float64(c.prediction.lerpOrigin[to][i]-c.prediction.lerpOrigin[from][i])*qtext.Bound(0.0, (simTime-c.prediction.lerpTimes[from])/span, 1.0))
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

	oldPhysEnt := c.moveState.NumPhysEnts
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
	c.moveState.NumPhysEnts = oldPhysEnt
	c.Game.simOrigin = to.Players[c.Game.PlayerNum].Origin
	c.Game.SimVelocity = to.Players[c.Game.PlayerNum].Velocity
	c.Game.onGround = c.moveState.OnGround
	c.lerpMove()
	c.predictMoveOut()
}

// Players are predicted twice, first without clipping against other
// players, then with it. This is the first phase.
func (c *Client) setUpPlayerPrediction(predict bool) {
	playerTime := c.Session.RealTime - float64(c.Session.latency) + 0.02
	if playerTime > c.Session.RealTime {
		playerTime = c.Session.RealTime
	}

	frame := &c.Game.Frames[c.Game.ParseCount&protocol.UpdateMask]

	var exact PlayerState
	for j := range protocol.MaxClients {
		predicted := &c.predictedPlayers[j]
		state := &frame.Players[j]

		predicted.active = false

		if state.MessageNum != c.Game.ParseCount {
			continue // not present this frame
		}

		if state.ModelIndex == 0 {
			continue
		}

		predicted.active = true
		predicted.flags = state.flags

		// note that the local player is special, since he moves locally
		// we use his last predicted postition
		if j == c.Game.PlayerNum {
			predicted.origin = c.Game.Frames[c.Session.NetChan.OutgoingSequence&protocol.UpdateMask].Players[c.Game.PlayerNum].Origin
		} else {
			// only predict half the move to minimize overruns
			msec := int(500 * (playerTime - state.stateTime))
			if msec <= 0 || predictPlayers.Float() == 0 || !predict || c.Session.mvdPlayback || c.Game.WorldModel == nil {
				predicted.origin = state.Origin
			} else {
				// predict players movement
				if msec > 255 {
					msec = 255
				}
				state.command.Msec = byte(msec)

				c.predictUserCmd(state, &exact, &state.command)
				predicted.origin = exact.Origin
			}
		}
	}
}

// Adds the players to the pmove physents of the current frame.
// setUpPlayerPrediction must be called first, and pmove must hold the world
// and the solid entities already (predictMove sees to that).
func (c *Client) setSolidPlayers(playerNum int) {
	if solidPlayers.Float() == 0 {
		return
	}

	for j := range protocol.MaxClients {
		predicted := &c.predictedPlayers[j]

		if c.moveState.NumPhysEnts == pmove.MaxPhysEnts {
			break
		}

		if !predicted.active {
			continue // not present this frame
		}

		// the player object never gets added
		if j == playerNum {
			continue
		}

		if predicted.flags&protocol.PFDead != 0 {
			continue // dead players aren't solid
		}

		ent := &c.moveState.PhysEnts[c.moveState.NumPhysEnts]
		ent.Model = nil
		ent.Origin = predicted.origin
		ent.Mins = pmove.PlayerMins
		ent.Maxs = pmove.PlayerMaxs
		c.moveState.NumPhysEnts++
	}
}

// RegisterPrediction registers the variables of movement prediction.
func RegisterPrediction() {
	cvar.SetGroup(cvar.GroupNetwork)
	cvar.Register(&noPredict)
	cvar.Register(&pushLatency)

	cvar.ResetGroup()
}
