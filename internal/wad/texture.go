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

package wad

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/qtext"
)

const maxTextures = 16384

// a miptex starts with its name, width, height and four mip offsets
const miptexHeaderSize = 40

// texture is a lump of an open texture wad.
type texture struct {
	name string
	file *os.File
	pos  int
	size int
}

// Textures is the set of open Half-Life texture wads that a map takes its
// textures from. The zero value is an empty set.
type Textures struct {
	lumps []texture
}

// Close closes the wad files and empties the set.
func (t *Textures) Close() {
	for i := range t.lumps {
		if t.lumps[i].file == nil {
			continue
		}

		for j := i + 1; j < len(t.lumps); j++ {
			if t.lumps[j].file == t.lumps[i].file {
				t.lumps[j].file = nil
			}
		}

		t.lumps[i].file.Close()
	}

	t.lumps = nil
}

// Open adds the lumps of a WAD3 file to the set. A lump replaces an earlier
// one of the same name.
func (t *Textures) Open(filename string) error {
	var file *os.File
	var err error

	for _, dir := range []string{"textures/wad3/", "textures/halflife/", "textures/", ""} {
		if file, _, err = fs.Open(dir + filename); err == nil {
			break
		}
	}
	if err != nil {
		return err
	}

	if err := t.add(file); err != nil {
		file.Close()
		return fmt.Errorf("%s: %w", filename, err)
	}
	return nil
}

// add reads the directory of an open wad into the set.
func (t *Textures) add(file *os.File) error {
	var header [headerSize]byte
	if _, err := io.ReadFull(file, header[:]); err != nil {
		return err
	}

	if string(header[:4]) != "WAD3" {
		return errors.New("not a WAD3 file")
	}

	numLumps := int(int32(binary.LittleEndian.Uint32(header[4:])))
	if numLumps < 1 || numLumps > maxTextures {
		return fmt.Errorf("bad lump count (%d)", numLumps)
	}

	if len(t.lumps)+numLumps > maxTextures {
		return errors.New("too many textures in the open wads")
	}

	// a wad inside a pak reads wrong because the seek is absolute
	dirOffset := int(int32(binary.LittleEndian.Uint32(header[8:])))
	if _, err := file.Seek(int64(dirOffset), io.SeekStart); err != nil {
		return err
	}

	dir := make([]byte, entrySize*numLumps)
	if _, err := io.ReadFull(file, dir); err != nil {
		return err
	}

	for i := range numLumps {
		e := readEntry(dir[i*entrySize:])
		e.name = cleanName(e.name)
		j := 0
		for j = 0; j < len(t.lumps); j++ {
			if e.name == t.lumps[j].name {
				break
			}
		}
		if j == len(t.lumps) {
			t.lumps = append(t.lumps, texture{name: qtext.Truncate(e.name, qtext.MaxQPath)})
		}
		t.lumps[j].file = file
		t.lumps[j].pos = int(e.pos)
		t.lumps[j].size = int(e.diskSize)
	}

	return nil
}

// miptexRGBA converts the paletted pixels of a miptex that has them to RGBA.
// In a texture named with a leading '{' the last palette entry is
// transparent.
func miptexRGBA(tex []byte) []byte {
	offset := int(int32(binary.LittleEndian.Uint32(tex[24:])))
	width := int(int32(binary.LittleEndian.Uint32(tex[16:])))
	height := int(int32(binary.LittleEndian.Uint32(tex[20:])))
	size := width * height
	in := tex[offset:]
	data := make([]byte, size*4)
	pal := in[((size*85)>>6)+2:]
	for i := range size {
		p := int(in[i])
		if tex[0] == '{' && p == 255 {
			data[i*4+0] = 0
			data[i*4+1] = 0
			data[i*4+2] = 0
			data[i*4+3] = 0
		} else {
			p *= 3
			data[i*4+0] = pal[p]
			data[i*4+1] = pal[p+1]
			data[i*4+2] = pal[p+2]
			data[i*4+3] = 255
		}
	}
	return data
}

// Load returns the RGBA pixels of a map texture: from the miptex itself when
// it has them, otherwise from the lump of the same name and size in the set.
// The pixels are nil when the set has no such lump.
func (t *Textures) Load(miptex []byte) ([]byte, error) {
	if binary.LittleEndian.Uint32(miptex[24:]) != 0 {
		return miptexRGBA(miptex), nil
	}

	name := cleanName(qtext.CString(miptex[:16]))
	for i := range t.lumps {
		if name != t.lumps[i].name {
			continue
		}

		file := t.lumps[i].file
		if _, err := file.Seek(int64(t.lumps[i].pos), io.SeekStart); err != nil {
			return nil, fmt.Errorf("texture %s: %w", name, err)
		}

		tex := make([]byte, t.lumps[i].size)
		if _, err := io.ReadFull(file, tex); err != nil {
			return nil, fmt.Errorf("texture %s: %w", name, err)
		}
		if len(tex) < miptexHeaderSize {
			return nil, fmt.Errorf("texture %s: lump too short", name)
		}

		if !bytes.Equal(tex[16:24], miptex[16:24]) {
			return nil, nil
		}
		if binary.LittleEndian.Uint32(tex[24:]) == 0 {
			return nil, fmt.Errorf("texture %s: lump without pixels", name)
		}
		return miptexRGBA(tex), nil
	}

	return nil, nil
}
