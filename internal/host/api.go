// Copyright (C) 2026 classicQ contributors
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

package host

import "github.com/classicq/classicq/internal/dump"

// RunDump runs the frames of a -dump run on its fixed clock: one to start
// the demo from the command line, then on until the demo is over.
func RunDump() {
	dt := dump.FrameTime()

	Host_Frame(dt)
	for frames := 0; cl.Session.DemoPlayback && frames < 1000000; frames++ {
		Host_Frame(dt)
	}
}
