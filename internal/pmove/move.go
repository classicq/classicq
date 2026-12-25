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

package pmove

import (
	"math"

	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
)

// MaxPhysEnts is how many solid things a move can run into.
const MaxPhysEnts = 64

// PhysEnt is something solid in the way of a move: a BSP model with its
// clipping hulls, or a box.
type PhysEnt struct {
	Origin     qmath.Vec3
	Model      *model.Model // only for bsp models
	Mins, Maxs qmath.Vec3   // only for non-bsp models
	Info       int          // for client or server to identify
}

// Type is the kind of movement a State is in.
type Type int

// The movement types.
const (
	Normal       Type = iota // normal ground movement
	OldSpectator             // fly, no clip to world (QW bug)
	Spectator                // fly, no clip to world
	Dead                     // no acceleration
	Fly                      // fly, bump into walls
)

// State holds a player move: what goes in (the player, the solid things
// around, the command and the server's settings) and what comes out.
type State struct {
	// player state
	Origin        qmath.Vec3
	Angles        qmath.Vec3
	Velocity      qmath.Vec3
	JumpHeld      bool
	JumpMsec      int // msec since last jump
	WaterJumpTime float32
	Type          Type

	// world state
	NumPhysEnts int
	PhysEnts    [MaxPhysEnts]PhysEnt // 0 should be the world

	// input
	Cmd  protocol.UserCmd
	Vars Vars

	// results
	NumTouch   int
	TouchIndex [MaxPhysEnts]int
	OnGround   bool
	GroundEnt  int // index into PhysEnts, only valid when OnGround is set
	WaterLevel int
	WaterType  int

	// scratch of the move in progress
	frameTime          float32
	forward, right, up qmath.Vec3
	groundPlane        Plane
}

// Vars are the movement settings of the server.
type Vars struct {
	Gravity           float32
	StopSpeed         float32
	MaxSpeed          float32
	SpectatorMaxSpeed float32
	Accelerate        float32
	AirAccelerate     float32
	WaterAccelerate   float32
	Friction          float32
	WaterFriction     float32
	EntGravity        float32
	BunnySpeedCap     float32
	KTJump            float32
	SlideFix          int
	AirStep           int
}

// PlayerMins is the low corner of the player's bounding box.
var PlayerMins = qmath.Vec3{-16, -16, -24}

// PlayerMaxs is the high corner of the player's bounding box.
var PlayerMaxs = qmath.Vec3{16, 16, 32}

const (
	stepSize      = 18
	minStepNormal = 0.7 // roughly 45 degrees
	stopEpsilon   = 0.1

	flyFriction = 4

	blockedFloor = 1
	blockedStep  = 2
	blockedOther = 4
)

// Slide off of the impacting object
// returns the blocked flags (1 = floor, 2 = step / wall)
func clipVelocity(in, normal, out *qmath.Vec3, overbounce float32) int {
	blocked := 0
	if normal[2] > 0 {
		blocked |= blockedFloor // floor
	} else if normal[2] == 0 {
		blocked |= blockedStep // step
	}

	backoff := qmath.Dot(in, normal) * overbounce

	for i := range 3 {
		change := normal[i] * backoff
		out[i] = in[i] - change
		if float64(out[i]) > -stopEpsilon && float64(out[i]) < stopEpsilon {
			out[i] = 0
		}
	}

	return blocked
}

const maxClipPlanes = 5

// The basic solid body movement clip that slides along multiple planes
func (pm *State) slideMove() int {
	var i, j int
	var dir, primalVelocity, originalVelocity, end qmath.Vec3
	var planes [maxClipPlanes]qmath.Vec3
	var trace Trace

	numBumps := 4

	blocked := 0
	originalVelocity = pm.Velocity
	primalVelocity = pm.Velocity
	numPlanes := 0

	timeLeft := pm.frameTime

	for range numBumps {
		end.SetMA(&pm.Origin, timeLeft, &pm.Velocity)
		trace = pm.PlayerTrace(&pm.Origin, &end)

		if trace.StartSolid || trace.AllSolid {
			// entity is trapped in another solid
			pm.Velocity = qmath.Vec3{}
			return 3
		}

		if trace.Fraction > 0 {
			// actually covered some distance
			pm.Origin = trace.EndPos
			numPlanes = 0
		}

		if trace.Fraction == 1 {
			break // moved the entire distance
		}

		// save entity for contact
		if pm.NumTouch < MaxPhysEnts {
			pm.TouchIndex[pm.NumTouch] = trace.Ent
			pm.NumTouch++
		}

		if float64(trace.Plane.Normal[2]) >= minStepNormal {
			blocked |= blockedFloor
		} else if trace.Plane.Normal[2] == 0 {
			blocked |= blockedStep
		} else {
			blocked |= blockedOther
		}

		timeLeft -= timeLeft * trace.Fraction

		// cliped to another plane
		if numPlanes >= maxClipPlanes {
			// this shouldn't really happen
			pm.Velocity = qmath.Vec3{}
			break
		}

		planes[numPlanes] = trace.Plane.Normal
		numPlanes++

		// modify originalVelocity so it parallels all of the clip planes
		for i = 0; i < numPlanes; i++ {
			clipVelocity(&originalVelocity, &planes[i], &pm.Velocity, 1)
			for j = 0; j < numPlanes; j++ {
				if j != i {
					if qmath.Dot(&pm.Velocity, &planes[j]) < 0 {
						break // not ok
					}
				}
			}
			if j == numPlanes {
				break
			}
		}

		if i != numPlanes {
			// go along this plane
		} else {
			// go along the crease
			if numPlanes != 2 {
				pm.Velocity = qmath.Vec3{}
				break
			}
			dir = qmath.Cross(planes[0], planes[1])
			d := qmath.Dot(&dir, &pm.Velocity)
			pm.Velocity.SetScale(&dir, d)
		}

		// if velocity is against the original velocity, stop dead to avoid tiny occilations in sloping corners
		if qmath.Dot(&pm.Velocity, &primalVelocity) <= 0 {
			pm.Velocity = qmath.Vec3{}
			break
		}
	}

	if pm.WaterJumpTime != 0 {
		pm.Velocity = primalVelocity
	}
	return blocked
}

// Each intersection will try to step over the obstruction instead of sliding along it.
func (pm *State) stepSlideMove(inAir bool) int {
	var dest qmath.Vec3
	var trace Trace
	var original, originalVel, down, up, downVel qmath.Vec3
	var downDist, upDist, step float32

	// try sliding forward both on ground and up 16 pixels
	// take the move that goes farthest
	original = pm.Origin
	originalVel = pm.Velocity

	blocked := pm.slideMove()

	if blocked == 0 {
		return blocked // moved the entire distance
	}

	if inAir {
		// don't let us step up unless it's indeed a step we bumped in
		// (that is, there's solid ground below)
		if blocked&blockedStep == 0 {
			return blocked
		}

		var org qmath.Vec3
		if originalVel[2] < 0 {
			org = pm.Origin
		} else {
			org = original
		}
		dest = org
		dest[2] -= stepSize
		trace = pm.PlayerTrace(&org, &dest)
		if trace.Fraction == 1 || float64(trace.Plane.Normal[2]) < minStepNormal {
			return blocked
		}

		// shorten the step, otherwise it would be possible to walk up
		// more than stepSize
		step = stepSize - (org[2] - trace.EndPos[2])
	} else {
		step = stepSize
	}

	down = pm.Origin
	downVel = pm.Velocity

	pm.Origin = original
	pm.Velocity = originalVel

	// move up a stair height
	dest = pm.Origin
	dest[2] += step
	trace = pm.PlayerTrace(&pm.Origin, &dest)
	if !trace.StartSolid && !trace.AllSolid {
		pm.Origin = trace.EndPos
	}

	if inAir && originalVel[2] < 0 {
		pm.Velocity[2] = 0
	}

	pm.slideMove()

	// press down the stepheight
	dest = pm.Origin
	dest[2] -= step
	trace = pm.PlayerTrace(&pm.Origin, &dest)
	useDown := false
	if trace.Fraction != 1 && float64(trace.Plane.Normal[2]) < minStepNormal {
		useDown = true
	} else {
		if !trace.StartSolid && !trace.AllSolid {
			pm.Origin = trace.EndPos
		}

		if pm.Origin[2] < original[2] {
			useDown = true
		} else {
			up = pm.Origin

			// decide which one went farther
			downDist = (down[0]-original[0])*(down[0]-original[0]) + (down[1]-original[1])*(down[1]-original[1])
			upDist = (up[0]-original[0])*(up[0]-original[0]) + (up[1]-original[1])*(up[1]-original[1])

			if downDist >= upDist {
				useDown = true
			}
		}
	}

	if useDown {
		pm.Origin = down
		pm.Velocity = downVel
		return blocked
	}

	// copy z value from slide move
	pm.Velocity[2] = downVel[2]

	if !pm.OnGround && pm.WaterLevel < 2 && blocked&blockedStep != 0 {
		// airstep: 16-unit step kills 16% horizontal velocity
		scale := float32(1 - 0.01*float64(pm.Origin[2]-original[2]))
		pm.Velocity[0] *= scale
		pm.Velocity[1] *= scale
	}

	return blocked
}

// Handles both ground friction and water friction
func (pm *State) friction() {
	var drop float32
	var start, stop qmath.Vec3

	if pm.WaterJumpTime != 0 {
		return
	}

	speed := pm.Velocity.Length()
	if speed < 1 {
		pm.Velocity[0] = 0
		pm.Velocity[1] = 0
		if pm.Type == Fly {
			pm.Velocity[2] = 0
		}
		return
	}

	if pm.WaterLevel >= 2 {
		// apply water friction, even if in fly mode
		drop = speed * pm.Vars.WaterFriction * float32(pm.WaterLevel) * pm.frameTime
	} else if pm.Type == Fly {
		// apply flymode friction
		drop = speed * flyFriction * pm.frameTime
	} else if pm.OnGround {
		// apply ground friction
		friction := pm.Vars.Friction

		// if the leading edge is over a dropoff, increase friction
		if pm.OnGround {
			start[0] = pm.Origin[0] + pm.Velocity[0]/speed*16
			stop[0] = start[0]
			start[1] = pm.Origin[1] + pm.Velocity[1]/speed*16
			stop[1] = start[1]
			start[2] = pm.Origin[2] + PlayerMins[2]
			stop[2] = start[2] - 34

			trace := pm.PlayerTrace(&start, &stop)

			if trace.Fraction == 1 {
				friction *= 2
			}
		}

		var control float32
		if speed < pm.Vars.StopSpeed {
			control = pm.Vars.StopSpeed
		} else {
			control = speed
		}
		drop = control * friction * pm.frameTime
	} else {
		return // in air, no friction
	}

	// scale the velocity
	newSpeed := speed - drop
	newSpeed = max(newSpeed, 0)
	newSpeed /= speed

	pm.Velocity.SetScale(&pm.Velocity, newSpeed)
}

func (pm *State) accelerate(wishDir *qmath.Vec3, wishSpeed, accel float32) {
	if pm.Type == Dead {
		return
	}
	if pm.WaterJumpTime != 0 {
		return
	}

	currentSpeed := qmath.Dot(&pm.Velocity, wishDir)
	addSpeed := wishSpeed - currentSpeed
	if addSpeed <= 0 {
		return
	}
	accelSpeed := accel * pm.frameTime * wishSpeed
	if accelSpeed > addSpeed {
		accelSpeed = addSpeed
	}

	pm.Velocity.SetMA(&pm.Velocity, accelSpeed, wishDir)
}

func (pm *State) airAccelerate(wishDir *qmath.Vec3, wishSpeed, accel float32) {
	var originalSpeed float32
	wishSpd := wishSpeed

	if pm.Type == Dead {
		return
	}
	if pm.WaterJumpTime != 0 {
		return
	}

	if pm.Vars.BunnySpeedCap > 0 {
		originalSpeed = float32(math.Sqrt(float64(pm.Velocity[0]*pm.Velocity[0] + pm.Velocity[1]*pm.Velocity[1])))
	}

	wishSpd = min(wishSpd, 30)
	currentSpeed := qmath.Dot(&pm.Velocity, wishDir)
	addSpeed := wishSpd - currentSpeed
	if addSpeed <= 0 {
		return
	}
	accelSpeed := accel * wishSpeed * pm.frameTime
	accelSpeed = min(accelSpeed, addSpeed)

	pm.Velocity.SetMA(&pm.Velocity, accelSpeed, wishDir)

	if pm.Vars.BunnySpeedCap > 0 {
		newSpeed := float32(math.Sqrt(float64(pm.Velocity[0]*pm.Velocity[0] + pm.Velocity[1]*pm.Velocity[1])))
		if newSpeed > originalSpeed {
			speedCap := pm.Vars.MaxSpeed * pm.Vars.BunnySpeedCap
			if newSpeed > speedCap {
				if originalSpeed < speedCap {
					originalSpeed = speedCap
				}
				pm.Velocity[0] *= originalSpeed / newSpeed
				pm.Velocity[1] *= originalSpeed / newSpeed
			}
		}
	}
}

func (pm *State) waterMove() {
	var wishVel, wishDir qmath.Vec3

	// user intentions
	for i := range 3 {
		wishVel[i] = pm.forward[i]*float32(pm.Cmd.ForwardMove) + pm.right[i]*float32(pm.Cmd.SideMove)
	}

	if pm.Type != Fly && pm.Cmd.ForwardMove == 0 && pm.Cmd.SideMove == 0 && pm.Cmd.UpMove == 0 {
		wishVel[2] -= 60 // drift towards bottom
	} else {
		wishVel[2] += float32(pm.Cmd.UpMove)
	}

	wishDir = wishVel
	wishSpeed := wishDir.Normalize()

	if wishSpeed > pm.Vars.MaxSpeed {
		wishVel = qmath.Scale(wishVel, pm.Vars.MaxSpeed/wishSpeed)
		wishSpeed = pm.Vars.MaxSpeed
	}
	wishSpeed = float32(float64(wishSpeed) * 0.7)

	// water acceleration
	pm.accelerate(&wishDir, wishSpeed, pm.Vars.WaterAccelerate)

	pm.stepSlideMove(false)
}

func (pm *State) flyMove() {
	var wishVel, wishDir qmath.Vec3

	for i := range 3 {
		wishVel[i] = pm.forward[i]*float32(pm.Cmd.ForwardMove) + pm.right[i]*float32(pm.Cmd.SideMove)
	}

	wishVel[2] += float32(pm.Cmd.UpMove)

	wishDir = wishVel
	wishSpeed := wishDir.Normalize()

	if wishSpeed > pm.Vars.MaxSpeed {
		wishVel = qmath.Scale(wishVel, pm.Vars.MaxSpeed/wishSpeed)
		wishSpeed = pm.Vars.MaxSpeed
	}

	pm.accelerate(&wishDir, wishSpeed, pm.Vars.Accelerate)

	pm.stepSlideMove(false)
}

func (pm *State) airMove() {
	var wishVel, wishDir qmath.Vec3

	forwardMove := float32(pm.Cmd.ForwardMove)
	sideMove := float32(pm.Cmd.SideMove)

	pm.forward[2] = 0
	pm.right[2] = 0
	pm.forward.Normalize()
	pm.right.Normalize()

	for i := range 2 {
		wishVel[i] = pm.forward[i]*forwardMove + pm.right[i]*sideMove
	}
	wishVel[2] = 0

	wishDir = wishVel
	wishSpeed := wishDir.Normalize()

	// clamp to server defined max speed
	if wishSpeed > pm.Vars.MaxSpeed {
		wishVel = qmath.Scale(wishVel, pm.Vars.MaxSpeed/wishSpeed)
		wishSpeed = pm.Vars.MaxSpeed
	}

	if pm.OnGround {
		if pm.Velocity[2] > 0 || pm.Vars.SlideFix == 0 {
			pm.Velocity[2] = 0
		}
		pm.accelerate(&wishDir, wishSpeed, pm.Vars.Accelerate)
		pm.Velocity[2] -= pm.Vars.EntGravity * pm.Vars.Gravity * pm.frameTime

		if pm.Vars.SlideFix == 0 {
			pm.Velocity[2] = 0
		}

		if pm.Velocity[0] == 0 && pm.Velocity[1] == 0 {
			pm.Velocity[2] = 0
			return
		}

		pm.stepSlideMove(false)
	} else {
		// not on ground, so little effect on velocity
		pm.airAccelerate(&wishDir, wishSpeed, pm.Vars.Accelerate)

		// add gravity
		pm.Velocity[2] -= pm.Vars.EntGravity * pm.Vars.Gravity * pm.frameTime

		if pm.Vars.AirStep != 0 {
			pm.stepSlideMove(true)
		} else {
			pm.slideMove()
		}
	}
}

// CategorizePosition sets OnGround, GroundEnt, WaterLevel and WaterType for
// the Origin and snaps a standing player to the ground.
func (pm *State) CategorizePosition() {
	var point qmath.Vec3
	var trace Trace

	// if the player hull point one unit down is solid, the player is on ground

	// see if standing on something solid
	point[0] = pm.Origin[0]
	point[1] = pm.Origin[1]
	point[2] = pm.Origin[2] - 1
	if pm.Velocity[2] > 180 {
		pm.OnGround = false
	} else {
		trace = pm.PlayerTrace(&pm.Origin, &point)
		if trace.Fraction == 1 || float64(trace.Plane.Normal[2]) < minStepNormal {
			pm.OnGround = false
		} else {
			pm.OnGround = true
			pm.GroundEnt = trace.Ent
			pm.groundPlane = trace.Plane
			pm.WaterJumpTime = 0
		}

		// standing on an entity other than the world
		if trace.Ent > 0 {
			if pm.NumTouch < MaxPhysEnts {
				pm.TouchIndex[pm.NumTouch] = trace.Ent
				pm.NumTouch++
			}
		}
	}

	// get waterlevel
	pm.WaterLevel = 0
	pm.WaterType = model.ContentsEmpty

	point[2] = pm.Origin[2] + PlayerMins[2] + 1
	cont := pm.pointContents(&point)

	if cont <= model.ContentsWater {
		pm.WaterType = cont
		pm.WaterLevel = 1
		point[2] = float32(float64(pm.Origin[2]) + float64(PlayerMins[2]+PlayerMaxs[2])*0.5)
		cont = pm.pointContents(&point)
		if cont <= model.ContentsWater {
			pm.WaterLevel = 2
			point[2] = pm.Origin[2] + 22
			cont = pm.pointContents(&point)
			if cont <= model.ContentsWater {
				pm.WaterLevel = 3
			}
		}
	}

	// snap to ground unless in fly mode or underwater
	if pm.OnGround && pm.Type != Fly && pm.WaterLevel < 2 {
		if !trace.StartSolid && !trace.AllSolid {
			pm.Origin = trace.EndPos
		}
	}
}

func (pm *State) checkJump() {
	if pm.Type == Fly {
		return
	}

	if pm.Type == Dead {
		pm.JumpHeld = true // don't jump on respawn
		return
	}

	if pm.Cmd.Buttons&protocol.ButtonJump == 0 {
		pm.JumpHeld = false
		return
	}

	if pm.WaterJumpTime != 0 {
		return
	}

	if pm.WaterLevel >= 2 {
		// swimming, not jumping
		pm.OnGround = false

		if pm.WaterType == model.ContentsWater {
			pm.Velocity[2] = 100
		} else if pm.WaterType == model.ContentsSlime {
			pm.Velocity[2] = 80
		} else {
			pm.Velocity[2] = 50
		}
		return
	}

	if !pm.OnGround {
		return // in air, so no effect
	}

	if pm.JumpHeld && pm.JumpMsec == 0 {
		return // don't pogo stick
	}

	// check for jump bug
	// the ground plane was set by CategorizePosition
	if pm.Velocity[2] < 0 && float64(qmath.Dot(&pm.Velocity, &pm.groundPlane.Normal)) < -0.1 {
		// the velocity is pointing into the ground, clip it
		clipVelocity(&pm.Velocity, &pm.groundPlane.Normal, &pm.Velocity, 1)
	}

	pm.OnGround = false
	pm.Velocity[2] += 270

	if pm.Vars.KTJump > 0 {
		if pm.Vars.KTJump > 1 {
			pm.Vars.KTJump = 1
		}
		if pm.Velocity[2] < 270 {
			pm.Velocity[2] = pm.Velocity[2]*(1-pm.Vars.KTJump) + 270*pm.Vars.KTJump
		}
	}

	pm.JumpHeld = true // don't jump again until released

	pm.JumpMsec = int(pm.Cmd.Msec)
}

func (pm *State) checkWaterJump() {
	var spot qmath.Vec3
	var flatForward qmath.Vec3

	if pm.WaterJumpTime != 0 {
		return
	}

	// don't hop out if we just jumped in
	if pm.Velocity[2] < -180 {
		return
	}

	// see if near an edge
	flatForward[0] = pm.forward[0]
	flatForward[1] = pm.forward[1]
	flatForward[2] = 0
	flatForward.Normalize()

	spot = qmath.MA(pm.Origin, 24, flatForward)
	spot[2] += 8
	cont := pm.pointContents(&spot)
	if cont != model.ContentsSolid {
		return
	}
	spot[2] += 24
	cont = pm.pointContents(&spot)
	if cont != model.ContentsEmpty {
		return
	}
	// jump out of water
	pm.Velocity = qmath.Scale(flatForward, 50)
	pm.Velocity[2] = 310
	pm.WaterJumpTime = 2 // safety net
	pm.JumpHeld = true   // don't jump again until released
}

var nudgeSign = [3]int{0, -1, 1}

// If the origin is in a solid position, try nudging slightly on all axis to allow for the cut precision of the net coordinates
func (pm *State) nudgePosition() {
	base := pm.Origin

	for i := range 3 {
		pm.Origin[i] = float32(float64(int(pm.Origin[i]*8)) * 0.125)
	}

	for z := 0; z <= 2; z++ {
		for y := 0; y <= 2; y++ {
			for x := 0; x <= 2; x++ {
				pm.Origin[0] = float32(float64(base[0]) + float64(nudgeSign[x])*0.125)
				pm.Origin[1] = float32(float64(base[1]) + float64(nudgeSign[y])*0.125)
				pm.Origin[2] = float32(float64(base[2]) + float64(nudgeSign[z])*0.125)
				if pm.testPlayerPosition(&pm.Origin) {
					return
				}
			}
		}
	}
	pm.Origin = base
}

func (pm *State) spectatorMove() {
	var wishVel, wishDir qmath.Vec3

	// friction
	speed := pm.Velocity.Length()
	if speed < 1 {
		pm.Velocity = qmath.Vec3{}
	} else {
		friction := float32(float64(pm.Vars.Friction) * 1.5) // extra friction
		var control float32
		if speed < pm.Vars.StopSpeed {
			control = pm.Vars.StopSpeed
		} else {
			control = speed
		}
		drop := control * friction * pm.frameTime

		// scale the velocity
		newSpeed := speed - drop
		if newSpeed < 0 {
			newSpeed = 0
		}
		newSpeed /= speed

		pm.Velocity.SetScale(&pm.Velocity, newSpeed)
	}

	// accelerate
	forwardMove := float32(pm.Cmd.ForwardMove)
	sideMove := float32(pm.Cmd.SideMove)

	pm.forward.Normalize()
	pm.right.Normalize()

	for i := range 3 {
		wishVel[i] = pm.forward[i]*forwardMove + pm.right[i]*sideMove
	}
	wishVel[2] += float32(pm.Cmd.UpMove)

	wishDir = wishVel
	wishSpeed := wishDir.Normalize()

	// clamp to server defined max speed
	if wishSpeed > pm.Vars.SpectatorMaxSpeed {
		wishVel = qmath.Scale(wishVel, pm.Vars.SpectatorMaxSpeed/wishSpeed)
		wishSpeed = pm.Vars.SpectatorMaxSpeed
	}

	currentSpeed := qmath.Dot(&pm.Velocity, &wishDir)
	addSpeed := wishSpeed - currentSpeed

	// Buggy QW spectator mode, kept for compatibility
	if pm.Type == OldSpectator {
		if addSpeed <= 0 {
			return
		}
	}

	if addSpeed > 0 {
		accelSpeed := pm.Vars.Accelerate * pm.frameTime * wishSpeed
		accelSpeed = min(accelSpeed, addSpeed)
		pm.Velocity.SetMA(&pm.Velocity, accelSpeed, &wishDir)
	}

	// move
	pm.Origin.SetMA(&pm.Origin, pm.frameTime, &pm.Velocity)
}

// Move runs Cmd: Origin, Angles and Velocity change in place, and NumTouch
// and TouchIndex list the PhysEnts touched on the way.
func (pm *State) Move() {
	pm.frameTime = float32(float64(pm.Cmd.Msec) * 0.001)
	pm.NumTouch = 0

	// take angles directly from command
	pm.Angles = pm.Cmd.Angles
	qmath.AngleVectors(pm.Angles, &pm.forward, &pm.right, &pm.up)

	if pm.Type == Spectator || pm.Type == OldSpectator {
		pm.spectatorMove()
		pm.OnGround = false
		return
	}

	pm.nudgePosition()

	// set onground, watertype, and waterlevel
	pm.CategorizePosition()

	if pm.WaterLevel == 2 && pm.Type != Fly {
		pm.checkWaterJump()
	}

	if pm.Velocity[2] < 0 || pm.Type == Dead {
		pm.WaterJumpTime = 0
	}

	if pm.WaterJumpTime != 0 {
		pm.WaterJumpTime -= pm.frameTime
		if pm.WaterJumpTime < 0 {
			pm.WaterJumpTime = 0
		}
	}

	if pm.JumpMsec != 0 {
		pm.JumpMsec += int(pm.Cmd.Msec)
		if pm.JumpMsec > 50 {
			pm.JumpMsec = 0
		}
	}

	pm.checkJump()

	pm.friction()

	if pm.WaterLevel >= 2 {
		pm.waterMove()
	} else if pm.Type == Fly {
		pm.flyMove()
	} else {
		pm.airMove()
	}

	// set onground, watertype, and waterlevel for final spot
	pm.CategorizePosition()

	// this is to make sure landing sound is not played twice
	// and falling damage is calculated correctly
	if pm.OnGround && pm.Velocity[2] < -300 && float64(qmath.Dot(&pm.Velocity, &pm.groundPlane.Normal)) < -0.1 {
		clipVelocity(&pm.Velocity, &pm.groundPlane.Normal, &pm.Velocity, 1)
	}
}
