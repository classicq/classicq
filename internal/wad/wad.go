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
	"errors"
	"fmt"
	"sort"

	"github.com/classicq/classicq/internal/checksum"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/qtext"
)

const (
	headerSize = 12
	entrySize  = 32
)

// entry is a lump in the directory of a wad.
type entry struct {
	pos      int32
	diskSize int32
	size     int32  // uncompressed
	name     string // 16 bytes in the file, must be null terminated
}

// File is a WAD2 file held in memory.
type File struct {
	data  []byte
	lumps []entry
}

// cleanName returns name the way lump names are compared: in lower case and
// at most 16 bytes long.
func cleanName(name string) string {
	var out []byte

	for i := range 16 {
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

// Load reads a WAD2 file from the search path and checks its directory.
func Load(filename string) (*File, error) {
	data, err := fs.Load(filename)
	if err != nil {
		return nil, err
	}

	f := &File{data: data}
	if err := f.readDirectory(); err != nil {
		return nil, fmt.Errorf("%s: %w", filename, err)
	}
	return f, nil
}

// readDirectory reads the lump directory and checks that every lump lies
// inside the file and clear of the directory.
func (f *File) readDirectory() error {
	fileSize := len(f.data)

	if fileSize > 512*1024*1024 {
		return fmt.Errorf("file too large (%d bytes)", fileSize)
	}

	if fileSize < headerSize || string(f.data[:4]) != "WAD2" {
		return errors.New("not a WAD2 file")
	}

	numLumps := int(int32(binary.LittleEndian.Uint32(f.data[4:])))
	dirOffset := int(int32(binary.LittleEndian.Uint32(f.data[8:])))

	if numLumps < 0 || numLumps >= 65536 {
		return fmt.Errorf("bad lump count (%d)", numLumps)
	}

	if dirOffset < 0 || dirOffset >= 512*1024*1024 {
		return fmt.Errorf("bad directory offset (%d)", dirOffset)
	}

	if dirOffset >= fileSize || dirOffset+numLumps*entrySize > fileSize {
		return errors.New("directory out of range")
	}

	f.lumps = make([]entry, numLumps)
	for i := range numLumps {
		f.lumps[i] = readEntry(f.data[dirOffset+i*entrySize:])
		f.lumps[i].name = cleanName(f.lumps[i].name)
	}

	sort.Slice(f.lumps, func(a, b int) bool { return f.lumps[a].pos < f.lumps[b].pos })

	for i := range f.lumps {
		e := &f.lumps[i]

		// cleanName stops at the first NUL, so a full 16 byte name is
		// the unterminated case
		if len(e.name) == 16 {
			return errors.New("unterminated lump name")
		}

		if e.size <= 0 || e.size >= 512*1024*1024 {
			return fmt.Errorf("lump %s has a bad size (%d)", e.name, e.size)
		}

		// Now find the largest possible size of the lump...
		var end int
		if i+1 != numLumps {
			end = int(f.lumps[i+1].pos)
		} else {
			end = fileSize
		}

		// If the lump info table is somewhere inside the computed max size, crop it to the beginning of the lump info table
		if dirOffset >= int(e.pos) && dirOffset <= end {
			end = dirOffset
		}

		if end-int(e.pos) < int(e.size) {
			e.size = int32(end - int(e.pos))
		}

		// Now verify that the lump is inside the file and not inside the lump info table
		if e.pos < 0 || int(e.pos) >= fileSize {
			return fmt.Errorf("lump %s has a bad offset (%d)", e.name, e.pos)
		}

		if int(e.pos+e.size) >= fileSize {
			return fmt.Errorf("lump %s runs past the end of the file", e.name)
		}

		dirEnd := dirOffset + numLumps*entrySize
		if !((int(e.pos) <= dirOffset && int(e.pos+e.size) <= dirOffset) ||
			(int(e.pos) >= dirEnd && int(e.pos+e.size) >= dirEnd)) {
			return fmt.Errorf("lump %s overlaps the directory", e.name)
		}
	}

	return nil
}

// Lump returns the data of the named lump, if the file has it. The slice
// runs on to the end of the file.
func (f *File) Lump(name string) (data []byte, ok bool) {
	clean := cleanName(name)

	for i := range f.lumps {
		lump := &f.lumps[i]
		if clean != lump.name {
			continue
		}

		// the stock charset has no LED glyphs
		if name == "conchars" && checksum.CRC(f.data[lump.pos:lump.pos+lump.size]) == 798 {
			insertOcranaLEDs(f.data[lump.pos:])
		}

		return f.data[lump.pos:], true
	}

	return nil, false
}
