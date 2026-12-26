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
	"fmt"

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

func (m *Model) loadSpriteFrame(data []byte, dst **SpriteFrame, frameNum int) []byte {
	var origin [2]int

	baseName := qtext.TruncateStripExt(qtext.FileName(m.Name), 64)

	width := int(leLong(data[8:]))
	height := int(leLong(data[12:]))
	size := width * height

	frame := &SpriteFrame{}

	*dst = frame

	frame.width = width
	frame.height = height
	origin[0] = int(leLong(data))
	origin[1] = int(leLong(data[4:]))

	frame.Up = float32(origin[1])
	frame.Down = float32(origin[1] - height)
	frame.Left = float32(origin[0])
	frame.Right = float32(width + origin[0])

	identifier := qtext.Truncate(fmt.Sprintf("sprites/%s_%d", baseName, frameNum), 64)
	frame.Tex = host.LoadSpriteFrame(m, identifier, width, height, data[spriteFrameSize:spriteFrameSize+size])

	return data[spriteFrameSize+size:]
}

func (m *Model) loadSpriteGroup(data []byte, dst **SpriteGroup, frameNum int) ([]byte, error) {
	numFrames := int(leLong(data))
	if numFrames < 1 || numFrames >= 65536 {
		return nil, fmt.Errorf("bad frame count %d in a group", numFrames)
	}

	group := &SpriteGroup{Frames: make([]*SpriteFrame, numFrames)}

	group.NumFrames = numFrames

	*dst = group

	intervals := data[spriteGroupSize:]

	out := make([]float32, numFrames)

	group.Intervals = out

	for i := range numFrames {
		out[i] = leFloat(intervals[i*spriteIntervalSize:])
		if out[i] <= 0.0 {
			return nil, errors.New("bad interval in a frame group")
		}
	}

	rest := intervals[numFrames*spriteIntervalSize:]

	for i := range numFrames {
		rest = m.loadSpriteFrame(rest, &group.Frames[i], frameNum*100+i)
	}

	return rest, nil
}

func (m *Model) loadSprite(buffer []byte) error {
	data := buffer

	version := int(leLong(data[4:]))

	if version != spriteVersion {
		return fmt.Errorf("sprite version %d, want %d", version, spriteVersion)
	}

	numFrames := int(leLong(data[24:]))

	sprite := &Sprite{}
	if numFrames >= 1 {
		sprite.Frames = make([]SpriteFrameDesc, numFrames)
	}

	m.sprite = sprite

	sprite.Type = int(leLong(data[8:]))
	sprite.maxWidth = int(leLong(data[16:]))
	sprite.maxHeight = int(leLong(data[20:]))
	sprite.beamLength = leFloat(data[28:])
	m.sync = syncType(leLong(data[32:]))
	sprite.NumFrames = numFrames

	m.Mins[0] = float32(-sprite.maxWidth / 2)
	m.Mins[1] = m.Mins[0]
	m.Maxs[0] = float32(sprite.maxWidth / 2)
	m.Maxs[1] = m.Maxs[0]
	m.Mins[2] = float32(-sprite.maxHeight / 2)
	m.Maxs[2] = float32(sprite.maxHeight / 2)

	// load the frames
	if numFrames < 1 {
		return fmt.Errorf("bad frame count %d", numFrames)
	}

	m.NumFrames = numFrames

	frameData := data[spriteHeaderSize:]

	for i := range numFrames {
		frameType := SpriteFrameType(leLong(frameData))
		sprite.Frames[i].Type = frameType

		if frameType == SpriteFrameSingle {
			frameData = m.loadSpriteFrame(frameData[4:], &sprite.Frames[i].Frame, i)
		} else {
			var err error
			frameData, err = m.loadSpriteGroup(frameData[4:], &sprite.Frames[i].Group, i)
			if err != nil {
				return err
			}
		}
	}

	m.Type = TypeSprite

	return nil
}
