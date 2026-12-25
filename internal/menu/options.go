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

package menu

import (
	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/render"
)

func (m *Menu) optionsCommand() {
	m.enter(stateOptions)
}

func (m *Menu) goToConsole() {
	m.state = stateNone
	input.KeyDest = input.DestConsole
}

func resetToDefaults() {
	cmd.AddText("exec default.cfg\n")
}

func saveConfiguration() {
	cmd.AddText("cfg_save default.cfg\n")
}

func (m *Menu) drawOptions() {
	var fullscreen int

	m.drawPic(m.plaquePic, 16, 4, 32, 144)
	m.drawPic(m.optionsTitlePic, (320-144)/2, 4, 144, 24)

	fullscreen = qmath.Btoi(m.renderer.Fullscreen())
	if fullscreen != m.optionsFullscreen {
		if fullscreen != 0 {
			m.optionsPage.hide(m.useMouseItem)
		} else {
			m.optionsPage.show(m.useMouseItem)
		}

		m.optionsFullscreen = fullscreen
	}

	m.drawPage(m.optionsPage)
}

func (m *Menu) fpsCommand() {
	m.enter(stateFPS)
}

var explosionTypeValues = []string{
	"fire + sparks",
	"fire only",
	"teleport",
	"blood",
	"big blood",
	"dbl gunshot",
	"blob effect",
	"big explosion",
}

var muzzleFlashValues = []string{
	"off",
	"on",
	"own off",
}

var deadBodyFilterValues = []string{
	"off",
	"on (normal)",
	"on (instant)",
}

var rocketToGrenadeValues = []string{
	"normal",
	"grenade",
}

var rocketTrailValues = []string{
	"off",
	"normal",
	"grenade",
	"alt normal",
	"slight blood",
	"big blood",
	"tracer 1",
	"tracer 2",
}

var powerupGlowValues = []string{
	"off",
	"on",
	"own off",
}

var maxFPSPresets = []int{77, 154, 231, 308, 385, 462, 616, 770, 924, 1001}

func fpsFastMode() {
	render.ExplosionType.SetFloat(1)
	client.ExplosionLight.SetFloat(0)
	client.MuzzleFlash.SetFloat(0)
	client.GibFilter.SetFloat(1)
	client.DeadBodyFilter.SetFloat(1)
	client.RocketLight.SetFloat(0)
	client.PowerupGlow.SetFloat(0)
	render.DrawFlame.SetFloat(0)
	render.FastSky.SetFloat(1)
	client.RocketTrail.SetFloat(1)
	client.DamageShift.SetFloat(0)
	client.BonusFlash.SetFloat(0)
	render.FlashBlend.SetFloat(1)
	render.DynamicLights.SetFloat(0)
	render.PartExplosions.SetFloat(0)
	render.PartTrails.SetFloat(0)
	render.PartSpikes.SetFloat(0)
	render.PartGunshots.SetFloat(0)
	render.PartBlood.SetFloat(0)
	render.PartTeleSplash.SetFloat(0)
	render.PartBlobs.SetFloat(0)
	render.PartLavaSplash.SetFloat(0)
	render.PartInferno.SetFloat(0)
}

func fpsHighQuality() {
	render.ExplosionType.SetFloat(0)
	client.ExplosionLight.SetFloat(1)
	client.MuzzleFlash.SetFloat(1)
	client.GibFilter.SetFloat(0)
	client.DeadBodyFilter.SetFloat(0)
	client.RocketLight.SetFloat(1)
	client.PowerupGlow.SetFloat(2)
	render.DrawFlame.SetFloat(1)
	render.FastSky.SetFloat(0)
	client.RocketTrail.SetFloat(1)
	client.DamageShift.SetFloat(1)
	client.BonusFlash.SetFloat(1)
	render.FlashBlend.SetFloat(0)
	render.DynamicLights.SetFloat(1)
	render.PartExplosions.SetFloat(1)
	render.PartTrails.SetFloat(1)
	render.PartSpikes.SetFloat(1)
	render.PartGunshots.SetFloat(1)
	render.PartBlood.SetFloat(1)
	render.PartTeleSplash.SetFloat(1)
	render.PartBlobs.SetFloat(1)
	render.PartLavaSplash.SetFloat(1)
	render.PartInferno.SetFloat(1)
}

func (m *Menu) drawFPS() {
	m.drawPic(m.plaquePic, 16, 4, 32, 144)
	m.drawPic(m.customizeTitlePic, (320-184)/2, 4, 184, 24)

	m.drawPage(m.fpsPage)
}
