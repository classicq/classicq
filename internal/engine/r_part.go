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
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// r_part.c

const (
	DEFAULT_NUM_PARTICLES  = 2048
	ABSOLUTE_MIN_PARTICLES = 512
	ABSOLUTE_MAX_PARTICLES = 8192
)

// particles.h
type ptype_t int

const (
	pt_static ptype_t = iota
	pt_grav
	pt_slowgrav
	pt_fire
	pt_explode
	pt_explode2
	pt_blob
	pt_blob2
)

type particle_t struct {
	org   qmath.Vec3
	color float32
	next  *particle_t
	vel   qmath.Vec3
	ramp  float32
	die   float32
	type_ ptype_t
}

var ramp1 = [8]int{0x6f, 0x6d, 0x6b, 0x69, 0x67, 0x65, 0x63, 0x61}
var ramp2 = [8]int{0x6f, 0x6e, 0x6d, 0x6c, 0x6b, 0x6a, 0x68, 0x66}
var ramp3 = [8]int{0x6d, 0x6b, 6, 5, 4, 3}

var particles []particle_t
var active_particles, free_particles *particle_t

var r_numparticles int

func Classic_LoadParticleTextures() {
	var data [32 * 32]uint32

	particletexture = texture_extension_number
	texture_extension_number++
	R_Bind(particletexture)

	// clear to transparent white
	for i := 0; i < 32*32; i++ {
		data[i] = COLOURMASK_RGBA
	}

	// draw a square in the top left corner
	for x := 0; x < 16; x++ {
		for y := 0; y < 16; y++ {
			data[y*32+x] = 0xFFFFFFFF // solid white
		}
	}

	R_Upload32(u32Bytes(data[:]), 32, 32, TEX_MIPMAP|TEX_ALPHA|TEX_NOSCALE)
}

func Classic_InitParticles() int {
	if i := sys.Param("-particles"); i != 0 && i+1 < len(sys.Args()) {
		r_numparticles = qtext.ParseInt(sys.Args()[i+1])
		r_numparticles = qtext.Bound(ABSOLUTE_MIN_PARTICLES, r_numparticles, ABSOLUTE_MAX_PARTICLES)
	} else {
		r_numparticles = DEFAULT_NUM_PARTICLES
	}

	particles = make([]particle_t, r_numparticles)
	return 1
}

func Classic_ShutdownParticles() {
	particles = nil
}

func Classic_ClearParticles() {
	free_particles = &particles[0]
	active_particles = nil

	for i := 0; i < r_numparticles-1; i++ {
		particles[i].next = &particles[i+1]
	}
	particles[r_numparticles-1].next = nil
}

func Classic_ParticleExplosion(now float64, org qmath.Vec3) {
	if r_explosiontype.Float() == 1 {
		return
	}

	for i := 0; i < 1024; i++ {
		if free_particles == nil {
			return
		}
		p := free_particles
		free_particles = p.next
		p.next = active_particles
		active_particles = p

		p.die = float32(now + 5)
		p.color = float32(ramp1[0])
		p.ramp = float32(sys.Rand() & 3)
		if i&1 != 0 {
			p.type_ = pt_explode
			for j := 0; j < 3; j++ {
				p.org[j] = org[j] + float32((sys.Rand()%32)-16)
				p.vel[j] = float32((sys.Rand() % 512) - 256)
			}
		} else {
			p.type_ = pt_explode2
			for j := 0; j < 3; j++ {
				p.org[j] = org[j] + float32((sys.Rand()%32)-16)
				p.vel[j] = float32((sys.Rand() % 512) - 256)
			}
		}
	}
}

func Classic_BlobExplosion(now float64, org qmath.Vec3) {
	for i := 0; i < 1024; i++ {
		if free_particles == nil {
			return
		}
		p := free_particles
		free_particles = p.next
		p.next = active_particles
		active_particles = p

		p.die = float32(now + 1 + float64(sys.Rand()&8)*0.05)

		if i&1 != 0 {
			p.type_ = pt_blob
			p.color = float32(66 + sys.Rand()%6)
			for j := 0; j < 3; j++ {
				p.org[j] = org[j] + float32((sys.Rand()%32)-16)
				p.vel[j] = float32((sys.Rand() % 512) - 256)
			}
		} else {
			p.type_ = pt_blob2
			p.color = float32(150 + sys.Rand()%6)
			for j := 0; j < 3; j++ {
				p.org[j] = org[j] + float32((sys.Rand()%32)-16)
				p.vel[j] = float32((sys.Rand() % 512) - 256)
			}
		}
	}
}

func Classic_RunParticleEffect(now float64, org, dir qmath.Vec3, color, count int) {
	scale := 1
	if count > 130 {
		scale = 3
	} else if count > 20 {
		scale = 2
	}

	for i := 0; i < count; i++ {
		if free_particles == nil {
			return
		}
		p := free_particles
		free_particles = p.next
		p.next = active_particles
		active_particles = p

		p.die = float32(now + 0.1*float64(sys.Rand()%5))
		p.color = float32((color &^ 7) + (sys.Rand() & 7))
		p.type_ = pt_grav
		for j := 0; j < 3; j++ {
			p.org[j] = org[j] + float32(scale*((sys.Rand()&15)-8))
			p.vel[j] = dir[j] * 15
		}
	}
}

func Classic_LavaSplash(now float64, org qmath.Vec3) {
	var dir qmath.Vec3

	for i := -16; i < 16; i++ {
		for j := -16; j < 16; j++ {
			for k := 0; k < 1; k++ {
				if free_particles == nil {
					return
				}
				p := free_particles
				free_particles = p.next
				p.next = active_particles
				active_particles = p

				p.die = float32(now + 2 + float64(sys.Rand()&31)*0.02)
				p.color = float32(224 + (sys.Rand() & 7))
				p.type_ = pt_grav

				dir[0] = float32(j*8 + (sys.Rand() & 7))
				dir[1] = float32(i*8 + (sys.Rand() & 7))
				dir[2] = 256

				p.org[0] = org[0] + dir[0]
				p.org[1] = org[1] + dir[1]
				p.org[2] = org[2] + float32(sys.Rand()&63)

				dir.NormalizeFast()
				vel := float32(50 + (sys.Rand() & 63))
				p.vel = qmath.Scale(dir, vel)
			}
		}
	}
}

func Classic_TeleportSplash(now float64, org qmath.Vec3) {
	var dir qmath.Vec3

	for i := -16; i < 16; i += 4 {
		for j := -16; j < 16; j += 4 {
			for k := -24; k < 32; k += 4 {
				if free_particles == nil {
					return
				}
				p := free_particles
				free_particles = p.next
				p.next = active_particles
				active_particles = p

				p.die = float32(now + 0.2 + float64(sys.Rand()&7)*0.02)
				p.color = float32(7 + (sys.Rand() & 7))
				p.type_ = pt_grav

				dir[0] = float32(j * 8)
				dir[1] = float32(i * 8)
				dir[2] = float32(k * 8)

				p.org[0] = org[0] + float32(i) + float32(sys.Rand()&3)
				p.org[1] = org[1] + float32(j) + float32(sys.Rand()&3)
				p.org[2] = org[2] + float32(k) + float32(sys.Rand()&3)

				dir.NormalizeFast()
				vel := float32(50 + (sys.Rand() & 63))
				p.vel = qmath.Scale(dir, vel)
			}
		}
	}
}

var classic_tracercount int

func Classic_ParticleTrail(now float64, start, end qmath.Vec3, trail_origin *qmath.Vec3, type_ trail_type_t) {
	var delta, dir qmath.Vec3

	point := start
	delta = qmath.Sub(end, start)
	len_ := delta.Length()
	if len_ != 0 {
		dir = qmath.Scale(delta, 1/len_) // unit vector in direction of trail

		switch type_ {
		case ALT_ROCKET_TRAIL:
			len_ = float32(float64(len_) / 1.5)
		case BLOOD_TRAIL:
			len_ /= 6
		default:
			len_ /= 3
		}

		num_particles := int(len_)
		if num_particles != 0 {
			delta = qmath.Scale(delta, float32(1.0/float64(num_particles)))

			for i := 0; i < num_particles && free_particles != nil; i++ {
				p := free_particles
				free_particles = p.next
				p.next = active_particles
				active_particles = p

				p.vel = qmath.Vec3{}
				p.die = float32(now + 2)

				switch type_ {
				case GRENADE_TRAIL:
					p.ramp = float32((sys.Rand() & 3) + 2)
					p.color = float32(ramp3[int(p.ramp)])
					p.type_ = pt_fire
					for j := 0; j < 3; j++ {
						p.org[j] = point[j] + float32((sys.Rand()%6)-3)
					}
				case BLOOD_TRAIL:
					p.type_ = pt_slowgrav
					p.color = float32(67 + (sys.Rand() & 3))
					for j := 0; j < 3; j++ {
						p.org[j] = point[j] + float32((sys.Rand()%6)-3)
					}
				case BIG_BLOOD_TRAIL:
					p.type_ = pt_slowgrav
					p.color = float32(67 + (sys.Rand() & 3))
					for j := 0; j < 3; j++ {
						p.org[j] = point[j] + float32((sys.Rand()%6)-3)
					}
				case TRACER1_TRAIL, TRACER2_TRAIL:
					p.die = float32(now + 0.5)
					p.type_ = pt_static
					if type_ == TRACER1_TRAIL {
						p.color = float32(52 + ((classic_tracercount & 4) << 1))
					} else {
						p.color = float32(230 + ((classic_tracercount & 4) << 1))
					}

					classic_tracercount++

					p.org = point
					if classic_tracercount&1 != 0 {
						p.vel[0] = 90 * dir[1]
						p.vel[1] = 90 * -dir[0]
					} else {
						p.vel[0] = 90 * -dir[1]
						p.vel[1] = 90 * dir[0]
					}
				case VOOR_TRAIL:
					p.color = float32(9*16 + 8 + (sys.Rand() & 3))
					p.type_ = pt_static
					p.die = float32(now + 0.3)
					for j := 0; j < 3; j++ {
						p.org[j] = point[j] + float32((sys.Rand()&15)-8)
					}
				case ALT_ROCKET_TRAIL:
					p.ramp = float32(sys.Rand() & 3)
					p.color = float32(ramp3[int(p.ramp)])
					p.type_ = pt_fire
					for j := 0; j < 3; j++ {
						p.org[j] = point[j] + float32((sys.Rand()%6)-3)
					}
				default: // ROCKET_TRAIL
					p.ramp = float32(sys.Rand() & 3)
					p.color = float32(ramp3[int(p.ramp)])
					p.type_ = pt_fire
					for j := 0; j < 3; j++ {
						p.org[j] = point[j] + float32((sys.Rand()%6)-3)
					}
				}
				point = qmath.Add(point, delta)
			}
		}
	}
	*trail_origin = point
}

func Classic_DrawParticles() {
	if active_particles == nil {
		return
	}

	R_DrawParticleBegin()

	frametime := float32(r_scene.FrameTime)
	if r_scene.Paused {
		frametime = 0
	}
	time3 := frametime * 15
	time2 := frametime * 10 // 15;
	time1 := frametime * 5
	grav := float32(float64(frametime*800) * 0.05)
	dvel := 4 * frametime
	now := r_scene.Time

	for {
		kill := active_particles
		if kill != nil && float64(kill.die) < now {
			active_particles = kill.next
			kill.next = free_particles
			free_particles = kill
			continue
		}
		break
	}

	for p := active_particles; p != nil; p = p.next {
		for {
			kill := p.next
			if kill != nil && float64(kill.die) < now {
				p.next = kill.next
				kill.next = free_particles
				free_particles = kill
				continue
			}
			break
		}

		R_DrawParticle(p)

		p.org[0] += p.vel[0] * frametime
		p.org[1] += p.vel[1] * frametime
		p.org[2] += p.vel[2] * frametime

		switch p.type_ {
		case pt_static:

		case pt_fire:
			p.ramp += time1
			if p.ramp >= 6 {
				p.die = -1
			} else {
				p.color = float32(ramp3[int(p.ramp)])
			}
			p.vel[2] += grav

		case pt_explode:
			p.ramp += time2
			if p.ramp >= 8 {
				p.die = -1
			} else {
				p.color = float32(ramp1[int(p.ramp)])
			}
			for i := 0; i < 3; i++ {
				p.vel[i] += p.vel[i] * dvel
			}
			p.vel[2] -= grav * 30

		case pt_explode2:
			p.ramp += time3
			if p.ramp >= 8 {
				p.die = -1
			} else {
				p.color = float32(ramp2[int(p.ramp)])
			}
			for i := 0; i < 3; i++ {
				p.vel[i] -= p.vel[i] * frametime
			}
			p.vel[2] -= grav * 30

		case pt_blob:
			for i := 0; i < 3; i++ {
				p.vel[i] += p.vel[i] * dvel
			}
			p.vel[2] -= grav

		case pt_blob2:
			for i := 0; i < 2; i++ {
				p.vel[i] -= p.vel[i] * dvel
			}
			p.vel[2] -= grav

		case pt_slowgrav, pt_grav:
			p.vel[2] -= grav
		}
	}

	R_DrawParticleEnd()
}

func R_InitParticles() int {
	if Classic_InitParticles() != 0 {
		QMB_InitParticles()

		R_DrawParticleInit()

		return 1
	}

	return 0
}

func R_ShutdownParticles() {
	QMB_ShutdownParticles()
	Classic_ShutdownParticles()
}

func R_ClearParticles() {
	Classic_ClearParticles()
	QMB_ClearParticles()
}

func R_DrawParticles() {
	Classic_DrawParticles()
	QMB_DrawParticles()
}

func R_RunParticleEffect(now float64, org, dir qmath.Vec3, color, count int) {
	if color == 73 || color == 225 {
		if qmb_initialized && gl_part_blood.Float() != 0 {
			QMB_RunParticleEffect(now, org, dir, color, count)
		} else {
			Classic_RunParticleEffect(now, org, dir, color, count)
		}
		return
	}

	switch count {
	case 10, 20, 30:
		if qmb_initialized && gl_part_spikes.Float() != 0 {
			QMB_RunParticleEffect(now, org, dir, color, count)
		} else {
			Classic_RunParticleEffect(now, org, dir, color, count)
		}
	default:
		if qmb_initialized && gl_part_gunshots.Float() != 0 {
			QMB_RunParticleEffect(now, org, dir, color, count)
		} else {
			Classic_RunParticleEffect(now, org, dir, color, count)
		}
	}
}

func R_ParticleTrail(now float64, start, end qmath.Vec3, trail_origin *qmath.Vec3, type_ trail_type_t) {
	if qmb_initialized && gl_part_trails.Float() != 0 {
		QMB_ParticleTrail(now, start, end, trail_origin, type_)
	} else {
		Classic_ParticleTrail(now, start, end, trail_origin, type_)
	}
}

// R_ParticleExplosion reports whether the explosion was the classic one,
// which the caller completes with its sprite.
func R_ParticleExplosion(now float64, org qmath.Vec3) bool {
	if qmb_initialized && gl_part_explosions.Float() != 0 {
		QMB_ParticleExplosion(now, org)
		return false
	}
	Classic_ParticleExplosion(now, org)
	return true
}

func R_BlobExplosion(now float64, org qmath.Vec3) {
	if qmb_initialized && gl_part_blobs.Float() != 0 {
		QMB_BlobExplosion(now, org)
	} else {
		Classic_BlobExplosion(now, org)
	}
}

func R_LavaSplash(now float64, org qmath.Vec3) {
	if qmb_initialized && gl_part_lavasplash.Float() != 0 {
		QMB_LavaSplash(now, org)
	} else {
		Classic_LavaSplash(now, org)
	}
}

func R_TeleportSplash(now float64, org qmath.Vec3) {
	if qmb_initialized && gl_part_telesplash.Float() != 0 {
		QMB_TeleportSplash(now, org)
	} else {
		Classic_TeleportSplash(now, org)
	}
}
