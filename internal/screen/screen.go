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
	"math"

	"github.com/classicq/classicq/internal/browser"
	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/hud"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/menu"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/render"
	"github.com/classicq/classicq/internal/sys"
	"github.com/classicq/classicq/internal/window"
)

// Screen puts a frame together: the view with the status bar, the console
// and the menu on top. It also hands each key to the one that takes it.
type Screen struct {
	renderer *render.Renderer
	window   *window.Window
	client   *client.Client
	hud      *hud.HUD
	menu     *menu.Menu
	browser  *browser.Browser

	initialized  bool // ready to draw
	blockDrawing bool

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

	pausePic  *render.Picture
	netPic    *render.Picture
	turtlePic *render.Picture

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
	lineScroll   uint32 // first column of the edit line on the screen
	editIndex    int
	historyIndex int

	completionCommon    string
	completionCommonLen int
	completionLen       int

	chatTeam   bool
	chatBuffer [maxCommandLine]byte
	chatPos    int
}

// New returns a screen for the window w that draws the game of c through r,
// with h, m and b on top.
func New(r *render.Renderer, w *window.Window, c *client.Client, h *hud.HUD, m *menu.Menu, b *browser.Browser) *Screen {
	return &Screen{
		renderer:        r,
		window:          w,
		client:          c,
		hud:             h,
		menu:            m,
		browser:         b,
		cursorSpeed:     4,
		speedShown:      -1,
		speedLastPlayer: -1,
	}
}

var consoleSize = cvar.Var{Name: "scr_consize", Default: "0.6"}
var consoleSpeed = cvar.Var{Name: "scr_conspeed", Default: "999999999"}
var showRAM = cvar.Var{Name: "showram", Default: "1"}
var showTurtle = cvar.Var{Name: "showturtle", Default: "0"}
var showPause = cvar.Var{Name: "showpause", Default: "1"}
var printSpeed = cvar.Var{Name: "scr_printspeed", Default: "8"}

var tripleBuffer = cvar.Var{Name: "gl_triplebuffer", Default: "1", Flags: cvar.Archive}

// Register registers the variables and the commands of the screen.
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

// LoadPictures loads the pictures of the screen; nothing is drawn before
// it. The host calls it when the display opens.
func (s *Screen) LoadPictures() {
	s.netPic = s.renderer.LoadPicture("wad:net")
	s.turtlePic = s.renderer.LoadPicture("wad:turtle")

	s.initialized = true
}

// FreePictures frees what LoadPictures loaded and the pause picture.
func (s *Screen) FreePictures() {
	if s.pausePic != nil {
		s.renderer.FreePicture(s.pausePic)
		s.pausePic = nil
	}

	s.renderer.FreePicture(s.turtlePic)
	s.renderer.FreePicture(s.netPic)

	s.initialized = false
}

// Update draws a frame: the view, what goes over it, the console and the
// menu. It reports whether the frame went to the device.
func (s *Screen) Update() bool {
	if !s.initialized {
		return false // not initialized yet
	}

	if s.blockDrawing {
		return false
	}

	s.renderer.NumPages = 2 + int(tripleBuffer.Float())

	s.renderer.CheckResize()

	// a new view size, field of view or status bar setting moves the view
	if s.oldFOV != client.FOV.Float() {
		s.oldFOV = client.FOV.Float()
		s.renderer.RecalcView = true
	}

	if s.oldViewSize != client.ViewSize.Float() {
		s.oldViewSize = client.ViewSize.Float()
		s.renderer.RecalcView = true
	}

	if s.oldStatusBar != client.StatusBar.Float() {
		s.oldStatusBar = client.StatusBar.Float()
		s.renderer.RecalcView = true
	}

	if s.renderer.RecalcView {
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

	return s.renderer.EndFrame()
}

// TimeRefresh is the timerefresh command: it turns the view through a full
// circle and prints how fast the frames came.
func (s *Screen) TimeRefresh() {
	if s.client.Session.State != client.Active {
		return
	}

	if !(s.client.Game.Spectator != 0 || s.client.Session.DemoPlayback || s.client.Game.Standby) && !s.client.AllowTimeRefresh() {
		console.Printf("Timerefresh's disabled during match\n")
		return
	}

	start := float32(sys.Seconds())
	for i := range 128 {
		s.client.Scene.View.Angles[1] = float32(float64(i) * (360.0 / 128.0))
		s.Update()
	}

	stop := float32(sys.Seconds())
	time := stop - start
	console.Printf("%f seconds (%f fps)\n", time, 128/time)
}

func (s *Screen) drawElements() {
	if s.client.Game.Intermission == 1 {
		s.hud.DrawIntermission()
		console.ClearNotify()
	} else if s.client.Game.Intermission == 2 {
		s.hud.DrawFinale()
		s.checkDrawCenterString()
		console.ClearNotify()
	}

	if s.client.Session.State == client.Active {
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

// calcView lays out the view and the status bar for the size of the screen
// and the settings.
func (s *Screen) calcView() {
	var size float32
	var h int
	full := false

	s.renderer.RecalcView = false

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
		sys.Fatalf("screen: bad field of view (%f, %f)", fovx, fovy)
	}

	*fovX = fovx
	*fovY = fovy
}

func (s *Screen) sizeUpCommand() {
	client.ViewSize.SetFloat(client.ViewSize.Float() + 10)
	s.renderer.RecalcView = true
}

func (s *Screen) sizeDownCommand() {
	client.ViewSize.SetFloat(client.ViewSize.Float() - 10)
	s.renderer.RecalcView = true
}
