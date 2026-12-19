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

package engine

import (
	"fmt"

	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/image"
	"github.com/classicq/classicq/internal/qtext"
)

var baseskin = cvar.Var{Name: "baseskin", Default: "base"}
var noskins = cvar.Var{Name: "noskins", Default: "0"}

type SkinSourceType int

const (
	SKINSOURCE_SOLIDCOLOUR SkinSourceType = iota
	SKINSOURCE_TEXTURE_PALETTED
	SKINSOURCE_TEXTURE_PALETTED_TRANSLATED
	SKINSOURCE_TEXTURE_TRUECOLOUR
)

// the C union holds either the colour or the texture; type_ says which
type SkinSource struct {
	next *SkinSource

	type_ SkinSourceType

	translations *SkinTranslation

	skinname string

	colours [3]float32

	width  uint
	height uint
	data   []byte
}

type SkinTranslation struct {
	next *SkinTranslation

	topcolour    uint
	bottomcolour uint

	skinimp *SkinImp
}

func Skin_SetupTexture(source *SkinSource) {
	width := source.width
	height := source.height

	if width > 296 {
		width = 296
	}

	if height > 194 {
		height = 194
	}

	source.type_ = SKINSOURCE_TEXTURE_PALETTED

	p := 0
	for y := uint(0); y < height; y++ {
		for x := uint(0); x < width; x++ {
			c := source.data[p+int(x)]
			if (c >= 16 && c < 32) || (c >= 96 && c < 112) {
				source.type_ = SKINSOURCE_TEXTURE_PALETTED_TRANSLATED
				break
			}
		}

		if source.type_ == SKINSOURCE_TEXTURE_PALETTED_TRANSLATED {
			break
		}

		p += int(source.width)
	}
}

func (r *Renderer) Skin_GetSource(skinname string) *SkinSource {
	if skinname == "" || noskins.Float() == 1 {
		skinname = baseskin.String()
	}

	source := r.skinsources
	for source != nil {
		if source.skinname == skinname {
			return source
		}

		source = source.next
	}

	source = &SkinSource{}
	source.skinname = skinname

	ok := true

	if qtext.ParseRGB(skinname, &source.colours) {
		source.type_ = SKINSOURCE_SOLIDCOLOUR
	} else if source.data = nil; skinname != "" && func() bool {
		var w, h int
		source.data, w, h = image.LoadPNG(fmt.Sprintf("skins/%s.png", skinname), 0, 0)
		source.width, source.height = uint(w), uint(h)
		return source.data != nil
	}() {
		source.type_ = SKINSOURCE_TEXTURE_TRUECOLOUR
	} else if skinname != "" && func() bool {
		var w, h int
		source.data, w, h = image.LoadPCX(fmt.Sprintf("skins/%s.pcx", skinname), 0, 0)
		source.width, source.height = uint(w), uint(h)
		return source.data != nil
	}() {
		Skin_SetupTexture(source)
	} else if data, w, h := image.LoadPCX("skins/base.pcx", 0, 0); data != nil {
		source.data, source.width, source.height = data, uint(w), uint(h)
		Skin_SetupTexture(source)
	} else if skinname == "base" {
		if r.defaultskin != nil {
			source.data = make([]byte, 296*194)
			copy(source.data, r.defaultskin)
			source.width = 296
			source.height = 194
			Skin_SetupTexture(source)
		} else {
			source.type_ = SKINSOURCE_SOLIDCOLOUR
			source.colours[0] = 1
			source.colours[1] = 0
			source.colours[2] = 1
		}
	} else {
		ok = false
	}

	if ok {
		source.next = r.skinsources
		r.skinsources = source

		return source
	}

	if skinname != "base" {
		return r.Skin_GetSource("base")
	}

	return nil
}

func (r *Renderer) Skin_DeleteSource(source *SkinSource) {
	next := source.translations
	for next != nil {
		translation := next
		next = translation.next

		r.SkinImp_Destroy(translation.skinimp)
	}

	if source == r.skinsources {
		r.skinsources = source.next
	} else {
		s := r.skinsources
		for s != nil {
			if s.next == source {
				s.next = source.next
				break
			}

			s = s.next
		}
	}
}

func (r *Renderer) Skin_GetTranslation(skinname string, topcolour, bottomcolour uint) *SkinImp {
	var skinimp *SkinImp

	source := r.Skin_GetSource(skinname)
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
		if (translation.topcolour == topcolour && translation.bottomcolour == bottomcolour) ||
			source.type_ == SKINSOURCE_SOLIDCOLOUR ||
			source.type_ == SKINSOURCE_TEXTURE_PALETTED {
			return translation.skinimp
		}

		translation = translation.next
	}

	translation = &SkinTranslation{}

	if source.type_ == SKINSOURCE_SOLIDCOLOUR {
		skinimp = r.SkinImp_CreateSolidColour(source.colours[:])
	} else if source.type_ == SKINSOURCE_TEXTURE_PALETTED {
		skinimp = r.SkinImp_CreateTexturePaletted(source.data, 296, 194, source.width)
	} else if source.type_ == SKINSOURCE_TEXTURE_PALETTED_TRANSLATED {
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

		skinimp = r.SkinImp_CreateTexturePaletted(translated, 296, 194, 296)
	} else if source.type_ == SKINSOURCE_TEXTURE_TRUECOLOUR {
		skinimp = r.SkinImp_CreateTextureTruecolour(source.data, source.width, source.height)
	}

	if skinimp != nil {
		translation.topcolour = topcolour
		translation.bottomcolour = bottomcolour
		translation.skinimp = skinimp

		translation.next = source.translations
		source.translations = translation

		return skinimp
	}

	return nil
}

func (r *Renderer) Skin_SetDefault(data []byte, width, height uint) {
	if width < 296 || height < 194 {
		return
	}

	if r.defaultskin == nil {
		r.defaultskin = make([]byte, 296*194)
	}

	src := 0
	dst := 0

	for y := 0; y < 194; y++ {
		copy(r.defaultskin[dst:dst+296], data[src:src+296])

		src += int(width)
		dst += 296
	}
}

func (r *Renderer) Skin_FreeAll() {
	for r.skinsources != nil {
		r.Skin_DeleteSource(r.skinsources)
	}
}

func Skin_CvarInit() {
	cvar.SetGroup(cvar.GroupSkin)
	cvar.Register(&baseskin)
	cvar.Register(&noskins)
	cvar.ResetGroup()
}

func Skin_Init() {
}

func (r *Renderer) Skin_Shutdown() {
	r.Skin_FreeAll()

	r.defaultskin = nil
}
