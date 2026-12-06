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

import "github.com/classicq/classicq/internal/sys"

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
