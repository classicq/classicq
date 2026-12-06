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

package engine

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
	conbuf           []byte
	contail          uint32
	consize          uint32
	partiallinestart uint32

	lines            []uint32
	linestartcolours []uint16
	maxlines         uint32 // Must be a power of 2
	firstline        uint32
	lastline         uint32
	displayline      uint32
	textcolumns      uint32
	scrollupmarker   string
	editlinepos      uint32
	stitchbuffer     []byte // linear copy of the line that crosses the end of the console buffer, if any
	suppressed       bool
)

// Con_log receives every printed line while the client logs the console
// to a file, nil otherwise.
var Con_log io.Writer

// Con_parsecolors mirrors the con_parsecolors cvar for the line layout;
// the cvar callback keeps it current.
var Con_parsecolors = true

const MAXNOTIFYLINES = 16

var notifytimes [MAXNOTIFYLINES]uint64
var notifystart uint32

func Con_CopyToBuffer(buf []byte) {
	size := uint32(len(buf))
	if contail+size <= consize {
		copy(conbuf[contail:], buf)
		contail += size
		if contail == consize {
			contail = 0
		}
	} else {
		copy(conbuf[contail:], buf[:consize-contail])
		copy(conbuf, buf[consize-contail:])
		contail = size - (consize - contail)
	}
}

func Con_BufferStringLength(offset uint32) uint32 {
	i := offset
	for i < consize && conbuf[i] != 0 {
		i++
	}
	n := i - offset
	if i == consize {
		i = 0
		for i < offset && conbuf[i] != 0 {
			i++
		}
		n += i
	}
	return n
}

// The stitched line as a C string.
func conStitched() string {
	return qtext.Cstr(stitchbuffer)
}

func Con_BufferColouredStringLength(offset uint32) uint32 {
	n := Con_BufferStringLength(offset)
	if offset+n > consize {
		if stitchbuffer != nil {
			s := conStitched()
			return uint32(qtext.Colored_String_Length(s[uint32(len(s))-n:]))
		}
		return 0
	}
	return uint32(qtext.Colored_String_Length(string(conbuf[offset : offset+n])))
}

func Con_BufferColouredStringLengthOffset(offset uint32, maxlen uint32, lastcolour *uint16) uint32 {
	n := Con_BufferStringLength(offset)
	if offset+n > consize {
		if stitchbuffer != nil {
			s := conStitched()
			return uint32(qtext.Colored_String_Offset(s[uint32(len(s))-n:], uint(maxlen), lastcolour))
		}
		return n
	}
	return uint32(qtext.Colored_String_Offset(string(conbuf[offset:offset+n]), uint(maxlen), lastcolour))
}

func Con_BufferFindLinebreak(offset uint32, max uint32, lastcolour *uint16) uint32 {
	var i uint32

	if Con_parsecolors {
		max = Con_BufferColouredStringLength(offset)
		if max <= textcolumns {
			return Con_BufferStringLength(offset)
		}
		i = Con_BufferColouredStringLengthOffset(offset, textcolumns, lastcolour)
	} else {
		if max <= textcolumns {
			return max
		}
		i = textcolumns
		*lastcolour = 0x0fff
	}

	for i > 0 && conbuf[(offset+i)%consize] != ' ' && conbuf[(offset+i)%consize] != (' '|0x80) {
		i--
	}

	if i == 0 {
		return textcolumns
	}

	for conbuf[(offset+i)%consize] == ' ' || conbuf[(offset+i)%consize] == (' '|0x80) {
		i++
	}

	return i
}

func Con_ExpandMaxLines() bool {
	newlines := make([]uint32, maxlines*2)
	newlinestartcolours := make([]uint16, maxlines*2)

	i := uint32(0)
	j := firstline
	for j != (lastline+1)%maxlines {
		newlines[i] = lines[j]
		newlinestartcolours[i] = linestartcolours[j]
		i++
		j++
		j %= maxlines
	}

	displayline = (displayline - firstline) % maxlines
	lastline = (lastline - firstline) % maxlines
	firstline = 0

	lines = newlines
	linestartcolours = newlinestartcolours
	maxlines *= 2

	return true
}

func Con_LayoutLine(offset uint32) {
	var lastcolour uint16
	var linestartcolour uint16 = 0x0fff

	i := Con_BufferStringLength(offset)

	for {
		j := Con_BufferFindLinebreak(offset, i, &lastcolour)

		if (lastline+2)%maxlines == firstline {
			if !Con_ExpandMaxLines() {
				firstline++
				firstline = firstline % maxlines
			}
		}

		if displayline == lastline {
			displayline++
			displayline %= maxlines
		}

		lastline++
		lastline %= maxlines

		lines[lastline] = offset
		linestartcolours[lastline] = linestartcolour

		notifytimes[notifystart] = sys.Sys_IntTime()
		notifystart++
		notifystart %= MAXNOTIFYLINES

		offset += j
		offset %= consize

		i -= j

		linestartcolour = lastcolour

		if i == 0 {
			break
		}
	}
}

func Con_Relayout() {
	if firstline != (lastline+1)%maxlines {
		i := lines[firstline]

		firstline = 0
		lastline = maxlines - 1
		displayline = lastline

		for i != contail {
			Con_LayoutLine(i)
			i += Con_BufferStringLength(i) + 1
			i %= consize
		}
	}
}

func Con_Clear() {
	contail = 0
	partiallinestart = 0
	firstline = 0
	lastline = maxlines - 1
	displayline = lastline
}

func Con_Init() {
	consize = 1024 * 256
	conbuf = make([]byte, consize)
	lines = make([]uint32, 512)
	linestartcolours = make([]uint16, 512)
	maxlines = 512
	lastline = maxlines - 1
	displayline = lastline
	textcolumns = 65536
}

func Con_Shutdown() {
	conbuf = nil
	lines = nil
	scrollupmarker = ""
}

func Con_CheckResize(pixelwidth uint32) {
	newtextcolumns := pixelwidth / 8
	if newtextcolumns > 2 {
		newtextcolumns -= 2
	} else {
		newtextcolumns = 1
	}

	if newtextcolumns != textcolumns {
		textcolumns = newtextcolumns

		marker := make([]byte, textcolumns)
		for i := range marker {
			if i%4 == 0 {
				marker[i] = '^'
			} else {
				marker[i] = ' '
			}
		}
		scrollupmarker = string(marker)

		Con_Relayout()
	}
}

func Con_ClearNotify() {
	notifytimes = [MAXNOTIFYLINES]uint64{}
}

func Con_Suppress() {
	suppressed = true
}

func Con_Unsuppress() {
	suppressed = false
}

func Con_GetColumns() uint32 {
	return textcolumns
}

func Con_ClearBufferSpace(size uint32) {
	for firstline != (lastline+1)%maxlines && ((lines[firstline] >= contail && lines[firstline] < contail+size) || (contail+size >= consize && lines[firstline] < (contail+size)%consize)) {
		if displayline == firstline {
			displayline++
			displayline %= maxlines
		}
		lines[firstline] = 0
		firstline++
		firstline %= maxlines
	}
}

func Con_Print(txt string) {
	if Con_log != nil {
		io.WriteString(Con_log, txt)
	}

	if suppressed {
		return
	}

	if lines == nil {
		fmt.Printf("%s\n", txt)
		return
	}

	if uint32(len(txt)) >= consize {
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

		if i+partiallinestart < consize {
			Con_ClearBufferSpace(i)

			var linebegin uint32
			if partiallinestart != 0 {
				linebegin = partiallinestart
			} else {
				linebegin = contail
			}

			Con_CopyToBuffer([]byte(txt[:i]))

			var j uint32
			if contail == 0 {
				j = consize - 1
			} else {
				j = contail - 1
			}
			conbuf[j] = 0

			if contail < linebegin {
				j = consize - linebegin + contail
				stitchbuffer = make([]byte, j)
				copy(stitchbuffer, conbuf[linebegin:consize])
				copy(stitchbuffer[consize-linebegin:], conbuf[:contail])
			}

			Con_LayoutLine(linebegin)
		}

		partiallinestart = 0
		txt = txt[i:]
	}

	if txt != "" {
		i := uint32(len(txt))
		if i+partiallinestart < consize {
			if partiallinestart == 0 {
				partiallinestart = contail
			}
			Con_ClearBufferSpace(i + 1)
			Con_CopyToBuffer([]byte(txt))
			conbuf[contail] = 0
		}
	}
}

func Con_ScrollUp(numlines uint32) {
	distance := int32(displayline - firstline)
	if distance < 0 {
		distance += int32(maxlines)
	}
	if numlines > uint32(distance) {
		numlines = uint32(distance)
	}
	displayline -= numlines
	displayline %= maxlines
}

func Con_ScrollDown(numlines uint32) {
	distance := int32(lastline - displayline)
	if distance < 0 {
		distance += int32(maxlines)
	}
	if numlines > uint32(distance) {
		numlines = uint32(distance)
	}
	displayline += numlines
	displayline %= maxlines
}

func Con_Home() {
	displayline = firstline
}

func Con_End() {
	displayline = lastline
}
