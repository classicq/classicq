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

	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
	"github.com/classicq/classicq/internal/window"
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
	NumPages      int
	RecalcView    bool // the size of the view has to be worked out again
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

// The size of the 2D canvas, zero for one worked out from the window.
var (
	VideoConWidth  = cvar.Var{Name: "vid_conwidth", Default: "0", Flags: cvar.Archive}
	VideoConHeight = cvar.Var{Name: "vid_conheight", Default: "0", Flags: cvar.Archive}
)

func (r *Renderer) setConSize() {
	var N int
	var autoW, autoH int

	if r.window != nil {
		r.displayWidth = uint32(r.window.Width())
		r.displayHeight = uint32(r.window.Height())
	} else {
		r.displayWidth = 320
		r.displayHeight = 240
	}

	// integer multiplier; >=720p uses N >= 2, lower keeps native raster
	if r.displayHeight >= 720 {
		N = max((int(r.displayHeight)+180)/360, 2)
		autoW = int(r.displayWidth) / N
		autoH = int(r.displayHeight) / N
	} else {
		autoW = int(r.displayWidth)
		autoH = int(r.displayHeight)
	}

	if r.conWidthSet {
		conWidth := int(VideoConWidth.Float())
		conWidth &^= 7
		if conWidth < 320 {
			conWidth = 320
		}
		r.ConWidth = uint32(conWidth)
	} else {
		r.ConWidth = uint32(autoW)
	}

	if r.conHeightSet {
		conHeight := max(int(VideoConHeight.Float()), 200)
		r.ConHeight = uint32(conHeight)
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

	r.RecalcView = true
}

// CheckResize follows the window when its size has changed: the 2D canvas and
// the view are worked out again. Call it once per frame.
func (r *Renderer) CheckResize() {
	if r.window == nil {
		return
	}

	width := uint32(r.window.Width())
	height := uint32(r.window.Height())
	if width == 0 || height == 0 || (width == r.displayWidth && height == r.displayHeight) {
		return
	}

	r.setConSize()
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
}

// Shutdown is the other end of Init.
func (r *Renderer) Shutdown() {
	r.shutdownDeviceAll()
}

// RegisterVideo registers the cvars of the 2D canvas and of the vsync.
func (r *Renderer) RegisterVideo() {
	VideoConWidth.OnChange = r.onConWidth
	VideoConHeight.OnChange = r.onConHeight
	vsync.OnChange = r.onVsync

	cvar.SetGroup(cvar.GroupVideo)
	cvar.Register(&VideoConWidth)
	cvar.Register(&VideoConHeight)
	cvar.ResetGroup()
	cvar.Register(&vsync)
}

// Open starts drawing into w and loads what the renderer draws with. It
// returns the gamma of the command line and whether one was given.
func (r *Renderer) Open(w *window.Window) (float32, bool) {
	if w.Handle() == nil {
		// the white texture gets its number here, as it does with a device
		r.initTextureTable()
	} else if r.initDevice(w.Handle(), int(vsync.Float())) == 0 {
		sys.Fatalf("unable to open a display")
	}
	r.window = w

	r.NumPages = 2

	r.setConSize()

	r.init3D()

	gamma, given := r.checkGamma(r.gamePalette)
	r.setPalette(r.gamePalette)

	r.RecalcView = true // force a surface cache flush

	r.loadEffectTextures()
	r.initParticleTextures()

	r.loadPictures()

	return gamma, given
}

// IsOpen reports whether there is a window to draw into.
func (r *Renderer) IsOpen() bool {
	return r.window != nil
}

// Close frees what Open loaded and lets go of the window.
func (r *Renderer) Close() {
	r.freePictures()

	if r.window != nil {
		r.shutdown3D()
		r.shutdownDevice()

		r.window = nil
	}
}

// BeginFrame starts a frame and takes its size from the window.
func (r *Renderer) BeginFrame() {
	w := r.window
	if w.Handle() != nil {
		r.beginDeviceFrame(uint32(w.Width()), uint32(w.Height()))
	} else {
		// nothing presents the frame, so nothing else empties the buffers
		r.resetUI()
		r.resetBatches()
	}

	r.FrameWidth = int(w.Width())
	r.FrameHeight = int(w.Height())
}

// EndFrame sends the frame to the device and reports whether it went out.
func (r *Renderer) EndFrame() bool {
	return r.endDeviceFrame()
}
