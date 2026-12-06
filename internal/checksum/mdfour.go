// 	mdfour.c
//
// 	An implementation of MD4 designed for use in the samba SMB
// 	authentication protocol
//
// 	Copyright (C) 1997-1998  Andrew Tridgell
//
// 	This program is free software; you can redistribute it and/or
// 	modify it under the terms of the GNU General Public License
// 	as published by the Free Software Foundation; either version 2
// 	of the License, or (at your option) any later version.
//
// 	This program is distributed in the hope that it will be useful,
// 	but WITHOUT ANY WARRANTY; without even the implied warranty of
// 	MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.
//
// 	See the GNU General Public License for more details.
//
// 	You should have received a copy of the GNU General Public License
// 	along with this program; if not, write to:
//
// 		Free Software Foundation, Inc.
// 		59 Temple Place - Suite 330
// 		Boston, MA  02111-1307, USA
//
// 	$Id: mdfour.c,v 1.3 2007-03-22 01:31:07 bigfoot Exp $

package checksum

// mdfour.c: MD4, used for the map checksums sent to the server.

type md4 struct {
	A, B, C, D uint32
	totalN     uint32
}

func md4F(X, Y, Z uint32) uint32   { return (X & Y) | (^X & Z) }
func md4G(X, Y, Z uint32) uint32   { return (X & Y) | (X & Z) | (Y & Z) }
func md4H(X, Y, Z uint32) uint32   { return X ^ Y ^ Z }
func rotl(x uint32, s uint) uint32 { return (x << s) | (x >> (32 - s)) }

// this applies md4 to 64 byte chunks
func md4Block(m *md4, X *[16]uint32) {
	A, B, C, D := m.A, m.B, m.C, m.D
	AA, BB, CC, DD := A, B, C, D

	r1 := func(a, b, c, d uint32, k int, s uint) uint32 { return rotl(a+md4F(b, c, d)+X[k], s) }
	r2 := func(a, b, c, d uint32, k int, s uint) uint32 { return rotl(a+md4G(b, c, d)+X[k]+0x5A827999, s) }
	r3 := func(a, b, c, d uint32, k int, s uint) uint32 { return rotl(a+md4H(b, c, d)+X[k]+0x6ED9EBA1, s) }

	A = r1(A, B, C, D, 0, 3)
	D = r1(D, A, B, C, 1, 7)
	C = r1(C, D, A, B, 2, 11)
	B = r1(B, C, D, A, 3, 19)
	A = r1(A, B, C, D, 4, 3)
	D = r1(D, A, B, C, 5, 7)
	C = r1(C, D, A, B, 6, 11)
	B = r1(B, C, D, A, 7, 19)
	A = r1(A, B, C, D, 8, 3)
	D = r1(D, A, B, C, 9, 7)
	C = r1(C, D, A, B, 10, 11)
	B = r1(B, C, D, A, 11, 19)
	A = r1(A, B, C, D, 12, 3)
	D = r1(D, A, B, C, 13, 7)
	C = r1(C, D, A, B, 14, 11)
	B = r1(B, C, D, A, 15, 19)

	A = r2(A, B, C, D, 0, 3)
	D = r2(D, A, B, C, 4, 5)
	C = r2(C, D, A, B, 8, 9)
	B = r2(B, C, D, A, 12, 13)
	A = r2(A, B, C, D, 1, 3)
	D = r2(D, A, B, C, 5, 5)
	C = r2(C, D, A, B, 9, 9)
	B = r2(B, C, D, A, 13, 13)
	A = r2(A, B, C, D, 2, 3)
	D = r2(D, A, B, C, 6, 5)
	C = r2(C, D, A, B, 10, 9)
	B = r2(B, C, D, A, 14, 13)
	A = r2(A, B, C, D, 3, 3)
	D = r2(D, A, B, C, 7, 5)
	C = r2(C, D, A, B, 11, 9)
	B = r2(B, C, D, A, 15, 13)

	A = r3(A, B, C, D, 0, 3)
	D = r3(D, A, B, C, 8, 9)
	C = r3(C, D, A, B, 4, 11)
	B = r3(B, C, D, A, 12, 15)
	A = r3(A, B, C, D, 2, 3)
	D = r3(D, A, B, C, 10, 9)
	C = r3(C, D, A, B, 6, 11)
	B = r3(B, C, D, A, 14, 15)
	A = r3(A, B, C, D, 1, 3)
	D = r3(D, A, B, C, 9, 9)
	C = r3(C, D, A, B, 5, 11)
	B = r3(B, C, D, A, 13, 15)
	A = r3(A, B, C, D, 3, 3)
	D = r3(D, A, B, C, 11, 9)
	C = r3(C, D, A, B, 7, 11)
	B = r3(B, C, D, A, 15, 15)

	A += AA
	B += BB
	C += CC
	D += DD

	m.A, m.B, m.C, m.D = A, B, C, D
}

func load64(M *[16]uint32, in []byte) {
	for i := 0; i < 16; i++ {
		M[i] = uint32(in[i*4+3])<<24 | uint32(in[i*4+2])<<16 | uint32(in[i*4+1])<<8 | uint32(in[i*4+0])
	}
}

func store32(out []byte, x uint32) {
	out[0] = byte(x)
	out[1] = byte(x >> 8)
	out[2] = byte(x >> 16)
	out[3] = byte(x >> 24)
}

func md4Begin(md *md4) {
	md.A = 0x67452301
	md.B = 0xefcdab89
	md.C = 0x98badcfe
	md.D = 0x10325476
	md.totalN = 0
}

func md4Tail(m *md4, in []byte, n int) {
	var buf [128]byte
	var M [16]uint32

	m.totalN += uint32(n)
	b := m.totalN * 8

	copy(buf[:], in[:n])
	buf[n] = 0x80

	if n <= 55 {
		store32(buf[56:], b)
		load64(&M, buf[:])
		md4Block(m, &M)
	} else {
		store32(buf[120:], b)
		load64(&M, buf[:])
		md4Block(m, &M)
		load64(&M, buf[64:])
		md4Block(m, &M)
	}
}

func md4Update(md *md4, in []byte, n int) {
	var M [16]uint32

	for n >= 64 {
		load64(&M, in)
		md4Block(md, &M)
		in = in[64:]
		n -= 64
		md.totalN += 64
	}
	md4Tail(md, in, n)
}

func md4Result(md *md4, out []byte) {
	store32(out, md.A)
	store32(out[4:], md.B)
	store32(out[8:], md.C)
	store32(out[12:], md.D)
}

func md4Sum(out []byte, in []byte, n int) {
	var md md4

	md4Begin(&md)
	md4Update(&md, in, n)
	md4Result(&md, out)
}

// MD4 is the digest of data.
func MD4(data []byte) [16]byte {
	var sum [16]byte
	md4Sum(sum[:], data, len(data))
	return sum
}

// MD4Fold is the digest folded to 32 bits by xor, the checksum the client
// reports for a map.
func MD4Fold(data []byte) uint32 {
	digest := MD4(data)
	d := func(i int) uint32 {
		return uint32(digest[i]) | uint32(digest[i+1])<<8 | uint32(digest[i+2])<<16 | uint32(digest[i+3])<<24
	}
	return d(0) ^ d(4) ^ d(8) ^ d(12)
}
