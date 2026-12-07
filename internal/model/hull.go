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
)

// a map has a collision hull per size of box
const maxMapHulls = 4

// What a leaf is filled with.
const (
	ContentsEmpty = -1
	ContentsSolid = -2
	ContentsWater = -3
	ContentsSlime = -4
	ContentsLava  = -5
	ContentsSky   = -6
)

// ClipNode is a node of a collision hull. A negative child is the contents
// on that side; the 16 bit children of the Quake format are sign extended.
type ClipNode struct {
	PlaneNum int
	Children [2]int
}

// Hull is a BSP tree for collision against a box of one size. ClipNodes and
// Planes are the whole arrays of the map, indexed by node number.
type Hull struct {
	ClipNodes     []ClipNode
	Planes        []qmath.Plane
	FirstClipNode int
	LastClipNode  int
	ClipMins      qmath.Vec3
	ClipMaxs      qmath.Vec3
}

func (m *Model) setHull(hull *Hull, count int, mins, maxs qmath.Vec3) {
	hull.ClipNodes = m.clipNodes
	hull.FirstClipNode = 0
	hull.LastClipNode = count - 1
	hull.Planes = m.Planes
	hull.ClipMins = mins
	hull.ClipMaxs = maxs
}

func (m *Model) loadClipNodes(l *lump) {
	if l.length%clipNodeSize != 0 {
		qerr.Errorf("Mod_LoadClipnodes: funny lump size in %s", m.Name)
	}
	count := int(l.length) / clipNodeSize
	in := lumpData(l)
	out := make([]ClipNode, count)

	m.clipNodes = out
	m.NumClipNodes = count

	if m.BSPVersion == BSPVersionHL {
		m.setHull(&m.Hulls[1], count, qmath.Vec3{-16, -16, -36}, qmath.Vec3{16, 16, 36})
		m.setHull(&m.Hulls[2], count, qmath.Vec3{-32, -32, -32}, qmath.Vec3{32, 32, 32})
		m.setHull(&m.Hulls[3], count, qmath.Vec3{-16, -16, -18}, qmath.Vec3{16, 16, 18})
	} else {
		m.setHull(&m.Hulls[1], count, qmath.Vec3{-16, -16, -24}, qmath.Vec3{16, 16, 32})
		m.setHull(&m.Hulls[2], count, qmath.Vec3{-32, -32, -24}, qmath.Vec3{32, 32, 64})
	}

	for i := 0; i < count; i++ {
		b := in[i*clipNodeSize:]
		out[i].PlaneNum = int(leLong(b))
		out[i].Children[0] = int(leShort(b[4:]))
		out[i].Children[1] = int(leShort(b[6:]))
	}
}

func (m *Model) loadClipNodesBSP2(l *lump) {
	if l.length%clipNodeSizeBSP2 != 0 {
		qerr.Errorf("Mod_LoadClipnodesBSP2: funny lump size in %s", m.Name)
	}
	count := int(l.length) / clipNodeSizeBSP2
	in := lumpData(l)
	out := make([]ClipNode, count)

	m.clipNodes = out
	m.NumClipNodes = count

	// BSP2 has no HL variant; hull dimensions follow vanilla Q1 values.
	m.setHull(&m.Hulls[1], count, qmath.Vec3{-16, -16, -24}, qmath.Vec3{16, 16, 32})
	m.setHull(&m.Hulls[2], count, qmath.Vec3{-32, -32, -24}, qmath.Vec3{32, 32, 64})

	for i := 0; i < count; i++ {
		b := in[i*clipNodeSizeBSP2:]
		out[i].PlaneNum = int(leLong(b))
		out[i].Children[0] = int(leLong(b[4:]))
		out[i].Children[1] = int(leLong(b[8:]))
	}
}

// makeHull0 builds the clipping hull for points from the drawing tree.
func (m *Model) makeHull0() {
	hull := &m.Hulls[0]

	count := m.NumNodes
	out := make([]ClipNode, count)

	hull.ClipNodes = out
	hull.FirstClipNode = 0
	hull.LastClipNode = count - 1
	hull.Planes = m.Planes

	for i := 0; i < count; i++ {
		in := &m.Nodes[i]
		out[i].PlaneNum = int(in.PlaneNum)
		for j := 0; j < 2; j++ {
			if in.Children[j] >= uint32(m.NumNodes) {
				out[i].Children[j] = int(m.Leafs[in.Children[j]-uint32(m.NumNodes)].Contents)
			} else {
				out[i].Children[j] = int(in.Children[j])
			}
		}
	}
}
