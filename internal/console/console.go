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
	"slices"
	"strings"
	"unsafe"

	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// The line store: a ring of text and a ring of line starts into it. The
// counters are 32 bit because the arithmetic relies on them wrapping.
var (
	Buf         []byte
	tail        uint32
	Size        uint32
	PartialLine uint32

	Lines       []uint32
	LineColours []uint16
	MaxLines    uint32 // Must be a power of 2
	First       uint32
	Last        uint32
	Display     uint32
	TextColumns uint32
	stitch      string // the line that crosses the end of the buffer, in one piece
	Suppressed  bool
)

// Log receives every printed line while the client logs the console
// to a file, nil otherwise.
var Log io.Writer

// ParseColors mirrors the con_parsecolors cvar for the line layout;
// the cvar callback keeps it current.
var ParseColors = true

// MaxNotifyLines is how many recent lines can show over the game view.
const MaxNotifyLines = 16

// NotifyTimes holds the time each of the recent lines was printed, zero
// for a line that should not show.
var NotifyTimes [MaxNotifyLines]uint64

// NotifyStart is the first line the notify area may show.
var NotifyStart uint32

func copyIn(buf []byte) {
	size := uint32(len(buf))
	if tail+size <= Size {
		copy(Buf[tail:], buf)
		tail += size
		if tail == Size {
			tail = 0
		}
	} else {
		copy(Buf[tail:], buf[:Size-tail])
		copy(Buf, buf[Size-tail:])
		tail = size - (Size - tail)
	}
}

// LineLength returns the length of the line starting at offset, following
// it around the end of the buffer.
func LineLength(offset uint32) uint32 {
	i := offset
	for i < Size && Buf[i] != 0 {
		i++
	}
	n := i - offset
	if i == Size {
		i = 0
		for i < offset && Buf[i] != 0 {
			i++
		}
		n += i
	}
	return n
}

func colouredLength(offset uint32) uint32 {
	n := LineLength(offset)
	if offset+n > Size {
		if stitch != "" {
			return uint32(qtext.ColoredLen(stitch[uint32(len(stitch))-n:]))
		}
		return 0
	}
	return uint32(qtext.ColoredLen(string(Buf[offset : offset+n])))
}

func colouredOffset(offset uint32, maxlen uint32, lastcolour *uint16) uint32 {
	n := LineLength(offset)
	if offset+n > Size {
		if stitch != "" {
			return uint32(qtext.ColoredOffset(stitch[uint32(len(stitch))-n:], uint(maxlen), lastcolour))
		}
		return n
	}
	return uint32(qtext.ColoredOffset(string(Buf[offset:offset+n]), uint(maxlen), lastcolour))
}

func findLinebreak(offset uint32, max uint32, lastcolour *uint16) uint32 {
	var i uint32

	if ParseColors {
		max = colouredLength(offset)
		if max <= TextColumns {
			return LineLength(offset)
		}
		i = colouredOffset(offset, TextColumns, lastcolour)
	} else {
		if max <= TextColumns {
			return max
		}
		i = TextColumns
		*lastcolour = 0x0fff
	}

	for i > 0 && Buf[(offset+i)%Size] != ' ' && Buf[(offset+i)%Size] != (' '|0x80) {
		i--
	}

	if i == 0 {
		return TextColumns
	}

	for Buf[(offset+i)%Size] == ' ' || Buf[(offset+i)%Size] == (' '|0x80) {
		i++
	}

	return i
}

func expandLines() bool {
	newlines := make([]uint32, MaxLines*2)
	newlinestartcolours := make([]uint16, MaxLines*2)

	i := uint32(0)
	j := First
	for j != (Last+1)%MaxLines {
		newlines[i] = Lines[j]
		newlinestartcolours[i] = LineColours[j]
		i++
		j++
		j %= MaxLines
	}

	Display = (Display - First) % MaxLines
	Last = (Last - First) % MaxLines
	First = 0

	Lines = newlines
	LineColours = newlinestartcolours
	MaxLines *= 2

	return true
}

func layoutLine(offset uint32) {
	var lastcolour uint16
	var linestartcolour uint16 = 0x0fff

	i := LineLength(offset)

	for {
		j := findLinebreak(offset, i, &lastcolour)

		if (Last+2)%MaxLines == First {
			if !expandLines() {
				First++
				First = First % MaxLines
			}
		}

		if Display == Last {
			Display++
			Display %= MaxLines
		}

		Last++
		Last %= MaxLines

		Lines[Last] = offset
		LineColours[Last] = linestartcolour

		NotifyTimes[NotifyStart] = sys.Micros()
		NotifyStart++
		NotifyStart %= MaxNotifyLines

		offset += j
		offset %= Size

		i -= j

		linestartcolour = lastcolour

		if i == 0 {
			break
		}
	}
}

// Relayout wraps the stored text into lines again, after the width or
// the colour parsing changed.
func Relayout() {
	if First != (Last+1)%MaxLines {
		i := Lines[First]

		First = 0
		Last = MaxLines - 1
		Display = Last

		for i != tail {
			layoutLine(i)
			i += LineLength(i) + 1
			i %= Size
		}
	}
}

// Clear empties the console.
func Clear() {
	tail = 0
	PartialLine = 0
	First = 0
	Last = MaxLines - 1
	Display = Last
}

// Init allocates the line store. Until then Print writes to standard
// output.
func Init() {
	Size = 1024 * 256
	Buf = make([]byte, Size)
	Lines = make([]uint32, 512)
	LineColours = make([]uint16, 512)
	MaxLines = 512
	Last = MaxLines - 1
	Display = Last
	TextColumns = 65536
}

// Shutdown frees the line store.
func Shutdown() {
	Buf = nil
	Lines = nil
}

// Resize sets the text width from the width of the console in pixels.
func Resize(pixelwidth uint32) {
	newtextcolumns := pixelwidth / 8
	if newtextcolumns > 2 {
		newtextcolumns -= 2
	} else {
		newtextcolumns = 1
	}

	if newtextcolumns != TextColumns {
		TextColumns = newtextcolumns

		Relayout()
	}
}

// Columns returns the width of the console in characters.
func Columns() uint32 {
	return TextColumns
}

// Newest returns the newest line.
func Newest() uint32 {
	return Last
}

// Tail returns the first of the lines to show and how many there are: at
// most max lines that end at the newest one, or at the one scrolled to.
func Tail(max uint32, scrolled bool) (line, n uint32) {
	if First == (Last+1)%MaxLines || max == 0 {
		return 0, 0
	}

	end := Last
	if scrolled {
		end = Display
	}
	if First > end {
		end += MaxLines
	}

	if First+max-1 <= end {
		return (end - max + 1) % MaxLines, max
	}
	return First % MaxLines, end - First + 1
}

// Line returns the text of a line, the colour it starts in and the line
// after it. The text is a view of the store, good until the next Print.
func Line(i uint32) (text string, colour uint16, next uint32) {
	next = (i + 1) % MaxLines

	start := Lines[i]
	n := LineLength(start)
	if next != (Last+1)%MaxLines {
		// a wrapped line ends where its next row starts
		var d uint32
		if Lines[next] < start {
			d = Size - start + Lines[next]
		} else {
			d = Lines[next] - start
		}
		n = min(n, d)
	}

	if start+n > Size {
		return stitch[:min(n, uint32(len(stitch)))], LineColours[i], next
	}
	return unsafe.String(&Buf[start], n), LineColours[i], next
}

// ClearNotify hides the lines shown over the game view.
func ClearNotify() {
	NotifyTimes = [MaxNotifyLines]uint64{}
}

// NotifyRows counts the newest lines, max at most, that are younger than
// lifetime microseconds at the time now and were not cleared.
func NotifyRows(max uint32, lifetime, now uint64) uint32 {
	max = min(max, MaxNotifyLines)

	i := (NotifyStart + (MaxNotifyLines - max)) % MaxNotifyLines
	// time zero is a cleared line, not one printed when the clock started
	for max != 0 && (NotifyTimes[i] == 0 || NotifyTimes[i]+lifetime < now) {
		i++
		i %= MaxNotifyLines
		max--
	}

	return max
}

// Suppress stops printed text from reaching the console; the log still
// gets it.
func Suppress() {
	Suppressed = true
}

// Unsuppress undoes Suppress.
func Unsuppress() {
	Suppressed = false
}

func clearSpace(size uint32) {
	for First != (Last+1)%MaxLines && ((Lines[First] >= tail && Lines[First] < tail+size) || (tail+size >= Size && Lines[First] < (tail+size)%Size)) {
		if Display == First {
			Display++
			Display %= MaxLines
		}
		Lines[First] = 0
		First++
		First %= MaxLines
	}
}

// Print adds text to the console and to the log, when one is open.
func Print(txt string) {
	if Log != nil {
		io.WriteString(Log, txt)
	}

	if Suppressed {
		return
	}

	if Lines == nil {
		fmt.Printf("%s\n", txt)
		return
	}

	if uint32(len(txt)) >= Size {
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

		if i+PartialLine < Size {
			clearSpace(i)

			var linebegin uint32
			if PartialLine != 0 {
				linebegin = PartialLine
			} else {
				linebegin = tail
			}

			copyIn([]byte(txt[:i]))

			var j uint32
			if tail == 0 {
				j = Size - 1
			} else {
				j = tail - 1
			}
			Buf[j] = 0

			if tail < linebegin {
				stitch = qtext.CString(slices.Concat(Buf[linebegin:], Buf[:tail]))
			}

			layoutLine(linebegin)
		}

		PartialLine = 0
		txt = txt[i:]
	}

	if txt != "" {
		i := uint32(len(txt))
		if i+PartialLine < Size {
			if PartialLine == 0 {
				PartialLine = tail
			}
			clearSpace(i + 1)
			copyIn([]byte(txt))
			Buf[tail] = 0
		}
	}
}

// ScrollUp moves the view back by up to numlines.
func ScrollUp(numlines uint32) {
	distance := int32(Display - First)
	if distance < 0 {
		distance += int32(MaxLines)
	}
	if numlines > uint32(distance) {
		numlines = uint32(distance)
	}
	Display -= numlines
	Display %= MaxLines
}

// ScrollDown moves the view forward by up to numlines.
func ScrollDown(numlines uint32) {
	distance := int32(Last - Display)
	if distance < 0 {
		distance += int32(MaxLines)
	}
	if numlines > uint32(distance) {
		numlines = uint32(distance)
	}
	Display += numlines
	Display %= MaxLines
}

// Home moves the view to the oldest line.
func Home() {
	Display = First
}

// End moves the view to the newest line.
func End() {
	Display = Last
}
