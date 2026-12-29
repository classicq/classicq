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
	for i := range 4 {
		m[i] *= x
		m[4+i] *= y
		m[8+i] *= z
	}
}

func (r *Renderer) spriteFrame(e *Entity) *model.SpriteFrame {
	sprite := e.Model.Sprite()
	frame := e.Frame

	if frame >= sprite.NumFrames || frame < 0 {
		console.Printf("Sprite has no frame %d\n", frame)
		frame = 0
	}

	if sprite.Frames[frame].Type == model.SpriteFrameSingle {
		return sprite.Frames[frame].Frame
	}

	group := sprite.Frames[frame].Group
	intervals := group.Intervals
	numFrames := group.NumFrames
	fullInterval := intervals[numFrames-1]

	time := float32(r.scene.Time)

	// no division by 0 because intervals are all positive
	targetTime := time - float32(int(time/fullInterval))*fullInterval

	i := 0
	for ; i < numFrames-1; i++ {
		if intervals[i] > targetTime {
			break
		}
	}

	return group.Frames[i]
}

func (r *Renderer) drawSprite(e *Entity) {
	r.currentEntity = e

	frame := r.spriteFrame(e)
	sprite := e.Model.Sprite()

	var right, up qmath.Vec3
	if sprite.Type == model.SpriteOriented {
		// bullet marks on walls
		qmath.AngleVectors(e.Angles, nil, &right, &up)
	} else if sprite.Type == model.SpriteFacingUpright {
		up = qmath.Vec3{0, 0, 1}
		right[0] = e.Origin[1] - r.ViewOrigin[1]
		right[1] = -(e.Origin[0] - r.ViewOrigin[0])
		right[2] = 0
		right.NormalizeFast()
	} else if sprite.Type == model.SpriteVPParallelUpright {
		up = qmath.Vec3{0, 0, 1}
		right = r.ViewRight
	} else {
		// normal sprite
		up = r.ViewUp
		right = r.ViewRight
	}

	var firstVert uint32
	v := r.allocVerts(4, &firstVert)
	if v == nil {
		return
	}
	var firstIndex uint32
	idx := r.allocIndices(6, &firstIndex)
	if idx == nil {
		return
	}

	var pointDown qmath.Vec3
	pointDown.SetMA(&e.Origin, frame.Down, &up)
	var pointUp qmath.Vec3
	pointUp.SetMA(&e.Origin, frame.Up, &up)

	(*qmath.Vec3)(&v[0].pos).SetMA(&pointDown, frame.Left, &right)
	v[0].st = [2]float32{0, 1}

	(*qmath.Vec3)(&v[1].pos).SetMA(&pointUp, frame.Left, &right)
	v[1].st = [2]float32{0, 0}

	(*qmath.Vec3)(&v[2].pos).SetMA(&pointUp, frame.Right, &right)
	v[2].st = [2]float32{1, 0}

	(*qmath.Vec3)(&v[3].pos).SetMA(&pointDown, frame.Right, &right)
	v[3].st = [2]float32{1, 1}

	for i := range 4 {
		v[i].lm = [2]float32{}
		v[i].rgba = [4]uint8{255, 255, 255, 255}
	}

	idx[0] = firstVert
	idx[1] = firstVert + 1
	idx[2] = firstVert + 2
	idx[3] = firstVert
	idx[4] = firstVert + 2
	idx[5] = firstVert + 3

	r.addBatch(pipeTexAlphaTest, frame.Tex, nil, r.dynamicVertexBuffer(), firstIndex, 6, r.viewProj[:])
}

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
	mdl := ent.Model

	// make thunderbolt and torches full light
	if mdl.Hint == model.HintThunderbolt {
		r.ambientLight = 60 + 150*qtext.Bound(0, shaftLight.Float(), 1)
		r.shadeLight = 0
		return
	} else if mdl.Hint == model.HintFlame {
		r.ambientLight = 255
		r.shadeLight = 0
		return
	}

	r.ambientLight = float32(r.lightPoint(&ent.Origin))
	r.shadeLight = r.ambientLight

	var dist qmath.Vec3
	for i := range MaxLights / 32 {
		if r.scene.ActiveLights[i] != 0 {
			for j := range 32 {
				if r.scene.ActiveLights[i]&(1<<j) != 0 && i*32+j < MaxLights {
					lnum := i*32 + j

					dist.SetSub(&ent.Origin, &r.scene.Lights[lnum].Origin)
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
	if mdl.Hint == model.HintPlayer {
		if r.ambientLight < 8 {
			r.ambientLight, r.shadeLight = 8, 8
		}

		fbSkins := qtext.Bound(0, FullbrightSkins.Float(), r.scene.FullbrightSkins)
		if fbSkins != 0 {
			r.ambientLight = max(r.ambientLight, 8+fbSkins*120)
			r.shadeLight = max(r.shadeLight, 8+fbSkins*120)
		}
	}

	minLight := float32(r.scene.MinLight)

	if r.ambientLight < minLight {
		r.ambientLight, r.shadeLight = minLight, minLight
	}
}

// trivertxL2Compare compares packed byte vertices, with the squared
// distance worked out in integers.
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
	r.currentEntity = ent

	mdl := ent.Model
	alias := ent.Model.Alias()

	if ent.Frame >= alias.NumFrames || ent.Frame < 0 {
		console.DPrintf("Alias model has no frame %d\n", ent.Frame)
		ent.Frame = 0
	}
	if ent.OldFrame >= alias.NumFrames || ent.OldFrame < 0 {
		console.DPrintf("Alias model has no old frame %d\n", ent.OldFrame)
		ent.OldFrame = 0
	}

	frame := &alias.Frames[ent.Frame]
	oldFrame := &alias.Frames[ent.OldFrame]

	if lerpFrames.Float() == 0 || ent.FrameLerp < 0 || ent.OldFrame == ent.Frame {
		r.frameLerp = 1.0
	} else {
		r.frameLerp = min(ent.FrameLerp, 1)
	}

	// culling
	if ent.Flags&FlagWeaponModel == 0 {
		if ent.Angles[0] != 0 || ent.Angles[1] != 0 || ent.Angles[2] != 0 {
			if r.CullSphere(&ent.Origin, max(oldFrame.Radius, frame.Radius)) {
				return
			}
		} else {
			var mins, maxs qmath.Vec3
			if r.frameLerp == 1 {
				mins.SetAdd(&ent.Origin, &frame.BBoxMin)
				maxs.SetAdd(&ent.Origin, &frame.BBoxMax)
			} else {
				for i := range 3 {
					mins[i] = ent.Origin[i] + min(oldFrame.BBoxMin[i], frame.BBoxMin[i])
					maxs[i] = ent.Origin[i] + max(oldFrame.BBoxMax[i], frame.BBoxMax[i])
				}
			}
			if r.cullBox(&mins, &maxs) {
				return
			}
		}
	}

	r.aliasFullLight(mdl)
	r.aliasLighting(ent)

	r.shadeDots = &vertexNormalDots[int(float64(ent.Angles[1])*(shadeDotQuant/360.0))&(shadeDotQuant-1)]

	r.aliasPolys += alias.NumTris

	// entity transform, same order as the glTranslatef/glRotatef sequence
	var entMatrix [16]float32
	mat4Identity(entMatrix[:])
	mat4Translate(entMatrix[:], ent.Origin[0], ent.Origin[1], ent.Origin[2])
	mat4RotateZ(entMatrix[:], ent.Angles[1])
	mat4RotateY(entMatrix[:], -ent.Angles[0])
	mat4RotateX(entMatrix[:], ent.Angles[2])

	if mdl.Hint == model.HintEyes {
		// double size of eyes, since they are really hard to see in gl
		mat4Translate(entMatrix[:], alias.ScaleOrigin[0], alias.ScaleOrigin[1], alias.ScaleOrigin[2]-30)
		mat4Scale(entMatrix[:], alias.Scale[0]*2, alias.Scale[1]*2, alias.Scale[2]*2)
	} else if ent.Flags&FlagWeaponModel != 0 {
		scale := float32(0.5 + float64(qtext.Bound(0, ViewModelSize.Float(), 1)/2))
		mat4Translate(entMatrix[:], alias.ScaleOrigin[0], alias.ScaleOrigin[1], alias.ScaleOrigin[2])
		mat4Scale(entMatrix[:], alias.Scale[0]*scale, alias.Scale[1], alias.Scale[2])
	} else {
		mat4Translate(entMatrix[:], alias.ScaleOrigin[0], alias.ScaleOrigin[1], alias.ScaleOrigin[2])
		mat4Scale(entMatrix[:], alias.Scale[0], alias.Scale[1], alias.Scale[2])
	}

	var mvp [16]float32
	mat4Multiply(r.viewProj[:], entMatrix[:], mvp[:])

	anim := int(r.scene.Time*10) & 3
	skinNum := ent.SkinNum
	if skinNum >= alias.NumSkins || skinNum < 0 {
		console.DPrintf("Alias model has no skin %d\n", skinNum)
		skinNum = 0
	}

	texture := alias.Tex[skinNum][anim]
	fbTexture := alias.Fullbright[skinNum][anim]

	var modelAlpha float32 = 1
	if ent.Flags&FlagWeaponModel != 0 {
		modelAlpha = qtext.Bound(0, DrawViewModel.Float(), 1)
	}

	if ps := ent.Skin; ps != nil {
		skin := r.translatedSkin(ps.Skin, uint(ps.TopColor), uint(ps.BottomColor))
		if skin != nil {
			texture = skin.texNum
			fbTexture = skin.fullbrightTexNum
		}
	}

	if r.fullLight || fullbrightModels.Float() == 0 {
		fbTexture = 0
	}

	// pose selection
	pose1 := oldFrame.FirstPose
	if oldFrame.NumPoses > 1 {
		pose1 += int(r.scene.Time/float64(oldFrame.Interval)) % oldFrame.NumPoses
	}

	pose2 := frame.FirstPose
	if frame.NumPoses > 1 {
		pose2 += int(r.scene.Time/float64(frame.Interval)) % frame.NumPoses
	}

	numVerts := alias.NumVerts
	numIndices := uint32(alias.NumTris * 3)

	var firstVert uint32
	v := r.allocVerts(uint32(alias.TotalVerts), &firstVert)
	if v == nil {
		return
	}
	var firstIndex uint32
	idx := r.allocIndices(numIndices, &firstIndex)
	if idx == nil {
		return
	}

	verts1 := alias.PoseVerts[pose1*numVerts:]
	verts2 := alias.PoseVerts[pose2*numVerts:]

	alphaByte := byte(qtext.Bound(0, modelAlpha*255, 255))

	for i := range numVerts {
		lerpFrac := r.frameLerp
		if ent.Flags&FlagLimitLerp != 0 {
			if trivertxL2Compare(verts1[i].V, verts2[i].V, r.lerpDistance) {
				lerpFrac = r.frameLerp
			} else {
				lerpFrac = 1
			}
		}

		for k := range 3 {
			v[i].pos[k] = float32(verts1[i].V[k]) + lerpFrac*float32(int(verts2[i].V[k])-int(verts1[i].V[k]))
		}

		l := float32(float64(shadeInterpolate(r.shadeDots[verts1[i].LightNormalIndex], lerpFrac, r.shadeDots[verts2[i].LightNormalIndex])) / 127.0)
		l = l*r.shadeLight + r.ambientLight
		l = min(l, 255)
		l = max(l, 0)
		lc := byte(l)

		v[i].st[0] = alias.TexCoords[i*2+0]
		v[i].st[1] = alias.TexCoords[i*2+1]
		v[i].lm = [2]float32{}
		v[i].rgba = [4]uint8{lc, lc, lc, alphaByte}
	}

	// duplicated verts for the seam, texcoords carry the +skinwidth/2 shift
	for i := 0; i < int(alias.Collisions); i++ {
		v[numVerts+i] = v[alias.CollisionMap[i]]
		v[numVerts+i].st[0] = alias.TexCoords[(numVerts+i)*2+0]
		v[numVerts+i].st[1] = alias.TexCoords[(numVerts+i)*2+1]
	}

	for i := 0; i < int(numIndices); i++ {
		idx[i] = firstVert + uint32(alias.Indices[i])
	}

	var fbTex *sdl.GPUTexture
	if fbTexture != 0 {
		fbTex = r.lookupTexture(fbTexture, nil)
	}
	var b *batch
	if fbTex != nil {
		b = r.addBatch(pipeAliasFullbright, texture, fbTex, r.dynamicVertexBuffer(), firstIndex, numIndices, mvp[:])
	} else {
		b = r.addBatch(pipeTexBlend, texture, nil, r.dynamicVertexBuffer(), firstIndex, numIndices, mvp[:])
	}

	if b != nil && r.viewModelPass {
		b.depthMin = 0.0
		b.depthMax = 0.3
	}
}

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

func (r *Renderer) newSolidSkin(colors []float32) *skinTex {
	var tex [4]byte

	tex[0] = byte(colors[0] * 255)
	tex[1] = byte(colors[1] * 255)
	tex[2] = byte(colors[2] * 255)
	tex[3] = 255

	skin := &skinTex{}
	skin.texNum = r.nextTexNum
	r.nextTexNum++
	skin.fullbrightTexNum = 0
	r.setTexture(skin.texNum, r.createTextureRGBA(tex[:], 1, 1, 0), 1, 1, prefsForTextureMode())

	return skin
}

func (r *Renderer) newPalettedSkin(data []byte, width, height, modulo int) *skinTex {
	rgba := make([]uint32, width*height)

	doFullbright := false
	src, dst := 0, 0
	for range height {
		for x := range width {
			if data[src+x] >= 224 {
				doFullbright = true
			}
			rgba[dst+x] = r.paletteRGBA[data[src+x]]
		}

		src += modulo
		dst += width
	}

	skin := &skinTex{}
	skin.texNum = r.nextTexNum
	r.nextTexNum++
	skin.fullbrightTexNum = 0
	r.setTexture(skin.texNum, r.createTextureRGBA(u32Bytes(rgba), uint32(width), uint32(height), 0), uint32(width), uint32(height), prefsForTextureMode())

	if doFullbright {
		src, dst = 0, 0
		for range height {
			for x := range width {
				if data[src+x] < 224 {
					rgba[dst+x] = 0
				}
			}

			src += modulo
			dst += width
		}

		skin.fullbrightTexNum = r.nextTexNum
		r.nextTexNum++
		r.setTexture(skin.fullbrightTexNum, r.createTextureRGBA(u32Bytes(rgba), uint32(width), uint32(height), 0), uint32(width), uint32(height), prefsForTextureMode())
	}

	return skin
}

func (r *Renderer) newTruecolorSkin(data []byte, width, height int) *skinTex {
	skin := &skinTex{}
	skin.texNum = r.nextTexNum
	r.nextTexNum++
	skin.fullbrightTexNum = 0
	r.setTexture(skin.texNum, r.createTextureRGBA(data, uint32(width), uint32(height), 0), uint32(width), uint32(height), prefsForTextureMode())

	return skin
}

func (r *Renderer) freeSkinTex(skin *skinTex) {
	r.setTexture(skin.texNum, nil, 0, 0, 0)
	if skin.fullbrightTexNum != 0 {
		r.setTexture(skin.fullbrightTexNum, nil, 0, 0, 0)
	}
}
