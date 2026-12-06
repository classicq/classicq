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

package engine

import "github.com/classicq/classicq/internal/sys"

type sizebuf_t struct {
	allowoverflow bool // if false, do a Sys_Error
	overflowed    bool // set to true if the buffer size failed
	data          []byte
	maxsize       int
	cursize       int
}

func SZ_Init(buf *sizebuf_t, data []byte, length int) {
	*buf = sizebuf_t{data: data, maxsize: length}
}

func SZ_Clear(buf *sizebuf_t) {
	buf.cursize = 0
	buf.overflowed = false
}

func SZ_GetSpace(buf *sizebuf_t, length int) []byte {
	if buf.cursize+length > buf.maxsize {
		if !buf.allowoverflow {
			sys.Fatalf("SZ_GetSpace: overflow without allowoverflow set (%d)", buf.maxsize)
		}
		if length > buf.maxsize {
			sys.Fatalf("SZ_GetSpace: %d is > full buffer size", length)
		}
		sys.Printf("SZ_GetSpace: overflow\n") // because Com_Printf may be redirected
		SZ_Clear(buf)
		buf.overflowed = true
	}

	data := buf.data[buf.cursize : buf.cursize+length]
	buf.cursize += length
	return data
}

func SZ_Write(buf *sizebuf_t, data []byte) {
	copy(SZ_GetSpace(buf, len(data)), data)
}

// strcats onto the sizebuf, keeping a single trailing 0
func SZ_Print(buf *sizebuf_t, data string) {
	n := len(data) + 1
	var space []byte
	if buf.cursize == 0 || buf.data[buf.cursize-1] != 0 {
		space = SZ_GetSpace(buf, n) // no trailing 0
	} else {
		buf.cursize--
		space = SZ_GetSpace(buf, n) // write over trailing 0
	}
	copy(space, data)
	space[n-1] = 0
}
