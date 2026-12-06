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

/*
=====================================================================
  INFO STRINGS
=====================================================================
*/

// Searches the string for the given key and returns the associated value,
// or an empty string.
func Info_ValueForKey(s, key string) string {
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
		pkey := s[start:i]
		i++

		start = i
		for qtext.At(s, i) != '\\' && qtext.At(s, i) != 0 {
			i++
		}
		value := s[start:i]

		if key == pkey {
			return value
		}

		if qtext.At(s, i) == 0 {
			return ""
		}
		i++
	}
}

func Info_RemoveKey(s, key string) string {
	if strings.Contains(key, "\\") {
		console.Printf("Can't use a key with a \\\n")
		return s
	}

	i := 0
	for {
		start := i
		if qtext.At(s, i) == '\\' {
			i++
		}
		kstart := i
		for qtext.At(s, i) != '\\' {
			if qtext.At(s, i) == 0 {
				return s
			}
			i++
		}
		pkey := s[kstart:i]
		i++

		for qtext.At(s, i) != '\\' && qtext.At(s, i) != 0 {
			i++
		}

		if key == pkey {
			return s[:start] + s[i:]
		}

		if qtext.At(s, i) == 0 {
			return s
		}
	}
}

func Info_RemovePrefixedKeys(start string, prefix byte) string {
	s := start
	i := 0
	for {
		if qtext.At(s, i) == '\\' {
			i++
		}
		kstart := i
		for qtext.At(s, i) != '\\' {
			if qtext.At(s, i) == 0 {
				return s
			}
			i++
		}
		pkey := s[kstart:i]
		i++

		for qtext.At(s, i) != '\\' && qtext.At(s, i) != 0 {
			i++
		}

		if qtext.At(pkey, 0) == prefix {
			s = Info_RemoveKey(s, pkey)
			i = 0
		}

		if qtext.At(s, i) == 0 {
			return s
		}
	}
}

func Info_SetValueForStarKey(s, key, value string, maxsize int) string {
	if strings.Contains(key, "\\") || strings.Contains(value, "\\") {
		console.Printf("Can't use keys or values with a \\\n")
		return s
	}

	if strings.Contains(key, "\"") || strings.Contains(value, "\"") {
		console.Printf("Can't use keys or values with a \"\n")
		return s
	}

	if len(key) > 63 || len(value) > 63 {
		console.Printf("Keys and values must be < 64 characters.\n")
		return s
	}

	if v := Info_ValueForKey(s, key); v != "" {
		// key exists, make sure we have enough room for new value, if we
		// don't, don't change it!
		if len(value)-len(v)+len(s) >= maxsize {
			console.Printf("Info string length exceeded\n")
			return s
		}
	}

	s = Info_RemoveKey(s, key)
	if value == "" {
		return s
	}

	pair := "\\" + key + "\\" + value

	if len(pair)+len(s) >= maxsize {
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
	return string(out)
}

func Info_SetValueForKey(s, key, value string, maxsize int) string {
	if qtext.At(key, 0) == '*' {
		console.Printf("Can't set * keys\n")
		return s
	}
	return Info_SetValueForStarKey(s, key, value, maxsize)
}

const INFO_PRINT_FIRST_COLUMN_WIDTH = 20

func Info_Print(s string) {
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
		if len(key) < INFO_PRINT_FIRST_COLUMN_WIDTH {
			key += strings.Repeat(" ", INFO_PRINT_FIRST_COLUMN_WIDTH-len(key))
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
