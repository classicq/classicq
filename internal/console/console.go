// Copyright (C) 2010-2013 Mark Olsen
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

package console

import (
	"fmt"
	"io"
	"strings"

	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// The console is a ring of NUL-terminated lines; all indices are unsigned
// 32 bit like in C, so wrap-around arithmetic matches.
var (
	Conbuf           []byte
	contail          uint32
	Consize          uint32
	Partiallinestart uint32

	Lines            []uint32
	Linestartcolours []uint16
	Maxlines         uint32 // Must be a power of 2
	Firstline        uint32
	Lastline         uint32
	Displayline      uint32
	Textcolumns      uint32
	Scrollupmarker   string
	Editlinepos      uint32
	Stitchbuffer     []byte // linear copy of the line that crosses the end of the console buffer, if any
	Suppressed       bool
)

// Con_log receives every printed line while the client logs the console
// to a file, nil otherwise.
var Con_log io.Writer

// Con_parsecolors mirrors the con_parsecolors cvar for the line layout;
// the cvar callback keeps it current.
var Con_parsecolors = true

const MAXNOTIFYLINES = 16

var Notifytimes [MAXNOTIFYLINES]uint64
var Notifystart uint32

func Con_CopyToBuffer(buf []byte) {
	size := uint32(len(buf))
	if contail+size <= Consize {
		copy(Conbuf[contail:], buf)
		contail += size
		if contail == Consize {
			contail = 0
		}
	} else {
		copy(Conbuf[contail:], buf[:Consize-contail])
		copy(Conbuf, buf[Consize-contail:])
		contail = size - (Consize - contail)
	}
}

func Con_BufferStringLength(offset uint32) uint32 {
	i := offset
	for i < Consize && Conbuf[i] != 0 {
		i++
	}
	n := i - offset
	if i == Consize {
		i = 0
		for i < offset && Conbuf[i] != 0 {
			i++
		}
		n += i
	}
	return n
}

// The stitched line as a C string.
func ConStitched() string {
	return qtext.Cstr(Stitchbuffer)
}

func Con_BufferColouredStringLength(offset uint32) uint32 {
	n := Con_BufferStringLength(offset)
	if offset+n > Consize {
		if Stitchbuffer != nil {
			s := ConStitched()
			return uint32(qtext.Colored_String_Length(s[uint32(len(s))-n:]))
		}
		return 0
	}
	return uint32(qtext.Colored_String_Length(string(Conbuf[offset : offset+n])))
}

func Con_BufferColouredStringLengthOffset(offset uint32, maxlen uint32, lastcolour *uint16) uint32 {
	n := Con_BufferStringLength(offset)
	if offset+n > Consize {
		if Stitchbuffer != nil {
			s := ConStitched()
			return uint32(qtext.Colored_String_Offset(s[uint32(len(s))-n:], uint(maxlen), lastcolour))
		}
		return n
	}
	return uint32(qtext.Colored_String_Offset(string(Conbuf[offset:offset+n]), uint(maxlen), lastcolour))
}

func Con_BufferFindLinebreak(offset uint32, max uint32, lastcolour *uint16) uint32 {
	var i uint32

	if Con_parsecolors {
		max = Con_BufferColouredStringLength(offset)
		if max <= Textcolumns {
			return Con_BufferStringLength(offset)
		}
		i = Con_BufferColouredStringLengthOffset(offset, Textcolumns, lastcolour)
	} else {
		if max <= Textcolumns {
			return max
		}
		i = Textcolumns
		*lastcolour = 0x0fff
	}

	for i > 0 && Conbuf[(offset+i)%Consize] != ' ' && Conbuf[(offset+i)%Consize] != (' '|0x80) {
		i--
	}

	if i == 0 {
		return Textcolumns
	}

	for Conbuf[(offset+i)%Consize] == ' ' || Conbuf[(offset+i)%Consize] == (' '|0x80) {
		i++
	}

	return i
}

func Con_ExpandMaxLines() bool {
	newlines := make([]uint32, Maxlines*2)
	newlinestartcolours := make([]uint16, Maxlines*2)

	i := uint32(0)
	j := Firstline
	for j != (Lastline+1)%Maxlines {
		newlines[i] = Lines[j]
		newlinestartcolours[i] = Linestartcolours[j]
		i++
		j++
		j %= Maxlines
	}

	Displayline = (Displayline - Firstline) % Maxlines
	Lastline = (Lastline - Firstline) % Maxlines
	Firstline = 0

	Lines = newlines
	Linestartcolours = newlinestartcolours
	Maxlines *= 2

	return true
}

func Con_LayoutLine(offset uint32) {
	var lastcolour uint16
	var linestartcolour uint16 = 0x0fff

	i := Con_BufferStringLength(offset)

	for {
		j := Con_BufferFindLinebreak(offset, i, &lastcolour)

		if (Lastline+2)%Maxlines == Firstline {
			if !Con_ExpandMaxLines() {
				Firstline++
				Firstline = Firstline % Maxlines
			}
		}

		if Displayline == Lastline {
			Displayline++
			Displayline %= Maxlines
		}

		Lastline++
		Lastline %= Maxlines

		Lines[Lastline] = offset
		Linestartcolours[Lastline] = linestartcolour

		Notifytimes[Notifystart] = sys.Sys_IntTime()
		Notifystart++
		Notifystart %= MAXNOTIFYLINES

		offset += j
		offset %= Consize

		i -= j

		linestartcolour = lastcolour

		if i == 0 {
			break
		}
	}
}

func Con_Relayout() {
	if Firstline != (Lastline+1)%Maxlines {
		i := Lines[Firstline]

		Firstline = 0
		Lastline = Maxlines - 1
		Displayline = Lastline

		for i != contail {
			Con_LayoutLine(i)
			i += Con_BufferStringLength(i) + 1
			i %= Consize
		}
	}
}

func Con_Clear() {
	contail = 0
	Partiallinestart = 0
	Firstline = 0
	Lastline = Maxlines - 1
	Displayline = Lastline
}

func Con_Init() {
	Consize = 1024 * 256
	Conbuf = make([]byte, Consize)
	Lines = make([]uint32, 512)
	Linestartcolours = make([]uint16, 512)
	Maxlines = 512
	Lastline = Maxlines - 1
	Displayline = Lastline
	Textcolumns = 65536
}

func Con_Shutdown() {
	Conbuf = nil
	Lines = nil
	Scrollupmarker = ""
}

func Con_CheckResize(pixelwidth uint32) {
	newtextcolumns := pixelwidth / 8
	if newtextcolumns > 2 {
		newtextcolumns -= 2
	} else {
		newtextcolumns = 1
	}

	if newtextcolumns != Textcolumns {
		Textcolumns = newtextcolumns

		marker := make([]byte, Textcolumns)
		for i := range marker {
			if i%4 == 0 {
				marker[i] = '^'
			} else {
				marker[i] = ' '
			}
		}
		Scrollupmarker = string(marker)

		Con_Relayout()
	}
}

func Con_ClearNotify() {
	Notifytimes = [MAXNOTIFYLINES]uint64{}
}

func Con_Suppress() {
	Suppressed = true
}

func Con_Unsuppress() {
	Suppressed = false
}

func Con_GetColumns() uint32 {
	return Textcolumns
}

func Con_ClearBufferSpace(size uint32) {
	for Firstline != (Lastline+1)%Maxlines && ((Lines[Firstline] >= contail && Lines[Firstline] < contail+size) || (contail+size >= Consize && Lines[Firstline] < (contail+size)%Consize)) {
		if Displayline == Firstline {
			Displayline++
			Displayline %= Maxlines
		}
		Lines[Firstline] = 0
		Firstline++
		Firstline %= Maxlines
	}
}

func Con_Print(txt string) {
	if Con_log != nil {
		io.WriteString(Con_log, txt)
	}

	if Suppressed {
		return
	}

	if Lines == nil {
		fmt.Printf("%s\n", txt)
		return
	}

	if uint32(len(txt)) >= Consize {
		return
	}

	if qtext.At(txt, 0) == 1 || qtext.At(txt, 0) == 2 {
		// OMGWTFBBQ
		b := []byte(txt[1:])
		for k := range b {
			if b[k] != '\n' {
				b[k] |= 128
			}
		}
		txt = string(b)
	}

	for {
		newline := strings.IndexByte(txt, '\n')
		if newline < 0 {
			break
		}

		if cr := strings.IndexByte(txt, '\r'); cr >= 0 && cr < newline {
			txt = txt[cr+1:]
			newline -= cr + 1
		}

		i := uint32(newline + 1)

		if i+Partiallinestart < Consize {
			Con_ClearBufferSpace(i)

			var linebegin uint32
			if Partiallinestart != 0 {
				linebegin = Partiallinestart
			} else {
				linebegin = contail
			}

			Con_CopyToBuffer([]byte(txt[:i]))

			var j uint32
			if contail == 0 {
				j = Consize - 1
			} else {
				j = contail - 1
			}
			Conbuf[j] = 0

			if contail < linebegin {
				j = Consize - linebegin + contail
				Stitchbuffer = make([]byte, j)
				copy(Stitchbuffer, Conbuf[linebegin:Consize])
				copy(Stitchbuffer[Consize-linebegin:], Conbuf[:contail])
			}

			Con_LayoutLine(linebegin)
		}

		Partiallinestart = 0
		txt = txt[i:]
	}

	if txt != "" {
		i := uint32(len(txt))
		if i+Partiallinestart < Consize {
			if Partiallinestart == 0 {
				Partiallinestart = contail
			}
			Con_ClearBufferSpace(i + 1)
			Con_CopyToBuffer([]byte(txt))
			Conbuf[contail] = 0
		}
	}
}

func Con_ScrollUp(numlines uint32) {
	distance := int32(Displayline - Firstline)
	if distance < 0 {
		distance += int32(Maxlines)
	}
	if numlines > uint32(distance) {
		numlines = uint32(distance)
	}
	Displayline -= numlines
	Displayline %= Maxlines
}

func Con_ScrollDown(numlines uint32) {
	distance := int32(Lastline - Displayline)
	if distance < 0 {
		distance += int32(Maxlines)
	}
	if numlines > uint32(distance) {
		numlines = uint32(distance)
	}
	Displayline += numlines
	Displayline %= Maxlines
}

func Con_Home() {
	Displayline = Firstline
}

func Con_End() {
	Displayline = Lastline
}
