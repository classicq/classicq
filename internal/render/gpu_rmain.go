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
	"math"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/sys"
)

// gpu_rmain.c: 3D frame setup for the SDL_GPU renderer; records scene work, no GPU calls here

// ---- matrix helpers, column-major GL layout ----

func Mat4_Identity(m []float32) {
	for i := range m[:16] {
		m[i] = 0
	}
	m[0], m[5], m[10], m[15] = 1, 1, 1, 1
}

func Mat4_Multiply(a, b, out []float32) {
	var tmp [16]float32

	for col := 0; col < 4; col++ {
		for row := 0; row < 4; row++ {
			tmp[col*4+row] = a[0*4+row]*b[col*4+0] +
				a[1*4+row]*b[col*4+1] +
				a[2*4+row]*b[col*4+2] +
				a[3*4+row]*b[col*4+3]
		}
	}

	copy(out[:16], tmp[:])
}

func Mat4_Translate(m []float32, x, y, z float32) {
	m[12] += m[0]*x + m[4]*y + m[8]*z
	m[13] += m[1]*x + m[5]*y + m[9]*z
	m[14] += m[2]*x + m[6]*y + m[10]*z
	m[15] += m[3]*x + m[7]*y + m[11]*z
}

// Rotate* multiply in place like glRotatef, m = m * R

func Mat4_RotateX(m []float32, deg float32) {
	c := float32(math.Cos(float64(deg) * (float64(math.Pi) / 180.0)))
	s := float32(math.Sin(float64(deg) * (float64(math.Pi) / 180.0)))

	for i := 0; i < 4; i++ {
		t := m[4+i]
		m[4+i] = t*c + m[8+i]*s
		m[8+i] = m[8+i]*c - t*s
	}
}

func Mat4_RotateY(m []float32, deg float32) {
	c := float32(math.Cos(float64(deg) * (float64(math.Pi) / 180.0)))
	s := float32(math.Sin(float64(deg) * (float64(math.Pi) / 180.0)))

	for i := 0; i < 4; i++ {
		t := m[i]
		m[i] = t*c - m[8+i]*s
		m[8+i] = t*s + m[8+i]*c
	}
}

func Mat4_RotateZ(m []float32, deg float32) {
	c := float32(math.Cos(float64(deg) * (float64(math.Pi) / 180.0)))
	s := float32(math.Sin(float64(deg) * (float64(math.Pi) / 180.0)))

	for i := 0; i < 4; i++ {
		t := m[i]
		m[i] = t*c + m[4+i]*s
		m[4+i] = m[4+i]*c - t*s
	}
}

// ---- culling ----

// Returns true if the box is completely outside the frustum
func (r *Renderer) R_CullBox(mins, maxs qmath.Vec3) bool {
	for i := 0; i < 4; i++ {
		if r.frustum[i].BoxSide(mins, maxs) == 2 {
			return true
		}
	}
	return false
}

// Returns true if the sphere is completely outside the frustum
func (r *Renderer) R_CullSphere(centre qmath.Vec3, radius float32) bool {
	for i := 0; i < 4; i++ {
		if r.frustum[i].Diff(&centre) <= -radius {
			return true
		}
	}

	return false
}

func SignbitsForPlane(out *qmath.Plane) int {
	// for fast box on planeside test
	bits := 0
	for j := 0; j < 3; j++ {
		if out.Normal[j] < 0 {
			bits |= 1 << j
		}
	}
	return bits
}

func (r *Renderer) R_SetFrustum() {
	// rotate VPN right by FOV_X/2 degrees
	r.frustum[0].Normal = qmath.RotateAround(r.Vup, r.Vpn, -(90 - r.r_scene.View.Fov_x/2))
	// rotate VPN left by FOV_X/2 degrees
	r.frustum[1].Normal = qmath.RotateAround(r.Vup, r.Vpn, 90-r.r_scene.View.Fov_x/2)
	// rotate VPN up by FOV_Y/2 degrees
	r.frustum[2].Normal = qmath.RotateAround(r.Vright, r.Vpn, 90-r.r_scene.View.Fov_y/2)
	// rotate VPN down by FOV_Y/2 degrees
	r.frustum[3].Normal = qmath.RotateAround(r.Vright, r.Vpn, -(90 - r.r_scene.View.Fov_y/2))

	for i := 0; i < 4; i++ {
		r.frustum[i].Type = model.PlaneAnyZ
		r.frustum[i].Dist = qmath.Dot(&r.R_origin, &r.frustum[i].Normal)
		r.frustum[i].SignBits = byte(SignbitsForPlane(&r.frustum[i]))
	}
}

// ---- lights ----

func (r *Renderer) R_AnimateLight() {
	// light animations : 'm' is normal light, 'a' is no light, 'z' is double bright
	i := int(r.r_scene.Time * 10)
	for j := 0; j < protocol.MaxLightStyles; j++ {
		if r.r_scene.LightStyles[j].Length == 0 {
			r.d_lightstylevalue[j] = 256
			continue
		}

		k := i % r.r_scene.LightStyles[j].Length
		k = int(r.r_scene.LightStyles[j].Map_[k]) - 'a'
		k = k * 22
		r.d_lightstylevalue[j] = k
	}
}

func (r *Renderer) R_MarkLights(mod *model.Model, light *Dlight_t, bit int, nodenum uint32) {
	if nodenum >= uint32(mod.NumNodes) {
		return
	}

	node := &mod.Nodes[nodenum]

	splitplane := &mod.Planes[node.PlaneNum]
	dist := splitplane.Diff(&light.Origin)

	if dist > light.Radius {
		r.R_MarkLights(mod, light, bit, node.Children[0])
		return
	}
	if dist < -light.Radius {
		r.R_MarkLights(mod, light, bit, node.Children[1])
		return
	}

	dlightframecount := r.r_dlightframecount

	// mark the polygons
	for i := uint32(0); i < node.NumSurfaces; i++ {
		surf := &r.r_worldmodel.Surfaces[node.FirstSurface+i]
		if surf.DlightFrame != dlightframecount {
			surf.DlightBits = 0
			surf.DlightFrame = dlightframecount
		}
		surf.DlightBits |= bit
	}

	r.R_MarkLights(mod, light, bit, node.Children[0])
	r.R_MarkLights(mod, light, bit, node.Children[1])
}

func (r *Renderer) R_PushDlights() {
	if Gl_flashblend.Float() != 0 {
		return
	}

	r.r_dlightframecount = r.r_framecount + 1 // because the count hasn't advanced yet for this frame

	for i := uint(0); i < MAX_DLIGHTS/32; i++ {
		if r.r_scene.ActiveLights[i] != 0 {
			for j := uint(0); j < 32; j++ {
				if (r.r_scene.ActiveLights[i]&(1<<j)) != 0 && i*32+j < MAX_DLIGHTS {
					l := &r.r_scene.Lights[i*32+j]

					// C shifts a 32-bit int by up to 63 here, x86 masks the count to 5 bits
					r.R_MarkLights(r.r_worldmodel, l, 1<<((i*32+j)&31), 0)
				}
			}
		}
	}
}

func (r *Renderer) RecursiveLightPoint(mod *model.Model, color *qmath.Vec3, nodenum uint32, start, end qmath.Vec3) bool {
	var node *model.Node
	var plane *qmath.Plane
	var front, back float32
	var mid qmath.Vec3

	for {
		if nodenum >= uint32(mod.NumNodes) {
			return false // didn't hit anything
		}

		node = &mod.Nodes[nodenum]

		plane = &mod.Planes[node.PlaneNum]

		// calculate mid point
		if plane.Type < 3 {
			front = start[plane.Type] - plane.Dist
			back = end[plane.Type] - plane.Dist
		} else {
			front = qmath.Dot(&start, &plane.Normal) - plane.Dist
			back = qmath.Dot(&end, &plane.Normal) - plane.Dist
		}
		// optimized recursion
		if (back < 0) != (front < 0) {
			break
		}
		nodenum = node.Children[qmath.Btoi(front < 0)]
	}

	frac := front / (front - back)
	mid[0] = start[0] + (end[0]-start[0])*frac
	mid[1] = start[1] + (end[1]-start[1])*frac
	mid[2] = start[2] + (end[2]-start[2])*frac

	// go down front side
	if r.RecursiveLightPoint(mod, color, node.Children[qmath.Btoi(front < 0)], start, mid) {
		return true // hit something
	}

	// check for impact on this node
	for i := uint32(0); i < node.NumSurfaces; i++ {
		surf := &r.r_worldmodel.Surfaces[node.FirstSurface+i]
		if r.r_worldmodel.SurfFlags[node.FirstSurface+i]&model.SurfDrawTiled != 0 {
			continue // no lightmaps
		}
		ds := int(qmath.Dot(&mid, (*qmath.Vec3)(surf.TexInfo.Vecs[0][:])) + surf.TexInfo.Vecs[0][3])
		dt := int(qmath.Dot(&mid, (*qmath.Vec3)(surf.TexInfo.Vecs[1][:])) + surf.TexInfo.Vecs[1][3])
		if ds < int(surf.TextureMins[0]) || dt < int(surf.TextureMins[1]) {
			continue
		}

		ds -= int(surf.TextureMins[0])
		dt -= int(surf.TextureMins[1])

		if ds > int(surf.Extents[0]) || dt > int(surf.Extents[1]) {
			continue
		}

		if surf.Samples != nil {
			// enhanced to interpolate lighting
			var r00, g00, b00, r01, g01, b01, r10, g10, b10, r11, g11, b11 int
			dsfrac := ds & 15
			dtfrac := dt & 15
			line3 := ((int(surf.Extents[0]) >> 4) + 1) * 3
			lightmap := ((dt>>4)*((int(surf.Extents[0])>>4)+1) + (ds >> 4)) * 3 // LordHavoc: *3 for color

			for maps := 0; maps < model.MaxLightmaps && surf.Styles[maps] != 255; maps++ {
				lm := surf.Samples[lightmap:]
				scale := float32(float64(r.d_lightstylevalue[surf.Styles[maps]]) * 1.0 / 256.0)
				r00 = int(float32(r00) + float32(lm[0])*scale)
				g00 = int(float32(g00) + float32(lm[1])*scale)
				b00 = int(float32(b00) + float32(lm[2])*scale)

				r01 = int(float32(r01) + float32(lm[3])*scale)
				g01 = int(float32(g01) + float32(lm[4])*scale)
				b01 = int(float32(b01) + float32(lm[5])*scale)

				r10 = int(float32(r10) + float32(lm[line3+0])*scale)
				g10 = int(float32(g10) + float32(lm[line3+1])*scale)
				b10 = int(float32(b10) + float32(lm[line3+2])*scale)

				r11 = int(float32(r11) + float32(lm[line3+3])*scale)
				g11 = int(float32(g11) + float32(lm[line3+4])*scale)
				b11 = int(float32(b11) + float32(lm[line3+5])*scale)

				lightmap += ((int(surf.Extents[0]) >> 4) + 1) * ((int(surf.Extents[1]) >> 4) + 1) * 3 // LordHavoc: *3 for colored lighting
			}
			color[0] += float32((((((((r11 - r10) * dsfrac) >> 4) + r10) - ((((r01 - r00) * dsfrac) >> 4) + r00)) * dtfrac) >> 4) +
				((((r01 - r00) * dsfrac) >> 4) + r00))
			color[1] += float32((((((((g11 - g10) * dsfrac) >> 4) + g10) - ((((g01 - g00) * dsfrac) >> 4) + g00)) * dtfrac) >> 4) +
				((((g01 - g00) * dsfrac) >> 4) + g00))
			color[2] += float32((((((((b11 - b10) * dsfrac) >> 4) + b10) - ((((b01 - b00) * dsfrac) >> 4) + b00)) * dtfrac) >> 4) +
				((((b01 - b00) * dsfrac) >> 4) + b00))
		}
		return true // success
	}
	// go down back side
	return r.RecursiveLightPoint(mod, color, node.Children[qmath.Btoi(front >= 0)], mid, end)
}

func (r *Renderer) R_LightPoint(p qmath.Vec3) int {
	var end qmath.Vec3

	if r.r_worldmodel.LightData == nil {
		return 255
	}

	end[0] = p[0]
	end[1] = p[1]
	end[2] = p[2] - 2048

	r.lightcolor[0], r.lightcolor[1], r.lightcolor[2] = 0, 0, 0
	r.RecursiveLightPoint(r.r_worldmodel, &r.lightcolor, 0, p, end)
	return int(float64(r.lightcolor[0]+r.lightcolor[1]+r.lightcolor[2]) / 3.0)
}

// ---- frame setup ----

func (r *Renderer) R_SetupFrame() {
	var testorigin qmath.Vec3

	// don't allow cheats in multiplayer
	r_fullbright.SetFloatRaw(0)
	r_lightmap.SetFloatRaw(0)

	r.R_AnimateLight()

	r.r_framecount++

	// build the transformation matrix for the given view angles
	r.R_origin = r.r_scene.View.Vieworg
	qmath.AngleVectors(r.r_scene.View.Viewangles, &r.Vpn, &r.Vright, &r.Vup)

	// current viewleaf
	r.r_oldviewleaf = r.r_viewleaf
	r.r_oldviewleaf2 = r.r_viewleaf2

	r.r_viewleaf = r.r_worldmodel.PointInLeaf(r.R_origin)
	r.r_viewleaf2 = nil

	// check above and below so crossing solid water doesn't draw wrong
	if r.r_viewleaf.Contents <= model.ContentsWater && r.r_viewleaf.Contents >= model.ContentsLava {
		// look up a bit
		testorigin = r.R_origin
		testorigin[2] += 10
		leaf := r.r_worldmodel.PointInLeaf(testorigin)
		if leaf.Contents == model.ContentsEmpty {
			r.r_viewleaf2 = leaf
		}
	} else if r.r_viewleaf.Contents == model.ContentsEmpty {
		// look down a bit
		testorigin = r.R_origin
		testorigin[2] -= 10
		leaf := r.r_worldmodel.PointInLeaf(testorigin)
		if leaf.Contents <= model.ContentsWater && leaf.Contents >= model.ContentsLava {
			r.r_viewleaf2 = leaf
		}
	}

	r.R_cache_thrash = false

	r.c_brush_polys = 0
	r.c_alias_polys = 0
}

// projection and view matrices, replaces R_SetupGL
func (r *Renderer) R_SetupScene() {
	var proj, glproj, view [16]float32
	var vp [4]int

	// viewport, top-left origin for SDL_GPU
	x := r.r_scene.View.Vrect.X * r.Glwidth / int(r.Vid.Conwidth)
	x2 := (r.r_scene.View.Vrect.X + r.r_scene.View.Vrect.Width) * r.Glwidth / int(r.Vid.Conwidth)
	y := r.r_scene.View.Vrect.Y * r.Glheight / int(r.Vid.Conheight)
	y2 := (r.r_scene.View.Vrect.Y + r.r_scene.View.Vrect.Height) * r.Glheight / int(r.Vid.Conheight)
	w := x2 - x
	h := y2 - y

	r.Scene_SetViewport(float32(x), float32(y), float32(w), float32(h))

	aspect := float32(r.r_scene.View.Vrect.Width) / float32(r.r_scene.View.Vrect.Height)
	farclip := max(int(r_farclip.Float()), 4096)
	znear := float32(4)
	zfar := float32(farclip)
	f := float32(1 / math.Tan(float64(r.r_scene.View.Fov_y)*math.Pi/360.0))

	// projection, clip-space depth 0..1
	proj[0] = f / aspect
	proj[5] = f
	proj[10] = zfar / (znear - zfar)
	proj[11] = -1
	proj[14] = znear * zfar / (znear - zfar)

	// view, rotation rows vright / vup / -vpn
	Mat4_Identity(view[:])
	view[0], view[4], view[8] = r.Vright[0], r.Vright[1], r.Vright[2]
	view[1], view[5], view[9] = r.Vup[0], r.Vup[1], r.Vup[2]
	view[2], view[6], view[10] = -r.Vpn[0], -r.Vpn[1], -r.Vpn[2]
	view[12] = -qmath.Dot(&r.Vright, &r.r_scene.View.Vieworg)
	view[13] = -qmath.Dot(&r.Vup, &r.r_scene.View.Vieworg)
	view[14] = qmath.Dot(&r.Vpn, &r.r_scene.View.Vieworg)

	Mat4_Multiply(proj[:], view[:], r.r_viewproj[:])

	// GL-convention projection and bottom-left viewport for qglProject
	glproj = proj
	glproj[10] = -(zfar + znear) / (zfar - znear)
	glproj[14] = -2 * zfar * znear / (zfar - znear)

	vp[0] = x
	vp[1] = r.Glheight - (y + h)
	vp[2] = w
	vp[3] = h
	r.GPU_SetSceneMatrices(view[:], glproj[:], vp[:])
}

// ---- entities ----

func (r *Renderer) R_DrawEntitiesOnList(list []Entity_t) {
	if r_drawentities.Float() == 0 || len(list) == 0 {
		return
	}

	for i := range list {
		r.currententity = &list[i]
		switch r.currententity.Model.Type {
		case model.TypeBrush:
			r.R_DrawBrushModel(r.currententity)
		case model.TypeAlias:
			r.R_DrawAliasModel(r.currententity)
		case model.TypeSprite:
			r.R_DrawSpriteModel(r.currententity)
		}
	}
}

// ---- screen blends, post shader handles both ----

func R_PolyBlend() {
}

func R_BrightenScreen() {
}

// ---- frame entry ----

func (r *Renderer) R_RenderView(scene *Scene) {
	var time1, time2 float64

	r.r_scene = scene

	r.R_PushDlights()

	if r.r_worldentity.Model == nil || r.r_worldmodel == nil {
		sys.Fatalf("R_RenderView: NULL worldmodel")
	}

	if r_speeds.Float() != 0 {
		time1 = sys.Seconds()
		r.c_brush_polys = 0
		r.c_alias_polys = 0
	}

	// no R_Clear, the scene pass clears its targets

	r.R_SetupFrame()

	r.R_SetFrustum()

	r.R_SetupScene()

	r.R_MarkLeaves() // done here so we know if we're in water

	r.R_DrawWorld() // adds static entities to the list

	r.R_DrawEntitiesOnList(r.r_scene.Entities)
	r.R_DrawEntitiesOnList(r.r_scene.Alpha)

	r.R_DrawWaterSurfaces()

	r.R_RenderDlights()
	r.R_DrawParticles()

	r.R_DrawViewModel()

	if r_speeds.Float() != 0 {
		time2 = sys.Seconds()
		console.Printf("%3d ms  %4d wpoly %4d epoly\n", int((time2-time1)*1000), r.c_brush_polys, r.c_alias_polys)
	}
}

// ---- lifecycle ----

func (r *Renderer) R_Init() int {
	r.R_Texture_Init()

	if r.R_InitParticles() == 0 {
		return 0
	}

	return 1
}

func (r *Renderer) R_InitGL() {
	r.Classic_LoadParticleTextures()
	r.R_InitOtherTextures()
}

func (r *Renderer) R_Shutdown() {
	r.World_Shutdown()
	r.R_ShutdownParticles()
	r.R_Texture_Shutdown()
}

// R_ClearMap forgets the world of the map the client has left.
func (r *Renderer) R_ClearMap() {
	r.r_worldmodel = nil
}

func (r *Renderer) R_PreMapLoad() {
	if gl_lightmode.Float() == 0 {
		r.lightmode = 0
	} else {
		r.lightmode = 2
	}
}

// R_NewMap takes the world of the map the client has loaded and builds
// what drawing needs for every brush model in models.
func (r *Renderer) R_NewMap(world *model.Model, models []*model.Model) {
	r.r_worldmodel = world

	for i := 0; i < 256; i++ {
		r.d_lightstylevalue[i] = 264 // normal light value
	}

	r.r_worldentity = Entity_t{}
	r.r_worldentity.Model = r.r_worldmodel

	r.r_leafefrags = make([]*efrag_t, len(r.r_worldmodel.Leafs))

	r.r_viewleaf = nil
	r.R_ClearParticles()

	r.R_BuildLightmaps(models)

	for i := 0; i < r.r_worldmodel.NumTextures; i++ {
		if r.r_worldmodel.Textures[i] == nil {
			continue
		}
		for waterline := 0; waterline < 2; waterline++ {
			r.r_worldmodel.Textures[i].Chain[waterline] = nil
			r.r_worldmodel.Textures[i].ChainTail[waterline] = &r.r_worldmodel.Textures[i].Chain[waterline]
		}
	}
}
