// Copyright (C) 2000-2003       Anton Gavrilov, A Nourai
// Copyright (C) 2005-2012 Mark Olsen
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

package client

import (
	"fmt"
	"io"
	"strings"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/qtext"
)

const maxFilterLength = 4

// returns false if the message shouldn't be printed.
// Matching filters are stripped from the message, which comes back as the first result
func (c *Client) filterMessage(s string) (string, bool) {
	var i, length, maxLen int

	if c.numFilters == 0 {
		return s, true
	}

	length = len(s)
	if length < 2 || s[length-1] != '\n' || s[length-2] == '#' {
		return s, true
	}

	maxLen = maxFilterLength + 1
	for i = length - 2; i >= 0 && maxLen > 0; i, maxLen = i-1, maxLen-1 {
		if s[i] == ' ' {
			return s, true
		}
		if s[i] == '#' {
			break
		}
	}
	if i < 0 || maxLen == 0 {
		return s, true // no filter at all
	}

	for j := 0; j < c.numFilters; j++ {
		if qtext.CompareFold(s[i+1:length-1], c.filterStrings[j]) == 0 {
			// strip the filter from message
			if i != 0 && s[i-1] == ' ' {
				// there's a space just before the filter, remove it
				// so that soundtriggers like ^blah #att work
				return s[:i-1] + "\n", true
			}
			return s[:i] + "\n", true
		}
	}

	return s, false // this message is not for us, don't print it
}

func (c *Client) msgFilterCommand() {
	var argc int
	var s string

	if argc = qtext.Argc(); argc == 1 {
		if c.numFilters == 0 {
			console.Printf("No filters defined\n")
			return
		}
		for i := 0; i < c.numFilters; i++ {
			sep := ""
			if i != 0 {
				sep = " "
			}
			console.Printf("%s#%s", sep, c.filterStrings[i])
		}
		console.Printf("\n")
		return
	}

	if argc == 2 && (qtext.Argv(1) == "" || qtext.CompareFold(qtext.Argv(1), "clear") == 0) {
		c.numFilters = 0
		return
	}

	c.numFilters = 0
	for i := 1; i < argc; i++ {
		s = qtext.Argv(i)
		if qtext.At(s, 0) != '#' {
			console.Printf("A filter must start with \"#\"\n")
			return
		}
		if strings.IndexByte(s[1:], ' ') != -1 {
			console.Printf("A filter may not contain spaces\n")
			return
		}
		c.filterStrings[c.numFilters] = qtext.Truncate(s[1:], maxFilterLength+1)
		c.numFilters++
		if c.numFilters >= 8 {
			break
		}
	}
}

// WriteMsgFilters writes the message filters as a command, for the
// configuration file.
func (c *Client) WriteMsgFilters(f io.Writer) {
	fmt.Fprintf(f, "filter       ")
	if c.numFilters == 0 {
		fmt.Fprintf(f, "clear")
	}

	for i := 0; i < c.numFilters; i++ {
		fmt.Fprintf(f, "#%s ", c.filterStrings[i])
	}

	fmt.Fprintf(f, "\n")
}
