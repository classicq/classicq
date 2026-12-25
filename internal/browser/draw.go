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
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unsafe"

	"github.com/classicq/classicq/internal/qtext"
)

func (b *Browser) drawBackground() {
	b.renderer.Fill(0, 0, int(b.renderer.ConWidth), int(b.renderer.ConHeight), int(backgroundColor.Float()))
}

func (b *Browser) drawServers(now float64) {
	var k, i, x, y, z int
	var offset int
	var hostname, mapName string
	var server *serverInfo

	if b.serverInsert {
		b.drawServerInsert()
		return
	}

	if b.serverCount == 0 {
		return
	}

	tab := b.activeTab
	if tab == nil {
		return
	}
	playerSpace := 0

	// Header
	var str string
	b.row = b.row[:0]
	k = 0
	for x = 0; x < tab.columnCount; x++ {
		b.rowText(&k, columnNames[tab.columns[x].kind], tab.columns[x].width)

		if k >= 512 {
			break
		}
	}
	b.renderer.DrawColoredString(8, 16, b.rowString(), false)

	if b.playerSearch || b.textSearch {
		kind := "player search"
		if b.textSearch {
			kind = "text search"
		}
		str = qtext.Snprintf(512, "Server: %*d/%*d - %s: ", b.countWidth, tab.position+1, b.countWidth, tab.serverCount, kind)
		i = len(str)
		b.renderer.DrawString(8, 8, str)
		x = 1
		if tab.playerFilter != "" || tab.textFilter != "" {
			s := tab.playerFilter
			if tab.textFilter != "" {
				s = tab.textFilter
			}
			x = len(s)
			if x == 0 {
				x = 1
			} else {
				x += 1
			}

			if b.playerSearch || b.textSearch {
				b.renderer.Fill(8+i*8, 8, x*8, 8, 55)
			}
			b.renderer.DrawString(8+i*8, 8, s)
		} else {
			if b.playerSearch || b.textSearch {
				b.renderer.Fill(8+i*8, 8, x*8, 8, 55)
			}
		}

		if b.playerSearch && !b.textSearch {
			if b.playerSearchBlink < now {
				b.renderer.DrawCharacter(8+i*8+b.playerSearchPos*8, 8, 11)
			}

			if b.playerSearchBlink+float64(float32(0.2)) < now {
				b.playerSearchBlink = now + float64(float32(0.2))
			}
		}

		if b.textSearch {
			if b.textSearchBlink < now {
				b.renderer.DrawCharacter(8+i*8+b.textSearchPos*8, 8, 11)
			}

			if b.textSearchBlink+float64(float32(0.2)) < now {
				b.textSearchBlink = now + float64(float32(0.2))
			}
		}
	} else {
		b.renderer.DrawString(8, 8, qtext.Scratchf(1024, "Server: %*d/%*d ", b.countWidth, tab.position+1, b.countWidth, tab.serverCount))
	}

	if tab.serverCount == 0 {
		return
	}

	lineSpace := int(b.renderer.ConHeight)/8 - 4
	if playerDrawing.Float() == 1 {
		if tab.serverIndex == nil {
			z = tab.position
		} else {
			z = tab.serverIndex[tab.position]
		}

		if b.servers[z].numPlayers != 0 || b.servers[z].numSpectators != 0 {
			playerSpace = int(b.servers[z].numSpectators + b.servers[z].numPlayers + 1)
		}
		z = 0
	}

	x = 0
	if tab.serverCount > lineSpace {
		x = int(float32(tab.position) - float32(lineSpace)/2.0)
		if x < 0 {
			x = 0
			offset = tab.position
		} else if x > tab.serverCount-lineSpace {
			x = tab.serverCount - lineSpace
			offset = lineSpace - (tab.serverCount - tab.position)
		} else {
			offset = tab.position - x
		}
	} else {
		offset = tab.position
	}

	offset += z
	y = x + 1

	for i = 0; x < tab.serverCount && i < lineSpace; i, x = i+1, x+1 {
		if tab.serverIndex == nil {
			z = x
		} else {
			z = tab.serverIndex[x]
		}
		server = b.servers[z]

		if server.hostname == nil {
			hostname = server.addr.String()
		} else {
			hostname = *server.hostname
		}

		if server.mapName == nil {
			mapName = " "
		} else {
			mapName = *server.mapName
		}

		if colorRows.Float() == 1 {
			if server.maxClients == server.numPlayers {
				if server.maxSpectators == server.numSpectators {
					b.renderer.Fill(0, 24+i*8, int(b.renderer.ConWidth), 8, int(colorFull.Float()))
				} else {
					b.renderer.Fill(0, 24+i*8, int(b.renderer.ConWidth), 8, int(colorSpecable.Float()))
				}
			} else if server.maxClients > server.numPlayers && server.numPlayers > 0 {
				b.renderer.Fill(0, 24+i*8, int(b.renderer.ConWidth), 8, int(colorFree.Float()))
			} else if server.numPlayers == 0 {
				b.renderer.Fill(0, 24+i*8, int(b.renderer.ConWidth), 8, int(colorEmpty.Float()))
			}
		}

		if server == b.selected {
			b.renderer.Fill(0, 24+i*8, int(b.renderer.ConWidth), 9, 171)
		}

		b.row = b.row[:0]

		k = 0
		for col := 0; col < tab.columnCount; col++ {
			length := tab.columns[col].width
			switch tab.columns[col].kind {
			case columnPing:
				b.rowInt(&k, int32(server.pingTime/1000), length, ' ')
			case columnPlayers:
				b.rowInt(&k, int32(server.numPlayers), 3, '/')
				b.rowInt(&k, int32(server.maxClients), 3, ' ')
			case columnMap:
				b.rowText(&k, mapName, length)
			case columnHostname:
				b.rowText(&k, hostname, length)
			}

			if k >= 512 {
				break
			}
		}

		b.renderer.DrawString(8, 24+i*8, b.rowString())

		y++
	}
	b.renderer.DrawString(0, 24+offset*8, ">")

	if b.serverCount == 0 {
		return
	}

	if tab.position < 0 || tab.position >= tab.serverCount {
		return
	}

	if tab.serverIndex != nil {
		x = tab.position
		x = tab.serverIndex[x]
		if x > int(b.serverCount) {
			return
		}
		server = b.servers[x]
	} else {
		if tab.position > int(b.serverCount) {
			return
		}
		server = b.servers[tab.position]
	}

	if server == nil {
		return
	}

	if playerDrawing.Float() == 1 {
		if server.numPlayers == 0 && server.numSpectators == 0 {
			return
		}
		y = (lineSpace - playerSpace) + 3
		if y < offset+3 {
			y = offset + 1 + 3
		}

		b.renderer.Fill(0, y*8, int(b.renderer.ConWidth), playerSpace*8, 113)
		b.renderer.Fill(0, y*8, int(b.renderer.ConWidth), 8, 20)
		b.renderer.DrawString(0, y*8, "ping time frags team")
		y++

		sorted := b.sortedPlayers[:0]
		for i := range int(server.numPlayers) {
			sorted = append(sorted, &server.players[i])
		}
		b.sortedPlayers = sorted

		if server.teamplay > 0 {
			slices.SortStableFunc(sorted, comparePlayersByTeam)
		} else {
			slices.SortStableFunc(sorted, comparePlayers)
		}

		for _, player := range sorted {
			if player.name != nil {
				b.renderer.Fill((5+5)*8, y*8, 5*8, 4, paletteColor(int(int32(player.topColor))))
				b.renderer.Fill((5+5)*8, y*8+4, 5*8, 4, paletteColor(int(int32(player.bottomColor))))
				team := " "
				if player.team != nil {
					team = *player.team
				}
				b.renderer.DrawColoredString(0, y*8, qtext.Scratchf(1024, "%4d %4d %4d  %4.4s&cFFF  %s", int32(player.ping), int32(player.time), int32(player.frags), team, *player.name), false)
				y++
			}
		}

		for i := range server.spectators {
			spectator := &server.spectators[i]
			if spectator.name != nil {
				b.renderer.DrawColoredString(0, y*8, qtext.Scratchf(1024, "%4d %4d &cF20s&cF50p&cF80e&c883c&cA85t&c668a&c55At&c33Bo&c22Dr&cFFF   %s", int32(-spectator.ping), int32(-spectator.time), *spectator.name), false)
				y++
			}
		}
	}
}

func (b *Browser) rowString() string {
	if len(b.row) == 0 {
		return ""
	}
	return unsafe.String(&b.row[0], len(b.row))
}

// "%-*.*s " with width as both the precision and the field width
func (b *Browser) rowText(k *int, s string, width int) {
	if len(s) > width {
		s = s[:width]
	}
	*k += width + 1
	b.row = append(b.row, s...)
	for n := len(s); n < width; n++ {
		b.row = append(b.row, ' ')
	}
	b.row = append(b.row, ' ')
	b.row = b.row[:min(len(b.row), 511)]
}

// "%*d" followed by sep
func (b *Browser) rowInt(k *int, v int32, width int, sep byte) {
	*k += max(decimalWidth(v), width) + 1
	b.row = append(qtext.AppendPadInt(b.row, int64(v), width), sep)
	b.row = b.row[:min(len(b.row), 511)]
}

func decimalWidth(v int32) int {
	var tmp [12]byte
	return len(strconv.AppendInt(tmp[:0], int64(v), 10))
}

func comparePlayersByTeam(x, y *playerInfo) int {
	if x.team != nil && y.team != nil {
		if i := strings.Compare(*x.team, *y.team); i == 0 {
			return int(int32(y.frags - x.frags))
		} else {
			return i
		}
	}

	return int(int32(y.frags - x.frags))
}

func comparePlayers(x, y *playerInfo) int {
	return int(int32(y.frags - x.frags))
}

func paletteColor(m int) int {
	m = qtext.Bound(0, m, 13)
	return 16*m + 8
}

func (b *Browser) drawServerInsert() {
	b.renderer.DrawString(8, 24, fmt.Sprintf("ip: %s", qtext.BufString(b.serverInsertIP[:], 0)))
	if b.serverInsertBox == 0 {
		b.renderer.DrawString(8+8*(b.serverInsertIPPos+3), 24, "_")
	}

	b.renderer.DrawString(8, 32, fmt.Sprintf("port: %s", qtext.BufString(b.serverInsertPort[:], 0)))
	if b.serverInsertBox == 1 {
		b.renderer.DrawString(8+8*(b.serverInsertPortPos+6), 32, "_")
	}
}

func (b *Browser) drawStatus() {
	var hint string

	if b.rescanCount == 0 {
		hint = "Ctrl+R: refresh   R: update selected"
	} else {
		hint = "Ctrl+R: full rescan   R: update selected"
	}

	line := qtext.Scratchf(512, "%-24s%s", b.status, hint)
	b.renderer.DrawString(0, int(b.renderer.ConHeight)-8, line)
}

func (b *Browser) drawHelp() {
	i := 0

	lines := func(y0 int, texts ...string) {
		for _, text := range texts {
			b.renderer.DrawString(8, y0+8*i, text)
			i++
		}
	}

	lines(0, "press arrow left/right to switch help screens", "esc to quit")
	if b.helpPage == 0 {
		lines(8, "general controls:",
			" 1->0, arrow left/right -  to switch tabs",
			" arrow up/down - to scroll, use shift/ctrl to modify jump length",
			" esc - will quit submenus, browser")
	} else if b.helpPage == 1 {
		lines(8, "server screen:",
			" ctrl + r - rescan all server",
			" r - rescan selected server",
			" enter - to join as player",
			" ctrl + enter - to join as spectator",
			" shift + enter - to join via qtv",
			" ctrl + f - start player search",
			" tab - to switch through sort mode")
	} else if b.helpPage == 2 {
		lines(8, "filter screen:",
			" insert - to add filter")
	} else if b.helpPage == 3 {
		lines(8, "insert filter screen:",
			" tab - to switch through entry boxes",
			" arrow up/down - to select compare type")
	}
}
