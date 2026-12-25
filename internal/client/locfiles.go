// Copyright (C) 2000-2003       Anton Gavrilov, A Nourai
// Copyright (C) 2005-2012 Mark Olsen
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

package client

import (
	"fmt"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
)

type location struct {
	coord qmath.Vec3
	name  string
	next  *location
}

func (c *Client) clearLocs() {
	c.locations = nil
}

func (c *Client) addLocNode(coord qmath.Vec3, name string) {
	var newNode, node *location

	newNode = &location{}
	newNode.name = name
	newNode.next = nil
	newNode.coord = coord

	if c.locations == nil {
		c.locations = newNode
		return
	}

	for node = c.locations; node.next != nil; node = node.next {
	}

	node.next = newNode
}

func locSkipBlanks(buf []byte, p *int) {
	for byteAt(buf, *p) == ' ' || byteAt(buf, *p) == '\t' || byteAt(buf, *p) == '\r' {
		*p++
	}
}

func locSkipToEOL(buf []byte, p *int) {
	for byteAt(buf, *p) != '\n' && byteAt(buf, *p) != 0 {
		*p++
	}
	if byteAt(buf, *p) == '\n' {
		*p++
	}
}

// at for a byte buffer: 0 past the end, like the NUL FS_LoadFile appends in C
func byteAt(b []byte, i int) byte {
	if i < len(b) {
		return b[i]
	}
	return 0
}

func (c *Client) loadLocFile(path string, quiet bool) bool {
	var buf []byte
	var p int
	var locName string
	var location []byte
	var n, sign, line, numEntries int
	var overflow bool
	var coord qmath.Vec3

	if path == "" {
		return false
	}

	locName = "locs/"
	if len(path)+len(locName)+2+4 > qtext.MaxOSPath {
		console.Printf("TP_LoadLocFile: path name > MAX_OSPATH\n")
		return false
	}
	locName = qtext.Append(locName, path, qtext.MaxOSPath)
	locName = qtext.DefaultExt(locName, ".loc", qtext.MaxOSPath)

	if buf = fs.Load(locName); buf == nil {
		if !quiet {
			console.Printf("Could not load %s\n", locName)
		}

		return false
	}

	c.clearLocs()
	numEntries = 0

	// Parse the whole file now
	p = 0
	line = 0

	for {
		line++
		locSkipBlanks(buf, &p)

		if byteAt(buf, p) == 0 {
			break
		} else if buf[p] == '\n' {
			p++
			continue
		} else if buf[p] == '/' && byteAt(buf, p+1) == '/' {
			locSkipToEOL(buf, &p)
			continue
		}

		// parse three ints
		for i := range 3 {
			n = 0
			sign = 1
		parse:
			for {
				if byteAt(buf, p) == 0 {
					break
				}

				ch := buf[p]
				p++
				switch ch {
				case ' ', '\t':
					break parse
				case '-':
					if n != 0 {
						console.Printf("Locfile error (line %d): unexpected '-'\n", line)
						locSkipToEOL(buf, &p)
						continue
					}
					sign = -1
				case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
					n = n*10 + int(ch-'0')
				default: // including eol or eof
					console.Printf("Locfile error (line %d): couldn't parse coords\n", line)
					locSkipToEOL(buf, &p)
					continue
				}
			}
			n *= sign
			coord[i] = float32(float64(n) / 8.0)

			locSkipBlanks(buf, &p)
		}

		if byteAt(buf, p) == 0 {
			break
		}

		// parse location name
		overflow = false
		location = location[:0]
	name:
		for {
			switch ch := byteAt(buf, p); ch {
			case '\r':
				p++
			case '\n', 0:
				c.addLocNode(coord, string(location))
				numEntries++
				if ch == '\n' {
					p++
				}

				break name
			default:
				if len(location) < maxLocName-1 {
					location = append(location, ch)
				} else if !overflow {
					overflow = true
					console.Printf("Locfile warning (line %d): truncating loc name to %d chars\n", line, maxLocName-1)
				}
				p++
			}
		}
	}

	if numEntries != 0 {
		if !quiet {
			console.Printf("Loaded locfile \"%s\" (%d loc points)\n", qtext.FileName(locName), numEntries)
		}
	} else {
		c.clearLocs()
		if !quiet {
			console.Printf("Locfile \"%s\" was empty\n", qtext.FileName(locName))
		}
	}

	return true
}

func (c *Client) loadLocFileCommand() {
	if qtext.Argc() != 2 {
		console.Printf("loadloc <filename> : load a loc file\n")
		return
	}
	c.loadLocFile(qtext.Argv(1), false)
}

type locMacro struct {
	macro string
	val   string
}

var locMacros = []locMacro{
	{"ssg", "ssg"},
	{"ng", "ng"},
	{"sng", "sng"},
	{"gl", "gl"},
	{"rl", "rl"},
	{"lg", "lg"},
	{"separator", "-"},
	{"ga", "ga"},
	{"ya", "ya"},
	{"ra", "ra"},
	{"quad", "quad"},
	{"pent", "pent"},
	{"ring", "ring"},
	{"suit", "suit"},
	{"mh", "mega"},
}

var numLocMacros = len(locMacros)

func (c *Client) locationName(origin qmath.Vec3) string {
	var in string
	var ii int
	var out []byte
	var value string
	var i int
	var dist, minDist float32
	var vec qmath.Vec3
	var best *location
	var v *cvar.Var

	if c.locations == nil || c.Session.State != Active {
		return nameSomeplace.String()
	}

	if c.locationNameRecursive {
		return ""
	}

	best = nil
	minDist = 0

	for node := c.locations; node != nil; node = node.next {
		vec = qmath.Sub(origin, node.coord)
		dist = vec[0]*vec[0] + vec[1]*vec[1] + vec[2]*vec[2]
		if best == nil || dist < minDist {
			best = node
			minDist = dist
		}
	}

	in = best.name
	for ii < len(in) && len(out) < maxLocName-1 {
		if qtext.CompareFoldN(in[ii:], "$loc_name_", 10) == 0 {
			ii += 10
			for i = 0; i < numLocMacros; i++ {
				if qtext.CompareFoldN(in[ii:], locMacros[i].macro, uint(len(locMacros[i].macro))) == 0 {
					if v = cvar.Find(fmt.Sprintf("loc_name_%s", locMacros[i].macro)); v != nil {
						value = v.String()
					} else {
						value = locMacros[i].val
					}
					if len(out) >= maxLocName-len(value)-1 {
						goto doneLocMacros
					}
					out = append(out, value...)
					ii += len(locMacros[i].macro)
					break
				}
			}
			if i == numLocMacros {
				if len(out) >= maxLocName-10-1 {
					goto doneLocMacros
				}
				out = append(out, "$loc_name_"...)
			}
		} else {
			out = append(out, in[ii])
			ii++
		}
	}
doneLocMacros:

	c.locationNameRecursive = true
	buf := cmd.Expand(string(out), 1024)
	c.locationNameRecursive = false

	return buf
}
