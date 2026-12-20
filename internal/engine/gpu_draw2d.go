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

// gpu_draw2d.c: the 2D batcher and the picture layer ported from gl_draw.c

const MAX_BATCHES = 4096

func (r *Renderer) Draw2D_FrameReset() {
	r.draw2d_numverts = 0
	r.draw2d_numbatches = 0
	r.warned_overflow = 0
}

func (r *Renderer) Draw2D_Quad(texnum, alphatest int,
	x0, y0, x1, y1 float32,
	s0, t0, s1, t1 float32,
	rgba [4]byte) {
	var b *ui_batch_t
	ow := float32(r.Vid.Conwidth)
	oh := float32(r.Vid.Conheight)

	if r.draw2d_numverts+6 > GPU_UI_MAX_VERTS || r.draw2d_numbatches >= MAX_BATCHES {
		if r.warned_overflow == 0 {
			console.Printf("Draw2D: batch overflow\n")
			r.warned_overflow = 1
		}
		return
	}

	if r.draw2d_numbatches != 0 {
		b = &r.draw2d_batches[r.draw2d_numbatches-1]
	}
	if b == nil || b.texnum != texnum || b.alphatest != alphatest ||
		b.ortho_w != ow || b.ortho_h != oh {
		b = &r.draw2d_batches[r.draw2d_numbatches]
		r.draw2d_numbatches++
		b.texnum = texnum
		b.alphatest = alphatest
		b.firstvert = r.draw2d_numverts
		b.numverts = 0
		b.ortho_w = ow
		b.ortho_h = oh
	}

	v := r.draw2d_verts[r.draw2d_numverts : r.draw2d_numverts+6]

	v[0] = ui_vert_t{x: x0, y: y0, u: s0, v: t0, rgba: rgba}
	v[1] = ui_vert_t{x: x1, y: y0, u: s1, v: t0, rgba: rgba}
	v[2] = ui_vert_t{x: x1, y: y1, u: s1, v: t1, rgba: rgba}
	v[3] = ui_vert_t{x: x0, y: y0, u: s0, v: t0, rgba: rgba}
	v[4] = ui_vert_t{x: x1, y: y1, u: s1, v: t1, rgba: rgba}
	v[5] = ui_vert_t{x: x0, y: y1, u: s0, v: t1, rgba: rgba}

	r.draw2d_numverts += 6
	b.numverts += 6
}

func (r *Renderer) Draw2D_GetVerts() []ui_vert_t {
	return r.draw2d_verts[:r.draw2d_numverts]
}

func (r *Renderer) Draw2D_GetBatches() []ui_batch_t {
	return r.draw2d_batches[:r.draw2d_numbatches]
}

// ---- 2D drawing layer, ported from gl_draw.c ----

// draw.h
const (
	DRAW_LOADPICTURE_NOFALLBACK = iota
	DRAW_LOADPICTURE_DUMMYFALLBACK
)

type Picture struct {
	texnum        int
	width         uint
	height        uint
	glwidthscale  float32
	glheightscale float32

	texcoords [4 * 2]float32
}

var colour_white = [4]byte{255, 255, 255, 255}

var gl_crosshairimage = cvar.Var{Name: "crosshairimage", Default: ""}
var gl_consolefont = cvar.Var{Name: "gl_consolefont", Default: "classicq"}
var gl_crosshairalpha = cvar.Var{Name: "crosshairalpha", Default: "1"}
var gl_smoothfont = cvar.Var{Name: "gl_smoothfont", Default: "0"}

var Crosshair = cvar.Var{Name: "crosshair", Default: "2", Flags: cvar.Archive}
var Crosshaircolor = cvar.Var{Name: "crosshaircolor", Default: "79", Flags: cvar.Archive}
var Crosshairsize = cvar.Var{Name: "crosshairsize", Default: "0.4"}
var Cl_crossx = cvar.Var{Name: "cl_crossx", Default: "0", Flags: cvar.Archive}
var Cl_crossy = cvar.Var{Name: "cl_crossy", Default: "0", Flags: cvar.Archive}

const NUMCROSSHAIRS = 6

const (
	CROSSHAIR_NONE  = 0
	CROSSHAIR_TXT   = 1
	CROSSHAIR_IMAGE = 2
)

var crosshairdata = [NUMCROSSHAIRS][64]byte{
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

func (r *Renderer) SetupFontSmoothing() {
	if r.char_texture == 0 {
		return
	}

	prefs := 0
	if gl_smoothfont.Float() != 0 {
		prefs = GPU_TEXPREF_LINEAR
	}
	r.GPU_Texture_SetPrefs(r.char_texture, prefs)
}

func (r *Renderer) OnChange_gl_smoothfont(v *cvar.Var, value string) bool {
	if r.drawgl_inited != 0 {
		v.SetFloatRaw(qtext.ParseFloat(value))

		r.SetupFontSmoothing()
	}

	return false
}

func (r *Renderer) Crosshair_LoadImage(s string) {
	if r.crosshairpic != nil {
		r.Draw_FreePicture(r.crosshairpic)
		r.crosshairpic = nil
	}

	r.customcrosshair_loaded &^= CROSSHAIR_IMAGE

	if s != "" {
		pic := r.Draw_LoadPicture(fmt.Sprintf("crosshairs/%s", s), DRAW_LOADPICTURE_NOFALLBACK)
		if pic != nil {
			// force NEAREST, keep clamp
			r.GPU_Texture_SetPrefs(pic.texnum, GPU_TEXPREF_CLAMP)
			r.crosshairpic = pic
			r.customcrosshair_loaded |= CROSSHAIR_IMAGE
		} else {
			console.Printf("Couldn't load image %s\n", s)
		}
	}

	r.Draw_RecalcCrosshair()
}

func (r *Renderer) OnChange_gl_crosshairimage(v *cvar.Var, s string) bool {
	if r.drawgl_inited != 0 {
		r.Crosshair_LoadImage(s)
	}

	return false
}

func (r *Renderer) customCrosshair_Init() {
	i := 0

	r.customcrosshair_loaded = CROSSHAIR_NONE

	r.Crosshair_LoadImage(gl_crosshairimage.String())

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
			r.customcrosshairdata[i] = 0xfe
		} else {
			r.customcrosshairdata[i] = 0xff
		}
		i++
	}
	r.crosshairtexture_txt = r.R_LoadTexture("", 8, 8, r.customcrosshairdata[:], TEX_ALPHA, 1)
	r.GPU_Texture_SetPrefs(r.crosshairtexture_txt, 0)
	r.customcrosshair_loaded |= CROSSHAIR_TXT
}

// Draw_SizeChanged takes the rectangle of the 3D view, which the
// crosshair is centred in.
func (r *Renderer) Draw_SizeChanged(view Vrect_t) {
	r.crosshair_view = view
	r.Draw_RecalcCrosshair()
}

func (r *Renderer) Draw_LoadCharset(name string) int {
	if qtext.CompareFold(name, "original") == 0 {
		var buf [128 * 256]byte

		// blank rows between character rows keep LINEAR from bleeding
		for i := range buf {
			buf[i] = 255
		}
		src := 0
		dest := 0
		for i := 0; i < 16; i++ {
			copy(buf[dest:dest+128*8], r.draw_chars[src:src+128*8])
			src += 128 * 8
			dest += 128 * 8 * 2
		}
		r.char_texture = r.R_LoadTexture("pic:charset", 128, 256, buf[:], TEX_ALPHA, 1)
	} else if texnum := r.R_LoadCharsetImage(fmt.Sprintf("textures/charsets/%s", name), "pic:charset"); texnum != 0 {
		r.char_texture = texnum
	} else {
		console.Printf("Couldn't load charset \"%s\"\n", name)
		return 1
	}

	r.SetupFontSmoothing()

	return 0
}

func (r *Renderer) OnChange_gl_consolefont(v *cvar.Var, value string) bool {
	if r.drawgl_inited != 0 {
		return r.Draw_LoadCharset(value) != 0
	}

	return false
}

func Draw_LoadCharset_f() {
	switch qtext.Argc() {
	case 1:
		console.Printf("Current charset is \"%s\"\n", gl_consolefont.String())
	case 2:
		gl_consolefont.Set(qtext.Argv(1))
	default:
		console.Printf("Usage: %s <charset>\n", qtext.Argv(0))
	}
}

func (r *Renderer) Draw_InitCharset() {
	r.draw_chars = r.Draw_wad.Lump("conchars")
	for i := 0; i < 256*64; i++ {
		if r.draw_chars[i] == 0 {
			r.draw_chars[i] = 255
		}
	}

	r.Draw_LoadCharset(gl_consolefont.String())

	if r.char_texture == 0 {
		gl_consolefont.Set("original")
		r.Draw_LoadCharset(gl_consolefont.String())
	}

	if r.char_texture == 0 {
		sys.Fatalf("Draw_InitCharset: Couldn't load charset")
	}
}

func DrawImp_CvarInit() {
	cmd.AddCommand("loadcharset", Draw_LoadCharset_f)

	cvar.SetGroup(cvar.GroupConsole)
	cvar.Register(&gl_smoothfont)
	cvar.Register(&gl_consolefont)

	cvar.SetGroup(cvar.GroupCrosshair)
	cvar.Register(&gl_crosshairimage)
	cvar.Register(&gl_crosshairalpha)

	cvar.ResetGroup()

	R_Texture_CvarInit()
}

var dummyfallbackdata = []byte{
	0xff, 0xff, 0xff, 0xff,
	0x00, 0x00, 0x00, 0xff,
	0x00, 0x00, 0x00, 0xff,
	0xff, 0xff, 0xff, 0xff,
}

func (r *Renderer) Draw_CreateDummyPicture() {
	r.dummypicture = &Picture{}
	r.dummypicture.texnum = r.texture_extension_number
	r.texture_extension_number++

	r.dummypicture.width = 2
	r.dummypicture.height = 2

	r.dummypicture.glwidthscale = 1
	r.dummypicture.glheightscale = 1

	r.dummypicture.texcoords = [8]float32{0, 0, 1, 0, 1, 1, 0, 1}

	tex := r.GPU_CreateTextureRGBA(dummyfallbackdata, 2, 2, 0)
	r.GPU_Texture_Set(r.dummypicture.texnum, tex, 2, 2, GPU_TEXPREF_CLAMP)
}

func (r *Renderer) Draw_DeleteDummyPicture() {
	r.dummypicture = nil
}

func (r *Renderer) DrawImp_Init() {
	r.Draw_InitCharset()

	for i := 0; i < NUMCROSSHAIRS; i++ {
		r.crosshairtextures[i] = r.R_LoadTexture("", 8, 8, crosshairdata[i][:], TEX_ALPHA, 1)
		r.GPU_Texture_SetPrefs(r.crosshairtextures[i], 0)
	}
	r.customCrosshair_Init()

	r.Draw_RecalcCrosshair()

	r.Draw_CreateDummyPicture()

	r.drawgl_inited = 1
}

func (r *Renderer) DrawImp_Shutdown() {
	if r.crosshairpic != nil {
		r.Draw_FreePicture(r.crosshairpic)
		r.crosshairpic = nil
	}

	r.Draw_DeleteDummyPicture()

	r.drawgl_inited = 0
}

func (r *Renderer) DrawImp_SetTextColor(red, green, blue int) {
	r.fontcolour[0] = byte(red | (red << 4))
	r.fontcolour[1] = byte(green | (green << 4))
	r.fontcolour[2] = byte(blue | (blue << 4))
}

// Draws one 8*8 graphics character with 0 being transparent.
// It can be clipped to the top of the screen to allow the console to be smoothly scrolled off.
func (r *Renderer) DrawImp_Character(x, y int, num byte) {
	frow := float32(float64(num>>4) * 0.0625)
	fcol := float32(float64(num&15) * 0.0625)

	colour := colour_white
	if r.colouredtextrendering != 0 {
		colour = r.fontcolour
	}
	r.Draw2D_Quad(r.char_texture, 1,
		float32(x), float32(y), float32(x+8), float32(y+8),
		fcol, frow, fcol+0.0625, frow+0.03125,
		colour)
}

func (r *Renderer) Draw_BeginTextRendering() {
	r.textrenderingenabled++
}

func (r *Renderer) Draw_EndTextRendering() {
	r.textrenderingenabled--

	if r.textrenderingenabled == 0 {
		r.colouredtextrendering = 0
	}
}

func (r *Renderer) Draw_BeginColoredTextRendering() {
	if r.textrenderingenabled == 0 {
		r.colouredtextrendering = 1
	}

	r.textrenderingenabled++
}

func (r *Renderer) Draw_EndColoredTextRendering() {
	r.Draw_EndTextRendering()
	r.fontcolour = [4]byte{255, 255, 255, 255}
}

func (r *Renderer) Draw_RecalcCrosshair() {
	var ofs1, ofs2 float32

	x := float32(r.crosshair_view.X+r.crosshair_view.Width/2) + Cl_crossx.Float()
	y := float32(r.crosshair_view.Y+r.crosshair_view.Height/2) + Cl_crossy.Float()

	c := r.StringToRGB(Crosshaircolor.String())

	r.crosshaircolour[0] = c[0]
	r.crosshaircolour[1] = c[1]
	r.crosshaircolour[2] = c[2]
	r.crosshaircolour[3] = byte(qtext.Bound(float32(0), gl_crosshairalpha.Float(), float32(1)) * 255)

	if r.customcrosshair_loaded&CROSSHAIR_IMAGE != 0 {
		r.crosshairtexnum = r.crosshairpic.texnum
		ofs1 = 4 - 4.0/16
		ofs2 = 4 + 4.0/16
	} else {
		if Crosshair.Float() >= 2 {
			// C indexes the table unchecked; Draw_Crosshair only uses it in range
			if idx := int(Crosshair.Float()) - 2; idx < NUMCROSSHAIRS {
				r.crosshairtexnum = r.crosshairtextures[idx]
			} else {
				r.crosshairtexnum = 0
			}
		} else {
			r.crosshairtexnum = r.crosshairtexture_txt
		}
		ofs1 = 3.5
		ofs2 = 4.5
	}
	ofs1 *= float32(r.Vid.Conwidth/320) * qtext.Bound(float32(0), Crosshairsize.Float(), float32(20))
	ofs2 *= float32(r.Vid.Conwidth/320) * qtext.Bound(float32(0), Crosshairsize.Float(), float32(20))

	r.crosshair_x0 = x - ofs1
	r.crosshair_y0 = y - ofs1
	r.crosshair_x1 = x + ofs2
	r.crosshair_y1 = y + ofs2
}

func (r *Renderer) PostChange_crosshairstuff(v *cvar.Var) {
	r.Draw_RecalcCrosshair()
}

func (r *Renderer) Draw_Crosshair() {
	if (Crosshair.Float() >= 2 && Crosshair.Float() <= NUMCROSSHAIRS+1) ||
		(r.customcrosshair_loaded&CROSSHAIR_TXT != 0 && Crosshair.Float() == 1) ||
		r.customcrosshair_loaded&CROSSHAIR_IMAGE != 0 {
		if gl_crosshairalpha.Float() == 0 {
			return
		}

		r.Draw2D_Quad(r.crosshairtexnum, 0,
			r.crosshair_x0, r.crosshair_y0, r.crosshair_x1, r.crosshair_y1,
			0, 0, 1, 1,
			r.crosshaircolour)
	} else if Crosshair.Float() != 0 {
		r.Draw_Character(int(float32(r.crosshair_view.X+r.crosshair_view.Width/2-4)+Cl_crossx.Float()),
			int(float32(r.crosshair_view.Y+r.crosshair_view.Height/2-4)+Cl_crossy.Float()), '+')
	}
}

func (r *Renderer) Draw_AlphaFillRGB(x, y, w, h int, red, green, blue, alpha float32) {
	var col [4]byte

	alpha = qtext.Bound(float32(0), alpha, float32(1))

	if alpha == 0 {
		return
	}

	col[0] = byte(red * 255)
	col[1] = byte(green * 255)
	col[2] = byte(blue * 255)
	col[3] = byte(alpha * 255)

	r.Draw2D_Quad(r.GPU_Texture_White(), 0, float32(x), float32(y), float32(x+w), float32(y+h), 0, 0, 1, 1, col)
}

func (r *Renderer) Draw_AlphaFill(x, y, w, h int, c int, alpha float32) {
	red := float32(float64(r.vid_pal[c*3+0]) / 255.0)
	green := float32(float64(r.vid_pal[c*3+1]) / 255.0)
	blue := float32(float64(r.vid_pal[c*3+2]) / 255.0)

	r.Draw_AlphaFillRGB(x, y, w, h, red, green, blue, alpha)
}

func (r *Renderer) Draw_Fill(x, y, w, h int, c int) {
	r.Draw_AlphaFill(x, y, w, h, c, 1)
}

//=============================================================================

// Draw_FadeScreen darkens the screen behind the menu and reports whether
// it drew anything.
func (r *Renderer) Draw_FadeScreen() bool {
	var col [4]byte

	alpha := qtext.Bound(float32(0), scr_menualpha.Float(), float32(1))
	if alpha == 0 {
		return false
	}

	col[3] = byte(alpha * 255)

	r.Draw2D_Quad(r.GPU_Texture_White(), 0, 0, 0, float32(r.Vid.Conwidth), float32(r.Vid.Conheight), 0, 0, 1, 1, col)

	return true
}

//=============================================================================

// a wad picture: int width, short height, then the pixels
func (r *Renderer) Draw_LoadWadPicture(name string, rwidth, rheight *uint) []byte {
	data := r.Draw_wad.Lump(name)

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

func Draw_LoadLmpPicture(fh *os.File, rwidth, rheight *uint) []byte {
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

func (r *Renderer) Draw_8to32(source []byte, width, height uint) []byte {
	if width == 0 || height == 0 || width >= 32768 || height >= 32768 {
		return nil
	}

	n := width * height
	dst := make([]byte, n*4)
	for i := uint(0); i < n; i++ {
		v := r.d_8to24table[source[i]]
		dst[i*4+0] = byte(v)
		dst[i*4+1] = byte(v >> 8)
		dst[i*4+2] = byte(v >> 16)
		dst[i*4+3] = byte(v >> 24)
	}

	return dst
}

func (r *Renderer) Draw_BuildTranslatedMenuplyr(top, bottom int) *Picture {
	var trans [256]byte
	var rgba [8192 * 4]byte

	if r.menuplyr_src_state == 0 {
		var w, h uint

		if fh, flen := fs.Open("gfx/menuplyr.lmp"); flen != -1 {
			data := Draw_LoadLmpPicture(fh, &w, &h)
			fh.Close()

			if data != nil && w > 0 && h > 0 && w*h <= uint(len(r.menuplyr_src)) {
				copy(r.menuplyr_src[:], data[:w*h])
				r.menuplyr_src_w = w
				r.menuplyr_src_h = h
				r.menuplyr_src_state = 1
			} else {
				r.menuplyr_src_state = -1
			}
		} else {
			r.menuplyr_src_state = -1
		}
	}

	if r.menuplyr_src_state < 0 {
		return nil
	}

	pic := &r.menuplyr_pic

	// rebuild texture if the GPU device was torn down by vid_restart
	if pic.texnum != 0 && r.GPU_Texture_Lookup(pic.texnum, nil) == nil {
		pic.texnum = 0
		r.menuplyr_top_cache = -1
		r.menuplyr_bottom_cache = -1
	}

	if pic.texnum != 0 && top == r.menuplyr_top_cache && bottom == r.menuplyr_bottom_cache {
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

	n := r.menuplyr_src_w * r.menuplyr_src_h
	for i := uint(0); i < n; i++ {
		t := trans[r.menuplyr_src[i]]

		if t == 255 {
			rgba[i*4+0] = 0
			rgba[i*4+1] = 0
			rgba[i*4+2] = 0
			rgba[i*4+3] = 0
		} else {
			rgba[i*4+0] = r.vid_pal[int(t)*3+0]
			rgba[i*4+1] = r.vid_pal[int(t)*3+1]
			rgba[i*4+2] = r.vid_pal[int(t)*3+2]
			rgba[i*4+3] = 255
		}
	}

	if pic.texnum == 0 {
		pic.texnum = r.texture_extension_number
		r.texture_extension_number++
	}

	tex := r.GPU_CreateTextureRGBA(rgba[:n*4], uint32(r.menuplyr_src_w), uint32(r.menuplyr_src_h), 0)
	r.GPU_Texture_Set(pic.texnum, tex, uint32(r.menuplyr_src_w), uint32(r.menuplyr_src_h), GPU_TEXPREF_CLAMP)

	pic.width = r.menuplyr_src_w
	pic.height = r.menuplyr_src_h
	pic.glwidthscale = 1.0
	pic.glheightscale = 1.0
	pic.texcoords = [8]float32{0, 0, 1, 0, 1, 1, 0, 1}

	r.menuplyr_top_cache = top
	r.menuplyr_bottom_cache = bottom

	return pic
}

func (r *Renderer) Draw_LoadPicture(name string, fallback int) *Picture {
	var picture *Picture
	var width, height uint
	var data, newdata []byte

	if strings.HasPrefix(name, "wad:") {
		picture = r.Draw_LoadPicture("textures/wad/"+name[4:], DRAW_LOADPICTURE_NOFALLBACK)
		if picture != nil {
			return picture
		}
		picture = r.Draw_LoadPicture("gfx/"+name[4:], DRAW_LOADPICTURE_NOFALLBACK)
		if picture != nil {
			return picture
		}
		data = r.Draw_LoadWadPicture(name[4:], &width, &height)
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
					data = Draw_LoadLmpPicture(fh, &width, &height)

					fh.Close()
				}
			}
		}
	}

	if data != nil {
		newdata = r.Draw_8to32(data, width, height)
	}

	if newdata != nil {
		picture = &Picture{}
		picture.texnum = r.texture_extension_number
		r.texture_extension_number++
		picture.width = width
		picture.height = height
		picture.glwidthscale = 1
		picture.glheightscale = 1

		tex := r.GPU_CreateTextureRGBA(newdata, uint32(width), uint32(height), 0)
		r.GPU_Texture_Set(picture.texnum, tex, uint32(width), uint32(height), GPU_TEXPREF_LINEAR|GPU_TEXPREF_CLAMP)

		picture.texcoords = [8]float32{0, 0, 1, 0, 1, 1, 0, 1}
	}

	if picture != nil {
		return picture
	}

	if fallback == DRAW_LOADPICTURE_DUMMYFALLBACK {
		return r.dummypicture
	}

	return nil
}

func (r *Renderer) Draw_FreePicture(picture *Picture) {
	if picture != nil && picture != r.dummypicture {
		r.GPU_Texture_Set(picture.texnum, nil, 0, 0, 0)
	}
}

func Draw_GetPictureWidth(picture *Picture) uint {
	return picture.width
}

func Draw_GetPictureHeight(picture *Picture) uint {
	return picture.height
}

func (r *Renderer) Draw_DrawPicture(picture *Picture, x, y int, width, height uint) {
	r.Draw2D_Quad(picture.texnum, 1,
		float32(x), float32(y), float32(x+int(width)), float32(y+int(height)),
		picture.texcoords[0], picture.texcoords[1],
		picture.texcoords[4], picture.texcoords[5],
		colour_white)
}

func (r *Renderer) Draw_DrawPictureModulated(picture *Picture, x, y int, width, height uint, red, green, blue, alpha float32) {
	var col [4]byte

	col[0] = byte(qtext.Bound(float32(0), red, float32(1)) * 255)
	col[1] = byte(qtext.Bound(float32(0), green, float32(1)) * 255)
	col[2] = byte(qtext.Bound(float32(0), blue, float32(1)) * 255)
	col[3] = byte(qtext.Bound(float32(0), alpha, float32(1)) * 255)

	r.Draw2D_Quad(picture.texnum, 0,
		float32(x), float32(y), float32(x+int(width)), float32(y+int(height)),
		picture.texcoords[0], picture.texcoords[1],
		picture.texcoords[4], picture.texcoords[5],
		col)
}

func (r *Renderer) Draw_DrawSubPicture(picture *Picture, sx, sy, swidth, sheight float32, x, y int, width, height uint) {
	r.Draw2D_Quad(picture.texnum, 1,
		float32(x), float32(y), float32(x+int(width)), float32(y+int(height)),
		sx*picture.glwidthscale, sy*picture.glheightscale,
		(sx+swidth)*picture.glwidthscale, (sy+sheight)*picture.glheightscale,
		colour_white)
}

// ---- netgraph, ported from gl_ngraph.c ----

const (
	NET_GRAPHHEIGHT = 32
	NET_GRAPHWIDTH  = 256
)

func (r *Renderer) R_LineGraph(x, h int) {
	var color int

	s := NET_GRAPHHEIGHT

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
			r.ngraph_texels[NET_GRAPHHEIGHT-i-1][x] = 0xff
		} else {
			r.ngraph_texels[NET_GRAPHHEIGHT-i-1][x] = byte(color)
		}
	}

	for ; i < s; i++ {
		r.ngraph_texels[NET_GRAPHHEIGHT-i-1][x] = 0xff
	}
}

// R_NetGraph draws the latency of the last packets above the line bottom,
// the packet numbered sequence at the right edge.
func (r *Renderer) R_NetGraph(latency *[NET_GRAPHWIDTH]int, sequence, lost, bottom int) {
	for a := 0; a < NET_GRAPHWIDTH; a++ {
		i := (sequence - a) & (NET_GRAPHWIDTH - 1)
		r.R_LineGraph(NET_GRAPHWIDTH-1-a, latency[i])
	}

	for y := 0; y < NET_GRAPHHEIGHT; y++ {
		for x := 0; x < NET_GRAPHWIDTH; x++ {
			v := r.d_8to24table[r.ngraph_texels[y][x]]
			p := (y*NET_GRAPHWIDTH + x) * 4
			r.ngraph_pixels[p+0] = byte(v)
			r.ngraph_pixels[p+1] = byte(v >> 8)
			r.ngraph_pixels[p+2] = byte(v >> 16)
			r.ngraph_pixels[p+3] = byte(v >> 24)
		}
	}

	x := 0
	y := bottom - 24 - NET_GRAPHHEIGHT - 1

	if R_netgraph.Float() != 2 && R_netgraph.Float() != 3 {
		r.Draw_TextBox(x, y, NET_GRAPHWIDTH/8, NET_GRAPHHEIGHT/8+1)
	}

	if R_netgraph.Float() != 3 {
		st := fmt.Sprintf("%3d%% packet loss", lost)
		r.Draw_String(8, y+8, st)
	}

	x = 8
	y += 16

	if r.netgraphtexture == 0 {
		r.netgraphtexture = r.texture_extension_number
		r.texture_extension_number++
	}

	r.GPU_UpdateTextureRGBA(r.netgraphtexture, r.ngraph_pixels[:],
		NET_GRAPHWIDTH, NET_GRAPHHEIGHT, GPU_TEXPREF_LINEAR)

	r.Draw2D_Quad(r.netgraphtexture, 0,
		float32(x), float32(y), float32(x+NET_GRAPHWIDTH), float32(y+NET_GRAPHHEIGHT),
		0, 0, 1, 1, colour_white)
}
