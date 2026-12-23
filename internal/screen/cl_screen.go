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
	"os"
	"strings"
	"time"
	"unsafe"

	"github.com/classicq/classicq/internal/browser"
	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/hud"
	"github.com/classicq/classicq/internal/image"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/menu"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
	"github.com/classicq/classicq/internal/sys"
)

const defaultScreenshotFormat = "png"

// Screen puts a frame together: the view with the status bar, the console
// and the menu on top. It also hands each key to the one that takes it.
type Screen struct {
	renderer *render.Renderer
	client   *client.Client
	hud      *hud.HUD
	menu     *menu.Menu
	browser  *browser.Browser

	initialized  bool // ready to draw
	blockDrawing bool
	skipUpdate   bool

	viewRect     render.Rect
	oldViewSize  float32
	oldFOV       float32
	oldStatusBar float32

	consoleCurrent   float32
	consoleLines     float32 // lines of console to display
	cursorSpeed      float32
	clearConsole     int
	clearNotify      int
	clearNotifyLines uint

	showLoading        bool
	disabledForLoading bool
	disabledTime       float32

	eraseLines  int
	eraseCenter int

	pausePic   *render.Picture
	loadingPic *render.Picture
	ramPic     *render.Picture
	netPic     *render.Picture
	turtlePic  *render.Picture

	turtleCount int

	fpsLast      float32
	fpsLastTime  float64
	fpsLastCount int

	stddevLast      float64
	stddevSum       float64
	stddevLastTime  float64
	stddevLastCount int

	speedMax        float32
	speedShown      float32
	speedLastTime   float64
	speedLastPlayer int

	// Drawn every frame while the values change once a second or less, so the
	// text is kept, not formatted anew.
	fpsText         string
	fpsTextValue    float32
	fpsTextMode     float32
	speedText       [16]byte
	clockText       string
	clockTextSecond int64

	autoIDs     [protocol.MaxClients]autoIDPlayer
	autoIDCount int

	consoleKeys [256]bool // if true, can't be rebound while in console
	menuBound   [256]bool // if true, can't be rebound while in menu

	keyLines     [32][maxCommandLine]byte
	linePos      int
	editIndex    int
	historyIndex int

	completionCommon    string
	completionCommonLen int
	completionLen       int

	chatTeam   bool
	chatBuffer [maxCommandLine]byte
	chatPos    int
}

// New returns a screen that draws the game of c through r, with hud,
// menu and b on top.
func New(r *render.Renderer, c *client.Client, h *hud.HUD, m *menu.Menu, b *browser.Browser) *Screen {
	return &Screen{
		renderer:        r,
		client:          c,
		hud:             h,
		menu:            m,
		browser:         b,
		cursorSpeed:     4,
		speedShown:      -1,
		speedLastPlayer: -1,
	}
}

var chatCursorSpeed float32 = 4

var consoleSize = cvar.Var{Name: "scr_consize", Default: "0.6"}
var consoleSpeed = cvar.Var{Name: "scr_conspeed", Default: "999999999"}
var showRAM = cvar.Var{Name: "showram", Default: "1"}
var showTurtle = cvar.Var{Name: "showturtle", Default: "0"}
var showPause = cvar.Var{Name: "showpause", Default: "1"}
var printSpeed = cvar.Var{Name: "scr_printspeed", Default: "8"}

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

var screenshotFormat = cvar.Var{Name: "sshot_format", Default: defaultScreenshotFormat}
var screenshotDir = cvar.Var{Name: "sshot_dir", Default: ""}
var pngCompressionLevel = cvar.Var{Name: "image_png_compression_level", Default: "1"}

var tripleBuffer = cvar.Var{Name: "gl_triplebuffer", Default: "1", Flags: cvar.Archive}

var autoID = cvar.Var{Name: "scr_autoid", Default: "0"}

func (s *Screen) needConsoleBackground() bool {
	return s.client.Session.State < client.Active && s.client.Game.Intermission == 0
}

/**************************** CENTER PRINTING ********************************/

func (s *Screen) drawCenterString() {
	var remaining int

	// the finale prints the characters one at a time
	if s.client.Game.Intermission != 0 {
		remaining = int(float64(printSpeed.Float()) * (s.client.Game.Time - float64(s.client.CenterTimeStart)))
	} else {
		remaining = 9999
	}

	s.eraseCenter = 0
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
	if s.client.CenterLines > s.eraseLines {
		s.eraseLines = s.client.CenterLines
	}

	s.client.CenterTimeOff = float32(float64(s.client.CenterTimeOff) - s.client.Session.FrameTime)

	if s.client.CenterTimeOff <= 0 && s.client.Game.Intermission == 0 {
		return
	}
	if input.KeyDest != input.DestGame {
		return
	}

	s.drawCenterString()
}

func (s *Screen) SCR_EraseCenterString() {
	if s.eraseCenter > s.renderer.NumPages {
		s.eraseCenter++
		s.eraseLines = 0
		return
	}
	s.eraseCenter++

	var y int
	if s.client.CenterLines <= 4 {
		y = int(float64(s.renderer.ConHeight) * 0.35)
	} else {
		y = 48
	}

	s.renderer.TileClear(0, y, int(s.renderer.ConWidth), min(8*s.eraseLines, int(s.renderer.ConHeight)-y-1))
}

/************************************ FOV ************************************/

func calcFOV(fov float32, fovX, fovY *float32, width, height float32) {
	var t, fovx, fovy float32

	if fov < 10 {
		fov = 10
	} else if fov > 140 {
		fov = 140
	}

	if width/4 < height/3 {
		fovx = fov
		t = float32(float64(width) / math.Tan(float64(fovx/360)*math.Pi))
		fovy = float32(math.Atan(float64(height/t)) * 360 / math.Pi)
	} else {
		fovx = fov
		t = float32(4.0 / math.Tan(float64(fovx/360)*math.Pi))
		fovy = float32(math.Atan(3.0/float64(t)) * 360 / math.Pi)
		t = float32(float64(height) / math.Tan(float64(fovy/360)*math.Pi))
		fovx = float32(math.Atan(float64(width/t)) * 360 / math.Pi)
	}

	if fovx < 10 || fovx > 140 {
		if fovx < 10 {
			fovx = 10
		} else if fovx > 140 {
			fovx = 140
		}

		t = float32(float64(width) / math.Tan(float64(fovx/360)*math.Pi))
		fovy = float32(math.Atan(float64(height/t)) * 360 / math.Pi)
	}

	if fovy < 10 || fovy > 140 {
		if fovy < 10 {
			fovy = 10
		} else if fovy > 140 {
			fovy = 140
		}

		t = float32(float64(height) / math.Tan(float64(fovy/360)*math.Pi))
		fovx = float32(math.Atan(float64(width/t)) * 360 / math.Pi)
	}

	if fovx < 1 || fovx > 179 || fovy < 1 || fovy > 179 {
		sys.Fatalf("CalcFov: Bad fov (%f, %f)", fovx, fovy)
	}

	*fovX = fovx
	*fovY = fovy
}

// Must be called whenever vid changes
func (s *Screen) calcView() {
	var size float32
	var h int
	full := false

	s.renderer.RecalcView = 0

	// force the status bar to redraw
	s.hud.Invalidate()

	// bound viewsize
	if client.ViewSize.Float() < 30 {
		client.ViewSize.Set("30")
	}
	if client.ViewSize.Float() > 120 {
		client.ViewSize.Set("120")
	}

	// bound field of view
	if client.FOV.Float() < 10 {
		client.FOV.Set("10")
	}
	if client.FOV.Float() > 140 {
		client.FOV.Set("140")
	}

	// intermission is always full screen
	if s.client.Game.Intermission != 0 {
		size = 120
	} else {
		size = client.ViewSize.Float()
	}

	if size >= 120 {
		s.hud.Lines = 0 // no status bar at all
	} else if size >= 110 {
		s.hud.Lines = 24 // no inventory
	} else {
		s.hud.Lines = 24 + 16 + 8
	}

	if client.ViewSize.Float() >= 100.0 {
		full = true
		size = 100.0
	} else {
		size = client.ViewSize.Float()
	}

	if s.client.Game.Intermission != 0 {
		full = true
		size = 100.0
		s.hud.Lines = 0
	}
	size = float32(float64(size) / 100.0)

	if client.StatusBar.Float() == 0 && full {
		h = int(s.renderer.ConHeight)
	} else {
		h = int(s.renderer.ConHeight) - s.hud.Lines
	}

	s.client.Scene.View.Rect.Width = int(float32(s.renderer.ConWidth) * size)
	if s.client.Scene.View.Rect.Width < 96 {
		size = float32(96.0 / float64(s.client.Scene.View.Rect.Width))
		s.client.Scene.View.Rect.Width = 96 // min for icons
	}

	s.client.Scene.View.Rect.Height = int(float32(s.renderer.ConHeight) * size)
	if client.StatusBar.Float() != 0 || !full {
		if s.client.Scene.View.Rect.Height > int(s.renderer.ConHeight)-s.hud.Lines {
			s.client.Scene.View.Rect.Height = int(s.renderer.ConHeight) - s.hud.Lines
		}
	} else if s.client.Scene.View.Rect.Height > int(s.renderer.ConHeight) {
		s.client.Scene.View.Rect.Height = int(s.renderer.ConHeight)
	}
	s.client.Scene.View.Rect.X = (int(s.renderer.ConWidth) - s.client.Scene.View.Rect.Width) / 2
	if full {
		s.client.Scene.View.Rect.Y = 0
	} else {
		s.client.Scene.View.Rect.Y = (h - s.client.Scene.View.Rect.Height) / 2
	}

	calcFOV(client.FOV.Float(), &s.client.Scene.View.FovX, &s.client.Scene.View.FovY, float32(s.client.Scene.View.Rect.Width), float32(s.client.Scene.View.Rect.Height))

	s.viewRect = s.client.Scene.View.Rect

	s.renderer.ViewRectChanged(s.viewRect)
}

// Keybinding command
func (s *Screen) sizeUpCommand() {
	client.ViewSize.SetFloat(client.ViewSize.Float() + 10)
	s.renderer.RecalcView = 1
}

// Keybinding command
func (s *Screen) sizeDownCommand() {
	client.ViewSize.SetFloat(client.ViewSize.Float() - 10)
	s.renderer.RecalcView = 1
}

/********************************** ELEMENTS **********************************/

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

// ELEMENT_X_COORD and ELEMENT_Y_COORD from cl_screen.c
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
		// abs() takes an int in C, so the difference is truncated first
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

func (s *Screen) drawLoading() {
	if !s.showLoading {
		return
	}

	if s.loadingPic == nil {
		s.loadingPic = s.renderer.LoadPicture("gfx/loading.lmp", render.DummyFallback)
	}

	s.renderer.DrawPicture(s.loadingPic, (int(s.renderer.ConWidth)-144)/2, (int(s.renderer.ConHeight)-48-24)/2, 144, 24)
}

func (s *Screen) SCR_BeginLoadingPlaque() {
	if s.client.Session.State != client.Active {
		return
	}

	if input.KeyDest == input.DestConsole {
		return
	}

	// redraw with no console and the loading plaque
	s.hud.Invalidate()
	s.showLoading = true
	s.Update()
	s.showLoading = false

	s.disabledForLoading = true
	s.disabledTime = float32(s.client.Session.RealTime)
}

func (s *Screen) SCR_EndLoadingPlaque() {
	if !s.disabledForLoading {
		return
	}

	s.disabledForLoading = false
}

/********************************** CONSOLE **********************************/

// HideConsole takes the console off the screen without the slide.
func (s *Screen) HideConsole() {
	s.consoleLines = 0
	s.consoleCurrent = 0
}

func (s *Screen) setUpConsole() {
	console.Resize(s.renderer.ConWidth)

	// decide on the height of the console
	if s.needConsoleBackground() {
		s.consoleLines = float32(s.renderer.ConHeight) // full screen
		s.consoleCurrent = s.consoleLines
	} else if input.KeyDest == input.DestConsole {
		s.consoleLines = float32(s.renderer.ConHeight) * consoleSize.Float()
		s.consoleLines = qtext.Bound(float32(30), s.consoleLines, float32(s.renderer.ConHeight))
	} else {
		s.consoleLines = 0 // none visible
	}

	if s.consoleLines < s.consoleCurrent {
		s.consoleCurrent = float32(float64(s.consoleCurrent) - float64(consoleSpeed.Float())*s.client.Session.TrueFrameTime*float64(s.renderer.ConHeight)/320)
		s.consoleCurrent = max(s.consoleCurrent, s.consoleLines)
	} else if s.consoleLines > s.consoleCurrent {
		s.consoleCurrent = float32(float64(s.consoleCurrent) + float64(consoleSpeed.Float())*s.client.Session.TrueFrameTime*float64(s.renderer.ConHeight)/320)
		s.consoleCurrent = min(s.consoleCurrent, s.consoleLines)
	}

	if s.clearConsole < s.renderer.NumPages {
		s.clearConsole++
		s.hud.Invalidate()
	} else {
		s.clearConsole++
		if s.clearNotify < s.renderer.NumPages {
			s.clearNotify++
		} else {
			s.clearNotify++
			s.clearNotifyLines = 0
		}
	}
}

func (s *Screen) drawDownload(vislines uint) {
	var dlbar []byte
	var dotlength, barlength int

	linewidth := int(s.renderer.ConWidth>>3) - 2

	// draw the download bar
	// figure out width
	text := s.client.Session.DownloadName
	if slash := strings.LastIndexByte(text, '/'); slash >= 0 {
		text = text[slash+1:]
	}

	x := linewidth - ((linewidth * 7) / 40)
	i := linewidth / 3

	if x-i < 20 {
		return
	}

	textlength := len(text)

	if len(text) > i {
		barlength = x - i - 20
		dotlength = 3
		textlength = i
	} else {
		barlength = x - len(text) - 17
		dotlength = 0
	}

	if textlength+dotlength+2+1+barlength+1+14+1 > 1024 {
		return
	}

	dlbar = append(dlbar, text[:textlength]...)
	if dotlength != 0 {
		dlbar = append(dlbar, "..."...)
	}

	dlbar = append(dlbar, ": \x80"...)

	// where's the dot go?
	n := barlength * s.client.Session.DownloadPercent / 100

	for j := 0; j < barlength; j++ {
		if j == n {
			dlbar = append(dlbar, '\x83')
		} else {
			dlbar = append(dlbar, '\x81')
		}
	}
	dlbar = append(dlbar, '\x82')

	if s.client.Session.Extensions&protocol.FTEXChunkedDownloads != 0 {
		dlbar = append(dlbar, fmt.Sprintf(" %4d KB/s", s.client.Session.DownloadRate)...)
	} else {
		dlbar = append(dlbar, fmt.Sprintf(" %02d%%\x87", s.client.Session.DownloadPercent)...)
	}

	// draw it
	s.renderer.DrawString(8, int(vislines)-22+8, string(dlbar))
}

func (s *Screen) drawMessageMode(y uint) {
	var skip int

	s.clearNotify = 0

	if s.chatTeam {
		s.renderer.DrawString(8, int(y), "say_team:")
		skip = 11
	} else {
		s.renderer.DrawString(8, int(y), "say:")
		skip = 5
	}

	// FIXME: clean this up
	temp := []byte(qtext.CString(s.chatBuffer[:]))

	// add the cursor frame
	if int(sys.CurTime*float64(chatCursorSpeed))&1 != 0 {
		if s.chatPos == len(temp) {
			temp = append(temp, 0)
		}
		temp[s.chatPos] = 11
	}
	text := string(temp)

	// prestep if horizontally scrolling
	if s.chatPos+skip >= int(s.renderer.ConWidth>>3) {
		text = text[min(1+s.chatPos+skip-int(s.renderer.ConWidth>>3), len(text)):]
	}

	length := len(text)
	if length+skip > int(s.renderer.ConWidth>>3) {
		length = int(s.renderer.ConWidth>>3) - skip
	}

	if length > 0 {
		s.renderer.DrawStringLen(skip<<3, int(y), text, length)
	}
}

func (s *Screen) drawConsole() {
	if s.consoleCurrent != 0 {
		s.drawConsoleLines(int(s.consoleCurrent))
		s.clearConsole = 0

		if s.client.Session.Download != nil {
			s.drawDownload(uint(s.consoleCurrent))
		}
	} else {
		if input.KeyDest == input.DestGame || input.KeyDest == input.DestMessage {
			lines := uint(s.drawNotify()) // only draw notify in game

			if input.KeyDest == input.DestMessage {
				s.drawMessageMode(lines * 8)
				lines++
			}

			if lines != 0 {
				s.clearNotify = 0

				if lines > s.clearNotifyLines {
					s.clearNotifyLines = lines
				}
			}
		}
	}
}

func (s *Screen) beginChat(teamChat bool) {
	if s.client.Session.State != client.Active {
		return
	}

	s.chatTeam = teamChat
	input.KeyDest = input.DestMessage
	s.chatBuffer[0] = 0
	s.chatPos = 0
}

func (s *Screen) messageModeCommand() {
	s.beginChat(false)
}

func (s *Screen) messageMode2Command() {
	s.beginChat(true)
}

/*********************************** AUTOID ***********************************/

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

/********************************* TILE CLEAR *********************************/

func (s *Screen) tileClear() {
	if s.client.Session.State != client.Active && s.client.Game.Intermission != 0 {
		s.renderer.TileClear(0, 0, int(s.renderer.ConWidth), int(s.renderer.ConHeight))
		return
	}

	if s.client.Scene.View.Rect.X > 0 {
		// left
		s.renderer.TileClear(0, 0, s.client.Scene.View.Rect.X, int(s.renderer.ConHeight)-s.hud.Lines)
		// right
		s.renderer.TileClear(s.client.Scene.View.Rect.X+s.client.Scene.View.Rect.Width, 0,
			int(s.renderer.ConWidth)-(s.client.Scene.View.Rect.X+s.client.Scene.View.Rect.Width), int(s.renderer.ConHeight)-s.hud.Lines)
	}
	if s.client.Scene.View.Rect.Y > 0 {
		// top
		s.renderer.TileClear(s.client.Scene.View.Rect.X, 0, s.client.Scene.View.Rect.Width, s.client.Scene.View.Rect.Y)
	}
	if s.client.Scene.View.Rect.Y+s.client.Scene.View.Rect.Height < int(s.renderer.ConHeight)-s.hud.Lines {
		// bottom
		s.renderer.TileClear(s.client.Scene.View.Rect.X,
			s.client.Scene.View.Rect.Y+s.client.Scene.View.Rect.Height,
			s.client.Scene.View.Rect.Width,
			int(s.renderer.ConHeight)-s.hud.Lines-(s.client.Scene.View.Rect.Height+s.client.Scene.View.Rect.Y))
	}
}

func (s *Screen) drawElements() {
	if s.showLoading {
		s.drawLoading()
		s.hud.Draw()
	} else {
		if s.client.Game.Intermission == 1 {
			s.hud.DrawIntermission()
			console.ClearNotify()
		} else if s.client.Game.Intermission == 2 {
			s.hud.DrawFinale()
			s.checkDrawCenterString()
			console.ClearNotify()
		}

		if s.client.Session.State == client.Active {
			s.drawRAM()
			s.drawNet()
			s.drawTurtle()
			s.drawPause()
			s.drawAutoID()
			if s.client.Game.Intermission == 0 {
				if input.KeyDest != input.DestMenu {
					s.renderer.DrawCrosshair()
				}
				s.checkDrawCenterString()
				s.drawSpeed()
				s.drawClock()
				s.drawGameClock()
				s.drawDemoClock()
				s.drawFPS()
				s.drawFrameStdDev()
				s.hud.Draw()
			}
		}

		if s.client.AutoShotCountdown == 0 {
			s.drawConsole()
			s.drawMenu()
		}
	}
}

// drawMenu draws the menu over the console background while no game is
// up, and over the dimmed view otherwise.
func (s *Screen) drawMenu() {
	if !s.menu.Visible() {
		return
	}

	if s.needConsoleBackground() {
		s.renderer.DrawConsoleBackground(int(s.consoleCurrent), true)
	} else if s.renderer.FadeScreen() {
		s.hud.Invalidate()
	}

	s.menu.Draw()
}

/******************************* UPDATE SCREEN *******************************/

// This is called every frame, and can also be called explicitly to flush text
// to the screen. It reports whether the frame went to the device.
func (s *Screen) Update() bool {
	if !s.initialized {
		return false // not initialized yet
	}

	if s.skipUpdate || s.blockDrawing {
		return false
	}

	if s.disabledForLoading {
		if s.client.Session.RealTime-float64(s.disabledTime) > 20 {
			s.disabledForLoading = false
		} else {
			return false
		}
	}

	s.renderer.NumPages = 2 + int(tripleBuffer.Float())

	s.renderer.CheckResize()

	// check for vid changes
	if s.oldFOV != client.FOV.Float() {
		s.oldFOV = client.FOV.Float()
		s.renderer.RecalcView = 1
	}

	if s.oldViewSize != client.ViewSize.Float() {
		s.oldViewSize = client.ViewSize.Float()
		s.renderer.RecalcView = 1
	}

	if s.oldStatusBar != client.StatusBar.Float() {
		s.oldStatusBar = client.StatusBar.Float()
		s.renderer.RecalcView = 1
	}

	if s.renderer.RecalcView != 0 {
		s.calcView()
	}

	if client.Contrast.Float() > 1 || render.ClearFrame.Float() != 0 {
		s.hud.Invalidate()
	}

	// do 3D refresh drawing, and then update the screen
	s.renderer.BeginFrame()

	s.setUpConsole()

	s.client.RenderView()

	s.setupAutoID()

	// draw any areas not covered by the refresh
	s.tileClear()

	if render.NetGraph.Float() != 0 {
		lost := s.client.CalcNet()
		s.renderer.DrawNetGraph(&s.client.PacketLatency, s.client.Session.NetChan.OutgoingSequence, lost, int(s.renderer.ConHeight)-s.hud.Lines)
	}

	s.drawElements()

	s.browser.Frame(s.client.Session.RealTime)

	s.checkAutoScreenshot()

	s.renderer.SetPost(client.Gamma.Float(), client.Contrast.Float(), s.client.Blend[:])

	return s.renderer.EndFrame(nil)
}

func (s *Screen) TimeRefresh() {
	if s.client.Session.State != client.Active {
		return
	}

	if !(s.client.Game.Spectator != 0 || s.client.Session.DemoPlayback || s.client.Game.Standby) && !s.client.AllowTimeRefresh() {
		console.Printf("Timerefresh's disabled during match\n")
		return
	}

	start := float32(sys.Seconds())
	for i := 0; i < 128; i++ {
		s.client.Scene.View.Angles[1] = float32(float64(i) * (360.0 / 128.0))
		s.Update()
	}

	stop := float32(sys.Seconds())
	time := stop - start
	console.Printf("%f seconds (%f fps)\n", time, 128/time)
}

func (s *Screen) SCR_UpdateWholeScreen() {
	s.Update()
}

/******************************** SCREENSHOTS ********************************/

type imageFormat int

const (
	imagePCX imageFormat = iota
	imageTGA
	imageJPEG
	imagePNG
)

func screenshotExt(format imageFormat) string {
	switch format {
	case imagePCX:
		return ".pcx"
	case imageTGA:
		return ".tga"
	case imageJPEG:
		return ".jpg"
	case imagePNG:
		return ".png"
	}
	sys.Fatalf("SShot_ExtForFormat: unknown format")
	return "err"
}

// JPEG is not supported (USE_JPEG=0), so it never matches here
func screenshotFormatForName(name string) imageFormat {
	ext := qtext.Ext(name)

	if qtext.CompareFold(ext, "tga") == 0 {
		return imageTGA
	} else if qtext.CompareFold(ext, "png") == 0 {
		return imagePNG
	} else if qtext.CompareFold(screenshotFormat.String(), "tga") == 0 {
		return imageTGA
	} else if qtext.CompareFold(screenshotFormat.String(), "png") == 0 {
		return imagePNG
	}
	return imagePNG
}

func (s *Screen) Screenshot(name string) int {
	success := client.ShotFailed

	if qtext.At(name, 0) == '/' {
		name = name[1:]
	}
	format := screenshotFormatForName(name)
	name = qtext.ForceExt(name, screenshotExt(format))
	buffersize := s.renderer.FrameWidth * s.renderer.FrameHeight * 3

	buffer := make([]byte, buffersize)

	s.renderer.ReadPixels(buffer, uint32(s.renderer.FrameWidth), uint32(s.renderer.FrameHeight))

	if format == imagePNG {
		s.client.ApplyPost(buffer)
		if image.WritePNG(name, int(pngCompressionLevel.Float()), buffer, s.renderer.FrameWidth, s.renderer.FrameHeight) {
			success = client.ShotSuccess
		} else {
			success = client.ShotFailed
		}
	}

	if format == imageTGA {
		// swap rgb to bgr
		for i := 0; i < buffersize; i += 3 {
			buffer[i], buffer[i+2] = buffer[i+2], buffer[i]
		}
		s.client.ApplyPost(buffer)
		if image.WriteTGA(name, buffer, s.renderer.FrameWidth, s.renderer.FrameHeight) {
			success = client.ShotSuccess
		} else {
			success = client.ShotFailed
		}
	}

	return success
}

func (s *Screen) screenshotCommand() {
	var name, ext string

	shotDir := screenshotDir.String()
	if shotDir == "" {
		shotDir = s.client.Session.GameDirFile
	}

	if qtext.Argc() == 2 {
		name = qtext.Truncate(qtext.Argv(1), qtext.MaxOSPath)
	} else if qtext.Argc() == 1 {
		// find a file name to save it to

		if qtext.CompareFold(screenshotFormat.String(), "tga") == 0 {
			ext = "tga"
		}

		if qtext.CompareFold(screenshotFormat.String(), "png") == 0 {
			ext = "png"
		}
		if ext == "" {
			ext = defaultScreenshotFormat
		}

		i := 0
		for i = 0; i < 999; i++ {
			name = fmt.Sprintf("classicq%03d.%s", i, ext)
			f, err := os.Open(fmt.Sprintf("%s/%s/%s", fs.BaseDir, shotDir, name))
			if err != nil {
				break // file doesn't exist
			}
			f.Close()
		}
		if i == 1000 {
			console.Printf("Error: Cannot create more than 1000 screenshots\n")
			return
		}
	} else {
		console.Printf("Usage: %s [filename]\n", qtext.Argv(0))
		return
	}

	filename := name
	for len(filename) > 0 && (filename[0] == '/' || filename[0] == '\\') {
		filename = filename[1:]
	}

	success := s.Screenshot(fmt.Sprintf("%s/%s", shotDir, filename))
	if success != client.ShotFailedQuiet {
		verb := "Couldn't write"
		if success == client.ShotSuccess {
			verb = "Wrote"
		}
		console.Printf("%s %s\n", verb, name)
	}
}

func (s *Screen) checkAutoScreenshot() {
	exts := []string{"pcx", "tga", "png", "jpg"}

	if s.client.AutoShotCountdown == 0 {
		return
	}
	s.client.AutoShotCountdown--
	if s.client.AutoShotCountdown != 0 {
		return
	}

	if s.client.Game.Intermission == 0 {
		return
	}

	filename := s.client.AutoMatchName
	for len(filename) > 0 && (filename[0] == '/' || filename[0] == '\\') {
		filename = filename[1:]
	}

	shotDir := screenshotDir.String()
	if shotDir == "" {
		shotDir = s.client.Session.GameDirFile
	}
	ext := screenshotExt(screenshotFormatForName(filename))

	fullsavedname := fmt.Sprintf("%s/%s", shotDir, s.client.AutoMatchName)
	num := fs.NextFreeSuffix(fullsavedname, exts)
	if num == -1 {
		console.Printf("Error: no available filenames\n")
		return
	}

	savedname := qtext.Truncate(fmt.Sprintf("%s_%03d%s", s.client.AutoMatchName, num, ext), 2*qtext.MaxOSPath)
	fullsavedname = fmt.Sprintf("%s/%s", shotDir, savedname)

	if s.Screenshot(fullsavedname) == client.ShotSuccess {
		console.Printf("Match scoreboard saved to %s\n", savedname)
	}
}

/************************************ INIT ************************************/

func RegisterImage() {
	cvar.SetGroup(cvar.GroupScreenshots)

	cvar.Register(&pngCompressionLevel)

	cvar.ResetGroup()
}

func (s *Screen) Register() {
	cvar.SetGroup(cvar.GroupView)
	cvar.Register(&client.FOV)
	cvar.Register(&client.ViewSize)

	cvar.SetGroup(cvar.GroupConsole)
	cvar.Register(&consoleSize)
	cvar.Register(&consoleSpeed)
	cvar.Register(&printSpeed)

	cvar.SetGroup(cvar.GroupOpenGL)
	cvar.Register(&tripleBuffer)

	cvar.SetGroup(cvar.GroupScreen)
	cvar.Register(&showRAM)
	cvar.Register(&showTurtle)
	cvar.Register(&showPause)
	cvar.Register(&client.CenterTime)

	cvar.Register(&clockX)
	cvar.Register(&clockY)
	cvar.Register(&clock)

	cvar.Register(&gameClockX)
	cvar.Register(&gameClockY)
	cvar.Register(&gameClock)

	cvar.Register(&demoClockX)
	cvar.Register(&demoClockY)
	cvar.Register(&demoClock)

	cvar.Register(&showSpeed)
	cvar.Register(&showSpeedX)
	cvar.Register(&showSpeedY)

	cvar.Register(&showFPS)
	cvar.Register(&showFPSX)
	cvar.Register(&showFPSY)

	cvar.Register(&showFrameStdDev)
	cvar.Register(&showFrameStdDevX)
	cvar.Register(&showFrameStdDevY)

	cvar.Register(&autoID)
	cvar.Register(&render.ColoredText)

	cvar.SetGroup(cvar.GroupScreenshots)
	cvar.Register(&client.AllowSnap)
	cvar.Register(&screenshotFormat)
	cvar.Register(&screenshotDir)

	cvar.ResetGroup()

	cmd.AddCommand("screenshot", s.screenshotCommand)
	cmd.AddCommand("sizeup", s.sizeUpCommand)
	cmd.AddCommand("sizedown", s.sizeDownCommand)
	cmd.AddCommand("messagemode", s.messageModeCommand)
	cmd.AddCommand("messagemode2", s.messageMode2Command)
}

func (s *Screen) LoadPictures() {
	s.ramPic = s.renderer.LoadPicture("wad:ram", render.DummyFallback)
	s.netPic = s.renderer.LoadPicture("wad:net", render.DummyFallback)
	s.turtlePic = s.renderer.LoadPicture("wad:turtle", render.DummyFallback)

	s.initialized = true
}

func (s *Screen) FreePictures() {
	if s.pausePic != nil {
		s.renderer.FreePicture(s.pausePic)
		s.pausePic = nil
	}

	if s.loadingPic != nil {
		s.renderer.FreePicture(s.loadingPic)
		s.loadingPic = nil
	}

	s.renderer.FreePicture(s.turtlePic)
	s.renderer.FreePicture(s.netPic)
	s.renderer.FreePicture(s.ramPic)

	s.initialized = false
}
