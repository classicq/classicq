// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

package sys

import "slices"

const maxArgs = 50

var args []string

// Args returns the program arguments, the executable first.
func Args() []string {
	return args
}

// Param returns the position of name among the program arguments, or 0
// when it is not there.
func Param(name string) int {
	for i := 1; i < len(args); i++ {
		if args[i] == name {
			return i
		}
	}
	return 0
}

// InitArgs keeps the first maxArgs program arguments.
func InitArgs(list []string) {
	args = slices.Clone(list[:min(len(list), maxArgs)])
}
