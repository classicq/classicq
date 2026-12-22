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
	"strings"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/qtext"
)

// Size limits of info strings.
const (
	MaxInfoString       = 196
	MaxServerInfoString = 512
	MaxLocalInfoString  = 32768
)

// Info is a run of \key\value pairs, the form userinfo and serverinfo are
// sent in.
type Info string

// Value returns the value of key, or "" when the key is not there.
func (info Info) Value(key string) string {
	s := string(info)
	i := 0
	if qtext.At(s, i) == '\\' {
		i++
	}
	for {
		start := i
		for qtext.At(s, i) != '\\' {
			if qtext.At(s, i) == 0 {
				return ""
			}
			i++
		}
		k := s[start:i]
		i++

		start = i
		for qtext.At(s, i) != '\\' && qtext.At(s, i) != 0 {
			i++
		}
		value := s[start:i]

		if key == k {
			return value
		}

		if qtext.At(s, i) == 0 {
			return ""
		}
		i++
	}
}

// Remove returns the info without key.
func (info Info) Remove(key string) Info {
	if strings.Contains(key, "\\") {
		console.Printf("Can't use a key with a \\\n")
		return info
	}

	s := string(info)
	i := 0
	for {
		start := i
		if qtext.At(s, i) == '\\' {
			i++
		}
		keyStart := i
		for qtext.At(s, i) != '\\' {
			if qtext.At(s, i) == 0 {
				return info
			}
			i++
		}
		k := s[keyStart:i]
		i++

		for qtext.At(s, i) != '\\' && qtext.At(s, i) != 0 {
			i++
		}

		if key == k {
			return Info(s[:start] + s[i:])
		}

		if qtext.At(s, i) == 0 {
			return info
		}
	}
}

// RemovePrefixed returns the info without the keys that start with prefix.
func (info Info) RemovePrefixed(prefix byte) Info {
	s := string(info)
	i := 0
	for {
		if qtext.At(s, i) == '\\' {
			i++
		}
		keyStart := i
		for qtext.At(s, i) != '\\' {
			if qtext.At(s, i) == 0 {
				return Info(s)
			}
			i++
		}
		k := s[keyStart:i]
		i++

		for qtext.At(s, i) != '\\' && qtext.At(s, i) != 0 {
			i++
		}

		if qtext.At(k, 0) == prefix {
			s = string(Info(s).Remove(k))
			i = 0
		}

		if qtext.At(s, i) == 0 {
			return Info(s)
		}
	}
}

// SetStar returns the info with key set to value, or without key when value
// is empty. A pair that is not allowed or does not fit in maxSize is reported
// on the console and nothing is set.
func (info Info) SetStar(key, value string, maxSize int) Info {
	if strings.Contains(key, "\\") || strings.Contains(value, "\\") {
		console.Printf("Can't use keys or values with a \\\n")
		return info
	}

	if strings.Contains(key, "\"") || strings.Contains(value, "\"") {
		console.Printf("Can't use keys or values with a \"\n")
		return info
	}

	if len(key) > 63 || len(value) > 63 {
		console.Printf("Keys and values must be < 64 characters.\n")
		return info
	}

	if v := info.Value(key); v != "" {
		// key exists, make sure we have enough room for new value, if we
		// don't, don't change it!
		if len(value)-len(v)+len(info) >= maxSize {
			console.Printf("Info string length exceeded\n")
			return info
		}
	}

	s := info.Remove(key)
	if value == "" {
		return s
	}

	pair := "\\" + key + "\\" + value

	if len(pair)+len(s) >= maxSize {
		console.Printf("Info string length exceeded\n")
		return s
	}

	// only copy ascii values
	out := []byte(s)
	for i := 0; i < len(pair); i++ {
		if pair[i] > 13 {
			out = append(out, pair[i])
		}
	}
	return Info(out)
}

// Set is SetStar for keys the user may set: the * keys belong to the server
// and are refused.
func (info Info) Set(key, value string, maxSize int) Info {
	if qtext.At(key, 0) == '*' {
		console.Printf("Can't set * keys\n")
		return info
	}
	return info.SetStar(key, value, maxSize)
}

const infoKeyWidth = 20

// Print prints the pairs on the console, one to a line.
func (info Info) Print() {
	s := string(info)
	i := 0
	if qtext.At(s, i) == '\\' {
		i++
	}
	for qtext.At(s, i) != 0 {
		start := i
		for qtext.At(s, i) != 0 && qtext.At(s, i) != '\\' {
			i++
		}
		key := s[start:i]
		if len(key) < infoKeyWidth {
			key += strings.Repeat(" ", infoKeyWidth-len(key))
		}
		console.Printf("%s", key)

		if qtext.At(s, i) == 0 {
			console.Printf("MISSING VALUE\n")
			return
		}

		i++
		start = i
		for qtext.At(s, i) != 0 && qtext.At(s, i) != '\\' {
			i++
		}
		value := s[start:i]
		if qtext.At(s, i) != 0 {
			i++
		}
		console.Printf("%s\n", value)
	}
}
