// Copyright (C) 1996-2003 A Nourai, Id Software, Inc.
// Copyright (C) 2005, 2007-2011 Mark Olsen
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
// See the included (GNU.txt) GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program; if not, write to the Free Software
// Foundation, Inc., 59 Temple Place - Suite 330, Boston, MA  02111-1307, USA.

package image

import (
	"github.com/classicq/classicq/internal/sys"
)

func lerpLine32(in []byte, out []byte, inWidth, outWidth int) {
	ip, op := 0, 0
	oldX := 0

	fstep := int(float32(inWidth) * 65536.0 / float32(outWidth))
	endX := inWidth - 1
	for j, f := 0, 0; j < outWidth; j, f = j+1, f+fstep {
		xi := f >> 16
		if xi != oldX {
			ip += (xi - oldX) * 4
			oldX = xi
		}
		if xi < endX {
			lerp := f & 0xFFFF
			out[op+0] = byte((((int(in[ip+4]) - int(in[ip+0])) * lerp) >> 16) + int(in[ip+0]))
			out[op+1] = byte((((int(in[ip+5]) - int(in[ip+1])) * lerp) >> 16) + int(in[ip+1]))
			out[op+2] = byte((((int(in[ip+6]) - int(in[ip+2])) * lerp) >> 16) + int(in[ip+2]))
			out[op+3] = byte((((int(in[ip+7]) - int(in[ip+3])) * lerp) >> 16) + int(in[ip+3]))
		} else {
			out[op+0] = in[ip+0]
			out[op+1] = in[ip+1]
			out[op+2] = in[ip+2]
			out[op+3] = in[ip+3]
		}
		op += 4
	}
}

func lerpLine24(in []byte, out []byte, inWidth, outWidth int) {
	ip, op := 0, 0
	oldX := 0

	fstep := int(float32(inWidth) * 65536.0 / float32(outWidth))
	endX := inWidth - 1
	for j, f := 0, 0; j < outWidth; j, f = j+1, f+fstep {
		xi := f >> 16
		if xi != oldX {
			ip += (xi - oldX) * 3
			oldX = xi
		}
		if xi < endX {
			lerp := f & 0xFFFF
			out[op+0] = byte((((int(in[ip+3]) - int(in[ip+0])) * lerp) >> 16) + int(in[ip+0]))
			out[op+1] = byte((((int(in[ip+4]) - int(in[ip+1])) * lerp) >> 16) + int(in[ip+1]))
			out[op+2] = byte((((int(in[ip+5]) - int(in[ip+2])) * lerp) >> 16) + int(in[ip+2]))
		} else {
			out[op+0] = in[ip+0]
			out[op+1] = in[ip+1]
			out[op+2] = in[ip+2]
		}
		op += 3
	}
}

// resampleRows is the vertical pass shared by both pixel sizes; lerpLine
// scales one row.
func resampleRows(in []byte, inWidth, inHeight int, out []byte, outWidth, outHeight, bpp int,
	lerpLine func(in, out []byte, inWidth, outWidth int)) {
	inRowBytes := inWidth * bpp
	outRowBytes := outWidth * bpp
	endY := inHeight - 1

	op := 0
	fstep := int(float32(inHeight) * 65536.0 / float32(outHeight))

	row1 := make([]byte, outRowBytes)
	row2 := make([]byte, outRowBytes)
	inRow := 0
	oldY := 0
	lerpLine(in[inRow:], row1, inWidth, outWidth)
	lerpLine(in[inRow+inRowBytes:], row2, inWidth, outWidth)
	for i, f := 0, 0; i < outHeight; i, f = i+1, f+fstep {
		yi := f >> 16
		if yi < endY {
			lerp := f & 0xFFFF
			if yi != oldY {
				inRow = inRowBytes * yi
				if yi == oldY+1 {
					copy(row1, row2)
				} else {
					lerpLine(in[inRow:], row1, inWidth, outWidth)
				}
				lerpLine(in[inRow+inRowBytes:], row2, inWidth, outWidth)
				oldY = yi
			}
			for k := 0; k < outRowBytes; k++ {
				r := int(row1[k])
				out[op+k] = byte((((int(row2[k]) - r) * lerp) >> 16) + r)
			}
			op += outRowBytes
		} else {
			if yi != oldY {
				inRow = inRowBytes * yi
				if yi == oldY+1 {
					copy(row1, row2)
				} else {
					lerpLine(in[inRow:], row1, inWidth, outWidth)
				}
				oldY = yi
			}
			copy(out[op:op+outRowBytes], row1)
			op += outRowBytes
		}
	}
}

func resample32(in []byte, inWidth, inHeight int, out []byte, outWidth, outHeight int, lerp bool) {
	if lerp {
		resampleRows(in, inWidth, inHeight, out, outWidth, outHeight, 4, lerpLine32)
		return
	}

	op := 0
	fracStep := uint32(inWidth) * 0x10000 / uint32(outWidth)
	for i := 0; i < outHeight; i++ {
		inRow := inWidth * 4 * (i * inHeight / outHeight)
		frac := fracStep >> 1
		for j := 0; j < outWidth; j++ {
			p := inRow + int(frac>>16)*4
			copy(out[op:op+4], in[p:p+4])
			frac += fracStep
			op += 4
		}
	}
}

func resample24(in []byte, inWidth, inHeight int, out []byte, outWidth, outHeight int, lerp bool) {
	if lerp {
		resampleRows(in, inWidth, inHeight, out, outWidth, outHeight, 3, lerpLine24)
		return
	}

	op := 0
	fracStep := uint32(inWidth) * 0x10000 / uint32(outWidth)
	for i := 0; i < outHeight; i++ {
		inRow := inWidth * 3 * (i * inHeight / outHeight)
		frac := fracStep >> 1
		for j := 0; j < outWidth; j++ {
			p := inRow + int(frac>>16)*3
			copy(out[op:op+3], in[p:p+3])
			frac += fracStep
			op += 3
		}
	}
}

// Resample scales an image of 3 or 4 bytes a pixel into out, with linear
// filtering when lerp is set and the nearest pixel otherwise.
func Resample(in []byte, inWidth, inHeight int, out []byte, outWidth, outHeight, bpp int, lerp bool) {
	if bpp == 4 {
		resample32(in, inWidth, inHeight, out, outWidth, outHeight, lerp)
	} else if bpp == 3 {
		resample24(in, inWidth, inHeight, out, outWidth, outHeight, lerp)
	} else {
		sys.Fatalf("Image_Resample: unsupported bpp (%d)", bpp)
	}
}
