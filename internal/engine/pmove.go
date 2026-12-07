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
	normal qmath.Vec3
	dist   float32
}

type pmtrace_t struct {
	allsolid   bool // if true, plane is not valid
	startsolid bool // if true, the initial point was in a solid area
	inopen     bool
	inwater    bool
	fraction   float32    // time completed, 1.0 = didn't hit anything
	endpos     qmath.Vec3 // final position
	plane      pmplane_t  // surface normal at impact
	ent        int        // entity the surface is on
	draw_plane *qmath.Plane
}

const MAX_PHYSENTS = 64

type physent_t struct {
	origin     qmath.Vec3
	model      *model.Model // only for bsp models
	mins, maxs qmath.Vec3   // only for non-bsp models
	info       int          // for client or server to identify
}

type pmtype_t int

const (
	PM_NORMAL        pmtype_t = iota // normal ground movement
	PM_OLD_SPECTATOR                 // fly, no clip to world (QW bug)
	PM_SPECTATOR                     // fly, no clip to world
	PM_DEAD                          // no acceleration
	PM_FLY                           // fly, bump into walls
)

type playermove_t struct {
	// player state
	origin        qmath.Vec3
	angles        qmath.Vec3
	velocity      qmath.Vec3
	jump_held     bool
	jump_msec     int // msec since last jump
	waterjumptime float32
	pm_type       pmtype_t

	// world state
	numphysent int
	physents   [MAX_PHYSENTS]physent_t // 0 should be the world

	// input
	cmd      protocol.UserCmd
	movevars movevars_t

	// results
	numtouch   int
	touchindex [MAX_PHYSENTS]int
	onground   bool
	groundent  int // index in physents array, only valid when onground is true
	waterlevel int
	watertype  int

	// scratch of the move in progress
	frametime          float32
	forward, right, up qmath.Vec3
	groundplane        pmplane_t
}

type movevars_t struct {
	gravity           float32
	stopspeed         float32
	maxspeed          float32
	spectatormaxspeed float32
	accelerate        float32
	airaccelerate     float32
	wateraccelerate   float32
	friction          float32
	waterfriction     float32
	entgravity        float32
	bunnyspeedcap     float32
	ktjump            float32
	slidefix          int
	airstep           int
}

// pm.c

var player_mins = qmath.Vec3{-16, -16, -24}
var player_maxs = qmath.Vec3{16, 16, 32}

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
func (pm *playermove_t) PM_SlideMove() int {
	var i, j int
	var dir, primal_velocity, original_velocity, end qmath.Vec3
	var planes [MAX_CLIP_PLANES]qmath.Vec3
	var trace pmtrace_t

	numbumps := 4

	blocked := 0
	original_velocity = pm.velocity
	primal_velocity = pm.velocity
	numplanes := 0

	time_left := pm.frametime

	for bumpcount := 0; bumpcount < numbumps; bumpcount++ {
		end.SetMA(&pm.origin, time_left, &pm.velocity)
		trace = pm.PM_PlayerTrace(&pm.origin, &end)

		if trace.startsolid || trace.allsolid {
			// entity is trapped in another solid
			pm.velocity = qmath.Vec3{}
			return 3
		}

		if trace.fraction > 0 {
			// actually covered some distance
			pm.origin = trace.endpos
			numplanes = 0
		}

		if trace.fraction == 1 {
			break // moved the entire distance
		}

		// save entity for contact
		if pm.numtouch < MAX_PHYSENTS {
			pm.touchindex[pm.numtouch] = trace.ent
			pm.numtouch++
		}

		if float64(trace.plane.normal[2]) >= MIN_STEP_NORMAL {
			blocked |= BLOCKED_FLOOR
		} else if trace.plane.normal[2] == 0 {
			blocked |= BLOCKED_STEP
		} else {
			blocked |= BLOCKED_OTHER
		}

		time_left -= time_left * trace.fraction

		// cliped to another plane
		if numplanes >= MAX_CLIP_PLANES {
			// this shouldn't really happen
			pm.velocity = qmath.Vec3{}
			break
		}

		planes[numplanes] = trace.plane.normal
		numplanes++

		// modify original_velocity so it parallels all of the clip planes
		for i = 0; i < numplanes; i++ {
			PM_ClipVelocity(&original_velocity, &planes[i], &pm.velocity, 1)
			for j = 0; j < numplanes; j++ {
				if j != i {
					if qmath.Dot(&pm.velocity, &planes[j]) < 0 {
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
				pm.velocity = qmath.Vec3{}
				break
			}
			dir = qmath.Cross(planes[0], planes[1])
			d := qmath.Dot(&dir, &pm.velocity)
			pm.velocity.SetScale(&dir, d)
		}

		// if velocity is against the original velocity, stop dead to avoid tiny occilations in sloping corners
		if qmath.Dot(&pm.velocity, &primal_velocity) <= 0 {
			pm.velocity = qmath.Vec3{}
			break
		}
	}

	if pm.waterjumptime != 0 {
		pm.velocity = primal_velocity
	}
	return blocked
}

// Each intersection will try to step over the obstruction instead of sliding along it.
func (pm *playermove_t) PM_StepSlideMove(in_air bool) int {
	var dest qmath.Vec3
	var trace pmtrace_t
	var original, originalvel, down, up, downvel qmath.Vec3
	var downdist, updist, stepsize float32

	// try sliding forward both on ground and up 16 pixels
	// take the move that goes farthest
	original = pm.origin
	originalvel = pm.velocity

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
			org = pm.origin
		} else {
			org = original
		}
		dest = org
		dest[2] -= STEPSIZE
		trace = pm.PM_PlayerTrace(&org, &dest)
		if trace.fraction == 1 || float64(trace.plane.normal[2]) < MIN_STEP_NORMAL {
			return blocked
		}

		// adjust stepsize, otherwise it would be possible to walk up
		// a step higher than STEPSIZE
		stepsize = STEPSIZE - (org[2] - trace.endpos[2])
	} else {
		stepsize = STEPSIZE
	}

	down = pm.origin
	downvel = pm.velocity

	pm.origin = original
	pm.velocity = originalvel

	// move up a stair height
	dest = pm.origin
	dest[2] += stepsize
	trace = pm.PM_PlayerTrace(&pm.origin, &dest)
	if !trace.startsolid && !trace.allsolid {
		pm.origin = trace.endpos
	}

	if in_air && originalvel[2] < 0 {
		pm.velocity[2] = 0
	}

	pm.PM_SlideMove()

	// press down the stepheight
	dest = pm.origin
	dest[2] -= stepsize
	trace = pm.PM_PlayerTrace(&pm.origin, &dest)
	usedown := false
	if trace.fraction != 1 && float64(trace.plane.normal[2]) < MIN_STEP_NORMAL {
		usedown = true
	} else {
		if !trace.startsolid && !trace.allsolid {
			pm.origin = trace.endpos
		}

		if pm.origin[2] < original[2] {
			usedown = true
		} else {
			up = pm.origin

			// decide which one went farther
			downdist = (down[0]-original[0])*(down[0]-original[0]) + (down[1]-original[1])*(down[1]-original[1])
			updist = (up[0]-original[0])*(up[0]-original[0]) + (up[1]-original[1])*(up[1]-original[1])

			if downdist >= updist {
				usedown = true
			}
		}
	}

	if usedown {
		pm.origin = down
		pm.velocity = downvel
		return blocked
	}

	// copy z value from slide move
	pm.velocity[2] = downvel[2]

	if !pm.onground && pm.waterlevel < 2 && blocked&BLOCKED_STEP != 0 {
		// airstep: 16-unit step kills 16% horizontal velocity
		scale := float32(1 - 0.01*float64(pm.origin[2]-original[2]))
		pm.velocity[0] *= scale
		pm.velocity[1] *= scale
	}

	return blocked
}

// Handles both ground friction and water friction
func (pm *playermove_t) PM_Friction() {
	var drop float32
	var start, stop qmath.Vec3

	if pm.waterjumptime != 0 {
		return
	}

	speed := pm.velocity.Length()
	if speed < 1 {
		pm.velocity[0] = 0
		pm.velocity[1] = 0
		if pm.pm_type == PM_FLY {
			pm.velocity[2] = 0
		}
		return
	}

	if pm.waterlevel >= 2 {
		// apply water friction, even if in fly mode
		drop = speed * pm.movevars.waterfriction * float32(pm.waterlevel) * pm.frametime
	} else if pm.pm_type == PM_FLY {
		// apply flymode friction
		drop = speed * pm_flyfriction * pm.frametime
	} else if pm.onground {
		// apply ground friction
		friction := pm.movevars.friction

		// if the leading edge is over a dropoff, increase friction
		if pm.onground {
			start[0] = pm.origin[0] + pm.velocity[0]/speed*16
			stop[0] = start[0]
			start[1] = pm.origin[1] + pm.velocity[1]/speed*16
			stop[1] = start[1]
			start[2] = pm.origin[2] + player_mins[2]
			stop[2] = start[2] - 34

			trace := pm.PM_PlayerTrace(&start, &stop)

			if trace.fraction == 1 {
				friction *= 2
			}
		}

		var control float32
		if speed < pm.movevars.stopspeed {
			control = pm.movevars.stopspeed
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

	pm.velocity.SetScale(&pm.velocity, newspeed)
}

func (pm *playermove_t) PM_Accelerate(wishdir *qmath.Vec3, wishspeed, accel float32) {
	if pm.pm_type == PM_DEAD {
		return
	}
	if pm.waterjumptime != 0 {
		return
	}

	currentspeed := qmath.Dot(&pm.velocity, wishdir)
	addspeed := wishspeed - currentspeed
	if addspeed <= 0 {
		return
	}
	accelspeed := accel * pm.frametime * wishspeed
	if accelspeed > addspeed {
		accelspeed = addspeed
	}

	pm.velocity.SetMA(&pm.velocity, accelspeed, wishdir)
}

func (pm *playermove_t) PM_AirAccelerate(wishdir *qmath.Vec3, wishspeed, accel float32) {
	var originalspeed float32
	wishspd := wishspeed

	if pm.pm_type == PM_DEAD {
		return
	}
	if pm.waterjumptime != 0 {
		return
	}

	if pm.movevars.bunnyspeedcap > 0 {
		originalspeed = float32(math.Sqrt(float64(pm.velocity[0]*pm.velocity[0] + pm.velocity[1]*pm.velocity[1])))
	}

	wishspd = min(wishspd, 30)
	currentspeed := qmath.Dot(&pm.velocity, wishdir)
	addspeed := wishspd - currentspeed
	if addspeed <= 0 {
		return
	}
	accelspeed := accel * wishspeed * pm.frametime
	accelspeed = min(accelspeed, addspeed)

	pm.velocity.SetMA(&pm.velocity, accelspeed, wishdir)

	if pm.movevars.bunnyspeedcap > 0 {
		newspeed := float32(math.Sqrt(float64(pm.velocity[0]*pm.velocity[0] + pm.velocity[1]*pm.velocity[1])))
		if newspeed > originalspeed {
			speedcap := pm.movevars.maxspeed * pm.movevars.bunnyspeedcap
			if newspeed > speedcap {
				if originalspeed < speedcap {
					originalspeed = speedcap
				}
				pm.velocity[0] *= originalspeed / newspeed
				pm.velocity[1] *= originalspeed / newspeed
			}
		}
	}
}

func (pm *playermove_t) PM_WaterMove() {
	var wishvel, wishdir qmath.Vec3

	// user intentions
	for i := 0; i < 3; i++ {
		wishvel[i] = pm.forward[i]*float32(pm.cmd.ForwardMove) + pm.right[i]*float32(pm.cmd.SideMove)
	}

	if pm.pm_type != PM_FLY && pm.cmd.ForwardMove == 0 && pm.cmd.SideMove == 0 && pm.cmd.UpMove == 0 {
		wishvel[2] -= 60 // drift towards bottom
	} else {
		wishvel[2] += float32(pm.cmd.UpMove)
	}

	wishdir = wishvel
	wishspeed := wishdir.Normalize()

	if wishspeed > pm.movevars.maxspeed {
		wishvel = qmath.Scale(wishvel, pm.movevars.maxspeed/wishspeed)
		wishspeed = pm.movevars.maxspeed
	}
	wishspeed = float32(float64(wishspeed) * 0.7)

	// water acceleration
	pm.PM_Accelerate(&wishdir, wishspeed, pm.movevars.wateraccelerate)

	pm.PM_StepSlideMove(false)
}

func (pm *playermove_t) PM_FlyMove() {
	var wishvel, wishdir qmath.Vec3

	for i := 0; i < 3; i++ {
		wishvel[i] = pm.forward[i]*float32(pm.cmd.ForwardMove) + pm.right[i]*float32(pm.cmd.SideMove)
	}

	wishvel[2] += float32(pm.cmd.UpMove)

	wishdir = wishvel
	wishspeed := wishdir.Normalize()

	if wishspeed > pm.movevars.maxspeed {
		wishvel = qmath.Scale(wishvel, pm.movevars.maxspeed/wishspeed)
		wishspeed = pm.movevars.maxspeed
	}

	pm.PM_Accelerate(&wishdir, wishspeed, pm.movevars.accelerate)

	pm.PM_StepSlideMove(false)
}

func (pm *playermove_t) PM_AirMove() {
	var wishvel, wishdir qmath.Vec3

	fmove := float32(pm.cmd.ForwardMove)
	smove := float32(pm.cmd.SideMove)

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
	if wishspeed > pm.movevars.maxspeed {
		wishvel = qmath.Scale(wishvel, pm.movevars.maxspeed/wishspeed)
		wishspeed = pm.movevars.maxspeed
	}

	if pm.onground {
		if pm.velocity[2] > 0 || pm.movevars.slidefix == 0 {
			pm.velocity[2] = 0
		}
		pm.PM_Accelerate(&wishdir, wishspeed, pm.movevars.accelerate)
		pm.velocity[2] -= pm.movevars.entgravity * pm.movevars.gravity * pm.frametime

		if pm.movevars.slidefix == 0 {
			pm.velocity[2] = 0
		}

		if pm.velocity[0] == 0 && pm.velocity[1] == 0 {
			pm.velocity[2] = 0
			return
		}

		pm.PM_StepSlideMove(false)
	} else {
		// not on ground, so little effect on velocity
		pm.PM_AirAccelerate(&wishdir, wishspeed, pm.movevars.accelerate)

		// add gravity
		pm.velocity[2] -= pm.movevars.entgravity * pm.movevars.gravity * pm.frametime

		if pm.movevars.airstep != 0 {
			pm.PM_StepSlideMove(true)
		} else {
			pm.PM_SlideMove()
		}
	}
}

func (pm *playermove_t) PM_CategorizePosition() {
	var point qmath.Vec3
	var trace pmtrace_t

	// if the player hull point one unit down is solid, the player is on ground

	// see if standing on something solid
	point[0] = pm.origin[0]
	point[1] = pm.origin[1]
	point[2] = pm.origin[2] - 1
	if pm.velocity[2] > 180 {
		pm.onground = false
	} else {
		trace = pm.PM_PlayerTrace(&pm.origin, &point)
		if trace.fraction == 1 || float64(trace.plane.normal[2]) < MIN_STEP_NORMAL {
			pm.onground = false
		} else {
			pm.onground = true
			pm.groundent = trace.ent
			pm.groundplane = trace.plane
			pm.waterjumptime = 0
		}

		// standing on an entity other than the world
		if trace.ent > 0 {
			if pm.numtouch < MAX_PHYSENTS {
				pm.touchindex[pm.numtouch] = trace.ent
				pm.numtouch++
			}
		}
	}

	// get waterlevel
	pm.waterlevel = 0
	pm.watertype = model.ContentsEmpty

	point[2] = pm.origin[2] + player_mins[2] + 1
	cont := pm.PM_PointContents(&point)

	if cont <= model.ContentsWater {
		pm.watertype = cont
		pm.waterlevel = 1
		point[2] = float32(float64(pm.origin[2]) + float64(player_mins[2]+player_maxs[2])*0.5)
		cont = pm.PM_PointContents(&point)
		if cont <= model.ContentsWater {
			pm.waterlevel = 2
			point[2] = pm.origin[2] + 22
			cont = pm.PM_PointContents(&point)
			if cont <= model.ContentsWater {
				pm.waterlevel = 3
			}
		}
	}

	// snap to ground unless in fly mode or underwater
	if pm.onground && pm.pm_type != PM_FLY && pm.waterlevel < 2 {
		if !trace.startsolid && !trace.allsolid {
			pm.origin = trace.endpos
		}
	}
}

func (pm *playermove_t) PM_CheckJump() {
	if pm.pm_type == PM_FLY {
		return
	}

	if pm.pm_type == PM_DEAD {
		pm.jump_held = true // don't jump on respawn
		return
	}

	if pm.cmd.Buttons&protocol.ButtonJump == 0 {
		pm.jump_held = false
		return
	}

	if pm.waterjumptime != 0 {
		return
	}

	if pm.waterlevel >= 2 {
		// swimming, not jumping
		pm.onground = false

		if pm.watertype == model.ContentsWater {
			pm.velocity[2] = 100
		} else if pm.watertype == model.ContentsSlime {
			pm.velocity[2] = 80
		} else {
			pm.velocity[2] = 50
		}
		return
	}

	if !pm.onground {
		return // in air, so no effect
	}

	if pm.jump_held && pm.jump_msec == 0 {
		return // don't pogo stick
	}

	// check for jump bug
	// groundplane normal was set in the call to PM_CategorizePosition
	if pm.velocity[2] < 0 && float64(qmath.Dot(&pm.velocity, &pm.groundplane.normal)) < -0.1 {
		// the velocity is pointing into the ground, clip it
		PM_ClipVelocity(&pm.velocity, &pm.groundplane.normal, &pm.velocity, 1)
	}

	pm.onground = false
	pm.velocity[2] += 270

	if pm.movevars.ktjump > 0 {
		if pm.movevars.ktjump > 1 {
			pm.movevars.ktjump = 1
		}
		if pm.velocity[2] < 270 {
			pm.velocity[2] = pm.velocity[2]*(1-pm.movevars.ktjump) + 270*pm.movevars.ktjump
		}
	}

	pm.jump_held = true // don't jump again until released

	pm.jump_msec = int(pm.cmd.Msec)
}

func (pm *playermove_t) PM_CheckWaterJump() {
	var spot qmath.Vec3
	var flatforward qmath.Vec3

	if pm.waterjumptime != 0 {
		return
	}

	// don't hop out if we just jumped in
	if pm.velocity[2] < -180 {
		return
	}

	// see if near an edge
	flatforward[0] = pm.forward[0]
	flatforward[1] = pm.forward[1]
	flatforward[2] = 0
	flatforward.Normalize()

	spot = qmath.MA(pm.origin, 24, flatforward)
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
	pm.velocity = qmath.Scale(flatforward, 50)
	pm.velocity[2] = 310
	pm.waterjumptime = 2 // safety net
	pm.jump_held = true  // don't jump again until released
}

var pm_nudge_sign = [3]int{0, -1, 1}

// If the origin is in a solid position, try nudging slightly on all axis to allow for the cut precision of the net coordinates
func (pm *playermove_t) PM_NudgePosition() {
	base := pm.origin

	for i := 0; i < 3; i++ {
		pm.origin[i] = float32(float64(int(pm.origin[i]*8)) * 0.125)
	}

	for z := 0; z <= 2; z++ {
		for y := 0; y <= 2; y++ {
			for x := 0; x <= 2; x++ {
				pm.origin[0] = float32(float64(base[0]) + float64(pm_nudge_sign[x])*0.125)
				pm.origin[1] = float32(float64(base[1]) + float64(pm_nudge_sign[y])*0.125)
				pm.origin[2] = float32(float64(base[2]) + float64(pm_nudge_sign[z])*0.125)
				if pm.PM_TestPlayerPosition(&pm.origin) {
					return
				}
			}
		}
	}
	pm.origin = base
}

func (pm *playermove_t) PM_SpectatorMove() {
	var wishvel, wishdir qmath.Vec3

	// friction
	speed := pm.velocity.Length()
	if speed < 1 {
		pm.velocity = qmath.Vec3{}
	} else {
		friction := float32(float64(pm.movevars.friction) * 1.5) // extra friction
		var control float32
		if speed < pm.movevars.stopspeed {
			control = pm.movevars.stopspeed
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

		pm.velocity.SetScale(&pm.velocity, newspeed)
	}

	// accelerate
	fmove := float32(pm.cmd.ForwardMove)
	smove := float32(pm.cmd.SideMove)

	pm.forward.Normalize()
	pm.right.Normalize()

	for i := 0; i < 3; i++ {
		wishvel[i] = pm.forward[i]*fmove + pm.right[i]*smove
	}
	wishvel[2] += float32(pm.cmd.UpMove)

	wishdir = wishvel
	wishspeed := wishdir.Normalize()

	// clamp to server defined max speed
	if wishspeed > pm.movevars.spectatormaxspeed {
		wishvel = qmath.Scale(wishvel, pm.movevars.spectatormaxspeed/wishspeed)
		wishspeed = pm.movevars.spectatormaxspeed
	}

	currentspeed := qmath.Dot(&pm.velocity, &wishdir)
	addspeed := wishspeed - currentspeed

	// Buggy QW spectator mode, kept for compatibility
	if pm.pm_type == PM_OLD_SPECTATOR {
		if addspeed <= 0 {
			return
		}
	}

	if addspeed > 0 {
		accelspeed := pm.movevars.accelerate * pm.frametime * wishspeed
		accelspeed = min(accelspeed, addspeed)
		pm.velocity.SetMA(&pm.velocity, accelspeed, &wishdir)
	}

	// move
	pm.origin.SetMA(&pm.origin, pm.frametime, &pm.velocity)
}

// Returns with origin, angles, and velocity modified in place.
// Numtouch and touchindex[] will be set if any of the physents were contacted during the move.
func (pm *playermove_t) PM_PlayerMove() {
	pm.frametime = float32(float64(pm.cmd.Msec) * 0.001)
	pm.numtouch = 0

	// take angles directly from command
	pm.angles = pm.cmd.Angles
	qmath.AngleVectors(pm.angles, &pm.forward, &pm.right, &pm.up)

	if pm.pm_type == PM_SPECTATOR || pm.pm_type == PM_OLD_SPECTATOR {
		pm.PM_SpectatorMove()
		pm.onground = false
		return
	}

	pm.PM_NudgePosition()

	// set onground, watertype, and waterlevel
	pm.PM_CategorizePosition()

	if pm.waterlevel == 2 && pm.pm_type != PM_FLY {
		pm.PM_CheckWaterJump()
	}

	if pm.velocity[2] < 0 || pm.pm_type == PM_DEAD {
		pm.waterjumptime = 0
	}

	if pm.waterjumptime != 0 {
		pm.waterjumptime -= pm.frametime
		if pm.waterjumptime < 0 {
			pm.waterjumptime = 0
		}
	}

	if pm.jump_msec != 0 {
		pm.jump_msec += int(pm.cmd.Msec)
		if pm.jump_msec > 50 {
			pm.jump_msec = 0
		}
	}

	pm.PM_CheckJump()

	pm.PM_Friction()

	if pm.waterlevel >= 2 {
		pm.PM_WaterMove()
	} else if pm.pm_type == PM_FLY {
		pm.PM_FlyMove()
	} else {
		pm.PM_AirMove()
	}

	// set onground, watertype, and waterlevel for final spot
	pm.PM_CategorizePosition()

	// this is to make sure landing sound is not played twice
	// and falling damage is calculated correctly
	if pm.onground && pm.velocity[2] < -300 && float64(qmath.Dot(&pm.velocity, &pm.groundplane.normal)) < -0.1 {
		PM_ClipVelocity(&pm.velocity, &pm.groundplane.normal, &pm.velocity, 1)
	}
}
