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
	"errors"
	"fmt"

	"github.com/classicq/classicq/internal/checksum"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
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
	for i := range headerLumps {
		h.lumps[i].offset = int32(binary.LittleEndian.Uint32(b[4+i*8:]))
		h.lumps[i].length = int32(binary.LittleEndian.Uint32(b[8+i*8:]))
	}
	return h
}

func (m *Model) loadEntities(l *lump) error {
	if l.length == 0 {
		m.entities = nil
		return nil
	}
	m.entities = make([]byte, l.length)
	copy(m.entities, lumpData(l))
	if m.BSPVersion == BSPVersionHL {
		return openEntityWads(qtext.CString(m.entities))
	}

	return nil
}

func (m *Model) loadSubmodels(l *lump) ([]submodel, error) {
	if l.length%submodelSize != 0 {
		return nil, errors.New("bad submodel lump size")
	}
	count := int(l.length) / submodelSize
	if count > protocol.MaxModels {
		return nil, errors.New("too many submodels")
	}

	m.NumSubmodels = count

	if count == 0 {
		return nil, nil
	}

	in := lumpData(l)
	out := make([]submodel, count)

	for i := range count {
		b := in[i*submodelSize:]
		o := &out[i]
		for j := range 3 { // spread the mins / maxs by a pixel
			o.mins[j] = leFloat(b[j*4:]) - 1
			o.maxs[j] = leFloat(b[12+j*4:]) + 1
			o.origin[j] = leFloat(b[24+j*4:])
		}
		for j := range maxMapHulls {
			o.headNode[j] = leLong(b[36+j*4:])
		}
		o.visLeafs = leLong(b[52:])
		o.firstFace = leLong(b[56:])
		o.numFaces = leLong(b[60:])
	}

	return out, nil
}

func (m *Model) loadPlanes(l *lump) error {
	if l.length%planeSize != 0 {
		return errors.New("bad plane lump size")
	}
	count := int(l.length) / planeSize

	if count > 65535 {
		return errors.New("too many planes")
	}

	in := lumpData(l)
	out := make([]qmath.Plane, count)

	m.Planes = out

	for i := range count {
		b := in[i*planeSize:]
		o := &out[i]
		bits := 0
		for j := range 3 {
			o.Normal[j] = leFloat(b[j*4:])
			if o.Normal[j] < 0 {
				bits |= 1 << j
			}
		}

		o.Dist = leFloat(b[12:])
		o.Type = byte(leLong(b[16:]))
		o.SignBits = byte(bits)
	}

	return nil
}

// Returns the data of a named BSPX lump (or nil).
func findBSPXLump(bspx *bspxHeader, lumpName string, size *int, data []byte) []byte {
	if bspx == nil {
		return nil
	}

	for i := range bspx.lumps {
		lump := &bspx.lumps[i]
		if lump.name == lumpName {
			if size != nil {
				*size = int(lump.length)
			}
			return data[lump.offset : lump.offset+lump.length]
		}
	}

	return nil
}

// Locate BSPX header past last BSP lump
func loadBSPX(data []byte) *bspxHeader {
	header := readHeader(data)
	fileSize := len(data)

	offset := 0
	for i := range headerLumps {
		end := int(header.lumps[i].offset + header.lumps[i].length)
		if end > offset {
			offset = end
		}
	}

	if offset+bspxHeaderSize > fileSize {
		return nil
	}

	if string(data[offset:offset+4]) != "BSPX" {
		return nil
	}

	bspx := &bspxHeader{}
	bspx.numLumps = leLong(data[offset+4:])
	if bspx.numLumps < 0 || offset+bspxHeaderSize+int(bspx.numLumps)*bspxLumpSize > fileSize {
		return nil
	}

	bspx.lumps = make([]bspxLump, bspx.numLumps)
	for i := range bspx.lumps {
		b := data[offset+bspxHeaderSize+i*bspxLumpSize:]
		lump := &bspx.lumps[i]
		lump.name = qtext.CString(b[:24])
		lump.offset = leLong(b[24:])
		lump.length = leLong(b[28:])
		if lump.offset < 0 || lump.length < 0 || uint32(lump.offset+lump.length) > uint32(fileSize) {
			return nil
		}
	}

	return bspx
}

func (m *Model) loadBrush(buffer []byte) error {
	m.Type = TypeBrush

	header := readHeader(buffer)

	m.BSPVersion = int(header.version)

	if m.BSPVersion != BSPVersionQ1 && m.BSPVersion != BSPVersionHL && m.BSPVersion != BSPVersion2 {
		return fmt.Errorf("BSP version %d, want %d (Quake), %d (Half-Life) or %d (BSP2)", m.BSPVersion, BSPVersionQ1, BSPVersionHL, BSPVersion2)
	}

	m.IsWorld = m.Name == fmt.Sprintf("maps/%s.bsp", host.MapName())

	fileBase = buffer

	bspx := loadBSPX(fileBase)
	if bspx != nil {
		console.DPrintf("BSPX header in %s: %d lumps\n", m.Name, bspx.numLumps)
		for j := range bspx.lumps {
			console.DPrintf("  [%d] %s (%d bytes)\n", j, bspx.lumps[j].name, bspx.lumps[j].length)
		}
	}

	if m.IsWorld {
		var format string
		if m.BSPVersion == BSPVersionQ1 {
			format = "BSP29"
		} else if m.BSPVersion == BSPVersionHL {
			format = "BSP30 (HalfLife)"
		} else if m.BSPVersion == BSPVersion2 {
			format = "BSP2"
		} else if m.BSPVersion == BSPVersion2PSB {
			format = "2PSB"
		} else {
			format = "unknown"
		}

		if bspx != nil {
			s := "s"
			if bspx.numLumps == 1 {
				s = ""
			}
			console.Printf("%s: %s + BSPX (%d lump%s)\n", m.Name, format, bspx.numLumps, s)
		} else {
			console.Printf("%s: %s\n", m.Name, format)
		}
	}

	// checksum all of the map, except for entities
	m.checksum = 0
	m.Checksum2 = 0

	for i := range headerLumps {
		if i == lumpEntities {
			continue
		}

		sum := checksum.MD4Fold(lumpData(&header.lumps[i])[:int(header.lumps[i].length)])

		m.checksum ^= sum

		if i == lumpVisibility || i == lumpLeafs || i == lumpNodes {
			continue
		}

		m.Checksum2 ^= sum
	}

	// load into heap

	// BSP2 has wider indices in six of the lumps
	loadEdges, loadFaces, loadMarkSurfaces := m.loadEdges, m.loadFaces, m.loadMarkSurfaces
	loadLeafs, loadNodes, loadClipNodes := m.loadLeafs, m.loadNodes, m.loadClipNodes
	if m.BSPVersion == BSPVersion2 {
		loadEdges, loadFaces, loadMarkSurfaces = m.loadEdgesBSP2, m.loadFacesBSP2, m.loadMarkSurfacesBSP2
		loadLeafs, loadNodes, loadClipNodes = m.loadLeafsBSP2, m.loadNodesBSP2, m.loadClipNodesBSP2
	}

	lumps := &header.lumps

	if err := m.loadEntities(&lumps[lumpEntities]); err != nil {
		return err
	}
	if err := m.loadVertexes(&lumps[lumpVertexes]); err != nil {
		return err
	}
	if err := loadEdges(&lumps[lumpEdges]); err != nil {
		return err
	}
	if err := m.loadSurfEdges(&lumps[lumpSurfEdges]); err != nil {
		return err
	}
	if err := m.loadTextures(&lumps[lumpTextures]); err != nil {
		return err
	}
	m.loadLighting(&lumps[lumpLighting], bspx)
	if err := m.loadPlanes(&lumps[lumpPlanes]); err != nil {
		return err
	}
	if err := m.loadTexInfo(&lumps[lumpTexInfo]); err != nil {
		return err
	}
	if err := loadFaces(&lumps[lumpFaces]); err != nil {
		return err
	}
	if err := loadMarkSurfaces(&lumps[lumpMarkSurfaces]); err != nil {
		return err
	}
	m.loadVisibility(&lumps[lumpVisibility])
	if err := loadLeafs(&lumps[lumpLeafs]); err != nil {
		return err
	}
	if err := loadNodes(&lumps[lumpNodes]); err != nil {
		return err
	}
	if err := loadClipNodes(&lumps[lumpClipNodes]); err != nil {
		return err
	}
	submodels, err := m.loadSubmodels(&lumps[lumpModels])
	if err != nil {
		return err
	}

	m.makeHull0()

	m.NumFrames = 2 // regular and alternate animation

	if m.NumSubmodels != 0 {
		if m.NumSubmodels > 1 {
			m.Submodels = make([]Model, m.NumSubmodels-1)
		} else {
			m.Submodels = nil
		}

		mainModel := m

		// set up the submodels (FIXME: this is confusing)
		for i := 0; i < m.NumSubmodels; i++ {
			bm := &submodels[i]

			m.Hulls[0].FirstClipNode = int(bm.headNode[0])
			for j := 1; j < maxMapHulls; j++ {
				m.Hulls[j].FirstClipNode = int(bm.headNode[j])
				m.Hulls[j].LastClipNode = len(m.clipNodes) - 1
			}

			m.FirstModelSurface = int(bm.firstFace)
			m.NumModelSurfaces = int(bm.numFaces)

			m.Maxs = bm.maxs
			m.Mins = bm.mins

			m.Radius = radiusFromBounds(m.Mins, m.Maxs)

			m.NumLeafs = int(bm.visLeafs)

			if i < m.NumSubmodels-1 {
				// duplicate the basic information

				nextModel := &m.Submodels[i]
				*nextModel = *m
				nextModel.Name = fmt.Sprintf("%s*%d", mainModel.Name, i+1)
				m = nextModel
			}
		}
	}

	return nil
}
