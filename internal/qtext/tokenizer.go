// Copyright (C) 1996-1997 Id Software, Inc.
// Copyright (C) 2005-2010 Mark Olsen
// SPDX-License-Identifier: GPL-2.0-or-later

package qtext

// The tokenized command line, read by every command handler.

const maxArgs = 80

var (
	tokArgc int
	tokArgv [maxArgs]string
	tokArgs string
)

// Argc returns the number of tokens on the command line.
func Argc() int {
	return tokArgc
}

// Argv returns one token, "" past the last.
func Argv(i int) string {
	if i >= tokArgc {
		return ""
	}
	return tokArgv[i]
}

// SetArgv replaces one token. The client uses it to lowercase the command
// it forwards.
func SetArgv(i int, s string) {
	if i < tokArgc {
		tokArgv[i] = s
	}
}

// Args returns everything after the command name, as typed.
func Args() string {
	return tokArgs
}

// ArgsFrom joins the tokens from start on with single spaces. Unlike Args
// it does not keep the original spacing.
func ArgsFrom(start int) string {
	text := ""
	c := Argc()
	for i := start; i < c; i++ {
		if i > start {
			text = Append(text, " ", 1024)
		}
		text = Append(text, Argv(i), 1024)
	}
	return text
}

// Tokenize splits one line of text into the command line tokens.
func Tokenize(text string) {
	idx := 0
	tokArgc = 0
	tokArgs = ""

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

		if tokArgc == 1 {
			tokArgs = text[i:]
		}

		token, rest, ok := Parse(text[i:])
		if !ok {
			return
		}
		i = len(text) - len(rest)

		if tokArgc < maxArgs {
			if idx+len(token) >= 1024 {
				break
			}
			tokArgv[tokArgc] = token
			idx += len(token) + 1
			tokArgc++
		}
	}
}
