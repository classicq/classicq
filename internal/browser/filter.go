// Copyright (C) 2009 Jürgen Legler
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

package browser

import (
	"strings"

	"github.com/classicq/classicq/internal/qtext"
)

type filter struct {
	field  int
	op     int
	value  string
	number float32
}

type filterField struct {
	kind  int // 0 is a number, 1 is text
	name  string
	match func(server *serverInfo, f *filter) bool
}

const numFilterFields = 6

var filterFields = [numFilterFields]filterField{
	{0, "players", matchPlayers},
	{1, "map", matchMap},
	{1, "hostname", matchHostname},
	{0, "teamplay", matchTeamplay},
	{0, "max_clients", matchMaxClients},
	{0, "ping", matchPing},
}

var numberOperators = []string{
	"==",
	"<=",
	">=",
}

var textOperators = []string{
	"isin",
	"!isin",
}

func addFilter(tab *serverTab, key, op int, value string) {
	if tab == nil {
		return
	}

	if len(value) == 0 {
		return
	}

	f := &filter{}

	f.field = key

	f.op = op

	f.value = value

	if filterFields[key].kind == 0 {
		f.number = float32(qtext.Atof(value))
	}

	tab.filters = append(tab.filters, f)
}

func matchFilters(tab *serverTab, server *serverInfo) bool {
	for _, fe := range tab.filters {
		if !filterFields[fe.field].match(server, fe) {
			return false
		}
	}
	return true
}

func matchPlayerFilter(tab *serverTab, server *serverInfo) bool {
	return hasPlayer(tab.playerFilter, server)
}

func matchTextFilter(tab *serverTab, server *serverInfo) bool {
	return hasText(tab.textFilter, server)
}

func matchAll(tab *serverTab, server *serverInfo) bool {
	return true
}

func compareNumber(sv, fv float32, op int) bool {
	if op == 0 {
		if sv == fv {
			return true
		}
	} else if op == 1 {
		if sv <= fv {
			return true
		}
	} else if op == 2 {
		if sv >= fv {
			return true
		}
	}
	return false
}

func compareText(sv, fv string, op int) bool {
	if op == 0 {
		return strings.Contains(fv, sv)
	} else if op == 1 {
		return strings.Contains(sv, fv)
	}

	return false
}

func matchPlayers(server *serverInfo, f *filter) bool {
	return compareNumber(float32(server.numPlayers), f.number, f.op)
}

func matchMap(server *serverInfo, f *filter) bool {
	if server.mapName != nil {
		return compareText(*server.mapName, f.value, f.op)
	}
	return false
}

func matchHostname(server *serverInfo, f *filter) bool {
	if server.hostname != nil {
		return compareText(*server.hostname, f.value, f.op)
	}
	return false
}

func matchTeamplay(server *serverInfo, f *filter) bool {
	return compareNumber(float32(server.teamplay), f.number, f.op)
}

func matchMaxClients(server *serverInfo, f *filter) bool {
	return compareNumber(float32(server.maxClients), f.number, f.op)
}

func matchPing(server *serverInfo, f *filter) bool {
	return compareNumber(float32(server.pingTime/1000), f.number, f.op)
}

func hasPlayer(name string, server *serverInfo) bool {
	player := name

	if server.numPlayers == 0 && server.numSpectators == 0 {
		return false
	}

	for i := uint32(0); i < server.numPlayers; i++ {
		if server.players[i].name != nil {
			plain := removeColors(*server.players[i].name, len(*server.players[i].name))
			if qtext.IndexFold(plain, player) >= 0 {
				return true
			}
		}
	}

	for i := uint32(0); i < server.numSpectators; i++ {
		if server.spectators[i].name != nil {
			plain := removeColors(*server.spectators[i].name, len(*server.spectators[i].name))
			if qtext.IndexFold(plain, player) >= 0 {
				return true
			}
		}
	}
	return false
}

func hasText(text string, server *serverInfo) bool {
	if server.hostname != nil {
		if qtext.IndexFold(*server.hostname, text) >= 0 {
			return true
		}
	}
	if server.mapName != nil {
		if qtext.IndexFold(*server.mapName, text) >= 0 {
			return true
		}
	}
	if server.gameDir != nil {
		if qtext.IndexFold(*server.gameDir, text) >= 0 {
			return true
		}
	}
	return false
}

func removeColors(str string, size int) string {
	out := make([]byte, 0, size)

	ptr := 0
	x := 0

	for ptr < len(str) && str[ptr] != 0 && x < size {
		if str[ptr] == '&' {
			if x+1 < size {
				if ptr+1 < len(str) && str[ptr+1] == 'c' {
					if x+5 >= size {
						break
					}
					ptr += 5
					x += 5
				}
			} else {
				break
			}
		}
		out = append(out, qtext.Readable[qtext.At(str, ptr)])

		ptr++
		x++
	}

	return string(out)
}
