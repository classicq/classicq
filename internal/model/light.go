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
func loadLitFile(name string, litfilename *string, litlength *int) []byte {
	var data []byte

	if LoadLitFiles.Float() == 0 {
		return nil
	}

	mapname := host.MapName()
	groupname, system := host.MapGroup(mapname)

	if name != fmt.Sprintf("maps/%s.bsp", mapname) {
		return nil
	}

	*litfilename = fmt.Sprintf("maps/lits/%s.lit", mapname)
	f, flen := fs.Open(*litfilename)

	if flen == -1 {
		*litfilename = fmt.Sprintf("maps/%s.lit", mapname)
		f, flen = fs.Open(*litfilename)
	}

	if flen == -1 {
		*litfilename = fmt.Sprintf("lits/%s.lit", mapname)
		f, flen = fs.Open(*litfilename)
	}

	if flen == -1 && groupname != "" && !system {
		*litfilename = fmt.Sprintf("maps/%s.lit", groupname)
		f, flen = fs.Open(*litfilename)
	}

	if flen == -1 && groupname != "" && !system {
		*litfilename = fmt.Sprintf("lits/%s.lit", groupname)
		f, flen = fs.Open(*litfilename)
	}

	if flen != -1 {
		var buf [8]byte

		if _, err := io.ReadFull(f, buf[:]); flen <= 8 || err != nil || string(buf[:4]) != "QLIT" {
			console.Printf("Corrupt .lit file (%s)...ignoring\n", qtext.FileName(*litfilename))
		} else if lit_ver := leLong(buf[4:]); lit_ver != 1 {
			console.Printf("Unknown .lit file version (v%d)\n", lit_ver)
		} else {
			*litlength = flen - 8

			data = make([]byte, flen-8)

			if _, err := io.ReadFull(f, data); err != nil {
				data = nil
			}
		}

		f.Close()
	}

	return data
}

func (m *Model) loadLighting(l *lump, bspx *bspxHeader) {
	var litfilename string
	var litlength int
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
	data := loadLitFile(m.Name, &litfilename, &litlength)
	if data != nil && int(l.length)*3 != litlength {
		console.Printf("Warning: .lit file (%s) has incorrect size\n", qtext.FileName(litfilename))
		data = nil
	}
	if data != nil {
		source = ".lit"
	} else {
		// check for inline RGBLIGHTING in BSPX
		var bspxsize int
		bspxdata := findBSPXLump(bspx, "RGBLIGHTING", &bspxsize, fileBase)
		if bspxdata != nil && bspxsize == int(l.length)*3 {
			data = make([]byte, bspxsize)
			copy(data, bspxdata)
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

func (m *Model) lightSamples(lightofs int32) []byte {
	if lightofs == -1 || m.LightData == nil {
		return nil
	}
	if m.BSPVersion == BSPVersionHL {
		return m.LightData[lightofs:]
	}
	return m.LightData[lightofs*3:]
}
