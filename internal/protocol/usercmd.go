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

package protocol

import (
	"github.com/classicq/classicq/internal/qmath"
)

// UserCmd is the player's input for one frame: view angles, movement and
// buttons, held for Msec milliseconds.
type UserCmd struct {
	Msec                          byte
	Angles                        qmath.Vec3
	ForwardMove, SideMove, UpMove int16
	Buttons                       byte
	Impulse                       byte
}

// Bits of UserCmd.Buttons.
const (
	ButtonAttack = 1 << 0
	ButtonJump   = 1 << 1
	ButtonUse    = 1 << 2
)

// Fields present in a delta coded UserCmd.
const (
	CMAngle1  = 1 << 0
	CMAngle3  = 1 << 1
	CMForward = 1 << 2
	CMSide    = 1 << 3
	CMUp      = 1 << 4
	CMButtons = 1 << 5
	CMImpulse = 1 << 6
	CMAngle2  = 1 << 7
)

const cmMsec = 1 << 7 // protocol 26 reuses the bit of CMAngle2

// WriteDeltaUserCmd appends cmd, sending only the fields that differ in from.
func (b *Buffer) WriteDeltaUserCmd(from, cmd *UserCmd) {
	// send the movement message
	bits := 0
	if cmd.Angles[0] != from.Angles[0] {
		bits |= CMAngle1
	}
	if cmd.Angles[1] != from.Angles[1] {
		bits |= CMAngle2
	}
	if cmd.Angles[2] != from.Angles[2] {
		bits |= CMAngle3
	}
	if cmd.ForwardMove != from.ForwardMove {
		bits |= CMForward
	}
	if cmd.SideMove != from.SideMove {
		bits |= CMSide
	}
	if cmd.UpMove != from.UpMove {
		bits |= CMUp
	}
	if cmd.Buttons != from.Buttons {
		bits |= CMButtons
	}
	if cmd.Impulse != from.Impulse {
		bits |= CMImpulse
	}

	b.WriteUint8(bits)

	if bits&CMAngle1 != 0 {
		b.WriteAngle16(cmd.Angles[0])
	}
	if bits&CMAngle2 != 0 {
		b.WriteAngle16(cmd.Angles[1])
	}
	if bits&CMAngle3 != 0 {
		b.WriteAngle16(cmd.Angles[2])
	}

	if bits&CMForward != 0 {
		b.WriteInt16(int(cmd.ForwardMove))
	}
	if bits&CMSide != 0 {
		b.WriteInt16(int(cmd.SideMove))
	}
	if bits&CMUp != 0 {
		b.WriteInt16(int(cmd.UpMove))
	}

	if bits&CMButtons != 0 {
		b.WriteUint8(int(cmd.Buttons))
	}
	if bits&CMImpulse != 0 {
		b.WriteUint8(int(cmd.Impulse))
	}
	b.WriteUint8(int(cmd.Msec))
}

// ReadDeltaUserCmd reads into move a UserCmd coded against from. Protocol
// version 26 has its own, older layout.
func (b *Buffer) ReadDeltaUserCmd(from, move *UserCmd, version int) {
	*move = *from

	bits := b.ReadUint8()

	if version == 26 {
		// read current angles
		if bits&CMAngle1 != 0 {
			move.Angles[0] = b.ReadAngle16()
		}
		move.Angles[1] = b.ReadAngle16() // always sent
		if bits&CMAngle3 != 0 {
			move.Angles[2] = b.ReadAngle16()
		}

		// read movement
		if bits&CMForward != 0 {
			move.ForwardMove = int16(b.ReadInt8() << 3)
		}
		if bits&CMSide != 0 {
			move.SideMove = int16(b.ReadInt8() << 3)
		}
		if bits&CMUp != 0 {
			move.UpMove = int16(b.ReadInt8() << 3)
		}
	} else {
		// read current angles
		if bits&CMAngle1 != 0 {
			move.Angles[0] = b.ReadAngle16()
		}
		if bits&CMAngle2 != 0 {
			move.Angles[1] = b.ReadAngle16()
		}
		if bits&CMAngle3 != 0 {
			move.Angles[2] = b.ReadAngle16()
		}

		// read movement
		if bits&CMForward != 0 {
			move.ForwardMove = int16(b.ReadInt16())
		}
		if bits&CMSide != 0 {
			move.SideMove = int16(b.ReadInt16())
		}
		if bits&CMUp != 0 {
			move.UpMove = int16(b.ReadInt16())
		}
	}

	// read buttons
	if bits&CMButtons != 0 {
		move.Buttons = byte(b.ReadUint8())
	}
	if bits&CMImpulse != 0 {
		move.Impulse = byte(b.ReadUint8())
	}

	// read time to run command
	if version == 26 {
		if bits&cmMsec != 0 {
			move.Msec = byte(b.ReadUint8())
		}
	} else {
		move.Msec = byte(b.ReadUint8()) // always sent
	}
}
