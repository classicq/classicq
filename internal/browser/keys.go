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
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/qtext"
)

// Key handles a key press while the browser is open.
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

// editTextBox applies a key to the text in str, which ends at its first
// zero byte, and to the cursor.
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
		// the text moves down over the deleted byte, the last byte is cleared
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
