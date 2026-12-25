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

	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
)

// the alias model file
const (
	aliasVersion = 6
	aliasOnSeam  = 0x0020

	aliasSingle = 0
	aliasGroup  = 1

	aliasSkinSingle = 0
	aliasSkinGroup  = 1

	aliasHeaderSize   = 84
	stVertSize        = 12
	triangleSize      = 16
	triVertexSize     = 4
	aliasFrameSize    = 24
	aliasGroupSize    = 12
	aliasIntervalSize = 4
)

const (
	maxSkinHeight      = 480
	aliasBaseSizeRatio = 1.0 / 11.0
)

// TriVertex is a vertex of a pose: a position packed into bytes and an index
// into the table of normals.
type TriVertex struct {
	V                [3]byte
	LightNormalIndex byte
}

type stVert struct {
	onSeam int
	s      int
	t      int
}

type triangle struct {
	facesFront int
	vertIndex  [3]int
}

// AliasFrame is a frame of an alias model: one pose, or a group of poses
// played at an interval.
type AliasFrame struct {
	FirstPose int
	NumPoses  int
	Interval  float32
	BBoxMin   qmath.Vec3
	BBoxMax   qmath.Vec3
	Radius    float32
	name      string
}

const maxSkins = 32

// Alias is what an alias model has past the common Model fields.
type Alias struct {
	Scale          qmath.Vec3
	ScaleOrigin    qmath.Vec3
	boundingRadius float32
	eyePosition    qmath.Vec3
	NumSkins       int
	skinWidth      int
	skinHeight     int
	NumVerts       int
	NumTris        int
	NumFrames      int
	size           float32

	// the arrays the model is drawn from, filled by buildMesh
	TotalVerts   uint16
	Collisions   uint32
	CollisionMap []uint16
	Indices      []uint16
	IndexMin     uint16
	IndexMax     uint16
	TexCoords    []float32
	PoseVerts    []TriVertex // numverts * numposes

	NumPoses int

	Tex        [maxSkins][4]int
	Fullbright [maxSkins][4]int
	Frames     []AliasFrame
}

const (
	maxAliasVerts  = 2048
	maxAliasFrames = 256
	maxAliasTris   = 2048
)

var stVerts [maxAliasVerts]stVert
var triangles [maxAliasTris]triangle

// a pose is a single set of vertexes.  a frame may be
// an animating sequence of poses; each entry is the file data from the
// pose's first vertex on
var poseVerts [maxAliasFrames][]byte
var poseNum int

func (a *Alias) loadFrame(data []byte, frame *AliasFrame) []byte {
	frame.name = qtext.CString(data[8:24])
	frame.FirstPose = poseNum
	frame.NumPoses = 1

	for i := range 3 {
		// these are byte values, so we don't have to worry about endianness
		frame.BBoxMin[i] = float32(data[i])*a.Scale[i] + a.ScaleOrigin[i]
		frame.BBoxMax[i] = float32(data[4+i])*a.Scale[i] + a.ScaleOrigin[i]
	}
	frame.Radius = radiusFromBounds(frame.BBoxMin, frame.BBoxMax)

	verts := data[aliasFrameSize:]

	poseVerts[poseNum] = verts
	poseNum++

	return verts[a.NumVerts*triVertexSize:]
}

func (a *Alias) loadFrameGroup(data []byte, frame *AliasFrame) []byte {
	numFrames := int(leLong(data))

	frame.FirstPose = poseNum
	frame.NumPoses = numFrames

	for i := range 3 {
		// these are byte values, so we don't have to worry about endianness
		frame.BBoxMin[i] = float32(data[4+i])*a.Scale[i] + a.ScaleOrigin[i]
		frame.BBoxMax[i] = float32(data[8+i])*a.Scale[i] + a.ScaleOrigin[i]
	}
	frame.Radius = radiusFromBounds(frame.BBoxMin, frame.BBoxMax)

	intervals := data[aliasGroupSize:]

	frame.Interval = leFloat(intervals)

	rest := intervals[numFrames*aliasIntervalSize:]

	for range numFrames {
		poseVerts[poseNum] = rest[aliasFrameSize:]
		poseNum++

		rest = rest[aliasFrameSize+a.NumVerts*triVertexSize:]
	}

	return rest
}

type fillPoint struct {
	x, y int16
}

// must be a power of 2
const fillFifoSize = 0x1000
const fillFifoMask = fillFifoSize - 1

// floodFillSkin fills the background of a skin so mipmapping has no haloes.
func floodFillSkin(skin []byte, width, height int) {
	fillColor := skin[0] // assume this is the pixel to fill
	var fifo [fillFifoSize]fillPoint
	in, out := 0, 0

	// The search for opaque black in the palette compares against a value
	// no entry has, so the fill has always used colour 0.
	const filledColor = 0

	// can't fill to filled color or to transparent color (used as visited marker)
	if int(fillColor) == filledColor || fillColor == 255 {
		return
	}

	fifo[in].x, fifo[in].y = 0, 0
	in = (in + 1) & fillFifoMask

	for out != in {
		x, y := int(fifo[out].x), int(fifo[out].y)
		fdc := filledColor
		pos := x + width*y

		out = (out + 1) & fillFifoMask

		step := func(off, dx, dy int) {
			if skin[pos+off] == fillColor {
				skin[pos+off] = 255
				fifo[in].x, fifo[in].y = int16(x+dx), int16(y+dy)
				in = (in + 1) & fillFifoMask
			} else if skin[pos+off] != 255 {
				fdc = int(skin[pos+off])
			}
		}

		if x > 0 {
			step(-1, -1, 0)
		}
		if x < width-1 {
			step(1, 1, 0)
		}
		if y > 0 {
			step(-width, 0, -1)
		}
		if y < height-1 {
			step(width, 0, 1)
		}
		skin[x+width*y] = byte(fdc)
	}
}

func (m *Model) loadSkins(alias *Alias, numSkins int, data []byte) []byte {
	var texNum, fbTexNum int

	// taken once, as in the original: every flood fill works on the first skin
	skin := data[4:]

	if numSkins < 1 || numSkins > maxSkins {
		qerr.Errorf("Mod_LoadAllSkins: Invalid # of skins: %d\n", numSkins)
	}

	s := alias.skinWidth * alias.skinHeight

	baseName := qtext.TruncateStripExt(qtext.FileName(m.Name), 64)

	for i := range numSkins {
		if leLong(data) == aliasSkinSingle {
			floodFillSkin(skin, alias.skinWidth, alias.skinHeight)

			// save 8 bit texels for the player model to remap
			if m.Hint == HintPlayer {
				host.PlayerSkin(data[4:4+s], alias.skinWidth, alias.skinHeight)
			}

			identifier := qtext.Truncate(fmt.Sprintf("%s_%d", baseName, i), 64)

			texNum, fbTexNum = host.LoadSkin(m, identifier, alias.skinWidth, alias.skinHeight, data[4:4+s])

			for k := range 4 {
				alias.Tex[i][k] = texNum
				alias.Fullbright[i][k] = fbTexNum
			}

			data = data[4+s:]
		} else {
			// animating skin group.  yuck.
			data = data[4:]
			groupSkins := int(leLong(data))
			intervals := data[4:]

			data = intervals[groupSkins*4:]

			j := 0
			for j = 0; j < groupSkins; j++ {
				floodFillSkin(skin, alias.skinWidth, alias.skinHeight)

				identifier := qtext.Truncate(fmt.Sprintf("%s_%d_%d", baseName, i, j), 64)

				texNum, fbTexNum = host.LoadSkin(m, identifier, alias.skinWidth, alias.skinHeight, data[:s])

				alias.Tex[i][j&3] = texNum
				alias.Fullbright[i][j&3] = fbTexNum

				data = data[s:]
			}

			for k := j; j < 4; j++ {
				alias.Tex[i][j&3] = alias.Tex[i][j-k]
				alias.Fullbright[i][j&3] = alias.Fullbright[i][j-k]
			}
		}
	}

	return data
}

func (m *Model) loadAlias(buffer []byte) {
	// some models are special
	if m.Name == "progs/player.mdl" {
		m.Hint = HintPlayer
	} else if m.Name == "progs/eyes.mdl" {
		m.Hint = HintEyes
	} else if m.Name == "progs/flame.mdl" || m.Name == "progs/flame2.mdl" {
		m.Hint = HintFlame
	} else if m.Name == "progs/bolt.mdl" || m.Name == "progs/bolt2.mdl" || m.Name == "progs/bolt3.mdl" {
		m.Hint = HintThunderbolt
	} else if m.Name == "progs/backpack.mdl" {
		m.Hint = HintBackpack
	} else {
		m.Hint = HintNormal
	}

	data := buffer

	version := int(leLong(data[4:]))

	if version != aliasVersion {
		qerr.Errorf("Mod_LoadAliasModel: %s has wrong version number (%d should be %d)\n", m.Name, version, aliasVersion)
		return
	}

	numFrames := int(leLong(data[68:]))
	if numFrames < 1 || numFrames > 65535 {
		qerr.Errorf("Mod_LoadAliasModel: Invalid number of alias frames")
	}

	// allocate space for a working header, plus all the data except the frames, skin and group info
	alias := &Alias{Frames: make([]AliasFrame, numFrames)}

	m.Flags = int(leLong(data[76:]))

	// endian-adjust and copy the data, starting with the alias model header
	alias.boundingRadius = leFloat(data[32:])
	alias.NumSkins = int(leLong(data[48:]))
	alias.skinWidth = int(leLong(data[52:]))
	alias.skinHeight = int(leLong(data[56:]))

	if alias.skinHeight > maxSkinHeight {
		qerr.Errorf("Mod_LoadAliasModel: model %s has a skin taller than %d", m.Name, maxSkinHeight)
	}

	alias.NumVerts = int(leLong(data[60:]))

	if alias.NumVerts <= 0 {
		qerr.Errorf("Mod_LoadAliasModel: model %s has no vertices", m.Name)
	}

	if alias.NumVerts > maxAliasVerts {
		qerr.Errorf("Mod_LoadAliasModel: model %s has too many vertices", m.Name)
	}

	alias.NumTris = int(leLong(data[64:]))

	if alias.NumTris <= 0 {
		qerr.Errorf("Mod_LoadAliasModel: model %s has no triangles", m.Name)
	}

	alias.NumFrames = numFrames

	alias.size = float32(float64(leFloat(data[80:])) * aliasBaseSizeRatio)
	m.sync = syncType(leLong(data[72:]))
	m.NumFrames = alias.NumFrames

	for i := range 3 {
		alias.Scale[i] = leFloat(data[8+i*4:])
		alias.ScaleOrigin[i] = leFloat(data[20+i*4:])
		alias.eyePosition[i] = leFloat(data[36+i*4:])
	}

	// load the skins
	rest := data[aliasHeaderSize:]
	rest = m.loadSkins(alias, alias.NumSkins, rest)

	// load base s and t vertices
	stData := rest

	for i := 0; i < alias.NumVerts; i++ {
		b := stData[i*stVertSize:]
		stVerts[i].onSeam = int(leLong(b))
		stVerts[i].s = int(leLong(b[4:]))
		stVerts[i].t = int(leLong(b[8:]))
	}

	// load triangle lists
	triData := stData[alias.NumVerts*stVertSize:]

	for i := 0; i < alias.NumTris; i++ {
		b := triData[i*triangleSize:]
		triangles[i].facesFront = int(leLong(b))

		for j := range 3 {
			triangles[i].vertIndex[j] = int(leLong(b[4+j*4:]))
		}
	}

	// load the frames
	poseNum = 0
	frameData := triData[alias.NumTris*triangleSize:]

	m.Mins = qmath.Vec3{255, 255, 255}
	m.Maxs = qmath.Vec3{0, 0, 0}

	for i := range numFrames {
		frameType := leLong(frameData)

		if frameType == aliasSingle {
			frameData = alias.loadFrame(frameData[4:], &alias.Frames[i])
		} else {
			frameData = alias.loadFrameGroup(frameData[4:], &alias.Frames[i])
		}

		for j := range 3 {
			m.Mins[j] = min(m.Mins[j], alias.Frames[i].BBoxMin[j])
			m.Maxs[j] = max(m.Maxs[j], alias.Frames[i].BBoxMax[j])
		}
	}

	m.Radius = radiusFromBounds(m.Mins, m.Maxs)

	alias.NumPoses = poseNum

	m.Type = TypeAlias

	// build the draw lists
	alias.buildMesh()

	m.alias = alias
}
