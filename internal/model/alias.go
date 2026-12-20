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

func (a *Alias) loadFrame(pin []byte, frame *AliasFrame) []byte {
	frame.name = qtext.CString(pin[8:24])
	frame.FirstPose = poseNum
	frame.NumPoses = 1

	for i := 0; i < 3; i++ {
		// these are byte values, so we don't have to worry about endianness
		frame.BBoxMin[i] = float32(pin[i])*a.Scale[i] + a.ScaleOrigin[i]
		frame.BBoxMax[i] = float32(pin[4+i])*a.Scale[i] + a.ScaleOrigin[i]
	}
	frame.Radius = radiusFromBounds(frame.BBoxMin, frame.BBoxMax)

	pinframe := pin[aliasFrameSize:]

	poseVerts[poseNum] = pinframe
	poseNum++

	return pinframe[a.NumVerts*triVertexSize:]
}

func (a *Alias) loadFrameGroup(pin []byte, frame *AliasFrame) []byte {
	numframes := int(leLong(pin))

	frame.FirstPose = poseNum
	frame.NumPoses = numframes

	for i := 0; i < 3; i++ {
		// these are byte values, so we don't have to worry about endianness
		frame.BBoxMin[i] = float32(pin[4+i])*a.Scale[i] + a.ScaleOrigin[i]
		frame.BBoxMax[i] = float32(pin[8+i])*a.Scale[i] + a.ScaleOrigin[i]
	}
	frame.Radius = radiusFromBounds(frame.BBoxMin, frame.BBoxMax)

	pin_intervals := pin[aliasGroupSize:]

	frame.Interval = leFloat(pin_intervals)

	ptemp := pin_intervals[numframes*aliasIntervalSize:]

	for i := 0; i < numframes; i++ {
		poseVerts[poseNum] = ptemp[aliasFrameSize:]
		poseNum++

		ptemp = ptemp[aliasFrameSize+a.NumVerts*triVertexSize:]
	}

	return ptemp
}

type fillPoint struct {
	x, y int16
}

// must be a power of 2
const fillFifoSize = 0x1000
const fillFifoMask = fillFifoSize - 1

// floodFillSkin fills the background of a skin so mipmapping has no haloes.
func floodFillSkin(skin []byte, skinwidth, skinheight int) {
	fillcolor := skin[0] // assume this is the pixel to fill
	var fifo [fillFifoSize]fillPoint
	inpt, outpt := 0, 0

	// The search for opaque black in the palette compares against a value
	// no entry has, so the fill has always used colour 0.
	const filledcolor = 0

	// can't fill to filled color or to transparent color (used as visited marker)
	if int(fillcolor) == filledcolor || fillcolor == 255 {
		return
	}

	fifo[inpt].x, fifo[inpt].y = 0, 0
	inpt = (inpt + 1) & fillFifoMask

	for outpt != inpt {
		x, y := int(fifo[outpt].x), int(fifo[outpt].y)
		fdc := filledcolor
		pos := x + skinwidth*y

		outpt = (outpt + 1) & fillFifoMask

		step := func(off, dx, dy int) {
			if skin[pos+off] == fillcolor {
				skin[pos+off] = 255
				fifo[inpt].x, fifo[inpt].y = int16(x+dx), int16(y+dy)
				inpt = (inpt + 1) & fillFifoMask
			} else if skin[pos+off] != 255 {
				fdc = int(skin[pos+off])
			}
		}

		if x > 0 {
			step(-1, -1, 0)
		}
		if x < skinwidth-1 {
			step(1, 1, 0)
		}
		if y > 0 {
			step(-skinwidth, 0, -1)
		}
		if y < skinheight-1 {
			step(skinwidth, 0, 1)
		}
		skin[x+skinwidth*y] = byte(fdc)
	}
}

func (m *Model) loadSkins(pheader *Alias, numskins int, pskintype []byte) []byte {
	var gl_texnum, fb_texnum int

	// taken once, as in the original: every flood fill works on the first skin
	skin := pskintype[4:]

	if numskins < 1 || numskins > maxSkins {
		qerr.Errorf("Mod_LoadAllSkins: Invalid # of skins: %d\n", numskins)
	}

	s := pheader.skinWidth * pheader.skinHeight

	basename := qtext.TruncateStripExt(qtext.FileName(m.Name), 64)

	for i := 0; i < numskins; i++ {
		if leLong(pskintype) == aliasSkinSingle {
			floodFillSkin(skin, pheader.skinWidth, pheader.skinHeight)

			// save 8 bit texels for the player model to remap
			if m.Hint == HintPlayer {
				host.PlayerSkin(pskintype[4:4+s], pheader.skinWidth, pheader.skinHeight)
			}

			identifier := qtext.Truncate(fmt.Sprintf("%s_%d", basename, i), 64)

			gl_texnum, fb_texnum = host.LoadSkin(m, identifier, pheader.skinWidth, pheader.skinHeight, pskintype[4:4+s])

			for k := 0; k < 4; k++ {
				pheader.Tex[i][k] = gl_texnum
				pheader.Fullbright[i][k] = fb_texnum
			}

			pskintype = pskintype[4+s:]
		} else {
			// animating skin group.  yuck.
			pskintype = pskintype[4:]
			groupskins := int(leLong(pskintype))
			pinskinintervals := pskintype[4:]

			pskintype = pinskinintervals[groupskins*4:]

			j := 0
			for j = 0; j < groupskins; j++ {
				floodFillSkin(skin, pheader.skinWidth, pheader.skinHeight)

				identifier := qtext.Truncate(fmt.Sprintf("%s_%d_%d", basename, i, j), 64)

				gl_texnum, fb_texnum = host.LoadSkin(m, identifier, pheader.skinWidth, pheader.skinHeight, pskintype[:s])

				pheader.Tex[i][j&3] = gl_texnum
				pheader.Fullbright[i][j&3] = fb_texnum

				pskintype = pskintype[s:]
			}

			for k := j; j < 4; j++ {
				pheader.Tex[i][j&3] = pheader.Tex[i][j-k]
				pheader.Fullbright[i][j&3] = pheader.Fullbright[i][j-k]
			}
		}
	}

	return pskintype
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

	pinmodel := buffer

	version := int(leLong(pinmodel[4:]))

	if version != aliasVersion {
		qerr.Errorf("Mod_LoadAliasModel: %s has wrong version number (%d should be %d)\n", m.Name, version, aliasVersion)
		return
	}

	numframes := int(leLong(pinmodel[68:]))
	if numframes < 1 || numframes > 65535 {
		qerr.Errorf("Mod_LoadAliasModel: Invalid number of alias frames")
	}

	// allocate space for a working header, plus all the data except the frames, skin and group info
	pheader := &Alias{Frames: make([]AliasFrame, numframes)}

	m.Flags = int(leLong(pinmodel[76:]))

	// endian-adjust and copy the data, starting with the alias model header
	pheader.boundingRadius = leFloat(pinmodel[32:])
	pheader.NumSkins = int(leLong(pinmodel[48:]))
	pheader.skinWidth = int(leLong(pinmodel[52:]))
	pheader.skinHeight = int(leLong(pinmodel[56:]))

	if pheader.skinHeight > maxSkinHeight {
		qerr.Errorf("Mod_LoadAliasModel: model %s has a skin taller than %d", m.Name, maxSkinHeight)
	}

	pheader.NumVerts = int(leLong(pinmodel[60:]))

	if pheader.NumVerts <= 0 {
		qerr.Errorf("Mod_LoadAliasModel: model %s has no vertices", m.Name)
	}

	if pheader.NumVerts > maxAliasVerts {
		qerr.Errorf("Mod_LoadAliasModel: model %s has too many vertices", m.Name)
	}

	pheader.NumTris = int(leLong(pinmodel[64:]))

	if pheader.NumTris <= 0 {
		qerr.Errorf("Mod_LoadAliasModel: model %s has no triangles", m.Name)
	}

	pheader.NumFrames = numframes

	pheader.size = float32(float64(leFloat(pinmodel[80:])) * aliasBaseSizeRatio)
	m.sync = syncType(leLong(pinmodel[72:]))
	m.NumFrames = pheader.NumFrames

	for i := 0; i < 3; i++ {
		pheader.Scale[i] = leFloat(pinmodel[8+i*4:])
		pheader.ScaleOrigin[i] = leFloat(pinmodel[20+i*4:])
		pheader.eyePosition[i] = leFloat(pinmodel[36+i*4:])
	}

	// load the skins
	pskintype := pinmodel[aliasHeaderSize:]
	pskintype = m.loadSkins(pheader, pheader.NumSkins, pskintype)

	// load base s and t vertices
	pinstverts := pskintype

	for i := 0; i < pheader.NumVerts; i++ {
		b := pinstverts[i*stVertSize:]
		stVerts[i].onSeam = int(leLong(b))
		stVerts[i].s = int(leLong(b[4:]))
		stVerts[i].t = int(leLong(b[8:]))
	}

	// load triangle lists
	pintriangles := pinstverts[pheader.NumVerts*stVertSize:]

	for i := 0; i < pheader.NumTris; i++ {
		b := pintriangles[i*triangleSize:]
		triangles[i].facesFront = int(leLong(b))

		for j := 0; j < 3; j++ {
			triangles[i].vertIndex[j] = int(leLong(b[4+j*4:]))
		}
	}

	// load the frames
	poseNum = 0
	pframetype := pintriangles[pheader.NumTris*triangleSize:]

	m.Mins = qmath.Vec3{255, 255, 255}
	m.Maxs = qmath.Vec3{0, 0, 0}

	for i := 0; i < numframes; i++ {
		frametype := leLong(pframetype)

		if frametype == aliasSingle {
			pframetype = pheader.loadFrame(pframetype[4:], &pheader.Frames[i])
		} else {
			pframetype = pheader.loadFrameGroup(pframetype[4:], &pheader.Frames[i])
		}

		for j := 0; j < 3; j++ {
			m.Mins[j] = min(m.Mins[j], pheader.Frames[i].BBoxMin[j])
			m.Maxs[j] = max(m.Maxs[j], pheader.Frames[i].BBoxMax[j])
		}
	}

	m.Radius = radiusFromBounds(m.Mins, m.Maxs)

	pheader.NumPoses = poseNum

	m.Type = TypeAlias

	// build the draw lists
	pheader.buildMesh()

	m.alias = pheader
}
