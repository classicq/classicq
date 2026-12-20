// Copyright (C) 2012 Mark Olsen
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
	"github.com/classicq/classicq/internal/image"
	"github.com/classicq/classicq/internal/qtext"
)

var baseSkin = cvar.Var{Name: "baseskin", Default: "base"}
var noSkins = cvar.Var{Name: "noskins", Default: "0"}

type skinSourceKind int

const (
	sourceSolidColour skinSourceKind = iota
	sourcePaletted
	sourcePalettedTranslated
	sourceTruecolour
)

// kind says whether the colours or the pixels are set
type skinSource struct {
	next *skinSource

	kind skinSourceKind

	translations *skinTranslation

	name string

	colours [3]float32

	width  uint
	height uint
	data   []byte
}

type skinTranslation struct {
	next *skinTranslation

	top    uint
	bottom uint

	tex *skinTex
}

func setupSkinTexture(source *skinSource) {
	width := source.width
	height := source.height

	if width > 296 {
		width = 296
	}

	if height > 194 {
		height = 194
	}

	source.kind = sourcePaletted

	p := 0
	for y := uint(0); y < height; y++ {
		for x := uint(0); x < width; x++ {
			c := source.data[p+int(x)]
			if (c >= 16 && c < 32) || (c >= 96 && c < 112) {
				source.kind = sourcePalettedTranslated
				break
			}
		}

		if source.kind == sourcePalettedTranslated {
			break
		}

		p += int(source.width)
	}
}

func (r *Renderer) findSkinSource(skinname string) *skinSource {
	if skinname == "" || noSkins.Float() == 1 {
		skinname = baseSkin.String()
	}

	source := r.skinSources
	for source != nil {
		if source.name == skinname {
			return source
		}

		source = source.next
	}

	source = &skinSource{}
	source.name = skinname

	ok := true

	if qtext.ParseRGB(skinname, &source.colours) {
		source.kind = sourceSolidColour
	} else if source.data = nil; skinname != "" && func() bool {
		var w, h int
		source.data, w, h = image.LoadPNG(fmt.Sprintf("skins/%s.png", skinname), 0, 0)
		source.width, source.height = uint(w), uint(h)
		return source.data != nil
	}() {
		source.kind = sourceTruecolour
	} else if skinname != "" && func() bool {
		var w, h int
		source.data, w, h = image.LoadPCX(fmt.Sprintf("skins/%s.pcx", skinname), 0, 0)
		source.width, source.height = uint(w), uint(h)
		return source.data != nil
	}() {
		setupSkinTexture(source)
	} else if data, w, h := image.LoadPCX("skins/base.pcx", 0, 0); data != nil {
		source.data, source.width, source.height = data, uint(w), uint(h)
		setupSkinTexture(source)
	} else if skinname == "base" {
		if r.defaultSkin != nil {
			source.data = make([]byte, 296*194)
			copy(source.data, r.defaultSkin)
			source.width = 296
			source.height = 194
			setupSkinTexture(source)
		} else {
			source.kind = sourceSolidColour
			source.colours[0] = 1
			source.colours[1] = 0
			source.colours[2] = 1
		}
	} else {
		ok = false
	}

	if ok {
		source.next = r.skinSources
		r.skinSources = source

		return source
	}

	if skinname != "base" {
		return r.findSkinSource("base")
	}

	return nil
}

func (r *Renderer) deleteSkinSource(source *skinSource) {
	next := source.translations
	for next != nil {
		translation := next
		next = translation.next

		r.freeSkinTex(translation.tex)
	}

	if source == r.skinSources {
		r.skinSources = source.next
	} else {
		s := r.skinSources
		for s != nil {
			if s.next == source {
				s.next = source.next
				break
			}

			s = s.next
		}
	}
}

func (r *Renderer) translatedSkin(skinname string, topcolour, bottomcolour uint) *skinTex {
	var skinimp *skinTex

	source := r.findSkinSource(skinname)
	if source == nil {
		return nil
	}

	if topcolour > 13 {
		topcolour = 13
	}

	if bottomcolour > 13 {
		bottomcolour = 13
	}

	translation := source.translations
	for translation != nil {
		if (translation.top == topcolour && translation.bottom == bottomcolour) ||
			source.kind == sourceSolidColour ||
			source.kind == sourcePaletted {
			return translation.tex
		}

		translation = translation.next
	}

	translation = &skinTranslation{}

	if source.kind == sourceSolidColour {
		skinimp = r.newSolidSkin(source.colours[:])
	} else if source.kind == sourcePaletted {
		skinimp = r.newPalettedSkin(source.data, 296, 194, source.width)
	} else if source.kind == sourcePalettedTranslated {
		var table [256]byte

		translated := make([]byte, 296*194)

		top := topcolour * 16
		bottom := bottomcolour * 16

		for i := uint(0); i < 16; i++ {
			table[i] = byte(i)
		}

		if top < 128 {
			for i := uint(0); i < 16; i++ {
				table[i+16] = byte(top + i)
			}
		} else {
			for i := uint(0); i < 16; i++ {
				table[i+16] = byte(top + 15 - i)
			}
		}

		for i := 32; i < 96; i++ {
			table[i] = byte(i)
		}

		if bottom < 128 {
			for i := uint(0); i < 16; i++ {
				table[i+96] = byte(bottom + i)
			}
		} else {
			for i := uint(0); i < 16; i++ {
				table[i+96] = byte(bottom + 15 - i)
			}
		}

		for i := 112; i < 256; i++ {
			table[i] = byte(i)
		}

		src := 0
		dst := 0

		width := source.width
		if width > 296 {
			width = 296
		}

		height := source.height
		if height > 194 {
			height = 194
		}

		y := uint(0)
		for y = 0; y < height; y++ {
			x := uint(0)
			for x = 0; x < width; x++ {
				translated[dst+int(x)] = table[source.data[src+int(x)]]
			}

			for ; x < 296; x++ {
				translated[dst+int(x)] = 0
			}

			src += int(source.width)
			dst += 296
		}

		if y != 194 {
			for i := dst; i < dst+int(194-y)*296; i++ {
				translated[i] = 0
			}
		}

		skinimp = r.newPalettedSkin(translated, 296, 194, 296)
	} else if source.kind == sourceTruecolour {
		skinimp = r.newTruecolourSkin(source.data, source.width, source.height)
	}

	if skinimp != nil {
		translation.top = topcolour
		translation.bottom = bottomcolour
		translation.tex = skinimp

		translation.next = source.translations
		source.translations = translation

		return skinimp
	}

	return nil
}

// SetDefaultSkin keeps the skin of the player model, for players without one
// of their own.
func (r *Renderer) SetDefaultSkin(data []byte, width, height uint) {
	if width < 296 || height < 194 {
		return
	}

	if r.defaultSkin == nil {
		r.defaultSkin = make([]byte, 296*194)
	}

	src := 0
	dst := 0

	for y := 0; y < 194; y++ {
		copy(r.defaultSkin[dst:dst+296], data[src:src+296])

		src += int(width)
		dst += 296
	}
}

// FreeSkins drops every loaded player skin; they load again when next drawn.
func (r *Renderer) FreeSkins() {
	for r.skinSources != nil {
		r.deleteSkinSource(r.skinSources)
	}
}

// ShutdownSkins frees the player skins and forgets the default one.
func (r *Renderer) ShutdownSkins() {
	r.FreeSkins()

	r.defaultSkin = nil
}
