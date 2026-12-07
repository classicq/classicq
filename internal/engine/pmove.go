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

	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
)

// pm.h

type pmplane_t struct {
	Normal qmath.Vec3
	Dist   float32
}

type Pmtrace_t struct {
	Allsolid   bool // if true, plane is not valid
	Startsolid bool // if true, the initial point was in a solid area
	Inopen     bool
	Inwater    bool
	Fraction   float32    // time completed, 1.0 = didn't hit anything
	Endpos     qmath.Vec3 // final position
	Plane      pmplane_t  // surface normal at impact
	Ent        int        // entity the surface is on
	Draw_plane *qmath.Plane
}

const MAX_PHYSENTS = 64

type Physent_t struct {
	Origin     qmath.Vec3
	Model      *model.Model // only for bsp models
	Mins, Maxs qmath.Vec3   // only for non-bsp models
	Info       int          // for client or server to identify
}

type Pmtype_t int

const (
	PM_NORMAL        Pmtype_t = iota // normal ground movement
	PM_OLD_SPECTATOR                 // fly, no clip to world (QW bug)
	PM_SPECTATOR                     // fly, no clip to world
	PM_DEAD                          // no acceleration
	PM_FLY                           // fly, bump into walls
)

type Playermove_t struct {
	// player state
	Origin        qmath.Vec3
	Angles        qmath.Vec3
	Velocity      qmath.Vec3
	Jump_held     bool
	Jump_msec     int // msec since last jump
	Waterjumptime float32
	Pm_type       Pmtype_t

	// world state
	Numphysent int
	Physents   [MAX_PHYSENTS]Physent_t // 0 should be the world

	// input
	Cmd      protocol.UserCmd
	Movevars Movevars_t

	// results
	Numtouch   int
	Touchindex [MAX_PHYSENTS]int
	Onground   bool
	Groundent  int // index in physents array, only valid when onground is true
	Waterlevel int
	Watertype  int

	// scratch of the move in progress
	frametime          float32
	forward, right, up qmath.Vec3
	groundplane        pmplane_t
}

type Movevars_t struct {
	Gravity           float32
	Stopspeed         float32
	Maxspeed          float32
	Spectatormaxspeed float32
	Accelerate        float32
	Airaccelerate     float32
	Wateraccelerate   float32
	Friction          float32
	Waterfriction     float32
	Entgravity        float32
	Bunnyspeedcap     float32
	Ktjump            float32
	Slidefix          int
	Airstep           int
}

// pm.c

var Player_mins = qmath.Vec3{-16, -16, -24}
var Player_maxs = qmath.Vec3{16, 16, 32}

const (
	STEPSIZE        = 18
	MIN_STEP_NORMAL = 0.7 // roughly 45 degrees
	STOP_EPSILON    = 0.1

	pm_flyfriction = 4

	BLOCKED_FLOOR = 1
	BLOCKED_STEP  = 2
	BLOCKED_OTHER = 4
	BLOCKED_ANY   = 7
)

// Slide off of the impacting object
// returns the blocked flags (1 = floor, 2 = step / wall)
func PM_ClipVelocity(in, normal, out *qmath.Vec3, overbounce float32) int {
	blocked := 0
	if normal[2] > 0 {
		blocked |= BLOCKED_FLOOR // floor
	} else if normal[2] == 0 {
		blocked |= BLOCKED_STEP // step
	}

	backoff := qmath.Dot(in, normal) * overbounce

	for i := 0; i < 3; i++ {
		change := normal[i] * backoff
		out[i] = in[i] - change
		if float64(out[i]) > -STOP_EPSILON && float64(out[i]) < STOP_EPSILON {
			out[i] = 0
		}
	}

	return blocked
}

const MAX_CLIP_PLANES = 5

// The basic solid body movement clip that slides along multiple planes
func (pm *Playermove_t) PM_SlideMove() int {
	var i, j int
	var dir, primal_velocity, original_velocity, end qmath.Vec3
	var planes [MAX_CLIP_PLANES]qmath.Vec3
	var trace Pmtrace_t

	numbumps := 4

	blocked := 0
	original_velocity = pm.Velocity
	primal_velocity = pm.Velocity
	numplanes := 0

	time_left := pm.frametime

	for bumpcount := 0; bumpcount < numbumps; bumpcount++ {
		end.SetMA(&pm.Origin, time_left, &pm.Velocity)
		trace = pm.PM_PlayerTrace(&pm.Origin, &end)

		if trace.Startsolid || trace.Allsolid {
			// entity is trapped in another solid
			pm.Velocity = qmath.Vec3{}
			return 3
		}

		if trace.Fraction > 0 {
			// actually covered some distance
			pm.Origin = trace.Endpos
			numplanes = 0
		}

		if trace.Fraction == 1 {
			break // moved the entire distance
		}

		// save entity for contact
		if pm.Numtouch < MAX_PHYSENTS {
			pm.Touchindex[pm.Numtouch] = trace.Ent
			pm.Numtouch++
		}

		if float64(trace.Plane.Normal[2]) >= MIN_STEP_NORMAL {
			blocked |= BLOCKED_FLOOR
		} else if trace.Plane.Normal[2] == 0 {
			blocked |= BLOCKED_STEP
		} else {
			blocked |= BLOCKED_OTHER
		}

		time_left -= time_left * trace.Fraction

		// cliped to another plane
		if numplanes >= MAX_CLIP_PLANES {
			// this shouldn't really happen
			pm.Velocity = qmath.Vec3{}
			break
		}

		planes[numplanes] = trace.Plane.Normal
		numplanes++

		// modify original_velocity so it parallels all of the clip planes
		for i = 0; i < numplanes; i++ {
			PM_ClipVelocity(&original_velocity, &planes[i], &pm.Velocity, 1)
			for j = 0; j < numplanes; j++ {
				if j != i {
					if qmath.Dot(&pm.Velocity, &planes[j]) < 0 {
						break // not ok
					}
				}
			}
			if j == numplanes {
				break
			}
		}

		if i != numplanes {
			// go along this plane
		} else {
			// go along the crease
			if numplanes != 2 {
				pm.Velocity = qmath.Vec3{}
				break
			}
			dir = qmath.Cross(planes[0], planes[1])
			d := qmath.Dot(&dir, &pm.Velocity)
			pm.Velocity.SetScale(&dir, d)
		}

		// if velocity is against the original velocity, stop dead to avoid tiny occilations in sloping corners
		if qmath.Dot(&pm.Velocity, &primal_velocity) <= 0 {
			pm.Velocity = qmath.Vec3{}
			break
		}
	}

	if pm.Waterjumptime != 0 {
		pm.Velocity = primal_velocity
	}
	return blocked
}

// Each intersection will try to step over the obstruction instead of sliding along it.
func (pm *Playermove_t) PM_StepSlideMove(in_air bool) int {
	var dest qmath.Vec3
	var trace Pmtrace_t
	var original, originalvel, down, up, downvel qmath.Vec3
	var downdist, updist, stepsize float32

	// try sliding forward both on ground and up 16 pixels
	// take the move that goes farthest
	original = pm.Origin
	originalvel = pm.Velocity

	blocked := pm.PM_SlideMove()

	if blocked == 0 {
		return blocked // moved the entire distance
	}

	if in_air {
		// don't let us step up unless it's indeed a step we bumped in
		// (that is, there's solid ground below)
		if blocked&BLOCKED_STEP == 0 {
			return blocked
		}

		var org qmath.Vec3
		if originalvel[2] < 0 {
			org = pm.Origin
		} else {
			org = original
		}
		dest = org
		dest[2] -= STEPSIZE
		trace = pm.PM_PlayerTrace(&org, &dest)
		if trace.Fraction == 1 || float64(trace.Plane.Normal[2]) < MIN_STEP_NORMAL {
			return blocked
		}

		// adjust stepsize, otherwise it would be possible to walk up
		// a step higher than STEPSIZE
		stepsize = STEPSIZE - (org[2] - trace.Endpos[2])
	} else {
		stepsize = STEPSIZE
	}

	down = pm.Origin
	downvel = pm.Velocity

	pm.Origin = original
	pm.Velocity = originalvel

	// move up a stair height
	dest = pm.Origin
	dest[2] += stepsize
	trace = pm.PM_PlayerTrace(&pm.Origin, &dest)
	if !trace.Startsolid && !trace.Allsolid {
		pm.Origin = trace.Endpos
	}

	if in_air && originalvel[2] < 0 {
		pm.Velocity[2] = 0
	}

	pm.PM_SlideMove()

	// press down the stepheight
	dest = pm.Origin
	dest[2] -= stepsize
	trace = pm.PM_PlayerTrace(&pm.Origin, &dest)
	usedown := false
	if trace.Fraction != 1 && float64(trace.Plane.Normal[2]) < MIN_STEP_NORMAL {
		usedown = true
	} else {
		if !trace.Startsolid && !trace.Allsolid {
			pm.Origin = trace.Endpos
		}

		if pm.Origin[2] < original[2] {
			usedown = true
		} else {
			up = pm.Origin

			// decide which one went farther
			downdist = (down[0]-original[0])*(down[0]-original[0]) + (down[1]-original[1])*(down[1]-original[1])
			updist = (up[0]-original[0])*(up[0]-original[0]) + (up[1]-original[1])*(up[1]-original[1])

			if downdist >= updist {
				usedown = true
			}
		}
	}

	if usedown {
		pm.Origin = down
		pm.Velocity = downvel
		return blocked
	}

	// copy z value from slide move
	pm.Velocity[2] = downvel[2]

	if !pm.Onground && pm.Waterlevel < 2 && blocked&BLOCKED_STEP != 0 {
		// airstep: 16-unit step kills 16% horizontal velocity
		scale := float32(1 - 0.01*float64(pm.Origin[2]-original[2]))
		pm.Velocity[0] *= scale
		pm.Velocity[1] *= scale
	}

	return blocked
}

// Handles both ground friction and water friction
func (pm *Playermove_t) PM_Friction() {
	var drop float32
	var start, stop qmath.Vec3

	if pm.Waterjumptime != 0 {
		return
	}

	speed := pm.Velocity.Length()
	if speed < 1 {
		pm.Velocity[0] = 0
		pm.Velocity[1] = 0
		if pm.Pm_type == PM_FLY {
			pm.Velocity[2] = 0
		}
		return
	}

	if pm.Waterlevel >= 2 {
		// apply water friction, even if in fly mode
		drop = speed * pm.Movevars.Waterfriction * float32(pm.Waterlevel) * pm.frametime
	} else if pm.Pm_type == PM_FLY {
		// apply flymode friction
		drop = speed * pm_flyfriction * pm.frametime
	} else if pm.Onground {
		// apply ground friction
		friction := pm.Movevars.Friction

		// if the leading edge is over a dropoff, increase friction
		if pm.Onground {
			start[0] = pm.Origin[0] + pm.Velocity[0]/speed*16
			stop[0] = start[0]
			start[1] = pm.Origin[1] + pm.Velocity[1]/speed*16
			stop[1] = start[1]
			start[2] = pm.Origin[2] + Player_mins[2]
			stop[2] = start[2] - 34

			trace := pm.PM_PlayerTrace(&start, &stop)

			if trace.Fraction == 1 {
				friction *= 2
			}
		}

		var control float32
		if speed < pm.Movevars.Stopspeed {
			control = pm.Movevars.Stopspeed
		} else {
			control = speed
		}
		drop = control * friction * pm.frametime
	} else {
		return // in air, no friction
	}

	// scale the velocity
	newspeed := speed - drop
	newspeed = max(newspeed, 0)
	newspeed /= speed

	pm.Velocity.SetScale(&pm.Velocity, newspeed)
}

func (pm *Playermove_t) PM_Accelerate(wishdir *qmath.Vec3, wishspeed, accel float32) {
	if pm.Pm_type == PM_DEAD {
		return
	}
	if pm.Waterjumptime != 0 {
		return
	}

	currentspeed := qmath.Dot(&pm.Velocity, wishdir)
	addspeed := wishspeed - currentspeed
	if addspeed <= 0 {
		return
	}
	accelspeed := accel * pm.frametime * wishspeed
	if accelspeed > addspeed {
		accelspeed = addspeed
	}

	pm.Velocity.SetMA(&pm.Velocity, accelspeed, wishdir)
}

func (pm *Playermove_t) PM_AirAccelerate(wishdir *qmath.Vec3, wishspeed, accel float32) {
	var originalspeed float32
	wishspd := wishspeed

	if pm.Pm_type == PM_DEAD {
		return
	}
	if pm.Waterjumptime != 0 {
		return
	}

	if pm.Movevars.Bunnyspeedcap > 0 {
		originalspeed = float32(math.Sqrt(float64(pm.Velocity[0]*pm.Velocity[0] + pm.Velocity[1]*pm.Velocity[1])))
	}

	wishspd = min(wishspd, 30)
	currentspeed := qmath.Dot(&pm.Velocity, wishdir)
	addspeed := wishspd - currentspeed
	if addspeed <= 0 {
		return
	}
	accelspeed := accel * wishspeed * pm.frametime
	accelspeed = min(accelspeed, addspeed)

	pm.Velocity.SetMA(&pm.Velocity, accelspeed, wishdir)

	if pm.Movevars.Bunnyspeedcap > 0 {
		newspeed := float32(math.Sqrt(float64(pm.Velocity[0]*pm.Velocity[0] + pm.Velocity[1]*pm.Velocity[1])))
		if newspeed > originalspeed {
			speedcap := pm.Movevars.Maxspeed * pm.Movevars.Bunnyspeedcap
			if newspeed > speedcap {
				if originalspeed < speedcap {
					originalspeed = speedcap
				}
				pm.Velocity[0] *= originalspeed / newspeed
				pm.Velocity[1] *= originalspeed / newspeed
			}
		}
	}
}

func (pm *Playermove_t) PM_WaterMove() {
	var wishvel, wishdir qmath.Vec3

	// user intentions
	for i := 0; i < 3; i++ {
		wishvel[i] = pm.forward[i]*float32(pm.Cmd.ForwardMove) + pm.right[i]*float32(pm.Cmd.SideMove)
	}

	if pm.Pm_type != PM_FLY && pm.Cmd.ForwardMove == 0 && pm.Cmd.SideMove == 0 && pm.Cmd.UpMove == 0 {
		wishvel[2] -= 60 // drift towards bottom
	} else {
		wishvel[2] += float32(pm.Cmd.UpMove)
	}

	wishdir = wishvel
	wishspeed := wishdir.Normalize()

	if wishspeed > pm.Movevars.Maxspeed {
		wishvel = qmath.Scale(wishvel, pm.Movevars.Maxspeed/wishspeed)
		wishspeed = pm.Movevars.Maxspeed
	}
	wishspeed = float32(float64(wishspeed) * 0.7)

	// water acceleration
	pm.PM_Accelerate(&wishdir, wishspeed, pm.Movevars.Wateraccelerate)

	pm.PM_StepSlideMove(false)
}

func (pm *Playermove_t) PM_FlyMove() {
	var wishvel, wishdir qmath.Vec3

	for i := 0; i < 3; i++ {
		wishvel[i] = pm.forward[i]*float32(pm.Cmd.ForwardMove) + pm.right[i]*float32(pm.Cmd.SideMove)
	}

	wishvel[2] += float32(pm.Cmd.UpMove)

	wishdir = wishvel
	wishspeed := wishdir.Normalize()

	if wishspeed > pm.Movevars.Maxspeed {
		wishvel = qmath.Scale(wishvel, pm.Movevars.Maxspeed/wishspeed)
		wishspeed = pm.Movevars.Maxspeed
	}

	pm.PM_Accelerate(&wishdir, wishspeed, pm.Movevars.Accelerate)

	pm.PM_StepSlideMove(false)
}

func (pm *Playermove_t) PM_AirMove() {
	var wishvel, wishdir qmath.Vec3

	fmove := float32(pm.Cmd.ForwardMove)
	smove := float32(pm.Cmd.SideMove)

	pm.forward[2] = 0
	pm.right[2] = 0
	pm.forward.Normalize()
	pm.right.Normalize()

	for i := 0; i < 2; i++ {
		wishvel[i] = pm.forward[i]*fmove + pm.right[i]*smove
	}
	wishvel[2] = 0

	wishdir = wishvel
	wishspeed := wishdir.Normalize()

	// clamp to server defined max speed
	if wishspeed > pm.Movevars.Maxspeed {
		wishvel = qmath.Scale(wishvel, pm.Movevars.Maxspeed/wishspeed)
		wishspeed = pm.Movevars.Maxspeed
	}

	if pm.Onground {
		if pm.Velocity[2] > 0 || pm.Movevars.Slidefix == 0 {
			pm.Velocity[2] = 0
		}
		pm.PM_Accelerate(&wishdir, wishspeed, pm.Movevars.Accelerate)
		pm.Velocity[2] -= pm.Movevars.Entgravity * pm.Movevars.Gravity * pm.frametime

		if pm.Movevars.Slidefix == 0 {
			pm.Velocity[2] = 0
		}

		if pm.Velocity[0] == 0 && pm.Velocity[1] == 0 {
			pm.Velocity[2] = 0
			return
		}

		pm.PM_StepSlideMove(false)
	} else {
		// not on ground, so little effect on velocity
		pm.PM_AirAccelerate(&wishdir, wishspeed, pm.Movevars.Accelerate)

		// add gravity
		pm.Velocity[2] -= pm.Movevars.Entgravity * pm.Movevars.Gravity * pm.frametime

		if pm.Movevars.Airstep != 0 {
			pm.PM_StepSlideMove(true)
		} else {
			pm.PM_SlideMove()
		}
	}
}

func (pm *Playermove_t) PM_CategorizePosition() {
	var point qmath.Vec3
	var trace Pmtrace_t

	// if the player hull point one unit down is solid, the player is on ground

	// see if standing on something solid
	point[0] = pm.Origin[0]
	point[1] = pm.Origin[1]
	point[2] = pm.Origin[2] - 1
	if pm.Velocity[2] > 180 {
		pm.Onground = false
	} else {
		trace = pm.PM_PlayerTrace(&pm.Origin, &point)
		if trace.Fraction == 1 || float64(trace.Plane.Normal[2]) < MIN_STEP_NORMAL {
			pm.Onground = false
		} else {
			pm.Onground = true
			pm.Groundent = trace.Ent
			pm.groundplane = trace.Plane
			pm.Waterjumptime = 0
		}

		// standing on an entity other than the world
		if trace.Ent > 0 {
			if pm.Numtouch < MAX_PHYSENTS {
				pm.Touchindex[pm.Numtouch] = trace.Ent
				pm.Numtouch++
			}
		}
	}

	// get waterlevel
	pm.Waterlevel = 0
	pm.Watertype = model.ContentsEmpty

	point[2] = pm.Origin[2] + Player_mins[2] + 1
	cont := pm.PM_PointContents(&point)

	if cont <= model.ContentsWater {
		pm.Watertype = cont
		pm.Waterlevel = 1
		point[2] = float32(float64(pm.Origin[2]) + float64(Player_mins[2]+Player_maxs[2])*0.5)
		cont = pm.PM_PointContents(&point)
		if cont <= model.ContentsWater {
			pm.Waterlevel = 2
			point[2] = pm.Origin[2] + 22
			cont = pm.PM_PointContents(&point)
			if cont <= model.ContentsWater {
				pm.Waterlevel = 3
			}
		}
	}

	// snap to ground unless in fly mode or underwater
	if pm.Onground && pm.Pm_type != PM_FLY && pm.Waterlevel < 2 {
		if !trace.Startsolid && !trace.Allsolid {
			pm.Origin = trace.Endpos
		}
	}
}

func (pm *Playermove_t) PM_CheckJump() {
	if pm.Pm_type == PM_FLY {
		return
	}

	if pm.Pm_type == PM_DEAD {
		pm.Jump_held = true // don't jump on respawn
		return
	}

	if pm.Cmd.Buttons&protocol.ButtonJump == 0 {
		pm.Jump_held = false
		return
	}

	if pm.Waterjumptime != 0 {
		return
	}

	if pm.Waterlevel >= 2 {
		// swimming, not jumping
		pm.Onground = false

		if pm.Watertype == model.ContentsWater {
			pm.Velocity[2] = 100
		} else if pm.Watertype == model.ContentsSlime {
			pm.Velocity[2] = 80
		} else {
			pm.Velocity[2] = 50
		}
		return
	}

	if !pm.Onground {
		return // in air, so no effect
	}

	if pm.Jump_held && pm.Jump_msec == 0 {
		return // don't pogo stick
	}

	// check for jump bug
	// groundplane normal was set in the call to PM_CategorizePosition
	if pm.Velocity[2] < 0 && float64(qmath.Dot(&pm.Velocity, &pm.groundplane.Normal)) < -0.1 {
		// the velocity is pointing into the ground, clip it
		PM_ClipVelocity(&pm.Velocity, &pm.groundplane.Normal, &pm.Velocity, 1)
	}

	pm.Onground = false
	pm.Velocity[2] += 270

	if pm.Movevars.Ktjump > 0 {
		if pm.Movevars.Ktjump > 1 {
			pm.Movevars.Ktjump = 1
		}
		if pm.Velocity[2] < 270 {
			pm.Velocity[2] = pm.Velocity[2]*(1-pm.Movevars.Ktjump) + 270*pm.Movevars.Ktjump
		}
	}

	pm.Jump_held = true // don't jump again until released

	pm.Jump_msec = int(pm.Cmd.Msec)
}

func (pm *Playermove_t) PM_CheckWaterJump() {
	var spot qmath.Vec3
	var flatforward qmath.Vec3

	if pm.Waterjumptime != 0 {
		return
	}

	// don't hop out if we just jumped in
	if pm.Velocity[2] < -180 {
		return
	}

	// see if near an edge
	flatforward[0] = pm.forward[0]
	flatforward[1] = pm.forward[1]
	flatforward[2] = 0
	flatforward.Normalize()

	spot = qmath.MA(pm.Origin, 24, flatforward)
	spot[2] += 8
	cont := pm.PM_PointContents(&spot)
	if cont != model.ContentsSolid {
		return
	}
	spot[2] += 24
	cont = pm.PM_PointContents(&spot)
	if cont != model.ContentsEmpty {
		return
	}
	// jump out of water
	pm.Velocity = qmath.Scale(flatforward, 50)
	pm.Velocity[2] = 310
	pm.Waterjumptime = 2 // safety net
	pm.Jump_held = true  // don't jump again until released
}

var pm_nudge_sign = [3]int{0, -1, 1}

// If the origin is in a solid position, try nudging slightly on all axis to allow for the cut precision of the net coordinates
func (pm *Playermove_t) PM_NudgePosition() {
	base := pm.Origin

	for i := 0; i < 3; i++ {
		pm.Origin[i] = float32(float64(int(pm.Origin[i]*8)) * 0.125)
	}

	for z := 0; z <= 2; z++ {
		for y := 0; y <= 2; y++ {
			for x := 0; x <= 2; x++ {
				pm.Origin[0] = float32(float64(base[0]) + float64(pm_nudge_sign[x])*0.125)
				pm.Origin[1] = float32(float64(base[1]) + float64(pm_nudge_sign[y])*0.125)
				pm.Origin[2] = float32(float64(base[2]) + float64(pm_nudge_sign[z])*0.125)
				if pm.PM_TestPlayerPosition(&pm.Origin) {
					return
				}
			}
		}
	}
	pm.Origin = base
}

func (pm *Playermove_t) PM_SpectatorMove() {
	var wishvel, wishdir qmath.Vec3

	// friction
	speed := pm.Velocity.Length()
	if speed < 1 {
		pm.Velocity = qmath.Vec3{}
	} else {
		friction := float32(float64(pm.Movevars.Friction) * 1.5) // extra friction
		var control float32
		if speed < pm.Movevars.Stopspeed {
			control = pm.Movevars.Stopspeed
		} else {
			control = speed
		}
		drop := control * friction * pm.frametime

		// scale the velocity
		newspeed := speed - drop
		if newspeed < 0 {
			newspeed = 0
		}
		newspeed /= speed

		pm.Velocity.SetScale(&pm.Velocity, newspeed)
	}

	// accelerate
	fmove := float32(pm.Cmd.ForwardMove)
	smove := float32(pm.Cmd.SideMove)

	pm.forward.Normalize()
	pm.right.Normalize()

	for i := 0; i < 3; i++ {
		wishvel[i] = pm.forward[i]*fmove + pm.right[i]*smove
	}
	wishvel[2] += float32(pm.Cmd.UpMove)

	wishdir = wishvel
	wishspeed := wishdir.Normalize()

	// clamp to server defined max speed
	if wishspeed > pm.Movevars.Spectatormaxspeed {
		wishvel = qmath.Scale(wishvel, pm.Movevars.Spectatormaxspeed/wishspeed)
		wishspeed = pm.Movevars.Spectatormaxspeed
	}

	currentspeed := qmath.Dot(&pm.Velocity, &wishdir)
	addspeed := wishspeed - currentspeed

	// Buggy QW spectator mode, kept for compatibility
	if pm.Pm_type == PM_OLD_SPECTATOR {
		if addspeed <= 0 {
			return
		}
	}

	if addspeed > 0 {
		accelspeed := pm.Movevars.Accelerate * pm.frametime * wishspeed
		accelspeed = min(accelspeed, addspeed)
		pm.Velocity.SetMA(&pm.Velocity, accelspeed, &wishdir)
	}

	// move
	pm.Origin.SetMA(&pm.Origin, pm.frametime, &pm.Velocity)
}

// Returns with origin, angles, and velocity modified in place.
// Numtouch and touchindex[] will be set if any of the physents were contacted during the move.
func (pm *Playermove_t) PM_PlayerMove() {
	pm.frametime = float32(float64(pm.Cmd.Msec) * 0.001)
	pm.Numtouch = 0

	// take angles directly from command
	pm.Angles = pm.Cmd.Angles
	qmath.AngleVectors(pm.Angles, &pm.forward, &pm.right, &pm.up)

	if pm.Pm_type == PM_SPECTATOR || pm.Pm_type == PM_OLD_SPECTATOR {
		pm.PM_SpectatorMove()
		pm.Onground = false
		return
	}

	pm.PM_NudgePosition()

	// set onground, watertype, and waterlevel
	pm.PM_CategorizePosition()

	if pm.Waterlevel == 2 && pm.Pm_type != PM_FLY {
		pm.PM_CheckWaterJump()
	}

	if pm.Velocity[2] < 0 || pm.Pm_type == PM_DEAD {
		pm.Waterjumptime = 0
	}

	if pm.Waterjumptime != 0 {
		pm.Waterjumptime -= pm.frametime
		if pm.Waterjumptime < 0 {
			pm.Waterjumptime = 0
		}
	}

	if pm.Jump_msec != 0 {
		pm.Jump_msec += int(pm.Cmd.Msec)
		if pm.Jump_msec > 50 {
			pm.Jump_msec = 0
		}
	}

	pm.PM_CheckJump()

	pm.PM_Friction()

	if pm.Waterlevel >= 2 {
		pm.PM_WaterMove()
	} else if pm.Pm_type == PM_FLY {
		pm.PM_FlyMove()
	} else {
		pm.PM_AirMove()
	}

	// set onground, watertype, and waterlevel for final spot
	pm.PM_CategorizePosition()

	// this is to make sure landing sound is not played twice
	// and falling damage is calculated correctly
	if pm.Onground && pm.Velocity[2] < -300 && float64(qmath.Dot(&pm.Velocity, &pm.groundplane.Normal)) < -0.1 {
		PM_ClipVelocity(&pm.Velocity, &pm.groundplane.Normal, &pm.Velocity, 1)
	}
}
