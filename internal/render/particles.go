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

package render

import (
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

const (
	defaultParticles = 2048
	minParticles     = 512
	maxParticles     = 8192
)

type classicKind int

const (
	classicStatic classicKind = iota
	classicGrav
	classicSlowGrav
	classicFire
	classicExplode
	classicExplode2
	classicBlob
	classicBlob2
)

type particle struct {
	org   qmath.Vec3
	color float32
	next  *particle
	vel   qmath.Vec3
	ramp  float32
	die   float32
	kind  classicKind
}

var ramp1 = [8]int{0x6f, 0x6d, 0x6b, 0x69, 0x67, 0x65, 0x63, 0x61}
var ramp2 = [8]int{0x6f, 0x6e, 0x6d, 0x6c, 0x6b, 0x6a, 0x68, 0x66}
var ramp3 = [8]int{0x6d, 0x6b, 6, 5, 4, 3}

func (r *Renderer) loadClassicTextures() {
	var data [32 * 32]uint32

	r.particleTexture = r.nextTexNum
	r.nextTexNum++
	r.bind(r.particleTexture)

	// clear to transparent white
	for i := 0; i < 32*32; i++ {
		data[i] = colourMaskRGBA
	}

	// draw a square in the top left corner
	for x := 0; x < 16; x++ {
		for y := 0; y < 16; y++ {
			data[y*32+x] = 0xFFFFFFFF // solid white
		}
	}

	r.upload32(u32Bytes(data[:]), 32, 32, texMipmap|texAlpha|texNoScale)
}

func (r *Renderer) initClassic() int {
	if i := sys.Param("-particles"); i != 0 && i+1 < len(sys.Args()) {
		r.numParticles = qtext.ParseInt(sys.Args()[i+1])
		r.numParticles = qtext.Bound(minParticles, r.numParticles, maxParticles)
	} else {
		r.numParticles = defaultParticles
	}

	r.particles = make([]particle, r.numParticles)
	return 1
}

func (r *Renderer) shutdownClassic() {
	r.particles = nil
}

func (r *Renderer) clearClassic() {
	r.freeParticles = &r.particles[0]
	r.activeParticles = nil

	for i := 0; i < r.numParticles-1; i++ {
		r.particles[i].next = &r.particles[i+1]
	}
	r.particles[r.numParticles-1].next = nil
}

func (r *Renderer) classicExplosion(now float64, org qmath.Vec3) {
	if ExplosionType.Float() == 1 {
		return
	}

	for i := 0; i < 1024; i++ {
		if r.freeParticles == nil {
			return
		}
		p := r.freeParticles
		r.freeParticles = p.next
		p.next = r.activeParticles
		r.activeParticles = p

		p.die = float32(now + 5)
		p.color = float32(ramp1[0])
		p.ramp = float32(sys.Rand() & 3)
		if i&1 != 0 {
			p.kind = classicExplode
			for j := 0; j < 3; j++ {
				p.org[j] = org[j] + float32((sys.Rand()%32)-16)
				p.vel[j] = float32((sys.Rand() % 512) - 256)
			}
		} else {
			p.kind = classicExplode2
			for j := 0; j < 3; j++ {
				p.org[j] = org[j] + float32((sys.Rand()%32)-16)
				p.vel[j] = float32((sys.Rand() % 512) - 256)
			}
		}
	}
}

func (r *Renderer) classicBlobExplosion(now float64, org qmath.Vec3) {
	for i := 0; i < 1024; i++ {
		if r.freeParticles == nil {
			return
		}
		p := r.freeParticles
		r.freeParticles = p.next
		p.next = r.activeParticles
		r.activeParticles = p

		p.die = float32(now + 1 + float64(sys.Rand()&8)*0.05)

		if i&1 != 0 {
			p.kind = classicBlob
			p.color = float32(66 + sys.Rand()%6)
			for j := 0; j < 3; j++ {
				p.org[j] = org[j] + float32((sys.Rand()%32)-16)
				p.vel[j] = float32((sys.Rand() % 512) - 256)
			}
		} else {
			p.kind = classicBlob2
			p.color = float32(150 + sys.Rand()%6)
			for j := 0; j < 3; j++ {
				p.org[j] = org[j] + float32((sys.Rand()%32)-16)
				p.vel[j] = float32((sys.Rand() % 512) - 256)
			}
		}
	}
}

func (r *Renderer) classicRunEffect(now float64, org, dir qmath.Vec3, color, count int) {
	scale := 1
	if count > 130 {
		scale = 3
	} else if count > 20 {
		scale = 2
	}

	for i := 0; i < count; i++ {
		if r.freeParticles == nil {
			return
		}
		p := r.freeParticles
		r.freeParticles = p.next
		p.next = r.activeParticles
		r.activeParticles = p

		p.die = float32(now + 0.1*float64(sys.Rand()%5))
		p.color = float32((color &^ 7) + (sys.Rand() & 7))
		p.kind = classicGrav
		for j := 0; j < 3; j++ {
			p.org[j] = org[j] + float32(scale*((sys.Rand()&15)-8))
			p.vel[j] = dir[j] * 15
		}
	}
}

func (r *Renderer) classicLavaSplash(now float64, org qmath.Vec3) {
	var dir qmath.Vec3

	for i := -16; i < 16; i++ {
		for j := -16; j < 16; j++ {
			for k := 0; k < 1; k++ {
				if r.freeParticles == nil {
					return
				}
				p := r.freeParticles
				r.freeParticles = p.next
				p.next = r.activeParticles
				r.activeParticles = p

				p.die = float32(now + 2 + float64(sys.Rand()&31)*0.02)
				p.color = float32(224 + (sys.Rand() & 7))
				p.kind = classicGrav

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

func (r *Renderer) classicTeleportSplash(now float64, org qmath.Vec3) {
	var dir qmath.Vec3

	for i := -16; i < 16; i += 4 {
		for j := -16; j < 16; j += 4 {
			for k := -24; k < 32; k += 4 {
				if r.freeParticles == nil {
					return
				}
				p := r.freeParticles
				r.freeParticles = p.next
				p.next = r.activeParticles
				r.activeParticles = p

				p.die = float32(now + 0.2 + float64(sys.Rand()&7)*0.02)
				p.color = float32(7 + (sys.Rand() & 7))
				p.kind = classicGrav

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

func (r *Renderer) classicTrail(now float64, start, end qmath.Vec3, trailOrigin *qmath.Vec3, kind Trail) {
	var delta, dir qmath.Vec3

	point := start
	delta = qmath.Sub(end, start)
	length := delta.Length()
	if length != 0 {
		dir = qmath.Scale(delta, 1/length) // unit vector in direction of trail

		switch kind {
		case TrailAltRocket:
			length = float32(float64(length) / 1.5)
		case TrailBlood:
			length /= 6
		default:
			length /= 3
		}

		numParticles := int(length)
		if numParticles != 0 {
			delta = qmath.Scale(delta, float32(1.0/float64(numParticles)))

			for i := 0; i < numParticles && r.freeParticles != nil; i++ {
				p := r.freeParticles
				r.freeParticles = p.next
				p.next = r.activeParticles
				r.activeParticles = p

				p.vel = qmath.Vec3{}
				p.die = float32(now + 2)

				switch kind {
				case TrailGrenade:
					p.ramp = float32((sys.Rand() & 3) + 2)
					p.color = float32(ramp3[int(p.ramp)])
					p.kind = classicFire
					for j := 0; j < 3; j++ {
						p.org[j] = point[j] + float32((sys.Rand()%6)-3)
					}
				case TrailBlood:
					p.kind = classicSlowGrav
					p.color = float32(67 + (sys.Rand() & 3))
					for j := 0; j < 3; j++ {
						p.org[j] = point[j] + float32((sys.Rand()%6)-3)
					}
				case TrailBigBlood:
					p.kind = classicSlowGrav
					p.color = float32(67 + (sys.Rand() & 3))
					for j := 0; j < 3; j++ {
						p.org[j] = point[j] + float32((sys.Rand()%6)-3)
					}
				case TrailTracer1, TrailTracer2:
					p.die = float32(now + 0.5)
					p.kind = classicStatic
					if kind == TrailTracer1 {
						p.color = float32(52 + ((r.tracerCount & 4) << 1))
					} else {
						p.color = float32(230 + ((r.tracerCount & 4) << 1))
					}

					r.tracerCount++

					p.org = point
					if r.tracerCount&1 != 0 {
						p.vel[0] = 90 * dir[1]
						p.vel[1] = 90 * -dir[0]
					} else {
						p.vel[0] = 90 * -dir[1]
						p.vel[1] = 90 * dir[0]
					}
				case TrailVoor:
					p.color = float32(9*16 + 8 + (sys.Rand() & 3))
					p.kind = classicStatic
					p.die = float32(now + 0.3)
					for j := 0; j < 3; j++ {
						p.org[j] = point[j] + float32((sys.Rand()&15)-8)
					}
				case TrailAltRocket:
					p.ramp = float32(sys.Rand() & 3)
					p.color = float32(ramp3[int(p.ramp)])
					p.kind = classicFire
					for j := 0; j < 3; j++ {
						p.org[j] = point[j] + float32((sys.Rand()%6)-3)
					}
				default: // TrailRocket
					p.ramp = float32(sys.Rand() & 3)
					p.color = float32(ramp3[int(p.ramp)])
					p.kind = classicFire
					for j := 0; j < 3; j++ {
						p.org[j] = point[j] + float32((sys.Rand()%6)-3)
					}
				}
				point = qmath.Add(point, delta)
			}
		}
	}
	*trailOrigin = point
}

func (r *Renderer) drawClassic() {
	if r.activeParticles == nil {
		return
	}

	r.beginParticles()

	frametime := float32(r.scene.FrameTime)
	if r.scene.Paused {
		frametime = 0
	}
	time3 := frametime * 15
	time2 := frametime * 10 // 15;
	time1 := frametime * 5
	grav := float32(float64(frametime*800) * 0.05)
	dvel := 4 * frametime
	now := r.scene.Time

	for {
		kill := r.activeParticles
		if kill != nil && float64(kill.die) < now {
			r.activeParticles = kill.next
			kill.next = r.freeParticles
			r.freeParticles = kill
			continue
		}
		break
	}

	for p := r.activeParticles; p != nil; p = p.next {
		for {
			kill := p.next
			if kill != nil && float64(kill.die) < now {
				p.next = kill.next
				kill.next = r.freeParticles
				r.freeParticles = kill
				continue
			}
			break
		}

		r.drawParticle(p)

		p.org[0] += p.vel[0] * frametime
		p.org[1] += p.vel[1] * frametime
		p.org[2] += p.vel[2] * frametime

		switch p.kind {
		case classicStatic:

		case classicFire:
			p.ramp += time1
			if p.ramp >= 6 {
				p.die = -1
			} else {
				p.color = float32(ramp3[int(p.ramp)])
			}
			p.vel[2] += grav

		case classicExplode:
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

		case classicExplode2:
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

		case classicBlob:
			for i := 0; i < 3; i++ {
				p.vel[i] += p.vel[i] * dvel
			}
			p.vel[2] -= grav

		case classicBlob2:
			for i := 0; i < 2; i++ {
				p.vel[i] -= p.vel[i] * dvel
			}
			p.vel[2] -= grav

		case classicSlowGrav, classicGrav:
			p.vel[2] -= grav
		}
	}

	r.endParticles()
}

func (r *Renderer) initParticles() int {
	if r.initClassic() != 0 {
		r.initQMB()

		return 1
	}

	return 0
}

func (r *Renderer) shutdownParticles() {
	r.shutdownQMB()
	r.shutdownClassic()
}

func (r *Renderer) clearParticles() {
	r.clearClassic()
	r.clearQMB()
}

func (r *Renderer) drawParticles() {
	r.drawClassic()
	r.drawQMB()
}

// RunParticleEffect sprays count particles of a palette colour from org along
// dir: blood, gunshots, spikes.
func (r *Renderer) RunParticleEffect(now float64, org, dir qmath.Vec3, color, count int) {
	if color == 73 || color == 225 {
		if r.QMBLoaded && PartBlood.Float() != 0 {
			r.qmbRunEffect(now, org, dir, color, count)
		} else {
			r.classicRunEffect(now, org, dir, color, count)
		}
		return
	}

	switch count {
	case 10, 20, 30:
		if r.QMBLoaded && PartSpikes.Float() != 0 {
			r.qmbRunEffect(now, org, dir, color, count)
		} else {
			r.classicRunEffect(now, org, dir, color, count)
		}
	default:
		if r.QMBLoaded && PartGunshots.Float() != 0 {
			r.qmbRunEffect(now, org, dir, color, count)
		} else {
			r.classicRunEffect(now, org, dir, color, count)
		}
	}
}

// ParticleTrail lays a trail from start to end. trailOrigin is where the trail
// of the entity stopped; it is moved on.
func (r *Renderer) ParticleTrail(now float64, start, end qmath.Vec3, trailOrigin *qmath.Vec3, kind Trail) {
	if r.QMBLoaded && PartTrails.Float() != 0 {
		r.qmbTrail(now, start, end, trailOrigin, kind)
	} else {
		r.classicTrail(now, start, end, trailOrigin, kind)
	}
}

// ParticleExplosion reports whether the explosion was the classic one, which
// the caller completes with its sprite.
func (r *Renderer) ParticleExplosion(now float64, org qmath.Vec3) bool {
	if r.QMBLoaded && PartExplosions.Float() != 0 {
		r.qmbExplosion(now, org)
		return false
	}
	r.classicExplosion(now, org)
	return true
}

// BlobExplosion is the burst of a tarbaby.
func (r *Renderer) BlobExplosion(now float64, org qmath.Vec3) {
	if r.QMBLoaded && PartBlobs.Float() != 0 {
		r.qmbBlobExplosion(now, org)
	} else {
		r.classicBlobExplosion(now, org)
	}
}

// LavaSplash is the splash of the boss rising from the lava.
func (r *Renderer) LavaSplash(now float64, org qmath.Vec3) {
	if r.QMBLoaded && PartLavaSplash.Float() != 0 {
		r.qmbLavaSplash(now, org)
	} else {
		r.classicLavaSplash(now, org)
	}
}

// TeleportSplash is the flash of a teleport.
func (r *Renderer) TeleportSplash(now float64, org qmath.Vec3) {
	if r.QMBLoaded && PartTeleSplash.Float() != 0 {
		r.qmbTeleportSplash(now, org)
	} else {
		r.classicTeleportSplash(now, org)
	}
}
