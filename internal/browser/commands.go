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
	"io"
	"os"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/qtext"
)

func (b *Browser) listTabsCommand() {
	for tab := b.firstTab; tab != nil; tab = tab.next {
		console.Printf("%s\n", tab.name)
	}
}

func (b *Browser) addTabCommand() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s [tab name]\n", qtext.Argv(0))
	}

	b.defaultSettings = false
	b.addTab(qtext.Argv(1))
}

func (b *Browser) deleteTabCommand() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s [tab name]\n", qtext.Argv(0))
	}

	b.deleteTabNamed(qtext.Argv(1))
}

func (b *Browser) addFilterCommand() {
	if qtext.Argc() != 5 {
		console.Printf("Usage: %s [tab name] [filter name] [filter operator] [value]\n", qtext.Argv(0))
	}

	tab := b.firstTab
	for tab != nil {
		if tab.name == qtext.Argv(1) {
			break
		}
		tab = tab.next
	}

	if tab == nil {
		console.Printf("%s: tab %s not found.\n", qtext.Argv(0), qtext.Argv(1))
		return
	}

	filter := -1

	for i := 0; i < numFilterFields; i++ {
		if filterFields[i].name == qtext.Argv(2) {
			filter = i
			break
		}
	}

	if filter == -1 {
		console.Printf("%s: filter type %s not found.\n", qtext.Argv(0), qtext.Argv(2))
		console.Printf("use sb_list_filter_types to get a list of available filters.\n")
		return
	}

	operator := -1

	var operators []string
	if filterFields[filter].kind == 0 {
		operators = numberOperators
	} else {
		operators = textOperators
	}

	for i := range operators {
		if operators[i] == qtext.Argv(3) {
			operator = i
			break
		}
	}

	if operator == -1 {
		console.Printf("%s: filter operator %s not found.\n", qtext.Argv(0), qtext.Argv(3))
		console.Printf("use sb_list_filter_types to get a list of available filters and operators.\n")
		return
	}

	b.defaultSettings = false

	addFilter(tab, filter, operator, qtext.Argv(4))
}

func (b *Browser) tabLayoutCommand() {
	if qtext.Argc() < 3 {
		console.Printf("Usage: %s tab_name [ping players map hostname]\n", qtext.Argv(0))
		return
	}

	tab := b.tabNamed(qtext.Argv(1))
	if tab == nil {
		console.Printf("could not find a tab with the name \"%s\"\n", qtext.Argv(1))
		return
	}

	for i := 2; i < qtext.Argc(); i++ {
		if qtext.Argv(i) != "ping" &&
			qtext.Argv(i) != "players" &&
			qtext.Argv(i) != "map" &&
			qtext.Argv(i) != "hostname" {
			console.Printf("%s is not a valid column type, valid types: ping players map hostname\n", qtext.Argv(i))
			return
		}
	}

	c := qtext.Argc() - 2
	tab.columnCount = c

	tab.columns = make([]column, c)

	for i := 0; i < c; i++ {
		switch qtext.Argv(2 + i) {
		case "ping":
			tab.columns[i].kind = columnPing
		case "players":
			tab.columns[i].kind = columnPlayers
		case "map":
			tab.columns[i].kind = columnMap
		case "hostname":
			tab.columns[i].kind = columnHostname
		}
	}
	b.updateTab(tab)
}

func (b *Browser) writeConfigCommand() {
	file := fmt.Sprintf("%s/qw/%s.cfg", fs.BaseDir, qtext.Argv(1))

	f, err := os.Create(file)
	if err != nil {
		return
	}

	b.writeConfig(f)

	f.Close()
}

func (b *Browser) writeConfig(f io.Writer) {
	if f == nil {
		return
	}

	if b.defaultSettings {
		return
	}

	for tab := b.firstTab; tab != nil; tab = tab.next {
		fmt.Fprintf(f, "sb_add_tab %s\n", tab.name)

		if tab.name != "friends" {
			for _, filter := range tab.filters {
				if filterFields[filter.field].kind == 0 {
					fmt.Fprintf(f, "sb_add_filter %s %s %s %f\n", tab.name, filterFields[filter.field].name, numberOperators[filter.op], filter.number)
				} else {
					fmt.Fprintf(f, "sb_add_filter %s %s %s %s\n", tab.name, filterFields[filter.field].name, textOperators[filter.op], filter.value)
				}
			}
		}

		fmt.Fprintf(f, "sb_tablayout %s", tab.name)
		for i := 0; i < tab.columnCount; i++ {
			fmt.Fprintf(f, " %s", columnNames[tab.columns[i].kind])
		}
		fmt.Fprintf(f, "\n")
	}
}

func (b *Browser) setClipboardCommand() {
	if qtext.Argc() < 2 {
		console.Printf("Usage: %s [clip bord text]\n", qtext.Argv(0))
	}

	buf := ""
	for i := 1; i < qtext.Argc(); i++ {
		buf = qtext.Append(buf, qtext.Argv(i), 512)
		buf = qtext.Append(buf, " ", 512)
	}

	text := []byte(buf)
	for i := range text {
		text[i] = qtext.Readable[text[i]] & 127
	}

	b.renderer.SetClipboardText(string(text))
}

type friend struct {
	next, prev *friend
	name       string
}

func (b *Browser) addFriendCommand() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s friend\n", qtext.Argv(0))
		return
	}

	b.addFriend(qtext.Argv(1))
}

func (b *Browser) removeFriendCommand() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s friend\n", qtext.Argv(0))
		return
	}

	b.removeFriend(qtext.Argv(1))
}

func (b *Browser) addFriend(name string) int {
	var s *friend

	if b.friends != nil {
		s = b.friends
		for s != nil {
			if s.name == name {
				console.Printf("A friend with the name \"%s\" already exists.\n", name)
				return 1
			}
			if s.next != nil {
				s = s.next
			} else {
				break
			}
		}

		s.next = &friend{}

		s.next.prev = s

		s = s.next
	} else {
		s = &friend{}
		b.friends = s
	}

	s.name = name
	b.updateFriendNameMax()
	return 0
}

func (b *Browser) removeFriend(name string) {
	if b.friends == nil {
		console.Printf("no friends in the friend list\n")
		return
	}

	for s := b.friends; s != nil; s = s.next {
		if s.name == name {
			if s == b.friends {
				if s.next != nil {
					s.next.prev = nil
				}
				b.friends = s.next
			} else {
				if s.next != nil {
					s.next.prev = s.prev
				}
				if s.prev != nil {
					s.prev.next = s.next
				}
			}
			b.updateFriendNameMax()
			return
		}
	}
}

func (b *Browser) updateFriendNameMax() {
	if b.friends == nil {
		b.friendNameMax = 0
	} else {
		for s := b.friends; s != nil; s = s.next {
			if i := len(s.name); i > b.friendNameMax {
				b.friendNameMax = i
			}
		}
	}
}

func (b *Browser) addMacros() {
	cmd.AddMacro("sb_player_names", b.macroPlayerNames)
	cmd.AddMacro("sb_max_player", b.macroMaxPlayers)
	cmd.AddMacro("sb_hostname", b.macroHostname)
	cmd.AddMacro("sb_player", b.macroPlayers)
	cmd.AddMacro("sb_ping", b.macroPing)
	cmd.AddMacro("sb_map", b.macroMap)
	cmd.AddMacro("sb_ip", b.macroIP)
}

func (b *Browser) macroIP() string {
	if b.selected != nil {
		return b.selected.addr.String()
	}
	return "none"
}

func (b *Browser) macroHostname() string {
	if b.selected != nil {
		if b.selected.hostname != nil {
			return *b.selected.hostname
		}
		return "none"
	}
	return "none"
}

func (b *Browser) macroMap() string {
	if b.selected != nil {
		if b.selected.mapName != nil {
			return *b.selected.mapName
		}
		return "none"
	}
	return "none"
}

func (b *Browser) macroPlayers() string {
	if b.selected != nil {
		return qtext.Snprintf(512, "%d", int32(b.selected.numPlayers))
	}
	return qtext.Snprintf(512, "%d", -1)
}

func (b *Browser) macroMaxPlayers() string {
	if b.selected != nil {
		return qtext.Snprintf(512, "%d", int32(b.selected.maxClients))
	}
	return qtext.Snprintf(512, "%d", -1)
}

func (b *Browser) macroPing() string {
	if b.selected != nil {
		return qtext.Snprintf(512, "%d", int32(b.selected.pingTime/1000))
	}
	return qtext.Snprintf(512, "%d", -1)
}

func (b *Browser) macroPlayerNames() string {
	if b.selected != nil {
		if b.selected.numPlayers > 0 {
			buf := ""
			for i := uint32(0); i < b.selected.numPlayers; i++ {
				player := &b.selected.players[i]
				if i != 0 {
					buf = qtext.Append(buf, " - ", 512)
				}
				if player.name != nil {
					buf = qtext.Append(buf, *player.name, 512)
				}
			}
			return buf
		}
		return "none"
	}
	return "none"
}
