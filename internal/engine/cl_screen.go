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

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/image"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
	"github.com/classicq/classicq/internal/sys"
)

const DEFAULT_SSHOT_FORMAT = "png"

var scr_con_current float32
var scr_conlines float32 // lines of console to display

var scr_con_cursorspeed float32 = 4

var scr_clearnotifylines uint

var oldscreensize, oldfov, oldsbar float32
var scr_viewsize = cvar.Var{Name: "viewsize", Default: "100", Flags: cvar.Archive}
var scr_fov = cvar.Var{Name: "fov", Default: "115", Flags: cvar.Archive} // 10 - 140
var scr_consize = cvar.Var{Name: "scr_consize", Default: "0.6"}
var scr_conspeed = cvar.Var{Name: "scr_conspeed", Default: "999999999"}
var scr_centertime = cvar.Var{Name: "scr_centertime", Default: "2"}
var scr_showram = cvar.Var{Name: "showram", Default: "1"}
var scr_showturtle = cvar.Var{Name: "showturtle", Default: "0"}
var scr_showpause = cvar.Var{Name: "showpause", Default: "1"}
var scr_printspeed = cvar.Var{Name: "scr_printspeed", Default: "8"}
var scr_allowsnap = cvar.Var{Name: "scr_allowsnap", Default: "0", OnChange: OnChange_scr_allowsnap}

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

var scr_initialized bool // ready to draw

var pausepic *render.Picture
var loadingpic *render.Picture

var rampic *render.Picture
var netpic *render.Picture
var turtlepic *render.Picture

var clearconsole int
var clearnotify int

var scr_vrect render.Vrect_t

var scr_skipupdate bool

var scr_drawloading bool
var scr_disabled_for_loading bool
var scr_disabled_time float32

var block_drawing bool

var scr_autosshot_countdown int
var auto_matchname string

func SCR_NEED_CONSOLE_BACKGROUND() bool {
	return cls.state < ca_active && cl.intermission == 0
}

func OnChange_scr_allowsnap(v *cvar.Var, s string) bool {
	return cls.state >= ca_connected && cmd.CurrentBuffer == cmd.ServerBuffer
}

/**************************** CENTER PRINTING ********************************/

var scr_centerstring string
var scr_centertime_start float32 // for slow victory printing
var scr_centertime_off float32
var scr_center_lines int
var scr_erase_lines int
var scr_erase_center int

// Called for important messages that should stay in the center of the screen for a few moments
func SCR_CenterPrint(str string) {
	scr_centerstring = qtext.Truncate(str, 1024)
	scr_centertime_off = scr_centertime.Float()
	scr_centertime_start = float32(cl.time)

	// count the number of lines for centering
	scr_center_lines = 1
	for i := 0; i < len(str); i++ {
		if str[i] == '\n' {
			scr_center_lines++
		}
	}
}

func SCR_DrawCenterString() {
	var remaining int

	// the finale prints the characters one at a time
	if cl.intermission != 0 {
		remaining = int(float64(scr_printspeed.Float()) * (cl.time - float64(scr_centertime_start)))
	} else {
		remaining = 9999
	}

	scr_erase_center = 0
	start := scr_centerstring

	var y int
	if scr_center_lines <= 4 {
		y = int(float64(renderer.Vid.Conheight) * 0.35)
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

		x := (int(renderer.Vid.Conwidth) - l*8) / 2

		for j := 0; j < l; j, x = j+1, x+8 {
			renderer.Draw_Character(x, y, start[j])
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

func SCR_CheckDrawCenterString() {
	if scr_center_lines > scr_erase_lines {
		scr_erase_lines = scr_center_lines
	}

	scr_centertime_off = float32(float64(scr_centertime_off) - cls.frametime)

	if scr_centertime_off <= 0 && cl.intermission == 0 {
		return
	}
	if key_dest != key_game {
		return
	}

	SCR_DrawCenterString()
}

func SCR_EraseCenterString() {
	if scr_erase_center > renderer.Vid.Numpages {
		scr_erase_center++
		scr_erase_lines = 0
		return
	}
	scr_erase_center++

	var y int
	if scr_center_lines <= 4 {
		y = int(float64(renderer.Vid.Conheight) * 0.35)
	} else {
		y = 48
	}

	renderer.Draw_TileClear(0, y, int(renderer.Vid.Conwidth), min(8*scr_erase_lines, int(renderer.Vid.Conheight)-y-1))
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
func SCR_CalcRefdef() {
	var size float32
	var h int
	full := false

	renderer.Vid.Recalc_refdef = 0

	// force the status bar to redraw
	Sbar_Changed()

	// bound viewsize
	if scr_viewsize.Float() < 30 {
		scr_viewsize.Set("30")
	}
	if scr_viewsize.Float() > 120 {
		scr_viewsize.Set("120")
	}

	// bound field of view
	if scr_fov.Float() < 10 {
		scr_fov.Set("10")
	}
	if scr_fov.Float() > 140 {
		scr_fov.Set("140")
	}

	// intermission is always full screen
	if cl.intermission != 0 {
		size = 120
	} else {
		size = scr_viewsize.Float()
	}

	if size >= 120 {
		sb_lines = 0 // no status bar at all
	} else if size >= 110 {
		sb_lines = 24 // no inventory
	} else {
		sb_lines = 24 + 16 + 8
	}

	if scr_viewsize.Float() >= 100.0 {
		full = true
		size = 100.0
	} else {
		size = scr_viewsize.Float()
	}

	if cl.intermission != 0 {
		full = true
		size = 100.0
		sb_lines = 0
	}
	size = float32(float64(size) / 100.0)

	if cl_sbar.Float() == 0 && full {
		h = int(renderer.Vid.Conheight)
	} else {
		h = int(renderer.Vid.Conheight) - sb_lines
	}

	cl_scene.View.Vrect.Width = int(float32(renderer.Vid.Conwidth) * size)
	if cl_scene.View.Vrect.Width < 96 {
		size = float32(96.0 / float64(cl_scene.View.Vrect.Width))
		cl_scene.View.Vrect.Width = 96 // min for icons
	}

	cl_scene.View.Vrect.Height = int(float32(renderer.Vid.Conheight) * size)
	if cl_sbar.Float() != 0 || !full {
		if cl_scene.View.Vrect.Height > int(renderer.Vid.Conheight)-sb_lines {
			cl_scene.View.Vrect.Height = int(renderer.Vid.Conheight) - sb_lines
		}
	} else if cl_scene.View.Vrect.Height > int(renderer.Vid.Conheight) {
		cl_scene.View.Vrect.Height = int(renderer.Vid.Conheight)
	}
	cl_scene.View.Vrect.X = (int(renderer.Vid.Conwidth) - cl_scene.View.Vrect.Width) / 2
	if full {
		cl_scene.View.Vrect.Y = 0
	} else {
		cl_scene.View.Vrect.Y = (h - cl_scene.View.Vrect.Height) / 2
	}

	CalcFov(scr_fov.Float(), &cl_scene.View.Fov_x, &cl_scene.View.Fov_y, float32(cl_scene.View.Vrect.Width), float32(cl_scene.View.Vrect.Height))

	scr_vrect = cl_scene.View.Vrect

	renderer.Draw_SizeChanged(scr_vrect)
}

// Keybinding command
func SCR_SizeUp_f() {
	scr_viewsize.SetFloat(scr_viewsize.Float() + 10)
	renderer.Vid.Recalc_refdef = 1
}

// Keybinding command
func SCR_SizeDown_f() {
	scr_viewsize.SetFloat(scr_viewsize.Float() - 10)
	renderer.Vid.Recalc_refdef = 1
}

/********************************** ELEMENTS **********************************/

func SCR_DrawRam() {
	if scr_showram.Float() == 0 {
		return
	}

	if !renderer.R_cache_thrash {
		return
	}

	renderer.Draw_DrawPicture(rampic, scr_vrect.X+32, scr_vrect.Y, 32, 32)
}

var turtle_count int

func SCR_DrawTurtle() {
	if scr_showturtle.Float() == 0 {
		return
	}

	if cls.frametime < 0.1 {
		turtle_count = 0
		return
	}

	turtle_count++
	if turtle_count < 3 {
		return
	}

	renderer.Draw_DrawPicture(turtlepic, scr_vrect.X, scr_vrect.Y, 32, 32)
}

func SCR_DrawNet() {
	if cls.demoplayback {
		return
	}

	if cls.netqw == nil {
		return
	}

	if NetQW_GetTimeSinceLastPacketFromServer(cls.netqw) < 500000 {
		return
	}

	renderer.Draw_DrawPicture(netpic, scr_vrect.X+64, scr_vrect.Y, 32, 32)
}

// ELEMENT_X_COORD and ELEMENT_Y_COORD from cl_screen.c
func elementX(x *cvar.Var, str string) int {
	if x.Float() < 0 {
		return int(float32(int(renderer.Vid.Conwidth)-len(str)*8) + 8*x.Float())
	}
	return int(8 * x.Float())
}

func elementY(y *cvar.Var) int {
	if y.Float() < 0 {
		return int(float32(int(renderer.Vid.Conheight)-sb_lines) + 8*y.Float())
	}
	return int(8 * y.Float())
}

var (
	fps_lastfps        float32
	fps_lastframetime  float64
	fps_last_fps_count int
)

// The HUD draws these every frame while the values change once a second or
// less, so the text is kept, not formatted anew.
var (
	fps_text      string
	fps_textfps   float32
	fps_textmode  float32
	speed_text    [16]byte
	clock_text    string
	clock_textsec int64
)

func SCR_DrawFPS() {
	if show_fps.Float() == 0 {
		return
	}

	t := sys.Seconds()
	if t-fps_lastframetime >= 1.0 {
		fps_lastfps = float32(float64(fps_count-fps_last_fps_count) / (t - fps_lastframetime))
		fps_last_fps_count = fps_count
		fps_lastframetime = t
	}

	if fps_text == "" || fps_lastfps != fps_textfps || show_fps.Float() != fps_textmode {
		suffix := ""
		if show_fps.Float() == 2 {
			suffix = " FPS"
		}
		fps_text = fmt.Sprintf("%3.1f%s", float64(fps_lastfps)+0.05, suffix)
		fps_textfps, fps_textmode = fps_lastfps, show_fps.Float()
	}
	str := fps_text
	x := elementX(&show_fps_x, str)
	y := elementY(&show_fps_y)
	renderer.Draw_String(x, y, str)
}

var (
	stddev_lastframestddev float64
	stddev_framedevcum     float64
	stddev_lastframetime   float64
	stddev_last_fps_count  int
)

func SCR_DrawFrameStdDev() {
	if show_framestddev.Float() == 0 {
		return
	}

	stddev_framedevcum += (cls.framedev * 1000) * (cls.framedev * 1000)

	t := sys.Seconds()
	if t-stddev_lastframetime >= 1.0 {
		stddev_lastframestddev = math.Sqrt(stddev_framedevcum / float64(fps_count-stddev_last_fps_count))
		stddev_last_fps_count = fps_count
		stddev_framedevcum = 0
		stddev_lastframetime = t
	}

	suffix := ""
	if show_framestddev.Float() == 2 {
		suffix = " frame stddev"
	}
	str := fmt.Sprintf("%3.1f%s", stddev_lastframestddev, suffix)
	x := elementX(&show_framestddev_x, str)
	y := elementY(&show_framestddev_y)
	renderer.Draw_String(x, y, str)
}

var (
	speed_maxspeed      float32
	speed_display_speed float32 = -1
	speed_lastframetime float64
	speed_lastmynum     = -1
)

func SCR_DrawSpeed() {
	var vel qmath.Vec3
	var mynum int

	if show_speed.Float() == 0 {
		return
	}

	t := sys.Seconds()

	if cl.spectator == 0 {
		mynum = cl.playernum
	} else if mynum = Cam_TrackNum(); mynum == -1 {
		mynum = cl.playernum
	}

	if mynum != speed_lastmynum {
		speed_lastmynum = mynum
		speed_lastframetime = t
		speed_display_speed = -1
		speed_maxspeed = 0
	}

	if cl.spectator == 0 || cls.demoplayback || mynum == cl.playernum {
		vel = cl.simvel
	} else {
		vel = cl.frames[cl.validsequence&protocol.UpdateMask].playerstate[mynum].velocity
	}

	vel[2] = 0
	speed := vel.Length()

	speed_maxspeed = max(speed_maxspeed, speed)

	if speed_display_speed >= 0 {
		suffix := ""
		if show_speed.Float() == 2 {
			suffix = " SPD"
		}
		b := appendPadInt(speed_text[:0], int64(int(speed_display_speed)), 3)
		b = append(b, suffix...)
		str := unsafe.String(&b[0], len(b))
		x := elementX(&show_speed_x, str)
		y := elementY(&show_speed_y)
		renderer.Draw_String(x, y, str)
	}

	if t-speed_lastframetime >= 0.1 {
		speed_lastframetime = t
		speed_display_speed = speed_maxspeed
		speed_maxspeed = 0
	}
}

func SCR_DrawClock() {
	var str string

	if scr_clock.Float() == 0 {
		return
	}

	if scr_clock.Float() == 2 {
		now := time.Now()
		if s := now.Unix(); clock_text == "" || s != clock_textsec {
			clock_text = now.Format("15:04:05")
			clock_textsec = s
		}
		str = clock_text
	} else {
		var t float32
		if cl.servertime_works {
			t = float32(cl.servertime)
		} else {
			t = float32(cls.realtime)
		}
		str = qtext.HourString(int(t))
	}

	x := elementX(&scr_clock_x, str)
	y := elementY(&scr_clock_y)
	renderer.Draw_String(x, y, str)
}

func SCR_DrawGameClock() {
	var str, s string
	var timelimit float32

	if scr_gameclock.Float() == 0 {
		return
	}

	if scr_gameclock.Float() == 2 || scr_gameclock.Float() == 4 {
		timelimit = 60 * qtext.ParseFloat(protocol.InfoValue(cl.serverinfo, "timelimit"))
	} else {
		timelimit = 0
	}

	if cl.countdown || cl.standby {
		str = qtext.HourString(int(timelimit))
	} else {
		// abs() takes an int in C, so the difference is truncated first
		d := int(float64(timelimit) - cl.gametime)
		if d < 0 {
			d = -d
		}
		str = qtext.HourString(d)
	}

	if colon := strings.IndexByte(str, ':'); (scr_gameclock.Float() == 3 || scr_gameclock.Float() == 4) && colon >= 0 {
		s = str[colon+1:] // or just use SecondsToMinutesString() ...
	} else {
		s = str
	}

	x := elementX(&scr_gameclock_x, s)
	y := elementY(&scr_gameclock_y)
	renderer.Draw_String(x, y, s)
}

func SCR_DrawDemoClock() {
	var str string

	if !cls.demoplayback || scr_democlock.Float() == 0 {
		return
	}

	if scr_democlock.Float() == 2 {
		str = qtext.HourString(int(cls.demotime))
	} else {
		str = qtext.HourString(int(cls.demotime - demostarttime))
	}

	x := elementX(&scr_democlock_x, str)
	y := elementY(&scr_democlock_y)
	renderer.Draw_String(x, y, str)
}

func SCR_DrawPause() {
	if scr_showpause.Float() == 0 { // turn off for screenshots
		return
	}

	if cl.paused == 0 {
		return
	}

	if pausepic == nil {
		pausepic = renderer.Draw_LoadPicture("gfx/pause.lmp", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	}

	renderer.Draw_DrawPicture(pausepic, (int(renderer.Vid.Conwidth)-128)/2, (int(renderer.Vid.Conheight)-48-24)/2, 128, 24)
}

func SCR_DrawLoading() {
	if !scr_drawloading {
		return
	}

	if loadingpic == nil {
		loadingpic = renderer.Draw_LoadPicture("gfx/loading.lmp", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	}

	renderer.Draw_DrawPicture(loadingpic, (int(renderer.Vid.Conwidth)-144)/2, (int(renderer.Vid.Conheight)-48-24)/2, 144, 24)
}

func SCR_BeginLoadingPlaque() {
	if cls.state != ca_active {
		return
	}

	if key_dest == key_console {
		return
	}

	// redraw with no console and the loading plaque
	Sbar_Changed()
	scr_drawloading = true
	SCR_UpdateScreen()
	scr_drawloading = false

	scr_disabled_for_loading = true
	scr_disabled_time = float32(cls.realtime)
}

func SCR_EndLoadingPlaque() {
	if !scr_disabled_for_loading {
		return
	}

	scr_disabled_for_loading = false
}

/********************************** CONSOLE **********************************/

func SCR_SetUpToDrawConsole() {
	console.Resize(renderer.Vid.Conwidth)

	// decide on the height of the console
	if SCR_NEED_CONSOLE_BACKGROUND() {
		scr_conlines = float32(renderer.Vid.Conheight) // full screen
		scr_con_current = scr_conlines
	} else if key_dest == key_console {
		scr_conlines = float32(renderer.Vid.Conheight) * scr_consize.Float()
		scr_conlines = qtext.Bound(float32(30), scr_conlines, float32(renderer.Vid.Conheight))
	} else {
		scr_conlines = 0 // none visible
	}

	if scr_conlines < scr_con_current {
		scr_con_current = float32(float64(scr_con_current) - float64(scr_conspeed.Float())*cls.trueframetime*float64(renderer.Vid.Conheight)/320)
		scr_con_current = max(scr_con_current, scr_conlines)
	} else if scr_conlines > scr_con_current {
		scr_con_current = float32(float64(scr_con_current) + float64(scr_conspeed.Float())*cls.trueframetime*float64(renderer.Vid.Conheight)/320)
		scr_con_current = min(scr_con_current, scr_conlines)
	}

	if clearconsole < renderer.Vid.Numpages {
		clearconsole++
		Sbar_Changed()
	} else {
		clearconsole++
		if clearnotify < renderer.Vid.Numpages {
			clearnotify++
		} else {
			clearnotify++
			scr_clearnotifylines = 0
		}
	}
}

func SCR_DrawDownload(vislines uint) {
	var dlbar []byte
	var dotlength, barlength int

	linewidth := int(renderer.Vid.Conwidth>>3) - 2

	// draw the download bar
	// figure out width
	text := cls.downloadname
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
	n := barlength * cls.downloadpercent / 100

	for j := 0; j < barlength; j++ {
		if j == n {
			dlbar = append(dlbar, '\x83')
		} else {
			dlbar = append(dlbar, '\x81')
		}
	}
	dlbar = append(dlbar, '\x82')

	if cls.ftexsupported&protocol.FTEXChunkedDownloads != 0 {
		dlbar = append(dlbar, fmt.Sprintf(" %4d KB/s", cls.downloadrate)...)
	} else {
		dlbar = append(dlbar, fmt.Sprintf(" %02d%%\x87", cls.downloadpercent)...)
	}

	// draw it
	renderer.Draw_String(8, int(vislines)-22+8, string(dlbar))
}

func SCR_DrawMessageMode(y uint) {
	var skip int

	clearnotify = 0

	if chat_team {
		renderer.Draw_String(8, int(y), "say_team:")
		skip = 11
	} else {
		renderer.Draw_String(8, int(y), "say:")
		skip = 5
	}

	// FIXME: clean this up
	temp := []byte(qtext.CString(chat_buffer[:]))

	// add the cursor frame
	if int(sys.CurTime*float64(scr_con_cursorspeed))&1 != 0 {
		if chat_linepos == len(temp) {
			temp = append(temp, 0)
		}
		temp[chat_linepos] = 11
	}
	s := string(temp)

	// prestep if horizontally scrolling
	if chat_linepos+skip >= int(renderer.Vid.Conwidth>>3) {
		s = s[min(1+chat_linepos+skip-int(renderer.Vid.Conwidth>>3), len(s)):]
	}

	length := len(s)
	if length+skip > int(renderer.Vid.Conwidth>>3) {
		length = int(renderer.Vid.Conwidth>>3) - skip
	}

	if length > 0 {
		renderer.Draw_String_Length(skip<<3, int(y), s, length)
	}
}

func SCR_DrawConsole() {
	if scr_con_current != 0 {
		Con_DrawConsole(int(scr_con_current))
		clearconsole = 0

		if cls.download != nil {
			SCR_DrawDownload(uint(scr_con_current))
		}
	} else {
		if key_dest == key_game || key_dest == key_message {
			lines := uint(Con_DrawNotify()) // only draw notify in game

			if key_dest == key_message {
				SCR_DrawMessageMode(lines * 8)
				lines++
			}

			if lines != 0 {
				clearnotify = 0

				if lines > scr_clearnotifylines {
					scr_clearnotifylines = lines
				}
			}
		}
	}
}

func SCR_BeginChat(is_chat_team bool) {
	if cls.state != ca_active {
		return
	}

	chat_team = is_chat_team
	key_dest = key_message
	chat_buffer[0] = 0
	chat_linepos = 0
}

func Con_MessageMode_f() {
	SCR_BeginChat(false)
}

func Con_MessageMode2_f() {
	SCR_BeginChat(true)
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
	player *player_info_t
}

var autoids [protocol.MaxClients]autoid_player_t
var autoid_count int

func SCR_SetupAutoID() {
	var view [4]int
	var model, project [16]float32
	var winz float32
	var visitem item_vis_t
	tracknum := -1

	autoid_count = 0

	if scr_autoid.Float() == 0 {
		return
	}

	if cls.state != ca_active || cl.validsequence == 0 {
		return
	}

	if !cls.demoplayback && cl.spectator == 0 {
		return
	}

	if renderer.GPU_GetSceneMatrices(model[:], project[:], view[:]) == 0 {
		return
	}

	if cl.spectator != 0 {
		tracknum = Cam_TrackNum()
	}

	visitem.forward = renderer.Vpn
	visitem.right = renderer.Vright
	visitem.up = renderer.Vup
	visitem.vieworg = renderer.R_origin

	for j := 0; j < protocol.MaxClients; j++ {
		state := &cl.frames[cl.parsecount&protocol.UpdateMask].playerstate[j]
		info := &cl.players[j]

		if state.messagenum != cl.parsecount || j == cl.playernum || j == tracknum || info.spectator != 0 {
			continue
		}

		if (state.modelindex == cl_modelindices[mi_player] && ISDEAD(state.frame)) ||
			state.modelindex == cl_modelindices[mi_h_player] {
			continue
		}

		if renderer.R_CullSphere(state.origin, 0) {
			continue
		}

		visitem.entorg = state.origin
		visitem.entorg[2] += 27
		visitem.dir = qmath.Sub(visitem.entorg, visitem.vieworg)
		visitem.dist = qmath.Dot(&visitem.dir, &visitem.forward)
		visitem.radius = 25

		if !TP_IsItemVisible(&visitem) {
			continue
		}

		id := &autoids[autoid_count]
		id.player = info
		origin := state.origin
		if qglProject(origin[0], origin[1], origin[2]+28, model[:], project[:], view[:], &id.x, &id.y, &winz) != 0 {
			autoid_count++
		}
	}
}

func SCR_DrawAutoID() {
	if scr_autoid.Float() == 0 || (!cls.demoplayback && cl.spectator == 0) {
		return
	}

	for i := 0; i < autoid_count; i++ {
		x := int(autoids[i].x * float32(renderer.Vid.Conwidth) / float32(renderer.Glwidth))
		y := int((float32(renderer.Glheight) - autoids[i].y) * float32(renderer.Vid.Conheight) / float32(renderer.Glheight))
		renderer.Draw_String(x-len(autoids[i].player.name)*4, y-8, autoids[i].player.name)
	}
}

/********************************* TILE CLEAR *********************************/

func SCR_TileClear() {
	if cls.state != ca_active && cl.intermission != 0 {
		renderer.Draw_TileClear(0, 0, int(renderer.Vid.Conwidth), int(renderer.Vid.Conheight))
		return
	}

	if cl_scene.View.Vrect.X > 0 {
		// left
		renderer.Draw_TileClear(0, 0, cl_scene.View.Vrect.X, int(renderer.Vid.Conheight)-sb_lines)
		// right
		renderer.Draw_TileClear(cl_scene.View.Vrect.X+cl_scene.View.Vrect.Width, 0,
			int(renderer.Vid.Conwidth)-(cl_scene.View.Vrect.X+cl_scene.View.Vrect.Width), int(renderer.Vid.Conheight)-sb_lines)
	}
	if cl_scene.View.Vrect.Y > 0 {
		// top
		renderer.Draw_TileClear(cl_scene.View.Vrect.X, 0, cl_scene.View.Vrect.Width, cl_scene.View.Vrect.Y)
	}
	if cl_scene.View.Vrect.Y+cl_scene.View.Vrect.Height < int(renderer.Vid.Conheight)-sb_lines {
		// bottom
		renderer.Draw_TileClear(cl_scene.View.Vrect.X,
			cl_scene.View.Vrect.Y+cl_scene.View.Vrect.Height,
			cl_scene.View.Vrect.Width,
			int(renderer.Vid.Conheight)-sb_lines-(cl_scene.View.Vrect.Height+cl_scene.View.Vrect.Y))
	}
}

func SCR_DrawElements() {
	if scr_drawloading {
		SCR_DrawLoading()
		Sbar_Draw()
	} else {
		if cl.intermission == 1 {
			Sbar_IntermissionOverlay()
			console.ClearNotify()
		} else if cl.intermission == 2 {
			Sbar_FinaleOverlay()
			SCR_CheckDrawCenterString()
			console.ClearNotify()
		}

		if cls.state == ca_active {
			SCR_DrawRam()
			SCR_DrawNet()
			SCR_DrawTurtle()
			SCR_DrawPause()
			SCR_DrawAutoID()
			if cl.intermission == 0 {
				if key_dest != key_menu {
					renderer.Draw_Crosshair()
				}
				SCR_CheckDrawCenterString()
				SCR_DrawSpeed()
				SCR_DrawClock()
				SCR_DrawGameClock()
				SCR_DrawDemoClock()
				SCR_DrawFPS()
				SCR_DrawFrameStdDev()
				Sbar_Draw()
			}
		}

		if scr_autosshot_countdown == 0 {
			SCR_DrawConsole()
			M_Draw()
		}
	}
}

/******************************* UPDATE SCREEN *******************************/

// This is called every frame, and can also be called explicitly to flush text to the screen.
func SCR_UpdateScreen() {
	if !scr_initialized {
		return // not initialized yet
	}

	if scr_skipupdate || block_drawing {
		return
	}

	if scr_disabled_for_loading {
		if cls.realtime-float64(scr_disabled_time) > 20 {
			scr_disabled_for_loading = false
		} else {
			return
		}
	}

	renderer.Vid.Numpages = 2 + int(gl_triplebuffer.Float())

	renderer.VID_CheckResize()

	// check for vid changes
	if oldfov != scr_fov.Float() {
		oldfov = scr_fov.Float()
		renderer.Vid.Recalc_refdef = 1
	}

	if oldscreensize != scr_viewsize.Float() {
		oldscreensize = scr_viewsize.Float()
		renderer.Vid.Recalc_refdef = 1
	}

	if oldsbar != cl_sbar.Float() {
		oldsbar = cl_sbar.Float()
		renderer.Vid.Recalc_refdef = 1
	}

	if renderer.Vid.Recalc_refdef != 0 {
		SCR_CalcRefdef()
	}

	if (v_contrast.Float() > 1 && !renderer.VID_HWGammaSupported()) || render.Gl_clear.Float() != 0 {
		Sbar_Changed()
	}

	// do 3D refresh drawing, and then update the screen
	renderer.VID_BeginFrame()

	soft_gamma := V_SoftGammaActive() && render.R_FBO_Init(renderer.Glwidth, renderer.Glheight)
	if soft_gamma {
		render.R_FBO_Bind()
	}

	SCR_SetUpToDrawConsole()

	V_RenderView()

	SCR_SetupAutoID()

	render.R_Set2D()

	render.R_PolyBlend()

	// draw any areas not covered by the refresh
	SCR_TileClear()

	if render.R_netgraph.Float() != 0 {
		lost := CL_CalcNet()
		renderer.R_NetGraph(&packet_latency, cls.netchan.OutgoingSequence, lost, int(renderer.Vid.Conheight)-sb_lines)
	}

	SCR_DrawElements()

	SB_Frame()

	render.R_BrightenScreen()

	V_UpdatePalette(false)

	SCR_CheckAutoScreenshot()

	if soft_gamma {
		render.R_FBO_Unbind()
		renderer.R_PostProcess_Draw(render.R_FBO_GetColorTexture(), v_gamma.Float(), v_contrast.Float(), v_blend[:])
	}

	if renderer.VID_Update(nil) {
		SCR_AutoShot()
	}
}

var autoshot_frames int
var autoshot_shotframe = -1

// test hook: -autoshot [frame] screenshots at frame N (default 60), quits at N+10
func SCR_AutoShot() {
	if autoshot_shotframe == -1 {
		parm := sys.Param("-autoshot")
		autoshot_shotframe = 0
		if parm != 0 {
			autoshot_shotframe = 60
			if parm+1 < len(sys.Args()) && qtext.At(sys.Args()[parm+1], 0) != '-' && qtext.At(sys.Args()[parm+1], 0) != '+' {
				autoshot_shotframe = max(10, qtext.ParseInt(sys.Args()[parm+1]))
			}
		}
	}
	if autoshot_shotframe != 0 {
		autoshot_frames++
		// -testrestart exercises vid_restart mid-run
		if sys.Param("-testrestart") != 0 {
			if autoshot_frames == 150 {
				cmd.AddText("menu_video\n")
			}
			if autoshot_frames == 200 {
				cmd.AddText("vid_fullscreen 0\nvid_width 1280\nvid_height 720\nvid_restart\n")
			}
			if autoshot_frames == 300 {
				cmd.AddText("vid_fullscreen 1\nvid_mode \"\"\nvid_restart\n")
			}
			if autoshot_frames == 380 {
				cmd.AddText("vid_fullscreen 0\nvid_width 1600\nvid_height 900\nvid_restart\n")
			}
		}
		// -autoshotstep K: from shotframe on, screenshot every K frames until shotframe+10K
		if autoshot_frames >= autoshot_shotframe {
			step := 0
			if parm := sys.Param("-autoshotstep"); parm != 0 && parm+1 < len(sys.Args()) {
				step = max(1, qtext.ParseInt(sys.Args()[parm+1]))
			}
			if step != 0 {
				if (autoshot_frames-autoshot_shotframe)%step == 0 && autoshot_frames < autoshot_shotframe+10*step {
					cmd.AddText(fmt.Sprintf("screenshot autoshot_%d\n", autoshot_frames))
				}
				if autoshot_frames == autoshot_shotframe+10*step {
					Host_Quit()
				}
			} else {
				if autoshot_frames == autoshot_shotframe {
					cmd.AddText("screenshot autoshot\n")
				}
				if autoshot_frames == autoshot_shotframe+10 {
					Host_Quit()
				}
			}
		}
	}
}

func SCR_TimeRefresh_f() {
	if cls.state != ca_active {
		return
	}

	if !(cl.spectator != 0 || cls.demoplayback || cl.standby) && !Ruleset_AllowTimeRefresh() {
		console.Printf("Timerefresh's disabled during match\n")
		return
	}

	start := float32(sys.Seconds())
	for i := 0; i < 128; i++ {
		cl_scene.View.Viewangles[1] = float32(float64(i) * (360.0 / 128.0))
		SCR_UpdateScreen()
	}

	stop := float32(sys.Seconds())
	time := stop - start
	console.Printf("%f seconds (%f fps)\n", time, 128/time)
}

func SCR_UpdateWholeScreen() {
	SCR_UpdateScreen()
}

/******************************** SCREENSHOTS ********************************/

const (
	SSHOT_FAILED       = -1
	SSHOT_FAILED_QUIET = -2 // failed but don't print an error message
	SSHOT_SUCCESS      = 0
)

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

// CPU mirror of post-process shader for screenshots
func applySoftGammaToBuffer(buffer []byte, size int) {
	g := v_gamma.Float() * renderer.R_PostProcess_CrtGamma()
	ct := v_contrast.Float()
	ba := v_blend[3]
	br, bgv, bb := v_blend[0], v_blend[1], v_blend[2]

	powf := func(x, y float32) float32 { return float32(math.Pow(float64(x), float64(y))) }

	for i := 0; i < size; i += 3 {
		r := float32(buffer[i+0]) / 255.0
		gv := float32(buffer[i+1]) / 255.0
		b := float32(buffer[i+2]) / 255.0

		r = r*(1.0-ba) + br*ba
		gv = gv*(1.0-ba) + bgv*ba
		b = b*(1.0-ba) + bb*ba

		r = powf(max(r*ct, 0.0), g)
		gv = powf(max(gv*ct, 0.0), g)
		b = powf(max(b*ct, 0.0), g)

		if r > 1.0 {
			buffer[i+0] = 255
		} else {
			buffer[i+0] = byte(r * 255.0)
		}
		if gv > 1.0 {
			buffer[i+1] = 255
		} else {
			buffer[i+1] = byte(gv * 255.0)
		}
		if b > 1.0 {
			buffer[i+2] = 255
		} else {
			buffer[i+2] = byte(b * 255.0)
		}
	}
}

// applies hwgamma (or its soft-mode equivalent) to RGB data
func applyHWGamma(buffer []byte, size int) {
	if V_SoftGammaActive() {
		applySoftGammaToBuffer(buffer, size)
		return
	}

	if renderer.VID_HWGammaSupported() {
		for i := 0; i < size; i += 3 {
			buffer[i+0] = byte(ramps[0][buffer[i+0]] >> 8)
			buffer[i+1] = byte(ramps[1][buffer[i+1]] >> 8)
			buffer[i+2] = byte(ramps[2][buffer[i+2]] >> 8)
		}
	}
}

func SCR_Screenshot(name string) int {
	success := SSHOT_FAILED

	if qtext.At(name, 0) == '/' {
		name = name[1:]
	}
	format := SShot_FormatForName(name)
	name = qtext.ForceExt(name, SShot_ExtForFormat(format))
	buffersize := renderer.Glwidth * renderer.Glheight * 3

	buffer := make([]byte, buffersize)

	renderer.GPU_ReadPixels(buffer, uint32(renderer.Glwidth), uint32(renderer.Glheight))

	if format == IMAGE_PNG {
		applyHWGamma(buffer, buffersize)
		if image.WritePNG(name, int(image_png_compression_level.Float()), buffer, -renderer.Glwidth, renderer.Glheight) {
			success = SSHOT_SUCCESS
		} else {
			success = SSHOT_FAILED
		}
	}

	if format == IMAGE_TGA {
		// swap rgb to bgr
		for i := 0; i < buffersize; i += 3 {
			buffer[i], buffer[i+2] = buffer[i+2], buffer[i]
		}
		applyHWGamma(buffer, buffersize)
		if image.WriteTGA(name, buffer, renderer.Glwidth, renderer.Glheight) {
			success = SSHOT_SUCCESS
		} else {
			success = SSHOT_FAILED
		}
	}

	return success
}

func SCR_ScreenShot_f() {
	var name, ext string

	sshot_dir := scr_sshot_dir.String()
	if sshot_dir == "" {
		sshot_dir = cls.gamedirfile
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

	success := SCR_Screenshot(fmt.Sprintf("%s/%s", sshot_dir, filename))
	if success != SSHOT_FAILED_QUIET {
		verb := "Couldn't write"
		if success == SSHOT_SUCCESS {
			verb = "Wrote"
		}
		console.Printf("%s %s\n", verb, name)
	}
}

func SCR_RSShot_f() {
	success := SSHOT_FAILED

	if CL_IsUploading() {
		return // already one pending
	}

	if cls.state < ca_onserver {
		return // gotta be connected
	}

	if scr_allowsnap.Float() == 0 {
		cls.netchan.Message.WriteUint8(protocol.ClcStringCmd)
		cls.netchan.Message.Print("snap\n")
		console.Printf("Refusing remote screen shot request.\n")
		return
	}

	console.Printf("Remote screenshot requested.\n")

	filename := "classicq/temp/__rsshot__"

	width, height := 400, 300
	base := make([]byte, renderer.Glwidth*renderer.Glheight*3)
	pixels := make([]byte, width*height*3)

	renderer.GPU_ReadPixels(base, uint32(renderer.Glwidth), uint32(renderer.Glheight))
	image.Resample(base, renderer.Glwidth, renderer.Glheight, pixels, width, height, 3, false)
	if image.WritePNG(filename, int(image_png_compression_level.Float()), pixels, -width, height) {
		success = SSHOT_SUCCESS
	} else {
		success = SSHOT_FAILED
	}

	if success == SSHOT_SUCCESS {
		console.Printf("Sending screenshot to server...\n")
		CL_StartUpload(filename)
	}

	os.Remove(fmt.Sprintf("%s/%s", fs.BaseDir, filename))
}

func SCR_CheckAutoScreenshot() {
	exts := []string{"pcx", "tga", "png", "jpg"}

	if scr_autosshot_countdown == 0 {
		return
	}
	scr_autosshot_countdown--
	if scr_autosshot_countdown != 0 {
		return
	}

	if cl.intermission == 0 {
		return
	}

	filename := auto_matchname
	for len(filename) > 0 && (filename[0] == '/' || filename[0] == '\\') {
		filename = filename[1:]
	}

	sshot_dir := scr_sshot_dir.String()
	if sshot_dir == "" {
		sshot_dir = cls.gamedirfile
	}
	ext := SShot_ExtForFormat(SShot_FormatForName(filename))

	fullsavedname := fmt.Sprintf("%s/%s", sshot_dir, auto_matchname)
	num := fs.NextFreeSuffix(fullsavedname, exts)
	if num == -1 {
		console.Printf("Error: no available filenames\n")
		return
	}

	savedname := qtext.Truncate(fmt.Sprintf("%s_%03d%s", auto_matchname, num, ext), 2*qtext.MaxOSPath)
	fullsavedname = fmt.Sprintf("%s/%s", sshot_dir, savedname)

	if SCR_Screenshot(fullsavedname) == SSHOT_SUCCESS {
		console.Printf("Match scoreboard saved to %s\n", savedname)
	}
}

func SCR_AutoScreenshot(matchname string) {
	if cl.intermission == 1 {
		scr_autosshot_countdown = renderer.Vid.Numpages
		auto_matchname = qtext.Truncate(matchname, 2*qtext.MaxOSPath)
	}
}

/************************************ INIT ************************************/

func Image_CvarInit() {
	cvar.SetGroup(cvar.GroupScreenshots)

	cvar.Register(&image_png_compression_level)

	cvar.ResetGroup()
}

func SCR_CvarInit() {
	cvar.SetGroup(cvar.GroupView)
	cvar.Register(&scr_fov)
	cvar.Register(&scr_viewsize)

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
	cvar.Register(&scr_centertime)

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
	cvar.Register(&render.Scr_coloredText)

	cvar.SetGroup(cvar.GroupScreenshots)
	cvar.Register(&scr_allowsnap)
	cvar.Register(&scr_sshot_format)
	cvar.Register(&scr_sshot_dir)

	cvar.ResetGroup()

	cmd.AddCommand("screenshot", SCR_ScreenShot_f)
	cmd.AddCommand("sizeup", SCR_SizeUp_f)
	cmd.AddCommand("sizedown", SCR_SizeDown_f)
	cmd.AddCommand("messagemode", Con_MessageMode_f)
	cmd.AddCommand("messagemode2", Con_MessageMode2_f)
}

func SCR_Init() {
	rampic = renderer.Draw_LoadPicture("wad:ram", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	netpic = renderer.Draw_LoadPicture("wad:net", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	turtlepic = renderer.Draw_LoadPicture("wad:turtle", render.DRAW_LOADPICTURE_DUMMYFALLBACK)

	scr_initialized = true
}

func SCR_Shutdown() {
	if pausepic != nil {
		renderer.Draw_FreePicture(pausepic)
		pausepic = nil
	}

	if loadingpic != nil {
		renderer.Draw_FreePicture(loadingpic)
		loadingpic = nil
	}

	renderer.Draw_FreePicture(turtlepic)
	renderer.Draw_FreePicture(netpic)
	renderer.Draw_FreePicture(rampic)

	scr_initialized = false
}
