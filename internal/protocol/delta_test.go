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
	"bytes"
	"testing"

	"github.com/classicq/classicq/internal/qmath"
)

func newBuffer() *Buffer {
	var b Buffer
	b.Init(make([]byte, 1024))
	return &b
}

func TestDeltaUserCmd(t *testing.T) {
	from := UserCmd{}
	cmd := UserCmd{Msec: 13, Angles: qmath.Vec3{10, 20, 0}, ForwardMove: 400, UpMove: -200, Buttons: ButtonJump, Impulse: 7}

	b := newBuffer()
	b.WriteDeltaUserCmd(&from, &cmd)
	if b.Data[0] != CMAngle1|CMAngle2|CMForward|CMUp|CMButtons|CMImpulse {
		t.Errorf("bits = %#x", b.Data[0])
	}

	var got UserCmd
	b.BeginReading()
	b.ReadDeltaUserCmd(&from, &got, Version)
	if got.Msec != 13 || got.ForwardMove != 400 || got.UpMove != -200 || got.SideMove != 0 || got.Buttons != ButtonJump || got.Impulse != 7 {
		t.Errorf("got %+v", got)
	}
	// angles come back quantized to 1/65536 of a turn
	if got.Angles[0] != float32(float64(1820)*(360.0/65536)) || got.Angles[2] != 0 {
		t.Errorf("angles %v", got.Angles)
	}
	if b.BadRead || b.ReadPos != b.Size {
		t.Error("read size")
	}

	// protocol 26 reads angle2 always and 8 bit moves
	b = newBuffer()
	b.WriteUint8(CMForward)
	b.WriteAngle16(90)
	b.WriteInt8(25)
	b.BeginReading()
	b.ReadDeltaUserCmd(&from, &got, 26)
	if got.Angles[1] != 90 || got.ForwardMove != 200 || got.Msec != 0 {
		t.Errorf("proto 26: %+v", got)
	}
}

func TestPacketEntities(t *testing.T) {
	baseline := EntityState{Number: 5, ModelIndex: 3}
	var from, to PacketEntities
	from.Count = 2
	from.Entities[0] = EntityState{Number: 2, Frame: 1}
	from.Entities[1] = EntityState{Number: 7}
	to.Count = 2
	to.Entities[0] = EntityState{Number: 2, Frame: 1, Origin: qmath.Vec3{0.05, 0, 0}} // within the 0.1 slop: unchanged
	to.Entities[1] = EntityState{Number: 5, ModelIndex: 3, Origin: qmath.Vec3{8, 0, 0}, Flags: USolid}

	b := newBuffer()
	b.WritePacketEntities(&from, 9, &to, func(n int) *EntityState { return &baseline })

	want := []byte{
		SvcDeltaPacketEntities, 9,
		// entity 5 from baseline: origin1 only. USolid is set after the
		// more bits check, so on its own it never reaches the wire.
		5, byte(UOrigin1 >> 8), 64, 0,
		// entity 7 removed
		7, byte(URemove >> 8),
		0, 0,
	}
	if !bytes.Equal(b.Data[:b.Size], want) {
		t.Errorf("bytes = % x\n want = % x", b.Data[:b.Size], want)
	}

	// without a delta frame everything is sent from the baseline
	b = newBuffer()
	b.WritePacketEntities(nil, 0, &to, func(n int) *EntityState { return &baseline })
	if b.Data[0] != SvcPacketEntities || b.Size < 6 {
		t.Errorf("full update: % x", b.Data[:b.Size])
	}
}
