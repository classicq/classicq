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

package qmath

import (
	"math"

	"github.com/classicq/classicq/internal/sys"
)

// Vec3 is a point, a direction or a set of angles.
type Vec3 [3]float32

// Indexes into a Vec3 of angles.
const (
	Pitch = 0 // up / down
	Yaw   = 1 // left / right
	Roll  = 2 // fall over
)

// The C macros take floats and compute in double, hence float64 here.
func degToRad(a float64) float64 { return (a * math.Pi) / 180.0 }

// Plane is a BSP plane.
type Plane struct {
	Normal   Vec3
	Dist     float32
	Type     byte // for texture axis selection and fast side tests
	SignBits byte // signx + signy<<1 + signz<<1
}

// Rint rounds to the nearest integer, halves away from zero.
func Rint(x float64) int {
	if x > 0 {
		return int(x + 0.5)
	}
	return int(x - 0.5)
}

// Dot is the dot product. The arguments come by pointer: a Vec3 passed by
// value is copied on every call, inlined or not, and the frame paths call
// this in their inner loops.
func Dot(x, y *Vec3) float32 {
	return x[0]*y[0] + x[1]*y[1] + x[2]*y[2]
}

// SetSub sets v to a - b. The Set forms take pointers and write in place,
// for the frame paths; the value forms read better everywhere else.
func (v *Vec3) SetSub(a, b *Vec3) {
	v[0] = a[0] - b[0]
	v[1] = a[1] - b[1]
	v[2] = a[2] - b[2]
}

// SetAdd sets v to a + b.
func (v *Vec3) SetAdd(a, b *Vec3) {
	v[0] = a[0] + b[0]
	v[1] = a[1] + b[1]
	v[2] = a[2] + b[2]
}

// SetMA sets v to a + f*b.
func (v *Vec3) SetMA(a *Vec3, f float32, b *Vec3) {
	v[0] = a[0] + f*b[0]
	v[1] = a[1] + f*b[1]
	v[2] = a[2] + f*b[2]
}

// SetScale sets v to a*s.
func (v *Vec3) SetScale(a *Vec3, s float32) {
	v[0] = a[0] * s
	v[1] = a[1] * s
	v[2] = a[2] * s
}

// Sub returns a - b.
func Sub(a, b Vec3) Vec3 {
	return Vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

// Add returns a + b.
func Add(a, b Vec3) Vec3 {
	return Vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

// Neg returns -a.
func Neg(a Vec3) Vec3 {
	return Vec3{-a[0], -a[1], -a[2]}
}

// Cross returns the cross product of a and b.
func Cross(a, b Vec3) Vec3 {
	return Vec3{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

// SupCompare reports whether v and w differ by less than m on every axis.
func SupCompare(v, w *Vec3, m float32) bool {
	return v[0]-w[0] > -m && v[0]-w[0] < m &&
		v[1]-w[1] > -m && v[1]-w[1] < m &&
		v[2]-w[2] > -m && v[2]-w[2] < m
}

// L2Compare reports whether v and w are closer than m.
func L2Compare(v, w Vec3, m float32) bool {
	return (v[0]-w[0])*(v[0]-w[0])+
		(v[1]-w[1])*(v[1]-w[1])+
		(v[2]-w[2])*(v[2]-w[2]) < m*m
}

// MA returns a + f*b.
func MA(a Vec3, f float32, b Vec3) Vec3 {
	return Vec3{a[0] + f*b[0], a[1] + f*b[1], a[2] + f*b[2]}
}

// Scale returns v*s.
func Scale(v Vec3, s float32) Vec3 {
	return Vec3{v[0] * s, v[1] * s, v[2] * s}
}

// AngleMod wraps an angle in degrees into one turn, at the precision of
// the 16-bit angles the protocol sends.
func AngleMod(a float64) float64 {
	return (360.0 / 65536) * float64(int(a*(65536/360.0))&65535)
}

// NormalizeFast scales v to unit length with the fast inverse square
// root of Quake, bit for bit.
func (v *Vec3) NormalizeFast() {
	f1 := Dot(v, v)
	if f1 != 0 {
		f2 := 0.5 * f1
		i := int32(math.Float32bits(f1))
		i = 0x5f375a86 - (i >> 1)
		f1 = math.Float32frombits(uint32(i))
		f1 = f1 * (1.5 - f2*f1*f1)
		*v = Scale(*v, f1)
	}
}

// BoxSide tells where the box is relative to the plane: 1 in front, 2
// behind, 3 across.
func (p *Plane) BoxSide(mins, maxs *Vec3) int {
	if p.Type < 3 {
		if p.Dist <= mins[p.Type] {
			return 1
		}
		if p.Dist >= maxs[p.Type] {
			return 2
		}
		return 3
	}
	return boxOnPlaneSide(mins, maxs, p)
}

// Lerp returns a + frac*(b-a), per component.
func Lerp(a Vec3, frac float32, b Vec3) Vec3 {
	return Vec3{a[0] + frac*(b[0]-a[0]), a[1] + frac*(b[1]-a[1]), a[2] + frac*(b[2]-a[2])}
}

// AngleLerp is Lerp over angles in degrees, the short way round.
func AngleLerp(a Vec3, frac float32, b Vec3) Vec3 {
	d := Sub(b, a)

	for i := 0; i < 3; i++ {
		if d[i] > 180 {
			d[i] -= 360
		} else if d[i] < -180 {
			d[i] += 360
		}
	}

	return Vec3{a[0] + frac*d[0], a[1] + frac*d[1], a[2] + frac*d[2]}
}

// Diff is the signed distance of point from the plane.
func (p *Plane) Diff(point *Vec3) float32 {
	if p.Type < 3 {
		return point[p.Type] - p.Dist
	}
	return Dot(point, &p.Normal) - p.Dist
}

func perpendicular(src Vec3) Vec3 {
	var dst Vec3
	if src[0] == 0 {
		dst = Vec3{1, 0, 0}
	} else if src[1] == 0 {
		dst = Vec3{0, 1, 0}
	} else if src[2] == 0 {
		dst = Vec3{0, 0, 1}
	} else {
		dst = Vec3{-src[1], src[0], 0}
		dst.NormalizeFast()
	}
	return dst
}

// Basis returns a right and an up vector for the forward direction.
func Basis(forward Vec3) (right, up Vec3) {
	right = perpendicular(forward)
	up = Cross(right, forward)
	return right, up
}

// RotateAround rotates point by degrees around dir.
func RotateAround(dir, point Vec3, degrees float32) Vec3 {
	var dst Vec3

	angle := float32(degToRad(float64(degrees)))
	c := float32(math.Cos(float64(angle)))
	s := float32(math.Sin(float64(angle)))
	vf := dir
	vr, vu := Basis(vf)

	t0 := vr[0]*c + vu[0]*-s
	t1 := vr[0]*s + vu[0]*c
	dst[0] = (t0*vr[0]+t1*vu[0]+vf[0]*vf[0])*point[0] +
		(t0*vr[1]+t1*vu[1]+vf[0]*vf[1])*point[1] +
		(t0*vr[2]+t1*vu[2]+vf[0]*vf[2])*point[2]

	t0 = vr[1]*c + vu[1]*-s
	t1 = vr[1]*s + vu[1]*c
	dst[1] = (t0*vr[0]+t1*vu[0]+vf[1]*vf[0])*point[0] +
		(t0*vr[1]+t1*vu[1]+vf[1]*vf[1])*point[1] +
		(t0*vr[2]+t1*vu[2]+vf[1]*vf[2])*point[2]

	t0 = vr[2]*c + vu[2]*-s
	t1 = vr[2]*s + vu[2]*c
	dst[2] = (t0*vr[0]+t1*vu[0]+vf[2]*vf[0])*point[0] +
		(t0*vr[1]+t1*vu[1]+vf[2]*vf[1])*point[1] +
		(t0*vr[2]+t1*vu[2]+vf[2]*vf[2])*point[2]

	return dst
}

// Btoi returns 1 for true and 0 for false.
func Btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Returns 1, 2, or 1 + 2
func boxOnPlaneSide(emins, emaxs *Vec3, p *Plane) int {
	n := &p.Normal
	switch p.SignBits {
	default:
		fallthrough
	case 0:
		return Btoi(n[0]*emaxs[0]+n[1]*emaxs[1]+n[2]*emaxs[2] >= p.Dist) |
			Btoi(n[0]*emins[0]+n[1]*emins[1]+n[2]*emins[2] < p.Dist)<<1
	case 1:
		return Btoi(n[0]*emins[0]+n[1]*emaxs[1]+n[2]*emaxs[2] >= p.Dist) |
			Btoi(n[0]*emaxs[0]+n[1]*emins[1]+n[2]*emins[2] < p.Dist)<<1
	case 2:
		return Btoi(n[0]*emaxs[0]+n[1]*emins[1]+n[2]*emaxs[2] >= p.Dist) |
			Btoi(n[0]*emins[0]+n[1]*emaxs[1]+n[2]*emins[2] < p.Dist)<<1
	case 3:
		return Btoi(n[0]*emins[0]+n[1]*emins[1]+n[2]*emaxs[2] >= p.Dist) |
			Btoi(n[0]*emaxs[0]+n[1]*emaxs[1]+n[2]*emins[2] < p.Dist)<<1
	case 4:
		return Btoi(n[0]*emaxs[0]+n[1]*emaxs[1]+n[2]*emins[2] >= p.Dist) |
			Btoi(n[0]*emins[0]+n[1]*emins[1]+n[2]*emaxs[2] < p.Dist)<<1
	case 5:
		return Btoi(n[0]*emins[0]+n[1]*emaxs[1]+n[2]*emins[2] >= p.Dist) |
			Btoi(n[0]*emaxs[0]+n[1]*emins[1]+n[2]*emaxs[2] < p.Dist)<<1
	case 6:
		return Btoi(n[0]*emaxs[0]+n[1]*emins[1]+n[2]*emins[2] >= p.Dist) |
			Btoi(n[0]*emins[0]+n[1]*emaxs[1]+n[2]*emaxs[2] < p.Dist)<<1
	case 7:
		return Btoi(n[0]*emins[0]+n[1]*emins[1]+n[2]*emins[2] >= p.Dist) |
			Btoi(n[0]*emaxs[0]+n[1]*emaxs[1]+n[2]*emaxs[2] < p.Dist)<<1
	}
}

// AngleVectors turns angles into the forward, right and up directions.
// Any of the three may be nil.
func AngleVectors(angles Vec3, forward, right, up *Vec3) {
	var angle, sr, sp, sy, cr, cp, cy, temp float32

	if angles[Yaw] != 0 {
		angle = float32(degToRad(float64(angles[Yaw])))
		sy = float32(math.Sin(float64(angle)))
		cy = float32(math.Cos(float64(angle)))
	} else {
		sy = 0
		cy = 1
	}

	if angles[Pitch] != 0 {
		angle = float32(degToRad(float64(angles[Pitch])))
		sp = float32(math.Sin(float64(angle)))
		cp = float32(math.Cos(float64(angle)))
	} else {
		sp = 0
		cp = 1
	}

	if forward != nil {
		forward[0] = cp * cy
		forward[1] = cp * sy
		forward[2] = -sp
	}

	if right != nil || up != nil {
		if angles[Roll] != 0 {
			angle = float32(degToRad(float64(angles[Roll])))
			sr = float32(math.Sin(float64(angle)))
			cr = float32(math.Cos(float64(angle)))

			if right != nil {
				temp = sr * sp
				right[0] = -1*temp*cy + cr*sy
				right[1] = -1*temp*sy - cr*cy
				right[2] = -1 * sr * cp
			}

			if up != nil {
				temp = cr * sp
				up[0] = (temp*cy + sr*sy)
				up[1] = (temp*sy - sr*cy)
				up[2] = cr * cp
			}
		} else {
			if right != nil {
				right[0] = sy
				right[1] = -cy
				right[2] = 0
			}

			if up != nil {
				up[0] = sp * cy
				up[1] = sp * sy
				up[2] = cp
			}
		}
	}
}

// Length is the Euclidean length.
func (v Vec3) Length() float32 {
	length := v[0]*v[0] + v[1]*v[1] + v[2]*v[2]
	return float32(math.Sqrt(float64(length)))
}

// Normalize scales v to unit length and returns the length it had.
func (v *Vec3) Normalize() float32 {
	length := v[0]*v[0] + v[1]*v[1] + v[2]*v[2]
	length = float32(math.Sqrt(float64(length)))

	if length != 0 {
		*v = Scale(*v, 1/length)
	}

	return length
}

// ConcatRotations multiplies two rotation matrices into out.
func ConcatRotations(in1, in2 [3][3]float32, out *[3][3]float32) {
	out[0][0] = in1[0][0]*in2[0][0] + in1[0][1]*in2[1][0] + in1[0][2]*in2[2][0]
	out[0][1] = in1[0][0]*in2[0][1] + in1[0][1]*in2[1][1] + in1[0][2]*in2[2][1]
	out[0][2] = in1[0][0]*in2[0][2] + in1[0][1]*in2[1][2] + in1[0][2]*in2[2][2]
	out[1][0] = in1[1][0]*in2[0][0] + in1[1][1]*in2[1][0] + in1[1][2]*in2[2][0]
	out[1][1] = in1[1][0]*in2[0][1] + in1[1][1]*in2[1][1] + in1[1][2]*in2[2][1]
	out[1][2] = in1[1][0]*in2[0][2] + in1[1][1]*in2[1][2] + in1[1][2]*in2[2][2]
	out[2][0] = in1[2][0]*in2[0][0] + in1[2][1]*in2[1][0] + in1[2][2]*in2[2][0]
	out[2][1] = in1[2][0]*in2[0][1] + in1[2][1]*in2[1][1] + in1[2][2]*in2[2][1]
	out[2][2] = in1[2][0]*in2[0][2] + in1[2][1]*in2[1][2] + in1[2][2]*in2[2][2]
}

// ConcatTransforms multiplies two matrices of a rotation and a translation
// into out.
func ConcatTransforms(in1, in2 [3][4]float32, out *[3][4]float32) {
	out[0][0] = in1[0][0]*in2[0][0] + in1[0][1]*in2[1][0] + in1[0][2]*in2[2][0]
	out[0][1] = in1[0][0]*in2[0][1] + in1[0][1]*in2[1][1] + in1[0][2]*in2[2][1]
	out[0][2] = in1[0][0]*in2[0][2] + in1[0][1]*in2[1][2] + in1[0][2]*in2[2][2]
	out[0][3] = in1[0][0]*in2[0][3] + in1[0][1]*in2[1][3] + in1[0][2]*in2[2][3] + in1[0][3]
	out[1][0] = in1[1][0]*in2[0][0] + in1[1][1]*in2[1][0] + in1[1][2]*in2[2][0]
	out[1][1] = in1[1][0]*in2[0][1] + in1[1][1]*in2[1][1] + in1[1][2]*in2[2][1]
	out[1][2] = in1[1][0]*in2[0][2] + in1[1][1]*in2[1][2] + in1[1][2]*in2[2][2]
	out[1][3] = in1[1][0]*in2[0][3] + in1[1][1]*in2[1][3] + in1[1][2]*in2[2][3] + in1[1][3]
	out[2][0] = in1[2][0]*in2[0][0] + in1[2][1]*in2[1][0] + in1[2][2]*in2[2][0]
	out[2][1] = in1[2][0]*in2[0][1] + in1[2][1]*in2[1][1] + in1[2][2]*in2[2][1]
	out[2][2] = in1[2][0]*in2[0][2] + in1[2][1]*in2[1][2] + in1[2][2]*in2[2][2]
	out[2][3] = in1[2][0]*in2[0][3] + in1[2][1]*in2[1][3] + in1[2][2]*in2[2][3] + in1[2][3]
}

// FloorDivMod returns the floor-based quotient and remainder of numer by
// denom. Both should be whole numbers and the quotient must fit in 32 bits.
func FloorDivMod(numer, denom float64) (quotient, rem int) {
	var q, r int
	var x float64

	if denom <= 0.0 {
		sys.Fatalf("FloorDivMod: bad denominator %v", denom)
	}

	if numer >= 0.0 {
		x = math.Floor(numer / denom)
		q = int(x)
		r = int(math.Floor(numer - (x * denom)))
	} else {
		// perform operations with positive values, and fix mod to make floor-based
		x = math.Floor(-numer / denom)
		q = -int(x)
		r = int(math.Floor(-numer - (x * denom)))
		if r != 0 {
			q--
			r = int(denom) - r
		}
	}

	return q, r
}

// GCD returns the greatest common divisor.
func GCD(i1, i2 int) int {
	if i1 > i2 {
		if i2 == 0 {
			return i1
		}
		return GCD(i2, i1%i2)
	}
	if i1 == 0 {
		return i2
	}
	return GCD(i1, i2%i1)
}
