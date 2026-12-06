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

type Sizebuf_t struct {
	Allowoverflow bool // if false, do a Sys_Error
	Overflowed    bool // set to true if the buffer size failed
	Data          []byte
	Maxsize       int
	Cursize       int
	Readcount     int
	Badread       bool // set if a read goes beyond end of message
}

func SZ_Init(buf *Sizebuf_t, data []byte, length int) {
	*buf = Sizebuf_t{Data: data, Maxsize: length}
}

func SZ_Clear(buf *Sizebuf_t) {
	buf.Cursize = 0
	buf.Overflowed = false
}

func SZ_GetSpace(buf *Sizebuf_t, length int) []byte {
	if buf.Cursize+length > buf.Maxsize {
		if !buf.Allowoverflow {
			sys.Fatalf("SZ_GetSpace: overflow without allowoverflow set (%d)", buf.Maxsize)
		}
		if length > buf.Maxsize {
			sys.Fatalf("SZ_GetSpace: %d is > full buffer size", length)
		}
		sys.Printf("SZ_GetSpace: overflow\n") // because Com_Printf may be redirected
		SZ_Clear(buf)
		buf.Overflowed = true
	}

	data := buf.Data[buf.Cursize : buf.Cursize+length]
	buf.Cursize += length
	return data
}

func SZ_Write(buf *Sizebuf_t, data []byte) {
	copy(SZ_GetSpace(buf, len(data)), data)
}

// strcats onto the sizebuf, keeping a single trailing 0
func SZ_Print(buf *Sizebuf_t, data string) {
	n := len(data) + 1
	var space []byte
	if buf.Cursize == 0 || buf.Data[buf.Cursize-1] != 0 {
		space = SZ_GetSpace(buf, n) // no trailing 0
	} else {
		buf.Cursize--
		space = SZ_GetSpace(buf, n) // write over trailing 0
	}
	copy(space, data)
	space[n-1] = 0
}
