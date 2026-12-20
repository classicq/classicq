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

package render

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
	blockWidth      = 128
	blockHeight     = 128
	maxLightmapSize = 32 * 32
	maxLightmaps    = 512

	backfaceEpsilon = 0.01
)

type dirtyRect struct {
	l, t, w, h byte
}

// CHAIN_SURF_F2B and CHAIN_SURF_B2F from the C source
func chainSurfF2B(surf *model.Surface, chainTail ***model.Surface) {
	**chainTail = surf
	*chainTail = &surf.ChainNext
	surf.ChainNext = nil
}

func chainSurfB2F(surf *model.Surface, chain **model.Surface) {
	surf.ChainNext = *chain
	*chain = surf
}

// ---- per-model static vertex buffers ----

type worldVB struct {
	surfaces *model.Surface // key, shared with inline '*' submodels
	buf      *sdl.GPUBuffer
	verts    []vertex // CPU copy kept for drawflat colour rebuilds
	numVerts uint32
	litVerts uint32
}

func surfacesKey(mod *model.Model) *model.Surface {
	if len(mod.Surfaces) == 0 {
		return nil
	}
	return &mod.Surfaces[0]
}

func (r *Renderer) findWorldVB(mod *model.Model) *worldVB {
	key := surfacesKey(mod)
	for i := 0; i < r.numWorldVBs; i++ {
		if r.worldVBs[i].surfaces == key {
			return &r.worldVBs[i]
		}
	}
	return nil
}

// drops all world GPU objects; also runs on vid_restart while the old device is alive
func (r *Renderer) shutdownWorld() {
	for i := 0; i < r.numWorldVBs; i++ {
		r.releaseBuffer(r.worldVBs[i].buf)
	}
	r.worldVBs = [protocol.MaxModels]worldVB{}
	r.numWorldVBs = 0
	r.currentVB = nil

	for i := 0; i < maxLightmaps; i++ {
		if r.lightmapPages[i] != nil {
			r.releaseTexture(r.lightmapPages[i])
			r.lightmapPages[i] = nil
		}
		r.lightmapModified[i] = false
	}
}

// triangle fan over a contiguous vertex range, returns index count
func (r *Renderer) allocFanIndices(firstvert uint32, numverts int, firstindex *uint32) uint32 {
	if numverts < 3 {
		return 0
	}
	n := uint32(numverts-2) * 3
	idx := r.allocIndices(n, firstindex)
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
func (r *Renderer) emitFastPolyColoured(fa *model.Surface, rgb []byte) {
	var firstvert, firstindex uint32

	if fa.FastPolys == nil || fa.NumEdges < 3 {
		return
	}
	v := r.allocVerts(uint32(fa.NumEdges), &firstvert)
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
	n := r.allocFanIndices(firstvert, fa.NumEdges, &firstindex)
	if n != 0 {
		r.addBatch(pipeTex, r.whiteTexture(), nil, r.dynamicVertexBuffer(), firstindex, n, r.currentMVP)
	}
}

// ---- dynamic lights ----

type lightInfo struct {
	local    [2]int
	rad      int
	minLight int // rad - minlight
	kind     int
}

func (r *Renderer) buildLightList(surf *model.Surface) int {
	var impact qmath.Vec3
	var local [2]int
	var tdmin, sdmin, distmin int

	numdlights := 0

	smax := (int(surf.Extents[0]) >> 4) + 1
	tmax := (int(surf.Extents[1]) >> 4) + 1
	tex := surf.TexInfo

	dlightbits := uint32(surf.DlightBits)
	lights := &r.scene.Lights

	for lnum := 0; lnum < MaxLights && dlightbits != 0; lnum++ {
		if dlightbits&(uint32(1)<<uint(lnum)) == 0 {
			continue // not lit by this light
		}

		dlightbits &^= uint32(1) << uint(lnum)

		dist := surf.Plane.Diff(&lights[lnum].Origin)
		irad := int((float64(lights[lnum].Radius) - math.Abs(float64(dist))) * 256)
		iminlight := int(lights[lnum].MinLight * 256)
		if irad < iminlight {
			continue
		}

		iminlight = irad - iminlight

		for i := 0; i < 3; i++ {
			impact[i] = lights[lnum].Origin[i] - surf.Plane.Normal[i]*dist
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
			light := &r.lightList[numdlights]
			light.minLight = iminlight
			light.rad = irad
			light.local[0] = local[0]
			light.local[1] = local[1]
			light.kind = lights[lnum].Type
			numdlights++
		}
	}

	return numdlights
}

var lightColors = [NumLightTypes][3]int{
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

// buildLightList must be called first!
func (r *Renderer) addDynamicLights(surf *model.Surface, numdlights int) {
	var color [3]int
	var idist int

	smax := (int(surf.Extents[0]) >> 4) + 1
	tmax := (int(surf.Extents[1]) >> 4) + 1

	for i := 0; i < numdlights; i++ {
		light := &r.lightList[i]
		if colorLights.Float() != 0 {
			color = lightColors[light.kind]
		} else {
			color = [3]int{128, 128, 128}
		}

		irad := light.rad
		iminlight := light.minLight

		tdSigned := light.local[1]
		dest := 0
		for t := 0; t < tmax; t++ {
			td := tdSigned
			if td < 0 {
				td = -td
			}
			tdSigned -= 16
			sdSigned := light.local[0]

			for s := 0; s < smax; s++ {
				sd := sdSigned
				if sdSigned < 0 {
					sd = -sdSigned
				}
				sdSigned -= 16
				if sd > td {
					idist = (sd << 8) + (td << 7)
				} else {
					idist = (td << 8) + (sd << 7)
				}
				if idist < iminlight {
					tmp := (irad - idist) >> 7
					r.blockLights[dest+0] += uint32(tmp * color[0])
					r.blockLights[dest+1] += uint32(tmp * color[1])
					r.blockLights[dest+2] += uint32(tmp * color[2])
				}
				dest += 3
			}
		}
	}
}

func (r *Renderer) addAllLightmaps(lightmap []byte, surf *model.Surface, blocksize int) {
	// add all the lightmaps
	if lightmap != nil {
		for maps := 0; maps < model.MaxLightmaps && surf.Styles[maps] != 255; maps++ {
			scale := uint32(r.lightStyleValue[surf.Styles[maps]])
			surf.CachedLight[maps] = int(scale) // 8.8 fraction
			for i := 0; i < blocksize; i++ {
				r.blockLights[i] += uint32(lightmap[i]) * scale
			}
			lightmap = lightmap[blocksize:] // skip to next lightmap
		}
	}
}

func (r *Renderer) storeLightmapMode2(stride, smax, tmax int, dest []byte) {
	bl := 0
	d := 0
	for i := 0; i < tmax; i++ {
		for j := smax; j != 0; j-- {
			t := int(r.blockLights[bl+0])
			t = (t >> 8) + (t >> 9)
			if t > 255 {
				t = 255
			}
			dest[d+0] = byte(t)
			t = int(r.blockLights[bl+1])
			t = (t >> 8) + (t >> 9)
			if t > 255 {
				t = 255
			}
			dest[d+1] = byte(t)
			t = int(r.blockLights[bl+2])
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

func (r *Renderer) storeLightmapMode0(stride, smax, tmax int, dest []byte) {
	bl := 0
	d := 0
	for i := 0; i < tmax; i++ {
		for j := smax; j != 0; j-- {
			t := int(r.blockLights[bl+0])
			t = t >> 7
			if t > 255 {
				t = 255
			}
			dest[d+0] = byte(t)
			t = int(r.blockLights[bl+1])
			t = t >> 7
			if t > 255 {
				t = 255
			}
			dest[d+1] = byte(t)
			t = int(r.blockLights[bl+2])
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

func (r *Renderer) storeLightmap(stride, smax, tmax int, dest []byte) {
	if r.mapLightMode == 2 {
		r.storeLightmapMode2(stride, smax, tmax, dest)
	} else {
		r.storeLightmapMode0(stride, smax, tmax, dest)
	}
}

// Combine and scale multiple lightmaps into the 8.8 format in blocklights
func (r *Renderer) buildLightmap(surf *model.Surface, dest []byte, stride int, numdlights int) {
	surf.CachedDlight = numdlights != 0

	smax := (int(surf.Extents[0]) >> 4) + 1
	tmax := (int(surf.Extents[1]) >> 4) + 1
	size := smax * tmax
	stride -= smax * 4
	blocksize := size * 3
	lightmap := surf.Samples

	// set to full bright if no light data
	if r.world.LightData == nil {
		for i := 0; i < blocksize; i++ {
			r.blockLights[i] = 255 << 8
		}
	} else {
		// clear to no light
		for i := 0; i < blocksize; i++ {
			r.blockLights[i] = 0
		}

		r.addAllLightmaps(lightmap, surf, blocksize)

		// add all the dynamic lights
		if numdlights != 0 {
			r.addDynamicLights(surf, numdlights)
		}
	}

	// bound and shift
	r.storeLightmap(stride, smax, tmax, dest)
}

// Returns the proper texture for a given time and base texture
func (r *Renderer) textureAnimation(base *model.Texture) *model.Texture {
	if r.currentEntity.Frame != 0 {
		if base.AltAnims != nil {
			base = base.AltAnims
		}
	}

	if base.AnimTotal == 0 {
		return base
	}

	relative := int(r.scene.Time*10) % base.AnimTotal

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

func (r *Renderer) renderDynamicLightmaps(fa *model.Surface) {
	styleModified := false
	var numdlights int

	r.brushPolys++

	if DynamicLights.Float() == 0 && !fa.CachedDlight {
		return
	}

	// check for lightmap modification
	for maps := 0; maps < model.MaxLightmaps && fa.Styles[maps] != 255; maps++ {
		if r.lightStyleValue[fa.Styles[maps]] != fa.CachedLight[maps] {
			styleModified = true
			break
		}
	}

	if DynamicLights.Float() != 0 {
		if fa.DlightFrame == r.frameCount {
			numdlights = r.buildLightList(fa)
		} else {
			numdlights = 0
		}

		if numdlights == 0 && !fa.CachedDlight && !styleModified {
			return
		}
	} else {
		numdlights = 0
	}

	r.lightmapModified[fa.LightmapNum] = true
	theRect := &r.lightmapRects[fa.LightmapNum]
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
	base := fa.LightmapNum * blockWidth * blockHeight * 4
	base += (fa.LightT*blockWidth + fa.LightS) * 4
	r.buildLightmap(fa, r.lightmaps[base:], blockWidth*4, numdlights)
}

// uploads happen later in uploadLightmaps, only the CPU copy is touched here
func (r *Renderer) renderAllDynamicLightmaps(mod *model.Model) {
	for i := 0; i < mod.NumTextures; i++ {
		if mod.Textures[i] == nil || (mod.Textures[i].Chain[0] == nil && mod.Textures[i].Chain[1] == nil) {
			continue
		}

		for waterline := 0; waterline < 2; waterline++ {
			for s := mod.Textures[i].Chain[waterline]; s != nil; s = s.ChainNext {
				r.renderDynamicLightmaps(s)
			}
		}
	}

	for s := r.flatChain; s != nil; s = s.ChainNext {
		r.renderDynamicLightmaps(s)
	}
}

// copy-pass hook, sends dirty page regions to the GPU
func (r *Renderer) uploadLightmaps(copyPass *sdl.GPUCopyPass) {
	var transfer sdl.GPUTextureTransferInfo
	var region sdl.GPUTextureRegion

	device := r.device
	if device == nil || copyPass == nil {
		return
	}

	for i := 0; i < maxLightmaps; i++ {
		if r.lightmapPages[i] == nil || !r.lightmapModified[i] {
			continue
		}
		rect := &r.lightmapRects[i]
		if rect.h == 0 {
			continue
		}

		if r.lightmapTransfer == nil {
			var tci sdl.GPUTransferBufferCreateInfo
			tci.Usage = sdl.GPU_TRANSFERBUFFERUSAGE_UPLOAD
			tci.Size = blockWidth * blockHeight * 4
			r.lightmapTransfer = sdl.CreateGPUTransferBuffer(device, &tci)
			if r.lightmapTransfer == nil {
				return
			}
		}

		// full-width rows of the dirty rect, buffer cycled per page
		mapped := sdl.MapGPUTransferBuffer(device, r.lightmapTransfer, true)
		if mapped == nil {
			return
		}
		n := int(rect.h) * blockWidth * 4
		src := ((i * blockHeight) + int(rect.t)) * blockWidth * 4
		copy(unsafe.Slice((*byte)(mapped), n), r.lightmaps[src:src+n])
		sdl.UnmapGPUTransferBuffer(device, r.lightmapTransfer)

		transfer = sdl.GPUTextureTransferInfo{}
		transfer.TransferBuffer = r.lightmapTransfer
		transfer.PixelsPerRow = blockWidth

		region = sdl.GPUTextureRegion{}
		region.Texture = r.lightmapPages[i]
		region.Y = uint32(rect.t)
		region.W = blockWidth
		region.H = uint32(rect.h)
		region.D = 1

		sdl.UploadToGPUTexture(copyPass, &transfer, &region, false)

		r.lightmapModified[i] = false
		rect.l = blockWidth
		rect.t = blockHeight
		rect.w = 0
		rect.h = 0
	}
}

// ---- fullbright and luma passes ----

func (r *Renderer) renderPolyBuckets(polys []*model.Poly, used []uint32, pipe int, next func(*model.Poly) *model.Poly) {
	var firstindex uint32

	for j := 0; j < (maxNamedTextures+31)/32; j++ {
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
				n := r.allocFanIndices(uint32(p.FirstIndex), p.NumVerts, &firstindex)
				if n == 0 {
					continue
				}
				if runcount == 0 {
					runfirst = firstindex
				}
				runcount += n
			}
			if runcount != 0 {
				r.addBatch(pipe, j*32+i, nil, r.currentVB.buf, runfirst, runcount, r.currentMVP)
			}
		}
		used[j] = 0
	}
}

func nextFullbright(p *model.Poly) *model.Poly { return p.FullbrightChain }
func nextLuma(p *model.Poly) *model.Poly       { return p.LumaChain }

func (r *Renderer) renderFullbrights() {
	if !r.drawFullbrights {
		return
	}
	r.renderPolyBuckets(r.fullbrightPolys[:], r.fullbrightUsed[:], pipeTexAlphaTestNoDepthWrite, nextFullbright)
	r.drawFullbrights = false
}

func (r *Renderer) renderLumas() {
	if !r.drawLumas {
		return
	}
	r.renderPolyBuckets(r.lumaPolys[:], r.lumaUsed[:], pipeAddNoDepthWrite, nextLuma)
	r.drawLumas = false
}

// ---- caustics and detail decal passes ----

const turbSinSize = 128

var turbSin = [turbSinSize]byte{
	127, 133, 139, 146, 152, 158, 164, 170, 176, 182, 187, 193, 198, 203, 208, 213,
	217, 221, 226, 229, 233, 236, 239, 242, 245, 247, 249, 251, 252, 253, 254, 254,
	255, 254, 254, 253, 252, 251, 249, 247, 245, 242, 239, 236, 233, 229, 226, 221,
	217, 213, 208, 203, 198, 193, 187, 182, 176, 170, 164, 158, 152, 146, 139, 133,
	127, 121, 115, 108, 102, 96, 90, 84, 78, 72, 67, 61, 56, 51, 46, 41,
	37, 33, 28, 25, 21, 18, 15, 12, 9, 7, 5, 3, 2, 1, 0, 0,
	0, 0, 0, 1, 2, 3, 5, 7, 9, 12, 15, 18, 21, 25, 28, 33,
	37, 41, 46, 51, 56, 61, 67, 72, 78, 84, 90, 96, 102, 108, 115, 121,
}

func sinTableApprox(time float32) float32 {
	// TURBSCALE is a double in C, (float)turbSinSize / (2 * M_PI)
	sinlerpf := float32(float64(time) * (float64(turbSinSize) / (2 * float64(math.Pi))))
	sinlerp1 := int(math.Floor(float64(sinlerpf)))
	sinlerp2 := sinlerp1 + 1
	lerptime := sinlerpf - float32(sinlerp1)

	lerp := float32(turbSin[sinlerp1&(turbSinSize-1)])*(1-lerptime) +
		float32(turbSin[sinlerp2&(turbSinSize-1)])*lerptime
	return float32(-8 + float64(16*lerp)/255.0)
}

func causticTexCoords(v []float32, time float64, s, t *float32) {
	os := v[3]
	ot := v[4]

	*s = os + sinTableApprox(float32(0.465*(time+float64(ot))))
	*s = float32(float64(*s) * (-3 * (0.5 / 64)))

	*t = ot + sinTableApprox(float32(0.465*(time+float64(os))))
	*t = float32(float64(*t) * (-3 * (0.5 / 64)))
}

// emits one decal batch over the chained polys with per-frame CPU texcoords
func (r *Renderer) emitDecalPolys(chain *model.Poly, isCaustics int, texnum int) {
	var firstvert, firstindex uint32
	var batchfirst, total uint32
	var s, t float32

	time := r.scene.Time

	for p := chain; p != nil; {
		if p.NumVerts < 3 {
			if isCaustics != 0 {
				p = p.CausticsChain
			} else {
				p = p.DetailChain
			}
			continue
		}
		out := r.allocVerts(uint32(p.NumVerts), &firstvert)
		idx := r.allocIndices(uint32(p.NumVerts-2)*3, &firstindex)
		if out == nil || idx == nil {
			break
		}
		for i := 0; i < p.NumVerts; i++ {
			v := p.Verts[i][:]
			if isCaustics != 0 {
				causticTexCoords(v, time, &s, &t)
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

		if isCaustics != 0 {
			p = p.CausticsChain
		} else {
			p = p.DetailChain
		}
	}

	if total != 0 {
		r.addBatch(pipeModNoDepthWrite, texnum, nil,
			r.dynamicVertexBuffer(), batchfirst, total, r.currentMVP)
	}
}

func (r *Renderer) emitCausticsPolys() {
	if r.underwaterTexture != 0 && r.causticsPolys != nil {
		r.emitDecalPolys(r.causticsPolys, 1, r.underwaterTexture)
	}
	r.causticsPolys = nil
}

func (r *Renderer) emitDetailPolys() {
	if r.detailTexture != 0 && r.detailPolys != nil {
		r.emitDecalPolys(r.detailPolys, 0, r.detailTexture)
	}
	r.detailPolys = nil
}

func (r *Renderer) initOtherTextures() {
	const flags = texMipmap | texAlpha | texComplain

	r.underwaterTexture = r.loadTextureImage("textures/water_caustic", "", 0, 0, flags)
	r.detailTexture = r.loadTextureImage("textures/detail", "", 256, 256, flags)
}

// ---- texture chains ----

func (r *Renderer) clearTextureChains(clmodel *model.Model) {
	r.fullbrightUsed = [(maxNamedTextures + 31) / 32]uint32{}
	r.lumaUsed = [(maxNamedTextures + 31) / 32]uint32{}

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

	r.skyChain = nil
	r.skyChainTail = &r.skyChain
	if clmodel == r.world {
		r.waterChain = nil
		r.waterChainTail = &r.waterChain
	}
	r.alphaChain = nil
	r.flatChain = nil
	r.flatChainTail = &r.flatChain
}

func (r *Renderer) drawTextureChains(mod *model.Model) {
	var firstindex uint32

	drawLumasGlowing := r.scene.AllowLumas && fullbrightBModels.Float() != 0
	drawCaustics := r.underwaterTexture != 0 && caustics.Float() != 0
	drawDetails := r.detailTexture != 0 && detail.Float() != 0

	if r.currentVB == nil {
		return
	}

	for i := 0; i < mod.NumTextures; i++ {
		if mod.Textures[i] == nil || (mod.Textures[i].Chain[0] == nil && mod.Textures[i].Chain[1] == nil) {
			continue
		}

		t := r.textureAnimation(mod.Textures[i])

		drawFullbrights := t.IsLuma != 0 || fullbrightBModels.Float() != 0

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
					r.addBatch(pipeWorld, t.Tex, r.lightmapPages[runpage],
						r.currentVB.buf, runfirst, runcount, r.currentMVP)
					runcount = 0
				}

				n := r.allocFanIndices(uint32(s.Polys.FirstIndex), s.Polys.NumVerts, &firstindex)
				if n != 0 {
					if runcount == 0 {
						runfirst = firstindex
						runpage = s.LightmapNum
					}
					runcount += n
				}

				if waterline != 0 && drawCaustics {
					s.Polys.CausticsChain = r.causticsPolys
					r.causticsPolys = s.Polys
				}

				if waterline == 0 && drawDetails {
					s.Polys.DetailChain = r.detailPolys
					r.detailPolys = s.Polys
				}

				if t.Fullbright > 0 && t.Fullbright < maxNamedTextures && drawFullbrights {
					bit := uint32(1) << uint(t.Fullbright%32)
					if t.IsLuma != 0 {
						if r.lumaUsed[t.Fullbright/32]&bit != 0 {
							s.Polys.LumaChain = r.lumaPolys[t.Fullbright]
						} else {
							s.Polys.LumaChain = nil
						}
						r.lumaPolys[t.Fullbright] = s.Polys
						if r.lumaUsed[t.Fullbright/32]&bit == 0 {
							r.lumaUsed[t.Fullbright/32] |= bit
							r.drawLumas = true
						}
					} else {
						if r.fullbrightUsed[t.Fullbright/32]&bit != 0 {
							s.Polys.FullbrightChain = r.fullbrightPolys[t.Fullbright]
						} else {
							s.Polys.FullbrightChain = nil
						}
						r.fullbrightPolys[t.Fullbright] = s.Polys
						if r.fullbrightUsed[t.Fullbright/32]&bit == 0 {
							r.fullbrightUsed[t.Fullbright/32] |= bit
							r.drawFullbrights = true
						}
					}
				}
			}
		}

		if runcount != 0 {
			r.addBatch(pipeWorld, t.Tex, r.lightmapPages[runpage],
				r.currentVB.buf, runfirst, runcount, r.currentMVP)
		}
	}

	if drawLumasGlowing {
		r.renderFullbrights()
		r.renderLumas()
	} else {
		r.renderLumas()
		r.renderFullbrights()
	}

	r.emitCausticsPolys()
	r.emitDetailPolys()
}

func (r *Renderer) updateFlatColours(mod *model.Model) {
	if !mod.ColorsDirty || mod.VertColors == nil {
		return
	}

	vb := r.findWorldVB(mod)
	if vb == nil || vb.verts == nil {
		return
	}

	for i := uint32(0); i < vb.litVerts; i++ {
		vb.verts[i].rgba[0] = byte(qtext.Bound(float32(0), mod.VertColors[i*3+0], 1) * 255)
		vb.verts[i].rgba[1] = byte(qtext.Bound(float32(0), mod.VertColors[i*3+1], 1) * 255)
		vb.verts[i].rgba[2] = byte(qtext.Bound(float32(0), mod.VertColors[i*3+2], 1) * 255)
		vb.verts[i].rgba[3] = 255
	}

	// rare, a full rebuild keeps the buffer static
	newbuf := r.createVertexBuffer(vb.verts)
	if newbuf != nil {
		r.releaseBuffer(vb.buf)
		vb.buf = newbuf
	}

	mod.ColorsDirty = false
}

func (r *Renderer) drawFlatChain(mod *model.Model) {
	var firstindex uint32

	if FlatEnable.Float() == 0 {
		return
	}

	if r.currentVB == nil {
		return
	}

	runcount := uint32(0)
	runfirst := uint32(0)
	runpage := -1

	for s := r.flatChain; s != nil; s = s.ChainNext {
		if s.Polys == nil {
			continue
		}

		if runcount != 0 && s.LightmapNum != runpage {
			r.addBatch(pipeWorld, r.whiteTexture(), r.lightmapPages[runpage],
				r.currentVB.buf, runfirst, runcount, r.currentMVP)
			runcount = 0
		}

		n := r.allocFanIndices(uint32(s.Polys.FirstIndex), s.Polys.NumVerts, &firstindex)
		if n != 0 {
			if runcount == 0 {
				runfirst = firstindex
				runpage = s.LightmapNum
			}
			runcount += n
		}
	}

	if runcount != 0 {
		r.addBatch(pipeWorld, r.whiteTexture(), r.lightmapPages[runpage],
			r.currentVB.buf, runfirst, runcount, r.currentMVP)
	}
}

// draws transparent textures for HL world and nonworld models
func (r *Renderer) drawAlphaChain() {
	var firstindex uint32

	if r.alphaChain == nil {
		return
	}

	// back to front, one batch per surface preserves the order
	for s := r.alphaChain; s != nil; s = s.ChainNext {
		t := s.TexInfo.Texture
		r.renderDynamicLightmaps(s)

		if s.Polys == nil || r.currentVB == nil {
			continue
		}
		n := r.allocFanIndices(uint32(s.Polys.FirstIndex), s.Polys.NumVerts, &firstindex)
		if n != 0 {
			r.addBatch(pipeWorldAlphaTest, t.Tex, r.lightmapPages[s.LightmapNum],
				r.currentVB.buf, firstindex, n, r.currentMVP)
		}
	}

	r.alphaChain = nil
}

// ---- water ----

// Emits a water batch from the pre-built fastpoly range, shader does the warp
func (r *Renderer) emitWaterPolys(mod *model.Model, fa *model.Surface) {
	var firstindex uint32

	if fastTurb.Float() != 0 {
		c := fa.TexInfo.Texture.Color
		r.emitFastPolyColoured(fa, []byte{byte(c), byte(c >> 8), byte(c >> 16), byte(c >> 24)})
		return
	}

	vb := r.findWorldVB(mod)
	if vb == nil || fa.FastPolys == nil {
		return
	}

	n := r.allocFanIndices(fa.FastPolyFirstIndex, fa.NumEdges, &firstindex)
	if n == 0 {
		return
	}

	b := r.addBatch(pipeWater, fa.TexInfo.Texture.Tex, nil, vb.buf, firstindex, n, r.currentMVP)
	if b != nil {
		b.params[0] = float32(r.scene.Time * (20.0 / 64.0))
	}
}

func (r *Renderer) drawWaterSurfaces() {
	if r.waterChain == nil {
		return
	}

	// always opaque, r_wateralpha is not honoured by the SDL_GPU path
	r.currentMVP = r.viewProj[:]
	for s := r.waterChain; s != nil; s = s.ChainNext {
		r.emitWaterPolys(r.world, s)
	}

	r.waterChain = nil
	r.waterChainTail = &r.waterChain
}

// ---- surface subdivision (load time, called from gl_model.c) ----

func boundPoly(numverts int, verts []float32, mins, maxs *qmath.Vec3) {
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
func subdividePolygon(warpface *model.Surface, numverts int, verts []float32) {
	var mins, maxs qmath.Vec3
	var front, back [64 * 3]float32
	var dist [64]float32

	if numverts > 60 {
		sys.Fatalf("numverts = %d", numverts)
	}

	subdivide := max(float32(1), subdivideSize.Float())

	boundPoly(numverts, verts, &mins, &maxs)

	for i := 0; i < 3; i++ {
		m := (mins[i] + maxs[i]) * 0.5
		m = float32(float64(subdivide) * math.Floor(float64(m/subdivide)+0.5))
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

		subdividePolygon(warpface, f, front[:])
		subdividePolygon(warpface, b, back[:])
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
func SubdivideSurface(mod *model.Model, fa *model.Surface) {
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

	subdividePolygon(fa, fa.NumEdges, verts[:])
}

// ---- sky ----

var skyboxExt = [6]string{"rt", "bk", "lf", "ft", "up", "dn"}

func (r *Renderer) setSky(skyname string) int {
	var data [6][]byte
	var imagewidth, imageheight uint

	for i := 0; i < 6; i++ {
		data[i] = loadImagePixels(fmt.Sprintf("env/%s%s", skyname, skyboxExt[i]), 0, 0, &imagewidth, &imageheight, 0)
		if data[i] == nil {
			data[i] = loadImagePixels(fmt.Sprintf("gfx/env/%s%s", skyname, skyboxExt[i]), 0, 0, &imagewidth, &imageheight, 0)
		}
		if data[i] == nil {
			data[i] = loadImagePixels(fmt.Sprintf("env/%s_%s", skyname, skyboxExt[i]), 0, 0, &imagewidth, &imageheight, 0)
		}
		if data[i] == nil {
			data[i] = loadImagePixels(fmt.Sprintf("gfx/env/%s_%s", skyname, skyboxExt[i]), 0, 0, &imagewidth, &imageheight, 0)
		}
		if data[i] == nil {
			console.Printf("Couldn't load skybox \"%s\"\n", skyname)
			return 1
		}
	}

	// the GL renderer reserved these at startup, here they are claimed on first use
	if r.skyboxTextures == 0 {
		r.skyboxTextures = r.nextTexNum
		r.nextTexNum += 6
	}

	for i := 0; i < 6; i++ {
		r.bind(r.skyboxTextures + i)
		r.upload32(data[i], int(imagewidth), int(imageheight), texNoCompress)
		r.setTexturePrefs(r.skyboxTextures+i, prefLinear|prefClamp)
	}

	r.skyboxLoaded = true

	return 0
}

func (r *Renderer) skyNameChanged(skyname string) {
	if !r.skyInitialised {
		return
	}

	if skyname == "" {
		r.skyboxLoaded = false
		return
	}

	r.setSky(skyname)
}

func (r *Renderer) onSkyName(v *cvar.Var, skyname string) bool {
	if !r.skyInitialised {
		return false
	}

	if skyname == "" {
		r.skyboxLoaded = false
		return false
	}

	return r.setSky(skyname) != 0
}

var SkyName = cvar.Var{Name: "r_skyname", Default: "purple_chaos"}

func (r *Renderer) loadSkyCommand() {
	switch qtext.Argc() {
	case 1:
		if r.skyboxLoaded {
			console.Printf("Current skybox is \"%s\"\n", SkyName.String())
		} else {
			console.Printf("No skybox has been set\n")
		}
	case 2:
		if qtext.CompareFold(qtext.Argv(1), "none") == 0 {
			SkyName.Set("")
		} else {
			SkyName.Set(qtext.Argv(1))
		}
	default:
		console.Printf("Usage: %s <skybox>\n", qtext.Argv(0))
	}
}

// A sky texture is 256 * 128, with the right side being a masked overlay
func (r *Renderer) initSky(texturedata []byte) {
	var trans [128 * 128]uint32

	src := texturedata

	if r.solidSkyTexture == 0 {
		r.solidSkyTexture = r.nextTexNum
		r.nextTexNum++
	}
	if r.alphaSkyTexture == 0 {
		r.alphaSkyTexture = r.nextTexNum
		r.nextTexNum++
	}

	// make an average value for the back to avoid a fringe on the top level
	red, green, blue := 0, 0, 0
	for i := 0; i < 128; i++ {
		for j := 0; j < 128; j++ {
			p := int(src[i*256+j+128])
			rgba := r.paletteRGBA[p]
			trans[(i*128)+j] = rgba
			red += int(rgba & 0xff)
			green += int((rgba >> 8) & 0xff)
			blue += int((rgba >> 16) & 0xff)
		}
	}

	transpix := uint32(red/(128*128)) | uint32(green/(128*128))<<8 | uint32(blue/(128*128))<<16

	transBytes := unsafe.Slice((*byte)(unsafe.Pointer(&trans[0])), 128*128*4)
	tex := r.createTextureRGBA(transBytes, 128, 128, 0)
	r.setTexture(r.solidSkyTexture, tex, 128, 128, prefLinear)

	for i := 0; i < 128; i++ {
		for j := 0; j < 128; j++ {
			p := int(src[i*256+j])
			if p != 0 {
				trans[(i*128)+j] = r.paletteRGBA[p]
			} else {
				trans[(i*128)+j] = transpix
			}
		}
	}

	tex = r.createTextureRGBA(transBytes, 128, 128, 0)
	r.setTexture(r.alphaSkyTexture, tex, 128, 128, prefLinear)

	r.skyInitialised = true

	r.skyNameChanged(SkyName.String())
}

func (r *Renderer) drawSkyChain() {
	var firstindex uint32

	if r.skyChain == nil {
		return
	}

	if FastSky.Float() != 0 || r.world.BSPVersion == model.BSPVersionHL {
		col := r.stringToRGB(skyColor.String())
		for fa := r.skyChain; fa != nil; fa = fa.ChainNext {
			r.emitFastPolyColoured(fa, col[:])
		}
	} else if r.currentVB != nil {
		speedscale := float32(r.scene.Time * 8)
		speedscale -= float32(int(speedscale) &^ 127)
		speedscale2 := float32(r.scene.Time * 16)
		speedscale2 -= float32(int(speedscale2) &^ 127)

		alphatex := r.lookupTexture(r.alphaSkyTexture, nil)

		for fa := r.skyChain; fa != nil; fa = fa.ChainNext {
			if fa.FastPolys == nil {
				continue
			}
			n := r.allocFanIndices(fa.FastPolyFirstIndex, fa.NumEdges, &firstindex)
			if n == 0 {
				continue
			}
			b := r.addBatch(pipeSky, r.solidSkyTexture, alphatex, r.currentVB.buf, firstindex, n, r.currentMVP)
			if b != nil {
				b.params[0] = r.ViewOrigin[0]
				b.params[1] = r.ViewOrigin[1]
				b.params[2] = r.ViewOrigin[2]
				b.params[3] = speedscale
				b.params[4] = speedscale2
			}
		}
	}

	r.skyChain = nil
	r.skyChainTail = &r.skyChain
}

// ---- skybox ----

var skyClipPlanes = [6]qmath.Vec3{
	{1, 1, 0},
	{1, -1, 0},
	{0, -1, 1},
	{0, 1, 1},
	{1, 0, 1},
	{-1, 0, 1},
}

// 1 = s, 2 = t, 3 = 2048
var stToVec = [6][3]int{
	{3, -1, 2},
	{-3, 1, 2},

	{1, 3, 2},
	{-1, -3, 2},

	{-2, -1, 3}, // 0 degrees yaw, look straight up
	{2, -1, -3}, // look straight down
}

// s = [0]/[2], t = [1]/[2]
var vecToST = [6][3]int{
	{-2, 3, 1},
	{2, 3, -1},

	{1, 3, 2},
	{-1, 3, -2},

	{-2, -1, 3},
	{-2, 1, -3},
}

func (r *Renderer) drawSkyPolygon(nump int, vecs []float32) {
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
		j := vecToST[axis][2]
		if j > 0 {
			dv = vv[j-1]
		} else {
			dv = -vv[-j-1]
		}

		j = vecToST[axis][0]
		if j < 0 {
			s = -vv[-j-1] / dv
		} else {
			s = vv[j-1] / dv
		}
		j = vecToST[axis][1]
		if j < 0 {
			t = -vv[-j-1] / dv
		} else {
			t = vv[j-1] / dv
		}

		if s < r.skyMins[0][axis] {
			r.skyMins[0][axis] = s
		}
		if t < r.skyMins[1][axis] {
			r.skyMins[1][axis] = t
		}
		if s > r.skyMaxs[0][axis] {
			r.skyMaxs[0][axis] = s
		}
		if t > r.skyMaxs[1][axis] {
			r.skyMaxs[1][axis] = t
		}
	}
}

const maxClipVerts = 64

const (
	sideFront = 0
	sideBack  = 1
	sideOn    = 2
)

// C keeps these on the stack; Go would zero them on every call, which is most
// of the sky cost, so each recursion stage owns one set instead
type skyClipBuf struct {
	dists    [maxClipVerts]float32
	sides    [maxClipVerts]int
	newVerts [2][maxClipVerts * 3]float32
}

const onEpsilon = 0.1 // point on plane side epsilon

// vecs is a flat xyz list with room for one wrap-around vertex past nump
func (r *Renderer) clipSkyPolygon(nump int, vecs []float32, stage int) {
	var newc [2]int
	var i int

	if nump > maxClipVerts-2 {
		sys.Fatalf("ClipSkyPolygon: nump > MAX_CLIP_VERTS - 2")
	}

	if stage == 6 {
		// fully clipped, so draw it
		r.drawSkyPolygon(nump, vecs)
		return
	}

	scratch := &r.skyClip[stage]
	dists := &scratch.dists
	sides := &scratch.sides
	newv := &scratch.newVerts

	front, back := false, false
	norm := skyClipPlanes[stage]
	for i = 0; i < nump; i++ {
		v := qmath.Vec3{vecs[i*3+0], vecs[i*3+1], vecs[i*3+2]}
		d := qmath.Dot(&v, &norm)
		if float64(d) > onEpsilon {
			front = true
			sides[i] = sideFront
		} else if float64(d) < -onEpsilon {
			back = true
			sides[i] = sideBack
		} else {
			sides[i] = sideOn
		}
		dists[i] = d
	}

	if !front || !back {
		// not clipped
		r.clipSkyPolygon(nump, vecs, stage+1)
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
		case sideFront:
			copy(newv[0][newc[0]*3:newc[0]*3+3], v[0:3])
			newc[0]++
		case sideBack:
			copy(newv[1][newc[1]*3:newc[1]*3+3], v[0:3])
			newc[1]++
		case sideOn:
			copy(newv[0][newc[0]*3:newc[0]*3+3], v[0:3])
			newc[0]++
			copy(newv[1][newc[1]*3:newc[1]*3+3], v[0:3])
			newc[1]++
		}

		if sides[i] == sideOn || sides[i+1] == sideOn || sides[i+1] == sides[i] {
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
	r.clipSkyPolygon(newc[0], newv[0][:], stage+1)
	r.clipSkyPolygon(newc[1], newv[1][:], stage+1)
}

func (r *Renderer) addSkyBoxSurface(fa *model.Surface) {
	var verts [maxClipVerts * 3]float32

	// calculate vertex values for sky box
	for p := fa.WarpPolys; p != nil; p = p.Next {
		for i := 0; i < p.NumVerts; i++ {
			verts[i*3+0] = p.Verts[i][0] - r.ViewOrigin[0]
			verts[i*3+1] = p.Verts[i][1] - r.ViewOrigin[1]
			verts[i*3+2] = p.Verts[i][2] - r.ViewOrigin[2]
		}
		r.clipSkyPolygon(p.NumVerts, verts[:], 0)
	}
}

func (r *Renderer) clearSkyBox() {
	for i := 0; i < 6; i++ {
		r.skyMins[0][i], r.skyMins[1][i] = 9999, 9999
		r.skyMaxs[0][i], r.skyMaxs[1][i] = -9999, -9999
	}
}

func (r *Renderer) makeSkyVec(s, t float32, axis int, out *vertex) {
	var v, b qmath.Vec3

	farclip := max(int(farClip.Float()), 4096)
	b[0] = s * float32(farclip>>1)
	b[1] = t * float32(farclip>>1)
	b[2] = float32(farclip >> 1)

	for j := 0; j < 3; j++ {
		k := stToVec[axis][j]
		if k < 0 {
			v[j] = -b[-k-1]
		} else {
			v[j] = b[k-1]
		}
		v[j] += r.ViewOrigin[j]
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

var skyTexOrder = [6]int{0, 2, 1, 3, 4, 5}

func (r *Renderer) drawSkyBox() {
	var firstvert, firstindex uint32

	if r.skyChain == nil {
		return
	}

	r.clearSkyBox()
	for fa := r.skyChain; fa != nil; fa = fa.ChainNext {
		r.addSkyBoxSurface(fa)
	}

	for i := 0; i < 6; i++ {
		if r.skyMins[0][i] >= r.skyMaxs[0][i] || r.skyMins[1][i] >= r.skyMaxs[1][i] {
			continue
		}

		v := r.allocVerts(4, &firstvert)
		if v == nil {
			break
		}
		idx := r.allocIndices(6, &firstindex)
		if idx == nil {
			break
		}

		r.makeSkyVec(r.skyMins[0][i], r.skyMins[1][i], i, &v[0])
		r.makeSkyVec(r.skyMins[0][i], r.skyMaxs[1][i], i, &v[1])
		r.makeSkyVec(r.skyMaxs[0][i], r.skyMaxs[1][i], i, &v[2])
		r.makeSkyVec(r.skyMaxs[0][i], r.skyMins[1][i], i, &v[3])

		idx[0] = firstvert
		idx[1] = firstvert + 1
		idx[2] = firstvert + 2
		idx[3] = firstvert
		idx[4] = firstvert + 2
		idx[5] = firstvert + 3

		r.addBatch(pipeTex, r.skyboxTextures+skyTexOrder[i], nil, r.dynamicVertexBuffer(), firstindex, 6, r.currentMVP)
	}

	// z fill so world geometry occludes the sky quads
	if r.currentVB != nil {
		for fa := r.skyChain; fa != nil; fa = fa.ChainNext {
			if fa.FastPolys == nil {
				continue
			}
			n := r.allocFanIndices(fa.FastPolyFirstIndex, fa.NumEdges, &firstindex)
			if n != 0 {
				r.addBatch(pipeDepthFill, r.whiteTexture(), nil, r.currentVB.buf, firstindex, n, r.currentMVP)
			}
		}
	}

	r.skyChain = nil
	r.skyChainTail = &r.skyChain
}

// ---- brush models and world ----

func (r *Renderer) drawBrushModel(e *Entity) {
	var mins, maxs qmath.Vec3
	var rotated bool
	var entmatrix [16]float32

	r.currentEntity = e
	r.boundTexture = -1

	clmodel := e.Model

	if e.Angles[0] != 0 || e.Angles[1] != 0 || e.Angles[2] != 0 {
		rotated = true
		if r.CullSphere(e.Origin, clmodel.Radius) {
			return
		}
	} else {
		rotated = false
		mins = qmath.Add(e.Origin, clmodel.Mins)
		maxs = qmath.Add(e.Origin, clmodel.Maxs)
		if r.cullBox(mins, maxs) {
			return
		}
	}

	r.modelOrg = qmath.Sub(r.scene.View.Origin, e.Origin)
	if rotated {
		var forward, right, up qmath.Vec3

		temp := r.modelOrg
		qmath.AngleVectors(e.Angles, &forward, &right, &up)
		r.modelOrg[0] = qmath.Dot(&temp, &forward)
		r.modelOrg[1] = -qmath.Dot(&temp, &right)
		r.modelOrg[2] = qmath.Dot(&temp, &up)
	}

	// calculate dynamic lighting for bmodel if it's not an instanced model
	if clmodel.FirstModelSurface != 0 {
		for li := uint(0); li < MaxLights/32; li++ {
			if r.scene.ActiveLights[li] != 0 {
				for lj := uint(0); lj < 32; lj++ {
					if (r.scene.ActiveLights[li]&(1<<lj)) != 0 && li*32+lj < MaxLights {
						k := int(li*32 + lj)
						// C shifts a 32-bit int by k, x86 masks the count to 5 bits
						if FlashBlend.Float() == 0 || (r.scene.Lights[k].Bubble != 0 && FlashBlend.Float() != 2) {
							r.markLights(clmodel, &r.scene.Lights[k], 1<<(k&31), uint32(clmodel.Hulls[0].FirstClipNode))
						}
					}
				}
			}
		}
	}

	// entity transform, same order as the glTranslatef/glRotatef sequence
	mat4Identity(entmatrix[:])
	mat4Translate(entmatrix[:], e.Origin[0], e.Origin[1], e.Origin[2])
	mat4RotateZ(entmatrix[:], e.Angles[1])
	mat4RotateY(entmatrix[:], e.Angles[0])
	mat4RotateX(entmatrix[:], e.Angles[2])
	mat4Multiply(r.viewProj[:], entmatrix[:], r.brushMVP[:])
	r.currentMVP = r.brushMVP[:]
	r.currentVB = r.findWorldVB(clmodel)

	r.clearTextureChains(clmodel)

	for i := 0; i < clmodel.NumModelSurfaces; i++ {
		psurf := &clmodel.Surfaces[clmodel.FirstModelSurface+i]

		// find which side of the node we are on
		pplane := psurf.Plane
		dot := pplane.Diff(&r.modelOrg)

		flags := clmodel.SurfFlags[clmodel.FirstModelSurface+i]

		// draw the water surfaces now, and setup sky/normal chains
		if (flags&model.SurfPlaneBack != 0 && float64(dot) < -backfaceEpsilon) ||
			(flags&model.SurfPlaneBack == 0 && float64(dot) > backfaceEpsilon) {
			if flags&model.SurfDrawSky != 0 {
				chainSurfB2F(psurf, &r.skyChain)
			} else if flags&model.SurfDrawTurb != 0 {
				r.emitWaterPolys(clmodel, psurf)
			} else if flags&model.SurfDrawAlpha != 0 {
				chainSurfB2F(psurf, &r.alphaChain)
			} else if FlatEnable.Float() == 1 && psurf.IsDrawFlat != 0 {
				chainSurfB2F(psurf, &r.flatChain)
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
	r.renderAllDynamicLightmaps(clmodel)
	r.updateFlatColours(clmodel)
	r.drawTextureChains(clmodel)
	r.drawFlatChain(clmodel)
	r.drawSkyChain()
	r.drawAlphaChain()

	r.currentMVP = r.viewProj[:]
	if r.world != nil {
		r.currentVB = r.findWorldVB(r.world)
	} else {
		r.currentVB = nil
	}
}

func (r *Renderer) recursiveWorldNode(mod *model.Model, nodenum uint32, clipflags int) {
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

	if visframe != r.visFrameCount {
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
				r.world.SurfVisible[surfnum/32] |= 1 << (surfnum % 32)
				mark++
				c--
				if c == 0 {
					break
				}
			}
		}

		// deal with model fragments in this leaf
		if ef := r.leafEfrags[nodenum-uint32(mod.NumNodes)]; ef != nil {
			r.storeEfrags(ef)
		}
	} else {
		// node is just a decision point, so go down the apropriate sides
		// find which side of the node we are on
		plane := &mod.Planes[node.PlaneNum]
		dot := plane.Diff(&r.modelOrg)
		side := 0
		if dot < 0 {
			side = 1
		}

		// recurse down the children, front side first
		r.recursiveWorldNode(mod, node.Children[side], clipflags)

		// draw stuff
		c := int(node.NumSurfaces)

		if c != 0 {
			surfnum := node.FirstSurface

			if float64(dot) < -backfaceEpsilon {
				side = model.SurfPlaneBack
			} else if float64(dot) > backfaceEpsilon {
				side = 0
			}

			for ; c != 0; c, surfnum = c-1, surfnum+1 {
				surf := &r.world.Surfaces[surfnum]

				if r.world.SurfVisible[surfnum/32]&(1<<(surfnum%32)) == 0 {
					continue
				}

				flags := r.world.SurfFlags[surfnum]

				if (dot < 0) != (flags&model.SurfPlaneBack != 0) {
					continue // wrong side
				}

				// add surf to the right chain
				if flags&model.SurfDrawSky != 0 {
					chainSurfF2B(surf, &r.skyChainTail)
				} else if flags&model.SurfDrawTurb != 0 {
					chainSurfF2B(surf, &r.waterChainTail)
				} else if flags&model.SurfDrawAlpha != 0 {
					chainSurfB2F(surf, &r.alphaChain)
				} else if FlatEnable.Float() == 1 && surf.IsDrawFlat != 0 {
					chainSurfF2B(surf, &r.flatChainTail)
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
		r.recursiveWorldNode(mod, node.Children[qmath.Btoi(side == 0)], clipflags)
	}
}

func (r *Renderer) drawWorld() {
	r.worldPassEntity = Entity{}
	r.worldPassEntity.Model = r.world

	r.clearTextureChains(r.world)

	r.modelOrg = r.scene.View.Origin

	r.currentEntity = &r.worldPassEntity
	r.boundTexture = -1
	r.currentMVP = r.viewProj[:]
	r.currentVB = r.findWorldVB(r.world)

	// set up texture chains for the world
	for i := range r.world.SurfVisible {
		r.world.SurfVisible[i] = 0
	}

	r.recursiveWorldNode(r.world, 0, 15)

	// a batch keeps the buffer it was recorded with, so the flat colours
	// swap the buffer before the sky records the first ones
	r.updateFlatColours(r.world)

	// draw the world sky
	if r.skyboxLoaded {
		r.drawSkyBox()
	} else {
		r.drawSkyChain()
	}

	r.drawEntityList(r.scene.FirstPass)

	// draw the world
	r.renderAllDynamicLightmaps(r.world)
	r.drawTextureChains(r.world)
	r.drawFlatChain(r.world)

	// draw the world alpha textures
	r.drawAlphaChain()
}

func (r *Renderer) markLeaves() {
	var solid [model.MaxMapLeafs / 8]byte
	var vis []byte

	if noVis.Float() == 0 && r.oldViewLeaf == r.viewLeaf &&
		r.oldViewLeaf2 == r.viewLeaf2 { // watervis hack
		return
	}

	r.visFrameCount++
	r.oldViewLeaf = r.viewLeaf

	if noVis.Float() != 0 {
		vis = solid[:]
		for i := 0; i < (r.world.NumLeafs+7)>>3; i++ {
			solid[i] = 0xff
		}
	} else {
		vis = r.world.LeafPVS(r.viewLeaf)

		if r.viewLeaf2 != nil {
			// merge visibility data for two leafs
			count := (r.world.NumLeafs + 7) >> 3
			copy(solid[:count], vis)
			src := r.world.LeafPVS(r.viewLeaf2)
			for i := 0; i < count; i++ {
				solid[i] |= src[i]
			}
			vis = solid[:]
		}
	}

	for i := 0; i < r.world.NumLeafs; i++ {
		if vis[i>>3]&(1<<(i&7)) != 0 {
			// a leaf first, then its parent nodes up to the root
			leaf := &r.world.Leafs[i+1]
			if leaf.VisFrame == r.visFrameCount {
				continue
			}
			leaf.VisFrame = r.visFrameCount
			if leaf.ParentNum == 0xffffffff {
				continue
			}
			nodenum := leaf.ParentNum
			for {
				node := &r.world.Nodes[nodenum]
				if node.VisFrame == r.visFrameCount {
					break
				}
				node.VisFrame = r.visFrameCount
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
func (r *Renderer) allocBlock(w, h int, x, y *int) int {
	if w < 1 || w > blockWidth || h < 1 || h > blockHeight {
		sys.Fatalf("AllocBlock: Bad dimensions")
	}

	for texnum := 0; texnum < maxLightmaps; texnum++ {
		best := blockHeight + 1

		for i := 0; i < blockWidth-w; i++ {
			best2 := 0

			var j int
			for j = i; j < i+w; j++ {
				if r.lightmapAllocated[texnum][j] >= best {
					i = j
					break
				}
				if r.lightmapAllocated[texnum][j] > best2 {
					best2 = r.lightmapAllocated[texnum][j]
				}
			}
			if j == i+w {
				// this is a valid spot
				*x = i
				best = best2
				*y = best
			}
		}

		if best+h > blockHeight {
			continue
		}

		for i := 0; i < w; i++ {
			r.lightmapAllocated[texnum][*x+i] = best + h
		}

		return texnum
	}

	sys.Fatalf("AllocBlock: full")
	return 0
}

func buildSurfaceDisplayList(mod *model.Model, fa *model.Surface) {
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
		s /= blockWidth * 16

		t = qmath.Dot(&vec, (*qmath.Vec3)(fa.TexInfo.Vecs[1][:])) + fa.TexInfo.Vecs[1][3]
		t -= float32(fa.TextureMins[1])
		t += float32(fa.LightT * 16)
		t += 8
		t /= blockHeight * 16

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

func (r *Renderer) createSurfaceLightmap(surf *model.Surface) {
	smax := (int(surf.Extents[0]) >> 4) + 1
	tmax := (int(surf.Extents[1]) >> 4) + 1

	if smax > blockWidth {
		qerr.Errorf("R_CreateSurfaceLightmap: smax = %d > BLOCK_WIDTH", smax)
	}
	if tmax > blockHeight {
		qerr.Errorf("R_CreateSurfaceLightmap: tmax = %d > BLOCK_HEIGHT", tmax)
	}
	if smax*tmax > maxLightmapSize {
		qerr.Errorf("R_CreateSurfaceLightmap: smax * tmax = %d > MAX_LIGHTMAP_SIZE", smax*tmax)
	}

	surf.LightmapNum = r.allocBlock(smax, tmax, &surf.LightS, &surf.LightT)
	base := surf.LightmapNum * blockWidth * blockHeight * 4
	base += (surf.LightT*blockWidth + surf.LightS) * 4
	r.buildLightmap(surf, r.lightmaps[base:], blockWidth*4, 0)
}

// one interleaved static buffer per model: lit poly verts first, then turb/sky fastpoly verts
func (r *Renderer) buildModelBuffer(m *model.Model) {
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
	if r.numWorldVBs >= protocol.MaxModels {
		return
	}

	verts := make([]vertex, total)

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
	buf := r.createVertexBuffer(verts)
	if buf == nil && !r.NoDisplay {
		return
	}

	vb := &r.worldVBs[r.numWorldVBs]
	r.numWorldVBs++
	vb.surfaces = surfacesKey(m)
	vb.buf = buf
	vb.verts = verts
	vb.numVerts = total
	vb.litVerts = litverts
}

// Builds the lightmap data and vertex buffers for all brush models
func (r *Renderer) buildLightmaps(models []*model.Model) {
	r.lightmapAllocated = [maxLightmaps][blockWidth]int{}

	r.frameCount = 1 // no dlightcache

	r.shutdownWorld()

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
			r.createSurfaceLightmap(&m.Surfaces[i])
			buildSurfaceDisplayList(m, &m.Surfaces[i])
		}
		r.buildModelBuffer(m)
	}

	// create pages for the used slots, first upload sends whole pages
	for i := 0; i < maxLightmaps; i++ {
		if r.lightmapAllocated[i][0] == 0 {
			break // no more used
		}
		r.lightmapPages[i] = r.createDynamicTexture(blockWidth, blockHeight)
		r.lightmapModified[i] = true
		r.lightmapRects[i].l = 0
		r.lightmapRects[i].t = 0
		r.lightmapRects[i].w = blockWidth
		r.lightmapRects[i].h = blockHeight
	}

	r.setSceneUploader(r.uploadLightmaps)
}
