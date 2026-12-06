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

// Buffer is a network message in a fixed array. Writes append at Size, reads
// advance ReadPos.
type Buffer struct {
	AllowOverflow bool // overflowing empties the buffer instead of being fatal
	Overflowed    bool // a write did not fit
	Data          []byte
	MaxSize       int
	Size          int
	ReadPos       int
	BadRead       bool // a read ran past Size
}

// Init points the buffer at data and empties it.
func (b *Buffer) Init(data []byte) {
	*b = Buffer{Data: data, MaxSize: len(data)}
}

// Clear empties the buffer.
func (b *Buffer) Clear() {
	b.Size = 0
	b.Overflowed = false
}

// space returns the next length bytes of the buffer.
func (b *Buffer) space(length int) []byte {
	if b.Size+length > b.MaxSize {
		if !b.AllowOverflow {
			sys.Fatalf("SZ_GetSpace: overflow without allowoverflow set (%d)", b.MaxSize)
		}
		if length > b.MaxSize {
			sys.Fatalf("SZ_GetSpace: %d is > full buffer size", length)
		}
		sys.Printf("SZ_GetSpace: overflow\n") // the console may be redirected into a buffer
		b.Clear()
		b.Overflowed = true
	}

	data := b.Data[b.Size : b.Size+length]
	b.Size += length
	return data
}

// Write appends data.
func (b *Buffer) Write(data []byte) {
	copy(b.space(len(data)), data)
}

// Print appends to the zero terminated text in the buffer, keeping a single
// terminator.
func (b *Buffer) Print(data string) {
	n := len(data) + 1
	var p []byte
	if b.Size == 0 || b.Data[b.Size-1] != 0 {
		p = b.space(n) // no trailing 0
	} else {
		b.Size--
		p = b.space(n) // write over trailing 0
	}
	copy(p, data)
	p[n-1] = 0
}

// WriteInt8 appends the low byte of c.
func (b *Buffer) WriteInt8(c int) {
	p := b.space(1)
	p[0] = byte(c)
}

// WriteUint8 appends the low byte of c.
func (b *Buffer) WriteUint8(c int) {
	p := b.space(1)
	p[0] = byte(c)
}

// WriteInt16 appends the low 16 bits of c.
func (b *Buffer) WriteInt16(c int) {
	p := b.space(2)
	p[0] = byte(c & 0xff)
	p[1] = byte(c >> 8)
}

// WriteInt32 appends the low 32 bits of c.
func (b *Buffer) WriteInt32(c int) {
	p := b.space(4)
	p[0] = byte(c & 0xff)
	p[1] = byte((c >> 8) & 0xff)
	p[2] = byte((c >> 16) & 0xff)
	p[3] = byte(c >> 24)
}

// WriteFloat32 appends f.
func (b *Buffer) WriteFloat32(f float32) {
	binary.LittleEndian.PutUint32(b.space(4), math.Float32bits(f))
}

// WriteString appends s and a zero byte.
func (b *Buffer) WriteString(s string) {
	p := b.space(len(s) + 1)
	copy(p, s)
	p[len(s)] = 0
}

// WriteCoord appends a coordinate as 16 bits, in eighths of a unit.
func (b *Buffer) WriteCoord(f float32) {
	b.WriteInt16(int(f * 8))
}

// WriteAngle appends an angle as a byte, 256 steps to a turn.
func (b *Buffer) WriteAngle(f float32) {
	b.WriteUint8(qmath.Rint(float64(f)*256.0/360.0) & 255)
}

// WriteAngle16 appends an angle as 16 bits, 65536 steps to a turn.
func (b *Buffer) WriteAngle16(f float32) {
	b.WriteInt16(qmath.Rint(float64(f)*65536.0/360.0) & 65535)
}

// BeginReading rewinds the read position.
func (b *Buffer) BeginReading() {
	b.ReadPos = 0
	b.BadRead = false
}

// ReadBytes fills dst and reports whether that many bytes were left. When
// they were not, nothing is read and BadRead stays as it was.
func (b *Buffer) ReadBytes(dst []byte) bool {
	size := len(dst)
	if b.ReadPos+size <= b.Size {
		copy(dst, b.Data[b.ReadPos:])
		b.ReadPos += size
		return true
	}
	return false
}

// ReadInt8 reads a signed byte. Past the end it returns -1 and sets BadRead,
// as the other integer readers do.
func (b *Buffer) ReadInt8() int {
	if b.ReadPos+1 > b.Size {
		b.BadRead = true
		return -1
	}

	c := int(int8(b.Data[b.ReadPos]))
	b.ReadPos++

	return c
}

// ReadUint8 reads a byte.
func (b *Buffer) ReadUint8() int {
	if b.ReadPos+1 > b.Size {
		b.BadRead = true
		return -1
	}

	c := int(b.Data[b.ReadPos])
	b.ReadPos++

	return c
}

// ReadInt16 reads a signed 16 bit value.
func (b *Buffer) ReadInt16() int {
	if b.ReadPos+2 > b.Size {
		b.BadRead = true
		return -1
	}

	c := int(int16(binary.LittleEndian.Uint16(b.Data[b.ReadPos:])))
	b.ReadPos += 2

	return c
}

// ReadInt32 reads a signed 32 bit value.
func (b *Buffer) ReadInt32() int {
	if b.ReadPos+4 > b.Size {
		b.BadRead = true
		return -1
	}

	c := int(int32(binary.LittleEndian.Uint32(b.Data[b.ReadPos:])))
	b.ReadPos += 4

	return c
}

// ReadFloat32 reads a float. It does not look at Size: past the end it
// returns what the array holds there and BadRead stays clear.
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

// ReadString reads up to a zero byte or the end of the message.
func (b *Buffer) ReadString() string {
	str := make([]byte, 0, 64)
	for len(str) < 2048-1 {
		c := b.ReadUint8()
		if c == -1 || c == 0 { // past the end or end of string
			break
		}
		str = append(str, byte(c))
	}
	return string(str)
}

// ReadLine reads up to a newline, a zero byte or the end of the message and
// drops 0xff bytes.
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

// ReadAngle16 reads a 16 bit angle.
func (b *Buffer) ReadAngle16() float32 {
	return float32(float64(b.ReadInt16()) * (360.0 / 65536))
}
