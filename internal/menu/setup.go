// Copyright (C) 1996-1997 Id Software, Inc.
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

package menu

import (
	"fmt"

	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

var setupCursorTable = []int{40, 64, 88, 112, 136, 172}

const numSetupCommands = 6

func (m *Menu) setupCommand() {
	m.enter(stateSetup)
	m.setupName = qtext.Truncate(client.Name.String(), 16)
	m.setupTeam = qtext.Truncate(client.Team.String(), 16)
	{
		src := client.NameShort.String()
		for src != "" && src[0] == ' ' {
			src = src[1:]
		}
		m.setupNameShort = qtext.Truncate(src, 16)
		if len(m.setupNameShort) > 3 {
			m.setupNameShort = m.setupNameShort[:3]
		}
	}
	m.setupTop = int(client.TopColor.Float())
	m.setupBottom = int(client.BottomColor.Float())
}

func (m *Menu) drawSetup() {
	m.drawPic(m.plaquePic, 16, 4, 32, 144)
	m.drawPic(m.multiTitlePic, (320-216)/2, 4, 216, 24)

	m.print(64, 40, "Your name")
	m.drawTextBox(160, 32, 16, 1)
	m.printWhite(168, 40, m.setupName)

	m.print(64, 64, "Your team")
	m.drawTextBox(160, 56, 16, 1)
	m.printWhite(168, 64, m.setupTeam)

	m.print(64, 88, "Short name")
	m.drawTextBox(160, 80, 16, 1)
	m.printWhite(168, 88, m.setupNameShort)

	m.print(64, 112, "Shirt color")
	m.print(64, 136, "Pants color")

	m.drawTextBox(64, 172-8, 14, 1)
	m.print(72, 172, "Accept Changes")

	m.drawPic(m.bigBoxPic, 160, 96, 72, 72)

	{
		plyr := m.renderer.TranslatedMenuPlayer(m.setupTop*16, m.setupBottom*16)

		if plyr != nil {
			m.drawPic(plyr, 174, 106, 44, 52)
		} else {
			// no menuplyr.lmp - fall back to colour swatches
			m.fill(172, 104, 48, 28, 16*m.setupTop+8)
			m.fill(172, 132, 48, 28, 16*m.setupBottom+8)
		}
	}

	m.drawCharacter(56, setupCursorTable[m.setupCursor], 12+(int(sys.CurTime*4)&1))

	if m.setupCursor == 0 {
		m.drawCharacter(168+8*len(m.setupName), setupCursorTable[m.setupCursor], 10+(int(sys.CurTime*4)&1))
	}

	if m.setupCursor == 1 {
		m.drawCharacter(168+8*len(m.setupTeam), setupCursorTable[m.setupCursor], 10+(int(sys.CurTime*4)&1))
	}

	if m.setupCursor == 2 {
		m.drawCharacter(168+8*len(m.setupNameShort), setupCursorTable[m.setupCursor], 10+(int(sys.CurTime*4)&1))
	}
}

func (m *Menu) setupKey(k int) {
	var l int

	switch k {
	case int(input.KeyEscape):
		m.leave(stateMultiplayer)

	case int(input.KeyUpArrow):
		m.mixer.StartLocal("misc/menu1.wav")
		m.setupCursor--
		if m.setupCursor < 0 {
			m.setupCursor = numSetupCommands - 1
		}

	case int(input.KeyDownArrow):
		m.mixer.StartLocal("misc/menu1.wav")
		m.setupCursor++
		if m.setupCursor >= numSetupCommands {
			m.setupCursor = 0
		}

	case int(input.KeyHome):
		m.mixer.StartLocal("misc/menu1.wav")
		m.setupCursor = 0

	case int(input.KeyEnd):
		m.mixer.StartLocal("misc/menu1.wav")
		m.setupCursor = numSetupCommands - 1

	case int(input.KeyLeftArrow):
		if m.setupCursor < 3 || m.setupCursor > 4 {
			return
		}
		m.mixer.StartLocal("misc/menu3.wav")
		if m.setupCursor == 3 {
			m.setupTop = m.setupTop - 1
		}
		if m.setupCursor == 4 {
			m.setupBottom = m.setupBottom - 1
		}
	case int(input.KeyRightArrow):
		if m.setupCursor < 3 || m.setupCursor > 4 {
			return
		}
		m.mixer.StartLocal("misc/menu3.wav")
		if m.setupCursor == 3 {
			m.setupTop = m.setupTop + 1
		}
		if m.setupCursor == 4 {
			m.setupBottom = m.setupBottom + 1
		}

	case int(input.KeyEnter):
		client.Name.Set(m.setupName)
		client.Team.Set(m.setupTeam)
		client.NameShort.Set(fmt.Sprintf("%3s", m.setupNameShort))
		client.TopColor.Set(fmt.Sprintf("%d", m.setupTop))
		client.BottomColor.Set(fmt.Sprintf("%d", m.setupBottom))
		m.enterSound = true
		m.multiplayerCommand()

	case int(input.KeyBackspace):
		if m.setupCursor == 0 {
			if len(m.setupName) != 0 {
				m.setupName = m.setupName[:len(m.setupName)-1]
			}
		} else if m.setupCursor == 1 {
			if len(m.setupTeam) != 0 {
				m.setupTeam = m.setupTeam[:len(m.setupTeam)-1]
			}
		} else if m.setupCursor == 2 {
			if len(m.setupNameShort) != 0 {
				m.setupNameShort = m.setupNameShort[:len(m.setupNameShort)-1]
			}
		} else {
			m.topMenu = stateNone
			m.leave(stateMultiplayer)
		}

	default:
		if k < 32 || k > 127 {
			break
		}
		if m.setupCursor == 0 {
			l = len(m.setupName)
			if l < 15 {
				m.setupName += string(byte(k))
			}
		}
		if m.setupCursor == 1 {
			l = len(m.setupTeam)
			if l < 4 {
				m.setupTeam += string(byte(k))
			}
		}
		if m.setupCursor == 2 {
			l = len(m.setupNameShort)
			if l < 3 {
				m.setupNameShort += string(byte(k))
			}
		}
	}

	if m.setupTop > 13 {
		m.setupTop = 0
	}
	if m.setupTop < 0 {
		m.setupTop = 13
	}
	if m.setupBottom > 13 {
		m.setupBottom = 0
	}
	if m.setupBottom < 0 {
		m.setupBottom = 13
	}
}
