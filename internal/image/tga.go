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
	"fmt"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/qtext"
)

// Image types of the TGA header.
const (
	tgaMapped    = 1  // Uncompressed, color-mapped images
	tgaMappedRLE = 9  // Runlength encoded color-mapped images
	tgaRGB       = 2  // Uncompressed, RGB images
	tgaRGBRLE    = 10 // Runlength encoded RGB images
	tgaMono      = 3  // Uncompressed, black and white images
	tgaMonoRLE   = 11 // Compressed, black and white images
)

// Pixel layouts the decoder tells apart.
const (
	pixMapped = 80
	pixRGB15  = 81
	pixRGB24  = 82
	pixRGB32  = 83
	pixMono8  = 84
	pixMono16 = 85
)

type tgaHeader struct {
	idLength, colormapType, imageType byte
	colormapIndex, colormapLength     uint16
	colormapSize                      byte
	xOrigin, yOrigin, width, height   uint16
	pixelSize, attributes             byte
}

func tgaPixel15(dest []byte, src []byte, alpha bool) {
	dest[2] = (src[0] & 0x1F) << 3
	dest[1] = (((src[1] & 0x03) << 3) + ((src[0] & 0xE0) >> 5)) << 3
	dest[0] = ((src[1] & 0x7C) >> 2) << 3
	if alpha && src[1]&0x80 == 0 {
		dest[3] = 0
	} else {
		dest[3] = 255
	}
}

func tgaPixel24(dest []byte, src []byte) {
	dest[2] = src[0]
	dest[1] = src[1]
	dest[0] = src[2]
	dest[3] = 255
}

func tgaPixel32(dest []byte, src []byte) {
	dest[2] = src[0]
	dest[1] = src[1]
	dest[0] = src[2]
	dest[3] = src[3]
}

// LoadTGA reads a TGA file into 8 bit RGBA: true colour, colour mapped or
// grayscale, plain or run length encoded. The sizes to match are as in
// LoadPNG.
func LoadTGA(name string, matchWidth, matchHeight int) (pixels []byte, width, height int, err error) {
	var header tgaHeader
	var rgba [4]byte
	var palette [256 * 4]byte
	var kind int

	buf, err := readFile(name)
	if err != nil {
		return nil, 0, 0, err
	}

	tgaError := func(msg string) ([]byte, int, int, error) {
		if msg != "" {
			console.DPrintf(msg, qtext.FileName(name))
		}
		return nil, 0, 0, fmt.Errorf("%s: %w", name, errFormat)
	}

	if len(buf) < 19 {
		return tgaError("")
	}

	header.idLength = buf[0]
	header.colormapType = buf[1]
	header.imageType = buf[2]

	header.colormapIndex = binary.LittleEndian.Uint16(buf[3:])
	header.colormapLength = binary.LittleEndian.Uint16(buf[5:])
	header.colormapSize = buf[7]
	header.xOrigin = binary.LittleEndian.Uint16(buf[8:])
	header.yOrigin = binary.LittleEndian.Uint16(buf[10:])
	header.width = binary.LittleEndian.Uint16(buf[12:])
	header.height = binary.LittleEndian.Uint16(buf[14:])
	width = int(header.width)
	height = int(header.height)
	header.pixelSize = buf[16]
	header.attributes = buf[17]

	if width > maxDimension || height > maxDimension || width <= 0 || height <= 0 {
		return tgaError("")
	}
	if (matchWidth != 0 && width != matchWidth) || (matchHeight != 0 && height != matchHeight) {
		return nil, 0, 0, fmt.Errorf("%s: %w", name, errSize)
	}

	bpp := (int(header.pixelSize) + 7) >> 3
	alphaBits := int(header.attributes & 0x0F)
	compressed := header.imageType&0x08 != 0

	in := 18 + int(header.idLength)
	end := len(buf)

	// error check the image type's pixel size
	if header.imageType == tgaRGB || header.imageType == tgaRGBRLE {
		if !(header.pixelSize == 15 || header.pixelSize == 16 || header.pixelSize == 24 || header.pixelSize == 32) {
			return tgaError("Unsupported TGA image %s: Bad pixel size for RGB image\n")
		}
		if header.pixelSize == 24 {
			kind = pixRGB24
		} else if header.pixelSize == 32 {
			kind = pixRGB32
		} else {
			kind = pixRGB15
		}
	} else if header.imageType == tgaMapped || header.imageType == tgaMappedRLE {
		if header.pixelSize != 8 {
			return tgaError("Unsupported TGA image %s: Bad pixel size for color-mapped image.\n")
		}
		if !(header.colormapSize == 15 || header.colormapSize == 16 || header.colormapSize == 24 || header.colormapSize == 32) {
			return tgaError("Unsupported TGA image %s: Bad colormap size.\n")
		}
		if header.colormapType != 1 || int(header.colormapLength)*4 > len(palette) {
			return tgaError("Unsupported TGA image %s: Bad colormap type and/or length for color-mapped image.\n")
		}

		// read in the palette
		if header.colormapSize == 15 || header.colormapSize == 16 {
			for i := 0; i < int(header.colormapLength); i, in = i+1, in+2 {
				tgaPixel15(palette[i*4:], buf[in:], alphaBits == 1)
			}
		} else if header.colormapSize == 24 {
			for i := 0; i < int(header.colormapLength); i, in = i+1, in+3 {
				tgaPixel24(palette[i*4:], buf[in:])
			}
		} else if header.colormapSize == 32 {
			for i := 0; i < int(header.colormapLength); i, in = i+1, in+4 {
				tgaPixel32(palette[i*4:], buf[in:])
			}
		}
		kind = pixMapped
	} else if header.imageType == tgaMono || header.imageType == tgaMonoRLE {
		if !(header.pixelSize == 8 || (header.pixelSize == 16 && alphaBits == 8)) {
			return tgaError("Unsupported TGA image %s: Bad pixel size for grayscale image.\n")
		}
		if header.pixelSize == 8 {
			kind = pixMono8
		} else {
			kind = pixMono16
		}
	} else {
		return tgaError("Unsupported TGA image %s: Bad image type.\n")
	}

	if header.attributes&0x10 != 0 {
		return tgaError("Unsupported TGA image %s: Pixel data spans right to left.\n")
	}

	pixels = make([]byte, width*height*4)

	// if bit 5 of attributes isn't set, the image has been stored from bottom to top
	var out, rowStep int
	if header.attributes&0x20 != 0 {
		out = 0
		rowStep = 0
	} else {
		out = (height - 1) * width * 4
		rowStep = -width * 4 * 2
	}

	x, y := 0, 0
	rgba = [4]byte{255, 255, 255, 255}

	for y < height {
		// decoder is mostly the same whether it's compressed or not
		readCount := 0x7FFFFFFF
		runLen := 0x7FFFFFFF
		if compressed && in < end {
			runLen = int(buf[in])
			in++
			// high bit indicates this is an RLE compressed run
			if runLen&0x80 != 0 {
				readCount = 1
			}
			runLen = 1 + (runLen & 0x7F)
		}

		for runLen != 0 && y < height {
			runLen--
			if readCount > 0 {
				readCount--
				rgba = [4]byte{255, 255, 255, 255}

				if in+bpp <= end {
					switch kind {
					case pixMapped:
						for i := range 4 {
							rgba[i] = palette[int(buf[in])*4+i]
						}
					case pixRGB15:
						tgaPixel15(rgba[:], buf[in:], alphaBits == 1)
					case pixRGB24:
						tgaPixel24(rgba[:], buf[in:])
					case pixRGB32:
						tgaPixel32(rgba[:], buf[in:])
					case pixMono8:
						rgba[0] = buf[in]
						rgba[1] = buf[in]
						rgba[2] = buf[in]
					case pixMono16:
						rgba[0] = buf[in]
						rgba[1] = buf[in]
						rgba[2] = buf[in]
						rgba[3] = buf[in+1]
					}
					in += bpp
				}
			}
			copy(pixels[out:out+4], rgba[:])
			out += 4
			x++
			if x == width {
				// end of line, advance to next
				x = 0
				y++
				out += rowStep
			}
		}
	}

	return pixels, width, height, nil
}

// WriteTGA writes 24 bit pixels as an uncompressed TGA file under the base
// directory. The buffer goes out as it is: TGA holds BGR, bottom row first.
func WriteTGA(name string, pixels []byte, width, height int) error {
	size := width * height * 3
	buffer := make([]byte, size+18)
	buffer[2] = 2 // uncompressed type
	buffer[12] = byte(width & 255)
	buffer[13] = byte(width >> 8)
	buffer[14] = byte(height & 255)
	buffer[15] = byte(height >> 8)
	buffer[16] = 24

	copy(buffer[18:], pixels[:size])

	return fs.WriteFile(name, buffer)
}
