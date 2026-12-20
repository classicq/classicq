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

// gpu_alias.c

import (
	"unsafe"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sdl"
)

const (
	numVertexNormals = 162
	shadeDotQuant    = 64
)

func mat4Scale(m []float32, x, y, z float32) {
	for i := 0; i < 4; i++ {
		m[i] *= x
		m[4+i] *= y
		m[8+i] *= z
	}
}

// ---- sprites ----

func (r *Renderer) spriteFrame(e *Entity) *model.SpriteFrame {
	psprite := e.Model.Extra.(*model.Sprite)
	frame := e.Frame

	if frame >= psprite.NumFrames || frame < 0 {
		console.Printf("R_GetSpriteFrame: no such frame %d\n", frame)
		frame = 0
	}

	if psprite.Frames[frame].Type == model.SpriteFrameSingle {
		return psprite.Frames[frame].Frame
	}

	pspritegroup := psprite.Frames[frame].Group
	pintervals := pspritegroup.Intervals
	numframes := pspritegroup.NumFrames
	fullinterval := pintervals[numframes-1]

	time := float32(r.scene.Time)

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

func (r *Renderer) drawSprite(e *Entity) {
	var right, up qmath.Vec3
	var pointup, pointdown qmath.Vec3
	var firstvert, firstindex uint32

	r.currentEntity = e

	frame := r.spriteFrame(e)
	psprite := e.Model.Extra.(*model.Sprite)

	if psprite.Type == model.SpriteOriented {
		// bullet marks on walls
		qmath.AngleVectors(e.Angles, nil, &right, &up)
	} else if psprite.Type == model.SpriteFacingUpright {
		up = qmath.Vec3{0, 0, 1}
		right[0] = e.Origin[1] - r.ViewOrigin[1]
		right[1] = -(e.Origin[0] - r.ViewOrigin[0])
		right[2] = 0
		right.NormalizeFast()
	} else if psprite.Type == model.SpriteVPParallelUpright {
		up = qmath.Vec3{0, 0, 1}
		right = r.ViewRight
	} else {
		// normal sprite
		up = r.ViewUp
		right = r.ViewRight
	}

	v := r.allocVerts(4, &firstvert)
	if v == nil {
		return
	}
	idx := r.allocIndices(6, &firstindex)
	if idx == nil {
		return
	}

	pointdown = qmath.MA(e.Origin, frame.Down, up)
	pointup = qmath.MA(e.Origin, frame.Up, up)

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

	r.addBatch(pipeTexAlphaTest, frame.Tex, nil, r.dynamicVertexBuffer(), firstindex, 6, r.viewProj[:])
}

// ---- alias models ----

func (r *Renderer) aliasFullLight(mod *model.Model) {
	if mod.Hint == model.HintThunderbolt ||
		mod.Hint == model.HintFlame ||
		(mod.Hint == model.HintPlayer && qtext.Bound(0, FullbrightSkins.Float(), r.scene.FullbrightSkins) != 0) {
		r.fullLight = true
	} else {
		r.fullLight = false
	}
}

func (r *Renderer) aliasLighting(ent *Entity) {
	var dist qmath.Vec3

	clmodel := ent.Model

	// make thunderbolt and torches full light
	if clmodel.Hint == model.HintThunderbolt {
		r.ambientLight = 60 + 150*qtext.Bound(0, shaftLight.Float(), 1)
		r.shadeLight = 0
		return
	} else if clmodel.Hint == model.HintFlame {
		r.ambientLight = 255
		r.shadeLight = 0
		return
	}

	r.ambientLight = float32(r.lightPoint(ent.Origin))
	r.shadeLight = r.ambientLight

	for i := uint(0); i < MaxLights/32; i++ {
		if r.scene.ActiveLights[i] != 0 {
			for j := uint(0); j < 32; j++ {
				if r.scene.ActiveLights[i]&(1<<j) != 0 && i*32+j < MaxLights {
					lnum := int(i*32 + j)

					dist = qmath.Sub(ent.Origin, r.scene.Lights[lnum].Origin)
					add := r.scene.Lights[lnum].Radius - dist.Length()

					if add > 0 {
						r.ambientLight += add
					}
				}
			}
		}
	}

	// clamp lighting so it doesn't overbright as much
	if r.ambientLight > 128 {
		r.ambientLight = 128
	}
	if r.ambientLight+r.shadeLight > 192 {
		r.shadeLight = 192 - r.ambientLight
	}

	// always give the gun some light
	if ent.Flags&FlagWeaponModel != 0 && r.ambientLight < 24 {
		r.ambientLight, r.shadeLight = 24, 24
	}

	// never allow players to go totally black
	if clmodel.Hint == model.HintPlayer {
		if r.ambientLight < 8 {
			r.ambientLight, r.shadeLight = 8, 8
		}

		fbskins := qtext.Bound(0, FullbrightSkins.Float(), r.scene.FullbrightSkins)
		if fbskins != 0 {
			r.ambientLight = max(r.ambientLight, 8+fbskins*120)
			r.shadeLight = max(r.shadeLight, 8+fbskins*120)
		}
	}

	minlight := float32(r.scene.MinLight)

	if r.ambientLight < minlight {
		r.ambientLight, r.shadeLight = minlight, minlight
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

func (r *Renderer) drawAlias(ent *Entity) {
	var mins, maxs qmath.Vec3
	var firstvert, firstindex uint32
	var entmatrix, mvp [16]float32

	r.currentEntity = ent

	clmodel := ent.Model
	paliashdr := ent.Model.LoadExtra().(*model.Alias)

	if ent.Frame >= paliashdr.NumFrames || ent.Frame < 0 {
		console.DPrintf("R_DrawAliasModel: no such frame %d\n", ent.Frame)
		ent.Frame = 0
	}
	if ent.OldFrame >= paliashdr.NumFrames || ent.OldFrame < 0 {
		console.DPrintf("R_DrawAliasModel: no such oldframe %d\n", ent.OldFrame)
		ent.OldFrame = 0
	}

	frame := &paliashdr.Frames[ent.Frame]
	oldframe := &paliashdr.Frames[ent.OldFrame]

	if lerpFrames.Float() == 0 || ent.FrameLerp < 0 || ent.OldFrame == ent.Frame {
		r.frameLerp = 1.0
	} else {
		r.frameLerp = min(ent.FrameLerp, 1)
	}

	// culling
	if ent.Flags&FlagWeaponModel == 0 {
		if ent.Angles[0] != 0 || ent.Angles[1] != 0 || ent.Angles[2] != 0 {
			if r.CullSphere(ent.Origin, max(oldframe.Radius, frame.Radius)) {
				return
			}
		} else {
			if r.frameLerp == 1 {
				mins = qmath.Add(ent.Origin, frame.BBoxMin)
				maxs = qmath.Add(ent.Origin, frame.BBoxMax)
			} else {
				for i := 0; i < 3; i++ {
					mins[i] = ent.Origin[i] + min(oldframe.BBoxMin[i], frame.BBoxMin[i])
					maxs[i] = ent.Origin[i] + max(oldframe.BBoxMax[i], frame.BBoxMax[i])
				}
			}
			if r.cullBox(mins, maxs) {
				return
			}
		}
	}

	r.aliasFullLight(clmodel)
	r.aliasLighting(ent)

	r.shadeDots = &vertexNormalDots[int(float64(ent.Angles[1])*(shadeDotQuant/360.0))&(shadeDotQuant-1)]

	r.aliasPolys += paliashdr.NumTris

	// entity transform, same order as the glTranslatef/glRotatef sequence
	mat4Identity(entmatrix[:])
	mat4Translate(entmatrix[:], ent.Origin[0], ent.Origin[1], ent.Origin[2])
	mat4RotateZ(entmatrix[:], ent.Angles[1])
	mat4RotateY(entmatrix[:], -ent.Angles[0])
	mat4RotateX(entmatrix[:], ent.Angles[2])

	if clmodel.Hint == model.HintEyes {
		// double size of eyes, since they are really hard to see in gl
		mat4Translate(entmatrix[:], paliashdr.ScaleOrigin[0], paliashdr.ScaleOrigin[1], paliashdr.ScaleOrigin[2]-30)
		mat4Scale(entmatrix[:], paliashdr.Scale[0]*2, paliashdr.Scale[1]*2, paliashdr.Scale[2]*2)
	} else if ent.Flags&FlagWeaponModel != 0 {
		scale := float32(0.5 + float64(qtext.Bound(0, ViewModelSize.Float(), 1)/2))
		mat4Translate(entmatrix[:], paliashdr.ScaleOrigin[0], paliashdr.ScaleOrigin[1], paliashdr.ScaleOrigin[2])
		mat4Scale(entmatrix[:], paliashdr.Scale[0]*scale, paliashdr.Scale[1], paliashdr.Scale[2])
	} else {
		mat4Translate(entmatrix[:], paliashdr.ScaleOrigin[0], paliashdr.ScaleOrigin[1], paliashdr.ScaleOrigin[2])
		mat4Scale(entmatrix[:], paliashdr.Scale[0], paliashdr.Scale[1], paliashdr.Scale[2])
	}

	mat4Multiply(r.viewProj[:], entmatrix[:], mvp[:])

	anim := int(r.scene.Time*10) & 3
	skinnum := ent.SkinNum
	if skinnum >= paliashdr.NumSkins || skinnum < 0 {
		console.DPrintf("R_DrawAliasModel: no such skin # %d\n", skinnum)
		skinnum = 0
	}

	texture := paliashdr.Tex[skinnum][anim]
	fbTexture := paliashdr.Fullbright[skinnum][anim]

	var modelalpha float32 = 1
	if ent.Flags&FlagWeaponModel != 0 {
		modelalpha = qtext.Bound(0, DrawViewModel.Float(), 1)
	}

	if ps := ent.Skin; ps != nil {
		skinimp := r.translatedSkin(ps.Skin, uint(ps.TopColor), uint(ps.BottomColor))
		if skinimp != nil {
			texture = skinimp.texNum
			fbTexture = skinimp.fullbrightTexNum
		}
	}

	if r.fullLight || fullbrightModels.Float() == 0 {
		fbTexture = 0
	}

	// pose selection
	pose1 := oldframe.FirstPose
	if oldframe.NumPoses > 1 {
		pose1 += int(r.scene.Time/float64(oldframe.Interval)) % oldframe.NumPoses
	}

	pose2 := frame.FirstPose
	if frame.NumPoses > 1 {
		pose2 += int(r.scene.Time/float64(frame.Interval)) % frame.NumPoses
	}

	numverts := paliashdr.NumVerts
	numindices := uint32(paliashdr.NumTris * 3)

	v := r.allocVerts(uint32(paliashdr.TotalVerts), &firstvert)
	if v == nil {
		return
	}
	idx := r.allocIndices(numindices, &firstindex)
	if idx == nil {
		return
	}

	verts1 := paliashdr.PoseVerts[pose1*numverts:]
	verts2 := paliashdr.PoseVerts[pose2*numverts:]

	alphabyte := byte(qtext.Bound(0, modelalpha*255, 255))

	for i := 0; i < numverts; i++ {
		lerpfrac := r.frameLerp
		if ent.Flags&FlagLimitLerp != 0 {
			if trivertxL2Compare(verts1[i].V, verts2[i].V, r.lerpDistance) {
				lerpfrac = r.frameLerp
			} else {
				lerpfrac = 1
			}
		}

		for k := 0; k < 3; k++ {
			v[i].pos[k] = float32(verts1[i].V[k]) + lerpfrac*float32(int(verts2[i].V[k])-int(verts1[i].V[k]))
		}

		l := float32(float64(shadeInterpolate(r.shadeDots[verts1[i].LightNormalIndex], lerpfrac, r.shadeDots[verts2[i].LightNormalIndex])) / 127.0)
		l = l*r.shadeLight + r.ambientLight
		l = min(l, 255)
		l = max(l, 0)
		lc := byte(l)

		v[i].st[0] = paliashdr.TexCoords[i*2+0]
		v[i].st[1] = paliashdr.TexCoords[i*2+1]
		v[i].lm = [2]float32{}
		v[i].rgba = [4]uint8{lc, lc, lc, alphabyte}
	}

	// duplicated verts for the seam, texcoords carry the +skinwidth/2 shift
	for i := 0; i < int(paliashdr.Collisions); i++ {
		v[numverts+i] = v[paliashdr.CollisionMap[i]]
		v[numverts+i].st[0] = paliashdr.TexCoords[(numverts+i)*2+0]
		v[numverts+i].st[1] = paliashdr.TexCoords[(numverts+i)*2+1]
	}

	for i := 0; i < int(numindices); i++ {
		idx[i] = firstvert + uint32(paliashdr.Indices[i])
	}

	var fbtex *sdl.GPUTexture
	if fbTexture != 0 {
		fbtex = r.lookupTexture(fbTexture, nil)
	}
	var b *batch
	if fbtex != nil {
		b = r.addBatch(pipeAliasFullbright, texture, fbtex, r.dynamicVertexBuffer(), firstindex, numindices, mvp[:])
	} else {
		b = r.addBatch(pipeTexBlend, texture, nil, r.dynamicVertexBuffer(), firstindex, numindices, mvp[:])
	}

	if b != nil && r.viewModelPass {
		b.depthMin = 0.0
		b.depthMax = 0.3
	}
}

// ---- viewmodel ----

func (r *Renderer) drawViewModel() {
	gun := &r.scene.ViewModel
	if drawEntities.Float() == 0 || gun.Model == nil {
		return
	}

	r.currentEntity = gun
	if gun.Flags&FlagLimitLerp != 0 {
		r.lerpDistance = 135
	}

	r.viewModelPass = true
	r.drawAlias(gun)
	r.viewModelPass = false
}

// ---- player skin textures via the GPU texture table ----

// r_skinimp.h
type skinTex struct {
	texNum           int
	fullbrightTexNum int
}

func u32Bytes(s []uint32) []byte {
	if len(s) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&s[0])), len(s)*4)
}

func (r *Renderer) newSolidSkin(colours []float32) *skinTex {
	var tex [4]byte

	tex[0] = byte(colours[0] * 255)
	tex[1] = byte(colours[1] * 255)
	tex[2] = byte(colours[2] * 255)
	tex[3] = 255

	skinimp := &skinTex{}
	skinimp.texNum = r.nextTexNum
	r.nextTexNum++
	skinimp.fullbrightTexNum = 0
	r.setTexture(skinimp.texNum, r.createTextureRGBA(tex[:], 1, 1, 0), 1, 1, prefsForTextureMode())

	return skinimp
}

func (r *Renderer) newPalettedSkin(data []byte, width, height, modulo uint) *skinTex {
	skinmem := make([]uint32, width*height)

	dofullbright := false
	src, dst := 0, 0
	for y := uint(0); y < height; y++ {
		for x := uint(0); x < width; x++ {
			if data[src+int(x)] >= 224 {
				dofullbright = true
			}
			skinmem[dst+int(x)] = r.paletteRGBA[data[src+int(x)]]
		}

		src += int(modulo)
		dst += int(width)
	}

	skinimp := &skinTex{}
	skinimp.texNum = r.nextTexNum
	r.nextTexNum++
	skinimp.fullbrightTexNum = 0
	r.setTexture(skinimp.texNum, r.createTextureRGBA(u32Bytes(skinmem), uint32(width), uint32(height), 0), uint32(width), uint32(height), prefsForTextureMode())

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

		skinimp.fullbrightTexNum = r.nextTexNum
		r.nextTexNum++
		r.setTexture(skinimp.fullbrightTexNum, r.createTextureRGBA(u32Bytes(skinmem), uint32(width), uint32(height), 0), uint32(width), uint32(height), prefsForTextureMode())
	}

	return skinimp
}

func (r *Renderer) newTruecolourSkin(data []byte, width, height uint) *skinTex {
	skinimp := &skinTex{}
	skinimp.texNum = r.nextTexNum
	r.nextTexNum++
	skinimp.fullbrightTexNum = 0
	r.setTexture(skinimp.texNum, r.createTextureRGBA(data, uint32(width), uint32(height), 0), uint32(width), uint32(height), prefsForTextureMode())

	return skinimp
}

func (r *Renderer) freeSkinTex(skinimp *skinTex) {
	r.setTexture(skinimp.texNum, nil, 0, 0, 0)
	if skinimp.fullbrightTexNum != 0 {
		r.setTexture(skinimp.fullbrightTexNum, nil, 0, 0, 0)
	}
}
