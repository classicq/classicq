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
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// gpu_stub.c

var d_8to24table [256]uint32
var d_8to24table2 [256]uint32
var vid_gamma float32 = 1.0
var vid_gamma_table [256]byte

func Check_Gamma(pal []byte) {
	var palette [768]byte

	if i := sys.COM_CheckParm("-gamma"); i != 0 && i+1 < sys.Com_argc {
		vid_gamma = float32(qtext.Bound(0.3, float64(qtext.Q_atof(sys.Com_argv[i+1])), 1))
		cvar.Cvar_SetDefault(&v_gamma, vid_gamma)
	} else {
		vid_gamma = 1
	}

	if vid_gamma != 1 {
		for i := 0; i < 256; i++ {
			inf := float32(255*math.Pow((float64(i)+0.5)/255.5, float64(vid_gamma)) + 0.5)
			if inf > 255 {
				inf = 255
			}

			vid_gamma_table[i] = byte(inf)
		}
	} else {
		for i := 0; i < 256; i++ {
			vid_gamma_table[i] = byte(i)
		}
	}

	for i := 0; i < 768; i++ {
		palette[i] = vid_gamma_table[pal[i]]
	}

	copy(pal, palette[:])
}

func VID_SetPalette(palette []byte) {
	// 8 8 8 encoding
	pal := palette
	for i := 0; i < 256; i++ {
		r := uint32(pal[0])
		g := uint32(pal[1])
		b := uint32(pal[2])
		pal = pal[3:]

		d_8to24table[i] = (255 << 24) + (b << 16) + (g << 8) + (r << 0)
	}
	d_8to24table[255] = 0 // 255 is transparent

	// Tonik: create a brighter palette for bmodel textures
	pal = palette
	for i := 0; i < 256; i++ {
		r := uint32(float64(pal[0]) * (2.0 / 1.5))
		if r > 255 {
			r = 255
		}
		g := uint32(float64(pal[1]) * (2.0 / 1.5))
		if g > 255 {
			g = 255
		}
		b := uint32(float64(pal[2]) * (2.0 / 1.5))
		if b > 255 {
			b = 255
		}
		pal = pal[3:]
		d_8to24table2[i] = (255 << 24) + (b << 16) + (g << 8) + (r << 0)
	}

	d_8to24table2[255] = 0 // 255 is transparent
}

// shared globals
var texture_extension_number = 1
var currenttexture = -1
var gl_max_size_default = 2048

var gl_max_size = cvar.Cvar_t{Name: "gl_max_size", String: "512"}

var r_netgraph = cvar.Cvar_t{Name: "r_netgraph", String: "0"}

var netgraphtexture int

var r_cache_thrash bool
var frustum [4]qmath.Mplane_t
var gl_fbo = true

var gl_clear = cvar.Cvar_t{Name: "gl_clear", String: "1"}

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

func R_PostProcess_Draw(color_tex uint, gamma, contrast float32, blend []float32) {
	GPU_SetPostParams(gamma, contrast, blend)
}

func R_PostProcess_CrtGamma() float32 {
	return GPU_CrtCompGamma()
}

var r_refdef refdef_t

// some cvars are registered only so old configs load without warnings
var (
	r_drawentities              = cvar.Cvar_t{Name: "r_drawentities", String: "1"}
	r_lerpframes                = cvar.Cvar_t{Name: "r_lerpframes", String: "1"}
	r_lerpmuzzlehack            = cvar.Cvar_t{Name: "r_lerpmuzzlehack", String: "1"}
	r_drawflame                 = cvar.Cvar_t{Name: "r_drawflame", String: "1"}
	r_speeds                    = cvar.Cvar_t{Name: "r_speeds", String: "0"}
	r_fullbright                = cvar.Cvar_t{Name: "r_fullbright", String: "1"}
	r_lightmap                  = cvar.Cvar_t{Name: "r_lightmap", String: "1"}
	gl_shaftlight               = cvar.Cvar_t{Name: "gl_shaftlight", String: "1"}
	r_wateralpha                = cvar.Cvar_t{Name: "r_wateralpha", String: "1"}
	r_fastturb                  = cvar.Cvar_t{Name: "r_fastturb", String: "0"}
	r_dynamic                   = cvar.Cvar_t{Name: "r_dynamic", String: "1"}
	r_novis                     = cvar.Cvar_t{Name: "r_novis", String: "0"}
	r_fullbrightSkins           = cvar.Cvar_t{Name: "r_fullbrightSkins", String: "0"}
	r_fastsky                   = cvar.Cvar_t{Name: "r_fastsky", String: "0"}
	r_skycolor                  = cvar.Cvar_t{Name: "r_skycolor", String: "4"}
	gl_colorlights              = cvar.Cvar_t{Name: "gl_colorlights", String: "1"}
	r_farclip                   = cvar.Cvar_t{Name: "r_farclip", String: "8192"}
	gl_detail                   = cvar.Cvar_t{Name: "gl_detail", String: "0"}
	gl_caustics                 = cvar.Cvar_t{Name: "gl_caustics", String: "1"}
	gl_subdivide_size           = cvar.Cvar_t{Name: "gl_subdivide_size", String: "128", Flags: cvar.CVAR_ARCHIVE}
	gl_clearColor               = cvar.Cvar_t{Name: "gl_clearColor", String: "0 0 0"}
	gl_cull                     = cvar.Cvar_t{Name: "gl_cull", String: "1"}
	gl_smoothmodels             = cvar.Cvar_t{Name: "gl_smoothmodels", String: "0"}
	gl_polyblend                = cvar.Cvar_t{Name: "gl_polyblend", String: "1"}
	gl_flashblend               = cvar.Cvar_t{Name: "gl_flashblend", String: "0"}
	gl_playermip                = cvar.Cvar_t{Name: "gl_playermip", String: "0"}
	gl_finish                   = cvar.Cvar_t{Name: "gl_finish", String: "0"}
	gl_fb_bmodels               = cvar.Cvar_t{Name: "gl_fb_bmodels", String: "1"}
	gl_fb_models                = cvar.Cvar_t{Name: "gl_fb_models", String: "1"}
	gl_lightmode                = cvar.Cvar_t{Name: "gl_lightmode", String: "1"}
	gl_loadlitfiles             = cvar.Cvar_t{Name: "gl_loadlitfiles", String: "1"}
	gl_water_program            = cvar.Cvar_t{Name: "gl_water_program", String: "1"}
	gl_part_explosions          = cvar.Cvar_t{Name: "gl_part_explosions", String: "1"}
	gl_part_trails              = cvar.Cvar_t{Name: "gl_part_trails", String: "0"}
	gl_part_spikes              = cvar.Cvar_t{Name: "gl_part_spikes", String: "0"}
	gl_part_gunshots            = cvar.Cvar_t{Name: "gl_part_gunshots", String: "2"}
	gl_part_blood               = cvar.Cvar_t{Name: "gl_part_blood", String: "0"}
	gl_part_telesplash          = cvar.Cvar_t{Name: "gl_part_telesplash", String: "0"}
	gl_part_blobs               = cvar.Cvar_t{Name: "gl_part_blobs", String: "0"}
	gl_part_lavasplash          = cvar.Cvar_t{Name: "gl_part_lavasplash", String: "1"}
	gl_part_inferno             = cvar.Cvar_t{Name: "gl_part_inferno", String: "1"}
	gl_miptexLevel              = cvar.Cvar_t{Name: "gl_miptexLevel", String: "0"}
	gl_scaleModelTextures       = cvar.Cvar_t{Name: "gl_scaleModelTextures", String: "0"}
	gl_scaleTurbTextures        = cvar.Cvar_t{Name: "gl_scaleTurbTextures", String: "1"}
	gl_externalTextures_world   = cvar.Cvar_t{Name: "gl_externalTextures_world", String: "1"}
	gl_externalTextures_bmodels = cvar.Cvar_t{Name: "gl_externalTextures_bmodels", String: "1"}
)

var stub_cvars = []*cvar.Cvar_t{
	&r_drawentities, &r_lerpframes, &r_lerpmuzzlehack, &r_drawflame, &r_speeds,
	&r_fullbright, &r_lightmap, &gl_shaftlight, &r_wateralpha, &r_fastturb,
	&r_dynamic, &r_novis, &r_netgraph, &r_fullbrightSkins, &r_fastsky,
	&r_skycolor, &gl_colorlights, &r_farclip, &gl_detail, &gl_caustics,
	&gl_subdivide_size, &gl_clear, &gl_clearColor, &gl_cull, &gl_smoothmodels,
	&gl_polyblend, &gl_flashblend, &gl_playermip, &gl_finish, &gl_fb_bmodels,
	&gl_fb_models, &gl_lightmode, &gl_loadlitfiles, &r_skyname, &gl_water_program,
	&gl_part_explosions, &gl_part_trails, &gl_part_spikes, &gl_part_gunshots,
	&gl_part_blood, &gl_part_telesplash, &gl_part_blobs, &gl_part_lavasplash,
	&gl_part_inferno, &gl_max_size,
	&gl_miptexLevel, &gl_scaleModelTextures, &gl_scaleTurbTextures,
	&gl_externalTextures_world, &gl_externalTextures_bmodels,
	&r_crt_phosphor, &r_crt_dotbloom, &vid_framesinflight,
}

func R_CvarInit() {
	for _, v := range stub_cvars {
		cvar.Cvar_Register(v)
	}

	R_Particles_CvarInit()

	cmd.Cmd_AddCommand("loadsky", R_LoadSky_f)
	cmd.Cmd_AddCommand("timerefresh", R_TimeRefresh_f)
}

var r_origin, vpn, vright, vup qmath.Vec3_t
var r_worldentity entity_t
var d_lightstylevalue [256]int
var r_visframecount, r_framecount int
var c_brush_polys, c_alias_polys int
var modelorg qmath.Vec3_t
var currententity *entity_t
var r_viewleaf, r_oldviewleaf *mleaf_t
var r_viewleaf2, r_oldviewleaf2 *mleaf_t // for watervis hack
var r_skyboxloaded bool

var particletexture, skyboxtextures int
var underwatertexture, detailtexture int

func R_CommonCvarInit() {}
