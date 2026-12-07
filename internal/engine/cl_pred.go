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

// The client's one movement state: prediction, the chase camera and the
// line traces all run on it.
var cl_pmove pmove.Playermove_t

func CL_PredictUsercmd(from, to *player_state_t, u *protocol.UserCmd) {
	// split up very long moves
	if u.Msec > 50 {
		var temp player_state_t

		split := *u
		split.Msec /= 2

		CL_PredictUsercmd(from, &temp, &split)
		CL_PredictUsercmd(&temp, to, &split)
		return
	}

	cl_pmove.Origin = from.origin
	cl_pmove.Angles = u.Angles
	cl_pmove.Velocity = from.velocity

	if cl.z_ext&protocol.ZExtPMType != 0 {
		cl_pmove.Jump_msec = 0
	} else {
		cl_pmove.Jump_msec = from.jump_msec
	}
	cl_pmove.Jump_held = from.jump_held
	cl_pmove.Waterjumptime = from.waterjumptime
	cl_pmove.Pm_type = pmove.Pmtype_t(from.pm_type)
	cl_pmove.Onground = from.onground

	cl_pmove.Cmd = *u

	cl_pmove.Movevars.Entgravity = cl.entgravity
	cl_pmove.Movevars.Maxspeed = cl.maxspeed
	cl_pmove.Movevars.Bunnyspeedcap = cl.bunnyspeedcap

	cl_pmove.PM_PlayerMove()

	to.waterjumptime = cl_pmove.Waterjumptime
	to.jump_held = cl_pmove.Jump_held
	to.jump_msec = cl_pmove.Jump_msec
	cl_pmove.Jump_msec = 0

	to.origin = cl_pmove.Origin
	to.viewangles = cl_pmove.Angles
	to.velocity = cl_pmove.Velocity
	to.onground = cl_pmove.Onground

	to.weaponframe = from.weaponframe
	to.pm_type = from.pm_type
}

// Used when cl_nopred is 1 to determine whether we are on ground, otherwise stepup smoothing code produces ugly jump physics
func CL_CategorizePosition() {
	if cl.spectator != 0 && cl.playernum == cl.viewplayernum {
		cl.onground = false // in air
		return
	}
	cl_pmove.Velocity = qmath.Vec3{}
	cl_pmove.Origin = cl.simorg
	cl_pmove.Numtouch = 0
	cl_pmove.PM_CategorizePosition()
	cl.onground = cl_pmove.Onground
}

var (
	crouch_oldorigin   qmath.Vec3
	crouch_oldz        float32
	crouch_extracrouch float32
	crouch_crouchspeed float32 = 100
)

// Smooth out stair step ups.
// Called before CL_EmitEntities so that the player's lightning model origin is updated properly
func CL_CalcCrouch() {
	teleported := !qmath.L2Compare(cl.simorg, crouch_oldorigin, 48)
	crouch_oldorigin = cl.simorg

	if teleported {
		// possibly teleported or respawned
		crouch_oldz = cl.simorg[2]
		crouch_extracrouch = 0
		crouch_crouchspeed = 100
		cl.crouch = 0
		crouch_oldorigin = cl.simorg
		return
	}

	if cl.onground && cl.simorg[2]-crouch_oldz > 0 {
		if cl.simorg[2]-crouch_oldz > 20 {
			// if on steep stairs, increase speed
			if crouch_crouchspeed < 160 {
				crouch_extracrouch = float32(float64(cl.simorg[2]-crouch_oldz) - cls.frametime*200 - 15)
				crouch_extracrouch = min(crouch_extracrouch, 5)
			}
			crouch_crouchspeed = 160
		}

		crouch_oldz = float32(float64(crouch_oldz) + cls.frametime*float64(crouch_crouchspeed))
		if crouch_oldz > cl.simorg[2] {
			crouch_oldz = cl.simorg[2]
		}

		if cl.simorg[2]-crouch_oldz > 15+crouch_extracrouch {
			crouch_oldz = cl.simorg[2] - 15 - crouch_extracrouch
		}
		crouch_extracrouch = float32(float64(crouch_extracrouch) - cls.frametime*200)
		crouch_extracrouch = max(crouch_extracrouch, 0)

		cl.crouch = crouch_oldz - cl.simorg[2]
	} else {
		// in air or moving down
		crouch_oldz = cl.simorg[2]
		cl.crouch = float32(float64(cl.crouch) + cls.frametime*150)
		if cl.crouch > 0 {
			cl.crouch = 0
		}
		crouch_crouchspeed = 100
		crouch_extracrouch = 0
	}
}

// INTERPOLATEDPHYSICS is always on, as in the NETQW build.

var (
	lerp_last_seq    int
	lerp_times       [3]float64
	lerp_origin      [3]qmath.Vec3
	lerp_nolerp      [2]bool
	lerp_nolerp_next bool
	lerp_latency     float64 = 0.01
)

func CL_LerpMove() {
	var from, to int

	seq := cls.netchan.OutgoingSequence
	physframe := seq != lerp_last_seq

	if seq < lerp_last_seq || seq-lerp_last_seq > protocol.UpdateBackup/2 {
		lerp_last_seq = seq
		lerp_times[0] = 0
		lerp_times[1] = 0
		lerp_times[2] = 0
		lerp_latency = 0.01
		lerp_nolerp[0] = false
		lerp_nolerp[1] = false
		lerp_nolerp_next = false
		return
	}

	if physframe {
		lerp_last_seq = seq

		lerp_times[2] = lerp_times[1]
		lerp_times[1] = lerp_times[0]
		lerp_times[0] = cl.frames[(seq-1)&protocol.UpdateMask].senttime

		lerp_origin[2] = lerp_origin[1]
		lerp_origin[1] = lerp_origin[0]
		lerp_origin[0] = cl.simorg

		lerp_nolerp[1] = lerp_nolerp[0]
		lerp_nolerp[0] = lerp_nolerp_next
		lerp_nolerp_next = false

		for i := 0; i < 3; i++ {
			if math.Abs(float64(lerp_origin[0][i]-lerp_origin[1][i])) > 100 {
				lerp_nolerp[0] = true
				break
			}
		}
	}

	if lerp_times[2] <= 0 {
		return
	}

	simtime := cls.realtime - lerp_latency

	if simtime > lerp_times[0] {
		lerp_latency = cls.realtime - lerp_times[0]
	} else if simtime < lerp_times[2] {
		lerp_latency = cls.realtime - lerp_times[2]
	} else if physframe {
		lerp_latency -= min((lerp_times[0]-lerp_times[1])*0.005, 0.001)
	}

	if simtime > lerp_times[1] {
		from = 1
		to = 0
	} else {
		from = 2
		to = 1
	}

	if lerp_nolerp[to] {
		return
	}

	span := lerp_times[to] - lerp_times[from]
	if span <= 0 {
		return
	}

	for i := 0; i < 3; i++ {
		cl.simorg[i] = float32(float64(lerp_origin[from][i]) +
			float64(lerp_origin[to][i]-lerp_origin[from][i])*qtext.Bound(0.0, (simtime-lerp_times[from])/span, 1.0))
	}
}

func cl_predictMoveOut() {
	CL_CalcCrouch()
	cl.waterlevel = cl_pmove.Waterlevel
}

func CL_PredictMove() {
	if cl.paused != 0 {
		return
	}

	if cl.intermission != 0 {
		cl.crouch = 0
		return
	}

	if cl.validsequence == 0 {
		return
	}

	if cls.netchan.OutgoingSequence-cl.validsequence >= protocol.UpdateBackup-1 {
		return
	}

	cl.simangles = cl.viewangles

	// this is the last valid frame received from the server
	to := &cl.frames[cl.validsequence&protocol.UpdateMask]

	// FIXME...
	if cls.demoplayback && cl.spectator != 0 && cl.viewplayernum != cl.playernum {
		cl.simvel = to.playerstate[cl.viewplayernum].velocity
		cl.simorg = to.playerstate[cl.viewplayernum].origin
		cl.simangles = to.playerstate[cl.viewplayernum].viewangles
		CL_CategorizePosition()
		cl_predictMoveOut()
		return
	}

	if cl_nopred.Float() != 0 && !cls.mvdplayback {
		cl.simvel = to.playerstate[cl.playernum].velocity
		cl.simorg = to.playerstate[cl.playernum].origin
		CL_CategorizePosition()
		cl_predictMoveOut()
		return
	}

	oldphysent := cl_pmove.Numphysent
	CL_SetSolidPlayers(cl.playernum)

	// run frames until to->senttime >= playertime

	if cl.validsequence >= 0 {
		for i := cl.validsequence; i < cls.netchan.OutgoingSequence-1; i++ {
			from := &cl.frames[i&protocol.UpdateMask]
			to = &cl.frames[(i+1)&protocol.UpdateMask]
			CL_PredictUsercmd(&from.playerstate[cl.playernum], &to.playerstate[cl.playernum], &to.cmd)
		}
	}

	to = &cl.frames[(cls.netchan.OutgoingSequence-1)&protocol.UpdateMask]
	cl_pmove.Numphysent = oldphysent
	cl.simorg = to.playerstate[cl.playernum].origin
	cl.simvel = to.playerstate[cl.playernum].velocity
	cl.onground = cl_pmove.Onground
	CL_LerpMove()
	cl_predictMoveOut()
}

func CL_CvarInitPrediction() {
	cvar.SetGroup(cvar.GroupNetwork)
	cvar.Register(&cl_nopred)
	cvar.Register(&cl_pushlatency)

	cvar.ResetGroup()
}
