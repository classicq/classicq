// Copyright (C) 2026 classicQ contributors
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
	"runtime"
	"unsafe"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/image"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sdl"
	"github.com/classicq/classicq/internal/sys"
)

// vid_sdl.c, the SDL3 side of the video layer. With -nodisplay no window
// is opened and SDL is never called (cqconsole runs headless); the GPU
// layer then has no device and skips its work.

func (r *Renderer) OnChange_vid_vsync(v *cvar.Var, value string) bool {
	v.SetFloatRaw(qtext.ParseFloat(value))
	r.GPU_SetVsync(int(v.Float()))
	return false
}

var vid_vsync = cvar.Var{Name: "vid_vsync", Default: "0", Flags: cvar.Archive}

type sdldisplay struct {
	window *sdl.Window

	width      uint
	height     uint
	dpi_scale  float32
	fullscreen int
	mode       string

	input input.Queue

	focus_changed int
}

func pump_events(d *sdldisplay) {
	var ev sdl.Event

	if d.window == nil {
		return
	}

	for sdl.PollEvent(&ev) {
		switch ev.Type() {
		case sdl.EVENT_QUIT:
			sys.Quit()

		case sdl.EVENT_KEY_DOWN, sdl.EVENT_KEY_UP,
			sdl.EVENT_MOUSE_BUTTON_DOWN, sdl.EVENT_MOUSE_BUTTON_UP,
			sdl.EVENT_MOUSE_WHEEL, sdl.EVENT_MOUSE_MOTION:
			d.input.Handle(&ev)

		case sdl.EVENT_WINDOW_FOCUS_GAINED, sdl.EVENT_WINDOW_FOCUS_LOST:
			d.focus_changed = 1

		case sdl.EVENT_WINDOW_RESIZED, sdl.EVENT_WINDOW_PIXEL_SIZE_CHANGED:
			var dw, dh int32
			sdl.GetWindowSizeInPixels(d.window, &dw, &dh)
			d.width = uint(dw)
			d.height = uint(dh)
		}
	}
}

func (r *Renderer) Sys_Video_CvarInit() {
	vid_vsync.OnChange = r.OnChange_vid_vsync
	cvar.Register(&vid_vsync)
}

func (r *Renderer) Sys_Video_Init() int {
	r.vid_nodisplay = sys.Param("-nodisplay") != 0
	if r.vid_nodisplay {
		return 1
	}

	if sdl.WasInit(sdl.INIT_VIDEO) == 0 {
		if !sdl.InitSubSystem(sdl.INIT_VIDEO) {
			console.Printf("SDL_InitSubSystem(VIDEO) failed: %s\n", sdl.GetError())
			return 0
		}
	}
	return 1
}

func (r *Renderer) Sys_Video_Shutdown() {
	r.GPU_ShutdownAll()

	if r.vid_nodisplay {
		return
	}

	if sdl.WasInit(sdl.INIT_VIDEO) != 0 {
		sdl.QuitSubSystem(sdl.INIT_VIDEO)
	}
}

func (r *Renderer) Sys_Video_Open(mode string, width, height uint, fullscreen int, palette []byte) *sdldisplay {
	d := &sdldisplay{}

	if r.vid_nodisplay {
		d.width = width
		d.height = height
		d.fullscreen = qmath.Btoi(fullscreen != 0)
		d.dpi_scale = 1
		d.mode = fmt.Sprintf("%dx%d", d.width, d.height)
		// the white texture gets its number here, as it does with a device
		r.GPU_Texture_InitTable()
		return d
	}

	if width == 0 || height == 0 {
		dm := sdl.GetCurrentDisplayMode(sdl.GetPrimaryDisplay())
		if dm != nil {
			if width == 0 {
				width = uint(dm.W)
			}
			if height == 0 {
				height = uint(dm.H)
			}
		} else {
			if width == 0 {
				width = 640
			}
			if height == 0 {
				height = 480
			}
		}
	}

	flags := sdl.WINDOW_HIGH_PIXEL_DENSITY | sdl.WINDOW_HIDDEN
	if fullscreen != 0 {
		flags |= sdl.WINDOW_FULLSCREEN
	} else {
		flags |= sdl.WINDOW_RESIZABLE
	}

	d.window = sdl.CreateWindow("classicQ", int32(width), int32(height), flags)
	if d.window == nil {
		console.Printf("SDL_CreateWindow failed: %s\n", sdl.GetError())
		return nil
	}
	sdl.SetWindowPosition(d.window, sdl.WINDOWPOS_CENTERED, sdl.WINDOWPOS_CENTERED)
	sdl.ShowWindow(d.window)

	if runtime.GOOS != "windows" {
		// Windows takes the icon from the exe resource; other platforms get the PNG
		icon_pixels, icon_w, icon_h := image.LoadPNG("icons/256.png", 0, 0)
		if icon_pixels != nil {
			icon := sdl.CreateSurfaceFrom(int32(icon_w), int32(icon_h), sdl.PIXELFORMAT_RGBA32,
				unsafe.Pointer(&icon_pixels[0]), int32(icon_w*4))
			if icon != nil {
				sdl.SetWindowIcon(d.window, icon)
				sdl.DestroySurface(icon)
			}
			runtime.KeepAlive(icon_pixels)
		}
	}

	if r.GPU_Init(d.window, int(vid_vsync.Float())) == 0 {
		sdl.DestroyWindow(d.window)
		return nil
	}

	w, h := int32(width), int32(height)
	sdl.GetWindowSizeInPixels(d.window, &w, &h)
	d.width = uint(w)
	d.height = uint(h)
	d.fullscreen = qmath.Btoi(fullscreen != 0)

	{
		scale := sdl.GetWindowDisplayScale(d.window)
		density := sdl.GetWindowPixelDensity(d.window)

		if scale <= 0.0 {
			scale = 1.0
		}
		if density <= 0.0 {
			density = 1.0
		}

		if scale > density {
			d.dpi_scale = scale
		} else {
			d.dpi_scale = density
		}
		if d.dpi_scale < 1.0 {
			d.dpi_scale = 1.0
		}
	}

	if mode != "" {
		d.mode = qtext.Truncate(mode, 64)
	} else {
		d.mode = fmt.Sprintf("%dx%d", d.width, d.height)
	}

	return d
}

func (r *Renderer) Sys_Video_Close(display *sdldisplay) {
	d := display
	if d == nil {
		return
	}

	r.GPU_Shutdown()
	if d.window != nil {
		sdl.DestroyWindow(d.window)
	}
}

func Sys_Video_GetNumBuffers(display *sdldisplay) uint {
	return 2
}

func (r *Renderer) Sys_Video_Update(display *sdldisplay, rects *vrect_t) bool {
	return r.GPU_EndFrame()
}

func Sys_Video_GetKeyEvent(display *sdldisplay, keynum *input.Key, down *bool) int {
	d := display
	if d == nil {
		return 0
	}

	k, kdown, ok := d.input.Next()
	if !ok {
		pump_events(d)

		k, kdown, ok = d.input.Next()
		if !ok {
			return 0
		}
	}

	*keynum = k
	*down = kdown
	return 1
}

func Sys_Video_GetMouseMovement(display *sdldisplay) (mousex, mousey int) {
	d := display
	if d == nil {
		return 0, 0
	}
	return d.input.Motion()
}

func Sys_Video_GrabMouse(display *sdldisplay, dograb int) {
	d := display
	if d != nil && d.window != nil {
		sdl.SetWindowRelativeMouseMode(d.window, dograb != 0)
	}
}

func Sys_Video_SetWindowTitle(display *sdldisplay, text string) {
	d := display
	if d != nil && d.window != nil {
		sdl.SetWindowTitle(d.window, text)
	}
}

func Sys_Video_GetWidth(display *sdldisplay) uint {
	if display != nil {
		return display.width
	}
	return 0
}

func Sys_Video_GetHeight(display *sdldisplay) uint {
	if display != nil {
		return display.height
	}
	return 0
}

func Sys_Video_GetDPIScale(display *sdldisplay) float32 {
	if display != nil {
		return display.dpi_scale
	}
	return 1.0
}

func Sys_Video_GetFullscreen(display *sdldisplay) bool {
	return display != nil && display.fullscreen != 0
}

func Sys_Video_GetMode(display *sdldisplay) string {
	if display != nil {
		return display.mode
	}
	return ""
}

func Sys_Video_FocusChanged(display *sdldisplay) int {
	d := display
	if d == nil {
		return 0
	}
	v := d.focus_changed
	d.focus_changed = 0
	return v
}

func (r *Renderer) Sys_Video_BeginFrame(display *sdldisplay) {
	d := display
	if d != nil && d.window != nil {
		r.GPU_BeginFrame(uint32(d.width), uint32(d.height))
		return
	}
	if r.vid_nodisplay {
		// nothing presents the frame, so nothing else empties the buffers
		r.Draw2D_FrameReset()
		r.Scene_FrameReset()
	}
}

func Sys_Video_SetGamma(display *sdldisplay, ramps []uint16) {
	// SDL3 dropped gamma ramps; shader gamma path covers it
}

func Sys_Video_HWGammaSupported(display *sdldisplay) bool {
	return false
}

// a NUL terminated string owned by SDL
func cStringFromSDL(p *byte) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

func (r *Renderer) Sys_Video_GetClipboardText(display *sdldisplay) string {
	if r.vid_nodisplay {
		return ""
	}
	p := sdl.GetClipboardText()
	text := cStringFromSDL(p)
	sdl.Free(unsafe.Pointer(p))
	return text
}

func Sys_Video_FreeClipboardText(display *sdldisplay, text string) {
}

func (r *Renderer) Sys_Video_SetClipboardText(display *sdldisplay, text string) {
	if r.vid_nodisplay {
		return
	}
	sdl.SetClipboardText(text)
}
