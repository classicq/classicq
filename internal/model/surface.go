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
	"math"

	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/sys"
)

// MaxLightmaps is the number of light styles a surface can have.
const MaxLightmaps = 4

// Surface flags, kept in Model.SurfFlags.
const (
	SurfPlaneBack  = 1 << 1
	SurfDrawSky    = 1 << 2
	SurfDrawTurb   = 1 << 3
	SurfDrawTiled  = 1 << 4
	SurfUnderwater = 1 << 6
	SurfDrawAlpha  = 1 << 7
)

// Vertex is a vertex of a map.
type Vertex struct {
	Position qmath.Vec3
}

// Edge joins two vertices, given by their numbers.
type Edge struct {
	V [2]uint32
}

const WarpVertexSize = 5 // xyz s1t1
const VertexSize = 9     // xyz s1t1 s2t2 s3t3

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

	IsDrawFlat int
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
	Samples      []byte            // [numstyles*surfsize], into lightdata
}

func (m *Model) loadVertexes(l *lump) {
	if l.length%12 != 0 {
		qerr.Errorf("Mod_LoadVertexes: funny lump size in %s", m.Name)
	}
	count := int(l.length) / 12
	in := lumpData(l)
	out := make([]Vertex, count)

	m.Vertexes = out
	m.NumVertexes = count

	for i := 0; i < count; i++ {
		out[i].Position[0] = leFloat(in[i*12:])
		out[i].Position[1] = leFloat(in[i*12+4:])
		out[i].Position[2] = leFloat(in[i*12+8:])
	}
}

func (m *Model) loadEdges(l *lump) {
	if l.length%4 != 0 {
		qerr.Errorf("Mod_LoadEdges: funny lump size in %s", m.Name)
	}
	count := int(l.length) / 4
	in := lumpData(l)
	out := make([]Edge, count+1)

	m.Edges = out
	m.NumEdges = count

	for i := 0; i < count; i++ {
		out[i].V[0] = uint32(uint16(leShort(in[i*4:])))
		out[i].V[1] = uint32(uint16(leShort(in[i*4+2:])))
	}
}

func (m *Model) loadEdgesBSP2(l *lump) {
	if l.length%8 != 0 {
		qerr.Errorf("Mod_LoadEdgesBSP2: funny lump size in %s", m.Name)
	}
	count := int(l.length) / 8
	in := lumpData(l)
	out := make([]Edge, count+1)

	m.Edges = out
	m.NumEdges = count

	for i := 0; i < count; i++ {
		out[i].V[0] = uint32(leLong(in[i*8:]))
		out[i].V[1] = uint32(leLong(in[i*8+4:]))
	}
}

// calcSurfaceExtents fills in the texture mins and the extents of a surface.
func (m *Model) calcSurfaceExtents(s *Surface) {
	var mins, maxs [2]float32
	var bmins, bmaxs [2]int
	var v *Vertex

	mins[0], mins[1] = 999999, 999999
	maxs[0], maxs[1] = -99999, -99999

	tex := s.TexInfo

	for i := 0; i < s.NumEdges; i++ {
		e := m.SurfEdges[s.FirstEdge+i]
		if e < 0 {
			if -e >= m.NumEdges {
				qerr.Errorf("CalcSurfaceExtents: Bad surface edge")
			}
		} else if e >= m.NumEdges {
			qerr.Errorf("CalcSurfaceExtents: Bad surface edge")
		}

		if e >= 0 {
			v = &m.Vertexes[m.Edges[e].V[0]]
		} else {
			v = &m.Vertexes[m.Edges[-e].V[1]]
		}

		for j := 0; j < 2; j++ {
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

	for i := 0; i < 2; i++ {
		bmins[i] = int(math.Floor(float64(mins[i] / 16)))
		bmaxs[i] = int(math.Ceil(float64(maxs[i] / 16)))

		s.TextureMins[i] = int16(bmins[i] * 16)
		s.Extents[i] = int16((bmaxs[i] - bmins[i]) * 16)
		if tex.Flags&TexSpecial == 0 && s.Extents[i] > 512 /* 256 */ {
			qerr.Errorf("CalcSurfaceExtents: Bad surface extents")
		}
	}
}

// the drawing flags shared by both face loaders
func (m *Model) surfaceFlags(out *Surface, flags byte) byte {
	// set the drawing flags flag
	// sky, turb and alpha should be mutually exclusive

	if IsSkyTexture(out.TexInfo.Texture.Name) { // sky
		flags |= SurfDrawSky | SurfDrawTiled
		host.Subdivide(m, out) // cut up polygon for warps
		return flags
	}

	if m.IsTurbTexture(out.TexInfo.Texture.Name) { // turbulent
		flags |= SurfDrawTurb | SurfDrawTiled
		for i := 0; i < 2; i++ {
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

func (m *Model) loadFaces(l *lump) {
	if l.length%faceSize != 0 {
		qerr.Errorf("Mod_LoadFaces: funny lump size in %s", m.Name)
	}
	count := int(l.length) / faceSize

	if count > 65535 {
		sys.Fatalf("Mod_LoadFaces: count > 65535")
	}

	in := lumpData(l)
	out := make([]Surface, count)
	m.SurfVisible = make([]uint32, (count+31)/32)
	m.SurfFlags = make([]byte, count)

	m.Surfaces = out
	m.NumSurfaces = count

	for surfnum := 0; surfnum < count; surfnum++ {
		b := in[surfnum*faceSize:]
		o := &out[surfnum]
		var flags byte

		o.FirstEdge = int(leLong(b[4:]))
		o.NumEdges = int(leShort(b[8:]))

		planenum := int(leShort(b))
		side := leShort(b[2:])
		if side != 0 {
			flags |= SurfPlaneBack
		}

		o.Plane = &m.Planes[planenum]

		o.TexInfo = &m.texInfo[leShort(b[10:])]

		m.calcSurfaceExtents(o)

		// lighting info
		for i := 0; i < MaxLightmaps; i++ {
			o.Styles[i] = b[12+i]
		}
		o.Samples = m.lightSamples(leLong(b[16:]))

		m.SurfFlags[surfnum] = m.surfaceFlags(o, flags)
	}
}

func (m *Model) loadFacesBSP2(l *lump) {
	if l.length%faceSizeBSP2 != 0 {
		qerr.Errorf("Mod_LoadFacesBSP2: funny lump size in %s", m.Name)
	}
	count := int(l.length) / faceSizeBSP2

	in := lumpData(l)
	out := make([]Surface, count)
	m.SurfVisible = make([]uint32, (count+31)/32)
	m.SurfFlags = make([]byte, count)

	m.Surfaces = out
	m.NumSurfaces = count

	for surfnum := 0; surfnum < count; surfnum++ {
		b := in[surfnum*faceSizeBSP2:]
		o := &out[surfnum]
		var flags byte

		o.FirstEdge = int(leLong(b[8:]))
		o.NumEdges = int(leLong(b[12:]))

		planenum := int(leLong(b))
		side := leLong(b[4:])
		if side != 0 {
			flags |= SurfPlaneBack
		}

		o.Plane = &m.Planes[planenum]

		o.TexInfo = &m.texInfo[leLong(b[16:])]

		m.calcSurfaceExtents(o)

		for i := 0; i < MaxLightmaps; i++ {
			o.Styles[i] = b[20+i]
		}
		o.Samples = m.lightSamples(leLong(b[24:]))

		m.SurfFlags[surfnum] = m.surfaceFlags(o, flags)
	}
}

func (m *Model) loadSurfEdges(l *lump) {
	if l.length%4 != 0 {
		qerr.Errorf("Mod_LoadSurfedges: funny lump size in %s", m.Name)
	}
	count := int(l.length) / 4
	in := lumpData(l)
	out := make([]int, count)

	m.SurfEdges = out
	m.NumSurfEdges = count

	for i := 0; i < count; i++ {
		out[i] = int(leLong(in[i*4:]))
	}
}

func (m *Model) loadMarkSurfaces(l *lump) {
	if l.length%markSurfaceSize != 0 {
		qerr.Errorf("Mod_LoadMarksurfaces: funny lump size in %s", m.Name)
	}
	count := int(l.length) / markSurfaceSize
	in := lumpData(l)
	out := make([]uint32, count)

	m.MarkSurfaces = out
	m.numMarkSurfaces = count

	for i := 0; i < count; i++ {
		j := int(uint16(leShort(in[i*2:])))
		if j >= m.NumSurfaces {
			qerr.Errorf("Mod_LoadMarksurfaces: bad surface number")
		}
		out[i] = uint32(j)
	}
}

func (m *Model) loadMarkSurfacesBSP2(l *lump) {
	if l.length%markSurfaceSizeBSP2 != 0 {
		qerr.Errorf("Mod_LoadMarksurfacesBSP2: funny lump size in %s", m.Name)
	}
	count := int(l.length) / markSurfaceSizeBSP2
	in := lumpData(l)
	out := make([]uint32, count)

	m.MarkSurfaces = out
	m.numMarkSurfaces = count

	for i := 0; i < count; i++ {
		j := uint32(leLong(in[i*4:]))
		if int(j) >= m.NumSurfaces {
			qerr.Errorf("Mod_LoadMarksurfacesBSP2: bad surface number")
		}
		out[i] = j
	}
}
