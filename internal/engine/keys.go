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
	"io"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/qtext"
)

// keys.h

type keynum_t int

// these are the key numbers that should be passed to Key_Event
const (
	K_TAB    keynum_t = 9
	K_ENTER  keynum_t = 13
	K_ESCAPE keynum_t = 27
	K_SPACE  keynum_t = 32
)

// normal keys should be passed as lowercased ascii
const (
	K_BACKSPACE keynum_t = 127 + iota
	K_CAPSLOCK
	K_PRINTSCR
	K_SCRLCK
	K_PAUSE
	K_UPARROW
	K_DOWNARROW
	K_LEFTARROW
	K_RIGHTARROW

	K_ALT
	K_LALT
	K_RALT
	K_CTRL
	K_LCTRL
	K_RCTRL
	K_SHIFT
	K_LSHIFT
	K_RSHIFT
	K_F1
	K_F2
	K_F3
	K_F4
	K_F5
	K_F6
	K_F7
	K_F8
	K_F9
	K_F10
	K_F11
	K_F12
	K_INS
	K_DEL
	K_PGDN
	K_PGUP
	K_HOME
	K_END
	K_WIN
	K_LWIN
	K_RWIN
	K_MENU

	// Keypad stuff..
	KP_NUMLOCK
	KP_SLASH
	KP_STAR
	KP_HOME
	KP_UPARROW
	KP_PGUP
	KP_MINUS
	KP_LEFTARROW
	KP_5
	KP_RIGHTARROW
	KP_PLUS
	KP_END
	KP_DOWNARROW
	KP_PGDN
	KP_INS
	KP_DEL
	KP_ENTER
)

// mouse buttons generate virtual keys
const (
	K_MOUSE1 keynum_t = 200 + iota
	K_MOUSE2
	K_MOUSE3
	K_MOUSE4
	K_MOUSE5
	K_MOUSE6
	K_MOUSE7
	K_MOUSE8
	K_MOUSE9
	K_MOUSE10

	// joystick buttons
	K_JOY1
	K_JOY2
	K_JOY3
	K_JOY4

	// aux keys are for multi-buttoned joysticks to generate so they can use
	// the normal binding process
	K_AUX1
	K_AUX2
	K_AUX3
	K_AUX4
	K_AUX5
	K_AUX6
	K_AUX7
	K_AUX8
	K_AUX9
	K_AUX10
	K_AUX11
	K_AUX12
	K_AUX13
	K_AUX14
	K_AUX15
	K_AUX16
	K_AUX17
	K_AUX18
	K_AUX19
	K_AUX20
	K_AUX21
	K_AUX22
	K_AUX23
	K_AUX24
	K_AUX25
	K_AUX26
	K_AUX27
	K_AUX28
	K_AUX29
	K_AUX30
	K_AUX31
	K_AUX32

	// JACK: Intellimouse(c) Mouse Wheel Support
	K_MWHEELUP
	K_MWHEELDOWN

	// OS code detected a copy or paste key combination
	K_COPY
	K_PASTE
)

var m_wheel_factor = cvar.Var{Name: "m_wheel_factor", Default: "0"}

var keybindings [256]*string // nil is unbound, an empty binding is legal

var keyshift [256]keynum_t // key to map to if shift held down in console
var key_repeats [256]int   // if > 1, it is autorepeating
var keydown [256]bool
var keyactive [256]bool

type keyname_t struct {
	name   string
	keynum int
}

var keynames = []keyname_t{
	{"TAB", int(K_TAB)},
	{"ENTER", int(K_ENTER)},
	{"ESCAPE", int(K_ESCAPE)},
	{"SPACE", int(K_SPACE)},
	{"BACKSPACE", int(K_BACKSPACE)},

	{"CAPSLOCK", int(K_CAPSLOCK)},
	{"PRINTSCR", int(K_PRINTSCR)},
	{"SCRLCK", int(K_SCRLCK)},
	{"SCROLLOCK", int(K_SCRLCK)}, // FIXME
	{"PAUSE", int(K_PAUSE)},

	{"UPARROW", int(K_UPARROW)},
	{"DOWNARROW", int(K_DOWNARROW)},
	{"LEFTARROW", int(K_LEFTARROW)},
	{"RIGHTARROW", int(K_RIGHTARROW)},

	{"ALT", int(K_ALT)},
	{"LALT", int(K_LALT)},
	{"RALT", int(K_RALT)},
	{"CTRL", int(K_CTRL)},
	{"LCTRL", int(K_LCTRL)},
	{"RCTRL", int(K_RCTRL)},
	{"SHIFT", int(K_SHIFT)},
	{"LSHIFT", int(K_LSHIFT)},
	{"RSHIFT", int(K_RSHIFT)},

	{"WINKEY", int(K_WIN)},
	{"LWINKEY", int(K_LWIN)},
	{"RWINKEY", int(K_RWIN)},
	{"POPUPMENU", int(K_MENU)},

	// Keypad stuff..

	{"NUMLOCK", int(KP_NUMLOCK)},
	{"KP_NUMLCK", int(KP_NUMLOCK)},
	{"KP_NUMLOCK", int(KP_NUMLOCK)},
	{"KP_SLASH", int(KP_SLASH)},
	{"KP_DIVIDE", int(KP_SLASH)},
	{"KP_STAR", int(KP_STAR)},
	{"KP_MULTIPLY", int(KP_STAR)},

	{"KP_MINUS", int(KP_MINUS)},

	{"KP_HOME", int(KP_HOME)},
	{"KP_7", int(KP_HOME)},
	{"KP_UPARROW", int(KP_UPARROW)},
	{"KP_8", int(KP_UPARROW)},
	{"KP_PGUP", int(KP_PGUP)},
	{"KP_9", int(KP_PGUP)},
	{"KP_PLUS", int(KP_PLUS)},

	{"KP_LEFTARROW", int(KP_LEFTARROW)},
	{"KP_4", int(KP_LEFTARROW)},
	{"KP_5", int(KP_5)},
	{"KP_RIGHTARROW", int(KP_RIGHTARROW)},
	{"KP_6", int(KP_RIGHTARROW)},

	{"KP_END", int(KP_END)},
	{"KP_1", int(KP_END)},
	{"KP_DOWNARROW", int(KP_DOWNARROW)},
	{"KP_2", int(KP_DOWNARROW)},
	{"KP_PGDN", int(KP_PGDN)},
	{"KP_3", int(KP_PGDN)},

	{"KP_INS", int(KP_INS)},
	{"KP_0", int(KP_INS)},
	{"KP_DEL", int(KP_DEL)},
	{"KP_ENTER", int(KP_ENTER)},

	{"F1", int(K_F1)},
	{"F2", int(K_F2)},
	{"F3", int(K_F3)},
	{"F4", int(K_F4)},
	{"F5", int(K_F5)},
	{"F6", int(K_F6)},
	{"F7", int(K_F7)},
	{"F8", int(K_F8)},
	{"F9", int(K_F9)},
	{"F10", int(K_F10)},
	{"F11", int(K_F11)},
	{"F12", int(K_F12)},

	{"INS", int(K_INS)},
	{"DEL", int(K_DEL)},
	{"PGDN", int(K_PGDN)},
	{"PGUP", int(K_PGUP)},
	{"HOME", int(K_HOME)},
	{"END", int(K_END)},

	{"MOUSE1", int(K_MOUSE1)},
	{"MOUSE2", int(K_MOUSE2)},
	{"MOUSE3", int(K_MOUSE3)},
	{"MOUSE4", int(K_MOUSE4)},
	{"MOUSE5", int(K_MOUSE5)},
	{"MOUSE6", int(K_MOUSE6)},
	{"MOUSE7", int(K_MOUSE7)},
	{"MOUSE8", int(K_MOUSE8)},
	{"MOUSE9", int(K_MOUSE9)},
	{"MOUSE10", int(K_MOUSE10)},

	{"JOY1", int(K_JOY1)},
	{"JOY2", int(K_JOY2)},
	{"JOY3", int(K_JOY3)},
	{"JOY4", int(K_JOY4)},

	{"AUX1", int(K_AUX1)},
	{"AUX2", int(K_AUX2)},
	{"AUX3", int(K_AUX3)},
	{"AUX4", int(K_AUX4)},
	{"AUX5", int(K_AUX5)},
	{"AUX6", int(K_AUX6)},
	{"AUX7", int(K_AUX7)},
	{"AUX8", int(K_AUX8)},
	{"AUX9", int(K_AUX9)},
	{"AUX10", int(K_AUX10)},
	{"AUX11", int(K_AUX11)},
	{"AUX12", int(K_AUX12)},
	{"AUX13", int(K_AUX13)},
	{"AUX14", int(K_AUX14)},
	{"AUX15", int(K_AUX15)},
	{"AUX16", int(K_AUX16)},
	{"AUX17", int(K_AUX17)},
	{"AUX18", int(K_AUX18)},
	{"AUX19", int(K_AUX19)},
	{"AUX20", int(K_AUX20)},
	{"AUX21", int(K_AUX21)},
	{"AUX22", int(K_AUX22)},
	{"AUX23", int(K_AUX23)},
	{"AUX24", int(K_AUX24)},
	{"AUX25", int(K_AUX25)},
	{"AUX26", int(K_AUX26)},
	{"AUX27", int(K_AUX27)},
	{"AUX28", int(K_AUX28)},
	{"AUX29", int(K_AUX29)},
	{"AUX30", int(K_AUX30)},
	{"AUX31", int(K_AUX31)},
	{"AUX32", int(K_AUX32)},

	{"MWHEELUP", int(K_MWHEELUP)},
	{"MWHEELDOWN", int(K_MWHEELDOWN)},

	{"SEMICOLON", ';'}, // because a raw semicolon separates commands
}

// Returns a key number to be used to index keybindings[] by looking at the given string.
// Single ascii characters return themselves, while the K_* names are matched up.
func Key_StringToKeynum(str string) int {
	if str == "" {
		return -1
	}
	if len(str) == 1 {
		return int(str[0])
	}

	for i := range keynames {
		if qtext.CompareFold(str, keynames[i].name) == 0 {
			return keynames[i].keynum
		}
	}
	return -1
}

// Returns a string (either a single ascii char, or a K_* name) for the given keynum.
// FIXME: handle quote special (general escape sequence?)
func Key_KeynumToString(keynum int) string {
	if keynum == -1 {
		return "<KEY NOT FOUND>"
	}
	if keynum > 32 && keynum < 127 { // printable ascii
		return string([]byte{byte(keynum)})
	}

	for i := range keynames {
		if keynum == keynames[i].keynum {
			return keynames[i].name
		}
	}

	return "<UNKNOWN KEYNUM>"
}

func Key_SetBinding(keynum int, binding string) {
	if keynum == -1 {
		return
	}

	if keynum == int(K_CTRL) || keynum == int(K_ALT) || keynum == int(K_SHIFT) || keynum == int(K_WIN) {
		Key_SetBinding(keynum+1, binding)
		Key_SetBinding(keynum+2, binding)
		return
	}

	b := binding
	keybindings[keynum] = &b
}

func Key_Unbind(keynum int) {
	if keynum == -1 {
		return
	}

	if keynum == int(K_CTRL) || keynum == int(K_ALT) || keynum == int(K_SHIFT) || keynum == int(K_WIN) {
		Key_Unbind(keynum + 1)
		Key_Unbind(keynum + 2)
		return
	}

	keybindings[keynum] = nil
}

func Key_Unbind_f() {
	if qtext.Argc() != 2 {
		console.Printf("Usage:  %s <key> : remove commands from a key\n", qtext.Argv(0))
		return
	}

	b := Key_StringToKeynum(qtext.Argv(1))
	if b == -1 {
		console.Printf("\"%s\" isn't a valid key\n", qtext.Argv(1))
		return
	}

	Key_Unbind(b)
}

func Key_Unbindall_f() {
	for i := 0; i < 256; i++ {
		if keybindings[i] != nil {
			Key_Unbind(i)
		}
	}
}

func Key_PrintBindInfo(keynum int, keyname string) {
	if keyname == "" {
		keyname = Key_KeynumToString(keynum)
	}

	if keynum == -1 {
		console.Printf("\"%s\" isn't a valid key\n", keyname)
		return
	}

	if keybindings[keynum] != nil {
		console.Printf("\"%s\" = \"%s\"\n", keyname, *keybindings[keynum])
	} else {
		console.Printf("\"%s\" is not bound\n", keyname)
	}
}

// checks if LCTRL and RCTRL are both bound and bound to the same thing
func Key_IsLeftRightSameBind(b int) bool {
	if b < 0 || b >= 256 {
		return false
	}

	return (b == int(K_CTRL) || b == int(K_ALT) || b == int(K_SHIFT) || b == int(K_WIN)) &&
		(keybindings[b+1] != nil && keybindings[b+2] != nil && *keybindings[b+1] == *keybindings[b+2])
}

func Key_Bind_f() {
	c := qtext.Argc()

	if c < 2 {
		console.Printf("Usage: %s <key> [command] : attach a command to a key\n", qtext.Argv(0))
		return
	}
	b := Key_StringToKeynum(qtext.Argv(1))
	if b == -1 {
		console.Printf("\"%s\" isn't a valid key\n", qtext.Argv(1))
		return
	}
	if c == 2 {
		if (b == int(K_CTRL) || b == int(K_ALT) || b == int(K_SHIFT) || b == int(K_WIN)) && (keybindings[b+1] != nil || keybindings[b+2] != nil) {
			if keybindings[b+1] != nil && keybindings[b+2] != nil && *keybindings[b+1] == *keybindings[b+2] {
				console.Printf("\"%s\" = \"%s\"\n", qtext.Argv(1), *keybindings[b+1])
			} else {
				Key_PrintBindInfo(b+1, "")
				Key_PrintBindInfo(b+2, "")
			}
		} else {
			//		and the following should print "ctrl (etc) is not bound" since K_CTRL cannot be bound
			Key_PrintBindInfo(b, qtext.Argv(1))
		}
		return
	}

	// copy the rest of the command line
	Key_SetBinding(b, qtext.ArgsFrom(2))
}

func Key_BindList_f() {
	for i := 0; i < 256; i++ {
		if Key_IsLeftRightSameBind(i) {
			console.Printf("%s \"%s\"\n", Key_KeynumToString(i), *keybindings[i+1])
			i += 2
		} else {
			if keybindings[i] != nil {
				console.Printf("%s \"%s\"\n", Key_KeynumToString(i), *keybindings[i])
			}
		}
	}
}

// Writes lines containing "bind key value"
func Key_WriteBindings(f io.Writer) {
	for i := 0; i < 256; i++ {
		leftright := Key_IsLeftRightSameBind(i)
		if leftright || keybindings[i] != nil {
			if i == ';' {
				fmt.Fprintf(f, "bind \";\" \"%s\"\n", *keybindings[i])
			} else {
				b := keybindings[i]
				if leftright {
					b = keybindings[i+1]
				}
				fmt.Fprintf(f, "bind %s \"%s\"\n", Key_KeynumToString(i), *b)
			}

			if leftright {
				i += 2
			}
		}
	}
}

func Key_Register() {
	cmd.AddCommand("bindlist", Key_BindList_f)
	cmd.AddCommand("bind", Key_Bind_f)
	cmd.AddCommand("unbind", Key_Unbind_f)
	cmd.AddCommand("unbindall", Key_Unbindall_f)

	cvar.SetGroup(cvar.GroupInputMouse)
	cvar.Register(&m_wheel_factor)

	cvar.ResetGroup()
}

func init() {
	for i := range keyshift {
		keyshift[i] = keynum_t(i)
	}
	for i := 'a'; i <= 'z'; i++ {
		keyshift[i] = keynum_t(i - 'a' + 'A')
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
}

func Key_Shifted(key keynum_t) keynum_t {
	return keyshift[key]
}

func Key_Binding(key keynum_t) (command string, ok bool) {
	if b := keybindings[key]; b != nil {
		return *b, true
	}
	return "", false
}

func Key_Down(key keynum_t) bool {
	return keydown[key]
}

// Returns the repeat count of the key, which is above one while it
// autorepeats and zero once it is up.
func Key_SetDown(key keynum_t, down bool) int {
	keydown[key] = down
	if !down {
		key_repeats[key] = 0
		return 0
	}
	key_repeats[key]++
	return key_repeats[key]
}

func Key_ClearRepeats() {
	key_repeats = [256]int{}
}

func ismovementcommand(s string) bool {
	/* World's ugliest hack */

	if qtext.At(s, 0) != '+' && qtext.At(s, 0) != '-' {
		return false
	}

	return s[1:] == "forward" || s[1:] == "back" || s[1:] == "moveleft" || s[1:] == "moveright"
}

var mwheelstate int

// Counts a wheel event against m_wheel_factor and reports whether it goes
// through. Other keys always do.
func Key_WheelStep(key keynum_t, down bool) bool {
	if key != K_MWHEELDOWN && key != K_MWHEELUP {
		return true
	}

	mwheelfactor := int(m_wheel_factor.Float())
	if mwheelfactor > 0 {
		if key == K_MWHEELDOWN {
			if down {
				mwheelstate--
			}

			if mwheelstate > -mwheelfactor {
				return false
			}
		}

		if key == K_MWHEELUP {
			if down {
				mwheelstate++
			}

			if mwheelstate < mwheelfactor {
				return false
			}
		}

		if !down {
			mwheelstate = 0
		}
	}

	return true
}

// Runs the binding of a key that went down. A button command gets the key
// number as a parameter, so that the release can be matched with it; token
// goes with the movement commands.
func Key_Press(key keynum_t, token int) {
	kb := keybindings[key]
	if kb == nil {
		return
	}

	if qtext.At(*kb, 0) == '+' {
		var text string
		if ismovementcommand(*kb) {
			text = fmt.Sprintf("%s %d %d\n", *kb, key, token)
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

// Marks the key as having started a button command.
func Key_Hold(key keynum_t) {
	keyactive[key] = true
}

// Ends the button command the key started, and the one bound to its
// shifted character.
func Key_Release(key keynum_t, token int) {
	releaseButton(key, key, token)
	if shifted := keyshift[key]; shifted != key {
		releaseButton(shifted, key, token)
	}
}

func releaseButton(bound, key keynum_t, token int) {
	kb := keybindings[bound]
	if kb == nil || qtext.At(*kb, 0) != '+' || !keyactive[bound] {
		return
	}

	var text string
	if ismovementcommand(*kb) {
		text = fmt.Sprintf("-%s %d %d\n", (*kb)[1:], key, token)
	} else {
		text = fmt.Sprintf("-%s %d\n", (*kb)[1:], key)
	}

	cmd.AddText(qtext.Truncate(text, 1024))
	keyactive[bound] = false
}
