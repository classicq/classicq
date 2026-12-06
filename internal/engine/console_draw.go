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

var con_notifylines = cvar.Cvar_t{Name: "con_notifylines", String: "9"}
var con_notifytime = cvar.Cvar_t{Name: "con_notifytime", String: "120"}
var con_parsecolors = cvar.Cvar_t{Name: "con_parsecolors", String: "1"}

// The callback reads con_parsecolors through Con_Relayout, which Go rejects
// as an initialization cycle in the literal above.
func init() {
	con_parsecolors.OnChange = con_parsecolors_callback
}

var con_cursorspeed = float32(4)

const MAXCMDLINE = 256

func Con_CvarInit() {
	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_CONSOLE)
	cvar.Cvar_Register(&con_notifylines)
	cvar.Cvar_Register(&con_notifytime)
	cvar.Cvar_Register(&con_parsecolors)
	cvar.Cvar_ResetCurrentGroup()
	console.Con_parsecolors = con_parsecolors.Value != 0

	cmd.Cmd_AddCommand("clear", console.Con_Clear)
}

func con_parsecolors_callback(cvar *cvar.Cvar_t, value string) bool {
	cvar.Value = float32(qtext.Atof(value))
	console.Con_parsecolors = cvar.Value != 0
	console.Con_Relayout()
	return false
}

func Con_DrawTextLines(y uint32, maxlinestodraw uint32, lastlinetodraw uint32) {
	if console.Firstline == (console.Lastline+1)%console.Maxlines {
		return
	}

	if maxlinestodraw == 0 {
		return
	}

	if con_parsecolors.Value == 0 {
		Draw_BeginTextRendering()
	}

	y += maxlinestodraw * 8

	j := lastlinetodraw
	if console.Firstline > lastlinetodraw {
		j += console.Maxlines
	}

	var i uint32
	if console.Firstline+maxlinestodraw-1 <= j {
		i = j - maxlinestodraw + 1
	} else {
		i = console.Firstline
		maxlinestodraw = j - console.Firstline + 1
	}

	i %= console.Maxlines

	y -= maxlinestodraw * 8

	for i != (console.Lastline+1)%console.Maxlines && maxlinestodraw != 0 {
		if maxlinestodraw == 1 && i != console.Lastline {
			Draw_String(8, int(y), console.Scrollupmarker)
			break
		}

		nextline := (i + 1) % console.Maxlines

		linelength := console.Con_BufferStringLength(console.Lines[i])
		if nextline != (console.Lastline+1)%console.Maxlines {
			if console.Lines[nextline] < console.Lines[i] {
				j = console.Consize - console.Lines[i] + console.Lines[nextline]
			} else {
				j = console.Lines[nextline] - console.Lines[i]
			}

			if j < linelength {
				linelength = j
			}
		}

		if console.Lines[i]+linelength > console.Consize {
			if console.Stitchbuffer != nil {
				if con_parsecolors.Value != 0 {
					Draw_ColoredString_Length(8, int(y), console.ConStitched(), 0, int(linelength), console.Linestartcolours[i])
				} else {
					Draw_String_Length(8, int(y), console.ConStitched(), int(linelength))
				}
			}
		} else {
			// read-only view, the draw functions keep nothing of it
			line := unsafe.String(&console.Conbuf[console.Lines[i]], linelength)
			if con_parsecolors.Value != 0 {
				Draw_ColoredString_Length(8, int(y), line, 0, int(linelength), console.Linestartcolours[i])
			} else {
				Draw_String_Length(8, int(y), line, int(linelength))
			}
		}

		y += 8
		i = nextline
		maxlinestodraw--
	}

	if con_parsecolors.Value == 0 {
		Draw_EndTextRendering()
	}
}

func Con_DrawConsole(pixellines int) {
	Draw_ConsoleBackground(pixellines)

	Con_DrawTextLines(uint32(pixellines+2)%8, uint32(pixellines-22)/8, console.Displayline)

	if key_linepos != 0 && uint32(key_linepos-1) < console.Editlinepos {
		console.Editlinepos = uint32(key_linepos - 1)
	} else if uint32(key_linepos) >= console.Editlinepos+console.Textcolumns {
		console.Editlinepos = uint32(key_linepos) - console.Textcolumns + 1
	}

	edit := qtext.Cstr(key_lines[edit_line][console.Editlinepos:])
	linelength := uint32(len(edit))
	if linelength > console.Textcolumns {
		linelength = console.Textcolumns
	}
	if linelength > 2048-1 {
		linelength = 2048 - 1
	}
	tmpline := make([]byte, linelength+1)
	copy(tmpline, edit)

	if int(sys.Sys_DoubleTime()*float64(con_cursorspeed))&1 != 0 {
		pos := uint32(key_linepos) - console.Editlinepos
		if tmpline[pos] == 0 {
			linelength++
		}
		tmpline[pos] = 11
	}

	Draw_String_Length(8, pixellines-22, string(tmpline[:linelength]), int(linelength))
}

func Con_DrawNotify() uint32 {
	now := sys.Sys_IntTime()

	notifytime := uint64(float64(con_notifytime.Value) * 1000000)
	maxnotifylines := uint32(con_notifylines.Value)
	if maxnotifylines > console.MAXNOTIFYLINES {
		maxnotifylines = console.MAXNOTIFYLINES
	}

	i := (console.Notifystart + (console.MAXNOTIFYLINES - maxnotifylines)) % console.MAXNOTIFYLINES
	for maxnotifylines != 0 && console.Notifytimes[i]+notifytime < now {
		i++
		i %= console.MAXNOTIFYLINES
		maxnotifylines--
	}

	Con_DrawTextLines(0, maxnotifylines, console.Lastline)

	return maxnotifylines
}
