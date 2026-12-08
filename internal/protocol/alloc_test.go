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

package protocol

import (
	"testing"

	"github.com/classicq/classicq/internal/qmath"
)

// The client writes a move packet and reads server messages every frame.
func TestBufferAllocs(t *testing.T) {
	b := newBuffer()
	from := UserCmd{}
	cmd := UserCmd{Msec: 13, Angles: qmath.Vec3{10, 20, 0}, ForwardMove: 400, Buttons: ButtonJump}
	var got UserCmd

	n := testing.AllocsPerRun(100, func() {
		b.Clear()
		b.WriteUint8(ClcMove)
		b.WriteDeltaUserCmd(&from, &cmd)
		b.WriteCoord(12.5)
		b.WriteAngle16(90)

		b.BeginReading()
		b.ReadUint8()
		b.ReadDeltaUserCmd(&from, &got, Version)
		b.ReadInt16()
		b.ReadAngle16()
	})
	if n != 0 {
		t.Errorf("%v allocations", n)
	}
	if b.BadRead || got.ForwardMove != 400 {
		t.Errorf("read back %+v", got)
	}
}
