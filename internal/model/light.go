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
	"fmt"
	"io"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/qtext"
)

// LoadLitFiles turns the coloured lighting of .lit files on.
var LoadLitFiles = cvar.Var{Name: "gl_loadlitfiles", Default: "1"}

// loadLitFile returns the coloured lighting of the world from its .lit file,
// or nil.
func loadLitFile(name string, litName *string, litSize *int) []byte {
	var data []byte

	if LoadLitFiles.Float() == 0 {
		return nil
	}

	mapName := host.MapName()
	groupName, system := host.MapGroup(mapName)

	if name != fmt.Sprintf("maps/%s.bsp", mapName) {
		return nil
	}

	*litName = fmt.Sprintf("maps/lits/%s.lit", mapName)
	f, size, err := fs.Open(*litName)

	if err != nil {
		*litName = fmt.Sprintf("maps/%s.lit", mapName)
		f, size, err = fs.Open(*litName)
	}

	if err != nil {
		*litName = fmt.Sprintf("lits/%s.lit", mapName)
		f, size, err = fs.Open(*litName)
	}

	if err != nil && groupName != "" && !system {
		*litName = fmt.Sprintf("maps/%s.lit", groupName)
		f, size, err = fs.Open(*litName)
	}

	if err != nil && groupName != "" && !system {
		*litName = fmt.Sprintf("lits/%s.lit", groupName)
		f, size, err = fs.Open(*litName)
	}

	if err == nil {
		var buf [8]byte

		if _, err := io.ReadFull(f, buf[:]); size <= 8 || err != nil || string(buf[:4]) != "QLIT" {
			console.Printf("Corrupt .lit file (%s)...ignoring\n", qtext.FileName(*litName))
		} else if version := leLong(buf[4:]); version != 1 {
			console.Printf("Unknown .lit file version (v%d)\n", version)
		} else {
			*litSize = size - 8

			data = make([]byte, size-8)

			if _, err := io.ReadFull(f, data); err != nil {
				data = nil
			}
		}

		f.Close()
	}

	return data
}

func (m *Model) loadLighting(l *lump, bspx *bspxHeader) {
	var litName string
	var litSize int
	var source string

	m.LightData = nil
	if l.length == 0 {
		return
	}

	if m.BSPVersion == BSPVersionHL {
		m.LightData = make([]byte, l.length)
		copy(m.LightData, lumpData(l))
		return
	}

	// check for a .lit file (highest priority for backwards compat)
	data := loadLitFile(m.Name, &litName, &litSize)
	if data != nil && int(l.length)*3 != litSize {
		console.Printf("Warning: .lit file (%s) has incorrect size\n", qtext.FileName(litName))
		data = nil
	}
	if data != nil {
		source = ".lit"
	} else {
		// check for inline RGBLIGHTING in BSPX
		var bspxSize int
		bspxData := findBSPXLump(bspx, "RGBLIGHTING", &bspxSize, fileBase)
		if bspxData != nil && bspxSize == int(l.length)*3 {
			data = make([]byte, bspxSize)
			copy(data, bspxData)
			source = "BSPX RGBLIGHTING"
		}
	}

	if data != nil {
		if cvar.Developer.Float() != 0 || cvar.WarnCmd.Float() != 0 {
			console.Printf("Static coloured lighting loaded (%s)\n", source)
		}

		m.LightData = data

		in := lumpData(l)
		out := m.LightData
		for i := 0; i < int(l.length); i++ {
			b := max(int(out[3*i]), max(int(out[3*i+1]), int(out[3*i+2])))

			if b == 0 {
				out[3*i] = in[i]
				out[3*i+1] = in[i]
				out[3*i+2] = in[i]
			} else {
				r := float32(in[i]) / float32(b)
				out[3*i+0] = byte(int(r * float32(out[3*i+0])))
				out[3*i+1] = byte(int(r * float32(out[3*i+1])))
				out[3*i+2] = byte(int(r * float32(out[3*i+2])))
			}
		}

		return
	}

	// no colored lighting available, expand the white lighting data to gray RGB
	m.LightData = make([]byte, int(l.length)*3)

	in := lumpData(l)
	out := m.LightData
	for i := 0; i < int(l.length); i++ {
		d := in[i]
		out[3*i] = d
		out[3*i+1] = d
		out[3*i+2] = d
	}
}

func (m *Model) lightSamples(offset int32) []byte {
	if offset == -1 || m.LightData == nil {
		return nil
	}
	if m.BSPVersion == BSPVersionHL {
		return m.LightData[offset:]
	}
	return m.LightData[offset*3:]
}
