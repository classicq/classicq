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

package engine

import (
	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/input"
)

// keys.c

func Key_CvarInit() {
	cvar.SetGroup(cvar.GroupConsole)
	cvar.Register(&cl_chatmode)

	input.Register()
}

func (s *Screen) Key_Init() {
	for i := 0; i < 32; i++ {
		s.key_lines[i][0] = ']'
		s.key_lines[i][1] = 0
	}
	s.key_linepos = 1

	// init ascii characters in console mode
	for i := 32; i < 128; i++ {
		s.consolekeys[i] = true
	}
	for _, k := range []input.Key{input.KeyEnter, input.KeyTab, input.KeyLeftArrow, input.KeyRightArrow, input.KeyUpArrow, input.KeyDownArrow, input.KeyBackspace,
		input.KeyIns, input.KeyDel, input.KeyHome, input.KeyEnd, input.KeyPgUp, input.KeyPgDn, input.KeyAlt, input.KeyLAlt, input.KeyRAlt, input.KeyCtrl, input.KeyLCtrl, input.KeyRCtrl,
		input.KeyShift, input.KeyLShift, input.KeyRShift, input.KeyWheelUp, input.KeyWheelDown, input.KeyPaste} {
		s.consolekeys[k] = true
	}
	s.consolekeys['`'] = false
	s.consolekeys['~'] = false

	s.menubound[input.KeyEscape] = true
	for i := 0; i < 12; i++ {
		s.menubound[int(input.KeyF1)+i] = true
	}
}

// Called by the system between frames for both key up and key down events
func (s *Screen) Key_Event(key input.Key, down bool) {
	if !input.WheelStep(key, down) {
		return
	}

	if key == input.KeyLAlt || key == input.KeyRAlt {
		s.Key_Event(input.KeyAlt, down)
	} else if key == input.KeyLCtrl || key == input.KeyRCtrl {
		s.Key_Event(input.KeyCtrl, down)
	} else if key == input.KeyLShift || key == input.KeyRShift {
		s.Key_Event(input.KeyShift, down)
	} else if key == input.KeyLWin || key == input.KeyRWin {
		s.Key_Event(input.KeyWin, down)
	}

	// update auto-repeat status
	if input.SetDown(key, down) > 1 {
		if (key != input.KeyBackspace && key != input.KeyDel &&
			key != input.KeyLeftArrow && key != input.KeyRightArrow &&
			key != input.KeyUpArrow && key != input.KeyDownArrow &&
			key != input.KeyPgUp && key != input.KeyPgDn && (key < 32 || key > 126 || key == '`')) ||
			(input.KeyDest == input.DestGame && s.client.Session.State == client.Active) {
			return // ignore most autorepeats
		}
	}

	// handle escape specialy, so the user can never unbind it
	if key == input.KeyEscape {
		if !down {
			return
		}

		switch input.KeyDest {
		case input.DestMessage:
			s.Key_Message(int(key))

		case input.DestMenu:
			s.menu.M_Keydown(int(key))

		case input.DestGame:
			s.menu.M_ToggleMenu_f()

		case input.DestConsole:
			if !s.SCR_NEED_CONSOLE_BACKGROUND() {
				s.ToggleConsole_f()
			} else {
				s.menu.M_ToggleMenu_f()
			}

		case input.DestBrowser:
			s.browser.SB_Key(int(key), s.client.Session.RealTime)
		}

		return
	}

	// key up events only generate commands if the game key binding is a button command (leading + sign).
	// These will occur even in console mode, to keep the character from continuing an action started before a
	// console switch.  Button commands include the kenum as a parameter, so multiple downs can be matched with ups
	if !down {
		input.Release(key, s.client.MovementKey)
		return
	}

	// if not a consolekey, send to the interpreter no matter what mode is
	if (input.KeyDest == input.DestMenu && s.menubound[key]) ||
		((input.KeyDest == input.DestConsole || input.KeyDest == input.DestMessage) && !s.consolekeys[key]) ||
		(input.KeyDest == input.DestGame && (s.client.Session.State == client.Active || !s.consolekeys[key])) {
		input.Press(key, s.client.MovementKey)
		return
	}

	if !down {
		return // other systems only care about key down events
	}

	if input.Down(input.KeyShift) {
		key = key.Shifted()
	}

	switch input.KeyDest {
	case input.DestMessage:
		s.Key_Message(int(key))

	case input.DestMenu:
		s.menu.M_Keydown(int(key))

	case input.DestGame, input.DestConsole:
		s.Key_Console(int(key))

	case input.DestBrowser:
		s.browser.SB_Key(int(key), s.client.Session.RealTime)
	}
}

func (s *Screen) ToggleConsole_f() {
	s.Key_ClearTyping()

	if input.KeyDest == input.DestConsole {
		if !s.SCR_NEED_CONSOLE_BACKGROUND() {
			input.KeyDest = input.DestGame
			s.renderer.SetMouseGrab(1)
		}
	} else {
		input.KeyDest = input.DestConsole
		s.renderer.SetMouseGrab(0)
	}

	if client.ClearNotify.Float() != 0 {
		console.ClearNotify()
	}
}

func (s *Screen) Key_ClearStates() {
	for key := input.Key(0); key < 256; key++ {
		if input.Down(key) {
			s.Key_Event(key, false)
		}
	}

	input.ClearRepeats()
}
