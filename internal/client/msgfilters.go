// Copyright (C) 2000-2003 Anton Gavrilov, A Nourai
// Copyright (C) 2005-2012 Mark Olsen
// SPDX-License-Identifier: GPL-2.0-or-later

package client

import (
	"fmt"
	"io"
	"strings"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/qtext"
)

// MsgFilters is the list of filters set with the filter command. A team
// message that ends in a filter is printed only when the list has it.
type MsgFilters struct {
	filterStrings [8]string
	numFilters    int
}

const maxFilterLength = 4

// filterMessage strips the matching filters from the message and returns
// it. The second result is false if the message shouldn't be printed.
func (c *Client) filterMessage(s string) (string, bool) {
	if c.MsgFilters.numFilters == 0 {
		return s, true
	}

	length := len(s)
	if length < 2 || s[length-1] != '\n' || s[length-2] == '#' {
		return s, true
	}

	maxLen := maxFilterLength + 1
	var i int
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

	for j := 0; j < c.MsgFilters.numFilters; j++ {
		if qtext.CompareFold(s[i+1:length-1], c.MsgFilters.filterStrings[j]) == 0 {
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
	argc := qtext.Argc()
	if argc == 1 {
		if c.MsgFilters.numFilters == 0 {
			console.Printf("No filters defined\n")
			return
		}
		for i := 0; i < c.MsgFilters.numFilters; i++ {
			sep := ""
			if i != 0 {
				sep = " "
			}
			console.Printf("%s#%s", sep, c.MsgFilters.filterStrings[i])
		}
		console.Printf("\n")
		return
	}

	if argc == 2 && (qtext.Argv(1) == "" || qtext.CompareFold(qtext.Argv(1), "clear") == 0) {
		c.MsgFilters.numFilters = 0
		return
	}

	c.MsgFilters.numFilters = 0
	for i := 1; i < argc; i++ {
		s := qtext.Argv(i)
		if qtext.At(s, 0) != '#' {
			console.Printf("A filter must start with \"#\"\n")
			return
		}
		if strings.IndexByte(s[1:], ' ') != -1 {
			console.Printf("A filter may not contain spaces\n")
			return
		}
		c.MsgFilters.filterStrings[c.MsgFilters.numFilters] = qtext.Truncate(s[1:], maxFilterLength+1)
		c.MsgFilters.numFilters++
		if c.MsgFilters.numFilters >= 8 {
			break
		}
	}
}

// WriteMsgFilters writes the message filters as a command, for the
// configuration file.
func (c *Client) WriteMsgFilters(f io.Writer) {
	fmt.Fprintf(f, "filter       ")
	if c.MsgFilters.numFilters == 0 {
		fmt.Fprintf(f, "clear")
	}

	for i := 0; i < c.MsgFilters.numFilters; i++ {
		fmt.Fprintf(f, "#%s ", c.MsgFilters.filterStrings[i])
	}

	fmt.Fprintf(f, "\n")
}
