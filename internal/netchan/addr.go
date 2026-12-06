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

package netchan

import (
	"strings"

	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// parseDecimal returns the number of digits read and their value, no digits
// when the value exceeds limit.
func parseDecimal(s string, limit uint32) (int, uint32) {
	n := 0
	var value uint32
	for qtext.At(s, n) >= '0' && qtext.At(s, n) <= '9' && value <= limit {
		value *= 10
		value += uint32(s[n] - '0')
		n++
	}

	if value > limit {
		return 0, value
	}

	return n, value
}

func parseIPv4(s string, a *sys.Addr) int {
	pos := 0
	for i := 0; i < 4; i++ {
		r, value := parseDecimal(s[pos:], 255)
		if r == 0 {
			return 0
		}

		pos += r

		if i == 3 {
			if qtext.At(s, pos) != 0 && qtext.At(s, pos) != ':' {
				return 0
			}
		} else {
			if qtext.At(s, pos) != '.' {
				return 0
			}
			pos++
		}

		a.V4.IP[i] = byte(value)
	}

	a.Type = sys.IPv4

	return pos
}

func resolveHost(s string, a *sys.Addr) int {
	if s == "local" {
		a.Type = sys.Loopback
		return 5
	}

	if n := parseIPv4(s, a); n != 0 {
		return n
	}

	end := strings.IndexByte(s, ':')
	if end < 0 {
		end = len(s)
	}

	if !sys.ResolveName(s[:end], a) {
		end = 0
	}

	return end
}

// ResolveAddr fills a from "host", "host:port" or "local", looking up host
// names. Without a port it is the default server port.
func ResolveAddr(s string, a *sys.Addr) bool {
	*a = sys.Addr{}

	n := resolveHost(s, a)
	if n == 0 {
		return false
	}

	s = s[n:]

	var port uint32
	if qtext.At(s, 0) == ':' {
		s = s[1:]
		var n int
		n, port = parseDecimal(s, 65535)
		if n == 0 {
			return false
		}
		s = s[n:]
	} else {
		port = 27500
	}

	if s != "" {
		return false
	}

	if a.Type == sys.IPv4 {
		a.V4.Port = uint16(port)
	} else if a.Type == sys.IPv6 {
		a.V6.Port = uint16(port)
	} else if port != 27500 {
		return false
	}

	return true
}
