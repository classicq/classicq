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
	if firstline == (lastline+1)%maxlines {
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
	if firstline > lastlinetodraw {
		j += maxlines
	}

	var i uint32
	if firstline+maxlinestodraw-1 <= j {
		i = j - maxlinestodraw + 1
	} else {
		i = firstline
		maxlinestodraw = j - firstline + 1
	}

	i %= maxlines

	y -= maxlinestodraw * 8

	for i != (lastline+1)%maxlines && maxlinestodraw != 0 {
		if maxlinestodraw == 1 && i != lastline {
			Draw_String(8, int(y), scrollupmarker)
			break
		}

		nextline := (i + 1) % maxlines

		linelength := Con_BufferStringLength(lines[i])
		if nextline != (lastline+1)%maxlines {
			if lines[nextline] < lines[i] {
				j = consize - lines[i] + lines[nextline]
			} else {
				j = lines[nextline] - lines[i]
			}

			if j < linelength {
				linelength = j
			}
		}

		if lines[i]+linelength > consize {
			if stitchbuffer != nil {
				if con_parsecolors.value != 0 {
					Draw_ColoredString_Length(8, int(y), conStitched(), 0, int(linelength), linestartcolours[i])
				} else {
					Draw_String_Length(8, int(y), conStitched(), int(linelength))
				}
			}
		} else {
			// read-only view, the draw functions keep nothing of it
			line := unsafe.String(&conbuf[lines[i]], linelength)
			if con_parsecolors.value != 0 {
				Draw_ColoredString_Length(8, int(y), line, 0, int(linelength), linestartcolours[i])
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

	Con_DrawTextLines(uint32(pixellines+2)%8, uint32(pixellines-22)/8, displayline)

	if key_linepos != 0 && uint32(key_linepos-1) < editlinepos {
		editlinepos = uint32(key_linepos - 1)
	} else if uint32(key_linepos) >= editlinepos+textcolumns {
		editlinepos = uint32(key_linepos) - textcolumns + 1
	}

	edit := qtext.Cstr(key_lines[edit_line][editlinepos:])
	linelength := uint32(len(edit))
	if linelength > textcolumns {
		linelength = textcolumns
	}
	if linelength > 2048-1 {
		linelength = 2048 - 1
	}
	tmpline := make([]byte, linelength+1)
	copy(tmpline, edit)

	if int(sys.Sys_DoubleTime()*float64(con_cursorspeed))&1 != 0 {
		pos := uint32(key_linepos) - editlinepos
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

	i := (notifystart + (MAXNOTIFYLINES - maxnotifylines)) % MAXNOTIFYLINES
	for maxnotifylines != 0 && notifytimes[i]+notifytime < now {
		i++
		i %= MAXNOTIFYLINES
		maxnotifylines--
	}

	Con_DrawTextLines(0, maxnotifylines, lastline)

	return maxnotifylines
}
