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

func Color_For_Map(m int) int {
	m = qtext.Bound(0, m, 13)
	return 16*m + 8
}

type sb_friend struct {
	next, prev *sb_friend
	name       string
}

// Browser is the server browser screen over the server scanner.
type Browser struct {
	renderer *render.Renderer

	serverscanner          *ServerScanner
	sb_check_serverscanner bool
	sb_qw_server           []*QWServer
	sb_qw_server_count     uint

	sb_open             bool
	old_keydest         input.Dest
	sb_default_settings bool

	sb_last_rescan_time       float64
	sb_ctrlr_count_in_session int
	sb_full_refresh_pending   bool

	qtvr                *qtvr_t
	qtv_connect_pending bool
	qtv_connect_time    float64

	tab_first               *tab_t
	tab_last                *tab_t
	tab_active              *tab_t
	current_selected_server *QWServer

	friends             *sb_friend
	friend_name_max_len int

	// general display
	sb_active_window      int
	sb_selected_filter    int
	sb_status_bar         string
	sb_help_prev          int
	sb_active_help_window int

	// server display
	sb_server_insert      bool
	sb_server_count_width int

	// filter display
	sb_filter_insert bool
	sb_filter_delete bool

	// inserting filter
	sb_filter_insert_selected_key   int
	sb_filter_insert_selected_type  int
	sb_filter_insert_value          [512]byte
	sb_filter_insert_value_position int
	sb_filter_insert_selected_box   int

	// player filter
	sb_player_filter                bool
	sb_player_filter_entry          [512]byte
	sb_player_filter_entry_position int
	sb_player_filter_blink_time     float64

	// text filter
	sb_text_filter                bool
	sb_text_filter_entry          [512]byte
	sb_text_filter_entry_position int
	sb_text_filter_blink_time     float64

	sb_server_insert_selected_box  int
	sb_server_insert_ip            [512]byte
	sb_server_insert_ip_position   int
	sb_server_insert_port          [512]byte
	sb_server_insert_port_position int

	// k += snprintf(string + k, sizeof(string) - k, ...) on a 512 byte buffer that
	// C keeps on the stack; here it lives between frames so drawing allocates nothing.
	sbRow             []byte
	sb_sorted_players []*QWPlayer // kept between frames
}

// NewBrowser returns a server browser that draws through r.
func NewBrowser(r *render.Renderer) *Browser {
	return &Browser{
		renderer:              r,
		sb_default_settings:   true,
		sb_help_prev:          -1,
		sb_server_count_width: 1,
	}
}

var (
	sb_masterserver        = cvar.Var{Name: "sb_masterserver", Default: "master.quakeservers.net:27000 qwmaster.fodquake.net:27000 master.quakeworld.nu:27000"}
	sb_masterserver_http   = cvar.Var{Name: "sb_masterserver_http", Default: "http://hubapi.quakeworld.nu/v2/masters/master.quakeservers.net:27000 http://hubapi.quakeworld.nu/v2/masters/qwmaster.fodquake.net:27000 http://hubapi.quakeworld.nu/v2/masters/master.quakeworld.nu:27000"}
	sb_player_drawing      = cvar.Var{Name: "sb_player_drawing", Default: "1"}
	sb_refresh_on_activate = cvar.Var{Name: "sb_refresh_on_activate", Default: "0"}
)

var sb_debug = cvar.Var{Name: "sb_debug", Default: "0"}
var sb_bg_color = cvar.Var{Name: "sb_bg_color", Default: "112"}

var (
	sb_color_bg                    = cvar.Var{Name: "sb_color_bg", Default: "1"}
	sb_color_bg_free               = cvar.Var{Name: "sb_color_bg_free", Default: "51"}
	sb_color_bg_full               = cvar.Var{Name: "sb_color_bg_full", Default: "70"}
	sb_color_bg_empty              = cvar.Var{Name: "sb_color_bg_empty", Default: "112"}
	sb_color_bg_specable           = cvar.Var{Name: "sb_color_bg_specable", Default: "83"}
	sb_qtv_proxy                   = cvar.Var{Name: "sb_qtv_proxy", Default: "qtv.fodquake.net:27599"}
	sb_qtv_lookup                  = cvar.Var{Name: "sb_qtv_lookup", Default: "qtv.fodquake.net:12000"}
	sb_qtv_connect_timeout         = cvar.Var{Name: "sb_qtv_connect_timeout", Default: "2"}
	sb_highlight_sort_column       = cvar.Var{Name: "sb_highlight_sort_column", Default: "1"}
	sb_highlight_sort_column_color = cvar.Var{Name: "sb_highlight_sort_column_color", Default: "70"}
	sb_highlight_sort_column_alpha = cvar.Var{Name: "sb_highlight_sort_column_alpha", Default: "0.5"}
)

const SB_HELP_WINDOWS = 4

const SB_MAX_TABS = 10
const SB_SERVER = 0
const SB_FILTER = 1
const SB_HELP = 2

type column_type int

const (
	SBCT_PLAYERS column_type = iota
	SBCT_MAP
	SBCT_HOSTNAME
	SBCT_PING
)

const SB_SORT_MAX = 4

type tab_column_type struct {
	length int
	type_  column_type
}

type tab_t struct {
	prev, next *tab_t

	name                      string
	max_filter_keyword_length int
	server_count              int
	max_hostname_length       int
	sb_position               int
	changed                   bool
	sort                      int
	server_index              []int  // nil where C has no array
	player_filter             string // "" is C's null pointer
	text_filter               string
	filters                   []*filter
	friends                   bool
	friend_links              []*sb_friend

	columns      int
	column_types []tab_column_type
}

var column_names = []string{
	"players",
	"map",
	"hostname",
	"ping",
}

type filter struct {
	key     int
	keyword string
	type_   int
	value   string
	fvalue  float32
}

type filter_type_t struct {
	type_            int // 0 - float, 1 - string
	name             string
	description      string
	compare_function func(server *QWServer, filter *filter) bool
}

var filter_num_operators = []string{
	"==",
	"<=",
	">=",
}

var filter_char_operators = []string{
	"isin",
	"!isin",
}

func num_check(sv, fv float32, type_ int) bool {
	if type_ == 0 {
		if sv == fv {
			return true
		}
	} else if type_ == 1 {
		if sv <= fv {
			return true
		}
	} else if type_ == 2 {
		if sv >= fv {
			return true
		}
	}
	return false
}

func char_check(sv, fv string, type_ int) bool {
	if type_ == 0 {
		return strings.Contains(fv, sv)
	} else if type_ == 1 {
		return strings.Contains(sv, fv)
	}

	return false
}

func filter_player_check(server *QWServer, filter *filter) bool {
	return num_check(float32(server.numplayers), filter.fvalue, filter.type_)
}

func filter_map_check(server *QWServer, filter *filter) bool {
	if server.map_ != nil {
		return char_check(*server.map_, filter.value, filter.type_)
	}
	return false
}

func filter_hostname_check(server *QWServer, filter *filter) bool {
	if server.hostname != nil {
		return char_check(*server.hostname, filter.value, filter.type_)
	}
	return false
}

func filter_teamplay_check(server *QWServer, filter *filter) bool {
	return num_check(float32(server.teamplay), filter.fvalue, filter.type_)
}

func filter_max_clients_check(server *QWServer, filter *filter) bool {
	return num_check(float32(server.maxclients), filter.fvalue, filter.type_)
}

func filter_ping_check(server *QWServer, filter *filter) bool {
	return num_check(float32(server.pingtime/1000), filter.fvalue, filter.type_)
}

const SB_FILTER_TYPE_MAX = 6

var filter_types = [SB_FILTER_TYPE_MAX]filter_type_t{
	{0, "players", "amount of players on the servers", filter_player_check},
	{1, "map", "mapname", filter_map_check},
	{1, "hostname", "hostname", filter_hostname_check},
	{0, "teamplay", "teamplay", filter_teamplay_check},
	{0, "max_clients", "max clients allowed on server", filter_max_clients_check},
	{0, "ping", "ping to the server", filter_ping_check},
}

func (b *Browser) SB_Proxy_Connect(server *QWServer, now float64) {
	if b.qtvr != nil {
		QTVR_Destroy(b.qtvr)
	}

	b.qtvr = QTVR_Create(sb_qtv_lookup.String(), server.addr.String())
	if b.qtvr == nil {
		console.Printf("QTV Retriever not running.\n")
		return
	}

	console.Printf("Retrieving proxy for %s\n", server.addr.String())
	b.qtv_connect_pending = true
	b.qtv_connect_time = now
}

func Filter_Type_String(type_ int) string {
	switch type_ {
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

func (b *Browser) sb_add_tab(name string) *tab_t {
	tab := &tab_t{}

	tab.column_types = make([]tab_column_type, 4)

	tab.name = name

	if b.tab_first == nil {
		b.tab_first = tab
	}

	if b.tab_last == nil {
		b.tab_last = tab
	} else {
		b.tab_last.next = tab
		tab.prev = b.tab_last
		b.tab_last = b.tab_last.next
	}

	if b.tab_active == nil {
		b.tab_active = tab
	}

	if name == "friends" {
		tab.friends = true
	}

	tab.column_types[0].type_ = SBCT_PING
	tab.column_types[1].type_ = SBCT_PLAYERS
	tab.column_types[2].type_ = SBCT_MAP
	tab.column_types[3].type_ = SBCT_HOSTNAME

	tab.columns = 4

	tab.sort = 1

	return tab
}

func (b *Browser) sb_del_tab(tab *tab_t) {
	if tab.next == nil && tab.prev == nil {
		b.tab_first, b.tab_last, b.tab_active = nil, nil, nil
	} else if tab.next != nil && tab.prev == nil {
		b.tab_first = tab.next
		tab.next.prev = nil
		if tab == b.tab_active {
			b.tab_active = tab.next
		}
	} else if tab.next == nil && tab.prev != nil {
		tab.prev.next = nil
		b.tab_last = tab.prev
		if tab == b.tab_active {
			b.tab_active = tab.prev
		}
	} else {
		tab.prev.next = tab.next
		tab.next.prev = tab.prev
		if tab == b.tab_active {
			b.tab_active = tab.next
		}
	}
}

func (b *Browser) sb_del_tab_by_name(name string) {
	for tab := b.tab_first; tab != nil; tab = tab.next {
		if tab.name == name {
			b.sb_del_tab(tab)
			return
		}
	}

	console.Printf("tab \"%s\" not found.\n", name)
}

func (b *Browser) SB_Set_Statusbar(format string, a ...any) {
	b.sb_status_bar = qtext.Snprintf(512, format, a...)
}

func (b *Browser) SB_Refresh() {
	b.sb_full_refresh_pending = true

	if b.serverscanner != nil {
		ServerScanner_FreeServers(b.serverscanner, b.sb_qw_server)
		ServerScanner_Delete(b.serverscanner)
	}
	b.serverscanner = nil
	b.sb_qw_server = nil
	b.current_selected_server = nil
	b.sb_qw_server_count = 0
	b.serverscanner = ServerScanner_Create(sb_masterserver.String(), sb_masterserver_http.String())
	if b.serverscanner == nil {
		b.SB_Set_Statusbar("error creating server scanner!")
	}

	for tab := b.tab_first; tab != nil; tab = tab.next {
		tab.sb_position = 0
		tab.changed = false
	}
}

// str is the whole C buffer, the text ends at its first NUL
func handle_textbox(key int, str []byte, position *int) {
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

func Check_Server_Against_Filter(tab *tab_t, server *QWServer) bool {
	for _, fe := range tab.filters {
		if !filter_types[fe.key].compare_function(server, fe) {
			return false
		}
	}
	return true
}

func remove_colors(str string, size int) string {
	new_string := make([]byte, 0, size)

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
		new_string = append(new_string, qtext.Readable[qtext.At(str, ptr)])

		ptr++
		x++
	}

	return string(new_string)
}

func check_player_name(name string, server *QWServer) bool {
	player := name

	if server.numplayers == 0 && server.numspectators == 0 {
		return false
	}

	for i := uint32(0); i < server.numplayers; i++ {
		if server.players[i].name != nil {
			player_uncolored := remove_colors(*server.players[i].name, len(*server.players[i].name))
			if qtext.IndexFold(player_uncolored, player) >= 0 {
				return true
			}
		}
	}

	for i := uint32(0); i < server.numspectators; i++ {
		if server.spectators[i].name != nil {
			player_uncolored := remove_colors(*server.spectators[i].name, len(*server.spectators[i].name))
			if qtext.IndexFold(player_uncolored, player) >= 0 {
				return true
			}
		}
	}
	return false
}

func check_player(tab *tab_t, server *QWServer) bool {
	return check_player_name(tab.player_filter, server)
}

func check_text_hm(text string, server *QWServer) bool {
	if server.hostname != nil {
		if qtext.IndexFold(*server.hostname, text) >= 0 {
			return true
		}
	}
	if server.map_ != nil {
		if qtext.IndexFold(*server.map_, text) >= 0 {
			return true
		}
	}
	if server.gamedir != nil {
		if qtext.IndexFold(*server.gamedir, text) >= 0 {
			return true
		}
	}
	return false
}

func check_text(tab *tab_t, server *QWServer) bool {
	return check_text_hm(tab.text_filter, server)
}

// the comparators take indices into sb_qw_server

func (b *Browser) activity_then_ping_compare(i, j int) int {
	x := b.sb_qw_server[i]
	y := b.sb_qw_server[j]

	x_empty, y_empty := 1, 1
	if x.numplayers > 0 {
		x_empty = 0
	}
	if y.numplayers > 0 {
		y_empty = 0
	}

	if x_empty != y_empty {
		return x_empty - y_empty
	}

	ping_cmp := int(int32(x.pingtime/1000)) - int(int32(y.pingtime/1000))
	if ping_cmp != 0 {
		return ping_cmp
	}

	return qtext.CompareFold(*x.hostname, *y.hostname)
}

func (b *Browser) sort_tab(tab *tab_t) {
	idx := tab.server_index[:tab.server_count]
	sort.SliceStable(idx, func(i, j int) bool {
		return b.activity_then_ping_compare(idx[i], idx[j]) < 0
	})
}

func stubby(tab *tab_t, server *QWServer) bool {
	return true
}

func (b *Browser) update_friends_tab(tab *tab_t) {
	tab.max_hostname_length = 0

	count := 0
	for s := b.friends; s != nil; s = s.next {
		for x := uint(0); x < b.sb_qw_server_count; x++ {
			if check_player_name(s.name, b.sb_qw_server[x]) {
				count++
			}
		}
	}

	tab.server_index = nil
	tab.friend_links = nil

	if count > 10000 || count <= 0 {
		tab.server_count = 0
		tab.sb_position = 0
		return
	}

	tab.server_index = make([]int, count)
	tab.friend_links = make([]*sb_friend, count)

	tab.server_count = count

	i := 0
	for s := b.friends; s != nil; s = s.next {
		for x := uint(0); x < b.sb_qw_server_count; x++ {
			if check_player_name(s.name, b.sb_qw_server[x]) {
				tab.friend_links[i] = s
				tab.server_index[i] = int(x)
				i++
			}
		}
	}
}

func (b *Browser) update_tab(tab *tab_t) {
	var cf func(tab *tab_t, server *QWServer) bool

	tab.max_hostname_length = 0

	if tab.friends {
		b.update_friends_tab(tab)
		return
	}

	if len(tab.filters) != 0 && tab.player_filter == "" {
		cf = Check_Server_Against_Filter
	} else if tab.player_filter != "" {
		cf = check_player
	} else if tab.text_filter != "" {
		cf = check_text
	} else {
		cf = stubby
	}

	tab.server_index = nil

	count := 0
	for x := uint(0); x < b.sb_qw_server_count; x++ {
		if cf(tab, b.sb_qw_server[x]) {
			count++
		}
	}

	if count > 10000 || count <= 0 {
		tab.server_count = 0
		tab.sb_position = 0
		return
	}

	tab.server_index = make([]int, count)

	tab.server_count = count

	i := 0
	for x := uint(0); x < b.sb_qw_server_count; x++ {
		if cf(tab, b.sb_qw_server[x]) {
			tab.server_index[i] = int(x)
			i++
		}
	}

	if tab.sb_position >= tab.server_count {
		tab.sb_position = tab.server_count - 1
	}
	if tab.sb_position < 0 {
		tab.sb_position = 0
	}

	b.sort_tab(tab)

	for x := 0; x < tab.columns; x++ {
		tab.column_types[x].length = 0
	}

	// indexes sb_qw_server directly rather than through server_index, as in C
	for i := 0; i < tab.server_count; i++ {
		for x := 0; x < tab.columns; x++ {
			switch tab.column_types[x].type_ {
			case SBCT_PING:
				temp := sbDigits(int32(b.sb_qw_server[i].pingtime / 1000))
				if temp < 4 {
					temp = 4
				}
				if temp > tab.column_types[x].length {
					tab.column_types[x].length = temp
				}
			case SBCT_PLAYERS:
				tab.column_types[x].length = 7
			case SBCT_MAP:
				if b.sb_qw_server[i].map_ != nil {
					temp := len(*b.sb_qw_server[i].map_)
					if temp > tab.column_types[x].length {
						tab.column_types[x].length = temp
					}
				}
			case SBCT_HOSTNAME:
				if b.sb_qw_server[i].hostname != nil {
					temp := len(*b.sb_qw_server[i].hostname)
					if temp > tab.column_types[x].length {
						tab.column_types[x].length = temp
					}
				}
			}
		}
	}

	if !tab.changed {
		return
	}

	if tab == b.tab_active {
		if b.current_selected_server != nil {
			i := 0
			for ; i < tab.server_count; i++ {
				if b.current_selected_server == b.sb_qw_server[tab.server_index[i]] {
					break
				}
			}
			if i == tab.server_count {
				return
			}
			tab.sb_position = i
		} else {
			i := tab.server_index[tab.sb_position]
			b.current_selected_server = b.sb_qw_server[i]
		}
	}
}

func (b *Browser) SB_Update_Tabs() {
	for tab := b.tab_first; tab != nil; tab = tab.next {
		b.update_tab(tab)
	}
}

func (b *Browser) SB_Help_Handler(key int) {
	if key == int(input.KeyEscape) {
		b.sb_active_window = b.sb_help_prev
		return
	}

	if key == int(input.KeyRightArrow) {
		b.sb_active_help_window++
		if b.sb_active_help_window >= SB_HELP_WINDOWS {
			b.sb_active_help_window = 0
		}
		return
	}

	if key == int(input.KeyLeftArrow) {
		b.sb_active_help_window--
		if b.sb_active_help_window <= 0 {
			b.sb_active_help_window = SB_HELP_WINDOWS - 1
		}
		return
	}
}

func (b *Browser) SB_Close() {
	input.KeyDest = b.old_keydest
	b.sb_open = false
}

// The server under the cursor; nil where C would read past the list.
func (b *Browser) sb_selected_server(tab *tab_t) *QWServer {
	i := tab.sb_position
	if tab.server_index != nil {
		if i < 0 || i >= len(tab.server_index) {
			return nil
		}
		i = tab.server_index[i]
	}
	if i < 0 || i >= len(b.sb_qw_server) {
		return nil
	}
	return b.sb_qw_server[i]
}

func (b *Browser) SB_Key(key int, now float64) {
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

	if b.sb_active_window == SB_HELP {
		b.SB_Help_Handler(key)
		return
	}

	if key == 'h' && input.Down(input.KeyCtrl) {
		b.sb_help_prev = b.sb_active_window
		b.sb_active_window = SB_HELP
		return
	}

	if b.sb_active_window == SB_FILTER {
		if b.sb_filter_delete {
			if key == 'y' {
				b.SB_Filter_Delete_Filter()
				b.SB_Update_Tabs()
			}
			b.sb_filter_delete = false
			return
		}

		if b.sb_filter_insert {
			b.SB_Filter_Insert_Handler(key)
			return
		}

		if key == int(input.KeyDownArrow) {
			b.sb_selected_filter++
			if b.sb_selected_filter >= len(b.tab_active.filters) {
				b.sb_selected_filter = 0
			}
			return
		}

		if key == int(input.KeyUpArrow) {
			b.sb_selected_filter--
			if b.sb_selected_filter < 0 {
				b.sb_selected_filter = len(b.tab_active.filters)
			}
			return
		}

		if key == int(input.KeyIns) {
			b.sb_filter_insert = true
			return
		}

		if key == int(input.KeyEnter) {
			return
		}

		if key == int(input.KeyDel) {
			b.sb_filter_delete = true
			return
		}
	}

	if b.sb_active_window == SB_SERVER {
		tab := b.tab_active

		if b.sb_player_filter {
			tab.changed = true
			update := false
			if key == int(input.KeyEscape) {
				b.sb_player_filter = false
				return
			}

			if key == int(input.KeyEnter) {
				b.sb_player_filter = false
			}

			handle_textbox(key, b.sb_player_filter_entry[:], &b.sb_player_filter_entry_position)
			if tab.player_filter != "" {
				tab.player_filter = ""
				update = true
			}
			if entry := qtext.BufString(b.sb_player_filter_entry[:], 0); len(entry) > 0 {
				tab.player_filter = entry
				b.update_tab(tab)
			}
			if update {
				b.update_tab(tab)
			}

			if key != int(input.KeyUpArrow) && key != int(input.KeyDownArrow) && key != int(input.KeyEnter) {
				return
			}
		}

		if b.sb_text_filter {
			tab.changed = true
			update := false
			if key == int(input.KeyEscape) {
				b.sb_text_filter = false
				return
			}

			if key == int(input.KeyEnter) {
				b.sb_text_filter = false
			}

			handle_textbox(key, b.sb_text_filter_entry[:], &b.sb_text_filter_entry_position)
			if tab.text_filter != "" {
				tab.text_filter = ""
				update = true
			}
			if entry := qtext.BufString(b.sb_text_filter_entry[:], 0); len(entry) > 0 {
				tab.text_filter = entry
				b.update_tab(tab)
			}
			if update {
				b.update_tab(tab)
			}

			if key != int(input.KeyUpArrow) && key != int(input.KeyDownArrow) && key != int(input.KeyEnter) {
				return
			}
		}

		if b.sb_server_insert {
			b.SB_Server_Insert_Handler(key)
			return
		}

		if key == int(input.KeyIns) {
			if b.tab_active.friends {
				return
			}
			b.sb_server_insert = true
		}

		if key == int(input.KeyUpArrow) {
			if b.sb_qw_server == nil {
				return
			}

			if input.Down(input.KeyShift) {
				tab.sb_position -= 10
			} else if input.Down(input.KeyCtrl) {
				tab.sb_position -= 20
			} else {
				tab.sb_position--
			}

			if tab.sb_position < 0 {
				tab.sb_position = 0
			}

			if tab.server_count == 0 || tab.sb_position > tab.server_count {
				b.current_selected_server = nil
				return
			}

			i := tab.server_index[tab.sb_position]
			b.current_selected_server = b.sb_qw_server[i]
			tab.changed = true
			return
		}

		if key == int(input.KeyDownArrow) {
			if b.sb_qw_server == nil {
				return
			}

			if input.Down(input.KeyShift) {
				tab.sb_position += 10
			} else if input.Down(input.KeyCtrl) {
				tab.sb_position += 20
			} else {
				tab.sb_position++
			}
			if tab.sb_position >= tab.server_count {
				tab.sb_position = tab.server_count - 1
			}

			if tab.server_count == 0 || tab.sb_position > tab.server_count {
				b.current_selected_server = nil
				return
			}

			i := tab.server_index[tab.sb_position]
			b.current_selected_server = b.sb_qw_server[i]
			tab.changed = true
			return
		}

		if key == int(input.KeyEnter) {
			if b.sb_qw_server == nil {
				return
			}

			server := b.sb_selected_server(tab)
			if server == nil {
				return
			}

			if input.Down(input.KeyCtrl) {
				cmd.AddText("spectator 1\n")
				cmd.AddText(fmt.Sprintf("connect %s\n", server.addr.String()))
				b.SB_Close()
				return
			}

			if input.Down(input.KeyShift) {
				b.SB_Proxy_Connect(server, now)
				b.SB_Close()
				return
			}

			if server.maxclients == server.numplayers {
				cmd.AddText("spectator 1\n")
			} else {
				cmd.AddText("spectator 0\n")
			}

			cmd.AddText(fmt.Sprintf("connect %s\n", server.addr.String()))
			b.SB_Close()
			return
		}

		if key == 'f' && input.Down(input.KeyCtrl) {
			b.sb_player_filter = true
			return
		}

		if key == '/' {
			b.sb_text_filter = true
			return
		}

		if key == 'r' {
			if input.Down(input.KeyCtrl) {
				if b.sb_ctrlr_count_in_session == 0 && b.serverscanner != nil {
					ServerScanner_RescanAll(b.serverscanner)
				} else {
					b.SB_Refresh()
				}
				b.sb_ctrlr_count_in_session++
				return
			}

			if now-b.sb_last_rescan_time < 0.5 {
				return
			}

			if b.sb_qw_server != nil {
				if server := b.sb_selected_server(tab); server != nil {
					ServerScanner_RescanServer(b.serverscanner, server)
					b.sb_last_rescan_time = now
				}
			}
		}
	}

	if key == int(input.KeyEscape) {
		b.SB_Close()
		return
	}
}

// SB_Server_Add is commented out in C

func SB_Add_Filter_To_Tab(tab *tab_t, key, type_ int, value string) {
	if tab == nil {
		return
	}

	if len(value) == 0 {
		return
	}

	f := &filter{}

	f.key = key

	f.keyword = filter_types[key].name

	f.type_ = type_

	f.value = value

	if filter_types[key].type_ == 0 {
		f.fvalue = float32(qtext.Atof(value))
	}

	tab.filters = append(tab.filters, f)
	if i := len(f.keyword); tab.max_filter_keyword_length < i {
		tab.max_filter_keyword_length = i
	}
}

func (b *Browser) sb_default_tabs() {
	b.sb_add_tab("all")
	tab := b.sb_add_tab("duel")
	SB_Add_Filter_To_Tab(tab, 0, 2, "1")
	SB_Add_Filter_To_Tab(tab, 4, 0, "2")
	tab = b.sb_add_tab("2on2")
	SB_Add_Filter_To_Tab(tab, 0, 2, "1")
	SB_Add_Filter_To_Tab(tab, 4, 0, "4")
	tab = b.sb_add_tab("4on4")
	SB_Add_Filter_To_Tab(tab, 0, 2, "1")
	SB_Add_Filter_To_Tab(tab, 4, 0, "8")
	b.sb_add_tab("friends")
}

func (b *Browser) SB_Activate_f() {
	if b.sb_open {
		return
	}

	b.old_keydest = input.KeyDest
	input.KeyDest = input.DestBrowser
	b.sb_open = true
	b.sb_ctrlr_count_in_session = 0

	if b.tab_first == nil {
		b.sb_default_tabs()
		b.tab_active = b.tab_first
	}

	if sb_refresh_on_activate.Float() == 1 || b.serverscanner == nil {
		b.SB_Refresh()
	}
	b.SB_Update_Tabs()
}

func (b *Browser) check_selected_type(type_ int) int {
	var max int

	if filter_types[b.sb_filter_insert_selected_key].type_ == 0 {
		max = 3
	} else {
		max = 2
	}

	if type_ < 0 {
		type_ = max - 1
	}
	if type_ >= max {
		type_ = 0
	}

	return type_
}

func (b *Browser) SB_Filter_Insert_Handler(key int) {
	if key == int(input.KeyEnter) {
		SB_Add_Filter_To_Tab(b.tab_active, b.sb_filter_insert_selected_key, b.sb_filter_insert_selected_type, qtext.BufString(b.sb_filter_insert_value[:], 0))
		b.sb_filter_insert = false
		b.sb_filter_insert_value_position = 0
		b.update_tab(b.tab_active)
		b.sb_default_settings = false
		return
	}

	if key == int(input.KeyTab) {
		b.sb_filter_insert_selected_box++
		if b.sb_filter_insert_selected_box > 2 {
			b.sb_filter_insert_selected_box = 0
		}

		return
	}

	if key == int(input.KeyEscape) {
		b.sb_filter_insert = false
		return
	}

	if b.sb_filter_insert_selected_box == 1 {
		if key == int(input.KeyDownArrow) {
			b.sb_filter_insert_selected_type--
		} else if key == int(input.KeyUpArrow) {
			b.sb_filter_insert_selected_type++
		}

		b.sb_filter_insert_selected_type = b.check_selected_type(b.sb_filter_insert_selected_type)
		return
	}

	if b.sb_filter_insert_selected_box == 2 {
		handle_textbox(key, b.sb_filter_insert_value[:], &b.sb_filter_insert_value_position)
		return
	}

	if b.sb_filter_insert_selected_box == 0 {
		if key == int(input.KeyDownArrow) {
			b.sb_filter_insert_selected_key--
		} else if key == int(input.KeyUpArrow) {
			b.sb_filter_insert_selected_key++
		}

		if b.sb_filter_insert_selected_key < 0 {
			b.sb_filter_insert_selected_key = SB_FILTER_TYPE_MAX - 1
		}
		if b.sb_filter_insert_selected_key >= SB_FILTER_TYPE_MAX {
			b.sb_filter_insert_selected_key = 0
		}

		b.sb_filter_insert_selected_type = b.check_selected_type(b.sb_filter_insert_selected_type)
		return
	}
}

func (b *Browser) SB_Filter_Delete_Filter() {
	if b.sb_selected_filter < 0 || b.sb_selected_filter >= len(b.tab_active.filters) {
		return
	}
	b.tab_active.filters = append(b.tab_active.filters[:b.sb_selected_filter], b.tab_active.filters[b.sb_selected_filter+1:]...)
}

func (b *Browser) SB_Server_Insert_Handler(key int) {
	if key == int(input.KeyTab) {
		b.sb_server_insert_selected_box++
		if b.sb_server_insert_selected_box > 1 {
			b.sb_server_insert_selected_box = 0
		}
		return
	}

	if key == int(input.KeyEscape) {
		b.sb_server_insert = false
		return
	}

	if key == int(input.KeyEnter) {
		// SB_Server_Add does nothing
		b.sb_server_insert = false
		return
	}

	if b.sb_server_insert_selected_box == 0 {
		handle_textbox(key, b.sb_server_insert_ip[:], &b.sb_server_insert_ip_position)
		return
	}

	if b.sb_server_insert_selected_box == 1 {
		handle_textbox(key, b.sb_server_insert_port[:], &b.sb_server_insert_port_position)
		return
	}
}

func (b *Browser) SB_Draw_Tabs() {
	width := int(b.renderer.ConWidth) / 8

	x := len(b.tab_active.name)
	if x%2 != 0 {
		x++
	}

	l := x
	x = x/2 + 1

	b.renderer.DrawColoredString((width/2-x)*8, 0, fmt.Sprintf("&cf44<%-*s>", l, b.tab_active.name), 1)
	l = width/2 - x - 1
	r := width/2 + x + 1

	i := l
	for tab := b.tab_active.prev; tab != nil; tab = tab.prev {
		x = len(tab.name)
		i -= x
		b.renderer.DrawString(i*8, 0, tab.name)
		i--
	}

	i = r
	for tab := b.tab_active.next; tab != nil; tab = tab.next {
		x = len(tab.name)
		b.renderer.DrawString(i*8, 0, tab.name)
		i += x
		i++
	}
}

func (b *Browser) SB_Draw_Background() {
	b.renderer.Fill(0, 0, int(b.renderer.ConWidth), int(b.renderer.ConHeight), int(sb_bg_color.Float()))
}

func (b *Browser) SB_Draw_Filter_Insert() {
	i := 0
	b.renderer.DrawString(8, 24, filter_types[b.sb_filter_insert_selected_key].name)
	b.renderer.DrawString(0, 24+b.sb_filter_insert_selected_box*8, ">")
	b.renderer.DrawString(8, 48+8*i, "press arrow up/down to switch trough available options")
	i++
	b.renderer.DrawString(8, 48+8*i, "tab to switch trough the entry fields")
	i++
	b.renderer.DrawString(8, 48+8*i, "esc to leave")
	i++

	if b.sb_filter_insert_selected_box == 0 {
		b.renderer.DrawString(8, 48+8*i, filter_types[b.sb_filter_insert_selected_key].description)
		i++
	}

	if b.sb_filter_insert_selected_box == 1 {
		// both branches show the numeric operators in C
		b.renderer.DrawString(8, 48+8*i, filter_num_operators[b.sb_filter_insert_selected_type])
	}

	if filter_types[b.sb_filter_insert_selected_key].type_ == 0 {
		b.renderer.DrawString(8, 32, filter_num_operators[b.sb_filter_insert_selected_type])
	} else {
		b.renderer.DrawString(8, 32, filter_char_operators[b.sb_filter_insert_selected_type])
	}

	b.renderer.DrawString(8, 40, qtext.BufString(b.sb_filter_insert_value[:], 0))
	if b.sb_filter_insert_selected_box == 2 {
		b.renderer.DrawString(8+8*b.sb_filter_insert_value_position, 40, "_")
	}
}

func (b *Browser) SB_Draw_Filter() {
	if b.sb_filter_insert {
		b.SB_Draw_Filter_Insert()
		return
	}

	b.renderer.DrawString(8, 16, "Filter:")
	for i, filter := range b.tab_active.filters {
		if i == b.sb_selected_filter {
			b.renderer.DrawString(0, 24+i*8, ">")
		}
		b.renderer.DrawString(8, 24+i*8, fmt.Sprintf("%*s %5s %s", b.tab_active.max_filter_keyword_length, filter.keyword, Filter_Type_String(filter.type_), filter.value))
	}
}

func (b *Browser) SB_Draw_Server_Insert() {
	b.renderer.DrawString(8, 24, fmt.Sprintf("ip: %s", qtext.BufString(b.sb_server_insert_ip[:], 0)))
	if b.sb_server_insert_selected_box == 0 {
		b.renderer.DrawString(8+8*(b.sb_server_insert_ip_position+3), 24, "_")
	}

	b.renderer.DrawString(8, 32, fmt.Sprintf("port: %s", qtext.BufString(b.sb_server_insert_port[:], 0)))
	if b.sb_server_insert_selected_box == 1 {
		b.renderer.DrawString(8+8*(b.sb_server_insert_port_position+6), 32, "_")
	}
}

func sort_players_team(x, y *QWPlayer) int {
	if x.team != nil && y.team != nil {
		if i := strings.Compare(*x.team, *y.team); i == 0 {
			return int(int32(y.frags - x.frags))
		} else {
			return i
		}
	}

	return int(int32(y.frags - x.frags))
}

func sort_players(x, y *QWPlayer) int {
	return int(int32(y.frags - x.frags))
}

func (b *Browser) sbRowString() string {
	if len(b.sbRow) == 0 {
		return ""
	}
	return unsafe.String(&b.sbRow[0], len(b.sbRow))
}

// "%-*.*s " with width as both the precision and the field width
func (b *Browser) sbRowStr(k *int, s string, width int) {
	if len(s) > width {
		s = s[:width]
	}
	*k += width + 1
	b.sbRow = append(b.sbRow, s...)
	for n := len(s); n < width; n++ {
		b.sbRow = append(b.sbRow, ' ')
	}
	b.sbRow = append(b.sbRow, ' ')
	b.sbRow = b.sbRow[:min(len(b.sbRow), 511)]
}

// "%*d" followed by sep
func (b *Browser) sbRowInt(k *int, v int32, width int, sep byte) {
	*k += max(sbDigits(v), width) + 1
	b.sbRow = append(qtext.AppendPadInt(b.sbRow, int64(v), width), sep)
	b.sbRow = b.sbRow[:min(len(b.sbRow), 511)]
}

func sbDigits(v int32) int {
	var tmp [12]byte
	return len(strconv.AppendInt(tmp[:0], int64(v), 10))
}

func (b *Browser) SB_Draw_Server(now float64) {
	var k, i, x, y, z int
	var offset int
	var hostname, map_ string
	var server *QWServer

	if b.sb_server_insert {
		b.SB_Draw_Server_Insert()
		return
	}

	if b.sb_qw_server_count == 0 {
		return
	}

	tab := b.tab_active
	if tab == nil {
		return
	}
	player_space := 0

	// Header
	var str string
	b.sbRow = b.sbRow[:0]
	k = 0
	for x = 0; x < tab.columns; x++ {
		b.sbRowStr(&k, column_names[tab.column_types[x].type_], tab.column_types[x].length)

		if k >= 512 {
			break
		}
	}
	b.renderer.DrawColoredString(8, 16, b.sbRowString(), 0)

	if b.sb_player_filter || b.sb_text_filter {
		kind := "player search"
		if b.sb_text_filter {
			kind = "text search"
		}
		str = qtext.Snprintf(512, "Server: %*d/%*d - %s: ", b.sb_server_count_width, tab.sb_position+1, b.sb_server_count_width, tab.server_count, kind)
		i = len(str)
		b.renderer.DrawString(8, 8, str)
		x = 1
		if tab.player_filter != "" || tab.text_filter != "" {
			s := tab.player_filter
			if tab.text_filter != "" {
				s = tab.text_filter
			}
			x = len(s)
			if x == 0 {
				x = 1
			} else {
				x += 1
			}

			if b.sb_player_filter || b.sb_text_filter {
				b.renderer.Fill(8+i*8, 8, x*8, 8, 55)
			}
			b.renderer.DrawString(8+i*8, 8, s)
		} else {
			if b.sb_player_filter || b.sb_text_filter {
				b.renderer.Fill(8+i*8, 8, x*8, 8, 55)
			}
		}

		if b.sb_player_filter && !b.sb_text_filter {
			if b.sb_player_filter_blink_time < now {
				b.renderer.DrawCharacter(8+i*8+b.sb_player_filter_entry_position*8, 8, 11)
			}

			if b.sb_player_filter_blink_time+float64(float32(0.2)) < now {
				b.sb_player_filter_blink_time = now + float64(float32(0.2))
			}
		}

		if b.sb_text_filter {
			if b.sb_text_filter_blink_time < now {
				b.renderer.DrawCharacter(8+i*8+b.sb_text_filter_entry_position*8, 8, 11)
			}

			if b.sb_text_filter_blink_time+float64(float32(0.2)) < now {
				b.sb_text_filter_blink_time = now + float64(float32(0.2))
			}
		}
	} else {
		b.renderer.DrawString(8, 8, qtext.Scratchf(1024, "Server: %*d/%*d ", b.sb_server_count_width, tab.sb_position+1, b.sb_server_count_width, tab.server_count))
	}

	if tab.server_count == 0 {
		return
	}

	line_space := int(b.renderer.ConHeight)/8 - 4
	if sb_player_drawing.Float() == 1 {
		if tab.server_index == nil {
			z = tab.sb_position
		} else {
			z = tab.server_index[tab.sb_position]
		}

		if b.sb_qw_server[z].numplayers != 0 || b.sb_qw_server[z].numspectators != 0 {
			player_space = int(b.sb_qw_server[z].numspectators + b.sb_qw_server[z].numplayers + 1)
		}
		z = 0
	}

	x = 0
	if tab.server_count > line_space {
		x = int(float32(tab.sb_position) - float32(line_space)/2.0)
		if x < 0 {
			x = 0
			offset = tab.sb_position
		} else if x > tab.server_count-line_space {
			x = tab.server_count - line_space
			offset = line_space - (tab.server_count - tab.sb_position)
		} else {
			offset = tab.sb_position - x
		}
	} else {
		offset = tab.sb_position
	}

	offset += z
	y = x + 1

	for i = 0; x < tab.server_count && i < line_space; i, x = i+1, x+1 {
		if tab.server_index == nil {
			z = x
		} else {
			z = tab.server_index[x]
		}
		server = b.sb_qw_server[z]

		if server.hostname == nil {
			hostname = server.addr.String()
		} else {
			hostname = *server.hostname
		}

		if server.map_ == nil {
			map_ = " "
		} else {
			map_ = *server.map_
		}

		if sb_color_bg.Float() == 1 {
			if server.maxclients == server.numplayers {
				if server.maxspectators == server.numspectators {
					b.renderer.Fill(0, 24+i*8, int(b.renderer.ConWidth), 8, int(sb_color_bg_full.Float()))
				} else {
					b.renderer.Fill(0, 24+i*8, int(b.renderer.ConWidth), 8, int(sb_color_bg_specable.Float()))
				}
			} else if server.maxclients > server.numplayers && server.numplayers > 0 {
				b.renderer.Fill(0, 24+i*8, int(b.renderer.ConWidth), 8, int(sb_color_bg_free.Float()))
			} else if server.numplayers == 0 {
				b.renderer.Fill(0, 24+i*8, int(b.renderer.ConWidth), 8, int(sb_color_bg_empty.Float()))
			}
		}

		if server == b.current_selected_server {
			b.renderer.Fill(0, 24+i*8, int(b.renderer.ConWidth), 9, 171)
		}

		b.sbRow = b.sbRow[:0]

		k = 0
		for tab_type := 0; tab_type < tab.columns; tab_type++ {
			length := tab.column_types[tab_type].length
			switch tab.column_types[tab_type].type_ {
			case SBCT_PING:
				b.sbRowInt(&k, int32(server.pingtime/1000), length, ' ')
			case SBCT_PLAYERS:
				b.sbRowInt(&k, int32(server.numplayers), 3, '/')
				b.sbRowInt(&k, int32(server.maxclients), 3, ' ')
			case SBCT_MAP:
				b.sbRowStr(&k, map_, length)
			case SBCT_HOSTNAME:
				b.sbRowStr(&k, hostname, length)
			}

			if k >= 512 {
				break
			}
		}

		b.renderer.DrawString(8, 24+i*8, b.sbRowString())

		y++
	}
	b.renderer.DrawString(0, 24+offset*8, ">")

	if b.sb_qw_server_count == 0 {
		return
	}

	if tab.sb_position < 0 || tab.sb_position >= tab.server_count {
		return
	}

	if tab.server_index != nil {
		x = tab.sb_position
		x = tab.server_index[x]
		if x > int(b.sb_qw_server_count) {
			return
		}
		server = b.sb_qw_server[x]
	} else {
		if tab.sb_position > int(b.sb_qw_server_count) {
			return
		}
		server = b.sb_qw_server[tab.sb_position]
	}

	if server == nil {
		return
	}

	if sb_player_drawing.Float() == 1 {
		if server.numplayers == 0 && server.numspectators == 0 {
			return
		}
		y = (line_space - player_space) + 3
		if y < offset+3 {
			y = offset + 1 + 3
		}

		b.renderer.Fill(0, y*8, int(b.renderer.ConWidth), player_space*8, 113)
		b.renderer.Fill(0, y*8, int(b.renderer.ConWidth), 8, 20)
		b.renderer.DrawString(0, y*8, "ping time frags team")
		y++

		sorted_players := b.sb_sorted_players[:0]
		for i := range int(server.numplayers) {
			sorted_players = append(sorted_players, &server.players[i])
		}
		b.sb_sorted_players = sorted_players

		if server.teamplay > 0 {
			slices.SortStableFunc(sorted_players, sort_players_team)
		} else {
			slices.SortStableFunc(sorted_players, sort_players)
		}

		for _, player := range sorted_players {
			if player.name != nil {
				b.renderer.Fill((5+5)*8, y*8, 5*8, 4, Color_For_Map(int(int32(player.topcolor))))
				b.renderer.Fill((5+5)*8, y*8+4, 5*8, 4, Color_For_Map(int(int32(player.bottomcolor))))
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

func (b *Browser) SB_Draw_Status_Bar() {
	var hint string

	if b.sb_ctrlr_count_in_session == 0 {
		hint = "Ctrl+R: refresh   R: update selected"
	} else {
		hint = "Ctrl+R: full rescan   R: update selected"
	}

	line := qtext.Scratchf(512, "%-24s%s", b.sb_status_bar, hint)
	b.renderer.DrawString(0, int(b.renderer.ConHeight)-8, line)
}

func (b *Browser) SB_Draw_Help() {
	i := 0

	lines := func(y0 int, texts ...string) {
		for _, text := range texts {
			b.renderer.DrawString(8, y0+8*i, text)
			i++
		}
	}

	lines(0, "press arrow left/right to switch help screens", "esc to quit")
	if b.sb_active_help_window == 0 {
		lines(8, "general controls:",
			" 1->0, arrow left/right -  to switch tabs",
			" arrow up/down - to scroll, use shift/ctrl to modify jump length",
			" esc - will quit submenus, browser")
	} else if b.sb_active_help_window == 1 {
		lines(8, "server screen:",
			" ctrl + r - rescan all server",
			" r - rescan selected server",
			" enter - to join as player",
			" ctrl + enter - to join as spectator",
			" shift + enter - to join via qtv",
			" ctrl + f - start player search",
			" tab - to switch through sort mode")
	} else if b.sb_active_help_window == 2 {
		lines(8, "filter screen:",
			" insert - to add filter")
	} else if b.sb_active_help_window == 3 {
		lines(8, "insert filter screen:",
			" tab - to switch through entry boxes",
			" arrow up/down - to select compare type")
	}
}

func (b *Browser) SB_Frame(now float64) {
	if b.qtv_connect_pending {
		if !QTVR_Waiting(b.qtvr) {
			proxy_stream, ok := QTVR_Get_Retval(b.qtvr)
			b.qtv_connect_pending = false
			if ok {
				cmd.AddText(fmt.Sprintf("alias f_qtv \"say .qtv %s\"; connect %s; echo qtv will buffer for 10 seconds please be patient", proxy_stream, sb_qtv_proxy.String()))
			} else {
				console.Printf("Sorry could not get a qtv reply.\n")
			}

			QTVR_Destroy(b.qtvr)
			b.qtvr = nil
		}

		// C destroys the retriever a second time when the reply and the
		// timeout fall in the same frame
		if b.qtvr != nil && float64(sb_qtv_connect_timeout.Float())+b.qtv_connect_time < now {
			console.Printf("Sorry qtv lookup timed out.\n")
			b.qtv_connect_pending = false
			QTVR_Destroy(b.qtvr)
			b.qtvr = nil
		}
	}

	if input.KeyDest != input.DestBrowser {
		b.sb_open = false
	}

	if !b.sb_open {
		return
	}

	if b.serverscanner != nil {
		ServerScanner_DoStuff(b.serverscanner)
	}

	if b.serverscanner != nil && b.sb_check_serverscanner {
		sss := ServerScanner_GetStatus(b.serverscanner)
		if sss == SSS_IDLE {
			b.SB_Set_Statusbar("All done.")
			b.sb_check_serverscanner = false
			if b.sb_full_refresh_pending && b.tab_active != nil && b.tab_active.server_count > 0 && b.tab_active.server_index != nil {
				b.tab_active.sb_position = 0
				b.current_selected_server = b.sb_qw_server[b.tab_active.server_index[0]]
				b.tab_active.changed = true
			}
			b.sb_full_refresh_pending = false
		} else if sss == SSS_SCANNING {
			b.SB_Set_Statusbar("Scanning servers...")
		} else if sss == SSS_PINGING {
			b.SB_Set_Statusbar("Pinging servers...")
		} else if sss == SSS_ERROR {
			b.SB_Set_Statusbar("Server scanner error.")
		}
	}

	if b.serverscanner != nil {
		if ServerScanner_DataUpdated(b.serverscanner) {
			if b.sb_qw_server != nil {
				ServerScanner_FreeServers(b.serverscanner, b.sb_qw_server)
			}
			b.sb_qw_server = ServerScanner_GetServers(b.serverscanner, &b.sb_qw_server_count)
			b.sb_server_count_width = 1
			for x := b.sb_qw_server_count / 10; x != 0; x /= 10 {
				b.sb_server_count_width++
			}
			b.SB_Update_Tabs()
		}
	}

	if !b.sb_open {
		return
	}

	b.SB_Draw_Background()
	if b.sb_active_window == SB_SERVER && b.serverscanner != nil {
		b.SB_Draw_Server(now)
	}
	if b.sb_active_window == SB_FILTER {
		b.SB_Draw_Filter()
	}
	if b.sb_active_window == SB_HELP {
		b.SB_Draw_Help()
	}
	b.SB_Draw_Status_Bar()
	b.sb_check_serverscanner = true
}

func (b *Browser) SB_Quit() {
	if b.serverscanner != nil {
		ServerScanner_FreeServers(b.serverscanner, b.sb_qw_server)
		ServerScanner_Delete(b.serverscanner)
		b.serverscanner = nil
	}

	if b.qtvr != nil {
		QTVR_Destroy(b.qtvr)
		b.qtvr = nil
	}

	for b.friends != nil {
		b.friends = b.friends.next
	}

	for b.tab_first != nil {
		b.sb_del_tab(b.tab_first)
	}
}

func (b *Browser) SB_List_Tabs_f() {
	for tab := b.tab_first; tab != nil; tab = tab.next {
		console.Printf("%s\n", tab.name)
	}
}

func (b *Browser) SB_Add_Tab_f() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s [tab name]\n", qtext.Argv(0))
	}

	b.sb_default_settings = false
	b.sb_add_tab(qtext.Argv(1))
}

func (b *Browser) SB_Del_Tab_f() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s [tab name]\n", qtext.Argv(0))
	}

	b.sb_del_tab_by_name(qtext.Argv(1))
}

func (b *Browser) SB_Add_Filter_f() {
	if qtext.Argc() != 5 {
		console.Printf("Usage: %s [tab name] [filter name] [filter operator] [value]\n", qtext.Argv(0))
	}

	tab := b.tab_first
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

	for i := 0; i < SB_FILTER_TYPE_MAX; i++ {
		if filter_types[i].name == qtext.Argv(2) {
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
	if filter_types[filter].type_ == 0 {
		operators = filter_num_operators
	} else {
		operators = filter_char_operators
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

	b.sb_default_settings = false

	SB_Add_Filter_To_Tab(tab, filter, operator, qtext.Argv(4))
}

func (b *Browser) SB_Write_Config() {
	file := fmt.Sprintf("%s/qw/%s.cfg", fs.BaseDir, qtext.Argv(1))

	f, err := os.Create(file)
	if err != nil {
		return
	}

	b.Dump_SB_Config(f)

	f.Close()
}

func (b *Browser) SB_Set_Clipboard_f() {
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

func (b *Browser) SB_Update_Friend_Name_Length() {
	if b.friends == nil {
		b.friend_name_max_len = 0
	} else {
		for s := b.friends; s != nil; s = s.next {
			if i := len(s.name); i > b.friend_name_max_len {
				b.friend_name_max_len = i
			}
		}
	}
}

func (b *Browser) SB_Add_Friend(name string) int {
	var s *sb_friend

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

		s.next = &sb_friend{}

		s.next.prev = s

		s = s.next
	} else {
		s = &sb_friend{}
		b.friends = s
	}

	s.name = name
	b.SB_Update_Friend_Name_Length()
	return 0
}

func (b *Browser) SB_Remove_Friend(name string) {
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
			b.SB_Update_Friend_Name_Length()
			return
		}
	}
}

func (b *Browser) SB_Add_Friend_f() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s friend\n", qtext.Argv(0))
		return
	}

	b.SB_Add_Friend(qtext.Argv(1))
}

func (b *Browser) SB_Remove_Friend_f() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s friend\n", qtext.Argv(0))
		return
	}

	b.SB_Remove_Friend(qtext.Argv(1))
}

func (b *Browser) SB_Init() {
	b.SB_Set_Statusbar("Loading...")
}

func (b *Browser) Get_Tab_By_Name(name string) *tab_t {
	for tab := b.tab_first; tab != nil; tab = tab.next {
		if tab.name == name {
			return tab
		}
	}
	return nil
}

func (b *Browser) SB_Tab_Layout_f() {
	if qtext.Argc() < 3 {
		console.Printf("Usage: %s tab_name [ping players map hostname]\n", qtext.Argv(0))
		return
	}

	tab := b.Get_Tab_By_Name(qtext.Argv(1))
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
	tab.columns = c

	tab.column_types = make([]tab_column_type, c)

	for i := 0; i < c; i++ {
		switch qtext.Argv(2 + i) {
		case "ping":
			tab.column_types[i].type_ = SBCT_PING
		case "players":
			tab.column_types[i].type_ = SBCT_PLAYERS
		case "map":
			tab.column_types[i].type_ = SBCT_MAP
		case "hostname":
			tab.column_types[i].type_ = SBCT_HOSTNAME
		}
	}
	b.update_tab(tab)
}

func (b *Browser) SB_CvarInit() {
	cmd.AddCommand("sb_activate", b.SB_Activate_f)
	cmd.AddCommand("sb_list", b.SB_List_Tabs_f)
	cmd.AddCommand("sb_tablayout", b.SB_Tab_Layout_f)
	cmd.AddCommand("sb_add_tab", b.SB_Add_Tab_f)
	cmd.AddCommand("sb_del_tab", b.SB_Del_Tab_f)
	cmd.AddCommand("sb_add_filter", b.SB_Add_Filter_f)
	cmd.AddCommand("sb_write_config", b.SB_Write_Config)
	cmd.AddCommand("sb_set_clipboard", b.SB_Set_Clipboard_f)
	cmd.AddCommand("sb_add_friend", b.SB_Add_Friend_f)
	cmd.AddCommand("sb_remove_friend", b.SB_Remove_Friend_f)

	b.SB_AddMacros()

	cvar.Register(&sb_masterserver)
	cvar.Register(&sb_masterserver_http)
	cvar.Register(&sb_player_drawing)
	cvar.Register(&sb_refresh_on_activate)
	cvar.Register(&sb_debug)
	cvar.Register(&sb_bg_color)
	cvar.Register(&sb_color_bg)
	cvar.Register(&sb_color_bg_empty)
	cvar.Register(&sb_color_bg_free)
	cvar.Register(&sb_color_bg_specable)
	cvar.Register(&sb_color_bg_full)
	cvar.Register(&sb_qtv_proxy)
	cvar.Register(&sb_qtv_lookup)
	cvar.Register(&sb_qtv_connect_timeout)
	cvar.Register(&sb_highlight_sort_column)
	cvar.Register(&sb_highlight_sort_column_color)
	cvar.Register(&sb_highlight_sort_column_alpha)
}

func (b *Browser) Dump_SB_Config(f io.Writer) {
	if f == nil {
		return
	}

	if b.sb_default_settings {
		return
	}

	for tab := b.tab_first; tab != nil; tab = tab.next {
		fmt.Fprintf(f, "sb_add_tab %s\n", tab.name)

		if tab.name != "friends" {
			for _, filter := range tab.filters {
				if filter_types[filter.key].type_ == 0 {
					fmt.Fprintf(f, "sb_add_filter %s %s %s %f\n", tab.name, filter_types[filter.key].name, filter_num_operators[filter.type_], filter.fvalue)
				} else {
					fmt.Fprintf(f, "sb_add_filter %s %s %s %s\n", tab.name, filter_types[filter.key].name, filter_char_operators[filter.type_], filter.value)
				}
			}
		}

		fmt.Fprintf(f, "sb_tablayout %s", tab.name)
		for i := 0; i < tab.columns; i++ {
			fmt.Fprintf(f, " %s", column_names[tab.column_types[i].type_])
		}
		fmt.Fprintf(f, "\n")
	}
}

func (b *Browser) SB_Macro_Ip() string {
	if b.current_selected_server != nil {
		return b.current_selected_server.addr.String()
	}
	return "none"
}

func (b *Browser) SB_Macro_Hostname() string {
	if b.current_selected_server != nil {
		if b.current_selected_server.hostname != nil {
			return *b.current_selected_server.hostname
		}
		return "none"
	}
	return "none"
}

func (b *Browser) SB_Macro_Map() string {
	if b.current_selected_server != nil {
		if b.current_selected_server.map_ != nil {
			return *b.current_selected_server.map_
		}
		return "none"
	}
	return "none"
}

func (b *Browser) SB_Macro_Player() string {
	if b.current_selected_server != nil {
		return qtext.Snprintf(512, "%d", int32(b.current_selected_server.numplayers))
	}
	return qtext.Snprintf(512, "%d", -1)
}

func (b *Browser) SB_Macro_Max_Player() string {
	if b.current_selected_server != nil {
		return qtext.Snprintf(512, "%d", int32(b.current_selected_server.maxclients))
	}
	return qtext.Snprintf(512, "%d", -1)
}

func (b *Browser) SB_Macro_Ping() string {
	if b.current_selected_server != nil {
		return qtext.Snprintf(512, "%d", int32(b.current_selected_server.pingtime/1000))
	}
	return qtext.Snprintf(512, "%d", -1)
}

func (b *Browser) SB_Macro_Player_Names() string {
	if b.current_selected_server != nil {
		if b.current_selected_server.numplayers > 0 {
			buf := ""
			for i := uint32(0); i < b.current_selected_server.numplayers; i++ {
				player := &b.current_selected_server.players[i]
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

func (b *Browser) SB_AddMacros() {
	cmd.AddMacro("sb_player_names", b.SB_Macro_Player_Names)
	cmd.AddMacro("sb_max_player", b.SB_Macro_Max_Player)
	cmd.AddMacro("sb_hostname", b.SB_Macro_Hostname)
	cmd.AddMacro("sb_player", b.SB_Macro_Player)
	cmd.AddMacro("sb_ping", b.SB_Macro_Ping)
	cmd.AddMacro("sb_map", b.SB_Macro_Map)
	cmd.AddMacro("sb_ip", b.SB_Macro_Ip)
}
