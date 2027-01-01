// Copyright (C) 1996-2003 Id Software, Inc., A Nourai
// Copyright (C) 2005-2007, 2009-2011 Mark Olsen
// SPDX-License-Identifier: GPL-2.0-or-later

package screen

import (
	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/input"
)

// RegisterKeys registers the variables and the commands of the keys.
func RegisterKeys() {
	cvar.SetGroup(cvar.GroupConsole)
	cvar.Register(&chatMode)

	input.Register()
}

// InitKeys empties the console line and its history and marks the keys the
// console and the menu take.
func (s *Screen) InitKeys() {
	for i := range 32 {
		s.keyLines[i][0] = ']'
		s.keyLines[i][1] = 0
	}
	s.linePos = 1

	// init ascii characters in console mode
	for i := 32; i < 128; i++ {
		s.consoleKeys[i] = true
	}
	for _, k := range []input.Key{input.KeyEnter, input.KeyTab, input.KeyLeftArrow, input.KeyRightArrow, input.KeyUpArrow, input.KeyDownArrow, input.KeyBackspace,
		input.KeyIns, input.KeyDel, input.KeyHome, input.KeyEnd, input.KeyPgUp, input.KeyPgDn, input.KeyAlt, input.KeyLAlt, input.KeyRAlt, input.KeyCtrl, input.KeyLCtrl, input.KeyRCtrl,
		input.KeyShift, input.KeyLShift, input.KeyRShift, input.KeyWheelUp, input.KeyWheelDown, input.KeyPaste} {
		s.consoleKeys[k] = true
	}
	s.consoleKeys['`'] = false
	s.consoleKeys['~'] = false

	s.menuBound[input.KeyEscape] = true
	for key := input.KeyF1; key <= input.KeyF12; key++ {
		s.menuBound[key] = true
	}
}

// KeyEvent hands a key press or release to whatever takes the keys now: the
// console, the chat line, the menu, the server browser or the game.
func (s *Screen) KeyEvent(key input.Key, down bool) {
	if !input.WheelStep(key, down) {
		return
	}

	if key == input.KeyLAlt || key == input.KeyRAlt {
		s.KeyEvent(input.KeyAlt, down)
	} else if key == input.KeyLCtrl || key == input.KeyRCtrl {
		s.KeyEvent(input.KeyCtrl, down)
	} else if key == input.KeyLShift || key == input.KeyRShift {
		s.KeyEvent(input.KeyShift, down)
	} else if key == input.KeyLWin || key == input.KeyRWin {
		s.KeyEvent(input.KeyWin, down)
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

	// escape is handled here and can never be unbound
	if key == input.KeyEscape {
		if !down {
			return
		}

		switch input.KeyDest {
		case input.DestMessage:
			s.messageKey(key)

		case input.DestMenu:
			s.menu.Key(key)

		case input.DestGame:
			s.menu.Toggle()

		case input.DestConsole:
			if !s.needConsoleBackground() {
				s.ToggleConsole()
			} else {
				s.menu.Toggle()
			}

		case input.DestBrowser:
			s.browser.Key(key, s.client.Session.RealTime)
		}

		return
	}

	// key up events only generate commands if the game key binding is a button command (leading + sign).
	// These will occur even in console mode, to keep the character from continuing an action started before a
	// console switch.  Button commands include the kenum as a parameter, to match multiple downs with ups
	if !down {
		input.Release(key, s.client.Input.MovementKey)
		return
	}

	// if not a consolekey, send to the interpreter no matter what mode is
	if (input.KeyDest == input.DestMenu && s.menuBound[key]) ||
		((input.KeyDest == input.DestConsole || input.KeyDest == input.DestMessage) && !s.consoleKeys[key]) ||
		(input.KeyDest == input.DestGame && (s.client.Session.State == client.Active || !s.consoleKeys[key])) {
		input.Press(key, s.client.Input.MovementKey)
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
		s.messageKey(key)

	case input.DestMenu:
		s.menu.Key(key)

	case input.DestGame, input.DestConsole:
		s.consoleKey(key)

	case input.DestBrowser:
		s.browser.Key(key, s.client.Session.RealTime)
	}
}

// ClearKeyStates releases every key that is down.
func (s *Screen) ClearKeyStates() {
	for key := range input.Key(256) {
		if input.Down(key) {
			s.KeyEvent(key, false)
		}
	}

	input.ClearRepeats()
}
