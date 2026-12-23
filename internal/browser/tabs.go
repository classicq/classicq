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
	"sort"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/qtext"
)

type columnType int

const (
	columnPlayers columnType = iota
	columnMap
	columnHostname
	columnPing
)

type column struct {
	width int
	kind  columnType
}

var columnNames = []string{
	"players",
	"map",
	"hostname",
	"ping",
}

type serverTab struct {
	prev, next *serverTab

	name         string
	serverCount  int
	position     int
	changed      bool
	serverIndex  []int  // nil while the tab has no servers
	playerFilter string // "" when there is none
	textFilter   string
	filters      []*filter
	friends      bool
	friendLinks  []*friend

	columnCount int
	columns     []column
}

func (b *Browser) addTab(name string) *serverTab {
	tab := &serverTab{}

	tab.columns = make([]column, 4)

	tab.name = name

	if b.firstTab == nil {
		b.firstTab = tab
	}

	if b.lastTab == nil {
		b.lastTab = tab
	} else {
		b.lastTab.next = tab
		tab.prev = b.lastTab
		b.lastTab = b.lastTab.next
	}

	if b.activeTab == nil {
		b.activeTab = tab
	}

	if name == "friends" {
		tab.friends = true
	}

	tab.columns[0].kind = columnPing
	tab.columns[1].kind = columnPlayers
	tab.columns[2].kind = columnMap
	tab.columns[3].kind = columnHostname

	tab.columnCount = 4

	return tab
}

func (b *Browser) deleteTab(tab *serverTab) {
	if tab.next == nil && tab.prev == nil {
		b.firstTab, b.lastTab, b.activeTab = nil, nil, nil
	} else if tab.next != nil && tab.prev == nil {
		b.firstTab = tab.next
		tab.next.prev = nil
		if tab == b.activeTab {
			b.activeTab = tab.next
		}
	} else if tab.next == nil && tab.prev != nil {
		tab.prev.next = nil
		b.lastTab = tab.prev
		if tab == b.activeTab {
			b.activeTab = tab.prev
		}
	} else {
		tab.prev.next = tab.next
		tab.next.prev = tab.prev
		if tab == b.activeTab {
			b.activeTab = tab.next
		}
	}
}

func (b *Browser) deleteTabNamed(name string) {
	for tab := b.firstTab; tab != nil; tab = tab.next {
		if tab.name == name {
			b.deleteTab(tab)
			return
		}
	}

	console.Printf("tab \"%s\" not found.\n", name)
}

func (b *Browser) addDefaultTabs() {
	b.addTab("all")
	tab := b.addTab("duel")
	addFilter(tab, 0, 2, "1")
	addFilter(tab, 4, 0, "2")
	tab = b.addTab("2on2")
	addFilter(tab, 0, 2, "1")
	addFilter(tab, 4, 0, "4")
	tab = b.addTab("4on4")
	addFilter(tab, 0, 2, "1")
	addFilter(tab, 4, 0, "8")
	b.addTab("friends")
}

func (b *Browser) tabNamed(name string) *serverTab {
	for tab := b.firstTab; tab != nil; tab = tab.next {
		if tab.name == name {
			return tab
		}
	}
	return nil
}

// selectedServer is the server under the cursor of tab, nil when the cursor
// is off the list.
func (b *Browser) selectedServer(tab *serverTab) *serverInfo {
	i := tab.position
	if tab.serverIndex != nil {
		if i < 0 || i >= len(tab.serverIndex) {
			return nil
		}
		i = tab.serverIndex[i]
	}
	if i < 0 || i >= len(b.servers) {
		return nil
	}
	return b.servers[i]
}

func (b *Browser) updateTabs() {
	for tab := b.firstTab; tab != nil; tab = tab.next {
		b.updateTab(tab)
	}
}

func (b *Browser) updateTab(tab *serverTab) {
	var cf func(tab *serverTab, server *serverInfo) bool

	if tab.friends {
		b.updateFriendsTab(tab)
		return
	}

	if len(tab.filters) != 0 && tab.playerFilter == "" {
		cf = matchFilters
	} else if tab.playerFilter != "" {
		cf = matchPlayerFilter
	} else if tab.textFilter != "" {
		cf = matchTextFilter
	} else {
		cf = matchAll
	}

	tab.serverIndex = nil

	count := 0
	for x := uint(0); x < b.serverCount; x++ {
		if cf(tab, b.servers[x]) {
			count++
		}
	}

	if count > 10000 || count <= 0 {
		tab.serverCount = 0
		tab.position = 0
		return
	}

	tab.serverIndex = make([]int, count)

	tab.serverCount = count

	i := 0
	for x := uint(0); x < b.serverCount; x++ {
		if cf(tab, b.servers[x]) {
			tab.serverIndex[i] = int(x)
			i++
		}
	}

	if tab.position >= tab.serverCount {
		tab.position = tab.serverCount - 1
	}
	if tab.position < 0 {
		tab.position = 0
	}

	b.sortTab(tab)

	for x := 0; x < tab.columnCount; x++ {
		tab.columns[x].width = 0
	}

	// measures the first servers of the whole list, not the servers of the
	// tab: a quirk of the original, kept
	for i := 0; i < tab.serverCount; i++ {
		for x := 0; x < tab.columnCount; x++ {
			switch tab.columns[x].kind {
			case columnPing:
				temp := decimalWidth(int32(b.servers[i].pingTime / 1000))
				if temp < 4 {
					temp = 4
				}
				if temp > tab.columns[x].width {
					tab.columns[x].width = temp
				}
			case columnPlayers:
				tab.columns[x].width = 7
			case columnMap:
				if b.servers[i].mapName != nil {
					temp := len(*b.servers[i].mapName)
					if temp > tab.columns[x].width {
						tab.columns[x].width = temp
					}
				}
			case columnHostname:
				if b.servers[i].hostname != nil {
					temp := len(*b.servers[i].hostname)
					if temp > tab.columns[x].width {
						tab.columns[x].width = temp
					}
				}
			}
		}
	}

	if !tab.changed {
		return
	}

	if tab == b.activeTab {
		if b.selected != nil {
			i := 0
			for ; i < tab.serverCount; i++ {
				if b.selected == b.servers[tab.serverIndex[i]] {
					break
				}
			}
			if i == tab.serverCount {
				return
			}
			tab.position = i
		} else {
			i := tab.serverIndex[tab.position]
			b.selected = b.servers[i]
		}
	}
}

func (b *Browser) updateFriendsTab(tab *serverTab) {
	count := 0
	for s := b.friends; s != nil; s = s.next {
		for x := uint(0); x < b.serverCount; x++ {
			if hasPlayer(s.name, b.servers[x]) {
				count++
			}
		}
	}

	tab.serverIndex = nil
	tab.friendLinks = nil

	if count > 10000 || count <= 0 {
		tab.serverCount = 0
		tab.position = 0
		return
	}

	tab.serverIndex = make([]int, count)
	tab.friendLinks = make([]*friend, count)

	tab.serverCount = count

	i := 0
	for s := b.friends; s != nil; s = s.next {
		for x := uint(0); x < b.serverCount; x++ {
			if hasPlayer(s.name, b.servers[x]) {
				tab.friendLinks[i] = s
				tab.serverIndex[i] = int(x)
				i++
			}
		}
	}
}

func (b *Browser) sortTab(tab *serverTab) {
	idx := tab.serverIndex[:tab.serverCount]
	sort.SliceStable(idx, func(i, j int) bool {
		return b.compareServers(idx[i], idx[j]) < 0
	})
}

// the comparators take indices into b.servers

func (b *Browser) compareServers(i, j int) int {
	x := b.servers[i]
	y := b.servers[j]

	xEmpty, yEmpty := 1, 1
	if x.numPlayers > 0 {
		xEmpty = 0
	}
	if y.numPlayers > 0 {
		yEmpty = 0
	}

	if xEmpty != yEmpty {
		return xEmpty - yEmpty
	}

	pingCmp := int(int32(x.pingTime/1000)) - int(int32(y.pingTime/1000))
	if pingCmp != 0 {
		return pingCmp
	}

	return qtext.CompareFold(*x.hostname, *y.hostname)
}
