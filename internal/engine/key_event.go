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
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/input"
)

type keydest_t int

const (
	key_game keydest_t = iota
	key_console
	key_message
	key_menu
	key_serverbrowser
	key_lua
)

// keys.c

// key up events are sent even if in console mode

var key_dest keydest_t

var consolekeys [256]bool // if true, can't be rebound while in console
var menubound [256]bool   // if true, can't be rebound while in menu

func Key_CvarInit() {
	cvar.SetGroup(cvar.GroupConsole)
	cvar.Register(&cl_chatmode)

	input.Register()
}

func Key_Init() {
	for i := 0; i < 32; i++ {
		key_lines[i][0] = ']'
		key_lines[i][1] = 0
	}
	key_linepos = 1

	// init ascii characters in console mode
	for i := 32; i < 128; i++ {
		consolekeys[i] = true
	}
	for _, k := range []input.Key{input.KeyEnter, input.KeyTab, input.KeyLeftArrow, input.KeyRightArrow, input.KeyUpArrow, input.KeyDownArrow, input.KeyBackspace,
		input.KeyIns, input.KeyDel, input.KeyHome, input.KeyEnd, input.KeyPgUp, input.KeyPgDn, input.KeyAlt, input.KeyLAlt, input.KeyRAlt, input.KeyCtrl, input.KeyLCtrl, input.KeyRCtrl,
		input.KeyShift, input.KeyLShift, input.KeyRShift, input.KeyWheelUp, input.KeyWheelDown, input.KeyPaste} {
		consolekeys[k] = true
	}
	consolekeys['`'] = false
	consolekeys['~'] = false

	menubound[input.KeyEscape] = true
	for i := 0; i < 12; i++ {
		menubound[int(input.KeyF1)+i] = true
	}
}

// Called by the system between frames for both key up and key down events
func Key_Event(key input.Key, down bool) {
	if !input.WheelStep(key, down) {
		return
	}

	if key == input.KeyLAlt || key == input.KeyRAlt {
		Key_Event(input.KeyAlt, down)
	} else if key == input.KeyLCtrl || key == input.KeyRCtrl {
		Key_Event(input.KeyCtrl, down)
	} else if key == input.KeyLShift || key == input.KeyRShift {
		Key_Event(input.KeyShift, down)
	} else if key == input.KeyLWin || key == input.KeyRWin {
		Key_Event(input.KeyWin, down)
	}

	// update auto-repeat status
	if input.SetDown(key, down) > 1 {
		if (key != input.KeyBackspace && key != input.KeyDel &&
			key != input.KeyLeftArrow && key != input.KeyRightArrow &&
			key != input.KeyUpArrow && key != input.KeyDownArrow &&
			key != input.KeyPgUp && key != input.KeyPgDn && (key < 32 || key > 126 || key == '`')) ||
			(key_dest == key_game && cls.state == ca_active) {
			return // ignore most autorepeats
		}
	}

	// handle escape specialy, so the user can never unbind it
	if key == input.KeyEscape {
		if !down {
			return
		}

		switch key_dest {
		case key_message:
			Key_Message(int(key))

		case key_menu:
			M_Keydown(int(key))

		case key_game:
			M_ToggleMenu_f()

		case key_console:
			if !SCR_NEED_CONSOLE_BACKGROUND() {
				ToggleConsole_f()
			} else {
				M_ToggleMenu_f()
			}

		case key_serverbrowser:
			SB_Key(int(key))

		case key_lua:
		}

		return
	}

	// key up events only generate commands if the game key binding is a button command (leading + sign).
	// These will occur even in console mode, to keep the character from continuing an action started before a
	// console switch.  Button commands include the kenum as a parameter, so multiple downs can be matched with ups
	if !down {
		input.Release(key, movementkey)
		return
	}

	// if not a consolekey, send to the interpreter no matter what mode is
	if (key_dest == key_menu && menubound[key]) ||
		((key_dest == key_console || key_dest == key_message) && !consolekeys[key]) ||
		(key_dest == key_game && (cls.state == ca_active || !consolekeys[key])) {
		input.Press(key, movementkey)
		return
	}

	if !down {
		return // other systems only care about key down events
	}

	if input.Down(input.KeyShift) {
		key = key.Shifted()
	}

	switch key_dest {
	case key_message:
		Key_Message(int(key))

	case key_menu:
		M_Keydown(int(key))

	case key_game, key_console:
		Key_Console(int(key))

	case key_serverbrowser:
		SB_Key(int(key))

	case key_lua:
	}
}

func Key_ClearStates() {
	for key := input.Key(0); key < 256; key++ {
		if input.Down(key) {
			Key_Event(key, false)
		}
	}

	input.ClearRepeats()
}
