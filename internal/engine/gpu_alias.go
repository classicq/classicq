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

// gpu_alias.c

import (
	"unsafe"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sdl"
)

const (
	NUMVERTEXNORMALS = 162
	SHADEDOT_QUANT   = 64
)

var shadedots = &r_avertexnormal_dots[0]

var r_framelerp float32
var r_lerpdistance float32
var shadelight, ambientlight float32
var full_light bool

// viewmodel batches squash depth to 0..0.3 so the gun doesn't poke into walls
var r_viewmodelpass bool

func Mat4_Scale(m []float32, x, y, z float32) {
	for i := 0; i < 4; i++ {
		m[i] *= x
		m[4+i] *= y
		m[8+i] *= z
	}
}

// ---- sprites ----

func R_GetSpriteFrame(e *entity_t) *model.Mspriteframe_t {
	psprite := e.model.Extradata.(*model.Msprite_t)
	frame := e.frame

	if frame >= psprite.Numframes || frame < 0 {
		console.Printf("R_GetSpriteFrame: no such frame %d\n", frame)
		frame = 0
	}

	if psprite.Frames[frame].Type_ == model.SPR_SINGLE {
		return psprite.Frames[frame].Frameptr
	}

	pspritegroup := psprite.Frames[frame].Group
	pintervals := pspritegroup.Intervals
	numframes := pspritegroup.Numframes
	fullinterval := pintervals[numframes-1]

	time := float32(cl.time)

	// intervals are all positive, so no division by 0
	targettime := time - float32(int(time/fullinterval))*fullinterval

	i := 0
	for ; i < numframes-1; i++ {
		if pintervals[i] > targettime {
			break
		}
	}

	return pspritegroup.Frames[i]
}

func R_DrawSpriteModel(e *entity_t) {
	var right, up qmath.Vec3
	var pointup, pointdown qmath.Vec3
	var firstvert, firstindex uint32

	currententity = e

	frame := R_GetSpriteFrame(e)
	psprite := e.model.Extradata.(*model.Msprite_t)

	if psprite.Type_ == model.SPR_ORIENTED {
		// bullet marks on walls
		qmath.AngleVectors(e.angles, nil, &right, &up)
	} else if psprite.Type_ == model.SPR_FACING_UPRIGHT {
		up = qmath.Vec3{0, 0, 1}
		right[0] = e.origin[1] - r_origin[1]
		right[1] = -(e.origin[0] - r_origin[0])
		right[2] = 0
		right.NormalizeFast()
	} else if psprite.Type_ == model.SPR_VP_PARALLEL_UPRIGHT {
		up = qmath.Vec3{0, 0, 1}
		right = vright
	} else {
		// normal sprite
		up = vup
		right = vright
	}

	v := Scene_AllocVerts(4, &firstvert)
	if v == nil {
		return
	}
	idx := Scene_AllocIndices(6, &firstindex)
	if idx == nil {
		return
	}

	pointdown = qmath.MA(e.origin, frame.Down, up)
	pointup = qmath.MA(e.origin, frame.Up, up)

	*(*qmath.Vec3)(&v[0].pos) = qmath.MA(pointdown, frame.Left, right)
	v[0].st = [2]float32{0, 1}

	*(*qmath.Vec3)(&v[1].pos) = qmath.MA(pointup, frame.Left, right)
	v[1].st = [2]float32{0, 0}

	*(*qmath.Vec3)(&v[2].pos) = qmath.MA(pointup, frame.Right, right)
	v[2].st = [2]float32{1, 0}

	*(*qmath.Vec3)(&v[3].pos) = qmath.MA(pointdown, frame.Right, right)
	v[3].st = [2]float32{1, 1}

	for i := 0; i < 4; i++ {
		v[i].lm = [2]float32{}
		v[i].rgba = [4]uint8{255, 255, 255, 255}
	}

	idx[0] = firstvert
	idx[1] = firstvert + 1
	idx[2] = firstvert + 2
	idx[3] = firstvert
	idx[4] = firstvert + 2
	idx[5] = firstvert + 3

	Scene_AddBatch(SCENE_PIPE_TEX_ALPHATEST, frame.Gl_texturenum, nil, GPU_GetDynamicSceneVB(), firstindex, 6, r_viewproj[:])
}

// ---- alias models ----

func R_AliasSetupFullLight(mod *model.Model_t) {
	if mod.Modhint == model.MOD_THUNDERBOLT ||
		mod.Modhint == model.MOD_FLAME ||
		(mod.Modhint == model.MOD_PLAYER && qtext.Bound(0, r_fullbrightSkins.Float(), cl.fbskins) != 0) {
		full_light = true
	} else {
		full_light = false
	}
}

func R_AliasSetupLighting(ent *entity_t) {
	var dist qmath.Vec3

	clmodel := ent.model

	// make thunderbolt and torches full light
	if clmodel.Modhint == model.MOD_THUNDERBOLT {
		ambientlight = 60 + 150*qtext.Bound(0, gl_shaftlight.Float(), 1)
		shadelight = 0
		return
	} else if clmodel.Modhint == model.MOD_FLAME {
		ambientlight = 255
		shadelight = 0
		return
	}

	ambientlight = float32(R_LightPoint(ent.origin))
	shadelight = ambientlight

	for i := uint(0); i < MAX_DLIGHTS/32; i++ {
		if cl_dlight_active[i] != 0 {
			for j := uint(0); j < 32; j++ {
				if cl_dlight_active[i]&(1<<j) != 0 && i*32+j < MAX_DLIGHTS {
					lnum := int(i*32 + j)

					dist = qmath.Sub(ent.origin, cl_dlights[lnum].origin)
					add := cl_dlights[lnum].radius - dist.Length()

					if add > 0 {
						ambientlight += add
					}
				}
			}
		}
	}

	// clamp lighting so it doesn't overbright as much
	if ambientlight > 128 {
		ambientlight = 128
	}
	if ambientlight+shadelight > 192 {
		shadelight = 192 - ambientlight
	}

	// always give the gun some light
	if ent.flags&RF_WEAPONMODEL != 0 && ambientlight < 24 {
		ambientlight, shadelight = 24, 24
	}

	// never allow players to go totally black
	if clmodel.Modhint == model.MOD_PLAYER {
		if ambientlight < 8 {
			ambientlight, shadelight = 8, 8
		}

		fbskins := qtext.Bound(0, r_fullbrightSkins.Float(), cl.fbskins)
		if fbskins != 0 {
			ambientlight = max(ambientlight, 8+fbskins*120)
			shadelight = max(shadelight, 8+fbskins*120)
		}
	}

	minlight := float32(cl.minlight)

	if ambientlight < minlight {
		ambientlight, shadelight = minlight, minlight
	}
}

// VectorL2Compare on packed byte vertices: the squared distance is an int in C
func trivertxL2Compare(v, w [3]byte, m float32) bool {
	d0 := int(v[0]) - int(w[0])
	d1 := int(v[1]) - int(w[1])
	d2 := int(v[2]) - int(w[2])
	return float32(d0*d0+d1*d1+d2*d2) < m*m
}

// FloatInterpolate on shade table bytes
func shadeInterpolate(f1 byte, frac float32, f2 byte) float32 {
	return float32(f1) + frac*float32(int(f2)-int(f1))
}

func R_DrawAliasModel(ent *entity_t) {
	var mins, maxs qmath.Vec3
	var firstvert, firstindex uint32
	var entmatrix, mvp [16]float32

	currententity = ent

	clmodel := ent.model
	paliashdr := model.Mod_Extradata(ent.model).(*model.Aliashdr_t)

	if ent.frame >= paliashdr.Numframes || ent.frame < 0 {
		console.DPrintf("R_DrawAliasModel: no such frame %d\n", ent.frame)
		ent.frame = 0
	}
	if ent.oldframe >= paliashdr.Numframes || ent.oldframe < 0 {
		console.DPrintf("R_DrawAliasModel: no such oldframe %d\n", ent.oldframe)
		ent.oldframe = 0
	}

	frame := &paliashdr.Frames[ent.frame]
	oldframe := &paliashdr.Frames[ent.oldframe]

	if r_lerpframes.Float() == 0 || ent.framelerp < 0 || ent.oldframe == ent.frame {
		r_framelerp = 1.0
	} else {
		r_framelerp = min(ent.framelerp, 1)
	}

	// culling
	if ent.flags&RF_WEAPONMODEL == 0 {
		if ent.angles[0] != 0 || ent.angles[1] != 0 || ent.angles[2] != 0 {
			if R_CullSphere(ent.origin, max(oldframe.Radius, frame.Radius)) {
				return
			}
		} else {
			if r_framelerp == 1 {
				mins = qmath.Add(ent.origin, frame.Bboxmin)
				maxs = qmath.Add(ent.origin, frame.Bboxmax)
			} else {
				for i := 0; i < 3; i++ {
					mins[i] = ent.origin[i] + min(oldframe.Bboxmin[i], frame.Bboxmin[i])
					maxs[i] = ent.origin[i] + max(oldframe.Bboxmax[i], frame.Bboxmax[i])
				}
			}
			if R_CullBox(mins, maxs) {
				return
			}
		}
	}

	R_AliasSetupFullLight(clmodel)
	R_AliasSetupLighting(ent)

	shadedots = &r_avertexnormal_dots[int(float64(ent.angles[1])*(SHADEDOT_QUANT/360.0))&(SHADEDOT_QUANT-1)]

	c_alias_polys += paliashdr.Numtris

	// entity transform, same order as the glTranslatef/glRotatef sequence
	Mat4_Identity(entmatrix[:])
	Mat4_Translate(entmatrix[:], ent.origin[0], ent.origin[1], ent.origin[2])
	Mat4_RotateZ(entmatrix[:], ent.angles[1])
	Mat4_RotateY(entmatrix[:], -ent.angles[0])
	Mat4_RotateX(entmatrix[:], ent.angles[2])

	if clmodel.Modhint == model.MOD_EYES {
		// double size of eyes, since they are really hard to see in gl
		Mat4_Translate(entmatrix[:], paliashdr.Scale_origin[0], paliashdr.Scale_origin[1], paliashdr.Scale_origin[2]-30)
		Mat4_Scale(entmatrix[:], paliashdr.Scale[0]*2, paliashdr.Scale[1]*2, paliashdr.Scale[2]*2)
	} else if ent.flags&RF_WEAPONMODEL != 0 {
		scale := float32(0.5 + float64(qtext.Bound(0, r_viewmodelsize.Float(), 1)/2))
		Mat4_Translate(entmatrix[:], paliashdr.Scale_origin[0], paliashdr.Scale_origin[1], paliashdr.Scale_origin[2])
		Mat4_Scale(entmatrix[:], paliashdr.Scale[0]*scale, paliashdr.Scale[1], paliashdr.Scale[2])
	} else {
		Mat4_Translate(entmatrix[:], paliashdr.Scale_origin[0], paliashdr.Scale_origin[1], paliashdr.Scale_origin[2])
		Mat4_Scale(entmatrix[:], paliashdr.Scale[0], paliashdr.Scale[1], paliashdr.Scale[2])
	}

	Mat4_Multiply(r_viewproj[:], entmatrix[:], mvp[:])

	anim := int(cl.time*10) & 3
	skinnum := ent.skinnum
	if skinnum >= paliashdr.Numskins || skinnum < 0 {
		console.DPrintf("R_DrawAliasModel: no such skin # %d\n", skinnum)
		skinnum = 0
	}

	texture := paliashdr.Gl_texturenum[skinnum][anim]
	fb_texture := paliashdr.Fb_texturenum[skinnum][anim]

	var modelalpha float32 = 1
	if ent.flags&RF_WEAPONMODEL != 0 {
		modelalpha = qtext.Bound(0, cl_drawgun.Float(), 1)
	}

	if ent.scoreboard != nil {
		// C takes the player index from the pointer difference
		for i := 0; i < protocol.MaxClients; i++ {
			if ent.scoreboard != &cl.players[i] {
				continue
			}
			skinimp := Skin_GetTranslation(cl.players[i].skin, uint(cl.players[i].topcolor), uint(cl.players[i].bottomcolor))
			if skinimp != nil {
				texture = skinimp.texid
				fb_texture = skinimp.fbtexid
			}
			break
		}
	}

	if full_light || gl_fb_models.Float() == 0 {
		fb_texture = 0
	}

	// pose selection
	pose1 := oldframe.Firstpose
	if oldframe.Numposes > 1 {
		pose1 += int(cl.time/float64(oldframe.Interval)) % oldframe.Numposes
	}

	pose2 := frame.Firstpose
	if frame.Numposes > 1 {
		pose2 += int(cl.time/float64(frame.Interval)) % frame.Numposes
	}

	numverts := paliashdr.Numverts
	numindices := uint32(paliashdr.Numtris * 3)

	v := Scene_AllocVerts(uint32(paliashdr.Totalverts), &firstvert)
	if v == nil {
		return
	}
	idx := Scene_AllocIndices(numindices, &firstindex)
	if idx == nil {
		return
	}

	verts1 := paliashdr.Realposeverts[pose1*numverts:]
	verts2 := paliashdr.Realposeverts[pose2*numverts:]

	alphabyte := byte(qtext.Bound(0, modelalpha*255, 255))

	for i := 0; i < numverts; i++ {
		lerpfrac := r_framelerp
		if ent.flags&RF_LIMITLERP != 0 {
			if trivertxL2Compare(verts1[i].V, verts2[i].V, r_lerpdistance) {
				lerpfrac = r_framelerp
			} else {
				lerpfrac = 1
			}
		}

		for k := 0; k < 3; k++ {
			v[i].pos[k] = float32(verts1[i].V[k]) + lerpfrac*float32(int(verts2[i].V[k])-int(verts1[i].V[k]))
		}

		l := float32(float64(shadeInterpolate(shadedots[verts1[i].Lightnormalindex], lerpfrac, shadedots[verts2[i].Lightnormalindex])) / 127.0)
		l = l*shadelight + ambientlight
		l = min(l, 255)
		l = max(l, 0)
		lc := byte(l)

		v[i].st[0] = paliashdr.Texcoords[i*2+0]
		v[i].st[1] = paliashdr.Texcoords[i*2+1]
		v[i].lm = [2]float32{}
		v[i].rgba = [4]uint8{lc, lc, lc, alphabyte}
	}

	// duplicated verts for the seam, texcoords carry the +skinwidth/2 shift
	for i := 0; i < int(paliashdr.Collisions); i++ {
		v[numverts+i] = v[paliashdr.Collisionmap[i]]
		v[numverts+i].st[0] = paliashdr.Texcoords[(numverts+i)*2+0]
		v[numverts+i].st[1] = paliashdr.Texcoords[(numverts+i)*2+1]
	}

	for i := 0; i < int(numindices); i++ {
		idx[i] = firstvert + uint32(paliashdr.Indices[i])
	}

	var fbtex *sdl.GPUTexture
	if fb_texture != 0 {
		fbtex = GPU_Texture_Lookup(fb_texture, nil)
	}
	var b *scene_batch_t
	if fbtex != nil {
		b = Scene_AddBatch(SCENE_PIPE_ALIAS_FB, texture, fbtex, GPU_GetDynamicSceneVB(), firstindex, numindices, mvp[:])
	} else {
		b = Scene_AddBatch(SCENE_PIPE_TEX_BLEND, texture, nil, GPU_GetDynamicSceneVB(), firstindex, numindices, mvp[:])
	}

	if b != nil && r_viewmodelpass {
		b.depth_min = 0.0
		b.depth_max = 0.3
	}
}

// ---- viewmodel ----

var r_viewmodel_gun entity_t

func R_DrawViewModel() {
	if r_drawentities.Float() == 0 || cl.viewent.current.ModelIndex == 0 {
		return
	}

	gun := &r_viewmodel_gun
	*gun = entity_t{}
	cent := &cl.viewent
	currententity = gun

	// skip on stale weapon modelindex during map-change
	if cent.current.ModelIndex >= protocol.MaxModels {
		return
	}
	gun.model = cl.model_precache[cent.current.ModelIndex]
	if gun.model == nil {
		return
	}

	gun.origin = cent.current.Origin
	gun.angles = cent.current.Angles
	gun.flags = RF_WEAPONMODEL | RF_NOSHADOW
	if r_lerpmuzzlehack.Float() != 0 {
		if cent.current.ModelIndex != cl_modelindices[mi_vaxe] &&
			cent.current.ModelIndex != cl_modelindices[mi_vbio] &&
			cent.current.ModelIndex != cl_modelindices[mi_vgrap] &&
			cent.current.ModelIndex != cl_modelindices[mi_vknife] &&
			cent.current.ModelIndex != cl_modelindices[mi_vknife2] &&
			cent.current.ModelIndex != cl_modelindices[mi_vmedi] &&
			cent.current.ModelIndex != cl_modelindices[mi_vspan] {
			gun.flags |= RF_LIMITLERP
			r_lerpdistance = 135
		}
	}

	gun.frame = cent.current.Frame
	if cent.frametime >= 0 && cent.frametime <= cl.time {
		gun.oldframe = cent.oldframe
		gun.framelerp = float32((cl.time - cent.frametime) * 10)
	} else {
		gun.oldframe = gun.frame
		gun.framelerp = -1
	}

	r_viewmodelpass = true
	R_DrawAliasModel(gun)
	r_viewmodelpass = false
}

// ---- player skin textures via the GPU texture table ----

// r_skinimp.h
type SkinImp struct {
	texid   int
	fbtexid int
}

func u32Bytes(s []uint32) []byte {
	if len(s) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&s[0])), len(s)*4)
}

func SkinImp_CreateSolidColour(colours []float32) *SkinImp {
	var tex [4]byte

	tex[0] = byte(colours[0] * 255)
	tex[1] = byte(colours[1] * 255)
	tex[2] = byte(colours[2] * 255)
	tex[3] = 255

	skinimp := &SkinImp{}
	skinimp.texid = texture_extension_number
	texture_extension_number++
	skinimp.fbtexid = 0
	GPU_Texture_Set(skinimp.texid, GPU_CreateTextureRGBA(tex[:], 1, 1, 0), 1, 1, GPU_PrefsForTexturemode())

	return skinimp
}

func SkinImp_CreateTexturePaletted(data []byte, width, height, modulo uint) *SkinImp {
	skinmem := make([]uint32, width*height)

	dofullbright := false
	src, dst := 0, 0
	for y := uint(0); y < height; y++ {
		for x := uint(0); x < width; x++ {
			if data[src+int(x)] >= 224 {
				dofullbright = true
			}
			skinmem[dst+int(x)] = d_8to24table[data[src+int(x)]]
		}

		src += int(modulo)
		dst += int(width)
	}

	skinimp := &SkinImp{}
	skinimp.texid = texture_extension_number
	texture_extension_number++
	skinimp.fbtexid = 0
	GPU_Texture_Set(skinimp.texid, GPU_CreateTextureRGBA(u32Bytes(skinmem), uint32(width), uint32(height), 0), uint32(width), uint32(height), GPU_PrefsForTexturemode())

	if dofullbright {
		src, dst = 0, 0
		for y := uint(0); y < height; y++ {
			for x := uint(0); x < width; x++ {
				if data[src+int(x)] < 224 {
					skinmem[dst+int(x)] = 0
				}
			}

			src += int(modulo)
			dst += int(width)
		}

		skinimp.fbtexid = texture_extension_number
		texture_extension_number++
		GPU_Texture_Set(skinimp.fbtexid, GPU_CreateTextureRGBA(u32Bytes(skinmem), uint32(width), uint32(height), 0), uint32(width), uint32(height), GPU_PrefsForTexturemode())
	}

	return skinimp
}

func SkinImp_CreateTextureTruecolour(data []byte, width, height uint) *SkinImp {
	skinimp := &SkinImp{}
	skinimp.texid = texture_extension_number
	texture_extension_number++
	skinimp.fbtexid = 0
	GPU_Texture_Set(skinimp.texid, GPU_CreateTextureRGBA(data, uint32(width), uint32(height), 0), uint32(width), uint32(height), GPU_PrefsForTexturemode())

	return skinimp
}

func SkinImp_Destroy(skinimp *SkinImp) {
	GPU_Texture_Set(skinimp.texid, nil, 0, 0, 0)
	if skinimp.fbtexid != 0 {
		GPU_Texture_Set(skinimp.fbtexid, nil, 0, 0, 0)
	}
}
