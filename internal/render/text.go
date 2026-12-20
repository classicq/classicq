// Copyright (C) 1996-1997 Id Software, Inc.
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

package render

import (
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/version"
)

var conAlpha = cvar.Var{Name: "scr_conalpha", Default: "0.8"}
var menuAlpha = cvar.Var{Name: "scr_menualpha", Default: "0.7"}

/* Support Routines */

// RegisterDraw registers the cvars and commands of 2D drawing.
func RegisterDraw() {
	cvar.SetGroup(cvar.GroupConsole)
	cvar.Register(&conAlpha)

	cvar.SetGroup(cvar.GroupScreen)
	cvar.Register(&menuAlpha)

	cvar.ResetGroup()

	registerDraw2D()
}

func (r *Renderer) loadPictures() int {
	r.init2D()

	r.conBack = r.LoadPicture("gfx/conback.lmp", NoFallback)
	if r.conBack != nil {
		r.backTile = r.LoadPicture("wad:backtile", DummyFallback)

		r.boxTL = r.LoadPicture("gfx/box_tl.lmp", DummyFallback)
		r.boxML = r.LoadPicture("gfx/box_ml.lmp", DummyFallback)
		r.boxBL = r.LoadPicture("gfx/box_bl.lmp", DummyFallback)
		r.boxTM = r.LoadPicture("gfx/box_tm.lmp", DummyFallback)
		r.boxMM = r.LoadPicture("gfx/box_mm.lmp", DummyFallback)
		r.boxMM2 = r.LoadPicture("gfx/box_mm2.lmp", DummyFallback)
		r.boxBM = r.LoadPicture("gfx/box_bm.lmp", DummyFallback)
		r.boxTR = r.LoadPicture("gfx/box_tr.lmp", DummyFallback)
		r.boxMR = r.LoadPicture("gfx/box_mr.lmp", DummyFallback)
		r.boxBR = r.LoadPicture("gfx/box_br.lmp", DummyFallback)

		return 1
	}

	r.shutdown2D()

	return 0
}

func (r *Renderer) freePictures() {
	r.FreePicture(r.boxTL)
	r.FreePicture(r.boxML)
	r.FreePicture(r.boxBL)
	r.FreePicture(r.boxTM)
	r.FreePicture(r.boxMM)
	r.FreePicture(r.boxMM2)
	r.FreePicture(r.boxBM)
	r.FreePicture(r.boxTR)
	r.FreePicture(r.boxMR)
	r.FreePicture(r.boxBR)

	r.FreePicture(r.backTile)

	r.FreePicture(r.conBack)

	r.shutdown2D()
}

// DrawCharacter draws one character of the console font with its top left at
// x, y.
func (r *Renderer) DrawCharacter(x, y int, num byte) {
	if y <= -8 {
		return
	}

	if num == 32 || num == (32|128) {
		return
	}

	r.drawCharacter(x, y, num)
}

// DrawString draws text in the console font.
func (r *Renderer) DrawString(x, y int, str string) {
	if str == "" {
		return
	}

	r.BeginText()

	for i := 0; i < len(str); i++ {
		r.DrawCharacter(x, y, str[i])
		x += 8
	}

	r.EndText()
}

// DrawStringLen draws at most length characters of str.
func (r *Renderer) DrawStringLen(x, y int, str string, length int) {
	if length == 0 {
		return
	}

	r.BeginText()

	for i := 0; length > 0; i, length = i+1, length-1 {
		r.DrawCharacter(x, y, qtext.At(str, i))
		x += 8
	}

	r.EndText()
}

// DrawAltString draws text in the second, brown half of the font.
func (r *Renderer) DrawAltString(x, y int, str string) {
	if str == "" {
		return
	}

	r.BeginText()

	for i := 0; i < len(str); i++ {
		num := str[i]
		num |= 0x80
		r.DrawCharacter(x, y, num)
		x += 8
	}

	r.EndText()
}

func hexToInt(c byte) int {
	if qtext.IsDigit(c) {
		return int(c - '0')
	} else if c >= 'a' && c <= 'f' {
		return 10 + int(c-'a')
	} else if c >= 'A' && c <= 'F' {
		return 10 + int(c-'A')
	} else {
		return -1
	}
}

// DrawColoredString draws text with &cRGB colour codes in it. With coloured
// text switched off the codes are skipped and red picks the brown half of the
// font.
func (r *Renderer) DrawColoredString(x, y int, text string, red int) {
	r.beginColoredText()

	for i := 0; i < len(text); i++ {
		if text[i] == '&' {
			if qtext.At(text, i+1) == 'c' && qtext.At(text, i+2) != 0 && qtext.At(text, i+3) != 0 && qtext.At(text, i+4) != 0 {
				cr := hexToInt(text[i+2])
				cg := hexToInt(text[i+3])
				cb := hexToInt(text[i+4])
				if cr >= 0 && cg >= 0 && cb >= 0 {
					if ColoredText.Float() != 0 {
						r.setTextColor(cr, cg, cb)
					}
					i += 4
					continue
				}
			} else if qtext.At(text, i+1) == 'r' {
				if ColoredText.Float() != 0 {
					r.setTextColor(15, 15, 15)
				}
				i += 1
				continue
			}
		}

		num := int(text[i]) & 255
		if ColoredText.Float() == 0 && red != 0 {
			num |= 128
		}

		r.DrawCharacter(x, y, byte(num))
		x += 8
	}

	r.endColoredText()
}

// DrawColoredStringLen is DrawColoredString for at most length characters,
// starting in the colour startcolour.
func (r *Renderer) DrawColoredStringLen(x, y int, text string, red int, length int, startcolour uint16) {
	r.beginColoredText()

	r.setTextColor(int(startcolour>>8)&15, int(startcolour>>4)&15, int(startcolour)&15)

	i := 0
	for length != 0 {
		if qtext.At(text, i) == '&' {
			if qtext.At(text, i+1) == 'c' && qtext.At(text, i+2) != 0 && qtext.At(text, i+3) != 0 && qtext.At(text, i+4) != 0 {
				cr := hexToInt(qtext.At(text, i+2))
				cg := hexToInt(qtext.At(text, i+3))
				cb := hexToInt(qtext.At(text, i+4))
				if cr >= 0 && cg >= 0 && cb >= 0 {
					if ColoredText.Float() != 0 {
						r.setTextColor(cr, cg, cb)
					}
					i += 5
					length -= 5
					continue
				}
			} else if qtext.At(text, i+1) == 'r' {
				if ColoredText.Float() != 0 {
					r.setTextColor(15, 15, 15)
				}
				i += 2
				length -= 2
				continue
			}
		}

		num := int(qtext.At(text, i)) & 255
		if ColoredText.Float() == 0 && red != 0 {
			num |= 128
		}

		r.DrawCharacter(x, y, byte(num))
		x += 8

		i++
		length--
	}

	r.endColoredText()
}

// DrawTextBox draws a frame around width by lines characters.
func (r *Renderer) DrawTextBox(x, y int, width, lines int) {
	// draw left side
	cx := x
	cy := y
	r.DrawPicture(r.boxTL, cx, cy, 8, 8)
	for n := 0; n < lines; n++ {
		cy += 8
		r.DrawPicture(r.boxML, cx, cy, 8, 8)
	}
	r.DrawPicture(r.boxBL, cx, cy+8, 8, 8)

	// draw middle
	cx += 8
	for width > 0 {
		cy = y
		r.DrawPicture(r.boxTM, cx, cy, 16, 8)
		r.DrawPicture(r.boxMM, cx, cy+8, 16, 8)
		cy += 16
		for n := 1; n < lines; n++ {
			r.DrawPicture(r.boxMM2, cx, cy, 16, 8)
			cy += 8
		}
		r.DrawPicture(r.boxBM, cx, cy, 16, 8)
		width -= 2
		cx += 16
	}

	// draw right side
	cy = y
	r.DrawPicture(r.boxTR, cx, cy, 8, 8)
	for n := 0; n < lines; n++ {
		cy += 8
		r.DrawPicture(r.boxMR, cx, cy, 8, 8)
	}
	r.DrawPicture(r.boxBR, cx, cy+8, 8, 8)
}

// DrawConsoleBackground draws the console picture down to the line lines, see-
// through unless opaque.
func (r *Renderer) DrawConsoleBackground(lines int, opaque bool) {
	if opaque {
		r.DrawPicture(r.conBack, 0, lines-int(r.ConHeight), uint(r.ConWidth), uint(r.ConHeight))
	} else {
		r.drawPictureModulated(r.conBack, 0, lines-int(r.ConHeight), uint(r.ConWidth), uint(r.ConHeight), 1, 1, 1, conAlpha.Float())
	}

	ver := "classicQ v" + version.Number
	r.DrawAltString(int(r.ConWidth)-len(ver)*8-8, lines-10, ver)
}

// TileClear fills a rectangle with the tile shown around a view smaller than
// the screen.
func (r *Renderer) TileClear(x, y int, width, height int) {
	yoffset := y % 64
	dsty := y
	dstheight := height
	tileheight := 64 - yoffset
	for dstheight != 0 {
		if tileheight > dstheight {
			tileheight = dstheight
		}

		xoffset := x % 64
		dstx := x
		dstwidth := width
		tilewidth := 64 - xoffset
		for dstwidth != 0 {
			if tilewidth > dstwidth {
				tilewidth = dstwidth
			}

			r.DrawSubPicture(r.backTile, float32(float64(xoffset)/64), float32(float64(yoffset)/64),
				float32(float64(tilewidth)/64), float32(float64(tileheight)/64), dstx, dsty, uint(tilewidth), uint(tileheight))

			dstx += tilewidth
			dstwidth -= tilewidth
			xoffset = 0
			tilewidth = 64
		}

		dsty += tileheight
		dstheight -= tileheight
		yoffset = 0
		tileheight = 64
	}
}
