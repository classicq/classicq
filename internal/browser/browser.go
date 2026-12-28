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

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
	"github.com/classicq/classicq/internal/window"
)

// Browser is the server browser screen over the server scanner.
type Browser struct {
	renderer   *render.Renderer
	gameWindow *window.Window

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
	window   int
	status   string
	helpPrev int
	helpPage int

	// server display
	serverInsert bool
	countWidth   int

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

	// the line being drawn, cut at 511 bytes; kept between frames so that
	// drawing allocates nothing
	row           []byte
	sortedPlayers []*playerInfo // kept between frames
}

// New returns a server browser that draws through r and copies addresses
// to the clipboard of w.
func New(r *render.Renderer, w *window.Window) *Browser {
	return &Browser{
		renderer:        r,
		gameWindow:      w,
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

const windowServers = 0
const windowHelp = 2

// Register registers the commands, the macros and the variables of the
// browser.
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

// Init sets the status line the browser starts with.
func (b *Browser) Init() {
	b.setStatus("Loading...")
}

// Shutdown stops the scanner and the QTV lookup and forgets the tabs and
// the friends.
func (b *Browser) Shutdown() {
	if b.scanner != nil {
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

// Activate opens the browser, and keys go to it until it closes. The first
// time it sets up the default tabs and starts a scan.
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

func (b *Browser) close() {
	input.KeyDest = b.oldKeyDest
	b.open = false
}

func (b *Browser) refresh() {
	b.fullRefreshPending = true

	if b.scanner != nil {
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

func (b *Browser) setStatus(format string, a ...any) {
	b.status = qtext.Snprintf(512, format, a...)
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

// Frame takes over what the scanner found since the last frame and, while
// the browser is open, draws it. now is the clock of the client.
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

		// unless the reply came in this very frame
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
	if b.window == windowHelp {
		b.drawHelp()
	}
	b.drawStatus()
	b.checkScanner = true
}
