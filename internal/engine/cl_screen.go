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

package engine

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

const DEFAULT_SSHOT_FORMAT = "png"

// Screen puts a frame together: the view with the status bar, the console
// and the menu on top. It also hands each key to the one that takes it.
type Screen struct {
	renderer *render.Renderer
	client   *client.Client
	hud      *hud.HUD
	menu     *menu.Menu
	browser  *browser.Browser

	scr_initialized bool // ready to draw
	block_drawing   bool
	scr_skipupdate  bool

	scr_vrect     render.Rect
	oldscreensize float32
	oldfov        float32
	oldsbar       float32

	scr_con_current      float32
	scr_conlines         float32 // lines of console to display
	con_cursorspeed      float32
	clearconsole         int
	clearnotify          int
	scr_clearnotifylines uint

	scr_drawloading          bool
	scr_disabled_for_loading bool
	scr_disabled_time        float32

	scr_erase_lines  int
	scr_erase_center int

	pausepic   *render.Picture
	loadingpic *render.Picture
	rampic     *render.Picture
	netpic     *render.Picture
	turtlepic  *render.Picture

	turtle_count int

	fps_lastfps        float32
	fps_lastframetime  float64
	fps_last_fps_count int

	stddev_lastframestddev float64
	stddev_framedevcum     float64
	stddev_lastframetime   float64
	stddev_last_fps_count  int

	speed_maxspeed      float32
	speed_display_speed float32
	speed_lastframetime float64
	speed_lastmynum     int

	// Drawn every frame while the values change once a second or less, so the
	// text is kept, not formatted anew.
	fps_text      string
	fps_textfps   float32
	fps_textmode  float32
	speed_text    [16]byte
	clock_text    string
	clock_textsec int64

	autoids      [protocol.MaxClients]autoid_player_t
	autoid_count int

	consolekeys [256]bool // if true, can't be rebound while in console
	menubound   [256]bool // if true, can't be rebound while in menu

	key_lines    [32][MAXCMDLINE]byte
	key_linepos  int
	edit_line    int
	history_line int

	compl_common string
	compl_clen   int
	compl_len    int

	chat_team    bool
	chat_buffer  [MAXCMDLINE]byte
	chat_linepos int
}

// NewScreen returns a screen that draws the game of c through r, with hud,
// menu and b on top.
func NewScreen(r *render.Renderer, c *client.Client, h *hud.HUD, m *menu.Menu, b *browser.Browser) *Screen {
	return &Screen{
		renderer:            r,
		client:              c,
		hud:                 h,
		menu:                m,
		browser:             b,
		con_cursorspeed:     4,
		speed_display_speed: -1,
		speed_lastmynum:     -1,
	}
}

var scr_con_cursorspeed float32 = 4

var scr_consize = cvar.Var{Name: "scr_consize", Default: "0.6"}
var scr_conspeed = cvar.Var{Name: "scr_conspeed", Default: "999999999"}
var scr_showram = cvar.Var{Name: "showram", Default: "1"}
var scr_showturtle = cvar.Var{Name: "showturtle", Default: "0"}
var scr_showpause = cvar.Var{Name: "showpause", Default: "1"}
var scr_printspeed = cvar.Var{Name: "scr_printspeed", Default: "8"}

var scr_clock = cvar.Var{Name: "cl_clock", Default: "2"}
var scr_clock_x = cvar.Var{Name: "cl_clock_x", Default: "-1"}
var scr_clock_y = cvar.Var{Name: "cl_clock_y", Default: "0"}

var scr_gameclock = cvar.Var{Name: "cl_gameclock", Default: "3"}
var scr_gameclock_x = cvar.Var{Name: "cl_gameclock_x", Default: "0"}
var scr_gameclock_y = cvar.Var{Name: "cl_gameclock_y", Default: "-3"}

var scr_democlock = cvar.Var{Name: "cl_democlock", Default: "0"}
var scr_democlock_x = cvar.Var{Name: "cl_democlock_x", Default: "0"}
var scr_democlock_y = cvar.Var{Name: "cl_democlock_y", Default: "-2"}

var show_speed = cvar.Var{Name: "show_speed", Default: "1"}
var show_speed_x = cvar.Var{Name: "show_speed_x", Default: "-1"}
var show_speed_y = cvar.Var{Name: "show_speed_y", Default: "2"}

var show_fps = cvar.Var{Name: "show_fps", Default: "1"}
var show_fps_x = cvar.Var{Name: "show_fps_x", Default: "-1"}
var show_fps_y = cvar.Var{Name: "show_fps_y", Default: "1"}

var show_framestddev = cvar.Var{Name: "show_framestddev", Default: "0"}
var show_framestddev_x = cvar.Var{Name: "show_framestddev_x", Default: "-5"}
var show_framestddev_y = cvar.Var{Name: "show_framestddev_y", Default: "-2"}

var scr_sshot_format = cvar.Var{Name: "sshot_format", Default: DEFAULT_SSHOT_FORMAT}
var scr_sshot_dir = cvar.Var{Name: "sshot_dir", Default: ""}
var image_png_compression_level = cvar.Var{Name: "image_png_compression_level", Default: "1"}

var gl_triplebuffer = cvar.Var{Name: "gl_triplebuffer", Default: "1", Flags: cvar.Archive}

var scr_autoid = cvar.Var{Name: "scr_autoid", Default: "0"}

func (s *Screen) SCR_NEED_CONSOLE_BACKGROUND() bool {
	return s.client.Session.State < client.Active && s.client.Game.Intermission == 0
}

/**************************** CENTER PRINTING ********************************/

func (s *Screen) SCR_DrawCenterString() {
	var remaining int

	// the finale prints the characters one at a time
	if s.client.Game.Intermission != 0 {
		remaining = int(float64(scr_printspeed.Float()) * (s.client.Game.Time - float64(s.client.CenterTimeStart)))
	} else {
		remaining = 9999
	}

	s.scr_erase_center = 0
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

func (s *Screen) SCR_CheckDrawCenterString() {
	if s.client.CenterLines > s.scr_erase_lines {
		s.scr_erase_lines = s.client.CenterLines
	}

	s.client.CenterTimeOff = float32(float64(s.client.CenterTimeOff) - s.client.Session.FrameTime)

	if s.client.CenterTimeOff <= 0 && s.client.Game.Intermission == 0 {
		return
	}
	if input.KeyDest != input.DestGame {
		return
	}

	s.SCR_DrawCenterString()
}

func (s *Screen) SCR_EraseCenterString() {
	if s.scr_erase_center > s.renderer.NumPages {
		s.scr_erase_center++
		s.scr_erase_lines = 0
		return
	}
	s.scr_erase_center++

	var y int
	if s.client.CenterLines <= 4 {
		y = int(float64(s.renderer.ConHeight) * 0.35)
	} else {
		y = 48
	}

	s.renderer.TileClear(0, y, int(s.renderer.ConWidth), min(8*s.scr_erase_lines, int(s.renderer.ConHeight)-y-1))
}

/************************************ FOV ************************************/

func CalcFov(fov float32, fov_x, fov_y *float32, width, height float32) {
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

	*fov_x = fovx
	*fov_y = fovy
}

// Must be called whenever vid changes
func (s *Screen) SCR_CalcRefdef() {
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

	CalcFov(client.FOV.Float(), &s.client.Scene.View.FovX, &s.client.Scene.View.FovY, float32(s.client.Scene.View.Rect.Width), float32(s.client.Scene.View.Rect.Height))

	s.scr_vrect = s.client.Scene.View.Rect

	s.renderer.ViewRectChanged(s.scr_vrect)
}

// Keybinding command
func (s *Screen) SCR_SizeUp_f() {
	client.ViewSize.SetFloat(client.ViewSize.Float() + 10)
	s.renderer.RecalcView = 1
}

// Keybinding command
func (s *Screen) SCR_SizeDown_f() {
	client.ViewSize.SetFloat(client.ViewSize.Float() - 10)
	s.renderer.RecalcView = 1
}

/********************************** ELEMENTS **********************************/

func (s *Screen) SCR_DrawRam() {
	if scr_showram.Float() == 0 {
		return
	}

	if !s.renderer.CacheThrash {
		return
	}

	s.renderer.DrawPicture(s.rampic, s.scr_vrect.X+32, s.scr_vrect.Y, 32, 32)
}

func (s *Screen) SCR_DrawTurtle() {
	if scr_showturtle.Float() == 0 {
		return
	}

	if s.client.Session.FrameTime < 0.1 {
		s.turtle_count = 0
		return
	}

	s.turtle_count++
	if s.turtle_count < 3 {
		return
	}

	s.renderer.DrawPicture(s.turtlepic, s.scr_vrect.X, s.scr_vrect.Y, 32, 32)
}

func (s *Screen) SCR_DrawNet() {
	if s.client.Session.DemoPlayback {
		return
	}

	if s.client.Session.Conn == nil {
		return
	}

	if s.client.Session.Conn.SinceLastServerPacket() < 500000 {
		return
	}

	s.renderer.DrawPicture(s.netpic, s.scr_vrect.X+64, s.scr_vrect.Y, 32, 32)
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

func (s *Screen) SCR_DrawFPS() {
	if show_fps.Float() == 0 {
		return
	}

	t := sys.Seconds()
	if t-s.fps_lastframetime >= 1.0 {
		s.fps_lastfps = float32(float64(s.client.FPSCount-s.fps_last_fps_count) / (t - s.fps_lastframetime))
		s.fps_last_fps_count = s.client.FPSCount
		s.fps_lastframetime = t
	}

	if s.fps_text == "" || s.fps_lastfps != s.fps_textfps || show_fps.Float() != s.fps_textmode {
		suffix := ""
		if show_fps.Float() == 2 {
			suffix = " FPS"
		}
		s.fps_text = fmt.Sprintf("%3.1f%s", float64(s.fps_lastfps)+0.05, suffix)
		s.fps_textfps, s.fps_textmode = s.fps_lastfps, show_fps.Float()
	}
	str := s.fps_text
	x := s.elementX(&show_fps_x, str)
	y := s.elementY(&show_fps_y)
	s.renderer.DrawString(x, y, str)
}

func (s *Screen) SCR_DrawFrameStdDev() {
	if show_framestddev.Float() == 0 {
		return
	}

	s.stddev_framedevcum += (s.client.Session.FrameDev * 1000) * (s.client.Session.FrameDev * 1000)

	t := sys.Seconds()
	if t-s.stddev_lastframetime >= 1.0 {
		s.stddev_lastframestddev = math.Sqrt(s.stddev_framedevcum / float64(s.client.FPSCount-s.stddev_last_fps_count))
		s.stddev_last_fps_count = s.client.FPSCount
		s.stddev_framedevcum = 0
		s.stddev_lastframetime = t
	}

	suffix := ""
	if show_framestddev.Float() == 2 {
		suffix = " frame stddev"
	}
	str := fmt.Sprintf("%3.1f%s", s.stddev_lastframestddev, suffix)
	x := s.elementX(&show_framestddev_x, str)
	y := s.elementY(&show_framestddev_y)
	s.renderer.DrawString(x, y, str)
}

func (s *Screen) SCR_DrawSpeed() {
	var vel qmath.Vec3
	var mynum int

	if show_speed.Float() == 0 {
		return
	}

	t := sys.Seconds()

	if s.client.Game.Spectator == 0 {
		mynum = s.client.Game.PlayerNum
	} else if mynum = s.client.TrackNum(); mynum == -1 {
		mynum = s.client.Game.PlayerNum
	}

	if mynum != s.speed_lastmynum {
		s.speed_lastmynum = mynum
		s.speed_lastframetime = t
		s.speed_display_speed = -1
		s.speed_maxspeed = 0
	}

	if s.client.Game.Spectator == 0 || s.client.Session.DemoPlayback || mynum == s.client.Game.PlayerNum {
		vel = s.client.Game.SimVelocity
	} else {
		vel = s.client.Game.Frames[s.client.Game.ValidSequence&protocol.UpdateMask].Players[mynum].Velocity
	}

	vel[2] = 0
	speed := vel.Length()

	s.speed_maxspeed = max(s.speed_maxspeed, speed)

	if s.speed_display_speed >= 0 {
		suffix := ""
		if show_speed.Float() == 2 {
			suffix = " SPD"
		}
		b := qtext.AppendPadInt(s.speed_text[:0], int64(int(s.speed_display_speed)), 3)
		b = append(b, suffix...)
		str := unsafe.String(&b[0], len(b))
		x := s.elementX(&show_speed_x, str)
		y := s.elementY(&show_speed_y)
		s.renderer.DrawString(x, y, str)
	}

	if t-s.speed_lastframetime >= 0.1 {
		s.speed_lastframetime = t
		s.speed_display_speed = s.speed_maxspeed
		s.speed_maxspeed = 0
	}
}

func (s *Screen) SCR_DrawClock() {
	var str string

	if scr_clock.Float() == 0 {
		return
	}

	if scr_clock.Float() == 2 {
		now := time.Now()
		if sec := now.Unix(); s.clock_text == "" || sec != s.clock_textsec {
			s.clock_text = now.Format("15:04:05")
			s.clock_textsec = sec
		}
		str = s.clock_text
	} else {
		var t float32
		if s.client.Game.ServerTimeWorks {
			t = float32(s.client.Game.ServerTime)
		} else {
			t = float32(s.client.Session.RealTime)
		}
		str = qtext.HourString(int(t))
	}

	x := s.elementX(&scr_clock_x, str)
	y := s.elementY(&scr_clock_y)
	s.renderer.DrawString(x, y, str)
}

func (s *Screen) SCR_DrawGameClock() {
	var str, text string
	var timelimit float32

	if scr_gameclock.Float() == 0 {
		return
	}

	if scr_gameclock.Float() == 2 || scr_gameclock.Float() == 4 {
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

	if colon := strings.IndexByte(str, ':'); (scr_gameclock.Float() == 3 || scr_gameclock.Float() == 4) && colon >= 0 {
		text = str[colon+1:] // or just use SecondsToMinutesString() ...
	} else {
		text = str
	}

	x := s.elementX(&scr_gameclock_x, text)
	y := s.elementY(&scr_gameclock_y)
	s.renderer.DrawString(x, y, text)
}

func (s *Screen) SCR_DrawDemoClock() {
	var str string

	if !s.client.Session.DemoPlayback || scr_democlock.Float() == 0 {
		return
	}

	if scr_democlock.Float() == 2 {
		str = qtext.HourString(int(s.client.Session.DemoTime))
	} else {
		str = qtext.HourString(int(s.client.Session.DemoTime - s.client.DemoStartTime))
	}

	x := s.elementX(&scr_democlock_x, str)
	y := s.elementY(&scr_democlock_y)
	s.renderer.DrawString(x, y, str)
}

func (s *Screen) SCR_DrawPause() {
	if scr_showpause.Float() == 0 { // turn off for screenshots
		return
	}

	if s.client.Game.Paused == 0 {
		return
	}

	if s.pausepic == nil {
		s.pausepic = s.renderer.LoadPicture("gfx/pause.lmp", render.DummyFallback)
	}

	s.renderer.DrawPicture(s.pausepic, (int(s.renderer.ConWidth)-128)/2, (int(s.renderer.ConHeight)-48-24)/2, 128, 24)
}

func (s *Screen) SCR_DrawLoading() {
	if !s.scr_drawloading {
		return
	}

	if s.loadingpic == nil {
		s.loadingpic = s.renderer.LoadPicture("gfx/loading.lmp", render.DummyFallback)
	}

	s.renderer.DrawPicture(s.loadingpic, (int(s.renderer.ConWidth)-144)/2, (int(s.renderer.ConHeight)-48-24)/2, 144, 24)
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
	s.scr_drawloading = true
	s.SCR_UpdateScreen()
	s.scr_drawloading = false

	s.scr_disabled_for_loading = true
	s.scr_disabled_time = float32(s.client.Session.RealTime)
}

func (s *Screen) SCR_EndLoadingPlaque() {
	if !s.scr_disabled_for_loading {
		return
	}

	s.scr_disabled_for_loading = false
}

/********************************** CONSOLE **********************************/

// SCR_HideConsole takes the console off the screen without the slide.
func (s *Screen) SCR_HideConsole() {
	s.scr_conlines = 0
	s.scr_con_current = 0
}

func (s *Screen) SCR_SetUpToDrawConsole() {
	console.Resize(s.renderer.ConWidth)

	// decide on the height of the console
	if s.SCR_NEED_CONSOLE_BACKGROUND() {
		s.scr_conlines = float32(s.renderer.ConHeight) // full screen
		s.scr_con_current = s.scr_conlines
	} else if input.KeyDest == input.DestConsole {
		s.scr_conlines = float32(s.renderer.ConHeight) * scr_consize.Float()
		s.scr_conlines = qtext.Bound(float32(30), s.scr_conlines, float32(s.renderer.ConHeight))
	} else {
		s.scr_conlines = 0 // none visible
	}

	if s.scr_conlines < s.scr_con_current {
		s.scr_con_current = float32(float64(s.scr_con_current) - float64(scr_conspeed.Float())*s.client.Session.TrueFrameTime*float64(s.renderer.ConHeight)/320)
		s.scr_con_current = max(s.scr_con_current, s.scr_conlines)
	} else if s.scr_conlines > s.scr_con_current {
		s.scr_con_current = float32(float64(s.scr_con_current) + float64(scr_conspeed.Float())*s.client.Session.TrueFrameTime*float64(s.renderer.ConHeight)/320)
		s.scr_con_current = min(s.scr_con_current, s.scr_conlines)
	}

	if s.clearconsole < s.renderer.NumPages {
		s.clearconsole++
		s.hud.Invalidate()
	} else {
		s.clearconsole++
		if s.clearnotify < s.renderer.NumPages {
			s.clearnotify++
		} else {
			s.clearnotify++
			s.scr_clearnotifylines = 0
		}
	}
}

func (s *Screen) SCR_DrawDownload(vislines uint) {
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

func (s *Screen) SCR_DrawMessageMode(y uint) {
	var skip int

	s.clearnotify = 0

	if s.chat_team {
		s.renderer.DrawString(8, int(y), "say_team:")
		skip = 11
	} else {
		s.renderer.DrawString(8, int(y), "say:")
		skip = 5
	}

	// FIXME: clean this up
	temp := []byte(qtext.CString(s.chat_buffer[:]))

	// add the cursor frame
	if int(sys.CurTime*float64(scr_con_cursorspeed))&1 != 0 {
		if s.chat_linepos == len(temp) {
			temp = append(temp, 0)
		}
		temp[s.chat_linepos] = 11
	}
	text := string(temp)

	// prestep if horizontally scrolling
	if s.chat_linepos+skip >= int(s.renderer.ConWidth>>3) {
		text = text[min(1+s.chat_linepos+skip-int(s.renderer.ConWidth>>3), len(text)):]
	}

	length := len(text)
	if length+skip > int(s.renderer.ConWidth>>3) {
		length = int(s.renderer.ConWidth>>3) - skip
	}

	if length > 0 {
		s.renderer.DrawStringLen(skip<<3, int(y), text, length)
	}
}

func (s *Screen) SCR_DrawConsole() {
	if s.scr_con_current != 0 {
		s.Con_DrawConsole(int(s.scr_con_current))
		s.clearconsole = 0

		if s.client.Session.Download != nil {
			s.SCR_DrawDownload(uint(s.scr_con_current))
		}
	} else {
		if input.KeyDest == input.DestGame || input.KeyDest == input.DestMessage {
			lines := uint(s.Con_DrawNotify()) // only draw notify in game

			if input.KeyDest == input.DestMessage {
				s.SCR_DrawMessageMode(lines * 8)
				lines++
			}

			if lines != 0 {
				s.clearnotify = 0

				if lines > s.scr_clearnotifylines {
					s.scr_clearnotifylines = lines
				}
			}
		}
	}
}

func (s *Screen) SCR_BeginChat(is_chat_team bool) {
	if s.client.Session.State != client.Active {
		return
	}

	s.chat_team = is_chat_team
	input.KeyDest = input.DestMessage
	s.chat_buffer[0] = 0
	s.chat_linepos = 0
}

func (s *Screen) Con_MessageMode_f() {
	s.SCR_BeginChat(false)
}

func (s *Screen) Con_MessageMode2_f() {
	s.SCR_BeginChat(true)
}

/*********************************** AUTOID ***********************************/

func qglProject(objx, objy, objz float32, model, proj []float32, view []int, winx, winy, winz *float32) int {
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

type autoid_player_t struct {
	x, y   float32
	player *client.Player
}

func (s *Screen) SCR_SetupAutoID() {
	var view [4]int
	var model, project [16]float32
	var winz float32
	var visitem client.ItemVis
	tracknum := -1

	s.autoid_count = 0

	if scr_autoid.Float() == 0 {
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

		id := &s.autoids[s.autoid_count]
		id.player = info
		origin := state.Origin
		if qglProject(origin[0], origin[1], origin[2]+28, model[:], project[:], view[:], &id.x, &id.y, &winz) != 0 {
			s.autoid_count++
		}
	}
}

func (s *Screen) SCR_DrawAutoID() {
	if scr_autoid.Float() == 0 || (!s.client.Session.DemoPlayback && s.client.Game.Spectator == 0) {
		return
	}

	for i := 0; i < s.autoid_count; i++ {
		x := int(s.autoids[i].x * float32(s.renderer.ConWidth) / float32(s.renderer.FrameWidth))
		y := int((float32(s.renderer.FrameHeight) - s.autoids[i].y) * float32(s.renderer.ConHeight) / float32(s.renderer.FrameHeight))
		s.renderer.DrawString(x-len(s.autoids[i].player.Name)*4, y-8, s.autoids[i].player.Name)
	}
}

/********************************* TILE CLEAR *********************************/

func (s *Screen) SCR_TileClear() {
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

func (s *Screen) SCR_DrawElements() {
	if s.scr_drawloading {
		s.SCR_DrawLoading()
		s.hud.Draw()
	} else {
		if s.client.Game.Intermission == 1 {
			s.hud.DrawIntermission()
			console.ClearNotify()
		} else if s.client.Game.Intermission == 2 {
			s.hud.DrawFinale()
			s.SCR_CheckDrawCenterString()
			console.ClearNotify()
		}

		if s.client.Session.State == client.Active {
			s.SCR_DrawRam()
			s.SCR_DrawNet()
			s.SCR_DrawTurtle()
			s.SCR_DrawPause()
			s.SCR_DrawAutoID()
			if s.client.Game.Intermission == 0 {
				if input.KeyDest != input.DestMenu {
					s.renderer.DrawCrosshair()
				}
				s.SCR_CheckDrawCenterString()
				s.SCR_DrawSpeed()
				s.SCR_DrawClock()
				s.SCR_DrawGameClock()
				s.SCR_DrawDemoClock()
				s.SCR_DrawFPS()
				s.SCR_DrawFrameStdDev()
				s.hud.Draw()
			}
		}

		if s.client.AutoShotCountdown == 0 {
			s.SCR_DrawConsole()
			s.SCR_DrawMenu()
		}
	}
}

// SCR_DrawMenu draws the menu over the console background while no game is
// up, and over the dimmed view otherwise.
func (s *Screen) SCR_DrawMenu() {
	if !s.menu.MenuVisible() {
		return
	}

	if s.SCR_NEED_CONSOLE_BACKGROUND() {
		s.renderer.DrawConsoleBackground(int(s.scr_con_current), true)
	} else if s.renderer.FadeScreen() {
		s.hud.Invalidate()
	}

	s.menu.M_Draw()
}

/******************************* UPDATE SCREEN *******************************/

// This is called every frame, and can also be called explicitly to flush text
// to the screen. It reports whether the frame went to the device.
func (s *Screen) SCR_UpdateScreen() bool {
	if !s.scr_initialized {
		return false // not initialized yet
	}

	if s.scr_skipupdate || s.block_drawing {
		return false
	}

	if s.scr_disabled_for_loading {
		if s.client.Session.RealTime-float64(s.scr_disabled_time) > 20 {
			s.scr_disabled_for_loading = false
		} else {
			return false
		}
	}

	s.renderer.NumPages = 2 + int(gl_triplebuffer.Float())

	s.renderer.CheckResize()

	// check for vid changes
	if s.oldfov != client.FOV.Float() {
		s.oldfov = client.FOV.Float()
		s.renderer.RecalcView = 1
	}

	if s.oldscreensize != client.ViewSize.Float() {
		s.oldscreensize = client.ViewSize.Float()
		s.renderer.RecalcView = 1
	}

	if s.oldsbar != client.StatusBar.Float() {
		s.oldsbar = client.StatusBar.Float()
		s.renderer.RecalcView = 1
	}

	if s.renderer.RecalcView != 0 {
		s.SCR_CalcRefdef()
	}

	if client.Contrast.Float() > 1 || render.ClearFrame.Float() != 0 {
		s.hud.Invalidate()
	}

	// do 3D refresh drawing, and then update the screen
	s.renderer.BeginFrame()

	s.SCR_SetUpToDrawConsole()

	s.client.RenderView()

	s.SCR_SetupAutoID()

	// draw any areas not covered by the refresh
	s.SCR_TileClear()

	if render.NetGraph.Float() != 0 {
		lost := s.client.CalcNet()
		s.renderer.DrawNetGraph(&s.client.PacketLatency, s.client.Session.NetChan.OutgoingSequence, lost, int(s.renderer.ConHeight)-s.hud.Lines)
	}

	s.SCR_DrawElements()

	s.browser.Frame(s.client.Session.RealTime)

	s.SCR_CheckAutoScreenshot()

	s.renderer.SetPost(client.Gamma.Float(), client.Contrast.Float(), s.client.Blend[:])

	return s.renderer.EndFrame(nil)
}

func (s *Screen) SCR_TimeRefresh_f() {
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
		s.SCR_UpdateScreen()
	}

	stop := float32(sys.Seconds())
	time := stop - start
	console.Printf("%f seconds (%f fps)\n", time, 128/time)
}

func (s *Screen) SCR_UpdateWholeScreen() {
	s.SCR_UpdateScreen()
}

/******************************** SCREENSHOTS ********************************/

type image_format_t int

const (
	IMAGE_PCX image_format_t = iota
	IMAGE_TGA
	IMAGE_JPEG
	IMAGE_PNG
)

func SShot_ExtForFormat(format image_format_t) string {
	switch format {
	case IMAGE_PCX:
		return ".pcx"
	case IMAGE_TGA:
		return ".tga"
	case IMAGE_JPEG:
		return ".jpg"
	case IMAGE_PNG:
		return ".png"
	}
	sys.Fatalf("SShot_ExtForFormat: unknown format")
	return "err"
}

// JPEG is not supported (USE_JPEG=0), so it never matches here
func SShot_FormatForName(name string) image_format_t {
	ext := qtext.Ext(name)

	if qtext.CompareFold(ext, "tga") == 0 {
		return IMAGE_TGA
	} else if qtext.CompareFold(ext, "png") == 0 {
		return IMAGE_PNG
	} else if qtext.CompareFold(scr_sshot_format.String(), "tga") == 0 {
		return IMAGE_TGA
	} else if qtext.CompareFold(scr_sshot_format.String(), "png") == 0 {
		return IMAGE_PNG
	}
	return IMAGE_PNG
}

func (s *Screen) SCR_Screenshot(name string) int {
	success := client.ShotFailed

	if qtext.At(name, 0) == '/' {
		name = name[1:]
	}
	format := SShot_FormatForName(name)
	name = qtext.ForceExt(name, SShot_ExtForFormat(format))
	buffersize := s.renderer.FrameWidth * s.renderer.FrameHeight * 3

	buffer := make([]byte, buffersize)

	s.renderer.ReadPixels(buffer, uint32(s.renderer.FrameWidth), uint32(s.renderer.FrameHeight))

	if format == IMAGE_PNG {
		s.client.ApplyPost(buffer)
		if image.WritePNG(name, int(image_png_compression_level.Float()), buffer, s.renderer.FrameWidth, s.renderer.FrameHeight) {
			success = client.ShotSuccess
		} else {
			success = client.ShotFailed
		}
	}

	if format == IMAGE_TGA {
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

func (s *Screen) SCR_ScreenShot_f() {
	var name, ext string

	sshot_dir := scr_sshot_dir.String()
	if sshot_dir == "" {
		sshot_dir = s.client.Session.GameDirFile
	}

	if qtext.Argc() == 2 {
		name = qtext.Truncate(qtext.Argv(1), qtext.MaxOSPath)
	} else if qtext.Argc() == 1 {
		// find a file name to save it to

		if qtext.CompareFold(scr_sshot_format.String(), "tga") == 0 {
			ext = "tga"
		}

		if qtext.CompareFold(scr_sshot_format.String(), "png") == 0 {
			ext = "png"
		}
		if ext == "" {
			ext = DEFAULT_SSHOT_FORMAT
		}

		i := 0
		for i = 0; i < 999; i++ {
			name = fmt.Sprintf("classicq%03d.%s", i, ext)
			f, err := os.Open(fmt.Sprintf("%s/%s/%s", fs.BaseDir, sshot_dir, name))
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

	success := s.SCR_Screenshot(fmt.Sprintf("%s/%s", sshot_dir, filename))
	if success != client.ShotFailedQuiet {
		verb := "Couldn't write"
		if success == client.ShotSuccess {
			verb = "Wrote"
		}
		console.Printf("%s %s\n", verb, name)
	}
}

func (s *Screen) SCR_CheckAutoScreenshot() {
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

	sshot_dir := scr_sshot_dir.String()
	if sshot_dir == "" {
		sshot_dir = s.client.Session.GameDirFile
	}
	ext := SShot_ExtForFormat(SShot_FormatForName(filename))

	fullsavedname := fmt.Sprintf("%s/%s", sshot_dir, s.client.AutoMatchName)
	num := fs.NextFreeSuffix(fullsavedname, exts)
	if num == -1 {
		console.Printf("Error: no available filenames\n")
		return
	}

	savedname := qtext.Truncate(fmt.Sprintf("%s_%03d%s", s.client.AutoMatchName, num, ext), 2*qtext.MaxOSPath)
	fullsavedname = fmt.Sprintf("%s/%s", sshot_dir, savedname)

	if s.SCR_Screenshot(fullsavedname) == client.ShotSuccess {
		console.Printf("Match scoreboard saved to %s\n", savedname)
	}
}

/************************************ INIT ************************************/

func Image_CvarInit() {
	cvar.SetGroup(cvar.GroupScreenshots)

	cvar.Register(&image_png_compression_level)

	cvar.ResetGroup()
}

func (s *Screen) SCR_CvarInit() {
	cvar.SetGroup(cvar.GroupView)
	cvar.Register(&client.FOV)
	cvar.Register(&client.ViewSize)

	cvar.SetGroup(cvar.GroupConsole)
	cvar.Register(&scr_consize)
	cvar.Register(&scr_conspeed)
	cvar.Register(&scr_printspeed)

	cvar.SetGroup(cvar.GroupOpenGL)
	cvar.Register(&gl_triplebuffer)

	cvar.SetGroup(cvar.GroupScreen)
	cvar.Register(&scr_showram)
	cvar.Register(&scr_showturtle)
	cvar.Register(&scr_showpause)
	cvar.Register(&client.CenterTime)

	cvar.Register(&scr_clock_x)
	cvar.Register(&scr_clock_y)
	cvar.Register(&scr_clock)

	cvar.Register(&scr_gameclock_x)
	cvar.Register(&scr_gameclock_y)
	cvar.Register(&scr_gameclock)

	cvar.Register(&scr_democlock_x)
	cvar.Register(&scr_democlock_y)
	cvar.Register(&scr_democlock)

	cvar.Register(&show_speed)
	cvar.Register(&show_speed_x)
	cvar.Register(&show_speed_y)

	cvar.Register(&show_fps)
	cvar.Register(&show_fps_x)
	cvar.Register(&show_fps_y)

	cvar.Register(&show_framestddev)
	cvar.Register(&show_framestddev_x)
	cvar.Register(&show_framestddev_y)

	cvar.Register(&scr_autoid)
	cvar.Register(&render.ColoredText)

	cvar.SetGroup(cvar.GroupScreenshots)
	cvar.Register(&client.AllowSnap)
	cvar.Register(&scr_sshot_format)
	cvar.Register(&scr_sshot_dir)

	cvar.ResetGroup()

	cmd.AddCommand("screenshot", s.SCR_ScreenShot_f)
	cmd.AddCommand("sizeup", s.SCR_SizeUp_f)
	cmd.AddCommand("sizedown", s.SCR_SizeDown_f)
	cmd.AddCommand("messagemode", s.Con_MessageMode_f)
	cmd.AddCommand("messagemode2", s.Con_MessageMode2_f)
}

func (s *Screen) SCR_Init() {
	s.rampic = s.renderer.LoadPicture("wad:ram", render.DummyFallback)
	s.netpic = s.renderer.LoadPicture("wad:net", render.DummyFallback)
	s.turtlepic = s.renderer.LoadPicture("wad:turtle", render.DummyFallback)

	s.scr_initialized = true
}

func (s *Screen) SCR_Shutdown() {
	if s.pausepic != nil {
		s.renderer.FreePicture(s.pausepic)
		s.pausepic = nil
	}

	if s.loadingpic != nil {
		s.renderer.FreePicture(s.loadingpic)
		s.loadingpic = nil
	}

	s.renderer.FreePicture(s.turtlepic)
	s.renderer.FreePicture(s.netpic)
	s.renderer.FreePicture(s.rampic)

	s.scr_initialized = false
}
