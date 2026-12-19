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

type glRect_t struct {
	l, t, w, h byte
}

// CHAIN_SURF_F2B and CHAIN_SURF_B2F from the C source
func chainSurfF2B(surf *model.Surface, chain_tail ***model.Surface) {
	**chain_tail = surf
	*chain_tail = &surf.ChainNext
	surf.ChainNext = nil
}

func chainSurfB2F(surf *model.Surface, chain **model.Surface) {
	surf.ChainNext = *chain
	*chain = surf
}

// ---- per-model static vertex buffers ----

type worldvb_t struct {
	surfaces *model.Surface // key, shared with inline '*' submodels
	buf      *sdl.GPUBuffer
	verts    []scene_vert_t // CPU copy kept for drawflat colour rebuilds
	numverts uint32
	litverts uint32
}

func surfacesKey(mod *model.Model) *model.Surface {
	if len(mod.Surfaces) == 0 {
		return nil
	}
	return &mod.Surfaces[0]
}

func (r *Renderer) World_FindVB(mod *model.Model) *worldvb_t {
	key := surfacesKey(mod)
	for i := 0; i < r.num_worldvbs; i++ {
		if r.worldvbs[i].surfaces == key {
			return &r.worldvbs[i]
		}
	}
	return nil
}

// drops all world GPU objects; also runs on vid_restart while the old device is alive
func (r *Renderer) World_Shutdown() {
	for i := 0; i < r.num_worldvbs; i++ {
		r.GPU_ReleaseBuffer(r.worldvbs[i].buf)
	}
	r.worldvbs = [protocol.MaxModels]worldvb_t{}
	r.num_worldvbs = 0
	r.current_vb = nil

	for i := 0; i < MAX_LIGHTMAPS; i++ {
		if r.lightmap_pages[i] != nil {
			r.GPU_ReleaseTexture(r.lightmap_pages[i])
			r.lightmap_pages[i] = nil
		}
		r.lightmap_modified[i] = false
	}
}

// triangle fan over a contiguous vertex range, returns index count
func (r *Renderer) Fan_AllocIndices(firstvert uint32, numverts int, firstindex *uint32) uint32 {
	if numverts < 3 {
		return 0
	}
	n := uint32(numverts-2) * 3
	idx := r.Scene_AllocIndices(n, firstindex)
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
func (r *Renderer) EmitFastPolyColoured(fa *model.Surface, rgb []byte) {
	var firstvert, firstindex uint32

	if fa.FastPolys == nil || fa.NumEdges < 3 {
		return
	}
	v := r.Scene_AllocVerts(uint32(fa.NumEdges), &firstvert)
	if v == nil {
		return
	}
	for i := 0; i < fa.NumEdges; i++ {
		v[i].pos[0] = fa.FastPolys[i*3+0]
		v[i].pos[1] = fa.FastPolys[i*3+1]
		v[i].pos[2] = fa.FastPolys[i*3+2]
		v[i].st[0], v[i].st[1] = 0, 0
		v[i].lm[0], v[i].lm[1] = 0, 0
		v[i].rgba[0] = rgb[0]
		v[i].rgba[1] = rgb[1]
		v[i].rgba[2] = rgb[2]
		v[i].rgba[3] = 255
	}
	n := r.Fan_AllocIndices(firstvert, fa.NumEdges, &firstindex)
	if n != 0 {
		r.Scene_AddBatch(SCENE_PIPE_TEX, r.GPU_Texture_White(), nil, r.GPU_GetDynamicSceneVB(), firstindex, n, r.current_mvp)
	}
}

// ---- dynamic lights ----

type dlightinfo_t struct {
	local    [2]int
	rad      int
	minlight int // rad - minlight
	type_    int
}

func (r *Renderer) R_BuildDlightList(surf *model.Surface) int {
	var impact qmath.Vec3
	var local [2]int
	var tdmin, sdmin, distmin int

	numdlights := 0

	smax := (int(surf.Extents[0]) >> 4) + 1
	tmax := (int(surf.Extents[1]) >> 4) + 1
	tex := surf.TexInfo

	dlightbits := uint32(surf.DlightBits)
	lights := &r.r_scene.Lights

	for lnum := 0; lnum < MAX_DLIGHTS && dlightbits != 0; lnum++ {
		if dlightbits&(uint32(1)<<uint(lnum)) == 0 {
			continue // not lit by this light
		}

		dlightbits &^= uint32(1) << uint(lnum)

		dist := surf.Plane.Diff(&lights[lnum].origin)
		irad := int((float64(lights[lnum].radius) - math.Abs(float64(dist))) * 256)
		iminlight := int(lights[lnum].minlight * 256)
		if irad < iminlight {
			continue
		}

		iminlight = irad - iminlight

		for i := 0; i < 3; i++ {
			impact[i] = lights[lnum].origin[i] - surf.Plane.Normal[i]*dist
		}

		local[0] = int(qmath.Dot(&impact, (*qmath.Vec3)(tex.Vecs[0][:])) + tex.Vecs[0][3] - float32(surf.TextureMins[0]))
		local[1] = int(qmath.Dot(&impact, (*qmath.Vec3)(tex.Vecs[1][:])) + tex.Vecs[1][3] - float32(surf.TextureMins[1]))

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
			light := &r.dlightlist[numdlights]
			light.minlight = iminlight
			light.rad = irad
			light.local[0] = local[0]
			light.local[1] = local[1]
			light.type_ = lights[lnum].type_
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
func (r *Renderer) R_AddDynamicLights(surf *model.Surface, numdlights int) {
	var color [3]int
	var idist int

	smax := (int(surf.Extents[0]) >> 4) + 1
	tmax := (int(surf.Extents[1]) >> 4) + 1

	for i := 0; i < numdlights; i++ {
		light := &r.dlightlist[i]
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
					r.blocklights[dest+0] += uint32(tmp * color[0])
					r.blocklights[dest+1] += uint32(tmp * color[1])
					r.blocklights[dest+2] += uint32(tmp * color[2])
				}
				dest += 3
			}
		}
	}
}

func (r *Renderer) AddAllLightMaps(lightmap []byte, surf *model.Surface, blocksize int) {
	// add all the lightmaps
	if lightmap != nil {
		for maps := 0; maps < model.MaxLightmaps && surf.Styles[maps] != 255; maps++ {
			scale := uint32(r.d_lightstylevalue[surf.Styles[maps]])
			surf.CachedLight[maps] = int(scale) // 8.8 fraction
			for i := 0; i < blocksize; i++ {
				r.blocklights[i] += uint32(lightmap[i]) * scale
			}
			lightmap = lightmap[blocksize:] // skip to next lightmap
		}
	}
}

func (r *Renderer) lightmapstore_mode2(stride, smax, tmax int, dest []byte) {
	bl := 0
	d := 0
	for i := 0; i < tmax; i++ {
		for j := smax; j != 0; j-- {
			t := int(r.blocklights[bl+0])
			t = (t >> 8) + (t >> 9)
			if t > 255 {
				t = 255
			}
			dest[d+0] = byte(t)
			t = int(r.blocklights[bl+1])
			t = (t >> 8) + (t >> 9)
			if t > 255 {
				t = 255
			}
			dest[d+1] = byte(t)
			t = int(r.blocklights[bl+2])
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

func (r *Renderer) lightmapstore_mode0(stride, smax, tmax int, dest []byte) {
	bl := 0
	d := 0
	for i := 0; i < tmax; i++ {
		for j := smax; j != 0; j-- {
			t := int(r.blocklights[bl+0])
			t = t >> 7
			if t > 255 {
				t = 255
			}
			dest[d+0] = byte(t)
			t = int(r.blocklights[bl+1])
			t = t >> 7
			if t > 255 {
				t = 255
			}
			dest[d+1] = byte(t)
			t = int(r.blocklights[bl+2])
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

func (r *Renderer) StoreLightMap(stride, smax, tmax int, dest []byte) {
	if r.lightmode == 2 {
		r.lightmapstore_mode2(stride, smax, tmax, dest)
	} else {
		r.lightmapstore_mode0(stride, smax, tmax, dest)
	}
}

// Combine and scale multiple lightmaps into the 8.8 format in blocklights
func (r *Renderer) R_BuildLightMap(surf *model.Surface, dest []byte, stride int, numdlights int) {
	surf.CachedDlight = numdlights != 0

	smax := (int(surf.Extents[0]) >> 4) + 1
	tmax := (int(surf.Extents[1]) >> 4) + 1
	size := smax * tmax
	stride -= smax * 4
	blocksize := size * 3
	lightmap := surf.Samples

	// set to full bright if no light data
	if r.r_worldmodel.LightData == nil {
		for i := 0; i < blocksize; i++ {
			r.blocklights[i] = 255 << 8
		}
	} else {
		// clear to no light
		for i := 0; i < blocksize; i++ {
			r.blocklights[i] = 0
		}

		r.AddAllLightMaps(lightmap, surf, blocksize)

		// add all the dynamic lights
		if numdlights != 0 {
			r.R_AddDynamicLights(surf, numdlights)
		}
	}

	// bound and shift
	r.StoreLightMap(stride, smax, tmax, dest)
}

// Returns the proper texture for a given time and base texture
func (r *Renderer) R_TextureAnimation(base *model.Texture) *model.Texture {
	if r.currententity.frame != 0 {
		if base.AltAnims != nil {
			base = base.AltAnims
		}
	}

	if base.AnimTotal == 0 {
		return base
	}

	relative := int(r.r_scene.Time*10) % base.AnimTotal

	count := 0
	for base.AnimMin > relative || base.AnimMax <= relative {
		base = base.AnimNext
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

func (r *Renderer) R_RenderDynamicLightmaps(fa *model.Surface) {
	lightstyle_modified := false
	var numdlights int

	r.c_brush_polys++

	if r_dynamic.Float() == 0 && !fa.CachedDlight {
		return
	}

	// check for lightmap modification
	for maps := 0; maps < model.MaxLightmaps && fa.Styles[maps] != 255; maps++ {
		if r.d_lightstylevalue[fa.Styles[maps]] != fa.CachedLight[maps] {
			lightstyle_modified = true
			break
		}
	}

	if r_dynamic.Float() != 0 {
		if fa.DlightFrame == r.r_framecount {
			numdlights = r.R_BuildDlightList(fa)
		} else {
			numdlights = 0
		}

		if numdlights == 0 && !fa.CachedDlight && !lightstyle_modified {
			return
		}
	} else {
		numdlights = 0
	}

	r.lightmap_modified[fa.LightmapNum] = true
	theRect := &r.lightmap_rectchange[fa.LightmapNum]
	if fa.LightT < int(theRect.t) {
		if theRect.h != 0 {
			theRect.h = byte(int(theRect.h) + int(theRect.t) - fa.LightT)
		}
		theRect.t = byte(fa.LightT)
	}
	if fa.LightS < int(theRect.l) {
		if theRect.w != 0 {
			theRect.w = byte(int(theRect.w) + int(theRect.l) - fa.LightS)
		}
		theRect.l = byte(fa.LightS)
	}
	smax := (int(fa.Extents[0]) >> 4) + 1
	tmax := (int(fa.Extents[1]) >> 4) + 1
	if int(theRect.w)+int(theRect.l) < fa.LightS+smax {
		theRect.w = byte(fa.LightS - int(theRect.l) + smax)
	}
	if int(theRect.h)+int(theRect.t) < fa.LightT+tmax {
		theRect.h = byte(fa.LightT - int(theRect.t) + tmax)
	}
	base := fa.LightmapNum * BLOCK_WIDTH * BLOCK_HEIGHT * 4
	base += (fa.LightT*BLOCK_WIDTH + fa.LightS) * 4
	r.R_BuildLightMap(fa, r.lightmaps[base:], BLOCK_WIDTH*4, numdlights)
}

// uploads happen later in World_UploadLightmaps, only the CPU copy is touched here
func (r *Renderer) R_RenderAllDynamicLightmaps(mod *model.Model) {
	for i := 0; i < mod.NumTextures; i++ {
		if mod.Textures[i] == nil || (mod.Textures[i].Chain[0] == nil && mod.Textures[i].Chain[1] == nil) {
			continue
		}

		for waterline := 0; waterline < 2; waterline++ {
			for s := mod.Textures[i].Chain[waterline]; s != nil; s = s.ChainNext {
				r.R_RenderDynamicLightmaps(s)
			}
		}
	}

	for s := r.drawflatchain; s != nil; s = s.ChainNext {
		r.R_RenderDynamicLightmaps(s)
	}
}

// copy-pass hook, sends dirty page regions to the GPU
func (r *Renderer) World_UploadLightmaps(copyPass *sdl.GPUCopyPass) {
	var transfer sdl.GPUTextureTransferInfo
	var region sdl.GPUTextureRegion

	device := r.GPU_GetDevice()
	if device == nil || copyPass == nil {
		return
	}

	for i := 0; i < MAX_LIGHTMAPS; i++ {
		if r.lightmap_pages[i] == nil || !r.lightmap_modified[i] {
			continue
		}
		rect := &r.lightmap_rectchange[i]
		if rect.h == 0 {
			continue
		}

		if r.lightmap_transfer == nil {
			var tci sdl.GPUTransferBufferCreateInfo
			tci.Usage = sdl.GPU_TRANSFERBUFFERUSAGE_UPLOAD
			tci.Size = BLOCK_WIDTH * BLOCK_HEIGHT * 4
			r.lightmap_transfer = sdl.CreateGPUTransferBuffer(device, &tci)
			if r.lightmap_transfer == nil {
				return
			}
		}

		// full-width rows of the dirty rect, buffer cycled per page
		mapped := sdl.MapGPUTransferBuffer(device, r.lightmap_transfer, true)
		if mapped == nil {
			return
		}
		n := int(rect.h) * BLOCK_WIDTH * 4
		src := ((i * BLOCK_HEIGHT) + int(rect.t)) * BLOCK_WIDTH * 4
		copy(unsafe.Slice((*byte)(mapped), n), r.lightmaps[src:src+n])
		sdl.UnmapGPUTransferBuffer(device, r.lightmap_transfer)

		transfer = sdl.GPUTextureTransferInfo{}
		transfer.TransferBuffer = r.lightmap_transfer
		transfer.PixelsPerRow = BLOCK_WIDTH

		region = sdl.GPUTextureRegion{}
		region.Texture = r.lightmap_pages[i]
		region.Y = uint32(rect.t)
		region.W = BLOCK_WIDTH
		region.H = uint32(rect.h)
		region.D = 1

		sdl.UploadToGPUTexture(copyPass, &transfer, &region, false)

		r.lightmap_modified[i] = false
		rect.l = BLOCK_WIDTH
		rect.t = BLOCK_HEIGHT
		rect.w = 0
		rect.h = 0
	}
}

// ---- fullbright and luma passes ----

func (r *Renderer) R_RenderPolyBuckets(polys []*model.Poly, used []uint32, pipe int, next func(*model.Poly) *model.Poly) {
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
				n := r.Fan_AllocIndices(uint32(p.FirstIndex), p.NumVerts, &firstindex)
				if n == 0 {
					continue
				}
				if runcount == 0 {
					runfirst = firstindex
				}
				runcount += n
			}
			if runcount != 0 {
				r.Scene_AddBatch(pipe, j*32+i, nil, r.current_vb.buf, runfirst, runcount, r.current_mvp)
			}
		}
		used[j] = 0
	}
}

func next_fb(p *model.Poly) *model.Poly   { return p.FullbrightChain }
func next_luma(p *model.Poly) *model.Poly { return p.LumaChain }

func (r *Renderer) R_RenderFullbrights() {
	if !r.drawfullbrights {
		return
	}
	r.R_RenderPolyBuckets(r.fullbright_polys[:], r.fullbright_polys_used[:], SCENE_PIPE_TEX_ALPHATEST_NODEPTHWRITE, next_fb)
	r.drawfullbrights = false
}

func (r *Renderer) R_RenderLumas() {
	if !r.drawlumas {
		return
	}
	r.R_RenderPolyBuckets(r.luma_polys[:], r.luma_polys_used[:], SCENE_PIPE_ADD_NODEPTHWRITE, next_luma)
	r.drawlumas = false
}

// ---- caustics and detail decal passes ----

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

func CalcCausticTexCoords(v []float32, time float64, s, t *float32) {
	os := v[3]
	ot := v[4]

	*s = os + SINTABLE_APPROX(float32(0.465*(time+float64(ot))))
	*s = float32(float64(*s) * (-3 * (0.5 / 64)))

	*t = ot + SINTABLE_APPROX(float32(0.465*(time+float64(os))))
	*t = float32(float64(*t) * (-3 * (0.5 / 64)))
}

// emits one decal batch over the chained polys with per-frame CPU texcoords
func (r *Renderer) EmitDecalPolys(chain *model.Poly, is_caustics int, texnum int) {
	var firstvert, firstindex uint32
	var batchfirst, total uint32
	var s, t float32

	time := r.r_scene.Time

	for p := chain; p != nil; {
		if p.NumVerts < 3 {
			if is_caustics != 0 {
				p = p.CausticsChain
			} else {
				p = p.DetailChain
			}
			continue
		}
		out := r.Scene_AllocVerts(uint32(p.NumVerts), &firstvert)
		idx := r.Scene_AllocIndices(uint32(p.NumVerts-2)*3, &firstindex)
		if out == nil || idx == nil {
			break
		}
		for i := 0; i < p.NumVerts; i++ {
			v := p.Verts[i][:]
			if is_caustics != 0 {
				CalcCausticTexCoords(v, time, &s, &t)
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
		for j := 0; j < p.NumVerts-2; j++ {
			idx[j*3+0] = firstvert
			idx[j*3+1] = firstvert + uint32(j) + 1
			idx[j*3+2] = firstvert + uint32(j) + 2
		}
		if total == 0 {
			batchfirst = firstindex
		}
		total += uint32(p.NumVerts-2) * 3

		if is_caustics != 0 {
			p = p.CausticsChain
		} else {
			p = p.DetailChain
		}
	}

	if total != 0 {
		r.Scene_AddBatch(SCENE_PIPE_MOD_NODEPTHWRITE, texnum, nil,
			r.GPU_GetDynamicSceneVB(), batchfirst, total, r.current_mvp)
	}
}

func (r *Renderer) EmitCausticsPolys() {
	if r.underwatertexture != 0 && r.caustics_polys != nil {
		r.EmitDecalPolys(r.caustics_polys, 1, r.underwatertexture)
	}
	r.caustics_polys = nil
}

func (r *Renderer) EmitDetailPolys() {
	if r.detailtexture != 0 && r.detail_polys != nil {
		r.EmitDecalPolys(r.detail_polys, 0, r.detailtexture)
	}
	r.detail_polys = nil
}

func (r *Renderer) R_InitOtherTextures() {
	const flags = TEX_MIPMAP | TEX_ALPHA | TEX_COMPLAIN

	r.underwatertexture = r.R_LoadTextureImage("textures/water_caustic", "", 0, 0, flags)
	r.detailtexture = r.R_LoadTextureImage("textures/detail", "", 256, 256, flags)
}

// ---- texture chains ----

func (r *Renderer) R_ClearTextureChains(clmodel *model.Model) {
	r.fullbright_polys_used = [(MAX_GLTEXTURES + 31) / 32]uint32{}
	r.luma_polys_used = [(MAX_GLTEXTURES + 31) / 32]uint32{}

	for i := 0; i < clmodel.NumTextures; i++ {
		if texture := clmodel.Textures[i]; texture != nil {
			texture.Chain[0] = nil
			texture.Chain[1] = nil
			texture.ChainTail[0] = &texture.Chain[0]
			texture.ChainTail[1] = &texture.Chain[1]
		}
	}

	model.NoTexture.Chain[0] = nil
	model.NoTexture.ChainTail[0] = &model.NoTexture.Chain[0]
	model.NoTexture.Chain[1] = nil
	model.NoTexture.ChainTail[1] = &model.NoTexture.Chain[1]

	r.skychain = nil
	r.skychain_tail = &r.skychain
	if clmodel == r.r_worldmodel {
		r.waterchain = nil
		r.waterchain_tail = &r.waterchain
	}
	r.alphachain = nil
	r.drawflatchain = nil
	r.drawflatchain_tail = &r.drawflatchain
}

func (r *Renderer) DrawTextureChains(mod *model.Model) {
	var firstindex uint32

	drawLumasGlowing := r.r_scene.AllowLumas && gl_fb_bmodels.Float() != 0
	draw_caustics := r.underwatertexture != 0 && gl_caustics.Float() != 0
	draw_details := r.detailtexture != 0 && gl_detail.Float() != 0

	if r.current_vb == nil {
		return
	}

	for i := 0; i < mod.NumTextures; i++ {
		if mod.Textures[i] == nil || (mod.Textures[i].Chain[0] == nil && mod.Textures[i].Chain[1] == nil) {
			continue
		}

		t := r.R_TextureAnimation(mod.Textures[i])

		draw_fbs := t.IsLuma != 0 || gl_fb_bmodels.Float() != 0

		runcount := uint32(0)
		runfirst := uint32(0)
		runpage := -1

		for waterline := 0; waterline < 2; waterline++ {
			for s := mod.Textures[i].Chain[waterline]; s != nil; s = s.ChainNext {
				if s.Polys == nil {
					continue
				}

				// batch breaks on lightmap page change
				if runcount != 0 && s.LightmapNum != runpage {
					r.Scene_AddBatch(SCENE_PIPE_WORLD, t.Tex, r.lightmap_pages[runpage],
						r.current_vb.buf, runfirst, runcount, r.current_mvp)
					runcount = 0
				}

				n := r.Fan_AllocIndices(uint32(s.Polys.FirstIndex), s.Polys.NumVerts, &firstindex)
				if n != 0 {
					if runcount == 0 {
						runfirst = firstindex
						runpage = s.LightmapNum
					}
					runcount += n
				}

				if waterline != 0 && draw_caustics {
					s.Polys.CausticsChain = r.caustics_polys
					r.caustics_polys = s.Polys
				}

				if waterline == 0 && draw_details {
					s.Polys.DetailChain = r.detail_polys
					r.detail_polys = s.Polys
				}

				if t.Fullbright > 0 && t.Fullbright < MAX_GLTEXTURES && draw_fbs {
					bit := uint32(1) << uint(t.Fullbright%32)
					if t.IsLuma != 0 {
						if r.luma_polys_used[t.Fullbright/32]&bit != 0 {
							s.Polys.LumaChain = r.luma_polys[t.Fullbright]
						} else {
							s.Polys.LumaChain = nil
						}
						r.luma_polys[t.Fullbright] = s.Polys
						if r.luma_polys_used[t.Fullbright/32]&bit == 0 {
							r.luma_polys_used[t.Fullbright/32] |= bit
							r.drawlumas = true
						}
					} else {
						if r.fullbright_polys_used[t.Fullbright/32]&bit != 0 {
							s.Polys.FullbrightChain = r.fullbright_polys[t.Fullbright]
						} else {
							s.Polys.FullbrightChain = nil
						}
						r.fullbright_polys[t.Fullbright] = s.Polys
						if r.fullbright_polys_used[t.Fullbright/32]&bit == 0 {
							r.fullbright_polys_used[t.Fullbright/32] |= bit
							r.drawfullbrights = true
						}
					}
				}
			}
		}

		if runcount != 0 {
			r.Scene_AddBatch(SCENE_PIPE_WORLD, t.Tex, r.lightmap_pages[runpage],
				r.current_vb.buf, runfirst, runcount, r.current_mvp)
		}
	}

	if drawLumasGlowing {
		r.R_RenderFullbrights()
		r.R_RenderLumas()
	} else {
		r.R_RenderLumas()
		r.R_RenderFullbrights()
	}

	r.EmitCausticsPolys()
	r.EmitDetailPolys()
}

func (r *Renderer) R_UpdateFlatColours(mod *model.Model) {
	if !mod.ColorsDirty || mod.VertColors == nil {
		return
	}

	vb := r.World_FindVB(mod)
	if vb == nil || vb.verts == nil {
		return
	}

	for i := uint32(0); i < vb.litverts; i++ {
		vb.verts[i].rgba[0] = byte(qtext.Bound(float32(0), mod.VertColors[i*3+0], 1) * 255)
		vb.verts[i].rgba[1] = byte(qtext.Bound(float32(0), mod.VertColors[i*3+1], 1) * 255)
		vb.verts[i].rgba[2] = byte(qtext.Bound(float32(0), mod.VertColors[i*3+2], 1) * 255)
		vb.verts[i].rgba[3] = 255
	}

	// rare, a full rebuild keeps the buffer static
	newbuf := r.GPU_CreateStaticVertexBuffer(vb.verts)
	if newbuf != nil {
		r.GPU_ReleaseBuffer(vb.buf)
		vb.buf = newbuf
	}

	mod.ColorsDirty = false
}

func (r *Renderer) R_DrawFlat(mod *model.Model) {
	var firstindex uint32

	if r_drawflat_enable.Float() == 0 {
		return
	}

	if r.current_vb == nil {
		return
	}

	runcount := uint32(0)
	runfirst := uint32(0)
	runpage := -1

	for s := r.drawflatchain; s != nil; s = s.ChainNext {
		if s.Polys == nil {
			continue
		}

		if runcount != 0 && s.LightmapNum != runpage {
			r.Scene_AddBatch(SCENE_PIPE_WORLD, r.GPU_Texture_White(), r.lightmap_pages[runpage],
				r.current_vb.buf, runfirst, runcount, r.current_mvp)
			runcount = 0
		}

		n := r.Fan_AllocIndices(uint32(s.Polys.FirstIndex), s.Polys.NumVerts, &firstindex)
		if n != 0 {
			if runcount == 0 {
				runfirst = firstindex
				runpage = s.LightmapNum
			}
			runcount += n
		}
	}

	if runcount != 0 {
		r.Scene_AddBatch(SCENE_PIPE_WORLD, r.GPU_Texture_White(), r.lightmap_pages[runpage],
			r.current_vb.buf, runfirst, runcount, r.current_mvp)
	}
}

// draws transparent textures for HL world and nonworld models
func (r *Renderer) R_DrawAlphaChain() {
	var firstindex uint32

	if r.alphachain == nil {
		return
	}

	// back to front, one batch per surface preserves the order
	for s := r.alphachain; s != nil; s = s.ChainNext {
		t := s.TexInfo.Texture
		r.R_RenderDynamicLightmaps(s)

		if s.Polys == nil || r.current_vb == nil {
			continue
		}
		n := r.Fan_AllocIndices(uint32(s.Polys.FirstIndex), s.Polys.NumVerts, &firstindex)
		if n != 0 {
			r.Scene_AddBatch(SCENE_PIPE_WORLD_ALPHATEST, t.Tex, r.lightmap_pages[s.LightmapNum],
				r.current_vb.buf, firstindex, n, r.current_mvp)
		}
	}

	r.alphachain = nil
}

// ---- water ----

// Emits a water batch from the pre-built fastpoly range, shader does the warp
func (r *Renderer) EmitWaterPolys(mod *model.Model, fa *model.Surface) {
	var firstindex uint32

	if r_fastturb.Float() != 0 {
		c := fa.TexInfo.Texture.Color
		r.EmitFastPolyColoured(fa, []byte{byte(c), byte(c >> 8), byte(c >> 16), byte(c >> 24)})
		return
	}

	vb := r.World_FindVB(mod)
	if vb == nil || fa.FastPolys == nil {
		return
	}

	n := r.Fan_AllocIndices(fa.FastPolyFirstIndex, fa.NumEdges, &firstindex)
	if n == 0 {
		return
	}

	b := r.Scene_AddBatch(SCENE_PIPE_WATER, fa.TexInfo.Texture.Tex, nil, vb.buf, firstindex, n, r.current_mvp)
	if b != nil {
		b.params[0] = float32(r.r_scene.Time * (20.0 / 64.0))
	}
}

func (r *Renderer) R_DrawWaterSurfaces() {
	if r.waterchain == nil {
		return
	}

	// always opaque, r_wateralpha is not honoured by the SDL_GPU path
	r.current_mvp = r.r_viewproj[:]
	for s := r.waterchain; s != nil; s = s.ChainNext {
		r.EmitWaterPolys(r.r_worldmodel, s)
	}

	r.waterchain = nil
	r.waterchain_tail = &r.waterchain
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
func SubdividePolygon(warpface *model.Surface, numverts int, verts []float32) {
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

	poly := &model.WarpPoly{NumVerts: numverts, Verts: make([][model.WarpVertexSize]float32, numverts)}
	poly.Next = warpface.WarpPolys
	warpface.WarpPolys = poly
	for i := 0; i < numverts; i++ {
		v := qmath.Vec3{verts[i*3+0], verts[i*3+1], verts[i*3+2]}
		poly.Verts[i][0] = v[0]
		poly.Verts[i][1] = v[1]
		poly.Verts[i][2] = v[2]
		s := qmath.Dot(&v, (*qmath.Vec3)(warpface.TexInfo.Vecs[0][:]))
		t := qmath.Dot(&v, (*qmath.Vec3)(warpface.TexInfo.Vecs[1][:]))
		poly.Verts[i][3] = s
		poly.Verts[i][4] = t
	}
}

// Breaks a polygon up along axial 64 unit boundaries so that turbulent and sky warps can be done reasonably.
func R_SubdivideSurface(mod *model.Model, fa *model.Surface) {
	var verts [64 * 3]float32

	// Build simple verts for fastturb/fastsky
	fa.FastPolys = make([]float32, fa.NumEdges*3)
	fa.ShaderTexCoords = make([]float32, fa.NumEdges*2)

	// convert edges back to a normal polygon
	for i := 0; i < fa.NumEdges && i < 64; i++ {
		lindex := mod.SurfEdges[fa.FirstEdge+i]

		var vec qmath.Vec3
		if lindex > 0 {
			vec = mod.Vertexes[mod.Edges[lindex].V[0]].Position
		} else {
			vec = mod.Vertexes[mod.Edges[-lindex].V[1]].Position
		}
		verts[i*3+0] = vec[0]
		verts[i*3+1] = vec[1]
		verts[i*3+2] = vec[2]

		fa.FastPolys[i*3+0] = vec[0]
		fa.FastPolys[i*3+1] = vec[1]
		fa.FastPolys[i*3+2] = vec[2]

		s := qmath.Dot(&vec, (*qmath.Vec3)(fa.TexInfo.Vecs[0][:]))
		t := qmath.Dot(&vec, (*qmath.Vec3)(fa.TexInfo.Vecs[1][:]))

		fa.ShaderTexCoords[i*2+0] = s / 64
		fa.ShaderTexCoords[i*2+1] = t / 64
	}

	SubdividePolygon(fa, fa.NumEdges, verts[:])
}

// ---- sky ----

var skybox_ext = [6]string{"rt", "bk", "lf", "ft", "up", "dn"}

func (r *Renderer) R_SetSky(skyname string) int {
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
	if r.skyboxtextures == 0 {
		r.skyboxtextures = r.texture_extension_number
		r.texture_extension_number += 6
	}

	for i := 0; i < 6; i++ {
		r.R_Bind(r.skyboxtextures + i)
		r.R_Upload32(data[i], int(imagewidth), int(imageheight), TEX_NOCOMPRESS)
		r.GPU_Texture_SetPrefs(r.skyboxtextures+i, GPU_TEXPREF_LINEAR|GPU_TEXPREF_CLAMP)
	}

	r.r_skyboxloaded = true

	return 0
}

func (r *Renderer) R_SkyNameChanged(skyname string) {
	if !r.sky_initialised {
		return
	}

	if skyname == "" {
		r.r_skyboxloaded = false
		return
	}

	r.R_SetSky(skyname)
}

func (r *Renderer) OnChange_r_skyname(v *cvar.Var, skyname string) bool {
	if !r.sky_initialised {
		return false
	}

	if skyname == "" {
		r.r_skyboxloaded = false
		return false
	}

	return r.R_SetSky(skyname) != 0
}

var r_skyname = cvar.Var{Name: "r_skyname", Default: "purple_chaos"}

func (r *Renderer) R_LoadSky_f() {
	switch qtext.Argc() {
	case 1:
		if r.r_skyboxloaded {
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
func (r *Renderer) R_InitSky(texturedata []byte) {
	var trans [128 * 128]uint32

	src := texturedata

	if r.solidskytexture == 0 {
		r.solidskytexture = r.texture_extension_number
		r.texture_extension_number++
	}
	if r.alphaskytexture == 0 {
		r.alphaskytexture = r.texture_extension_number
		r.texture_extension_number++
	}

	// make an average value for the back to avoid a fringe on the top level
	red, green, blue := 0, 0, 0
	for i := 0; i < 128; i++ {
		for j := 0; j < 128; j++ {
			p := int(src[i*256+j+128])
			rgba := r.d_8to24table[p]
			trans[(i*128)+j] = rgba
			red += int(rgba & 0xff)
			green += int((rgba >> 8) & 0xff)
			blue += int((rgba >> 16) & 0xff)
		}
	}

	transpix := uint32(red/(128*128)) | uint32(green/(128*128))<<8 | uint32(blue/(128*128))<<16

	transBytes := unsafe.Slice((*byte)(unsafe.Pointer(&trans[0])), 128*128*4)
	tex := r.GPU_CreateTextureRGBA(transBytes, 128, 128, 0)
	r.GPU_Texture_Set(r.solidskytexture, tex, 128, 128, GPU_TEXPREF_LINEAR)

	for i := 0; i < 128; i++ {
		for j := 0; j < 128; j++ {
			p := int(src[i*256+j])
			if p != 0 {
				trans[(i*128)+j] = r.d_8to24table[p]
			} else {
				trans[(i*128)+j] = transpix
			}
		}
	}

	tex = r.GPU_CreateTextureRGBA(transBytes, 128, 128, 0)
	r.GPU_Texture_Set(r.alphaskytexture, tex, 128, 128, GPU_TEXPREF_LINEAR)

	r.sky_initialised = true

	r.R_SkyNameChanged(r_skyname.String())
}

func (r *Renderer) R_DrawSkyChain() {
	var firstindex uint32

	if r.skychain == nil {
		return
	}

	if r_fastsky.Float() != 0 || r.r_worldmodel.BSPVersion == model.BSPVersionHL {
		col := r.StringToRGB(r_skycolor.String())
		for fa := r.skychain; fa != nil; fa = fa.ChainNext {
			r.EmitFastPolyColoured(fa, col[:])
		}
	} else if r.current_vb != nil {
		speedscale := float32(r.r_scene.Time * 8)
		speedscale -= float32(int(speedscale) &^ 127)
		speedscale2 := float32(r.r_scene.Time * 16)
		speedscale2 -= float32(int(speedscale2) &^ 127)

		alphatex := r.GPU_Texture_Lookup(r.alphaskytexture, nil)

		for fa := r.skychain; fa != nil; fa = fa.ChainNext {
			if fa.FastPolys == nil {
				continue
			}
			n := r.Fan_AllocIndices(fa.FastPolyFirstIndex, fa.NumEdges, &firstindex)
			if n == 0 {
				continue
			}
			b := r.Scene_AddBatch(SCENE_PIPE_SKY, r.solidskytexture, alphatex, r.current_vb.buf, firstindex, n, r.current_mvp)
			if b != nil {
				b.params[0] = r.r_origin[0]
				b.params[1] = r.r_origin[1]
				b.params[2] = r.r_origin[2]
				b.params[3] = speedscale
				b.params[4] = speedscale2
			}
		}
	}

	r.skychain = nil
	r.skychain_tail = &r.skychain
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

func (r *Renderer) DrawSkyPolygon(nump int, vecs []float32) {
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

		if s < r.skymins[0][axis] {
			r.skymins[0][axis] = s
		}
		if t < r.skymins[1][axis] {
			r.skymins[1][axis] = t
		}
		if s > r.skymaxs[0][axis] {
			r.skymaxs[0][axis] = s
		}
		if t > r.skymaxs[1][axis] {
			r.skymaxs[1][axis] = t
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

const ON_EPSILON = 0.1 // point on plane side epsilon

// vecs is a flat xyz list with room for one wrap-around vertex past nump
func (r *Renderer) ClipSkyPolygon(nump int, vecs []float32, stage int) {
	var newc [2]int
	var i int

	if nump > MAX_CLIP_VERTS-2 {
		sys.Fatalf("ClipSkyPolygon: nump > MAX_CLIP_VERTS - 2")
	}

	if stage == 6 {
		// fully clipped, so draw it
		r.DrawSkyPolygon(nump, vecs)
		return
	}

	scratch := &r.sky_clip_scratch[stage]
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
		r.ClipSkyPolygon(nump, vecs, stage+1)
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
	r.ClipSkyPolygon(newc[0], newv[0][:], stage+1)
	r.ClipSkyPolygon(newc[1], newv[1][:], stage+1)
}

func (r *Renderer) R_AddSkyBoxSurface(fa *model.Surface) {
	var verts [MAX_CLIP_VERTS * 3]float32

	// calculate vertex values for sky box
	for p := fa.WarpPolys; p != nil; p = p.Next {
		for i := 0; i < p.NumVerts; i++ {
			verts[i*3+0] = p.Verts[i][0] - r.r_origin[0]
			verts[i*3+1] = p.Verts[i][1] - r.r_origin[1]
			verts[i*3+2] = p.Verts[i][2] - r.r_origin[2]
		}
		r.ClipSkyPolygon(p.NumVerts, verts[:], 0)
	}
}

func (r *Renderer) R_ClearSkyBox() {
	for i := 0; i < 6; i++ {
		r.skymins[0][i], r.skymins[1][i] = 9999, 9999
		r.skymaxs[0][i], r.skymaxs[1][i] = -9999, -9999
	}
}

func (r *Renderer) MakeSkyVec(s, t float32, axis int, out *scene_vert_t) {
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
		v[j] += r.r_origin[j]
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

func (r *Renderer) R_DrawSkyBox() {
	var firstvert, firstindex uint32

	if r.skychain == nil {
		return
	}

	r.R_ClearSkyBox()
	for fa := r.skychain; fa != nil; fa = fa.ChainNext {
		r.R_AddSkyBoxSurface(fa)
	}

	for i := 0; i < 6; i++ {
		if r.skymins[0][i] >= r.skymaxs[0][i] || r.skymins[1][i] >= r.skymaxs[1][i] {
			continue
		}

		v := r.Scene_AllocVerts(4, &firstvert)
		if v == nil {
			break
		}
		idx := r.Scene_AllocIndices(6, &firstindex)
		if idx == nil {
			break
		}

		r.MakeSkyVec(r.skymins[0][i], r.skymins[1][i], i, &v[0])
		r.MakeSkyVec(r.skymins[0][i], r.skymaxs[1][i], i, &v[1])
		r.MakeSkyVec(r.skymaxs[0][i], r.skymaxs[1][i], i, &v[2])
		r.MakeSkyVec(r.skymaxs[0][i], r.skymins[1][i], i, &v[3])

		idx[0] = firstvert
		idx[1] = firstvert + 1
		idx[2] = firstvert + 2
		idx[3] = firstvert
		idx[4] = firstvert + 2
		idx[5] = firstvert + 3

		r.Scene_AddBatch(SCENE_PIPE_TEX, r.skyboxtextures+skytexorder[i], nil, r.GPU_GetDynamicSceneVB(), firstindex, 6, r.current_mvp)
	}

	// z fill so world geometry occludes the sky quads
	if r.current_vb != nil {
		for fa := r.skychain; fa != nil; fa = fa.ChainNext {
			if fa.FastPolys == nil {
				continue
			}
			n := r.Fan_AllocIndices(fa.FastPolyFirstIndex, fa.NumEdges, &firstindex)
			if n != 0 {
				r.Scene_AddBatch(SCENE_PIPE_DEPTHFILL, r.GPU_Texture_White(), nil, r.current_vb.buf, firstindex, n, r.current_mvp)
			}
		}
	}

	r.skychain = nil
	r.skychain_tail = &r.skychain
}

// ---- brush models and world ----

func (r *Renderer) R_DrawBrushModel(e *entity_t) {
	var mins, maxs qmath.Vec3
	var rotated bool
	var entmatrix [16]float32

	r.currententity = e
	r.currenttexture = -1

	clmodel := e.model

	if e.angles[0] != 0 || e.angles[1] != 0 || e.angles[2] != 0 {
		rotated = true
		if r.R_CullSphere(e.origin, clmodel.Radius) {
			return
		}
	} else {
		rotated = false
		mins = qmath.Add(e.origin, clmodel.Mins)
		maxs = qmath.Add(e.origin, clmodel.Maxs)
		if r.R_CullBox(mins, maxs) {
			return
		}
	}

	r.modelorg = qmath.Sub(r.r_scene.View.vieworg, e.origin)
	if rotated {
		var forward, right, up qmath.Vec3

		temp := r.modelorg
		qmath.AngleVectors(e.angles, &forward, &right, &up)
		r.modelorg[0] = qmath.Dot(&temp, &forward)
		r.modelorg[1] = -qmath.Dot(&temp, &right)
		r.modelorg[2] = qmath.Dot(&temp, &up)
	}

	// calculate dynamic lighting for bmodel if it's not an instanced model
	if clmodel.FirstModelSurface != 0 {
		for li := uint(0); li < MAX_DLIGHTS/32; li++ {
			if r.r_scene.ActiveLights[li] != 0 {
				for lj := uint(0); lj < 32; lj++ {
					if (r.r_scene.ActiveLights[li]&(1<<lj)) != 0 && li*32+lj < MAX_DLIGHTS {
						k := int(li*32 + lj)
						// C shifts a 32-bit int by k, x86 masks the count to 5 bits
						if gl_flashblend.Float() == 0 || (r.r_scene.Lights[k].bubble != 0 && gl_flashblend.Float() != 2) {
							r.R_MarkLights(clmodel, &r.r_scene.Lights[k], 1<<(k&31), uint32(clmodel.Hulls[0].FirstClipNode))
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
	Mat4_Multiply(r.r_viewproj[:], entmatrix[:], r.brush_mvp[:])
	r.current_mvp = r.brush_mvp[:]
	r.current_vb = r.World_FindVB(clmodel)

	r.R_ClearTextureChains(clmodel)

	for i := 0; i < clmodel.NumModelSurfaces; i++ {
		psurf := &clmodel.Surfaces[clmodel.FirstModelSurface+i]

		// find which side of the node we are on
		pplane := psurf.Plane
		dot := pplane.Diff(&r.modelorg)

		flags := clmodel.SurfFlags[clmodel.FirstModelSurface+i]

		// draw the water surfaces now, and setup sky/normal chains
		if (flags&model.SurfPlaneBack != 0 && float64(dot) < -BACKFACE_EPSILON) ||
			(flags&model.SurfPlaneBack == 0 && float64(dot) > BACKFACE_EPSILON) {
			if flags&model.SurfDrawSky != 0 {
				chainSurfB2F(psurf, &r.skychain)
			} else if flags&model.SurfDrawTurb != 0 {
				r.EmitWaterPolys(clmodel, psurf)
			} else if flags&model.SurfDrawAlpha != 0 {
				chainSurfB2F(psurf, &r.alphachain)
			} else if r_drawflat_enable.Float() == 1 && psurf.IsDrawFlat != 0 {
				chainSurfB2F(psurf, &r.drawflatchain)
			} else {
				underwater := 0
				if flags&model.SurfUnderwater != 0 {
					underwater = 1
				}
				chainSurfB2F(psurf, &psurf.TexInfo.Texture.Chain[underwater])
			}
		}
	}

	// draw the textures chains for the model
	r.R_RenderAllDynamicLightmaps(clmodel)
	r.R_UpdateFlatColours(clmodel)
	r.DrawTextureChains(clmodel)
	r.R_DrawFlat(clmodel)
	r.R_DrawSkyChain()
	r.R_DrawAlphaChain()

	r.current_mvp = r.r_viewproj[:]
	if r.r_worldmodel != nil {
		r.current_vb = r.World_FindVB(r.r_worldmodel)
	} else {
		r.current_vb = nil
	}
}

func (r *Renderer) R_RecursiveWorldNode(mod *model.Model, nodenum uint32, clipflags int) {
	var pleaf *model.Leaf
	var node *model.Node
	var visframe int
	var minmaxs *[6]float32

	if nodenum >= uint32(mod.NumNodes) {
		leafnum := nodenum - uint32(mod.NumNodes)
		if mod.LeafSolid[leafnum/32]&(1<<(leafnum%32)) != 0 {
			return // solid
		}
		pleaf = &mod.Leafs[leafnum]
		visframe = pleaf.VisFrame
		minmaxs = &pleaf.MinMaxs
	} else {
		node = &mod.Nodes[nodenum]
		visframe = node.VisFrame
		minmaxs = &node.MinMaxs
	}

	if visframe != r.r_visframecount {
		return
	}

	if clipflags != 0 {
		for c := 0; c < 4; c++ {
			if clipflags&(1<<c) == 0 {
				continue // don't need to clip against it
			}

			clipped := r.frustum[c].BoxSide(qmath.Vec3{minmaxs[0], minmaxs[1], minmaxs[2]}, qmath.Vec3{minmaxs[3], minmaxs[4], minmaxs[5]})
			if clipped == 2 {
				return
			} else if clipped == 1 {
				clipflags &^= 1 << c // node is entirely on screen
			}
		}
	}

	// if a leaf node, draw stuff
	if pleaf != nil {
		mark := pleaf.FirstMarkSurface
		c := pleaf.NumMarkSurfaces

		if c != 0 {
			for {
				surfnum := mod.MarkSurfaces[mark]
				r.r_worldmodel.SurfVisible[surfnum/32] |= 1 << (surfnum % 32)
				mark++
				c--
				if c == 0 {
					break
				}
			}
		}

		// deal with model fragments in this leaf
		if ef := r.r_leafefrags[nodenum-uint32(mod.NumNodes)]; ef != nil {
			r.R_StoreEfrags(ef)
		}
	} else {
		// node is just a decision point, so go down the apropriate sides
		// find which side of the node we are on
		plane := &mod.Planes[node.PlaneNum]
		dot := plane.Diff(&r.modelorg)
		side := 0
		if dot < 0 {
			side = 1
		}

		// recurse down the children, front side first
		r.R_RecursiveWorldNode(mod, node.Children[side], clipflags)

		// draw stuff
		c := int(node.NumSurfaces)

		if c != 0 {
			surfnum := node.FirstSurface

			if float64(dot) < -BACKFACE_EPSILON {
				side = model.SurfPlaneBack
			} else if float64(dot) > BACKFACE_EPSILON {
				side = 0
			}

			for ; c != 0; c, surfnum = c-1, surfnum+1 {
				surf := &r.r_worldmodel.Surfaces[surfnum]

				if r.r_worldmodel.SurfVisible[surfnum/32]&(1<<(surfnum%32)) == 0 {
					continue
				}

				flags := r.r_worldmodel.SurfFlags[surfnum]

				if (dot < 0) != (flags&model.SurfPlaneBack != 0) {
					continue // wrong side
				}

				// add surf to the right chain
				if flags&model.SurfDrawSky != 0 {
					chainSurfF2B(surf, &r.skychain_tail)
				} else if flags&model.SurfDrawTurb != 0 {
					chainSurfF2B(surf, &r.waterchain_tail)
				} else if flags&model.SurfDrawAlpha != 0 {
					chainSurfB2F(surf, &r.alphachain)
				} else if r_drawflat_enable.Float() == 1 && surf.IsDrawFlat != 0 {
					chainSurfF2B(surf, &r.drawflatchain_tail)
				} else {
					underwater := 0
					if flags&model.SurfUnderwater != 0 {
						underwater = 1
					}
					chainSurfF2B(surf, &surf.TexInfo.Texture.ChainTail[underwater])
				}
			}
		}

		// recurse down the back side
		r.R_RecursiveWorldNode(mod, node.Children[qmath.Btoi(side == 0)], clipflags)
	}
}

func (r *Renderer) R_DrawWorld() {
	r.r_worldent = entity_t{}
	r.r_worldent.model = r.r_worldmodel

	r.R_ClearTextureChains(r.r_worldmodel)

	r.modelorg = r.r_scene.View.vieworg

	r.currententity = &r.r_worldent
	r.currenttexture = -1
	r.current_mvp = r.r_viewproj[:]
	r.current_vb = r.World_FindVB(r.r_worldmodel)

	// set up texture chains for the world
	for i := range r.r_worldmodel.SurfVisible {
		r.r_worldmodel.SurfVisible[i] = 0
	}

	r.R_RecursiveWorldNode(r.r_worldmodel, 0, 15)

	// a batch keeps the buffer it was recorded with, so the flat colours
	// swap the buffer before the sky records the first ones
	r.R_UpdateFlatColours(r.r_worldmodel)

	// draw the world sky
	if r.r_skyboxloaded {
		r.R_DrawSkyBox()
	} else {
		r.R_DrawSkyChain()
	}

	r.R_DrawEntitiesOnList(r.r_scene.FirstPass)

	// draw the world
	r.R_RenderAllDynamicLightmaps(r.r_worldmodel)
	r.DrawTextureChains(r.r_worldmodel)
	r.R_DrawFlat(r.r_worldmodel)

	// draw the world alpha textures
	r.R_DrawAlphaChain()
}

func (r *Renderer) R_MarkLeaves() {
	var solid [model.MaxMapLeafs / 8]byte
	var vis []byte

	if r_novis.Float() == 0 && r.r_oldviewleaf == r.r_viewleaf &&
		r.r_oldviewleaf2 == r.r_viewleaf2 { // watervis hack
		return
	}

	r.r_visframecount++
	r.r_oldviewleaf = r.r_viewleaf

	if r_novis.Float() != 0 {
		vis = solid[:]
		for i := 0; i < (r.r_worldmodel.NumLeafs+7)>>3; i++ {
			solid[i] = 0xff
		}
	} else {
		vis = r.r_worldmodel.LeafPVS(r.r_viewleaf)

		if r.r_viewleaf2 != nil {
			// merge visibility data for two leafs
			count := (r.r_worldmodel.NumLeafs + 7) >> 3
			copy(solid[:count], vis)
			src := r.r_worldmodel.LeafPVS(r.r_viewleaf2)
			for i := 0; i < count; i++ {
				solid[i] |= src[i]
			}
			vis = solid[:]
		}
	}

	for i := 0; i < r.r_worldmodel.NumLeafs; i++ {
		if vis[i>>3]&(1<<(i&7)) != 0 {
			// a leaf first, then its parent nodes up to the root
			leaf := &r.r_worldmodel.Leafs[i+1]
			if leaf.VisFrame == r.r_visframecount {
				continue
			}
			leaf.VisFrame = r.r_visframecount
			if leaf.ParentNum == 0xffffffff {
				continue
			}
			nodenum := leaf.ParentNum
			for {
				node := &r.r_worldmodel.Nodes[nodenum]
				if node.VisFrame == r.r_visframecount {
					break
				}
				node.VisFrame = r.r_visframecount
				if node.ParentNum == 0xffffffff {
					break
				}
				nodenum = node.ParentNum
			}
		}
	}
}

// ---- load-time lightmap and geometry building ----

// returns a texture number and the position inside it
func (r *Renderer) AllocBlock(w, h int, x, y *int) int {
	if w < 1 || w > BLOCK_WIDTH || h < 1 || h > BLOCK_HEIGHT {
		sys.Fatalf("AllocBlock: Bad dimensions")
	}

	for texnum := 0; texnum < MAX_LIGHTMAPS; texnum++ {
		best := BLOCK_HEIGHT + 1

		for i := 0; i < BLOCK_WIDTH-w; i++ {
			best2 := 0

			var j int
			for j = i; j < i+w; j++ {
				if r.allocated[texnum][j] >= best {
					i = j
					break
				}
				if r.allocated[texnum][j] > best2 {
					best2 = r.allocated[texnum][j]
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
			r.allocated[texnum][*x+i] = best + h
		}

		return texnum
	}

	sys.Fatalf("AllocBlock: full")
	return 0
}

func BuildSurfaceDisplayList(mod *model.Model, fa *model.Surface) {
	// reconstruct the polygon
	lnumverts := fa.NumEdges

	// draw texture
	poly := &model.Poly{NumVerts: lnumverts, Verts: make([][model.VertexSize]float32, lnumverts)}
	fa.Polys = poly

	for i := 0; i < lnumverts; i++ {
		lindex := mod.SurfEdges[fa.FirstEdge+i]

		var vec qmath.Vec3
		if lindex > 0 {
			vec = mod.Vertexes[mod.Edges[lindex].V[0]].Position
		} else {
			vec = mod.Vertexes[mod.Edges[-lindex].V[1]].Position
		}
		s := qmath.Dot(&vec, (*qmath.Vec3)(fa.TexInfo.Vecs[0][:])) + fa.TexInfo.Vecs[0][3]
		s /= float32(fa.TexInfo.Texture.Width)

		t := qmath.Dot(&vec, (*qmath.Vec3)(fa.TexInfo.Vecs[1][:])) + fa.TexInfo.Vecs[1][3]
		t /= float32(fa.TexInfo.Texture.Height)

		poly.Verts[i][0] = vec[0]
		poly.Verts[i][1] = vec[1]
		poly.Verts[i][2] = vec[2]
		poly.Verts[i][3] = s
		poly.Verts[i][4] = t

		// lightmap texture coordinates
		s = qmath.Dot(&vec, (*qmath.Vec3)(fa.TexInfo.Vecs[0][:])) + fa.TexInfo.Vecs[0][3]
		s -= float32(fa.TextureMins[0])
		s += float32(fa.LightS * 16)
		s += 8
		s /= BLOCK_WIDTH * 16

		t = qmath.Dot(&vec, (*qmath.Vec3)(fa.TexInfo.Vecs[1][:])) + fa.TexInfo.Vecs[1][3]
		t -= float32(fa.TextureMins[1])
		t += float32(fa.LightT * 16)
		t += 8
		t /= BLOCK_HEIGHT * 16

		poly.Verts[i][5] = s
		poly.Verts[i][6] = t

		// detail texture coordinates
		s = qmath.Dot(&vec, (*qmath.Vec3)(fa.TexInfo.Vecs[0][:])) + fa.TexInfo.Vecs[0][3]
		s /= 128
		t = qmath.Dot(&vec, (*qmath.Vec3)(fa.TexInfo.Vecs[1][:])) + fa.TexInfo.Vecs[1][3]
		t /= 128
		poly.Verts[i][7] = s
		poly.Verts[i][8] = t
	}
}

func (r *Renderer) R_CreateSurfaceLightmap(surf *model.Surface) {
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

	surf.LightmapNum = r.AllocBlock(smax, tmax, &surf.LightS, &surf.LightT)
	base := surf.LightmapNum * BLOCK_WIDTH * BLOCK_HEIGHT * 4
	base += (surf.LightT*BLOCK_WIDTH + surf.LightS) * 4
	r.R_BuildLightMap(surf, r.lightmaps[base:], BLOCK_WIDTH*4, 0)
}

// one interleaved static buffer per model: lit poly verts first, then turb/sky fastpoly verts
func (r *Renderer) World_BuildModelBuffer(m *model.Model) {
	litverts := uint32(0)
	warpverts := uint32(0)
	for i := 0; i < m.NumSurfaces; i++ {
		if m.Surfaces[i].Polys != nil {
			litverts += uint32(m.Surfaces[i].Polys.NumVerts)
		}
		if m.Surfaces[i].FastPolys != nil {
			warpverts += uint32(m.Surfaces[i].NumEdges)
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
	if r.num_worldvbs >= protocol.MaxModels {
		return
	}

	verts := make([]scene_vert_t, total)

	m.NumVerts = litverts
	if litverts != 0 {
		// cl_main.c drawflat writes vertcolours through the surfaces
		m.VertCoords = make([]float32, 3*litverts)
		m.VertColors = make([]float32, 3*litverts)
	}

	vert := uint32(0)
	for i := 0; i < m.NumSurfaces; i++ {
		poly := m.Surfaces[i].Polys
		if poly == nil {
			continue
		}
		poly.FirstIndex = int(vert)
		for j := 0; j < poly.NumVerts; j++ {
			v := &verts[vert]
			v.pos[0] = poly.Verts[j][0]
			v.pos[1] = poly.Verts[j][1]
			v.pos[2] = poly.Verts[j][2]
			v.st[0] = poly.Verts[j][3]
			v.st[1] = poly.Verts[j][4]
			v.lm[0] = poly.Verts[j][5]
			v.lm[1] = poly.Verts[j][6]
			v.rgba[0], v.rgba[1], v.rgba[2], v.rgba[3] = 255, 255, 255, 255
			if m.VertCoords != nil {
				m.VertCoords[3*vert+0] = v.pos[0]
				m.VertCoords[3*vert+1] = v.pos[1]
				m.VertCoords[3*vert+2] = v.pos[2]
			}
			if m.VertColors != nil {
				m.VertColors[3*vert+0] = 1
				m.VertColors[3*vert+1] = 1
				m.VertColors[3*vert+2] = 1
			}
			vert++
		}
	}

	for i := 0; i < m.NumSurfaces; i++ {
		surf := &m.Surfaces[i]
		if surf.FastPolys == nil {
			continue
		}
		surf.FastPolyFirstIndex = vert
		for j := 0; j < surf.NumEdges; j++ {
			v := &verts[vert]
			v.pos[0] = surf.FastPolys[j*3+0]
			v.pos[1] = surf.FastPolys[j*3+1]
			v.pos[2] = surf.FastPolys[j*3+2]
			v.st[0] = surf.ShaderTexCoords[j*2+0]
			v.st[1] = surf.ShaderTexCoords[j*2+1]
			v.lm[0], v.lm[1] = 0, 0
			v.rgba[0], v.rgba[1], v.rgba[2], v.rgba[3] = 255, 255, 255, 255
			vert++
		}
	}

	// without a display the batches are still recorded against the CPU copy
	buf := r.GPU_CreateStaticVertexBuffer(verts)
	if buf == nil && !r.vid_nodisplay {
		return
	}

	vb := &r.worldvbs[r.num_worldvbs]
	r.num_worldvbs++
	vb.surfaces = surfacesKey(m)
	vb.buf = buf
	vb.verts = verts
	vb.numverts = total
	vb.litverts = litverts
}

// Builds the lightmap data and vertex buffers for all brush models
func (r *Renderer) R_BuildLightmaps(models []*model.Model) {
	r.allocated = [MAX_LIGHTMAPS][BLOCK_WIDTH]int{}

	r.r_framecount = 1 // no dlightcache

	r.World_Shutdown()

	for j := 1; j < len(models); j++ {
		m := models[j]
		if m == nil {
			break
		}
		if strings.Contains(m.Name, "*") {
			continue // inline submodels share the parent's buffer
		}
		if m.Type != model.TypeBrush {
			continue
		}
		for i := 0; i < m.NumSurfaces; i++ {
			if m.SurfFlags[i]&(model.SurfDrawTurb|model.SurfDrawSky) != 0 {
				continue
			}
			if m.Surfaces[i].TexInfo.Flags&model.TexSpecial != 0 {
				continue
			}
			r.R_CreateSurfaceLightmap(&m.Surfaces[i])
			BuildSurfaceDisplayList(m, &m.Surfaces[i])
		}
		r.World_BuildModelBuffer(m)
	}

	// create pages for the used slots, first upload sends whole pages
	for i := 0; i < MAX_LIGHTMAPS; i++ {
		if r.allocated[i][0] == 0 {
			break // no more used
		}
		r.lightmap_pages[i] = r.GPU_CreateDynamicTexture(BLOCK_WIDTH, BLOCK_HEIGHT)
		r.lightmap_modified[i] = true
		r.lightmap_rectchange[i].l = 0
		r.lightmap_rectchange[i].t = 0
		r.lightmap_rectchange[i].w = BLOCK_WIDTH
		r.lightmap_rectchange[i].h = BLOCK_HEIGHT
	}

	r.GPU_SetSceneUploader(r.World_UploadLightmaps)
}
