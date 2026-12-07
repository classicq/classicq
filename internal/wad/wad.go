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
	"sort"

	"github.com/classicq/classicq/internal/checksum"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// wad.h
const (
	sizeof_wadinfo_t  = 12
	sizeof_lumpinfo_t = 32
)

type lumpinfo_t struct {
	filepos  int32
	disksize int32
	size     int32  // uncompressed
	name     string // 16 bytes in the file, must be null terminated
}

// wad.c

type File struct {
	base  []byte
	lumps []lumpinfo_t
}

// Lowercases name and pads with spaces and a terminating 0 to the length
// of lumpinfo_t->name. Used so lumpname lookups can proceed rapidly by
// comparing 4 chars at a time.
func W_CleanupName(in string) string {
	var out []byte

	for i := 0; i < 16; i++ {
		c := qtext.At(in, i)
		if c == 0 {
			break
		}
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		out = append(out, c)
	}
	return string(out)
}

func readLumpinfo(b []byte) lumpinfo_t {
	return lumpinfo_t{
		filepos:  int32(binary.LittleEndian.Uint32(b)),
		disksize: int32(binary.LittleEndian.Uint32(b[4:])),
		size:     int32(binary.LittleEndian.Uint32(b[8:])),
		name:     string(b[16:32]),
	}
}

func W_LoadWadFile(filename string) *File {
	f := &File{base: fs.Load(filename)}
	if f.base == nil {
		sys.Fatalf("W_LoadWadFile: couldn't load %s", filename)
	}

	if fs.FileSize > 512*1024*1024 {
		sys.Fatalf("Wad file %s is too large (%d bytes)\n", filename, fs.FileSize)
	}

	if len(f.base) < sizeof_wadinfo_t || string(f.base[:4]) != "WAD2" {
		sys.Fatalf("Wad file %s doesn't have WAD2 id\n", filename)
	}

	numlumps := int(int32(binary.LittleEndian.Uint32(f.base[4:])))
	infotableofs := int(int32(binary.LittleEndian.Uint32(f.base[8:])))

	if numlumps >= 65536 {
		sys.Fatalf("Wad file %s contains too many lumps (%d)\n", filename, numlumps)
	}

	if infotableofs >= 512*1024*1024 {
		sys.Fatalf("Wad file %s has invalid info table offset (%d)\n", filename, infotableofs)
	}

	if infotableofs >= fs.FileSize || infotableofs+numlumps*sizeof_lumpinfo_t > fs.FileSize {
		sys.Fatalf("Was file %s corrupt. Info table out of range.\n", filename)
	}

	f.lumps = make([]lumpinfo_t, numlumps)
	for i := 0; i < numlumps; i++ {
		f.lumps[i] = readLumpinfo(f.base[infotableofs+i*sizeof_lumpinfo_t:])
		f.lumps[i].name = W_CleanupName(f.lumps[i].name)
	}

	sort.Slice(f.lumps, func(a, b int) bool { return f.lumps[a].filepos < f.lumps[b].filepos })

	for i := range f.lumps {
		lump_p := &f.lumps[i]

		// W_CleanupName stops at the first NUL, so a full 16 byte name is
		// the unterminated case
		if len(lump_p.name) == 16 {
			sys.Fatalf("Was file %s corrupt. Unterminated lump name.\n", filename)
		}

		if lump_p.size <= 0 || lump_p.size >= 512*1024*1024 {
			sys.Fatalf("Wad file %s contains lump with invalid size (%d)\n", filename, lump_p.size)
		}

		// Now find the largest possible size of the lump...
		var lump_end int
		if i+1 != numlumps {
			lump_end = int(f.lumps[i+1].filepos)
		} else {
			lump_end = fs.FileSize
		}

		// If the lump info table is somewhere inside the computed max size, crop it to the beginning of the lump info table
		if infotableofs >= int(lump_p.filepos) && infotableofs <= lump_end {
			lump_end = infotableofs
		}

		if lump_end-int(lump_p.filepos) < int(lump_p.size) {
			lump_p.size = int32(lump_end - int(lump_p.filepos))
		}

		// Now verify that the lump is inside the file and not inside the lump info table
		if lump_p.filepos < 0 || int(lump_p.filepos) >= fs.FileSize {
			sys.Fatalf("Wad file %s contains lump with invalid offset (%d)\n", filename, lump_p.filepos)
		}

		if int(lump_p.filepos+lump_p.size) >= fs.FileSize {
			sys.Fatalf("Wad file %s contains out of bounds lump\n", filename)
		}

		tableend := infotableofs + numlumps*sizeof_lumpinfo_t
		if !((int(lump_p.filepos) <= infotableofs && int(lump_p.filepos+lump_p.size) <= infotableofs) ||
			(int(lump_p.filepos) >= tableend && int(lump_p.filepos+lump_p.size) >= tableend)) {
			sys.Fatalf("Wad file %s contains lump and info table overlap\n", filename)
		}
	}

	return f
}

func (f *File) W_GetLumpinfo(name string) *lumpinfo_t {
	clean := W_CleanupName(name)

	for i := range f.lumps {
		if clean == f.lumps[i].name {
			return &f.lumps[i]
		}
	}

	sys.Fatalf("W_GetLumpinfo: %s not found", name)
	return nil
}

// Returns the lump data, which runs on to the end of the wad.
func (f *File) W_GetLumpName(name string) []byte {
	lump := f.W_GetLumpinfo(name)

	if name == "conchars" {
		if checksum.CRC(f.base[lump.filepos:lump.filepos+lump.size]) == 798 {
			W_InsertOcranaLeds(f.base[lump.filepos:])
		}
	}

	return f.base[lump.filepos:]
}

var ocrana_leds = [4][8][8]byte{
	/* green */
	{
		{0x00, 0x38, 0x3b, 0x3b, 0x3b, 0x3b, 0x35, 0x00},
		{0x38, 0x3b, 0x3d, 0x3f, 0x3f, 0x3d, 0x38, 0x35},
		{0x3b, 0x3d, 0xfe, 0x3f, 0x3f, 0x3f, 0x3b, 0x35},
		{0x3b, 0x3f, 0x3f, 0x3f, 0x3f, 0x3f, 0x3b, 0x35},
		{0x3b, 0x3f, 0x3f, 0x3f, 0x3f, 0x3d, 0x3b, 0x35},
		{0x3b, 0x3d, 0x3f, 0x3f, 0x3d, 0x3b, 0x38, 0x35},
		{0x35, 0x38, 0x3b, 0x3b, 0x3b, 0x38, 0x35, 0x35},
		{0x00, 0x35, 0x35, 0x35, 0x35, 0x35, 0x35, 0x00},
	},
	/* red */
	{
		{0x00, 0xf8, 0xf9, 0xf9, 0xf9, 0xf9, 0x4c, 0x00},
		{0xf8, 0xf9, 0xfa, 0xfb, 0xfb, 0xfa, 0xf8, 0x4c},
		{0xf9, 0xfa, 0xfe, 0xfb, 0xfb, 0xfb, 0xf9, 0x4c},
		{0xf9, 0xfb, 0xfb, 0xfb, 0xfb, 0xfb, 0xf9, 0x4c},
		{0xf9, 0xfb, 0xfb, 0xfb, 0xfb, 0xfa, 0xf9, 0x4c},
		{0xf9, 0xfa, 0xfb, 0xfb, 0xfa, 0xf9, 0xf8, 0x4c},
		{0x4c, 0xf8, 0xf9, 0xf9, 0xf9, 0xf8, 0x4c, 0x4c},
		{0x00, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x00},
	},
	/* yellow */
	{
		{0x00, 0xc8, 0xc5, 0xc5, 0xc5, 0xc5, 0xcb, 0x00},
		{0xc8, 0xc5, 0xc2, 0x6f, 0x6f, 0xc2, 0xc8, 0xcb},
		{0xc5, 0xc2, 0xfe, 0x6f, 0x6f, 0x6f, 0xc5, 0xcb},
		{0xc5, 0x6f, 0x6f, 0x6f, 0x6f, 0x6f, 0xc5, 0xcb},
		{0xc5, 0x6f, 0x6f, 0x6f, 0x6f, 0xc2, 0xc5, 0xcb},
		{0xc5, 0xc2, 0x6f, 0x6f, 0xc2, 0xc5, 0xc8, 0xcb},
		{0xcb, 0xc8, 0xc5, 0xc5, 0xc5, 0xc8, 0xcb, 0xcb},
		{0x00, 0xcb, 0xcb, 0xcb, 0xcb, 0xcb, 0xcb, 0x00},
	},
	/* blue */
	{
		{0x00, 0xd8, 0xd5, 0xd5, 0xd5, 0xd5, 0xdc, 0x00},
		{0xd8, 0xd5, 0xd2, 0xd0, 0xd0, 0xd2, 0xd8, 0xdc},
		{0xd5, 0xd2, 0xfe, 0xd0, 0xd0, 0xd0, 0xd5, 0xdc},
		{0xd5, 0xd0, 0xd0, 0xd0, 0xd0, 0xd0, 0xd5, 0xdc},
		{0xd5, 0xd0, 0xd0, 0xd0, 0xd0, 0xd2, 0xd5, 0xdc},
		{0xd5, 0xd2, 0xd0, 0xd0, 0xd2, 0xd5, 0xd8, 0xdc},
		{0xdc, 0xd8, 0xd5, 0xd5, 0xd5, 0xd8, 0xdc, 0xdc},
		{0x00, 0xdc, 0xdc, 0xdc, 0xdc, 0xdc, 0xdc, 0x00},
	},
}

func W_InsertOcranaLeds(data []byte) {
	for i := 0; i < 4; i++ {
		leddata := (0x80 >> 4 << 10) + (0x06 << 3) + (i << 3)
		for y := 0; y < 8; y++ {
			for x := 0; x < 8; x++ {
				data[leddata] = ocrana_leds[i][y][x]
				leddata++
			}
			leddata += 128 - 8
		}
	}
}

/*
=============================================================================
WAD3 Texture Loading for BSP 3.0 Support
=============================================================================
*/

const TEXWAD_MAXIMAGES = 16384

// a miptex starts with its name, width, height and four mip offsets
const miptexHeaderSize = 40

type texwadlump_t struct {
	name     string
	file     *os.File
	position int
	size     int
}

type Textures struct {
	lumps []texwadlump_t
}

func (t *Textures) WAD3_ClearTextureWads() {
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

func (t *Textures) WAD3_LoadTextureWadFile(filename string) {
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

	var header [sizeof_wadinfo_t]byte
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

	numlumps := int(int32(binary.LittleEndian.Uint32(header[4:])))
	if numlumps < 1 || numlumps > TEXWAD_MAXIMAGES {
		console.Printf("WAD3_LoadTextureWadFile: invalid number of lumps (%d)\n", numlumps)
		file.Close()
		return
	}

	if len(t.lumps)+numlumps > TEXWAD_MAXIMAGES {
		console.Printf("WAD3_LoadTextureWadFile: Too many lumps loaded\n")
		file.Close()
		return
	}

	// the seek is absolute like in C, so a wad inside a pak reads wrong
	infotableofs := int(int32(binary.LittleEndian.Uint32(header[8:])))
	if _, err := file.Seek(int64(infotableofs), io.SeekStart); err != nil {
		console.Printf("WAD3_LoadTextureWadFile: unable to seek to lump table")
		file.Close()
		return
	}

	lumps := make([]byte, sizeof_lumpinfo_t*numlumps)
	if _, err := io.ReadFull(file, lumps); err != nil {
		console.Printf("WAD3_LoadTextureWadFile: unable to read lump table")
		file.Close()
		return
	}

	for i := 0; i < numlumps; i++ {
		lump_p := readLumpinfo(lumps[i*sizeof_lumpinfo_t:])
		lump_p.name = W_CleanupName(lump_p.name)
		j := 0
		for j = 0; j < len(t.lumps); j++ {
			if lump_p.name == t.lumps[j].name {
				break
			}
		}
		if j == len(t.lumps) {
			t.lumps = append(t.lumps, texwadlump_t{name: qtext.Truncate(lump_p.name, qtext.MaxQPath)})
		}
		t.lumps[j].file = file
		t.lumps[j].position = int(lump_p.filepos)
		t.lumps[j].size = int(lump_p.disksize)
	}
}

// converts paletted to rgba
func ConvertWad3ToRGBA(tex []byte) []byte {
	offset := int(int32(binary.LittleEndian.Uint32(tex[24:])))
	if offset == 0 {
		sys.Fatalf("ConvertWad3ToRGBA: tex->offsets[0] == 0")
	}

	width := int(int32(binary.LittleEndian.Uint32(tex[16:])))
	height := int(int32(binary.LittleEndian.Uint32(tex[20:])))
	image_size := width * height
	in := tex[offset:]
	data := make([]byte, image_size*4)
	pal := in[((image_size*85)>>6)+2:]
	for i := 0; i < image_size; i++ {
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

// mt is the miptex_t from the map; the pixels come from it or from one of
// the loaded texture wads
func (t *Textures) WAD3_LoadTexture(mt []byte) []byte {
	if int32(binary.LittleEndian.Uint32(mt[24:])) != 0 {
		return ConvertWad3ToRGBA(mt)
	}

	texname := W_CleanupName(qtext.CString(mt[:16]))
	for i := range t.lumps {
		if texname != t.lumps[i].name {
			continue
		}

		file := t.lumps[i].file
		if _, err := file.Seek(int64(t.lumps[i].position), io.SeekStart); err != nil {
			console.Printf("WAD3_LoadTexture: corrupt WAD3 file")
			return nil
		}

		tex := make([]byte, t.lumps[i].size)
		if _, err := io.ReadFull(file, tex); err != nil || len(tex) < miptexHeaderSize {
			console.Printf("WAD3_LoadTexture: corrupt WAD3 file")
			return nil
		}

		if bytes.Equal(tex[16:24], mt[16:24]) {
			return ConvertWad3ToRGBA(tex)
		}
		return nil
	}

	return nil
}
