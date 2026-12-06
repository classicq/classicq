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

package qtext

import (
	"strings"
)

const (
	MaxQPath  = 64  // max length of a quake game pathname
	MaxOSPath = 128 // max length of a filesystem pathname
)

// ParseInt parses a number the way Quake does: decimal, hex after 0x, or
// a character after a quote. It stops at the first byte that does not fit.
func ParseInt(str string) int {
	var val int32
	var sign int32
	i := 0

	if At(str, i) == '-' {
		sign = -1
		i++
	} else {
		sign = 1
	}

	// check for hex
	if At(str, i) == '0' && (At(str, i+1) == 'x' || At(str, i+1) == 'X') {
		i += 2
		for {
			c := At(str, i)
			i++
			if c >= '0' && c <= '9' {
				val = (val << 4) + int32(c) - '0'
			} else if c >= 'a' && c <= 'f' {
				val = (val << 4) + int32(c) - 'a' + 10
			} else if c >= 'A' && c <= 'F' {
				val = (val << 4) + int32(c) - 'A' + 10
			} else {
				return int(val * sign)
			}
		}
	}

	// check for character
	if At(str, i) == '\'' {
		return int(sign * int32(At(str, i+1)))
	}

	// assume decimal
	for {
		c := At(str, i)
		i++
		if c < '0' || c > '9' {
			return int(val * sign)
		}
		val = val*10 + int32(c) - '0'
	}
}

// ParseFloat parses like ParseInt and also takes a decimal point.
func ParseFloat(str string) float32 {
	var val float64
	var sign int
	i := 0

	if At(str, i) == '-' {
		sign = -1
		i++
	} else {
		sign = 1
	}

	// check for hex
	if At(str, i) == '0' && (At(str, i+1) == 'x' || At(str, i+1) == 'X') {
		i += 2
		for {
			c := At(str, i)
			i++
			if c >= '0' && c <= '9' {
				val = (val * 16) + float64(c) - '0'
			} else if c >= 'a' && c <= 'f' {
				val = (val * 16) + float64(c) - 'a' + 10
			} else if c >= 'A' && c <= 'F' {
				val = (val * 16) + float64(c) - 'A' + 10
			} else {
				return float32(val * float64(sign))
			}
		}
	}

	// check for character
	if At(str, i) == '\'' {
		return float32(sign * int(At(str, i+1)))
	}

	// assume decimal
	decimal := -1
	total := 0
	for {
		c := At(str, i)
		i++
		if c == '.' {
			decimal = total
			continue
		}
		if c < '0' || c > '9' {
			break
		}
		val = val*10 + float64(c) - '0'
		total++
	}

	if decimal == -1 {
		return float32(val * float64(sign))
	}
	for total > decimal {
		val /= 10
		total--
	}

	return float32(val * float64(sign))
}

// Hash returns the bucket of a name in the cvar, command and alias
// tables. It ignores case.
func Hash(name string) int {
	var v uint32
	for i := 0; i < len(name); i++ {
		v += uint32(name[i]) &^ 32 // make it case insensitive
	}
	return int(v % 32)
}

// FileName returns the part of pathname after the last slash.
func FileName(pathname string) string {
	last := 0
	for i := 0; i < len(pathname); i++ {
		if pathname[i] == '/' {
			last = i + 1
		}
	}
	return pathname[last:]
}

// StripExt returns s without its extension.
func StripExt(s string) string {
	if dot := strings.LastIndexByte(s, '.'); dot >= 0 {
		return s[:dot]
	}
	return s
}

// TruncateStripExt is StripExt with the result cut to fit a buffer of
// maxlength bytes including the NUL.
func TruncateStripExt(in string, maxlength int) string {
	if dot := strings.LastIndexByte(in, '.'); dot >= 0 && dot+1 < maxlength {
		maxlength = dot + 1
	}
	return Truncate(in, maxlength)
}

// Ext returns the extension without the dot, "" when there is none.
func Ext(in string) string {
	dot := strings.LastIndexByte(in, '.')
	if dot < 0 {
		return ""
	}
	ext := in[dot+1:]
	if len(ext) > 7 {
		ext = ext[:7]
	}
	return ext
}

// DefaultExt appends extension, dot included, when path has none.
func DefaultExt(path, extension string, path_size int) string {
	for i := len(path) - 1; i > 0 && path[i] != '/'; i-- {
		if path[i] == '.' {
			return path // it has an extension
		}
	}
	return Append(path, extension, path_size)
}

// ForceExt appends extension, dot included, unless path already ends with
// it. A different extension is kept and the new one added after it.
func ForceExt(path, extension string) string {
	if strings.HasSuffix(path, extension) {
		return path
	}
	return Append(path, extension, MaxOSPath)
}

const maxToken = 1024

// Parse takes the next token off data: a quoted string or a run of
// characters up to the next space, after any whitespace and // comments.
// ok is false at the end of the data.
func Parse(data string) (token, rest string, ok bool) {
	var c byte
	i := 0
	buf := make([]byte, 0, 64)

skipwhite:
	for {
		c = At(data, i)
		if !(c == ' ' || c == '\t' || c == '\r' || c == '\n') {
			break
		}
		i++
	}

	if c == 0 {
		return "", "", false
	}

	// skip // comments
	if c == '/' && At(data, i+1) == '/' {
		for At(data, i) != 0 && At(data, i) != '\n' {
			i++
		}
		goto skipwhite
	}

	// handle quoted strings specially
	if c == '"' {
		i++
		for len(buf) < maxToken-1 {
			c = At(data, i)
			i++
			if c == '"' || c == 0 {
				if c == 0 {
					i--
				}
				return string(buf), data[i:], true
			}
			buf = append(buf, c)
		}
	}

	if len(buf) < maxToken-1 {
		// parse a regular word
		for {
			buf = append(buf, c)
			i++
			if len(buf) >= maxToken-1 {
				break
			}
			c = At(data, i)
			if !(c != 0 && c != ' ' && c != '\t' && c != '\n' && c != '\r') {
				break
			}
		}
	}

	return string(buf), data[i:], true
}
