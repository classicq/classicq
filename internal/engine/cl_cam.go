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

var cl_chasecam = cvar.Var{Name: "cl_chasecam", Default: "1"} // "through the eyes" view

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

func (c *Client) Cam_SetViewPlayer() {
	if c.Cl.Spectator != 0 && c.Autocam != 0 && c.cam_locked && cl_chasecam.Float() != 0 {
		c.Cl.viewplayernum = c.Spec_track
	} else {
		c.Cl.viewplayernum = c.Cl.Playernum
	}
}

// returns true if weapon model should be drawn in camera mode
func (c *Client) Cam_DrawViewModel() bool {
	if c.Cl.Spectator == 0 {
		return true
	}

	if c.Autocam != 0 && c.cam_locked && cl_chasecam.Float() != 0 {
		return true
	}
	return false
}

// returns true if we should draw this player, we don't if we are chase camming
func (c *Client) Cam_DrawPlayer(playernum int) bool {
	if c.Cl.Spectator != 0 && c.Autocam != 0 && c.cam_locked && cl_chasecam.Float() != 0 &&
		c.Spec_track == playernum {
		return false
	}
	return true
}

func (c *Client) Cam_Unlock() {
	if c.Autocam == 0 {
		return
	}

	if c.Cls.Netqw != nil {
		st := fmt.Sprintf("%cptrack", protocol.ClcStringCmd)
		if len(st) < 40 {
			NetQW_AppendReliableBuffer(c.Cls.Netqw, append([]byte(st), 0))
		}
		NetQW_UnlockMovement(c.Cls.Netqw)
	}

	c.Autocam = CAM_NONE
	c.cam_locked = false
	c.Sb_updates = 0
}

func (c *Client) Cam_Lock(playernum int) {
	if c.Cls.mvdplayback {
		c.Cl.Stats = c.Cl.Players[playernum].stats
		c.ideal_track = playernum
	}
	c.last_lock = float32(c.Cls.Realtime)

	if c.Cls.Netqw != nil {
		st := fmt.Sprintf("%cptrack %d", protocol.ClcStringCmd, playernum)
		if len(st) < 40 {
			NetQW_AppendReliableBuffer(c.Cls.Netqw, append([]byte(st), 0))
		}
		NetQW_LockMovement(c.Cls.Netqw)
	}

	c.Spec_track = playernum
	c.cam_locked = false
	c.Sb_updates = 0
}

func (c *Client) Cam_DoTrace(vec1, vec2 qmath.Vec3) pmove.Trace {
	c.cl_pmove.Origin = vec1
	return c.cl_pmove.PlayerTrace(&c.cl_pmove.Origin, &vec2)
}

// Returns distance or 9999 if invalid for some reason; vec comes back as
// the end position of the trace.
func (c *Client) Cam_TryFlyby(self, player *player_state_t, vec *qmath.Vec3, checkvis bool) float32 {
	var v qmath.Vec3

	vectoangles(*vec, &v)
	c.cl_pmove.Angles = v
	vec.NormalizeFast()
	v = qmath.MA(player.Origin, 800, *vec)
	// v is endpos
	// fake a player move
	trace := c.Cam_DoTrace(player.Origin, v)
	if trace.InWater {
		return 9999
	}
	*vec = trace.EndPos
	v = qmath.Sub(trace.EndPos, player.Origin)
	length := v.Length()
	if length < 32 || length > 800 {
		return 9999
	}
	if checkvis {
		v = qmath.Sub(trace.EndPos, self.Origin)
		length = v.Length()

		trace = c.Cam_DoTrace(self.Origin, *vec)
		if trace.Fraction != 1 || trace.InWater {
			return 9999
		}
	}
	return length
}

// Is player visible?
func (c *Client) Cam_IsVisible(player *player_state_t, vec qmath.Vec3) bool {
	var v qmath.Vec3

	trace := c.Cam_DoTrace(player.Origin, vec)
	if trace.Fraction != 1 || trace.InWater {
		return false
	}
	// check distance, don't let the player get too far away or too close
	v = qmath.Sub(player.Origin, vec)
	return v[0]*v[0]+v[1]*v[1]+v[2]*v[2] >= 256
}

func (c *Client) InitFlyby(self, player *player_state_t, checkvis bool) bool {
	var vec, vec2 qmath.Vec3
	var forward, right, up qmath.Vec3

	vec = player.viewangles
	vec[0] = 0
	qmath.AngleVectors(vec, &forward, &right, &up)

	var max float32 = 1000

	try := func() {
		if f := c.Cam_TryFlyby(self, player, &vec2, checkvis); f < max {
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
	c.cam_locked = true
	c.desired_position = vec
	return true
}

// Take over the user controls and track a player.
// We find a nice position to watch the player and move there
func (c *Client) Cam_Track(cmd *protocol.UserCmd) {
	var vec qmath.Vec3

	if c.Cl.Spectator == 0 {
		return
	}

	if c.Autocam == 0 || c.Cls.State != Ca_active {
		return
	}

	if c.cam_locked && (c.Cl.Players[c.Spec_track].Name == "" || c.Cl.Players[c.Spec_track].Spectator != 0) {
		c.cam_locked = false
		c.Cam_Unlock()
		return
	}

	frame := &c.Cl.Frames[c.Cl.Validsequence&protocol.UpdateMask]

	if c.Autocam != 0 && c.Cls.mvdplayback {
		if c.ideal_track != c.Spec_track && c.Cls.Realtime-float64(c.last_lock) > 0.1 &&
			frame.Playerstate[c.ideal_track].Messagenum == c.Cl.Parsecount {
			c.Cam_Lock(c.ideal_track)
		}

		if frame.Playerstate[c.Spec_track].Messagenum != c.Cl.Parsecount {
			i := 0
			for ; i < protocol.MaxClients; i++ {
				if frame.Playerstate[i].Messagenum == c.Cl.Parsecount {
					break
				}
			}
			if i < protocol.MaxClients {
				c.Cam_Lock(i)
			}
		}
	}

	player := &frame.Playerstate[c.Spec_track]
	self := &frame.Playerstate[c.Cl.Playernum]

	if !c.cam_locked || !c.Cam_IsVisible(player, c.desired_position) {
		if !c.cam_locked || c.Cls.Realtime-c.cam_lastviewtime > 0.1 {
			if !c.InitFlyby(self, player, true) {
				c.InitFlyby(self, player, false)
			}
			c.cam_lastviewtime = c.Cls.Realtime
		}
	} else {
		c.cam_lastviewtime = c.Cls.Realtime
	}

	// couldn't track for some reason
	if !c.cam_locked || c.Autocam == 0 {
		return
	}

	do_tmove := false
	if cl_chasecam.Float() != 0 {
		cmd.ForwardMove = 0
		cmd.SideMove = 0
		cmd.UpMove = 0

		c.Cl.viewangles = player.viewangles
		c.desired_position = player.Origin
		if c.desired_position != self.Origin {
			do_tmove = true
			// move there locally immediately
			self.Origin = c.desired_position
		}
	} else {
		// Ok, move to our desired position and set our angles to view
		// the player
		vec = qmath.Sub(c.desired_position, self.Origin)
		cmd.ForwardMove = 0
		cmd.SideMove = 0
		cmd.UpMove = 0
		if vec.Length() > 16 {
			// close enough?
			do_tmove = true
		}
		// move there locally immediately
		self.Origin = c.desired_position

		vec = qmath.Sub(player.Origin, c.desired_position)
		vectoangles(vec, &c.Cl.viewangles)
		c.Cl.viewangles[0] = -c.Cl.viewangles[0]
		if c.Cl.viewangles[0] < 0 {
			c.Cl.viewangles[0] += 360
		}
	}

	c.mouse.SetAngles(c.Cl.viewangles)

	if do_tmove && c.Cls.Netqw != nil {
		NetQW_SetTeleport(c.Cls.Netqw, c.desired_position, c.Cls.Ftexsupported&protocol.FTEXFloatCoords != 0)
	}
}

func (c *Client) Cam_FinishMove(cmd *protocol.UserCmd) {
	if c.Cls.State != Ca_active {
		return
	}

	if c.Cl.Spectator == 0 { // only in spectator mode
		return
	}

	if cmd.Buttons&protocol.ButtonAttack != 0 {
		if c.oldbuttons&protocol.ButtonAttack == 0 {
			c.oldbuttons |= protocol.ButtonAttack
			c.Autocam++

			if c.Autocam > CAM_TRACK {
				c.Cam_Unlock()
				cmd.Angles = c.Cl.viewangles
				return
			}
		} else {
			return
		}
	} else {
		c.oldbuttons &^= protocol.ButtonAttack
		if c.Autocam == 0 {
			return
		}
	}

	if c.cam_locked {
		if cmd.Buttons&protocol.ButtonJump != 0 && c.oldbuttons&protocol.ButtonJump != 0 {
			return // don't pogo stick
		}

		if cmd.Buttons&protocol.ButtonJump == 0 {
			c.oldbuttons &^= protocol.ButtonJump
			return
		}
		c.oldbuttons |= protocol.ButtonJump // don't jump again until released
	}

	var end int
	if c.cam_locked && c.Autocam != 0 {
		end = (c.ideal_track + 1) % protocol.MaxClients
	} else {
		end = c.ideal_track
	}
	i := end
	for {
		s := &c.Cl.Players[i]
		if s.Name != "" && s.Spectator == 0 {
			c.Cam_Lock(i)
			c.ideal_track = i
			return
		}
		i = (i + 1) % protocol.MaxClients
		if i == end {
			break
		}
	}
	// stay on same guy?
	i = c.ideal_track
	s := &c.Cl.Players[i]
	if s.Name != "" && s.Spectator == 0 {
		c.Cam_Lock(i)
		return
	}
	console.Printf("No target found ...\n")
	c.Autocam = 0
	c.cam_locked = false
}

func (c *Client) Cam_Reset() {
	c.Autocam = CAM_NONE
	c.Spec_track = 0
	c.ideal_track = 0
}

// Fixes spectator chasecam demos
func (c *Client) Cam_TryLock() {
	if c.Cl.Validsequence == 0 {
		return
	}

	if c.Autocam == 0 {
		c.cam_lastlocktime = 0
	}

	old_autocam := c.Autocam
	old_spec_track := c.Spec_track

	state := &c.Cl.Frames[c.Cl.Validsequence&protocol.UpdateMask].Playerstate
	for i := 0; i < protocol.MaxClients; i++ {
		if c.Cl.Players[i].Name == "" || c.Cl.Players[i].Spectator != 0 ||
			state[i].Messagenum != c.Cl.Parsecount {
			continue
		}

		if math.Abs(float64(state[i].command.Angles[0]-c.Cl.viewangles[0])) < 2 && math.Abs(float64(state[i].command.Angles[1]-c.Cl.viewangles[1])) < 2 {
			j := 0
			for ; j < 3; j++ {
				if math.Abs(float64(state[i].Origin[j]-state[c.Cl.Playernum].Origin[j])) > 200 {
					break // too far
				}
			}
			if j < 3 {
				continue
			}
			c.Autocam = CAM_TRACK
			c.Spec_track = i
			c.cam_locked = true
			c.cam_lastlocktime = float32(c.Cls.Realtime)
			break
		}
	}

	if c.Cls.Realtime-float64(c.cam_lastlocktime) > 0.3 {
		// Couldn't lock to any player for 0.3 seconds, so assume the
		// spectator switched to free spectator mode
		c.Autocam = CAM_NONE
		c.Spec_track = 0
		c.cam_locked = false
	}

	if c.Autocam != old_autocam || c.Spec_track != old_spec_track {
		c.Sb_updates = 0
	}
}

func (c *Client) CL_CvarInitCam() {
	cvar.SetGroup(cvar.GroupSpectator)
	cvar.Register(&cl_chasecam)
	cvar.ResetGroup()

	cmd.AddCommand("track", c.CL_Track_f)
}

func (c *Client) CL_Track_f() {
	if c.Cls.State < Ca_connected {
		console.Printf("You must be connected to track\n")
		return
	}

	if c.Cl.Spectator == 0 {
		console.Printf("You can only track in spectator mode\n")
		return
	}

	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <name | userid>\n", qtext.Argv(0))
		return
	}

	arg := qtext.Argv(1)
	slot := c.Player_GetSlot(arg)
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

	if c.Cl.Players[slot].Spectator != 0 {
		console.Printf("You cannot track a spectator\n")
	} else if c.Cam_TrackNum() != slot {
		c.Autocam = CAM_TRACK
		c.Cam_Lock(slot)
		c.ideal_track = slot
		c.cam_locked = true
	}
}

func (c *Client) Cam_TrackNum() int {
	if c.Autocam == 0 {
		return -1
	}
	return c.Spec_track
}
