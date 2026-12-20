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
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/image"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

const maxUIBatches = 4096

func (r *Renderer) resetUI() {
	r.numUIVerts = 0
	r.numUIBatches = 0
	r.warnedOverflow = 0
}

func (r *Renderer) uiQuad(texnum, alphatest int,
	x0, y0, x1, y1 float32,
	s0, t0, s1, t1 float32,
	rgba [4]byte) {
	var b *uiBatch
	ow := float32(r.ConWidth)
	oh := float32(r.ConHeight)

	if r.numUIVerts+6 > maxUIVerts || r.numUIBatches >= maxUIBatches {
		if r.warnedOverflow == 0 {
			console.Printf("Draw2D: batch overflow\n")
			r.warnedOverflow = 1
		}
		return
	}

	if r.numUIBatches != 0 {
		b = &r.uiBatches[r.numUIBatches-1]
	}
	if b == nil || b.texNum != texnum || b.alphaTest != alphatest ||
		b.orthoW != ow || b.orthoH != oh {
		b = &r.uiBatches[r.numUIBatches]
		r.numUIBatches++
		b.texNum = texnum
		b.alphaTest = alphatest
		b.firstVert = r.numUIVerts
		b.numVerts = 0
		b.orthoW = ow
		b.orthoH = oh
	}

	v := r.uiVerts[r.numUIVerts : r.numUIVerts+6]

	v[0] = uiVertex{x: x0, y: y0, u: s0, v: t0, rgba: rgba}
	v[1] = uiVertex{x: x1, y: y0, u: s1, v: t0, rgba: rgba}
	v[2] = uiVertex{x: x1, y: y1, u: s1, v: t1, rgba: rgba}
	v[3] = uiVertex{x: x0, y: y0, u: s0, v: t0, rgba: rgba}
	v[4] = uiVertex{x: x1, y: y1, u: s1, v: t1, rgba: rgba}
	v[5] = uiVertex{x: x0, y: y1, u: s0, v: t1, rgba: rgba}

	r.numUIVerts += 6
	b.numVerts += 6
}

func (r *Renderer) usedUIVerts() []uiVertex {
	return r.uiVerts[:r.numUIVerts]
}

func (r *Renderer) usedUIBatches() []uiBatch {
	return r.uiBatches[:r.numUIBatches]
}

// What LoadPicture returns for a missing image: nil or a stand-in picture.
const (
	NoFallback = iota
	DummyFallback
)

// Picture is an image loaded for 2D drawing.
type Picture struct {
	texNum      int
	width       uint
	height      uint
	widthScale  float32
	heightScale float32

	texCoords [4 * 2]float32
}

var colourWhite = [4]byte{255, 255, 255, 255}

var crosshairImage = cvar.Var{Name: "crosshairimage", Default: ""}
var consoleFont = cvar.Var{Name: "gl_consolefont", Default: "classicq"}
var crosshairAlpha = cvar.Var{Name: "crosshairalpha", Default: "1"}
var smoothFont = cvar.Var{Name: "gl_smoothfont", Default: "0"}

// The crosshair: its kind, colour and size and its offset from the middle of
// the view. The client registers them among its own.
var (
	Crosshair      = cvar.Var{Name: "crosshair", Default: "2", Flags: cvar.Archive}
	CrosshairColor = cvar.Var{Name: "crosshaircolor", Default: "79", Flags: cvar.Archive}
	CrosshairSize  = cvar.Var{Name: "crosshairsize", Default: "0.4"}
	CrossX         = cvar.Var{Name: "cl_crossx", Default: "0", Flags: cvar.Archive}
	CrossY         = cvar.Var{Name: "cl_crossy", Default: "0", Flags: cvar.Archive}
)

const numCrosshairs = 6

const (
	customNone  = 0
	customText  = 1
	customImage = 2
)

var crosshairData = [numCrosshairs][64]byte{
	{
		0xff, 0xff, 0xff, 0xfe, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xfe, 0xff, 0xff, 0xff, 0xff,
		0xfe, 0xff, 0xfe, 0xff, 0xfe, 0xff, 0xfe, 0xff,
		0xff, 0xff, 0xff, 0xfe, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xfe, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
	},

	{
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xfe, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xfe, 0xfe, 0xfe, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xfe, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
	},

	{
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xfe, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
	},

	{
		0xfe, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xfe,
		0xff, 0xfe, 0xff, 0xff, 0xff, 0xff, 0xfe, 0xff,
		0xff, 0xff, 0xfe, 0xff, 0xff, 0xfe, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xfe, 0xff, 0xff, 0xfe, 0xff, 0xff,
		0xff, 0xfe, 0xff, 0xff, 0xff, 0xff, 0xfe, 0xff,
		0xfe, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xfe,
	},

	{
		0xff, 0xff, 0xfe, 0xfe, 0xfe, 0xff, 0xff, 0xff,
		0xff, 0xfe, 0xff, 0xfe, 0xff, 0xfe, 0xff, 0xff,
		0xfe, 0xfe, 0xff, 0xfe, 0xff, 0xfe, 0xfe, 0xff,
		0xfe, 0xfe, 0xfe, 0xfe, 0xfe, 0xfe, 0xfe, 0xff,
		0xfe, 0xff, 0xfe, 0xfe, 0xfe, 0xff, 0xfe, 0xff,
		0xff, 0xfe, 0xff, 0xff, 0xff, 0xfe, 0xff, 0xff,
		0xff, 0xff, 0xfe, 0xfe, 0xfe, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
	},

	{
		0xff, 0xff, 0xfe, 0xfe, 0xfe, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xfe, 0xff, 0xff, 0xff, 0xff, 0xff, 0xfe, 0xff,
		0xfe, 0xff, 0xff, 0xfe, 0xff, 0xff, 0xfe, 0xff,
		0xfe, 0xff, 0xff, 0xff, 0xff, 0xff, 0xfe, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xfe, 0xfe, 0xfe, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
	},
}

func (r *Renderer) setupFontSmoothing() {
	if r.charTexture == 0 {
		return
	}

	prefs := 0
	if smoothFont.Float() != 0 {
		prefs = prefLinear
	}
	r.setTexturePrefs(r.charTexture, prefs)
}

func (r *Renderer) onSmoothFont(v *cvar.Var, value string) bool {
	if r.drawInited != 0 {
		v.SetFloatRaw(qtext.ParseFloat(value))

		r.setupFontSmoothing()
	}

	return false
}

func (r *Renderer) loadCrosshairImage(s string) {
	if r.crosshairPic != nil {
		r.FreePicture(r.crosshairPic)
		r.crosshairPic = nil
	}

	r.customCrosshair &^= customImage

	if s != "" {
		pic := r.LoadPicture(fmt.Sprintf("crosshairs/%s", s), NoFallback)
		if pic != nil {
			// force NEAREST, keep clamp
			r.setTexturePrefs(pic.texNum, prefClamp)
			r.crosshairPic = pic
			r.customCrosshair |= customImage
		} else {
			console.Printf("Couldn't load image %s\n", s)
		}
	}

	r.recalcCrosshair()
}

func (r *Renderer) onCrosshairImage(v *cvar.Var, s string) bool {
	if r.drawInited != 0 {
		r.loadCrosshairImage(s)
	}

	return false
}

func (r *Renderer) initCustomCrosshair() {
	i := 0

	r.customCrosshair = customNone

	r.loadCrosshairImage(crosshairImage.String())

	f, flen := fs.Open("crosshairs/crosshair.txt")
	if flen == -1 {
		return
	}

	data := make([]byte, flen)
	n, _ := io.ReadFull(f, data)
	f.Close()
	data = data[:n]

	for p := 0; i < 64; p++ {
		if p >= len(data) {
			console.Printf("Invalid format in crosshair.txt (Need 64 X's and O's)\n")
			return
		}
		c := data[p]
		if qtext.IsSpace(c) {
			continue
		}
		if qtext.ToLower(c) != 'x' && qtext.ToLower(c) != 'o' {
			console.Printf("Invalid format in crosshair.txt (Only X's and O's and whitespace permitted)\n")
			return
		}
		if c == 'x' || c == 'X' {
			r.customCrosshairData[i] = 0xfe
		} else {
			r.customCrosshairData[i] = 0xff
		}
		i++
	}
	r.crosshairTextTexture = r.loadTexture("", 8, 8, r.customCrosshairData[:], texAlpha, 1)
	r.setTexturePrefs(r.crosshairTextTexture, 0)
	r.customCrosshair |= customText
}

// ViewRectChanged takes the rectangle of the 3D view, which the crosshair is
// centred in.
func (r *Renderer) ViewRectChanged(view Rect) {
	r.crosshairView = view
	r.recalcCrosshair()
}

func (r *Renderer) loadCharset(name string) int {
	if qtext.CompareFold(name, "original") == 0 {
		var buf [128 * 256]byte

		// blank rows between character rows keep LINEAR from bleeding
		for i := range buf {
			buf[i] = 255
		}
		src := 0
		dest := 0
		for i := 0; i < 16; i++ {
			copy(buf[dest:dest+128*8], r.drawChars[src:src+128*8])
			src += 128 * 8
			dest += 128 * 8 * 2
		}
		r.charTexture = r.loadTexture("pic:charset", 128, 256, buf[:], texAlpha, 1)
	} else if texnum := r.loadCharsetImage(fmt.Sprintf("textures/charsets/%s", name), "pic:charset"); texnum != 0 {
		r.charTexture = texnum
	} else {
		console.Printf("Couldn't load charset \"%s\"\n", name)
		return 1
	}

	r.setupFontSmoothing()

	return 0
}

func (r *Renderer) onConsoleFont(v *cvar.Var, value string) bool {
	if r.drawInited != 0 {
		return r.loadCharset(value) != 0
	}

	return false
}

func loadCharsetCommand() {
	switch qtext.Argc() {
	case 1:
		console.Printf("Current charset is \"%s\"\n", consoleFont.String())
	case 2:
		consoleFont.Set(qtext.Argv(1))
	default:
		console.Printf("Usage: %s <charset>\n", qtext.Argv(0))
	}
}

func (r *Renderer) initCharset() {
	r.drawChars = r.Wad.Lump("conchars")
	for i := 0; i < 256*64; i++ {
		if r.drawChars[i] == 0 {
			r.drawChars[i] = 255
		}
	}

	r.loadCharset(consoleFont.String())

	if r.charTexture == 0 {
		consoleFont.Set("original")
		r.loadCharset(consoleFont.String())
	}

	if r.charTexture == 0 {
		sys.Fatalf("Draw_InitCharset: Couldn't load charset")
	}
}

func registerDraw2D() {
	cmd.AddCommand("loadcharset", loadCharsetCommand)

	cvar.SetGroup(cvar.GroupConsole)
	cvar.Register(&smoothFont)
	cvar.Register(&consoleFont)

	cvar.SetGroup(cvar.GroupCrosshair)
	cvar.Register(&crosshairImage)
	cvar.Register(&crosshairAlpha)

	cvar.ResetGroup()

	registerTextures()
}

var dummyPictureData = []byte{
	0xff, 0xff, 0xff, 0xff,
	0x00, 0x00, 0x00, 0xff,
	0x00, 0x00, 0x00, 0xff,
	0xff, 0xff, 0xff, 0xff,
}

func (r *Renderer) createDummyPicture() {
	r.dummyPicture = &Picture{}
	r.dummyPicture.texNum = r.nextTexNum
	r.nextTexNum++

	r.dummyPicture.width = 2
	r.dummyPicture.height = 2

	r.dummyPicture.widthScale = 1
	r.dummyPicture.heightScale = 1

	r.dummyPicture.texCoords = [8]float32{0, 0, 1, 0, 1, 1, 0, 1}

	tex := r.createTextureRGBA(dummyPictureData, 2, 2, 0)
	r.setTexture(r.dummyPicture.texNum, tex, 2, 2, prefClamp)
}

func (r *Renderer) deleteDummyPicture() {
	r.dummyPicture = nil
}

func (r *Renderer) init2D() {
	r.initCharset()

	for i := 0; i < numCrosshairs; i++ {
		r.crosshairTextures[i] = r.loadTexture("", 8, 8, crosshairData[i][:], texAlpha, 1)
		r.setTexturePrefs(r.crosshairTextures[i], 0)
	}
	r.initCustomCrosshair()

	r.recalcCrosshair()

	r.createDummyPicture()

	r.drawInited = 1
}

func (r *Renderer) shutdown2D() {
	if r.crosshairPic != nil {
		r.FreePicture(r.crosshairPic)
		r.crosshairPic = nil
	}

	r.deleteDummyPicture()

	r.drawInited = 0
}

func (r *Renderer) setTextColor(red, green, blue int) {
	r.fontColour[0] = byte(red | (red << 4))
	r.fontColour[1] = byte(green | (green << 4))
	r.fontColour[2] = byte(blue | (blue << 4))
}

// Draws one 8*8 graphics character with 0 being transparent.
// It can be clipped to the top of the screen to allow the console to be smoothly scrolled off.
func (r *Renderer) drawCharacter(x, y int, num byte) {
	frow := float32(float64(num>>4) * 0.0625)
	fcol := float32(float64(num&15) * 0.0625)

	colour := colourWhite
	if r.colouredText != 0 {
		colour = r.fontColour
	}
	r.uiQuad(r.charTexture, 1,
		float32(x), float32(y), float32(x+8), float32(y+8),
		fcol, frow, fcol+0.0625, frow+0.03125,
		colour)
}

// BeginText starts a run of text drawing; runs nest.
func (r *Renderer) BeginText() {
	r.textRendering++
}

// EndText ends a run of text drawing. The outermost one puts the text colour
// back.
func (r *Renderer) EndText() {
	r.textRendering--

	if r.textRendering == 0 {
		r.colouredText = 0
	}
}

func (r *Renderer) beginColoredText() {
	if r.textRendering == 0 {
		r.colouredText = 1
	}

	r.textRendering++
}

func (r *Renderer) endColoredText() {
	r.EndText()
	r.fontColour = [4]byte{255, 255, 255, 255}
}

func (r *Renderer) recalcCrosshair() {
	var ofs1, ofs2 float32

	x := float32(r.crosshairView.X+r.crosshairView.Width/2) + CrossX.Float()
	y := float32(r.crosshairView.Y+r.crosshairView.Height/2) + CrossY.Float()

	c := r.stringToRGB(CrosshairColor.String())

	r.crosshairRGBA[0] = c[0]
	r.crosshairRGBA[1] = c[1]
	r.crosshairRGBA[2] = c[2]
	r.crosshairRGBA[3] = byte(qtext.Bound(float32(0), crosshairAlpha.Float(), float32(1)) * 255)

	if r.customCrosshair&customImage != 0 {
		r.crosshairTexNum = r.crosshairPic.texNum
		ofs1 = 4 - 4.0/16
		ofs2 = 4 + 4.0/16
	} else {
		if Crosshair.Float() >= 2 {
			// C indexes the table unchecked; DrawCrosshair only uses it in range
			if idx := int(Crosshair.Float()) - 2; idx < numCrosshairs {
				r.crosshairTexNum = r.crosshairTextures[idx]
			} else {
				r.crosshairTexNum = 0
			}
		} else {
			r.crosshairTexNum = r.crosshairTextTexture
		}
		ofs1 = 3.5
		ofs2 = 4.5
	}
	ofs1 *= float32(r.ConWidth/320) * qtext.Bound(float32(0), CrosshairSize.Float(), float32(20))
	ofs2 *= float32(r.ConWidth/320) * qtext.Bound(float32(0), CrosshairSize.Float(), float32(20))

	r.crosshairX0 = x - ofs1
	r.crosshairY0 = y - ofs1
	r.crosshairX1 = x + ofs2
	r.crosshairY1 = y + ofs2
}

func (r *Renderer) crosshairChanged(v *cvar.Var) {
	r.recalcCrosshair()
}

// DrawCrosshair draws the crosshair the crosshair cvars describe in the middle
// of the view.
func (r *Renderer) DrawCrosshair() {
	if (Crosshair.Float() >= 2 && Crosshair.Float() <= numCrosshairs+1) ||
		(r.customCrosshair&customText != 0 && Crosshair.Float() == 1) ||
		r.customCrosshair&customImage != 0 {
		if crosshairAlpha.Float() == 0 {
			return
		}

		r.uiQuad(r.crosshairTexNum, 0,
			r.crosshairX0, r.crosshairY0, r.crosshairX1, r.crosshairY1,
			0, 0, 1, 1,
			r.crosshairRGBA)
	} else if Crosshair.Float() != 0 {
		r.DrawCharacter(int(float32(r.crosshairView.X+r.crosshairView.Width/2-4)+CrossX.Float()),
			int(float32(r.crosshairView.Y+r.crosshairView.Height/2-4)+CrossY.Float()), '+')
	}
}

func (r *Renderer) alphaFillRGB(x, y, w, h int, red, green, blue, alpha float32) {
	var col [4]byte

	alpha = qtext.Bound(float32(0), alpha, float32(1))

	if alpha == 0 {
		return
	}

	col[0] = byte(red * 255)
	col[1] = byte(green * 255)
	col[2] = byte(blue * 255)
	col[3] = byte(alpha * 255)

	r.uiQuad(r.whiteTexture(), 0, float32(x), float32(y), float32(x+w), float32(y+h), 0, 0, 1, 1, col)
}

// AlphaFill blends the palette colour c over a rectangle.
func (r *Renderer) AlphaFill(x, y, w, h int, c int, alpha float32) {
	red := float32(float64(r.gamePalette[c*3+0]) / 255.0)
	green := float32(float64(r.gamePalette[c*3+1]) / 255.0)
	blue := float32(float64(r.gamePalette[c*3+2]) / 255.0)

	r.alphaFillRGB(x, y, w, h, red, green, blue, alpha)
}

// Fill paints a rectangle in the palette colour c.
func (r *Renderer) Fill(x, y, w, h int, c int) {
	r.AlphaFill(x, y, w, h, c, 1)
}

// FadeScreen darkens the screen behind the menu and reports whether it drew
// anything.
func (r *Renderer) FadeScreen() bool {
	var col [4]byte

	alpha := qtext.Bound(float32(0), menuAlpha.Float(), float32(1))
	if alpha == 0 {
		return false
	}

	col[3] = byte(alpha * 255)

	r.uiQuad(r.whiteTexture(), 0, 0, 0, float32(r.ConWidth), float32(r.ConHeight), 0, 0, 1, 1, col)

	return true
}

// a wad picture: int width, short height, then the pixels
func (r *Renderer) loadWadPicture(name string, rwidth, rheight *uint) []byte {
	data := r.Wad.Lump(name)

	if data != nil { /* Always true, Quake sucks. */
		width := uint(int32(binary.LittleEndian.Uint32(data)))
		height := uint(int16(binary.LittleEndian.Uint16(data[4:])))

		if width < 32768 && height < 32768 {
			newdata := make([]byte, width*height)
			copy(newdata, data[8:8+width*height])
			*rwidth = width
			*rheight = height
			return newdata
		}
	}

	return nil
}

func loadLmpPicture(fh *os.File, rwidth, rheight *uint) []byte {
	var header [8]byte

	if _, err := io.ReadFull(fh, header[:]); err == nil {
		width := uint(int32(binary.LittleEndian.Uint32(header[:])))
		height := uint(int32(binary.LittleEndian.Uint32(header[4:])))

		if width < 32768 && height < 32768 {
			size := width * height

			data := make([]byte, size)
			if _, err := io.ReadFull(fh, data); err == nil {
				*rwidth = width
				*rheight = height

				return data
			}
		}
	}

	return nil
}

func (r *Renderer) paletteToRGBA(source []byte, width, height uint) []byte {
	if width == 0 || height == 0 || width >= 32768 || height >= 32768 {
		return nil
	}

	n := width * height
	dst := make([]byte, n*4)
	for i := uint(0); i < n; i++ {
		v := r.paletteRGBA[source[i]]
		dst[i*4+0] = byte(v)
		dst[i*4+1] = byte(v >> 8)
		dst[i*4+2] = byte(v >> 16)
		dst[i*4+3] = byte(v >> 24)
	}

	return dst
}

// TranslatedMenuPlayer returns the player picture of the setup menu in the
// given shirt and trousers colours.
func (r *Renderer) TranslatedMenuPlayer(top, bottom int) *Picture {
	var trans [256]byte
	var rgba [8192 * 4]byte

	if r.menuPlayerState == 0 {
		var w, h uint

		if fh, flen := fs.Open("gfx/menuplyr.lmp"); flen != -1 {
			data := loadLmpPicture(fh, &w, &h)
			fh.Close()

			if data != nil && w > 0 && h > 0 && w*h <= uint(len(r.menuPlayerSrc)) {
				copy(r.menuPlayerSrc[:], data[:w*h])
				r.menuPlayerW = w
				r.menuPlayerH = h
				r.menuPlayerState = 1
			} else {
				r.menuPlayerState = -1
			}
		} else {
			r.menuPlayerState = -1
		}
	}

	if r.menuPlayerState < 0 {
		return nil
	}

	pic := &r.menuPlayerPic

	// rebuild texture if the GPU device was torn down by vid_restart
	if pic.texNum != 0 && r.lookupTexture(pic.texNum, nil) == nil {
		pic.texNum = 0
		r.menuPlayerTop = -1
		r.menuPlayerBottom = -1
	}

	if pic.texNum != 0 && top == r.menuPlayerTop && bottom == r.menuPlayerBottom {
		return pic
	}

	for i := 0; i < 256; i++ {
		trans[i] = byte(i)
	}

	if top < 128 {
		for i := 0; i < 16; i++ {
			trans[16+i] = byte(top + i)
		}
	} else {
		// id palette skin ranges run backwards; mirror for slider direction
		for i := 0; i < 16; i++ {
			trans[16+i] = byte(top + 15 - i)
		}
	}

	if bottom < 128 {
		for i := 0; i < 16; i++ {
			trans[96+i] = byte(bottom + i)
		}
	} else {
		for i := 0; i < 16; i++ {
			trans[96+i] = byte(bottom + 15 - i)
		}
	}

	n := r.menuPlayerW * r.menuPlayerH
	for i := uint(0); i < n; i++ {
		t := trans[r.menuPlayerSrc[i]]

		if t == 255 {
			rgba[i*4+0] = 0
			rgba[i*4+1] = 0
			rgba[i*4+2] = 0
			rgba[i*4+3] = 0
		} else {
			rgba[i*4+0] = r.gamePalette[int(t)*3+0]
			rgba[i*4+1] = r.gamePalette[int(t)*3+1]
			rgba[i*4+2] = r.gamePalette[int(t)*3+2]
			rgba[i*4+3] = 255
		}
	}

	if pic.texNum == 0 {
		pic.texNum = r.nextTexNum
		r.nextTexNum++
	}

	tex := r.createTextureRGBA(rgba[:n*4], uint32(r.menuPlayerW), uint32(r.menuPlayerH), 0)
	r.setTexture(pic.texNum, tex, uint32(r.menuPlayerW), uint32(r.menuPlayerH), prefClamp)

	pic.width = r.menuPlayerW
	pic.height = r.menuPlayerH
	pic.widthScale = 1.0
	pic.heightScale = 1.0
	pic.texCoords = [8]float32{0, 0, 1, 0, 1, 1, 0, 1}

	r.menuPlayerTop = top
	r.menuPlayerBottom = bottom

	return pic
}

// LoadPicture loads an image for 2D drawing: a lump of gfx.wad for a name that
// starts with "wad:", a file otherwise. For a missing image it returns nil, or
// the stand-in picture when fallback is DummyFallback.
func (r *Renderer) LoadPicture(name string, fallback int) *Picture {
	var picture *Picture
	var width, height uint
	var data, newdata []byte

	if strings.HasPrefix(name, "wad:") {
		picture = r.LoadPicture("textures/wad/"+name[4:], NoFallback)
		if picture != nil {
			return picture
		}
		picture = r.LoadPicture("gfx/"+name[4:], NoFallback)
		if picture != nil {
			return picture
		}
		data = r.loadWadPicture(name[4:], &width, &height)
	} else {
		namelen := len(name)

		newname := qtext.TruncateStripExt(name, namelen+1)

		var w, h int
		newdata, w, h = image.LoadTGA(newname+".tga", 0, 0)
		if newdata == nil {
			newdata, w, h = image.LoadPNG(newname+".png", 0, 0)
		}

		if newdata == nil {
			data, w, h = image.LoadPCX(newname+".pcx", 0, 0)
		}
		width, height = uint(w), uint(h)

		if newdata == nil && data == nil {
			if namelen > 4 && name[namelen-4:] == ".lmp" {
				if fh, flen := fs.Open(name); flen != -1 {
					data = loadLmpPicture(fh, &width, &height)

					fh.Close()
				}
			}
		}
	}

	if data != nil {
		newdata = r.paletteToRGBA(data, width, height)
	}

	if newdata != nil {
		picture = &Picture{}
		picture.texNum = r.nextTexNum
		r.nextTexNum++
		picture.width = width
		picture.height = height
		picture.widthScale = 1
		picture.heightScale = 1

		tex := r.createTextureRGBA(newdata, uint32(width), uint32(height), 0)
		r.setTexture(picture.texNum, tex, uint32(width), uint32(height), prefLinear|prefClamp)

		picture.texCoords = [8]float32{0, 0, 1, 0, 1, 1, 0, 1}
	}

	if picture != nil {
		return picture
	}

	if fallback == DummyFallback {
		return r.dummyPicture
	}

	return nil
}

// FreePicture gives back a picture of LoadPicture; nil is fine.
func (r *Renderer) FreePicture(picture *Picture) {
	if picture != nil && picture != r.dummyPicture {
		r.setTexture(picture.texNum, nil, 0, 0, 0)
	}
}

// DrawPicture draws a picture stretched to width by height.
func (r *Renderer) DrawPicture(picture *Picture, x, y int, width, height uint) {
	r.uiQuad(picture.texNum, 1,
		float32(x), float32(y), float32(x+int(width)), float32(y+int(height)),
		picture.texCoords[0], picture.texCoords[1],
		picture.texCoords[4], picture.texCoords[5],
		colourWhite)
}

func (r *Renderer) drawPictureModulated(picture *Picture, x, y int, width, height uint, red, green, blue, alpha float32) {
	var col [4]byte

	col[0] = byte(qtext.Bound(float32(0), red, float32(1)) * 255)
	col[1] = byte(qtext.Bound(float32(0), green, float32(1)) * 255)
	col[2] = byte(qtext.Bound(float32(0), blue, float32(1)) * 255)
	col[3] = byte(qtext.Bound(float32(0), alpha, float32(1)) * 255)

	r.uiQuad(picture.texNum, 0,
		float32(x), float32(y), float32(x+int(width)), float32(y+int(height)),
		picture.texCoords[0], picture.texCoords[1],
		picture.texCoords[4], picture.texCoords[5],
		col)
}

// DrawSubPicture draws a part of a picture, given in pixels of the image,
// stretched to width by height.
func (r *Renderer) DrawSubPicture(picture *Picture, sx, sy, swidth, sheight float32, x, y int, width, height uint) {
	r.uiQuad(picture.texNum, 1,
		float32(x), float32(y), float32(x+int(width)), float32(y+int(height)),
		sx*picture.widthScale, sy*picture.heightScale,
		(sx+swidth)*picture.widthScale, (sy+sheight)*picture.heightScale,
		colourWhite)
}

const (
	netGraphHeight = 32
	netGraphWidth  = 256
)

func (r *Renderer) lineGraph(x, h int) {
	var color int

	s := netGraphHeight

	if h == 10000 {
		color = 0x6f // yellow
	} else if h == 9999 {
		color = 0x4f // red
	} else if h == 9998 {
		color = 0xd0 // blue
	} else {
		color = 0xfe // white
	}

	h = min(h, s)

	i := 0
	for i = 0; i < h; i++ {
		if i&1 != 0 {
			r.netGraphTexels[netGraphHeight-i-1][x] = 0xff
		} else {
			r.netGraphTexels[netGraphHeight-i-1][x] = byte(color)
		}
	}

	for ; i < s; i++ {
		r.netGraphTexels[netGraphHeight-i-1][x] = 0xff
	}
}

// DrawNetGraph draws the latency of the last packets above the line bottom,
// the packet numbered sequence at the right edge.
func (r *Renderer) DrawNetGraph(latency *[netGraphWidth]int, sequence, lost, bottom int) {
	for a := 0; a < netGraphWidth; a++ {
		i := (sequence - a) & (netGraphWidth - 1)
		r.lineGraph(netGraphWidth-1-a, latency[i])
	}

	for y := 0; y < netGraphHeight; y++ {
		for x := 0; x < netGraphWidth; x++ {
			v := r.paletteRGBA[r.netGraphTexels[y][x]]
			p := (y*netGraphWidth + x) * 4
			r.netGraphPixels[p+0] = byte(v)
			r.netGraphPixels[p+1] = byte(v >> 8)
			r.netGraphPixels[p+2] = byte(v >> 16)
			r.netGraphPixels[p+3] = byte(v >> 24)
		}
	}

	x := 0
	y := bottom - 24 - netGraphHeight - 1

	if NetGraph.Float() != 2 && NetGraph.Float() != 3 {
		r.DrawTextBox(x, y, netGraphWidth/8, netGraphHeight/8+1)
	}

	if NetGraph.Float() != 3 {
		st := fmt.Sprintf("%3d%% packet loss", lost)
		r.DrawString(8, y+8, st)
	}

	x = 8
	y += 16

	if r.netGraphTexture == 0 {
		r.netGraphTexture = r.nextTexNum
		r.nextTexNum++
	}

	r.updateTextureRGBA(r.netGraphTexture, r.netGraphPixels[:],
		netGraphWidth, netGraphHeight, prefLinear)

	r.uiQuad(r.netGraphTexture, 0,
		float32(x), float32(y), float32(x+netGraphWidth), float32(y+netGraphHeight),
		0, 0, 1, 1, colourWhite)
}
