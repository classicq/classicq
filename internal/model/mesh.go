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

func (a *Alias) makeCollisionMap(collisionrevmap_ret *[]uint16, backside_ret *[]byte) {
	collisionmap := make([]uint16, a.NumVerts)
	collisionrevmap := make([]uint16, a.NumVerts)
	backside := make([]byte, a.NumVerts)

	collisions := uint32(0)

	for i := range backside {
		backside[i] = 3
	}

	for tri := 0; tri < a.NumTris; tri++ {
		for i := 0; i < 3; i++ {
			vert := triangles[tri].vertIndex[i]
			var new_ byte
			if triangles[tri].facesFront == 0 && stVerts[vert].onSeam != 0 {
				new_ = 1
			} else {
				new_ = 0
			}

			if backside[vert] == 3 {
				backside[vert] = new_
			} else if backside[vert] != 2 && backside[vert] != new_ {
				collisionmap[collisions] = uint16(vert)
				collisionrevmap[vert] = uint16(a.NumVerts + int(collisions))
				backside[vert] = 2
				collisions++
			}
		}
	}

	a.TotalVerts = uint16(a.NumVerts + int(collisions))
	a.Collisions = collisions
	a.CollisionMap = make([]uint16, collisions)
	copy(a.CollisionMap, collisionmap[:collisions])

	*collisionrevmap_ret = collisionrevmap
	*backside_ret = backside
}

func (a *Alias) makeIndices(collisionrevmap []uint16, backside []byte) {
	indices := make([]uint16, a.NumTris*3)

	min_ := uint16(65535)
	max_ := uint16(0)
	for tri := 0; tri < a.NumTris; tri++ {
		for i := 0; i < 3; i++ {
			vert := uint16(triangles[tri].vertIndex[i])

			if triangles[tri].facesFront == 0 && stVerts[vert].onSeam != 0 && backside[vert] != 1 {
				vert = collisionrevmap[vert]
			}

			indices[tri*3+i] = vert

			if vert > max_ {
				max_ = vert
			}
			if vert < min_ {
				min_ = vert
			}
		}
	}

	a.Indices = indices
	a.IndexMin = min_
	a.IndexMax = max_
}

func (a *Alias) makeTexCoords(backside []byte) {
	texcoords := make([]float32, int(a.TotalVerts)*2)

	vert := 0
	for ; vert < a.NumVerts; vert++ {
		s := float32(stVerts[vert].s)
		t := float32(stVerts[vert].t)
		if backside[vert] == 1 {
			s += float32(a.skinWidth / 2)
		}

		texcoords[vert*2+0] = float32((float64(s) + 0.5) / float64(a.skinWidth))
		texcoords[vert*2+1] = float32((float64(t) + 0.5) / float64(a.skinHeight))
	}

	for ; vert < int(a.TotalVerts); vert++ {
		s := float32(stVerts[a.CollisionMap[vert-a.NumVerts]].s)
		t := float32(stVerts[a.CollisionMap[vert-a.NumVerts]].t)
		s += float32(a.skinWidth / 2)

		texcoords[vert*2+0] = float32((float64(s) + 0.5) / float64(a.skinWidth))
		texcoords[vert*2+1] = float32((float64(t) + 0.5) / float64(a.skinHeight))
	}

	a.TexCoords = texcoords
}

// buildMesh turns the triangles of the model being loaded into the vertex,
// index and texture coordinate arrays it is drawn from.
func (a *Alias) buildMesh() {
	var collisionrevmap []uint16
	var backside []byte

	a.makeCollisionMap(&collisionrevmap, &backside)
	a.makeIndices(collisionrevmap, backside)
	a.makeTexCoords(backside)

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
