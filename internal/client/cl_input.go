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

package client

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
type Button struct {
	Down  [2]int // key nums holding it down
	State int    // low bit is down state
}

var weaponFire = cvar.Var{Name: "cl_weaponfire", Default: "1"}
var weaponSwitch = cvar.Var{Name: "cl_weaponswitch", Default: "2 1"}

var noDelta = cvar.Var{Name: "cl_nodelta", Default: "0"}
var c2sPPS = cvar.Var{Name: "cl_c2spps", Default: "0"}
var c2sImpulseBackup = cvar.Var{Name: "cl_c2sImpulseBackup", Default: "3"}
var smartJump = cvar.Var{Name: "cl_smartjump", Default: "1"}

var upSpeed = cvar.Var{Name: "cl_upspeed", Default: "400"}
var forwardSpeed = cvar.Var{Name: "cl_forwardspeed", Default: "400", Flags: cvar.Archive}
var backSpeed = cvar.Var{Name: "cl_backspeed", Default: "400", Flags: cvar.Archive}
var sideSpeed = cvar.Var{Name: "cl_sidespeed", Default: "400", Flags: cvar.Archive}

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

func (c *Client) checkMovementRuleset() bool {
	// Ugliest hack in the world
	if c.allowMovementScripts() {
		return true
	}

	if qtext.Atoi(qtext.Argv(2)) != c.MovementKey {
		console.Printf("Movement scripts disallowed by ruleset\n")
		return false
	}

	return true
}

func keyDown(b *Button) {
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

func keyUp(b *Button) {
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
func keyState(key *Button) float32 {
	val := float32(qmath.Btoi(key.State != 0))
	key.State &= 1 // clear impulses
	return val
}

func (c *Client) updateForwardSpeed() {
	if c.Session.Conn != nil {
		speed := forwardSpeed.Float()*keyState(&c.ForwardButton) - backSpeed.Float()*keyState(&c.BackButton)
		NetQW_SetForwardSpeed(c.Session.Conn, speed)
	}
}

func (c *Client) updateSideSpeed() {
	if c.Session.Conn != nil {
		speed := sideSpeed.Float()*keyState(&c.MoveRightButton) - sideSpeed.Float()*keyState(&c.MoveLeftButton)
		NetQW_SetSideSpeed(c.Session.Conn, speed)
	}
}

func (c *Client) updateUpSpeed() {
	if c.Session.Conn != nil {
		speed := upSpeed.Float()*keyState(&c.UpButton) - upSpeed.Float()*keyState(&c.DownButton)
		NetQW_SetUpSpeed(c.Session.Conn, speed)
	}
}

func (c *Client) upDown()   { keyDown(&c.UpButton); c.updateUpSpeed() }
func (c *Client) upUp()     { keyUp(&c.UpButton); c.updateUpSpeed() }
func (c *Client) downDown() { keyDown(&c.DownButton); c.updateUpSpeed() }
func (c *Client) downUp()   { keyUp(&c.DownButton); c.updateUpSpeed() }

func (c *Client) forwardDown() {
	if c.checkMovementRuleset() {
		keyDown(&c.ForwardButton)
		c.updateForwardSpeed()
	}
}

func (c *Client) forwardUp() {
	if c.checkMovementRuleset() {
		keyUp(&c.ForwardButton)
		c.updateForwardSpeed()
	}
}

func (c *Client) backDown() {
	if c.checkMovementRuleset() {
		keyDown(&c.BackButton)
		c.updateForwardSpeed()
	}
}

func (c *Client) backUp() {
	if c.checkMovementRuleset() {
		keyUp(&c.BackButton)
		c.updateForwardSpeed()
	}
}

func (c *Client) moveLeftDown() {
	if c.checkMovementRuleset() {
		keyDown(&c.MoveLeftButton)
		c.updateSideSpeed()
	}
}

func (c *Client) moveLeftUp() {
	if c.checkMovementRuleset() {
		keyUp(&c.MoveLeftButton)
		c.updateSideSpeed()
	}
}

func (c *Client) moveRightDown() {
	if c.checkMovementRuleset() {
		keyDown(&c.MoveRightButton)
		c.updateSideSpeed()
	}
}

func (c *Client) moveRightUp() {
	if c.checkMovementRuleset() {
		keyUp(&c.MoveRightButton)
		c.updateSideSpeed()
	}
}

var weaponIndex = [8]uint16{
	protocol.ItemAxe,
	protocol.ItemShotgun,
	protocol.ItemSuperShotgun,
	protocol.ItemNailgun,
	protocol.ItemSuperNailgun,
	protocol.ItemGrenadeLauncher,
	protocol.ItemRocketLauncher,
	protocol.ItemLightning,
}

var ammoIndex = [8]struct {
	statIndex byte
	minAmount byte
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

func (c *Client) weaponAvailable(index int) bool {
	if index < 1 || index > 8 {
		return false
	}

	index--

	if c.Game.Stats[protocol.StatItems]&int(weaponIndex[index]) != 0 && c.Game.Stats[ammoIndex[index].statIndex] >= int(ammoIndex[index].minAmount) {
		return true
	}

	return false
}

func (c *Client) weaponFallback() {
	weapon := 0
	for i := 0; i < len(c.idleWeaponList) && c.idleWeaponList[i] != 0; i++ {
		if c.weaponAvailable(int(c.idleWeaponList[i])) {
			weapon = int(c.idleWeaponList[i])
			break
		}
	}

	if weapon != 0 {
		if c.Session.Conn != nil {
			NetQW_SetImpulse(c.Session.Conn, weapon)
		} else {
			c.otherImpulse = weapon
		}
	}
}

func (c *Client) attackDown() {
	if c.PreselectedWeapon != 0 {
		c.impulse = c.PreselectedWeapon
	}

	keyDown(&c.AttackButton)

	if c.Session.Conn != nil {
		c.attackOutgoingSequence = NetQW_ButtonDown(c.Session.Conn, 0, c.PreselectedWeapon)
	} else {
		c.attackOutgoingSequence = uint(c.Session.NetChan.OutgoingSequence)
	}
}

func (c *Client) attackUp() {
	keyUp(&c.AttackButton)

	if c.PreselectedWeapon != 0 {
		c.weaponFallback()
	}

	if c.Session.Conn != nil {
		NetQW_ButtonUp(c.Session.Conn, 0)
	}
}

func (c *Client) useDown() {
	keyDown(&c.UseButton)

	if c.Session.Conn != nil {
		NetQW_ButtonDown(c.Session.Conn, 2, 0)
	}
}

func (c *Client) useUp() {
	keyUp(&c.UseButton)

	if c.Session.Conn != nil {
		NetQW_ButtonUp(c.Session.Conn, 2)
	}
}

func (c *Client) weaponDown() {
	if qtext.Argc() < 2 {
		console.Printf("Usage: +weapon <weapon preference list>\n")
		return
	}

	idleindex := 0
	weapon := 0

	for index, max := 1, qtext.Argc(); index < max; index++ {
		num := qtext.ParseInt(qtext.Argv(index))
		if num < 0 {
			if idleindex < len(c.idleWeaponList) {
				c.idleWeaponList[idleindex] = byte(-num)
				idleindex++
			}
		} else {
			if weapon == 0 {
				if c.weaponAvailable(num) {
					weapon = num
				}
			}
		}
	}

	if weapon == 0 && (weaponFire.Float() == 0 || (c.Game.Stats[protocol.StatHealth] > 0 && c.Game.Intermission == 0)) {
		return
	}

	if idleindex == 0 {
		qtext.Tokenize(weaponSwitch.String())
		for index, max := 0, qtext.Argc(); index < max; index++ {
			num := qtext.ParseInt(qtext.Argv(index))
			if idleindex < len(c.idleWeaponList) {
				c.idleWeaponList[idleindex] = byte(num)
				idleindex++
			}
		}
	}

	if idleindex < len(c.idleWeaponList) {
		c.idleWeaponList[idleindex] = 0
	}

	if weaponFire.Float() != 0 {
		keyDown(&c.AttackButton)
		if c.Session.Conn != nil {
			NetQW_ButtonDown(c.Session.Conn, 0, weapon)
		} else {
			c.impulse = weapon
		}
	} else {
		c.PreselectedWeapon = weapon
	}
}

func (c *Client) weaponUp() {
	if weaponFire.Float() == 0 {
		return
	}

	keyUp(&c.AttackButton)

	if c.Session.Conn != nil {
		NetQW_ButtonUp(c.Session.Conn, 0)
	}

	c.weaponFallback()
}

func (c *Client) jumpDown() {
	condition := c.Session.State == Active && smartJump.Float() != 0

	if condition && c.Game.Stats[protocol.StatHealth] > 0 &&
		!c.Session.DemoPlayback && c.Game.Spectator == 0 &&
		c.Game.waterLevel >= 2 &&
		(!c.Game.TeamFortress || c.ForwardButton.State&1 == 0) {
		c.upDown()
	} else if condition && c.Game.Spectator != 0 && c.TrackNum() == -1 {
		c.upDown()
	} else {
		if c.Session.Conn != nil {
			NetQW_ButtonDown(c.Session.Conn, 1, 0)
		}
		keyDown(&c.JumpButton)
	}
}

func (c *Client) jumpUp() {
	if smartJump.Float() != 0 {
		c.upUp()
	}

	keyUp(&c.JumpButton)

	if c.Session.Conn != nil {
		NetQW_ButtonUp(c.Session.Conn, 1)
	}
}

// Tonik -->
func (c *Client) impulseCommand() {
	best := qtext.ParseInt(qtext.Argv(1))

	if best >= 1 && best <= 8 {
		c.PreselectedWeapon = 0
	}

	if qtext.Argc() > 2 {
		best = 0
		for i := qtext.Argc() - 1; i > 0; i-- {
			imp := qtext.ParseInt(qtext.Argv(i))
			if c.weaponAvailable(imp) {
				best = imp
			}
		}
	}

	if best != 0 {
		if c.Session.Conn != nil {
			NetQW_SetImpulse(c.Session.Conn, best)
		} else {
			c.impulse = best
		}
	}
}

// <-- Tonik

//==========================================================================

func (c *Client) rotateCommand() {
	var angles qmath.Vec3

	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <degrees>\n", qtext.Argv(0))
		return
	}

	if c.Game.fpd&fpdLimitYaw != 0 || !c.allowRJScripts() {
		return
	}

	angles[qmath.Pitch] = 0
	angles[qmath.Roll] = 0
	angles[qmath.Yaw] = float32(qtext.Atof(qtext.Argv(1)))

	c.mouse.AddAngles(angles)
}

// Send the intended movement message to the server
func (c *Client) baseMove(cmd *protocol.UserCmd) {
	*cmd = protocol.UserCmd{}

	cmd.Angles = c.Game.viewAngles

	cmd.SideMove = int16(float32(cmd.SideMove) + sideSpeed.Float()*keyState(&c.MoveRightButton))
	cmd.SideMove = int16(float32(cmd.SideMove) - sideSpeed.Float()*keyState(&c.MoveLeftButton))

	cmd.UpMove = int16(float32(cmd.UpMove) + upSpeed.Float()*keyState(&c.UpButton))
	cmd.UpMove = int16(float32(cmd.UpMove) - upSpeed.Float()*keyState(&c.DownButton))

	cmd.ForwardMove = int16(float32(cmd.ForwardMove) + forwardSpeed.Float()*keyState(&c.ForwardButton))
	cmd.ForwardMove = int16(float32(cmd.ForwardMove) - backSpeed.Float()*keyState(&c.BackButton))
}

func makeShort(i int) int16 {
	if i < -32768 {
		i = -32768
	}
	if i > 32767 {
		i = 32767
	}
	return int16(i)
}

func (c *Client) finishMove(cmd *protocol.UserCmd) {
	var frametime float32

	if c.movieCapturing() && movieSteadyCam.Float() != 0 {
		if movieFPS.Float() > 0 {
			frametime = float32(1.0 / float64(movieFPS.Float()))
		} else {
			frametime = float32(1 / 30.0)
		}
	} else {
		frametime = float32(c.Session.TrueFrameTime)
	}

	// figure button bits
	if c.AttackButton.State&3 != 0 {
		cmd.Buttons |= 1
	}
	c.AttackButton.State &^= 2

	if c.JumpButton.State&3 != 0 {
		cmd.Buttons |= 2
	}
	c.JumpButton.State &^= 2

	if c.UseButton.State&3 != 0 {
		cmd.Buttons |= 4
	}
	c.UseButton.State &^= 2

	// send milliseconds of time to apply the move
	c.extraMsec += float64(frametime * 1000)
	ms := int(c.extraMsec)
	c.extraMsec -= float64(ms)
	if ms > 250 {
		ms = 100 // time was unreasonable
	}
	cmd.Msec = byte(ms)

	cmd.Angles = c.Game.viewAngles

	if c.impulse != 0 {
		cmd.Impulse = byte(c.impulse)
		c.impulse = 0
	} else if c.otherImpulse != 0 {
		cmd.Impulse = byte(c.otherImpulse)
		c.otherImpulse = 0
	}

	// chop down so no extra bits are kept that the server wouldn't get
	cmd.ForwardMove = makeShort(int(cmd.ForwardMove))
	cmd.SideMove = makeShort(int(cmd.SideMove))
	cmd.UpMove = makeShort(int(cmd.UpMove))

	for i := 0; i < 3; i++ {
		cmd.Angles[i] = float32(float64(qmath.Rint(float64(cmd.Angles[i])*65536.0/360.0)&65535) * (360.0 / 65536.0))
	}
}

func (c *Client) RegisterInput() {
	cmd.AddCommand("+moveup", c.upDown)
	cmd.AddCommand("-moveup", c.upUp)
	cmd.AddCommand("+movedown", c.downDown)
	cmd.AddCommand("-movedown", c.downUp)
	cmd.AddCommand("+forward", c.forwardDown)
	cmd.AddCommand("-forward", c.forwardUp)
	cmd.AddCommand("+back", c.backDown)
	cmd.AddCommand("-back", c.backUp)
	cmd.AddCommand("+moveleft", c.moveLeftDown)
	cmd.AddCommand("-moveleft", c.moveLeftUp)
	cmd.AddCommand("+moveright", c.moveRightDown)
	cmd.AddCommand("-moveright", c.moveRightUp)
	cmd.AddCommand("+attack", c.attackDown)
	cmd.AddCommand("-attack", c.attackUp)
	cmd.AddCommand("+use", c.useDown)
	cmd.AddCommand("-use", c.useUp)
	cmd.AddCommand("+jump", c.jumpDown)
	cmd.AddCommand("-jump", c.jumpUp)
	cmd.AddCommand("impulse", c.impulseCommand)
	cmd.AddCommand("+weapon", c.weaponDown)
	cmd.AddCommand("-weapon", c.weaponUp)
	cmd.AddCommand("rotate", c.rotateCommand)

	cvar.SetGroup(cvar.GroupInputKeyboard)
	cvar.Register(&weaponSwitch)
	cvar.Register(&weaponFire)
	cvar.Register(&smartJump)
	cvar.Register(&upSpeed)
	cvar.Register(&forwardSpeed)
	cvar.Register(&backSpeed)
	cvar.Register(&sideSpeed)

	cvar.SetGroup(cvar.GroupNetwork)
	cvar.Register(&noDelta)
	cvar.Register(&c2sImpulseBackup)
	cvar.Register(&c2sPPS)

	cvar.ResetGroup()
}
