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
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// image.c. PNG goes through image/png instead of a dynamically loaded
// libpng; JPEG (USE_JPEG=0 in the C build) is left out.

const maxDimension = 4096

/***************************** IMAGE RESAMPLING ******************************/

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

// Vertical pass shared by both pixel sizes: the C code unrolls the per
// byte lerp four pixels at a time, which comes to the same bytes.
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

func Resample(in []byte, inWidth, inHeight int, out []byte, outWidth, outHeight, bpp int, lerp bool) {
	if bpp == 4 {
		resample32(in, inWidth, inHeight, out, outWidth, outHeight, lerp)
	} else if bpp == 3 {
		resample24(in, inWidth, inHeight, out, outWidth, outHeight, lerp)
	} else {
		sys.Fatalf("Image_Resample: unsupported bpp (%d)", bpp)
	}
}

/************************************ PNG ************************************/

// Reads the whole file the way the C loaders do: the open file is
// positioned at the start of the entry and com_filesize is its length.
func readFile(name string) []byte {
	fin, flen := fs.Open(name)
	if flen == -1 {
		return nil
	}
	buf := make([]byte, fs.FileSize)
	n, _ := io.ReadFull(fin, buf)
	fin.Close()
	return buf[:n]
}

var pngSignature = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

func LoadPNG(name string, matchWidth, matchHeight int) ([]byte, int, int) {
	buf := readFile(name)
	if buf == nil {
		return nil, 0, 0
	}

	if !bytes.HasPrefix(buf, pngSignature) {
		console.DPrintf("Invalid PNG image %s\n", qtext.FileName(name))
		return nil, 0, 0
	}

	cfg, err := png.DecodeConfig(bytes.NewReader(buf))
	if err != nil {
		return nil, 0, 0
	}
	width, height := cfg.Width, cfg.Height

	if width > maxDimension || height > maxDimension {
		console.DPrintf("PNG image %s exceeds maximum supported dimensions\n", qtext.FileName(name))
		return nil, 0, 0
	}

	if (matchWidth != 0 && width != matchWidth) || (matchHeight != 0 && height != matchHeight) {
		return nil, 0, 0
	}

	img, err := png.Decode(bytes.NewReader(buf))
	if err != nil {
		return nil, 0, 0
	}

	// libpng is set up to deliver 8 bit RGBA with straight alpha whatever
	// the file holds
	data := make([]byte, width*height*4)
	switch im := img.(type) {
	case *image.NRGBA:
		for y := 0; y < height; y++ {
			copy(data[y*width*4:(y+1)*width*4], im.Pix[y*im.Stride:y*im.Stride+width*4])
		}
	case *image.RGBA: // opaque truecolor, so premultiplied makes no difference
		for y := 0; y < height; y++ {
			copy(data[y*width*4:(y+1)*width*4], im.Pix[y*im.Stride:y*im.Stride+width*4])
		}
	default:
		b := img.Bounds()
		i := 0
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
				data[i+0] = c.R
				data[i+1] = c.G
				data[i+2] = c.B
				data[i+3] = c.A
				i += 4
			}
		}
	}

	return data, width, height
}

// zlib levels 0..9 onto the four the standard encoder knows
func pngLevel(compression int) png.CompressionLevel {
	switch c := qtext.Bound(0, compression, 9); {
	case c == 0:
		return png.NoCompression
	case c <= 3:
		return png.BestSpeed
	case c <= 6:
		return png.DefaultCompression
	default:
		return png.BestCompression
	}
}

func createFile(name string) *os.File {
	path := fmt.Sprintf("%s/%s", fs.BaseDir, name)
	fp, err := os.Create(path)
	if err != nil {
		fs.CreatePath(path)
		if fp, err = os.Create(path); err != nil {
			return nil
		}
	}
	return fp
}

// A negative width means the rows run bottom to top, as the screenshot
// code hands them over. C then gets a pointer to the last row and walks
// backwards; here pixels is always the start of the buffer.
func WritePNG(name string, compression int, pixels []byte, width, height int) bool {
	const bpp = 3

	flipped := width < 0
	if width < 0 {
		width = -width
	}

	fp := createFile(name)
	if fp == nil {
		return false
	}
	defer fp.Close()

	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for i := 0; i < height; i++ {
		row := pixels[i*width*bpp:]
		if flipped {
			row = pixels[(height-1-i)*width*bpp:]
		}
		for x := 0; x < width; x++ {
			img.Pix[i*img.Stride+x*4+0] = row[x*3+0]
			img.Pix[i*img.Stride+x*4+1] = row[x*3+1]
			img.Pix[i*img.Stride+x*4+2] = row[x*3+2]
			img.Pix[i*img.Stride+x*4+3] = 255
		}
	}

	enc := png.Encoder{CompressionLevel: pngLevel(compression)}
	return enc.Encode(fp, opaque{img}) == nil
}

// Drops the alpha channel so the encoder writes an RGB file like libpng
// does for PNG_COLOR_TYPE_RGB.
type opaque struct{ *image.NRGBA }

func (im opaque) Opaque() bool { return true }

/************************************ TGA ************************************/

// Definitions for image types
const (
	tgaMapped    = 1  // Uncompressed, color-mapped images
	tgaMappedRLE = 9  // Runlength encoded color-mapped images
	tgaRGB       = 2  // Uncompressed, RGB images
	tgaRGBRLE    = 10 // Runlength encoded RGB images
	tgaMono      = 3  // Uncompressed, black and white images
	tgaMonoRLE   = 11 // Compressed, black and white images
)

// Custom definitions to simplify code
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

func LoadTGA(name string, matchWidth, matchHeight int) ([]byte, int, int) {
	var header tgaHeader
	var rgba [4]byte
	var palette [256 * 4]byte
	var kind int

	buf := readFile(name)
	if buf == nil {
		return nil, 0, 0
	}

	tgaError := func(msg string) ([]byte, int, int) {
		if msg != "" {
			console.DPrintf(msg, qtext.FileName(name))
		}
		return nil, 0, 0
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
	width := int(header.width)
	height := int(header.height)
	header.pixelSize = buf[16]
	header.attributes = buf[17]

	if width > maxDimension || height > maxDimension || width <= 0 || height <= 0 {
		return tgaError("")
	}
	if (matchWidth != 0 && width != matchWidth) || (matchHeight != 0 && height != matchHeight) {
		return tgaError("")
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

	data := make([]byte, width*height*4)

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
						for i := 0; i < 4; i++ {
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
			copy(data[out:out+4], rgba[:])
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

	return data, width, height
}

func WriteTGA(name string, pixels []byte, width, height int) bool {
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

/************************************ PCX ************************************/

// pcx_t: manufacturer, version, encoding, bits_per_pixel, xmin, ymin,
// xmax, ymax, hres, vres, palette[48], reserved, color_planes,
// bytes_per_line, palette_type, filler[58], then the data
const (
	pcxXMax = 8
	pcxYMax = 10
	pcxData = 128
)

func LoadPCX(name string, matchWidth, matchHeight int) ([]byte, int, int) {
	fin, flen := fs.Open(name)
	if flen == -1 {
		return nil, 0, 0
	}

	buf := make([]byte, fs.FileSize)
	if _, err := io.ReadFull(fin, buf); err != nil {
		console.DPrintf("Image_LoadPCX: fread() failed on %s\n", qtext.FileName(name))
		fin.Close()
		return nil, 0, 0
	}
	fin.Close()

	if len(buf) < pcxData {
		console.DPrintf("Invalid PCX image %s\n", qtext.FileName(name))
		return nil, 0, 0
	}

	pix := pcxData

	if buf[0] != 0x0a || buf[1] != 5 || buf[2] != 1 || buf[3] != 8 {
		console.DPrintf("Invalid PCX image %s\n", qtext.FileName(name))
		return nil, 0, 0
	}

	width := int(int16(binary.LittleEndian.Uint16(buf[pcxXMax:]))) + 1
	height := int(int16(binary.LittleEndian.Uint16(buf[pcxYMax:]))) + 1

	if width > maxDimension || height > maxDimension {
		console.DPrintf("PCX image %s exceeds maximum supported dimensions\n", qtext.FileName(name))
		return nil, 0, 0
	}

	if (matchWidth != 0 && width != matchWidth) || (matchHeight != 0 && height != matchHeight) {
		return nil, 0, 0
	}

	data := make([]byte, width*height)
	out := 0

	// C checks the position after the read, so the byte past the end is a
	// zero here instead of whatever follows the buffer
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
			if pix > fs.FileSize {
				console.DPrintf("Malformed PCX image %s\n", qtext.FileName(name))
				return nil, 0, 0
			}

			dataByte := next()
			var runLength int

			if dataByte&0xC0 == 0xC0 {
				runLength = dataByte & 0x3F
				if pix > fs.FileSize {
					console.DPrintf("Malformed PCX image %s\n", qtext.FileName(name))
					return nil, 0, 0
				}
				dataByte = next()
			} else {
				runLength = 1
			}

			if runLength+x > width+1 {
				console.DPrintf("Malformed PCX image %s\n", qtext.FileName(name))
				return nil, 0, 0
			}

			for ; runLength > 0; runLength-- {
				if out+x < len(data) {
					data[out+x] = byte(dataByte)
				}
				x++
			}
		}
	}

	if pix > fs.FileSize {
		console.DPrintf("Malformed PCX image %s\n", qtext.FileName(name))
		return nil, 0, 0
	}

	return data, width, height
}
