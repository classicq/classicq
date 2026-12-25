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

func (a *Alias) makeCollisionMap() ([]uint16, []byte) {
	collisionMap := make([]uint16, a.NumVerts)
	reverseMap := make([]uint16, a.NumVerts)
	backSide := make([]byte, a.NumVerts)

	collisions := uint32(0)

	for i := range backSide {
		backSide[i] = 3
	}

	for tri := 0; tri < a.NumTris; tri++ {
		for i := range 3 {
			vert := triangles[tri].vertIndex[i]
			var side byte
			if triangles[tri].facesFront == 0 && stVerts[vert].onSeam != 0 {
				side = 1
			} else {
				side = 0
			}

			if backSide[vert] == 3 {
				backSide[vert] = side
			} else if backSide[vert] != 2 && backSide[vert] != side {
				collisionMap[collisions] = uint16(vert)
				reverseMap[vert] = uint16(a.NumVerts + int(collisions))
				backSide[vert] = 2
				collisions++
			}
		}
	}

	a.TotalVerts = uint16(a.NumVerts + int(collisions))
	a.Collisions = collisions
	a.CollisionMap = make([]uint16, collisions)
	copy(a.CollisionMap, collisionMap[:collisions])

	return reverseMap, backSide
}

func (a *Alias) makeIndices(reverseMap []uint16, backSide []byte) {
	indices := make([]uint16, a.NumTris*3)

	lo := uint16(65535)
	hi := uint16(0)
	for tri := 0; tri < a.NumTris; tri++ {
		for i := range 3 {
			vert := uint16(triangles[tri].vertIndex[i])

			if triangles[tri].facesFront == 0 && stVerts[vert].onSeam != 0 && backSide[vert] != 1 {
				vert = reverseMap[vert]
			}

			indices[tri*3+i] = vert

			if vert > hi {
				hi = vert
			}
			if vert < lo {
				lo = vert
			}
		}
	}

	a.Indices = indices
	a.IndexMin = lo
	a.IndexMax = hi
}

func (a *Alias) makeTexCoords(backSide []byte) {
	texCoords := make([]float32, int(a.TotalVerts)*2)

	vert := 0
	for ; vert < a.NumVerts; vert++ {
		s := float32(stVerts[vert].s)
		t := float32(stVerts[vert].t)
		if backSide[vert] == 1 {
			s += float32(a.skinWidth / 2)
		}

		texCoords[vert*2+0] = float32((float64(s) + 0.5) / float64(a.skinWidth))
		texCoords[vert*2+1] = float32((float64(t) + 0.5) / float64(a.skinHeight))
	}

	for ; vert < int(a.TotalVerts); vert++ {
		s := float32(stVerts[a.CollisionMap[vert-a.NumVerts]].s)
		t := float32(stVerts[a.CollisionMap[vert-a.NumVerts]].t)
		s += float32(a.skinWidth / 2)

		texCoords[vert*2+0] = float32((float64(s) + 0.5) / float64(a.skinWidth))
		texCoords[vert*2+1] = float32((float64(t) + 0.5) / float64(a.skinHeight))
	}

	a.TexCoords = texCoords
}

// buildMesh turns the triangles of the model being loaded into the vertex,
// index and texture coordinate arrays it is drawn from.
func (a *Alias) buildMesh() {
	reverseMap, backSide := a.makeCollisionMap()
	a.makeIndices(reverseMap, backSide)
	a.makeTexCoords(backSide)

	// poseverts still point at the raw file bytes, 4 per vertex
	a.PoseVerts = make([]TriVertex, a.NumVerts*a.NumPoses)
	for i := 0; i < a.NumPoses; i++ {
		src := poseVerts[i]
		dst := a.PoseVerts[i*a.NumVerts:]
		for j := 0; j < a.NumVerts; j++ {
			dst[j] = TriVertex{V: [3]byte{src[j*4], src[j*4+1], src[j*4+2]}, LightNormalIndex: src[j*4+3]}
		}
	}
}
