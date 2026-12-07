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
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/qtext"
)

var pngSignature = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

// LoadPNG reads a PNG file into 8 bit RGBA with straight alpha. A nonzero
// matchWidth or matchHeight refuses any other size; the pixels are nil when
// the file is missing or unusable.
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

	// the result is 8 bit RGBA with straight alpha whatever the file holds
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

// pngLevel maps the zlib levels 0..9 onto the four the standard encoder
// knows.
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

// createFile creates a file under the base directory, with the directories
// on the way when they are missing.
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

// WritePNG writes 24 bit RGB pixels as a PNG file under the base directory.
// A negative width means the rows run bottom to top, the way the screenshot
// code hands them over.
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

// opaque makes the encoder write an RGB file, without the alpha channel.
type opaque struct{ *image.NRGBA }

func (im opaque) Opaque() bool { return true }
