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
	Com_argc int
	Com_argv []string
)

// Adds the given string at the end of the current argument list
func COM_AddParm(parm string) {
	if Com_argc >= MAX_NUM_ARGVS {
		return
	}
	largv[Com_argc] = parm
	Com_argc++
}

// Returns the position (1 to argc-1) in the program's argument list
// where the given parameter appears, or 0 if not present
func COM_CheckParm(parm string) int {
	for i := 1; i < Com_argc; i++ {
		if parm == Com_argv[i] {
			return i
		}
	}
	return 0
}

func COM_Argc() int {
	return Com_argc
}

func COM_Argv(arg int) string {
	if arg < 0 || arg >= Com_argc {
		return ""
	}
	return Com_argv[arg]
}

func COM_ClearArgv(arg int) {
	if arg < 0 || arg >= Com_argc {
		return
	}
	Com_argv[arg] = ""
}

func COM_InitArgv(argv []string) {
	for Com_argc = 0; Com_argc < MAX_NUM_ARGVS && Com_argc < len(argv); Com_argc++ {
		largv[Com_argc] = argv[Com_argc]
	}
	largv[Com_argc] = ""
	Com_argv = largv[:]
}
