// Copyright (C) 2006-2007 Mark Olsen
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

package render

import (
	"errors"
	"os"
	"runtime"
	"sync"
	"unsafe"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/image"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sdl"
	"github.com/classicq/classicq/internal/sys"
)

var videoRef = cvar.Var{Name: "vid_ref", Default: "gl", Flags: cvar.ROM}

// The window to open.
var (
	VideoFullscreen = cvar.Var{Name: "vid_fullscreen", Default: "1", Flags: cvar.Archive}
	VideoWidth      = cvar.Var{Name: "vid_width", Default: "640", Flags: cvar.Archive}
	VideoHeight     = cvar.Var{Name: "vid_height", Default: "480", Flags: cvar.Archive}
	VideoMode       = cvar.Var{Name: "vid_mode", Default: "", Flags: cvar.Archive}
)

// GrabWindowedMouse keeps the mouse in the window also where the game does not
// need it.
var GrabWindowedMouse = cvar.Var{Name: "in_grab_windowed_mouse", Default: "0", Flags: cvar.Archive}

// Window is the window of the game with its keyboard and mouse. With
// -nodisplay it has a size and nothing else, and SDL is never called.
type Window struct {
	NoDisplay bool // -nodisplay: no window is opened

	mu           sync.Mutex // the network goroutine asks for the mouse movement
	open         bool
	handle       *sdl.Window
	width        uint
	height       uint
	fullscreen   bool
	input        input.Queue
	focusChanged bool

	// kept for the next window when this one closes
	title      string
	grabWanted bool
	grabbed    bool
}

// Register registers the cvars of the window.
func (w *Window) Register() {
	cvar.SetGroup(cvar.GroupVideo)
	cvar.Register(&videoRef)
	cvar.Register(&VideoFullscreen)
	cvar.Register(&VideoWidth)
	cvar.Register(&VideoHeight)
	cvar.Register(&VideoMode)
	cvar.ResetGroup()
}

// RegisterMouse registers the cvar of the mouse grab.
func (w *Window) RegisterMouse() {
	GrabWindowedMouse.OnChange = w.onGrabWindowedMouse

	cvar.SetGroup(cvar.GroupInputMouse)
	cvar.Register(&GrabWindowedMouse)
	cmd.AddLegacy("_windowed_mouse", "in_grab_windowed_mouse")
	cvar.ResetGroup()
}

func (w *Window) onGrabWindowedMouse(v *cvar.Var, value string) bool {
	v.SetFloatRaw(float32(qtext.Atof(value)))

	w.refreshGrab()

	return false
}

// Init starts the video subsystem of SDL, unless the program runs with
// -nodisplay, and reports whether windows can be opened.
func (w *Window) Init() bool {
	w.NoDisplay = sys.Param("-nodisplay") != 0
	if w.NoDisplay {
		return true
	}

	if sdl.WasInit(sdl.INIT_VIDEO) == 0 && !sdl.InitSubSystem(sdl.INIT_VIDEO) {
		console.Printf("SDL_InitSubSystem(VIDEO) failed: %s\n", sdl.GetError())
		return false
	}
	return true
}

// Shutdown is the other end of Init.
func (w *Window) Shutdown() {
	if !w.NoDisplay && sdl.WasInit(sdl.INIT_VIDEO) != 0 {
		sdl.QuitSubSystem(sdl.INIT_VIDEO)
	}

	w.title = ""
}

// Open opens the window that vid_fullscreen, vid_width and vid_height ask
// for and reports whether there is one. Without a display it only takes
// their size.
func (w *Window) Open() bool {
	fullscreen := int(VideoFullscreen.Float()) != 0
	width := uint(int(VideoWidth.Float()))
	height := uint(int(VideoHeight.Float()))

	var handle *sdl.Window
	if !w.NoDisplay {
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
		if fullscreen {
			flags |= sdl.WINDOW_FULLSCREEN
		} else {
			flags |= sdl.WINDOW_RESIZABLE
		}

		handle = sdl.CreateWindow("classicQ", int32(width), int32(height), flags)
		if handle == nil {
			console.Printf("SDL_CreateWindow failed: %s\n", sdl.GetError())
			return false
		}
		sdl.SetWindowPosition(handle, sdl.WINDOWPOS_CENTERED, sdl.WINDOWPOS_CENTERED)
		sdl.ShowWindow(handle)

		if runtime.GOOS != "windows" {
			// Windows takes the icon from the exe resource; other platforms get the PNG
			setIcon(handle)
		}

		pw, ph := int32(width), int32(height)
		sdl.GetWindowSizeInPixels(handle, &pw, &ph)
		width = uint(pw)
		height = uint(ph)
	}

	w.mu.Lock()
	w.open = true
	w.handle = handle
	w.width = width
	w.height = height
	w.fullscreen = fullscreen
	w.input = input.Queue{}
	w.focusChanged = false
	w.mu.Unlock()

	if w.title != "" {
		w.SetTitle(w.title)
	}

	w.grabbed = false
	w.refreshGrab()

	return true
}

func setIcon(handle *sdl.Window) {
	pixels, width, height, err := image.LoadPNG("icons/256.png", 0, 0)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			console.DPrintf("%v\n", err)
		}
		return
	}

	icon := sdl.CreateSurfaceFrom(int32(width), int32(height), sdl.PIXELFORMAT_RGBA32,
		unsafe.Pointer(&pixels[0]), int32(width*4))
	if icon != nil {
		sdl.SetWindowIcon(handle, icon)
		sdl.DestroySurface(icon)
	}
	runtime.KeepAlive(pixels)
}

// Close closes the window. The graphics device has to let go of it first.
func (w *Window) Close() {
	w.mu.Lock()

	if w.handle != nil {
		sdl.DestroyWindow(w.handle)
	}

	w.open = false
	w.handle = nil
	w.width = 0
	w.height = 0
	w.fullscreen = false
	w.focusChanged = false

	w.mu.Unlock()
}

// Handle returns the SDL window, nil when there is none.
func (w *Window) Handle() *sdl.Window {
	return w.handle
}

// Width is the width of the window in pixels.
func (w *Window) Width() uint {
	return w.width
}

// Height is the height of the window in pixels.
func (w *Window) Height() uint {
	return w.height
}

// Fullscreen reports whether the window is fullscreen.
func (w *Window) Fullscreen() bool {
	return w.fullscreen
}

func (w *Window) pumpEvents() {
	if w.handle == nil {
		return
	}

	var ev sdl.Event
	for sdl.PollEvent(&ev) {
		switch ev.Type() {
		case sdl.EVENT_QUIT:
			sys.Quit()

		case sdl.EVENT_KEY_DOWN, sdl.EVENT_KEY_UP,
			sdl.EVENT_MOUSE_BUTTON_DOWN, sdl.EVENT_MOUSE_BUTTON_UP,
			sdl.EVENT_MOUSE_WHEEL, sdl.EVENT_MOUSE_MOTION:
			w.input.Handle(&ev)

		case sdl.EVENT_WINDOW_FOCUS_GAINED, sdl.EVENT_WINDOW_FOCUS_LOST:
			w.focusChanged = true

		case sdl.EVENT_WINDOW_RESIZED, sdl.EVENT_WINDOW_PIXEL_SIZE_CHANGED:
			var pw, ph int32
			sdl.GetWindowSizeInPixels(w.handle, &pw, &ph)
			w.width = uint(pw)
			w.height = uint(ph)
		}
	}
}

// KeyEvent takes the next key event off the queue of the window, if there is
// one.
func (w *Window) KeyEvent() (key input.Key, down, ok bool) {
	if !w.open {
		return 0, false, false
	}

	key, down, ok = w.input.Next()
	if !ok {
		w.pumpEvents()
		key, down, ok = w.input.Next()
	}
	return key, down, ok
}

// MouseMovement returns how far the mouse has moved since the last call. The
// network goroutine calls it too.
func (w *Window) MouseMovement() (dx, dy int) {
	w.mu.Lock()

	if w.open {
		dx, dy = w.input.Motion()
	}

	w.mu.Unlock()

	return dx, dy
}

// SetMouseGrab says whether the game wants the mouse to itself.
func (w *Window) SetMouseGrab(on bool) {
	w.grabWanted = on

	w.refreshGrab()
}

// refreshGrab holds the mouse in a fullscreen window always and in any other
// when the game wants it and in_grab_windowed_mouse lets it.
func (w *Window) refreshGrab() {
	if !w.open {
		return
	}

	grab := w.fullscreen || (w.grabWanted && GrabWindowedMouse.Float() != 0)
	if grab != w.grabbed {
		w.grabbed = grab
		if w.handle != nil {
			sdl.SetWindowRelativeMouseMode(w.handle, grab)
		}
	}
}

// FocusChanged reports whether the window has gained or lost the focus since
// the last call.
func (w *Window) FocusChanged() bool {
	changed := w.focusChanged
	w.focusChanged = false
	return changed
}

// SetTitle sets the title of the window.
func (w *Window) SetTitle(text string) {
	if !w.open {
		return
	}

	w.title = text
	if w.handle != nil {
		sdl.SetWindowTitle(w.handle, text)
	}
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

// ClipboardText returns the text on the clipboard.
func (w *Window) ClipboardText() string {
	if w.NoDisplay {
		return ""
	}
	p := sdl.GetClipboardText()
	text := cStringFromSDL(p)
	sdl.Free(unsafe.Pointer(p))
	return text
}

// SetClipboardText puts text on the clipboard.
func (w *Window) SetClipboardText(text string) {
	if w.NoDisplay {
		return
	}
	sdl.SetClipboardText(text)
}
