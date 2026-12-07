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
	"encoding/binary"
	"sort"

	"github.com/classicq/classicq/internal/checksum"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// wad.h
const (
	headerSize = 12
	entrySize  = 32
)

type entry struct {
	pos      int32
	diskSize int32
	size     int32  // uncompressed
	name     string // 16 bytes in the file, must be null terminated
}

// wad.c

type File struct {
	data  []byte
	lumps []entry
}

// Lowercases name and pads with spaces and a terminating 0 to the length
// of lumpinfo_t->name. Used so lumpname lookups can proceed rapidly by
// comparing 4 chars at a time.
func cleanName(name string) string {
	var out []byte

	for i := 0; i < 16; i++ {
		c := qtext.At(name, i)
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

func readEntry(b []byte) entry {
	return entry{
		pos:      int32(binary.LittleEndian.Uint32(b)),
		diskSize: int32(binary.LittleEndian.Uint32(b[4:])),
		size:     int32(binary.LittleEndian.Uint32(b[8:])),
		name:     string(b[16:32]),
	}
}

func Load(filename string) *File {
	f := &File{data: fs.Load(filename)}
	if f.data == nil {
		sys.Fatalf("W_LoadWadFile: couldn't load %s", filename)
	}

	if fs.FileSize > 512*1024*1024 {
		sys.Fatalf("Wad file %s is too large (%d bytes)\n", filename, fs.FileSize)
	}

	if len(f.data) < headerSize || string(f.data[:4]) != "WAD2" {
		sys.Fatalf("Wad file %s doesn't have WAD2 id\n", filename)
	}

	numLumps := int(int32(binary.LittleEndian.Uint32(f.data[4:])))
	dirOffset := int(int32(binary.LittleEndian.Uint32(f.data[8:])))

	if numLumps >= 65536 {
		sys.Fatalf("Wad file %s contains too many lumps (%d)\n", filename, numLumps)
	}

	if dirOffset >= 512*1024*1024 {
		sys.Fatalf("Wad file %s has invalid info table offset (%d)\n", filename, dirOffset)
	}

	if dirOffset >= fs.FileSize || dirOffset+numLumps*entrySize > fs.FileSize {
		sys.Fatalf("Was file %s corrupt. Info table out of range.\n", filename)
	}

	f.lumps = make([]entry, numLumps)
	for i := 0; i < numLumps; i++ {
		f.lumps[i] = readEntry(f.data[dirOffset+i*entrySize:])
		f.lumps[i].name = cleanName(f.lumps[i].name)
	}

	sort.Slice(f.lumps, func(a, b int) bool { return f.lumps[a].pos < f.lumps[b].pos })

	for i := range f.lumps {
		e := &f.lumps[i]

		// W_CleanupName stops at the first NUL, so a full 16 byte name is
		// the unterminated case
		if len(e.name) == 16 {
			sys.Fatalf("Was file %s corrupt. Unterminated lump name.\n", filename)
		}

		if e.size <= 0 || e.size >= 512*1024*1024 {
			sys.Fatalf("Wad file %s contains lump with invalid size (%d)\n", filename, e.size)
		}

		// Now find the largest possible size of the lump...
		var end int
		if i+1 != numLumps {
			end = int(f.lumps[i+1].pos)
		} else {
			end = fs.FileSize
		}

		// If the lump info table is somewhere inside the computed max size, crop it to the beginning of the lump info table
		if dirOffset >= int(e.pos) && dirOffset <= end {
			end = dirOffset
		}

		if end-int(e.pos) < int(e.size) {
			e.size = int32(end - int(e.pos))
		}

		// Now verify that the lump is inside the file and not inside the lump info table
		if e.pos < 0 || int(e.pos) >= fs.FileSize {
			sys.Fatalf("Wad file %s contains lump with invalid offset (%d)\n", filename, e.pos)
		}

		if int(e.pos+e.size) >= fs.FileSize {
			sys.Fatalf("Wad file %s contains out of bounds lump\n", filename)
		}

		dirEnd := dirOffset + numLumps*entrySize
		if !((int(e.pos) <= dirOffset && int(e.pos+e.size) <= dirOffset) ||
			(int(e.pos) >= dirEnd && int(e.pos+e.size) >= dirEnd)) {
			sys.Fatalf("Wad file %s contains lump and info table overlap\n", filename)
		}
	}

	return f
}

func (f *File) find(name string) *entry {
	clean := cleanName(name)

	for i := range f.lumps {
		if clean == f.lumps[i].name {
			return &f.lumps[i]
		}
	}

	sys.Fatalf("W_GetLumpinfo: %s not found", name)
	return nil
}

// Returns the lump data, which runs on to the end of the wad.
func (f *File) Lump(name string) []byte {
	lump := f.find(name)

	if name == "conchars" {
		if checksum.CRC(f.data[lump.pos:lump.pos+lump.size]) == 798 {
			insertOcranaLEDs(f.data[lump.pos:])
		}
	}

	return f.data[lump.pos:]
}
