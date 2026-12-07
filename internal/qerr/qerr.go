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
