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

var bindings [256]*string // nil is unbound, an empty binding is legal

// keys whose button command waits for its release
var held [256]bool

// Bind attaches a command to a key. KeyCtrl, KeyAlt, KeyShift and KeyWin
// stand for both of their keys, left and right.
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

// Unbind removes the command from a key.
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

// Binding returns the command bound to a key.
func Binding(key Key) (command string, ok bool) {
	if b := bindings[key]; b != nil {
		return *b, true
	}
	return "", false
}

// SidesMatch reports whether k is KeyCtrl, KeyAlt, KeyShift or KeyWin and
// its left and right keys are bound to the same command.
func SidesMatch(k Key) bool {
	if k < 0 || k >= 256 {
		return false
	}

	return (k == KeyCtrl || k == KeyAlt || k == KeyShift || k == KeyWin) &&
		(bindings[k+1] != nil && bindings[k+2] != nil && *bindings[k+1] == *bindings[k+2])
}

// Press runs the binding of a key that went down. A button command, one
// starting with a plus, gets the key number appended so that the release
// can be matched with it, and a movement command gets token as well.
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

// Hold marks a key as having started a button command.
func Hold(key Key) {
	held[key] = true
}

// Release ends the button command a key started, and the one bound to
// its shifted character.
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

func isMovement(command string) bool {
	/* World'command ugliest hack */

	if qtext.At(command, 0) != '+' && qtext.At(command, 0) != '-' {
		return false
	}

	return command[1:] == "forward" || command[1:] == "back" || command[1:] == "moveleft" || command[1:] == "moveright"
}

// WriteBindings writes a bind command for every bound key.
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

// Register adds the bind commands and the wheel cvar.
func Register() {
	cmd.AddCommand("bindlist", bindListCommand)
	cmd.AddCommand("bind", bindCommand)
	cmd.AddCommand("unbind", unbindCommand)
	cmd.AddCommand("unbindall", unbindAllCommand)

	cvar.SetGroup(cvar.GroupInputMouse)
	cvar.Register(&wheelFactor)

	cvar.ResetGroup()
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
			// prints "not bound" for KeyCtrl and the like, which hold no binding themselves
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
