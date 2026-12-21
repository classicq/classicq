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

package protocol

import (
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/sys"
)

// EntityState is what the server sends about one entity in an update.
type EntityState struct {
	Number     int // edict index
	Flags      int // nolerp, etc
	Origin     qmath.Vec3
	Angles     qmath.Vec3
	ModelIndex int
	Frame      int
	Colormap   int
	SkinNum    int
	Effects    int
}

// Entities in one update: MaxPacketEntities from a server, more in an MVD demo.
const (
	MaxMVDPacketEntities = 300
	MaxPacketEntities    = 64
)

// PacketEntities is the entity list of one update, sorted by entity number.
type PacketEntities struct {
	Count    int
	Entities [MaxMVDPacketEntities]EntityState
}

// Fields present in a delta coded entity. The first 16 bits of the entity
// hold 9 bits of its number and the upper 7 of these flags.
const (
	UOrigin1  = 1 << 9
	UOrigin2  = 1 << 10
	UOrigin3  = 1 << 11
	UAngle2   = 1 << 12
	UFrame    = 1 << 13
	URemove   = 1 << 14 // REMOVE this entity, don't add it
	UMoreBits = 1 << 15

	// if MOREBITS is set, these additional flags are read in next
	UAngle1   = 1 << 0
	UAngle3   = 1 << 1
	UModel    = 1 << 2
	UColormap = 1 << 3
	USkin     = 1 << 4
	UEffects  = 1 << 5
	USolid    = 1 << 6 // the entity should be solid for prediction
)

// More entity fields, from the FTE extensions.
const (
	FTEUEvenMore = 1 << 7

	FTEU2Scale      = 1 << 0
	FTEU2Trans      = 1 << 1
	FTEU2Fatness    = 1 << 2
	FTEU2ModelDbl   = 1 << 3
	FTEU2Unused1    = 1 << 4
	FTEU2EntityDbl  = 1 << 5
	FTEU2EntityDbl2 = 1 << 6
	FTEU2YetMore    = 1 << 7
	FTEU2DrawFlags  = 1 << 8
	FTEU2AbsLight   = 1 << 9
	FTEU2ColourMod  = 1 << 10
	FTEU2DPFlags    = 1 << 11
	FTEU2TagInfo    = 1 << 12
	FTEU2Light      = 1 << 13
	FTEU2Effect16   = 1 << 14
	FTEU2FarMore    = 1 << 15
)

// WriteDeltaEntity appends the fields of to that differ in from, the same
// entity in an earlier update or its baseline. With force the entity is
// written even if nothing changed. ext is the FTEX bits of the connection
// the update is for: they widen the coordinates and make room for entity
// and model numbers past the stock limits.
func (b *Buffer) WriteDeltaEntity(from, to *EntityState, force bool, ext uint32) {
	if to.Number <= 0 && to.Number >= 512 {
		sys.Fatalf("MSG_WriteDeltaEntity: Number out of range")
	}

	// send an update
	bits := 0
	more := 0

	for i := 0; i < 3; i++ {
		miss := to.Origin[i] - from.Origin[i]
		if float64(miss) < -0.1 || float64(miss) > 0.1 {
			bits |= UOrigin1 << i
		}
	}

	if to.Angles[0] != from.Angles[0] {
		bits |= UAngle1
	}
	if to.Angles[1] != from.Angles[1] {
		bits |= UAngle2
	}
	if to.Angles[2] != from.Angles[2] {
		bits |= UAngle3
	}

	if to.Colormap != from.Colormap {
		bits |= UColormap
	}
	if to.SkinNum != from.SkinNum {
		bits |= USkin
	}
	if to.Frame != from.Frame {
		bits |= UFrame
	}
	if to.Effects != from.Effects {
		bits |= UEffects
	}
	if to.ModelIndex != from.ModelIndex {
		if to.ModelIndex > 255 && ext&FTEXModelDouble != 0 {
			more |= FTEU2ModelDbl
		} else {
			bits |= UModel
		}
	}
	if to.Number&512 != 0 && ext&FTEXEntityDbl != 0 {
		more |= FTEU2EntityDbl
	}
	if to.Number&1024 != 0 && ext&FTEXEntityDbl2 != 0 {
		more |= FTEU2EntityDbl2
	}
	if more != 0 {
		bits |= FTEUEvenMore
	}

	if bits&511 != 0 {
		bits |= UMoreBits
	}

	if to.Flags&USolid != 0 {
		bits |= USolid
	}

	// write the message
	if bits == 0 && !force {
		return // nothing to send!
	}

	number := to.Number
	if more != 0 {
		// what is above 511 travels in the extension bits
		number &= 511
	}
	b.WriteInt16(number | (bits &^ 511))

	if bits&UMoreBits != 0 {
		b.WriteUint8(bits & 255)
	}
	if more != 0 {
		b.WriteUint8(more)
	}
	if bits&UModel != 0 {
		b.WriteUint8(to.ModelIndex)
	} else if more&FTEU2ModelDbl != 0 {
		b.WriteInt16(to.ModelIndex)
	}
	if bits&UFrame != 0 {
		b.WriteUint8(to.Frame)
	}
	if bits&UColormap != 0 {
		b.WriteUint8(to.Colormap)
	}
	if bits&USkin != 0 {
		b.WriteUint8(to.SkinNum)
	}
	if bits&UEffects != 0 {
		b.WriteUint8(to.Effects)
	}
	if bits&UOrigin1 != 0 {
		b.writeEntityCoord(to.Origin[0], ext)
	}
	if bits&UAngle1 != 0 {
		b.writeEntityAngle(to.Angles[0], ext)
	}
	if bits&UOrigin2 != 0 {
		b.writeEntityCoord(to.Origin[1], ext)
	}
	if bits&UAngle2 != 0 {
		b.writeEntityAngle(to.Angles[1], ext)
	}
	if bits&UOrigin3 != 0 {
		b.writeEntityCoord(to.Origin[2], ext)
	}
	if bits&UAngle3 != 0 {
		b.writeEntityAngle(to.Angles[2], ext)
	}
}

func (b *Buffer) writeEntityCoord(f float32, ext uint32) {
	if ext&FTEXFloatCoords != 0 {
		b.WriteFloat32(f)
	} else {
		b.WriteCoord(f)
	}
}

// Angles go out wide together with the coordinates.
func (b *Buffer) writeEntityAngle(f float32, ext uint32) {
	if ext&FTEXFloatCoords != 0 {
		b.WriteAngle16(f)
	} else {
		b.WriteAngle(f)
	}
}

// WritePacketEntities appends an entity update: to coded against from, the
// update numbered deltaSequence, or against the baselines when from is nil.
func (b *Buffer) WritePacketEntities(from *PacketEntities, deltaSequence int, to *PacketEntities, baseline func(number int) *EntityState) {
	var oldMax int

	// this is the frame that we are going to delta update from
	if from != nil {
		oldMax = from.Count
		b.WriteUint8(SvcDeltaPacketEntities)
		b.WriteUint8(deltaSequence)
	} else {
		oldMax = 0 // no delta update
		b.WriteUint8(SvcPacketEntities)
	}

	newIndex := 0
	oldIndex := 0
	for newIndex < to.Count || oldIndex < oldMax {
		newNum := 9999
		if newIndex < to.Count {
			newNum = to.Entities[newIndex].Number
		}
		oldNum := 9999
		if oldIndex < oldMax {
			oldNum = from.Entities[oldIndex].Number
		}

		if newNum == oldNum {
			// delta update from old position
			b.WriteDeltaEntity(&from.Entities[oldIndex], &to.Entities[newIndex], false, 0)
			oldIndex++
			newIndex++
			continue
		}

		if newNum < oldNum {
			// this is a new entity, send it from the baseline
			b.WriteDeltaEntity(baseline(newNum), &to.Entities[newIndex], true, 0)
			newIndex++
			continue
		}

		if newNum > oldNum {
			// the old entity isn't present in the new message
			b.WriteInt16(oldNum | URemove)
			oldIndex++
			continue
		}
	}

	b.WriteInt16(0) // end of packetentities
}
