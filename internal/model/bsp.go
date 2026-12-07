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
	"encoding/binary"
	"fmt"

	"github.com/classicq/classicq/internal/checksum"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// The map formats: Quake, Half-Life, and BSP2 with its older 2PSB spelling.
const (
	BSPVersionQ1   = 29
	BSPVersionHL   = 30
	BSPVersion2    = 'B' + 'S'<<8 + 'P'<<16 + '2'<<24
	BSPVersion2PSB = '2' + 'P'<<8 + 'S'<<16 + 'B'<<24
)

// the lumps of a map, in the order of its header
const (
	lumpEntities     = 0
	lumpPlanes       = 1
	lumpTextures     = 2
	lumpVertexes     = 3
	lumpVisibility   = 4
	lumpNodes        = 5
	lumpTexInfo      = 6
	lumpFaces        = 7
	lumpLighting     = 8
	lumpClipNodes    = 9
	lumpLeafs        = 10
	lumpMarkSurfaces = 11
	lumpEdges        = 12
	lumpSurfEdges    = 13
	lumpModels       = 14
	headerLumps      = 15
)

// The plane types: the first three are axial, the others name the axis the
// normal is closest to.
const (
	PlaneX    = 0
	PlaneY    = 1
	PlaneZ    = 2
	PlaneAnyX = 3
	PlaneAnyY = 4
	PlaneAnyZ = 5
)

// on-disk sizes of the lump records
const (
	lumpSize            = 8
	headerSize          = 4 + headerLumps*lumpSize
	submodelSize        = 64
	planeSize           = 20
	nodeSize            = 24
	nodeSizeBSP2        = 44
	clipNodeSize        = 8
	clipNodeSizeBSP2    = 12
	leafSize            = 28
	leafSizeBSP2        = 44
	faceSize            = 20
	faceSizeBSP2        = 28
	bspxHeaderSize      = 8
	bspxLumpSize        = 32
	markSurfaceSize     = 2
	markSurfaceSizeBSP2 = 4
)

type lump struct {
	offset, length int32
}

type header struct {
	version int32
	lumps   [headerLumps]lump
}

type submodel struct {
	mins, maxs [3]float32
	origin     [3]float32
	headNode   [maxMapHulls]int32
	visLeafs   int32 // not including the solid leaf 0
	firstFace  int32
	numFaces   int32
}

// BSPX: named lumps appended after the last lump of the header
type bspxLump struct {
	name   string
	offset int32
	length int32
}

type bspxHeader struct {
	numLumps int32
	lumps    []bspxLump
}

// the file of the map being loaded; lump offsets count from its start
var fileBase []byte

func lumpData(l *lump) []byte {
	return fileBase[l.offset : l.offset+l.length]
}

func readHeader(b []byte) header {
	var h header

	h.version = int32(binary.LittleEndian.Uint32(b))
	for i := 0; i < headerLumps; i++ {
		h.lumps[i].offset = int32(binary.LittleEndian.Uint32(b[4+i*8:]))
		h.lumps[i].length = int32(binary.LittleEndian.Uint32(b[8+i*8:]))
	}
	return h
}

func (m *Model) loadEntities(l *lump) {
	if l.length == 0 {
		m.entities = nil
		return
	}
	m.entities = make([]byte, l.length)
	copy(m.entities, lumpData(l))
	if m.BSPVersion == BSPVersionHL {
		openEntityWads(qtext.CString(m.entities))
	}
}

func (m *Model) loadSubmodels(l *lump) []submodel {
	if l.length%submodelSize != 0 {
		qerr.Errorf("Mod_LoadSubmodels: funny lump size in %s", m.Name)
	}
	count := int(l.length) / submodelSize
	if count > protocol.MaxModels {
		qerr.Errorf("Mod_LoadSubmodels : count > MAX_MODELS")
	}

	m.NumSubmodels = count

	if count == 0 {
		return nil
	}

	in := lumpData(l)
	out := make([]submodel, count)

	for i := 0; i < count; i++ {
		b := in[i*submodelSize:]
		o := &out[i]
		for j := 0; j < 3; j++ { // spread the mins / maxs by a pixel
			o.mins[j] = leFloat(b[j*4:]) - 1
			o.maxs[j] = leFloat(b[12+j*4:]) + 1
			o.origin[j] = leFloat(b[24+j*4:])
		}
		for j := 0; j < maxMapHulls; j++ {
			o.headNode[j] = leLong(b[36+j*4:])
		}
		o.visLeafs = leLong(b[52:])
		o.firstFace = leLong(b[56:])
		o.numFaces = leLong(b[60:])
	}

	return out
}

func (m *Model) loadPlanes(l *lump) {
	if l.length%planeSize != 0 {
		qerr.Errorf("Mod_LoadPlanes: funny lump size in %s", m.Name)
	}
	count := int(l.length) / planeSize

	if count > 65535 {
		sys.Fatalf("Mod_LoadPlanes: count > 65535")
	}

	in := lumpData(l)
	out := make([]qmath.Plane, count)

	m.Planes = out
	m.numPlanes = count

	for i := 0; i < count; i++ {
		b := in[i*planeSize:]
		o := &out[i]
		bits := 0
		for j := 0; j < 3; j++ {
			o.Normal[j] = leFloat(b[j*4:])
			if o.Normal[j] < 0 {
				bits |= 1 << j
			}
		}

		o.Dist = leFloat(b[12:])
		o.Type = byte(leLong(b[16:]))
		o.SignBits = byte(bits)
	}
}

// Returns the data of a named BSPX lump (or nil).
func findBSPXLump(bspx *bspxHeader, lumpName string, plumpsize *int, data []byte) []byte {
	if bspx == nil {
		return nil
	}

	for i := range bspx.lumps {
		lump := &bspx.lumps[i]
		if lump.name == lumpName {
			if plumpsize != nil {
				*plumpsize = int(lump.length)
			}
			return data[lump.offset : lump.offset+lump.length]
		}
	}

	return nil
}

// Locate BSPX header past last BSP lump
func loadBSPX(filesize int, data []byte) *bspxHeader {
	header := readHeader(data)

	xofs := 0
	for i := 0; i < headerLumps; i++ {
		end := int(header.lumps[i].offset + header.lumps[i].length)
		if end > xofs {
			xofs = end
		}
	}

	if xofs+bspxHeaderSize > filesize {
		return nil
	}

	if string(data[xofs:xofs+4]) != "BSPX" {
		return nil
	}

	xheader := &bspxHeader{}
	xheader.numLumps = leLong(data[xofs+4:])
	if xheader.numLumps < 0 || xofs+bspxHeaderSize+int(xheader.numLumps)*bspxLumpSize > filesize {
		return nil
	}

	xheader.lumps = make([]bspxLump, xheader.numLumps)
	for i := range xheader.lumps {
		b := data[xofs+bspxHeaderSize+i*bspxLumpSize:]
		lump := &xheader.lumps[i]
		lump.name = qtext.CString(b[:24])
		lump.offset = leLong(b[24:])
		lump.length = leLong(b[28:])
		if lump.offset < 0 || lump.length < 0 || uint32(lump.offset+lump.length) > uint32(filesize) {
			return nil
		}
	}

	return xheader
}

func (m *Model) loadBrush(buffer []byte) {
	m.Type = TypeBrush

	header := readHeader(buffer)

	m.BSPVersion = int(header.version)

	if m.BSPVersion != BSPVersionQ1 && m.BSPVersion != BSPVersionHL && m.BSPVersion != BSPVersion2 {
		qerr.Errorf("Mod_LoadBrushModel: %s has wrong version number (%d should be %d (Quake), %d (HalfLife) or %d (BSP2))", m.Name, m.BSPVersion, BSPVersionQ1, BSPVersionHL, BSPVersion2)
	}

	m.IsWorld = m.Name == fmt.Sprintf("maps/%s.bsp", host.MapName())

	fileBase = buffer

	bspx := loadBSPX(fs.FileSize, fileBase)
	if bspx != nil {
		console.DPrintf("BSPX header in %s: %d lumps\n", m.Name, bspx.numLumps)
		for j := range bspx.lumps {
			console.DPrintf("  [%d] %s (%d bytes)\n", j, bspx.lumps[j].name, bspx.lumps[j].length)
		}
	}

	if m.IsWorld {
		var bspformat string
		if m.BSPVersion == BSPVersionQ1 {
			bspformat = "BSP29"
		} else if m.BSPVersion == BSPVersionHL {
			bspformat = "BSP30 (HalfLife)"
		} else if m.BSPVersion == BSPVersion2 {
			bspformat = "BSP2"
		} else if m.BSPVersion == BSPVersion2PSB {
			bspformat = "2PSB"
		} else {
			bspformat = "unknown"
		}

		if bspx != nil {
			s := "s"
			if bspx.numLumps == 1 {
				s = ""
			}
			console.Printf("%s: %s + BSPX (%d lump%s)\n", m.Name, bspformat, bspx.numLumps, s)
		} else {
			console.Printf("%s: %s\n", m.Name, bspformat)
		}
	}

	// checksum all of the map, except for entities
	m.checksum = 0
	m.Checksum2 = 0

	for i := 0; i < headerLumps; i++ {
		if i == lumpEntities {
			continue
		}

		checksumvalue := checksum.MD4Fold(lumpData(&header.lumps[i])[:int(header.lumps[i].length)])

		m.checksum ^= checksumvalue

		if i == lumpVisibility || i == lumpLeafs || i == lumpNodes {
			continue
		}

		m.Checksum2 ^= checksumvalue
	}

	// load into heap

	m.loadEntities(&header.lumps[lumpEntities])
	m.loadVertexes(&header.lumps[lumpVertexes])
	if m.BSPVersion == BSPVersion2 {
		m.loadEdgesBSP2(&header.lumps[lumpEdges])
	} else {
		m.loadEdges(&header.lumps[lumpEdges])
	}
	m.loadSurfEdges(&header.lumps[lumpSurfEdges])
	m.loadTextures(&header.lumps[lumpTextures])
	m.loadLighting(&header.lumps[lumpLighting], bspx)
	m.loadPlanes(&header.lumps[lumpPlanes])
	m.loadTexInfo(&header.lumps[lumpTexInfo])
	if m.BSPVersion == BSPVersion2 {
		m.loadFacesBSP2(&header.lumps[lumpFaces])
		m.loadMarkSurfacesBSP2(&header.lumps[lumpMarkSurfaces])
	} else {
		m.loadFaces(&header.lumps[lumpFaces])
		m.loadMarkSurfaces(&header.lumps[lumpMarkSurfaces])
	}
	m.loadVisibility(&header.lumps[lumpVisibility])
	if m.BSPVersion == BSPVersion2 {
		m.loadLeafsBSP2(&header.lumps[lumpLeafs])
		m.loadNodesBSP2(&header.lumps[lumpNodes])
		m.loadClipNodesBSP2(&header.lumps[lumpClipNodes])
	} else {
		m.loadLeafs(&header.lumps[lumpLeafs])
		m.loadNodes(&header.lumps[lumpNodes])
		m.loadClipNodes(&header.lumps[lumpClipNodes])
	}
	subdmodels := m.loadSubmodels(&header.lumps[lumpModels])

	m.makeHull0()

	m.NumFrames = 2 // regular and alternate animation

	if m.NumSubmodels != 0 {
		if m.NumSubmodels > 1 {
			m.Submodels = make([]Model, m.NumSubmodels-1)
		} else {
			m.Submodels = nil
		}

		mainmodel := m

		// set up the submodels (FIXME: this is confusing)
		for i := 0; i < m.NumSubmodels; i++ {
			bm := &subdmodels[i]

			m.Hulls[0].FirstClipNode = int(bm.headNode[0])
			for j := 1; j < maxMapHulls; j++ {
				m.Hulls[j].FirstClipNode = int(bm.headNode[j])
				m.Hulls[j].LastClipNode = m.NumClipNodes - 1
			}

			m.FirstModelSurface = int(bm.firstFace)
			m.NumModelSurfaces = int(bm.numFaces)

			m.Maxs = bm.maxs
			m.Mins = bm.mins

			m.Radius = radiusFromBounds(m.Mins, m.Maxs)

			m.NumLeafs = int(bm.visLeafs)

			if i < m.NumSubmodels-1 {
				// duplicate the basic information

				nextmodel := &m.Submodels[i]
				*nextmodel = *m
				nextmodel.Name = fmt.Sprintf("%s*%d", mainmodel.Name, i+1)
				m = nextmodel
			}
		}
	}
}
