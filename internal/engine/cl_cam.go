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
// See the included (GNU.txt) GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program; if not, write to the Free Software
// Foundation, Inc., 59 Temple Place - Suite 330, Boston, MA  02111-1307, USA.

package engine

import (
	"fmt"
	"math"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/pmove"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
)

// ZOID: Player camera tracking in Spectator mode
//
// This takes over player controls for spectator automatic camera.
// Player moves as a spectator, but the camera tracks and enemy player

var desired_position qmath.Vec3 // where the camera wants to be
var cam_locked = false
var oldbuttons int

var cl_chasecam = cvar.Var{Name: "cl_chasecam", Default: "1"} // "through the eyes" view

var cam_lastviewtime float64

var spec_track = 0 // player# of who we are tracking
var autocam = CAM_NONE
var ideal_track = 0
var last_lock float32

func vectoangles(vec qmath.Vec3, ang *qmath.Vec3) {
	var yaw, pitch float32

	if vec[1] == 0 && vec[0] == 0 {
		yaw = 0
		if vec[2] > 0 {
			pitch = 90
		} else {
			pitch = 270
		}
	} else {
		yaw = float32(int(math.Atan2(float64(vec[1]), float64(vec[0])) * 180 / math.Pi))
		if yaw < 0 {
			yaw += 360
		}

		forward := float32(math.Sqrt(float64(vec[0]*vec[0] + vec[1]*vec[1])))
		pitch = float32(int(math.Atan2(float64(vec[2]), float64(forward)) * 180 / math.Pi))
		if pitch < 0 {
			pitch += 360
		}
	}

	ang[0] = pitch
	ang[1] = yaw
	ang[2] = 0
}

func Cam_SetViewPlayer() {
	if cl.spectator != 0 && autocam != 0 && cam_locked && cl_chasecam.Float() != 0 {
		cl.viewplayernum = spec_track
	} else {
		cl.viewplayernum = cl.playernum
	}
}

// returns true if weapon model should be drawn in camera mode
func Cam_DrawViewModel() bool {
	if cl.spectator == 0 {
		return true
	}

	if autocam != 0 && cam_locked && cl_chasecam.Float() != 0 {
		return true
	}
	return false
}

// returns true if we should draw this player, we don't if we are chase camming
func Cam_DrawPlayer(playernum int) bool {
	if cl.spectator != 0 && autocam != 0 && cam_locked && cl_chasecam.Float() != 0 &&
		spec_track == playernum {
		return false
	}
	return true
}

func Cam_Unlock() {
	if autocam == 0 {
		return
	}

	if cls.netqw != nil {
		st := fmt.Sprintf("%cptrack", protocol.ClcStringCmd)
		if len(st) < 40 {
			NetQW_AppendReliableBuffer(cls.netqw, append([]byte(st), 0))
		}
		NetQW_UnlockMovement(cls.netqw)
	}

	autocam = CAM_NONE
	cam_locked = false
	sb_updates = 0
}

func Cam_Lock(playernum int) {
	if cls.mvdplayback {
		cl.stats = cl.players[playernum].stats
		ideal_track = playernum
	}
	last_lock = float32(cls.realtime)

	if cls.netqw != nil {
		st := fmt.Sprintf("%cptrack %d", protocol.ClcStringCmd, playernum)
		if len(st) < 40 {
			NetQW_AppendReliableBuffer(cls.netqw, append([]byte(st), 0))
		}
		NetQW_LockMovement(cls.netqw)
	}

	spec_track = playernum
	cam_locked = false
	sb_updates = 0
}

func Cam_DoTrace(vec1, vec2 qmath.Vec3) pmove.Trace {
	cl_pmove.Origin = vec1
	return cl_pmove.PlayerTrace(&cl_pmove.Origin, &vec2)
}

// Returns distance or 9999 if invalid for some reason; vec comes back as
// the end position of the trace.
func Cam_TryFlyby(self, player *player_state_t, vec *qmath.Vec3, checkvis bool) float32 {
	var v qmath.Vec3

	vectoangles(*vec, &v)
	cl_pmove.Angles = v
	vec.NormalizeFast()
	v = qmath.MA(player.origin, 800, *vec)
	// v is endpos
	// fake a player move
	trace := Cam_DoTrace(player.origin, v)
	if trace.InWater {
		return 9999
	}
	*vec = trace.EndPos
	v = qmath.Sub(trace.EndPos, player.origin)
	length := v.Length()
	if length < 32 || length > 800 {
		return 9999
	}
	if checkvis {
		v = qmath.Sub(trace.EndPos, self.origin)
		length = v.Length()

		trace = Cam_DoTrace(self.origin, *vec)
		if trace.Fraction != 1 || trace.InWater {
			return 9999
		}
	}
	return length
}

// Is player visible?
func Cam_IsVisible(player *player_state_t, vec qmath.Vec3) bool {
	var v qmath.Vec3

	trace := Cam_DoTrace(player.origin, vec)
	if trace.Fraction != 1 || trace.InWater {
		return false
	}
	// check distance, don't let the player get too far away or too close
	v = qmath.Sub(player.origin, vec)
	return v[0]*v[0]+v[1]*v[1]+v[2]*v[2] >= 256
}

func InitFlyby(self, player *player_state_t, checkvis bool) bool {
	var vec, vec2 qmath.Vec3
	var forward, right, up qmath.Vec3

	vec = player.viewangles
	vec[0] = 0
	qmath.AngleVectors(vec, &forward, &right, &up)

	var max float32 = 1000

	try := func() {
		if f := Cam_TryFlyby(self, player, &vec2, checkvis); f < max {
			max = f
			vec = vec2
		}
	}

	vec2 = qmath.Add(forward, up)
	vec2 = qmath.Add(vec2, right)
	try()

	vec2 = qmath.Add(forward, up)
	vec2 = qmath.Sub(vec2, right)
	try()

	vec2 = qmath.Add(forward, right)
	try()

	vec2 = qmath.Sub(forward, right)
	try()

	vec2 = qmath.Add(forward, up)
	try()

	vec2 = qmath.Sub(forward, up)
	try()

	vec2 = qmath.Add(up, right)
	vec2 = qmath.Sub(vec2, forward)
	try()

	vec2 = qmath.Sub(up, right)
	vec2 = qmath.Sub(vec2, forward)
	try()

	// invert
	vec2 = qmath.Sub(qmath.Vec3{}, forward)
	try()

	vec2 = forward
	try()

	// invert
	vec2 = qmath.Sub(qmath.Vec3{}, right)
	try()

	vec2 = right
	try()

	// ack, can't find him
	if max >= 1000 {
		return false
	}
	cam_locked = true
	desired_position = vec
	return true
}

// Take over the user controls and track a player.
// We find a nice position to watch the player and move there
func (c *Client) Cam_Track(cmd *protocol.UserCmd) {
	var vec qmath.Vec3

	if cl.spectator == 0 {
		return
	}

	if autocam == 0 || cls.state != ca_active {
		return
	}

	if cam_locked && (cl.players[spec_track].name == "" || cl.players[spec_track].spectator != 0) {
		cam_locked = false
		Cam_Unlock()
		return
	}

	frame := &cl.frames[cl.validsequence&protocol.UpdateMask]

	if autocam != 0 && cls.mvdplayback {
		if ideal_track != spec_track && cls.realtime-float64(last_lock) > 0.1 &&
			frame.playerstate[ideal_track].messagenum == cl.parsecount {
			Cam_Lock(ideal_track)
		}

		if frame.playerstate[spec_track].messagenum != cl.parsecount {
			i := 0
			for ; i < protocol.MaxClients; i++ {
				if frame.playerstate[i].messagenum == cl.parsecount {
					break
				}
			}
			if i < protocol.MaxClients {
				Cam_Lock(i)
			}
		}
	}

	player := &frame.playerstate[spec_track]
	self := &frame.playerstate[cl.playernum]

	if !cam_locked || !Cam_IsVisible(player, desired_position) {
		if !cam_locked || cls.realtime-cam_lastviewtime > 0.1 {
			if !InitFlyby(self, player, true) {
				InitFlyby(self, player, false)
			}
			cam_lastviewtime = cls.realtime
		}
	} else {
		cam_lastviewtime = cls.realtime
	}

	// couldn't track for some reason
	if !cam_locked || autocam == 0 {
		return
	}

	do_tmove := false
	if cl_chasecam.Float() != 0 {
		cmd.ForwardMove = 0
		cmd.SideMove = 0
		cmd.UpMove = 0

		cl.viewangles = player.viewangles
		desired_position = player.origin
		if desired_position != self.origin {
			do_tmove = true
			// move there locally immediately
			self.origin = desired_position
		}
	} else {
		// Ok, move to our desired position and set our angles to view
		// the player
		vec = qmath.Sub(desired_position, self.origin)
		cmd.ForwardMove = 0
		cmd.SideMove = 0
		cmd.UpMove = 0
		if vec.Length() > 16 {
			// close enough?
			do_tmove = true
		}
		// move there locally immediately
		self.origin = desired_position

		vec = qmath.Sub(player.origin, desired_position)
		vectoangles(vec, &cl.viewangles)
		cl.viewangles[0] = -cl.viewangles[0]
		if cl.viewangles[0] < 0 {
			cl.viewangles[0] += 360
		}
	}

	c.mouse.SetAngles(cl.viewangles)

	if do_tmove && cls.netqw != nil {
		NetQW_SetTeleport(cls.netqw, desired_position, cls.ftexsupported&protocol.FTEXFloatCoords != 0)
	}
}

func Cam_FinishMove(cmd *protocol.UserCmd) {
	if cls.state != ca_active {
		return
	}

	if cl.spectator == 0 { // only in spectator mode
		return
	}

	if cmd.Buttons&protocol.ButtonAttack != 0 {
		if oldbuttons&protocol.ButtonAttack == 0 {
			oldbuttons |= protocol.ButtonAttack
			autocam++

			if autocam > CAM_TRACK {
				Cam_Unlock()
				cmd.Angles = cl.viewangles
				return
			}
		} else {
			return
		}
	} else {
		oldbuttons &^= protocol.ButtonAttack
		if autocam == 0 {
			return
		}
	}

	if cam_locked {
		if cmd.Buttons&protocol.ButtonJump != 0 && oldbuttons&protocol.ButtonJump != 0 {
			return // don't pogo stick
		}

		if cmd.Buttons&protocol.ButtonJump == 0 {
			oldbuttons &^= protocol.ButtonJump
			return
		}
		oldbuttons |= protocol.ButtonJump // don't jump again until released
	}

	var end int
	if cam_locked && autocam != 0 {
		end = (ideal_track + 1) % protocol.MaxClients
	} else {
		end = ideal_track
	}
	i := end
	for {
		s := &cl.players[i]
		if s.name != "" && s.spectator == 0 {
			Cam_Lock(i)
			ideal_track = i
			return
		}
		i = (i + 1) % protocol.MaxClients
		if i == end {
			break
		}
	}
	// stay on same guy?
	i = ideal_track
	s := &cl.players[i]
	if s.name != "" && s.spectator == 0 {
		Cam_Lock(i)
		return
	}
	console.Printf("No target found ...\n")
	autocam = 0
	cam_locked = false
}

func Cam_Reset() {
	autocam = CAM_NONE
	spec_track = 0
	ideal_track = 0
}

var cam_lastlocktime float32

// Fixes spectator chasecam demos
func Cam_TryLock() {
	if cl.validsequence == 0 {
		return
	}

	if autocam == 0 {
		cam_lastlocktime = 0
	}

	old_autocam := autocam
	old_spec_track := spec_track

	state := &cl.frames[cl.validsequence&protocol.UpdateMask].playerstate
	for i := 0; i < protocol.MaxClients; i++ {
		if cl.players[i].name == "" || cl.players[i].spectator != 0 ||
			state[i].messagenum != cl.parsecount {
			continue
		}

		if math.Abs(float64(state[i].command.Angles[0]-cl.viewangles[0])) < 2 && math.Abs(float64(state[i].command.Angles[1]-cl.viewangles[1])) < 2 {
			j := 0
			for ; j < 3; j++ {
				if math.Abs(float64(state[i].origin[j]-state[cl.playernum].origin[j])) > 200 {
					break // too far
				}
			}
			if j < 3 {
				continue
			}
			autocam = CAM_TRACK
			spec_track = i
			cam_locked = true
			cam_lastlocktime = float32(cls.realtime)
			break
		}
	}

	if cls.realtime-float64(cam_lastlocktime) > 0.3 {
		// Couldn't lock to any player for 0.3 seconds, so assume the
		// spectator switched to free spectator mode
		autocam = CAM_NONE
		spec_track = 0
		cam_locked = false
	}

	if autocam != old_autocam || spec_track != old_spec_track {
		sb_updates = 0
	}
}

func CL_CvarInitCam() {
	cvar.SetGroup(cvar.GroupSpectator)
	cvar.Register(&cl_chasecam)
	cvar.ResetGroup()

	cmd.AddCommand("track", CL_Track_f)
}

func CL_Track_f() {
	if cls.state < ca_connected {
		console.Printf("You must be connected to track\n")
		return
	}

	if cl.spectator == 0 {
		console.Printf("You can only track in spectator mode\n")
		return
	}

	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <name | userid>\n", qtext.Argv(0))
		return
	}

	arg := qtext.Argv(1)
	slot := Player_GetSlot(arg)
	if slot == PLAYER_NAME_NOMATCH {
		console.Printf("%s : no such player %s\n", qtext.Argv(0), arg)
		return
	} else if slot == PLAYER_ID_NOMATCH {
		console.Printf("%s : no player with userid %d\n", qtext.Argv(0), qtext.ParseInt(arg))
		return
	} else if slot < 0 || slot >= protocol.MaxClients { // PLAYER_NUM_MISMATCH covered by this
		console.Printf("%s : no such player\n", qtext.Argv(0))
		return
	}

	if cl.players[slot].spectator != 0 {
		console.Printf("You cannot track a spectator\n")
	} else if Cam_TrackNum() != slot {
		autocam = CAM_TRACK
		Cam_Lock(slot)
		ideal_track = slot
		cam_locked = true
	}
}

func Cam_TrackNum() int {
	if autocam == 0 {
		return -1
	}
	return spec_track
}
