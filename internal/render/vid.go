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

package render

import (
	"fmt"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// vid.h
const (
	VID_CBITS  = 6
	VID_GRADES = 1 << VID_CBITS
)

type Vrect_t struct {
	X, Y, Width, Height int
}

type viddef_t struct {
	displaywidth  uint32
	displayheight uint32
	aspect        float32 // width / height -- < 0 is taller than wide
	Numpages      int
	Recalc_refdef int // if true, recalc vid-based stuff
	Conwidth      uint32
	Conheight     uint32
}

// vid.c

func (r *Renderer) vid_conwidth_callback(v *cvar.Var, value string) bool {
	v.SetFloatRaw(qtext.ParseFloat(value))

	r.conwidth_user_set = v.Float() > 0.5

	r.set_up_conwidth_conheight()

	return false
}

func (r *Renderer) vid_conheight_callback(v *cvar.Var, value string) bool {
	v.SetFloatRaw(qtext.ParseFloat(value))

	r.conheight_user_set = v.Float() > 0.5

	r.set_up_conwidth_conheight()

	return false
}

func (r *Renderer) in_grab_windowed_mouse_callback(v *cvar.Var, value string) bool {
	v.SetFloatRaw(float32(qtext.Atof(value)))

	r.refresh_mouse_grab_state()

	return false
}

var vid_ref = cvar.Var{Name: "vid_ref", Default: "gl", Flags: cvar.ROM}

var Vid_fullscreen = cvar.Var{Name: "vid_fullscreen", Default: "1", Flags: cvar.Archive}
var Vid_width = cvar.Var{Name: "vid_width", Default: "640", Flags: cvar.Archive}
var Vid_height = cvar.Var{Name: "vid_height", Default: "480", Flags: cvar.Archive}
var Vid_mode = cvar.Var{Name: "vid_mode", Default: "", Flags: cvar.Archive}

var Vid_conwidth = cvar.Var{Name: "vid_conwidth", Default: "0", Flags: cvar.Archive}
var Vid_conheight = cvar.Var{Name: "vid_conheight", Default: "0", Flags: cvar.Archive}

var In_grab_windowed_mouse = cvar.Var{Name: "in_grab_windowed_mouse", Default: "0", Flags: cvar.Archive}

func (r *Renderer) set_up_conwidth_conheight() {
	var N int
	var auto_w, auto_h int

	if r.display != nil {
		r.Vid.displaywidth = uint32(Sys_Video_GetWidth(r.display))
		r.Vid.displayheight = uint32(Sys_Video_GetHeight(r.display))
	} else {
		r.Vid.displaywidth = 320
		r.Vid.displayheight = 240
	}

	// integer multiplier; >=720p uses N >= 2, lower keeps native raster
	if r.Vid.displayheight >= 720 {
		N = (int(r.Vid.displayheight) + 180) / 360
		if N < 2 {
			N = 2
		}
		auto_w = int(r.Vid.displaywidth) / N
		auto_h = int(r.Vid.displayheight) / N
	} else {
		auto_w = int(r.Vid.displaywidth)
		auto_h = int(r.Vid.displayheight)
	}

	if r.conwidth_user_set {
		conwidth := int(Vid_conwidth.Float())
		conwidth &^= 7
		if conwidth < 320 {
			conwidth = 320
		}
		r.Vid.Conwidth = uint32(conwidth)
	} else {
		r.Vid.Conwidth = uint32(auto_w)
	}

	if r.conheight_user_set {
		conheight := int(Vid_conheight.Float())
		if conheight < 200 {
			conheight = 200
		}
		r.Vid.Conheight = uint32(conheight)
	} else if r.conwidth_user_set {
		r.Vid.Conheight = uint32(int(r.Vid.Conwidth) * int(r.Vid.displayheight) / int(r.Vid.displaywidth))
	} else {
		r.Vid.Conheight = uint32(auto_h)
	}

	if int(r.Vid.Conwidth) > int(r.Vid.displaywidth) {
		r.Vid.Conwidth = r.Vid.displaywidth
	}

	if int(r.Vid.Conheight) > int(r.Vid.displayheight) {
		r.Vid.Conheight = r.Vid.displayheight
	}

	// store applied auto values as cvar defaultvalue so cfg_save skips them
	if !r.conwidth_user_set {
		buf := fmt.Sprintf("%d", r.Vid.Conwidth)
		if Vid_conwidth.String() != buf {
			Vid_conwidth.SetStringRaw(buf)
			Vid_conwidth.SetFloatRaw(float32(r.Vid.Conwidth))
		}
		if Vid_conwidth.Default != buf {
			Vid_conwidth.Default = buf
		}
	}
	if !r.conheight_user_set {
		buf := fmt.Sprintf("%d", r.Vid.Conheight)
		if Vid_conheight.String() != buf {
			Vid_conheight.SetStringRaw(buf)
			Vid_conheight.SetFloatRaw(float32(r.Vid.Conheight))
		}
		if Vid_conheight.Default != buf {
			Vid_conheight.Default = buf
		}
	}

	r.Vid.Recalc_refdef = 1
}

// The console size and the refdef were only computed when the window
// opened (vid.c carries a #warning there), so a resized window stretched the
// picture to its new proportions. Called once per frame.
func (r *Renderer) VID_CheckResize() {
	if r.display == nil {
		return
	}

	w := uint32(Sys_Video_GetWidth(r.display))
	h := uint32(Sys_Video_GetHeight(r.display))
	if w == 0 || h == 0 || (w == r.Vid.displaywidth && h == r.Vid.displayheight) {
		return
	}

	r.set_up_conwidth_conheight()
}

func (r *Renderer) refresh_mouse_grab_state() {
	if r.display == nil {
		return
	}

	newstate := 0

	if Sys_Video_GetFullscreen(r.display) || (r.mouse_grab_wanted != 0 && In_grab_windowed_mouse.Float() != 0) {
		newstate = 1
	}

	if newstate != r.mouse_grabbed {
		r.mouse_grabbed = newstate
		Sys_Video_GrabMouse(r.display, r.mouse_grabbed)
	}
}

// VID_Init gives the renderer the game palette and sets what does not start
// at zero. It runs once, before the display opens.
func (r *Renderer) VID_Init(palette []byte) {
	r.vid_pal = palette
	r.Vid_gamma = 1
	r.post_gamma = 1
	r.post_contrast = 1
	r.crt_comp_gamma = 1

	r.texture_extension_number = 1
	r.currenttexture = -1

	r.fontcolour = [4]byte{255, 255, 255, 255}
	r.menuplyr_top_cache = -1
	r.menuplyr_bottom_cache = -1

	r.run_pipe = -1
	r.skychain_tail = &r.skychain
	r.waterchain_tail = &r.waterchain
	r.drawflatchain_tail = &r.drawflatchain
	r.current_mvp = r.r_viewproj[:]
	r.shadedots = &r_avertexnormal_dots[0]

	if r.Sys_Video_Init() == 0 {
		sys.Fatalf("Sys_Video_Init() failed")
	}
}

func (r *Renderer) VID_Shutdown() {
	r.Sys_Video_Shutdown()

	r.windowtitle = ""
}

func (r *Renderer) VID_CvarInit() {
	Vid_conwidth.OnChange = r.vid_conwidth_callback
	Vid_conheight.OnChange = r.vid_conheight_callback
	In_grab_windowed_mouse.OnChange = r.in_grab_windowed_mouse_callback

	cvar.SetGroup(cvar.GroupVideo)
	cvar.Register(&vid_ref)
	cvar.Register(&Vid_fullscreen)
	cvar.Register(&Vid_width)
	cvar.Register(&Vid_height)
	cvar.Register(&Vid_mode)
	cvar.Register(&Vid_conwidth)
	cvar.Register(&Vid_conheight)

	cvar.SetGroup(cvar.GroupInputMouse)
	cvar.Register(&In_grab_windowed_mouse)
	cmd.AddLegacy("_windowed_mouse", "in_grab_windowed_mouse")
	cvar.ResetGroup()

	r.Sys_Video_CvarInit()
}

// VID_Open opens the display and loads what the renderer draws with. It
// returns the gamma of the command line and whether one was given.
func (r *Renderer) VID_Open() (float32, bool) {
	fullscreen := int(Vid_fullscreen.Float())
	width := int(Vid_width.Float())
	height := int(Vid_height.Float())

	r.Vid.aspect = float32(float64(float32(height)/float32(width)) * (320.0 / 240.0))

	r.display_mutex.Lock()
	r.display = r.Sys_Video_Open(Vid_mode.String(), uint(width), uint(height), fullscreen, r.vid_pal)
	r.display_mutex.Unlock()
	if r.display != nil {
		r.Vid.Numpages = int(Sys_Video_GetNumBuffers(r.display))

		r.set_up_conwidth_conheight()

		if r.windowtitle != "" {
			Sys_Video_SetWindowTitle(r.display, r.windowtitle)
		}

		r.mouse_grabbed = 2
		r.refresh_mouse_grab_state()

		r.R_Init()

		gamma, given := r.Check_Gamma(r.vid_pal)
		r.VID_SetPalette(r.vid_pal)

		r.Vid.Recalc_refdef = 1 // force a surface cache flush

		r.R_InitGL()
		r.R_Particles_TextureInit()

		r.Draw_Init()

		return gamma, given
	}

	sys.Fatalf("VID: Unable to open a display\n")
	return 0, false
}

// VID_IsOpen reports whether there is a display.
func (r *Renderer) VID_IsOpen() bool {
	return r.display != nil
}

func (r *Renderer) VID_Close() {
	r.display_mutex.Lock()

	r.Draw_Shutdown()

	if r.display != nil {
		r.R_Shutdown()
		r.Sys_Video_Close(r.display)

		r.display = nil
	}

	r.display_mutex.Unlock()
}

func (r *Renderer) VID_BeginFrame() {
	r.Sys_Video_BeginFrame(r.display)

	r.Glwidth = int(Sys_Video_GetWidth(r.display))
	r.Glheight = int(Sys_Video_GetHeight(r.display))
}

func (r *Renderer) VID_Update(rects *Vrect_t) bool {
	return r.Sys_Video_Update(r.display, rects)
}

func (r *Renderer) VID_GetKeyEvent(key *input.Key, down *bool) bool {
	return Sys_Video_GetKeyEvent(r.display, key, down) != 0
}

func (r *Renderer) VID_GetMouseMovement() (mousex, mousey int) {
	r.display_mutex.Lock()

	if r.display != nil {
		mousex, mousey = Sys_Video_GetMouseMovement(r.display)
	}

	r.display_mutex.Unlock()

	return mousex, mousey
}

func (r *Renderer) VID_SetMouseGrab(on int) {
	r.mouse_grab_wanted = qmath.Btoi(on != 0)

	r.refresh_mouse_grab_state()
}

func (r *Renderer) VID_SetDeviceGammaRamp(ramps []uint16) {
	Sys_Video_SetGamma(r.display, ramps)
}

func (r *Renderer) VID_HWGammaSupported() bool {
	return Sys_Video_HWGammaSupported(r.display)
}

func (r *Renderer) VID_SetCaption(text string) {
	if r.display != nil {
		r.windowtitle = text

		Sys_Video_SetWindowTitle(r.display, text)
	}
}

// The clipboard text is copied out of SDL right away, so there is nothing
// to free afterwards.
func (r *Renderer) VID_GetClipboardText() string {
	return r.Sys_Video_GetClipboardText(r.display)
}

func (r *Renderer) VID_FreeClipboardText(text string) {
	Sys_Video_FreeClipboardText(r.display, text)
}

func (r *Renderer) VID_SetClipboardText(text string) {
	r.Sys_Video_SetClipboardText(r.display, text)
}

func (r *Renderer) VID_GetWidth() uint {
	return Sys_Video_GetWidth(r.display)
}

func (r *Renderer) VID_GetHeight() uint {
	return Sys_Video_GetHeight(r.display)
}

func (r *Renderer) VID_GetFullscreen() bool {
	return Sys_Video_GetFullscreen(r.display)
}

func (r *Renderer) VID_GetMode() string {
	if Sys_Video_GetFullscreen(r.display) {
		return Sys_Video_GetMode(r.display)
	}

	return ""
}

// VID_Restarted makes the next VID_FocusChanged report a change.
func (r *Renderer) VID_Restarted() {
	r.vid_restarted = 1
}

func (r *Renderer) VID_FocusChanged() bool {
	if r.vid_restarted != 0 {
		r.vid_restarted = 0
		return true
	}

	return Sys_Video_FocusChanged(r.display) != 0
}

func VID_LockBuffer() {
}

func VID_UnlockBuffer() {
}
