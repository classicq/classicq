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

// The program arguments, common.c

const MAX_NUM_ARGVS = 50

var largv [MAX_NUM_ARGVS + 1]string

var (
	com_argc int
	com_argv []string
)

// Adds the given string at the end of the current argument list
func COM_AddParm(parm string) {
	if com_argc >= MAX_NUM_ARGVS {
		return
	}
	largv[com_argc] = parm
	com_argc++
}

// Returns the position (1 to argc-1) in the program's argument list
// where the given parameter appears, or 0 if not present
func COM_CheckParm(parm string) int {
	for i := 1; i < com_argc; i++ {
		if parm == com_argv[i] {
			return i
		}
	}
	return 0
}

func COM_Argc() int {
	return com_argc
}

func COM_Argv(arg int) string {
	if arg < 0 || arg >= com_argc {
		return ""
	}
	return com_argv[arg]
}

func COM_ClearArgv(arg int) {
	if arg < 0 || arg >= com_argc {
		return
	}
	com_argv[arg] = ""
}

func COM_InitArgv(argv []string) {
	for com_argc = 0; com_argc < MAX_NUM_ARGVS && com_argc < len(argv); com_argc++ {
		largv[com_argc] = argv[com_argc]
	}
	largv[com_argc] = ""
	com_argv = largv[:]
}
