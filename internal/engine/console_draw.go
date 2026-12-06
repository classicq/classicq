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

	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// console.c: the cvars, the drawing and the edit line; the line store is in
// console.go

var con_notifylines = cvar_t{name: "con_notifylines", string: "9"}
var con_notifytime = cvar_t{name: "con_notifytime", string: "120"}
var con_parsecolors = cvar_t{name: "con_parsecolors", string: "1"}

// The callback reads con_parsecolors through Con_Relayout, which Go rejects
// as an initialization cycle in the literal above.
func init() {
	con_parsecolors.OnChange = con_parsecolors_callback
}

var con_cursorspeed = float32(4)

const MAXCMDLINE = 256

func Con_CvarInit() {
	Cvar_SetCurrentGroup(CVAR_GROUP_CONSOLE)
	Cvar_Register(&con_notifylines)
	Cvar_Register(&con_notifytime)
	Cvar_Register(&con_parsecolors)
	Cvar_ResetCurrentGroup()
	Con_parsecolors = con_parsecolors.value != 0

	Cmd_AddCommand("clear", Con_Clear)
}

func con_parsecolors_callback(cvar *cvar_t, value string) bool {
	cvar.value = float32(qtext.Atof(value))
	Con_parsecolors = cvar.value != 0
	Con_Relayout()
	return false
}

func Con_DrawTextLines(y uint32, maxlinestodraw uint32, lastlinetodraw uint32) {
	if Firstline == (Lastline+1)%Maxlines {
		return
	}

	if maxlinestodraw == 0 {
		return
	}

	if con_parsecolors.value == 0 {
		Draw_BeginTextRendering()
	}

	y += maxlinestodraw * 8

	j := lastlinetodraw
	if Firstline > lastlinetodraw {
		j += Maxlines
	}

	var i uint32
	if Firstline+maxlinestodraw-1 <= j {
		i = j - maxlinestodraw + 1
	} else {
		i = Firstline
		maxlinestodraw = j - Firstline + 1
	}

	i %= Maxlines

	y -= maxlinestodraw * 8

	for i != (Lastline+1)%Maxlines && maxlinestodraw != 0 {
		if maxlinestodraw == 1 && i != Lastline {
			Draw_String(8, int(y), Scrollupmarker)
			break
		}

		nextline := (i + 1) % Maxlines

		linelength := Con_BufferStringLength(Lines[i])
		if nextline != (Lastline+1)%Maxlines {
			if Lines[nextline] < Lines[i] {
				j = Consize - Lines[i] + Lines[nextline]
			} else {
				j = Lines[nextline] - Lines[i]
			}

			if j < linelength {
				linelength = j
			}
		}

		if Lines[i]+linelength > Consize {
			if Stitchbuffer != nil {
				if con_parsecolors.value != 0 {
					Draw_ColoredString_Length(8, int(y), ConStitched(), 0, int(linelength), Linestartcolours[i])
				} else {
					Draw_String_Length(8, int(y), ConStitched(), int(linelength))
				}
			}
		} else {
			// read-only view, the draw functions keep nothing of it
			line := unsafe.String(&Conbuf[Lines[i]], linelength)
			if con_parsecolors.value != 0 {
				Draw_ColoredString_Length(8, int(y), line, 0, int(linelength), Linestartcolours[i])
			} else {
				Draw_String_Length(8, int(y), line, int(linelength))
			}
		}

		y += 8
		i = nextline
		maxlinestodraw--
	}

	if con_parsecolors.value == 0 {
		Draw_EndTextRendering()
	}
}

func Con_DrawConsole(pixellines int) {
	Draw_ConsoleBackground(pixellines)

	Con_DrawTextLines(uint32(pixellines+2)%8, uint32(pixellines-22)/8, Displayline)

	if key_linepos != 0 && uint32(key_linepos-1) < Editlinepos {
		Editlinepos = uint32(key_linepos - 1)
	} else if uint32(key_linepos) >= Editlinepos+Textcolumns {
		Editlinepos = uint32(key_linepos) - Textcolumns + 1
	}

	edit := qtext.Cstr(key_lines[edit_line][Editlinepos:])
	linelength := uint32(len(edit))
	if linelength > Textcolumns {
		linelength = Textcolumns
	}
	if linelength > 2048-1 {
		linelength = 2048 - 1
	}
	tmpline := make([]byte, linelength+1)
	copy(tmpline, edit)

	if int(sys.Sys_DoubleTime()*float64(con_cursorspeed))&1 != 0 {
		pos := uint32(key_linepos) - Editlinepos
		if tmpline[pos] == 0 {
			linelength++
		}
		tmpline[pos] = 11
	}

	Draw_String_Length(8, pixellines-22, string(tmpline[:linelength]), int(linelength))
}

func Con_DrawNotify() uint32 {
	now := sys.Sys_IntTime()

	notifytime := uint64(float64(con_notifytime.value) * 1000000)
	maxnotifylines := uint32(con_notifylines.value)
	if maxnotifylines > MAXNOTIFYLINES {
		maxnotifylines = MAXNOTIFYLINES
	}

	i := (Notifystart + (MAXNOTIFYLINES - maxnotifylines)) % MAXNOTIFYLINES
	for maxnotifylines != 0 && Notifytimes[i]+notifytime < now {
		i++
		i %= MAXNOTIFYLINES
		maxnotifylines--
	}

	Con_DrawTextLines(0, maxnotifylines, Lastline)

	return maxnotifylines
}
