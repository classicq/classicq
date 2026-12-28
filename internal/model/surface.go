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
	"errors"
	"math"

	"github.com/classicq/classicq/internal/qmath"
)

// MaxLightmaps is the number of light styles a surface can have.
const MaxLightmaps = 4

// SurfFlags say how a surface is drawn. They are kept apart from the
// surfaces, in Model.SurfFlags.
type SurfFlags uint8

// The flags of a surface.
const (
	SurfPlaneBack  SurfFlags = 1 << 1
	SurfDrawSky    SurfFlags = 1 << 2
	SurfDrawTurb   SurfFlags = 1 << 3
	SurfDrawTiled  SurfFlags = 1 << 4
	SurfUnderwater SurfFlags = 1 << 6
	SurfDrawAlpha  SurfFlags = 1 << 7
)

// Vertex is a vertex of a map.
type Vertex struct {
	Position qmath.Vec3
}

// Edge joins two vertices, given by their numbers.
type Edge struct {
	V [2]uint32
}

// Floats in a vertex of a WarpPoly and of a Poly.
const (
	WarpVertexSize = 5 // xyz s1t1
	VertexSize     = 9 // xyz s1t1 s2t2 s3t3
)

// WarpPoly is a piece of a sky or water surface.
type WarpPoly struct {
	Next     *WarpPoly
	NumVerts int
	Verts    [][WarpVertexSize]float32
}

// Poly is the polygon a surface is drawn with.
type Poly struct {
	FullbrightChain *Poly // next fb poly in chain
	LumaChain       *Poly // next luma poly in chain
	CausticsChain   *Poly // next caustic poly in chain
	DetailChain     *Poly // next detail poly in chain
	NumVerts        int
	FirstIndex      int
	Verts           [][VertexSize]float32
}

// Surface is a face of a map. The polygons, the chain link and the fields
// from DlightFrame on are working state of the renderer.
type Surface struct {
	Plane     *qmath.Plane
	FirstEdge int // look up in Model.SurfEdges, negative numbers
	NumEdges  int // are backwards edges

	TextureMins [2]int16
	Extents     [2]int16

	IsDrawFlat bool
	Color      [3]float32

	LightS, LightT int // gl lightmap coordinates

	WarpPolys          *WarpPoly
	Polys              *Poly // multiple if warped
	FastPolys          []float32
	ShaderTexCoords    []float32
	FastPolyFirstIndex uint32
	ChainNext          *Surface

	TexInfo *TexInfo

	DlightFrame  int
	DlightBits   int
	LightmapNum  int
	Styles       [MaxLightmaps]byte
	CachedLight  [MaxLightmaps]int // values currently used in lightmap
	CachedDlight bool              // true if dynamic light in cache
	Samples      []byte            // a block per style, in LightData
}

func (m *Model) loadVertexes(l *lump) error {
	if l.length%12 != 0 {
		return errors.New("bad vertex lump size")
	}
	count := int(l.length) / 12
	in := lumpData(l)
	out := make([]Vertex, count)

	m.Vertexes = out

	for i := range count {
		out[i].Position[0] = leFloat(in[i*12:])
		out[i].Position[1] = leFloat(in[i*12+4:])
		out[i].Position[2] = leFloat(in[i*12+8:])
	}

	return nil
}

func (m *Model) loadEdges(l *lump) error {
	if l.length%4 != 0 {
		return errors.New("bad edge lump size")
	}
	count := int(l.length) / 4
	in := lumpData(l)
	out := make([]Edge, count+1)

	m.Edges = out
	m.NumEdges = count

	for i := range count {
		out[i].V[0] = uint32(uint16(leShort(in[i*4:])))
		out[i].V[1] = uint32(uint16(leShort(in[i*4+2:])))
	}

	return nil
}

func (m *Model) loadEdgesBSP2(l *lump) error {
	if l.length%8 != 0 {
		return errors.New("bad edge lump size")
	}
	count := int(l.length) / 8
	in := lumpData(l)
	out := make([]Edge, count+1)

	m.Edges = out
	m.NumEdges = count

	for i := range count {
		out[i].V[0] = uint32(leLong(in[i*8:]))
		out[i].V[1] = uint32(leLong(in[i*8+4:]))
	}

	return nil
}

// calcSurfaceExtents fills in the texture mins and the extents of a surface.
func (m *Model) calcSurfaceExtents(s *Surface) error {
	var mins [2]float32

	mins[0], mins[1] = 999999, 999999
	var maxs [2]float32
	maxs[0], maxs[1] = -99999, -99999

	tex := s.TexInfo

	var v *Vertex
	for i := 0; i < s.NumEdges; i++ {
		e := m.SurfEdges[s.FirstEdge+i]
		if e < 0 {
			if -e >= m.NumEdges {
				return errors.New("bad surface edge")
			}
		} else if e >= m.NumEdges {
			return errors.New("bad surface edge")
		}

		if e >= 0 {
			v = &m.Vertexes[m.Edges[e].V[0]]
		} else {
			v = &m.Vertexes[m.Edges[-e].V[1]]
		}

		for j := range 2 {
			val := v.Position[0]*tex.Vecs[j][0] +
				v.Position[1]*tex.Vecs[j][1] +
				v.Position[2]*tex.Vecs[j][2] +
				tex.Vecs[j][3]
			if val < mins[j] {
				mins[j] = val
			}
			if val > maxs[j] {
				maxs[j] = val
			}
		}
	}

	var bmins, bmaxs [2]int
	for i := range 2 {
		bmins[i] = int(math.Floor(float64(mins[i] / 16)))
		bmaxs[i] = int(math.Ceil(float64(maxs[i] / 16)))

		s.TextureMins[i] = int16(bmins[i] * 16)
		s.Extents[i] = int16((bmaxs[i] - bmins[i]) * 16)
		if tex.Flags&TexSpecial == 0 && s.Extents[i] > 512 /* 256 */ {
			return errors.New("bad surface extents")
		}
	}

	return nil
}

// the drawing flags shared by both face loaders
func (m *Model) surfaceFlags(out *Surface, flags SurfFlags) SurfFlags {
	// set the drawing flags flag
	// sky, turb and alpha should be mutually exclusive

	if IsSkyTexture(out.TexInfo.Texture.Name) { // sky
		flags |= SurfDrawSky | SurfDrawTiled
		host.Subdivide(m, out) // cut up polygon for warps
		return flags
	}

	if m.IsTurbTexture(out.TexInfo.Texture.Name) { // turbulent
		flags |= SurfDrawTurb | SurfDrawTiled
		for i := range 2 {
			out.Extents[i] = 16384
			out.TextureMins[i] = -8192
		}
		host.Subdivide(m, out) // cut up polygon for warps
		return flags
	}

	if IsAlphaTexture(out.TexInfo.Texture.Name) {
		flags |= SurfDrawAlpha
	}

	return flags
}

func (m *Model) loadFaces(l *lump) error {
	if l.length%faceSize != 0 {
		return errors.New("bad face lump size")
	}
	count := int(l.length) / faceSize

	if count > 65535 {
		return errors.New("too many faces")
	}

	in := lumpData(l)
	out := make([]Surface, count)
	m.SurfVisible = make([]uint32, (count+31)/32)
	m.SurfFlags = make([]SurfFlags, count)

	m.Surfaces = out

	for surfNum := range count {
		b := in[surfNum*faceSize:]
		o := &out[surfNum]

		o.FirstEdge = int(leLong(b[4:]))
		o.NumEdges = int(leShort(b[8:]))

		planeNum := int(leShort(b))
		side := leShort(b[2:])
		var flags SurfFlags
		if side != 0 {
			flags |= SurfPlaneBack
		}

		o.Plane = &m.Planes[planeNum]

		o.TexInfo = &m.texInfo[leShort(b[10:])]

		if err := m.calcSurfaceExtents(o); err != nil {
			return err
		}

		// lighting info
		for i := range MaxLightmaps {
			o.Styles[i] = b[12+i]
		}
		o.Samples = m.lightSamples(leLong(b[16:]))

		m.SurfFlags[surfNum] = m.surfaceFlags(o, flags)
	}

	return nil
}

func (m *Model) loadFacesBSP2(l *lump) error {
	if l.length%faceSizeBSP2 != 0 {
		return errors.New("bad face lump size")
	}
	count := int(l.length) / faceSizeBSP2

	in := lumpData(l)
	out := make([]Surface, count)
	m.SurfVisible = make([]uint32, (count+31)/32)
	m.SurfFlags = make([]SurfFlags, count)

	m.Surfaces = out

	for surfNum := range count {
		b := in[surfNum*faceSizeBSP2:]
		o := &out[surfNum]

		o.FirstEdge = int(leLong(b[8:]))
		o.NumEdges = int(leLong(b[12:]))

		planeNum := int(leLong(b))
		side := leLong(b[4:])
		var flags SurfFlags
		if side != 0 {
			flags |= SurfPlaneBack
		}

		o.Plane = &m.Planes[planeNum]

		o.TexInfo = &m.texInfo[leLong(b[16:])]

		if err := m.calcSurfaceExtents(o); err != nil {
			return err
		}

		for i := range MaxLightmaps {
			o.Styles[i] = b[20+i]
		}
		o.Samples = m.lightSamples(leLong(b[24:]))

		m.SurfFlags[surfNum] = m.surfaceFlags(o, flags)
	}

	return nil
}

func (m *Model) loadSurfEdges(l *lump) error {
	if l.length%4 != 0 {
		return errors.New("bad surfedge lump size")
	}
	count := int(l.length) / 4
	in := lumpData(l)
	out := make([]int, count)

	m.SurfEdges = out

	for i := range count {
		out[i] = int(leLong(in[i*4:]))
	}

	return nil
}

func (m *Model) loadMarkSurfaces(l *lump) error {
	if l.length%markSurfaceSize != 0 {
		return errors.New("bad marksurface lump size")
	}
	count := int(l.length) / markSurfaceSize
	in := lumpData(l)
	out := make([]uint32, count)

	m.MarkSurfaces = out

	for i := range count {
		j := int(uint16(leShort(in[i*2:])))
		if j >= len(m.Surfaces) {
			return errors.New("bad surface number")
		}
		out[i] = uint32(j)
	}

	return nil
}

func (m *Model) loadMarkSurfacesBSP2(l *lump) error {
	if l.length%markSurfaceSizeBSP2 != 0 {
		return errors.New("bad marksurface lump size")
	}
	count := int(l.length) / markSurfaceSizeBSP2
	in := lumpData(l)
	out := make([]uint32, count)

	m.MarkSurfaces = out

	for i := range count {
		j := uint32(leLong(in[i*4:]))
		if int(j) >= len(m.Surfaces) {
			return errors.New("bad surface number")
		}
		out[i] = j
	}

	return nil
}
