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

package engine

import (
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/version"
)

var scr_conalpha = cvar.Var{Name: "scr_conalpha", Default: "0.8"}
var scr_menualpha = cvar.Var{Name: "scr_menualpha", Default: "0.7"}

//=============================================================================
/* Support Routines */

func Draw_CvarInit() {
	cvar.SetGroup(cvar.GroupConsole)
	cvar.Register(&scr_conalpha)

	cvar.SetGroup(cvar.GroupScreen)
	cvar.Register(&scr_menualpha)

	cvar.ResetGroup()

	DrawImp_CvarInit()
}

func (r *Renderer) Draw_Init() int {
	r.DrawImp_Init()

	r.conbackpic = r.Draw_LoadPicture("gfx/conback.lmp", DRAW_LOADPICTURE_NOFALLBACK)
	if r.conbackpic != nil {
		r.backtilepic = r.Draw_LoadPicture("wad:backtile", DRAW_LOADPICTURE_DUMMYFALLBACK)

		r.box_tlpic = r.Draw_LoadPicture("gfx/box_tl.lmp", DRAW_LOADPICTURE_DUMMYFALLBACK)
		r.box_mlpic = r.Draw_LoadPicture("gfx/box_ml.lmp", DRAW_LOADPICTURE_DUMMYFALLBACK)
		r.box_blpic = r.Draw_LoadPicture("gfx/box_bl.lmp", DRAW_LOADPICTURE_DUMMYFALLBACK)
		r.box_tmpic = r.Draw_LoadPicture("gfx/box_tm.lmp", DRAW_LOADPICTURE_DUMMYFALLBACK)
		r.box_mmpic = r.Draw_LoadPicture("gfx/box_mm.lmp", DRAW_LOADPICTURE_DUMMYFALLBACK)
		r.box_mm2pic = r.Draw_LoadPicture("gfx/box_mm2.lmp", DRAW_LOADPICTURE_DUMMYFALLBACK)
		r.box_bmpic = r.Draw_LoadPicture("gfx/box_bm.lmp", DRAW_LOADPICTURE_DUMMYFALLBACK)
		r.box_trpic = r.Draw_LoadPicture("gfx/box_tr.lmp", DRAW_LOADPICTURE_DUMMYFALLBACK)
		r.box_mrpic = r.Draw_LoadPicture("gfx/box_mr.lmp", DRAW_LOADPICTURE_DUMMYFALLBACK)
		r.box_brpic = r.Draw_LoadPicture("gfx/box_br.lmp", DRAW_LOADPICTURE_DUMMYFALLBACK)

		return 1
	}

	r.DrawImp_Shutdown()

	return 0
}

func (r *Renderer) Draw_Shutdown() {
	r.Draw_FreePicture(r.box_tlpic)
	r.Draw_FreePicture(r.box_mlpic)
	r.Draw_FreePicture(r.box_blpic)
	r.Draw_FreePicture(r.box_tmpic)
	r.Draw_FreePicture(r.box_mmpic)
	r.Draw_FreePicture(r.box_mm2pic)
	r.Draw_FreePicture(r.box_bmpic)
	r.Draw_FreePicture(r.box_trpic)
	r.Draw_FreePicture(r.box_mrpic)
	r.Draw_FreePicture(r.box_brpic)

	r.Draw_FreePicture(r.backtilepic)

	r.Draw_FreePicture(r.conbackpic)

	r.DrawImp_Shutdown()
}

func (r *Renderer) Draw_Character(x, y int, num byte) {
	if y <= -8 {
		return
	}

	if num == 32 || num == (32|128) {
		return
	}

	r.DrawImp_Character(x, y, num)
}

func (r *Renderer) Draw_String(x, y int, str string) {
	if str == "" {
		return
	}

	r.Draw_BeginTextRendering()

	for i := 0; i < len(str); i++ {
		r.Draw_Character(x, y, str[i])
		x += 8
	}

	r.Draw_EndTextRendering()
}

func (r *Renderer) Draw_String_Length(x, y int, str string, length int) {
	if length == 0 {
		return
	}

	r.Draw_BeginTextRendering()

	for i := 0; length > 0; i, length = i+1, length-1 {
		r.Draw_Character(x, y, qtext.At(str, i))
		x += 8
	}

	r.Draw_EndTextRendering()
}

func (r *Renderer) Draw_Alt_String(x, y int, str string) {
	if str == "" {
		return
	}

	r.Draw_BeginTextRendering()

	for i := 0; i < len(str); i++ {
		num := str[i]
		num |= 0x80
		r.Draw_Character(x, y, num)
		x += 8
	}

	r.Draw_EndTextRendering()
}

func HexToInt(c byte) int {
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

func (r *Renderer) Draw_ColoredString(x, y int, text string, red int) {
	r.Draw_BeginColoredTextRendering()

	for i := 0; i < len(text); i++ {
		if text[i] == '&' {
			if qtext.At(text, i+1) == 'c' && qtext.At(text, i+2) != 0 && qtext.At(text, i+3) != 0 && qtext.At(text, i+4) != 0 {
				cr := HexToInt(text[i+2])
				cg := HexToInt(text[i+3])
				cb := HexToInt(text[i+4])
				if cr >= 0 && cg >= 0 && cb >= 0 {
					if scr_coloredText.Float() != 0 {
						r.DrawImp_SetTextColor(cr, cg, cb)
					}
					i += 4
					continue
				}
			} else if qtext.At(text, i+1) == 'r' {
				if scr_coloredText.Float() != 0 {
					r.DrawImp_SetTextColor(15, 15, 15)
				}
				i += 1
				continue
			}
		}

		num := int(text[i]) & 255
		if scr_coloredText.Float() == 0 && red != 0 {
			num |= 128
		}

		r.Draw_Character(x, y, byte(num))
		x += 8
	}

	r.Draw_EndColoredTextRendering()
}

func (r *Renderer) Draw_ColoredString_Length(x, y int, text string, red int, length int, startcolour uint16) {
	r.Draw_BeginColoredTextRendering()

	r.DrawImp_SetTextColor(int(startcolour>>8)&15, int(startcolour>>4)&15, int(startcolour)&15)

	i := 0
	for length != 0 {
		if qtext.At(text, i) == '&' {
			if qtext.At(text, i+1) == 'c' && qtext.At(text, i+2) != 0 && qtext.At(text, i+3) != 0 && qtext.At(text, i+4) != 0 {
				cr := HexToInt(qtext.At(text, i+2))
				cg := HexToInt(qtext.At(text, i+3))
				cb := HexToInt(qtext.At(text, i+4))
				if cr >= 0 && cg >= 0 && cb >= 0 {
					if scr_coloredText.Float() != 0 {
						r.DrawImp_SetTextColor(cr, cg, cb)
					}
					i += 5
					length -= 5
					continue
				}
			} else if qtext.At(text, i+1) == 'r' {
				if scr_coloredText.Float() != 0 {
					r.DrawImp_SetTextColor(15, 15, 15)
				}
				i += 2
				length -= 2
				continue
			}
		}

		num := int(qtext.At(text, i)) & 255
		if scr_coloredText.Float() == 0 && red != 0 {
			num |= 128
		}

		r.Draw_Character(x, y, byte(num))
		x += 8

		i++
		length--
	}

	r.Draw_EndColoredTextRendering()
}

func (r *Renderer) Draw_TextBox(x, y int, width, lines int) {
	// draw left side
	cx := x
	cy := y
	r.Draw_DrawPicture(r.box_tlpic, cx, cy, 8, 8)
	for n := 0; n < lines; n++ {
		cy += 8
		r.Draw_DrawPicture(r.box_mlpic, cx, cy, 8, 8)
	}
	r.Draw_DrawPicture(r.box_blpic, cx, cy+8, 8, 8)

	// draw middle
	cx += 8
	for width > 0 {
		cy = y
		r.Draw_DrawPicture(r.box_tmpic, cx, cy, 16, 8)
		r.Draw_DrawPicture(r.box_mmpic, cx, cy+8, 16, 8)
		cy += 16
		for n := 1; n < lines; n++ {
			r.Draw_DrawPicture(r.box_mm2pic, cx, cy, 16, 8)
			cy += 8
		}
		r.Draw_DrawPicture(r.box_bmpic, cx, cy, 16, 8)
		width -= 2
		cx += 16
	}

	// draw right side
	cy = y
	r.Draw_DrawPicture(r.box_trpic, cx, cy, 8, 8)
	for n := 0; n < lines; n++ {
		cy += 8
		r.Draw_DrawPicture(r.box_mrpic, cx, cy, 8, 8)
	}
	r.Draw_DrawPicture(r.box_brpic, cx, cy+8, 8, 8)
}

func (r *Renderer) Draw_ConsoleBackground(lines int, opaque bool) {
	if opaque {
		r.Draw_DrawPicture(r.conbackpic, 0, lines-int(r.vid.conheight), uint(r.vid.conwidth), uint(r.vid.conheight))
	} else {
		r.Draw_DrawPictureModulated(r.conbackpic, 0, lines-int(r.vid.conheight), uint(r.vid.conwidth), uint(r.vid.conheight), 1, 1, 1, scr_conalpha.Float())
	}

	ver := "classicQ v" + version.Number
	r.Draw_Alt_String(int(r.vid.conwidth)-len(ver)*8-8, lines-10, ver)
}

// This repeats a 64*64 tile graphic to fill the screen around a sized down refresh window.
func (r *Renderer) Draw_TileClear(x, y int, width, height int) {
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

			r.Draw_DrawSubPicture(r.backtilepic, float32(float64(xoffset)/64), float32(float64(yoffset)/64),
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
