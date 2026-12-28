// Copyright (C) 1996-1997 Id Software, Inc.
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

package client

import (
	"math"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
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

func (c *Client) initTempEntities() {
	c.sfxWizHit = c.mixer.Precache("wizard/hit.wav")
	c.sfxKnightHit = c.mixer.Precache("hknight/hit.wav")
	c.sfxTink1 = c.mixer.Precache("weapons/tink1.wav")
	c.sfxRic1 = c.mixer.Precache("weapons/ric1.wav")
	c.sfxRic2 = c.mixer.Precache("weapons/ric2.wav")
	c.sfxRic3 = c.mixer.Precache("weapons/ric3.wav")
	c.sfxExplosion = c.mixer.Precache("weapons/r_exp3.wav")
}

// ClearTempEntities forgets the beams and the explosions.
func (c *Client) ClearTempEntities() {
	c.explosionModel = nil
	c.bolt1Model = nil
	c.bolt2Model = nil
	c.bolt3Model = nil

	c.beams = [maxBeams]beam{}
	c.explosions = [maxExplosions]explosion{}

	// link explosions
	c.freeExplosions = &c.explosions[0]
	c.explosionsHead.next = &c.explosionsHead
	c.explosionsHead.prev = &c.explosionsHead

	for i := range maxExplosions - 1 {
		c.explosions[i].next = &c.explosions[i+1]
	}
}

func (c *Client) allocExplosion() *explosion {
	var ex *explosion

	if c.freeExplosions != nil {
		// take a free explosion if possible
		ex = c.freeExplosions
		c.freeExplosions = ex.next
	} else {
		// grab the oldest one otherwise
		ex = c.explosionsHead.prev
		ex.prev.next = ex.next
		ex.next.prev = ex.prev
	}

	// put the explosion at the start of the list
	ex.prev = &c.explosionsHead
	ex.next = c.explosionsHead.next
	ex.next.prev = ex
	ex.prev.next = ex

	return ex
}

func (c *Client) freeExplosion(ex *explosion) {
	// remove from linked active list
	ex.prev.next = ex.next
	ex.next.prev = ex.prev

	// insert into front linked free list
	ex.next = c.freeExplosions
	c.freeExplosions = ex
}

func (c *Client) parseBeam(m *model.Model) {
	var start qmath.Vec3

	ent := c.netMessage.ReadInt16()

	start[0] = c.readCoord()
	start[1] = c.readCoord()
	start[2] = c.readCoord()

	var end qmath.Vec3
	end[0] = c.readCoord()
	end[1] = c.readCoord()
	end[2] = c.readCoord()

	if ent == c.Game.viewPlayerNum+1 {
		c.playerBeamEnd = end // for trueLightning
	}

	// override any beam with the same entity
	for i := range maxBeams {
		b := &c.beams[i]
		if b.entity == ent {
			b.model = m
			b.endTime = float32(c.Game.Time + 0.2)
			b.start = start
			b.end = end
			return
		}
	}

	// find a free beam
	for i := range maxBeams {
		b := &c.beams[i]
		if b.model == nil || float64(b.endTime) < c.Game.Time {
			b.entity = ent
			b.model = m
			b.endTime = float32(c.Game.Time + 0.2)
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

func (c *Client) explosionSprite(pos qmath.Vec3) {
	ex := c.allocExplosion()
	ex.origin = pos
	ex.start = float32(c.Game.Time)
	if c.explosionModel == nil {
		c.explosionModel = requiredModel("progs/s_explod.spr")
	}
	ex.model = c.explosionModel
}

func (c *Client) readTempEntityPos() qmath.Vec3 {
	var pos qmath.Vec3
	pos[0] = c.readCoord()
	pos[1] = c.readCoord()
	pos[2] = c.readCoord()
	return pos
}

func (c *Client) spikeSound(pos qmath.Vec3) {
	if sys.Rand()%5 != 0 {
		c.mixer.Start(-1, 0, c.sfxTink1, pos, 1, 1)
	} else {
		rnd := sys.Rand() & 3
		if rnd == 1 {
			c.mixer.Start(-1, 0, c.sfxRic1, pos, 1, 1)
		} else if rnd == 2 {
			c.mixer.Start(-1, 0, c.sfxRic2, pos, 1, 1)
		} else {
			c.mixer.Start(-1, 0, c.sfxRic3, pos, 1, 1)
		}
	}
}

func (c *Client) parseTempEntity() {
	kind := c.netMessage.ReadUint8()
	switch kind {
	case protocol.TEWizSpike: // spike hitting wall
		pos := c.readTempEntityPos()
		c.renderer.RunParticleEffect(c.Game.Time, pos, qmath.Vec3{}, 20, 30)
		c.mixer.Start(-1, 0, c.sfxWizHit, pos, 1, 1)

	case protocol.TEKnightSpike: // spike hitting wall
		pos := c.readTempEntityPos()
		c.renderer.RunParticleEffect(c.Game.Time, pos, qmath.Vec3{}, 226, 20)
		c.mixer.Start(-1, 0, c.sfxKnightHit, pos, 1, 1)

	case protocol.TESpike: // spike hitting wall
		pos := c.readTempEntityPos()
		c.renderer.RunParticleEffect(c.Game.Time, pos, qmath.Vec3{}, 0, 10)
		c.spikeSound(pos)

	case protocol.TESuperSpike: // super spike hitting wall
		pos := c.readTempEntityPos()
		c.renderer.RunParticleEffect(c.Game.Time, pos, qmath.Vec3{}, 0, 20)
		c.spikeSound(pos)

	case protocol.TEExplosion: // rocket explosion
		pos := c.readTempEntityPos()
		if render.ExplosionType.Float() == 2 {
			c.renderer.TeleportSplash(c.Game.Time, pos) // teleport splash
		} else if render.ExplosionType.Float() == 3 {
			c.renderer.RunParticleEffect(c.Game.Time, pos, qmath.Vec3{}, 225, 50) // lightning blood
		} else if render.ExplosionType.Float() == 4 {
			c.renderer.RunParticleEffect(c.Game.Time, pos, qmath.Vec3{}, 73, 20*32) // big blood
		} else if render.ExplosionType.Float() == 5 {
			c.renderer.RunParticleEffect(c.Game.Time, pos, qmath.Vec3{}, 0, 20*14) // dbl gunshot
		} else if render.ExplosionType.Float() == 6 {
			c.renderer.BlobExplosion(c.Game.Time, pos) // blob explosion
		} else if render.ExplosionType.Float() == 7 && c.renderer.QMBLoaded && render.PartExplosions.Float() != 0 {
			c.renderer.DetpackExplosion(c.Game.Time, pos) // detpack explosion
		} else { // sprite and particles
			if c.renderer.ParticleExplosion(c.Game.Time, pos) { // normal explosion
				c.explosionSprite(pos)
			}
		}

		if ExplosionLight.Float() != 0 {
			dl := c.allocLight(0)
			dl.Origin = pos
			dl.Radius = 150 + 200*qtext.Bound(float32(0), ExplosionLight.Float(), float32(1))
			dl.Die = float32(c.Game.Time + 0.5)
			dl.Decay = 300
			dl.Type = lightColor(explosionLightColor.Float(), render.LightExplosion, true)
		}
		c.mixer.Start(-1, 0, c.sfxExplosion, pos, 1, 1)

	case protocol.TETarExplosion: // tarbaby explosion
		pos := c.readTempEntityPos()
		c.renderer.BlobExplosion(c.Game.Time, pos)
		c.mixer.Start(-1, 0, c.sfxExplosion, pos, 1, 1)

	case protocol.TELightning1: // lightning bolts
		if c.bolt1Model == nil {
			c.bolt1Model = requiredModel("progs/bolt.mdl")
		}
		c.parseBeam(c.bolt1Model)

	case protocol.TELightning2: // lightning bolts
		if c.bolt2Model == nil {
			c.bolt2Model = requiredModel("progs/bolt2.mdl")
		}
		c.parseBeam(c.bolt2Model)

	case protocol.TELightning3: // lightning bolts
		if c.bolt3Model == nil {
			c.bolt3Model = requiredModel("progs/bolt3.mdl")
		}
		c.parseBeam(c.bolt3Model)

	case protocol.TELavaSplash:
		pos := c.readTempEntityPos()
		c.renderer.LavaSplash(c.Game.Time, pos)

	case protocol.TETeleport:
		pos := c.readTempEntityPos()
		c.renderer.TeleportSplash(c.Game.Time, pos)

	case protocol.TEGunshot: // bullet hitting wall
		cnt := c.netMessage.ReadUint8()
		pos := c.readTempEntityPos()
		c.renderer.RunParticleEffect(c.Game.Time, pos, qmath.Vec3{}, 0, 20*cnt)

	case protocol.TEBlood: // bullets hitting body
		cnt := c.netMessage.ReadUint8()
		pos := c.readTempEntityPos()
		c.renderer.RunParticleEffect(c.Game.Time, pos, qmath.Vec3{}, 73, 20*cnt)

	case protocol.TELightningBlood: // lightning hitting body
		pos := c.readTempEntityPos()
		c.renderer.RunParticleEffect(c.Game.Time, pos, qmath.Vec3{}, 225, 50)

	default:
		qerr.Errorf("bad temp entity type")
	}
}

func (c *Client) updateBeams() {
	var ent render.Entity
	var dist qmath.Vec3
	var yaw, pitch float32

	factor := qtext.Bound(float32(0), trueLightning.Float(), c.Game.trueLightning)

	// update lightning
	for i := range maxBeams {
		b := &c.beams[i]
		if b.model == nil || float64(b.endTime) < c.Game.Time {
			continue
		}

		// if coming from the player, update the start position
		if b.entity == c.Game.viewPlayerNum+1 {
			b.start = c.Game.simOrigin
			b.start[2] += c.Game.crouch + qtext.Bound(float32(-7), viewHeight.Float(), float32(4))
			if trueLightning.Float() != 0 {
				var destAngles qmath.Vec3

				// a demo has no connection to take the frame time from
				if trueLightning.Float() == 2 && c.Session.Conn != nil {
					frameTime := c.Session.Conn.frameTime()
					if uint(c.Session.NetChan.OutgoingSequence) > c.attackOutgoingSequence {
						myTime := uint64(uint(c.Session.NetChan.OutgoingSequence-1)-c.attackOutgoingSequence) * frameTime
						myTime = myTime - (myTime % 100000) + (frameTime - 1)
						mySeqNum := c.attackOutgoingSequence + uint(myTime/frameTime)
						destAngles = c.Game.Frames[mySeqNum&protocol.UpdateMask].cmd.Angles
					} else {
						destAngles = c.Game.Frames[(c.Session.NetChan.OutgoingSequence-1)&protocol.UpdateMask].cmd.Angles
					}
				} else {
					destAngles = c.Game.simAngles
				}

				v := qmath.Sub(c.playerBeamEnd, c.Game.simOrigin)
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
				org := c.Game.simOrigin
				org[2] += 16
				b.end = qmath.Add(org, forward)

				trace := c.moveState.TraceLine(&org, &b.end)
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

		// add new entities for the lightning
		org := b.start
		d := dist.Normalize()
		dist.SetScale(&dist, 30)
		for ; d > 0; d -= 30 {
			ent.Origin = org
			ent.Model = b.model
			ent.Angles[0] = pitch
			ent.Angles[1] = yaw
			ent.Angles[2] = float32(sys.Rand() % 360)

			c.Scene.Add(&ent)

			org.SetAdd(&org, &dist)
		}
	}
}

func (c *Client) updateExplosions() {
	var ent render.Entity

	head := &c.explosionsHead
	for ex := head.next; ex != head; {
		next := ex.next
		f := int(10 * (c.Game.Time - float64(ex.start)))
		if f >= ex.model.NumFrames {
			c.freeExplosion(ex)
			ex = next
			continue
		}

		ent.Origin = ex.origin
		ent.Model = ex.model
		ent.Frame = f

		c.Scene.Add(&ent)
		ex = next
	}
}

func (c *Client) updateTempEntities() {
	c.updateBeams()
	c.updateExplosions()
}
