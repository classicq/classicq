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

var scr_viewsize = cvar.Var{Name: "viewsize", Default: "100", Flags: cvar.Archive}
var scr_fov = cvar.Var{Name: "fov", Default: "115", Flags: cvar.Archive} // 10 - 140
var scr_centertime = cvar.Var{Name: "scr_centertime", Default: "2"}
var cl_rollspeed = cvar.Var{Name: "cl_rollspeed", Default: "200"}
var cl_rollangle = cvar.Var{Name: "cl_rollangle", Default: "0"}

var v_kicktime = cvar.Var{Name: "v_kicktime", Default: "0"}
var v_kickroll = cvar.Var{Name: "v_kickroll", Default: "0.6"}
var v_kickpitch = cvar.Var{Name: "v_kickpitch", Default: "0.6"}

var v_viewheight = cvar.Var{Name: "v_viewheight", Default: "0"}

var gl_hwblend = cvar.Var{Name: "gl_hwblend", Default: "1"}

var v_gamma = cvar.Var{Name: "gl_gamma", Default: "0.85", Flags: cvar.Archive}
var v_contrast = cvar.Var{Name: "gl_contrast", Default: "1.4", Flags: cvar.Archive}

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
var v_damagecshift = cvar.Var{Name: "v_damagecshift", Default: "0"}
var v_quadcshift = cvar.Var{Name: "v_quadcshift", Default: "0.3"}
var v_suitcshift = cvar.Var{Name: "v_suitcshift", Default: "0.3"}
var v_ringcshift = cvar.Var{Name: "v_ringcshift", Default: "0.3"}
var v_pentcshift = cvar.Var{Name: "v_pentcshift", Default: "0.3"}

var v_bonusflash = cvar.Var{Name: "cl_bonusflash", Default: "0"}

var v_dmg_time, v_dmg_roll, v_dmg_pitch float32

var cshift_empty = cshift_t{destcolor: [3]int{130, 80, 50}}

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

	cl.faceanimtime = float32(cl.time + 0.2) // but sbar face into pain frame

	dmg := &cl.cshifts[CSHIFT_DAMAGE]
	dmg.percent = int(float32(dmg.percent) + 3*count)
	if dmg.percent < 0 {
		dmg.percent = 0
	}
	if dmg.percent > 150 {
		dmg.percent = 150
	}

	fraction := v_damagecshift.Float()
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
	from = qmath.Sub(from, cl.simorg)
	from.NormalizeFast()

	qmath.AngleVectors(cl.simangles, &forward, &right, nil)

	side := qmath.Dot(&from, &right)
	v_dmg_roll = count * side * v_kickroll.Float()

	side = qmath.Dot(&from, &forward)
	v_dmg_pitch = count * side * v_kickpitch.Float()

	v_dmg_time = v_kicktime.Float()
}

var gl_cshiftpercent = cvar.Var{Name: "gl_cshiftpercent", Default: "100"}
var v_blend [4]float32 // rgba 0.0 - 1.0
var vid_hwgammacontrol = cvar.Var{Name: "vid_hwgammacontrol", Default: "0", Flags: cvar.Archive}
var ramps [3][256]uint16

func V_SoftGammaActive() bool {
	// SDL3 has no gamma ramps, shader gamma is the only path
	return true
}

var cl_bob = cvar.Var{Name: "cl_bob", Default: "0"}
var cl_bobcycle = cvar.Var{Name: "cl_bobcycle", Default: "0"}
var cl_bobup = cvar.Var{Name: "cl_bobup", Default: "0"}
var v_gunkick = cvar.Var{Name: "v_gunkick", Default: "0"}
var v_dlightcshift = cvar.Var{Name: "v_dlightcshift", Default: "1"}

var old_gamma float32
var old_contrast float32

func V_cshift_f() {
	// don't allow cheating in TF
	if cls.state >= ca_connected && cl.teamfortress && cmd.CurrentBuffer != cmd.ServerBuffer {
		return
	}

	cshift_empty.destcolor[0] = qtext.Atoi(qtext.Argv(1))
	cshift_empty.destcolor[1] = qtext.Atoi(qtext.Argv(2))
	cshift_empty.destcolor[2] = qtext.Atoi(qtext.Argv(3))
	cshift_empty.percent = qtext.Atoi(qtext.Argv(4))
}

func V_BonusFlash_f() {
	if v_bonusflash.Float() == 0 && cmd.CurrentBuffer == cmd.ServerBuffer {
		return
	}

	cl.cshifts[CSHIFT_BONUS].destcolor[0] = 215
	cl.cshifts[CSHIFT_BONUS].destcolor[1] = 186
	cl.cshifts[CSHIFT_BONUS].destcolor[2] = 69
	cl.cshifts[CSHIFT_BONUS].percent = 50
}

// gfx/rgbmap: a palette, then a bit count, box counts and the colours of
// each box
var rgbmapcounts []byte
var rgbmapoffsets []uint32
var rgbmapcolours []byte

func setuprgbmap(rgbmap []byte, size uint) {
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
				rgbmapcounts = make([]byte, numboxes)
				rgbmapoffsets = make([]uint32, numboxes)
				rgbmapcolours = make([]byte, counts)

				counts = 0

				for i := uint(0); i < numboxes; i++ {
					rgbmapoffsets[i] = uint32(counts)
					counts += uint(uc[i])
				}

				copy(rgbmapcounts, rgbmap[768+1:768+1+numboxes])
				copy(rgbmapcolours, rgbmap[768+1+numboxes:768+1+numboxes+counts])
			}
		}
	}
}

func V_Init() {
	old_gamma = 42.42
	old_contrast = 42.42

	rgbmap := fs.Load("gfx/rgbmap")
	if rgbmap != nil {
		setuprgbmap(rgbmap, uint(fs.FileSize))
	}
}

func V_CvarInit() {
	for _, v := range []*cvar.Var{&v_iyaw_cycle, &v_iroll_cycle, &v_ipitch_cycle, &v_iyaw_level, &v_iroll_level, &v_ipitch_level, &v_idlescale} {
		v.OnChange = Change_v_idle
	}

	cmd.AddCommand("v_cshift", V_cshift_f)
	cmd.AddCommand("bf", V_BonusFlash_f)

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

	cvar.Register(&v_bonusflash)
	cvar.Register(&v_contentblend)
	cvar.Register(&v_damagecshift)
	cvar.Register(&v_quadcshift)
	cvar.Register(&v_suitcshift)
	cvar.Register(&v_ringcshift)
	cvar.Register(&v_pentcshift)

	cvar.Register(&v_dlightcshift)
	cvar.Register(&gl_cshiftpercent)
	cvar.Register(&gl_hwblend)

	cvar.SetGroup(cvar.GroupScreen)
	cvar.Register(&v_gamma)
	cvar.Register(&v_contrast)
	cvar.Register(&vid_hwgammacontrol)

	cvar.ResetGroup()

	cmd.AddLegacy("gamma", v_gamma.Name)
	cmd.AddLegacy("contrast", v_contrast.Name)
}

var v_bobtime float64
var v_bob float32

func V_CalcBob() float32 {
	if cl.spectator != 0 {
		return 0
	}

	if !cl.onground {
		return v_bob // just use old value
	}

	if cl_bobcycle.Float() <= 0 {
		return 0
	}

	v_bobtime += cls.frametime
	cycle := float32(v_bobtime - float64(int(v_bobtime/float64(cl_bobcycle.Float())))*float64(cl_bobcycle.Float()))
	cycle /= cl_bobcycle.Float()
	if cycle < cl_bobup.Float() {
		cycle = float32(math.Pi * float64(cycle) / float64(cl_bobup.Float()))
	} else {
		cycle = float32(math.Pi + math.Pi*float64(cycle-cl_bobup.Float())/(1.0-float64(cl_bobup.Float())))
	}

	// bob is proportional to simulated velocity in the xy plane
	// (don't count Z, or jumping messes it up)
	v_bob = float32(math.Sqrt(float64(cl.simvel[0]*cl.simvel[0]+cl.simvel[1]*cl.simvel[1])) * float64(cl_bob.Float()))
	v_bob = float32(float64(v_bob)*0.3 + float64(v_bob)*0.7*math.Sin(float64(cycle)))
	v_bob = qtext.Bound(float32(-7), v_bob, 4)
	return v_bob
}

var cshift_water = cshift_t{destcolor: [3]int{130, 80, 50}, percent: 128}
var cshift_slime = cshift_t{destcolor: [3]int{0, 25, 5}, percent: 150}
var cshift_lava = cshift_t{destcolor: [3]int{255, 80, 0}, percent: 150}

func V_SetContentsColor(contents int) {
	if v_contentblend.Float() == 0 {
		cl.cshifts[CSHIFT_CONTENTS] = cshift_empty
		cl.cshifts[CSHIFT_CONTENTS].percent *= 100
		return
	}

	switch contents {
	case model.ContentsEmpty:
		cl.cshifts[CSHIFT_CONTENTS] = cshift_empty
	case model.ContentsLava:
		cl.cshifts[CSHIFT_CONTENTS] = cshift_lava
	case model.ContentsSolid, model.ContentsSlime:
		cl.cshifts[CSHIFT_CONTENTS] = cshift_slime
	default:
		cl.cshifts[CSHIFT_CONTENTS] = cshift_water
	}

	if v_contentblend.Float() > 0 && v_contentblend.Float() < 1 && contents != model.ContentsEmpty {
		cl.cshifts[CSHIFT_CONTENTS].percent = int(float32(cl.cshifts[CSHIFT_CONTENTS].percent) * v_contentblend.Float())
	}

	if render.PolyBlend.Float() == 0 && !cl.teamfortress {
		cl.cshifts[CSHIFT_CONTENTS].percent = 0
	} else {
		// ignore gl_cshiftpercent on custom cshifts (set with v_cshift
		// command) to avoid cheating in TF
		if contents != model.ContentsEmpty {
			if render.PolyBlend.Float() == 0 {
				cl.cshifts[CSHIFT_CONTENTS].percent = 0
			} else {
				cl.cshifts[CSHIFT_CONTENTS].percent = int(float32(cl.cshifts[CSHIFT_CONTENTS].percent) * gl_cshiftpercent.Float())
			}
		} else {
			cl.cshifts[CSHIFT_CONTENTS].percent *= 100
		}
	}
}

func V_CalcPowerupCshift() {
	var fraction float32

	if cl.stats[protocol.StatItems]&protocol.ItemQuad != 0 {
		cl.cshifts[CSHIFT_POWERUP].destcolor[0] = 0
		cl.cshifts[CSHIFT_POWERUP].destcolor[1] = 0
		cl.cshifts[CSHIFT_POWERUP].destcolor[2] = 255
		fraction = qtext.Bound(float32(0), v_quadcshift.Float(), 1)
		cl.cshifts[CSHIFT_POWERUP].percent = int(30 * fraction)
	} else if cl.stats[protocol.StatItems]&protocol.ItemSuit != 0 {
		cl.cshifts[CSHIFT_POWERUP].destcolor[0] = 0
		cl.cshifts[CSHIFT_POWERUP].destcolor[1] = 255
		cl.cshifts[CSHIFT_POWERUP].destcolor[2] = 0
		fraction = qtext.Bound(float32(0), v_suitcshift.Float(), 1)
		cl.cshifts[CSHIFT_POWERUP].percent = int(20 * fraction)
	} else if cl.stats[protocol.StatItems]&protocol.ItemInvisibility != 0 {
		cl.cshifts[CSHIFT_POWERUP].destcolor[0] = 100
		cl.cshifts[CSHIFT_POWERUP].destcolor[1] = 100
		cl.cshifts[CSHIFT_POWERUP].destcolor[2] = 100
		fraction = qtext.Bound(float32(0), v_ringcshift.Float(), 1)
		cl.cshifts[CSHIFT_POWERUP].percent = int(100 * fraction)
	} else if cl.stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		cl.cshifts[CSHIFT_POWERUP].destcolor[0] = 255
		cl.cshifts[CSHIFT_POWERUP].destcolor[1] = 255
		cl.cshifts[CSHIFT_POWERUP].destcolor[2] = 0
		fraction = qtext.Bound(float32(0), v_pentcshift.Float(), 1)
		cl.cshifts[CSHIFT_POWERUP].percent = int(30 * fraction)
	} else {
		cl.cshifts[CSHIFT_POWERUP].percent = 0
	}
}

func V_CalcBlend() {
	var r, g, b, a, a2 float32

	if cls.state != ca_active {
		cl.cshifts[CSHIFT_CONTENTS] = cshift_empty
		cl.cshifts[CSHIFT_POWERUP].percent = 0
	} else {
		V_CalcPowerupCshift()
	}

	// drop the damage value
	cl.cshifts[CSHIFT_DAMAGE].percent = int(float64(cl.cshifts[CSHIFT_DAMAGE].percent) - cls.frametime*150)
	if cl.cshifts[CSHIFT_DAMAGE].percent <= 0 {
		cl.cshifts[CSHIFT_DAMAGE].percent = 0
	}

	// drop the bonus value
	cl.cshifts[CSHIFT_BONUS].percent = int(float64(cl.cshifts[CSHIFT_BONUS].percent) - cls.frametime*100)
	if cl.cshifts[CSHIFT_BONUS].percent <= 0 {
		cl.cshifts[CSHIFT_BONUS].percent = 0
	}

	for j := 0; j < NUM_CSHIFTS; j++ {
		if (gl_cshiftpercent.Float() == 0 || render.PolyBlend.Float() == 0) && j != CSHIFT_CONTENTS {
			continue
		}

		if j == CSHIFT_CONTENTS {
			a2 = float32(float64(cl.cshifts[j].percent) / 100.0 / 255.0)
		} else {
			a2 = float32(float64(float32(cl.cshifts[j].percent)*gl_cshiftpercent.Float()) / 100.0 / 255.0)
		}

		if a2 == 0 {
			continue
		}
		a = a + a2*(1-a)

		a2 = a2 / a
		r = r*(1-a2) + float32(cl.cshifts[j].destcolor[0])*a2
		g = g*(1-a2) + float32(cl.cshifts[j].destcolor[1])*a2
		b = b*(1-a2) + float32(cl.cshifts[j].destcolor[2])*a2
	}

	v_blend[0] = float32(float64(r) / 255.0)
	v_blend[1] = float32(float64(g) / 255.0)
	v_blend[2] = float32(float64(b) / 255.0)
	v_blend[3] = a
	v_blend[3] = qtext.Bound(float32(0), v_blend[3], 1)
}

func V_AddLightBlend(r, g, b, a2 float32) {
	if render.PolyBlend.Float() == 0 || gl_cshiftpercent.Float() == 0 || v_dlightcshift.Float() == 0 {
		return
	}

	a2 = float32(float64(a2*qtext.Bound(float32(0), v_dlightcshift.Float(), 1)*gl_cshiftpercent.Float()) / 100.0)

	a := v_blend[3] + a2*(1-v_blend[3])
	v_blend[3] = a

	if a == 0 {
		return
	}

	a2 = a2 / a

	v_blend[0] = v_blend[0]*(1-a2) + r*a2
	v_blend[1] = v_blend[1]*(1-a2) + g*a2
	v_blend[2] = v_blend[2]*(1-a2) + b*a2
}

var (
	v_prev_blend      [4]float32
	v_old_hwblend     float32
	v_last_ramps      [3][256]uint16
	v_have_last_ramps bool
)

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
		if v_blend[i] != v_prev_blend[i] {
			new_ = true
			v_prev_blend[i] = v_blend[i]
		}
	}

	current_gamma := float32(qtext.Bound(0.3, float64(v_gamma.Float()), 3))
	if current_gamma != old_gamma {
		old_gamma = current_gamma
		new_ = true
	}

	current_contrast := qtext.Bound(float32(1), v_contrast.Float(), 3)
	if current_contrast != old_contrast {
		old_contrast = current_contrast
		new_ = true
	}

	if gl_hwblend.Float() != v_old_hwblend {
		new_ = true
		v_old_hwblend = gl_hwblend.Float()
	}

	if !new_ && !force_update {
		if v_have_last_ramps && c.renderer.HWGammaSupported() {
			c.renderer.SetGammaRamp(rampsSlice(&v_last_ramps))
		}
		return
	}

	a := v_blend[3]

	if !c.renderer.HWGammaSupported() || gl_hwblend.Float() == 0 || cl.teamfortress {
		a = 0
	}

	rgb[0] = 255 * v_blend[0] * a
	rgb[1] = 255 * v_blend[1] * a
	rgb[2] = 255 * v_blend[2] * a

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
				ramps[j][i] = uint16(level << 8)
			}
		}
		v_last_ramps = ramps
		v_have_last_ramps = true
		c.renderer.SetGammaRamp(rampsSlice(&ramps))
	}
}

func v_palDistance(r, g, b int, p uint) float64 {
	return math.Sqrt(math.Pow(float64(r-int(host_basepal[p*3+0])), 2) + math.Pow(float64(g-int(host_basepal[p*3+1])), 2) + math.Pow(float64(b-int(host_basepal[p*3+2])), 2))
}

func V_LookUpColourInternal_RGBMap(r, g, b int) byte {
	bestdistance := float64(256 * 256 * 256)
	bestfit := uint(0)

	box := uint(((r >> 5) << 6) + ((g >> 5) << 3) + ((b >> 5) << 0))

	count := uint(rgbmapcounts[box])
	offset := uint(rgbmapoffsets[box])

	for i := uint(0); i < count; i++ {
		p := uint(rgbmapcolours[offset+i])
		distance := v_palDistance(r, g, b, p)
		if distance < bestdistance {
			bestfit = p
			bestdistance = distance
		}
	}

	return byte(bestfit)
}

func V_LookUpColourInternal_RGBMap_NoFullBright(r, g, b int) byte {
	bestdistance := float64(256 * 256 * 256)
	bestfit := uint(0)

	box := uint(((r >> 5) << 6) + ((g >> 5) << 3) + ((b >> 5) << 0))

	box += 8 * 8 * 8

	count := uint(rgbmapcounts[box])
	offset := uint(rgbmapoffsets[box])

	for i := uint(0); i < count; i++ {
		p := uint(rgbmapcolours[offset+i])
		distance := v_palDistance(r, g, b, p)
		if distance < bestdistance {
			bestfit = p
			bestdistance = distance
		}
	}

	return byte(bestfit)
}

func V_LookUpColourInternal_Brute(r, g, b int, maxindex uint) byte {
	bestdistance := float64(256 * 256 * 256)
	bestfit := uint(0)

	for i := uint(0); i < maxindex; i++ {
		distance := v_palDistance(r, g, b, i)
		if distance < bestdistance {
			bestfit = i
			bestdistance = distance
		}
	}

	return byte(bestfit)
}

func V_LookUpColourInt(r, g, b uint) byte {
	if rgbmapcounts != nil {
		return V_LookUpColourInternal_RGBMap(int(r), int(g), int(b))
	}
	return V_LookUpColourInternal_Brute(int(r), int(g), int(b), 256)
}

func V_LookUpColourIntNoFullbright(r, g, b uint) byte {
	if rgbmapcounts != nil {
		return V_LookUpColourInternal_RGBMap_NoFullBright(int(r), int(g), int(b))
	}
	return V_LookUpColourInternal_Brute(int(r), int(g), int(b), 224)
}

func V_LookUpColour(r, g, b float32) byte {
	r = qtext.Bound(float32(0), r, 1)
	g = qtext.Bound(float32(0), g, 1)
	b = qtext.Bound(float32(0), b, 1)

	if rgbmapcounts != nil {
		return V_LookUpColourInternal_RGBMap(int(r*255), int(g*255), int(b*255))
	}
	return V_LookUpColourInternal_Brute(int(r*255), int(g*255), int(b*255), 256)
}

func V_LookUpColourNoFullbright(r, g, b float32) byte {
	r = qtext.Bound(float32(0), r, 1)
	g = qtext.Bound(float32(0), g, 1)
	b = qtext.Bound(float32(0), b, 1)

	if rgbmapcounts != nil {
		return V_LookUpColourInternal_RGBMap_NoFullBright(int(r*255), int(g*255), int(b*255))
	}
	return V_LookUpColourInternal_Brute(int(r*255), int(g*255), int(b*255), 224)
}

func V_BoundOffsets() {
	// absolutely bound refresh relative to entity clipping hull
	// so the view can never be inside a solid wall

	if cl_scene.View.Origin[0] < cl.simorg[0]-14 {
		cl_scene.View.Origin[0] = cl.simorg[0] - 14
	} else if cl_scene.View.Origin[0] > cl.simorg[0]+14 {
		cl_scene.View.Origin[0] = cl.simorg[0] + 14
	}

	if cl_scene.View.Origin[1] < cl.simorg[1]-14 {
		cl_scene.View.Origin[1] = cl.simorg[1] - 14
	} else if cl_scene.View.Origin[1] > cl.simorg[1]+14 {
		cl_scene.View.Origin[1] = cl.simorg[1] + 14
	}

	if cl_scene.View.Origin[2] < cl.simorg[2]-22 {
		cl_scene.View.Origin[2] = cl.simorg[2] - 22
	} else if cl_scene.View.Origin[2] > cl.simorg[2]+30 {
		cl_scene.View.Origin[2] = cl.simorg[2] + 30
	}
}

// Idle swaying
func V_AddIdle() {
	if v_idlescale.Float() == 0 {
		return
	}

	cl_scene.View.Angles[qmath.Roll] = float32(float64(cl_scene.View.Angles[qmath.Roll]) + float64(v_idlescale.Float())*math.Sin(cl.time*float64(v_iroll_cycle.Float()))*float64(v_iroll_level.Float()))
	cl_scene.View.Angles[qmath.Pitch] = float32(float64(cl_scene.View.Angles[qmath.Pitch]) + float64(v_idlescale.Float())*math.Sin(cl.time*float64(v_ipitch_cycle.Float()))*float64(v_ipitch_level.Float()))
	cl_scene.View.Angles[qmath.Yaw] = float32(float64(cl_scene.View.Angles[qmath.Yaw]) + float64(v_idlescale.Float())*math.Sin(cl.time*float64(v_iyaw_cycle.Float()))*float64(v_iyaw_level.Float()))
}

// Roll is induced by movement and damage
func V_CalcViewRoll() {
	side := V_CalcRoll(cl.simangles, cl.simvel)
	adjspeed := float32(20 * qtext.Bound(2, math.Abs(float64(cl_rollangle.Float())), 45))
	if side > cl.rollangle {
		cl.rollangle = float32(float64(cl.rollangle) + cls.frametime*float64(adjspeed))
		if cl.rollangle > side {
			cl.rollangle = side
		}
	} else if side < cl.rollangle {
		cl.rollangle = float32(float64(cl.rollangle) - cls.frametime*float64(adjspeed))
		if cl.rollangle < side {
			cl.rollangle = side
		}
	}
	cl_scene.View.Angles[qmath.Roll] += cl.rollangle

	if v_dmg_time > 0 {
		cl_scene.View.Angles[qmath.Roll] += v_dmg_time / v_kicktime.Float() * v_dmg_roll
		cl_scene.View.Angles[qmath.Pitch] += v_dmg_time / v_kicktime.Float() * v_dmg_pitch
		v_dmg_time = float32(float64(v_dmg_time) - cls.frametime)
	}
}

func (c *Client) V_AddViewWeapon(bob float32) {
	var forward qmath.Vec3
	var weapon int

	cent := &cl.viewent
	c.TP_ParseWeaponModel(cl.model_precache[cl.stats[protocol.StatWeapon]])

	if render.DrawViewModel.Float() == 0 || (render.DrawViewModel.Float() == 2 && scr_fov.Float() > 90) ||
		(view_message.flags&(protocol.PFGib|protocol.PFDead)) != 0 ||
		cl.stats[protocol.StatItems]&protocol.ItemInvisibility != 0 || cl.stats[protocol.StatHealth] <= 0 || !c.Cam_DrawViewModel() {
		cent.current.ModelIndex = 0 // no model
		return
	}

	// angles
	cent.current.Angles[qmath.Yaw] = cl_scene.View.Angles[qmath.Yaw]
	cent.current.Angles[qmath.Pitch] = -cl_scene.View.Angles[qmath.Pitch]
	cent.current.Angles[qmath.Roll] = cl_scene.View.Angles[qmath.Roll]
	// origin
	qmath.AngleVectors(cl_scene.View.Angles, &forward, nil, nil)
	cent.current.Origin = cl_scene.View.Origin
	cent.current.Origin = qmath.MA(cent.current.Origin, float32(float64(bob)*0.4), forward)
	// fudge position around to keep amount of weapon visible roughly equal with different FOV
	if scr_viewsize.Float() == 110 {
		cent.current.Origin[2] += 1
	} else if scr_viewsize.Float() == 100 {
		cent.current.Origin[2] += 2
	} else if scr_viewsize.Float() == 90 {
		cent.current.Origin[2] += 1
	} else if scr_viewsize.Float() == 80 {
		cent.current.Origin[2] += 0.5
	}

	if c.cl_preselectedweapon != 0 && c.cl_preselectedweapon >= 1 && c.cl_preselectedweapon <= 8 && cl.weapon_to_model_index[c.cl_preselectedweapon-1] != 0 {
		weapon = cl.weapon_to_model_index[c.cl_preselectedweapon-1]
	} else {
		weapon = cl.stats[protocol.StatWeapon]
	}

	if cent.current.ModelIndex != weapon {
		cl.viewent.frametime = -1
	} else {
		if cent.current.Frame != view_message.weaponframe {
			cent.frametime = cl.time
			cent.oldframe = cent.current.Frame
		}
	}

	cent.current.ModelIndex = weapon
	cent.current.Frame = view_message.weaponframe
}

func V_CalcIntermissionRefdef() {
	cl_scene.View.Origin = cl.simorg
	cl_scene.View.Angles = cl.simangles

	// we don't draw weapon in intermission
	cl.viewent.current.ModelIndex = 0

	// always idle in intermission
	old := v_idlescale.Float()
	v_idlescale.SetFloatRaw(1)
	V_AddIdle()
	v_idlescale.SetFloatRaw(old)
}

func (c *Client) V_CalcRefdef() {
	var forward qmath.Vec3
	var height_adjustment float32

	if v_viewheight.Float() != 0 {
		height_adjustment = qtext.Bound(float32(-7), v_viewheight.Float(), 4)
	} else {
		height_adjustment = V_CalcBob()
	}

	// set up the refresh position
	cl_scene.View.Origin = cl.simorg

	// never let it sit exactly on a node line, because a water plane can
	// dissapear when viewed with the eye exactly on it.
	// the server protocol only specifies to 1/8 pixel, so add 1/16 in each axis
	cl_scene.View.Origin[0] = float32(float64(cl_scene.View.Origin[0]) + 1.0/16)
	cl_scene.View.Origin[1] = float32(float64(cl_scene.View.Origin[1]) + 1.0/16)
	cl_scene.View.Origin[2] = float32(float64(cl_scene.View.Origin[2]) + 1.0/16)

	// add view height
	if view_message.flags&protocol.PFGib != 0 {
		cl_scene.View.Origin[2] += 8 // gib view height
	} else if view_message.flags&protocol.PFDead != 0 && cl.stats[protocol.StatHealth] <= 0 {
		cl_scene.View.Origin[2] -= 16 // corpse view height
	} else {
		cl_scene.View.Origin[2] += 22 // normal view height

		cl_scene.View.Origin[2] += height_adjustment

		// smooth out stair step ups
		cl_scene.View.Origin[2] += cl.crouch
	}

	// set up refresh view angles
	cl_scene.View.Angles = cl.simangles
	V_CalcViewRoll()
	V_AddIdle()

	if v_gunkick.Float() != 0 {
		// add weapon kick offset
		qmath.AngleVectors(cl_scene.View.Angles, &forward, nil, nil)
		cl_scene.View.Origin = qmath.MA(cl_scene.View.Origin, cl.punchangle, forward)

		// add weapon kick angle
		cl_scene.View.Angles[qmath.Pitch] = float32(float64(cl_scene.View.Angles[qmath.Pitch]) + float64(cl.punchangle)*0.5)
	}

	if view_message.flags&protocol.PFDead != 0 && cl.stats[protocol.StatHealth] <= 0 {
		cl_scene.View.Angles[qmath.Roll] = 80 // dead view angle
	}

	c.V_AddViewWeapon(height_adjustment)
}

func DropPunchAngle() {
	if cl.ideal_punchangle < cl.punchangle {
		if cl.ideal_punchangle == -2 { // small kick
			cl.punchangle = float32(float64(cl.punchangle) - 20*cls.frametime)
		} else { // big kick
			cl.punchangle = float32(float64(cl.punchangle) - 40*cls.frametime)
		}

		if cl.punchangle < cl.ideal_punchangle {
			cl.punchangle = cl.ideal_punchangle
			cl.ideal_punchangle = 0
		}
	} else {
		cl.punchangle = float32(float64(cl.punchangle) + 20*cls.frametime)
		if cl.punchangle > 0 {
			cl.punchangle = 0
		}
	}
}

// The player's clipping box goes from (-16 -16 -24) to (16 16 32) from
// the entity origin, so any view position inside that will be valid
var view_frame *frame_t
var view_message *player_state_t

// V_UpdateScene copies the clocks of the client and the server's rules for
// drawing into the scene and puts the weapon in the player's hand there.
func (c *Client) V_UpdateScene() {
	cl_scene.Time = cl.time
	cl_scene.FrameTime = cls.frametime
	cl_scene.Paused = cl.paused != 0
	cl_scene.Gravity = c.cl_pmove.Vars.Gravity

	cl_scene.ViewPlayer = cl.viewplayernum
	cl_scene.FullbrightSkins = cl.fbskins
	cl_scene.MinLight = cl.minlight
	cl_scene.AllowLumas = com_serveractive || cl.allow_lumas

	c.V_UpdateViewModel()
}

// V_UpdateViewModel builds the entity of the weapon in hand from the view
// entity.
func (c *Client) V_UpdateViewModel() {
	gun := &cl_scene.ViewModel
	*gun = render.Entity{}

	// the weapon index can be stale during a map change
	cent := &cl.viewent
	if cent.current.ModelIndex == 0 || cent.current.ModelIndex >= protocol.MaxModels {
		return
	}
	gun.Model = cl.model_precache[cent.current.ModelIndex]
	if gun.Model == nil {
		return
	}

	gun.Origin = cent.current.Origin
	gun.Angles = cent.current.Angles
	gun.Flags = render.FlagWeaponModel | render.FlagNoShadow
	if render.LerpMuzzleHack.Float() != 0 {
		if cent.current.ModelIndex != c.cl_modelindices[mi_vaxe] &&
			cent.current.ModelIndex != c.cl_modelindices[mi_vbio] &&
			cent.current.ModelIndex != c.cl_modelindices[mi_vgrap] &&
			cent.current.ModelIndex != c.cl_modelindices[mi_vknife] &&
			cent.current.ModelIndex != c.cl_modelindices[mi_vknife2] &&
			cent.current.ModelIndex != c.cl_modelindices[mi_vmedi] &&
			cent.current.ModelIndex != c.cl_modelindices[mi_vspan] {
			gun.Flags |= render.FlagLimitLerp
		}
	}

	gun.Frame = cent.current.Frame
	if cent.frametime >= 0 && cent.frametime <= cl.time {
		gun.OldFrame = cent.oldframe
		gun.FrameLerp = float32((cl.time - cent.frametime) * 10)
	} else {
		gun.OldFrame = gun.Frame
		gun.FrameLerp = -1
	}
}

// V_DrawScene has the renderer draw the scene and works out the screen
// blend for the place the view is in.
func (c *Client) V_DrawScene() {
	c.V_UpdateScene()

	leaf := cl.worldmodel.PointInLeaf(cl_scene.View.Origin)
	V_SetContentsColor(int(leaf.Contents))
	V_CalcBlend()

	c.renderer.RenderView(&cl_scene)

	for _, radius := range c.renderer.GlowsAroundView() {
		V_AddLightBlend(1, 0.5, 0, float32(float64(radius)*0.0003))
	}
}

func (c *Client) V_RenderView() {
	cl.simangles[qmath.Roll] = 0 // FIXME @@@

	if cls.state != ca_active {
		V_CalcBlend()
		return
	}

	view_frame = &cl.frames[cl.validsequence&protocol.UpdateMask]
	view_message = &view_frame.playerstate[cl.viewplayernum]

	DropPunchAngle()
	if cl.intermission != 0 { // intermission / finale rendering
		V_CalcIntermissionRefdef()
	} else {
		c.V_CalcRefdef()
	}

	c.V_DrawScene()
}

func V_Shutdown() {
	rgbmapcounts = nil
	rgbmapoffsets = nil
	rgbmapcolours = nil
}

func Change_v_idle(v *cvar.Var, value string) bool {
	// Don't allow cheating in TF
	return cl.teamfortress && cls.state >= ca_connected && cmd.CurrentBuffer != cmd.ServerBuffer
}
