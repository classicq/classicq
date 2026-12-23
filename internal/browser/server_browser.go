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
	"slices"
	"sort"
	"strconv"
	"strings"
	"unsafe"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
)

// server_browser.c: the server browser screen over the server scanner.

func paletteColor(m int) int {
	m = qtext.Bound(0, m, 13)
	return 16*m + 8
}

type friend struct {
	next, prev *friend
	name       string
}

// Browser is the server browser screen over the server scanner.
type Browser struct {
	renderer *render.Renderer

	scanner      *scanner
	checkScanner bool
	servers      []*serverInfo
	serverCount  uint

	open            bool
	oldKeyDest      input.Dest
	defaultSettings bool

	lastRescanTime     float64
	rescanCount        int
	fullRefreshPending bool

	qtv        *qtvRequest
	qtvPending bool
	qtvTime    float64

	firstTab  *serverTab
	lastTab   *serverTab
	activeTab *serverTab
	selected  *serverInfo

	friends       *friend
	friendNameMax int

	// general display
	window         int
	selectedFilter int
	status         string
	helpPrev       int
	helpPage       int

	// server display
	serverInsert bool
	countWidth   int

	// filter display
	filterInsert bool
	filterDelete bool

	// inserting filter
	insertField    int
	insertOp       int
	insertValue    [512]byte
	insertValuePos int
	insertBox      int

	// player filter
	playerSearch      bool
	playerSearchText  [512]byte
	playerSearchPos   int
	playerSearchBlink float64

	// text filter
	textSearch      bool
	textSearchText  [512]byte
	textSearchPos   int
	textSearchBlink float64

	serverInsertBox     int
	serverInsertIP      [512]byte
	serverInsertIPPos   int
	serverInsertPort    [512]byte
	serverInsertPortPos int

	// k += snprintf(string + k, sizeof(string) - k, ...) on a 512 byte buffer that
	// C keeps on the stack; here it lives between frames so drawing allocates nothing.
	row           []byte
	sortedPlayers []*playerInfo // kept between frames
}

// New returns a server browser that draws through r.
func New(r *render.Renderer) *Browser {
	return &Browser{
		renderer:        r,
		defaultSettings: true,
		helpPrev:        -1,
		countWidth:      1,
	}
}

var (
	masterServers     = cvar.Var{Name: "sb_masterserver", Default: "master.quakeservers.net:27000 qwmaster.fodquake.net:27000 master.quakeworld.nu:27000"}
	masterServersHTTP = cvar.Var{Name: "sb_masterserver_http", Default: "http://hubapi.quakeworld.nu/v2/masters/master.quakeservers.net:27000 http://hubapi.quakeworld.nu/v2/masters/qwmaster.fodquake.net:27000 http://hubapi.quakeworld.nu/v2/masters/master.quakeworld.nu:27000"}
	playerDrawing     = cvar.Var{Name: "sb_player_drawing", Default: "1"}
	refreshOnActivate = cvar.Var{Name: "sb_refresh_on_activate", Default: "0"}
)

var debug = cvar.Var{Name: "sb_debug", Default: "0"}
var backgroundColor = cvar.Var{Name: "sb_bg_color", Default: "112"}

var (
	colorRows                = cvar.Var{Name: "sb_color_bg", Default: "1"}
	colorFree                = cvar.Var{Name: "sb_color_bg_free", Default: "51"}
	colorFull                = cvar.Var{Name: "sb_color_bg_full", Default: "70"}
	colorEmpty               = cvar.Var{Name: "sb_color_bg_empty", Default: "112"}
	colorSpecable            = cvar.Var{Name: "sb_color_bg_specable", Default: "83"}
	qtvProxy                 = cvar.Var{Name: "sb_qtv_proxy", Default: "qtv.fodquake.net:27599"}
	qtvLookup                = cvar.Var{Name: "sb_qtv_lookup", Default: "qtv.fodquake.net:12000"}
	qtvConnectTimeout        = cvar.Var{Name: "sb_qtv_connect_timeout", Default: "2"}
	highlightSortColumn      = cvar.Var{Name: "sb_highlight_sort_column", Default: "1"}
	highlightSortColumnColor = cvar.Var{Name: "sb_highlight_sort_column_color", Default: "70"}
	highlightSortColumnAlpha = cvar.Var{Name: "sb_highlight_sort_column_alpha", Default: "0.5"}
)

const helpPages = 4

const SB_MAX_TABS = 10
const windowServers = 0
const windowFilters = 1
const windowHelp = 2

type columnType int

const (
	columnPlayers columnType = iota
	columnMap
	columnHostname
	columnPing
)

const SB_SORT_MAX = 4

type column struct {
	width int
	kind  columnType
}

type serverTab struct {
	prev, next *serverTab

	name          string
	keywordWidth  int
	serverCount   int
	hostnameWidth int
	position      int
	changed       bool
	sort          int
	serverIndex   []int  // nil where C has no array
	playerFilter  string // "" is C's null pointer
	textFilter    string
	filters       []*filter
	friends       bool
	friendLinks   []*friend

	columnCount int
	columns     []column
}

var columnNames = []string{
	"players",
	"map",
	"hostname",
	"ping",
}

type filter struct {
	field   int
	keyword string
	op      int
	value   string
	number  float32
}

type filterField struct {
	kind        int // 0 - float, 1 - string
	name        string
	description string
	match       func(server *serverInfo, filter *filter) bool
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

func matchPlayers(server *serverInfo, filter *filter) bool {
	return compareNumber(float32(server.numPlayers), filter.number, filter.op)
}

func matchMap(server *serverInfo, filter *filter) bool {
	if server.mapName != nil {
		return compareText(*server.mapName, filter.value, filter.op)
	}
	return false
}

func matchHostname(server *serverInfo, filter *filter) bool {
	if server.hostname != nil {
		return compareText(*server.hostname, filter.value, filter.op)
	}
	return false
}

func matchTeamplay(server *serverInfo, filter *filter) bool {
	return compareNumber(float32(server.teamplay), filter.number, filter.op)
}

func matchMaxClients(server *serverInfo, filter *filter) bool {
	return compareNumber(float32(server.maxClients), filter.number, filter.op)
}

func matchPing(server *serverInfo, filter *filter) bool {
	return compareNumber(float32(server.pingTime/1000), filter.number, filter.op)
}

const numFilterFields = 6

var filterFields = [numFilterFields]filterField{
	{0, "players", "amount of players on the servers", matchPlayers},
	{1, "map", "mapname", matchMap},
	{1, "hostname", "hostname", matchHostname},
	{0, "teamplay", "teamplay", matchTeamplay},
	{0, "max_clients", "max clients allowed on server", matchMaxClients},
	{0, "ping", "ping to the server", matchPing},
}

func (b *Browser) connectThroughQTV(server *serverInfo, now float64) {
	if b.qtv != nil {
		b.qtv.close()
	}

	b.qtv = newQTVRequest(qtvLookup.String(), server.addr.String())
	if b.qtv == nil {
		console.Printf("QTV Retriever not running.\n")
		return
	}

	console.Printf("Retrieving proxy for %s\n", server.addr.String())
	b.qtvPending = true
	b.qtvTime = now
}

func filterOperatorString(op int) string {
	switch op {
	case 0:
		return "=="
	case 1:
		return ">="
	case 2:
		return "<="
	case 3:
		return "isin"
	case 4:
		return "!isin"
	}
	return ""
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

	tab.sort = 1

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

func (b *Browser) setStatus(format string, a ...any) {
	b.status = qtext.Snprintf(512, format, a...)
}

func (b *Browser) refresh() {
	b.fullRefreshPending = true

	if b.scanner != nil {
		b.scanner.freeServers(b.servers)
		b.scanner.close()
	}
	b.scanner = nil
	b.servers = nil
	b.selected = nil
	b.serverCount = 0
	b.scanner = newScanner(masterServers.String(), masterServersHTTP.String())
	if b.scanner == nil {
		b.setStatus("error creating server scanner!")
	}

	for tab := b.firstTab; tab != nil; tab = tab.next {
		tab.position = 0
		tab.changed = false
	}
}

// str is the whole C buffer, the text ends at its first NUL
func editTextBox(key int, str []byte, position *int) {
	size := len(str)
	length := qtext.BufEnd(str, 0)

	if key == int(input.KeyLeftArrow) {
		*position -= 1
		if *position < 0 {
			*position = 0
		}
		return
	}

	if key == int(input.KeyRightArrow) {
		*position += 1
		if *position > length {
			*position = length
		}
		return
	}

	if key == int(input.KeyDel) {
		i := *position
		if *position >= length-1 {
			return
		}
		for i+1 < size && str[i] != 0 {
			str[i] = str[i+1]
			i++
		}
		return
	}

	if key == int(input.KeyBackspace) {
		i := *position - 1
		if *position < 1 {
			return
		}
		// C reads one byte past the buffer here, the last byte is cleared instead
		for i < size-1 {
			str[i] = str[i+1]
			i++
		}
		str[size-1] = 0
		*position -= 1
		return
	}

	if key < 32 || key > 127 {
		return
	}

	if length >= size {
		return
	}
	i := length
	for i > *position {
		str[i] = str[i-1]
		i--
	}

	str[*position] = byte(key)
	*position += 1
}

func matchFilters(tab *serverTab, server *serverInfo) bool {
	for _, fe := range tab.filters {
		if !filterFields[fe.field].match(server, fe) {
			return false
		}
	}
	return true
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

func matchPlayerFilter(tab *serverTab, server *serverInfo) bool {
	return hasPlayer(tab.playerFilter, server)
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

func matchTextFilter(tab *serverTab, server *serverInfo) bool {
	return hasText(tab.textFilter, server)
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

func (b *Browser) sortTab(tab *serverTab) {
	idx := tab.serverIndex[:tab.serverCount]
	sort.SliceStable(idx, func(i, j int) bool {
		return b.compareServers(idx[i], idx[j]) < 0
	})
}

func matchAll(tab *serverTab, server *serverInfo) bool {
	return true
}

func (b *Browser) updateFriendsTab(tab *serverTab) {
	tab.hostnameWidth = 0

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

func (b *Browser) updateTab(tab *serverTab) {
	var cf func(tab *serverTab, server *serverInfo) bool

	tab.hostnameWidth = 0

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

func (b *Browser) updateTabs() {
	for tab := b.firstTab; tab != nil; tab = tab.next {
		b.updateTab(tab)
	}
}

func (b *Browser) helpKey(key int) {
	if key == int(input.KeyEscape) {
		b.window = b.helpPrev
		return
	}

	if key == int(input.KeyRightArrow) {
		b.helpPage++
		if b.helpPage >= helpPages {
			b.helpPage = 0
		}
		return
	}

	if key == int(input.KeyLeftArrow) {
		b.helpPage--
		if b.helpPage <= 0 {
			b.helpPage = helpPages - 1
		}
		return
	}
}

func (b *Browser) close() {
	input.KeyDest = b.oldKeyDest
	b.open = false
}

// The server under the cursor; nil where C would read past the list.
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

func (b *Browser) Key(key int, now float64) {
	if key >= int(input.KeyF1) && key <= int(input.KeyF12) {
		if kb, ok := input.Binding(input.Key(key)); ok {
			if len(kb) > 0 && kb[0] == '+' { // button commands add keynum as a parm
				cmd.AddText(qtext.Snprintf(1024, "%s %d\n", kb, key))
				input.Hold(input.Key(key))
			} else {
				cmd.AddText(kb)
				cmd.AddText("\n")
			}
		}

		return
	}

	if b.window == windowHelp {
		b.helpKey(key)
		return
	}

	if key == 'h' && input.Down(input.KeyCtrl) {
		b.helpPrev = b.window
		b.window = windowHelp
		return
	}

	if b.window == windowFilters {
		if b.filterDelete {
			if key == 'y' {
				b.deleteSelectedFilter()
				b.updateTabs()
			}
			b.filterDelete = false
			return
		}

		if b.filterInsert {
			b.filterInsertKey(key)
			return
		}

		if key == int(input.KeyDownArrow) {
			b.selectedFilter++
			if b.selectedFilter >= len(b.activeTab.filters) {
				b.selectedFilter = 0
			}
			return
		}

		if key == int(input.KeyUpArrow) {
			b.selectedFilter--
			if b.selectedFilter < 0 {
				b.selectedFilter = len(b.activeTab.filters)
			}
			return
		}

		if key == int(input.KeyIns) {
			b.filterInsert = true
			return
		}

		if key == int(input.KeyEnter) {
			return
		}

		if key == int(input.KeyDel) {
			b.filterDelete = true
			return
		}
	}

	if b.window == windowServers {
		tab := b.activeTab

		if b.playerSearch {
			tab.changed = true
			update := false
			if key == int(input.KeyEscape) {
				b.playerSearch = false
				return
			}

			if key == int(input.KeyEnter) {
				b.playerSearch = false
			}

			editTextBox(key, b.playerSearchText[:], &b.playerSearchPos)
			if tab.playerFilter != "" {
				tab.playerFilter = ""
				update = true
			}
			if entry := qtext.BufString(b.playerSearchText[:], 0); len(entry) > 0 {
				tab.playerFilter = entry
				b.updateTab(tab)
			}
			if update {
				b.updateTab(tab)
			}

			if key != int(input.KeyUpArrow) && key != int(input.KeyDownArrow) && key != int(input.KeyEnter) {
				return
			}
		}

		if b.textSearch {
			tab.changed = true
			update := false
			if key == int(input.KeyEscape) {
				b.textSearch = false
				return
			}

			if key == int(input.KeyEnter) {
				b.textSearch = false
			}

			editTextBox(key, b.textSearchText[:], &b.textSearchPos)
			if tab.textFilter != "" {
				tab.textFilter = ""
				update = true
			}
			if entry := qtext.BufString(b.textSearchText[:], 0); len(entry) > 0 {
				tab.textFilter = entry
				b.updateTab(tab)
			}
			if update {
				b.updateTab(tab)
			}

			if key != int(input.KeyUpArrow) && key != int(input.KeyDownArrow) && key != int(input.KeyEnter) {
				return
			}
		}

		if b.serverInsert {
			b.serverInsertKey(key)
			return
		}

		if key == int(input.KeyIns) {
			if b.activeTab.friends {
				return
			}
			b.serverInsert = true
		}

		if key == int(input.KeyUpArrow) {
			if b.servers == nil {
				return
			}

			if input.Down(input.KeyShift) {
				tab.position -= 10
			} else if input.Down(input.KeyCtrl) {
				tab.position -= 20
			} else {
				tab.position--
			}

			if tab.position < 0 {
				tab.position = 0
			}

			if tab.serverCount == 0 || tab.position > tab.serverCount {
				b.selected = nil
				return
			}

			i := tab.serverIndex[tab.position]
			b.selected = b.servers[i]
			tab.changed = true
			return
		}

		if key == int(input.KeyDownArrow) {
			if b.servers == nil {
				return
			}

			if input.Down(input.KeyShift) {
				tab.position += 10
			} else if input.Down(input.KeyCtrl) {
				tab.position += 20
			} else {
				tab.position++
			}
			if tab.position >= tab.serverCount {
				tab.position = tab.serverCount - 1
			}

			if tab.serverCount == 0 || tab.position > tab.serverCount {
				b.selected = nil
				return
			}

			i := tab.serverIndex[tab.position]
			b.selected = b.servers[i]
			tab.changed = true
			return
		}

		if key == int(input.KeyEnter) {
			if b.servers == nil {
				return
			}

			server := b.selectedServer(tab)
			if server == nil {
				return
			}

			if input.Down(input.KeyCtrl) {
				cmd.AddText("spectator 1\n")
				cmd.AddText(fmt.Sprintf("connect %s\n", server.addr.String()))
				b.close()
				return
			}

			if input.Down(input.KeyShift) {
				b.connectThroughQTV(server, now)
				b.close()
				return
			}

			if server.maxClients == server.numPlayers {
				cmd.AddText("spectator 1\n")
			} else {
				cmd.AddText("spectator 0\n")
			}

			cmd.AddText(fmt.Sprintf("connect %s\n", server.addr.String()))
			b.close()
			return
		}

		if key == 'f' && input.Down(input.KeyCtrl) {
			b.playerSearch = true
			return
		}

		if key == '/' {
			b.textSearch = true
			return
		}

		if key == 'r' {
			if input.Down(input.KeyCtrl) {
				if b.rescanCount == 0 && b.scanner != nil {
					b.scanner.rescanAll()
				} else {
					b.refresh()
				}
				b.rescanCount++
				return
			}

			if now-b.lastRescanTime < 0.5 {
				return
			}

			if b.servers != nil {
				if server := b.selectedServer(tab); server != nil {
					b.scanner.rescanServer(server)
					b.lastRescanTime = now
				}
			}
		}
	}

	if key == int(input.KeyEscape) {
		b.close()
		return
	}
}

// SB_Server_Add is commented out in C

func addFilter(tab *serverTab, key, op int, value string) {
	if tab == nil {
		return
	}

	if len(value) == 0 {
		return
	}

	f := &filter{}

	f.field = key

	f.keyword = filterFields[key].name

	f.op = op

	f.value = value

	if filterFields[key].kind == 0 {
		f.number = float32(qtext.Atof(value))
	}

	tab.filters = append(tab.filters, f)
	if i := len(f.keyword); tab.keywordWidth < i {
		tab.keywordWidth = i
	}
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

func (b *Browser) Activate() {
	if b.open {
		return
	}

	b.oldKeyDest = input.KeyDest
	input.KeyDest = input.DestBrowser
	b.open = true
	b.rescanCount = 0

	if b.firstTab == nil {
		b.addDefaultTabs()
		b.activeTab = b.firstTab
	}

	if refreshOnActivate.Float() == 1 || b.scanner == nil {
		b.refresh()
	}
	b.updateTabs()
}

func (b *Browser) wrapInsertOp(op int) int {
	var max int

	if filterFields[b.insertField].kind == 0 {
		max = 3
	} else {
		max = 2
	}

	if op < 0 {
		op = max - 1
	}
	if op >= max {
		op = 0
	}

	return op
}

func (b *Browser) filterInsertKey(key int) {
	if key == int(input.KeyEnter) {
		addFilter(b.activeTab, b.insertField, b.insertOp, qtext.BufString(b.insertValue[:], 0))
		b.filterInsert = false
		b.insertValuePos = 0
		b.updateTab(b.activeTab)
		b.defaultSettings = false
		return
	}

	if key == int(input.KeyTab) {
		b.insertBox++
		if b.insertBox > 2 {
			b.insertBox = 0
		}

		return
	}

	if key == int(input.KeyEscape) {
		b.filterInsert = false
		return
	}

	if b.insertBox == 1 {
		if key == int(input.KeyDownArrow) {
			b.insertOp--
		} else if key == int(input.KeyUpArrow) {
			b.insertOp++
		}

		b.insertOp = b.wrapInsertOp(b.insertOp)
		return
	}

	if b.insertBox == 2 {
		editTextBox(key, b.insertValue[:], &b.insertValuePos)
		return
	}

	if b.insertBox == 0 {
		if key == int(input.KeyDownArrow) {
			b.insertField--
		} else if key == int(input.KeyUpArrow) {
			b.insertField++
		}

		if b.insertField < 0 {
			b.insertField = numFilterFields - 1
		}
		if b.insertField >= numFilterFields {
			b.insertField = 0
		}

		b.insertOp = b.wrapInsertOp(b.insertOp)
		return
	}
}

func (b *Browser) deleteSelectedFilter() {
	if b.selectedFilter < 0 || b.selectedFilter >= len(b.activeTab.filters) {
		return
	}
	b.activeTab.filters = append(b.activeTab.filters[:b.selectedFilter], b.activeTab.filters[b.selectedFilter+1:]...)
}

func (b *Browser) serverInsertKey(key int) {
	if key == int(input.KeyTab) {
		b.serverInsertBox++
		if b.serverInsertBox > 1 {
			b.serverInsertBox = 0
		}
		return
	}

	if key == int(input.KeyEscape) {
		b.serverInsert = false
		return
	}

	if key == int(input.KeyEnter) {
		// SB_Server_Add does nothing
		b.serverInsert = false
		return
	}

	if b.serverInsertBox == 0 {
		editTextBox(key, b.serverInsertIP[:], &b.serverInsertIPPos)
		return
	}

	if b.serverInsertBox == 1 {
		editTextBox(key, b.serverInsertPort[:], &b.serverInsertPortPos)
		return
	}
}

func (b *Browser) SB_Draw_Tabs() {
	width := int(b.renderer.ConWidth) / 8

	x := len(b.activeTab.name)
	if x%2 != 0 {
		x++
	}

	l := x
	x = x/2 + 1

	b.renderer.DrawColoredString((width/2-x)*8, 0, fmt.Sprintf("&cf44<%-*s>", l, b.activeTab.name), 1)
	l = width/2 - x - 1
	r := width/2 + x + 1

	i := l
	for tab := b.activeTab.prev; tab != nil; tab = tab.prev {
		x = len(tab.name)
		i -= x
		b.renderer.DrawString(i*8, 0, tab.name)
		i--
	}

	i = r
	for tab := b.activeTab.next; tab != nil; tab = tab.next {
		x = len(tab.name)
		b.renderer.DrawString(i*8, 0, tab.name)
		i += x
		i++
	}
}

func (b *Browser) drawBackground() {
	b.renderer.Fill(0, 0, int(b.renderer.ConWidth), int(b.renderer.ConHeight), int(backgroundColor.Float()))
}

func (b *Browser) drawFilterInsert() {
	i := 0
	b.renderer.DrawString(8, 24, filterFields[b.insertField].name)
	b.renderer.DrawString(0, 24+b.insertBox*8, ">")
	b.renderer.DrawString(8, 48+8*i, "press arrow up/down to switch trough available options")
	i++
	b.renderer.DrawString(8, 48+8*i, "tab to switch trough the entry fields")
	i++
	b.renderer.DrawString(8, 48+8*i, "esc to leave")
	i++

	if b.insertBox == 0 {
		b.renderer.DrawString(8, 48+8*i, filterFields[b.insertField].description)
		i++
	}

	if b.insertBox == 1 {
		// both branches show the numeric operators in C
		b.renderer.DrawString(8, 48+8*i, numberOperators[b.insertOp])
	}

	if filterFields[b.insertField].kind == 0 {
		b.renderer.DrawString(8, 32, numberOperators[b.insertOp])
	} else {
		b.renderer.DrawString(8, 32, textOperators[b.insertOp])
	}

	b.renderer.DrawString(8, 40, qtext.BufString(b.insertValue[:], 0))
	if b.insertBox == 2 {
		b.renderer.DrawString(8+8*b.insertValuePos, 40, "_")
	}
}

func (b *Browser) drawFilters() {
	if b.filterInsert {
		b.drawFilterInsert()
		return
	}

	b.renderer.DrawString(8, 16, "Filter:")
	for i, filter := range b.activeTab.filters {
		if i == b.selectedFilter {
			b.renderer.DrawString(0, 24+i*8, ">")
		}
		b.renderer.DrawString(8, 24+i*8, fmt.Sprintf("%*s %5s %s", b.activeTab.keywordWidth, filter.keyword, filterOperatorString(filter.op), filter.value))
	}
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
	b.renderer.DrawColoredString(8, 16, b.rowString(), 0)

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
				b.renderer.DrawColoredString(0, y*8, qtext.Scratchf(1024, "%4d %4d %4d  %4.4s&cFFF  %s", int32(player.ping), int32(player.time), int32(player.frags), team, *player.name), 0)
				y++
			}
		}

		for i := range server.spectators {
			spectator := &server.spectators[i]
			if spectator.name != nil {
				b.renderer.DrawColoredString(0, y*8, qtext.Scratchf(1024, "%4d %4d &cF20s&cF50p&cF80e&c883c&cA85t&c668a&c55At&c33Bo&c22Dr&cFFF   %s", int32(-spectator.ping), int32(-spectator.time), *spectator.name), 0)
				y++
			}
		}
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

func (b *Browser) Frame(now float64) {
	if b.qtvPending {
		if !b.qtv.waiting() {
			stream, ok := b.qtv.reply()
			b.qtvPending = false
			if ok {
				cmd.AddText(fmt.Sprintf("alias f_qtv \"say .qtv %s\"; connect %s; echo qtv will buffer for 10 seconds please be patient", stream, qtvProxy.String()))
			} else {
				console.Printf("Sorry could not get a qtv reply.\n")
			}

			b.qtv.close()
			b.qtv = nil
		}

		// C destroys the retriever a second time when the reply and the
		// timeout fall in the same frame
		if b.qtv != nil && float64(qtvConnectTimeout.Float())+b.qtvTime < now {
			console.Printf("Sorry qtv lookup timed out.\n")
			b.qtvPending = false
			b.qtv.close()
			b.qtv = nil
		}
	}

	if input.KeyDest != input.DestBrowser {
		b.open = false
	}

	if !b.open {
		return
	}

	if b.scanner != nil {
		b.scanner.poll()
	}

	if b.scanner != nil && b.checkScanner {
		sss := b.scanner.status()
		if sss == scannerIdle {
			b.setStatus("All done.")
			b.checkScanner = false
			if b.fullRefreshPending && b.activeTab != nil && b.activeTab.serverCount > 0 && b.activeTab.serverIndex != nil {
				b.activeTab.position = 0
				b.selected = b.servers[b.activeTab.serverIndex[0]]
				b.activeTab.changed = true
			}
			b.fullRefreshPending = false
		} else if sss == scannerScanning {
			b.setStatus("Scanning servers...")
		} else if sss == scannerPinging {
			b.setStatus("Pinging servers...")
		} else if sss == scannerError {
			b.setStatus("Server scanner error.")
		}
	}

	if b.scanner != nil {
		if b.scanner.dataUpdated() {
			if b.servers != nil {
				b.scanner.freeServers(b.servers)
			}
			b.servers = b.scanner.serverList(&b.serverCount)
			b.countWidth = 1
			for x := b.serverCount / 10; x != 0; x /= 10 {
				b.countWidth++
			}
			b.updateTabs()
		}
	}

	if !b.open {
		return
	}

	b.drawBackground()
	if b.window == windowServers && b.scanner != nil {
		b.drawServers(now)
	}
	if b.window == windowFilters {
		b.drawFilters()
	}
	if b.window == windowHelp {
		b.drawHelp()
	}
	b.drawStatus()
	b.checkScanner = true
}

func (b *Browser) Shutdown() {
	if b.scanner != nil {
		b.scanner.freeServers(b.servers)
		b.scanner.close()
		b.scanner = nil
	}

	if b.qtv != nil {
		b.qtv.close()
		b.qtv = nil
	}

	for b.friends != nil {
		b.friends = b.friends.next
	}

	for b.firstTab != nil {
		b.deleteTab(b.firstTab)
	}
}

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

func (b *Browser) writeConfigCommand() {
	file := fmt.Sprintf("%s/qw/%s.cfg", fs.BaseDir, qtext.Argv(1))

	f, err := os.Create(file)
	if err != nil {
		return
	}

	b.writeConfig(f)

	f.Close()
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

func (b *Browser) Init() {
	b.setStatus("Loading...")
}

func (b *Browser) tabNamed(name string) *serverTab {
	for tab := b.firstTab; tab != nil; tab = tab.next {
		if tab.name == name {
			return tab
		}
	}
	return nil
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

func (b *Browser) Register() {
	cmd.AddCommand("sb_activate", b.Activate)
	cmd.AddCommand("sb_list", b.listTabsCommand)
	cmd.AddCommand("sb_tablayout", b.tabLayoutCommand)
	cmd.AddCommand("sb_add_tab", b.addTabCommand)
	cmd.AddCommand("sb_del_tab", b.deleteTabCommand)
	cmd.AddCommand("sb_add_filter", b.addFilterCommand)
	cmd.AddCommand("sb_write_config", b.writeConfigCommand)
	cmd.AddCommand("sb_set_clipboard", b.setClipboardCommand)
	cmd.AddCommand("sb_add_friend", b.addFriendCommand)
	cmd.AddCommand("sb_remove_friend", b.removeFriendCommand)

	b.addMacros()

	cvar.Register(&masterServers)
	cvar.Register(&masterServersHTTP)
	cvar.Register(&playerDrawing)
	cvar.Register(&refreshOnActivate)
	cvar.Register(&debug)
	cvar.Register(&backgroundColor)
	cvar.Register(&colorRows)
	cvar.Register(&colorEmpty)
	cvar.Register(&colorFree)
	cvar.Register(&colorSpecable)
	cvar.Register(&colorFull)
	cvar.Register(&qtvProxy)
	cvar.Register(&qtvLookup)
	cvar.Register(&qtvConnectTimeout)
	cvar.Register(&highlightSortColumn)
	cvar.Register(&highlightSortColumnColor)
	cvar.Register(&highlightSortColumnAlpha)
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

func (b *Browser) addMacros() {
	cmd.AddMacro("sb_player_names", b.macroPlayerNames)
	cmd.AddMacro("sb_max_player", b.macroMaxPlayers)
	cmd.AddMacro("sb_hostname", b.macroHostname)
	cmd.AddMacro("sb_player", b.macroPlayers)
	cmd.AddMacro("sb_ping", b.macroPing)
	cmd.AddMacro("sb_map", b.macroMap)
	cmd.AddMacro("sb_ip", b.macroIP)
}
