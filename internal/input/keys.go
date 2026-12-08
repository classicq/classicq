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
	"fmt"
	"io"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/qtext"
)

// keys.h

type Key int

// these are the key numbers that should be passed to Key_Event
const (
	KeyTab    Key = 9
	KeyEnter  Key = 13
	KeyEscape Key = 27
	KeySpace  Key = 32
)

// normal keys should be passed as lowercased ascii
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

	// Keypad stuff..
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

// mouse buttons generate virtual keys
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

	// JACK: Intellimouse(c) Mouse Wheel Support
	KeyWheelUp
	KeyWheelDown

	// OS code detected a copy or paste key combination
	KeyCopy
	KeyPaste
)

var wheelFactor = cvar.Var{Name: "m_wheel_factor", Default: "0"}

var bindings [256]*string // nil is unbound, an empty binding is legal

var shiftMap [256]Key // key to map to if shift held down in console
var repeats [256]int  // if > 1, it is autorepeating
var pressed [256]bool
var held [256]bool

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
	{"SCROLLOCK", KeyScrollLock}, // FIXME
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

	// Keypad stuff..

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

// Returns a key number to be used to index keybindings[] by looking at the given string.
// Single ascii characters return themselves, while the K_* names are matched up.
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

// Returns a string (either a single ascii char, or a K_* name) for the given keynum.
// FIXME: handle quote special (general escape sequence?)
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

func Bind(k Key, command string) {
	if k == noKey {
		return
	}

	if k == KeyCtrl || k == KeyAlt || k == KeyShift || k == KeyWin {
		Bind(k+1, command)
		Bind(k+2, command)
		return
	}

	bindings[k] = &command
}

func Unbind(k Key) {
	if k == noKey {
		return
	}

	if k == KeyCtrl || k == KeyAlt || k == KeyShift || k == KeyWin {
		Unbind(k + 1)
		Unbind(k + 2)
		return
	}

	bindings[k] = nil
}

func unbindCommand() {
	if qtext.Argc() != 2 {
		console.Printf("Usage:  %s <key> : remove commands from a key\n", qtext.Argv(0))
		return
	}

	k := parseKey(qtext.Argv(1))
	if k == noKey {
		console.Printf("\"%s\" isn't a valid key\n", qtext.Argv(1))
		return
	}

	Unbind(k)
}

func unbindAllCommand() {
	for k := Key(0); k < 256; k++ {
		if bindings[k] != nil {
			Unbind(k)
		}
	}
}

func printBinding(k Key, name string) {
	if name == "" {
		name = k.String()
	}

	if k == noKey {
		console.Printf("\"%s\" isn't a valid key\n", name)
		return
	}

	if bindings[k] != nil {
		console.Printf("\"%s\" = \"%s\"\n", name, *bindings[k])
	} else {
		console.Printf("\"%s\" is not bound\n", name)
	}
}

// checks if LCTRL and RCTRL are both bound and bound to the same thing
func SidesMatch(k Key) bool {
	if k < 0 || k >= 256 {
		return false
	}

	return (k == KeyCtrl || k == KeyAlt || k == KeyShift || k == KeyWin) &&
		(bindings[k+1] != nil && bindings[k+2] != nil && *bindings[k+1] == *bindings[k+2])
}

func bindCommand() {
	argc := qtext.Argc()

	if argc < 2 {
		console.Printf("Usage: %s <key> [command] : attach a command to a key\n", qtext.Argv(0))
		return
	}
	k := parseKey(qtext.Argv(1))
	if k == noKey {
		console.Printf("\"%s\" isn't a valid key\n", qtext.Argv(1))
		return
	}
	if argc == 2 {
		if (k == KeyCtrl || k == KeyAlt || k == KeyShift || k == KeyWin) && (bindings[k+1] != nil || bindings[k+2] != nil) {
			if bindings[k+1] != nil && bindings[k+2] != nil && *bindings[k+1] == *bindings[k+2] {
				console.Printf("\"%s\" = \"%s\"\n", qtext.Argv(1), *bindings[k+1])
			} else {
				printBinding(k+1, "")
				printBinding(k+2, "")
			}
		} else {
			//		and the following should print "ctrl (etc) is not bound" since K_CTRL cannot be bound
			printBinding(k, qtext.Argv(1))
		}
		return
	}

	// copy the rest of the command line
	Bind(k, qtext.ArgsFrom(2))
}

func bindListCommand() {
	for k := Key(0); k < 256; k++ {
		if SidesMatch(k) {
			console.Printf("%s \"%s\"\n", k.String(), *bindings[k+1])
			k += 2
		} else {
			if bindings[k] != nil {
				console.Printf("%s \"%s\"\n", k.String(), *bindings[k])
			}
		}
	}
}

// Writes lines containing "bind key value"
func WriteBindings(w io.Writer) {
	for k := Key(0); k < 256; k++ {
		sides := SidesMatch(k)
		if sides || bindings[k] != nil {
			if k == ';' {
				fmt.Fprintf(w, "bind \";\" \"%s\"\n", *bindings[k])
			} else {
				b := bindings[k]
				if sides {
					b = bindings[k+1]
				}
				fmt.Fprintf(w, "bind %s \"%s\"\n", k.String(), *b)
			}

			if sides {
				k += 2
			}
		}
	}
}

func Register() {
	cmd.AddCommand("bindlist", bindListCommand)
	cmd.AddCommand("bind", bindCommand)
	cmd.AddCommand("unbind", unbindCommand)
	cmd.AddCommand("unbindall", unbindAllCommand)

	cvar.SetGroup(cvar.GroupInputMouse)
	cvar.Register(&wheelFactor)

	cvar.ResetGroup()
}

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

func (k Key) Shifted() Key {
	return shiftMap[k]
}

func Binding(key Key) (command string, ok bool) {
	if b := bindings[key]; b != nil {
		return *b, true
	}
	return "", false
}

func Down(key Key) bool {
	return pressed[key]
}

// Returns the repeat count of the key, which is above one while it
// autorepeats and zero once it is up.
func SetDown(key Key, down bool) int {
	pressed[key] = down
	if !down {
		repeats[key] = 0
		return 0
	}
	repeats[key]++
	return repeats[key]
}

func ClearRepeats() {
	repeats = [256]int{}
}

func isMovement(command string) bool {
	/* World'command ugliest hack */

	if qtext.At(command, 0) != '+' && qtext.At(command, 0) != '-' {
		return false
	}

	return command[1:] == "forward" || command[1:] == "back" || command[1:] == "moveleft" || command[1:] == "moveright"
}

var wheelState int

// Counts a wheel event against m_wheel_factor and reports whether it goes
// through. Other keys always do.
func WheelStep(key Key, down bool) bool {
	if key != KeyWheelDown && key != KeyWheelUp {
		return true
	}

	factor := int(wheelFactor.Float())
	if factor > 0 {
		if key == KeyWheelDown {
			if down {
				wheelState--
			}

			if wheelState > -factor {
				return false
			}
		}

		if key == KeyWheelUp {
			if down {
				wheelState++
			}

			if wheelState < factor {
				return false
			}
		}

		if !down {
			wheelState = 0
		}
	}

	return true
}

// Runs the binding of a key that went down. A button command gets the key
// number as a parameter, so that the release can be matched with it; token
// goes with the movement commands.
func Press(key Key, token int) {
	b := bindings[key]
	if b == nil {
		return
	}

	if qtext.At(*b, 0) == '+' {
		var text string
		if isMovement(*b) {
			text = fmt.Sprintf("%s %d %d\n", *b, key, token)
		} else {
			text = fmt.Sprintf("%s %d\n", *b, key)
		}

		cmd.AddText(qtext.Truncate(text, 1024))
		held[key] = true
	} else {
		cmd.AddText(*b)
		cmd.AddText("\n")
	}
}

// Marks the key as having started a button command.
func Hold(key Key) {
	held[key] = true
}

// Ends the button command the key started, and the one bound to its
// shifted character.
func Release(key Key, token int) {
	releaseButton(key, key, token)
	if shifted := shiftMap[key]; shifted != key {
		releaseButton(shifted, key, token)
	}
}

func releaseButton(bound, key Key, token int) {
	b := bindings[bound]
	if b == nil || qtext.At(*b, 0) != '+' || !held[bound] {
		return
	}

	var text string
	if isMovement(*b) {
		text = fmt.Sprintf("-%s %d %d\n", (*b)[1:], key, token)
	} else {
		text = fmt.Sprintf("-%s %d\n", (*b)[1:], key)
	}

	cmd.AddText(qtext.Truncate(text, 1024))
	held[bound] = false
}
