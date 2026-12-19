// Copyright (C) 2010-2013 Mark Olsen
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
	"unsafe"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// console.c: the cvars, the drawing and the edit line; the line store is in
// console.go

var con_notifylines = cvar.Var{Name: "con_notifylines", Default: "9"}
var con_notifytime = cvar.Var{Name: "con_notifytime", Default: "120"}
var con_parsecolors = cvar.Var{Name: "con_parsecolors", Default: "1"}

// The callback reads con_parsecolors through Con_Relayout, which Go rejects
// as an initialization cycle in the literal above.
func init() {
	con_parsecolors.OnChange = con_parsecolors_callback
}

var con_cursorspeed = float32(4)

const MAXCMDLINE = 256

func Con_CvarInit() {
	cvar.SetGroup(cvar.GroupConsole)
	cvar.Register(&con_notifylines)
	cvar.Register(&con_notifytime)
	cvar.Register(&con_parsecolors)
	cvar.ResetGroup()
	console.ParseColors = con_parsecolors.Float() != 0

	cmd.AddCommand("clear", console.Clear)
}

func con_parsecolors_callback(cvar *cvar.Var, value string) bool {
	cvar.SetFloatRaw(float32(qtext.Atof(value)))
	console.ParseColors = cvar.Float() != 0
	console.Relayout()
	return false
}

func Con_DrawTextLines(y uint32, maxlinestodraw uint32, lastlinetodraw uint32) {
	if console.First == (console.Last+1)%console.MaxLines {
		return
	}

	if maxlinestodraw == 0 {
		return
	}

	if con_parsecolors.Float() == 0 {
		renderer.Draw_BeginTextRendering()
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
			renderer.Draw_String(8, int(y), console.ScrollMarker)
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
				if con_parsecolors.Float() != 0 {
					renderer.Draw_ColoredString_Length(8, int(y), console.Stitched(), 0, int(linelength), console.LineColours[i])
				} else {
					renderer.Draw_String_Length(8, int(y), console.Stitched(), int(linelength))
				}
			}
		} else {
			// read-only view, the draw functions keep nothing of it
			line := unsafe.String(&console.Buf[console.Lines[i]], linelength)
			if con_parsecolors.Float() != 0 {
				renderer.Draw_ColoredString_Length(8, int(y), line, 0, int(linelength), console.LineColours[i])
			} else {
				renderer.Draw_String_Length(8, int(y), line, int(linelength))
			}
		}

		y += 8
		i = nextline
		maxlinestodraw--
	}

	if con_parsecolors.Float() == 0 {
		renderer.Draw_EndTextRendering()
	}
}

func Con_DrawConsole(pixellines int) {
	renderer.Draw_ConsoleBackground(pixellines, SCR_NEED_CONSOLE_BACKGROUND())

	Con_DrawTextLines(uint32(pixellines+2)%8, uint32(pixellines-22)/8, console.Display)

	if key_linepos != 0 && uint32(key_linepos-1) < console.EditPos {
		console.EditPos = uint32(key_linepos - 1)
	} else if uint32(key_linepos) >= console.EditPos+console.TextColumns {
		console.EditPos = uint32(key_linepos) - console.TextColumns + 1
	}

	edit := qtext.CString(key_lines[edit_line][console.EditPos:])
	linelength := uint32(len(edit))
	if linelength > console.TextColumns {
		linelength = console.TextColumns
	}
	if linelength > 2048-1 {
		linelength = 2048 - 1
	}
	tmpline := make([]byte, linelength+1)
	copy(tmpline, edit)

	if int(sys.Seconds()*float64(con_cursorspeed))&1 != 0 {
		pos := uint32(key_linepos) - console.EditPos
		if tmpline[pos] == 0 {
			linelength++
		}
		tmpline[pos] = 11
	}

	renderer.Draw_String_Length(8, pixellines-22, string(tmpline[:linelength]), int(linelength))
}

func Con_DrawNotify() uint32 {
	now := sys.Micros()

	notifytime := uint64(float64(con_notifytime.Float()) * 1000000)
	maxnotifylines := uint32(con_notifylines.Float())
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

	Con_DrawTextLines(0, maxnotifylines, console.Last)

	return maxnotifylines
}
