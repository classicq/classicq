// Copyright (C) 2001-2002       A Nourai
// Copyright (C) 2006-2008, 2010-2011 Mark Olsen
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
// See the included (GNU.txt) GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program; if not, write to the Free Software
// Foundation, Inc., 59 Temple Place - Suite 330, Boston, MA  02111-1307, USA.

package qtext

import (
	"fmt"
	"strconv"
	"strings"
	"unsafe"
)

// ValidFileName reports whether s is safe to use as a file name: plain
// ASCII, no wildcards and no way up the directory tree.
func ValidFileName(s string) bool {
	const badchars = "?*:<>\""

	if s == "" {
		return false
	}

	if strings.Contains(s, "../") || strings.Contains(s, "..\\") {
		return false
	}

	for i := 0; i < len(s); i++ {
		if s[i] < 32 || s[i] >= 127 || strings.IndexByte(badchars, s[i]) >= 0 {
			return false
		}
	}
	return true
}

// InvalidFileNameMsg returns the console message for a name ValidFileName
// rejects.
func InvalidFileNameMsg(s string) string {
	return Truncate(fmt.Sprintf("%s is not a valid filename (?*:<>\" are illegal characters)\n", s), 192)
}

// CleanFileName turns backslashes into slashes and drops a leading slash.
func CleanFileName(s string) string {
	s = strings.ReplaceAll(s, "\\", "/")
	if At(s, 0) == '/' {
		s = s[1:]
	}
	return s
}

func isHex(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return 0
}

func validColorInfo(s string, i int) bool {
	return isHex(At(s, i)) && isHex(At(s, i+1)) && isHex(At(s, i+2))
}

// ColoredLen returns the visible length of a string with &cRGB and &r
// colour codes.
func ColoredLen(s string) int {
	count := 0
	i := 0
	for At(s, i) != 0 {
		if s[i] == '&' && At(s, i+1) == 'c' && validColorInfo(s, i+2) {
			i += 5
		} else if s[i] == '&' && At(s, i+1) == 'r' {
			i += 2
		} else {
			i++
			count++
		}
	}
	return count
}

// ColoredOffset returns the byte offset after maxlen visible characters;
// lastcolour, when not nil, receives the colour in effect there.
func ColoredOffset(s string, maxlen uint, lastcolour *uint16) int {
	count := uint(0)
	i := 0
	var colour uint16 = 0x0fff

	for At(s, i) != 0 && count != maxlen {
		if s[i] == '&' && At(s, i+1) == 'c' && validColorInfo(s, i+2) {
			if lastcolour != nil {
				colour = uint16(hexVal(s[i+2])<<8 | hexVal(s[i+3])<<4 | hexVal(s[i+4]))
			}
			i += 5
		} else if s[i] == '&' && At(s, i+1) == 'r' {
			i += 2
		} else {
			i++
			count++
		}
	}

	if lastcolour != nil {
		*lastcolour = colour
	}

	return i
}

// ParseRGB parses "rgb:r,g,b" (case insensitive, up to the first space)
// into rgb.
func ParseRGB(source string, rgb *[3]float32) bool {
	var desc []byte

	for i := 0; i < len(source) && source[i] != ' ' && i+1 < 64; i++ {
		if source[i] >= 'A' && source[i] <= 'Z' {
			desc = append(desc, 'a'+(source[i]-'A'))
		} else {
			desc = append(desc, source[i])
		}
	}

	if !(len(desc) >= 4 && desc[0] == 'r' && desc[1] == 'g' && desc[2] == 'b' && desc[3] == ':') {
		return false
	}
	rest := string(desc[4:])

	// strtod must consume each field whole
	parse := func(s string) (float32, bool) {
		f, err := strconv.ParseFloat(s, 64)
		return float32(f), err == nil
	}

	p := strings.IndexByte(rest, ',')
	if p <= 0 {
		return false
	}
	v, ok := parse(rest[:p])
	rgb[0] = v
	if !ok {
		return false
	}
	rest = rest[p+1:]

	p = strings.IndexByte(rest, ',')
	if p <= 0 {
		return false
	}
	v, ok = parse(rest[:p])
	rgb[1] = v
	if !ok {
		return false
	}
	rest = rest[p+1:]

	if rest == "" {
		return false
	}
	v, ok = parse(rest)
	rgb[2] = v
	return ok
}

var hourBuf [8]byte

// HourString formats seconds as hh:mm:ss. The HUD asks every frame, so the
// result shares one buffer and is valid until the next call.
func HourString(print_time int) string {
	tens_hours := (print_time / 36000) % 10
	hours := (print_time / 3600) % 10
	tens_minutes := (print_time / 600) % 6
	minutes := (print_time / 60) % 10
	tens_seconds := (print_time / 10) % 6
	seconds := print_time % 10
	b := strconv.AppendInt(hourBuf[:0], int64(tens_hours), 10)
	b = strconv.AppendInt(b, int64(hours), 10)
	b = append(b, ':')
	b = strconv.AppendInt(b, int64(tens_minutes), 10)
	b = strconv.AppendInt(b, int64(minutes), 10)
	b = append(b, ':')
	b = strconv.AppendInt(b, int64(tens_seconds), 10)
	b = strconv.AppendInt(b, int64(seconds), 10)
	return unsafe.String(&b[0], len(b))
}

// IndexFold returns the index of little in big, ignoring ASCII case,
// or -1.
func IndexFold(big, little string) int {
	if little == "" {
		return 0
	}

	up := func(c byte) byte {
		if c >= 'a' && c <= 'z' {
			return c - 32
		}
		return c
	}

	for pos := 0; pos < len(big); pos++ {
		if up(big[pos]) == up(little[0]) {
			i, j := pos+1, 1
			for i < len(big) && j < len(little) && up(big[i]) == up(little[j]) {
				i++
				j++
			}
			if j == len(little) {
				return pos
			}
		}
	}

	return -1
}
