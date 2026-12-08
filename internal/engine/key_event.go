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
	"fmt"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/qtext"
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
	// register our functions
	cmd.AddCommand("bindlist", Key_BindList_f)
	cmd.AddCommand("bind", Key_Bind_f)
	cmd.AddCommand("unbind", Key_Unbind_f)
	cmd.AddCommand("unbindall", Key_Unbindall_f)

	cvar.SetGroup(cvar.GroupConsole)
	cvar.Register(&cl_chatmode)

	cvar.SetGroup(cvar.GroupInputMouse)
	cvar.Register(&m_wheel_factor)

	cvar.ResetGroup()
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

	for i := 0; i < 256; i++ {
		keyshift[i] = i
	}
	for i := 'a'; i <= 'z'; i++ {
		keyshift[i] = int(i - 'a' + 'A')
	}
	keyshift['1'] = '!'
	keyshift['2'] = '@'
	keyshift['3'] = '#'
	keyshift['4'] = '$'
	keyshift['5'] = '%'
	keyshift['6'] = '^'
	keyshift['7'] = '&'
	keyshift['8'] = '*'
	keyshift['9'] = '('
	keyshift['0'] = ')'
	keyshift['-'] = '_'
	keyshift['='] = '+'
	keyshift[','] = '<'
	keyshift['.'] = '>'
	keyshift['/'] = '?'
	keyshift[';'] = ':'
	keyshift['\''] = '"'
	keyshift['['] = '{'
	keyshift[']'] = '}'
	keyshift['`'] = '~'
	keyshift['\\'] = '|'

	menubound[K_ESCAPE] = true
	for i := 0; i < 12; i++ {
		menubound[int(K_F1)+i] = true
	}
}

// Called by the system between frames for both key up and key down events
func Key_Event(key int, down bool) {
	if key == int(K_MWHEELDOWN) || key == int(K_MWHEELUP) {
		mwheelfactor := int(m_wheel_factor.Float())
		if mwheelfactor > 0 {
			if key == int(K_MWHEELDOWN) {
				if down {
					mwheelstate--
				}

				if mwheelstate > -mwheelfactor {
					return
				}
			}

			if key == int(K_MWHEELUP) {
				if down {
					mwheelstate++
				}

				if mwheelstate < mwheelfactor {
					return
				}
			}

			if !down {
				mwheelstate = 0
			}
		}
	}

	if key == int(K_LALT) || key == int(K_RALT) {
		Key_Event(int(K_ALT), down)
	} else if key == int(K_LCTRL) || key == int(K_RCTRL) {
		Key_Event(int(K_CTRL), down)
	} else if key == int(K_LSHIFT) || key == int(K_RSHIFT) {
		Key_Event(int(K_SHIFT), down)
	} else if key == int(K_LWIN) || key == int(K_RWIN) {
		Key_Event(int(K_WIN), down)
	}

	keydown[key] = down

	if !down {
		key_repeats[key] = 0
	}

	// update auto-repeat status
	if down {
		key_repeats[key]++
		if key_repeats[key] > 1 {
			if (key != int(K_BACKSPACE) && key != int(K_DEL) &&
				key != int(K_LEFTARROW) && key != int(K_RIGHTARROW) &&
				key != int(K_UPARROW) && key != int(K_DOWNARROW) &&
				key != int(K_PGUP) && key != int(K_PGDN) && (key < 32 || key > 126 || key == '`')) ||
				(key_dest == key_game && cls.state == ca_active) {
				return // ignore most autorepeats
			}
		}
	}

	// handle escape specialy, so the user can never unbind it
	if key == int(K_ESCAPE) {
		if !down {
			return
		}

		switch key_dest {
		case key_message:
			Key_Message(key)

		case key_menu:
			M_Keydown(key)

		case key_game:
			M_ToggleMenu_f()

		case key_console:
			if !SCR_NEED_CONSOLE_BACKGROUND() {
				ToggleConsole_f()
			} else {
				M_ToggleMenu_f()
			}

		case key_serverbrowser:
			SB_Key(key)

		case key_lua:
		}

		return
	}

	// key up events only generate commands if the game key binding is a button command (leading + sign).
	// These will occur even in console mode, to keep the character from continuing an action started before a
	// console switch.  Button commands include the kenum as a parameter, so multiple downs can be matched with ups
	if !down {
		kb := keybindings[key]
		if kb != nil && qtext.At(*kb, 0) == '+' && keyactive[key] {
			var text string
			if ismovementcommand(*kb) {
				text = fmt.Sprintf("-%s %d %d\n", (*kb)[1:], key, movementkey)
			} else {
				text = fmt.Sprintf("-%s %d\n", (*kb)[1:], key)
			}

			cmd.AddText(qtext.Truncate(text, 1024))
			keyactive[key] = false
		}
		if keyshift[key] != key {
			kb = keybindings[keyshift[key]]
			if kb != nil && qtext.At(*kb, 0) == '+' && keyactive[keyshift[key]] {
				var text string
				if ismovementcommand(*kb) {
					text = fmt.Sprintf("-%s %d %d\n", (*kb)[1:], key, movementkey)
				} else {
					text = fmt.Sprintf("-%s %d\n", (*kb)[1:], key)
				}

				cmd.AddText(qtext.Truncate(text, 1024))
				keyactive[keyshift[key]] = false
			}
		}

		return
	}

	// if not a consolekey, send to the interpreter no matter what mode is
	if (key_dest == key_menu && menubound[key]) ||
		((key_dest == key_console || key_dest == key_message) && !consolekeys[key]) ||
		(key_dest == key_game && (cls.state == ca_active || !consolekeys[key])) {
		kb := keybindings[key]
		if kb != nil {
			if qtext.At(*kb, 0) == '+' {
				// button commands add keynum as a parm
				var text string
				if ismovementcommand(*kb) {
					text = fmt.Sprintf("%s %d %d\n", *kb, key, movementkey)
				} else {
					text = fmt.Sprintf("%s %d\n", *kb, key)
				}

				cmd.AddText(qtext.Truncate(text, 1024))
				keyactive[key] = true
			} else {
				cmd.AddText(*kb)
				cmd.AddText("\n")
			}
		}

		return
	}

	if !down {
		return // other systems only care about key down events
	}

	if keydown[K_SHIFT] {
		key = keyshift[key]
	}

	switch key_dest {
	case key_message:
		Key_Message(key)

	case key_menu:
		M_Keydown(key)

	case key_game, key_console:
		Key_Console(key)

	case key_serverbrowser:
		SB_Key(key)

	case key_lua:
	}
}

func Key_ClearStates() {
	for i := 0; i < 256; i++ {
		if keydown[i] {
			Key_Event(i, false)
		}

		key_repeats[i] = 0
	}
}
