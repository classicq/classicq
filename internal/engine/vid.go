// Copyright (C) 2006-2007 Mark Olsen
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
	"sync"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// vid.h
const (
	VID_CBITS  = 6
	VID_GRADES = 1 << VID_CBITS
)

type vrect_t struct {
	x, y, width, height int
}

type viddef_t struct {
	displaywidth  uint32
	displayheight uint32
	aspect        float32 // width / height -- < 0 is taller than wide
	numpages      int
	recalc_refdef int // if true, recalc vid-based stuff
	conwidth      uint32
	conheight     uint32
}

var vid viddef_t // global video state

// vid.c

var display_mutex sync.Mutex

var display *sdldisplay

var windowtitle string

var vid_restarted int

var mouse_grab_wanted int
var mouse_grabbed int

var conwidth_user_set bool
var conheight_user_set bool

func vid_conwidth_callback(v *cvar.Var, value string) bool {
	v.SetFloatRaw(qtext.ParseFloat(value))

	conwidth_user_set = v.Float() > 0.5

	set_up_conwidth_conheight()

	return false
}

func vid_conheight_callback(v *cvar.Var, value string) bool {
	v.SetFloatRaw(qtext.ParseFloat(value))

	conheight_user_set = v.Float() > 0.5

	set_up_conwidth_conheight()

	return false
}

func in_grab_windowed_mouse_callback(v *cvar.Var, value string) bool {
	v.SetFloatRaw(float32(qtext.Atof(value)))

	refresh_mouse_grab_state()

	return false
}

var vid_ref = cvar.Var{Name: "vid_ref", Default: "gl", Flags: cvar.ROM}

var vid_fullscreen = cvar.Var{Name: "vid_fullscreen", Default: "1", Flags: cvar.Archive}
var vid_width = cvar.Var{Name: "vid_width", Default: "640", Flags: cvar.Archive}
var vid_height = cvar.Var{Name: "vid_height", Default: "480", Flags: cvar.Archive}
var vid_mode = cvar.Var{Name: "vid_mode", Default: "", Flags: cvar.Archive}

var vid_conwidth = cvar.Var{Name: "vid_conwidth", Default: "0", Flags: cvar.Archive}
var vid_conheight = cvar.Var{Name: "vid_conheight", Default: "0", Flags: cvar.Archive}

var in_grab_windowed_mouse = cvar.Var{Name: "in_grab_windowed_mouse", Default: "0", Flags: cvar.Archive}

// the callbacks read their own cvars, which Go rejects as an
// initialization cycle in the literals above
func init() {
	vid_conwidth.OnChange = vid_conwidth_callback
	vid_conheight.OnChange = vid_conheight_callback
	in_grab_windowed_mouse.OnChange = in_grab_windowed_mouse_callback
}

// The game palette. It is the slice the client loaded: Check_Gamma corrects
// it in place and the client matches colours against the corrected one.
var vid_pal []byte

func set_up_conwidth_conheight() {
	var N int
	var auto_w, auto_h int

	if display != nil {
		vid.displaywidth = uint32(Sys_Video_GetWidth(display))
		vid.displayheight = uint32(Sys_Video_GetHeight(display))
	} else {
		vid.displaywidth = 320
		vid.displayheight = 240
	}

	// integer multiplier; >=720p uses N >= 2, lower keeps native raster
	if vid.displayheight >= 720 {
		N = (int(vid.displayheight) + 180) / 360
		if N < 2 {
			N = 2
		}
		auto_w = int(vid.displaywidth) / N
		auto_h = int(vid.displayheight) / N
	} else {
		auto_w = int(vid.displaywidth)
		auto_h = int(vid.displayheight)
	}

	if conwidth_user_set {
		conwidth := int(vid_conwidth.Float())
		conwidth &^= 7
		if conwidth < 320 {
			conwidth = 320
		}
		vid.conwidth = uint32(conwidth)
	} else {
		vid.conwidth = uint32(auto_w)
	}

	if conheight_user_set {
		conheight := int(vid_conheight.Float())
		if conheight < 200 {
			conheight = 200
		}
		vid.conheight = uint32(conheight)
	} else if conwidth_user_set {
		vid.conheight = uint32(int(vid.conwidth) * int(vid.displayheight) / int(vid.displaywidth))
	} else {
		vid.conheight = uint32(auto_h)
	}

	if int(vid.conwidth) > int(vid.displaywidth) {
		vid.conwidth = vid.displaywidth
	}

	if int(vid.conheight) > int(vid.displayheight) {
		vid.conheight = vid.displayheight
	}

	// store applied auto values as cvar defaultvalue so cfg_save skips them
	if !conwidth_user_set {
		buf := fmt.Sprintf("%d", vid.conwidth)
		if vid_conwidth.String() != buf {
			vid_conwidth.SetStringRaw(buf)
			vid_conwidth.SetFloatRaw(float32(vid.conwidth))
		}
		if vid_conwidth.Default != buf {
			vid_conwidth.Default = buf
		}
	}
	if !conheight_user_set {
		buf := fmt.Sprintf("%d", vid.conheight)
		if vid_conheight.String() != buf {
			vid_conheight.SetStringRaw(buf)
			vid_conheight.SetFloatRaw(float32(vid.conheight))
		}
		if vid_conheight.Default != buf {
			vid_conheight.Default = buf
		}
	}

	vid.recalc_refdef = 1
}

// The console size and the refdef were only computed when the window
// opened (vid.c carries a #warning there), so a resized window stretched the
// picture to its new proportions. Called once per frame.
func VID_CheckResize() {
	if display == nil {
		return
	}

	w := uint32(Sys_Video_GetWidth(display))
	h := uint32(Sys_Video_GetHeight(display))
	if w == 0 || h == 0 || (w == vid.displaywidth && h == vid.displayheight) {
		return
	}

	set_up_conwidth_conheight()
}

func refresh_mouse_grab_state() {
	if display == nil {
		return
	}

	newstate := 0

	if Sys_Video_GetFullscreen(display) || (mouse_grab_wanted != 0 && in_grab_windowed_mouse.Float() != 0) {
		newstate = 1
	}

	if newstate != mouse_grabbed {
		mouse_grabbed = newstate
		Sys_Video_GrabMouse(display, mouse_grabbed)
	}
}

func VID_Init(palette []byte) {
	vid_pal = palette

	if Sys_Video_Init() == 0 {
		sys.Fatalf("Sys_Video_Init() failed")
	}
}

func VID_Shutdown() {
	VID_Close()

	Sys_Video_Shutdown()

	windowtitle = ""
}

func VID_Restart() {
	if display == nil {
		return
	}

	VID_Close()
	VID_Open()

	for i := 1; i < protocol.MaxModels; i++ {
		if cl.model_name[i] == "" {
			break
		}

		cl.model_precache[i] = model.ForName(cl.model_name[i], false)
		if cl.model_precache[i] == nil {
			console.Printf("Unable to reload model '%s'.\n", cl.model_name[i])
			Host_EndGame()
			return
		}
	}

	if cl.model_precache[1] != nil {
		cl.worldmodel = cl.model_precache[1]
		R_NewMap()
		R_DrawFlat_NewMap(mapname.String())
		CL_SetSolidEntities() // cl_pmove.physents still point at the models Mod_ClearAll freed
	}

	CL_ClearTEnts() /* Not the prettiest, but the safest for now... */

	vid_restarted = 1
}

func VID_CvarInit() {
	cvar.SetGroup(cvar.GroupVideo)
	cvar.Register(&vid_ref)
	cvar.Register(&vid_fullscreen)
	cvar.Register(&vid_width)
	cvar.Register(&vid_height)
	cvar.Register(&vid_mode)
	cvar.Register(&vid_conwidth)
	cvar.Register(&vid_conheight)

	cvar.SetGroup(cvar.GroupInputMouse)
	cvar.Register(&in_grab_windowed_mouse)
	cmd.AddLegacy("_windowed_mouse", "in_grab_windowed_mouse")
	cvar.ResetGroup()

	cmd.AddCommand("vid_restart", VID_Restart)

	Sys_Video_CvarInit()
}

func VID_Open() {
	fullscreen := int(vid_fullscreen.Float())
	width := int(vid_width.Float())
	height := int(vid_height.Float())

	vid.aspect = float32(float64(float32(height)/float32(width)) * (320.0 / 240.0))

	display_mutex.Lock()
	display = Sys_Video_Open(vid_mode.String(), uint(width), uint(height), fullscreen, vid_pal)
	display_mutex.Unlock()
	if display != nil {
		vid.numpages = int(Sys_Video_GetNumBuffers(display))

		set_up_conwidth_conheight()

		if windowtitle != "" {
			Sys_Video_SetWindowTitle(display, windowtitle)
		}

		mouse_grabbed = 2
		refresh_mouse_grab_state()

		R_Init()

		V_UpdatePalette(true)
		if gamma, ok := Check_Gamma(vid_pal); ok {
			v_gamma.SetDefault(gamma)
		}
		VID_SetPalette(vid_pal)

		vid.recalc_refdef = 1 // force a surface cache flush

		R_InitGL()
		R_Particles_TextureInit()

		Draw_Init()
		M_VidInit()
		Sbar_Init()
		SCR_Init()
		Skin_Init()

		return
	}

	sys.Fatalf("VID: Unable to open a display\n")
}

func VID_Close() {
	display_mutex.Lock()

	Skin_Shutdown()
	model.Clear()
	SCR_Shutdown()
	Sbar_Shutdown()
	M_VidShutdown()
	Draw_Shutdown()

	if display != nil {
		R_Shutdown()
		Sys_Video_Close(display)

		display = nil
	}

	display_mutex.Unlock()
}

// the size of the frame in pixels
var glwidth, glheight int

func VID_BeginFrame() {
	Sys_Video_BeginFrame(display)

	glwidth = int(Sys_Video_GetWidth(display))
	glheight = int(Sys_Video_GetHeight(display))
}

func VID_Update(rects *vrect_t) bool {
	return Sys_Video_Update(display, rects)
}

func VID_GetKeyEvent(key *input.Key, down *bool) bool {
	return Sys_Video_GetKeyEvent(display, key, down) != 0
}

func VID_GetMouseMovement() (mousex, mousey int) {
	display_mutex.Lock()

	if display != nil {
		mousex, mousey = Sys_Video_GetMouseMovement(display)
	}

	display_mutex.Unlock()

	return mousex, mousey
}

func VID_SetMouseGrab(on int) {
	mouse_grab_wanted = qmath.Btoi(on != 0)

	refresh_mouse_grab_state()
}

func VID_SetDeviceGammaRamp(ramps []uint16) {
	Sys_Video_SetGamma(display, ramps)
}

func VID_HWGammaSupported() bool {
	return Sys_Video_HWGammaSupported(display)
}

func VID_SetCaption(text string) {
	if display != nil {
		windowtitle = text

		Sys_Video_SetWindowTitle(display, text)
	}
}

// The clipboard text is copied out of SDL right away, so there is nothing
// to free afterwards.
func VID_GetClipboardText() string {
	return Sys_Video_GetClipboardText(display)
}

func VID_FreeClipboardText(text string) {
	Sys_Video_FreeClipboardText(display, text)
}

func VID_SetClipboardText(text string) {
	Sys_Video_SetClipboardText(display, text)
}

func VID_GetWidth() uint {
	return Sys_Video_GetWidth(display)
}

func VID_GetHeight() uint {
	return Sys_Video_GetHeight(display)
}

func VID_GetFullscreen() bool {
	return Sys_Video_GetFullscreen(display)
}

func VID_GetMode() string {
	if Sys_Video_GetFullscreen(display) {
		return Sys_Video_GetMode(display)
	}

	return ""
}

func VID_FocusChanged() bool {
	if vid_restarted != 0 {
		vid_restarted = 0
		return true
	}

	return Sys_Video_FocusChanged(display) != 0
}

func VID_LockBuffer() {
}

func VID_UnlockBuffer() {
}
