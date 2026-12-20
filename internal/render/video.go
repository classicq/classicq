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

// Rect is a rectangle of the screen.
type Rect struct {
	X, Y, Width, Height int
}

// Video is the size of the display and of the 2D canvas laid over it. The 2D
// drawing calls take canvas coordinates, ConWidth by ConHeight, whatever the
// window measures in pixels.
type Video struct {
	displayWidth  uint32
	displayHeight uint32
	aspect        float32 // width / height -- < 0 is taller than wide
	NumPages      int
	RecalcView    int // if true, recalc vid-based stuff
	ConWidth      uint32
	ConHeight     uint32
}

func (r *Renderer) onConWidth(v *cvar.Var, value string) bool {
	v.SetFloatRaw(qtext.ParseFloat(value))

	r.conWidthSet = v.Float() > 0.5

	r.setConSize()

	return false
}

func (r *Renderer) onConHeight(v *cvar.Var, value string) bool {
	v.SetFloatRaw(qtext.ParseFloat(value))

	r.conHeightSet = v.Float() > 0.5

	r.setConSize()

	return false
}

func (r *Renderer) onGrabWindowedMouse(v *cvar.Var, value string) bool {
	v.SetFloatRaw(float32(qtext.Atof(value)))

	r.refreshMouseGrab()

	return false
}

var videoRef = cvar.Var{Name: "vid_ref", Default: "gl", Flags: cvar.ROM}

// The display to open.
var (
	VideoFullscreen = cvar.Var{Name: "vid_fullscreen", Default: "1", Flags: cvar.Archive}
	VideoWidth      = cvar.Var{Name: "vid_width", Default: "640", Flags: cvar.Archive}
	VideoHeight     = cvar.Var{Name: "vid_height", Default: "480", Flags: cvar.Archive}
	VideoMode       = cvar.Var{Name: "vid_mode", Default: "", Flags: cvar.Archive}
)

// The size of the 2D canvas, zero for one worked out from the window.
var (
	VideoConWidth  = cvar.Var{Name: "vid_conwidth", Default: "0", Flags: cvar.Archive}
	VideoConHeight = cvar.Var{Name: "vid_conheight", Default: "0", Flags: cvar.Archive}
)

// GrabWindowedMouse keeps the mouse in the window also where the game does not
// need it.
var GrabWindowedMouse = cvar.Var{Name: "in_grab_windowed_mouse", Default: "0", Flags: cvar.Archive}

func (r *Renderer) setConSize() {
	var N int
	var autoW, autoH int

	if r.display != nil {
		r.displayWidth = uint32(displayWidth(r.display))
		r.displayHeight = uint32(displayHeight(r.display))
	} else {
		r.displayWidth = 320
		r.displayHeight = 240
	}

	// integer multiplier; >=720p uses N >= 2, lower keeps native raster
	if r.displayHeight >= 720 {
		N = (int(r.displayHeight) + 180) / 360
		if N < 2 {
			N = 2
		}
		autoW = int(r.displayWidth) / N
		autoH = int(r.displayHeight) / N
	} else {
		autoW = int(r.displayWidth)
		autoH = int(r.displayHeight)
	}

	if r.conWidthSet {
		conwidth := int(VideoConWidth.Float())
		conwidth &^= 7
		if conwidth < 320 {
			conwidth = 320
		}
		r.ConWidth = uint32(conwidth)
	} else {
		r.ConWidth = uint32(autoW)
	}

	if r.conHeightSet {
		conheight := int(VideoConHeight.Float())
		if conheight < 200 {
			conheight = 200
		}
		r.ConHeight = uint32(conheight)
	} else if r.conWidthSet {
		r.ConHeight = uint32(int(r.ConWidth) * int(r.displayHeight) / int(r.displayWidth))
	} else {
		r.ConHeight = uint32(autoH)
	}

	if int(r.ConWidth) > int(r.displayWidth) {
		r.ConWidth = r.displayWidth
	}

	if int(r.ConHeight) > int(r.displayHeight) {
		r.ConHeight = r.displayHeight
	}

	// store applied auto values as cvar defaultvalue so cfg_save skips them
	if !r.conWidthSet {
		buf := fmt.Sprintf("%d", r.ConWidth)
		if VideoConWidth.String() != buf {
			VideoConWidth.SetStringRaw(buf)
			VideoConWidth.SetFloatRaw(float32(r.ConWidth))
		}
		if VideoConWidth.Default != buf {
			VideoConWidth.Default = buf
		}
	}
	if !r.conHeightSet {
		buf := fmt.Sprintf("%d", r.ConHeight)
		if VideoConHeight.String() != buf {
			VideoConHeight.SetStringRaw(buf)
			VideoConHeight.SetFloatRaw(float32(r.ConHeight))
		}
		if VideoConHeight.Default != buf {
			VideoConHeight.Default = buf
		}
	}

	r.RecalcView = 1
}

// CheckResize follows the window when its size has changed: the 2D canvas and
// the view are worked out again. Call it once per frame.
func (r *Renderer) CheckResize() {
	if r.display == nil {
		return
	}

	w := uint32(displayWidth(r.display))
	h := uint32(displayHeight(r.display))
	if w == 0 || h == 0 || (w == r.displayWidth && h == r.displayHeight) {
		return
	}

	r.setConSize()
}

func (r *Renderer) refreshMouseGrab() {
	if r.display == nil {
		return
	}

	newstate := 0

	if displayFullscreen(r.display) || (r.mouseGrabWanted != 0 && GrabWindowedMouse.Float() != 0) {
		newstate = 1
	}

	if newstate != r.mouseGrabbed {
		r.mouseGrabbed = newstate
		grabMouse(r.display, r.mouseGrabbed)
	}
}

// Init gives the renderer the game palette and sets what does not start
// at zero. It runs once, before the display opens.
func (r *Renderer) Init(palette []byte) {
	r.gamePalette = palette
	r.Gamma = 1
	r.postGamma = 1
	r.postContrast = 1
	r.crtGamma = 1

	r.nextTexNum = 1
	r.boundTexture = -1

	r.fontColour = [4]byte{255, 255, 255, 255}
	r.menuPlayerTop = -1
	r.menuPlayerBottom = -1

	r.runPipe = -1
	r.skyChainTail = &r.skyChain
	r.waterChainTail = &r.waterChain
	r.flatChainTail = &r.flatChain
	r.currentMVP = r.viewProj[:]
	r.shadeDots = &vertexNormalDots[0]

	if r.initDisplay() == 0 {
		sys.Fatalf("Sys_Video_Init() failed")
	}
}

// Shutdown is the other end of Init.
func (r *Renderer) Shutdown() {
	r.shutdownDisplay()

	r.windowTitle = ""
}

// RegisterVideo registers the cvars of the display.
func (r *Renderer) RegisterVideo() {
	VideoConWidth.OnChange = r.onConWidth
	VideoConHeight.OnChange = r.onConHeight
	GrabWindowedMouse.OnChange = r.onGrabWindowedMouse

	cvar.SetGroup(cvar.GroupVideo)
	cvar.Register(&videoRef)
	cvar.Register(&VideoFullscreen)
	cvar.Register(&VideoWidth)
	cvar.Register(&VideoHeight)
	cvar.Register(&VideoMode)
	cvar.Register(&VideoConWidth)
	cvar.Register(&VideoConHeight)

	cvar.SetGroup(cvar.GroupInputMouse)
	cvar.Register(&GrabWindowedMouse)
	cmd.AddLegacy("_windowed_mouse", "in_grab_windowed_mouse")
	cvar.ResetGroup()

	r.registerDisplay()
}

// Open opens the display and loads what the renderer draws with. It
// returns the gamma of the command line and whether one was given.
func (r *Renderer) Open() (float32, bool) {
	fullscreen := int(VideoFullscreen.Float())
	width := int(VideoWidth.Float())
	height := int(VideoHeight.Float())

	r.aspect = float32(float64(float32(height)/float32(width)) * (320.0 / 240.0))

	r.displayMu.Lock()
	r.display = r.openDisplay(VideoMode.String(), uint(width), uint(height), fullscreen, r.gamePalette)
	r.displayMu.Unlock()
	if r.display != nil {
		r.NumPages = int(displayBuffers(r.display))

		r.setConSize()

		if r.windowTitle != "" {
			setWindowTitle(r.display, r.windowTitle)
		}

		r.mouseGrabbed = 2
		r.refreshMouseGrab()

		r.init3D()

		gamma, given := r.checkGamma(r.gamePalette)
		r.setPalette(r.gamePalette)

		r.RecalcView = 1 // force a surface cache flush

		r.loadEffectTextures()
		r.initParticleTextures()

		r.loadPictures()

		return gamma, given
	}

	sys.Fatalf("VID: Unable to open a display\n")
	return 0, false
}

// IsOpen reports whether there is a display.
func (r *Renderer) IsOpen() bool {
	return r.display != nil
}

// Close frees what Open loaded and closes the display.
func (r *Renderer) Close() {
	r.displayMu.Lock()

	r.freePictures()

	if r.display != nil {
		r.shutdown3D()
		r.closeDisplay(r.display)

		r.display = nil
	}

	r.displayMu.Unlock()
}

// BeginFrame starts a frame and takes its size from the window.
func (r *Renderer) BeginFrame() {
	r.beginDisplayFrame(r.display)

	r.FrameWidth = int(displayWidth(r.display))
	r.FrameHeight = int(displayHeight(r.display))
}

// EndFrame sends the frame to the device and reports whether it went out.
func (r *Renderer) EndFrame(rects *Rect) bool {
	return r.endDisplayFrame(r.display, rects)
}

// KeyEvent takes the next key event off the queue of the window, if there is
// one.
func (r *Renderer) KeyEvent(key *input.Key, down *bool) bool {
	return displayKeyEvent(r.display, key, down) != 0
}

// MouseMovement returns how far the mouse has moved since the last call. The
// network goroutine calls it too.
func (r *Renderer) MouseMovement() (mousex, mousey int) {
	r.displayMu.Lock()

	if r.display != nil {
		mousex, mousey = displayMouseMovement(r.display)
	}

	r.displayMu.Unlock()

	return mousex, mousey
}

// SetMouseGrab says whether the game wants the mouse to itself.
func (r *Renderer) SetMouseGrab(on int) {
	r.mouseGrabWanted = qmath.Btoi(on != 0)

	r.refreshMouseGrab()
}

// SetGammaRamp is for a display with gamma ramps. SDL has none and the post
// pass does the gamma.
func (r *Renderer) SetGammaRamp(ramps []uint16) {
	setDisplayGamma(r.display, ramps)
}

// HWGammaSupported reports whether the display has gamma ramps.
func (r *Renderer) HWGammaSupported() bool {
	return displayHWGamma(r.display)
}

// SetCaption sets the title of the window.
func (r *Renderer) SetCaption(text string) {
	if r.display != nil {
		r.windowTitle = text

		setWindowTitle(r.display, text)
	}
}

// ClipboardText returns the text on the clipboard.
func (r *Renderer) ClipboardText() string {
	return r.displayClipboardText(r.display)
}

// SetClipboardText puts text on the clipboard.
func (r *Renderer) SetClipboardText(text string) {
	r.setDisplayClipboardText(r.display, text)
}

// WindowWidth is the width of the window in pixels.
func (r *Renderer) WindowWidth() uint {
	return displayWidth(r.display)
}

// WindowHeight is the height of the window in pixels.
func (r *Renderer) WindowHeight() uint {
	return displayHeight(r.display)
}

// Fullscreen reports whether the display is fullscreen.
func (r *Renderer) Fullscreen() bool {
	return displayFullscreen(r.display)
}

// Mode is the fullscreen mode of the display, empty in a window.
func (r *Renderer) Mode() string {
	if displayFullscreen(r.display) {
		return displayMode(r.display)
	}

	return ""
}

// Restarted makes the next FocusChanged report a change.
func (r *Renderer) Restarted() {
	r.justRestarted = 1
}

// FocusChanged reports whether the window has gained or lost the focus since
// the last call.
func (r *Renderer) FocusChanged() bool {
	if r.justRestarted != 0 {
		r.justRestarted = 0
		return true
	}

	return displayFocusChanged(r.display) != 0
}
