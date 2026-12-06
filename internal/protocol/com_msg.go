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
	"encoding/binary"
	"math"

	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/sys"
)

/********************************** WRITING **********************************/

func (b *Buffer) WriteInt8(c int) {
	p := b.space(1)
	p[0] = byte(c)
}

func (b *Buffer) WriteUint8(c int) {
	p := b.space(1)
	p[0] = byte(c)
}

func (b *Buffer) WriteInt16(c int) {
	p := b.space(2)
	p[0] = byte(c & 0xff)
	p[1] = byte(c >> 8)
}

func (b *Buffer) WriteInt32(c int) {
	p := b.space(4)
	p[0] = byte(c & 0xff)
	p[1] = byte((c >> 8) & 0xff)
	p[2] = byte((c >> 16) & 0xff)
	p[3] = byte(c >> 24)
}

func (b *Buffer) WriteFloat32(f float32) {
	binary.LittleEndian.PutUint32(b.space(4), math.Float32bits(f))
}

func (b *Buffer) WriteString(s string) {
	p := b.space(len(s) + 1)
	copy(p, s)
	p[len(s)] = 0
}

func (b *Buffer) WriteCoord(f float32) {
	b.WriteInt16(int(f * 8))
}

func (b *Buffer) WriteAngle(f float32) {
	b.WriteUint8(qmath.Rint(float64(f)*256.0/360.0) & 255)
}

func (b *Buffer) WriteAngle16(f float32) {
	b.WriteInt16(qmath.Rint(float64(f)*65536.0/360.0) & 65535)
}

func (b *Buffer) WriteDeltaUserCmd(from, cmd *UserCmd) {
	// send the movement message
	bits := 0
	if cmd.Angles[0] != from.Angles[0] {
		bits |= CMAngle1
	}
	if cmd.Angles[1] != from.Angles[1] {
		bits |= CMAngle2
	}
	if cmd.Angles[2] != from.Angles[2] {
		bits |= CMAngle3
	}
	if cmd.ForwardMove != from.ForwardMove {
		bits |= CMForward
	}
	if cmd.SideMove != from.SideMove {
		bits |= CMSide
	}
	if cmd.UpMove != from.UpMove {
		bits |= CMUp
	}
	if cmd.Buttons != from.Buttons {
		bits |= CMButtons
	}
	if cmd.Impulse != from.Impulse {
		bits |= CMImpulse
	}

	b.WriteUint8(bits)

	if bits&CMAngle1 != 0 {
		b.WriteAngle16(cmd.Angles[0])
	}
	if bits&CMAngle2 != 0 {
		b.WriteAngle16(cmd.Angles[1])
	}
	if bits&CMAngle3 != 0 {
		b.WriteAngle16(cmd.Angles[2])
	}

	if bits&CMForward != 0 {
		b.WriteInt16(int(cmd.ForwardMove))
	}
	if bits&CMSide != 0 {
		b.WriteInt16(int(cmd.SideMove))
	}
	if bits&CMUp != 0 {
		b.WriteInt16(int(cmd.UpMove))
	}

	if bits&CMButtons != 0 {
		b.WriteUint8(int(cmd.Buttons))
	}
	if bits&CMImpulse != 0 {
		b.WriteUint8(int(cmd.Impulse))
	}
	b.WriteUint8(int(cmd.Msec))
}

// Writes part of a packetentities message.
// Can delta from either a baseline or a previous packet_entity
func (b *Buffer) WriteDeltaEntity(from, to *EntityState, force bool) {
	if to.Number <= 0 && to.Number >= 512 {
		sys.Fatalf("MSG_WriteDeltaEntity: Number out of range")
	}

	// send an update
	bits := 0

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
		bits |= UModel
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

	i := to.Number | (bits &^ 511)
	b.WriteInt16(i)

	if bits&UMoreBits != 0 {
		b.WriteUint8(bits & 255)
	}
	if bits&UModel != 0 {
		b.WriteUint8(to.ModelIndex)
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
		b.WriteCoord(to.Origin[0])
	}
	if bits&UAngle1 != 0 {
		b.WriteAngle(to.Angles[0])
	}
	if bits&UOrigin2 != 0 {
		b.WriteCoord(to.Origin[1])
	}
	if bits&UAngle2 != 0 {
		b.WriteAngle(to.Angles[1])
	}
	if bits&UOrigin3 != 0 {
		b.WriteCoord(to.Origin[2])
	}
	if bits&UAngle3 != 0 {
		b.WriteAngle(to.Angles[2])
	}
}

// Writes a delta update of a packet_entities_t to the message.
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
			b.WriteDeltaEntity(&from.Entities[oldIndex], &to.Entities[newIndex], false)
			oldIndex++
			newIndex++
			continue
		}

		if newNum < oldNum {
			// this is a new entity, send it from the baseline
			b.WriteDeltaEntity(baseline(newNum), &to.Entities[newIndex], true)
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

/********************************** READING **********************************/

func (b *Buffer) BeginReading() {
	b.ReadPos = 0
	b.BadRead = false
}

func (b *Buffer) ReadBytes(dst []byte) bool {
	size := len(dst)
	if b.ReadPos+size <= b.Size {
		copy(dst, b.Data[b.ReadPos:])
		b.ReadPos += size
		return true
	}
	return false
}

// returns -1 and sets msg_badread if no more characters are available
func (b *Buffer) ReadInt8() int {
	if b.ReadPos+1 > b.Size {
		b.BadRead = true
		return -1
	}

	c := int(int8(b.Data[b.ReadPos]))
	b.ReadPos++

	return c
}

func (b *Buffer) ReadUint8() int {
	if b.ReadPos+1 > b.Size {
		b.BadRead = true
		return -1
	}

	c := int(b.Data[b.ReadPos])
	b.ReadPos++

	return c
}

func (b *Buffer) ReadInt16() int {
	if b.ReadPos+2 > b.Size {
		b.BadRead = true
		return -1
	}

	c := int(int16(binary.LittleEndian.Uint16(b.Data[b.ReadPos:])))
	b.ReadPos += 2

	return c
}

func (b *Buffer) ReadInt32() int {
	if b.ReadPos+4 > b.Size {
		b.BadRead = true
		return -1
	}

	c := int(int32(binary.LittleEndian.Uint32(b.Data[b.ReadPos:])))
	b.ReadPos += 4

	return c
}

// C does not check the size here and reads whatever follows in the buffer.
func (b *Buffer) ReadFloat32() float32 {
	var raw [4]byte
	for i := range raw {
		if b.ReadPos+i < len(b.Data) {
			raw[i] = b.Data[b.ReadPos+i]
		}
	}
	b.ReadPos += 4
	return math.Float32frombits(binary.LittleEndian.Uint32(raw[:]))
}

func (b *Buffer) ReadString() string {
	str := make([]byte, 0, 64)
	for len(str) < 2048-1 {
		c := b.ReadUint8()
		if c == -1 || c == 0 { // msg_badread or end of string
			break
		}
		str = append(str, byte(c))
	}
	return string(str)
}

func (b *Buffer) ReadLine() string {
	str := make([]byte, 0, 64)
	for len(str) < 2048-1 {
		c := b.ReadUint8()
		if c == 255 {
			continue
		}
		if c == -1 || c == 0 || c == '\n' {
			break
		}
		str = append(str, byte(c))
	}
	return string(str)
}

func (b *Buffer) ReadAngle16() float32 {
	return float32(float64(b.ReadInt16()) * (360.0 / 65536))
}

const cmMsec = 1 << 7 // same as CM_ANGLE2

func (b *Buffer) ReadDeltaUserCmd(from, move *UserCmd, version int) {
	*move = *from

	bits := b.ReadUint8()

	if version == 26 {
		// read current angles
		if bits&CMAngle1 != 0 {
			move.Angles[0] = b.ReadAngle16()
		}
		move.Angles[1] = b.ReadAngle16() // always sent
		if bits&CMAngle3 != 0 {
			move.Angles[2] = b.ReadAngle16()
		}

		// read movement
		if bits&CMForward != 0 {
			move.ForwardMove = int16(b.ReadInt8() << 3)
		}
		if bits&CMSide != 0 {
			move.SideMove = int16(b.ReadInt8() << 3)
		}
		if bits&CMUp != 0 {
			move.UpMove = int16(b.ReadInt8() << 3)
		}
	} else {
		// read current angles
		if bits&CMAngle1 != 0 {
			move.Angles[0] = b.ReadAngle16()
		}
		if bits&CMAngle2 != 0 {
			move.Angles[1] = b.ReadAngle16()
		}
		if bits&CMAngle3 != 0 {
			move.Angles[2] = b.ReadAngle16()
		}

		// read movement
		if bits&CMForward != 0 {
			move.ForwardMove = int16(b.ReadInt16())
		}
		if bits&CMSide != 0 {
			move.SideMove = int16(b.ReadInt16())
		}
		if bits&CMUp != 0 {
			move.UpMove = int16(b.ReadInt16())
		}
	}

	// read buttons
	if bits&CMButtons != 0 {
		move.Buttons = byte(b.ReadUint8())
	}
	if bits&CMImpulse != 0 {
		move.Impulse = byte(b.ReadUint8())
	}

	// read time to run command
	if version == 26 {
		if bits&cmMsec != 0 {
			move.Msec = byte(b.ReadUint8())
		}
	} else {
		move.Msec = byte(b.ReadUint8()) // always sent
	}
}
