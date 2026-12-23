// Copyright (C) 1996-2003 Id Software, Inc., A Nourai
// Copyright (C) 2005-2007, 2009-2011 Mark Olsen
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
	"fmt"
	"strings"
	"unsafe"

	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

var notifyLines = cvar.Var{Name: "con_notifylines", Default: "9"}
var notifyTime = cvar.Var{Name: "con_notifytime", Default: "120"}
var parseColors = cvar.Var{Name: "con_parsecolors", Default: "1", OnChange: parseColorsChanged}

const maxCommandLine = 256

const chatCursorSpeed float32 = 4

// RegisterConsole registers the variables and the commands of the console.
func RegisterConsole() {
	cvar.SetGroup(cvar.GroupConsole)
	cvar.Register(&notifyLines)
	cvar.Register(&notifyTime)
	cvar.Register(&parseColors)
	cvar.ResetGroup()
	console.ParseColors = parseColors.Float() != 0

	cmd.AddCommand("clear", console.Clear)
}

func parseColorsChanged(cvar *cvar.Var, value string) bool {
	cvar.SetFloatRaw(float32(qtext.Atof(value)))
	console.ParseColors = cvar.Float() != 0
	console.Relayout()
	return false
}

func (s *Screen) needConsoleBackground() bool {
	return s.client.Session.State < client.Active && s.client.Game.Intermission == 0
}

// HideConsole takes the console off the screen without the slide.
func (s *Screen) HideConsole() {
	s.consoleLines = 0
	s.consoleCurrent = 0
}

// ToggleConsole is the toggleconsole command: keys go to the console, or
// back to the game when they went to the console already.
func (s *Screen) ToggleConsole() {
	s.clearTyping()

	if input.KeyDest == input.DestConsole {
		if !s.needConsoleBackground() {
			input.KeyDest = input.DestGame
			s.renderer.SetMouseGrab(1)
		}
	} else {
		input.KeyDest = input.DestConsole
		s.renderer.SetMouseGrab(0)
	}

	if client.ClearNotify.Float() != 0 {
		console.ClearNotify()
	}
}

func (s *Screen) setUpConsole() {
	console.Resize(s.renderer.ConWidth)

	// decide on the height of the console
	if s.needConsoleBackground() {
		s.consoleLines = float32(s.renderer.ConHeight) // full screen
		s.consoleCurrent = s.consoleLines
	} else if input.KeyDest == input.DestConsole {
		s.consoleLines = float32(s.renderer.ConHeight) * consoleSize.Float()
		s.consoleLines = qtext.Bound(float32(30), s.consoleLines, float32(s.renderer.ConHeight))
	} else {
		s.consoleLines = 0 // none visible
	}

	if s.consoleLines < s.consoleCurrent {
		s.consoleCurrent = float32(float64(s.consoleCurrent) - float64(consoleSpeed.Float())*s.client.Session.TrueFrameTime*float64(s.renderer.ConHeight)/320)
		s.consoleCurrent = max(s.consoleCurrent, s.consoleLines)
	} else if s.consoleLines > s.consoleCurrent {
		s.consoleCurrent = float32(float64(s.consoleCurrent) + float64(consoleSpeed.Float())*s.client.Session.TrueFrameTime*float64(s.renderer.ConHeight)/320)
		s.consoleCurrent = min(s.consoleCurrent, s.consoleLines)
	}

	if s.clearConsole < s.renderer.NumPages {
		s.clearConsole++
		s.hud.Invalidate()
	} else {
		s.clearConsole++
		if s.clearNotify < s.renderer.NumPages {
			s.clearNotify++
		} else {
			s.clearNotify++
			s.clearNotifyLines = 0
		}
	}
}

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

func (s *Screen) drawConsole() {
	if s.consoleCurrent != 0 {
		s.drawConsoleLines(int(s.consoleCurrent))
		s.clearConsole = 0

		if s.client.Session.Download != nil {
			s.drawDownload(uint(s.consoleCurrent))
		}
	} else {
		if input.KeyDest == input.DestGame || input.KeyDest == input.DestMessage {
			lines := uint(s.drawNotify()) // only draw notify in game

			if input.KeyDest == input.DestMessage {
				s.drawMessageMode(lines * 8)
				lines++
			}

			if lines != 0 {
				s.clearNotify = 0

				if lines > s.clearNotifyLines {
					s.clearNotifyLines = lines
				}
			}
		}
	}
}

func (s *Screen) drawConsoleLines(pixellines int) {
	s.renderer.DrawConsoleBackground(pixellines, s.needConsoleBackground())

	s.drawTextLines(uint32(pixellines+2)%8, uint32(pixellines-22)/8, console.Display)

	if s.linePos != 0 && uint32(s.linePos-1) < console.EditPos {
		console.EditPos = uint32(s.linePos - 1)
	} else if uint32(s.linePos) >= console.EditPos+console.TextColumns {
		console.EditPos = uint32(s.linePos) - console.TextColumns + 1
	}

	edit := qtext.CString(s.keyLines[s.editIndex][console.EditPos:])
	linelength := uint32(len(edit))
	if linelength > console.TextColumns {
		linelength = console.TextColumns
	}
	if linelength > 2048-1 {
		linelength = 2048 - 1
	}
	tmpline := make([]byte, linelength+1)
	copy(tmpline, edit)

	if int(sys.Seconds()*float64(s.cursorSpeed))&1 != 0 {
		pos := uint32(s.linePos) - console.EditPos
		if tmpline[pos] == 0 {
			linelength++
		}
		tmpline[pos] = 11
	}

	s.renderer.DrawStringLen(8, pixellines-22, string(tmpline[:linelength]), int(linelength))
}

func (s *Screen) drawTextLines(y uint32, maxlinestodraw uint32, lastlinetodraw uint32) {
	if console.First == (console.Last+1)%console.MaxLines {
		return
	}

	if maxlinestodraw == 0 {
		return
	}

	if parseColors.Float() == 0 {
		s.renderer.BeginText()
	}

	y += maxlinestodraw * 8

	j := lastlinetodraw
	if console.First > lastlinetodraw {
		j += console.MaxLines
	}

	var i uint32
	if console.First+maxlinestodraw-1 <= j {
		i = j - maxlinestodraw + 1
	} else {
		i = console.First
		maxlinestodraw = j - console.First + 1
	}

	i %= console.MaxLines

	y -= maxlinestodraw * 8

	for i != (console.Last+1)%console.MaxLines && maxlinestodraw != 0 {
		if maxlinestodraw == 1 && i != console.Last {
			s.renderer.DrawString(8, int(y), console.ScrollMarker)
			break
		}

		nextline := (i + 1) % console.MaxLines

		linelength := console.LineLength(console.Lines[i])
		if nextline != (console.Last+1)%console.MaxLines {
			if console.Lines[nextline] < console.Lines[i] {
				j = console.Size - console.Lines[i] + console.Lines[nextline]
			} else {
				j = console.Lines[nextline] - console.Lines[i]
			}

			if j < linelength {
				linelength = j
			}
		}

		if console.Lines[i]+linelength > console.Size {
			if console.Stitch != nil {
				if parseColors.Float() != 0 {
					s.renderer.DrawColoredStringLen(8, int(y), console.Stitched(), 0, int(linelength), console.LineColours[i])
				} else {
					s.renderer.DrawStringLen(8, int(y), console.Stitched(), int(linelength))
				}
			}
		} else {
			// read-only view, the draw functions keep nothing of it
			line := unsafe.String(&console.Buf[console.Lines[i]], linelength)
			if parseColors.Float() != 0 {
				s.renderer.DrawColoredStringLen(8, int(y), line, 0, int(linelength), console.LineColours[i])
			} else {
				s.renderer.DrawStringLen(8, int(y), line, int(linelength))
			}
		}

		y += 8
		i = nextline
		maxlinestodraw--
	}

	if parseColors.Float() == 0 {
		s.renderer.EndText()
	}
}

func (s *Screen) drawNotify() uint32 {
	now := sys.Micros()

	notifytime := uint64(float64(notifyTime.Float()) * 1000000)
	maxnotifylines := uint32(notifyLines.Float())
	if maxnotifylines > console.MaxNotifyLines {
		maxnotifylines = console.MaxNotifyLines
	}

	i := (console.NotifyStart + (console.MaxNotifyLines - maxnotifylines)) % console.MaxNotifyLines
	// time zero is a cleared line, not one printed when the clock started
	for maxnotifylines != 0 && (console.NotifyTimes[i] == 0 || console.NotifyTimes[i]+notifytime < now) {
		i++
		i %= console.MaxNotifyLines
		maxnotifylines--
	}

	s.drawTextLines(0, maxnotifylines, console.Last)

	return maxnotifylines
}

func (s *Screen) drawDownload(vislines uint) {
	var dlbar []byte
	var dotlength, barlength int

	linewidth := int(s.renderer.ConWidth>>3) - 2

	// draw the download bar
	// figure out width
	text := s.client.Session.DownloadName
	if slash := strings.LastIndexByte(text, '/'); slash >= 0 {
		text = text[slash+1:]
	}

	x := linewidth - ((linewidth * 7) / 40)
	i := linewidth / 3

	if x-i < 20 {
		return
	}

	textlength := len(text)

	if len(text) > i {
		barlength = x - i - 20
		dotlength = 3
		textlength = i
	} else {
		barlength = x - len(text) - 17
		dotlength = 0
	}

	if textlength+dotlength+2+1+barlength+1+14+1 > 1024 {
		return
	}

	dlbar = append(dlbar, text[:textlength]...)
	if dotlength != 0 {
		dlbar = append(dlbar, "..."...)
	}

	dlbar = append(dlbar, ": \x80"...)

	// where's the dot go?
	n := barlength * s.client.Session.DownloadPercent / 100

	for j := 0; j < barlength; j++ {
		if j == n {
			dlbar = append(dlbar, '\x83')
		} else {
			dlbar = append(dlbar, '\x81')
		}
	}
	dlbar = append(dlbar, '\x82')

	if s.client.Session.Extensions&protocol.FTEXChunkedDownloads != 0 {
		dlbar = append(dlbar, fmt.Sprintf(" %4d KB/s", s.client.Session.DownloadRate)...)
	} else {
		dlbar = append(dlbar, fmt.Sprintf(" %02d%%\x87", s.client.Session.DownloadPercent)...)
	}

	// draw it
	s.renderer.DrawString(8, int(vislines)-22+8, string(dlbar))
}

func (s *Screen) drawMessageMode(y uint) {
	var skip int

	s.clearNotify = 0

	if s.chatTeam {
		s.renderer.DrawString(8, int(y), "say_team:")
		skip = 11
	} else {
		s.renderer.DrawString(8, int(y), "say:")
		skip = 5
	}

	temp := []byte(qtext.CString(s.chatBuffer[:]))

	// add the cursor frame
	if int(sys.CurTime*float64(chatCursorSpeed))&1 != 0 {
		if s.chatPos == len(temp) {
			temp = append(temp, 0)
		}
		temp[s.chatPos] = 11
	}
	text := string(temp)

	// prestep if horizontally scrolling
	if s.chatPos+skip >= int(s.renderer.ConWidth>>3) {
		text = text[min(1+s.chatPos+skip-int(s.renderer.ConWidth>>3), len(text)):]
	}

	length := len(text)
	if length+skip > int(s.renderer.ConWidth>>3) {
		length = int(s.renderer.ConWidth>>3) - skip
	}

	if length > 0 {
		s.renderer.DrawStringLen(skip<<3, int(y), text, length)
	}
}
