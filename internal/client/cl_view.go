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

var Scr_viewsize = cvar.Var{Name: "viewsize", Default: "100", Flags: cvar.Archive}
var Scr_fov = cvar.Var{Name: "fov", Default: "115", Flags: cvar.Archive} // 10 - 140
var Scr_centertime = cvar.Var{Name: "scr_centertime", Default: "2"}
var cl_rollspeed = cvar.Var{Name: "cl_rollspeed", Default: "200"}
var cl_rollangle = cvar.Var{Name: "cl_rollangle", Default: "0"}

var v_kicktime = cvar.Var{Name: "v_kicktime", Default: "0"}
var v_kickroll = cvar.Var{Name: "v_kickroll", Default: "0.6"}
var v_kickpitch = cvar.Var{Name: "v_kickpitch", Default: "0.6"}

var v_viewheight = cvar.Var{Name: "v_viewheight", Default: "0"}

var gl_hwblend = cvar.Var{Name: "gl_hwblend", Default: "1"}

var V_gamma = cvar.Var{Name: "gl_gamma", Default: "0.85", Flags: cvar.Archive}
var V_contrast = cvar.Var{Name: "gl_contrast", Default: "1.4", Flags: cvar.Archive}

var (
	v_iyaw_cycle   = cvar.Var{Name: "v_iyaw_cycle", Default: "2"}
	v_iroll_cycle  = cvar.Var{Name: "v_iroll_cycle", Default: "0.5"}
	v_ipitch_cycle = cvar.Var{Name: "v_ipitch_cycle", Default: "1"}
	v_iyaw_level   = cvar.Var{Name: "v_iyaw_level", Default: "0.3"}
	v_iroll_level  = cvar.Var{Name: "v_iroll_level", Default: "0.1"}
	v_ipitch_level = cvar.Var{Name: "v_ipitch_level", Default: "0.3"}
	v_idlescale    = cvar.Var{Name: "v_idlescale", Default: "0"}
)

var v_contentblend = cvar.Var{Name: "v_contentblend", Default: "0.1"}
var V_damagecshift = cvar.Var{Name: "v_damagecshift", Default: "0"}
var v_quadcshift = cvar.Var{Name: "v_quadcshift", Default: "0.3"}
var v_suitcshift = cvar.Var{Name: "v_suitcshift", Default: "0.3"}
var v_ringcshift = cvar.Var{Name: "v_ringcshift", Default: "0.3"}
var v_pentcshift = cvar.Var{Name: "v_pentcshift", Default: "0.3"}

var V_bonusflash = cvar.Var{Name: "cl_bonusflash", Default: "0"}

func V_CalcRoll(angles, velocity qmath.Vec3) float32 {
	var right qmath.Vec3

	qmath.AngleVectors(angles, nil, &right, nil)
	side := qmath.Dot(&velocity, &right)
	var sign float32 = 1
	if side < 0 {
		sign = -1
	}
	side = float32(math.Abs(float64(side)))

	if side < cl_rollspeed.Float() {
		side = side * cl_rollangle.Float() / cl_rollspeed.Float()
	} else {
		side = cl_rollangle.Float()
	}

	if side > 45 {
		side = 45
	}

	return side * sign
}

func (c *Client) V_ParseDamage() {
	var from, forward, right qmath.Vec3

	armor := c.cl_net_message.ReadUint8()
	blood := c.cl_net_message.ReadUint8()
	for i := 0; i < 3; i++ {
		from[i] = c.MSG_ReadCoord()
	}

	count := float32(float64(blood)*0.5 + float64(armor)*0.5)
	if count < 10 {
		count = 10
	}

	c.Cl.Faceanimtime = float32(c.Cl.Time + 0.2) // but sbar face into pain frame

	dmg := &c.Cl.cshifts[CSHIFT_DAMAGE]
	dmg.percent = int(float32(dmg.percent) + 3*count)
	if dmg.percent < 0 {
		dmg.percent = 0
	}
	if dmg.percent > 150 {
		dmg.percent = 150
	}

	fraction := V_damagecshift.Float()
	if fraction < 0 {
		fraction = 0
	}
	if fraction > 1 {
		fraction = 1
	}
	dmg.percent = int(float32(dmg.percent) * fraction)

	if armor > blood {
		dmg.destcolor[0] = 200
		dmg.destcolor[1] = 100
		dmg.destcolor[2] = 100
	} else if armor != 0 {
		dmg.destcolor[0] = 220
		dmg.destcolor[1] = 50
		dmg.destcolor[2] = 50
	} else {
		dmg.destcolor[0] = 255
		dmg.destcolor[1] = 0
		dmg.destcolor[2] = 0
	}

	// calculate view angle kicks
	from = qmath.Sub(from, c.Cl.simorg)
	from.NormalizeFast()

	qmath.AngleVectors(c.Cl.simangles, &forward, &right, nil)

	side := qmath.Dot(&from, &right)
	c.v_dmg_roll = count * side * v_kickroll.Float()

	side = qmath.Dot(&from, &forward)
	c.v_dmg_pitch = count * side * v_kickpitch.Float()

	c.v_dmg_time = v_kicktime.Float()
}

var gl_cshiftpercent = cvar.Var{Name: "gl_cshiftpercent", Default: "100"}
var vid_hwgammacontrol = cvar.Var{Name: "vid_hwgammacontrol", Default: "0", Flags: cvar.Archive}

func V_SoftGammaActive() bool {
	// SDL3 has no gamma ramps, shader gamma is the only path
	return true
}

var cl_bob = cvar.Var{Name: "cl_bob", Default: "0"}
var cl_bobcycle = cvar.Var{Name: "cl_bobcycle", Default: "0"}
var cl_bobup = cvar.Var{Name: "cl_bobup", Default: "0"}
var v_gunkick = cvar.Var{Name: "v_gunkick", Default: "0"}
var v_dlightcshift = cvar.Var{Name: "v_dlightcshift", Default: "1"}

func (c *Client) V_cshift_f() {
	// don't allow cheating in TF
	if c.Cls.State >= Ca_connected && c.Cl.Teamfortress && cmd.CurrentBuffer != cmd.ServerBuffer {
		return
	}

	c.cshift_empty.destcolor[0] = qtext.Atoi(qtext.Argv(1))
	c.cshift_empty.destcolor[1] = qtext.Atoi(qtext.Argv(2))
	c.cshift_empty.destcolor[2] = qtext.Atoi(qtext.Argv(3))
	c.cshift_empty.percent = qtext.Atoi(qtext.Argv(4))
}

func (c *Client) V_BonusFlash_f() {
	if V_bonusflash.Float() == 0 && cmd.CurrentBuffer == cmd.ServerBuffer {
		return
	}

	c.Cl.cshifts[CSHIFT_BONUS].destcolor[0] = 215
	c.Cl.cshifts[CSHIFT_BONUS].destcolor[1] = 186
	c.Cl.cshifts[CSHIFT_BONUS].destcolor[2] = 69
	c.Cl.cshifts[CSHIFT_BONUS].percent = 50
}

func (c *Client) setuprgbmap(rgbmap []byte, size uint) {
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
				c.rgbmapcounts = make([]byte, numboxes)
				c.rgbmapoffsets = make([]uint32, numboxes)
				c.rgbmapcolours = make([]byte, counts)

				counts = 0

				for i := uint(0); i < numboxes; i++ {
					c.rgbmapoffsets[i] = uint32(counts)
					counts += uint(uc[i])
				}

				copy(c.rgbmapcounts, rgbmap[768+1:768+1+numboxes])
				copy(c.rgbmapcolours, rgbmap[768+1+numboxes:768+1+numboxes+counts])
			}
		}
	}
}

func (c *Client) V_Init() {
	c.old_gamma = 42.42
	c.old_contrast = 42.42

	rgbmap := fs.Load("gfx/rgbmap")
	if rgbmap != nil {
		c.setuprgbmap(rgbmap, uint(fs.FileSize))
	}
}

func (c *Client) V_CvarInit() {
	for _, v := range []*cvar.Var{&v_iyaw_cycle, &v_iroll_cycle, &v_ipitch_cycle, &v_iyaw_level, &v_iroll_level, &v_ipitch_level, &v_idlescale} {
		v.OnChange = c.Change_v_idle
	}

	cmd.AddCommand("v_cshift", c.V_cshift_f)
	cmd.AddCommand("bf", c.V_BonusFlash_f)

	cvar.SetGroup(cvar.GroupView)
	cvar.Register(&cl_rollspeed)
	cvar.Register(&cl_rollangle)

	cvar.Register(&v_idlescale)
	cvar.Register(&v_iyaw_cycle)
	cvar.Register(&v_iroll_cycle)
	cvar.Register(&v_ipitch_cycle)
	cvar.Register(&v_iyaw_level)
	cvar.Register(&v_iroll_level)
	cvar.Register(&v_ipitch_level)

	cvar.SetGroup(cvar.GroupCrosshair)
	cvar.Register(&render.CrosshairColor)
	cvar.Register(&render.Crosshair)
	cvar.Register(&render.CrosshairSize)
	cvar.Register(&render.CrossX)
	cvar.Register(&render.CrossY)

	cvar.SetGroup(cvar.GroupViewModel)
	cvar.Register(&cl_bob)
	cvar.Register(&cl_bobcycle)
	cvar.Register(&cl_bobup)

	cvar.Register(&render.DrawViewModel)
	cvar.Register(&render.ViewModelSize)

	cvar.SetGroup(cvar.GroupView)
	cvar.Register(&v_kicktime)
	cvar.Register(&v_kickroll)
	cvar.Register(&v_kickpitch)
	cvar.Register(&v_gunkick)

	cvar.Register(&v_viewheight)

	cvar.SetGroup(cvar.GroupBlend)

	cvar.Register(&V_bonusflash)
	cvar.Register(&v_contentblend)
	cvar.Register(&V_damagecshift)
	cvar.Register(&v_quadcshift)
	cvar.Register(&v_suitcshift)
	cvar.Register(&v_ringcshift)
	cvar.Register(&v_pentcshift)

	cvar.Register(&v_dlightcshift)
	cvar.Register(&gl_cshiftpercent)
	cvar.Register(&gl_hwblend)

	cvar.SetGroup(cvar.GroupScreen)
	cvar.Register(&V_gamma)
	cvar.Register(&V_contrast)
	cvar.Register(&vid_hwgammacontrol)

	cvar.ResetGroup()

	cmd.AddLegacy("gamma", V_gamma.Name)
	cmd.AddLegacy("contrast", V_contrast.Name)
}

func (c *Client) V_CalcBob() float32 {
	if c.Cl.Spectator != 0 {
		return 0
	}

	if !c.Cl.onground {
		return c.v_bob // just use old value
	}

	if cl_bobcycle.Float() <= 0 {
		return 0
	}

	c.v_bobtime += c.Cls.Frametime
	cycle := float32(c.v_bobtime - float64(int(c.v_bobtime/float64(cl_bobcycle.Float())))*float64(cl_bobcycle.Float()))
	cycle /= cl_bobcycle.Float()
	if cycle < cl_bobup.Float() {
		cycle = float32(math.Pi * float64(cycle) / float64(cl_bobup.Float()))
	} else {
		cycle = float32(math.Pi + math.Pi*float64(cycle-cl_bobup.Float())/(1.0-float64(cl_bobup.Float())))
	}

	// bob is proportional to simulated velocity in the xy plane
	// (don't count Z, or jumping messes it up)
	c.v_bob = float32(math.Sqrt(float64(c.Cl.Simvel[0]*c.Cl.Simvel[0]+c.Cl.Simvel[1]*c.Cl.Simvel[1])) * float64(cl_bob.Float()))
	c.v_bob = float32(float64(c.v_bob)*0.3 + float64(c.v_bob)*0.7*math.Sin(float64(cycle)))
	c.v_bob = qtext.Bound(float32(-7), c.v_bob, 4)
	return c.v_bob
}

var cshift_water = cshift_t{destcolor: [3]int{130, 80, 50}, percent: 128}
var cshift_slime = cshift_t{destcolor: [3]int{0, 25, 5}, percent: 150}
var cshift_lava = cshift_t{destcolor: [3]int{255, 80, 0}, percent: 150}

func (c *Client) V_SetContentsColor(contents int) {
	if v_contentblend.Float() == 0 {
		c.Cl.cshifts[CSHIFT_CONTENTS] = c.cshift_empty
		c.Cl.cshifts[CSHIFT_CONTENTS].percent *= 100
		return
	}

	switch contents {
	case model.ContentsEmpty:
		c.Cl.cshifts[CSHIFT_CONTENTS] = c.cshift_empty
	case model.ContentsLava:
		c.Cl.cshifts[CSHIFT_CONTENTS] = cshift_lava
	case model.ContentsSolid, model.ContentsSlime:
		c.Cl.cshifts[CSHIFT_CONTENTS] = cshift_slime
	default:
		c.Cl.cshifts[CSHIFT_CONTENTS] = cshift_water
	}

	if v_contentblend.Float() > 0 && v_contentblend.Float() < 1 && contents != model.ContentsEmpty {
		c.Cl.cshifts[CSHIFT_CONTENTS].percent = int(float32(c.Cl.cshifts[CSHIFT_CONTENTS].percent) * v_contentblend.Float())
	}

	if render.PolyBlend.Float() == 0 && !c.Cl.Teamfortress {
		c.Cl.cshifts[CSHIFT_CONTENTS].percent = 0
	} else {
		// ignore gl_cshiftpercent on custom cshifts (set with v_cshift
		// command) to avoid cheating in TF
		if contents != model.ContentsEmpty {
			if render.PolyBlend.Float() == 0 {
				c.Cl.cshifts[CSHIFT_CONTENTS].percent = 0
			} else {
				c.Cl.cshifts[CSHIFT_CONTENTS].percent = int(float32(c.Cl.cshifts[CSHIFT_CONTENTS].percent) * gl_cshiftpercent.Float())
			}
		} else {
			c.Cl.cshifts[CSHIFT_CONTENTS].percent *= 100
		}
	}
}

func (c *Client) V_CalcPowerupCshift() {
	var fraction float32

	if c.Cl.Stats[protocol.StatItems]&protocol.ItemQuad != 0 {
		c.Cl.cshifts[CSHIFT_POWERUP].destcolor[0] = 0
		c.Cl.cshifts[CSHIFT_POWERUP].destcolor[1] = 0
		c.Cl.cshifts[CSHIFT_POWERUP].destcolor[2] = 255
		fraction = qtext.Bound(float32(0), v_quadcshift.Float(), 1)
		c.Cl.cshifts[CSHIFT_POWERUP].percent = int(30 * fraction)
	} else if c.Cl.Stats[protocol.StatItems]&protocol.ItemSuit != 0 {
		c.Cl.cshifts[CSHIFT_POWERUP].destcolor[0] = 0
		c.Cl.cshifts[CSHIFT_POWERUP].destcolor[1] = 255
		c.Cl.cshifts[CSHIFT_POWERUP].destcolor[2] = 0
		fraction = qtext.Bound(float32(0), v_suitcshift.Float(), 1)
		c.Cl.cshifts[CSHIFT_POWERUP].percent = int(20 * fraction)
	} else if c.Cl.Stats[protocol.StatItems]&protocol.ItemInvisibility != 0 {
		c.Cl.cshifts[CSHIFT_POWERUP].destcolor[0] = 100
		c.Cl.cshifts[CSHIFT_POWERUP].destcolor[1] = 100
		c.Cl.cshifts[CSHIFT_POWERUP].destcolor[2] = 100
		fraction = qtext.Bound(float32(0), v_ringcshift.Float(), 1)
		c.Cl.cshifts[CSHIFT_POWERUP].percent = int(100 * fraction)
	} else if c.Cl.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		c.Cl.cshifts[CSHIFT_POWERUP].destcolor[0] = 255
		c.Cl.cshifts[CSHIFT_POWERUP].destcolor[1] = 255
		c.Cl.cshifts[CSHIFT_POWERUP].destcolor[2] = 0
		fraction = qtext.Bound(float32(0), v_pentcshift.Float(), 1)
		c.Cl.cshifts[CSHIFT_POWERUP].percent = int(30 * fraction)
	} else {
		c.Cl.cshifts[CSHIFT_POWERUP].percent = 0
	}
}

func (c *Client) V_CalcBlend() {
	var r, g, b, a, a2 float32

	if c.Cls.State != Ca_active {
		c.Cl.cshifts[CSHIFT_CONTENTS] = c.cshift_empty
		c.Cl.cshifts[CSHIFT_POWERUP].percent = 0
	} else {
		c.V_CalcPowerupCshift()
	}

	// drop the damage value
	c.Cl.cshifts[CSHIFT_DAMAGE].percent = int(float64(c.Cl.cshifts[CSHIFT_DAMAGE].percent) - c.Cls.Frametime*150)
	if c.Cl.cshifts[CSHIFT_DAMAGE].percent <= 0 {
		c.Cl.cshifts[CSHIFT_DAMAGE].percent = 0
	}

	// drop the bonus value
	c.Cl.cshifts[CSHIFT_BONUS].percent = int(float64(c.Cl.cshifts[CSHIFT_BONUS].percent) - c.Cls.Frametime*100)
	if c.Cl.cshifts[CSHIFT_BONUS].percent <= 0 {
		c.Cl.cshifts[CSHIFT_BONUS].percent = 0
	}

	for j := 0; j < NUM_CSHIFTS; j++ {
		if (gl_cshiftpercent.Float() == 0 || render.PolyBlend.Float() == 0) && j != CSHIFT_CONTENTS {
			continue
		}

		if j == CSHIFT_CONTENTS {
			a2 = float32(float64(c.Cl.cshifts[j].percent) / 100.0 / 255.0)
		} else {
			a2 = float32(float64(float32(c.Cl.cshifts[j].percent)*gl_cshiftpercent.Float()) / 100.0 / 255.0)
		}

		if a2 == 0 {
			continue
		}
		a = a + a2*(1-a)

		a2 = a2 / a
		r = r*(1-a2) + float32(c.Cl.cshifts[j].destcolor[0])*a2
		g = g*(1-a2) + float32(c.Cl.cshifts[j].destcolor[1])*a2
		b = b*(1-a2) + float32(c.Cl.cshifts[j].destcolor[2])*a2
	}

	c.V_blend[0] = float32(float64(r) / 255.0)
	c.V_blend[1] = float32(float64(g) / 255.0)
	c.V_blend[2] = float32(float64(b) / 255.0)
	c.V_blend[3] = a
	c.V_blend[3] = qtext.Bound(float32(0), c.V_blend[3], 1)
}

func (c *Client) V_AddLightBlend(r, g, b, a2 float32) {
	if render.PolyBlend.Float() == 0 || gl_cshiftpercent.Float() == 0 || v_dlightcshift.Float() == 0 {
		return
	}

	a2 = float32(float64(a2*qtext.Bound(float32(0), v_dlightcshift.Float(), 1)*gl_cshiftpercent.Float()) / 100.0)

	a := c.V_blend[3] + a2*(1-c.V_blend[3])
	c.V_blend[3] = a

	if a == 0 {
		return
	}

	a2 = a2 / a

	c.V_blend[0] = c.V_blend[0]*(1-a2) + r*a2
	c.V_blend[1] = c.V_blend[1]*(1-a2) + g*a2
	c.V_blend[2] = c.V_blend[2]*(1-a2) + b*a2
}

func rampsSlice(r *[3][256]uint16) []uint16 {
	return unsafe.Slice(&r[0][0], 3*256)
}

func (c *Client) V_UpdatePalette(force_update bool) {
	var rgb [3]float32

	if V_SoftGammaActive() {
		return
	}

	new_ := false

	for i := 0; i < 4; i++ {
		if c.V_blend[i] != c.v_prev_blend[i] {
			new_ = true
			c.v_prev_blend[i] = c.V_blend[i]
		}
	}

	current_gamma := float32(qtext.Bound(0.3, float64(V_gamma.Float()), 3))
	if current_gamma != c.old_gamma {
		c.old_gamma = current_gamma
		new_ = true
	}

	current_contrast := qtext.Bound(float32(1), V_contrast.Float(), 3)
	if current_contrast != c.old_contrast {
		c.old_contrast = current_contrast
		new_ = true
	}

	if gl_hwblend.Float() != c.v_old_hwblend {
		new_ = true
		c.v_old_hwblend = gl_hwblend.Float()
	}

	if !new_ && !force_update {
		if c.v_have_last_ramps && c.renderer.HWGammaSupported() {
			c.renderer.SetGammaRamp(rampsSlice(&c.v_last_ramps))
		}
		return
	}

	a := c.V_blend[3]

	if !c.renderer.HWGammaSupported() || gl_hwblend.Float() == 0 || c.Cl.Teamfortress {
		a = 0
	}

	rgb[0] = 255 * c.V_blend[0] * a
	rgb[1] = 255 * c.V_blend[1] * a
	rgb[2] = 255 * c.V_blend[2] * a

	a = 1 - a

	if c.renderer.Gamma != 1.0 {
		current_contrast = float32(math.Pow(float64(current_contrast), float64(c.renderer.Gamma)))
		current_gamma = current_gamma / c.renderer.Gamma
	}

	if c.renderer.HWGammaSupported() {
		for i := 0; i < 256; i++ {
			for j := 0; j < 3; j++ {
				// apply blend and contrast
				level := int((float32(i)*a + rgb[j]) * current_contrast)
				if level > 255 {
					level = 255
				}
				// apply gamma
				level = int(255*math.Pow((float64(level)+0.5)/255.5, float64(current_gamma)) + 0.5)
				level = qtext.Bound(0, level, 255)
				c.Ramps[j][i] = uint16(level << 8)
			}
		}
		c.v_last_ramps = c.Ramps
		c.v_have_last_ramps = true
		c.renderer.SetGammaRamp(rampsSlice(&c.Ramps))
	}
}

func (c *Client) v_palDistance(r, g, b int, p uint) float64 {
	return math.Sqrt(math.Pow(float64(r-int(c.host_basepal[p*3+0])), 2) + math.Pow(float64(g-int(c.host_basepal[p*3+1])), 2) + math.Pow(float64(b-int(c.host_basepal[p*3+2])), 2))
}

func (c *Client) V_LookUpColourInternal_RGBMap(r, g, b int) byte {
	bestdistance := float64(256 * 256 * 256)
	bestfit := uint(0)

	box := uint(((r >> 5) << 6) + ((g >> 5) << 3) + ((b >> 5) << 0))

	count := uint(c.rgbmapcounts[box])
	offset := uint(c.rgbmapoffsets[box])

	for i := uint(0); i < count; i++ {
		p := uint(c.rgbmapcolours[offset+i])
		distance := c.v_palDistance(r, g, b, p)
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

	count := uint(c.rgbmapcounts[box])
	offset := uint(c.rgbmapoffsets[box])

	for i := uint(0); i < count; i++ {
		p := uint(c.rgbmapcolours[offset+i])
		distance := c.v_palDistance(r, g, b, p)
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
		distance := c.v_palDistance(r, g, b, i)
		if distance < bestdistance {
			bestfit = i
			bestdistance = distance
		}
	}

	return byte(bestfit)
}

func (c *Client) V_LookUpColourInt(r, g, b uint) byte {
	if c.rgbmapcounts != nil {
		return c.V_LookUpColourInternal_RGBMap(int(r), int(g), int(b))
	}
	return c.V_LookUpColourInternal_Brute(int(r), int(g), int(b), 256)
}

func (c *Client) V_LookUpColourIntNoFullbright(r, g, b uint) byte {
	if c.rgbmapcounts != nil {
		return c.V_LookUpColourInternal_RGBMap_NoFullBright(int(r), int(g), int(b))
	}
	return c.V_LookUpColourInternal_Brute(int(r), int(g), int(b), 224)
}

func (c *Client) V_LookUpColour(r, g, b float32) byte {
	r = qtext.Bound(float32(0), r, 1)
	g = qtext.Bound(float32(0), g, 1)
	b = qtext.Bound(float32(0), b, 1)

	if c.rgbmapcounts != nil {
		return c.V_LookUpColourInternal_RGBMap(int(r*255), int(g*255), int(b*255))
	}
	return c.V_LookUpColourInternal_Brute(int(r*255), int(g*255), int(b*255), 256)
}

func (c *Client) V_LookUpColourNoFullbright(r, g, b float32) byte {
	r = qtext.Bound(float32(0), r, 1)
	g = qtext.Bound(float32(0), g, 1)
	b = qtext.Bound(float32(0), b, 1)

	if c.rgbmapcounts != nil {
		return c.V_LookUpColourInternal_RGBMap_NoFullBright(int(r*255), int(g*255), int(b*255))
	}
	return c.V_LookUpColourInternal_Brute(int(r*255), int(g*255), int(b*255), 224)
}

func (c *Client) V_BoundOffsets() {
	// absolutely bound refresh relative to entity clipping hull
	// so the view can never be inside a solid wall

	if c.Cl_scene.View.Origin[0] < c.Cl.simorg[0]-14 {
		c.Cl_scene.View.Origin[0] = c.Cl.simorg[0] - 14
	} else if c.Cl_scene.View.Origin[0] > c.Cl.simorg[0]+14 {
		c.Cl_scene.View.Origin[0] = c.Cl.simorg[0] + 14
	}

	if c.Cl_scene.View.Origin[1] < c.Cl.simorg[1]-14 {
		c.Cl_scene.View.Origin[1] = c.Cl.simorg[1] - 14
	} else if c.Cl_scene.View.Origin[1] > c.Cl.simorg[1]+14 {
		c.Cl_scene.View.Origin[1] = c.Cl.simorg[1] + 14
	}

	if c.Cl_scene.View.Origin[2] < c.Cl.simorg[2]-22 {
		c.Cl_scene.View.Origin[2] = c.Cl.simorg[2] - 22
	} else if c.Cl_scene.View.Origin[2] > c.Cl.simorg[2]+30 {
		c.Cl_scene.View.Origin[2] = c.Cl.simorg[2] + 30
	}
}

// Idle swaying
func (c *Client) V_AddIdle() {
	if v_idlescale.Float() == 0 {
		return
	}

	c.Cl_scene.View.Angles[qmath.Roll] = float32(float64(c.Cl_scene.View.Angles[qmath.Roll]) + float64(v_idlescale.Float())*math.Sin(c.Cl.Time*float64(v_iroll_cycle.Float()))*float64(v_iroll_level.Float()))
	c.Cl_scene.View.Angles[qmath.Pitch] = float32(float64(c.Cl_scene.View.Angles[qmath.Pitch]) + float64(v_idlescale.Float())*math.Sin(c.Cl.Time*float64(v_ipitch_cycle.Float()))*float64(v_ipitch_level.Float()))
	c.Cl_scene.View.Angles[qmath.Yaw] = float32(float64(c.Cl_scene.View.Angles[qmath.Yaw]) + float64(v_idlescale.Float())*math.Sin(c.Cl.Time*float64(v_iyaw_cycle.Float()))*float64(v_iyaw_level.Float()))
}

// Roll is induced by movement and damage
func (c *Client) V_CalcViewRoll() {
	side := V_CalcRoll(c.Cl.simangles, c.Cl.Simvel)
	adjspeed := float32(20 * qtext.Bound(2, math.Abs(float64(cl_rollangle.Float())), 45))
	if side > c.Cl.rollangle {
		c.Cl.rollangle = float32(float64(c.Cl.rollangle) + c.Cls.Frametime*float64(adjspeed))
		if c.Cl.rollangle > side {
			c.Cl.rollangle = side
		}
	} else if side < c.Cl.rollangle {
		c.Cl.rollangle = float32(float64(c.Cl.rollangle) - c.Cls.Frametime*float64(adjspeed))
		if c.Cl.rollangle < side {
			c.Cl.rollangle = side
		}
	}
	c.Cl_scene.View.Angles[qmath.Roll] += c.Cl.rollangle

	if c.v_dmg_time > 0 {
		c.Cl_scene.View.Angles[qmath.Roll] += c.v_dmg_time / v_kicktime.Float() * c.v_dmg_roll
		c.Cl_scene.View.Angles[qmath.Pitch] += c.v_dmg_time / v_kicktime.Float() * c.v_dmg_pitch
		c.v_dmg_time = float32(float64(c.v_dmg_time) - c.Cls.Frametime)
	}
}

func (c *Client) V_AddViewWeapon(bob float32) {
	var forward qmath.Vec3
	var weapon int

	cent := &c.Cl.viewent
	c.TP_ParseWeaponModel(c.Cl.Model_precache[c.Cl.Stats[protocol.StatWeapon]])

	if render.DrawViewModel.Float() == 0 || (render.DrawViewModel.Float() == 2 && Scr_fov.Float() > 90) ||
		(c.view_message.flags&(protocol.PFGib|protocol.PFDead)) != 0 ||
		c.Cl.Stats[protocol.StatItems]&protocol.ItemInvisibility != 0 || c.Cl.Stats[protocol.StatHealth] <= 0 || !c.Cam_DrawViewModel() {
		cent.current.ModelIndex = 0 // no model
		return
	}

	// angles
	cent.current.Angles[qmath.Yaw] = c.Cl_scene.View.Angles[qmath.Yaw]
	cent.current.Angles[qmath.Pitch] = -c.Cl_scene.View.Angles[qmath.Pitch]
	cent.current.Angles[qmath.Roll] = c.Cl_scene.View.Angles[qmath.Roll]
	// origin
	qmath.AngleVectors(c.Cl_scene.View.Angles, &forward, nil, nil)
	cent.current.Origin = c.Cl_scene.View.Origin
	cent.current.Origin = qmath.MA(cent.current.Origin, float32(float64(bob)*0.4), forward)
	// fudge position around to keep amount of weapon visible roughly equal with different FOV
	if Scr_viewsize.Float() == 110 {
		cent.current.Origin[2] += 1
	} else if Scr_viewsize.Float() == 100 {
		cent.current.Origin[2] += 2
	} else if Scr_viewsize.Float() == 90 {
		cent.current.Origin[2] += 1
	} else if Scr_viewsize.Float() == 80 {
		cent.current.Origin[2] += 0.5
	}

	if c.Cl_preselectedweapon != 0 && c.Cl_preselectedweapon >= 1 && c.Cl_preselectedweapon <= 8 && c.Cl.weapon_to_model_index[c.Cl_preselectedweapon-1] != 0 {
		weapon = c.Cl.weapon_to_model_index[c.Cl_preselectedweapon-1]
	} else {
		weapon = c.Cl.Stats[protocol.StatWeapon]
	}

	if cent.current.ModelIndex != weapon {
		c.Cl.viewent.frametime = -1
	} else {
		if cent.current.Frame != c.view_message.weaponframe {
			cent.frametime = c.Cl.Time
			cent.oldframe = cent.current.Frame
		}
	}

	cent.current.ModelIndex = weapon
	cent.current.Frame = c.view_message.weaponframe
}

func (c *Client) V_CalcIntermissionRefdef() {
	c.Cl_scene.View.Origin = c.Cl.simorg
	c.Cl_scene.View.Angles = c.Cl.simangles

	// we don't draw weapon in intermission
	c.Cl.viewent.current.ModelIndex = 0

	// always idle in intermission
	old := v_idlescale.Float()
	v_idlescale.SetFloatRaw(1)
	c.V_AddIdle()
	v_idlescale.SetFloatRaw(old)
}

func (c *Client) V_CalcRefdef() {
	var forward qmath.Vec3
	var height_adjustment float32

	if v_viewheight.Float() != 0 {
		height_adjustment = qtext.Bound(float32(-7), v_viewheight.Float(), 4)
	} else {
		height_adjustment = c.V_CalcBob()
	}

	// set up the refresh position
	c.Cl_scene.View.Origin = c.Cl.simorg

	// never let it sit exactly on a node line, because a water plane can
	// dissapear when viewed with the eye exactly on it.
	// the server protocol only specifies to 1/8 pixel, so add 1/16 in each axis
	c.Cl_scene.View.Origin[0] = float32(float64(c.Cl_scene.View.Origin[0]) + 1.0/16)
	c.Cl_scene.View.Origin[1] = float32(float64(c.Cl_scene.View.Origin[1]) + 1.0/16)
	c.Cl_scene.View.Origin[2] = float32(float64(c.Cl_scene.View.Origin[2]) + 1.0/16)

	// add view height
	if c.view_message.flags&protocol.PFGib != 0 {
		c.Cl_scene.View.Origin[2] += 8 // gib view height
	} else if c.view_message.flags&protocol.PFDead != 0 && c.Cl.Stats[protocol.StatHealth] <= 0 {
		c.Cl_scene.View.Origin[2] -= 16 // corpse view height
	} else {
		c.Cl_scene.View.Origin[2] += 22 // normal view height

		c.Cl_scene.View.Origin[2] += height_adjustment

		// smooth out stair step ups
		c.Cl_scene.View.Origin[2] += c.Cl.crouch
	}

	// set up refresh view angles
	c.Cl_scene.View.Angles = c.Cl.simangles
	c.V_CalcViewRoll()
	c.V_AddIdle()

	if v_gunkick.Float() != 0 {
		// add weapon kick offset
		qmath.AngleVectors(c.Cl_scene.View.Angles, &forward, nil, nil)
		c.Cl_scene.View.Origin = qmath.MA(c.Cl_scene.View.Origin, c.Cl.punchangle, forward)

		// add weapon kick angle
		c.Cl_scene.View.Angles[qmath.Pitch] = float32(float64(c.Cl_scene.View.Angles[qmath.Pitch]) + float64(c.Cl.punchangle)*0.5)
	}

	if c.view_message.flags&protocol.PFDead != 0 && c.Cl.Stats[protocol.StatHealth] <= 0 {
		c.Cl_scene.View.Angles[qmath.Roll] = 80 // dead view angle
	}

	c.V_AddViewWeapon(height_adjustment)
}

func (c *Client) DropPunchAngle() {
	if c.Cl.ideal_punchangle < c.Cl.punchangle {
		if c.Cl.ideal_punchangle == -2 { // small kick
			c.Cl.punchangle = float32(float64(c.Cl.punchangle) - 20*c.Cls.Frametime)
		} else { // big kick
			c.Cl.punchangle = float32(float64(c.Cl.punchangle) - 40*c.Cls.Frametime)
		}

		if c.Cl.punchangle < c.Cl.ideal_punchangle {
			c.Cl.punchangle = c.Cl.ideal_punchangle
			c.Cl.ideal_punchangle = 0
		}
	} else {
		c.Cl.punchangle = float32(float64(c.Cl.punchangle) + 20*c.Cls.Frametime)
		if c.Cl.punchangle > 0 {
			c.Cl.punchangle = 0
		}
	}
}

// V_UpdateScene copies the clocks of the client and the server's rules for
// drawing into the scene and puts the weapon in the player's hand there.
func (c *Client) V_UpdateScene() {
	c.Cl_scene.Time = c.Cl.Time
	c.Cl_scene.FrameTime = c.Cls.Frametime
	c.Cl_scene.Paused = c.Cl.Paused != 0
	c.Cl_scene.Gravity = c.cl_pmove.Vars.Gravity

	c.Cl_scene.ViewPlayer = c.Cl.viewplayernum
	c.Cl_scene.FullbrightSkins = c.Cl.fbskins
	c.Cl_scene.MinLight = c.Cl.minlight
	c.Cl_scene.AllowLumas = c.Com_serveractive || c.Cl.allow_lumas

	c.V_UpdateViewModel()
}

// V_UpdateViewModel builds the entity of the weapon in hand from the view
// entity.
func (c *Client) V_UpdateViewModel() {
	gun := &c.Cl_scene.ViewModel
	*gun = render.Entity{}

	// the weapon index can be stale during a map change
	cent := &c.Cl.viewent
	if cent.current.ModelIndex == 0 || cent.current.ModelIndex >= protocol.MaxModels {
		return
	}
	gun.Model = c.Cl.Model_precache[cent.current.ModelIndex]
	if gun.Model == nil {
		return
	}

	gun.Origin = cent.current.Origin
	gun.Angles = cent.current.Angles
	gun.Flags = render.FlagWeaponModel | render.FlagNoShadow
	if render.LerpMuzzleHack.Float() != 0 {
		if cent.current.ModelIndex != c.Cl_modelindices[mi_vaxe] &&
			cent.current.ModelIndex != c.Cl_modelindices[mi_vbio] &&
			cent.current.ModelIndex != c.Cl_modelindices[mi_vgrap] &&
			cent.current.ModelIndex != c.Cl_modelindices[mi_vknife] &&
			cent.current.ModelIndex != c.Cl_modelindices[mi_vknife2] &&
			cent.current.ModelIndex != c.Cl_modelindices[mi_vmedi] &&
			cent.current.ModelIndex != c.Cl_modelindices[mi_vspan] {
			gun.Flags |= render.FlagLimitLerp
		}
	}

	gun.Frame = cent.current.Frame
	if cent.frametime >= 0 && cent.frametime <= c.Cl.Time {
		gun.OldFrame = cent.oldframe
		gun.FrameLerp = float32((c.Cl.Time - cent.frametime) * 10)
	} else {
		gun.OldFrame = gun.Frame
		gun.FrameLerp = -1
	}
}

// V_DrawScene has the renderer draw the scene and works out the screen
// blend for the place the view is in.
func (c *Client) V_DrawScene() {
	c.V_UpdateScene()

	leaf := c.Cl.Worldmodel.PointInLeaf(c.Cl_scene.View.Origin)
	c.V_SetContentsColor(int(leaf.Contents))
	c.V_CalcBlend()

	c.renderer.RenderView(&c.Cl_scene)

	for _, radius := range c.renderer.GlowsAroundView() {
		c.V_AddLightBlend(1, 0.5, 0, float32(float64(radius)*0.0003))
	}
}

func (c *Client) V_RenderView() {
	c.Cl.simangles[qmath.Roll] = 0 // FIXME @@@

	if c.Cls.State != Ca_active {
		c.V_CalcBlend()
		return
	}

	c.view_frame = &c.Cl.Frames[c.Cl.Validsequence&protocol.UpdateMask]
	c.view_message = &c.view_frame.Playerstate[c.Cl.viewplayernum]

	c.DropPunchAngle()
	if c.Cl.Intermission != 0 { // intermission / finale rendering
		c.V_CalcIntermissionRefdef()
	} else {
		c.V_CalcRefdef()
	}

	c.V_DrawScene()
}

func (c *Client) V_Shutdown() {
	c.rgbmapcounts = nil
	c.rgbmapoffsets = nil
	c.rgbmapcolours = nil
}

func (c *Client) Change_v_idle(v *cvar.Var, value string) bool {
	// Don't allow cheating in TF
	return c.Cl.Teamfortress && c.Cls.State >= Ca_connected && cmd.CurrentBuffer != cmd.ServerBuffer
}
