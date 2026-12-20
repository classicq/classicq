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
	"math"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// gpu_stub.c

// checkGamma corrects the palette with the gamma of the -gamma parameter.
// It returns that gamma and whether the parameter was there.
func (r *Renderer) checkGamma(pal []byte) (float32, bool) {
	var palette [768]byte

	given := false
	if i := sys.Param("-gamma"); i != 0 && i+1 < len(sys.Args()) {
		r.Gamma = float32(qtext.Bound(0.3, float64(qtext.ParseFloat(sys.Args()[i+1])), 1))
		given = true
	} else {
		r.Gamma = 1
	}

	if r.Gamma != 1 {
		for i := 0; i < 256; i++ {
			inf := float32(255*math.Pow((float64(i)+0.5)/255.5, float64(r.Gamma)) + 0.5)
			if inf > 255 {
				inf = 255
			}

			r.gammaTable[i] = byte(inf)
		}
	} else {
		for i := 0; i < 256; i++ {
			r.gammaTable[i] = byte(i)
		}
	}

	for i := 0; i < 768; i++ {
		palette[i] = r.gammaTable[pal[i]]
	}

	copy(pal, palette[:])

	return r.Gamma, given
}

func (r *Renderer) setPalette(palette []byte) {
	// 8 8 8 encoding
	pal := palette
	for i := 0; i < 256; i++ {
		red := uint32(pal[0])
		green := uint32(pal[1])
		blue := uint32(pal[2])
		pal = pal[3:]

		r.paletteRGBA[i] = (255 << 24) + (blue << 16) + (green << 8) + (red << 0)
	}
	r.paletteRGBA[255] = 0 // 255 is transparent

	// Tonik: create a brighter palette for bmodel textures
	pal = palette
	for i := 0; i < 256; i++ {
		red := uint32(float64(pal[0]) * (2.0 / 1.5))
		if red > 255 {
			red = 255
		}
		green := uint32(float64(pal[1]) * (2.0 / 1.5))
		if green > 255 {
			green = 255
		}
		blue := uint32(float64(pal[2]) * (2.0 / 1.5))
		if blue > 255 {
			blue = 255
		}
		pal = pal[3:]
		r.paletteRGBABright[i] = (255 << 24) + (blue << 16) + (green << 8) + (red << 0)
	}

	r.paletteRGBABright[255] = 0 // 255 is transparent
}

// A colour as "r g b" or as a palette index, with full alpha.
func (r *Renderer) stringToRGB(s string) [4]byte {
	var rgb [4]byte

	qtext.Tokenize(s)
	if qtext.Argc() == 3 {
		rgb[0] = byte(qtext.ParseInt(qtext.Argv(0)))
		rgb[1] = byte(qtext.ParseInt(qtext.Argv(1)))
		rgb[2] = byte(qtext.ParseInt(qtext.Argv(2)))
	} else {
		col := r.paletteRGBA[byte(qtext.ParseInt(s))]
		rgb[0] = byte(col)
		rgb[1] = byte(col >> 8)
		rgb[2] = byte(col >> 16)
	}
	rgb[3] = 255
	return rgb
}

var maxSizeDefault = 2048

var maxSize = cvar.Var{Name: "gl_max_size", Default: "512"}

var NetGraph = cvar.Var{Name: "r_netgraph", Default: "0"}

var ClearFrame = cvar.Var{Name: "gl_clear", Default: "1"}

// the client and the screen code register these among their own
var (
	ExplosionType = cvar.Var{Name: "r_explosionType", Default: "8"}
	DrawViewModel = cvar.Var{Name: "r_drawviewmodel", Default: "1"}
	ViewModelSize = cvar.Var{Name: "r_viewmodelSize", Default: "0.65"}
	ColoredText   = cvar.Var{Name: "scr_coloredText", Default: "0"}
)

// some cvars are registered only so old configs load without warnings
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
