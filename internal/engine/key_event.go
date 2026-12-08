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

	input.Key_Register()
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
	for _, k := range []input.Keynum_t{input.K_ENTER, input.K_TAB, input.K_LEFTARROW, input.K_RIGHTARROW, input.K_UPARROW, input.K_DOWNARROW, input.K_BACKSPACE,
		input.K_INS, input.K_DEL, input.K_HOME, input.K_END, input.K_PGUP, input.K_PGDN, input.K_ALT, input.K_LALT, input.K_RALT, input.K_CTRL, input.K_LCTRL, input.K_RCTRL,
		input.K_SHIFT, input.K_LSHIFT, input.K_RSHIFT, input.K_MWHEELUP, input.K_MWHEELDOWN, input.K_PASTE} {
		consolekeys[k] = true
	}
	consolekeys['`'] = false
	consolekeys['~'] = false

	menubound[input.K_ESCAPE] = true
	for i := 0; i < 12; i++ {
		menubound[int(input.K_F1)+i] = true
	}
}

// Called by the system between frames for both key up and key down events
func Key_Event(key input.Keynum_t, down bool) {
	if !input.Key_WheelStep(key, down) {
		return
	}

	if key == input.K_LALT || key == input.K_RALT {
		Key_Event(input.K_ALT, down)
	} else if key == input.K_LCTRL || key == input.K_RCTRL {
		Key_Event(input.K_CTRL, down)
	} else if key == input.K_LSHIFT || key == input.K_RSHIFT {
		Key_Event(input.K_SHIFT, down)
	} else if key == input.K_LWIN || key == input.K_RWIN {
		Key_Event(input.K_WIN, down)
	}

	// update auto-repeat status
	if input.Key_SetDown(key, down) > 1 {
		if (key != input.K_BACKSPACE && key != input.K_DEL &&
			key != input.K_LEFTARROW && key != input.K_RIGHTARROW &&
			key != input.K_UPARROW && key != input.K_DOWNARROW &&
			key != input.K_PGUP && key != input.K_PGDN && (key < 32 || key > 126 || key == '`')) ||
			(key_dest == key_game && cls.state == ca_active) {
			return // ignore most autorepeats
		}
	}

	// handle escape specialy, so the user can never unbind it
	if key == input.K_ESCAPE {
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
		input.Key_Release(key, movementkey)
		return
	}

	// if not a consolekey, send to the interpreter no matter what mode is
	if (key_dest == key_menu && menubound[key]) ||
		((key_dest == key_console || key_dest == key_message) && !consolekeys[key]) ||
		(key_dest == key_game && (cls.state == ca_active || !consolekeys[key])) {
		input.Key_Press(key, movementkey)
		return
	}

	if !down {
		return // other systems only care about key down events
	}

	if input.Key_Down(input.K_SHIFT) {
		key = input.Key_Shifted(key)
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
	for key := input.Keynum_t(0); key < 256; key++ {
		if input.Key_Down(key) {
			Key_Event(key, false)
		}
	}

	input.Key_ClearRepeats()
}
