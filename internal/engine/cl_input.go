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
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
)

// cl_input.c -- builds an intended movement command to send to the server

// input.h
type kbutton_t struct {
	down  [2]int // key nums holding it down
	state int    // low bit is down state
}

var cl_weaponfire = cvar.Var{Name: "cl_weaponfire", Default: "1"}
var cl_weaponswitch = cvar.Var{Name: "cl_weaponswitch", Default: "2 1"}
var cl_preselectedweapon int

var cl_nodelta = cvar.Var{Name: "cl_nodelta", Default: "0"}
var cl_c2spps = cvar.Var{Name: "cl_c2spps", Default: "0"}
var cl_c2sImpulseBackup = cvar.Var{Name: "cl_c2sImpulseBackup", Default: "3"}
var cl_smartjump = cvar.Var{Name: "cl_smartjump", Default: "1"}

var cl_upspeed = cvar.Var{Name: "cl_upspeed", Default: "400"}
var cl_forwardspeed = cvar.Var{Name: "cl_forwardspeed", Default: "400", Flags: cvar.Archive}
var cl_backspeed = cvar.Var{Name: "cl_backspeed", Default: "400", Flags: cvar.Archive}
var cl_sidespeed = cvar.Var{Name: "cl_sidespeed", Default: "400", Flags: cvar.Archive}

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

	if qtext.Atoi(qtext.Argv(2)) != movementkey {
		console.Printf("Movement scripts disallowed by ruleset\n")
		return false
	}

	return true
}

func KeyDown(b *kbutton_t) {
	var k int

	c := qtext.Argv(1)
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
		console.Printf("Three keys down for a button!\n")
		return
	}

	if b.state&1 != 0 {
		return // still down
	}
	b.state |= 1 + 2 // down + impulse down
}

func KeyUp(b *kbutton_t) {
	var k int

	c := qtext.Argv(1)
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
	val := float32(qmath.Btoi(key.state != 0))
	key.state &= 1 // clear impulses
	return val
}

func UpdateNetQWForwardSpeed() {
	if cls.netqw != nil {
		speed := cl_forwardspeed.Float()*CL_KeyState(&in_forward) - cl_backspeed.Float()*CL_KeyState(&in_back)
		NetQW_SetForwardSpeed(cls.netqw, speed)
	}
}

func UpdateNetQWSideSpeed() {
	if cls.netqw != nil {
		speed := cl_sidespeed.Float()*CL_KeyState(&in_moveright) - cl_sidespeed.Float()*CL_KeyState(&in_moveleft)
		NetQW_SetSideSpeed(cls.netqw, speed)
	}
}

func UpdateNetQWUpSpeed() {
	if cls.netqw != nil {
		speed := cl_upspeed.Float()*CL_KeyState(&in_up) - cl_upspeed.Float()*CL_KeyState(&in_down)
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
	protocol.ItemAxe,
	protocol.ItemShotgun,
	protocol.ItemSuperShotgun,
	protocol.ItemNailgun,
	protocol.ItemSuperNailgun,
	protocol.ItemGrenadeLauncher,
	protocol.ItemRocketLauncher,
	protocol.ItemLightning,
}

var ammoindex = [8]struct {
	statindex byte
	minamount byte
}{
	{protocol.StatShells, 0}, // hah
	{protocol.StatShells, 1},
	{protocol.StatShells, 2},
	{protocol.StatNails, 1},
	{protocol.StatNails, 2},
	{protocol.StatRockets, 1},
	{protocol.StatRockets, 1},
	{protocol.StatCells, 1},
}

func CheckWeaponAvailable(index int) bool {
	if index < 1 || index > 8 {
		return false
	}

	index--

	if cl.stats[protocol.StatItems]&int(weaponindex[index]) != 0 && cl.stats[ammoindex[index].statindex] >= int(ammoindex[index].minamount) {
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
		attack_outgoing_sequence = uint(cls.netchan.OutgoingSequence)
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
	if qtext.Argc() < 2 {
		console.Printf("Usage: +weapon <weapon preference list>\n")
		return
	}

	idleindex := 0
	weapon := 0

	for index, max := 1, qtext.Argc(); index < max; index++ {
		num := qtext.ParseInt(qtext.Argv(index))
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

	if weapon == 0 && (cl_weaponfire.Float() == 0 || (cl.stats[protocol.StatHealth] > 0 && cl.intermission == 0)) {
		return
	}

	if idleindex == 0 {
		qtext.Tokenize(cl_weaponswitch.String())
		for index, max := 0, qtext.Argc(); index < max; index++ {
			num := qtext.ParseInt(qtext.Argv(index))
			if idleindex < len(idleweaponlist) {
				idleweaponlist[idleindex] = byte(num)
				idleindex++
			}
		}
	}

	if idleindex < len(idleweaponlist) {
		idleweaponlist[idleindex] = 0
	}

	if cl_weaponfire.Float() != 0 {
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
	if cl_weaponfire.Float() == 0 {
		return
	}

	KeyUp(&in_attack)

	if cls.netqw != nil {
		NetQW_ButtonUp(cls.netqw, 0)
	}

	WeaponFallback()
}

func (c *Client) IN_JumpDown() {
	condition := cls.state == ca_active && cl_smartjump.Float() != 0

	if condition && cl.stats[protocol.StatHealth] > 0 &&
		!cls.demoplayback && cl.spectator == 0 &&
		cl.waterlevel >= 2 &&
		(!cl.teamfortress || in_forward.state&1 == 0) {
		IN_UpDown()
	} else if condition && cl.spectator != 0 && c.Cam_TrackNum() == -1 {
		IN_UpDown()
	} else {
		if cls.netqw != nil {
			NetQW_ButtonDown(cls.netqw, 1, 0)
		}
		KeyDown(&in_jump)
	}
}

func IN_JumpUp() {
	if cl_smartjump.Float() != 0 {
		IN_UpUp()
	}

	KeyUp(&in_jump)

	if cls.netqw != nil {
		NetQW_ButtonUp(cls.netqw, 1)
	}
}

// Tonik -->
func IN_Impulse() {
	best := qtext.ParseInt(qtext.Argv(1))

	if best >= 1 && best <= 8 {
		cl_preselectedweapon = 0
	}

	if qtext.Argc() > 2 {
		best = 0
		for i := qtext.Argc() - 1; i > 0; i-- {
			imp := qtext.ParseInt(qtext.Argv(i))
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

func (c *Client) CL_Rotate_f() {
	var angles qmath.Vec3

	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <degrees>\n", qtext.Argv(0))
		return
	}

	if cl.fpd&FPD_LIMIT_YAW != 0 || !Ruleset_AllowRJScripts() {
		return
	}

	angles[qmath.Pitch] = 0
	angles[qmath.Roll] = 0
	angles[qmath.Yaw] = float32(qtext.Atof(qtext.Argv(1)))

	c.mouse.AddAngles(angles)
}

// Send the intended movement message to the server
func CL_BaseMove(cmd *protocol.UserCmd) {
	*cmd = protocol.UserCmd{}

	cmd.Angles = cl.viewangles

	cmd.SideMove = int16(float32(cmd.SideMove) + cl_sidespeed.Float()*CL_KeyState(&in_moveright))
	cmd.SideMove = int16(float32(cmd.SideMove) - cl_sidespeed.Float()*CL_KeyState(&in_moveleft))

	cmd.UpMove = int16(float32(cmd.UpMove) + cl_upspeed.Float()*CL_KeyState(&in_up))
	cmd.UpMove = int16(float32(cmd.UpMove) - cl_upspeed.Float()*CL_KeyState(&in_down))

	cmd.ForwardMove = int16(float32(cmd.ForwardMove) + cl_forwardspeed.Float()*CL_KeyState(&in_forward))
	cmd.ForwardMove = int16(float32(cmd.ForwardMove) - cl_backspeed.Float()*CL_KeyState(&in_back))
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

func (c *Client) CL_FinishMove(cmd *protocol.UserCmd) {
	var frametime float32

	if c.Movie_IsCapturing() && movie_steadycam.Float() != 0 {
		if movie_fps.Float() > 0 {
			frametime = float32(1.0 / float64(movie_fps.Float()))
		} else {
			frametime = float32(1 / 30.0)
		}
	} else {
		frametime = float32(cls.trueframetime)
	}

	// figure button bits
	if in_attack.state&3 != 0 {
		cmd.Buttons |= 1
	}
	in_attack.state &^= 2

	if in_jump.state&3 != 0 {
		cmd.Buttons |= 2
	}
	in_jump.state &^= 2

	if in_use.state&3 != 0 {
		cmd.Buttons |= 4
	}
	in_use.state &^= 2

	// send milliseconds of time to apply the move
	cl_extramsec += float64(frametime * 1000)
	ms := int(cl_extramsec)
	cl_extramsec -= float64(ms)
	if ms > 250 {
		ms = 100 // time was unreasonable
	}
	cmd.Msec = byte(ms)

	cmd.Angles = cl.viewangles

	if in_impulse != 0 {
		cmd.Impulse = byte(in_impulse)
		in_impulse = 0
	} else if in_otherimpulse != 0 {
		cmd.Impulse = byte(in_otherimpulse)
		in_otherimpulse = 0
	}

	// chop down so no extra bits are kept that the server wouldn't get
	cmd.ForwardMove = MakeShort(int(cmd.ForwardMove))
	cmd.SideMove = MakeShort(int(cmd.SideMove))
	cmd.UpMove = MakeShort(int(cmd.UpMove))

	for i := 0; i < 3; i++ {
		cmd.Angles[i] = float32(float64(qmath.Rint(float64(cmd.Angles[i])*65536.0/360.0)&65535) * (360.0 / 65536.0))
	}
}

func (c *Client) CL_CvarInitInput() {
	cmd.AddCommand("+moveup", IN_UpDown)
	cmd.AddCommand("-moveup", IN_UpUp)
	cmd.AddCommand("+movedown", IN_DownDown)
	cmd.AddCommand("-movedown", IN_DownUp)
	cmd.AddCommand("+forward", IN_ForwardDown)
	cmd.AddCommand("-forward", IN_ForwardUp)
	cmd.AddCommand("+back", IN_BackDown)
	cmd.AddCommand("-back", IN_BackUp)
	cmd.AddCommand("+moveleft", IN_MoveleftDown)
	cmd.AddCommand("-moveleft", IN_MoveleftUp)
	cmd.AddCommand("+moveright", IN_MoverightDown)
	cmd.AddCommand("-moveright", IN_MoverightUp)
	cmd.AddCommand("+attack", IN_AttackDown)
	cmd.AddCommand("-attack", IN_AttackUp)
	cmd.AddCommand("+use", IN_UseDown)
	cmd.AddCommand("-use", IN_UseUp)
	cmd.AddCommand("+jump", c.IN_JumpDown)
	cmd.AddCommand("-jump", IN_JumpUp)
	cmd.AddCommand("impulse", IN_Impulse)
	cmd.AddCommand("+weapon", IN_WeaponDown)
	cmd.AddCommand("-weapon", IN_WeaponUp)
	cmd.AddCommand("rotate", c.CL_Rotate_f)

	cvar.SetGroup(cvar.GroupInputKeyboard)
	cvar.Register(&cl_weaponswitch)
	cvar.Register(&cl_weaponfire)
	cvar.Register(&cl_smartjump)
	cvar.Register(&cl_upspeed)
	cvar.Register(&cl_forwardspeed)
	cvar.Register(&cl_backspeed)
	cvar.Register(&cl_sidespeed)

	cvar.SetGroup(cvar.GroupNetwork)
	cvar.Register(&cl_nodelta)
	cvar.Register(&cl_c2sImpulseBackup)
	cvar.Register(&cl_c2spps)

	cvar.ResetGroup()
}
