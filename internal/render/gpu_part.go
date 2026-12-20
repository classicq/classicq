// Copyright (C) 1996-1997 Id Software, Inc.
// Copyright (C) 2002-2003, Dr Labman, A. Nourai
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

// gpu_part.c

import (
	"math"

	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/pmove"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// GL blend factor values, kept as opaque type tags in the QMB tables
const (
	factorZero             = 0
	factorOne              = 1
	factorOneMinusSrcColor = 0x0301
	factorSrcAlpha         = 0x0302
	factorOneMinusSrcAlpha = 0x0303
)

// ---- run batcher, merges contiguous (pipe, texture) emits into one batch ----

func (r *Renderer) flushRun() {
	if r.runNumIndices != 0 {
		r.addBatch(r.runPipe, r.runTex, nil, r.dynamicVertexBuffer(), r.runFirstIndex, r.runNumIndices, r.viewProj[:])
	}
	r.runNumIndices = 0
	r.runPipe = -1
}

func (r *Renderer) selectRun(pipe, tex int) {
	if pipe != r.runPipe || tex != r.runTex {
		r.flushRun()
		r.runPipe = pipe
		r.runTex = tex
	}
}

func (r *Renderer) runIndices(count uint32) []uint32 {
	var firstindex uint32

	idx := r.allocIndices(count, &firstindex)
	if idx == nil {
		return nil
	}
	if r.runNumIndices == 0 {
		r.runFirstIndex = firstindex
	}
	r.runNumIndices += count
	return idx
}

// untextured triangle fan, center + ring
func (r *Renderer) emitFan(center qmath.Vec3, ccol, ecol [4]byte, edges []qmath.Vec3, numedges int) {
	var firstvert uint32

	v := r.allocVerts(uint32(1+numedges), &firstvert)
	if v == nil {
		return
	}
	idx := r.runIndices(uint32(3 * (numedges - 1)))
	if idx == nil {
		return
	}

	v[0].pos = center
	v[0].rgba = ccol
	for j := 0; j < numedges; j++ {
		v[1+j].pos = edges[j]
		v[1+j].rgba = ecol
	}
	for j := 0; j < 1+numedges; j++ {
		v[j].st = [2]float32{}
		v[j].lm = [2]float32{}
	}
	for j := 0; j < numedges-1; j++ {
		idx[j*3+0] = firstvert
		idx[j*3+1] = firstvert + 1 + uint32(j)
		idx[j*3+2] = firstvert + 2 + uint32(j)
	}
}

// texrect = {s1, t1, s2, t2}; uv order matches the GL quad
func (r *Renderer) emitQuad(corners []qmath.Vec3, texrect []float32, col [4]byte) {
	var firstvert uint32

	v := r.allocVerts(4, &firstvert)
	if v == nil {
		return
	}
	idx := r.runIndices(6)
	if idx == nil {
		return
	}

	for j := 0; j < 4; j++ {
		v[j].pos = corners[j]
		v[j].rgba = col
		v[j].lm = [2]float32{}
	}
	v[0].st = [2]float32{texrect[0], texrect[3]}
	v[1].st = [2]float32{texrect[0], texrect[1]}
	v[2].st = [2]float32{texrect[2], texrect[1]}
	v[3].st = [2]float32{texrect[2], texrect[3]}

	idx[0] = firstvert
	idx[1] = firstvert + 1
	idx[2] = firstvert + 2
	idx[3] = firstvert
	idx[4] = firstvert + 2
	idx[5] = firstvert + 3
}

// ---- classic particles (gl_part.c) ----

func (r *Renderer) beginParticles() {
	r.partScale = float32(0.004 * math.Tan(float64(r.scene.View.FovX)*(float64(math.Pi)/180)*0.5))

	r.partUp = qmath.Scale(r.ViewUp, 1.5)
	r.partRight = qmath.Scale(r.ViewRight, 1.5)

	r.partNumVerts = 0
	r.partFull = false
}

func (r *Renderer) drawParticle(p *particle) {
	var firstvert uint32

	if r.partFull {
		return
	}

	v := r.allocVerts(3, &firstvert)
	if v == nil {
		r.partFull = true
		return
	}
	if r.partNumVerts == 0 {
		r.partFirstVert = firstvert
	}
	r.partNumVerts += 3

	// hack a scale up to keep particles from disapearing
	dist := (p.org[0]-r.ViewOrigin[0])*r.ViewForward[0] + (p.org[1]-r.ViewOrigin[1])*r.ViewForward[1] + (p.org[2]-r.ViewOrigin[2])*r.ViewForward[2]
	scale := 1 + dist*r.partScale

	c := r.paletteRGBA[int(p.color)]
	at := [3]byte{byte(c), byte(c >> 8), byte(c >> 16)}
	var theAlpha byte
	if p.kind == classicFire {
		theAlpha = byte(255 * (6 - p.ramp) / 6)
	} else {
		theAlpha = 255
	}

	v[0].pos = p.org
	v[0].st = [2]float32{0, 0}

	*(*qmath.Vec3)(&v[1].pos) = qmath.MA(p.org, scale, r.partUp)
	v[1].st = [2]float32{1, 0}

	*(*qmath.Vec3)(&v[2].pos) = qmath.MA(p.org, scale, r.partRight)
	v[2].st = [2]float32{0, 1}

	for j := 0; j < 3; j++ {
		v[j].lm = [2]float32{}
		v[j].rgba = [4]uint8{at[0], at[1], at[2], theAlpha}
	}
}

func (r *Renderer) endParticles() {
	var firstindex uint32

	if r.partNumVerts == 0 {
		return
	}

	idx := r.allocIndices(r.partNumVerts, &firstindex)
	if idx == nil {
		return
	}
	for i := uint32(0); i < r.partNumVerts; i++ {
		idx[i] = r.partFirstVert + i
	}

	r.addBatch(pipeTexBlend, r.particleTexture, nil, r.dynamicVertexBuffer(), firstindex, r.partNumVerts, r.viewProj[:])
}

// ---- QMB particles (gl_rpart.c) ----

// the classic limits in r_part.go keep the C names
const (
	qmbDefaultParticles = 4096
	qmbMinParticles     = 256
	qmbMaxParticles     = 32768
)

type partColour [4]byte

type partType int

const (
	partSpark partType = iota
	partSmoke
	partFire
	partBubble
	partLavaSplash
	partGunBlast
	partChunk
	partShockwave
	partInfernoFlame
	partInfernoTrail
	partSparkRay
	partStaticBubble
	partTrail
	partDPSmoke
	partDPFire
	partTeleFlare
	partBlood1
	partBlood2
	partBlood3
	numPartTypes
)

type partMove int

const (
	partMoveStatic partMove = iota
	partMoveNormal
	partMoveBounce
	partMoveDie
	partMoveNoPhysics
	partMoveFloat
)

type partTex int

const (
	partTexNone partTex = iota
	partTexSmoke
	partTexBubble
	partTexGeneric
	partTexDPSmoke
	partTexLava
	partTexBlueFlare
	partTexBlood1
	partTexBlood2
	partTexBlood3
	numPartTextures
)

type partDraw int

const (
	partDrawSpark partDraw = iota
	partDrawSparkRay
	partDrawBillboard
	partDrawBillboardVel
)

type qmbParticle struct {
	next        *qmbParticle
	org, endOrg qmath.Vec3
	color       partColour
	growth      float32
	vel         qmath.Vec3
	rotAngle    float32
	rotSpeed    float32
	size        float32
	start       float32
	die         float32
	hit         byte
	texIndex    byte
	bounces     byte
}

type qmbType struct {
	start      *qmbParticle
	id         partType
	drawType   partDraw
	srcBlend   int
	dstBlend   int
	texture    partTex
	startAlpha float32
	grav       float32
	accel      float32
	move       partMove
	custom     float32
}

const maxPartTexComponents = 8

type qmbTexture struct {
	texNum     int
	components int
	coords     [maxPartTexComponents][4]float32
}

var sinTable = [7]float32{0.000000, 0.781832, 0.974928, 0.433884, -0.433884, -0.974928, -0.781832}
var cosTable = [7]float32{1.000000, 0.623490, -0.222521, -0.900969, -0.900969, -0.222521, 0.623490}

var zeroDir = qmath.Vec3{22, 22, 22}

var clipParticles = cvar.Var{Name: "gl_clipparticles", Default: "1"}
var bounceParticles = cvar.Var{Name: "gl_bounceparticles", Default: "1"}

func (r *Renderer) pointContents(p qmath.Vec3) int {
	return pmove.HullPointContents(&r.world.Hulls[0], 0, &p)
}

func isUnderwater(x int) bool {
	return x == model.ContentsWater || x == model.ContentsSlime || x == model.ContentsLava
}

func (r *Renderer) traceLine(start, end qmath.Vec3, impact, normal *qmath.Vec3) bool {
	var trace pmove.Trace

	trace.Fraction = 1
	if pmove.HullCheck(&r.world.Hulls[0], 0, 0, 1, &start, &end, &trace) {
		return false
	}
	*impact = trace.EndPos
	if normal != nil {
		*normal = trace.Plane.Normal
	}

	return true
}

func colourForParticle(kind partType) partColour {
	var color partColour

	switch kind {
	case partSpark:
		color[0] = byte(224 + (sys.Rand() & 31))
		color[1] = byte(100 + (sys.Rand() & 31))
		color[2] = 0
	case partSmoke:
		color[0], color[1], color[2] = 255, 255, 255
	case partFire:
		color[0], color[1], color[2] = 255, 142, 62
	case partBubble, partStaticBubble:
		c := byte(192 + (sys.Rand() & 63))
		color[0], color[1], color[2] = c, c, c
	case partTeleFlare, partLavaSplash:
		c := byte(128 + (sys.Rand() & 127))
		color[0], color[1], color[2] = c, c, c
	case partGunBlast:
		color[0] = byte(224 + (sys.Rand() & 31))
		color[1] = byte(170 + (sys.Rand() & 31))
		color[2] = 0
	case partChunk:
		c := byte(32 + (sys.Rand() & 127))
		color[0], color[1], color[2] = c, c, c
	case partShockwave:
		c := byte(64 + (sys.Rand() & 31))
		color[0], color[1], color[2] = c, c, c
	case partInfernoFlame, partInfernoTrail:
		color[0], color[1], color[2] = 255, 77, 13
	case partSparkRay:
		color[0], color[1], color[2] = 255, 102, 25
	case partDPSmoke:
		c := byte(48 + (((sys.Rand() & 0xFF) * 48) >> 8))
		color[0], color[1], color[2] = c, c, c
	case partDPFire:
		lambda := sys.Rand() & 0xFF
		color[0] = byte(160 + ((lambda * 48) >> 8))
		color[1] = byte(16 + ((lambda * 148) >> 8))
		color[2] = byte(16 + ((lambda * 16) >> 8))
	case partBlood1, partBlood2:
		c := byte(180 + (sys.Rand() & 63))
		color[0], color[1], color[2] = c, c, c
	case partBlood3:
		color[0] = byte(100 + (sys.Rand() & 31))
		color[1], color[2] = 0, 0
	default:
		sys.Fatalf("ColorForParticle: unexpected type")
	}
	return color
}

func (r *Renderer) addParticleTexture(ptex partTex, texnum, texindex, components, s1, t1, s2, t2 int) {
	r.qmbTextures[ptex].texNum = texnum
	r.qmbTextures[ptex].components = components
	r.qmbTextures[ptex].coords[texindex][0] = float32(float64(s1+1) / 256.0)
	r.qmbTextures[ptex].coords[texindex][1] = float32(float64(t1+1) / 256.0)
	r.qmbTextures[ptex].coords[texindex][2] = float32(float64(s2-1) / 256.0)
	r.qmbTextures[ptex].coords[texindex][3] = float32(float64(t2-1) / 256.0)
}

func registerParticles() {
	cvar.SetGroup(cvar.GroupParticles)
	cvar.Register(&clipParticles)
	cvar.Register(&bounceParticles)

	cvar.ResetGroup()
}

// C writes -0 into the sparkray gravity
var negZero = float32(math.Copysign(0, -1))

func (r *Renderer) initParticleTextures() {
	count := 0

	particlefont := r.loadTextureImage("textures/particles/particlefont", "qmb:particlefont", 256, 256, texAlpha|texComplain)
	if particlefont == 0 {
		r.QMBLoaded = false
		return
	}

	r.QMBLoaded = true

	r.addParticleTexture(partTexNone, 0, 0, 1, 0, 0, 0, 0)
	r.addParticleTexture(partTexBlood1, particlefont, 0, 1, 0, 0, 64, 64)
	r.addParticleTexture(partTexBlood2, particlefont, 0, 1, 64, 0, 128, 64)
	r.addParticleTexture(partTexLava, particlefont, 0, 1, 128, 0, 192, 64)
	r.addParticleTexture(partTexBlueFlare, particlefont, 0, 1, 192, 0, 256, 64)
	r.addParticleTexture(partTexGeneric, particlefont, 0, 1, 0, 96, 96, 192)
	r.addParticleTexture(partTexSmoke, particlefont, 0, 1, 96, 96, 192, 192)
	r.addParticleTexture(partTexBlood3, particlefont, 0, 1, 192, 96, 256, 160)
	r.addParticleTexture(partTexBubble, particlefont, 0, 1, 192, 160, 224, 192)
	for i := 0; i < 8; i++ {
		r.addParticleTexture(partTexDPSmoke, particlefont, i, 8, i*32, 64, (i+1)*32, 96)
	}

	add := func(id partType, drawtype partDraw, SrcBlend, DstBlend int, texture partTex, startalpha, grav, accel float32, move partMove, custom float32) {
		pt := &r.qmbTypes[count]
		pt.id = id
		pt.drawType = drawtype
		pt.srcBlend = SrcBlend
		pt.dstBlend = DstBlend
		pt.texture = texture
		pt.startAlpha = startalpha
		pt.grav = float32(9.8 * float64(grav))
		pt.accel = accel
		pt.move = move
		pt.custom = custom
		r.qmbTypeIndex[id] = count
		count++
	}

	add(partSpark, partDrawSpark, factorSrcAlpha, factorOne, partTexNone, 255, -32, 0, partMoveBounce, 1.3)
	add(partSparkRay, partDrawSparkRay, factorSrcAlpha, factorOne, partTexNone, 255, negZero, 0, partMoveNoPhysics, 0)
	add(partGunBlast, partDrawSpark, factorSrcAlpha, factorOne, partTexNone, 255, -16, 0, partMoveBounce, 1.3)

	add(partFire, partDrawBillboard, factorSrcAlpha, factorOne, partTexGeneric, 204, 0, -2.95, partMoveDie, 0)
	add(partChunk, partDrawBillboard, factorSrcAlpha, factorOne, partTexGeneric, 255, -16, 0, partMoveBounce, 1.475)
	add(partShockwave, partDrawBillboard, factorSrcAlpha, factorOne, partTexGeneric, 255, 0, -4.85, partMoveNoPhysics, 0)
	add(partInfernoFlame, partDrawBillboard, factorSrcAlpha, factorOne, partTexGeneric, 153, 0, 0, partMoveStatic, 0)
	add(partInfernoTrail, partDrawBillboard, factorSrcAlpha, factorOne, partTexGeneric, 204, 0, 0, partMoveDie, 0)
	add(partTrail, partDrawBillboard, factorSrcAlpha, factorOne, partTexGeneric, 230, 0, 0, partMoveStatic, 0)
	add(partSmoke, partDrawBillboard, factorSrcAlpha, factorOne, partTexSmoke, 140, 3, 0, partMoveNormal, 0)
	add(partDPFire, partDrawBillboard, factorSrcAlpha, factorOne, partTexDPSmoke, 144, 0, 0, partMoveDie, 0)
	add(partDPSmoke, partDrawBillboard, factorSrcAlpha, factorOne, partTexDPSmoke, 85, 3, 0, partMoveDie, 0)

	add(partTeleFlare, partDrawBillboard, factorOne, factorOne, partTexBlueFlare, 255, 0, 0, partMoveDie, 0)

	add(partBlood1, partDrawBillboard, factorZero, factorOneMinusSrcColor, partTexBlood1, 255, -20, 0, partMoveDie, 0)
	add(partBlood2, partDrawBillboardVel, factorZero, factorOneMinusSrcColor, partTexBlood2, 255, -25, 0, partMoveDie, 0.018)

	add(partLavaSplash, partDrawBillboard, factorSrcAlpha, factorOneMinusSrcAlpha, partTexLava, 170, 0, 0, partMoveNoPhysics, 0)
	add(partBlood3, partDrawBillboard, factorSrcAlpha, factorOneMinusSrcAlpha, partTexBlood3, 255, -20, 0, partMoveNormal, 0)
	add(partBubble, partDrawBillboard, factorSrcAlpha, factorOneMinusSrcAlpha, partTexBubble, 204, 8, 0, partMoveFloat, 0)
	add(partStaticBubble, partDrawBillboard, factorSrcAlpha, factorOneMinusSrcAlpha, partTexBubble, 204, 0, 0, partMoveStatic, 0)
}

func (r *Renderer) initQMB() int {
	if i := sys.Param("-particles"); i != 0 && i+1 < len(sys.Args()) {
		r.numQMBParticles = qtext.ParseInt(sys.Args()[i+1])
		r.numQMBParticles = qtext.Bound(qmbMinParticles, r.numQMBParticles, qmbMaxParticles)
	} else {
		r.numQMBParticles = qmbDefaultParticles
	}

	r.qmbParticles = make([]qmbParticle, r.numQMBParticles)
	return 1
}

func (r *Renderer) shutdownQMB() {
	r.qmbParticles = nil
}

func (r *Renderer) clearQMB() {
	if !r.QMBLoaded {
		return
	}

	clear(r.qmbParticles)
	r.qmbFree = &r.qmbParticles[0]

	for i := 0; i+1 < r.numQMBParticles; i++ {
		r.qmbParticles[i].next = &r.qmbParticles[i+1]
	}
	r.qmbParticles[r.numQMBParticles-1].next = nil

	for i := range r.qmbTypes {
		r.qmbTypes[i].start = nil
	}
}

func (r *Renderer) updateQMB() {
	var oldorg, stop, normal qmath.Vec3

	grav := float32(float64(r.scene.Gravity) / 800.0)
	frametime := r.scene.FrameTime

	for i := 0; i < int(numPartTypes); i++ {
		pt := &r.qmbTypes[i]

		// C aliases pt->start as the previous particle's next; a link pointer does the same
		link := &pt.start
		nextp := pt.start
		for p := nextp; p != nil; p = nextp {
			nextp = p.next

			if p.die <= r.particleTime {
				*link = p.next
				p.next = r.qmbFree
				r.qmbFree = p

				continue
			} else {
				link = &p.next
			}

			if r.particleTime < p.start {
				continue
			}

			p.size = float32(float64(p.size) + float64(p.growth)*frametime)

			if p.size <= 0 {
				p.die = 0
				continue
			}

			p.color[3] = byte(pt.startAlpha * ((p.die - r.particleTime) / (p.die - p.start)))

			p.rotAngle = float32(float64(p.rotAngle) + float64(p.rotSpeed)*frametime)

			if p.hit != 0 {
				continue
			}

			p.vel[2] = float32(float64(p.vel[2]) + float64(pt.grav*grav)*frametime)

			p.vel = qmath.Scale(p.vel, float32(1+float64(pt.accel)*frametime))

			switch pt.move {
			case partMoveStatic:
			case partMoveNormal:
				oldorg = p.org
				p.org = qmath.MA(p.org, float32(frametime), p.vel)
				if model.ContentsSolid == r.pointContents(p.org) {
					p.hit = 1
					p.org = oldorg
					p.vel = qmath.Vec3{}
				}
			case partMoveFloat:
				p.org = qmath.MA(p.org, float32(frametime), p.vel)
				p.org[2] += p.size + 1
				contents := r.pointContents(p.org)
				if !isUnderwater(contents) {
					p.die = 0
				}
				p.org[2] -= p.size + 1
			case partMoveNoPhysics:
				p.org = qmath.MA(p.org, float32(frametime), p.vel)
			case partMoveDie:
				p.org = qmath.MA(p.org, float32(frametime), p.vel)
				if model.ContentsSolid == r.pointContents(p.org) {
					p.die = 0
				}
			case partMoveBounce:
				if bounceParticles.Float() == 0 || p.bounces != 0 {
					p.org = qmath.MA(p.org, float32(frametime), p.vel)
					if model.ContentsSolid == r.pointContents(p.org) {
						p.die = 0
					}
				} else {
					oldorg = p.org
					p.org = qmath.MA(p.org, float32(frametime), p.vel)
					if model.ContentsSolid == r.pointContents(p.org) {
						if r.traceLine(oldorg, p.org, &stop, &normal) {
							p.org = stop
							bounce := -pt.custom * qmath.Dot(&p.vel, &normal)
							p.vel = qmath.MA(p.vel, bounce, normal)
							p.bounces++
						}
					}
				}
			default:
				sys.Fatalf("QMB_UpdateParticles: unexpected pt->move")
			}
		}
	}
}

func pipeForBlend(SrcBlend, DstBlend int) int {
	if SrcBlend == factorOne && DstBlend == factorOne {
		return pipeAddNoDepthWrite
	}
	if SrcBlend == factorZero && DstBlend == factorOneMinusSrcColor {
		return pipeInvSrcColorNoDepthWrite
	}
	if SrcBlend == factorSrcAlpha && DstBlend == factorOneMinusSrcAlpha {
		return pipeTexBlendNoDepthWrite
	}
	return pipeAddAlphaNoDepthWrite
}

func (r *Renderer) billboardParticle(ptex *qmbTexture, p *qmbParticle, coord []qmath.Vec3) {
	var newcoord [4]qmath.Vec3

	for j := 0; j < 4; j++ {
		newcoord[j] = qmath.MA(p.org, p.size, coord[j])
	}

	r.emitQuad(newcoord[:], ptex.coords[p.texIndex][:], p.color)
}

func (r *Renderer) billboardParticleRotated(ptex *qmbTexture, p *qmbParticle, coord []qmath.Vec3, vpn qmath.Vec3) {
	var rotated qmath.Vec3
	var newcoord [4]qmath.Vec3

	for j := 0; j < 4; j++ {
		rotated = qmath.RotateAround(vpn, coord[j], p.rotAngle)
		newcoord[j] = qmath.MA(p.org, p.size, rotated)
	}

	r.emitQuad(newcoord[:], ptex.coords[p.texIndex][:], p.color)
}

func (r *Renderer) drawQMB() {
	var v, neworg qmath.Vec3
	var billboard [4]qmath.Vec3
	var edges [8]qmath.Vec3
	var edgecolor partColour

	if !r.QMBLoaded {
		return
	}

	r.particleTime = float32(r.scene.Time)

	if !r.scene.Paused {
		r.updateQMB()
	}

	billboard[2] = qmath.Add(r.ViewUp, r.ViewRight)
	billboard[3] = qmath.Sub(r.ViewRight, r.ViewUp)
	billboard[0] = qmath.Neg(billboard[2])
	billboard[1] = qmath.Neg(billboard[3])

	for i := 0; i < int(numPartTypes); i++ {
		pt := &r.qmbTypes[i]
		if pt.start == nil {
			continue
		}

		pipe := pipeForBlend(pt.srcBlend, pt.dstBlend)

		switch pt.drawType {
		case partDrawSpark:
			r.selectRun(pipe, r.whiteTexture())
			for p := pt.start; p != nil; p = p.next {
				if r.particleTime < p.start || r.particleTime >= p.die {
					continue
				}

				edgecolor[0] = p.color[0] >> 1
				edgecolor[1] = p.color[1] >> 1
				edgecolor[2] = p.color[2] >> 1
				edgecolor[3] = 0
				for j := 7; j >= 0; j-- {
					for k := 0; k < 3; k++ {
						v[k] = p.org[k] - p.vel[k]/8 + r.ViewRight[k]*cosTable[j%7]*p.size + r.ViewUp[k]*sinTable[j%7]*p.size
					}
					edges[7-j] = v
				}
				r.emitFan(p.org, p.color, edgecolor, edges[:], 8)
			}
		case partDrawSparkRay:
			r.selectRun(pipe, r.whiteTexture())
			for p := pt.start; p != nil; p = p.next {
				if r.particleTime < p.start || r.particleTime >= p.die {
					continue
				}

				if !r.traceLine(p.endOrg, p.org, &neworg, nil) {
					neworg = p.org
				}

				edgecolor[0] = p.color[0] >> 1
				edgecolor[1] = p.color[1] >> 1
				edgecolor[2] = p.color[2] >> 1
				edgecolor[3] = 0
				for j := 7; j >= 0; j-- {
					for k := 0; k < 3; k++ {
						v[k] = neworg[k] + r.ViewRight[k]*cosTable[j%7]*p.size + r.ViewUp[k]*sinTable[j%7]*p.size
					}
					edges[7-j] = v
				}
				r.emitFan(p.endOrg, p.color, edgecolor, edges[:], 8)
			}
		case partDrawBillboard:
			ptex := &r.qmbTextures[pt.texture]
			r.selectRun(pipe, ptex.texNum)
			drawncount := 0
			for p := pt.start; p != nil; p = p.next {
				if r.particleTime < p.start || r.particleTime >= p.die {
					continue
				}

				if clipParticles.Float() != 0 {
					if drawncount >= 3 && qmath.SupCompare(p.org, r.ViewOrigin, 30) {
						continue
					}
					drawncount++
				}
				r.billboardParticle(ptex, p, billboard[:])
			}
		case partDrawBillboardVel:
			ptex := &r.qmbTextures[pt.texture]
			r.selectRun(pipe, ptex.texNum)
			for p := pt.start; p != nil; p = p.next {
				if r.particleTime < p.start || r.particleTime >= p.die {
					continue
				}

				if p.rotSpeed != 0 {
					r.billboardParticleRotated(ptex, p, billboard[:], r.ViewForward)
				} else {
					r.billboardParticle(ptex, p, billboard[:])
				}
			}
		default:
			sys.Fatalf("QMB_DrawParticles: unexpected drawtype")
		}
	}

	r.flushRun()
}

// initParticle; the colour copy takes three components like VectorCopy
func (r *Renderer) initParticle(now float64, pt *qmbType, color *partColour, size, time float32) *qmbParticle {
	p := r.qmbFree
	r.qmbFree = p.next
	p.next = pt.start
	pt.start = p
	p.size = size
	p.hit = 0
	p.start = float32(now)
	p.die = p.start + time
	p.growth = 0
	p.rotSpeed = 0
	p.texIndex = byte(sys.Rand() % r.qmbTextures[pt.texture].components)
	p.bounces = 0
	p.color[0], p.color[1], p.color[2] = color[0], color[1], color[2]
	return p
}

func (r *Renderer) addParticle(now float64, kind partType, org qmath.Vec3, count int, size, time float32, col *partColour, dir qmath.Vec3) {
	if !r.QMBLoaded {
		sys.Fatalf("QMB particle added without initialization")
	}

	if size <= 0 {
		sys.Fatalf("AddParticle: size <= 0")
	}

	if time <= 0 {
		sys.Fatalf("AddParticle: time <= 0")
	}

	if kind < 0 || kind >= numPartTypes {
		sys.Fatalf("AddParticle: Invalid type (%d)", kind)
	}

	pt := &r.qmbTypes[r.qmbTypeIndex[kind]]

	for i := 0; i < count && r.qmbFree != nil; i++ {
		color := col
		if color == nil {
			random := colourForParticle(kind)
			color = &random
		}
		p := r.initParticle(now, pt, color, size, time)

		switch kind {
		case partSpark:
			p.size = 1.175
			p.org = org
			tempSize := size * 2
			p.vel[0] = float32((sys.Rand() % int(tempSize)) - (int(tempSize) / 2))
			p.vel[1] = float32((sys.Rand() % int(tempSize)) - (int(tempSize) / 2))
			p.vel[2] = float32((sys.Rand() % int(tempSize)) - (int(tempSize) / 3))
		case partSmoke:
			for j := 0; j < 3; j++ {
				p.org[j] = float32(float64(org[j]) + float64((sys.Rand()&31)-16)/2.0)
			}
			for j := 0; j < 3; j++ {
				p.vel[j] = float32(float64((sys.Rand()%10)-5) / 20.0)
			}
		case partFire:
			p.org = org
			for j := 0; j < 3; j++ {
				p.vel[j] = float32(float64((sys.Rand()%160)-80) * (float64(size) / 25.0))
			}
		case partBubble:
			p.start = float32(float64(p.start) + float64(sys.Rand()&15)/36.0)
			p.org[0] = org[0] + float32((sys.Rand()&31)-16)
			p.org[1] = org[1] + float32((sys.Rand()&31)-16)
			p.org[2] = org[2] + float32((sys.Rand()&63)-32)
			p.vel = qmath.Vec3{}
		case partLavaSplash:
			p.org = org
			p.vel = dir
		case partGunBlast:
			p.size = 1
			p.org = org
			p.vel[0] = float32((sys.Rand() & 127) - 64)
			p.vel[1] = float32((sys.Rand() & 127) - 64)
			p.vel[2] = float32((sys.Rand() & 127) - 10)
		case partChunk:
			p.org = org
			p.vel[0] = float32((sys.Rand() % 40) - 20)
			p.vel[1] = float32((sys.Rand() % 40) - 20)
			p.vel[2] = float32((sys.Rand() % 40) - 5)
		case partShockwave:
			p.org = org
			p.vel = dir
		case partInfernoTrail:
			for j := 0; j < 3; j++ {
				p.org[j] = org[j] + float32(sys.Rand()&15) - 8
			}
			for j := 0; j < 3; j++ {
				p.vel[j] = float32((sys.Rand() & 3) - 2)
			}
			p.growth = -1.5
		case partInfernoFlame:
			p.org = org
			p.vel = qmath.Vec3{}
			p.growth = -30
		case partSparkRay:
			p.endOrg = org
			p.org = dir
			for j := 0; j < 3; j++ {
				p.vel[j] = float32((sys.Rand() & 127) - 64)
			}
			p.growth = -16
		case partStaticBubble:
			p.org = org
			p.vel = qmath.Vec3{}
		case partTeleFlare:
			p.org = org
			p.vel = dir
			p.growth = 1.75
		case partBlood1, partBlood2:
			for j := 0; j < 3; j++ {
				p.org[j] = org[j] + float32(sys.Rand()&15) - 8
			}
			for j := 0; j < 3; j++ {
				p.vel[j] = float32((sys.Rand() & 63) - 32)
			}
		case partBlood3:
			p.size = float32(float64(size*float32(sys.Rand()%20)) / 5.0)
			p.org = org
			for j := 0; j < 3; j++ {
				p.vel[j] = float32((sys.Rand() % 40) - 20)
			}
		default:
			sys.Fatalf("AddParticle: unexpected type")
		}
	}
}

func (r *Renderer) addParticleTrail(now float64, kind partType, start, end qmath.Vec3, size, time float32, col *partColour) {
	var delta qmath.Vec3

	if !r.QMBLoaded {
		sys.Fatalf("QMB particle added without initialization")
	}

	if size <= 0 {
		sys.Fatalf("AddParticleTrail: size <= 0")
	}

	if time <= 0 {
		sys.Fatalf("AddParticleTrail: time <= 0")
	}

	if kind < 0 || kind >= numPartTypes {
		sys.Fatalf("AddParticle: Invalid type (%d)", kind)
	}

	pt := &r.qmbTypes[r.qmbTypeIndex[kind]]

	point := start
	delta = qmath.Sub(end, start)
	length := delta.Length()
	if length != 0 {
		var count float32
		switch kind {
		case partTrail:
			count = float32(float64(length) / 1.1)
		case partBlood3:
			count = length / 8
		case partSmoke:
			count = float32(float64(length) / 3.8)
		case partDPSmoke:
			count = float32(float64(length) / 2.5)
		case partDPFire:
			count = float32(float64(length) / 2.8)
		default:
			sys.Fatalf("AddParticleTrail: unexpected type")
		}

		numParticles := int(count)
		if numParticles != 0 {
			delta = qmath.Scale(delta, float32(1.0/float64(numParticles)))

			for i := 0; i < numParticles && r.qmbFree != nil; i++ {
				color := col
				if color == nil {
					random := colourForParticle(kind)
					color = &random
				}
				p := r.initParticle(now, pt, color, size, time)

				switch kind {
				case partTrail:
					p.org = point
					p.vel = qmath.Vec3{}
					p.growth = -size / time
				case partBlood3:
					p.org = point
					for j := 0; j < 3; j++ {
						p.org[j] = float32(float64(p.org[j]) + float64((sys.Rand()&15)-8)/8.0)
					}
					for j := 0; j < 3; j++ {
						p.vel[j] = float32(float64((sys.Rand()&15)-8) / 2.0)
					}
					p.size = float32(float64(size*float32(sys.Rand()%20)) / 10.0)
					p.growth = 6
				case partSmoke:
					p.org = point
					for j := 0; j < 3; j++ {
						p.org[j] = float32(float64(p.org[j]) + float64((sys.Rand()&7)-4)/8.0)
					}
					p.vel[0], p.vel[1] = 0, 0
					p.vel[2] = float32(sys.Rand() & 3)
					p.growth = 4.5
					p.rotSpeed = float32((sys.Rand() & 63) + 96)
				case partDPSmoke:
					p.org = point
					for j := 0; j < 3; j++ {
						p.vel[j] = float32((sys.Rand() % 10) - 5)
					}
					p.growth = 3
					p.rotSpeed = float32((sys.Rand() & 63) + 96)
				case partDPFire:
					p.org = point
					for j := 0; j < 3; j++ {
						p.vel[j] = float32((sys.Rand() % 40) - 20)
					}
				default:
					sys.Fatalf("AddParticleTrail: unexpected type")
				}

				point = qmath.Add(point, delta)
			}
		}
	}
	r.trailStop = point
}

const oneFrameOnly = 0.0001

func (r *Renderer) qmbExplosion(now float64, org qmath.Vec3) {
	contents := r.pointContents(org)
	if isUnderwater(contents) {
		r.addParticle(now, partFire, org, 12, 14, 0.8, nil, zeroDir)
		r.addParticle(now, partBubble, org, 6, 3.0, 2.5, nil, zeroDir)
		r.addParticle(now, partBubble, org, 4, 2.35, 2.5, nil, zeroDir)
		if ExplosionType.Float() != 1 {
			r.addParticle(now, partSpark, org, 50, 100, 0.75, nil, zeroDir)
			r.addParticle(now, partSpark, org, 25, 60, 0.75, nil, zeroDir)
		}
	} else {
		r.addParticle(now, partFire, org, 16, 18, 1, nil, zeroDir)
		if ExplosionType.Float() != 1 {
			r.addParticle(now, partSpark, org, 50, 250, 0.925, nil, zeroDir)
			r.addParticle(now, partSpark, org, 25, 150, 0.925, nil, zeroDir)
		}
	}
}

func (r *Renderer) qmbRunEffect(now float64, org, dir qmath.Vec3, col, count int) {
	var color partColour
	var neworg qmath.Vec3

	if col == 73 {
		bloodcount := qmath.Rint(float64(count) / 28.0)
		bloodcount = qtext.Bound(2, bloodcount, 8)
		for i := 0; i < bloodcount; i++ {
			r.addParticle(now, partBlood1, org, 1, 4.5, float32(2+float64(sys.Rand()&15)/16.0), nil, zeroDir)
			r.addParticle(now, partBlood2, org, 1, 4.5, float32(2+float64(sys.Rand()&15)/16.0), nil, zeroDir)
		}
		return
	} else if col == 225 {
		color[0], color[1], color[2] = 0, 0, 0
		scale := 1
		if count > 130 {
			scale = 3
		} else if count > 20 {
			scale = 2
		}
		scale = int(float64(scale) * 0.758)
		for i := 0; i < (count >> 1); i++ {
			neworg[0] = org[0] + float32(scale*((sys.Rand()&15)-8))
			neworg[1] = org[1] + float32(scale*((sys.Rand()&15)-8))
			neworg[2] = org[2] + float32(scale*((sys.Rand()&15)-8))
			color[0] = byte(50 + (sys.Rand() & 63))
			r.addParticle(now, partBlood3, org, 1, 1, 2.3, nil, zeroDir)
		}
		return
	} else if col == 20 && count == 30 {
		color[0], color[2], color[1] = 51, 51, 255
		r.addParticle(now, partChunk, org, 1, 1, 0.75, &color, zeroDir)
		r.addParticle(now, partSpark, org, 12, 75, 0.4, &color, zeroDir)
		return
	} else if col == 226 && count == 20 {
		color[0], color[1], color[2] = 230, 204, 26
		r.addParticle(now, partChunk, org, 1, 1, 0.75, &color, zeroDir)
		r.addParticle(now, partSpark, org, 12, 75, 0.4, &color, zeroDir)
		return
	}

	switch count {
	case 10:
		r.addParticle(now, partSpark, org, 4, 70, 0.9, nil, zeroDir)
	case 20:
		r.addParticle(now, partSpark, org, 8, 85, 0.9, nil, zeroDir)
	case 30:
		r.addParticle(now, partChunk, org, 10, 1, 4, nil, zeroDir)
		r.addParticle(now, partSpark, org, 8, 105, 0.9, nil, zeroDir)
	default:
		// C stores 2.274, 1.516 and 0.758 into an int scale; the spark values it also sets are never read
		var scale, blastcount, blastsize, chunkcount int
		var blasttime float32
		if count > 130 {
			scale = 2
			blastcount, blastsize, blasttime = 50, 50, 0.4
			chunkcount = 14
		} else if count > 20 {
			scale = 1
			blastcount, blastsize, blasttime = 30, 35, 0.25
			chunkcount = 7
		} else {
			scale = 0
			blastcount, blastsize, blasttime = 15, 5, 0.15
			chunkcount = 3
		}
		particlecount := max(1, count>>1)
		// with fewer particles than chunks every particle gets one
		every := max(1, particlecount/chunkcount)
		r.addParticle(now, partGunBlast, org, blastcount, float32(blastsize), blasttime, nil, zeroDir)
		for i := 0; i < particlecount; i++ {
			neworg[0] = org[0] + float32(scale*((sys.Rand()&15)-8))
			neworg[1] = org[1] + float32(scale*((sys.Rand()&15)-8))
			neworg[2] = org[2] + float32(scale*((sys.Rand()&15)-8))
			r.addParticle(now, partSmoke, neworg, 1, 4, float32(float64(float32(0.825))+float64((sys.Rand()%10)-5)/40.0), nil, zeroDir)
			if i%every == 0 {
				r.addParticle(now, partChunk, neworg, 1, 0.75, 3.75, nil, zeroDir)
			}
		}
	}
}

func (r *Renderer) qmbTrail(now float64, start, end qmath.Vec3, trailOrigin *qmath.Vec3, kind Trail) {
	var color partColour

	switch kind {
	case TrailGrenade:
		r.addParticleTrail(now, partSmoke, start, end, 1.45, 0.825, nil)
	case TrailBlood, TrailBigBlood:
		size := float32(2.4)
		if kind == TrailBlood {
			size = 1.35
		}
		r.addParticleTrail(now, partBlood3, start, end, size, 2, nil)
	case TrailTracer1:
		color[0], color[1], color[2] = 0, 124, 0
		r.addParticleTrail(now, partTrail, start, end, 3.75, 0.5, &color)
	case TrailTracer2:
		color[0], color[1], color[2] = 255, 77, 0
		r.addParticleTrail(now, partTrail, start, end, 3.75, 0.5, &color)
	case TrailVoor:
		color[0], color[1], color[2] = 77, 0, 255
		r.addParticleTrail(now, partTrail, start, end, 3.75, 0.5, &color)
	case TrailAltRocket:
		r.addParticleTrail(now, partDPFire, start, end, 3, 0.26, nil)
		r.addParticleTrail(now, partDPSmoke, start, end, 3, 0.825, nil)
	default: // TrailRocket
		color[0], color[1], color[2] = 255, 56, 9
		r.addParticleTrail(now, partTrail, start, end, 6.2, 0.31, &color)
		r.addParticleTrail(now, partSmoke, start, end, 1.8, 0.825, nil)
	}

	*trailOrigin = r.trailStop
}

func (r *Renderer) qmbBlobExplosion(now float64, org qmath.Vec3) {
	var color partColour
	var neworg, vel qmath.Vec3

	color[0], color[1], color[2] = 60, 100, 240
	r.addParticle(now, partSpark, org, 44, 250, 1.15, &color, zeroDir)

	color[0], color[1], color[2] = 90, 47, 207
	r.addParticle(now, partFire, org, 15, 30, 1.4, &color, zeroDir)

	vel[2] = 0
	for theta := float32(0); float64(theta) < 2*float64(math.Pi); theta = float32(float64(theta) + 2*float64(math.Pi)/70) {
		color[0] = byte(60 + (sys.Rand() & 15))
		color[1] = byte(65 + (sys.Rand() & 15))
		color[2] = byte(200 + (sys.Rand() & 15))

		vel[0] = float32(math.Cos(float64(theta)) * 125)
		vel[1] = float32(math.Sin(float64(theta)) * 125)
		neworg[0] = float32(float64(org[0]) + math.Cos(float64(theta))*6)
		neworg[1] = float32(float64(org[1]) + math.Sin(float64(theta))*6)
		neworg[2] = org[2] + 0 - 10
		r.addParticle(now, partShockwave, neworg, 1, 4, 0.8, &color, vel)
		neworg[2] = org[2] + 0 + 10
		r.addParticle(now, partShockwave, neworg, 1, 4, 0.8, &color, vel)

		vel[0] = float32(float64(vel[0]) * 1.15)
		vel[1] = float32(float64(vel[1]) * 1.15)
		neworg[0] = float32(float64(org[0]) + math.Cos(float64(theta))*13)
		neworg[1] = float32(float64(org[1]) + math.Sin(float64(theta))*13)
		neworg[2] = org[2] + 0
		r.addParticle(now, partShockwave, neworg, 1, 6, 1.0, &color, vel)
	}
}

func (r *Renderer) qmbLavaSplash(now float64, org qmath.Vec3) {
	var dir, neworg qmath.Vec3

	for i := -16; i < 16; i++ {
		for j := -16; j < 16; j++ {
			dir[0] = float32(j*8 + (sys.Rand() & 7))
			dir[1] = float32(i*8 + (sys.Rand() & 7))
			dir[2] = 256

			neworg[0] = org[0] + dir[0]
			neworg[1] = org[1] + dir[1]
			neworg[2] = org[2] + float32(sys.Rand()&63)

			dir.NormalizeFast()
			vel := float32(50 + (sys.Rand() & 63))
			dir = qmath.Scale(dir, vel)

			r.addParticle(now, partLavaSplash, neworg, 1, 4.5, float32(2.6+float64(sys.Rand()&31)*0.02), nil, dir)
		}
	}
}

func (r *Renderer) qmbTeleportSplash(now float64, org qmath.Vec3) {
	var neworg, angle qmath.Vec3
	var color partColour

	for i := -12; i <= 12; i += 6 {
		for j := -12; j <= 12; j += 6 {
			for k := -24; k <= 32; k += 8 {
				neworg[0] = org[0] + float32(i) + float32(sys.Rand()&3) - 1
				neworg[1] = org[1] + float32(j) + float32(sys.Rand()&3) - 1
				neworg[2] = org[2] + float32(k) + float32(sys.Rand()&3) - 1
				angle[0] = float32((sys.Rand() & 15) - 7)
				angle[1] = float32((sys.Rand() & 15) - 7)
				angle[2] = float32((sys.Rand() % 160) - 80)
				r.addParticle(now, partTeleFlare, neworg, 1, 1.8, float32(0.30+float64(sys.Rand()&7)*0.02), nil, angle)
			}
		}
	}

	color[0], color[1], color[2] = 140, 140, 255
	angle = qmath.Vec3{}
	for i := 0; i < 5; i++ {
		angle[2] = 0
		for j := 0; j < 5; j++ {
			qmath.AngleVectors(angle, nil, nil, &neworg)
			neworg = qmath.MA(org, 70, neworg)
			r.addParticle(now, partSparkRay, org, 1, float32(6+(i&3)), 5, &color, neworg)
			angle[2] += 360 / 5
		}
		angle[0] += 180 / 5
	}
}

func (r *Renderer) DetpackExplosion(now float64, org qmath.Vec3) {
	var neworg qmath.Vec3
	angle := qmath.Vec3{0, 0, 0}

	flame := colourForParticle(partInfernoFlame)

	contents := r.pointContents(org)
	if isUnderwater(contents) {
		r.addParticle(now, partBubble, org, 8, 2.8, 2.5, nil, zeroDir)
		r.addParticle(now, partBubble, org, 6, 2.2, 2.5, nil, zeroDir)
		r.addParticle(now, partFire, org, 10, 25, 0.75, &flame, zeroDir)
	} else {
		r.addParticle(now, partFire, org, 14, 33, 0.75, &flame, zeroDir)
	}

	for i := 0; i < 5; i++ {
		angle[2] = 0
		for j := 0; j < 5; j++ {
			qmath.AngleVectors(angle, nil, nil, &neworg)
			neworg = qmath.MA(org, 90, neworg)
			r.addParticle(now, partSparkRay, org, 1, float32(9+(i&3)), 0.75, nil, neworg)
			angle[2] += 360 / 5
		}
		angle[0] += 180 / 5
	}

	angle[2] = 0
	for theta := float32(0); float64(theta) < 2*float64(math.Pi); theta = float32(float64(theta) + 2*float64(math.Pi)/90) {
		angle[0] = float32(math.Cos(float64(theta)) * 350)
		angle[1] = float32(math.Sin(float64(theta)) * 350)
		r.addParticle(now, partShockwave, org, 1, 14, 0.75, nil, angle)
	}
}

func (r *Renderer) InfernoFlame(now, frametime float64, org qmath.Vec3) {
	if frametime != 0 {
		r.addParticle(now, partInfernoFlame, org, 1, 30, float32(13.125*frametime), nil, zeroDir)
		r.addParticle(now, partInfernoTrail, org, 2, 1.75, float32(45.0*frametime), nil, zeroDir)
		r.addParticle(now, partInfernoTrail, org, 2, 1.0, float32(52.5*frametime), nil, zeroDir)
	}
}

func (r *Renderer) StaticBubble(now float64, ent *Entity) {
	size := float32(2.9)
	if ent.Frame == 1 {
		size = 1.85
	}
	r.addParticle(now, partStaticBubble, ent.Origin, 1, size, oneFrameOnly, nil, zeroDir)
}

// ---- flashblend dlight bubbles (gl_rlight.c) ----

var bubbleSin, bubbleCos = bubbleCircle()

func bubbleCircle() (sin, cos [17]float32) {
	for i := 16; i >= 0; i-- {
		a := float32(float64(i) / 16.0 * float64(math.Pi) * 2)
		sin[16-i] = float32(math.Sin(float64(a)))
		cos[16-i] = float32(math.Cos(float64(a)))
	}
	return sin, cos
}

var bubbleColor = [NumLightTypes][4]float32{
	{0.2, 0.1, 0.05},   // dimlight or brightlight (LightDefault)
	{0.2, 0.1, 0.05},   // muzzleflash
	{0.2, 0.1, 0.05},   // explosion
	{0.2, 0.1, 0.05},   // rocket
	{0.5, 0.05, 0.05},  // red
	{0.05, 0.05, 0.3},  // blue
	{0.5, 0.05, 0.4},   // red + blue
	{0.05, 0.45, 0.05}, // green
	{0.5, 0.5, 0.5},    // white
}

// GlowsAroundView returns the radius of each light whose glow the view
// was inside of in the frame drawn last.
func (r *Renderer) GlowsAroundView() []float32 {
	return r.glows[:r.numGlows]
}

func (r *Renderer) renderLight(light *Light) {
	var v, right, up, center qmath.Vec3
	var edges [17]qmath.Vec3
	var ccol, ecol [4]byte

	// don't draw our own powerup glow and muzzleflashes
	if light.Key == (r.scene.ViewPlayer+1) ||
		light.Key == -(r.scene.ViewPlayer+1) { // muzzleflash keys are negative
		return
	}

	rad := float32(float64(light.Radius) * 0.35)
	v = qmath.Sub(light.Origin, r.ViewOrigin)
	length := v.Normalize()

	if length < rad {
		// view is inside the dlight
		r.glows[r.numGlows] = light.Radius
		r.numGlows++
		return
	}

	right, up = qmath.Basis(v)

	if length-rad > 8 {
		v = qmath.Scale(v, rad)
	} else {
		// make sure the light bubble will not be clipped by near z clip plane
		v = qmath.Scale(v, length-8)
	}

	center = qmath.Sub(light.Origin, v)

	ccol[0] = byte(bubbleColor[light.Type][0] * 255)
	ccol[1] = byte(bubbleColor[light.Type][1] * 255)
	ccol[2] = byte(bubbleColor[light.Type][2] * 255)
	ccol[3] = 255
	ecol = [4]byte{0, 0, 0, 255}

	for i := 16; i >= 0; i-- {
		for j := 0; j < 3; j++ {
			edges[16-i][j] = light.Origin[j] + (right[j]*bubbleCos[16-i]+up[j]*bubbleSin[16-i])*rad
		}
	}

	r.selectRun(pipeAddNoDepthWrite, r.whiteTexture())
	r.emitFan(center, ccol, ecol, edges[:], 17)
}

func (r *Renderer) renderLights() {
	r.numGlows = 0

	if FlashBlend.Float() == 0 {
		return
	}

	r.lightFrameCount = r.frameCount + 1 // because the count hasn't advanced yet for this frame

	for i := uint(0); i < MaxLights/32; i++ {
		if r.scene.ActiveLights[i] != 0 {
			for j := uint(0); j < 32; j++ {
				if r.scene.ActiveLights[i]&(1<<j) != 0 && i*32+j < MaxLights {
					l := &r.scene.Lights[i*32+j]

					if l.Bubble != 0 && int(FlashBlend.Float()) != 2 {
						// C shifts an int by up to 63; x86 masks the count to 5 bits
						r.markLights(r.world, l, 1<<((i*32+j)&31), 0)
					} else {
						r.renderLight(l)
					}
				}
			}
		}
	}

	r.flushRun()
}
