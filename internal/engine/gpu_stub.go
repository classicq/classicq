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

package engine

import (
	"math"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// gpu_stub.c

// Check_Gamma corrects the palette with the gamma of the -gamma parameter.
// It returns that gamma and whether the parameter was there.
func (r *Renderer) Check_Gamma(pal []byte) (float32, bool) {
	var palette [768]byte

	given := false
	if i := sys.Param("-gamma"); i != 0 && i+1 < len(sys.Args()) {
		r.vid_gamma = float32(qtext.Bound(0.3, float64(qtext.ParseFloat(sys.Args()[i+1])), 1))
		given = true
	} else {
		r.vid_gamma = 1
	}

	if r.vid_gamma != 1 {
		for i := 0; i < 256; i++ {
			inf := float32(255*math.Pow((float64(i)+0.5)/255.5, float64(r.vid_gamma)) + 0.5)
			if inf > 255 {
				inf = 255
			}

			r.vid_gamma_table[i] = byte(inf)
		}
	} else {
		for i := 0; i < 256; i++ {
			r.vid_gamma_table[i] = byte(i)
		}
	}

	for i := 0; i < 768; i++ {
		palette[i] = r.vid_gamma_table[pal[i]]
	}

	copy(pal, palette[:])

	return r.vid_gamma, given
}

func (r *Renderer) VID_SetPalette(palette []byte) {
	// 8 8 8 encoding
	pal := palette
	for i := 0; i < 256; i++ {
		red := uint32(pal[0])
		green := uint32(pal[1])
		blue := uint32(pal[2])
		pal = pal[3:]

		r.d_8to24table[i] = (255 << 24) + (blue << 16) + (green << 8) + (red << 0)
	}
	r.d_8to24table[255] = 0 // 255 is transparent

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
		r.d_8to24table2[i] = (255 << 24) + (blue << 16) + (green << 8) + (red << 0)
	}

	r.d_8to24table2[255] = 0 // 255 is transparent
}

// A colour as "r g b" or as a palette index, with full alpha.
func (r *Renderer) StringToRGB(s string) [4]byte {
	var rgb [4]byte

	qtext.Tokenize(s)
	if qtext.Argc() == 3 {
		rgb[0] = byte(qtext.ParseInt(qtext.Argv(0)))
		rgb[1] = byte(qtext.ParseInt(qtext.Argv(1)))
		rgb[2] = byte(qtext.ParseInt(qtext.Argv(2)))
	} else {
		col := r.d_8to24table[byte(qtext.ParseInt(s))]
		rgb[0] = byte(col)
		rgb[1] = byte(col >> 8)
		rgb[2] = byte(col >> 16)
	}
	rgb[3] = 255
	return rgb
}

var gl_max_size_default = 2048

var gl_max_size = cvar.Var{Name: "gl_max_size", Default: "512"}

var r_netgraph = cvar.Var{Name: "r_netgraph", Default: "0"}

var r_cache_thrash bool
var frustum [4]qmath.Plane
var gl_fbo = true

var gl_clear = cvar.Var{Name: "gl_clear", Default: "1"}

// the client and the screen code register these among their own
var (
	r_explosiontype = cvar.Var{Name: "r_explosionType", Default: "8"}
	cl_drawgun      = cvar.Var{Name: "r_drawviewmodel", Default: "1"}
	r_viewmodelsize = cvar.Var{Name: "r_viewmodelSize", Default: "0.65"}
	scr_coloredText = cvar.Var{Name: "scr_coloredText", Default: "0"}
)

func R_Set2D() {}

func Draw_SetSize(width, height uint) {}

// ---- FBO / post-process shims, the real pass lives in gpu_vid.c ----

func R_FBO_Init(width, height int) bool {
	return true
}

func R_FBO_Bind()   {}
func R_FBO_Unbind() {}

func R_FBO_GetColorTexture() uint {
	return 0
}

func R_PostProcess_IsReady() bool {
	return true
}

func (r *Renderer) R_PostProcess_Draw(color_tex uint, gamma, contrast float32, blend []float32) {
	r.GPU_SetPostParams(gamma, contrast, blend)
}

func (r *Renderer) R_PostProcess_CrtGamma() float32 {
	return r.GPU_CrtCompGamma()
}

// some cvars are registered only so old configs load without warnings
var (
	r_drawentities              = cvar.Var{Name: "r_drawentities", Default: "1"}
	r_lerpframes                = cvar.Var{Name: "r_lerpframes", Default: "1"}
	r_lerpmuzzlehack            = cvar.Var{Name: "r_lerpmuzzlehack", Default: "1"}
	r_drawflame                 = cvar.Var{Name: "r_drawflame", Default: "1"}
	r_speeds                    = cvar.Var{Name: "r_speeds", Default: "0"}
	r_fullbright                = cvar.Var{Name: "r_fullbright", Default: "1"}
	r_lightmap                  = cvar.Var{Name: "r_lightmap", Default: "1"}
	gl_shaftlight               = cvar.Var{Name: "gl_shaftlight", Default: "1"}
	r_wateralpha                = cvar.Var{Name: "r_wateralpha", Default: "1"}
	r_fastturb                  = cvar.Var{Name: "r_fastturb", Default: "0"}
	r_dynamic                   = cvar.Var{Name: "r_dynamic", Default: "1"}
	r_novis                     = cvar.Var{Name: "r_novis", Default: "0"}
	r_fullbrightSkins           = cvar.Var{Name: "r_fullbrightSkins", Default: "0"}
	r_fastsky                   = cvar.Var{Name: "r_fastsky", Default: "0"}
	r_skycolor                  = cvar.Var{Name: "r_skycolor", Default: "4"}
	gl_colorlights              = cvar.Var{Name: "gl_colorlights", Default: "1"}
	r_farclip                   = cvar.Var{Name: "r_farclip", Default: "8192"}
	gl_detail                   = cvar.Var{Name: "gl_detail", Default: "0"}
	gl_caustics                 = cvar.Var{Name: "gl_caustics", Default: "1"}
	gl_subdivide_size           = cvar.Var{Name: "gl_subdivide_size", Default: "128", Flags: cvar.Archive}
	gl_clearColor               = cvar.Var{Name: "gl_clearColor", Default: "0 0 0"}
	gl_cull                     = cvar.Var{Name: "gl_cull", Default: "1"}
	gl_smoothmodels             = cvar.Var{Name: "gl_smoothmodels", Default: "0"}
	gl_polyblend                = cvar.Var{Name: "gl_polyblend", Default: "1"}
	gl_flashblend               = cvar.Var{Name: "gl_flashblend", Default: "0"}
	gl_playermip                = cvar.Var{Name: "gl_playermip", Default: "0"}
	gl_finish                   = cvar.Var{Name: "gl_finish", Default: "0"}
	gl_fb_bmodels               = cvar.Var{Name: "gl_fb_bmodels", Default: "1"}
	gl_fb_models                = cvar.Var{Name: "gl_fb_models", Default: "1"}
	gl_lightmode                = cvar.Var{Name: "gl_lightmode", Default: "1"}
	gl_water_program            = cvar.Var{Name: "gl_water_program", Default: "1"}
	gl_part_explosions          = cvar.Var{Name: "gl_part_explosions", Default: "1"}
	gl_part_trails              = cvar.Var{Name: "gl_part_trails", Default: "0"}
	gl_part_spikes              = cvar.Var{Name: "gl_part_spikes", Default: "0"}
	gl_part_gunshots            = cvar.Var{Name: "gl_part_gunshots", Default: "2"}
	gl_part_blood               = cvar.Var{Name: "gl_part_blood", Default: "0"}
	gl_part_telesplash          = cvar.Var{Name: "gl_part_telesplash", Default: "0"}
	gl_part_blobs               = cvar.Var{Name: "gl_part_blobs", Default: "0"}
	gl_part_lavasplash          = cvar.Var{Name: "gl_part_lavasplash", Default: "1"}
	gl_part_inferno             = cvar.Var{Name: "gl_part_inferno", Default: "1"}
	gl_miptexLevel              = cvar.Var{Name: "gl_miptexLevel", Default: "0"}
	gl_scaleModelTextures       = cvar.Var{Name: "gl_scaleModelTextures", Default: "0"}
	gl_scaleTurbTextures        = cvar.Var{Name: "gl_scaleTurbTextures", Default: "1"}
	gl_externalTextures_world   = cvar.Var{Name: "gl_externalTextures_world", Default: "1"}
	gl_externalTextures_bmodels = cvar.Var{Name: "gl_externalTextures_bmodels", Default: "1"}
)

var stub_cvars = []*cvar.Var{
	&r_drawentities, &r_lerpframes, &r_lerpmuzzlehack, &r_drawflame, &r_speeds,
	&r_fullbright, &r_lightmap, &gl_shaftlight, &r_wateralpha, &r_fastturb,
	&r_dynamic, &r_novis, &r_netgraph, &r_fullbrightSkins, &r_fastsky,
	&r_skycolor, &gl_colorlights, &r_farclip, &gl_detail, &gl_caustics,
	&gl_subdivide_size, &gl_clear, &gl_clearColor, &gl_cull, &gl_smoothmodels,
	&gl_polyblend, &gl_flashblend, &gl_playermip, &gl_finish, &gl_fb_bmodels,
	&gl_fb_models, &gl_lightmode, &model.LoadLitFiles, &r_skyname, &gl_water_program,
	&gl_part_explosions, &gl_part_trails, &gl_part_spikes, &gl_part_gunshots,
	&gl_part_blood, &gl_part_telesplash, &gl_part_blobs, &gl_part_lavasplash,
	&gl_part_inferno, &gl_max_size,
	&gl_miptexLevel, &gl_scaleModelTextures, &gl_scaleTurbTextures,
	&gl_externalTextures_world, &gl_externalTextures_bmodels,
	&r_crt_phosphor, &r_crt_dotbloom, &vid_framesinflight,
}

func (r *Renderer) R_CvarInit() {
	r_skyname.OnChange = r.OnChange_r_skyname
	r_drawflat_walls.OnChange = r.r_drawflat_walls_callback
	r_drawflat_floors_ceilings.OnChange = r.r_drawflat_floors_ceilings_callback
	r_drawflat_slopes.OnChange = r.r_drawflat_slopes_callback
	gl_crosshairimage.OnChange = r.OnChange_gl_crosshairimage
	gl_consolefont.OnChange = r.OnChange_gl_consolefont
	gl_smoothfont.OnChange = r.OnChange_gl_smoothfont
	gl_crosshairalpha.PostChange = r.PostChange_crosshairstuff
	for _, v := range []*cvar.Var{&crosshair, &crosshaircolor, &crosshairsize, &cl_crossx, &cl_crossy} {
		v.PostChange = r.PostChange_crosshairstuff
	}

	for _, v := range stub_cvars {
		cvar.Register(v)
	}

	R_Particles_CvarInit()

	cmd.AddCommand("loadsky", r.R_LoadSky_f)
}

var r_origin, vpn, vright, vup qmath.Vec3
var r_framecount int
var c_alias_polys int
var currententity *entity_t
var r_viewleaf, r_oldviewleaf *model.Leaf
var r_viewleaf2, r_oldviewleaf2 *model.Leaf // for watervis hack

func R_CommonCvarInit() {}
