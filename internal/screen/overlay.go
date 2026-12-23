// Copyright (C) 1996-2003 Id Software, Inc., A Nourai
// Copyright (C) 2005-2007, 2009-2011 Mark Olsen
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

package screen

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unsafe"

	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
	"github.com/classicq/classicq/internal/sys"
)

var clock = cvar.Var{Name: "cl_clock", Default: "2"}
var clockX = cvar.Var{Name: "cl_clock_x", Default: "-1"}
var clockY = cvar.Var{Name: "cl_clock_y", Default: "0"}

var gameClock = cvar.Var{Name: "cl_gameclock", Default: "3"}
var gameClockX = cvar.Var{Name: "cl_gameclock_x", Default: "0"}
var gameClockY = cvar.Var{Name: "cl_gameclock_y", Default: "-3"}

var demoClock = cvar.Var{Name: "cl_democlock", Default: "0"}
var demoClockX = cvar.Var{Name: "cl_democlock_x", Default: "0"}
var demoClockY = cvar.Var{Name: "cl_democlock_y", Default: "-2"}

var showSpeed = cvar.Var{Name: "show_speed", Default: "1"}
var showSpeedX = cvar.Var{Name: "show_speed_x", Default: "-1"}
var showSpeedY = cvar.Var{Name: "show_speed_y", Default: "2"}

var showFPS = cvar.Var{Name: "show_fps", Default: "1"}
var showFPSX = cvar.Var{Name: "show_fps_x", Default: "-1"}
var showFPSY = cvar.Var{Name: "show_fps_y", Default: "1"}

var showFrameStdDev = cvar.Var{Name: "show_framestddev", Default: "0"}
var showFrameStdDevX = cvar.Var{Name: "show_framestddev_x", Default: "-5"}
var showFrameStdDevY = cvar.Var{Name: "show_framestddev_y", Default: "-2"}

var autoID = cvar.Var{Name: "scr_autoid", Default: "0"}

func (s *Screen) drawCenterString() {
	var remaining int

	// the finale prints the characters one at a time
	if s.client.Game.Intermission != 0 {
		remaining = int(float64(printSpeed.Float()) * (s.client.Game.Time - float64(s.client.CenterTimeStart)))
	} else {
		remaining = 9999
	}

	start := s.client.CenterString

	var y int
	if s.client.CenterLines <= 4 {
		y = int(float64(s.renderer.ConHeight) * 0.35)
	} else {
		y = 48
	}

	for {
		// scan the width of the line
		l := 0
		for l = 0; l < 40; l++ {
			if qtext.At(start, l) == '\n' || qtext.At(start, l) == 0 {
				break
			}
		}

		x := (int(s.renderer.ConWidth) - l*8) / 2

		for j := 0; j < l; j, x = j+1, x+8 {
			s.renderer.DrawCharacter(x, y, start[j])
			if remaining == 0 {
				return
			}
			remaining--
		}

		y += 8

		p := 0
		for p < len(start) && start[p] != '\n' {
			p++
		}

		if p >= len(start) {
			break
		}

		start = start[p+1:] // skip the \n
	}
}

func (s *Screen) checkDrawCenterString() {
	s.client.CenterTimeOff = float32(float64(s.client.CenterTimeOff) - s.client.Session.FrameTime)

	if s.client.CenterTimeOff <= 0 && s.client.Game.Intermission == 0 {
		return
	}
	if input.KeyDest != input.DestGame {
		return
	}

	s.drawCenterString()
}

func (s *Screen) drawRAM() {
	if showRAM.Float() == 0 {
		return
	}

	if !s.renderer.CacheThrash {
		return
	}

	s.renderer.DrawPicture(s.ramPic, s.viewRect.X+32, s.viewRect.Y, 32, 32)
}

func (s *Screen) drawTurtle() {
	if showTurtle.Float() == 0 {
		return
	}

	if s.client.Session.FrameTime < 0.1 {
		s.turtleCount = 0
		return
	}

	s.turtleCount++
	if s.turtleCount < 3 {
		return
	}

	s.renderer.DrawPicture(s.turtlePic, s.viewRect.X, s.viewRect.Y, 32, 32)
}

func (s *Screen) drawNet() {
	if s.client.Session.DemoPlayback {
		return
	}

	if s.client.Session.Conn == nil {
		return
	}

	if s.client.Session.Conn.SinceLastServerPacket() < 500000 {
		return
	}

	s.renderer.DrawPicture(s.netPic, s.viewRect.X+64, s.viewRect.Y, 32, 32)
}

func (s *Screen) drawPause() {
	if showPause.Float() == 0 { // turn off for screenshots
		return
	}

	if s.client.Game.Paused == 0 {
		return
	}

	if s.pausePic == nil {
		s.pausePic = s.renderer.LoadPicture("gfx/pause.lmp", render.DummyFallback)
	}

	s.renderer.DrawPicture(s.pausePic, (int(s.renderer.ConWidth)-128)/2, (int(s.renderer.ConHeight)-48-24)/2, 128, 24)
}

// elementX and elementY place a small readout: positions count in characters,
// negative ones from the right or from the top of the status bar.
func (s *Screen) elementX(x *cvar.Var, str string) int {
	if x.Float() < 0 {
		return int(float32(int(s.renderer.ConWidth)-len(str)*8) + 8*x.Float())
	}
	return int(8 * x.Float())
}

func (s *Screen) elementY(y *cvar.Var) int {
	if y.Float() < 0 {
		return int(float32(int(s.renderer.ConHeight)-s.hud.Lines) + 8*y.Float())
	}
	return int(8 * y.Float())
}

func (s *Screen) drawFPS() {
	if showFPS.Float() == 0 {
		return
	}

	t := sys.Seconds()
	if t-s.fpsLastTime >= 1.0 {
		s.fpsLast = float32(float64(s.client.FPSCount-s.fpsLastCount) / (t - s.fpsLastTime))
		s.fpsLastCount = s.client.FPSCount
		s.fpsLastTime = t
	}

	if s.fpsText == "" || s.fpsLast != s.fpsTextValue || showFPS.Float() != s.fpsTextMode {
		suffix := ""
		if showFPS.Float() == 2 {
			suffix = " FPS"
		}
		s.fpsText = fmt.Sprintf("%3.1f%s", float64(s.fpsLast)+0.05, suffix)
		s.fpsTextValue, s.fpsTextMode = s.fpsLast, showFPS.Float()
	}
	str := s.fpsText
	x := s.elementX(&showFPSX, str)
	y := s.elementY(&showFPSY)
	s.renderer.DrawString(x, y, str)
}

func (s *Screen) drawFrameStdDev() {
	if showFrameStdDev.Float() == 0 {
		return
	}

	s.stddevSum += (s.client.Session.FrameDev * 1000) * (s.client.Session.FrameDev * 1000)

	t := sys.Seconds()
	if t-s.stddevLastTime >= 1.0 {
		s.stddevLast = math.Sqrt(s.stddevSum / float64(s.client.FPSCount-s.stddevLastCount))
		s.stddevLastCount = s.client.FPSCount
		s.stddevSum = 0
		s.stddevLastTime = t
	}

	suffix := ""
	if showFrameStdDev.Float() == 2 {
		suffix = " frame stddev"
	}
	str := fmt.Sprintf("%3.1f%s", s.stddevLast, suffix)
	x := s.elementX(&showFrameStdDevX, str)
	y := s.elementY(&showFrameStdDevY)
	s.renderer.DrawString(x, y, str)
}

func (s *Screen) drawSpeed() {
	var vel qmath.Vec3
	var mynum int

	if showSpeed.Float() == 0 {
		return
	}

	t := sys.Seconds()

	if s.client.Game.Spectator == 0 {
		mynum = s.client.Game.PlayerNum
	} else if mynum = s.client.TrackNum(); mynum == -1 {
		mynum = s.client.Game.PlayerNum
	}

	if mynum != s.speedLastPlayer {
		s.speedLastPlayer = mynum
		s.speedLastTime = t
		s.speedShown = -1
		s.speedMax = 0
	}

	if s.client.Game.Spectator == 0 || s.client.Session.DemoPlayback || mynum == s.client.Game.PlayerNum {
		vel = s.client.Game.SimVelocity
	} else {
		vel = s.client.Game.Frames[s.client.Game.ValidSequence&protocol.UpdateMask].Players[mynum].Velocity
	}

	vel[2] = 0
	speed := vel.Length()

	s.speedMax = max(s.speedMax, speed)

	if s.speedShown >= 0 {
		suffix := ""
		if showSpeed.Float() == 2 {
			suffix = " SPD"
		}
		b := qtext.AppendPadInt(s.speedText[:0], int64(int(s.speedShown)), 3)
		b = append(b, suffix...)
		str := unsafe.String(&b[0], len(b))
		x := s.elementX(&showSpeedX, str)
		y := s.elementY(&showSpeedY)
		s.renderer.DrawString(x, y, str)
	}

	if t-s.speedLastTime >= 0.1 {
		s.speedLastTime = t
		s.speedShown = s.speedMax
		s.speedMax = 0
	}
}

func (s *Screen) drawClock() {
	var str string

	if clock.Float() == 0 {
		return
	}

	if clock.Float() == 2 {
		now := time.Now()
		if sec := now.Unix(); s.clockText == "" || sec != s.clockTextSecond {
			s.clockText = now.Format("15:04:05")
			s.clockTextSecond = sec
		}
		str = s.clockText
	} else {
		var t float32
		if s.client.Game.ServerTimeWorks {
			t = float32(s.client.Game.ServerTime)
		} else {
			t = float32(s.client.Session.RealTime)
		}
		str = qtext.HourString(int(t))
	}

	x := s.elementX(&clockX, str)
	y := s.elementY(&clockY)
	s.renderer.DrawString(x, y, str)
}

func (s *Screen) drawGameClock() {
	var str, text string
	var timelimit float32

	if gameClock.Float() == 0 {
		return
	}

	if gameClock.Float() == 2 || gameClock.Float() == 4 {
		timelimit = 60 * qtext.ParseFloat(s.client.Game.ServerInfo.Value("timelimit"))
	} else {
		timelimit = 0
	}

	if s.client.Game.Countdown || s.client.Game.Standby {
		str = qtext.HourString(int(timelimit))
	} else {
		// the difference is cut to whole seconds before the sign goes
		d := int(float64(timelimit) - s.client.Game.GameTime)
		if d < 0 {
			d = -d
		}
		str = qtext.HourString(d)
	}

	if colon := strings.IndexByte(str, ':'); (gameClock.Float() == 3 || gameClock.Float() == 4) && colon >= 0 {
		text = str[colon+1:] // or just use SecondsToMinutesString() ...
	} else {
		text = str
	}

	x := s.elementX(&gameClockX, text)
	y := s.elementY(&gameClockY)
	s.renderer.DrawString(x, y, text)
}

func (s *Screen) drawDemoClock() {
	var str string

	if !s.client.Session.DemoPlayback || demoClock.Float() == 0 {
		return
	}

	if demoClock.Float() == 2 {
		str = qtext.HourString(int(s.client.Session.DemoTime))
	} else {
		str = qtext.HourString(int(s.client.Session.DemoTime - s.client.DemoStartTime))
	}

	x := s.elementX(&demoClockX, str)
	y := s.elementY(&demoClockY)
	s.renderer.DrawString(x, y, str)
}

type autoIDPlayer struct {
	x, y   float32
	player *client.Player
}

func (s *Screen) setupAutoID() {
	var view [4]int
	var model, project [16]float32
	var winz float32
	var visitem client.ItemVis
	tracknum := -1

	s.autoIDCount = 0

	if autoID.Float() == 0 {
		return
	}

	if s.client.Session.State != client.Active || s.client.Game.ValidSequence == 0 {
		return
	}

	if !s.client.Session.DemoPlayback && s.client.Game.Spectator == 0 {
		return
	}

	if s.renderer.SceneMatrices(model[:], project[:], view[:]) == 0 {
		return
	}

	if s.client.Game.Spectator != 0 {
		tracknum = s.client.TrackNum()
	}

	visitem.Forward = s.renderer.ViewForward
	visitem.Right = s.renderer.ViewRight
	visitem.Up = s.renderer.ViewUp
	visitem.ViewOrigin = s.renderer.ViewOrigin

	for j := 0; j < protocol.MaxClients; j++ {
		state := &s.client.Game.Frames[s.client.Game.ParseCount&protocol.UpdateMask].Players[j]
		info := &s.client.Game.Players[j]

		if state.MessageNum != s.client.Game.ParseCount || j == s.client.Game.PlayerNum || j == tracknum || info.Spectator != 0 {
			continue
		}

		if (state.ModelIndex == s.client.ModelIndices[client.ModelPlayer] && client.IsDead(state.Frame)) ||
			state.ModelIndex == s.client.ModelIndices[client.ModelHPlayer] {
			continue
		}

		if s.renderer.CullSphere(&state.Origin, 0) {
			continue
		}

		visitem.EntityOrigin = state.Origin
		visitem.EntityOrigin[2] += 27
		visitem.Dir = qmath.Sub(visitem.EntityOrigin, visitem.ViewOrigin)
		visitem.Dist = qmath.Dot(&visitem.Dir, &visitem.Forward)
		visitem.Radius = 25

		if !s.client.ItemVisible(&visitem) {
			continue
		}

		id := &s.autoIDs[s.autoIDCount]
		id.player = info
		origin := state.Origin
		if projectPoint(origin[0], origin[1], origin[2]+28, model[:], project[:], view[:], &id.x, &id.y, &winz) != 0 {
			s.autoIDCount++
		}
	}
}

func (s *Screen) drawAutoID() {
	if autoID.Float() == 0 || (!s.client.Session.DemoPlayback && s.client.Game.Spectator == 0) {
		return
	}

	for i := 0; i < s.autoIDCount; i++ {
		x := int(s.autoIDs[i].x * float32(s.renderer.ConWidth) / float32(s.renderer.FrameWidth))
		y := int((float32(s.renderer.FrameHeight) - s.autoIDs[i].y) * float32(s.renderer.ConHeight) / float32(s.renderer.FrameHeight))
		s.renderer.DrawString(x-len(s.autoIDs[i].player.Name)*4, y-8, s.autoIDs[i].player.Name)
	}
}

func projectPoint(objx, objy, objz float32, model, proj []float32, view []int, winx, winy, winz *float32) int {
	var in, out [4]float32

	in[0] = objx
	in[1] = objy
	in[2] = objz
	in[3] = 1.0

	for i := 0; i < 4; i++ {
		out[i] = in[0]*model[0*4+i] + in[1]*model[1*4+i] + in[2]*model[2*4+i] + in[3]*model[3*4+i]
	}

	for i := 0; i < 4; i++ {
		in[i] = out[0]*proj[0*4+i] + out[1]*proj[1*4+i] + out[2]*proj[2*4+i] + out[3]*proj[3*4+i]
	}

	if in[3] == 0 {
		return 0
	}

	// VectorScale only touches the first three
	scale := 1 / in[3]
	in[0] *= scale
	in[1] *= scale
	in[2] *= scale

	*winx = float32(view[0]) + (1+in[0])*float32(view[2])/2
	*winy = float32(view[1]) + (1+in[1])*float32(view[3])/2
	*winz = (1 + in[2]) / 2

	return 1
}
