// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

package client

import (
	"fmt"
	"math"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/pmove"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
)

// Camera is the spectator camera: the player moves as a spectator, and the
// camera takes the controls over to track another player.
type Camera struct {
	game      *Game
	session   *Session
	move      *pmove.State
	mouse     *input.Mouse
	statusBar *int // the client's StatusBarUpdates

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

func (cam *Camera) camSetViewPlayer() {
	if cam.game.Spectator != 0 && cam.AutoCam != 0 && cam.camLocked && chaseCam.Float() != 0 {
		cam.game.viewPlayerNum = cam.SpecTrack
	} else {
		cam.game.viewPlayerNum = cam.game.PlayerNum
	}
}

// returns true if weapon model should be drawn in camera mode
func (cam *Camera) camDrawViewModel() bool {
	if cam.game.Spectator == 0 {
		return true
	}

	if cam.AutoCam != 0 && cam.camLocked && chaseCam.Float() != 0 {
		return true
	}
	return false
}

// returns true if we should draw this player, we don't if we are chase camming
func (cam *Camera) camDrawPlayer(playerNum int) bool {
	if cam.game.Spectator != 0 && cam.AutoCam != 0 && cam.camLocked && chaseCam.Float() != 0 &&
		cam.SpecTrack == playerNum {
		return false
	}
	return true
}

func (cam *Camera) camUnlock() {
	if cam.AutoCam == 0 {
		return
	}

	if cam.session.Conn != nil {
		st := fmt.Sprintf("%cptrack", protocol.ClcStringCmd)
		if len(st) < 40 {
			cam.session.Conn.AppendReliable(append([]byte(st), 0))
		}
		cam.session.Conn.unlockMovement()
	}

	cam.AutoCam = CamNone
	cam.camLocked = false
	*cam.statusBar = 0
}

func (cam *Camera) camLock(playerNum int) {
	if cam.session.mvdPlayback {
		cam.game.Stats = cam.game.Players[playerNum].stats
		cam.idealTrack = playerNum
	}
	cam.lastLock = float32(cam.session.RealTime)

	if cam.session.Conn != nil {
		st := fmt.Sprintf("%cptrack %d", protocol.ClcStringCmd, playerNum)
		if len(st) < 40 {
			cam.session.Conn.AppendReliable(append([]byte(st), 0))
		}
		cam.session.Conn.lockMovement()
	}

	cam.SpecTrack = playerNum
	cam.camLocked = false
	*cam.statusBar = 0
}

func (cam *Camera) camDoTrace(vec1, vec2 qmath.Vec3) pmove.Trace {
	cam.move.Origin = vec1
	return cam.move.PlayerTrace(&cam.move.Origin, &vec2)
}

// Returns distance or 9999 if invalid for some reason. vec comes back as
// the end position of the trace.
func (cam *Camera) camTryFlyby(self, player *PlayerState, vec *qmath.Vec3, checkVis bool) float32 {
	var v qmath.Vec3

	vecToAngles(*vec, &v)
	cam.move.Angles = v
	vec.NormalizeFast()
	v = qmath.MA(player.Origin, 800, *vec)
	// v is endpos
	// fake a player move
	trace := cam.camDoTrace(player.Origin, v)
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

		trace = cam.camDoTrace(self.Origin, *vec)
		if trace.Fraction != 1 || trace.InWater {
			return 9999
		}
	}
	return length
}

// Is player visible?
func (cam *Camera) camIsVisible(player *PlayerState, vec qmath.Vec3) bool {
	trace := cam.camDoTrace(player.Origin, vec)
	if trace.Fraction != 1 || trace.InWater {
		return false
	}
	// check distance, don't let the player get too far away or too close
	v := qmath.Sub(player.Origin, vec)
	return v[0]*v[0]+v[1]*v[1]+v[2]*v[2] >= 256
}

func (cam *Camera) initFlyby(self, player *PlayerState, checkVis bool) bool {
	var vec qmath.Vec3

	vec = player.viewAngles
	vec[0] = 0
	var forward, right, up qmath.Vec3
	qmath.AngleVectors(vec, &forward, &right, &up)

	var max float32 = 1000

	var vec2 qmath.Vec3
	try := func() {
		if f := cam.camTryFlyby(self, player, &vec2, checkVis); f < max {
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
	cam.camLocked = true
	cam.desiredPosition = vec
	return true
}

// Take over the user controls and track a player.
// We find a nice position to watch the player and move there
func (cam *Camera) camTrack(cmd *protocol.UserCmd) {
	if cam.game.Spectator == 0 {
		return
	}

	if cam.AutoCam == 0 || cam.session.State != Active {
		return
	}

	if cam.camLocked && (cam.game.Players[cam.SpecTrack].Name == "" || cam.game.Players[cam.SpecTrack].Spectator != 0) {
		cam.camLocked = false
		cam.camUnlock()
		return
	}

	frame := &cam.game.Frames[cam.game.ValidSequence&protocol.UpdateMask]

	if cam.AutoCam != 0 && cam.session.mvdPlayback {
		if cam.idealTrack != cam.SpecTrack && cam.session.RealTime-float64(cam.lastLock) > 0.1 &&
			frame.Players[cam.idealTrack].MessageNum == cam.game.ParseCount {
			cam.camLock(cam.idealTrack)
		}

		if frame.Players[cam.SpecTrack].MessageNum != cam.game.ParseCount {
			i := 0
			for ; i < protocol.MaxClients; i++ {
				if frame.Players[i].MessageNum == cam.game.ParseCount {
					break
				}
			}
			if i < protocol.MaxClients {
				cam.camLock(i)
			}
		}
	}

	player := &frame.Players[cam.SpecTrack]
	self := &frame.Players[cam.game.PlayerNum]

	if !cam.camLocked || !cam.camIsVisible(player, cam.desiredPosition) {
		if !cam.camLocked || cam.session.RealTime-cam.camLastViewTime > 0.1 {
			if !cam.initFlyby(self, player, true) {
				cam.initFlyby(self, player, false)
			}
			cam.camLastViewTime = cam.session.RealTime
		}
	} else {
		cam.camLastViewTime = cam.session.RealTime
	}

	// couldn't track for some reason
	if !cam.camLocked || cam.AutoCam == 0 {
		return
	}

	doTmove := false
	if chaseCam.Float() != 0 {
		cmd.ForwardMove = 0
		cmd.SideMove = 0
		cmd.UpMove = 0

		cam.game.viewAngles = player.viewAngles
		cam.desiredPosition = player.Origin
		if cam.desiredPosition != self.Origin {
			doTmove = true
			// move there locally immediately
			self.Origin = cam.desiredPosition
		}
	} else {
		// Ok, move to our desired position and set our angles to view
		// the player
		vec := qmath.Sub(cam.desiredPosition, self.Origin)
		cmd.ForwardMove = 0
		cmd.SideMove = 0
		cmd.UpMove = 0
		if vec.Length() > 16 {
			// close enough?
			doTmove = true
		}
		// move there locally immediately
		self.Origin = cam.desiredPosition

		vec = qmath.Sub(player.Origin, cam.desiredPosition)
		vecToAngles(vec, &cam.game.viewAngles)
		cam.game.viewAngles[0] = -cam.game.viewAngles[0]
		if cam.game.viewAngles[0] < 0 {
			cam.game.viewAngles[0] += 360
		}
	}

	cam.mouse.SetAngles(cam.game.viewAngles)

	if doTmove && cam.session.Conn != nil {
		cam.session.Conn.setTeleport(cam.desiredPosition, cam.session.Extensions&protocol.FTEXFloatCoords != 0)
	}
}

func (cam *Camera) camFinishMove(cmd *protocol.UserCmd) {
	if cam.session.State != Active {
		return
	}

	if cam.game.Spectator == 0 { // only in spectator mode
		return
	}

	if cmd.Buttons&protocol.ButtonAttack != 0 {
		if cam.oldButtons&protocol.ButtonAttack == 0 {
			cam.oldButtons |= protocol.ButtonAttack
			cam.AutoCam++

			if cam.AutoCam > CamTrack {
				cam.camUnlock()
				cmd.Angles = cam.game.viewAngles
				return
			}
		} else {
			return
		}
	} else {
		cam.oldButtons &^= protocol.ButtonAttack
		if cam.AutoCam == 0 {
			return
		}
	}

	if cam.camLocked {
		if cmd.Buttons&protocol.ButtonJump != 0 && cam.oldButtons&protocol.ButtonJump != 0 {
			return // don't pogo stick
		}

		if cmd.Buttons&protocol.ButtonJump == 0 {
			cam.oldButtons &^= protocol.ButtonJump
			return
		}
		cam.oldButtons |= protocol.ButtonJump // don't jump again until released
	}

	var end int
	if cam.camLocked && cam.AutoCam != 0 {
		end = (cam.idealTrack + 1) % protocol.MaxClients
	} else {
		end = cam.idealTrack
	}
	i := end
	for {
		s := &cam.game.Players[i]
		if s.Name != "" && s.Spectator == 0 {
			cam.camLock(i)
			cam.idealTrack = i
			return
		}
		i = (i + 1) % protocol.MaxClients
		if i == end {
			break
		}
	}
	// stay on same guy?
	i = cam.idealTrack
	s := &cam.game.Players[i]
	if s.Name != "" && s.Spectator == 0 {
		cam.camLock(i)
		return
	}
	console.Printf("No target found ...\n")
	cam.AutoCam = 0
	cam.camLocked = false
}

func (cam *Camera) camReset() {
	cam.AutoCam = CamNone
	cam.SpecTrack = 0
	cam.idealTrack = 0
}

// Fixes spectator chasecam demos
func (cam *Camera) camTryLock() {
	if cam.game.ValidSequence == 0 {
		return
	}

	if cam.AutoCam == 0 {
		cam.camLastLockTime = 0
	}

	oldAutocam := cam.AutoCam
	oldSpecTrack := cam.SpecTrack

	state := &cam.game.Frames[cam.game.ValidSequence&protocol.UpdateMask].Players
	for i := range protocol.MaxClients {
		if cam.game.Players[i].Name == "" || cam.game.Players[i].Spectator != 0 ||
			state[i].MessageNum != cam.game.ParseCount {
			continue
		}

		if math.Abs(float64(state[i].command.Angles[0]-cam.game.viewAngles[0])) < 2 && math.Abs(float64(state[i].command.Angles[1]-cam.game.viewAngles[1])) < 2 {
			j := 0
			for ; j < 3; j++ {
				if math.Abs(float64(state[i].Origin[j]-state[cam.game.PlayerNum].Origin[j])) > 200 {
					break // too far
				}
			}
			if j < 3 {
				continue
			}
			cam.AutoCam = CamTrack
			cam.SpecTrack = i
			cam.camLocked = true
			cam.camLastLockTime = float32(cam.session.RealTime)
			break
		}
	}

	if cam.session.RealTime-float64(cam.camLastLockTime) > 0.3 {
		// After 0.3 seconds without a lock assume the spectator switched to
		// free spectator mode
		cam.AutoCam = CamNone
		cam.SpecTrack = 0
		cam.camLocked = false
	}

	if cam.AutoCam != oldAutocam || cam.SpecTrack != oldSpecTrack {
		*cam.statusBar = 0
	}
}

// RegisterCamera registers the variable and the command of the spectator
// camera.
func (c *Client) RegisterCamera() {
	cvar.SetGroup(cvar.GroupSpectator)
	cvar.Register(&chaseCam)
	cvar.ResetGroup()

	cmd.AddCommand("track", c.Camera.trackCommand)
}

func (cam *Camera) trackCommand() {
	if cam.session.State < Connected {
		console.Printf("You must be connected to track\n")
		return
	}

	if cam.game.Spectator == 0 {
		console.Printf("You can only track in spectator mode\n")
		return
	}

	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <name | userid>\n", qtext.Argv(0))
		return
	}

	arg := qtext.Argv(1)
	slot := cam.game.playerArgSlot(arg)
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

	if cam.game.Players[slot].Spectator != 0 {
		console.Printf("You cannot track a spectator\n")
	} else if cam.TrackNum() != slot {
		cam.AutoCam = CamTrack
		cam.camLock(slot)
		cam.idealTrack = slot
		cam.camLocked = true
	}
}

// TrackNum is the slot of the player the camera follows, or -1.
func (cam *Camera) TrackNum() int {
	if cam.AutoCam == 0 {
		return -1
	}
	return cam.SpecTrack
}
