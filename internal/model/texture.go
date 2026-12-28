// Copyright (C) 1996-1997 Id Software, Inc.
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

package model

import (
	"errors"
	"fmt"
	"os"

	"github.com/classicq/classicq/internal/checksum"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/wad"
)

// MipLevels is the number of mip levels a map stores of a texture.
const MipLevels = 4

// TexFlags are the flags of a TexInfo.
type TexFlags int32

// TexSpecial is the flag of sky and liquids: no lightmap and no limit on the
// size of a surface.
const TexSpecial TexFlags = 1

// Texture is a texture of a map. The renderer sets the texture numbers and
// links the surfaces to draw into the chains. Only the built-in checkerboard
// has its mips in pixels, at offsets.
type Texture struct {
	Name          string
	Width, Height uint32
	Tex           int
	Fullbright    int // index of fullbright mask or 0
	Chain         [2]*Surface
	ChainTail     [2]**Surface
	AnimTotal     int // total tenths in sequence ( 0 = no)
	AnimMin       int // time for this frame min <=time< max
	AnimMax       int
	AnimNext      *Texture // in the animation sequence
	AltAnims      *Texture // bmodels in frame 1 use these
	offsets       [MipLevels]uint32
	Color         uint32
	IsLuma        bool
	pixels        []byte
}

// TexInfo maps the vertices of a surface to texture coordinates.
type TexInfo struct {
	Vecs    [2][4]float32
	Texture *Texture
	Flags   TexFlags
}

var texWads wad.Textures

// WadTexture returns the RGBA pixels of a Half-Life map texture from the wads
// the map names, or nil when none has it.
func WadTexture(miptex []byte) []byte {
	pixels, err := texWads.Load(miptex)
	if err != nil {
		console.Printf("%v\n", err)
	}
	return pixels
}

// openTextureWad adds a wad that the map names to the texture wads. A wad that
// is there but cannot be used is reported and skipped.
func openTextureWad(name string) error {
	err := texWads.Open(name)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		console.Printf("%v\n", err)
		return nil
	}
	return err
}

// NoTexture is the checkerboard that stands in for a texture a map does not
// have.
var NoTexture = newNoTexture()

func newNoTexture() *Texture {
	tx := &Texture{pixels: make([]byte, 16*16+8*8+4*4+2*2)}
	tx.Name = "notexture"
	tx.Width = 16
	tx.Height = 16
	tx.offsets[0] = 0
	tx.offsets[1] = tx.offsets[0] + 16*16
	tx.offsets[2] = tx.offsets[1] + 8*8
	tx.offsets[3] = tx.offsets[2] + 4*4

	for m := range 4 {
		dest := tx.offsets[m]
		for y := 0; y < (16 >> m); y++ {
			for x := 0; x < (16 >> m); x++ {
				if (y < (8 >> m)) != (x < (8 >> m)) {
					tx.pixels[dest] = 0
				} else {
					tx.pixels[dest] = 0x0e
				}
				dest++
			}
		}
	}

	return tx
}

// IsTurbTexture reports whether the name is that of a liquid in the format of
// the map.
func (m *Model) IsTurbTexture(name string) bool {
	return (m.BSPVersion == BSPVersionQ1 && qtext.At(name, 0) == '*') ||
		(m.BSPVersion == BSPVersionHL && qtext.At(name, 0) == '!')
}

// IsSkyTexture reports whether the name is that of a sky.
func IsSkyTexture(name string) bool {
	return qtext.At(name, 0) == 's' && qtext.At(name, 1) == 'k' && qtext.At(name, 2) == 'y'
}

// IsAlphaTexture reports whether the name is that of a fence texture, where
// palette index 255 is transparent.
func IsAlphaTexture(name string) bool {
	return qtext.At(name, 0) == '{'
}

// a texture record: name[16], width, height, offsets[4]
const miptexSize = 40

func (m *Model) loadTextures(l *lump) error {
	var anims, altAnims [10]*Texture

	if l.length == 0 {
		m.Textures = nil
		return nil
	}

	data := lumpData(l)
	numMiptex := int(leLong(data))

	if numMiptex < 0 || numMiptex > 4096 {
		return fmt.Errorf("bad texture count %d", numMiptex)
	}

	var block []Texture
	if numMiptex != 0 {
		m.Textures = make([]*Texture, numMiptex)
		block = make([]Texture, numMiptex)
	}

	for i := range numMiptex {
		var offsets [MipLevels]uint32

		offset := leLong(data[4+i*4:])
		if offset == -1 {
			continue
		}

		noData := false
		if uint32(offset)&(1<<31) != 0 {
			noData = true
			offset = int32(uint32(offset) &^ (1 << 31))
		}

		mt := data[offset:]
		tx := &block[i]
		m.Textures[i] = tx

		name := qtext.CString(mt[:16])
		tx.Name = name
		if tx.Name == "" {
			tx.Name = qtext.Truncate(fmt.Sprintf("unnamed%d", i), 16)
			console.DPrintf("Warning: unnamed texture in %s, renaming to %.16s\n", m.Name, tx.Name)
		}

		tx.Width = uint32(leLong(mt[16:]))
		tx.Height = uint32(leLong(mt[20:]))

		if tx.Width&15 != 0 || tx.Height&15 != 0 {
			return fmt.Errorf("texture %.16s is not 16 aligned", name)
		}

		if !noData {
			for j := range MipLevels {
				offsets[j] = uint32(leLong(mt[24+j*4:]))
			}
		}

		// HACK HACK HACK
		if name == "shot1sid" && tx.Width == 32 && tx.Height == 32 && checksum.CRC(mt[miptexSize:miptexSize+32*32]) == 65393 {
			// This texture in b_shell1.bsp has some of the first 32 pixels painted white.
			// They are invisible in software, but look really ugly in GL. So we just copy
			// 32 pixels from the bottom to make it look nice.
			copy(mt[miptexSize:miptexSize+32], mt[miptexSize+32*31:miptexSize+32*32])
		}

		host.LoadTexture(m, tx, mt, offsets, noData)
	}

	// sequence the animations
	for i := range numMiptex {
		tx := m.Textures[i]
		if tx == nil || qtext.At(tx.Name, 0) != '+' {
			continue
		}
		if tx.AnimNext != nil {
			continue // already sequenced
		}

		// find the number of frames in the animation
		anims = [10]*Texture{}
		altAnims = [10]*Texture{}

		total := int(qtext.At(tx.Name, 1))
		altTotal := 0
		if total >= 'a' && total <= 'z' {
			total -= 'a' - 'A'
		}
		if total >= '0' && total <= '9' {
			total -= '0'
			altTotal = 0
			anims[total] = tx
			total++
		} else if total >= 'A' && total <= 'J' {
			altTotal = total - 'A'
			total = 0
			altAnims[altTotal] = tx
			altTotal++
		} else {
			return fmt.Errorf("bad animating texture %.16s", tx.Name)
		}

		for j := i + 1; j < numMiptex; j++ {
			tx2 := m.Textures[j]
			if tx2 == nil || qtext.At(tx2.Name, 0) != '+' {
				continue
			}
			if tx2.Name[2:] != tx.Name[2:] {
				continue
			}

			num := int(qtext.At(tx2.Name, 1))
			if num >= 'a' && num <= 'z' {
				num -= 'a' - 'A'
			}
			if num >= '0' && num <= '9' {
				num -= '0'
				anims[num] = tx2
				if num+1 > total {
					total = num + 1
				}
			} else if num >= 'A' && num <= 'J' {
				num = num - 'A'
				altAnims[num] = tx2
				if num+1 > altTotal {
					altTotal = num + 1
				}
			} else {
				return fmt.Errorf("bad animating texture %.16s", tx.Name)
			}
		}

		const animCycle = 2
		// link them all together
		for j := 0; j < total; j++ {
			tx2 := anims[j]
			if tx2 == nil {
				return fmt.Errorf("missing frame %d of %.16s", j, tx.Name)
			}
			tx2.AnimTotal = total * animCycle
			tx2.AnimMin = j * animCycle
			tx2.AnimMax = (j + 1) * animCycle
			tx2.AnimNext = anims[(j+1)%total]
			if altTotal != 0 {
				tx2.AltAnims = altAnims[0]
			}
		}
		for j := 0; j < altTotal; j++ {
			tx2 := altAnims[j]
			if tx2 == nil {
				return fmt.Errorf("missing frame %d of %.16s", j, tx.Name)
			}
			tx2.AnimTotal = altTotal * animCycle
			tx2.AnimMin = j * animCycle
			tx2.AnimMax = (j + 1) * animCycle
			tx2.AnimNext = altAnims[(j+1)%altTotal]
			if total != 0 {
				tx2.AltAnims = anims[0]
			}
		}
	}

	return nil
}

const texInfoSize = 40

func (m *Model) loadTexInfo(l *lump) error {
	if l.length%texInfoSize != 0 {
		return errors.New("bad texinfo lump size")
	}
	count := int(l.length) / texInfoSize
	in := lumpData(l)
	out := make([]TexInfo, count)

	m.texInfo = out

	for i := range count {
		b := in[i*texInfoSize:]
		o := &out[i]
		for j := range 2 {
			for k := range 4 {
				o.Vecs[j][k] = leFloat(b[(j*4+k)*4:])
			}
		}

		miptex := int(leLong(b[32:]))
		o.Flags = TexFlags(leLong(b[36:]))

		if m.Textures == nil {
			o.Texture = NoTexture
			o.Flags = 0
		} else {
			if miptex >= len(m.Textures) {
				return errors.New("bad texture number in a texinfo")
			}
			o.Texture = m.Textures[miptex]
			if o.Texture == nil {
				o.Texture = NoTexture // texture not found
				o.Flags = 0
			}
		}
	}

	return nil
}

func openEntityWads(data string) error {
	var token string
	var ok bool

	texWads.Close()

	if data == "" {
		return nil
	}
	if token, data, ok = qtext.Parse(data); !ok {
		return nil
	}

	if qtext.At(token, 0) != '{' {
		return nil // malformed
	}

	for {
		if token, data, ok = qtext.Parse(data); !ok {
			return nil // malformed
		}

		if qtext.At(token, 0) == '}' {
			break // end of worldspawn
		}

		key := token
		if qtext.At(key, 0) == '_' {
			key = key[1:]
		}
		key = qtext.Truncate(key, 1024)

		for len(key) > 0 && key[len(key)-1] == ' ' { // remove trailing spaces
			key = key[:len(key)-1]
		}

		if token, data, ok = qtext.Parse(data); !ok {
			return nil // malformed
		}

		value := qtext.Truncate(token, 1024)

		if key == "sky" || key == "skyname" {
			host.SetSkyName(value)
		}

		if key == "wad" {
			j := 0
			i := 0
			for i = 0; i < len(value); i++ {
				if value[i] != ';' && value[i] != '\\' && value[i] != '/' && value[i] != ':' {
					break
				}
			}
			if qtext.At(value, i) == 0 {
				continue
			}
			for ; i < 1024; i++ {
				// ignore path - the \\ check is for HalfLife... stupid windoze 'programmers'...
				c := qtext.At(value, i)
				if c == '\\' || c == '/' || c == ':' {
					j = i + 1
				} else if c == ';' || c == 0 {
					if j < i {
						if err := openTextureWad(value[j:i]); err != nil {
							return err
						}
					}
					j = i + 1
					if c == 0 {
						break
					}
				}
			}
		}
	}

	return nil
}
