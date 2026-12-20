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
	"github.com/classicq/classicq/internal/qtext"
)

// The sprite file: its version, the ways a sprite faces the viewer and the
// sizes of its records.
const (
	spriteVersion = 1

	SpriteVPParallelUpright  = 0
	SpriteFacingUpright      = 1
	SpriteVPParallel         = 2
	SpriteOriented           = 3
	SpriteVPParallelOriented = 4

	spriteHeaderSize   = 36
	spriteFrameSize    = 16
	spriteGroupSize    = 4
	spriteIntervalSize = 4
)

// SpriteFrameType tells a single frame from a group.
type SpriteFrameType int

// The frame types.
const (
	SpriteFrameSingle SpriteFrameType = iota
	SpriteFrameGroup
)

// SpriteFrame is one picture of a sprite.
type SpriteFrame struct {
	width       int
	height      int
	Up, Down    float32
	Left, Right float32
	Tex         int
}

// SpriteGroup is a sequence of frames played at intervals.
type SpriteGroup struct {
	NumFrames int
	Intervals []float32
	Frames    []*SpriteFrame
}

// SpriteFrameDesc is a frame of a sprite: Frame or Group is set, by Type.
type SpriteFrameDesc struct {
	Type  SpriteFrameType
	Frame *SpriteFrame
	Group *SpriteGroup
}

// Sprite is what a sprite has past the common Model fields.
type Sprite struct {
	Type       int
	maxWidth   int
	maxHeight  int
	NumFrames  int
	beamLength float32 // remove?
	Frames     []SpriteFrameDesc
}

func (m *Model) loadSpriteFrame(pin []byte, ppframe **SpriteFrame, framenum int) []byte {
	var origin [2]int

	basename := qtext.TruncateStripExt(qtext.FileName(m.Name), 64)

	width := int(leLong(pin[8:]))
	height := int(leLong(pin[12:]))
	size := width * height

	pspriteframe := &SpriteFrame{}

	*ppframe = pspriteframe

	pspriteframe.width = width
	pspriteframe.height = height
	origin[0] = int(leLong(pin))
	origin[1] = int(leLong(pin[4:]))

	pspriteframe.Up = float32(origin[1])
	pspriteframe.Down = float32(origin[1] - height)
	pspriteframe.Left = float32(origin[0])
	pspriteframe.Right = float32(width + origin[0])

	identifier := qtext.Truncate(fmt.Sprintf("sprites/%s_%d", basename, framenum), 64)
	pspriteframe.Tex = host.LoadSpriteFrame(m, identifier, width, height, pin[spriteFrameSize:spriteFrameSize+size])

	return pin[spriteFrameSize+size:]
}

func (m *Model) loadSpriteGroup(pin []byte, pgroup **SpriteGroup, framenum int) []byte {
	numframes := int(leLong(pin))
	if numframes < 1 || numframes >= 65536 {
		qerr.Errorf("Invalid number of sprite frames")
	}

	pspritegroup := &SpriteGroup{Frames: make([]*SpriteFrame, numframes)}

	pspritegroup.NumFrames = numframes

	*pgroup = pspritegroup

	pin_intervals := pin[spriteGroupSize:]

	poutintervals := make([]float32, numframes)

	pspritegroup.Intervals = poutintervals

	for i := 0; i < numframes; i++ {
		poutintervals[i] = leFloat(pin_intervals[i*spriteIntervalSize:])
		if poutintervals[i] <= 0.0 {
			qerr.Errorf("Mod_LoadSpriteGroup: interval <= 0")
		}
	}

	ptemp := pin_intervals[numframes*spriteIntervalSize:]

	for i := 0; i < numframes; i++ {
		ptemp = m.loadSpriteFrame(ptemp, &pspritegroup.Frames[i], framenum*100+i)
	}

	return ptemp
}

func (m *Model) loadSprite(buffer []byte) {
	pin := buffer

	version := int(leLong(pin[4:]))

	if version != spriteVersion {
		qerr.Errorf("Mod_LoadSpriteModel: %s has wrong version number (%d should be %d)", m.Name, version, spriteVersion)
		return
	}

	numframes := int(leLong(pin[24:]))

	psprite := &Sprite{}
	if numframes >= 1 {
		psprite.Frames = make([]SpriteFrameDesc, numframes)
	}

	m.sprite = psprite

	psprite.Type = int(leLong(pin[8:]))
	psprite.maxWidth = int(leLong(pin[16:]))
	psprite.maxHeight = int(leLong(pin[20:]))
	psprite.beamLength = leFloat(pin[28:])
	m.sync = syncType(leLong(pin[32:]))
	psprite.NumFrames = numframes

	m.Mins[0] = float32(-psprite.maxWidth / 2)
	m.Mins[1] = m.Mins[0]
	m.Maxs[0] = float32(psprite.maxWidth / 2)
	m.Maxs[1] = m.Maxs[0]
	m.Mins[2] = float32(-psprite.maxHeight / 2)
	m.Maxs[2] = float32(psprite.maxHeight / 2)

	// load the frames
	if numframes < 1 {
		qerr.Errorf("Mod_LoadSpriteModel: Invalid # of frames: %d\n", numframes)
	}

	m.NumFrames = numframes

	pframetype := pin[spriteHeaderSize:]

	for i := 0; i < numframes; i++ {
		frametype := SpriteFrameType(leLong(pframetype))
		psprite.Frames[i].Type = frametype

		if frametype == SpriteFrameSingle {
			pframetype = m.loadSpriteFrame(pframetype[4:], &psprite.Frames[i].Frame, i)
		} else {
			pframetype = m.loadSpriteGroup(pframetype[4:], &psprite.Frames[i].Group, i)
		}
	}

	m.Type = TypeSprite
}
