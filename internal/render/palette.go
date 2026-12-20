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
	"math"

	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// checkGamma corrects the palette with the gamma of the -gamma parameter.
// It returns that gamma and whether the parameter was there.
func (r *Renderer) checkGamma(pal []byte) (float32, bool) {
	var palette [768]byte

	given := false
	if i := sys.Param("-gamma"); i != 0 && i+1 < len(sys.Args()) {
		r.Gamma = float32(qtext.Bound(0.3, float64(qtext.ParseFloat(sys.Args()[i+1])), 1))
		given = true
	} else {
		r.Gamma = 1
	}

	if r.Gamma != 1 {
		for i := 0; i < 256; i++ {
			inf := float32(255*math.Pow((float64(i)+0.5)/255.5, float64(r.Gamma)) + 0.5)
			if inf > 255 {
				inf = 255
			}

			r.gammaTable[i] = byte(inf)
		}
	} else {
		for i := 0; i < 256; i++ {
			r.gammaTable[i] = byte(i)
		}
	}

	for i := 0; i < 768; i++ {
		palette[i] = r.gammaTable[pal[i]]
	}

	copy(pal, palette[:])

	return r.Gamma, given
}

func (r *Renderer) setPalette(palette []byte) {
	// 8 8 8 encoding
	pal := palette
	for i := 0; i < 256; i++ {
		red := uint32(pal[0])
		green := uint32(pal[1])
		blue := uint32(pal[2])
		pal = pal[3:]

		r.paletteRGBA[i] = (255 << 24) + (blue << 16) + (green << 8) + (red << 0)
	}
	r.paletteRGBA[255] = 0 // 255 is transparent

	// Tonik: create a brighter palette for bmodel textures
	pal = palette
	for i := 0; i < 256; i++ {
		red := uint32(float64(pal[0]) * (2.0 / 1.5))
		if red > 255 {
			red = 255
		}
		green := uint32(float64(pal[1]) * (2.0 / 1.5))
		if green > 255 {
			green = 255
		}
		blue := uint32(float64(pal[2]) * (2.0 / 1.5))
		if blue > 255 {
			blue = 255
		}
		pal = pal[3:]
		r.paletteRGBABright[i] = (255 << 24) + (blue << 16) + (green << 8) + (red << 0)
	}

	r.paletteRGBABright[255] = 0 // 255 is transparent
}

// A colour as "r g b" or as a palette index, with full alpha.
func (r *Renderer) stringToRGB(s string) [4]byte {
	var rgb [4]byte

	qtext.Tokenize(s)
	if qtext.Argc() == 3 {
		rgb[0] = byte(qtext.ParseInt(qtext.Argv(0)))
		rgb[1] = byte(qtext.ParseInt(qtext.Argv(1)))
		rgb[2] = byte(qtext.ParseInt(qtext.Argv(2)))
	} else {
		col := r.paletteRGBA[byte(qtext.ParseInt(s))]
		rgb[0] = byte(col)
		rgb[1] = byte(col >> 8)
		rgb[2] = byte(col >> 16)
	}
	rgb[3] = 255
	return rgb
}
