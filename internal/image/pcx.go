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
	"encoding/binary"
	"errors"
)

// The PCX header: manufacturer, version, encoding, bits_per_pixel, xmin, ymin,
// xmax, ymax, hres, vres, palette[48], reserved, color_planes,
// bytes_per_line, palette_type, filler[58], then the data.
const (
	pcxXMax = 8
	pcxYMax = 10
	pcxData = 128
)

// LoadPCX reads an 8 bit PCX file into palette indices, one byte a pixel.
// The sizes to match are as in LoadPNG.
func LoadPCX(name string, matchWidth, matchHeight int) (pixels []byte, width, height int, err error) {
	return load(name, matchWidth, matchHeight, decodePCX)
}

var errPCXData = errors.New("damaged PCX data")

func decodePCX(buf []byte, matchWidth, matchHeight int) (pixels []byte, width, height int, err error) {
	if len(buf) < pcxData || buf[0] != 0x0a || buf[1] != 5 || buf[2] != 1 || buf[3] != 8 {
		return nil, 0, 0, errors.New("not an 8 bit PCX file")
	}

	width = int(int16(binary.LittleEndian.Uint16(buf[pcxXMax:]))) + 1
	height = int(int16(binary.LittleEndian.Uint16(buf[pcxYMax:]))) + 1

	if err := checkSize(width, height, matchWidth, matchHeight); err != nil {
		return nil, 0, 0, err
	}

	pixels = make([]byte, width*height)
	pix := pcxData
	out := 0

	// the position is checked after the read, so a byte past the end reads
	// as zero
	next := func() int {
		b := 0
		if pix < len(buf) {
			b = int(buf[pix])
		}
		pix++
		return b
	}

	for y := 0; y < height; y, out = y+1, out+width {
		for x := 0; x < width; {
			if pix > len(buf) {
				return nil, 0, 0, errPCXData
			}

			dataByte := next()
			var runLength int

			if dataByte&0xC0 == 0xC0 {
				runLength = dataByte & 0x3F
				if pix > len(buf) {
					return nil, 0, 0, errPCXData
				}
				dataByte = next()
			} else {
				runLength = 1
			}

			if runLength+x > width+1 {
				return nil, 0, 0, errPCXData
			}

			for ; runLength > 0; runLength-- {
				if out+x < len(pixels) {
					pixels[out+x] = byte(dataByte)
				}
				x++
			}
		}
	}

	if pix > len(buf) {
		return nil, 0, 0, errPCXData
	}

	return pixels, width, height, nil
}
