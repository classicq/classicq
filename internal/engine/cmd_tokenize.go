// Copyright (C) 1996-1997 Id Software, Inc.
// Copyright (C) 2005-2010 Mark Olsen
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

// cmd.c: the tokenized command line, read by every command handler

const MAX_ARGS = 80

var (
	Cmd_argc int
	Cmd_argv [MAX_ARGS]string
	cmd_args string
)

func Cmd_Argc() int {
	return Cmd_argc
}

func Cmd_Argv(arg int) string {
	if arg >= Cmd_argc {
		return ""
	}
	return Cmd_argv[arg]
}

// Returns a single string containing argv(1) to argv(argc() - 1)
func Cmd_Args() string {
	return cmd_args
}

// Returns a single string containing argv(start) to argv(argc() - 1)
// Unlike Cmd_Args, shrinks spaces between argvs
func Cmd_MakeArgs(start int) string {
	text := ""
	c := Cmd_Argc()
	for i := start; i < c; i++ {
		if i > start {
			text = Strlcat(text, " ", 1024)
		}
		text = Strlcat(text, Cmd_Argv(i), 1024)
	}
	return text
}

// Parses the given string into command line tokens.
func Cmd_TokenizeString(text string) {
	idx := 0
	Cmd_argc = 0
	cmd_args = ""

	i := 0
	for {
		// skip whitespace
		for At(text, i) == ' ' || At(text, i) == '\t' || At(text, i) == '\r' {
			i++
		}

		if At(text, i) == '\n' {
			// a newline separates commands in the buffer
			break
		}

		if At(text, i) == 0 {
			return
		}

		if Cmd_argc == 1 {
			cmd_args = text[i:]
		}

		rest, ok := COM_Parse(text[i:])
		if !ok {
			return
		}
		i = len(text) - len(rest)

		if Cmd_argc < MAX_ARGS {
			if idx+len(Com_token) >= 1024 {
				break
			}
			Cmd_argv[Cmd_argc] = Com_token
			idx += len(Com_token) + 1
			Cmd_argc++
		}
	}
}
