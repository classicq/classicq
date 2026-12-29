// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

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
