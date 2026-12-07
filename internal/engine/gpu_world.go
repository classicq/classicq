// Copyright (C) 1996-1997 Id Software, Inc.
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
	"fmt"
	"math"
	"strings"
	"unsafe"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sdl"
	"github.com/classicq/classicq/internal/sys"
)

// gpu_world.c: world, brush model, lightmap, sky and water rendering for the SDL_GPU path
// ported from gl_rsurf.c and gl_warp.c

const (
	BLOCK_WIDTH       = 128
	BLOCK_HEIGHT      = 128
	MAX_LIGHTMAP_SIZE = 32 * 32
	MAX_LIGHTMAPS     = 512

	BACKFACE_EPSILON = 0.01
)

var blocklights [MAX_LIGHTMAP_SIZE * 3]uint32

type glRect_t struct {
	l, t, w, h byte
}

var lightmap_modified [MAX_LIGHTMAPS]bool
var lightmap_rectchange [MAX_LIGHTMAPS]glRect_t
var lightmap_pages [MAX_LIGHTMAPS]*sdl.GPUTexture
var lightmap_transfer *sdl.GPUTransferBuffer
var allocated [MAX_LIGHTMAPS][BLOCK_WIDTH]int

// CPU copy, RGBA so uploads match the page format
var lightmaps [4 * MAX_LIGHTMAPS * BLOCK_WIDTH * BLOCK_HEIGHT]byte

var skychain *model.Msurface_t
var skychain_tail = &skychain
var waterchain *model.Msurface_t
var waterchain_tail = &waterchain
var alphachain *model.Msurface_t
var drawflatchain *model.Msurface_t
var drawflatchain_tail = &drawflatchain

// CHAIN_SURF_F2B and CHAIN_SURF_B2F from the C source
func chainSurfF2B(surf *model.Msurface_t, chain_tail ***model.Msurface_t) {
	**chain_tail = surf
	*chain_tail = &surf.Texturechain
	surf.Texturechain = nil
}

func chainSurfB2F(surf *model.Msurface_t, chain **model.Msurface_t) {
	surf.Texturechain = *chain
	*chain = surf
}

var fullbright_polys [MAX_GLTEXTURES]*model.Glpoly_t
var fullbright_polys_used [(MAX_GLTEXTURES + 31) / 32]uint32
var luma_polys [MAX_GLTEXTURES]*model.Glpoly_t
var luma_polys_used [(MAX_GLTEXTURES + 31) / 32]uint32
var drawfullbrights, drawlumas bool

// ---- per-model static vertex buffers ----

type worldvb_t struct {
	surfaces *model.Msurface_t // key, shared with inline '*' submodels
	buf      *sdl.GPUBuffer
	verts    []scene_vert_t // CPU copy kept for drawflat colour rebuilds
	numverts uint32
	litverts uint32
}

var worldvbs [protocol.MaxModels]worldvb_t
var num_worldvbs int

func surfacesKey(mod *model.Model_t) *model.Msurface_t {
	if len(mod.Surfaces) == 0 {
		return nil
	}
	return &mod.Surfaces[0]
}

func World_FindVB(mod *model.Model_t) *worldvb_t {
	key := surfacesKey(mod)
	for i := 0; i < num_worldvbs; i++ {
		if worldvbs[i].surfaces == key {
			return &worldvbs[i]
		}
	}
	return nil
}

// mvp and vertex buffer of the entity whose chains are being drawn
var brush_mvp [16]float32
var current_mvp = r_viewproj[:]
var current_vb *worldvb_t

// drops all world GPU objects; also runs on vid_restart while the old device is alive
func World_Shutdown() {
	for i := 0; i < num_worldvbs; i++ {
		GPU_ReleaseBuffer(worldvbs[i].buf)
	}
	worldvbs = [protocol.MaxModels]worldvb_t{}
	num_worldvbs = 0
	current_vb = nil

	for i := 0; i < MAX_LIGHTMAPS; i++ {
		if lightmap_pages[i] != nil {
			GPU_ReleaseTexture(lightmap_pages[i])
			lightmap_pages[i] = nil
		}
		lightmap_modified[i] = false
	}
}

// triangle fan over a contiguous vertex range, returns index count
func Fan_AllocIndices(firstvert uint32, numverts int, firstindex *uint32) uint32 {
	if numverts < 3 {
		return 0
	}
	n := uint32(numverts-2) * 3
	idx := Scene_AllocIndices(n, firstindex)
	if idx == nil {
		return 0
	}
	for k := uint32(0); k < uint32(numverts)-2; k++ {
		idx[k*3+0] = firstvert
		idx[k*3+1] = firstvert + k + 1
		idx[k*3+2] = firstvert + k + 2
	}
	return n
}

// streamed flat-coloured fan from a surface's fastpolys (fastsky, fastturb)
func EmitFastPolyColoured(fa *model.Msurface_t, rgb []byte) {
	var firstvert, firstindex uint32

	if fa.Fastpolys == nil || fa.Numedges < 3 {
		return
	}
	v := Scene_AllocVerts(uint32(fa.Numedges), &firstvert)
	if v == nil {
		return
	}
	for i := 0; i < fa.Numedges; i++ {
		v[i].pos[0] = fa.Fastpolys[i*3+0]
		v[i].pos[1] = fa.Fastpolys[i*3+1]
		v[i].pos[2] = fa.Fastpolys[i*3+2]
		v[i].st[0], v[i].st[1] = 0, 0
		v[i].lm[0], v[i].lm[1] = 0, 0
		v[i].rgba[0] = rgb[0]
		v[i].rgba[1] = rgb[1]
		v[i].rgba[2] = rgb[2]
		v[i].rgba[3] = 255
	}
	n := Fan_AllocIndices(firstvert, fa.Numedges, &firstindex)
	if n != 0 {
		Scene_AddBatch(SCENE_PIPE_TEX, GPU_Texture_White(), nil, GPU_GetDynamicSceneVB(), firstindex, n, current_mvp)
	}
}

// ---- dynamic lights ----

type dlightinfo_t struct {
	local    [2]int
	rad      int
	minlight int // rad - minlight
	type_    int
}

var dlightlist [MAX_DLIGHTS]dlightinfo_t

func R_BuildDlightList(surf *model.Msurface_t) int {
	var impact qmath.Vec3
	var local [2]int
	var tdmin, sdmin, distmin int

	numdlights := 0

	smax := (int(surf.Extents[0]) >> 4) + 1
	tmax := (int(surf.Extents[1]) >> 4) + 1
	tex := surf.Texinfo

	dlightbits := uint32(surf.Dlightbits)

	for lnum := 0; lnum < MAX_DLIGHTS && dlightbits != 0; lnum++ {
		if dlightbits&(uint32(1)<<uint(lnum)) == 0 {
			continue // not lit by this light
		}

		dlightbits &^= uint32(1) << uint(lnum)

		dist := surf.Plane.Diff(cl_dlights[lnum].origin)
		irad := int((float64(cl_dlights[lnum].radius) - math.Abs(float64(dist))) * 256)
		iminlight := int(cl_dlights[lnum].minlight * 256)
		if irad < iminlight {
			continue
		}

		iminlight = irad - iminlight

		for i := 0; i < 3; i++ {
			impact[i] = cl_dlights[lnum].origin[i] - surf.Plane.Normal[i]*dist
		}

		local[0] = int(qmath.Dot(&impact, (*qmath.Vec3)(tex.Vecs[0][:])) + tex.Vecs[0][3] - float32(surf.Texturemins[0]))
		local[1] = int(qmath.Dot(&impact, (*qmath.Vec3)(tex.Vecs[1][:])) + tex.Vecs[1][3] - float32(surf.Texturemins[1]))

		// check if this dlight will touch the surface
		if local[1] > 0 {
			tdmin = local[1] - (tmax << 4)
			if tdmin < 0 {
				tdmin = 0
			}
		} else {
			tdmin = -local[1]
		}

		if local[0] > 0 {
			sdmin = local[0] - (smax << 4)
			if sdmin < 0 {
				sdmin = 0
			}
		} else {
			sdmin = -local[0]
		}

		if sdmin > tdmin {
			distmin = (sdmin << 8) + (tdmin << 7)
		} else {
			distmin = (tdmin << 8) + (sdmin << 7)
		}

		if distmin < iminlight {
			// save dlight info
			light := &dlightlist[numdlights]
			light.minlight = iminlight
			light.rad = irad
			light.local[0] = local[0]
			light.local[1] = local[1]
			light.type_ = cl_dlights[lnum].type_
			numdlights++
		}
	}

	return numdlights
}

var dlightcolor = [NUM_DLIGHTTYPES][3]int{
	{100, 90, 80},   // dimlight or brightlight
	{100, 50, 10},   // muzzleflash
	{100, 50, 10},   // explosion
	{90, 60, 7},     // rocket
	{128, 0, 0},     // red
	{0, 0, 128},     // blue
	{128, 0, 128},   // red + blue
	{0, 128, 0},     // green
	{128, 128, 128}, // white
}

// R_BuildDlightList must be called first!
func R_AddDynamicLights(surf *model.Msurface_t, numdlights int) {
	var color [3]int
	var idist int

	smax := (int(surf.Extents[0]) >> 4) + 1
	tmax := (int(surf.Extents[1]) >> 4) + 1

	for i := 0; i < numdlights; i++ {
		light := &dlightlist[i]
		if gl_colorlights.Float() != 0 {
			color = dlightcolor[light.type_]
		} else {
			color = [3]int{128, 128, 128}
		}

		irad := light.rad
		iminlight := light.minlight

		_td := light.local[1]
		dest := 0
		for t := 0; t < tmax; t++ {
			td := _td
			if td < 0 {
				td = -td
			}
			_td -= 16
			_sd := light.local[0]

			for s := 0; s < smax; s++ {
				sd := _sd
				if _sd < 0 {
					sd = -_sd
				}
				_sd -= 16
				if sd > td {
					idist = (sd << 8) + (td << 7)
				} else {
					idist = (td << 8) + (sd << 7)
				}
				if idist < iminlight {
					tmp := (irad - idist) >> 7
					blocklights[dest+0] += uint32(tmp * color[0])
					blocklights[dest+1] += uint32(tmp * color[1])
					blocklights[dest+2] += uint32(tmp * color[2])
				}
				dest += 3
			}
		}
	}
}

func AddAllLightMaps(lightmap []byte, surf *model.Msurface_t, blocksize int) {
	// add all the lightmaps
	if lightmap != nil {
		for maps := 0; maps < model.MAXLIGHTMAPS && surf.Styles[maps] != 255; maps++ {
			scale := uint32(d_lightstylevalue[surf.Styles[maps]])
			surf.Cached_light[maps] = int(scale) // 8.8 fraction
			for i := 0; i < blocksize; i++ {
				blocklights[i] += uint32(lightmap[i]) * scale
			}
			lightmap = lightmap[blocksize:] // skip to next lightmap
		}
	}
}

func lightmapstore_mode2(stride, smax, tmax int, dest []byte) {
	bl := 0
	d := 0
	for i := 0; i < tmax; i++ {
		for j := smax; j != 0; j-- {
			t := int(blocklights[bl+0])
			t = (t >> 8) + (t >> 9)
			if t > 255 {
				t = 255
			}
			dest[d+0] = byte(t)
			t = int(blocklights[bl+1])
			t = (t >> 8) + (t >> 9)
			if t > 255 {
				t = 255
			}
			dest[d+1] = byte(t)
			t = int(blocklights[bl+2])
			t = (t >> 8) + (t >> 9)
			if t > 255 {
				t = 255
			}
			dest[d+2] = byte(t)
			dest[d+3] = 255
			bl += 3
			d += 4
		}
		d += stride
	}
}

func lightmapstore_mode0(stride, smax, tmax int, dest []byte) {
	bl := 0
	d := 0
	for i := 0; i < tmax; i++ {
		for j := smax; j != 0; j-- {
			t := int(blocklights[bl+0])
			t = t >> 7
			if t > 255 {
				t = 255
			}
			dest[d+0] = byte(t)
			t = int(blocklights[bl+1])
			t = t >> 7
			if t > 255 {
				t = 255
			}
			dest[d+1] = byte(t)
			t = int(blocklights[bl+2])
			t = t >> 7
			if t > 255 {
				t = 255
			}
			dest[d+2] = byte(t)
			dest[d+3] = 255
			bl += 3
			d += 4
		}
		d += stride
	}
}

func StoreLightMap(stride, smax, tmax int, dest []byte) {
	if lightmode == 2 {
		lightmapstore_mode2(stride, smax, tmax, dest)
	} else {
		lightmapstore_mode0(stride, smax, tmax, dest)
	}
}

// Combine and scale multiple lightmaps into the 8.8 format in blocklights
func R_BuildLightMap(surf *model.Msurface_t, dest []byte, stride int, numdlights int) {
	surf.Cached_dlight = numdlights != 0

	smax := (int(surf.Extents[0]) >> 4) + 1
	tmax := (int(surf.Extents[1]) >> 4) + 1
	size := smax * tmax
	stride -= smax * 4
	blocksize := size * 3
	lightmap := surf.Samples

	// set to full bright if no light data
	if cl.worldmodel.Lightdata == nil {
		for i := 0; i < blocksize; i++ {
			blocklights[i] = 255 << 8
		}
	} else {
		// clear to no light
		for i := 0; i < blocksize; i++ {
			blocklights[i] = 0
		}

		AddAllLightMaps(lightmap, surf, blocksize)

		// add all the dynamic lights
		if numdlights != 0 {
			R_AddDynamicLights(surf, numdlights)
		}
	}

	// bound and shift
	StoreLightMap(stride, smax, tmax, dest)
}

// Returns the proper texture for a given time and base texture
func R_TextureAnimation(base *model.Texture_t) *model.Texture_t {
	if currententity.frame != 0 {
		if base.Alternate_anims != nil {
			base = base.Alternate_anims
		}
	}

	if base.Anim_total == 0 {
		return base
	}

	relative := int(cl.time*10) % base.Anim_total

	count := 0
	for base.Anim_min > relative || base.Anim_max <= relative {
		base = base.Anim_next
		if base == nil {
			qerr.Errorf("R_TextureAnimation: broken cycle")
		}
		count++
		if count > 100 {
			qerr.Errorf("R_TextureAnimation: infinite cycle")
		}
	}

	return base
}

func R_RenderDynamicLightmaps(fa *model.Msurface_t) {
	lightstyle_modified := false
	var numdlights int

	c_brush_polys++

	if r_dynamic.Float() == 0 && !fa.Cached_dlight {
		return
	}

	// check for lightmap modification
	for maps := 0; maps < model.MAXLIGHTMAPS && fa.Styles[maps] != 255; maps++ {
		if d_lightstylevalue[fa.Styles[maps]] != fa.Cached_light[maps] {
			lightstyle_modified = true
			break
		}
	}

	if r_dynamic.Float() != 0 {
		if fa.Dlightframe == r_framecount {
			numdlights = R_BuildDlightList(fa)
		} else {
			numdlights = 0
		}

		if numdlights == 0 && !fa.Cached_dlight && !lightstyle_modified {
			return
		}
	} else {
		numdlights = 0
	}

	lightmap_modified[fa.Lightmaptexturenum] = true
	theRect := &lightmap_rectchange[fa.Lightmaptexturenum]
	if fa.Light_t < int(theRect.t) {
		if theRect.h != 0 {
			theRect.h = byte(int(theRect.h) + int(theRect.t) - fa.Light_t)
		}
		theRect.t = byte(fa.Light_t)
	}
	if fa.Light_s < int(theRect.l) {
		if theRect.w != 0 {
			theRect.w = byte(int(theRect.w) + int(theRect.l) - fa.Light_s)
		}
		theRect.l = byte(fa.Light_s)
	}
	smax := (int(fa.Extents[0]) >> 4) + 1
	tmax := (int(fa.Extents[1]) >> 4) + 1
	if int(theRect.w)+int(theRect.l) < fa.Light_s+smax {
		theRect.w = byte(fa.Light_s - int(theRect.l) + smax)
	}
	if int(theRect.h)+int(theRect.t) < fa.Light_t+tmax {
		theRect.h = byte(fa.Light_t - int(theRect.t) + tmax)
	}
	base := fa.Lightmaptexturenum * BLOCK_WIDTH * BLOCK_HEIGHT * 4
	base += (fa.Light_t*BLOCK_WIDTH + fa.Light_s) * 4
	R_BuildLightMap(fa, lightmaps[base:], BLOCK_WIDTH*4, numdlights)
}

// uploads happen later in World_UploadLightmaps, only the CPU copy is touched here
func R_RenderAllDynamicLightmaps(mod *model.Model_t) {
	for i := 0; i < mod.Numtextures; i++ {
		if mod.Textures[i] == nil || (mod.Textures[i].Texturechain[0] == nil && mod.Textures[i].Texturechain[1] == nil) {
			continue
		}

		for waterline := 0; waterline < 2; waterline++ {
			for s := mod.Textures[i].Texturechain[waterline]; s != nil; s = s.Texturechain {
				R_RenderDynamicLightmaps(s)
			}
		}
	}

	for s := drawflatchain; s != nil; s = s.Texturechain {
		R_RenderDynamicLightmaps(s)
	}
}

// copy-pass hook, sends dirty page regions to the GPU
func World_UploadLightmaps(copyPass *sdl.GPUCopyPass) {
	var transfer sdl.GPUTextureTransferInfo
	var region sdl.GPUTextureRegion

	device := GPU_GetDevice()
	if device == nil || copyPass == nil {
		return
	}

	for i := 0; i < MAX_LIGHTMAPS; i++ {
		if lightmap_pages[i] == nil || !lightmap_modified[i] {
			continue
		}
		rect := &lightmap_rectchange[i]
		if rect.h == 0 {
			continue
		}

		if lightmap_transfer == nil {
			var tci sdl.GPUTransferBufferCreateInfo
			tci.Usage = sdl.GPU_TRANSFERBUFFERUSAGE_UPLOAD
			tci.Size = BLOCK_WIDTH * BLOCK_HEIGHT * 4
			lightmap_transfer = sdl.CreateGPUTransferBuffer(device, &tci)
			if lightmap_transfer == nil {
				return
			}
		}

		// full-width rows of the dirty rect, buffer cycled per page
		mapped := sdl.MapGPUTransferBuffer(device, lightmap_transfer, true)
		if mapped == nil {
			return
		}
		n := int(rect.h) * BLOCK_WIDTH * 4
		src := ((i * BLOCK_HEIGHT) + int(rect.t)) * BLOCK_WIDTH * 4
		copy(unsafe.Slice((*byte)(mapped), n), lightmaps[src:src+n])
		sdl.UnmapGPUTransferBuffer(device, lightmap_transfer)

		transfer = sdl.GPUTextureTransferInfo{}
		transfer.TransferBuffer = lightmap_transfer
		transfer.PixelsPerRow = BLOCK_WIDTH

		region = sdl.GPUTextureRegion{}
		region.Texture = lightmap_pages[i]
		region.Y = uint32(rect.t)
		region.W = BLOCK_WIDTH
		region.H = uint32(rect.h)
		region.D = 1

		sdl.UploadToGPUTexture(copyPass, &transfer, &region, false)

		lightmap_modified[i] = false
		rect.l = BLOCK_WIDTH
		rect.t = BLOCK_HEIGHT
		rect.w = 0
		rect.h = 0
	}
}

// ---- fullbright and luma passes ----

func R_RenderPolyBuckets(polys []*model.Glpoly_t, used []uint32, pipe int, next func(*model.Glpoly_t) *model.Glpoly_t) {
	var firstindex uint32

	for j := 0; j < (MAX_GLTEXTURES+31)/32; j++ {
		if used[j] == 0 {
			continue
		}
		for i := 0; i < 32; i++ {
			if used[j]&(1<<uint(i)) == 0 {
				continue
			}
			runcount := uint32(0)
			runfirst := uint32(0)
			for p := polys[j*32+i]; p != nil; p = next(p) {
				n := Fan_AllocIndices(uint32(p.Firstindex), p.Numverts, &firstindex)
				if n == 0 {
					continue
				}
				if runcount == 0 {
					runfirst = firstindex
				}
				runcount += n
			}
			if runcount != 0 {
				Scene_AddBatch(pipe, j*32+i, nil, current_vb.buf, runfirst, runcount, current_mvp)
			}
		}
		used[j] = 0
	}
}

func next_fb(p *model.Glpoly_t) *model.Glpoly_t   { return p.Fb_chain }
func next_luma(p *model.Glpoly_t) *model.Glpoly_t { return p.Luma_chain }

func R_RenderFullbrights() {
	if !drawfullbrights {
		return
	}
	R_RenderPolyBuckets(fullbright_polys[:], fullbright_polys_used[:], SCENE_PIPE_TEX_ALPHATEST_NODEPTHWRITE, next_fb)
	drawfullbrights = false
}

func R_RenderLumas() {
	if !drawlumas {
		return
	}
	R_RenderPolyBuckets(luma_polys[:], luma_polys_used[:], SCENE_PIPE_ADD_NODEPTHWRITE, next_luma)
	drawlumas = false
}

// ---- caustics and detail decal passes ----

var caustics_polys *model.Glpoly_t
var detail_polys *model.Glpoly_t

const TURBSINSIZE = 128

var turbsin = [TURBSINSIZE]byte{
	127, 133, 139, 146, 152, 158, 164, 170, 176, 182, 187, 193, 198, 203, 208, 213,
	217, 221, 226, 229, 233, 236, 239, 242, 245, 247, 249, 251, 252, 253, 254, 254,
	255, 254, 254, 253, 252, 251, 249, 247, 245, 242, 239, 236, 233, 229, 226, 221,
	217, 213, 208, 203, 198, 193, 187, 182, 176, 170, 164, 158, 152, 146, 139, 133,
	127, 121, 115, 108, 102, 96, 90, 84, 78, 72, 67, 61, 56, 51, 46, 41,
	37, 33, 28, 25, 21, 18, 15, 12, 9, 7, 5, 3, 2, 1, 0, 0,
	0, 0, 0, 1, 2, 3, 5, 7, 9, 12, 15, 18, 21, 25, 28, 33,
	37, 41, 46, 51, 56, 61, 67, 72, 78, 84, 90, 96, 102, 108, 115, 121,
}

func SINTABLE_APPROX(time float32) float32 {
	// TURBSCALE is a double in C, (float)TURBSINSIZE / (2 * M_PI)
	sinlerpf := float32(float64(time) * (float64(TURBSINSIZE) / (2 * float64(math.Pi))))
	sinlerp1 := int(math.Floor(float64(sinlerpf)))
	sinlerp2 := sinlerp1 + 1
	lerptime := sinlerpf - float32(sinlerp1)

	lerp := float32(turbsin[sinlerp1&(TURBSINSIZE-1)])*(1-lerptime) +
		float32(turbsin[sinlerp2&(TURBSINSIZE-1)])*lerptime
	return float32(-8 + float64(16*lerp)/255.0)
}

func CalcCausticTexCoords(v []float32, s, t *float32) {
	os := v[3]
	ot := v[4]

	*s = os + SINTABLE_APPROX(float32(0.465*(cl.time+float64(ot))))
	*s = float32(float64(*s) * (-3 * (0.5 / 64)))

	*t = ot + SINTABLE_APPROX(float32(0.465*(cl.time+float64(os))))
	*t = float32(float64(*t) * (-3 * (0.5 / 64)))
}

// emits one decal batch over the chained polys with per-frame CPU texcoords
func EmitDecalPolys(chain *model.Glpoly_t, is_caustics int, texnum int) {
	var firstvert, firstindex uint32
	var batchfirst, total uint32
	var s, t float32

	for p := chain; p != nil; {
		if p.Numverts < 3 {
			if is_caustics != 0 {
				p = p.Caustics_chain
			} else {
				p = p.Detail_chain
			}
			continue
		}
		out := Scene_AllocVerts(uint32(p.Numverts), &firstvert)
		idx := Scene_AllocIndices(uint32(p.Numverts-2)*3, &firstindex)
		if out == nil || idx == nil {
			break
		}
		for i := 0; i < p.Numverts; i++ {
			v := p.Verts[i][:]
			if is_caustics != 0 {
				CalcCausticTexCoords(v, &s, &t)
			} else {
				s = v[7] * 18
				t = v[8] * 18
			}
			out[i].pos[0] = v[0]
			out[i].pos[1] = v[1]
			out[i].pos[2] = v[2]
			out[i].st[0] = s
			out[i].st[1] = t
			out[i].lm[0] = 0
			out[i].lm[1] = 0
			out[i].rgba[0] = 255
			out[i].rgba[1] = 255
			out[i].rgba[2] = 255
			out[i].rgba[3] = 255
		}
		for j := 0; j < p.Numverts-2; j++ {
			idx[j*3+0] = firstvert
			idx[j*3+1] = firstvert + uint32(j) + 1
			idx[j*3+2] = firstvert + uint32(j) + 2
		}
		if total == 0 {
			batchfirst = firstindex
		}
		total += uint32(p.Numverts-2) * 3

		if is_caustics != 0 {
			p = p.Caustics_chain
		} else {
			p = p.Detail_chain
		}
	}

	if total != 0 {
		Scene_AddBatch(SCENE_PIPE_MOD_NODEPTHWRITE, texnum, nil,
			GPU_GetDynamicSceneVB(), batchfirst, total, current_mvp)
	}
}

func EmitCausticsPolys() {
	if underwatertexture != 0 && caustics_polys != nil {
		EmitDecalPolys(caustics_polys, 1, underwatertexture)
	}
	caustics_polys = nil
}

func EmitDetailPolys() {
	if detailtexture != 0 && detail_polys != nil {
		EmitDecalPolys(detail_polys, 0, detailtexture)
	}
	detail_polys = nil
}

func R_InitOtherTextures() {
	const flags = TEX_MIPMAP | TEX_ALPHA | TEX_COMPLAIN

	underwatertexture = R_LoadTextureImage("textures/water_caustic", "", 0, 0, flags)
	detailtexture = R_LoadTextureImage("textures/detail", "", 256, 256, flags)
}

// ---- texture chains ----

func R_ClearTextureChains(clmodel *model.Model_t) {
	fullbright_polys_used = [(MAX_GLTEXTURES + 31) / 32]uint32{}
	luma_polys_used = [(MAX_GLTEXTURES + 31) / 32]uint32{}

	for i := 0; i < clmodel.Numtextures; i++ {
		if texture := clmodel.Textures[i]; texture != nil {
			texture.Texturechain[0] = nil
			texture.Texturechain[1] = nil
			texture.Texturechain_tail[0] = &texture.Texturechain[0]
			texture.Texturechain_tail[1] = &texture.Texturechain[1]
		}
	}

	model.Mod_notexture.Texturechain[0] = nil
	model.Mod_notexture.Texturechain_tail[0] = &model.Mod_notexture.Texturechain[0]
	model.Mod_notexture.Texturechain[1] = nil
	model.Mod_notexture.Texturechain_tail[1] = &model.Mod_notexture.Texturechain[1]

	skychain = nil
	skychain_tail = &skychain
	if clmodel == cl.worldmodel {
		waterchain = nil
		waterchain_tail = &waterchain
	}
	alphachain = nil
	drawflatchain = nil
	drawflatchain_tail = &drawflatchain
}

func DrawTextureChains(mod *model.Model_t) {
	var firstindex uint32

	drawLumasGlowing := (com_serveractive || cl.allow_lumas) && gl_fb_bmodels.Float() != 0
	draw_caustics := underwatertexture != 0 && gl_caustics.Float() != 0
	draw_details := detailtexture != 0 && gl_detail.Float() != 0

	if current_vb == nil {
		return
	}

	for i := 0; i < mod.Numtextures; i++ {
		if mod.Textures[i] == nil || (mod.Textures[i].Texturechain[0] == nil && mod.Textures[i].Texturechain[1] == nil) {
			continue
		}

		t := R_TextureAnimation(mod.Textures[i])

		draw_fbs := t.IsLumaTexture != 0 || gl_fb_bmodels.Float() != 0

		runcount := uint32(0)
		runfirst := uint32(0)
		runpage := -1

		for waterline := 0; waterline < 2; waterline++ {
			for s := mod.Textures[i].Texturechain[waterline]; s != nil; s = s.Texturechain {
				if s.Polys == nil {
					continue
				}

				// batch breaks on lightmap page change
				if runcount != 0 && s.Lightmaptexturenum != runpage {
					Scene_AddBatch(SCENE_PIPE_WORLD, t.Gl_texturenum, lightmap_pages[runpage],
						current_vb.buf, runfirst, runcount, current_mvp)
					runcount = 0
				}

				n := Fan_AllocIndices(uint32(s.Polys.Firstindex), s.Polys.Numverts, &firstindex)
				if n != 0 {
					if runcount == 0 {
						runfirst = firstindex
						runpage = s.Lightmaptexturenum
					}
					runcount += n
				}

				if waterline != 0 && draw_caustics {
					s.Polys.Caustics_chain = caustics_polys
					caustics_polys = s.Polys
				}

				if waterline == 0 && draw_details {
					s.Polys.Detail_chain = detail_polys
					detail_polys = s.Polys
				}

				if t.Fb_texturenum > 0 && t.Fb_texturenum < MAX_GLTEXTURES && draw_fbs {
					bit := uint32(1) << uint(t.Fb_texturenum%32)
					if t.IsLumaTexture != 0 {
						if luma_polys_used[t.Fb_texturenum/32]&bit != 0 {
							s.Polys.Luma_chain = luma_polys[t.Fb_texturenum]
						} else {
							s.Polys.Luma_chain = nil
						}
						luma_polys[t.Fb_texturenum] = s.Polys
						if luma_polys_used[t.Fb_texturenum/32]&bit == 0 {
							luma_polys_used[t.Fb_texturenum/32] |= bit
							drawlumas = true
						}
					} else {
						if fullbright_polys_used[t.Fb_texturenum/32]&bit != 0 {
							s.Polys.Fb_chain = fullbright_polys[t.Fb_texturenum]
						} else {
							s.Polys.Fb_chain = nil
						}
						fullbright_polys[t.Fb_texturenum] = s.Polys
						if fullbright_polys_used[t.Fb_texturenum/32]&bit == 0 {
							fullbright_polys_used[t.Fb_texturenum/32] |= bit
							drawfullbrights = true
						}
					}
				}
			}
		}

		if runcount != 0 {
			Scene_AddBatch(SCENE_PIPE_WORLD, t.Gl_texturenum, lightmap_pages[runpage],
				current_vb.buf, runfirst, runcount, current_mvp)
		}
	}

	if drawLumasGlowing {
		R_RenderFullbrights()
		R_RenderLumas()
	} else {
		R_RenderLumas()
		R_RenderFullbrights()
	}

	EmitCausticsPolys()
	EmitDetailPolys()
}

func R_UpdateFlatColours(mod *model.Model_t) {
	if !mod.Surface_colours_dirty || mod.Vertcolours == nil {
		return
	}

	vb := World_FindVB(mod)
	if vb == nil || vb.verts == nil {
		return
	}

	for i := uint32(0); i < vb.litverts; i++ {
		vb.verts[i].rgba[0] = byte(qtext.Bound(float32(0), mod.Vertcolours[i*3+0], 1) * 255)
		vb.verts[i].rgba[1] = byte(qtext.Bound(float32(0), mod.Vertcolours[i*3+1], 1) * 255)
		vb.verts[i].rgba[2] = byte(qtext.Bound(float32(0), mod.Vertcolours[i*3+2], 1) * 255)
		vb.verts[i].rgba[3] = 255
	}

	// rare, a full rebuild keeps the buffer static
	newbuf := GPU_CreateStaticVertexBuffer(vb.verts)
	if newbuf != nil {
		GPU_ReleaseBuffer(vb.buf)
		vb.buf = newbuf
	}

	mod.Surface_colours_dirty = false
}

func R_DrawFlat(mod *model.Model_t) {
	var firstindex uint32

	if r_drawflat_enable.Float() == 0 {
		return
	}

	if current_vb == nil {
		return
	}

	runcount := uint32(0)
	runfirst := uint32(0)
	runpage := -1

	for s := drawflatchain; s != nil; s = s.Texturechain {
		if s.Polys == nil {
			continue
		}

		if runcount != 0 && s.Lightmaptexturenum != runpage {
			Scene_AddBatch(SCENE_PIPE_WORLD, GPU_Texture_White(), lightmap_pages[runpage],
				current_vb.buf, runfirst, runcount, current_mvp)
			runcount = 0
		}

		n := Fan_AllocIndices(uint32(s.Polys.Firstindex), s.Polys.Numverts, &firstindex)
		if n != 0 {
			if runcount == 0 {
				runfirst = firstindex
				runpage = s.Lightmaptexturenum
			}
			runcount += n
		}
	}

	if runcount != 0 {
		Scene_AddBatch(SCENE_PIPE_WORLD, GPU_Texture_White(), lightmap_pages[runpage],
			current_vb.buf, runfirst, runcount, current_mvp)
	}
}

// draws transparent textures for HL world and nonworld models
func R_DrawAlphaChain() {
	var firstindex uint32

	if alphachain == nil {
		return
	}

	// back to front, one batch per surface preserves the order
	for s := alphachain; s != nil; s = s.Texturechain {
		t := s.Texinfo.Texture
		R_RenderDynamicLightmaps(s)

		if s.Polys == nil || current_vb == nil {
			continue
		}
		n := Fan_AllocIndices(uint32(s.Polys.Firstindex), s.Polys.Numverts, &firstindex)
		if n != 0 {
			Scene_AddBatch(SCENE_PIPE_WORLD_ALPHATEST, t.Gl_texturenum, lightmap_pages[s.Lightmaptexturenum],
				current_vb.buf, firstindex, n, current_mvp)
		}
	}

	alphachain = nil
}

// ---- water ----

// Emits a water batch from the pre-built fastpoly range, shader does the warp
func EmitWaterPolys(mod *model.Model_t, fa *model.Msurface_t) {
	var firstindex uint32

	if r_fastturb.Float() != 0 {
		c := fa.Texinfo.Texture.Colour
		EmitFastPolyColoured(fa, []byte{byte(c), byte(c >> 8), byte(c >> 16), byte(c >> 24)})
		return
	}

	vb := World_FindVB(mod)
	if vb == nil || fa.Fastpolys == nil {
		return
	}

	n := Fan_AllocIndices(fa.Fastpolyfirstindex, fa.Numedges, &firstindex)
	if n == 0 {
		return
	}

	b := Scene_AddBatch(SCENE_PIPE_WATER, fa.Texinfo.Texture.Gl_texturenum, nil, vb.buf, firstindex, n, current_mvp)
	if b != nil {
		b.params[0] = float32(cl.time * (20.0 / 64.0))
	}
}

func R_DrawWaterSurfaces() {
	if waterchain == nil {
		return
	}

	// always opaque, r_wateralpha is not honoured by the SDL_GPU path
	current_mvp = r_viewproj[:]
	for s := waterchain; s != nil; s = s.Texturechain {
		EmitWaterPolys(cl.worldmodel, s)
	}

	waterchain = nil
	waterchain_tail = &waterchain
}

// ---- surface subdivision (load time, called from gl_model.c) ----

func BoundPoly(numverts int, verts []float32, mins, maxs *qmath.Vec3) {
	mins[0], mins[1], mins[2] = 9999, 9999, 9999
	maxs[0], maxs[1], maxs[2] = -9999, -9999, -9999
	v := 0
	for i := 0; i < numverts; i++ {
		for j := 0; j < 3; j++ {
			if verts[v] < mins[j] {
				mins[j] = verts[v]
			}
			if verts[v] > maxs[j] {
				maxs[j] = verts[v]
			}
			v++
		}
	}
}

// verts is a flat xyz list with room for one wrap-around vertex past numverts
func SubdividePolygon(warpface *model.Msurface_t, numverts int, verts []float32) {
	var mins, maxs qmath.Vec3
	var front, back [64 * 3]float32
	var dist [64]float32

	if numverts > 60 {
		sys.Fatalf("numverts = %d", numverts)
	}

	subdivide_size := max(float32(1), gl_subdivide_size.Float())

	BoundPoly(numverts, verts, &mins, &maxs)

	for i := 0; i < 3; i++ {
		m := (mins[i] + maxs[i]) * 0.5
		m = float32(float64(subdivide_size) * math.Floor(float64(m/subdivide_size)+0.5))
		if maxs[i]-m < 8 {
			continue
		}
		if m-mins[i] < 8 {
			continue
		}

		// cut it
		var j int
		for j = 0; j < numverts; j++ {
			dist[j] = verts[j*3+i] - m
		}

		// wrap cases
		dist[j] = dist[0]
		copy(verts[numverts*3:numverts*3+3], verts[0:3])

		f, b := 0, 0
		for j = 0; j < numverts; j++ {
			v := verts[j*3:]
			if dist[j] >= 0 {
				copy(front[f*3:f*3+3], v[0:3])
				f++
			}
			if dist[j] <= 0 {
				copy(back[b*3:b*3+3], v[0:3])
				b++
			}
			if dist[j] == 0 || dist[j+1] == 0 {
				continue
			}
			if (dist[j] > 0) != (dist[j+1] > 0) {
				// clip point
				frac := dist[j] / (dist[j] - dist[j+1])
				for k := 0; k < 3; k++ {
					e := v[k] + frac*(v[3+k]-v[k])
					front[f*3+k] = e
					back[b*3+k] = e
				}
				f++
				b++
			}
		}

		SubdividePolygon(warpface, f, front[:])
		SubdividePolygon(warpface, b, back[:])
		return
	}

	poly := &model.Glwarppoly{Numverts: numverts, Verts: make([][model.WARPVERTEXSIZE]float32, numverts)}
	poly.Next = warpface.Warppolys
	warpface.Warppolys = poly
	for i := 0; i < numverts; i++ {
		v := qmath.Vec3{verts[i*3+0], verts[i*3+1], verts[i*3+2]}
		poly.Verts[i][0] = v[0]
		poly.Verts[i][1] = v[1]
		poly.Verts[i][2] = v[2]
		s := qmath.Dot(&v, (*qmath.Vec3)(warpface.Texinfo.Vecs[0][:]))
		t := qmath.Dot(&v, (*qmath.Vec3)(warpface.Texinfo.Vecs[1][:]))
		poly.Verts[i][3] = s
		poly.Verts[i][4] = t
	}
}

// Breaks a polygon up along axial 64 unit boundaries so that turbulent and sky warps can be done reasonably.
func R_SubdivideSurface(mod *model.Model_t, fa *model.Msurface_t) {
	var verts [64 * 3]float32

	// Build simple verts for fastturb/fastsky
	fa.Fastpolys = make([]float32, fa.Numedges*3)
	fa.Shadertexcoords = make([]float32, fa.Numedges*2)

	// convert edges back to a normal polygon
	for i := 0; i < fa.Numedges && i < 64; i++ {
		lindex := mod.Surfedges[fa.Firstedge+i]

		var vec qmath.Vec3
		if lindex > 0 {
			vec = mod.Vertexes[mod.Edges[lindex].V[0]].Position
		} else {
			vec = mod.Vertexes[mod.Edges[-lindex].V[1]].Position
		}
		verts[i*3+0] = vec[0]
		verts[i*3+1] = vec[1]
		verts[i*3+2] = vec[2]

		fa.Fastpolys[i*3+0] = vec[0]
		fa.Fastpolys[i*3+1] = vec[1]
		fa.Fastpolys[i*3+2] = vec[2]

		s := qmath.Dot(&vec, (*qmath.Vec3)(fa.Texinfo.Vecs[0][:]))
		t := qmath.Dot(&vec, (*qmath.Vec3)(fa.Texinfo.Vecs[1][:]))

		fa.Shadertexcoords[i*2+0] = s / 64
		fa.Shadertexcoords[i*2+1] = t / 64
	}

	SubdividePolygon(fa, fa.Numedges, verts[:])
}

// ---- sky ----

var sky_initialised bool
var solidskytexture, alphaskytexture int
var skybox_ext = [6]string{"rt", "bk", "lf", "ft", "up", "dn"}

func R_SetSky(skyname string) int {
	var data [6][]byte
	var imagewidth, imageheight uint

	for i := 0; i < 6; i++ {
		data[i] = R_LoadImagePixels(fmt.Sprintf("env/%s%s", skyname, skybox_ext[i]), 0, 0, &imagewidth, &imageheight, 0)
		if data[i] == nil {
			data[i] = R_LoadImagePixels(fmt.Sprintf("gfx/env/%s%s", skyname, skybox_ext[i]), 0, 0, &imagewidth, &imageheight, 0)
		}
		if data[i] == nil {
			data[i] = R_LoadImagePixels(fmt.Sprintf("env/%s_%s", skyname, skybox_ext[i]), 0, 0, &imagewidth, &imageheight, 0)
		}
		if data[i] == nil {
			data[i] = R_LoadImagePixels(fmt.Sprintf("gfx/env/%s_%s", skyname, skybox_ext[i]), 0, 0, &imagewidth, &imageheight, 0)
		}
		if data[i] == nil {
			console.Printf("Couldn't load skybox \"%s\"\n", skyname)
			return 1
		}
	}

	// the GL renderer reserved these at startup, here they are claimed on first use
	if skyboxtextures == 0 {
		skyboxtextures = texture_extension_number
		texture_extension_number += 6
	}

	for i := 0; i < 6; i++ {
		R_Bind(skyboxtextures + i)
		R_Upload32(data[i], int(imagewidth), int(imageheight), TEX_NOCOMPRESS)
		GPU_Texture_SetPrefs(skyboxtextures+i, GPU_TEXPREF_LINEAR|GPU_TEXPREF_CLAMP)
	}

	r_skyboxloaded = true

	return 0
}

func R_SkyNameChanged(skyname string) {
	if !sky_initialised {
		return
	}

	if skyname == "" {
		r_skyboxloaded = false
		return
	}

	R_SetSky(skyname)
}

func OnChange_r_skyname(v *cvar.Var, skyname string) bool {
	if !sky_initialised {
		return false
	}

	if skyname == "" {
		r_skyboxloaded = false
		return false
	}

	return R_SetSky(skyname) != 0
}

var r_skyname = cvar.Var{Name: "r_skyname", Default: "purple_chaos"}

func init() {
	r_skyname.OnChange = OnChange_r_skyname
}

func R_LoadSky_f() {
	switch qtext.Argc() {
	case 1:
		if r_skyboxloaded {
			console.Printf("Current skybox is \"%s\"\n", r_skyname.String())
		} else {
			console.Printf("No skybox has been set\n")
		}
	case 2:
		if qtext.CompareFold(qtext.Argv(1), "none") == 0 {
			r_skyname.Set("")
		} else {
			r_skyname.Set(qtext.Argv(1))
		}
	default:
		console.Printf("Usage: %s <skybox>\n", qtext.Argv(0))
	}
}

// A sky texture is 256 * 128, with the right side being a masked overlay
func R_InitSky(texturedata []byte) {
	var trans [128 * 128]uint32

	src := texturedata

	if solidskytexture == 0 {
		solidskytexture = texture_extension_number
		texture_extension_number++
	}
	if alphaskytexture == 0 {
		alphaskytexture = texture_extension_number
		texture_extension_number++
	}

	// make an average value for the back to avoid a fringe on the top level
	r, g, b := 0, 0, 0
	for i := 0; i < 128; i++ {
		for j := 0; j < 128; j++ {
			p := int(src[i*256+j+128])
			rgba := d_8to24table[p]
			trans[(i*128)+j] = rgba
			r += int(rgba & 0xff)
			g += int((rgba >> 8) & 0xff)
			b += int((rgba >> 16) & 0xff)
		}
	}

	transpix := uint32(r/(128*128)) | uint32(g/(128*128))<<8 | uint32(b/(128*128))<<16

	transBytes := unsafe.Slice((*byte)(unsafe.Pointer(&trans[0])), 128*128*4)
	tex := GPU_CreateTextureRGBA(transBytes, 128, 128, 0)
	GPU_Texture_Set(solidskytexture, tex, 128, 128, GPU_TEXPREF_LINEAR)

	for i := 0; i < 128; i++ {
		for j := 0; j < 128; j++ {
			p := int(src[i*256+j])
			if p != 0 {
				trans[(i*128)+j] = d_8to24table[p]
			} else {
				trans[(i*128)+j] = transpix
			}
		}
	}

	tex = GPU_CreateTextureRGBA(transBytes, 128, 128, 0)
	GPU_Texture_Set(alphaskytexture, tex, 128, 128, GPU_TEXPREF_LINEAR)

	sky_initialised = true

	R_SkyNameChanged(r_skyname.String())
}

func R_DrawSkyChain() {
	var firstindex uint32

	if skychain == nil {
		return
	}

	if r_fastsky.Float() != 0 || cl.worldmodel.Bspversion == model.HL_BSPVERSION {
		col := StringToRGB(r_skycolor.String())
		for fa := skychain; fa != nil; fa = fa.Texturechain {
			EmitFastPolyColoured(fa, col[:])
		}
	} else if current_vb != nil {
		speedscale := float32(cl.time * 8)
		speedscale -= float32(int(speedscale) &^ 127)
		speedscale2 := float32(cl.time * 16)
		speedscale2 -= float32(int(speedscale2) &^ 127)

		alphatex := GPU_Texture_Lookup(alphaskytexture, nil)

		for fa := skychain; fa != nil; fa = fa.Texturechain {
			if fa.Fastpolys == nil {
				continue
			}
			n := Fan_AllocIndices(fa.Fastpolyfirstindex, fa.Numedges, &firstindex)
			if n == 0 {
				continue
			}
			b := Scene_AddBatch(SCENE_PIPE_SKY, solidskytexture, alphatex, current_vb.buf, firstindex, n, current_mvp)
			if b != nil {
				b.params[0] = r_origin[0]
				b.params[1] = r_origin[1]
				b.params[2] = r_origin[2]
				b.params[3] = speedscale
				b.params[4] = speedscale2
			}
		}
	}

	skychain = nil
	skychain_tail = &skychain
}

// ---- skybox ----

var skyclip = [6]qmath.Vec3{
	{1, 1, 0},
	{1, -1, 0},
	{0, -1, 1},
	{0, 1, 1},
	{1, 0, 1},
	{-1, 0, 1},
}

// 1 = s, 2 = t, 3 = 2048
var st_to_vec = [6][3]int{
	{3, -1, 2},
	{-3, 1, 2},

	{1, 3, 2},
	{-1, -3, 2},

	{-2, -1, 3}, // 0 degrees yaw, look straight up
	{2, -1, -3}, // look straight down
}

// s = [0]/[2], t = [1]/[2]
var vec_to_st = [6][3]int{
	{-2, 3, 1},
	{2, 3, -1},

	{1, 3, 2},
	{-1, 3, -2},

	{-2, -1, 3},
	{-2, 1, -3},
}

var skymins, skymaxs [2][6]float32

func DrawSkyPolygon(nump int, vecs []float32) {
	var v, av qmath.Vec3
	var s, t, dv float32
	var axis int

	// decide which face it maps to
	for i := 0; i < nump; i++ {
		v[0] += vecs[i*3+0]
		v[1] += vecs[i*3+1]
		v[2] += vecs[i*3+2]
	}
	av[0] = float32(math.Abs(float64(v[0])))
	av[1] = float32(math.Abs(float64(v[1])))
	av[2] = float32(math.Abs(float64(v[2])))
	if av[0] > av[1] && av[0] > av[2] {
		axis = 0
		if v[0] < 0 {
			axis = 1
		}
	} else if av[1] > av[2] && av[1] > av[0] {
		axis = 2
		if v[1] < 0 {
			axis = 3
		}
	} else {
		axis = 4
		if v[2] < 0 {
			axis = 5
		}
	}

	// project new texture coords
	for i := 0; i < nump; i++ {
		vv := vecs[i*3:]
		j := vec_to_st[axis][2]
		if j > 0 {
			dv = vv[j-1]
		} else {
			dv = -vv[-j-1]
		}

		j = vec_to_st[axis][0]
		if j < 0 {
			s = -vv[-j-1] / dv
		} else {
			s = vv[j-1] / dv
		}
		j = vec_to_st[axis][1]
		if j < 0 {
			t = -vv[-j-1] / dv
		} else {
			t = vv[j-1] / dv
		}

		if s < skymins[0][axis] {
			skymins[0][axis] = s
		}
		if t < skymins[1][axis] {
			skymins[1][axis] = t
		}
		if s > skymaxs[0][axis] {
			skymaxs[0][axis] = s
		}
		if t > skymaxs[1][axis] {
			skymaxs[1][axis] = t
		}
	}
}

const MAX_CLIP_VERTS = 64

const (
	SIDE_FRONT = 0
	SIDE_BACK  = 1
	SIDE_ON    = 2
)

// C keeps these on the stack; Go would zero them on every call, which is most
// of the sky cost, so each recursion stage owns one set instead
type skyClipScratch struct {
	dists [MAX_CLIP_VERTS]float32
	sides [MAX_CLIP_VERTS]int
	newv  [2][MAX_CLIP_VERTS * 3]float32
}

var sky_clip_scratch [6]skyClipScratch

const ON_EPSILON = 0.1 // point on plane side epsilon

// vecs is a flat xyz list with room for one wrap-around vertex past nump
func ClipSkyPolygon(nump int, vecs []float32, stage int) {
	var newc [2]int
	var i int

	if nump > MAX_CLIP_VERTS-2 {
		sys.Fatalf("ClipSkyPolygon: nump > MAX_CLIP_VERTS - 2")
	}

	if stage == 6 {
		// fully clipped, so draw it
		DrawSkyPolygon(nump, vecs)
		return
	}

	scratch := &sky_clip_scratch[stage]
	dists := &scratch.dists
	sides := &scratch.sides
	newv := &scratch.newv

	front, back := false, false
	norm := skyclip[stage]
	for i = 0; i < nump; i++ {
		v := qmath.Vec3{vecs[i*3+0], vecs[i*3+1], vecs[i*3+2]}
		d := qmath.Dot(&v, &norm)
		if float64(d) > ON_EPSILON {
			front = true
			sides[i] = SIDE_FRONT
		} else if float64(d) < -ON_EPSILON {
			back = true
			sides[i] = SIDE_BACK
		} else {
			sides[i] = SIDE_ON
		}
		dists[i] = d
	}

	if !front || !back {
		// not clipped
		ClipSkyPolygon(nump, vecs, stage+1)
		return
	}

	// clip it
	sides[i] = sides[0]
	dists[i] = dists[0]
	copy(vecs[i*3:i*3+3], vecs[0:3])
	newc[0], newc[1] = 0, 0

	for i = 0; i < nump; i++ {
		v := vecs[i*3:]
		switch sides[i] {
		case SIDE_FRONT:
			copy(newv[0][newc[0]*3:newc[0]*3+3], v[0:3])
			newc[0]++
		case SIDE_BACK:
			copy(newv[1][newc[1]*3:newc[1]*3+3], v[0:3])
			newc[1]++
		case SIDE_ON:
			copy(newv[0][newc[0]*3:newc[0]*3+3], v[0:3])
			newc[0]++
			copy(newv[1][newc[1]*3:newc[1]*3+3], v[0:3])
			newc[1]++
		}

		if sides[i] == SIDE_ON || sides[i+1] == SIDE_ON || sides[i+1] == sides[i] {
			continue
		}

		d := dists[i] / (dists[i] - dists[i+1])
		for j := 0; j < 3; j++ {
			e := v[j] + d*(v[j+3]-v[j])
			newv[0][newc[0]*3+j] = e
			newv[1][newc[1]*3+j] = e
		}
		newc[0]++
		newc[1]++
	}

	// continue
	ClipSkyPolygon(newc[0], newv[0][:], stage+1)
	ClipSkyPolygon(newc[1], newv[1][:], stage+1)
}

func R_AddSkyBoxSurface(fa *model.Msurface_t) {
	var verts [MAX_CLIP_VERTS * 3]float32

	// calculate vertex values for sky box
	for p := fa.Warppolys; p != nil; p = p.Next {
		for i := 0; i < p.Numverts; i++ {
			verts[i*3+0] = p.Verts[i][0] - r_origin[0]
			verts[i*3+1] = p.Verts[i][1] - r_origin[1]
			verts[i*3+2] = p.Verts[i][2] - r_origin[2]
		}
		ClipSkyPolygon(p.Numverts, verts[:], 0)
	}
}

func R_ClearSkyBox() {
	for i := 0; i < 6; i++ {
		skymins[0][i], skymins[1][i] = 9999, 9999
		skymaxs[0][i], skymaxs[1][i] = -9999, -9999
	}
}

func MakeSkyVec(s, t float32, axis int, out *scene_vert_t) {
	var v, b qmath.Vec3

	farclip := max(int(r_farclip.Float()), 4096)
	b[0] = s * float32(farclip>>1)
	b[1] = t * float32(farclip>>1)
	b[2] = float32(farclip >> 1)

	for j := 0; j < 3; j++ {
		k := st_to_vec[axis][j]
		if k < 0 {
			v[j] = -b[-k-1]
		} else {
			v[j] = b[k-1]
		}
		v[j] += r_origin[j]
	}

	// avoid bilerp seam
	s = (s + 1) * 0.5
	t = (t + 1) * 0.5

	s = float32(qtext.Bound(1.0/512, float64(s), 511.0/512))
	t = float32(qtext.Bound(1.0/512, float64(t), 511.0/512))

	t = 1 - t
	out.pos[0] = v[0]
	out.pos[1] = v[1]
	out.pos[2] = v[2]
	out.st[0] = s
	out.st[1] = t
	out.lm[0], out.lm[1] = 0, 0
	out.rgba[0], out.rgba[1], out.rgba[2], out.rgba[3] = 255, 255, 255, 255
}

var skytexorder = [6]int{0, 2, 1, 3, 4, 5}

func R_DrawSkyBox() {
	var firstvert, firstindex uint32

	if skychain == nil {
		return
	}

	R_ClearSkyBox()
	for fa := skychain; fa != nil; fa = fa.Texturechain {
		R_AddSkyBoxSurface(fa)
	}

	for i := 0; i < 6; i++ {
		if skymins[0][i] >= skymaxs[0][i] || skymins[1][i] >= skymaxs[1][i] {
			continue
		}

		v := Scene_AllocVerts(4, &firstvert)
		if v == nil {
			break
		}
		idx := Scene_AllocIndices(6, &firstindex)
		if idx == nil {
			break
		}

		MakeSkyVec(skymins[0][i], skymins[1][i], i, &v[0])
		MakeSkyVec(skymins[0][i], skymaxs[1][i], i, &v[1])
		MakeSkyVec(skymaxs[0][i], skymaxs[1][i], i, &v[2])
		MakeSkyVec(skymaxs[0][i], skymins[1][i], i, &v[3])

		idx[0] = firstvert
		idx[1] = firstvert + 1
		idx[2] = firstvert + 2
		idx[3] = firstvert
		idx[4] = firstvert + 2
		idx[5] = firstvert + 3

		Scene_AddBatch(SCENE_PIPE_TEX, skyboxtextures+skytexorder[i], nil, GPU_GetDynamicSceneVB(), firstindex, 6, current_mvp)
	}

	// z fill so world geometry occludes the sky quads
	if current_vb != nil {
		for fa := skychain; fa != nil; fa = fa.Texturechain {
			if fa.Fastpolys == nil {
				continue
			}
			n := Fan_AllocIndices(fa.Fastpolyfirstindex, fa.Numedges, &firstindex)
			if n != 0 {
				Scene_AddBatch(SCENE_PIPE_DEPTHFILL, GPU_Texture_White(), nil, current_vb.buf, firstindex, n, current_mvp)
			}
		}
	}

	skychain = nil
	skychain_tail = &skychain
}

// ---- brush models and world ----

func R_DrawBrushModel(e *entity_t) {
	var mins, maxs qmath.Vec3
	var rotated bool
	var entmatrix [16]float32

	currententity = e
	currenttexture = -1

	clmodel := e.model

	if e.angles[0] != 0 || e.angles[1] != 0 || e.angles[2] != 0 {
		rotated = true
		if R_CullSphere(e.origin, clmodel.Radius) {
			return
		}
	} else {
		rotated = false
		mins = qmath.Add(e.origin, clmodel.Mins)
		maxs = qmath.Add(e.origin, clmodel.Maxs)
		if R_CullBox(mins, maxs) {
			return
		}
	}

	modelorg = qmath.Sub(r_refdef.vieworg, e.origin)
	if rotated {
		var forward, right, up qmath.Vec3

		temp := modelorg
		qmath.AngleVectors(e.angles, &forward, &right, &up)
		modelorg[0] = qmath.Dot(&temp, &forward)
		modelorg[1] = -qmath.Dot(&temp, &right)
		modelorg[2] = qmath.Dot(&temp, &up)
	}

	// calculate dynamic lighting for bmodel if it's not an instanced model
	if clmodel.Firstmodelsurface != 0 {
		for li := uint(0); li < MAX_DLIGHTS/32; li++ {
			if cl_dlight_active[li] != 0 {
				for lj := uint(0); lj < 32; lj++ {
					if (cl_dlight_active[li]&(1<<lj)) != 0 && li*32+lj < MAX_DLIGHTS {
						k := int(li*32 + lj)
						// C shifts a 32-bit int by k, x86 masks the count to 5 bits
						if gl_flashblend.Float() == 0 || (cl_dlights[k].bubble != 0 && gl_flashblend.Float() != 2) {
							R_MarkLights(clmodel, &cl_dlights[k], 1<<(k&31), uint32(clmodel.Hulls[0].Firstclipnode))
						}
					}
				}
			}
		}
	}

	// entity transform, same order as the glTranslatef/glRotatef sequence
	Mat4_Identity(entmatrix[:])
	Mat4_Translate(entmatrix[:], e.origin[0], e.origin[1], e.origin[2])
	Mat4_RotateZ(entmatrix[:], e.angles[1])
	Mat4_RotateY(entmatrix[:], e.angles[0])
	Mat4_RotateX(entmatrix[:], e.angles[2])
	Mat4_Multiply(r_viewproj[:], entmatrix[:], brush_mvp[:])
	current_mvp = brush_mvp[:]
	current_vb = World_FindVB(clmodel)

	R_ClearTextureChains(clmodel)

	for i := 0; i < clmodel.Nummodelsurfaces; i++ {
		psurf := &clmodel.Surfaces[clmodel.Firstmodelsurface+i]

		// find which side of the node we are on
		pplane := psurf.Plane
		dot := pplane.Diff(modelorg)

		flags := clmodel.Surfflags[clmodel.Firstmodelsurface+i]

		// draw the water surfaces now, and setup sky/normal chains
		if (flags&model.SURF_PLANEBACK != 0 && float64(dot) < -BACKFACE_EPSILON) ||
			(flags&model.SURF_PLANEBACK == 0 && float64(dot) > BACKFACE_EPSILON) {
			if flags&model.SURF_DRAWSKY != 0 {
				chainSurfB2F(psurf, &skychain)
			} else if flags&model.SURF_DRAWTURB != 0 {
				EmitWaterPolys(clmodel, psurf)
			} else if flags&model.SURF_DRAWALPHA != 0 {
				chainSurfB2F(psurf, &alphachain)
			} else if r_drawflat_enable.Float() == 1 && psurf.Is_drawflat != 0 {
				chainSurfB2F(psurf, &drawflatchain)
			} else {
				underwater := 0
				if flags&model.SURF_UNDERWATER != 0 {
					underwater = 1
				}
				chainSurfB2F(psurf, &psurf.Texinfo.Texture.Texturechain[underwater])
			}
		}
	}

	// draw the textures chains for the model
	R_RenderAllDynamicLightmaps(clmodel)
	R_UpdateFlatColours(clmodel)
	DrawTextureChains(clmodel)
	R_DrawFlat(clmodel)
	R_DrawSkyChain()
	R_DrawAlphaChain()

	current_mvp = r_viewproj[:]
	if cl.worldmodel != nil {
		current_vb = World_FindVB(cl.worldmodel)
	} else {
		current_vb = nil
	}
}

func R_RecursiveWorldNode(mod *model.Model_t, nodenum uint32, clipflags int) {
	var pleaf *model.Mleaf_t
	var node *model.Mnode_t
	var visframe int
	var minmaxs *[6]float32

	if nodenum >= uint32(mod.Numnodes) {
		leafnum := nodenum - uint32(mod.Numnodes)
		if mod.Leafsolid[leafnum/32]&(1<<(leafnum%32)) != 0 {
			return // solid
		}
		pleaf = &mod.Leafs[leafnum]
		visframe = pleaf.Visframe
		minmaxs = &pleaf.Minmaxs
	} else {
		node = &mod.Nodes[nodenum]
		visframe = node.Visframe
		minmaxs = &node.Minmaxs
	}

	if visframe != r_visframecount {
		return
	}

	if clipflags != 0 {
		for c := 0; c < 4; c++ {
			if clipflags&(1<<c) == 0 {
				continue // don't need to clip against it
			}

			clipped := frustum[c].BoxSide(qmath.Vec3{minmaxs[0], minmaxs[1], minmaxs[2]}, qmath.Vec3{minmaxs[3], minmaxs[4], minmaxs[5]})
			if clipped == 2 {
				return
			} else if clipped == 1 {
				clipflags &^= 1 << c // node is entirely on screen
			}
		}
	}

	// if a leaf node, draw stuff
	if pleaf != nil {
		mark := pleaf.Firstmarksurfacenum
		c := pleaf.Nummarksurfaces

		if c != 0 {
			for {
				surfnum := mod.Marksurfaces[mark]
				cl.worldmodel.Surfvisible[surfnum/32] |= 1 << (surfnum % 32)
				mark++
				c--
				if c == 0 {
					break
				}
			}
		}

		// deal with model fragments in this leaf
		if ef := r_leafefrags[nodenum-uint32(mod.Numnodes)]; ef != nil {
			R_StoreEfrags(ef)
		}
	} else {
		// node is just a decision point, so go down the apropriate sides
		// find which side of the node we are on
		plane := &mod.Planes[node.Planenum]
		dot := plane.Diff(modelorg)
		side := 0
		if dot < 0 {
			side = 1
		}

		// recurse down the children, front side first
		R_RecursiveWorldNode(mod, node.Childrennum[side], clipflags)

		// draw stuff
		c := int(node.Numsurfaces)

		if c != 0 {
			surfnum := node.Firstsurface

			if float64(dot) < -BACKFACE_EPSILON {
				side = model.SURF_PLANEBACK
			} else if float64(dot) > BACKFACE_EPSILON {
				side = 0
			}

			for ; c != 0; c, surfnum = c-1, surfnum+1 {
				surf := &cl.worldmodel.Surfaces[surfnum]

				if cl.worldmodel.Surfvisible[surfnum/32]&(1<<(surfnum%32)) == 0 {
					continue
				}

				flags := cl.worldmodel.Surfflags[surfnum]

				if (dot < 0) != (flags&model.SURF_PLANEBACK != 0) {
					continue // wrong side
				}

				// add surf to the right chain
				if flags&model.SURF_DRAWSKY != 0 {
					chainSurfF2B(surf, &skychain_tail)
				} else if flags&model.SURF_DRAWTURB != 0 {
					chainSurfF2B(surf, &waterchain_tail)
				} else if flags&model.SURF_DRAWALPHA != 0 {
					chainSurfB2F(surf, &alphachain)
				} else if r_drawflat_enable.Float() == 1 && surf.Is_drawflat != 0 {
					chainSurfF2B(surf, &drawflatchain_tail)
				} else {
					underwater := 0
					if flags&model.SURF_UNDERWATER != 0 {
						underwater = 1
					}
					chainSurfF2B(surf, &surf.Texinfo.Texture.Texturechain_tail[underwater])
				}
			}
		}

		// recurse down the back side
		R_RecursiveWorldNode(mod, node.Childrennum[qmath.Btoi(side == 0)], clipflags)
	}
}

var r_worldent entity_t

func R_DrawWorld() {
	r_worldent = entity_t{}
	r_worldent.model = cl.worldmodel

	R_ClearTextureChains(cl.worldmodel)

	modelorg = r_refdef.vieworg

	currententity = &r_worldent
	currenttexture = -1
	current_mvp = r_viewproj[:]
	current_vb = World_FindVB(cl.worldmodel)

	// set up texture chains for the world
	for i := range cl.worldmodel.Surfvisible {
		cl.worldmodel.Surfvisible[i] = 0
	}

	R_RecursiveWorldNode(cl.worldmodel, 0, 15)

	// draw the world sky
	if r_skyboxloaded {
		R_DrawSkyBox()
	} else {
		R_DrawSkyChain()
	}

	R_DrawEntitiesOnList(&cl_firstpassents)

	// draw the world
	R_RenderAllDynamicLightmaps(cl.worldmodel)
	R_UpdateFlatColours(cl.worldmodel)
	DrawTextureChains(cl.worldmodel)
	R_DrawFlat(cl.worldmodel)

	// draw the world alpha textures
	R_DrawAlphaChain()
}

func R_MarkLeaves() {
	var solid [model.MAX_MAP_LEAFS / 8]byte
	var vis []byte

	if r_novis.Float() == 0 && r_oldviewleaf == r_viewleaf &&
		r_oldviewleaf2 == r_viewleaf2 { // watervis hack
		return
	}

	r_visframecount++
	r_oldviewleaf = r_viewleaf

	if r_novis.Float() != 0 {
		vis = solid[:]
		for i := 0; i < (cl.worldmodel.Numleafs+7)>>3; i++ {
			solid[i] = 0xff
		}
	} else {
		vis = model.Mod_LeafPVS(r_viewleaf, cl.worldmodel)

		if r_viewleaf2 != nil {
			// merge visibility data for two leafs
			count := (cl.worldmodel.Numleafs + 7) >> 3
			copy(solid[:count], vis)
			src := model.Mod_LeafPVS(r_viewleaf2, cl.worldmodel)
			for i := 0; i < count; i++ {
				solid[i] |= src[i]
			}
			vis = solid[:]
		}
	}

	for i := 0; i < cl.worldmodel.Numleafs; i++ {
		if vis[i>>3]&(1<<(i&7)) != 0 {
			// a leaf first, then its parent nodes up to the root
			leaf := &cl.worldmodel.Leafs[i+1]
			if leaf.Visframe == r_visframecount {
				continue
			}
			leaf.Visframe = r_visframecount
			if leaf.Parentnum == 0xffffffff {
				continue
			}
			nodenum := leaf.Parentnum
			for {
				node := &cl.worldmodel.Nodes[nodenum]
				if node.Visframe == r_visframecount {
					break
				}
				node.Visframe = r_visframecount
				if node.Parentnum == 0xffffffff {
					break
				}
				nodenum = node.Parentnum
			}
		}
	}
}

// ---- load-time lightmap and geometry building ----

// returns a texture number and the position inside it
func AllocBlock(w, h int, x, y *int) int {
	if w < 1 || w > BLOCK_WIDTH || h < 1 || h > BLOCK_HEIGHT {
		sys.Fatalf("AllocBlock: Bad dimensions")
	}

	for texnum := 0; texnum < MAX_LIGHTMAPS; texnum++ {
		best := BLOCK_HEIGHT + 1

		for i := 0; i < BLOCK_WIDTH-w; i++ {
			best2 := 0

			var j int
			for j = i; j < i+w; j++ {
				if allocated[texnum][j] >= best {
					i = j
					break
				}
				if allocated[texnum][j] > best2 {
					best2 = allocated[texnum][j]
				}
			}
			if j == i+w {
				// this is a valid spot
				*x = i
				best = best2
				*y = best
			}
		}

		if best+h > BLOCK_HEIGHT {
			continue
		}

		for i := 0; i < w; i++ {
			allocated[texnum][*x+i] = best + h
		}

		return texnum
	}

	sys.Fatalf("AllocBlock: full")
	return 0
}

func BuildSurfaceDisplayList(mod *model.Model_t, fa *model.Msurface_t) {
	// reconstruct the polygon
	lnumverts := fa.Numedges

	// draw texture
	poly := &model.Glpoly_t{Numverts: lnumverts, Verts: make([][model.VERTEXSIZE]float32, lnumverts)}
	fa.Polys = poly

	for i := 0; i < lnumverts; i++ {
		lindex := mod.Surfedges[fa.Firstedge+i]

		var vec qmath.Vec3
		if lindex > 0 {
			vec = mod.Vertexes[mod.Edges[lindex].V[0]].Position
		} else {
			vec = mod.Vertexes[mod.Edges[-lindex].V[1]].Position
		}
		s := qmath.Dot(&vec, (*qmath.Vec3)(fa.Texinfo.Vecs[0][:])) + fa.Texinfo.Vecs[0][3]
		s /= float32(fa.Texinfo.Texture.Width)

		t := qmath.Dot(&vec, (*qmath.Vec3)(fa.Texinfo.Vecs[1][:])) + fa.Texinfo.Vecs[1][3]
		t /= float32(fa.Texinfo.Texture.Height)

		poly.Verts[i][0] = vec[0]
		poly.Verts[i][1] = vec[1]
		poly.Verts[i][2] = vec[2]
		poly.Verts[i][3] = s
		poly.Verts[i][4] = t

		// lightmap texture coordinates
		s = qmath.Dot(&vec, (*qmath.Vec3)(fa.Texinfo.Vecs[0][:])) + fa.Texinfo.Vecs[0][3]
		s -= float32(fa.Texturemins[0])
		s += float32(fa.Light_s * 16)
		s += 8
		s /= BLOCK_WIDTH * 16

		t = qmath.Dot(&vec, (*qmath.Vec3)(fa.Texinfo.Vecs[1][:])) + fa.Texinfo.Vecs[1][3]
		t -= float32(fa.Texturemins[1])
		t += float32(fa.Light_t * 16)
		t += 8
		t /= BLOCK_HEIGHT * 16

		poly.Verts[i][5] = s
		poly.Verts[i][6] = t

		// detail texture coordinates
		s = qmath.Dot(&vec, (*qmath.Vec3)(fa.Texinfo.Vecs[0][:])) + fa.Texinfo.Vecs[0][3]
		s /= 128
		t = qmath.Dot(&vec, (*qmath.Vec3)(fa.Texinfo.Vecs[1][:])) + fa.Texinfo.Vecs[1][3]
		t /= 128
		poly.Verts[i][7] = s
		poly.Verts[i][8] = t
	}
}

func R_CreateSurfaceLightmap(surf *model.Msurface_t) {
	smax := (int(surf.Extents[0]) >> 4) + 1
	tmax := (int(surf.Extents[1]) >> 4) + 1

	if smax > BLOCK_WIDTH {
		qerr.Errorf("R_CreateSurfaceLightmap: smax = %d > BLOCK_WIDTH", smax)
	}
	if tmax > BLOCK_HEIGHT {
		qerr.Errorf("R_CreateSurfaceLightmap: tmax = %d > BLOCK_HEIGHT", tmax)
	}
	if smax*tmax > MAX_LIGHTMAP_SIZE {
		qerr.Errorf("R_CreateSurfaceLightmap: smax * tmax = %d > MAX_LIGHTMAP_SIZE", smax*tmax)
	}

	surf.Lightmaptexturenum = AllocBlock(smax, tmax, &surf.Light_s, &surf.Light_t)
	base := surf.Lightmaptexturenum * BLOCK_WIDTH * BLOCK_HEIGHT * 4
	base += (surf.Light_t*BLOCK_WIDTH + surf.Light_s) * 4
	R_BuildLightMap(surf, lightmaps[base:], BLOCK_WIDTH*4, 0)
}

// one interleaved static buffer per model: lit poly verts first, then turb/sky fastpoly verts
func World_BuildModelBuffer(m *model.Model_t) {
	litverts := uint32(0)
	warpverts := uint32(0)
	for i := 0; i < m.Numsurfaces; i++ {
		if m.Surfaces[i].Polys != nil {
			litverts += uint32(m.Surfaces[i].Polys.Numverts)
		}
		if m.Surfaces[i].Fastpolys != nil {
			warpverts += uint32(m.Surfaces[i].Numedges)
		}
	}
	total := litverts + warpverts
	if total == 0 {
		return
	}
	// sanity guard for corrupt data; big community maps exceed 150k legitimately
	if total > (1 << 22) {
		console.Printf("Model \"%s\" has %d verts, not building a vertex buffer\n", m.Name, total)
		return
	}
	if num_worldvbs >= protocol.MaxModels {
		return
	}

	verts := make([]scene_vert_t, total)

	m.Num_vertices = litverts
	if litverts != 0 {
		// cl_main.c drawflat writes vertcolours through the surfaces
		m.Vertcoords = make([]float32, 3*litverts)
		m.Vertcolours = make([]float32, 3*litverts)
	}

	vert := uint32(0)
	for i := 0; i < m.Numsurfaces; i++ {
		poly := m.Surfaces[i].Polys
		if poly == nil {
			continue
		}
		poly.Firstindex = int(vert)
		for j := 0; j < poly.Numverts; j++ {
			v := &verts[vert]
			v.pos[0] = poly.Verts[j][0]
			v.pos[1] = poly.Verts[j][1]
			v.pos[2] = poly.Verts[j][2]
			v.st[0] = poly.Verts[j][3]
			v.st[1] = poly.Verts[j][4]
			v.lm[0] = poly.Verts[j][5]
			v.lm[1] = poly.Verts[j][6]
			v.rgba[0], v.rgba[1], v.rgba[2], v.rgba[3] = 255, 255, 255, 255
			if m.Vertcoords != nil {
				m.Vertcoords[3*vert+0] = v.pos[0]
				m.Vertcoords[3*vert+1] = v.pos[1]
				m.Vertcoords[3*vert+2] = v.pos[2]
			}
			if m.Vertcolours != nil {
				m.Vertcolours[3*vert+0] = 1
				m.Vertcolours[3*vert+1] = 1
				m.Vertcolours[3*vert+2] = 1
			}
			vert++
		}
	}

	for i := 0; i < m.Numsurfaces; i++ {
		surf := &m.Surfaces[i]
		if surf.Fastpolys == nil {
			continue
		}
		surf.Fastpolyfirstindex = vert
		for j := 0; j < surf.Numedges; j++ {
			v := &verts[vert]
			v.pos[0] = surf.Fastpolys[j*3+0]
			v.pos[1] = surf.Fastpolys[j*3+1]
			v.pos[2] = surf.Fastpolys[j*3+2]
			v.st[0] = surf.Shadertexcoords[j*2+0]
			v.st[1] = surf.Shadertexcoords[j*2+1]
			v.lm[0], v.lm[1] = 0, 0
			v.rgba[0], v.rgba[1], v.rgba[2], v.rgba[3] = 255, 255, 255, 255
			vert++
		}
	}

	buf := GPU_CreateStaticVertexBuffer(verts)
	if buf == nil {
		return
	}

	vb := &worldvbs[num_worldvbs]
	num_worldvbs++
	vb.surfaces = surfacesKey(m)
	vb.buf = buf
	vb.verts = verts
	vb.numverts = total
	vb.litverts = litverts
}

// Builds the lightmap data and vertex buffers for all brush models
func R_BuildLightmaps() {
	allocated = [MAX_LIGHTMAPS][BLOCK_WIDTH]int{}

	r_framecount = 1 // no dlightcache

	World_Shutdown()

	for j := 1; j < protocol.MaxModels; j++ {
		m := cl.model_precache[j]
		if m == nil {
			break
		}
		if strings.Contains(m.Name, "*") {
			continue // inline submodels share the parent's buffer
		}
		if m.Type_ != model.Mod_brush {
			continue
		}
		for i := 0; i < m.Numsurfaces; i++ {
			if m.Surfflags[i]&(model.SURF_DRAWTURB|model.SURF_DRAWSKY) != 0 {
				continue
			}
			if m.Surfaces[i].Texinfo.Flags&model.TEX_SPECIAL != 0 {
				continue
			}
			R_CreateSurfaceLightmap(&m.Surfaces[i])
			BuildSurfaceDisplayList(m, &m.Surfaces[i])
		}
		World_BuildModelBuffer(m)
	}

	// create pages for the used slots, first upload sends whole pages
	for i := 0; i < MAX_LIGHTMAPS; i++ {
		if allocated[i][0] == 0 {
			break // no more used
		}
		lightmap_pages[i] = GPU_CreateDynamicTexture(BLOCK_WIDTH, BLOCK_HEIGHT)
		lightmap_modified[i] = true
		lightmap_rectchange[i].l = 0
		lightmap_rectchange[i].t = 0
		lightmap_rectchange[i].w = BLOCK_WIDTH
		lightmap_rectchange[i].h = BLOCK_HEIGHT
	}

	GPU_SetSceneUploader(World_UploadLightmaps)
}
