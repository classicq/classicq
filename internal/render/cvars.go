// Copyright (C) 2026 classicQ contributors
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

package render

import (
	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/model"
)

var maxSizeDefault = 2048

var maxSize = cvar.Var{Name: "gl_max_size", Default: "512"}

// NetGraph switches the network graph on. The screen code draws it.
var NetGraph = cvar.Var{Name: "r_netgraph", Default: "0"}

// ClearFrame has every frame start from a cleared screen.
var ClearFrame = cvar.Var{Name: "gl_clear", Default: "1"}

// The client and the screen code register these among their own.
var (
	ExplosionType = cvar.Var{Name: "r_explosionType", Default: "8"}
	DrawViewModel = cvar.Var{Name: "r_drawviewmodel", Default: "1"}
	ViewModelSize = cvar.Var{Name: "r_viewmodelSize", Default: "0.65"}
	ColoredText   = cvar.Var{Name: "scr_coloredText", Default: "0"}
)

// The cvars Register registers. Some are here only so that old configs
// load without warnings.
var (
	drawEntities           = cvar.Var{Name: "r_drawentities", Default: "1"}
	lerpFrames             = cvar.Var{Name: "r_lerpframes", Default: "1"}
	LerpMuzzleHack         = cvar.Var{Name: "r_lerpmuzzlehack", Default: "1"}
	DrawFlame              = cvar.Var{Name: "r_drawflame", Default: "1"}
	speeds                 = cvar.Var{Name: "r_speeds", Default: "0"}
	fullbright             = cvar.Var{Name: "r_fullbright", Default: "1"}
	lightmapOnly           = cvar.Var{Name: "r_lightmap", Default: "1"}
	shaftLight             = cvar.Var{Name: "gl_shaftlight", Default: "1"}
	waterAlpha             = cvar.Var{Name: "r_wateralpha", Default: "1"}
	fastTurb               = cvar.Var{Name: "r_fastturb", Default: "0"}
	DynamicLights          = cvar.Var{Name: "r_dynamic", Default: "1"}
	noVis                  = cvar.Var{Name: "r_novis", Default: "0"}
	FullbrightSkins        = cvar.Var{Name: "r_fullbrightSkins", Default: "0"}
	FastSky                = cvar.Var{Name: "r_fastsky", Default: "0"}
	skyColor               = cvar.Var{Name: "r_skycolor", Default: "4"}
	colorLights            = cvar.Var{Name: "gl_colorlights", Default: "1"}
	farClip                = cvar.Var{Name: "r_farclip", Default: "8192"}
	detail                 = cvar.Var{Name: "gl_detail", Default: "0"}
	caustics               = cvar.Var{Name: "gl_caustics", Default: "1"}
	subdivideSize          = cvar.Var{Name: "gl_subdivide_size", Default: "128", Flags: cvar.Archive}
	clearColor             = cvar.Var{Name: "gl_clearColor", Default: "0 0 0"}
	cull                   = cvar.Var{Name: "gl_cull", Default: "1"}
	smoothModels           = cvar.Var{Name: "gl_smoothmodels", Default: "0"}
	PolyBlend              = cvar.Var{Name: "gl_polyblend", Default: "1"}
	FlashBlend             = cvar.Var{Name: "gl_flashblend", Default: "0"}
	playerMip              = cvar.Var{Name: "gl_playermip", Default: "0"}
	finish                 = cvar.Var{Name: "gl_finish", Default: "0"}
	fullbrightBModels      = cvar.Var{Name: "gl_fb_bmodels", Default: "1"}
	fullbrightModels       = cvar.Var{Name: "gl_fb_models", Default: "1"}
	lightMode              = cvar.Var{Name: "gl_lightmode", Default: "1"}
	waterProgram           = cvar.Var{Name: "gl_water_program", Default: "1"}
	PartExplosions         = cvar.Var{Name: "gl_part_explosions", Default: "1"}
	PartTrails             = cvar.Var{Name: "gl_part_trails", Default: "0"}
	PartSpikes             = cvar.Var{Name: "gl_part_spikes", Default: "0"}
	PartGunshots           = cvar.Var{Name: "gl_part_gunshots", Default: "2"}
	PartBlood              = cvar.Var{Name: "gl_part_blood", Default: "0"}
	PartTeleSplash         = cvar.Var{Name: "gl_part_telesplash", Default: "0"}
	PartBlobs              = cvar.Var{Name: "gl_part_blobs", Default: "0"}
	PartLavaSplash         = cvar.Var{Name: "gl_part_lavasplash", Default: "1"}
	PartInferno            = cvar.Var{Name: "gl_part_inferno", Default: "1"}
	miptexLevel            = cvar.Var{Name: "gl_miptexLevel", Default: "0"}
	scaleModelTextures     = cvar.Var{Name: "gl_scaleModelTextures", Default: "0"}
	scaleTurbTextures      = cvar.Var{Name: "gl_scaleTurbTextures", Default: "1"}
	externalWorldTextures  = cvar.Var{Name: "gl_externalTextures_world", Default: "1"}
	externalBModelTextures = cvar.Var{Name: "gl_externalTextures_bmodels", Default: "1"}
)

var rendererVars = []*cvar.Var{
	&drawEntities, &lerpFrames, &LerpMuzzleHack, &DrawFlame, &speeds,
	&fullbright, &lightmapOnly, &shaftLight, &waterAlpha, &fastTurb,
	&DynamicLights, &noVis, &NetGraph, &FullbrightSkins, &FastSky,
	&skyColor, &colorLights, &farClip, &detail, &caustics,
	&subdivideSize, &ClearFrame, &clearColor, &cull, &smoothModels,
	&PolyBlend, &FlashBlend, &playerMip, &finish, &fullbrightBModels,
	&fullbrightModels, &lightMode, &model.LoadLitFiles, &SkyName, &waterProgram,
	&PartExplosions, &PartTrails, &PartSpikes, &PartGunshots,
	&PartBlood, &PartTeleSplash, &PartBlobs, &PartLavaSplash,
	&PartInferno, &maxSize,
	&miptexLevel, &scaleModelTextures, &scaleTurbTextures,
	&externalWorldTextures, &externalBModelTextures,
	&CRTPhosphor, &CRTDotBloom, &framesInFlight,
}

// Register registers the cvars and commands of the renderer.
func (r *Renderer) Register() {
	SkyName.OnChange = r.onSkyName
	FlatWalls.OnChange = r.onFlatWalls
	FlatFloorsCeilings.OnChange = r.onFlatFloorsCeilings
	FlatSlopes.OnChange = r.onFlatSlopes
	crosshairImage.OnChange = r.onCrosshairImage
	consoleFont.OnChange = r.onConsoleFont
	smoothFont.OnChange = r.onSmoothFont
	crosshairAlpha.PostChange = r.crosshairChanged
	for _, v := range []*cvar.Var{&Crosshair, &CrosshairColor, &CrosshairSize, &CrossX, &CrossY} {
		v.PostChange = r.crosshairChanged
	}

	for _, v := range rendererVars {
		cvar.Register(v)
	}

	registerParticles()

	cmd.AddCommand("loadsky", r.loadSkyCommand)
}
