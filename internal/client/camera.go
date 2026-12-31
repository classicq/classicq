// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

package client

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

// Camera is the spectator camera: the player moves as a spectator, and the
// camera takes the controls over to track another player.
type Camera struct {
	desiredPosition qmath.Vec3 // where the camera wants to be
	camLocked       bool
	oldButtons      int
	camLastViewTime float64
	SpecTrack       int // player# of who we are tracking
	AutoCam         int
	idealTrack      int
	lastLock        float32
	camLastLockTime float32
}

var chaseCam = cvar.Var{Name: "cl_chasecam", Default: "1"} // "through the eyes" view

func vecToAngles(vec qmath.Vec3, ang *qmath.Vec3) {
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

func (c *Client) camSetViewPlayer() {
	if c.Game.Spectator != 0 && c.Camera.AutoCam != 0 && c.Camera.camLocked && chaseCam.Float() != 0 {
		c.Game.viewPlayerNum = c.Camera.SpecTrack
	} else {
		c.Game.viewPlayerNum = c.Game.PlayerNum
	}
}

// returns true if weapon model should be drawn in camera mode
func (c *Client) camDrawViewModel() bool {
	if c.Game.Spectator == 0 {
		return true
	}

	if c.Camera.AutoCam != 0 && c.Camera.camLocked && chaseCam.Float() != 0 {
		return true
	}
	return false
}

// returns true if we should draw this player, we don't if we are chase camming
func (c *Client) camDrawPlayer(playerNum int) bool {
	if c.Game.Spectator != 0 && c.Camera.AutoCam != 0 && c.Camera.camLocked && chaseCam.Float() != 0 &&
		c.Camera.SpecTrack == playerNum {
		return false
	}
	return true
}

func (c *Client) camUnlock() {
	if c.Camera.AutoCam == 0 {
		return
	}

	if c.Session.Conn != nil {
		st := fmt.Sprintf("%cptrack", protocol.ClcStringCmd)
		if len(st) < 40 {
			c.Session.Conn.AppendReliable(append([]byte(st), 0))
		}
		c.Session.Conn.unlockMovement()
	}

	c.Camera.AutoCam = CamNone
	c.Camera.camLocked = false
	c.StatusBarUpdates = 0
}

func (c *Client) camLock(playerNum int) {
	if c.Session.mvdPlayback {
		c.Game.Stats = c.Game.Players[playerNum].stats
		c.Camera.idealTrack = playerNum
	}
	c.Camera.lastLock = float32(c.Session.RealTime)

	if c.Session.Conn != nil {
		st := fmt.Sprintf("%cptrack %d", protocol.ClcStringCmd, playerNum)
		if len(st) < 40 {
			c.Session.Conn.AppendReliable(append([]byte(st), 0))
		}
		c.Session.Conn.lockMovement()
	}

	c.Camera.SpecTrack = playerNum
	c.Camera.camLocked = false
	c.StatusBarUpdates = 0
}

func (c *Client) camDoTrace(vec1, vec2 qmath.Vec3) pmove.Trace {
	c.moveState.Origin = vec1
	return c.moveState.PlayerTrace(&c.moveState.Origin, &vec2)
}

// Returns distance or 9999 if invalid for some reason. vec comes back as
// the end position of the trace.
func (c *Client) camTryFlyby(self, player *PlayerState, vec *qmath.Vec3, checkVis bool) float32 {
	var v qmath.Vec3

	vecToAngles(*vec, &v)
	c.moveState.Angles = v
	vec.NormalizeFast()
	v = qmath.MA(player.Origin, 800, *vec)
	// v is endpos
	// fake a player move
	trace := c.camDoTrace(player.Origin, v)
	if trace.InWater {
		return 9999
	}
	*vec = trace.EndPos
	v = qmath.Sub(trace.EndPos, player.Origin)
	length := v.Length()
	if length < 32 || length > 800 {
		return 9999
	}
	if checkVis {
		v = qmath.Sub(trace.EndPos, self.Origin)
		length = v.Length()

		trace = c.camDoTrace(self.Origin, *vec)
		if trace.Fraction != 1 || trace.InWater {
			return 9999
		}
	}
	return length
}

// Is player visible?
func (c *Client) camIsVisible(player *PlayerState, vec qmath.Vec3) bool {
	trace := c.camDoTrace(player.Origin, vec)
	if trace.Fraction != 1 || trace.InWater {
		return false
	}
	// check distance, don't let the player get too far away or too close
	v := qmath.Sub(player.Origin, vec)
	return v[0]*v[0]+v[1]*v[1]+v[2]*v[2] >= 256
}

func (c *Client) initFlyby(self, player *PlayerState, checkVis bool) bool {
	var vec qmath.Vec3

	vec = player.viewAngles
	vec[0] = 0
	var forward, right, up qmath.Vec3
	qmath.AngleVectors(vec, &forward, &right, &up)

	var max float32 = 1000

	var vec2 qmath.Vec3
	try := func() {
		if f := c.camTryFlyby(self, player, &vec2, checkVis); f < max {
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
	c.Camera.camLocked = true
	c.Camera.desiredPosition = vec
	return true
}

// Take over the user controls and track a player.
// We find a nice position to watch the player and move there
func (c *Client) camTrack(cmd *protocol.UserCmd) {
	if c.Game.Spectator == 0 {
		return
	}

	if c.Camera.AutoCam == 0 || c.Session.State != Active {
		return
	}

	if c.Camera.camLocked && (c.Game.Players[c.Camera.SpecTrack].Name == "" || c.Game.Players[c.Camera.SpecTrack].Spectator != 0) {
		c.Camera.camLocked = false
		c.camUnlock()
		return
	}

	frame := &c.Game.Frames[c.Game.ValidSequence&protocol.UpdateMask]

	if c.Camera.AutoCam != 0 && c.Session.mvdPlayback {
		if c.Camera.idealTrack != c.Camera.SpecTrack && c.Session.RealTime-float64(c.Camera.lastLock) > 0.1 &&
			frame.Players[c.Camera.idealTrack].MessageNum == c.Game.ParseCount {
			c.camLock(c.Camera.idealTrack)
		}

		if frame.Players[c.Camera.SpecTrack].MessageNum != c.Game.ParseCount {
			i := 0
			for ; i < protocol.MaxClients; i++ {
				if frame.Players[i].MessageNum == c.Game.ParseCount {
					break
				}
			}
			if i < protocol.MaxClients {
				c.camLock(i)
			}
		}
	}

	player := &frame.Players[c.Camera.SpecTrack]
	self := &frame.Players[c.Game.PlayerNum]

	if !c.Camera.camLocked || !c.camIsVisible(player, c.Camera.desiredPosition) {
		if !c.Camera.camLocked || c.Session.RealTime-c.Camera.camLastViewTime > 0.1 {
			if !c.initFlyby(self, player, true) {
				c.initFlyby(self, player, false)
			}
			c.Camera.camLastViewTime = c.Session.RealTime
		}
	} else {
		c.Camera.camLastViewTime = c.Session.RealTime
	}

	// couldn't track for some reason
	if !c.Camera.camLocked || c.Camera.AutoCam == 0 {
		return
	}

	doTmove := false
	if chaseCam.Float() != 0 {
		cmd.ForwardMove = 0
		cmd.SideMove = 0
		cmd.UpMove = 0

		c.Game.viewAngles = player.viewAngles
		c.Camera.desiredPosition = player.Origin
		if c.Camera.desiredPosition != self.Origin {
			doTmove = true
			// move there locally immediately
			self.Origin = c.Camera.desiredPosition
		}
	} else {
		// Ok, move to our desired position and set our angles to view
		// the player
		vec := qmath.Sub(c.Camera.desiredPosition, self.Origin)
		cmd.ForwardMove = 0
		cmd.SideMove = 0
		cmd.UpMove = 0
		if vec.Length() > 16 {
			// close enough?
			doTmove = true
		}
		// move there locally immediately
		self.Origin = c.Camera.desiredPosition

		vec = qmath.Sub(player.Origin, c.Camera.desiredPosition)
		vecToAngles(vec, &c.Game.viewAngles)
		c.Game.viewAngles[0] = -c.Game.viewAngles[0]
		if c.Game.viewAngles[0] < 0 {
			c.Game.viewAngles[0] += 360
		}
	}

	c.mouse.SetAngles(c.Game.viewAngles)

	if doTmove && c.Session.Conn != nil {
		c.Session.Conn.setTeleport(c.Camera.desiredPosition, c.Session.Extensions&protocol.FTEXFloatCoords != 0)
	}
}

func (c *Client) camFinishMove(cmd *protocol.UserCmd) {
	if c.Session.State != Active {
		return
	}

	if c.Game.Spectator == 0 { // only in spectator mode
		return
	}

	if cmd.Buttons&protocol.ButtonAttack != 0 {
		if c.Camera.oldButtons&protocol.ButtonAttack == 0 {
			c.Camera.oldButtons |= protocol.ButtonAttack
			c.Camera.AutoCam++

			if c.Camera.AutoCam > CamTrack {
				c.camUnlock()
				cmd.Angles = c.Game.viewAngles
				return
			}
		} else {
			return
		}
	} else {
		c.Camera.oldButtons &^= protocol.ButtonAttack
		if c.Camera.AutoCam == 0 {
			return
		}
	}

	if c.Camera.camLocked {
		if cmd.Buttons&protocol.ButtonJump != 0 && c.Camera.oldButtons&protocol.ButtonJump != 0 {
			return // don't pogo stick
		}

		if cmd.Buttons&protocol.ButtonJump == 0 {
			c.Camera.oldButtons &^= protocol.ButtonJump
			return
		}
		c.Camera.oldButtons |= protocol.ButtonJump // don't jump again until released
	}

	var end int
	if c.Camera.camLocked && c.Camera.AutoCam != 0 {
		end = (c.Camera.idealTrack + 1) % protocol.MaxClients
	} else {
		end = c.Camera.idealTrack
	}
	i := end
	for {
		s := &c.Game.Players[i]
		if s.Name != "" && s.Spectator == 0 {
			c.camLock(i)
			c.Camera.idealTrack = i
			return
		}
		i = (i + 1) % protocol.MaxClients
		if i == end {
			break
		}
	}
	// stay on same guy?
	i = c.Camera.idealTrack
	s := &c.Game.Players[i]
	if s.Name != "" && s.Spectator == 0 {
		c.camLock(i)
		return
	}
	console.Printf("No target found ...\n")
	c.Camera.AutoCam = 0
	c.Camera.camLocked = false
}

func (c *Client) camReset() {
	c.Camera.AutoCam = CamNone
	c.Camera.SpecTrack = 0
	c.Camera.idealTrack = 0
}

// Fixes spectator chasecam demos
func (c *Client) camTryLock() {
	if c.Game.ValidSequence == 0 {
		return
	}

	if c.Camera.AutoCam == 0 {
		c.Camera.camLastLockTime = 0
	}

	oldAutocam := c.Camera.AutoCam
	oldSpecTrack := c.Camera.SpecTrack

	state := &c.Game.Frames[c.Game.ValidSequence&protocol.UpdateMask].Players
	for i := range protocol.MaxClients {
		if c.Game.Players[i].Name == "" || c.Game.Players[i].Spectator != 0 ||
			state[i].MessageNum != c.Game.ParseCount {
			continue
		}

		if math.Abs(float64(state[i].command.Angles[0]-c.Game.viewAngles[0])) < 2 && math.Abs(float64(state[i].command.Angles[1]-c.Game.viewAngles[1])) < 2 {
			j := 0
			for ; j < 3; j++ {
				if math.Abs(float64(state[i].Origin[j]-state[c.Game.PlayerNum].Origin[j])) > 200 {
					break // too far
				}
			}
			if j < 3 {
				continue
			}
			c.Camera.AutoCam = CamTrack
			c.Camera.SpecTrack = i
			c.Camera.camLocked = true
			c.Camera.camLastLockTime = float32(c.Session.RealTime)
			break
		}
	}

	if c.Session.RealTime-float64(c.Camera.camLastLockTime) > 0.3 {
		// After 0.3 seconds without a lock assume the spectator switched to
		// free spectator mode
		c.Camera.AutoCam = CamNone
		c.Camera.SpecTrack = 0
		c.Camera.camLocked = false
	}

	if c.Camera.AutoCam != oldAutocam || c.Camera.SpecTrack != oldSpecTrack {
		c.StatusBarUpdates = 0
	}
}

// RegisterCamera registers the variable and the command of the spectator
// camera.
func (c *Client) RegisterCamera() {
	cvar.SetGroup(cvar.GroupSpectator)
	cvar.Register(&chaseCam)
	cvar.ResetGroup()

	cmd.AddCommand("track", c.trackCommand)
}

func (c *Client) trackCommand() {
	if c.Session.State < Connected {
		console.Printf("You must be connected to track\n")
		return
	}

	if c.Game.Spectator == 0 {
		console.Printf("You can only track in spectator mode\n")
		return
	}

	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <name | userid>\n", qtext.Argv(0))
		return
	}

	arg := qtext.Argv(1)
	slot := c.Game.playerArgSlot(arg)
	if slot == playerNameNoMatch {
		console.Printf("%s : no such player %s\n", qtext.Argv(0), arg)
		return
	} else if slot == playerIDNoMatch {
		console.Printf("%s : no player with userid %d\n", qtext.Argv(0), qtext.ParseInt(arg))
		return
	} else if slot < 0 || slot >= protocol.MaxClients { // PLAYER_NUM_MISMATCH covered by this
		console.Printf("%s : no such player\n", qtext.Argv(0))
		return
	}

	if c.Game.Players[slot].Spectator != 0 {
		console.Printf("You cannot track a spectator\n")
	} else if c.TrackNum() != slot {
		c.Camera.AutoCam = CamTrack
		c.camLock(slot)
		c.Camera.idealTrack = slot
		c.Camera.camLocked = true
	}
}

// TrackNum is the slot of the player the camera follows, or -1.
func (c *Client) TrackNum() int {
	if c.Camera.AutoCam == 0 {
		return -1
	}
	return c.Camera.SpecTrack
}
