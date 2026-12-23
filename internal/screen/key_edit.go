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

package screen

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

var chatMode = cvar.Var{Name: "cl_chatmode", Default: "2"}

// the edit line as a C string
func (s *Screen) editLine() string {
	return qtext.CString(s.keyLines[s.editIndex][:])
}

// Q_strncpyz into the edit line at pos with a buffer of size bytes left
func (s *Screen) editLinePut(pos int, text string, size int) {
	if size <= 0 || pos >= maxCommandLine {
		return
	}
	text = qtext.Truncate(text, size)
	line := s.keyLines[s.editIndex][pos:]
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

func (s *Screen) checkForCommand() bool {
	command := qtext.Truncate(s.editLine()[1:], 256)
	end := 0
	for end < len(command) && int8(command[end]) > ' ' {
		end++
	}
	command = command[:end]

	return cvar.Find(command) != nil || cmd.Find(command) != nil || cmd.FindAlias(command) != nil || cmd.IsLegacy(command)
}

//===================================================================
//  Advanced command completion

func (s *Screen) findCommonSubstring(name string) {
	if s.completionCommonLen == 0 {
		s.completionCommon = qtext.Truncate(name, 64)
		s.completionCommonLen = len(s.completionCommon)
	} else {
		for s.completionCommonLen > s.completionLen && qtext.CompareFoldN(name, s.completionCommon, uint(s.completionCommonLen)) != 0 {
			s.completionCommonLen--
		}
	}
}

func (s *Screen) completeCommand() {
	var text string
	line := &s.keyLines[s.editIndex]

	if s.linePos < 2 || qtext.IsSpace(line[s.linePos-1]) {
		return
	}

	start := s.linePos - 1
	for start >= 1 && !qtext.IsSpace(line[start]) {
		start--
	}
	if start == 0 {
		start = 1
	}
	if qtext.IsSpace(line[start]) {
		start++
	}
	end := s.linePos - 1

	size := min(end-start+1, maxCommandLine-1)
	token := string(line[start : start+size])

	partial := token
	if qtext.At(partial, 0) == '\\' || qtext.At(partial, 0) == '/' {
		partial = partial[1:]
		start++
	}
	if start > end {
		return
	}

	s.completionLen = len(partial)
	s.completionCommonLen = 0

	c := cmd.CompleteCount(partial)
	a := cmd.AliasCompleteCount(partial)
	v := cvar.CompleteCount(partial)

	if c+a+v > 1 {
		console.Printf("\n")

		if c != 0 {
			console.Printf("\x02" + "Commands:\n")
			tp := console.NewTable(true)
			for cmd := cmd.Commands; cmd != nil; cmd = cmd.Next {
				if qtext.CompareFoldN(partial, cmd.Name, uint(s.completionLen)) == 0 {
					tp.Add(cmd.Name)
					s.findCommonSubstring(cmd.Name)
				}
			}

			tp.Print()
		}

		if v != 0 {
			console.Printf("\x02" + "Variables:\n")
			tp := console.NewTable(true)
			for v := cvar.Vars; v != nil; v = v.Next {
				if qtext.CompareFoldN(partial, v.Name, uint(s.completionLen)) == 0 {
					tp.Add(v.Name)
					s.findCommonSubstring(v.Name)
				}
			}

			tp.Print()
		}

		if a != 0 {
			console.Printf("\x02" + "Aliases:\n")
			tp := console.NewTable(true)
			for alias := cmd.Aliases; alias != nil; alias = alias.Next {
				if qtext.CompareFoldN(partial, alias.Name, uint(s.completionLen)) == 0 {
					tp.Add(alias.Name)
					s.findCommonSubstring(alias.Name)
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
	} else if s.completionCommonLen != 0 {
		text = s.completionCommon[:s.completionCommonLen]
	} else {
		s.completeName()
		return
	}
	diffLen := len(text) - (end - start + 1)
	temp := qtext.Truncate(qtext.CString(line[end+1:]), maxCommandLine)
	s.editLinePut(end+1+diffLen, temp, maxCommandLine-(end+1+diffLen))
	for i := 0; start+i < maxCommandLine && i < len(text); i++ {
		line[start+i] = text[i]
	}
	s.linePos += diffLen
	line[min(s.linePos+len(temp), maxCommandLine-1)] = 0
	if start == 1 && s.linePos+len(temp) < maxCommandLine-1 {
		for i := s.linePos + len(temp); i > 0; i-- {
			line[i+1] = line[i]
		}
		line[1] = '/'
		s.linePos++
	}
	if c+a+v == 1 && line[s.linePos] == 0 && s.linePos < maxCommandLine-1 {
		line[s.linePos] = ' '
		s.linePos++
		line[s.linePos] = 0
	}
}

const disallowed = "\n\f\\/\" ;"

func removeColors(name string) string {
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

func (s *Screen) findBestNick(partial string) int {
	bestplayer, best := -1, -1

	for i := 0; i < protocol.MaxClients; i++ {
		if s.client.Game.Players[i].Name != "" {
			name := qtext.Truncate(s.client.Game.Players[i].Name, client.MaxScoreboardName)
			name = removeColors(name)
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

func (s *Screen) completeName() {
	line := &s.keyLines[s.editIndex]

	q := s.linePos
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

	best := s.findBestNick(partial)
	if best >= 0 {
		t := qtext.Truncate(s.client.Game.Players[best].Name, maxCommandLine)

		for i := 0; i < len(t); i++ {
			if (127 & t[i]) == ' ' {
				if k := len(t); k < maxCommandLine-2 {
					t = "\"" + t + "\""
				}
				break
			}
		}
		diff := len(t) - len(partial)

		tail := qtext.CString(line[q:])
		s.editLinePut(q+diff, tail, maxCommandLine-(q+diff))
		copy(line[p:], t)
		s.linePos += diff
		if line[s.linePos] == 0 && s.linePos < maxCommandLine-1 {
			line[s.linePos] = ' '
			s.linePos++
			line[s.linePos] = 0
		}
	}
}

//===================================================================

func (s *Screen) adjustConsoleHeight(delta int) {
	if s.client.Session.State != client.Active && s.client.Game.Intermission == 0 {
		return
	}
	height := int((consoleSize.Float()*float32(s.renderer.ConHeight) + float32(delta) + 5) / 10)
	height *= 10
	if delta < 0 && height < 30 {
		height = 30
	}
	if delta > 0 && height > int(s.renderer.ConHeight)-10 {
		height = int(s.renderer.ConHeight) - 10
	}
	consoleSize.SetFloat(float32(height) / float32(s.renderer.ConHeight))
}

// Interactive line editing and console scrollback
func (s *Screen) consoleKey(key int) {
	line := &s.keyLines[s.editIndex]
	lineLen := func() int { return len(qtext.CString(line[:])) }

	switch input.Key(key) {
	case input.KeyEnter:
		lf := true
		// backslash text are commands
		if line[1] == '/' && line[2] == '/' {
			lf = false
		} else if (input.Down(input.KeyCtrl) || input.Down(input.KeyShift)) && s.client.Session.State >= client.Connected {
			if input.Down(input.KeyCtrl) {
				cmd.AddText("say_team ")
			} else {
				cmd.AddText("say ")
			}
			cmd.AddText(qtext.CString(line[1:]))
		} else if line[1] == '\\' || line[1] == '/' {
			cmd.AddText(qtext.CString(line[2:])) // skip the ]/
		} else if chatMode.Float() != 1 && s.checkForCommand() {
			cmd.AddText(qtext.CString(line[1:])) // valid command
		} else if (s.client.Session.State >= client.Connected && chatMode.Float() == 2) || chatMode.Float() == 1 {
			if s.client.Session.State < client.Connected { // can happen if cl_chatmode is 1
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
		s.editIndex = (s.editIndex + 1) & 31
		s.historyIndex = s.editIndex
		s.keyLines[s.editIndex][0] = ']'
		s.keyLines[s.editIndex][1] = 0
		s.linePos = 1
		if s.client.Session.State == client.Disconnected {
			s.Update() // force an update, because the command
			// may take some time
		}
		return

	case input.KeyTab:
		// command completion
		if input.Down(input.KeyCtrl) {
			s.completeName()
		} else {
			s.completeCommand()
		}
		return

	case input.KeyBackspace:
		if s.linePos > 1 {
			copy(line[s.linePos-1:], line[s.linePos:])
			line[maxCommandLine-1] = 0
			s.linePos--
		}
		return

	case input.KeyDel:
		if s.linePos < lineLen() {
			copy(line[s.linePos:], line[s.linePos+1:])
			line[maxCommandLine-1] = 0
		}
		return

	case input.KeyRightArrow:
		if input.Down(input.KeyCtrl) {
			// word right
			i := lineLen()
			for s.linePos < i && line[s.linePos] != ' ' {
				s.linePos++
			}
			for s.linePos < i && line[s.linePos] == ' ' {
				s.linePos++
			}
			return
		}
		if s.linePos < lineLen() {
			s.linePos++
		}
		return

	case input.KeyLeftArrow:
		if input.Down(input.KeyCtrl) {
			// word left
			for s.linePos > 1 && line[s.linePos-1] == ' ' {
				s.linePos--
			}
			for s.linePos > 1 && line[s.linePos-1] != ' ' {
				s.linePos--
			}
			return
		}
		if s.linePos > 1 {
			s.linePos--
		}
		return

	case input.KeyUpArrow:
		if input.Down(input.KeyCtrl) {
			s.adjustConsoleHeight(-10)
			return
		}
		for {
			s.historyIndex = (s.historyIndex - 1) & 31
			if !(s.historyIndex != s.editIndex && s.keyLines[s.historyIndex][1] == 0) {
				break
			}
		}
		if s.historyIndex == s.editIndex {
			s.historyIndex = (s.editIndex + 1) & 31
		}
		s.keyLines[s.editIndex] = s.keyLines[s.historyIndex]
		s.linePos = lineLen()
		return

	case input.KeyDownArrow:
		if input.Down(input.KeyCtrl) {
			s.adjustConsoleHeight(10)
			return
		}
		if s.historyIndex == s.editIndex {
			return
		}
		for {
			s.historyIndex = (s.historyIndex + 1) & 31
			if !(s.historyIndex != s.editIndex && s.keyLines[s.historyIndex][1] == 0) {
				break
			}
		}

		if s.historyIndex == s.editIndex {
			line[0] = ']'
			line[1] = 0
			s.linePos = 1
		} else {
			s.keyLines[s.editIndex] = s.keyLines[s.historyIndex]
			s.linePos = lineLen()
		}
		return

	case input.KeyPgUp, input.KeyWheelUp:
		if input.Down(input.KeyCtrl) && input.Key(key) == input.KeyPgUp {
			console.ScrollUp(uint32((int(s.consoleLines) - 40) >> 3))
		} else {
			console.ScrollUp(2)
		}
		return

	case input.KeyWheelDown, input.KeyPgDn:
		if input.Down(input.KeyCtrl) && input.Key(key) == input.KeyPgDn {
			console.ScrollDown(uint32((int(s.consoleLines) - 40) >> 3))
		} else {
			console.ScrollDown(2)
		}
		return

	case input.KeyHome:
		if input.Down(input.KeyCtrl) {
			console.Home()
		} else {
			s.linePos = 1
		}
		return

	case input.KeyEnd:
		if input.Down(input.KeyCtrl) {
			console.End()
		} else {
			s.linePos = lineLen()
		}
		return
	}
	if ((key == 'V' || key == 'v') && input.Down(input.KeyCtrl)) || input.Key(key) == input.KeyPaste {
		if clipText := s.renderer.ClipboardText(); clipText != "" {
			length := len(clipText)
			if length+lineLen() > maxCommandLine-1 {
				length = maxCommandLine - 1 - lineLen()
			}
			if length > 0 { // insert the string
				tail := qtext.CString(line[s.linePos:])
				copy(line[s.linePos:], clipText[:length])
				s.editLinePut(s.linePos+length, tail, maxCommandLine-(s.linePos+length))
				s.linePos += length
			}
		}
		return
	}

	if key == 'u' && input.Down(input.KeyCtrl) {
		if s.linePos > 1 {
			tail := qtext.CString(line[s.linePos:])
			s.editLinePut(1, tail, maxCommandLine-1)
			s.linePos = 1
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
	if i >= maxCommandLine-1 {
		return
	}

	// This also moves the ending \0
	copy(line[s.linePos+1:], line[s.linePos:i+1])
	line[s.linePos] = byte(key)
	s.linePos++
}

//============================================================================

func (s *Screen) messageKey(key int) {
	chatLen := func() int { return len(qtext.CString(s.chatBuffer[:])) }

	switch input.Key(key) {
	case input.KeyEnter:
		if s.chatBuffer[0] != 0 {
			if s.chatTeam {
				cmd.AddText("say_team \"")
			} else {
				cmd.AddText("say \"")
			}
			cmd.AddText(qtext.CString(s.chatBuffer[:]))
			cmd.AddText("\"\n")
		}
		input.KeyDest = input.DestGame
		s.chatPos = 0
		s.chatBuffer[0] = 0
		return

	case input.KeyEscape:
		input.KeyDest = input.DestGame
		s.chatBuffer[0] = 0
		s.chatPos = 0
		return

	case input.KeyHome:
		s.chatPos = 0
		return

	case input.KeyEnd:
		s.chatPos = chatLen()
		return

	case input.KeyLeftArrow:
		if s.chatPos > 0 {
			s.chatPos--
		}
		return

	case input.KeyRightArrow:
		if s.chatPos < chatLen() {
			s.chatPos++
		}
		return

	case input.KeyBackspace:
		if s.chatPos > 0 {
			copy(s.chatBuffer[s.chatPos-1:], s.chatBuffer[s.chatPos:])
			s.chatBuffer[maxCommandLine-1] = 0
			s.chatPos--
		}
		return

	case input.KeyDel:
		if s.chatBuffer[s.chatPos] != 0 {
			copy(s.chatBuffer[s.chatPos:], s.chatBuffer[s.chatPos+1:])
			s.chatBuffer[maxCommandLine-1] = 0
		}
		return
	}

	// pastes into the console line, as the C code does
	if (key == 'V' || key == 'v') && input.Down(input.KeyCtrl) {
		if clipText := s.renderer.ClipboardText(); clipText != "" {
			line := &s.keyLines[s.editIndex]
			lineLen := len(qtext.CString(line[:]))
			length := len(clipText)
			if length+lineLen > maxCommandLine-1 {
				length = maxCommandLine - 1 - lineLen
			}
			if length > 0 { // insert the string
				tail := qtext.CString(line[s.linePos:])
				copy(line[s.linePos:], clipText[:length])
				s.editLinePut(s.linePos+length, tail, maxCommandLine-(s.linePos+length))
				s.linePos += length
			}
		}
		return
	}

	if key < 32 || key > 127 {
		return // non printable
	}

	length := chatLen()

	if length >= maxCommandLine-1 {
		return // all full
	}

	// This also moves the ending \0
	copy(s.chatBuffer[s.chatPos+1:], s.chatBuffer[s.chatPos:length+1])
	s.chatBuffer[s.chatPos] = byte(key)
	s.chatPos++
}

func (s *Screen) clearTyping() {
	s.keyLines[s.editIndex][1] = 0 // clear any typing
	s.linePos = 1
}
