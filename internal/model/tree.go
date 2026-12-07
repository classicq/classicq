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
	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/sys"
)

// MaxMapLeafs is the most leafs a map can have.
const MaxMapLeafs = 32767

// The ambient sounds a leaf has a volume for.
const (
	AmbientWater = 0
	AmbientSky   = 1
	AmbientSlime = 2
	AmbientLava  = 3
	NumAmbients  = 4
)

// Node is an inner node of the BSP tree. Nodes and leafs share one index
// space: a child number at or past NumNodes is a leaf.
type Node struct {
	VisFrame     int        // node needs to be traversed if current
	MinMaxs      [6]float32 // for bounding box culling
	ParentNum    uint32
	PlaneNum     uint32
	Children     [2]uint32
	FirstSurface uint32
	NumSurfaces  uint32
}

// Leaf is a leaf of the BSP tree: a convex volume with its contents, the
// surfaces that touch it and what can be seen from it.
type Leaf struct {
	VisFrame         int        // node needs to be traversed if current
	MinMaxs          [6]float32 // for bounding box culling
	ParentNum        uint32
	Contents         int16 // wil be a negative contents number
	compressedVis    []byte
	FirstMarkSurface uint32
	NumMarkSurfaces  int
	AmbientLevel     [NumAmbients]byte
}

// what the solid leaf sees: everything
var noVis [MaxMapLeafs / 8]byte

// PointInLeaf returns the leaf the point is in.
func (m *Model) PointInLeaf(p qmath.Vec3) *Leaf {
	if m == nil || m.Nodes == nil {
		sys.Fatalf("Mod_PointInLeaf: bad model")
	}

	nodenum := uint32(0)
	for {
		if nodenum >= uint32(m.NumNodes) {
			return &m.Leafs[nodenum-uint32(m.NumNodes)]
		}
		node := &m.Nodes[nodenum]
		plane := &m.Planes[node.PlaneNum]
		d := plane.Diff(&p)
		if d > 0 {
			nodenum = node.Children[0]
		} else {
			nodenum = node.Children[1]
		}
	}
}

// the buffer decompressVis returns
var decompressed [MaxMapLeafs / 8]byte

// decompressVis expands the run length coded visibility of a leaf into a bit
// per leaf. The result is good until the next call.
func (m *Model) decompressVis(in []byte) []byte {
	row := (m.NumLeafs + 7) >> 3
	out := 0

	if in == nil { // no vis info, so make all visible
		for row > 0 {
			decompressed[out] = 0xff
			out++
			row--
		}
		return decompressed[:]
	}

	for {
		if in[0] != 0 {
			decompressed[out] = in[0]
			out++
			in = in[1:]
		} else {
			c := int(in[1])
			in = in[2:]
			for c > 0 {
				decompressed[out] = 0
				out++
				c--
			}
		}
		if out >= row {
			break
		}
	}

	return decompressed[:]
}

// LeafPVS returns the leafs that can be seen from leaf, a bit per leaf. The
// result is good until the next call.
func (m *Model) LeafPVS(leaf *Leaf) []byte {
	if len(m.Leafs) > 0 && leaf == &m.Leafs[0] {
		return noVis[:]
	}
	return m.decompressVis(leaf.compressedVis)
}

func (m *Model) loadVisibility(l *lump) {
	if l.length == 0 {
		m.visData = nil
		return
	}

	m.visData = make([]byte, l.length)
	copy(m.visData, lumpData(l))
}

func (m *Model) setParent(nodenum uint32, parentnum uint32) {
	if nodenum >= uint32(m.NumNodes) {
		m.Leafs[nodenum-uint32(m.NumNodes)].ParentNum = parentnum
		return
	}

	node := &m.Nodes[nodenum]
	node.ParentNum = parentnum

	m.setParent(node.Children[0], nodenum)
	m.setParent(node.Children[1], nodenum)
}

func (m *Model) loadNodes(l *lump) {
	if l.length%nodeSize != 0 {
		qerr.Errorf("Mod_LoadNodes: funny lump size in %s", m.Name)
	}
	count := int(l.length) / nodeSize
	in := lumpData(l)
	out := make([]Node, count)

	m.Nodes = out
	m.NumNodes = count

	for i := 0; i < count; i++ {
		b := in[i*nodeSize:]
		o := &out[i]
		for j := 0; j < 3; j++ {
			o.MinMaxs[j] = float32(leShort(b[8+j*2:]))
			o.MinMaxs[3+j] = float32(leShort(b[14+j*2:]))
		}

		o.PlaneNum = uint32(leLong(b))

		o.FirstSurface = uint32(uint16(leShort(b[20:])))
		o.NumSurfaces = uint32(uint16(leShort(b[22:])))

		for j := 0; j < 2; j++ {
			p := int(leShort(b[4+j*2:]))
			if p >= 0 {
				o.Children[j] = uint32(p)
			} else {
				o.Children[j] = uint32(m.NumNodes + (-1 - p))
			}
		}
	}

	m.setParent(0, 0xffffffff) // sets nodes and leafs
}

func (m *Model) loadNodesBSP2(l *lump) {
	if l.length%nodeSizeBSP2 != 0 {
		qerr.Errorf("Mod_LoadNodesBSP2: funny lump size in %s", m.Name)
	}
	count := int(l.length) / nodeSizeBSP2
	in := lumpData(l)
	out := make([]Node, count)

	m.Nodes = out
	m.NumNodes = count

	for i := 0; i < count; i++ {
		b := in[i*nodeSizeBSP2:]
		o := &out[i]
		for j := 0; j < 3; j++ {
			o.MinMaxs[j] = leFloat(b[12+j*4:])
			o.MinMaxs[3+j] = leFloat(b[24+j*4:])
		}

		o.PlaneNum = uint32(leLong(b))

		o.FirstSurface = uint32(leLong(b[36:]))
		o.NumSurfaces = uint32(leLong(b[40:]))

		for j := 0; j < 2; j++ {
			p := int(leLong(b[4+j*4:]))
			if p >= 0 {
				o.Children[j] = uint32(p)
			} else {
				o.Children[j] = uint32(m.NumNodes + (-1 - p))
			}
		}
	}

	m.setParent(0, 0xffffffff) // sets nodes and leafs
}

func (m *Model) loadLeafs(l *lump) {
	if l.length%leafSize != 0 {
		qerr.Errorf("Mod_LoadLeafs: funny lump size in %s", m.Name)
	}
	count := int(l.length) / leafSize
	in := lumpData(l)
	out := make([]Leaf, count)
	m.LeafSolid = make([]uint32, (count+31)/32)

	m.Leafs = out
	m.NumLeafs = count
	for i := 0; i < count; i++ {
		b := in[i*leafSize:]
		o := &out[i]
		for j := 0; j < 3; j++ {
			o.MinMaxs[j] = float32(leShort(b[8+j*2:]))
			o.MinMaxs[3+j] = float32(leShort(b[14+j*2:]))
		}

		p := leLong(b)
		o.Contents = int16(p)

		if p == ContentsSolid {
			m.LeafSolid[i/32] |= 1 << (i % 32)
		}

		o.FirstMarkSurface = uint32(uint16(leShort(b[20:])))
		o.NumMarkSurfaces = int(uint16(leShort(b[22:])))

		p = leLong(b[4:])
		if p == -1 || int(p) >= len(m.visData) {
			o.compressedVis = nil
		} else {
			o.compressedVis = m.visData[p:]
		}

		for j := 0; j < 4; j++ {
			o.AmbientLevel[j] = b[24+j]
		}

		if o.Contents != ContentsEmpty {
			for j := 0; j < o.NumMarkSurfaces; j++ {
				m.SurfFlags[m.MarkSurfaces[o.FirstMarkSurface+uint32(j)]] |= SurfUnderwater
			}
		}
	}
}

func (m *Model) loadLeafsBSP2(l *lump) {
	if l.length%leafSizeBSP2 != 0 {
		qerr.Errorf("Mod_LoadLeafsBSP2: funny lump size in %s", m.Name)
	}
	count := int(l.length) / leafSizeBSP2
	in := lumpData(l)
	out := make([]Leaf, count)
	m.LeafSolid = make([]uint32, (count+31)/32)

	m.Leafs = out
	m.NumLeafs = count
	for i := 0; i < count; i++ {
		b := in[i*leafSizeBSP2:]
		o := &out[i]
		for j := 0; j < 3; j++ {
			o.MinMaxs[j] = leFloat(b[8+j*4:])
			o.MinMaxs[3+j] = leFloat(b[20+j*4:])
		}

		p := leLong(b)
		o.Contents = int16(p)

		if p == ContentsSolid {
			m.LeafSolid[i/32] |= 1 << (i % 32)
		}

		o.FirstMarkSurface = uint32(leLong(b[32:]))
		o.NumMarkSurfaces = int(leLong(b[36:]))

		p = leLong(b[4:])
		if p == -1 || int(p) >= len(m.visData) {
			o.compressedVis = nil
		} else {
			o.compressedVis = m.visData[p:]
		}

		for j := 0; j < 4; j++ {
			o.AmbientLevel[j] = b[40+j]
		}

		if o.Contents != ContentsEmpty {
			for j := 0; j < o.NumMarkSurfaces; j++ {
				m.SurfFlags[m.MarkSurfaces[o.FirstMarkSurface+uint32(j)]] |= SurfUnderwater
			}
		}
	}
}
