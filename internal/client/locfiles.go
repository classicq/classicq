// Copyright (C) 2000-2003 Anton Gavrilov, A Nourai
// Copyright (C) 2005-2012 Mark Olsen
// SPDX-License-Identifier: GPL-2.0-or-later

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

// locations is the loc file of the map: the named points that team messages
// give as the place of something.
type locations struct {
	game      *Game
	session   *Session
	mapGroups *MapGroups

	locations             *location
	locationNameRecursive bool
	lastMap               string
}

type location struct {
	coord qmath.Vec3
	name  string
	next  *location
}

func (locs *locations) clearLocs() {
	locs.locations = nil
}

func (locs *locations) addLocNode(coord qmath.Vec3, name string) {
	newNode := &location{}
	newNode.name = name
	newNode.next = nil
	newNode.coord = coord

	if locs.locations == nil {
		locs.locations = newNode
		return
	}

	var node *location
	for node = locs.locations; node.next != nil; node = node.next {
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

// byteAt reads b[i], or 0 past the end.
func byteAt(b []byte, i int) byte {
	if i < len(b) {
		return b[i]
	}
	return 0
}

func (locs *locations) loadLocFile(path string, quiet bool) bool {
	if path == "" {
		return false
	}

	locName := "locs/"
	if len(path)+len(locName)+2+4 > qtext.MaxOSPath {
		console.Printf("Loc file name too long\n")
		return false
	}
	locName = qtext.Append(locName, path, qtext.MaxOSPath)
	locName = qtext.DefaultExt(locName, ".loc", qtext.MaxOSPath)

	buf, err := fs.Load(locName)
	if err != nil {
		if !quiet {
			console.Printf("Could not load %s\n", locName)
		}

		return false
	}

	locs.clearLocs()
	numEntries := 0

	// Parse the whole file now
	p := 0
	line := 0

	var data []byte
	var coord qmath.Vec3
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
			n := 0
			sign := 1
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
		overflow := false
		data = data[:0]
	name:
		for {
			switch ch := byteAt(buf, p); ch {
			case '\r':
				p++
			case '\n', 0:
				locs.addLocNode(coord, string(data))
				numEntries++
				if ch == '\n' {
					p++
				}

				break name
			default:
				if len(data) < maxLocName-1 {
					data = append(data, ch)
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
		locs.clearLocs()
		if !quiet {
			console.Printf("Locfile \"%s\" was empty\n", qtext.FileName(locName))
		}
	}

	return true
}

// locsNewMap loads the loc file of a new map, or the one of its map group.
func (locs *locations) locsNewMap() {
	level := MapName.String()
	if level == locs.lastMap {
		return
	}

	locs.clearLocs()
	if loadLocs.Float() == 0 || locs.game.deathmatch == 0 || locs.session.DemoPlayback {
		locs.lastMap = ""
		return
	}
	if !locs.loadLocFile(fmt.Sprintf("%s.loc", level), true) {
		if group, system := locs.mapGroups.Name(level); group != "" && !system {
			locs.loadLocFile(fmt.Sprintf("%s.loc", group), true)
		}
	}
	locs.lastMap = qtext.Truncate(level, qtext.MaxQPath)
}

func (locs *locations) loadLocFileCommand() {
	if qtext.Argc() != 2 {
		console.Printf("loadloc <filename> : load a loc file\n")
		return
	}
	locs.loadLocFile(qtext.Argv(1), false)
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

func (locs *locations) locationName(origin qmath.Vec3) string {
	if locs.locations == nil || locs.session.State != Active {
		return nameSomeplace.String()
	}

	if locs.locationNameRecursive {
		return ""
	}

	var best *location
	var minDist float32

	for node := locs.locations; node != nil; node = node.next {
		vec := qmath.Sub(origin, node.coord)
		dist := vec[0]*vec[0] + vec[1]*vec[1] + vec[2]*vec[2]
		if best == nil || dist < minDist {
			best = node
			minDist = dist
		}
	}

	in := best.name
	var ii int
	var out []byte
	var value string
	var i int
	for ii < len(in) && len(out) < maxLocName-1 {
		if qtext.CompareFoldN(in[ii:], "$loc_name_", 10) == 0 {
			ii += 10
			for i = 0; i < numLocMacros; i++ {
				if qtext.CompareFoldN(in[ii:], locMacros[i].macro, uint(len(locMacros[i].macro))) == 0 {
					if v := cvar.Find(fmt.Sprintf("loc_name_%s", locMacros[i].macro)); v != nil {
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

	locs.locationNameRecursive = true
	buf := cmd.Expand(string(out), 1024)
	locs.locationNameRecursive = false

	return buf
}
