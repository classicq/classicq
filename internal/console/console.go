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
	buf         []byte
	tail        uint32
	size        uint32
	partialLine uint32

	lines       []uint32
	lineColours []uint16
	maxLines    uint32 // Must be a power of 2
	first       uint32
	last        uint32
	display     uint32
	textColumns uint32
	stitch      string // the line that crosses the end of the buffer, in one piece
	suppressed  bool
)

// Log receives every printed line while the client logs the console
// to a file, nil otherwise.
var Log io.Writer

// ParseColors mirrors the con_parsecolors cvar for the line layout;
// the cvar callback keeps it current.
var ParseColors = true

// maxNotifyLines is how many recent lines can show over the game view.
const maxNotifyLines = 16

// notifyTimes holds the time each of the recent lines was printed, zero
// for a line that should not show.
var notifyTimes [maxNotifyLines]uint64

// notifyStart is the first line the notify area may show.
var notifyStart uint32

func copyIn(text []byte) {
	n := uint32(len(text))
	if tail+n <= size {
		copy(buf[tail:], text)
		tail += n
		if tail == size {
			tail = 0
		}
	} else {
		copy(buf[tail:], text[:size-tail])
		copy(buf, text[size-tail:])
		tail = n - (size - tail)
	}
}

// lineLength returns the length of the line starting at offset, following
// it around the end of the buffer.
func lineLength(offset uint32) uint32 {
	i := offset
	for i < size && buf[i] != 0 {
		i++
	}
	n := i - offset
	if i == size {
		i = 0
		for i < offset && buf[i] != 0 {
			i++
		}
		n += i
	}
	return n
}

func colouredLength(offset uint32) uint32 {
	n := lineLength(offset)
	if offset+n > size {
		if stitch != "" {
			return uint32(qtext.ColoredLen(stitch[uint32(len(stitch))-n:]))
		}
		return 0
	}
	return uint32(qtext.ColoredLen(string(buf[offset : offset+n])))
}

func colouredOffset(offset uint32, maxlen uint32, lastcolour *uint16) uint32 {
	n := lineLength(offset)
	if offset+n > size {
		if stitch != "" {
			return uint32(qtext.ColoredOffset(stitch[uint32(len(stitch))-n:], uint(maxlen), lastcolour))
		}
		return n
	}
	return uint32(qtext.ColoredOffset(string(buf[offset:offset+n]), uint(maxlen), lastcolour))
}

func findLinebreak(offset uint32, max uint32, lastcolour *uint16) uint32 {
	var i uint32

	if ParseColors {
		max = colouredLength(offset)
		if max <= textColumns {
			return lineLength(offset)
		}
		i = colouredOffset(offset, textColumns, lastcolour)
	} else {
		if max <= textColumns {
			return max
		}
		i = textColumns
		*lastcolour = 0x0fff
	}

	for i > 0 && buf[(offset+i)%size] != ' ' && buf[(offset+i)%size] != (' '|0x80) {
		i--
	}

	if i == 0 {
		return textColumns
	}

	for buf[(offset+i)%size] == ' ' || buf[(offset+i)%size] == (' '|0x80) {
		i++
	}

	return i
}

func expandLines() bool {
	newlines := make([]uint32, maxLines*2)
	newlinestartcolours := make([]uint16, maxLines*2)

	i := uint32(0)
	j := first
	for j != (last+1)%maxLines {
		newlines[i] = lines[j]
		newlinestartcolours[i] = lineColours[j]
		i++
		j++
		j %= maxLines
	}

	display = (display - first) % maxLines
	last = (last - first) % maxLines
	first = 0

	lines = newlines
	lineColours = newlinestartcolours
	maxLines *= 2

	return true
}

func layoutLine(offset uint32) {
	var lastcolour uint16
	var linestartcolour uint16 = 0x0fff

	i := lineLength(offset)

	for {
		j := findLinebreak(offset, i, &lastcolour)

		if (last+2)%maxLines == first {
			if !expandLines() {
				first++
				first = first % maxLines
			}
		}

		if display == last {
			display++
			display %= maxLines
		}

		last++
		last %= maxLines

		lines[last] = offset
		lineColours[last] = linestartcolour

		notifyTimes[notifyStart] = sys.Micros()
		notifyStart++
		notifyStart %= maxNotifyLines

		offset += j
		offset %= size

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
	if first != (last+1)%maxLines {
		i := lines[first]

		first = 0
		last = maxLines - 1
		display = last

		for i != tail {
			layoutLine(i)
			i += lineLength(i) + 1
			i %= size
		}
	}
}

// Clear empties the console.
func Clear() {
	tail = 0
	partialLine = 0
	first = 0
	last = maxLines - 1
	display = last
}

// Init allocates the line store. Until then Print writes to standard
// output.
func Init() {
	size = 1024 * 256
	buf = make([]byte, size)
	lines = make([]uint32, 512)
	lineColours = make([]uint16, 512)
	maxLines = 512
	last = maxLines - 1
	display = last
	textColumns = 65536
}

// Shutdown frees the line store.
func Shutdown() {
	buf = nil
	lines = nil
}

// Resize sets the text width from the width of the console in pixels.
func Resize(pixelwidth uint32) {
	newtextcolumns := pixelwidth / 8
	if newtextcolumns > 2 {
		newtextcolumns -= 2
	} else {
		newtextcolumns = 1
	}

	if newtextcolumns != textColumns {
		textColumns = newtextcolumns

		Relayout()
	}
}

// Columns returns the width of the console in characters.
func Columns() uint32 {
	return textColumns
}

// Newest returns the newest line.
func Newest() uint32 {
	return last
}

// Tail returns the first of the lines to show and how many there are: at
// most max lines that end at the newest one, or at the one scrolled to.
func Tail(max uint32, scrolled bool) (line, n uint32) {
	if first == (last+1)%maxLines || max == 0 {
		return 0, 0
	}

	end := last
	if scrolled {
		end = display
	}
	if first > end {
		end += maxLines
	}

	if first+max-1 <= end {
		return (end - max + 1) % maxLines, max
	}
	return first % maxLines, end - first + 1
}

// Line returns the text of a line, the colour it starts in and the line
// after it. The text is a view of the store, good until the next Print.
func Line(i uint32) (text string, colour uint16, next uint32) {
	next = (i + 1) % maxLines

	start := lines[i]
	rest := lineLength(start)
	n := rest
	if next != (last+1)%maxLines {
		// a wrapped line ends where its next row starts
		var d uint32
		if lines[next] < start {
			d = size - start + lines[next]
		} else {
			d = lines[next] - start
		}
		n = min(n, d)
	}

	if start+n > size {
		// across the end of the buffer: the row is in the copy of its
		// line, as far from the end of it as the line still runs
		if rest > uint32(len(stitch)) {
			return "", lineColours[i], next
		}
		return stitch[uint32(len(stitch))-rest:][:n], lineColours[i], next
	}
	return unsafe.String(&buf[start], n), lineColours[i], next
}

// ClearNotify hides the lines shown over the game view.
func ClearNotify() {
	notifyTimes = [maxNotifyLines]uint64{}
}

// NotifyRows counts the newest lines, max at most, that are younger than
// lifetime microseconds at the time now and were not cleared.
func NotifyRows(max uint32, lifetime, now uint64) uint32 {
	max = min(max, maxNotifyLines)

	i := (notifyStart + (maxNotifyLines - max)) % maxNotifyLines
	// time zero is a cleared line, not one printed when the clock started
	for max != 0 && (notifyTimes[i] == 0 || notifyTimes[i]+lifetime < now) {
		i++
		i %= maxNotifyLines
		max--
	}

	return max
}

// Suppress stops printed text from reaching the console; the log still
// gets it.
func Suppress() {
	suppressed = true
}

// Unsuppress undoes Suppress.
func Unsuppress() {
	suppressed = false
}

func clearSpace(n uint32) {
	for first != (last+1)%maxLines && ((lines[first] >= tail && lines[first] < tail+n) || (tail+n >= size && lines[first] < (tail+n)%size)) {
		if display == first {
			display++
			display %= maxLines
		}
		lines[first] = 0
		first++
		first %= maxLines
	}
}

// Print adds text to the console and to the log, when one is open.
func Print(txt string) {
	if Log != nil {
		io.WriteString(Log, txt)
	}

	if suppressed {
		return
	}

	if lines == nil {
		fmt.Printf("%s\n", txt)
		return
	}

	if uint32(len(txt)) >= size {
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

		if i+partialLine < size {
			clearSpace(i)

			var linebegin uint32
			if partialLine != 0 {
				linebegin = partialLine
			} else {
				linebegin = tail
			}

			copyIn([]byte(txt[:i]))

			var j uint32
			if tail == 0 {
				j = size - 1
			} else {
				j = tail - 1
			}
			buf[j] = 0

			if tail < linebegin {
				stitch = qtext.CString(slices.Concat(buf[linebegin:], buf[:tail]))
			}

			layoutLine(linebegin)
		}

		partialLine = 0
		txt = txt[i:]
	}

	if txt != "" {
		i := uint32(len(txt))
		if i+partialLine < size {
			if partialLine == 0 {
				partialLine = tail
			}
			clearSpace(i + 1)
			copyIn([]byte(txt))
			buf[tail] = 0
		}
	}
}

// ScrollUp moves the view back by up to numlines.
func ScrollUp(numlines uint32) {
	distance := int32(display - first)
	if distance < 0 {
		distance += int32(maxLines)
	}
	if numlines > uint32(distance) {
		numlines = uint32(distance)
	}
	display -= numlines
	display %= maxLines
}

// ScrollDown moves the view forward by up to numlines.
func ScrollDown(numlines uint32) {
	distance := int32(last - display)
	if distance < 0 {
		distance += int32(maxLines)
	}
	if numlines > uint32(distance) {
		numlines = uint32(distance)
	}
	display += numlines
	display %= maxLines
}

// Home moves the view to the oldest line.
func Home() {
	display = first
}

// End moves the view to the newest line.
func End() {
	display = last
}
