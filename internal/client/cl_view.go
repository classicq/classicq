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
	"math"
	"unsafe"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
)

// cl_view.c

var ViewSize = cvar.Var{Name: "viewsize", Default: "100", Flags: cvar.Archive}
var FOV = cvar.Var{Name: "fov", Default: "115", Flags: cvar.Archive} // 10 - 140
var CenterTime = cvar.Var{Name: "scr_centertime", Default: "2"}
var rollSpeed = cvar.Var{Name: "cl_rollspeed", Default: "200"}
var rollAngle = cvar.Var{Name: "cl_rollangle", Default: "0"}

var kickTime = cvar.Var{Name: "v_kicktime", Default: "0"}
var kickRoll = cvar.Var{Name: "v_kickroll", Default: "0.6"}
var kickPitch = cvar.Var{Name: "v_kickpitch", Default: "0.6"}

var viewHeight = cvar.Var{Name: "v_viewheight", Default: "0"}

var hwBlend = cvar.Var{Name: "gl_hwblend", Default: "1"}

var Gamma = cvar.Var{Name: "gl_gamma", Default: "0.85", Flags: cvar.Archive}
var Contrast = cvar.Var{Name: "gl_contrast", Default: "1.4", Flags: cvar.Archive}

var (
	idleYawCycle   = cvar.Var{Name: "v_iyaw_cycle", Default: "2"}
	idleRollCycle  = cvar.Var{Name: "v_iroll_cycle", Default: "0.5"}
	idlePitchCycle = cvar.Var{Name: "v_ipitch_cycle", Default: "1"}
	idleYawLevel   = cvar.Var{Name: "v_iyaw_level", Default: "0.3"}
	idleRollLevel  = cvar.Var{Name: "v_iroll_level", Default: "0.1"}
	idlePitchLevel = cvar.Var{Name: "v_ipitch_level", Default: "0.3"}
	idleScale      = cvar.Var{Name: "v_idlescale", Default: "0"}
)

var contentBlend = cvar.Var{Name: "v_contentblend", Default: "0.1"}
var DamageShift = cvar.Var{Name: "v_damagecshift", Default: "0"}
var quadShift = cvar.Var{Name: "v_quadcshift", Default: "0.3"}
var suitShift = cvar.Var{Name: "v_suitcshift", Default: "0.3"}
var ringShift = cvar.Var{Name: "v_ringcshift", Default: "0.3"}
var pentShift = cvar.Var{Name: "v_pentcshift", Default: "0.3"}

var BonusFlash = cvar.Var{Name: "cl_bonusflash", Default: "0"}

func calcRoll(angles, velocity qmath.Vec3) float32 {
	var right qmath.Vec3

	qmath.AngleVectors(angles, nil, &right, nil)
	side := qmath.Dot(&velocity, &right)
	var sign float32 = 1
	if side < 0 {
		sign = -1
	}
	side = float32(math.Abs(float64(side)))

	if side < rollSpeed.Float() {
		side = side * rollAngle.Float() / rollSpeed.Float()
	} else {
		side = rollAngle.Float()
	}

	if side > 45 {
		side = 45
	}

	return side * sign
}

func (c *Client) parseDamage() {
	var from, forward, right qmath.Vec3

	armor := c.netMessage.ReadUint8()
	blood := c.netMessage.ReadUint8()
	for i := 0; i < 3; i++ {
		from[i] = c.readCoord()
	}

	count := float32(float64(blood)*0.5 + float64(armor)*0.5)
	if count < 10 {
		count = 10
	}

	c.Game.FaceAnimTime = float32(c.Game.Time + 0.2) // but sbar face into pain frame

	dmg := &c.Game.colorShifts[shiftDamage]
	dmg.percent = int(float32(dmg.percent) + 3*count)
	if dmg.percent < 0 {
		dmg.percent = 0
	}
	if dmg.percent > 150 {
		dmg.percent = 150
	}

	fraction := DamageShift.Float()
	if fraction < 0 {
		fraction = 0
	}
	if fraction > 1 {
		fraction = 1
	}
	dmg.percent = int(float32(dmg.percent) * fraction)

	if armor > blood {
		dmg.destColor[0] = 200
		dmg.destColor[1] = 100
		dmg.destColor[2] = 100
	} else if armor != 0 {
		dmg.destColor[0] = 220
		dmg.destColor[1] = 50
		dmg.destColor[2] = 50
	} else {
		dmg.destColor[0] = 255
		dmg.destColor[1] = 0
		dmg.destColor[2] = 0
	}

	// calculate view angle kicks
	from = qmath.Sub(from, c.Game.simOrigin)
	from.NormalizeFast()

	qmath.AngleVectors(c.Game.simAngles, &forward, &right, nil)

	side := qmath.Dot(&from, &right)
	c.damageRoll = count * side * kickRoll.Float()

	side = qmath.Dot(&from, &forward)
	c.damagePitch = count * side * kickPitch.Float()

	c.damageTime = kickTime.Float()
}

var shiftPercent = cvar.Var{Name: "gl_cshiftpercent", Default: "100"}
var hwGammaControl = cvar.Var{Name: "vid_hwgammacontrol", Default: "0", Flags: cvar.Archive}

func SoftGammaActive() bool {
	// SDL3 has no gamma ramps, shader gamma is the only path
	return true
}

var bobAmount = cvar.Var{Name: "cl_bob", Default: "0"}
var bobCycle = cvar.Var{Name: "cl_bobcycle", Default: "0"}
var bobUp = cvar.Var{Name: "cl_bobup", Default: "0"}
var gunKick = cvar.Var{Name: "v_gunkick", Default: "0"}
var lightShift = cvar.Var{Name: "v_dlightcshift", Default: "1"}

func (c *Client) shiftCommand() {
	// don't allow cheating in TF
	if c.Session.State >= Connected && c.Game.TeamFortress && cmd.CurrentBuffer != cmd.ServerBuffer {
		return
	}

	c.shiftEmpty.destColor[0] = qtext.Atoi(qtext.Argv(1))
	c.shiftEmpty.destColor[1] = qtext.Atoi(qtext.Argv(2))
	c.shiftEmpty.destColor[2] = qtext.Atoi(qtext.Argv(3))
	c.shiftEmpty.percent = qtext.Atoi(qtext.Argv(4))
}

func (c *Client) bonusFlashCommand() {
	if BonusFlash.Float() == 0 && cmd.CurrentBuffer == cmd.ServerBuffer {
		return
	}

	c.Game.colorShifts[shiftBonus].destColor[0] = 215
	c.Game.colorShifts[shiftBonus].destColor[1] = 186
	c.Game.colorShifts[shiftBonus].destColor[2] = 69
	c.Game.colorShifts[shiftBonus].percent = 50
}

func (c *Client) setupRGBMap(rgbmap []byte, size uint) {
	if size >= 768+1 {
		uc := rgbmap[768:]

		numbits := uint(uc[0])
		uc = uc[1:]

		numboxes := uint((1 << numbits) * (1 << numbits) * (1 << numbits) * 2)

		if size >= 768+1+numboxes {
			counts := uint(0)
			for i := uint(0); i < numboxes; i++ {
				counts += uint(uc[i])
			}

			if size >= 768+1+numboxes+counts {
				c.rgbMapCounts = make([]byte, numboxes)
				c.rgbMapOffsets = make([]uint32, numboxes)
				c.rgbMapColors = make([]byte, counts)

				counts = 0

				for i := uint(0); i < numboxes; i++ {
					c.rgbMapOffsets[i] = uint32(counts)
					counts += uint(uc[i])
				}

				copy(c.rgbMapCounts, rgbmap[768+1:768+1+numboxes])
				copy(c.rgbMapColors, rgbmap[768+1+numboxes:768+1+numboxes+counts])
			}
		}
	}
}

func (c *Client) initView() {
	c.oldGamma = 42.42
	c.oldContrast = 42.42

	rgbmap := fs.Load("gfx/rgbmap")
	if rgbmap != nil {
		c.setupRGBMap(rgbmap, uint(fs.FileSize))
	}
}

func (c *Client) RegisterView() {
	for _, v := range []*cvar.Var{&idleYawCycle, &idleRollCycle, &idlePitchCycle, &idleYawLevel, &idleRollLevel, &idlePitchLevel, &idleScale} {
		v.OnChange = c.idleChanged
	}

	cmd.AddCommand("v_cshift", c.shiftCommand)
	cmd.AddCommand("bf", c.bonusFlashCommand)

	cvar.SetGroup(cvar.GroupView)
	cvar.Register(&rollSpeed)
	cvar.Register(&rollAngle)

	cvar.Register(&idleScale)
	cvar.Register(&idleYawCycle)
	cvar.Register(&idleRollCycle)
	cvar.Register(&idlePitchCycle)
	cvar.Register(&idleYawLevel)
	cvar.Register(&idleRollLevel)
	cvar.Register(&idlePitchLevel)

	cvar.SetGroup(cvar.GroupCrosshair)
	cvar.Register(&render.CrosshairColor)
	cvar.Register(&render.Crosshair)
	cvar.Register(&render.CrosshairSize)
	cvar.Register(&render.CrossX)
	cvar.Register(&render.CrossY)

	cvar.SetGroup(cvar.GroupViewModel)
	cvar.Register(&bobAmount)
	cvar.Register(&bobCycle)
	cvar.Register(&bobUp)

	cvar.Register(&render.DrawViewModel)
	cvar.Register(&render.ViewModelSize)

	cvar.SetGroup(cvar.GroupView)
	cvar.Register(&kickTime)
	cvar.Register(&kickRoll)
	cvar.Register(&kickPitch)
	cvar.Register(&gunKick)

	cvar.Register(&viewHeight)

	cvar.SetGroup(cvar.GroupBlend)

	cvar.Register(&BonusFlash)
	cvar.Register(&contentBlend)
	cvar.Register(&DamageShift)
	cvar.Register(&quadShift)
	cvar.Register(&suitShift)
	cvar.Register(&ringShift)
	cvar.Register(&pentShift)

	cvar.Register(&lightShift)
	cvar.Register(&shiftPercent)
	cvar.Register(&hwBlend)

	cvar.SetGroup(cvar.GroupScreen)
	cvar.Register(&Gamma)
	cvar.Register(&Contrast)
	cvar.Register(&hwGammaControl)

	cvar.ResetGroup()

	cmd.AddLegacy("gamma", Gamma.Name)
	cmd.AddLegacy("contrast", Contrast.Name)
}

func (c *Client) calcBob() float32 {
	if c.Game.Spectator != 0 {
		return 0
	}

	if !c.Game.onGround {
		return c.bob // just use old value
	}

	if bobCycle.Float() <= 0 {
		return 0
	}

	c.bobTime += c.Session.FrameTime
	cycle := float32(c.bobTime - float64(int(c.bobTime/float64(bobCycle.Float())))*float64(bobCycle.Float()))
	cycle /= bobCycle.Float()
	if cycle < bobUp.Float() {
		cycle = float32(math.Pi * float64(cycle) / float64(bobUp.Float()))
	} else {
		cycle = float32(math.Pi + math.Pi*float64(cycle-bobUp.Float())/(1.0-float64(bobUp.Float())))
	}

	// bob is proportional to simulated velocity in the xy plane
	// (don't count Z, or jumping messes it up)
	c.bob = float32(math.Sqrt(float64(c.Game.SimVelocity[0]*c.Game.SimVelocity[0]+c.Game.SimVelocity[1]*c.Game.SimVelocity[1])) * float64(bobAmount.Float()))
	c.bob = float32(float64(c.bob)*0.3 + float64(c.bob)*0.7*math.Sin(float64(cycle)))
	c.bob = qtext.Bound(float32(-7), c.bob, 4)
	return c.bob
}

var shiftWater = colorShift{destColor: [3]int{130, 80, 50}, percent: 128}
var shiftSlime = colorShift{destColor: [3]int{0, 25, 5}, percent: 150}
var shiftLava = colorShift{destColor: [3]int{255, 80, 0}, percent: 150}

func (c *Client) setContentsColor(contents int) {
	if contentBlend.Float() == 0 {
		c.Game.colorShifts[shiftContents] = c.shiftEmpty
		c.Game.colorShifts[shiftContents].percent *= 100
		return
	}

	switch contents {
	case model.ContentsEmpty:
		c.Game.colorShifts[shiftContents] = c.shiftEmpty
	case model.ContentsLava:
		c.Game.colorShifts[shiftContents] = shiftLava
	case model.ContentsSolid, model.ContentsSlime:
		c.Game.colorShifts[shiftContents] = shiftSlime
	default:
		c.Game.colorShifts[shiftContents] = shiftWater
	}

	if contentBlend.Float() > 0 && contentBlend.Float() < 1 && contents != model.ContentsEmpty {
		c.Game.colorShifts[shiftContents].percent = int(float32(c.Game.colorShifts[shiftContents].percent) * contentBlend.Float())
	}

	if render.PolyBlend.Float() == 0 && !c.Game.TeamFortress {
		c.Game.colorShifts[shiftContents].percent = 0
	} else {
		// ignore gl_cshiftpercent on custom cshifts (set with v_cshift
		// command) to avoid cheating in TF
		if contents != model.ContentsEmpty {
			if render.PolyBlend.Float() == 0 {
				c.Game.colorShifts[shiftContents].percent = 0
			} else {
				c.Game.colorShifts[shiftContents].percent = int(float32(c.Game.colorShifts[shiftContents].percent) * shiftPercent.Float())
			}
		} else {
			c.Game.colorShifts[shiftContents].percent *= 100
		}
	}
}

func (c *Client) calcPowerupShift() {
	var fraction float32

	if c.Game.Stats[protocol.StatItems]&protocol.ItemQuad != 0 {
		c.Game.colorShifts[shiftPowerup].destColor[0] = 0
		c.Game.colorShifts[shiftPowerup].destColor[1] = 0
		c.Game.colorShifts[shiftPowerup].destColor[2] = 255
		fraction = qtext.Bound(float32(0), quadShift.Float(), 1)
		c.Game.colorShifts[shiftPowerup].percent = int(30 * fraction)
	} else if c.Game.Stats[protocol.StatItems]&protocol.ItemSuit != 0 {
		c.Game.colorShifts[shiftPowerup].destColor[0] = 0
		c.Game.colorShifts[shiftPowerup].destColor[1] = 255
		c.Game.colorShifts[shiftPowerup].destColor[2] = 0
		fraction = qtext.Bound(float32(0), suitShift.Float(), 1)
		c.Game.colorShifts[shiftPowerup].percent = int(20 * fraction)
	} else if c.Game.Stats[protocol.StatItems]&protocol.ItemInvisibility != 0 {
		c.Game.colorShifts[shiftPowerup].destColor[0] = 100
		c.Game.colorShifts[shiftPowerup].destColor[1] = 100
		c.Game.colorShifts[shiftPowerup].destColor[2] = 100
		fraction = qtext.Bound(float32(0), ringShift.Float(), 1)
		c.Game.colorShifts[shiftPowerup].percent = int(100 * fraction)
	} else if c.Game.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		c.Game.colorShifts[shiftPowerup].destColor[0] = 255
		c.Game.colorShifts[shiftPowerup].destColor[1] = 255
		c.Game.colorShifts[shiftPowerup].destColor[2] = 0
		fraction = qtext.Bound(float32(0), pentShift.Float(), 1)
		c.Game.colorShifts[shiftPowerup].percent = int(30 * fraction)
	} else {
		c.Game.colorShifts[shiftPowerup].percent = 0
	}
}

func (c *Client) calcBlend() {
	var r, g, b, a, a2 float32

	if c.Session.State != Active {
		c.Game.colorShifts[shiftContents] = c.shiftEmpty
		c.Game.colorShifts[shiftPowerup].percent = 0
	} else {
		c.calcPowerupShift()
	}

	// drop the damage value
	c.Game.colorShifts[shiftDamage].percent = int(float64(c.Game.colorShifts[shiftDamage].percent) - c.Session.FrameTime*150)
	if c.Game.colorShifts[shiftDamage].percent <= 0 {
		c.Game.colorShifts[shiftDamage].percent = 0
	}

	// drop the bonus value
	c.Game.colorShifts[shiftBonus].percent = int(float64(c.Game.colorShifts[shiftBonus].percent) - c.Session.FrameTime*100)
	if c.Game.colorShifts[shiftBonus].percent <= 0 {
		c.Game.colorShifts[shiftBonus].percent = 0
	}

	for j := 0; j < numShifts; j++ {
		if (shiftPercent.Float() == 0 || render.PolyBlend.Float() == 0) && j != shiftContents {
			continue
		}

		if j == shiftContents {
			a2 = float32(float64(c.Game.colorShifts[j].percent) / 100.0 / 255.0)
		} else {
			a2 = float32(float64(float32(c.Game.colorShifts[j].percent)*shiftPercent.Float()) / 100.0 / 255.0)
		}

		if a2 == 0 {
			continue
		}
		a = a + a2*(1-a)

		a2 = a2 / a
		r = r*(1-a2) + float32(c.Game.colorShifts[j].destColor[0])*a2
		g = g*(1-a2) + float32(c.Game.colorShifts[j].destColor[1])*a2
		b = b*(1-a2) + float32(c.Game.colorShifts[j].destColor[2])*a2
	}

	c.Blend[0] = float32(float64(r) / 255.0)
	c.Blend[1] = float32(float64(g) / 255.0)
	c.Blend[2] = float32(float64(b) / 255.0)
	c.Blend[3] = a
	c.Blend[3] = qtext.Bound(float32(0), c.Blend[3], 1)
}

func (c *Client) addLightBlend(r, g, b, a2 float32) {
	if render.PolyBlend.Float() == 0 || shiftPercent.Float() == 0 || lightShift.Float() == 0 {
		return
	}

	a2 = float32(float64(a2*qtext.Bound(float32(0), lightShift.Float(), 1)*shiftPercent.Float()) / 100.0)

	a := c.Blend[3] + a2*(1-c.Blend[3])
	c.Blend[3] = a

	if a == 0 {
		return
	}

	a2 = a2 / a

	c.Blend[0] = c.Blend[0]*(1-a2) + r*a2
	c.Blend[1] = c.Blend[1]*(1-a2) + g*a2
	c.Blend[2] = c.Blend[2]*(1-a2) + b*a2
}

func rampsSlice(r *[3][256]uint16) []uint16 {
	return unsafe.Slice(&r[0][0], 3*256)
}

func (c *Client) UpdatePalette(forceUpdate bool) {
	var rgb [3]float32

	if SoftGammaActive() {
		return
	}

	changed := false

	for i := 0; i < 4; i++ {
		if c.Blend[i] != c.prevBlend[i] {
			changed = true
			c.prevBlend[i] = c.Blend[i]
		}
	}

	currentGamma := float32(qtext.Bound(0.3, float64(Gamma.Float()), 3))
	if currentGamma != c.oldGamma {
		c.oldGamma = currentGamma
		changed = true
	}

	currentContrast := qtext.Bound(float32(1), Contrast.Float(), 3)
	if currentContrast != c.oldContrast {
		c.oldContrast = currentContrast
		changed = true
	}

	if hwBlend.Float() != c.oldHWBlend {
		changed = true
		c.oldHWBlend = hwBlend.Float()
	}

	if !changed && !forceUpdate {
		if c.haveLastRamps && c.renderer.HWGammaSupported() {
			c.renderer.SetGammaRamp(rampsSlice(&c.lastRamps))
		}
		return
	}

	a := c.Blend[3]

	if !c.renderer.HWGammaSupported() || hwBlend.Float() == 0 || c.Game.TeamFortress {
		a = 0
	}

	rgb[0] = 255 * c.Blend[0] * a
	rgb[1] = 255 * c.Blend[1] * a
	rgb[2] = 255 * c.Blend[2] * a

	a = 1 - a

	if c.renderer.Gamma != 1.0 {
		currentContrast = float32(math.Pow(float64(currentContrast), float64(c.renderer.Gamma)))
		currentGamma = currentGamma / c.renderer.Gamma
	}

	if c.renderer.HWGammaSupported() {
		for i := 0; i < 256; i++ {
			for j := 0; j < 3; j++ {
				// apply blend and contrast
				level := int((float32(i)*a + rgb[j]) * currentContrast)
				if level > 255 {
					level = 255
				}
				// apply gamma
				level = int(255*math.Pow((float64(level)+0.5)/255.5, float64(currentGamma)) + 0.5)
				level = qtext.Bound(0, level, 255)
				c.Ramps[j][i] = uint16(level << 8)
			}
		}
		c.lastRamps = c.Ramps
		c.haveLastRamps = true
		c.renderer.SetGammaRamp(rampsSlice(&c.Ramps))
	}
}

func (c *Client) paletteDistance(r, g, b int, p uint) float64 {
	return math.Sqrt(math.Pow(float64(r-int(c.basePalette[p*3+0])), 2) + math.Pow(float64(g-int(c.basePalette[p*3+1])), 2) + math.Pow(float64(b-int(c.basePalette[p*3+2])), 2))
}

func (c *Client) V_LookUpColourInternal_RGBMap(r, g, b int) byte {
	bestdistance := float64(256 * 256 * 256)
	bestfit := uint(0)

	box := uint(((r >> 5) << 6) + ((g >> 5) << 3) + ((b >> 5) << 0))

	count := uint(c.rgbMapCounts[box])
	offset := uint(c.rgbMapOffsets[box])

	for i := uint(0); i < count; i++ {
		p := uint(c.rgbMapColors[offset+i])
		distance := c.paletteDistance(r, g, b, p)
		if distance < bestdistance {
			bestfit = p
			bestdistance = distance
		}
	}

	return byte(bestfit)
}

func (c *Client) V_LookUpColourInternal_RGBMap_NoFullBright(r, g, b int) byte {
	bestdistance := float64(256 * 256 * 256)
	bestfit := uint(0)

	box := uint(((r >> 5) << 6) + ((g >> 5) << 3) + ((b >> 5) << 0))

	box += 8 * 8 * 8

	count := uint(c.rgbMapCounts[box])
	offset := uint(c.rgbMapOffsets[box])

	for i := uint(0); i < count; i++ {
		p := uint(c.rgbMapColors[offset+i])
		distance := c.paletteDistance(r, g, b, p)
		if distance < bestdistance {
			bestfit = p
			bestdistance = distance
		}
	}

	return byte(bestfit)
}

func (c *Client) V_LookUpColourInternal_Brute(r, g, b int, maxindex uint) byte {
	bestdistance := float64(256 * 256 * 256)
	bestfit := uint(0)

	for i := uint(0); i < maxindex; i++ {
		distance := c.paletteDistance(r, g, b, i)
		if distance < bestdistance {
			bestfit = i
			bestdistance = distance
		}
	}

	return byte(bestfit)
}

func (c *Client) V_LookUpColourInt(r, g, b uint) byte {
	if c.rgbMapCounts != nil {
		return c.V_LookUpColourInternal_RGBMap(int(r), int(g), int(b))
	}
	return c.V_LookUpColourInternal_Brute(int(r), int(g), int(b), 256)
}

func (c *Client) V_LookUpColourIntNoFullbright(r, g, b uint) byte {
	if c.rgbMapCounts != nil {
		return c.V_LookUpColourInternal_RGBMap_NoFullBright(int(r), int(g), int(b))
	}
	return c.V_LookUpColourInternal_Brute(int(r), int(g), int(b), 224)
}

func (c *Client) V_LookUpColour(r, g, b float32) byte {
	r = qtext.Bound(float32(0), r, 1)
	g = qtext.Bound(float32(0), g, 1)
	b = qtext.Bound(float32(0), b, 1)

	if c.rgbMapCounts != nil {
		return c.V_LookUpColourInternal_RGBMap(int(r*255), int(g*255), int(b*255))
	}
	return c.V_LookUpColourInternal_Brute(int(r*255), int(g*255), int(b*255), 256)
}

func (c *Client) V_LookUpColourNoFullbright(r, g, b float32) byte {
	r = qtext.Bound(float32(0), r, 1)
	g = qtext.Bound(float32(0), g, 1)
	b = qtext.Bound(float32(0), b, 1)

	if c.rgbMapCounts != nil {
		return c.V_LookUpColourInternal_RGBMap_NoFullBright(int(r*255), int(g*255), int(b*255))
	}
	return c.V_LookUpColourInternal_Brute(int(r*255), int(g*255), int(b*255), 224)
}

func (c *Client) V_BoundOffsets() {
	// absolutely bound refresh relative to entity clipping hull
	// so the view can never be inside a solid wall

	if c.Scene.View.Origin[0] < c.Game.simOrigin[0]-14 {
		c.Scene.View.Origin[0] = c.Game.simOrigin[0] - 14
	} else if c.Scene.View.Origin[0] > c.Game.simOrigin[0]+14 {
		c.Scene.View.Origin[0] = c.Game.simOrigin[0] + 14
	}

	if c.Scene.View.Origin[1] < c.Game.simOrigin[1]-14 {
		c.Scene.View.Origin[1] = c.Game.simOrigin[1] - 14
	} else if c.Scene.View.Origin[1] > c.Game.simOrigin[1]+14 {
		c.Scene.View.Origin[1] = c.Game.simOrigin[1] + 14
	}

	if c.Scene.View.Origin[2] < c.Game.simOrigin[2]-22 {
		c.Scene.View.Origin[2] = c.Game.simOrigin[2] - 22
	} else if c.Scene.View.Origin[2] > c.Game.simOrigin[2]+30 {
		c.Scene.View.Origin[2] = c.Game.simOrigin[2] + 30
	}
}

// Idle swaying
func (c *Client) addIdle() {
	if idleScale.Float() == 0 {
		return
	}

	c.Scene.View.Angles[qmath.Roll] = float32(float64(c.Scene.View.Angles[qmath.Roll]) + float64(idleScale.Float())*math.Sin(c.Game.Time*float64(idleRollCycle.Float()))*float64(idleRollLevel.Float()))
	c.Scene.View.Angles[qmath.Pitch] = float32(float64(c.Scene.View.Angles[qmath.Pitch]) + float64(idleScale.Float())*math.Sin(c.Game.Time*float64(idlePitchCycle.Float()))*float64(idlePitchLevel.Float()))
	c.Scene.View.Angles[qmath.Yaw] = float32(float64(c.Scene.View.Angles[qmath.Yaw]) + float64(idleScale.Float())*math.Sin(c.Game.Time*float64(idleYawCycle.Float()))*float64(idleYawLevel.Float()))
}

// Roll is induced by movement and damage
func (c *Client) calcViewRoll() {
	side := calcRoll(c.Game.simAngles, c.Game.SimVelocity)
	adjspeed := float32(20 * qtext.Bound(2, math.Abs(float64(rollAngle.Float())), 45))
	if side > c.Game.rollAngle {
		c.Game.rollAngle = float32(float64(c.Game.rollAngle) + c.Session.FrameTime*float64(adjspeed))
		if c.Game.rollAngle > side {
			c.Game.rollAngle = side
		}
	} else if side < c.Game.rollAngle {
		c.Game.rollAngle = float32(float64(c.Game.rollAngle) - c.Session.FrameTime*float64(adjspeed))
		if c.Game.rollAngle < side {
			c.Game.rollAngle = side
		}
	}
	c.Scene.View.Angles[qmath.Roll] += c.Game.rollAngle

	if c.damageTime > 0 {
		c.Scene.View.Angles[qmath.Roll] += c.damageTime / kickTime.Float() * c.damageRoll
		c.Scene.View.Angles[qmath.Pitch] += c.damageTime / kickTime.Float() * c.damagePitch
		c.damageTime = float32(float64(c.damageTime) - c.Session.FrameTime)
	}
}

func (c *Client) addViewWeapon(bob float32) {
	var forward qmath.Vec3
	var weapon int

	cent := &c.Game.viewEntity
	c.parseWeaponModel(c.Game.Models[c.Game.Stats[protocol.StatWeapon]])

	if render.DrawViewModel.Float() == 0 || (render.DrawViewModel.Float() == 2 && FOV.Float() > 90) ||
		(c.viewMessage.flags&(protocol.PFGib|protocol.PFDead)) != 0 ||
		c.Game.Stats[protocol.StatItems]&protocol.ItemInvisibility != 0 || c.Game.Stats[protocol.StatHealth] <= 0 || !c.camDrawViewModel() {
		cent.current.ModelIndex = 0 // no model
		return
	}

	// angles
	cent.current.Angles[qmath.Yaw] = c.Scene.View.Angles[qmath.Yaw]
	cent.current.Angles[qmath.Pitch] = -c.Scene.View.Angles[qmath.Pitch]
	cent.current.Angles[qmath.Roll] = c.Scene.View.Angles[qmath.Roll]
	// origin
	qmath.AngleVectors(c.Scene.View.Angles, &forward, nil, nil)
	cent.current.Origin = c.Scene.View.Origin
	cent.current.Origin = qmath.MA(cent.current.Origin, float32(float64(bob)*0.4), forward)
	// fudge position around to keep amount of weapon visible roughly equal with different FOV
	if ViewSize.Float() == 110 {
		cent.current.Origin[2] += 1
	} else if ViewSize.Float() == 100 {
		cent.current.Origin[2] += 2
	} else if ViewSize.Float() == 90 {
		cent.current.Origin[2] += 1
	} else if ViewSize.Float() == 80 {
		cent.current.Origin[2] += 0.5
	}

	if c.PreselectedWeapon != 0 && c.PreselectedWeapon >= 1 && c.PreselectedWeapon <= 8 && c.Game.weaponModels[c.PreselectedWeapon-1] != 0 {
		weapon = c.Game.weaponModels[c.PreselectedWeapon-1]
	} else {
		weapon = c.Game.Stats[protocol.StatWeapon]
	}

	if cent.current.ModelIndex != weapon {
		c.Game.viewEntity.frameTime = -1
	} else {
		if cent.current.Frame != c.viewMessage.weaponFrame {
			cent.frameTime = c.Game.Time
			cent.oldFrame = cent.current.Frame
		}
	}

	cent.current.ModelIndex = weapon
	cent.current.Frame = c.viewMessage.weaponFrame
}

func (c *Client) calcIntermissionView() {
	c.Scene.View.Origin = c.Game.simOrigin
	c.Scene.View.Angles = c.Game.simAngles

	// we don't draw weapon in intermission
	c.Game.viewEntity.current.ModelIndex = 0

	// always idle in intermission
	old := idleScale.Float()
	idleScale.SetFloatRaw(1)
	c.addIdle()
	idleScale.SetFloatRaw(old)
}

func (c *Client) calcView() {
	var forward qmath.Vec3
	var heightAdjustment float32

	if viewHeight.Float() != 0 {
		heightAdjustment = qtext.Bound(float32(-7), viewHeight.Float(), 4)
	} else {
		heightAdjustment = c.calcBob()
	}

	// set up the refresh position
	c.Scene.View.Origin = c.Game.simOrigin

	// never let it sit exactly on a node line, because a water plane can
	// dissapear when viewed with the eye exactly on it.
	// the server protocol only specifies to 1/8 pixel, so add 1/16 in each axis
	c.Scene.View.Origin[0] = float32(float64(c.Scene.View.Origin[0]) + 1.0/16)
	c.Scene.View.Origin[1] = float32(float64(c.Scene.View.Origin[1]) + 1.0/16)
	c.Scene.View.Origin[2] = float32(float64(c.Scene.View.Origin[2]) + 1.0/16)

	// add view height
	if c.viewMessage.flags&protocol.PFGib != 0 {
		c.Scene.View.Origin[2] += 8 // gib view height
	} else if c.viewMessage.flags&protocol.PFDead != 0 && c.Game.Stats[protocol.StatHealth] <= 0 {
		c.Scene.View.Origin[2] -= 16 // corpse view height
	} else {
		c.Scene.View.Origin[2] += 22 // normal view height

		c.Scene.View.Origin[2] += heightAdjustment

		// smooth out stair step ups
		c.Scene.View.Origin[2] += c.Game.crouch
	}

	// set up refresh view angles
	c.Scene.View.Angles = c.Game.simAngles
	c.calcViewRoll()
	c.addIdle()

	if gunKick.Float() != 0 {
		// add weapon kick offset
		qmath.AngleVectors(c.Scene.View.Angles, &forward, nil, nil)
		c.Scene.View.Origin = qmath.MA(c.Scene.View.Origin, c.Game.punchAngle, forward)

		// add weapon kick angle
		c.Scene.View.Angles[qmath.Pitch] = float32(float64(c.Scene.View.Angles[qmath.Pitch]) + float64(c.Game.punchAngle)*0.5)
	}

	if c.viewMessage.flags&protocol.PFDead != 0 && c.Game.Stats[protocol.StatHealth] <= 0 {
		c.Scene.View.Angles[qmath.Roll] = 80 // dead view angle
	}

	c.addViewWeapon(heightAdjustment)
}

func (c *Client) dropPunchAngle() {
	if c.Game.idealPunchAngle < c.Game.punchAngle {
		if c.Game.idealPunchAngle == -2 { // small kick
			c.Game.punchAngle = float32(float64(c.Game.punchAngle) - 20*c.Session.FrameTime)
		} else { // big kick
			c.Game.punchAngle = float32(float64(c.Game.punchAngle) - 40*c.Session.FrameTime)
		}

		if c.Game.punchAngle < c.Game.idealPunchAngle {
			c.Game.punchAngle = c.Game.idealPunchAngle
			c.Game.idealPunchAngle = 0
		}
	} else {
		c.Game.punchAngle = float32(float64(c.Game.punchAngle) + 20*c.Session.FrameTime)
		if c.Game.punchAngle > 0 {
			c.Game.punchAngle = 0
		}
	}
}

// V_UpdateScene copies the clocks of the client and the server's rules for
// drawing into the scene and puts the weapon in the player's hand there.
func (c *Client) UpdateScene() {
	c.Scene.Time = c.Game.Time
	c.Scene.FrameTime = c.Session.FrameTime
	c.Scene.Paused = c.Game.Paused != 0
	c.Scene.Gravity = c.moveState.Vars.Gravity

	c.Scene.ViewPlayer = c.Game.viewPlayerNum
	c.Scene.FullbrightSkins = c.Game.fullbrightSkins
	c.Scene.MinLight = c.Game.minLight
	c.Scene.AllowLumas = c.ServerActive || c.Game.allowLumas

	c.updateViewModel()
}

// V_UpdateViewModel builds the entity of the weapon in hand from the view
// entity.
func (c *Client) updateViewModel() {
	gun := &c.Scene.ViewModel
	*gun = render.Entity{}

	// the weapon index can be stale during a map change
	cent := &c.Game.viewEntity
	if cent.current.ModelIndex == 0 || cent.current.ModelIndex >= protocol.MaxModels {
		return
	}
	gun.Model = c.Game.Models[cent.current.ModelIndex]
	if gun.Model == nil {
		return
	}

	gun.Origin = cent.current.Origin
	gun.Angles = cent.current.Angles
	gun.Flags = render.FlagWeaponModel | render.FlagNoShadow
	if render.LerpMuzzleHack.Float() != 0 {
		if cent.current.ModelIndex != c.ModelIndices[modelVAxe] &&
			cent.current.ModelIndex != c.ModelIndices[modelVBio] &&
			cent.current.ModelIndex != c.ModelIndices[modelVGrap] &&
			cent.current.ModelIndex != c.ModelIndices[modelVKnife] &&
			cent.current.ModelIndex != c.ModelIndices[modelVKnife2] &&
			cent.current.ModelIndex != c.ModelIndices[modelVMedi] &&
			cent.current.ModelIndex != c.ModelIndices[modelVSpan] {
			gun.Flags |= render.FlagLimitLerp
		}
	}

	gun.Frame = cent.current.Frame
	if cent.frameTime >= 0 && cent.frameTime <= c.Game.Time {
		gun.OldFrame = cent.oldFrame
		gun.FrameLerp = float32((c.Game.Time - cent.frameTime) * 10)
	} else {
		gun.OldFrame = gun.Frame
		gun.FrameLerp = -1
	}
}

// V_DrawScene has the renderer draw the scene and works out the screen
// blend for the place the view is in.
func (c *Client) DrawScene() {
	c.UpdateScene()

	leaf := c.Game.WorldModel.PointInLeaf(c.Scene.View.Origin)
	c.setContentsColor(int(leaf.Contents))
	c.calcBlend()

	c.renderer.RenderView(&c.Scene)

	for _, radius := range c.renderer.GlowsAroundView() {
		c.addLightBlend(1, 0.5, 0, float32(float64(radius)*0.0003))
	}
}

func (c *Client) RenderView() {
	c.Game.simAngles[qmath.Roll] = 0 // FIXME @@@

	if c.Session.State != Active {
		c.calcBlend()
		return
	}

	c.viewFrame = &c.Game.Frames[c.Game.ValidSequence&protocol.UpdateMask]
	c.viewMessage = &c.viewFrame.Players[c.Game.viewPlayerNum]

	c.dropPunchAngle()
	if c.Game.Intermission != 0 { // intermission / finale rendering
		c.calcIntermissionView()
	} else {
		c.calcView()
	}

	c.DrawScene()
}

func (c *Client) V_Shutdown() {
	c.rgbMapCounts = nil
	c.rgbMapOffsets = nil
	c.rgbMapColors = nil
}

func (c *Client) idleChanged(v *cvar.Var, value string) bool {
	// Don't allow cheating in TF
	return c.Game.TeamFortress && c.Session.State >= Connected && cmd.CurrentBuffer != cmd.ServerBuffer
}
