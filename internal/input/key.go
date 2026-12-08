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

package input

import (
	"github.com/classicq/classicq/internal/qtext"
)

// Key is a key number: a keyboard key, a mouse button or a wheel step. A
// key that types a character is its lowercase ASCII code.
type Key int

// Keys numbered by their ASCII code.
const (
	KeyTab    Key = 9
	KeyEnter  Key = 13
	KeyEscape Key = 27
	KeySpace  Key = 32
)

// Keys that type no character.
const (
	KeyBackspace Key = 127 + iota
	KeyCapsLock
	KeyPrintScreen
	KeyScrollLock
	KeyPause
	KeyUpArrow
	KeyDownArrow
	KeyLeftArrow
	KeyRightArrow

	KeyAlt
	KeyLAlt
	KeyRAlt
	KeyCtrl
	KeyLCtrl
	KeyRCtrl
	KeyShift
	KeyLShift
	KeyRShift
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
	KeyIns
	KeyDel
	KeyPgDn
	KeyPgUp
	KeyHome
	KeyEnd
	KeyWin
	KeyLWin
	KeyRWin
	KeyMenu

	// keypad
	KeyKPNumLock
	KeyKPSlash
	KeyKPStar
	KeyKPHome
	KeyKPUpArrow
	KeyKPPgUp
	KeyKPMinus
	KeyKPLeftArrow
	KeyKP5
	KeyKPRightArrow
	KeyKPPlus
	KeyKPEnd
	KeyKPDownArrow
	KeyKPPgDn
	KeyKPIns
	KeyKPDel
	KeyKPEnter
)

// Mouse buttons and wheel steps come in as keys.
const (
	KeyMouse1 Key = 200 + iota
	KeyMouse2
	KeyMouse3
	KeyMouse4
	KeyMouse5
	KeyMouse6
	KeyMouse7
	KeyMouse8
	KeyMouse9
	KeyMouse10

	// joystick buttons
	KeyJoy1
	KeyJoy2
	KeyJoy3
	KeyJoy4

	// aux keys are for multi-buttoned joysticks to generate so they can use
	// the normal binding process
	KeyAux1
	KeyAux2
	KeyAux3
	KeyAux4
	KeyAux5
	KeyAux6
	KeyAux7
	KeyAux8
	KeyAux9
	KeyAux10
	KeyAux11
	KeyAux12
	KeyAux13
	KeyAux14
	KeyAux15
	KeyAux16
	KeyAux17
	KeyAux18
	KeyAux19
	KeyAux20
	KeyAux21
	KeyAux22
	KeyAux23
	KeyAux24
	KeyAux25
	KeyAux26
	KeyAux27
	KeyAux28
	KeyAux29
	KeyAux30
	KeyAux31
	KeyAux32

	// a wheel step is a press and a release
	KeyWheelUp
	KeyWheelDown

	// OS code detected a copy or paste key combination
	KeyCopy
	KeyPaste
)

type keyName struct {
	name string
	key  Key
}

// what parseKey gives for a name that is not a key
const noKey Key = -1

var keyNames = []keyName{
	{"TAB", KeyTab},
	{"ENTER", KeyEnter},
	{"ESCAPE", KeyEscape},
	{"SPACE", KeySpace},
	{"BACKSPACE", KeyBackspace},

	{"CAPSLOCK", KeyCapsLock},
	{"PRINTSCR", KeyPrintScreen},
	{"SCRLCK", KeyScrollLock},
	{"SCROLLOCK", KeyScrollLock},
	{"PAUSE", KeyPause},

	{"UPARROW", KeyUpArrow},
	{"DOWNARROW", KeyDownArrow},
	{"LEFTARROW", KeyLeftArrow},
	{"RIGHTARROW", KeyRightArrow},

	{"ALT", KeyAlt},
	{"LALT", KeyLAlt},
	{"RALT", KeyRAlt},
	{"CTRL", KeyCtrl},
	{"LCTRL", KeyLCtrl},
	{"RCTRL", KeyRCtrl},
	{"SHIFT", KeyShift},
	{"LSHIFT", KeyLShift},
	{"RSHIFT", KeyRShift},

	{"WINKEY", KeyWin},
	{"LWINKEY", KeyLWin},
	{"RWINKEY", KeyRWin},
	{"POPUPMENU", KeyMenu},

	// keypad

	{"NUMLOCK", KeyKPNumLock},
	{"KP_NUMLCK", KeyKPNumLock},
	{"KP_NUMLOCK", KeyKPNumLock},
	{"KP_SLASH", KeyKPSlash},
	{"KP_DIVIDE", KeyKPSlash},
	{"KP_STAR", KeyKPStar},
	{"KP_MULTIPLY", KeyKPStar},

	{"KP_MINUS", KeyKPMinus},

	{"KP_HOME", KeyKPHome},
	{"KP_7", KeyKPHome},
	{"KP_UPARROW", KeyKPUpArrow},
	{"KP_8", KeyKPUpArrow},
	{"KP_PGUP", KeyKPPgUp},
	{"KP_9", KeyKPPgUp},
	{"KP_PLUS", KeyKPPlus},

	{"KP_LEFTARROW", KeyKPLeftArrow},
	{"KP_4", KeyKPLeftArrow},
	{"KP_5", KeyKP5},
	{"KP_RIGHTARROW", KeyKPRightArrow},
	{"KP_6", KeyKPRightArrow},

	{"KP_END", KeyKPEnd},
	{"KP_1", KeyKPEnd},
	{"KP_DOWNARROW", KeyKPDownArrow},
	{"KP_2", KeyKPDownArrow},
	{"KP_PGDN", KeyKPPgDn},
	{"KP_3", KeyKPPgDn},

	{"KP_INS", KeyKPIns},
	{"KP_0", KeyKPIns},
	{"KP_DEL", KeyKPDel},
	{"KP_ENTER", KeyKPEnter},

	{"F1", KeyF1},
	{"F2", KeyF2},
	{"F3", KeyF3},
	{"F4", KeyF4},
	{"F5", KeyF5},
	{"F6", KeyF6},
	{"F7", KeyF7},
	{"F8", KeyF8},
	{"F9", KeyF9},
	{"F10", KeyF10},
	{"F11", KeyF11},
	{"F12", KeyF12},

	{"INS", KeyIns},
	{"DEL", KeyDel},
	{"PGDN", KeyPgDn},
	{"PGUP", KeyPgUp},
	{"HOME", KeyHome},
	{"END", KeyEnd},

	{"MOUSE1", KeyMouse1},
	{"MOUSE2", KeyMouse2},
	{"MOUSE3", KeyMouse3},
	{"MOUSE4", KeyMouse4},
	{"MOUSE5", KeyMouse5},
	{"MOUSE6", KeyMouse6},
	{"MOUSE7", KeyMouse7},
	{"MOUSE8", KeyMouse8},
	{"MOUSE9", KeyMouse9},
	{"MOUSE10", KeyMouse10},

	{"JOY1", KeyJoy1},
	{"JOY2", KeyJoy2},
	{"JOY3", KeyJoy3},
	{"JOY4", KeyJoy4},

	{"AUX1", KeyAux1},
	{"AUX2", KeyAux2},
	{"AUX3", KeyAux3},
	{"AUX4", KeyAux4},
	{"AUX5", KeyAux5},
	{"AUX6", KeyAux6},
	{"AUX7", KeyAux7},
	{"AUX8", KeyAux8},
	{"AUX9", KeyAux9},
	{"AUX10", KeyAux10},
	{"AUX11", KeyAux11},
	{"AUX12", KeyAux12},
	{"AUX13", KeyAux13},
	{"AUX14", KeyAux14},
	{"AUX15", KeyAux15},
	{"AUX16", KeyAux16},
	{"AUX17", KeyAux17},
	{"AUX18", KeyAux18},
	{"AUX19", KeyAux19},
	{"AUX20", KeyAux20},
	{"AUX21", KeyAux21},
	{"AUX22", KeyAux22},
	{"AUX23", KeyAux23},
	{"AUX24", KeyAux24},
	{"AUX25", KeyAux25},
	{"AUX26", KeyAux26},
	{"AUX27", KeyAux27},
	{"AUX28", KeyAux28},
	{"AUX29", KeyAux29},
	{"AUX30", KeyAux30},
	{"AUX31", KeyAux31},
	{"AUX32", KeyAux32},

	{"MWHEELUP", KeyWheelUp},
	{"MWHEELDOWN", KeyWheelDown},

	{"SEMICOLON", ';'}, // because a raw semicolon separates commands
}

// parseKey returns the key a name stands for: a single character is its
// own key, anything else is looked up in keyNames.
func parseKey(name string) Key {
	if name == "" {
		return noKey
	}
	if len(name) == 1 {
		return Key(name[0])
	}

	for i := range keyNames {
		if qtext.CompareFold(name, keyNames[i].name) == 0 {
			return keyNames[i].key
		}
	}
	return noKey
}

// String returns the name bind takes for the key: the character itself
// for printable ASCII, a name from keyNames otherwise.
func (k Key) String() string {
	if k == noKey {
		return "<KEY NOT FOUND>"
	}
	if k > 32 && k < 127 { // printable ascii
		return string([]byte{byte(k)})
	}

	for i := range keyNames {
		if k == keyNames[i].key {
			return keyNames[i].name
		}
	}

	return "<UNKNOWN KEYNUM>"
}

// the key each key turns into with shift held, on a US keyboard
var shiftMap [256]Key

func init() {
	for i := range shiftMap {
		shiftMap[i] = Key(i)
	}
	for i := 'a'; i <= 'z'; i++ {
		shiftMap[i] = Key(i - 'a' + 'A')
	}
	shiftMap['1'] = '!'
	shiftMap['2'] = '@'
	shiftMap['3'] = '#'
	shiftMap['4'] = '$'
	shiftMap['5'] = '%'
	shiftMap['6'] = '^'
	shiftMap['7'] = '&'
	shiftMap['8'] = '*'
	shiftMap['9'] = '('
	shiftMap['0'] = ')'
	shiftMap['-'] = '_'
	shiftMap['='] = '+'
	shiftMap[','] = '<'
	shiftMap['.'] = '>'
	shiftMap['/'] = '?'
	shiftMap[';'] = ':'
	shiftMap['\''] = '"'
	shiftMap['['] = '{'
	shiftMap[']'] = '}'
	shiftMap['`'] = '~'
	shiftMap['\\'] = '|'
}

// Shifted returns the key that k types with shift held.
func (k Key) Shifted() Key {
	return shiftMap[k]
}
