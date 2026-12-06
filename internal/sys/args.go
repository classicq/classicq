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

package sys

// The program arguments, common.c

const maxArgs = 50

var argBuf [maxArgs + 1]string

var (
	argc int
	argv []string
)

// Args returns the program arguments, the executable first.
func Args() []string {
	return argv[:argc]
}

// Returns the position (1 to argc-1) in the program's argument list
// where the given parameter appears, or 0 if not present
func Param(parm string) int {
	for i := 1; i < argc; i++ {
		if parm == argv[i] {
			return i
		}
	}
	return 0
}

// InitArgs keeps the first maxArgs program arguments.
func InitArgs(list []string) {
	for argc = 0; argc < maxArgs && argc < len(list); argc++ {
		argBuf[argc] = list[argc]
	}
	argBuf[argc] = ""
	argv = argBuf[:]
}
