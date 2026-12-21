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

package engine

import (
	"math"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
	"github.com/classicq/classicq/internal/sound"
	"github.com/classicq/classicq/internal/sys"
)

// cl_tent.c -- client side temporary entities

const MAX_BEAMS = 32

type beam_t struct {
	entity     int
	model      *model.Model
	endtime    float32
	start, end qmath.Vec3
}

var cl_beams [MAX_BEAMS]beam_t

var playerbeam_end qmath.Vec3

const MAX_EXPLOSIONS = 32

type explosion_t struct {
	prev, next *explosion_t
	origin     qmath.Vec3
	start      float32
	model      *model.Model
}

// cl_free_explosions = linear linked list of free explosions
var cl_explosions [MAX_EXPLOSIONS]explosion_t
var cl_explosions_headnode explosion_t
var cl_free_explosions *explosion_t

var cl_explo_mod, cl_bolt1_mod, cl_bolt2_mod, cl_bolt3_mod *model.Model

var cl_sfx_wizhit, cl_sfx_knighthit, cl_sfx_tink1, cl_sfx_ric1, cl_sfx_ric2, cl_sfx_ric3, cl_sfx_r_exp3 *sound.Effect

func (c *Client) CL_InitTEnts() {
	cl_sfx_wizhit = c.mixer.Precache("wizard/hit.wav")
	cl_sfx_knighthit = c.mixer.Precache("hknight/hit.wav")
	cl_sfx_tink1 = c.mixer.Precache("weapons/tink1.wav")
	cl_sfx_ric1 = c.mixer.Precache("weapons/ric1.wav")
	cl_sfx_ric2 = c.mixer.Precache("weapons/ric2.wav")
	cl_sfx_ric3 = c.mixer.Precache("weapons/ric3.wav")
	cl_sfx_r_exp3 = c.mixer.Precache("weapons/r_exp3.wav")
}

func CL_ClearTEnts() {
	cl_explo_mod = nil
	cl_bolt1_mod = nil
	cl_bolt2_mod = nil
	cl_bolt3_mod = nil

	cl_beams = [MAX_BEAMS]beam_t{}
	cl_explosions = [MAX_EXPLOSIONS]explosion_t{}

	// link explosions
	cl_free_explosions = &cl_explosions[0]
	cl_explosions_headnode.next = &cl_explosions_headnode
	cl_explosions_headnode.prev = &cl_explosions_headnode

	for i := 0; i < MAX_EXPLOSIONS-1; i++ {
		cl_explosions[i].next = &cl_explosions[i+1]
	}
}

func CL_AllocExplosion() *explosion_t {
	var ex *explosion_t

	if cl_free_explosions != nil {
		// take a free explosion if possible
		ex = cl_free_explosions
		cl_free_explosions = ex.next
	} else {
		// grab the oldest one otherwise
		ex = cl_explosions_headnode.prev
		ex.prev.next = ex.next
		ex.next.prev = ex.prev
	}

	// put the explosion at the start of the list
	ex.prev = &cl_explosions_headnode
	ex.next = cl_explosions_headnode.next
	ex.next.prev = ex
	ex.prev.next = ex

	return ex
}

func CL_FreeExplosion(ex *explosion_t) {
	// remove from linked active list
	ex.prev.next = ex.next
	ex.next.prev = ex.prev

	// insert into front linked free list
	ex.next = cl_free_explosions
	cl_free_explosions = ex
}

func CL_ParseBeam(m *model.Model) {
	var start, end qmath.Vec3

	ent := cl_net_message.ReadInt16()

	start[0] = MSG_ReadCoord()
	start[1] = MSG_ReadCoord()
	start[2] = MSG_ReadCoord()

	end[0] = MSG_ReadCoord()
	end[1] = MSG_ReadCoord()
	end[2] = MSG_ReadCoord()

	if ent == cl.viewplayernum+1 {
		playerbeam_end = end // for cl_trueLightning
	}

	// override any beam with the same entity
	for i := 0; i < MAX_BEAMS; i++ {
		b := &cl_beams[i]
		if b.entity == ent {
			b.model = m
			b.endtime = float32(cl.time + 0.2)
			b.start = start
			b.end = end
			return
		}
	}

	// find a free beam
	for i := 0; i < MAX_BEAMS; i++ {
		b := &cl_beams[i]
		if b.model == nil || float64(b.endtime) < cl.time {
			b.entity = ent
			b.model = m
			b.endtime = float32(cl.time + 0.2)
			b.start = start
			b.end = end
			return
		}
	}
	console.DPrintf("beam list overflow!\n")
}

func CL_ExplosionSprite(pos qmath.Vec3) {
	ex := CL_AllocExplosion()
	ex.origin = pos
	ex.start = float32(cl.time)
	if cl_explo_mod == nil {
		cl_explo_mod = model.ForName("progs/s_explod.spr", true)
	}
	ex.model = cl_explo_mod
}

func cl_readTEntPos() qmath.Vec3 {
	var pos qmath.Vec3
	pos[0] = MSG_ReadCoord()
	pos[1] = MSG_ReadCoord()
	pos[2] = MSG_ReadCoord()
	return pos
}

func (c *Client) cl_spikeSound(pos qmath.Vec3) {
	if sys.Rand()%5 != 0 {
		c.mixer.Start(-1, 0, cl_sfx_tink1, pos, 1, 1)
	} else {
		rnd := sys.Rand() & 3
		if rnd == 1 {
			c.mixer.Start(-1, 0, cl_sfx_ric1, pos, 1, 1)
		} else if rnd == 2 {
			c.mixer.Start(-1, 0, cl_sfx_ric2, pos, 1, 1)
		} else {
			c.mixer.Start(-1, 0, cl_sfx_ric3, pos, 1, 1)
		}
	}
}

func (c *Client) CL_ParseTEnt() {
	type_ := cl_net_message.ReadUint8()
	switch type_ {
	case protocol.TEWizSpike: // spike hitting wall
		pos := cl_readTEntPos()
		c.renderer.RunParticleEffect(cl.time, pos, qmath.Vec3{}, 20, 30)
		c.mixer.Start(-1, 0, cl_sfx_wizhit, pos, 1, 1)

	case protocol.TEKnightSpike: // spike hitting wall
		pos := cl_readTEntPos()
		c.renderer.RunParticleEffect(cl.time, pos, qmath.Vec3{}, 226, 20)
		c.mixer.Start(-1, 0, cl_sfx_knighthit, pos, 1, 1)

	case protocol.TESpike: // spike hitting wall
		pos := cl_readTEntPos()
		c.renderer.RunParticleEffect(cl.time, pos, qmath.Vec3{}, 0, 10)
		c.cl_spikeSound(pos)

	case protocol.TESuperSpike: // super spike hitting wall
		pos := cl_readTEntPos()
		c.renderer.RunParticleEffect(cl.time, pos, qmath.Vec3{}, 0, 20)
		c.cl_spikeSound(pos)

	case protocol.TEExplosion: // rocket explosion
		pos := cl_readTEntPos()
		if render.ExplosionType.Float() == 2 {
			c.renderer.TeleportSplash(cl.time, pos) // teleport splash
		} else if render.ExplosionType.Float() == 3 {
			c.renderer.RunParticleEffect(cl.time, pos, qmath.Vec3{}, 225, 50) // lightning blood
		} else if render.ExplosionType.Float() == 4 {
			c.renderer.RunParticleEffect(cl.time, pos, qmath.Vec3{}, 73, 20*32) // big blood
		} else if render.ExplosionType.Float() == 5 {
			c.renderer.RunParticleEffect(cl.time, pos, qmath.Vec3{}, 0, 20*14) // dbl gunshot
		} else if render.ExplosionType.Float() == 6 {
			c.renderer.BlobExplosion(cl.time, pos) // blob explosion
		} else if render.ExplosionType.Float() == 7 && c.renderer.QMBLoaded && render.PartExplosions.Float() != 0 {
			c.renderer.DetpackExplosion(cl.time, pos) // detpack explosion
		} else { // sprite and particles
			if c.renderer.ParticleExplosion(cl.time, pos) { // normal explosion
				CL_ExplosionSprite(pos)
			}
		}

		if r_explosionlight.Float() != 0 {
			dl := CL_AllocDlight(0)
			dl.Origin = pos
			dl.Radius = 150 + 200*qtext.Bound(float32(0), r_explosionlight.Float(), float32(1))
			dl.Die = float32(cl.time + 0.5)
			dl.Decay = 300
			dl.Type = int(dlightColor(r_explosionlightcolor.Float(), render.LightExplosion, true))
		}
		c.mixer.Start(-1, 0, cl_sfx_r_exp3, pos, 1, 1)

	case protocol.TETarExplosion: // tarbaby explosion
		pos := cl_readTEntPos()
		c.renderer.BlobExplosion(cl.time, pos)
		c.mixer.Start(-1, 0, cl_sfx_r_exp3, pos, 1, 1)

	case protocol.TELightning1: // lightning bolts
		if cl_bolt1_mod == nil {
			cl_bolt1_mod = model.ForName("progs/bolt.mdl", true)
		}
		CL_ParseBeam(cl_bolt1_mod)

	case protocol.TELightning2: // lightning bolts
		if cl_bolt2_mod == nil {
			cl_bolt2_mod = model.ForName("progs/bolt2.mdl", true)
		}
		CL_ParseBeam(cl_bolt2_mod)

	case protocol.TELightning3: // lightning bolts
		if cl_bolt3_mod == nil {
			cl_bolt3_mod = model.ForName("progs/bolt3.mdl", true)
		}
		CL_ParseBeam(cl_bolt3_mod)

	case protocol.TELavaSplash:
		pos := cl_readTEntPos()
		c.renderer.LavaSplash(cl.time, pos)

	case protocol.TETeleport:
		pos := cl_readTEntPos()
		c.renderer.TeleportSplash(cl.time, pos)

	case protocol.TEGunshot: // bullet hitting wall
		cnt := cl_net_message.ReadUint8()
		pos := cl_readTEntPos()
		c.renderer.RunParticleEffect(cl.time, pos, qmath.Vec3{}, 0, 20*cnt)

	case protocol.TEBlood: // bullets hitting body
		cnt := cl_net_message.ReadUint8()
		pos := cl_readTEntPos()
		c.renderer.RunParticleEffect(cl.time, pos, qmath.Vec3{}, 73, 20*cnt)

	case protocol.TELightningBlood: // lightning hitting body
		pos := cl_readTEntPos()
		c.renderer.RunParticleEffect(cl.time, pos, qmath.Vec3{}, 225, 50)

	default:
		qerr.Errorf("CL_ParseTEnt: bad type")
	}
}

func CL_UpdateBeams() {
	var ent render.Entity
	var dist, org qmath.Vec3
	var yaw, pitch float32

	truelightning := qtext.Bound(float32(0), cl_trueLightning.Float(), cl.truelightning)

	// update lightning
	for i := 0; i < MAX_BEAMS; i++ {
		b := &cl_beams[i]
		if b.model == nil || float64(b.endtime) < cl.time {
			continue
		}

		// if coming from the player, update the start position
		if b.entity == cl.viewplayernum+1 {
			b.start = cl.simorg
			b.start[2] += cl.crouch + qtext.Bound(float32(-7), v_viewheight.Float(), float32(4))
			if cl_trueLightning.Float() != 0 {
				var forward, v, org, ang qmath.Vec3
				var destangles qmath.Vec3

				// a demo has no connection to take the frame time from
				if cl_trueLightning.Float() == 2 && cls.netqw != nil {
					frametime := NetQW_GetFrameTime(cls.netqw)
					if uint(cls.netchan.OutgoingSequence) > attack_outgoing_sequence {
						mytime := uint64(uint(cls.netchan.OutgoingSequence-1)-attack_outgoing_sequence) * frametime
						mytime = mytime - (mytime % 100000) + (frametime - 1)
						myseqnum := attack_outgoing_sequence + uint(mytime/frametime)
						destangles = cl.frames[myseqnum&protocol.UpdateMask].cmd.Angles
					} else {
						destangles = cl.frames[(cls.netchan.OutgoingSequence-1)&protocol.UpdateMask].cmd.Angles
					}
				} else {
					destangles = cl.simangles
				}

				v = qmath.Sub(playerbeam_end, cl.simorg)
				v[2] -= 22 // adjust for view height
				vectoangles(v, &ang)

				// lerp pitch
				ang[0] = -ang[0]
				if ang[0] < -180 {
					ang[0] += 360
				}
				ang[0] += (destangles[0] - ang[0]) * truelightning

				// lerp yaw
				delta := destangles[1] - ang[1]
				if delta > 180 {
					delta -= 360
				}
				if delta < -180 {
					delta += 360
				}
				ang[1] += delta * truelightning
				ang[2] = 0

				qmath.AngleVectors(ang, &forward, nil, nil)
				forward = qmath.Scale(forward, 600)
				org = cl.simorg
				org[2] += 16
				b.end = qmath.Add(org, forward)

				trace := cl_pmove.TraceLine(&org, &b.end)
				if trace.Fraction < 1 {
					b.end = trace.EndPos
				}
			}
		}

		// calculate pitch and yaw
		dist = qmath.Sub(b.end, b.start)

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
		org = b.start
		d := dist.Normalize()
		dist = qmath.Scale(dist, 30)
		for ; d > 0; d -= 30 {
			ent.Origin = org
			ent.Model = b.model
			ent.Angles[0] = pitch
			ent.Angles[1] = yaw
			ent.Angles[2] = float32(sys.Rand() % 360)

			cl_scene.Add(&ent)

			org = qmath.Add(org, dist)
		}
	}
}

func CL_UpdateExplosions() {
	var ent render.Entity

	hnode := &cl_explosions_headnode
	for ex := hnode.next; ex != hnode; {
		next := ex.next
		f := int(10 * (cl.time - float64(ex.start)))
		if f >= ex.model.NumFrames {
			CL_FreeExplosion(ex)
			ex = next
			continue
		}

		ent.Origin = ex.origin
		ent.Model = ex.model
		ent.Frame = f

		cl_scene.Add(&ent)
		ex = next
	}
}

func CL_UpdateTEnts() {
	CL_UpdateBeams()
	CL_UpdateExplosions()
}
