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
type Kbutton_t struct {
	Down  [2]int // key nums holding it down
	State int    // low bit is down state
}

var cl_weaponfire = cvar.Var{Name: "cl_weaponfire", Default: "1"}
var cl_weaponswitch = cvar.Var{Name: "cl_weaponswitch", Default: "2 1"}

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

func (c *Client) checkmovementruleset() bool {
	// Ugliest hack in the world
	if c.Ruleset_AllowMovementScripts() {
		return true
	}

	if qtext.Atoi(qtext.Argv(2)) != c.Movementkey {
		console.Printf("Movement scripts disallowed by ruleset\n")
		return false
	}

	return true
}

func KeyDown(b *Kbutton_t) {
	var k int

	c := qtext.Argv(1)
	if c != "" {
		k = qtext.Atoi(c)
	} else {
		k = -1 // typed manually at the console for continuous down
	}

	if k == b.Down[0] || k == b.Down[1] {
		return // repeating key
	}

	if b.Down[0] == 0 {
		b.Down[0] = k
	} else if b.Down[1] == 0 {
		b.Down[1] = k
	} else {
		console.Printf("Three keys down for a button!\n")
		return
	}

	if b.State&1 != 0 {
		return // still down
	}
	b.State |= 1 + 2 // down + impulse down
}

func KeyUp(b *Kbutton_t) {
	var k int

	c := qtext.Argv(1)
	if c != "" {
		k = qtext.Atoi(c)
	} else {
		// typed manually at the console, assume for unsticking, so clear all
		b.Down[0] = 0
		b.Down[1] = 0
		b.State &^= 1
		return
	}

	if b.Down[0] == k {
		b.Down[0] = 0
	} else if b.Down[1] == k {
		b.Down[1] = 0
	} else {
		return // key up without coresponding down (menu pass through)
	}
	if b.Down[0] != 0 || b.Down[1] != 0 {
		return // some other key is still holding it down
	}

	if b.State&1 == 0 {
		return // still up (this should not happen)
	}
	b.State &^= 1 // now up
}

// Returns 1 if a key is pressed, 0 otherwise.
func CL_KeyState(key *Kbutton_t) float32 {
	val := float32(qmath.Btoi(key.State != 0))
	key.State &= 1 // clear impulses
	return val
}

func (c *Client) UpdateNetQWForwardSpeed() {
	if c.Cls.Netqw != nil {
		speed := cl_forwardspeed.Float()*CL_KeyState(&c.In_forward) - cl_backspeed.Float()*CL_KeyState(&c.In_back)
		NetQW_SetForwardSpeed(c.Cls.Netqw, speed)
	}
}

func (c *Client) UpdateNetQWSideSpeed() {
	if c.Cls.Netqw != nil {
		speed := cl_sidespeed.Float()*CL_KeyState(&c.In_moveright) - cl_sidespeed.Float()*CL_KeyState(&c.In_moveleft)
		NetQW_SetSideSpeed(c.Cls.Netqw, speed)
	}
}

func (c *Client) UpdateNetQWUpSpeed() {
	if c.Cls.Netqw != nil {
		speed := cl_upspeed.Float()*CL_KeyState(&c.In_up) - cl_upspeed.Float()*CL_KeyState(&c.In_down)
		NetQW_SetUpSpeed(c.Cls.Netqw, speed)
	}
}

func (c *Client) IN_UpDown()   { KeyDown(&c.In_up); c.UpdateNetQWUpSpeed() }
func (c *Client) IN_UpUp()     { KeyUp(&c.In_up); c.UpdateNetQWUpSpeed() }
func (c *Client) IN_DownDown() { KeyDown(&c.In_down); c.UpdateNetQWUpSpeed() }
func (c *Client) IN_DownUp()   { KeyUp(&c.In_down); c.UpdateNetQWUpSpeed() }

func (c *Client) IN_ForwardDown() {
	if c.checkmovementruleset() {
		KeyDown(&c.In_forward)
		c.UpdateNetQWForwardSpeed()
	}
}

func (c *Client) IN_ForwardUp() {
	if c.checkmovementruleset() {
		KeyUp(&c.In_forward)
		c.UpdateNetQWForwardSpeed()
	}
}

func (c *Client) IN_BackDown() {
	if c.checkmovementruleset() {
		KeyDown(&c.In_back)
		c.UpdateNetQWForwardSpeed()
	}
}

func (c *Client) IN_BackUp() {
	if c.checkmovementruleset() {
		KeyUp(&c.In_back)
		c.UpdateNetQWForwardSpeed()
	}
}

func (c *Client) IN_MoveleftDown() {
	if c.checkmovementruleset() {
		KeyDown(&c.In_moveleft)
		c.UpdateNetQWSideSpeed()
	}
}

func (c *Client) IN_MoveleftUp() {
	if c.checkmovementruleset() {
		KeyUp(&c.In_moveleft)
		c.UpdateNetQWSideSpeed()
	}
}

func (c *Client) IN_MoverightDown() {
	if c.checkmovementruleset() {
		KeyDown(&c.In_moveright)
		c.UpdateNetQWSideSpeed()
	}
}

func (c *Client) IN_MoverightUp() {
	if c.checkmovementruleset() {
		KeyUp(&c.In_moveright)
		c.UpdateNetQWSideSpeed()
	}
}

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

func (c *Client) CheckWeaponAvailable(index int) bool {
	if index < 1 || index > 8 {
		return false
	}

	index--

	if c.Cl.Stats[protocol.StatItems]&int(weaponindex[index]) != 0 && c.Cl.Stats[ammoindex[index].statindex] >= int(ammoindex[index].minamount) {
		return true
	}

	return false
}

func (c *Client) WeaponFallback() {
	weapon := 0
	for i := 0; i < len(c.idleweaponlist) && c.idleweaponlist[i] != 0; i++ {
		if c.CheckWeaponAvailable(int(c.idleweaponlist[i])) {
			weapon = int(c.idleweaponlist[i])
			break
		}
	}

	if weapon != 0 {
		if c.Cls.Netqw != nil {
			NetQW_SetImpulse(c.Cls.Netqw, weapon)
		} else {
			c.in_otherimpulse = weapon
		}
	}
}

func (c *Client) IN_AttackDown() {
	if c.Cl_preselectedweapon != 0 {
		c.in_impulse = c.Cl_preselectedweapon
	}

	KeyDown(&c.In_attack)

	if c.Cls.Netqw != nil {
		c.attack_outgoing_sequence = NetQW_ButtonDown(c.Cls.Netqw, 0, c.Cl_preselectedweapon)
	} else {
		c.attack_outgoing_sequence = uint(c.Cls.Netchan.OutgoingSequence)
	}
}

func (c *Client) IN_AttackUp() {
	KeyUp(&c.In_attack)

	if c.Cl_preselectedweapon != 0 {
		c.WeaponFallback()
	}

	if c.Cls.Netqw != nil {
		NetQW_ButtonUp(c.Cls.Netqw, 0)
	}
}

func (c *Client) IN_UseDown() {
	KeyDown(&c.In_use)

	if c.Cls.Netqw != nil {
		NetQW_ButtonDown(c.Cls.Netqw, 2, 0)
	}
}

func (c *Client) IN_UseUp() {
	KeyUp(&c.In_use)

	if c.Cls.Netqw != nil {
		NetQW_ButtonUp(c.Cls.Netqw, 2)
	}
}

func (c *Client) IN_WeaponDown() {
	if qtext.Argc() < 2 {
		console.Printf("Usage: +weapon <weapon preference list>\n")
		return
	}

	idleindex := 0
	weapon := 0

	for index, max := 1, qtext.Argc(); index < max; index++ {
		num := qtext.ParseInt(qtext.Argv(index))
		if num < 0 {
			if idleindex < len(c.idleweaponlist) {
				c.idleweaponlist[idleindex] = byte(-num)
				idleindex++
			}
		} else {
			if weapon == 0 {
				if c.CheckWeaponAvailable(num) {
					weapon = num
				}
			}
		}
	}

	if weapon == 0 && (cl_weaponfire.Float() == 0 || (c.Cl.Stats[protocol.StatHealth] > 0 && c.Cl.Intermission == 0)) {
		return
	}

	if idleindex == 0 {
		qtext.Tokenize(cl_weaponswitch.String())
		for index, max := 0, qtext.Argc(); index < max; index++ {
			num := qtext.ParseInt(qtext.Argv(index))
			if idleindex < len(c.idleweaponlist) {
				c.idleweaponlist[idleindex] = byte(num)
				idleindex++
			}
		}
	}

	if idleindex < len(c.idleweaponlist) {
		c.idleweaponlist[idleindex] = 0
	}

	if cl_weaponfire.Float() != 0 {
		KeyDown(&c.In_attack)
		if c.Cls.Netqw != nil {
			NetQW_ButtonDown(c.Cls.Netqw, 0, weapon)
		} else {
			c.in_impulse = weapon
		}
	} else {
		c.Cl_preselectedweapon = weapon
	}
}

func (c *Client) IN_WeaponUp() {
	if cl_weaponfire.Float() == 0 {
		return
	}

	KeyUp(&c.In_attack)

	if c.Cls.Netqw != nil {
		NetQW_ButtonUp(c.Cls.Netqw, 0)
	}

	c.WeaponFallback()
}

func (c *Client) IN_JumpDown() {
	condition := c.Cls.State == Ca_active && cl_smartjump.Float() != 0

	if condition && c.Cl.Stats[protocol.StatHealth] > 0 &&
		!c.Cls.Demoplayback && c.Cl.Spectator == 0 &&
		c.Cl.waterlevel >= 2 &&
		(!c.Cl.Teamfortress || c.In_forward.State&1 == 0) {
		c.IN_UpDown()
	} else if condition && c.Cl.Spectator != 0 && c.Cam_TrackNum() == -1 {
		c.IN_UpDown()
	} else {
		if c.Cls.Netqw != nil {
			NetQW_ButtonDown(c.Cls.Netqw, 1, 0)
		}
		KeyDown(&c.In_jump)
	}
}

func (c *Client) IN_JumpUp() {
	if cl_smartjump.Float() != 0 {
		c.IN_UpUp()
	}

	KeyUp(&c.In_jump)

	if c.Cls.Netqw != nil {
		NetQW_ButtonUp(c.Cls.Netqw, 1)
	}
}

// Tonik -->
func (c *Client) IN_Impulse() {
	best := qtext.ParseInt(qtext.Argv(1))

	if best >= 1 && best <= 8 {
		c.Cl_preselectedweapon = 0
	}

	if qtext.Argc() > 2 {
		best = 0
		for i := qtext.Argc() - 1; i > 0; i-- {
			imp := qtext.ParseInt(qtext.Argv(i))
			if c.CheckWeaponAvailable(imp) {
				best = imp
			}
		}
	}

	if best != 0 {
		if c.Cls.Netqw != nil {
			NetQW_SetImpulse(c.Cls.Netqw, best)
		} else {
			c.in_impulse = best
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

	if c.Cl.fpd&FPD_LIMIT_YAW != 0 || !c.Ruleset_AllowRJScripts() {
		return
	}

	angles[qmath.Pitch] = 0
	angles[qmath.Roll] = 0
	angles[qmath.Yaw] = float32(qtext.Atof(qtext.Argv(1)))

	c.mouse.AddAngles(angles)
}

// Send the intended movement message to the server
func (c *Client) CL_BaseMove(cmd *protocol.UserCmd) {
	*cmd = protocol.UserCmd{}

	cmd.Angles = c.Cl.viewangles

	cmd.SideMove = int16(float32(cmd.SideMove) + cl_sidespeed.Float()*CL_KeyState(&c.In_moveright))
	cmd.SideMove = int16(float32(cmd.SideMove) - cl_sidespeed.Float()*CL_KeyState(&c.In_moveleft))

	cmd.UpMove = int16(float32(cmd.UpMove) + cl_upspeed.Float()*CL_KeyState(&c.In_up))
	cmd.UpMove = int16(float32(cmd.UpMove) - cl_upspeed.Float()*CL_KeyState(&c.In_down))

	cmd.ForwardMove = int16(float32(cmd.ForwardMove) + cl_forwardspeed.Float()*CL_KeyState(&c.In_forward))
	cmd.ForwardMove = int16(float32(cmd.ForwardMove) - cl_backspeed.Float()*CL_KeyState(&c.In_back))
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

func (c *Client) CL_FinishMove(cmd *protocol.UserCmd) {
	var frametime float32

	if c.Movie_IsCapturing() && movie_steadycam.Float() != 0 {
		if movie_fps.Float() > 0 {
			frametime = float32(1.0 / float64(movie_fps.Float()))
		} else {
			frametime = float32(1 / 30.0)
		}
	} else {
		frametime = float32(c.Cls.Trueframetime)
	}

	// figure button bits
	if c.In_attack.State&3 != 0 {
		cmd.Buttons |= 1
	}
	c.In_attack.State &^= 2

	if c.In_jump.State&3 != 0 {
		cmd.Buttons |= 2
	}
	c.In_jump.State &^= 2

	if c.In_use.State&3 != 0 {
		cmd.Buttons |= 4
	}
	c.In_use.State &^= 2

	// send milliseconds of time to apply the move
	c.cl_extramsec += float64(frametime * 1000)
	ms := int(c.cl_extramsec)
	c.cl_extramsec -= float64(ms)
	if ms > 250 {
		ms = 100 // time was unreasonable
	}
	cmd.Msec = byte(ms)

	cmd.Angles = c.Cl.viewangles

	if c.in_impulse != 0 {
		cmd.Impulse = byte(c.in_impulse)
		c.in_impulse = 0
	} else if c.in_otherimpulse != 0 {
		cmd.Impulse = byte(c.in_otherimpulse)
		c.in_otherimpulse = 0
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
	cmd.AddCommand("+moveup", c.IN_UpDown)
	cmd.AddCommand("-moveup", c.IN_UpUp)
	cmd.AddCommand("+movedown", c.IN_DownDown)
	cmd.AddCommand("-movedown", c.IN_DownUp)
	cmd.AddCommand("+forward", c.IN_ForwardDown)
	cmd.AddCommand("-forward", c.IN_ForwardUp)
	cmd.AddCommand("+back", c.IN_BackDown)
	cmd.AddCommand("-back", c.IN_BackUp)
	cmd.AddCommand("+moveleft", c.IN_MoveleftDown)
	cmd.AddCommand("-moveleft", c.IN_MoveleftUp)
	cmd.AddCommand("+moveright", c.IN_MoverightDown)
	cmd.AddCommand("-moveright", c.IN_MoverightUp)
	cmd.AddCommand("+attack", c.IN_AttackDown)
	cmd.AddCommand("-attack", c.IN_AttackUp)
	cmd.AddCommand("+use", c.IN_UseDown)
	cmd.AddCommand("-use", c.IN_UseUp)
	cmd.AddCommand("+jump", c.IN_JumpDown)
	cmd.AddCommand("-jump", c.IN_JumpUp)
	cmd.AddCommand("impulse", c.IN_Impulse)
	cmd.AddCommand("+weapon", c.IN_WeaponDown)
	cmd.AddCommand("-weapon", c.IN_WeaponUp)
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
