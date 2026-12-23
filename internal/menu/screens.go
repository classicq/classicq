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
	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/sys"
	"github.com/classicq/classicq/internal/version"
)

const mainItems = 4

func (m *Menu) mainCommand() {
	m.enter(stateMain)
}

func (m *Menu) drawMain() {
	var f int

	m.drawPic(m.plaquePic, 16, 4, 32, 144)
	m.drawPic(m.mainTitlePic, (320-96)/2, 4, 96, 24)
	m.drawPic(m.mainMenuPic, 72, 32, 240, 112)

	f = int(sys.CurTime*10) % 6
	m.drawPic(m.dotPics[f], 54, 32+m.mainCursor*20, 16, 24)
}

func (m *Menu) mainKey(key int) {
	switch key {
	case int(input.KeyEscape):
		input.KeyDest = input.DestGame
		m.state = stateNone
		m.renderer.SetMouseGrab(1)

	case int(input.KeyUpArrow):
		m.mixer.StartLocal("misc/menu1.wav")
		m.mainCursor--
		if m.mainCursor < 0 {
			m.mainCursor = mainItems - 1
		}

	case int(input.KeyDownArrow):
		m.mixer.StartLocal("misc/menu1.wav")
		m.mainCursor++
		if m.mainCursor >= mainItems {
			m.mainCursor = 0
		}

	case int(input.KeyHome), int(input.KeyPgUp):
		m.mixer.StartLocal("misc/menu1.wav")
		m.mainCursor = 0

	case int(input.KeyEnd), int(input.KeyPgDn):
		m.mixer.StartLocal("misc/menu1.wav")
		m.mainCursor = mainItems - 1

	case int(input.KeyEnter):
		m.enterSound = true

		switch m.mainCursor {
		case 0:
			m.singlePlayerCommand()

		case 1:
			m.multiplayerCommand()

		case 2:
			m.optionsCommand()

		case 3:
			m.AskQuit()
		}
	}
}

func (m *Menu) singlePlayerCommand() {
	m.enter(stateSinglePlayer)
}

func (m *Menu) drawSinglePlayer() {
	m.drawPic(m.plaquePic, 16, 4, 32, 144)
	m.drawPic(m.singleTitlePic, (320-128)/2, 4, 128, 24)

	m.drawTextBox(60, 10*8, 23, 4)
	m.printWhite(100, 12*8, "classicQ is for")
	m.printWhite(88, 13*8, "Internet play only")
}

func (m *Menu) singlePlayerKey(key int) {
	switch key {
	case int(input.KeyBackspace), int(input.KeyEscape), int(input.KeyEnter):
		if key == int(input.KeyBackspace) {
			m.topMenu = stateNone
		}
		m.leave(stateMain)
	}
}

func (m *Menu) multiplayerCommand() {
	m.enter(stateMultiplayer)
}

func (m *Menu) openBrowser() {
	input.KeyDest = input.DestGame
	m.state = stateNone
	m.renderer.SetMouseGrab(1)
	m.browser.Activate()
}

func (m *Menu) drawMultiplayer() {
	m.drawPic(m.plaquePic, 16, 4, 32, 144)
	m.drawPic(m.multiTitlePic, (320-216)/2, 4, 216, 24)

	m.drawPage(m.multiplayerPage)
}

const numHelpPages = 6

func (m *Menu) helpCommand() {
	m.enter(stateHelp)
	m.helpPage = 0
}

func (m *Menu) drawHelp() {
	m.drawPic(m.helpPics[m.helpPage], 0, 0, 320, 200)
}

func (m *Menu) helpKey(key int) {
	switch key {
	case int(input.KeyBackspace), int(input.KeyEscape):
		if key == int(input.KeyBackspace) {
			m.topMenu = stateNone
		}
		m.leave(stateMain)

	case int(input.KeyUpArrow), int(input.KeyRightArrow):
		m.enterSound = true
		m.helpPage++
		if m.helpPage >= numHelpPages {
			m.helpPage = 0
		}

	case int(input.KeyDownArrow), int(input.KeyLeftArrow):
		m.enterSound = true
		m.helpPage--
		if m.helpPage < 0 {
			m.helpPage = numHelpPages - 1
		}
	}

}

// AskQuit opens the screen that asks whether to quit, or quits at once
// when cl_confirmquit is off.
func (m *Menu) AskQuit() {
	if client.ConfirmQuit.Float() != 0 {
		if m.state == stateQuit {
			return
		}
		m.wasInMenus = (input.KeyDest == input.DestMenu)
		m.quitPrevState = m.state
		sys.Rand() // the original picks a quit message here; the sequence has to stay
		m.enter(stateQuit)
	} else {
		m.host.Quit()
	}
}

func (m *Menu) quitKey(key int) {
	switch key {
	case int(input.KeyEscape), 'n', 'N':
		if m.wasInMenus {
			m.state = m.quitPrevState
			m.enterSound = true
		} else {
			input.KeyDest = input.DestGame
			m.state = stateNone
			m.renderer.SetMouseGrab(1)
		}

	case int(input.KeyEnter), 'Y', 'y':
		input.KeyDest = input.DestConsole
		m.host.Quit()

	default:
	}
}

var quitMessages = []string{
	"0classicQ v" + version.Number,
	"0",
	"1Programming:",
	"0David Walton",
	"0Florian Zwoch",
	"0Jacek Piszczek",
	"0Jonny Tornbom",
	"0Juergen Legler",
	"0Mark Olsen",
	"0Morten Bojsen-Hansen",
	"0",
	"1Artwork:",
	"0Marcin Kornas",
	"0",
	"1Based on:",
	"0FuhQuake by A Nourai",
	"0ZQuake by Anton Gavrilov",
	"0Quakeworld by Id Software",
	"0",
	"1Press 'y' to exit classicQ",
}

func (m *Menu) drawQuit() {
	var x, y int

	m.drawTextBox(0, 11, 38, 21)
	y = 24
	for _, p := range quitMessages {
		x = 18 + (36-len(p[1:]))*4
		if p[0] == '0' {
			m.printWhite(x, y, p[1:])
		} else {
			m.print(x, y, p[1:])
		}
		y += 8
	}
}
