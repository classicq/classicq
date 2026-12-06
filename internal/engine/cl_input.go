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

package engine

import (
	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
)

// cl_input.c -- builds an intended movement command to send to the server

// input.h
type kbutton_t struct {
	down  [2]int // key nums holding it down
	state int    // low bit is down state
}

var cl_weaponfire = cvar.Cvar_t{Name: "cl_weaponfire", String: "1"}
var cl_weaponswitch = cvar.Cvar_t{Name: "cl_weaponswitch", String: "2 1"}
var cl_preselectedweapon int

var cl_nodelta = cvar.Cvar_t{Name: "cl_nodelta", String: "0"}
var cl_c2spps = cvar.Cvar_t{Name: "cl_c2spps", String: "0"}
var cl_c2sImpulseBackup = cvar.Cvar_t{Name: "cl_c2sImpulseBackup", String: "3"}
var cl_smartjump = cvar.Cvar_t{Name: "cl_smartjump", String: "1"}

var cl_upspeed = cvar.Cvar_t{Name: "cl_upspeed", String: "400"}
var cl_forwardspeed = cvar.Cvar_t{Name: "cl_forwardspeed", String: "400", Flags: cvar.CVAR_ARCHIVE}
var cl_backspeed = cvar.Cvar_t{Name: "cl_backspeed", String: "400", Flags: cvar.CVAR_ARCHIVE}
var cl_sidespeed = cvar.Cvar_t{Name: "cl_sidespeed", String: "400", Flags: cvar.CVAR_ARCHIVE}

/*
===============================================================================
KEY BUTTONS

Continuous button event tracking is complicated by the fact that two different
input sources (say, mouse button 1 and the control key) can both press the
same button, but the button should only be released when both of the
pressing key have been released.

When a key event issues a button command (+forward, +attack, etc), it appends
its key number as a parameter to the command so it can be matched up with
the release.

state bit 0 is the current state of the key
state bit 1 is edge triggered on the up to down transition
===============================================================================
*/

var in_forward, in_back kbutton_t
var in_moveleft, in_moveright kbutton_t
var in_use, in_jump, in_attack kbutton_t
var in_up, in_down kbutton_t

var in_impulse int
var in_otherimpulse int

func checkmovementruleset() bool {
	// Ugliest hack in the world
	if Ruleset_AllowMovementScripts() {
		return true
	}

	if qtext.Atoi(qtext.Cmd_Argv(2)) != movementkey {
		console.Com_Printf("Movement scripts disallowed by ruleset\n")
		return false
	}

	return true
}

func KeyDown(b *kbutton_t) {
	var k int

	c := qtext.Cmd_Argv(1)
	if c != "" {
		k = qtext.Atoi(c)
	} else {
		k = -1 // typed manually at the console for continuous down
	}

	if k == b.down[0] || k == b.down[1] {
		return // repeating key
	}

	if b.down[0] == 0 {
		b.down[0] = k
	} else if b.down[1] == 0 {
		b.down[1] = k
	} else {
		console.Com_Printf("Three keys down for a button!\n")
		return
	}

	if b.state&1 != 0 {
		return // still down
	}
	b.state |= 1 + 2 // down + impulse down
}

func KeyUp(b *kbutton_t) {
	var k int

	c := qtext.Cmd_Argv(1)
	if c != "" {
		k = qtext.Atoi(c)
	} else {
		// typed manually at the console, assume for unsticking, so clear all
		b.down[0] = 0
		b.down[1] = 0
		b.state &^= 1
		return
	}

	if b.down[0] == k {
		b.down[0] = 0
	} else if b.down[1] == k {
		b.down[1] = 0
	} else {
		return // key up without coresponding down (menu pass through)
	}
	if b.down[0] != 0 || b.down[1] != 0 {
		return // some other key is still holding it down
	}

	if b.state&1 == 0 {
		return // still up (this should not happen)
	}
	b.state &^= 1 // now up
}

// Returns 1 if a key is pressed, 0 otherwise.
func CL_KeyState(key *kbutton_t) float32 {
	val := float32(qmath.B2i(key.state != 0))
	key.state &= 1 // clear impulses
	return val
}

func UpdateNetQWForwardSpeed() {
	if cls.netqw != nil {
		speed := cl_forwardspeed.Value*CL_KeyState(&in_forward) - cl_backspeed.Value*CL_KeyState(&in_back)
		NetQW_SetForwardSpeed(cls.netqw, speed)
	}
}

func UpdateNetQWSideSpeed() {
	if cls.netqw != nil {
		speed := cl_sidespeed.Value*CL_KeyState(&in_moveright) - cl_sidespeed.Value*CL_KeyState(&in_moveleft)
		NetQW_SetSideSpeed(cls.netqw, speed)
	}
}

func UpdateNetQWUpSpeed() {
	if cls.netqw != nil {
		speed := cl_upspeed.Value*CL_KeyState(&in_up) - cl_upspeed.Value*CL_KeyState(&in_down)
		NetQW_SetUpSpeed(cls.netqw, speed)
	}
}

func IN_UpDown()   { KeyDown(&in_up); UpdateNetQWUpSpeed() }
func IN_UpUp()     { KeyUp(&in_up); UpdateNetQWUpSpeed() }
func IN_DownDown() { KeyDown(&in_down); UpdateNetQWUpSpeed() }
func IN_DownUp()   { KeyUp(&in_down); UpdateNetQWUpSpeed() }

func IN_ForwardDown() {
	if checkmovementruleset() {
		KeyDown(&in_forward)
		UpdateNetQWForwardSpeed()
	}
}

func IN_ForwardUp() {
	if checkmovementruleset() {
		KeyUp(&in_forward)
		UpdateNetQWForwardSpeed()
	}
}

func IN_BackDown() {
	if checkmovementruleset() {
		KeyDown(&in_back)
		UpdateNetQWForwardSpeed()
	}
}

func IN_BackUp() {
	if checkmovementruleset() {
		KeyUp(&in_back)
		UpdateNetQWForwardSpeed()
	}
}

func IN_MoveleftDown() {
	if checkmovementruleset() {
		KeyDown(&in_moveleft)
		UpdateNetQWSideSpeed()
	}
}

func IN_MoveleftUp() {
	if checkmovementruleset() {
		KeyUp(&in_moveleft)
		UpdateNetQWSideSpeed()
	}
}

func IN_MoverightDown() {
	if checkmovementruleset() {
		KeyDown(&in_moveright)
		UpdateNetQWSideSpeed()
	}
}

func IN_MoverightUp() {
	if checkmovementruleset() {
		KeyUp(&in_moveright)
		UpdateNetQWSideSpeed()
	}
}

var idleweaponlist [8]byte

var weaponindex = [8]uint16{
	IT_AXE,
	IT_SHOTGUN,
	IT_SUPER_SHOTGUN,
	IT_NAILGUN,
	IT_SUPER_NAILGUN,
	IT_GRENADE_LAUNCHER,
	IT_ROCKET_LAUNCHER,
	IT_LIGHTNING,
}

var ammoindex = [8]struct {
	statindex byte
	minamount byte
}{
	{STAT_SHELLS, 0}, // hah
	{STAT_SHELLS, 1},
	{STAT_SHELLS, 2},
	{STAT_NAILS, 1},
	{STAT_NAILS, 2},
	{STAT_ROCKETS, 1},
	{STAT_ROCKETS, 1},
	{STAT_CELLS, 1},
}

func CheckWeaponAvailable(index int) bool {
	if index < 1 || index > 8 {
		return false
	}

	index--

	if cl.stats[STAT_ITEMS]&int(weaponindex[index]) != 0 && cl.stats[ammoindex[index].statindex] >= int(ammoindex[index].minamount) {
		return true
	}

	return false
}

func WeaponFallback() {
	weapon := 0
	for i := 0; i < len(idleweaponlist) && idleweaponlist[i] != 0; i++ {
		if CheckWeaponAvailable(int(idleweaponlist[i])) {
			weapon = int(idleweaponlist[i])
			break
		}
	}

	if weapon != 0 {
		if cls.netqw != nil {
			NetQW_SetImpulse(cls.netqw, weapon)
		} else {
			in_otherimpulse = weapon
		}
	}
}

var attack_outgoing_sequence uint

func IN_AttackDown() {
	if cl_preselectedweapon != 0 {
		in_impulse = cl_preselectedweapon
	}

	KeyDown(&in_attack)

	if cls.netqw != nil {
		attack_outgoing_sequence = NetQW_ButtonDown(cls.netqw, 0, cl_preselectedweapon)
	} else {
		attack_outgoing_sequence = uint(cls.netchan.outgoing_sequence)
	}
}

func IN_AttackUp() {
	KeyUp(&in_attack)

	if cl_preselectedweapon != 0 {
		WeaponFallback()
	}

	if cls.netqw != nil {
		NetQW_ButtonUp(cls.netqw, 0)
	}
}

func IN_UseDown() {
	KeyDown(&in_use)

	if cls.netqw != nil {
		NetQW_ButtonDown(cls.netqw, 2, 0)
	}
}

func IN_UseUp() {
	KeyUp(&in_use)

	if cls.netqw != nil {
		NetQW_ButtonUp(cls.netqw, 2)
	}
}

func IN_WeaponDown() {
	if qtext.Cmd_Argc() < 2 {
		console.Com_Printf("Usage: +weapon <weapon preference list>\n")
		return
	}

	idleindex := 0
	weapon := 0

	for index, max := 1, qtext.Cmd_Argc(); index < max; index++ {
		num := qtext.Q_atoi(qtext.Cmd_Argv(index))
		if num < 0 {
			if idleindex < len(idleweaponlist) {
				idleweaponlist[idleindex] = byte(-num)
				idleindex++
			}
		} else {
			if weapon == 0 {
				if CheckWeaponAvailable(num) {
					weapon = num
				}
			}
		}
	}

	if weapon == 0 && (cl_weaponfire.Value == 0 || (cl.stats[STAT_HEALTH] > 0 && cl.intermission == 0)) {
		return
	}

	if idleindex == 0 {
		qtext.Cmd_TokenizeString(cl_weaponswitch.String)
		for index, max := 0, qtext.Cmd_Argc(); index < max; index++ {
			num := qtext.Q_atoi(qtext.Cmd_Argv(index))
			if idleindex < len(idleweaponlist) {
				idleweaponlist[idleindex] = byte(num)
				idleindex++
			}
		}
	}

	if idleindex < len(idleweaponlist) {
		idleweaponlist[idleindex] = 0
	}

	if cl_weaponfire.Value != 0 {
		KeyDown(&in_attack)
		if cls.netqw != nil {
			NetQW_ButtonDown(cls.netqw, 0, weapon)
		} else {
			in_impulse = weapon
		}
	} else {
		cl_preselectedweapon = weapon
	}
}

func IN_WeaponUp() {
	if cl_weaponfire.Value == 0 {
		return
	}

	KeyUp(&in_attack)

	if cls.netqw != nil {
		NetQW_ButtonUp(cls.netqw, 0)
	}

	WeaponFallback()
}

func IN_JumpDown() {
	condition := cls.state == ca_active && cl_smartjump.Value != 0

	if condition && cl.stats[STAT_HEALTH] > 0 &&
		!cls.demoplayback && cl.spectator == 0 &&
		cl.waterlevel >= 2 &&
		(!cl.teamfortress || in_forward.state&1 == 0) {
		IN_UpDown()
	} else if condition && cl.spectator != 0 && Cam_TrackNum() == -1 {
		IN_UpDown()
	} else {
		if cls.netqw != nil {
			NetQW_ButtonDown(cls.netqw, 1, 0)
		}
		KeyDown(&in_jump)
	}
}

func IN_JumpUp() {
	if cl_smartjump.Value != 0 {
		IN_UpUp()
	}

	KeyUp(&in_jump)

	if cls.netqw != nil {
		NetQW_ButtonUp(cls.netqw, 1)
	}
}

// Tonik -->
func IN_Impulse() {
	best := qtext.Q_atoi(qtext.Cmd_Argv(1))

	if best >= 1 && best <= 8 {
		cl_preselectedweapon = 0
	}

	if qtext.Cmd_Argc() > 2 {
		best = 0
		for i := qtext.Cmd_Argc() - 1; i > 0; i-- {
			imp := qtext.Q_atoi(qtext.Cmd_Argv(i))
			if CheckWeaponAvailable(imp) {
				best = imp
			}
		}
	}

	if best != 0 {
		if cls.netqw != nil {
			NetQW_SetImpulse(cls.netqw, best)
		} else {
			in_impulse = best
		}
	}
}

// <-- Tonik

//==========================================================================

func CL_Rotate_f() {
	var angles qmath.Vec3_t

	if qtext.Cmd_Argc() != 2 {
		console.Com_Printf("Usage: %s <degrees>\n", qtext.Cmd_Argv(0))
		return
	}

	if cl.fpd&FPD_LIMIT_YAW != 0 || !Ruleset_AllowRJScripts() {
		return
	}

	angles[qmath.PITCH] = 0
	angles[qmath.ROLL] = 0
	angles[qmath.YAW] = float32(qtext.Atof(qtext.Cmd_Argv(1)))

	Mouse_AddViewAngles(angles)
}

// Send the intended movement message to the server
func CL_BaseMove(cmd *usercmd_t) {
	*cmd = usercmd_t{}

	cmd.angles = cl.viewangles

	cmd.sidemove = int16(float32(cmd.sidemove) + cl_sidespeed.Value*CL_KeyState(&in_moveright))
	cmd.sidemove = int16(float32(cmd.sidemove) - cl_sidespeed.Value*CL_KeyState(&in_moveleft))

	cmd.upmove = int16(float32(cmd.upmove) + cl_upspeed.Value*CL_KeyState(&in_up))
	cmd.upmove = int16(float32(cmd.upmove) - cl_upspeed.Value*CL_KeyState(&in_down))

	cmd.forwardmove = int16(float32(cmd.forwardmove) + cl_forwardspeed.Value*CL_KeyState(&in_forward))
	cmd.forwardmove = int16(float32(cmd.forwardmove) - cl_backspeed.Value*CL_KeyState(&in_back))
}

func MakeShort(i int) int16 {
	if i < -32768 {
		i = -32768
	}
	if i > 32767 {
		i = 32767
	}
	return int16(i)
}

var cl_extramsec float64

func CL_FinishMove(cmd *usercmd_t) {
	var frametime float32

	if Movie_IsCapturing() && movie_steadycam.Value != 0 {
		if movie_fps.Value > 0 {
			frametime = float32(1.0 / float64(movie_fps.Value))
		} else {
			frametime = float32(1 / 30.0)
		}
	} else {
		frametime = float32(cls.trueframetime)
	}

	// figure button bits
	if in_attack.state&3 != 0 {
		cmd.buttons |= 1
	}
	in_attack.state &^= 2

	if in_jump.state&3 != 0 {
		cmd.buttons |= 2
	}
	in_jump.state &^= 2

	if in_use.state&3 != 0 {
		cmd.buttons |= 4
	}
	in_use.state &^= 2

	// send milliseconds of time to apply the move
	cl_extramsec += float64(frametime * 1000)
	ms := int(cl_extramsec)
	cl_extramsec -= float64(ms)
	if ms > 250 {
		ms = 100 // time was unreasonable
	}
	cmd.msec = byte(ms)

	cmd.angles = cl.viewangles

	if in_impulse != 0 {
		cmd.impulse = byte(in_impulse)
		in_impulse = 0
	} else if in_otherimpulse != 0 {
		cmd.impulse = byte(in_otherimpulse)
		in_otherimpulse = 0
	}

	// chop down so no extra bits are kept that the server wouldn't get
	cmd.forwardmove = MakeShort(int(cmd.forwardmove))
	cmd.sidemove = MakeShort(int(cmd.sidemove))
	cmd.upmove = MakeShort(int(cmd.upmove))

	for i := 0; i < 3; i++ {
		cmd.angles[i] = float32(float64(qmath.Q_rint(float64(cmd.angles[i])*65536.0/360.0)&65535) * (360.0 / 65536.0))
	}
}

func CL_CvarInitInput() {
	cmd.Cmd_AddCommand("+moveup", IN_UpDown)
	cmd.Cmd_AddCommand("-moveup", IN_UpUp)
	cmd.Cmd_AddCommand("+movedown", IN_DownDown)
	cmd.Cmd_AddCommand("-movedown", IN_DownUp)
	cmd.Cmd_AddCommand("+forward", IN_ForwardDown)
	cmd.Cmd_AddCommand("-forward", IN_ForwardUp)
	cmd.Cmd_AddCommand("+back", IN_BackDown)
	cmd.Cmd_AddCommand("-back", IN_BackUp)
	cmd.Cmd_AddCommand("+moveleft", IN_MoveleftDown)
	cmd.Cmd_AddCommand("-moveleft", IN_MoveleftUp)
	cmd.Cmd_AddCommand("+moveright", IN_MoverightDown)
	cmd.Cmd_AddCommand("-moveright", IN_MoverightUp)
	cmd.Cmd_AddCommand("+attack", IN_AttackDown)
	cmd.Cmd_AddCommand("-attack", IN_AttackUp)
	cmd.Cmd_AddCommand("+use", IN_UseDown)
	cmd.Cmd_AddCommand("-use", IN_UseUp)
	cmd.Cmd_AddCommand("+jump", IN_JumpDown)
	cmd.Cmd_AddCommand("-jump", IN_JumpUp)
	cmd.Cmd_AddCommand("impulse", IN_Impulse)
	cmd.Cmd_AddCommand("+weapon", IN_WeaponDown)
	cmd.Cmd_AddCommand("-weapon", IN_WeaponUp)
	cmd.Cmd_AddCommand("rotate", CL_Rotate_f)

	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_INPUT_KEYBOARD)
	cvar.Cvar_Register(&cl_weaponswitch)
	cvar.Cvar_Register(&cl_weaponfire)
	cvar.Cvar_Register(&cl_smartjump)
	cvar.Cvar_Register(&cl_upspeed)
	cvar.Cvar_Register(&cl_forwardspeed)
	cvar.Cvar_Register(&cl_backspeed)
	cvar.Cvar_Register(&cl_sidespeed)

	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_NETWORK)
	cvar.Cvar_Register(&cl_nodelta)
	cvar.Cvar_Register(&cl_c2sImpulseBackup)
	cvar.Cvar_Register(&cl_c2spps)

	cvar.Cvar_ResetCurrentGroup()
}
