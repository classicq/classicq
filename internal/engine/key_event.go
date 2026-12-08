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

	Key_Register()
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
	for _, k := range []keynum_t{K_ENTER, K_TAB, K_LEFTARROW, K_RIGHTARROW, K_UPARROW, K_DOWNARROW, K_BACKSPACE,
		K_INS, K_DEL, K_HOME, K_END, K_PGUP, K_PGDN, K_ALT, K_LALT, K_RALT, K_CTRL, K_LCTRL, K_RCTRL,
		K_SHIFT, K_LSHIFT, K_RSHIFT, K_MWHEELUP, K_MWHEELDOWN, K_PASTE} {
		consolekeys[k] = true
	}
	consolekeys['`'] = false
	consolekeys['~'] = false

	menubound[K_ESCAPE] = true
	for i := 0; i < 12; i++ {
		menubound[int(K_F1)+i] = true
	}
}

// Called by the system between frames for both key up and key down events
func Key_Event(key keynum_t, down bool) {
	if !Key_WheelStep(key, down) {
		return
	}

	if key == K_LALT || key == K_RALT {
		Key_Event(K_ALT, down)
	} else if key == K_LCTRL || key == K_RCTRL {
		Key_Event(K_CTRL, down)
	} else if key == K_LSHIFT || key == K_RSHIFT {
		Key_Event(K_SHIFT, down)
	} else if key == K_LWIN || key == K_RWIN {
		Key_Event(K_WIN, down)
	}

	// update auto-repeat status
	if Key_SetDown(key, down) > 1 {
		if (key != K_BACKSPACE && key != K_DEL &&
			key != K_LEFTARROW && key != K_RIGHTARROW &&
			key != K_UPARROW && key != K_DOWNARROW &&
			key != K_PGUP && key != K_PGDN && (key < 32 || key > 126 || key == '`')) ||
			(key_dest == key_game && cls.state == ca_active) {
			return // ignore most autorepeats
		}
	}

	// handle escape specialy, so the user can never unbind it
	if key == K_ESCAPE {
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
		Key_Release(key, movementkey)
		return
	}

	// if not a consolekey, send to the interpreter no matter what mode is
	if (key_dest == key_menu && menubound[key]) ||
		((key_dest == key_console || key_dest == key_message) && !consolekeys[key]) ||
		(key_dest == key_game && (cls.state == ca_active || !consolekeys[key])) {
		Key_Press(key, movementkey)
		return
	}

	if !down {
		return // other systems only care about key down events
	}

	if Key_Down(K_SHIFT) {
		key = Key_Shifted(key)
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
	for key := keynum_t(0); key < 256; key++ {
		if Key_Down(key) {
			Key_Event(key, false)
		}
	}

	Key_ClearRepeats()
}
