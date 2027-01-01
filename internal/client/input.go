// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

package client

import (
	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
)

// Input is the player's side of the controls: the movement and action
// buttons, the weapon choice and the impulses waiting for the next command.
type Input struct {
	game    *Game
	session *Session
	ruleset *ruleset
	camera  *Camera
	mouse   *input.Mouse
	movie   *movie

	MovementKey int // drawn anew every frame and passed along by key presses

	PreselectedWeapon      int
	ForwardButton          Button
	BackButton             Button
	MoveLeftButton         Button
	MoveRightButton        Button
	UseButton              Button
	JumpButton             Button
	AttackButton           Button
	UpButton               Button
	DownButton             Button
	impulse                int
	otherImpulse           int
	idleWeaponList         [8]byte
	attackOutgoingSequence uint
	extraMsec              float64
}

// Button is a movement or action button: the two keys that may hold it down
// and its state.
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

func (in *Input) checkMovementRuleset() bool {
	// Ugliest hack in the world
	if in.ruleset.movementScripts {
		return true
	}

	if qtext.Atoi(qtext.Argv(2)) != in.MovementKey {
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
		// typed manually at the console, probably to unstick the key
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

func (in *Input) updateForwardSpeed() {
	if in.session.Conn != nil {
		speed := forwardSpeed.Float()*keyState(&in.ForwardButton) - backSpeed.Float()*keyState(&in.BackButton)
		in.session.Conn.setForwardSpeed(speed)
	}
}

func (in *Input) updateSideSpeed() {
	if in.session.Conn != nil {
		speed := sideSpeed.Float()*keyState(&in.MoveRightButton) - sideSpeed.Float()*keyState(&in.MoveLeftButton)
		in.session.Conn.setSideSpeed(speed)
	}
}

func (in *Input) updateUpSpeed() {
	if in.session.Conn != nil {
		speed := upSpeed.Float()*keyState(&in.UpButton) - upSpeed.Float()*keyState(&in.DownButton)
		in.session.Conn.setUpSpeed(speed)
	}
}

func (in *Input) upDown()   { keyDown(&in.UpButton); in.updateUpSpeed() }
func (in *Input) upUp()     { keyUp(&in.UpButton); in.updateUpSpeed() }
func (in *Input) downDown() { keyDown(&in.DownButton); in.updateUpSpeed() }
func (in *Input) downUp()   { keyUp(&in.DownButton); in.updateUpSpeed() }

func (in *Input) forwardDown() {
	if in.checkMovementRuleset() {
		keyDown(&in.ForwardButton)
		in.updateForwardSpeed()
	}
}

func (in *Input) forwardUp() {
	if in.checkMovementRuleset() {
		keyUp(&in.ForwardButton)
		in.updateForwardSpeed()
	}
}

func (in *Input) backDown() {
	if in.checkMovementRuleset() {
		keyDown(&in.BackButton)
		in.updateForwardSpeed()
	}
}

func (in *Input) backUp() {
	if in.checkMovementRuleset() {
		keyUp(&in.BackButton)
		in.updateForwardSpeed()
	}
}

func (in *Input) moveLeftDown() {
	if in.checkMovementRuleset() {
		keyDown(&in.MoveLeftButton)
		in.updateSideSpeed()
	}
}

func (in *Input) moveLeftUp() {
	if in.checkMovementRuleset() {
		keyUp(&in.MoveLeftButton)
		in.updateSideSpeed()
	}
}

func (in *Input) moveRightDown() {
	if in.checkMovementRuleset() {
		keyDown(&in.MoveRightButton)
		in.updateSideSpeed()
	}
}

func (in *Input) moveRightUp() {
	if in.checkMovementRuleset() {
		keyUp(&in.MoveRightButton)
		in.updateSideSpeed()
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

func (in *Input) weaponAvailable(index int) bool {
	if index < 1 || index > 8 {
		return false
	}

	index--

	if in.game.Stats[protocol.StatItems]&int(weaponIndex[index]) != 0 && in.game.Stats[ammoIndex[index].statIndex] >= int(ammoIndex[index].minAmount) {
		return true
	}

	return false
}

func (in *Input) weaponFallback() {
	weapon := 0
	for i := 0; i < len(in.idleWeaponList) && in.idleWeaponList[i] != 0; i++ {
		if in.weaponAvailable(int(in.idleWeaponList[i])) {
			weapon = int(in.idleWeaponList[i])
			break
		}
	}

	if weapon != 0 {
		if in.session.Conn != nil {
			in.session.Conn.setImpulse(weapon)
		} else {
			in.otherImpulse = weapon
		}
	}
}

func (in *Input) attackDown() {
	if in.PreselectedWeapon != 0 {
		in.impulse = in.PreselectedWeapon
	}

	keyDown(&in.AttackButton)

	if in.session.Conn != nil {
		in.attackOutgoingSequence = in.session.Conn.buttonDown(0, in.PreselectedWeapon)
	} else {
		in.attackOutgoingSequence = uint(in.session.NetChan.OutgoingSequence)
	}
}

func (in *Input) attackUp() {
	keyUp(&in.AttackButton)

	if in.PreselectedWeapon != 0 {
		in.weaponFallback()
	}

	if in.session.Conn != nil {
		in.session.Conn.buttonUp(0)
	}
}

func (in *Input) useDown() {
	keyDown(&in.UseButton)

	if in.session.Conn != nil {
		in.session.Conn.buttonDown(2, 0)
	}
}

func (in *Input) useUp() {
	keyUp(&in.UseButton)

	if in.session.Conn != nil {
		in.session.Conn.buttonUp(2)
	}
}

func (in *Input) weaponDown() {
	if qtext.Argc() < 2 {
		console.Printf("Usage: +weapon <weapon preference list>\n")
		return
	}

	idleIndex := 0
	weapon := 0

	for index, max := 1, qtext.Argc(); index < max; index++ {
		num := qtext.ParseInt(qtext.Argv(index))
		if num < 0 {
			if idleIndex < len(in.idleWeaponList) {
				in.idleWeaponList[idleIndex] = byte(-num)
				idleIndex++
			}
		} else {
			if weapon == 0 {
				if in.weaponAvailable(num) {
					weapon = num
				}
			}
		}
	}

	if weapon == 0 && (weaponFire.Float() == 0 || (in.game.Stats[protocol.StatHealth] > 0 && in.game.Intermission == 0)) {
		return
	}

	if idleIndex == 0 {
		qtext.Tokenize(weaponSwitch.String())
		for index, max := 0, qtext.Argc(); index < max; index++ {
			num := qtext.ParseInt(qtext.Argv(index))
			if idleIndex < len(in.idleWeaponList) {
				in.idleWeaponList[idleIndex] = byte(num)
				idleIndex++
			}
		}
	}

	if idleIndex < len(in.idleWeaponList) {
		in.idleWeaponList[idleIndex] = 0
	}

	if weaponFire.Float() != 0 {
		keyDown(&in.AttackButton)
		if in.session.Conn != nil {
			in.session.Conn.buttonDown(0, weapon)
		} else {
			in.impulse = weapon
		}
	} else {
		in.PreselectedWeapon = weapon
	}
}

func (in *Input) weaponUp() {
	if weaponFire.Float() == 0 {
		return
	}

	keyUp(&in.AttackButton)

	if in.session.Conn != nil {
		in.session.Conn.buttonUp(0)
	}

	in.weaponFallback()
}

func (in *Input) jumpDown() {
	condition := in.session.State == Active && smartJump.Float() != 0

	if condition && in.game.Stats[protocol.StatHealth] > 0 &&
		!in.session.DemoPlayback && in.game.Spectator == 0 &&
		in.game.waterLevel >= 2 &&
		(!in.game.TeamFortress || in.ForwardButton.State&1 == 0) {
		in.upDown()
	} else if condition && in.game.Spectator != 0 && in.camera.TrackNum() == -1 {
		in.upDown()
	} else {
		if in.session.Conn != nil {
			in.session.Conn.buttonDown(1, 0)
		}
		keyDown(&in.JumpButton)
	}
}

func (in *Input) jumpUp() {
	if smartJump.Float() != 0 {
		in.upUp()
	}

	keyUp(&in.JumpButton)

	if in.session.Conn != nil {
		in.session.Conn.buttonUp(1)
	}
}

// Tonik -->
func (in *Input) impulseCommand() {
	best := qtext.ParseInt(qtext.Argv(1))

	if best >= 1 && best <= 8 {
		in.PreselectedWeapon = 0
	}

	if qtext.Argc() > 2 {
		best = 0
		for i := qtext.Argc() - 1; i > 0; i-- {
			imp := qtext.ParseInt(qtext.Argv(i))
			if in.weaponAvailable(imp) {
				best = imp
			}
		}
	}

	if best != 0 {
		if in.session.Conn != nil {
			in.session.Conn.setImpulse(best)
		} else {
			in.impulse = best
		}
	}
}

// <-- Tonik

func (in *Input) rotateCommand() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <degrees>\n", qtext.Argv(0))
		return
	}

	if in.game.fpd&fpdLimitYaw != 0 || !in.ruleset.rjScripts {
		return
	}

	var angles qmath.Vec3
	angles[qmath.Pitch] = 0
	angles[qmath.Roll] = 0
	angles[qmath.Yaw] = float32(qtext.Atof(qtext.Argv(1)))

	in.mouse.AddAngles(angles)
}

// Send the intended movement message to the server
func (in *Input) baseMove(cmd *protocol.UserCmd) {
	*cmd = protocol.UserCmd{}

	cmd.Angles = in.game.viewAngles

	cmd.SideMove = int16(float32(cmd.SideMove) + sideSpeed.Float()*keyState(&in.MoveRightButton))
	cmd.SideMove = int16(float32(cmd.SideMove) - sideSpeed.Float()*keyState(&in.MoveLeftButton))

	cmd.UpMove = int16(float32(cmd.UpMove) + upSpeed.Float()*keyState(&in.UpButton))
	cmd.UpMove = int16(float32(cmd.UpMove) - upSpeed.Float()*keyState(&in.DownButton))

	cmd.ForwardMove = int16(float32(cmd.ForwardMove) + forwardSpeed.Float()*keyState(&in.ForwardButton))
	cmd.ForwardMove = int16(float32(cmd.ForwardMove) - backSpeed.Float()*keyState(&in.BackButton))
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

func (in *Input) finishMove(cmd *protocol.UserCmd) {
	var frameTime float32

	if in.movie.capturing() && movieSteadyCam.Float() != 0 {
		if movieFPS.Float() > 0 {
			frameTime = float32(1.0 / float64(movieFPS.Float()))
		} else {
			frameTime = float32(1 / 30.0)
		}
	} else {
		frameTime = float32(in.session.TrueFrameTime)
	}

	// figure button bits
	if in.AttackButton.State&3 != 0 {
		cmd.Buttons |= 1
	}
	in.AttackButton.State &^= 2

	if in.JumpButton.State&3 != 0 {
		cmd.Buttons |= 2
	}
	in.JumpButton.State &^= 2

	if in.UseButton.State&3 != 0 {
		cmd.Buttons |= 4
	}
	in.UseButton.State &^= 2

	// send milliseconds of time to apply the move
	in.extraMsec += float64(frameTime * 1000)
	ms := int(in.extraMsec)
	in.extraMsec -= float64(ms)
	if ms > 250 {
		ms = 100 // time was unreasonable
	}
	cmd.Msec = byte(ms)

	cmd.Angles = in.game.viewAngles

	if in.impulse != 0 {
		cmd.Impulse = byte(in.impulse)
		in.impulse = 0
	} else if in.otherImpulse != 0 {
		cmd.Impulse = byte(in.otherImpulse)
		in.otherImpulse = 0
	}

	// chop down so no extra bits are kept that the server wouldn't get
	cmd.ForwardMove = makeShort(int(cmd.ForwardMove))
	cmd.SideMove = makeShort(int(cmd.SideMove))
	cmd.UpMove = makeShort(int(cmd.UpMove))

	for i := range 3 {
		cmd.Angles[i] = float32(float64(qmath.Rint(float64(cmd.Angles[i])*65536.0/360.0)&65535) * (360.0 / 65536.0))
	}
}

// RegisterInput registers the movement commands and their variables.
func (c *Client) RegisterInput() {
	cmd.AddCommand("+moveup", c.Input.upDown)
	cmd.AddCommand("-moveup", c.Input.upUp)
	cmd.AddCommand("+movedown", c.Input.downDown)
	cmd.AddCommand("-movedown", c.Input.downUp)
	cmd.AddCommand("+forward", c.Input.forwardDown)
	cmd.AddCommand("-forward", c.Input.forwardUp)
	cmd.AddCommand("+back", c.Input.backDown)
	cmd.AddCommand("-back", c.Input.backUp)
	cmd.AddCommand("+moveleft", c.Input.moveLeftDown)
	cmd.AddCommand("-moveleft", c.Input.moveLeftUp)
	cmd.AddCommand("+moveright", c.Input.moveRightDown)
	cmd.AddCommand("-moveright", c.Input.moveRightUp)
	cmd.AddCommand("+attack", c.Input.attackDown)
	cmd.AddCommand("-attack", c.Input.attackUp)
	cmd.AddCommand("+use", c.Input.useDown)
	cmd.AddCommand("-use", c.Input.useUp)
	cmd.AddCommand("+jump", c.Input.jumpDown)
	cmd.AddCommand("-jump", c.Input.jumpUp)
	cmd.AddCommand("impulse", c.Input.impulseCommand)
	cmd.AddCommand("+weapon", c.Input.weaponDown)
	cmd.AddCommand("-weapon", c.Input.weaponUp)
	cmd.AddCommand("rotate", c.Input.rotateCommand)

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
