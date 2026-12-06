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

type Buffer struct {
	AllowOverflow bool // if false, do a Sys_Error
	Overflowed    bool // set to true if the buffer size failed
	Data          []byte
	MaxSize       int
	Size          int
	ReadPos       int
	BadRead       bool // set if a read goes beyond end of message
}

func (b *Buffer) Init(data []byte) {
	*b = Buffer{Data: data, MaxSize: len(data)}
}

func (b *Buffer) Clear() {
	b.Size = 0
	b.Overflowed = false
}

func (b *Buffer) space(length int) []byte {
	if b.Size+length > b.MaxSize {
		if !b.AllowOverflow {
			sys.Fatalf("SZ_GetSpace: overflow without allowoverflow set (%d)", b.MaxSize)
		}
		if length > b.MaxSize {
			sys.Fatalf("SZ_GetSpace: %d is > full buffer size", length)
		}
		sys.Printf("SZ_GetSpace: overflow\n") // because Com_Printf may be redirected
		b.Clear()
		b.Overflowed = true
	}

	data := b.Data[b.Size : b.Size+length]
	b.Size += length
	return data
}

func (b *Buffer) Write(data []byte) {
	copy(b.space(len(data)), data)
}

// strcats onto the sizebuf, keeping a single trailing 0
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
