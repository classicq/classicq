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
	"fmt"
	"io"
	"os"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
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

// Open adds the lumps of a WAD3 file to the set; a lump replaces an earlier
// one of the same name. A file that cannot be found is a host error.
func (t *Textures) Open(filename string) {
	var file *os.File
	var flen int

	if file, flen = fs.Open(fmt.Sprintf("textures/wad3/%s", filename)); flen == -1 {
		if file, flen = fs.Open(fmt.Sprintf("textures/halflife/%s", filename)); flen == -1 {
			if file, flen = fs.Open(fmt.Sprintf("textures/%s", filename)); flen == -1 {
				if file, flen = fs.Open(filename); flen == -1 {
					qerr.Errorf("Couldn't load halflife wad \"%s\"\n", filename)
				}
			}
		}
	}

	var header [headerSize]byte
	if _, err := io.ReadFull(file, header[:]); err != nil {
		console.Printf("WAD3_LoadTextureWadFile: unable to read wad header")
		file.Close()
		return
	}

	if string(header[:4]) != "WAD3" {
		console.Printf("WAD3_LoadTextureWadFile: Wad file %s doesn't have WAD3 id\n", filename)
		file.Close()
		return
	}

	numLumps := int(int32(binary.LittleEndian.Uint32(header[4:])))
	if numLumps < 1 || numLumps > maxTextures {
		console.Printf("WAD3_LoadTextureWadFile: invalid number of dir (%d)\n", numLumps)
		file.Close()
		return
	}

	if len(t.lumps)+numLumps > maxTextures {
		console.Printf("WAD3_LoadTextureWadFile: Too many dir loaded\n")
		file.Close()
		return
	}

	// the seek is absolute like in C, so a wad inside a pak reads wrong
	dirOffset := int(int32(binary.LittleEndian.Uint32(header[8:])))
	if _, err := file.Seek(int64(dirOffset), io.SeekStart); err != nil {
		console.Printf("WAD3_LoadTextureWadFile: unable to seek to lump table")
		file.Close()
		return
	}

	dir := make([]byte, entrySize*numLumps)
	if _, err := io.ReadFull(file, dir); err != nil {
		console.Printf("WAD3_LoadTextureWadFile: unable to read lump table")
		file.Close()
		return
	}

	for i := 0; i < numLumps; i++ {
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
}

// miptexRGBA converts the paletted pixels of a miptex to RGBA. In a texture
// named with a leading '{' the last palette entry is transparent.
func miptexRGBA(tex []byte) []byte {
	offset := int(int32(binary.LittleEndian.Uint32(tex[24:])))
	if offset == 0 {
		sys.Fatalf("ConvertWad3ToRGBA: tex->offsets[0] == 0")
	}

	width := int(int32(binary.LittleEndian.Uint32(tex[16:])))
	height := int(int32(binary.LittleEndian.Uint32(tex[20:])))
	size := width * height
	in := tex[offset:]
	data := make([]byte, size*4)
	pal := in[((size*85)>>6)+2:]
	for i := 0; i < size; i++ {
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
// It returns nil when there is none.
func (t *Textures) Load(miptex []byte) []byte {
	if int32(binary.LittleEndian.Uint32(miptex[24:])) != 0 {
		return miptexRGBA(miptex)
	}

	name := cleanName(qtext.CString(miptex[:16]))
	for i := range t.lumps {
		if name != t.lumps[i].name {
			continue
		}

		file := t.lumps[i].file
		if _, err := file.Seek(int64(t.lumps[i].pos), io.SeekStart); err != nil {
			console.Printf("WAD3_LoadTexture: corrupt WAD3 file")
			return nil
		}

		tex := make([]byte, t.lumps[i].size)
		if _, err := io.ReadFull(file, tex); err != nil || len(tex) < miptexHeaderSize {
			console.Printf("WAD3_LoadTexture: corrupt WAD3 file")
			return nil
		}

		if bytes.Equal(tex[16:24], miptex[16:24]) {
			return miptexRGBA(tex)
		}
		return nil
	}

	return nil
}
