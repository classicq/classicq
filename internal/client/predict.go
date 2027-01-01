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
	game    *Game
	session *Session
	move    *pmove.State
	players *[protocol.MaxClients]predictedPlayer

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

func (p *prediction) predictUserCmd(from, to *PlayerState, u *protocol.UserCmd) {
	// split up very long moves
	if u.Msec > 50 {
		split := *u
		split.Msec /= 2

		var temp PlayerState
		p.predictUserCmd(from, &temp, &split)
		p.predictUserCmd(&temp, to, &split)
		return
	}

	p.move.Origin = from.Origin
	p.move.Angles = u.Angles
	p.move.Velocity = from.Velocity

	if p.game.zExt&protocol.ZExtPMType != 0 {
		p.move.JumpMsec = 0
	} else {
		p.move.JumpMsec = from.jumpMsec
	}
	p.move.JumpHeld = from.jumpHeld
	p.move.WaterJumpTime = from.waterJumpTime
	p.move.Type = from.moveType
	p.move.OnGround = from.onGround

	p.move.Cmd = *u

	p.move.Vars.EntGravity = p.game.entGravity
	p.move.Vars.MaxSpeed = p.game.maxSpeed
	p.move.Vars.BunnySpeedCap = p.game.bunnySpeedCap

	p.move.Move()

	to.waterJumpTime = p.move.WaterJumpTime
	to.jumpHeld = p.move.JumpHeld
	to.jumpMsec = p.move.JumpMsec
	p.move.JumpMsec = 0

	to.Origin = p.move.Origin
	to.viewAngles = p.move.Angles
	to.Velocity = p.move.Velocity
	to.onGround = p.move.OnGround

	to.weaponFrame = from.weaponFrame
	to.moveType = from.moveType
}

// Used when noPredict is 1 to determine whether we are on ground, otherwise stepup smoothing code produces ugly jump physics
func (p *prediction) categorizePosition() {
	if p.game.Spectator != 0 && p.game.PlayerNum == p.game.viewPlayerNum {
		p.game.onGround = false // in air
		return
	}
	p.move.Velocity = qmath.Vec3{}
	p.move.Origin = p.game.simOrigin
	p.move.NumTouch = 0
	p.move.CategorizePosition()
	p.game.onGround = p.move.OnGround
}

// Smooth out stair step ups.
// Called before emitEntities so that the player's lightning model origin is updated properly
func (p *prediction) calcCrouch() {
	teleported := !qmath.L2Compare(&p.game.simOrigin, &p.crouchOldOrigin, 48)
	p.crouchOldOrigin = p.game.simOrigin

	if teleported {
		// possibly teleported or respawned
		p.crouchOldZ = p.game.simOrigin[2]
		p.crouchExtra = 0
		p.crouchSpeed = 100
		p.game.crouch = 0
		p.crouchOldOrigin = p.game.simOrigin
		return
	}

	if p.game.onGround && p.game.simOrigin[2]-p.crouchOldZ > 0 {
		if p.game.simOrigin[2]-p.crouchOldZ > 20 {
			// if on steep stairs, increase speed
			if p.crouchSpeed < 160 {
				p.crouchExtra = float32(float64(p.game.simOrigin[2]-p.crouchOldZ) - p.session.FrameTime*200 - 15)
				p.crouchExtra = min(p.crouchExtra, 5)
			}
			p.crouchSpeed = 160
		}

		p.crouchOldZ = float32(float64(p.crouchOldZ) + p.session.FrameTime*float64(p.crouchSpeed))
		if p.crouchOldZ > p.game.simOrigin[2] {
			p.crouchOldZ = p.game.simOrigin[2]
		}

		if p.game.simOrigin[2]-p.crouchOldZ > 15+p.crouchExtra {
			p.crouchOldZ = p.game.simOrigin[2] - 15 - p.crouchExtra
		}
		p.crouchExtra = float32(float64(p.crouchExtra) - p.session.FrameTime*200)
		p.crouchExtra = max(p.crouchExtra, 0)

		p.game.crouch = p.crouchOldZ - p.game.simOrigin[2]
	} else {
		// in air or moving down
		p.crouchOldZ = p.game.simOrigin[2]
		p.game.crouch = float32(float64(p.game.crouch) + p.session.FrameTime*150)
		if p.game.crouch > 0 {
			p.game.crouch = 0
		}
		p.crouchSpeed = 100
		p.crouchExtra = 0
	}
}

// INTERPOLATEDPHYSICS is always on, as in the NETQW build.

func (p *prediction) lerpMove() {
	seq := p.session.NetChan.OutgoingSequence
	physFrame := seq != p.lerpLastSeq

	if seq < p.lerpLastSeq || seq-p.lerpLastSeq > protocol.UpdateBackup/2 {
		p.lerpLastSeq = seq
		p.lerpTimes[0] = 0
		p.lerpTimes[1] = 0
		p.lerpTimes[2] = 0
		p.lerpLatency = 0.01
		p.lerpOff[0] = false
		p.lerpOff[1] = false
		p.lerpOffNext = false
		return
	}

	if physFrame {
		p.lerpLastSeq = seq

		p.lerpTimes[2] = p.lerpTimes[1]
		p.lerpTimes[1] = p.lerpTimes[0]
		p.lerpTimes[0] = p.game.Frames[(seq-1)&protocol.UpdateMask].sentTime

		p.lerpOrigin[2] = p.lerpOrigin[1]
		p.lerpOrigin[1] = p.lerpOrigin[0]
		p.lerpOrigin[0] = p.game.simOrigin

		p.lerpOff[1] = p.lerpOff[0]
		p.lerpOff[0] = p.lerpOffNext
		p.lerpOffNext = false

		for i := range 3 {
			if math.Abs(float64(p.lerpOrigin[0][i]-p.lerpOrigin[1][i])) > 100 {
				p.lerpOff[0] = true
				break
			}
		}
	}

	if p.lerpTimes[2] <= 0 {
		return
	}

	simTime := p.session.RealTime - p.lerpLatency

	if simTime > p.lerpTimes[0] {
		p.lerpLatency = p.session.RealTime - p.lerpTimes[0]
	} else if simTime < p.lerpTimes[2] {
		p.lerpLatency = p.session.RealTime - p.lerpTimes[2]
	} else if physFrame {
		p.lerpLatency -= min((p.lerpTimes[0]-p.lerpTimes[1])*0.005, 0.001)
	}

	var from, to int
	if simTime > p.lerpTimes[1] {
		from = 1
		to = 0
	} else {
		from = 2
		to = 1
	}

	if p.lerpOff[to] {
		return
	}

	span := p.lerpTimes[to] - p.lerpTimes[from]
	if span <= 0 {
		return
	}

	for i := range 3 {
		p.game.simOrigin[i] = float32(float64(p.lerpOrigin[from][i]) +
			float64(p.lerpOrigin[to][i]-p.lerpOrigin[from][i])*qtext.Bound(0.0, (simTime-p.lerpTimes[from])/span, 1.0))
	}
}

func (p *prediction) predictMoveOut() {
	p.calcCrouch()
	p.game.waterLevel = p.move.WaterLevel
}

func (p *prediction) predictMove() {
	if p.game.Paused != 0 {
		return
	}

	if p.game.Intermission != 0 {
		p.game.crouch = 0
		return
	}

	if p.game.ValidSequence == 0 {
		return
	}

	if p.session.NetChan.OutgoingSequence-p.game.ValidSequence >= protocol.UpdateBackup-1 {
		return
	}

	p.game.simAngles = p.game.viewAngles

	// this is the last valid frame received from the server
	to := &p.game.Frames[p.game.ValidSequence&protocol.UpdateMask]

	// FIXME...
	if p.session.DemoPlayback && p.game.Spectator != 0 && p.game.viewPlayerNum != p.game.PlayerNum {
		p.game.SimVelocity = to.Players[p.game.viewPlayerNum].Velocity
		p.game.simOrigin = to.Players[p.game.viewPlayerNum].Origin
		p.game.simAngles = to.Players[p.game.viewPlayerNum].viewAngles
		p.categorizePosition()
		p.predictMoveOut()
		return
	}

	if noPredict.Float() != 0 && !p.session.mvdPlayback {
		p.game.SimVelocity = to.Players[p.game.PlayerNum].Velocity
		p.game.simOrigin = to.Players[p.game.PlayerNum].Origin
		p.categorizePosition()
		p.predictMoveOut()
		return
	}

	oldPhysEnt := p.move.NumPhysEnts
	p.setSolidPlayers(p.game.PlayerNum)

	// run frames until to->senttime >= playertime

	if p.game.ValidSequence >= 0 {
		for i := p.game.ValidSequence; i < p.session.NetChan.OutgoingSequence-1; i++ {
			from := &p.game.Frames[i&protocol.UpdateMask]
			to = &p.game.Frames[(i+1)&protocol.UpdateMask]
			p.predictUserCmd(&from.Players[p.game.PlayerNum], &to.Players[p.game.PlayerNum], &to.cmd)
		}
	}

	to = &p.game.Frames[(p.session.NetChan.OutgoingSequence-1)&protocol.UpdateMask]
	p.move.NumPhysEnts = oldPhysEnt
	p.game.simOrigin = to.Players[p.game.PlayerNum].Origin
	p.game.SimVelocity = to.Players[p.game.PlayerNum].Velocity
	p.game.onGround = p.move.OnGround
	p.lerpMove()
	p.predictMoveOut()
}

// Players are predicted twice, first without clipping against other
// players, then with it. This is the first phase.
func (p *prediction) setUpPlayerPrediction(predict bool) {
	playerTime := p.session.RealTime - float64(p.session.latency) + 0.02
	if playerTime > p.session.RealTime {
		playerTime = p.session.RealTime
	}

	frame := &p.game.Frames[p.game.ParseCount&protocol.UpdateMask]

	var exact PlayerState
	for j := range protocol.MaxClients {
		predicted := &p.players[j]
		state := &frame.Players[j]

		predicted.active = false

		if state.MessageNum != p.game.ParseCount {
			continue // not present this frame
		}

		if state.ModelIndex == 0 {
			continue
		}

		predicted.active = true
		predicted.flags = state.flags

		// note that the local player is special, since he moves locally
		// we use his last predicted postition
		if j == p.game.PlayerNum {
			predicted.origin = p.game.Frames[p.session.NetChan.OutgoingSequence&protocol.UpdateMask].Players[p.game.PlayerNum].Origin
		} else {
			// only predict half the move to minimize overruns
			msec := int(500 * (playerTime - state.stateTime))
			if msec <= 0 || predictPlayers.Float() == 0 || !predict || p.session.mvdPlayback || p.game.WorldModel == nil {
				predicted.origin = state.Origin
			} else {
				// predict players movement
				if msec > 255 {
					msec = 255
				}
				state.command.Msec = byte(msec)

				p.predictUserCmd(state, &exact, &state.command)
				predicted.origin = exact.Origin
			}
		}
	}
}

// Adds the players to the pmove physents of the current frame.
// setUpPlayerPrediction must be called first, and pmove must hold the world
// and the solid entities already (predictMove sees to that).
func (p *prediction) setSolidPlayers(playerNum int) {
	if solidPlayers.Float() == 0 {
		return
	}

	for j := range protocol.MaxClients {
		predicted := &p.players[j]

		if p.move.NumPhysEnts == pmove.MaxPhysEnts {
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

		ent := &p.move.PhysEnts[p.move.NumPhysEnts]
		ent.Model = nil
		ent.Origin = predicted.origin
		ent.Mins = pmove.PlayerMins
		ent.Maxs = pmove.PlayerMaxs
		p.move.NumPhysEnts++
	}
}

// RegisterPrediction registers the variables of movement prediction.
func RegisterPrediction() {
	cvar.SetGroup(cvar.GroupNetwork)
	cvar.Register(&noPredict)
	cvar.Register(&pushLatency)

	cvar.ResetGroup()
}
