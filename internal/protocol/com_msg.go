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

func MSG_WriteChar(sb *Sizebuf_t, c int) {
	buf := SZ_GetSpace(sb, 1)
	buf[0] = byte(c)
}

func MSG_WriteByte(sb *Sizebuf_t, c int) {
	buf := SZ_GetSpace(sb, 1)
	buf[0] = byte(c)
}

func MSG_WriteShort(sb *Sizebuf_t, c int) {
	buf := SZ_GetSpace(sb, 2)
	buf[0] = byte(c & 0xff)
	buf[1] = byte(c >> 8)
}

func MSG_WriteLong(sb *Sizebuf_t, c int) {
	buf := SZ_GetSpace(sb, 4)
	buf[0] = byte(c & 0xff)
	buf[1] = byte((c >> 8) & 0xff)
	buf[2] = byte((c >> 16) & 0xff)
	buf[3] = byte(c >> 24)
}

func MSG_WriteFloat(sb *Sizebuf_t, f float32) {
	binary.LittleEndian.PutUint32(SZ_GetSpace(sb, 4), math.Float32bits(f))
}

func MSG_WriteString(sb *Sizebuf_t, s string) {
	buf := SZ_GetSpace(sb, len(s)+1)
	copy(buf, s)
	buf[len(s)] = 0
}

func MSG_WriteCoord(sb *Sizebuf_t, f float32) {
	MSG_WriteShort(sb, int(f*8))
}

func MSG_WriteAngle(sb *Sizebuf_t, f float32) {
	MSG_WriteByte(sb, qmath.Rint(float64(f)*256.0/360.0)&255)
}

func MSG_WriteAngle16(sb *Sizebuf_t, f float32) {
	MSG_WriteShort(sb, qmath.Rint(float64(f)*65536.0/360.0)&65535)
}

func MSG_WriteDeltaUsercmd(buf *Sizebuf_t, from, cmd *Usercmd_t) {
	// send the movement message
	bits := 0
	if cmd.Angles[0] != from.Angles[0] {
		bits |= CM_ANGLE1
	}
	if cmd.Angles[1] != from.Angles[1] {
		bits |= CM_ANGLE2
	}
	if cmd.Angles[2] != from.Angles[2] {
		bits |= CM_ANGLE3
	}
	if cmd.Forwardmove != from.Forwardmove {
		bits |= CM_FORWARD
	}
	if cmd.Sidemove != from.Sidemove {
		bits |= CM_SIDE
	}
	if cmd.Upmove != from.Upmove {
		bits |= CM_UP
	}
	if cmd.Buttons != from.Buttons {
		bits |= CM_BUTTONS
	}
	if cmd.Impulse != from.Impulse {
		bits |= CM_IMPULSE
	}

	MSG_WriteByte(buf, bits)

	if bits&CM_ANGLE1 != 0 {
		MSG_WriteAngle16(buf, cmd.Angles[0])
	}
	if bits&CM_ANGLE2 != 0 {
		MSG_WriteAngle16(buf, cmd.Angles[1])
	}
	if bits&CM_ANGLE3 != 0 {
		MSG_WriteAngle16(buf, cmd.Angles[2])
	}

	if bits&CM_FORWARD != 0 {
		MSG_WriteShort(buf, int(cmd.Forwardmove))
	}
	if bits&CM_SIDE != 0 {
		MSG_WriteShort(buf, int(cmd.Sidemove))
	}
	if bits&CM_UP != 0 {
		MSG_WriteShort(buf, int(cmd.Upmove))
	}

	if bits&CM_BUTTONS != 0 {
		MSG_WriteByte(buf, int(cmd.Buttons))
	}
	if bits&CM_IMPULSE != 0 {
		MSG_WriteByte(buf, int(cmd.Impulse))
	}
	MSG_WriteByte(buf, int(cmd.Msec))
}

// Writes part of a packetentities message.
// Can delta from either a baseline or a previous packet_entity
func MSG_WriteDeltaEntity(from, to *Entity_state_t, msg *Sizebuf_t, force bool) {
	if to.Number <= 0 && to.Number >= 512 {
		sys.Fatalf("MSG_WriteDeltaEntity: Number out of range")
	}

	// send an update
	bits := 0

	for i := 0; i < 3; i++ {
		miss := to.Origin[i] - from.Origin[i]
		if float64(miss) < -0.1 || float64(miss) > 0.1 {
			bits |= U_ORIGIN1 << i
		}
	}

	if to.Angles[0] != from.Angles[0] {
		bits |= U_ANGLE1
	}
	if to.Angles[1] != from.Angles[1] {
		bits |= U_ANGLE2
	}
	if to.Angles[2] != from.Angles[2] {
		bits |= U_ANGLE3
	}

	if to.Colormap != from.Colormap {
		bits |= U_COLORMAP
	}
	if to.Skinnum != from.Skinnum {
		bits |= U_SKIN
	}
	if to.Frame != from.Frame {
		bits |= U_FRAME
	}
	if to.Effects != from.Effects {
		bits |= U_EFFECTS
	}
	if to.Modelindex != from.Modelindex {
		bits |= U_MODEL
	}

	if bits&511 != 0 {
		bits |= U_MOREBITS
	}

	if to.Flags&U_SOLID != 0 {
		bits |= U_SOLID
	}

	// write the message
	if bits == 0 && !force {
		return // nothing to send!
	}

	i := to.Number | (bits &^ 511)
	MSG_WriteShort(msg, i)

	if bits&U_MOREBITS != 0 {
		MSG_WriteByte(msg, bits&255)
	}
	if bits&U_MODEL != 0 {
		MSG_WriteByte(msg, to.Modelindex)
	}
	if bits&U_FRAME != 0 {
		MSG_WriteByte(msg, to.Frame)
	}
	if bits&U_COLORMAP != 0 {
		MSG_WriteByte(msg, to.Colormap)
	}
	if bits&U_SKIN != 0 {
		MSG_WriteByte(msg, to.Skinnum)
	}
	if bits&U_EFFECTS != 0 {
		MSG_WriteByte(msg, to.Effects)
	}
	if bits&U_ORIGIN1 != 0 {
		MSG_WriteCoord(msg, to.Origin[0])
	}
	if bits&U_ANGLE1 != 0 {
		MSG_WriteAngle(msg, to.Angles[0])
	}
	if bits&U_ORIGIN2 != 0 {
		MSG_WriteCoord(msg, to.Origin[1])
	}
	if bits&U_ANGLE2 != 0 {
		MSG_WriteAngle(msg, to.Angles[1])
	}
	if bits&U_ORIGIN3 != 0 {
		MSG_WriteCoord(msg, to.Origin[2])
	}
	if bits&U_ANGLE3 != 0 {
		MSG_WriteAngle(msg, to.Angles[2])
	}
}

// Writes a delta update of a packet_entities_t to the message.
func MSG_EmitPacketEntities(from *Packet_entities_t, delta_sequence int, to *Packet_entities_t, msg *Sizebuf_t,
	GetBaseline func(number int) *Entity_state_t) {
	var oldmax int

	// this is the frame that we are going to delta update from
	if from != nil {
		oldmax = from.Num_entities
		MSG_WriteByte(msg, Svc_deltapacketentities)
		MSG_WriteByte(msg, delta_sequence)
	} else {
		oldmax = 0 // no delta update
		MSG_WriteByte(msg, Svc_packetentities)
	}

	newindex := 0
	oldindex := 0
	for newindex < to.Num_entities || oldindex < oldmax {
		newnum := 9999
		if newindex < to.Num_entities {
			newnum = to.Entities[newindex].Number
		}
		oldnum := 9999
		if oldindex < oldmax {
			oldnum = from.Entities[oldindex].Number
		}

		if newnum == oldnum {
			// delta update from old position
			MSG_WriteDeltaEntity(&from.Entities[oldindex], &to.Entities[newindex], msg, false)
			oldindex++
			newindex++
			continue
		}

		if newnum < oldnum {
			// this is a new entity, send it from the baseline
			MSG_WriteDeltaEntity(GetBaseline(newnum), &to.Entities[newindex], msg, true)
			newindex++
			continue
		}

		if newnum > oldnum {
			// the old entity isn't present in the new message
			MSG_WriteShort(msg, oldnum|U_REMOVE)
			oldindex++
			continue
		}
	}

	MSG_WriteShort(msg, 0) // end of packetentities
}

/********************************** READING **********************************/

var Msg_readcount int
var Msg_badread bool // set if a read goes beyond end of message
var msg_message *Sizebuf_t

func MSG_BeginReading(message *Sizebuf_t) {
	Msg_readcount = 0
	Msg_badread = false
	msg_message = message
}

func MSG_GetReadCount() int {
	return Msg_readcount
}

func MSG_ReadData(destination []byte) bool {
	size := len(destination)
	if Msg_readcount+size <= msg_message.Cursize {
		copy(destination, msg_message.Data[Msg_readcount:])
		Msg_readcount += size
		return true
	}
	return false
}

// returns -1 and sets msg_badread if no more characters are available
func MSG_ReadChar() int {
	if Msg_readcount+1 > msg_message.Cursize {
		Msg_badread = true
		return -1
	}

	c := int(int8(msg_message.Data[Msg_readcount]))
	Msg_readcount++

	return c
}

func MSG_ReadByte() int {
	if Msg_readcount+1 > msg_message.Cursize {
		Msg_badread = true
		return -1
	}

	c := int(msg_message.Data[Msg_readcount])
	Msg_readcount++

	return c
}

func MSG_ReadShort() int {
	if Msg_readcount+2 > msg_message.Cursize {
		Msg_badread = true
		return -1
	}

	c := int(int16(binary.LittleEndian.Uint16(msg_message.Data[Msg_readcount:])))
	Msg_readcount += 2

	return c
}

func MSG_ReadLong() int {
	if Msg_readcount+4 > msg_message.Cursize {
		Msg_badread = true
		return -1
	}

	c := int(int32(binary.LittleEndian.Uint32(msg_message.Data[Msg_readcount:])))
	Msg_readcount += 4

	return c
}

// C does not check the size here and reads whatever follows in the buffer.
func MSG_ReadFloat() float32 {
	var b [4]byte
	for i := range b {
		if Msg_readcount+i < len(msg_message.Data) {
			b[i] = msg_message.Data[Msg_readcount+i]
		}
	}
	Msg_readcount += 4
	return math.Float32frombits(binary.LittleEndian.Uint32(b[:]))
}

func MSG_ReadString() string {
	str := make([]byte, 0, 64)
	for len(str) < 2048-1 {
		c := MSG_ReadByte()
		if c == -1 || c == 0 { // msg_badread or end of string
			break
		}
		str = append(str, byte(c))
	}
	return string(str)
}

func MSG_ReadStringLine() string {
	str := make([]byte, 0, 64)
	for len(str) < 2048-1 {
		c := MSG_ReadByte()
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

func MSG_ReadAngle16() float32 {
	return float32(float64(MSG_ReadShort()) * (360.0 / 65536))
}

const CM_MSEC = 1 << 7 // same as CM_ANGLE2

func MSG_ReadDeltaUsercmd(from, move *Usercmd_t, protoversion int) {
	*move = *from

	bits := MSG_ReadByte()

	if protoversion == 26 {
		// read current angles
		if bits&CM_ANGLE1 != 0 {
			move.Angles[0] = MSG_ReadAngle16()
		}
		move.Angles[1] = MSG_ReadAngle16() // always sent
		if bits&CM_ANGLE3 != 0 {
			move.Angles[2] = MSG_ReadAngle16()
		}

		// read movement
		if bits&CM_FORWARD != 0 {
			move.Forwardmove = int16(MSG_ReadChar() << 3)
		}
		if bits&CM_SIDE != 0 {
			move.Sidemove = int16(MSG_ReadChar() << 3)
		}
		if bits&CM_UP != 0 {
			move.Upmove = int16(MSG_ReadChar() << 3)
		}
	} else {
		// read current angles
		if bits&CM_ANGLE1 != 0 {
			move.Angles[0] = MSG_ReadAngle16()
		}
		if bits&CM_ANGLE2 != 0 {
			move.Angles[1] = MSG_ReadAngle16()
		}
		if bits&CM_ANGLE3 != 0 {
			move.Angles[2] = MSG_ReadAngle16()
		}

		// read movement
		if bits&CM_FORWARD != 0 {
			move.Forwardmove = int16(MSG_ReadShort())
		}
		if bits&CM_SIDE != 0 {
			move.Sidemove = int16(MSG_ReadShort())
		}
		if bits&CM_UP != 0 {
			move.Upmove = int16(MSG_ReadShort())
		}
	}

	// read buttons
	if bits&CM_BUTTONS != 0 {
		move.Buttons = byte(MSG_ReadByte())
	}
	if bits&CM_IMPULSE != 0 {
		move.Impulse = byte(MSG_ReadByte())
	}

	// read time to run command
	if protoversion == 26 {
		if bits&CM_MSEC != 0 {
			move.Msec = byte(MSG_ReadByte())
		}
	} else {
		move.Msec = byte(MSG_ReadByte()) // always sent
	}
}
