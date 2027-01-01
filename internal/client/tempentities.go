// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

package client

import (
	"math"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/pmove"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
	"github.com/classicq/classicq/internal/sound"
	"github.com/classicq/classicq/internal/sys"
)

const maxBeams = 32

type beam struct {
	entity     int
	model      *model.Model
	endTime    float32
	start, end qmath.Vec3
}

const maxExplosions = 32

type explosion struct {
	prev, next *explosion
	origin     qmath.Vec3
	start      float32
	model      *model.Model
}

// TempEntities are the effects the server only announces and the client
// plays out itself: the lightning beams and the explosion sprites.
type TempEntities struct {
	game     *Game
	session  *Session
	scene    *render.Scene
	renderer *render.Renderer
	mixer    *sound.Mixer
	move     *pmove.State
	input    *Input

	playerBeamEnd  qmath.Vec3
	explosionsHead explosion
	freeExplosions *explosion // the free ones, linked
	explosionModel *model.Model
	bolt1Model     *model.Model
	bolt2Model     *model.Model
	bolt3Model     *model.Model

	sfxWizHit    *sound.Effect
	sfxKnightHit *sound.Effect
	sfxTink1     *sound.Effect
	sfxRic1      *sound.Effect
	sfxRic2      *sound.Effect
	sfxRic3      *sound.Effect
	sfxExplosion *sound.Effect

	beams      [maxBeams]beam
	explosions [maxExplosions]explosion
}

func (te *TempEntities) initTempEntities() {
	te.sfxWizHit = te.mixer.Precache("wizard/hit.wav")
	te.sfxKnightHit = te.mixer.Precache("hknight/hit.wav")
	te.sfxTink1 = te.mixer.Precache("weapons/tink1.wav")
	te.sfxRic1 = te.mixer.Precache("weapons/ric1.wav")
	te.sfxRic2 = te.mixer.Precache("weapons/ric2.wav")
	te.sfxRic3 = te.mixer.Precache("weapons/ric3.wav")
	te.sfxExplosion = te.mixer.Precache("weapons/r_exp3.wav")
}

// ClearTempEntities forgets the beams and the explosions.
func (te *TempEntities) ClearTempEntities() {
	te.explosionModel = nil
	te.bolt1Model = nil
	te.bolt2Model = nil
	te.bolt3Model = nil

	te.beams = [maxBeams]beam{}
	te.explosions = [maxExplosions]explosion{}

	// link explosions
	te.freeExplosions = &te.explosions[0]
	te.explosionsHead.next = &te.explosionsHead
	te.explosionsHead.prev = &te.explosionsHead

	for i := range maxExplosions - 1 {
		te.explosions[i].next = &te.explosions[i+1]
	}
}

func (te *TempEntities) allocExplosion() *explosion {
	var ex *explosion

	if te.freeExplosions != nil {
		// take a free explosion if possible
		ex = te.freeExplosions
		te.freeExplosions = ex.next
	} else {
		// grab the oldest one otherwise
		ex = te.explosionsHead.prev
		ex.prev.next = ex.next
		ex.next.prev = ex.prev
	}

	// put the explosion at the start of the list
	ex.prev = &te.explosionsHead
	ex.next = te.explosionsHead.next
	ex.next.prev = ex
	ex.prev.next = ex

	return ex
}

func (te *TempEntities) freeExplosion(ex *explosion) {
	// remove from linked active list
	ex.prev.next = ex.next
	ex.next.prev = ex.prev

	// insert into front linked free list
	ex.next = te.freeExplosions
	te.freeExplosions = ex
}

func (te *TempEntities) parseBeam(msg *protocol.Buffer, m *model.Model) {
	var start qmath.Vec3

	ent := msg.ReadInt16()

	start[0] = te.session.readCoord(msg)
	start[1] = te.session.readCoord(msg)
	start[2] = te.session.readCoord(msg)

	var end qmath.Vec3
	end[0] = te.session.readCoord(msg)
	end[1] = te.session.readCoord(msg)
	end[2] = te.session.readCoord(msg)

	if ent == te.game.viewPlayerNum+1 {
		te.playerBeamEnd = end // for trueLightning
	}

	// override any beam with the same entity
	for i := range maxBeams {
		b := &te.beams[i]
		if b.entity == ent {
			b.model = m
			b.endTime = float32(te.game.Time + 0.2)
			b.start = start
			b.end = end
			return
		}
	}

	// find a free beam
	for i := range maxBeams {
		b := &te.beams[i]
		if b.model == nil || float64(b.endTime) < te.game.Time {
			b.entity = ent
			b.model = m
			b.endTime = float32(te.game.Time + 0.2)
			b.start = start
			b.end = end
			return
		}
	}
	console.DPrintf("beam list overflow!\n")
}

// requiredModel loads a model the effects cannot do without.
func requiredModel(name string) *model.Model {
	mod, err := model.ForName(name)
	if err != nil {
		qerr.Errorf("%v", err)
	}
	return mod
}

func (te *TempEntities) explosionSprite(pos qmath.Vec3) {
	ex := te.allocExplosion()
	ex.origin = pos
	ex.start = float32(te.game.Time)
	if te.explosionModel == nil {
		te.explosionModel = requiredModel("progs/s_explod.spr")
	}
	ex.model = te.explosionModel
}

func (te *TempEntities) readTempEntityPos(msg *protocol.Buffer) qmath.Vec3 {
	var pos qmath.Vec3
	pos[0] = te.session.readCoord(msg)
	pos[1] = te.session.readCoord(msg)
	pos[2] = te.session.readCoord(msg)
	return pos
}

func (te *TempEntities) spikeSound(pos qmath.Vec3) {
	if sys.Rand()%5 != 0 {
		te.mixer.Start(-1, 0, te.sfxTink1, pos, 1, 1)
	} else {
		rnd := sys.Rand() & 3
		if rnd == 1 {
			te.mixer.Start(-1, 0, te.sfxRic1, pos, 1, 1)
		} else if rnd == 2 {
			te.mixer.Start(-1, 0, te.sfxRic2, pos, 1, 1)
		} else {
			te.mixer.Start(-1, 0, te.sfxRic3, pos, 1, 1)
		}
	}
}

func (te *TempEntities) parseTempEntity(msg *protocol.Buffer) {
	kind := msg.ReadUint8()
	switch kind {
	case protocol.TEWizSpike: // spike hitting wall
		pos := te.readTempEntityPos(msg)
		te.renderer.RunParticleEffect(te.game.Time, pos, qmath.Vec3{}, 20, 30)
		te.mixer.Start(-1, 0, te.sfxWizHit, pos, 1, 1)

	case protocol.TEKnightSpike: // spike hitting wall
		pos := te.readTempEntityPos(msg)
		te.renderer.RunParticleEffect(te.game.Time, pos, qmath.Vec3{}, 226, 20)
		te.mixer.Start(-1, 0, te.sfxKnightHit, pos, 1, 1)

	case protocol.TESpike: // spike hitting wall
		pos := te.readTempEntityPos(msg)
		te.renderer.RunParticleEffect(te.game.Time, pos, qmath.Vec3{}, 0, 10)
		te.spikeSound(pos)

	case protocol.TESuperSpike: // super spike hitting wall
		pos := te.readTempEntityPos(msg)
		te.renderer.RunParticleEffect(te.game.Time, pos, qmath.Vec3{}, 0, 20)
		te.spikeSound(pos)

	case protocol.TEExplosion: // rocket explosion
		pos := te.readTempEntityPos(msg)
		if render.ExplosionType.Float() == 2 {
			te.renderer.TeleportSplash(te.game.Time, pos) // teleport splash
		} else if render.ExplosionType.Float() == 3 {
			te.renderer.RunParticleEffect(te.game.Time, pos, qmath.Vec3{}, 225, 50) // lightning blood
		} else if render.ExplosionType.Float() == 4 {
			te.renderer.RunParticleEffect(te.game.Time, pos, qmath.Vec3{}, 73, 20*32) // big blood
		} else if render.ExplosionType.Float() == 5 {
			te.renderer.RunParticleEffect(te.game.Time, pos, qmath.Vec3{}, 0, 20*14) // dbl gunshot
		} else if render.ExplosionType.Float() == 6 {
			te.renderer.BlobExplosion(te.game.Time, pos) // blob explosion
		} else if render.ExplosionType.Float() == 7 && te.renderer.QMBLoaded && render.PartExplosions.Float() != 0 {
			te.renderer.DetpackExplosion(te.game.Time, pos) // detpack explosion
		} else { // sprite and particles
			if te.renderer.ParticleExplosion(te.game.Time, pos) { // normal explosion
				te.explosionSprite(pos)
			}
		}

		if ExplosionLight.Float() != 0 {
			dl := allocLight(te.scene, 0)
			dl.Origin = pos
			dl.Radius = 150 + 200*qtext.Bound(float32(0), ExplosionLight.Float(), float32(1))
			dl.Die = float32(te.game.Time + 0.5)
			dl.Decay = 300
			dl.Type = lightColor(explosionLightColor.Float(), render.LightExplosion, true)
		}
		te.mixer.Start(-1, 0, te.sfxExplosion, pos, 1, 1)

	case protocol.TETarExplosion: // tarbaby explosion
		pos := te.readTempEntityPos(msg)
		te.renderer.BlobExplosion(te.game.Time, pos)
		te.mixer.Start(-1, 0, te.sfxExplosion, pos, 1, 1)

	case protocol.TELightning1: // lightning bolts
		if te.bolt1Model == nil {
			te.bolt1Model = requiredModel("progs/bolt.mdl")
		}
		te.parseBeam(msg, te.bolt1Model)

	case protocol.TELightning2: // lightning bolts
		if te.bolt2Model == nil {
			te.bolt2Model = requiredModel("progs/bolt2.mdl")
		}
		te.parseBeam(msg, te.bolt2Model)

	case protocol.TELightning3: // lightning bolts
		if te.bolt3Model == nil {
			te.bolt3Model = requiredModel("progs/bolt3.mdl")
		}
		te.parseBeam(msg, te.bolt3Model)

	case protocol.TELavaSplash:
		pos := te.readTempEntityPos(msg)
		te.renderer.LavaSplash(te.game.Time, pos)

	case protocol.TETeleport:
		pos := te.readTempEntityPos(msg)
		te.renderer.TeleportSplash(te.game.Time, pos)

	case protocol.TEGunshot: // bullet hitting wall
		cnt := msg.ReadUint8()
		pos := te.readTempEntityPos(msg)
		te.renderer.RunParticleEffect(te.game.Time, pos, qmath.Vec3{}, 0, 20*cnt)

	case protocol.TEBlood: // bullets hitting body
		cnt := msg.ReadUint8()
		pos := te.readTempEntityPos(msg)
		te.renderer.RunParticleEffect(te.game.Time, pos, qmath.Vec3{}, 73, 20*cnt)

	case protocol.TELightningBlood: // lightning hitting body
		pos := te.readTempEntityPos(msg)
		te.renderer.RunParticleEffect(te.game.Time, pos, qmath.Vec3{}, 225, 50)

	default:
		qerr.Errorf("bad temp entity type")
	}
}

func (te *TempEntities) updateBeams() {
	var ent render.Entity
	var dist qmath.Vec3
	var yaw, pitch float32

	factor := qtext.Bound(float32(0), trueLightning.Float(), te.game.trueLightning)

	// update lightning
	for i := range maxBeams {
		b := &te.beams[i]
		if b.model == nil || float64(b.endTime) < te.game.Time {
			continue
		}

		// if coming from the player, update the start position
		if b.entity == te.game.viewPlayerNum+1 {
			b.start = te.game.simOrigin
			b.start[2] += te.game.crouch + qtext.Bound(float32(-7), viewHeight.Float(), float32(4))
			if trueLightning.Float() != 0 {
				var destAngles qmath.Vec3

				// a demo has no connection to take the frame time from
				if trueLightning.Float() == 2 && te.session.Conn != nil {
					frameTime := te.session.Conn.frameTime()
					if uint(te.session.NetChan.OutgoingSequence) > te.input.attackOutgoingSequence {
						myTime := uint64(uint(te.session.NetChan.OutgoingSequence-1)-te.input.attackOutgoingSequence) * frameTime
						myTime = myTime - (myTime % 100000) + (frameTime - 1)
						mySeqNum := te.input.attackOutgoingSequence + uint(myTime/frameTime)
						destAngles = te.game.Frames[mySeqNum&protocol.UpdateMask].cmd.Angles
					} else {
						destAngles = te.game.Frames[(te.session.NetChan.OutgoingSequence-1)&protocol.UpdateMask].cmd.Angles
					}
				} else {
					destAngles = te.game.simAngles
				}

				v := qmath.Sub(te.playerBeamEnd, te.game.simOrigin)
				v[2] -= 22 // adjust for view height
				var ang qmath.Vec3
				vecToAngles(v, &ang)

				// lerp pitch
				ang[0] = -ang[0]
				if ang[0] < -180 {
					ang[0] += 360
				}
				ang[0] += (destAngles[0] - ang[0]) * factor

				// lerp yaw
				delta := destAngles[1] - ang[1]
				if delta > 180 {
					delta -= 360
				}
				if delta < -180 {
					delta += 360
				}
				ang[1] += delta * factor
				ang[2] = 0

				var forward qmath.Vec3
				qmath.AngleVectors(ang, &forward, nil, nil)
				forward = qmath.Scale(forward, 600)
				org := te.game.simOrigin
				org[2] += 16
				b.end = qmath.Add(org, forward)

				trace := te.move.TraceLine(&org, &b.end)
				if trace.Fraction < 1 {
					b.end = trace.EndPos
				}
			}
		}

		// calculate pitch and yaw
		dist.SetSub(&b.end, &b.start)

		if dist[1] == 0 && dist[0] == 0 {
			yaw = 0
			if dist[2] > 0 {
				pitch = 90
			} else {
				pitch = 270
			}
		} else {
			yaw = float32(math.Atan2(float64(dist[1]), float64(dist[0])) * 180 / math.Pi)
			if yaw < 0 {
				yaw += 360
			}

			forward := float32(math.Sqrt(float64(dist[0]*dist[0] + dist[1]*dist[1])))
			pitch = float32(math.Atan2(float64(dist[2]), float64(forward)) * 180 / math.Pi)
			if pitch < 0 {
				pitch += 360
			}
		}

		// add new entities for the lightning, no more than the scene holds:
		// the length is whatever the server sent
		org := b.start
		d := dist.Normalize()
		dist.SetScale(&dist, 30)
		for n := 0; d > 0 && n < cap(te.scene.Entities); n, d = n+1, d-30 {
			ent.Origin = org
			ent.Model = b.model
			ent.Angles[0] = pitch
			ent.Angles[1] = yaw
			ent.Angles[2] = float32(sys.Rand() % 360)

			te.scene.Add(&ent)

			org.SetAdd(&org, &dist)
		}
	}
}

func (te *TempEntities) updateExplosions() {
	var ent render.Entity

	head := &te.explosionsHead
	for ex := head.next; ex != head; {
		next := ex.next
		f := int(10 * (te.game.Time - float64(ex.start)))
		if f >= ex.model.NumFrames {
			te.freeExplosion(ex)
			ex = next
			continue
		}

		ent.Origin = ex.origin
		ent.Model = ex.model
		ent.Frame = f

		te.scene.Add(&ent)
		ex = next
	}
}

func (te *TempEntities) updateTempEntities() {
	te.updateBeams()
	te.updateExplosions()
}
