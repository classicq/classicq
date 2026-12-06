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
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

var glwidth, glheight int

const DEFAULT_SSHOT_FORMAT = "png"

var scr_con_current float32
var scr_conlines float32 // lines of console to display

var scr_con_cursorspeed float32 = 4

var scr_clearnotifylines uint

var oldscreensize, oldfov, oldsbar float32
var scr_viewsize = cvar.Cvar_t{Name: "viewsize", String: "100", Flags: cvar.CVAR_ARCHIVE}
var scr_fov = cvar.Cvar_t{Name: "fov", String: "115", Flags: cvar.CVAR_ARCHIVE} // 10 - 140
var scr_consize = cvar.Cvar_t{Name: "scr_consize", String: "0.6"}
var scr_conspeed = cvar.Cvar_t{Name: "scr_conspeed", String: "999999999"}
var scr_centertime = cvar.Cvar_t{Name: "scr_centertime", String: "2"}
var scr_showram = cvar.Cvar_t{Name: "showram", String: "1"}
var scr_showturtle = cvar.Cvar_t{Name: "showturtle", String: "0"}
var scr_showpause = cvar.Cvar_t{Name: "showpause", String: "1"}
var scr_printspeed = cvar.Cvar_t{Name: "scr_printspeed", String: "8"}
var scr_allowsnap = cvar.Cvar_t{Name: "scr_allowsnap", String: "0", OnChange: OnChange_scr_allowsnap}

var scr_clock = cvar.Cvar_t{Name: "cl_clock", String: "2"}
var scr_clock_x = cvar.Cvar_t{Name: "cl_clock_x", String: "-1"}
var scr_clock_y = cvar.Cvar_t{Name: "cl_clock_y", String: "0"}

var scr_gameclock = cvar.Cvar_t{Name: "cl_gameclock", String: "3"}
var scr_gameclock_x = cvar.Cvar_t{Name: "cl_gameclock_x", String: "0"}
var scr_gameclock_y = cvar.Cvar_t{Name: "cl_gameclock_y", String: "-3"}

var scr_democlock = cvar.Cvar_t{Name: "cl_democlock", String: "0"}
var scr_democlock_x = cvar.Cvar_t{Name: "cl_democlock_x", String: "0"}
var scr_democlock_y = cvar.Cvar_t{Name: "cl_democlock_y", String: "-2"}

var show_speed = cvar.Cvar_t{Name: "show_speed", String: "1"}
var show_speed_x = cvar.Cvar_t{Name: "show_speed_x", String: "-1"}
var show_speed_y = cvar.Cvar_t{Name: "show_speed_y", String: "2"}

var show_fps = cvar.Cvar_t{Name: "show_fps", String: "1"}
var show_fps_x = cvar.Cvar_t{Name: "show_fps_x", String: "-1"}
var show_fps_y = cvar.Cvar_t{Name: "show_fps_y", String: "1"}

var show_framestddev = cvar.Cvar_t{Name: "show_framestddev", String: "0"}
var show_framestddev_x = cvar.Cvar_t{Name: "show_framestddev_x", String: "-5"}
var show_framestddev_y = cvar.Cvar_t{Name: "show_framestddev_y", String: "-2"}

var scr_sshot_format = cvar.Cvar_t{Name: "sshot_format", String: DEFAULT_SSHOT_FORMAT}
var scr_sshot_dir = cvar.Cvar_t{Name: "sshot_dir", String: ""}

var gl_triplebuffer = cvar.Cvar_t{Name: "gl_triplebuffer", String: "1", Flags: cvar.CVAR_ARCHIVE}

var scr_autoid = cvar.Cvar_t{Name: "scr_autoid", String: "0"}
var scr_coloredText = cvar.Cvar_t{Name: "scr_coloredText", String: "0"}

var scr_initialized bool // ready to draw

var pausepic *Picture
var loadingpic *Picture

var rampic *Picture
var netpic *Picture
var turtlepic *Picture

var clearconsole int
var clearnotify int

var scr_vrect vrect_t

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

func OnChange_scr_allowsnap(v *cvar.Cvar_t, s string) bool {
	return cls.state >= ca_connected && cmd.Cbuf_current == cmd.Cbuf_svc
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
	scr_centerstring = qtext.Strlcpy(str, 1024)
	scr_centertime_off = scr_centertime.Value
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
		remaining = int(float64(scr_printspeed.Value) * (cl.time - float64(scr_centertime_start)))
	} else {
		remaining = 9999
	}

	scr_erase_center = 0
	start := scr_centerstring

	var y int
	if scr_center_lines <= 4 {
		y = int(float64(vid.conheight) * 0.35)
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

		x := (int(vid.conwidth) - l*8) / 2

		for j := 0; j < l; j, x = j+1, x+8 {
			Draw_Character(x, y, start[j])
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
	if scr_erase_center > vid.numpages {
		scr_erase_center++
		scr_erase_lines = 0
		return
	}
	scr_erase_center++

	var y int
	if scr_center_lines <= 4 {
		y = int(float64(vid.conheight) * 0.35)
	} else {
		y = 48
	}

	Draw_TileClear(0, y, int(vid.conwidth), min(8*scr_erase_lines, int(vid.conheight)-y-1))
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
		sys.Sys_Error("CalcFov: Bad fov (%f, %f)", fovx, fovy)
	}

	*fov_x = fovx
	*fov_y = fovy
}

// Must be called whenever vid changes
func SCR_CalcRefdef() {
	var size float32
	var h int
	full := false

	vid.recalc_refdef = 0

	// force the status bar to redraw
	Sbar_Changed()

	// bound viewsize
	if scr_viewsize.Value < 30 {
		cvar.Cvar_Set(&scr_viewsize, "30")
	}
	if scr_viewsize.Value > 120 {
		cvar.Cvar_Set(&scr_viewsize, "120")
	}

	// bound field of view
	if scr_fov.Value < 10 {
		cvar.Cvar_Set(&scr_fov, "10")
	}
	if scr_fov.Value > 140 {
		cvar.Cvar_Set(&scr_fov, "140")
	}

	// intermission is always full screen
	if cl.intermission != 0 {
		size = 120
	} else {
		size = scr_viewsize.Value
	}

	if size >= 120 {
		sb_lines = 0 // no status bar at all
	} else if size >= 110 {
		sb_lines = 24 // no inventory
	} else {
		sb_lines = 24 + 16 + 8
	}

	if scr_viewsize.Value >= 100.0 {
		full = true
		size = 100.0
	} else {
		size = scr_viewsize.Value
	}

	if cl.intermission != 0 {
		full = true
		size = 100.0
		sb_lines = 0
	}
	size = float32(float64(size) / 100.0)

	if cl_sbar.Value == 0 && full {
		h = int(vid.conheight)
	} else {
		h = int(vid.conheight) - sb_lines
	}

	r_refdef.vrect.width = int(float32(vid.conwidth) * size)
	if r_refdef.vrect.width < 96 {
		size = float32(96.0 / float64(r_refdef.vrect.width))
		r_refdef.vrect.width = 96 // min for icons
	}

	r_refdef.vrect.height = int(float32(vid.conheight) * size)
	if cl_sbar.Value != 0 || !full {
		if r_refdef.vrect.height > int(vid.conheight)-sb_lines {
			r_refdef.vrect.height = int(vid.conheight) - sb_lines
		}
	} else if r_refdef.vrect.height > int(vid.conheight) {
		r_refdef.vrect.height = int(vid.conheight)
	}
	r_refdef.vrect.x = (int(vid.conwidth) - r_refdef.vrect.width) / 2
	if full {
		r_refdef.vrect.y = 0
	} else {
		r_refdef.vrect.y = (h - r_refdef.vrect.height) / 2
	}

	CalcFov(scr_fov.Value, &r_refdef.fov_x, &r_refdef.fov_y, float32(r_refdef.vrect.width), float32(r_refdef.vrect.height))

	scr_vrect = r_refdef.vrect

	Draw_SizeChanged()
}

// Keybinding command
func SCR_SizeUp_f() {
	cvar.Cvar_SetValue(&scr_viewsize, scr_viewsize.Value+10)
	vid.recalc_refdef = 1
}

// Keybinding command
func SCR_SizeDown_f() {
	cvar.Cvar_SetValue(&scr_viewsize, scr_viewsize.Value-10)
	vid.recalc_refdef = 1
}

/********************************** ELEMENTS **********************************/

func SCR_DrawRam() {
	if scr_showram.Value == 0 {
		return
	}

	if !r_cache_thrash {
		return
	}

	Draw_DrawPicture(rampic, scr_vrect.x+32, scr_vrect.y, 32, 32)
}

var turtle_count int

func SCR_DrawTurtle() {
	if scr_showturtle.Value == 0 {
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

	Draw_DrawPicture(turtlepic, scr_vrect.x, scr_vrect.y, 32, 32)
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

	Draw_DrawPicture(netpic, scr_vrect.x+64, scr_vrect.y, 32, 32)
}

// ELEMENT_X_COORD and ELEMENT_Y_COORD from cl_screen.c
func elementX(x *cvar.Cvar_t, str string) int {
	if x.Value < 0 {
		return int(float32(int(vid.conwidth)-len(str)*8) + 8*x.Value)
	}
	return int(8 * x.Value)
}

func elementY(y *cvar.Cvar_t) int {
	if y.Value < 0 {
		return int(float32(int(vid.conheight)-sb_lines) + 8*y.Value)
	}
	return int(8 * y.Value)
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
	if show_fps.Value == 0 {
		return
	}

	t := sys.Sys_DoubleTime()
	if t-fps_lastframetime >= 1.0 {
		fps_lastfps = float32(float64(fps_count-fps_last_fps_count) / (t - fps_lastframetime))
		fps_last_fps_count = fps_count
		fps_lastframetime = t
	}

	if fps_text == "" || fps_lastfps != fps_textfps || show_fps.Value != fps_textmode {
		suffix := ""
		if show_fps.Value == 2 {
			suffix = " FPS"
		}
		fps_text = fmt.Sprintf("%3.1f%s", float64(fps_lastfps)+0.05, suffix)
		fps_textfps, fps_textmode = fps_lastfps, show_fps.Value
	}
	str := fps_text
	x := elementX(&show_fps_x, str)
	y := elementY(&show_fps_y)
	Draw_String(x, y, str)
}

var (
	stddev_lastframestddev float64
	stddev_framedevcum     float64
	stddev_lastframetime   float64
	stddev_last_fps_count  int
)

func SCR_DrawFrameStdDev() {
	if show_framestddev.Value == 0 {
		return
	}

	stddev_framedevcum += (cls.framedev * 1000) * (cls.framedev * 1000)

	t := sys.Sys_DoubleTime()
	if t-stddev_lastframetime >= 1.0 {
		stddev_lastframestddev = math.Sqrt(stddev_framedevcum / float64(fps_count-stddev_last_fps_count))
		stddev_last_fps_count = fps_count
		stddev_framedevcum = 0
		stddev_lastframetime = t
	}

	suffix := ""
	if show_framestddev.Value == 2 {
		suffix = " frame stddev"
	}
	str := fmt.Sprintf("%3.1f%s", stddev_lastframestddev, suffix)
	x := elementX(&show_framestddev_x, str)
	y := elementY(&show_framestddev_y)
	Draw_String(x, y, str)
}

var (
	speed_maxspeed      float32
	speed_display_speed float32 = -1
	speed_lastframetime float64
	speed_lastmynum     = -1
)

func SCR_DrawSpeed() {
	var vel qmath.Vec3_t
	var mynum int

	if show_speed.Value == 0 {
		return
	}

	t := sys.Sys_DoubleTime()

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
		vel = cl.frames[cl.validsequence&UPDATE_MASK].playerstate[mynum].velocity
	}

	vel[2] = 0
	speed := qmath.VectorLength(vel)

	speed_maxspeed = max(speed_maxspeed, speed)

	if speed_display_speed >= 0 {
		suffix := ""
		if show_speed.Value == 2 {
			suffix = " SPD"
		}
		b := appendPadInt(speed_text[:0], int64(int(speed_display_speed)), 3)
		b = append(b, suffix...)
		str := unsafe.String(&b[0], len(b))
		x := elementX(&show_speed_x, str)
		y := elementY(&show_speed_y)
		Draw_String(x, y, str)
	}

	if t-speed_lastframetime >= 0.1 {
		speed_lastframetime = t
		speed_display_speed = speed_maxspeed
		speed_maxspeed = 0
	}
}

func SCR_DrawClock() {
	var str string

	if scr_clock.Value == 0 {
		return
	}

	if scr_clock.Value == 2 {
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
		str = qtext.SecondsToHourString(int(t))
	}

	x := elementX(&scr_clock_x, str)
	y := elementY(&scr_clock_y)
	Draw_String(x, y, str)
}

func SCR_DrawGameClock() {
	var str, s string
	var timelimit float32

	if scr_gameclock.Value == 0 {
		return
	}

	if scr_gameclock.Value == 2 || scr_gameclock.Value == 4 {
		timelimit = 60 * qtext.Q_atof(Info_ValueForKey(cl.serverinfo, "timelimit"))
	} else {
		timelimit = 0
	}

	if cl.countdown || cl.standby {
		str = qtext.SecondsToHourString(int(timelimit))
	} else {
		// abs() takes an int in C, so the difference is truncated first
		d := int(float64(timelimit) - cl.gametime)
		if d < 0 {
			d = -d
		}
		str = qtext.SecondsToHourString(d)
	}

	if colon := strings.IndexByte(str, ':'); (scr_gameclock.Value == 3 || scr_gameclock.Value == 4) && colon >= 0 {
		s = str[colon+1:] // or just use SecondsToMinutesString() ...
	} else {
		s = str
	}

	x := elementX(&scr_gameclock_x, s)
	y := elementY(&scr_gameclock_y)
	Draw_String(x, y, s)
}

func SCR_DrawDemoClock() {
	var str string

	if !cls.demoplayback || scr_democlock.Value == 0 {
		return
	}

	if scr_democlock.Value == 2 {
		str = qtext.SecondsToHourString(int(cls.demotime))
	} else {
		str = qtext.SecondsToHourString(int(cls.demotime - demostarttime))
	}

	x := elementX(&scr_democlock_x, str)
	y := elementY(&scr_democlock_y)
	Draw_String(x, y, str)
}

func SCR_DrawPause() {
	if scr_showpause.Value == 0 { // turn off for screenshots
		return
	}

	if cl.paused == 0 {
		return
	}

	if pausepic == nil {
		pausepic = Draw_LoadPicture("gfx/pause.lmp", DRAW_LOADPICTURE_DUMMYFALLBACK)
	}

	Draw_DrawPicture(pausepic, (int(vid.conwidth)-128)/2, (int(vid.conheight)-48-24)/2, 128, 24)
}

func SCR_DrawLoading() {
	if !scr_drawloading {
		return
	}

	if loadingpic == nil {
		loadingpic = Draw_LoadPicture("gfx/loading.lmp", DRAW_LOADPICTURE_DUMMYFALLBACK)
	}

	Draw_DrawPicture(loadingpic, (int(vid.conwidth)-144)/2, (int(vid.conheight)-48-24)/2, 144, 24)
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
	console.Con_CheckResize(vid.conwidth)

	// decide on the height of the console
	if SCR_NEED_CONSOLE_BACKGROUND() {
		scr_conlines = float32(vid.conheight) // full screen
		scr_con_current = scr_conlines
	} else if key_dest == key_console {
		scr_conlines = float32(vid.conheight) * scr_consize.Value
		scr_conlines = qtext.Bound(float32(30), scr_conlines, float32(vid.conheight))
	} else {
		scr_conlines = 0 // none visible
	}

	if scr_conlines < scr_con_current {
		scr_con_current = float32(float64(scr_con_current) - float64(scr_conspeed.Value)*cls.trueframetime*float64(vid.conheight)/320)
		scr_con_current = max(scr_con_current, scr_conlines)
	} else if scr_conlines > scr_con_current {
		scr_con_current = float32(float64(scr_con_current) + float64(scr_conspeed.Value)*cls.trueframetime*float64(vid.conheight)/320)
		scr_con_current = min(scr_con_current, scr_conlines)
	}

	if clearconsole < vid.numpages {
		clearconsole++
		Sbar_Changed()
	} else {
		clearconsole++
		if clearnotify < vid.numpages {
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

	linewidth := int(vid.conwidth>>3) - 2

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

	if cls.ftexsupported&FTEX_CHUNKEDDOWNLOADS != 0 {
		dlbar = append(dlbar, fmt.Sprintf(" %4d KB/s", cls.downloadrate)...)
	} else {
		dlbar = append(dlbar, fmt.Sprintf(" %02d%%\x87", cls.downloadpercent)...)
	}

	// draw it
	Draw_String(8, int(vislines)-22+8, string(dlbar))
}

func SCR_DrawMessageMode(y uint) {
	var skip int

	clearnotify = 0

	if chat_team {
		Draw_String(8, int(y), "say_team:")
		skip = 11
	} else {
		Draw_String(8, int(y), "say:")
		skip = 5
	}

	// FIXME: clean this up
	temp := []byte(qtext.Cstr(chat_buffer[:]))

	// add the cursor frame
	if int(sys.Curtime*float64(scr_con_cursorspeed))&1 != 0 {
		if chat_linepos == len(temp) {
			temp = append(temp, 0)
		}
		temp[chat_linepos] = 11
	}
	s := string(temp)

	// prestep if horizontally scrolling
	if chat_linepos+skip >= int(vid.conwidth>>3) {
		s = s[min(1+chat_linepos+skip-int(vid.conwidth>>3), len(s)):]
	}

	length := len(s)
	if length+skip > int(vid.conwidth>>3) {
		length = int(vid.conwidth>>3) - skip
	}

	if length > 0 {
		Draw_String_Length(skip<<3, int(y), s, length)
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

var autoids [MAX_CLIENTS]autoid_player_t
var autoid_count int

func SCR_SetupAutoID() {
	var view [4]int
	var model, project [16]float32
	var winz float32
	var visitem item_vis_t
	tracknum := -1

	autoid_count = 0

	if scr_autoid.Value == 0 {
		return
	}

	if cls.state != ca_active || cl.validsequence == 0 {
		return
	}

	if !cls.demoplayback && cl.spectator == 0 {
		return
	}

	if GPU_GetSceneMatrices(model[:], project[:], view[:]) == 0 {
		return
	}

	if cl.spectator != 0 {
		tracknum = Cam_TrackNum()
	}

	visitem.forward = vpn
	visitem.right = vright
	visitem.up = vup
	visitem.vieworg = r_origin

	for j := 0; j < MAX_CLIENTS; j++ {
		state := &cl.frames[cl.parsecount&UPDATE_MASK].playerstate[j]
		info := &cl.players[j]

		if state.messagenum != cl.parsecount || j == cl.playernum || j == tracknum || info.spectator != 0 {
			continue
		}

		if (state.modelindex == cl_modelindices[mi_player] && ISDEAD(state.frame)) ||
			state.modelindex == cl_modelindices[mi_h_player] {
			continue
		}

		if R_CullSphere(state.origin, 0) {
			continue
		}

		visitem.entorg = state.origin
		visitem.entorg[2] += 27
		qmath.VectorSubtract(visitem.entorg, visitem.vieworg, &visitem.dir)
		visitem.dist = qmath.DotProduct(visitem.dir, visitem.forward)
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
	if scr_autoid.Value == 0 || (!cls.demoplayback && cl.spectator == 0) {
		return
	}

	for i := 0; i < autoid_count; i++ {
		x := int(autoids[i].x * float32(vid.conwidth) / float32(glwidth))
		y := int((float32(glheight) - autoids[i].y) * float32(vid.conheight) / float32(glheight))
		Draw_String(x-len(autoids[i].player.name)*4, y-8, autoids[i].player.name)
	}
}

/********************************* TILE CLEAR *********************************/

func SCR_TileClear() {
	if cls.state != ca_active && cl.intermission != 0 {
		Draw_TileClear(0, 0, int(vid.conwidth), int(vid.conheight))
		return
	}

	if r_refdef.vrect.x > 0 {
		// left
		Draw_TileClear(0, 0, r_refdef.vrect.x, int(vid.conheight)-sb_lines)
		// right
		Draw_TileClear(r_refdef.vrect.x+r_refdef.vrect.width, 0,
			int(vid.conwidth)-(r_refdef.vrect.x+r_refdef.vrect.width), int(vid.conheight)-sb_lines)
	}
	if r_refdef.vrect.y > 0 {
		// top
		Draw_TileClear(r_refdef.vrect.x, 0, r_refdef.vrect.width, r_refdef.vrect.y)
	}
	if r_refdef.vrect.y+r_refdef.vrect.height < int(vid.conheight)-sb_lines {
		// bottom
		Draw_TileClear(r_refdef.vrect.x,
			r_refdef.vrect.y+r_refdef.vrect.height,
			r_refdef.vrect.width,
			int(vid.conheight)-sb_lines-(r_refdef.vrect.height+r_refdef.vrect.y))
	}
}

func SCR_DrawElements() {
	if scr_drawloading {
		SCR_DrawLoading()
		Sbar_Draw()
	} else {
		if cl.intermission == 1 {
			Sbar_IntermissionOverlay()
			console.Con_ClearNotify()
		} else if cl.intermission == 2 {
			Sbar_FinaleOverlay()
			SCR_CheckDrawCenterString()
			console.Con_ClearNotify()
		}

		if cls.state == ca_active {
			SCR_DrawRam()
			SCR_DrawNet()
			SCR_DrawTurtle()
			SCR_DrawPause()
			SCR_DrawAutoID()
			if cl.intermission == 0 {
				if key_dest != key_menu {
					Draw_Crosshair()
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

	vid.numpages = 2 + int(gl_triplebuffer.Value)

	VID_CheckResize()

	// check for vid changes
	if oldfov != scr_fov.Value {
		oldfov = scr_fov.Value
		vid.recalc_refdef = 1
	}

	if oldscreensize != scr_viewsize.Value {
		oldscreensize = scr_viewsize.Value
		vid.recalc_refdef = 1
	}

	if oldsbar != cl_sbar.Value {
		oldsbar = cl_sbar.Value
		vid.recalc_refdef = 1
	}

	if vid.recalc_refdef != 0 {
		SCR_CalcRefdef()
	}

	if (v_contrast.Value > 1 && !VID_HWGammaSupported()) || gl_clear.Value != 0 {
		Sbar_Changed()
	}

	// do 3D refresh drawing, and then update the screen
	VID_BeginFrame()

	glwidth = int(VID_GetWidth())
	glheight = int(VID_GetHeight())

	soft_gamma := V_SoftGammaActive() && R_FBO_Init(glwidth, glheight)
	if soft_gamma {
		R_FBO_Bind()
	}

	SCR_SetUpToDrawConsole()

	V_RenderView()

	SCR_SetupAutoID()

	R_Set2D()

	R_PolyBlend()

	// draw any areas not covered by the refresh
	SCR_TileClear()

	if r_netgraph.Value != 0 {
		R_NetGraph()
	}

	SCR_DrawElements()

	SB_Frame()

	R_BrightenScreen()

	V_UpdatePalette(false)

	SCR_CheckAutoScreenshot()

	if soft_gamma {
		R_FBO_Unbind()
		R_PostProcess_Draw(R_FBO_GetColorTexture(), v_gamma.Value, v_contrast.Value, v_blend[:])
	}

	VID_Update(nil)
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
	sys.Sys_Error("SShot_ExtForFormat: unknown format")
	return "err"
}

// JPEG is not supported (USE_JPEG=0), so it never matches here
func SShot_FormatForName(name string) image_format_t {
	ext := qtext.COM_FileExtension(name)

	if qtext.Q_strcasecmp(ext, "tga") == 0 {
		return IMAGE_TGA
	} else if qtext.Q_strcasecmp(ext, "png") == 0 {
		return IMAGE_PNG
	} else if qtext.Q_strcasecmp(scr_sshot_format.String, "tga") == 0 {
		return IMAGE_TGA
	} else if qtext.Q_strcasecmp(scr_sshot_format.String, "png") == 0 {
		return IMAGE_PNG
	}
	return IMAGE_PNG
}

// CPU mirror of post-process shader for screenshots
func applySoftGammaToBuffer(buffer []byte, size int) {
	g := v_gamma.Value * R_PostProcess_CrtGamma()
	ct := v_contrast.Value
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

	if VID_HWGammaSupported() {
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
	name = qtext.COM_ForceExtension(name, SShot_ExtForFormat(format))
	buffersize := glwidth * glheight * 3

	buffer := make([]byte, buffersize)

	GPU_ReadPixels(buffer, uint32(glwidth), uint32(glheight))

	if format == IMAGE_PNG {
		applyHWGamma(buffer, buffersize)
		if Image_WritePNG(name, int(image_png_compression_level.Value), buffer, -glwidth, glheight) {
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
		if Image_WriteTGA(name, buffer, glwidth, glheight) {
			success = SSHOT_SUCCESS
		} else {
			success = SSHOT_FAILED
		}
	}

	return success
}

func SCR_ScreenShot_f() {
	var name, ext string

	sshot_dir := scr_sshot_dir.String
	if sshot_dir == "" {
		sshot_dir = cls.gamedirfile
	}

	if qtext.Cmd_Argc() == 2 {
		name = qtext.Strlcpy(qtext.Cmd_Argv(1), qtext.MAX_OSPATH)
	} else if qtext.Cmd_Argc() == 1 {
		// find a file name to save it to

		if qtext.Q_strcasecmp(scr_sshot_format.String, "tga") == 0 {
			ext = "tga"
		}

		if qtext.Q_strcasecmp(scr_sshot_format.String, "png") == 0 {
			ext = "png"
		}
		if ext == "" {
			ext = DEFAULT_SSHOT_FORMAT
		}

		i := 0
		for i = 0; i < 999; i++ {
			name = fmt.Sprintf("classicq%03d.%s", i, ext)
			f, err := os.Open(qtext.Va("%s/%s/%s", fs.Com_basedir, sshot_dir, name))
			if err != nil {
				break // file doesn't exist
			}
			f.Close()
		}
		if i == 1000 {
			console.Com_Printf("Error: Cannot create more than 1000 screenshots\n")
			return
		}
	} else {
		console.Com_Printf("Usage: %s [filename]\n", qtext.Cmd_Argv(0))
		return
	}

	filename := name
	for len(filename) > 0 && (filename[0] == '/' || filename[0] == '\\') {
		filename = filename[1:]
	}

	success := SCR_Screenshot(qtext.Va("%s/%s", sshot_dir, filename))
	if success != SSHOT_FAILED_QUIET {
		verb := "Couldn't write"
		if success == SSHOT_SUCCESS {
			verb = "Wrote"
		}
		console.Com_Printf("%s %s\n", verb, name)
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

	if scr_allowsnap.Value == 0 {
		MSG_WriteByte(&cls.netchan.message, clc_stringcmd)
		SZ_Print(&cls.netchan.message, "snap\n")
		console.Com_Printf("Refusing remote screen shot request.\n")
		return
	}

	console.Com_Printf("Remote screenshot requested.\n")

	filename := "classicq/temp/__rsshot__"

	width, height := 400, 300
	base := make([]byte, glwidth*glheight*3)
	pixels := make([]byte, width*height*3)

	GPU_ReadPixels(base, uint32(glwidth), uint32(glheight))
	Image_Resample(base, glwidth, glheight, pixels, width, height, 3, 0)
	if Image_WritePNG(filename, int(image_png_compression_level.Value), pixels, -width, height) {
		success = SSHOT_SUCCESS
	} else {
		success = SSHOT_FAILED
	}

	if success == SSHOT_SUCCESS {
		console.Com_Printf("Sending screenshot to server...\n")
		CL_StartUpload(filename)
	}

	os.Remove(qtext.Va("%s/%s", fs.Com_basedir, filename))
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

	sshot_dir := scr_sshot_dir.String
	if sshot_dir == "" {
		sshot_dir = cls.gamedirfile
	}
	ext := SShot_ExtForFormat(SShot_FormatForName(filename))

	fullsavedname := qtext.Va("%s/%s", sshot_dir, auto_matchname)
	num := fs.Util_Extend_Filename(fullsavedname, exts)
	if num == -1 {
		console.Com_Printf("Error: no available filenames\n")
		return
	}

	savedname := qtext.Strlcpy(fmt.Sprintf("%s_%03d%s", auto_matchname, num, ext), 2*qtext.MAX_OSPATH)
	fullsavedname = qtext.Va("%s/%s", sshot_dir, savedname)

	if SCR_Screenshot(fullsavedname) == SSHOT_SUCCESS {
		console.Com_Printf("Match scoreboard saved to %s\n", savedname)
	}
}

func SCR_AutoScreenshot(matchname string) {
	if cl.intermission == 1 {
		scr_autosshot_countdown = vid.numpages
		auto_matchname = qtext.Strlcpy(matchname, 2*qtext.MAX_OSPATH)
	}
}

/************************************ INIT ************************************/

func SCR_CvarInit() {
	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_VIEW)
	cvar.Cvar_Register(&scr_fov)
	cvar.Cvar_Register(&scr_viewsize)

	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_CONSOLE)
	cvar.Cvar_Register(&scr_consize)
	cvar.Cvar_Register(&scr_conspeed)
	cvar.Cvar_Register(&scr_printspeed)

	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_OPENGL)
	cvar.Cvar_Register(&gl_triplebuffer)

	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_SCREEN)
	cvar.Cvar_Register(&scr_showram)
	cvar.Cvar_Register(&scr_showturtle)
	cvar.Cvar_Register(&scr_showpause)
	cvar.Cvar_Register(&scr_centertime)

	cvar.Cvar_Register(&scr_clock_x)
	cvar.Cvar_Register(&scr_clock_y)
	cvar.Cvar_Register(&scr_clock)

	cvar.Cvar_Register(&scr_gameclock_x)
	cvar.Cvar_Register(&scr_gameclock_y)
	cvar.Cvar_Register(&scr_gameclock)

	cvar.Cvar_Register(&scr_democlock_x)
	cvar.Cvar_Register(&scr_democlock_y)
	cvar.Cvar_Register(&scr_democlock)

	cvar.Cvar_Register(&show_speed)
	cvar.Cvar_Register(&show_speed_x)
	cvar.Cvar_Register(&show_speed_y)

	cvar.Cvar_Register(&show_fps)
	cvar.Cvar_Register(&show_fps_x)
	cvar.Cvar_Register(&show_fps_y)

	cvar.Cvar_Register(&show_framestddev)
	cvar.Cvar_Register(&show_framestddev_x)
	cvar.Cvar_Register(&show_framestddev_y)

	cvar.Cvar_Register(&scr_autoid)
	cvar.Cvar_Register(&scr_coloredText)

	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_SCREENSHOTS)
	cvar.Cvar_Register(&scr_allowsnap)
	cvar.Cvar_Register(&scr_sshot_format)
	cvar.Cvar_Register(&scr_sshot_dir)

	cvar.Cvar_ResetCurrentGroup()

	cmd.Cmd_AddCommand("screenshot", SCR_ScreenShot_f)
	cmd.Cmd_AddCommand("sizeup", SCR_SizeUp_f)
	cmd.Cmd_AddCommand("sizedown", SCR_SizeDown_f)
	cmd.Cmd_AddCommand("messagemode", Con_MessageMode_f)
	cmd.Cmd_AddCommand("messagemode2", Con_MessageMode2_f)
}

func SCR_Init() {
	rampic = Draw_LoadPicture("wad:ram", DRAW_LOADPICTURE_DUMMYFALLBACK)
	netpic = Draw_LoadPicture("wad:net", DRAW_LOADPICTURE_DUMMYFALLBACK)
	turtlepic = Draw_LoadPicture("wad:turtle", DRAW_LOADPICTURE_DUMMYFALLBACK)

	scr_initialized = true
}

func SCR_Shutdown() {
	if pausepic != nil {
		Draw_FreePicture(pausepic)
		pausepic = nil
	}

	if loadingpic != nil {
		Draw_FreePicture(loadingpic)
		loadingpic = nil
	}

	Draw_FreePicture(turtlepic)
	Draw_FreePicture(netpic)
	Draw_FreePicture(rampic)

	scr_initialized = false
}
