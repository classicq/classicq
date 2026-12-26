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
// matchWidth or matchHeight refuses any other size.
func LoadPNG(name string, matchWidth, matchHeight int) (pixels []byte, width, height int, err error) {
	buf, err := readFile(name)
	if err != nil {
		return nil, 0, 0, err
	}

	if !bytes.HasPrefix(buf, pngSignature) {
		console.DPrintf("Invalid PNG image %s\n", qtext.FileName(name))
		return nil, 0, 0, fmt.Errorf("%s: %w", name, errFormat)
	}

	cfg, err := png.DecodeConfig(bytes.NewReader(buf))
	if err != nil {
		return nil, 0, 0, fmt.Errorf("%s: %w", name, err)
	}
	width, height = cfg.Width, cfg.Height

	if width > maxDimension || height > maxDimension {
		console.DPrintf("PNG image %s exceeds maximum supported dimensions\n", qtext.FileName(name))
		return nil, 0, 0, fmt.Errorf("%s: %w", name, errFormat)
	}

	if (matchWidth != 0 && width != matchWidth) || (matchHeight != 0 && height != matchHeight) {
		return nil, 0, 0, fmt.Errorf("%s: %w", name, errSize)
	}

	img, err := png.Decode(bytes.NewReader(buf))
	if err != nil {
		return nil, 0, 0, fmt.Errorf("%s: %w", name, err)
	}

	// the result is 8 bit RGBA with straight alpha whatever the file holds
	pixels = make([]byte, width*height*4)
	switch im := img.(type) {
	case *image.NRGBA:
		for y := range height {
			copy(pixels[y*width*4:(y+1)*width*4], im.Pix[y*im.Stride:y*im.Stride+width*4])
		}
	case *image.RGBA: // opaque truecolor, so premultiplied makes no difference
		for y := range height {
			copy(pixels[y*width*4:(y+1)*width*4], im.Pix[y*im.Stride:y*im.Stride+width*4])
		}
	default:
		b := img.Bounds()
		i := 0
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
				pixels[i+0] = c.R
				pixels[i+1] = c.G
				pixels[i+2] = c.B
				pixels[i+3] = c.A
				i += 4
			}
		}
	}

	return pixels, width, height, nil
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
func createFile(name string) (*os.File, error) {
	path := fmt.Sprintf("%s/%s", fs.BaseDir, name)
	fp, err := os.Create(path)
	if err != nil {
		fs.CreatePath(path)
		fp, err = os.Create(path)
	}
	return fp, err
}

// WritePNG writes 24 bit RGB pixels as a PNG file under the base directory.
// The rows run bottom to top, the way a frame is read back for a screenshot.
func WritePNG(name string, compression int, pixels []byte, width, height int) error {
	const bpp = 3

	fp, err := createFile(name)
	if err != nil {
		return err
	}

	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for i := range height {
		row := pixels[(height-1-i)*width*bpp:]
		for x := range width {
			img.Pix[i*img.Stride+x*4+0] = row[x*3+0]
			img.Pix[i*img.Stride+x*4+1] = row[x*3+1]
			img.Pix[i*img.Stride+x*4+2] = row[x*3+2]
			img.Pix[i*img.Stride+x*4+3] = 255
		}
	}

	enc := png.Encoder{CompressionLevel: pngLevel(compression)}
	err = enc.Encode(fp, opaque{img})
	if cerr := fp.Close(); err == nil {
		err = cerr
	}
	return err
}

// opaque makes the encoder write an RGB file, without the alpha channel.
type opaque struct{ *image.NRGBA }

func (im opaque) Opaque() bool { return true }
