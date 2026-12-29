// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

package qerr

import "fmt"

// Abort is the panic value that unwinds to the frame loop.
type Abort struct{}

// OnError reports the error and drops the connection. The host sets it at
// startup.
var OnError func(msg string)

// Errorf reports an error that ends the game in progress and abandons the
// frame. It does not return.
func Errorf(format string, a ...any) {
	OnError(fmt.Sprintf(format, a...))
	panic(Abort{})
}
