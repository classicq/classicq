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
	"strings"

	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
)

var cl_chatmode = cvar.Var{Name: "cl_chatmode", Default: "2"}

var key_lines [32][MAXCMDLINE]byte
var key_linepos int

var edit_line int
var history_line int

// the edit line as a C string
func editLine() string {
	return qtext.CString(key_lines[edit_line][:])
}

// Q_strncpyz into the edit line at pos with a buffer of size bytes left
func editLinePut(pos int, text string, size int) {
	if size <= 0 || pos >= MAXCMDLINE {
		return
	}
	text = qtext.Truncate(text, size)
	line := key_lines[edit_line][pos:]
	n := copy(line, text)
	if n < len(line) {
		line[n] = 0
	}
}

/*
==============================================================================
			LINE TYPING INTO THE CONSOLE
==============================================================================
*/

func CheckForCommand() bool {
	command := qtext.Truncate(editLine()[1:], 256)
	end := 0
	for end < len(command) && int8(command[end]) > ' ' {
		end++
	}
	command = command[:end]

	return cvar.Find(command) != nil || cmd.Find(command) != nil || cmd.FindAlias(command) != nil || cmd.IsLegacy(command)
}

//===================================================================
//  Advanced command completion

var compl_common string
var compl_clen int
var compl_len int

func FindCommonSubString(name string) {
	if compl_clen == 0 {
		compl_common = qtext.Truncate(name, 64)
		compl_clen = len(compl_common)
	} else {
		for compl_clen > compl_len && qtext.CompareFoldN(name, compl_common, uint(compl_clen)) != 0 {
			compl_clen--
		}
	}
}

func CompleteCommand() {
	var text string
	line := &key_lines[edit_line]

	if key_linepos < 2 || qtext.IsSpace(line[key_linepos-1]) {
		return
	}

	start := key_linepos - 1
	for start >= 1 && !qtext.IsSpace(line[start]) {
		start--
	}
	if start == 0 {
		start = 1
	}
	if qtext.IsSpace(line[start]) {
		start++
	}
	end := key_linepos - 1

	size := min(end-start+1, MAXCMDLINE-1)
	token := string(line[start : start+size])

	partial := token
	if qtext.At(partial, 0) == '\\' || qtext.At(partial, 0) == '/' {
		partial = partial[1:]
		start++
	}
	if start > end {
		return
	}

	compl_len = len(partial)
	compl_clen = 0

	c := cmd.CompleteCount(partial)
	a := cmd.AliasCompleteCount(partial)
	v := cvar.CompleteCount(partial)

	if c+a+v > 1 {
		console.Printf("\n")

		if c != 0 {
			console.Printf("\x02" + "Commands:\n")
			tp := console.NewTable(true)
			for cmd := cmd.Commands; cmd != nil; cmd = cmd.Next {
				if qtext.CompareFoldN(partial, cmd.Name, uint(compl_len)) == 0 {
					tp.Add(cmd.Name)
					FindCommonSubString(cmd.Name)
				}
			}

			tp.Print()
		}

		if v != 0 {
			console.Printf("\x02" + "Variables:\n")
			tp := console.NewTable(true)
			for v := cvar.Vars; v != nil; v = v.Next {
				if qtext.CompareFoldN(partial, v.Name, uint(compl_len)) == 0 {
					tp.Add(v.Name)
					FindCommonSubString(v.Name)
				}
			}

			tp.Print()
		}

		if a != 0 {
			console.Printf("\x02" + "Aliases:\n")
			tp := console.NewTable(true)
			for alias := cmd.Aliases; alias != nil; alias = alias.Next {
				if qtext.CompareFoldN(partial, alias.Name, uint(compl_len)) == 0 {
					tp.Add(alias.Name)
					FindCommonSubString(alias.Name)
				}
			}

			tp.Print()
		}
	}

	if c+a+v == 1 {
		text = cmd.Complete(partial)
		if text == "" {
			text = cvar.Complete(partial)
		}
		if text == "" {
			return // this should never happen
		}
	} else if compl_clen != 0 {
		text = compl_common[:compl_clen]
	} else {
		CompleteName()
		return
	}
	diff_len := len(text) - (end - start + 1)
	temp := qtext.Truncate(qtext.CString(line[end+1:]), MAXCMDLINE)
	editLinePut(end+1+diff_len, temp, MAXCMDLINE-(end+1+diff_len))
	for i := 0; start+i < MAXCMDLINE && i < len(text); i++ {
		line[start+i] = text[i]
	}
	key_linepos += diff_len
	line[min(key_linepos+len(temp), MAXCMDLINE-1)] = 0
	if start == 1 && key_linepos+len(temp) < MAXCMDLINE-1 {
		for i := key_linepos + len(temp); i > 0; i-- {
			line[i+1] = line[i]
		}
		line[1] = '/'
		key_linepos++
	}
	if c+a+v == 1 && line[key_linepos] == 0 && key_linepos < MAXCMDLINE-1 {
		line[key_linepos] = ' '
		key_linepos++
		line[key_linepos] = 0
	}
}

const disallowed = "\n\f\\/\" ;"

func RemoveColors(name string) string {
	if name == "" {
		return name
	}

	b := []byte(name)
	for i := range b {
		b[i] = qtext.Readable[b[i]] & 127
		if strings.IndexByte(disallowed, b[i]) >= 0 {
			b[i] = '_'
		}
	}
	// get rid of whitespace
	s := strings.TrimLeft(string(b), "_")
	s = strings.TrimRight(s, "_")

	if s == "" {
		s = "_"
	}
	return s
}

func FindBestNick(partial string) int {
	bestplayer, best := -1, -1

	for i := 0; i < protocol.MaxClients; i++ {
		if cl.Game.Players[i].Name != "" {
			name := qtext.Truncate(cl.Game.Players[i].Name, client.MaxScoreboardName)
			name = RemoveColors(name)
			b := []byte(name)
			for j := range b {
				b[j] = qtext.ToLower(b[j])
			}
			name = string(b)
			if match := strings.Index(name, partial); match >= 0 && (best == -1 || match < best) {
				best = match
				bestplayer = i
			}
		}
	}
	return bestplayer
}

func CompleteName() {
	line := &key_lines[edit_line]

	q := key_linepos
	p := q
	for {
		p--
		if p < 1 {
			break
		}
		c := line[p]
		if !((c >= 32 && c <= 127) && strings.IndexByte(disallowed, c) < 0) {
			break
		}
	}
	p++
	if q-p <= 0 {
		return
	}

	partial := string(line[p:q])

	best := FindBestNick(partial)
	if best >= 0 {
		t := qtext.Truncate(cl.Game.Players[best].Name, MAXCMDLINE)

		for i := 0; i < len(t); i++ {
			if (127 & t[i]) == ' ' {
				if k := len(t); k < MAXCMDLINE-2 {
					t = "\"" + t + "\""
				}
				break
			}
		}
		diff := len(t) - len(partial)

		tail := qtext.CString(line[q:])
		editLinePut(q+diff, tail, MAXCMDLINE-(q+diff))
		copy(line[p:], t)
		key_linepos += diff
		if line[key_linepos] == 0 && key_linepos < MAXCMDLINE-1 {
			line[key_linepos] = ' '
			key_linepos++
			line[key_linepos] = 0
		}
	}
}

//===================================================================

func AdjustConsoleHeight(delta int) {
	if cl.Session.State != client.Active && cl.Game.Intermission == 0 {
		return
	}
	height := int((scr_consize.Float()*float32(renderer.ConHeight) + float32(delta) + 5) / 10)
	height *= 10
	if delta < 0 && height < 30 {
		height = 30
	}
	if delta > 0 && height > int(renderer.ConHeight)-10 {
		height = int(renderer.ConHeight) - 10
	}
	scr_consize.SetFloat(float32(height) / float32(renderer.ConHeight))
}

// Interactive line editing and console scrollback
func Key_Console(key int) {
	line := &key_lines[edit_line]
	lineLen := func() int { return len(qtext.CString(line[:])) }

	switch input.Key(key) {
	case input.KeyEnter:
		lf := true
		// backslash text are commands
		if line[1] == '/' && line[2] == '/' {
			lf = false
		} else if (input.Down(input.KeyCtrl) || input.Down(input.KeyShift)) && cl.Session.State >= client.Connected {
			if input.Down(input.KeyCtrl) {
				cmd.AddText("say_team ")
			} else {
				cmd.AddText("say ")
			}
			cmd.AddText(qtext.CString(line[1:]))
		} else if line[1] == '\\' || line[1] == '/' {
			cmd.AddText(qtext.CString(line[2:])) // skip the ]/
		} else if cl_chatmode.Float() != 1 && CheckForCommand() {
			cmd.AddText(qtext.CString(line[1:])) // valid command
		} else if (cl.Session.State >= client.Connected && cl_chatmode.Float() == 2) || cl_chatmode.Float() == 1 {
			if cl.Session.State < client.Connected { // can happen if cl_chatmode is 1
				lf = false // drop the whole line
			} else {
				cmd.AddText("say ")
				cmd.AddText(qtext.CString(line[1:]))
			}
		} else {
			cmd.AddText(qtext.CString(line[1:])) // skip the ]
		}

		if lf {
			cmd.AddText("\n")
		}
		console.Printf("%s\n", qtext.CString(line[:]))
		edit_line = (edit_line + 1) & 31
		history_line = edit_line
		key_lines[edit_line][0] = ']'
		key_lines[edit_line][1] = 0
		key_linepos = 1
		if cl.Session.State == client.Disconnected {
			SCR_UpdateScreen() // force an update, because the command
			// may take some time
		}
		return

	case input.KeyTab:
		// command completion
		if input.Down(input.KeyCtrl) {
			CompleteName()
		} else {
			CompleteCommand()
		}
		return

	case input.KeyBackspace:
		if key_linepos > 1 {
			copy(line[key_linepos-1:], line[key_linepos:])
			line[MAXCMDLINE-1] = 0
			key_linepos--
		}
		return

	case input.KeyDel:
		if key_linepos < lineLen() {
			copy(line[key_linepos:], line[key_linepos+1:])
			line[MAXCMDLINE-1] = 0
		}
		return

	case input.KeyRightArrow:
		if input.Down(input.KeyCtrl) {
			// word right
			i := lineLen()
			for key_linepos < i && line[key_linepos] != ' ' {
				key_linepos++
			}
			for key_linepos < i && line[key_linepos] == ' ' {
				key_linepos++
			}
			return
		}
		if key_linepos < lineLen() {
			key_linepos++
		}
		return

	case input.KeyLeftArrow:
		if input.Down(input.KeyCtrl) {
			// word left
			for key_linepos > 1 && line[key_linepos-1] == ' ' {
				key_linepos--
			}
			for key_linepos > 1 && line[key_linepos-1] != ' ' {
				key_linepos--
			}
			return
		}
		if key_linepos > 1 {
			key_linepos--
		}
		return

	case input.KeyUpArrow:
		if input.Down(input.KeyCtrl) {
			AdjustConsoleHeight(-10)
			return
		}
		for {
			history_line = (history_line - 1) & 31
			if !(history_line != edit_line && key_lines[history_line][1] == 0) {
				break
			}
		}
		if history_line == edit_line {
			history_line = (edit_line + 1) & 31
		}
		key_lines[edit_line] = key_lines[history_line]
		key_linepos = lineLen()
		return

	case input.KeyDownArrow:
		if input.Down(input.KeyCtrl) {
			AdjustConsoleHeight(10)
			return
		}
		if history_line == edit_line {
			return
		}
		for {
			history_line = (history_line + 1) & 31
			if !(history_line != edit_line && key_lines[history_line][1] == 0) {
				break
			}
		}

		if history_line == edit_line {
			line[0] = ']'
			line[1] = 0
			key_linepos = 1
		} else {
			key_lines[edit_line] = key_lines[history_line]
			key_linepos = lineLen()
		}
		return

	case input.KeyPgUp, input.KeyWheelUp:
		if input.Down(input.KeyCtrl) && input.Key(key) == input.KeyPgUp {
			console.ScrollUp(uint32((int(scr_conlines) - 40) >> 3))
		} else {
			console.ScrollUp(2)
		}
		return

	case input.KeyWheelDown, input.KeyPgDn:
		if input.Down(input.KeyCtrl) && input.Key(key) == input.KeyPgDn {
			console.ScrollDown(uint32((int(scr_conlines) - 40) >> 3))
		} else {
			console.ScrollDown(2)
		}
		return

	case input.KeyHome:
		if input.Down(input.KeyCtrl) {
			console.Home()
		} else {
			key_linepos = 1
		}
		return

	case input.KeyEnd:
		if input.Down(input.KeyCtrl) {
			console.End()
		} else {
			key_linepos = lineLen()
		}
		return
	}
	if ((key == 'V' || key == 'v') && input.Down(input.KeyCtrl)) || input.Key(key) == input.KeyPaste {
		if clipText := renderer.ClipboardText(); clipText != "" {
			length := len(clipText)
			if length+lineLen() > MAXCMDLINE-1 {
				length = MAXCMDLINE - 1 - lineLen()
			}
			if length > 0 { // insert the string
				tail := qtext.CString(line[key_linepos:])
				copy(line[key_linepos:], clipText[:length])
				editLinePut(key_linepos+length, tail, MAXCMDLINE-(key_linepos+length))
				key_linepos += length
			}
		}
		return
	}

	if key == 'u' && input.Down(input.KeyCtrl) {
		if key_linepos > 1 {
			tail := qtext.CString(line[key_linepos:])
			editLinePut(1, tail, MAXCMDLINE-1)
			key_linepos = 1
		}
		return
	}

	if key < 32 || key > 127 {
		return // non printable
	}

	if input.Down(input.KeyCtrl) {
		if key >= '0' && key <= '9' {
			key = key - '0' + 0x12 // yellow number
		} else {
			switch key {
			case '[':
				key = 0x10
			case ']':
				key = 0x11
			case 'g':
				key = 0x86
			case 'r':
				key = 0x87
			case 'y':
				key = 0x88
			case 'b':
				key = 0x89
			case '(':
				key = 0x80
			case '=':
				key = 0x81
			case ')':
				key = 0x82
			case 'a':
				key = 0x83
			case '<':
				key = 0x1d
			case '-':
				key = 0x1e
			case '>':
				key = 0x1f
			case ',':
				key = 0x1c
			case '.':
				key = 0x9c
			case 'B':
				key = 0x8b
			case 'C':
				key = 0x8d
			}
		}
	}

	if input.Down(input.KeyAlt) {
		key |= 128 // red char
	}

	i := lineLen()
	if i >= MAXCMDLINE-1 {
		return
	}

	// This also moves the ending \0
	copy(line[key_linepos+1:], line[key_linepos:i+1])
	line[key_linepos] = byte(key)
	key_linepos++
}

//============================================================================

var chat_team bool
var chat_buffer [MAXCMDLINE]byte
var chat_linepos int

func Key_Message(key int) {
	chatLen := func() int { return len(qtext.CString(chat_buffer[:])) }

	switch input.Key(key) {
	case input.KeyEnter:
		if chat_buffer[0] != 0 {
			if chat_team {
				cmd.AddText("say_team \"")
			} else {
				cmd.AddText("say \"")
			}
			cmd.AddText(qtext.CString(chat_buffer[:]))
			cmd.AddText("\"\n")
		}
		input.KeyDest = input.DestGame
		chat_linepos = 0
		chat_buffer[0] = 0
		return

	case input.KeyEscape:
		input.KeyDest = input.DestGame
		chat_buffer[0] = 0
		chat_linepos = 0
		return

	case input.KeyHome:
		chat_linepos = 0
		return

	case input.KeyEnd:
		chat_linepos = chatLen()
		return

	case input.KeyLeftArrow:
		if chat_linepos > 0 {
			chat_linepos--
		}
		return

	case input.KeyRightArrow:
		if chat_linepos < chatLen() {
			chat_linepos++
		}
		return

	case input.KeyBackspace:
		if chat_linepos > 0 {
			copy(chat_buffer[chat_linepos-1:], chat_buffer[chat_linepos:])
			chat_buffer[MAXCMDLINE-1] = 0
			chat_linepos--
		}
		return

	case input.KeyDel:
		if chat_buffer[chat_linepos] != 0 {
			copy(chat_buffer[chat_linepos:], chat_buffer[chat_linepos+1:])
			chat_buffer[MAXCMDLINE-1] = 0
		}
		return
	}

	// pastes into the console line, as the C code does
	if (key == 'V' || key == 'v') && input.Down(input.KeyCtrl) {
		if clipText := renderer.ClipboardText(); clipText != "" {
			line := &key_lines[edit_line]
			lineLen := len(qtext.CString(line[:]))
			length := len(clipText)
			if length+lineLen > MAXCMDLINE-1 {
				length = MAXCMDLINE - 1 - lineLen
			}
			if length > 0 { // insert the string
				tail := qtext.CString(line[key_linepos:])
				copy(line[key_linepos:], clipText[:length])
				editLinePut(key_linepos+length, tail, MAXCMDLINE-(key_linepos+length))
				key_linepos += length
			}
		}
		return
	}

	if key < 32 || key > 127 {
		return // non printable
	}

	length := chatLen()

	if length >= MAXCMDLINE-1 {
		return // all full
	}

	// This also moves the ending \0
	copy(chat_buffer[chat_linepos+1:], chat_buffer[chat_linepos:length+1])
	chat_buffer[chat_linepos] = byte(key)
	chat_linepos++
}

func Key_ClearTyping() {
	key_lines[edit_line][1] = 0 // clear any typing
	key_linepos = 1
}
