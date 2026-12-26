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
	"image"
	"image/jpeg"
)

// WriteJPEG writes 24 bit RGB pixels as a JPEG file under the base directory.
// The rows run bottom to top, as for WritePNG.
func WriteJPEG(name string, quality int, pixels []byte, width, height int) error {
	const bpp = 3

	fp, err := createFile(name)
	if err != nil {
		return err
	}

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		row := pixels[(height-1-y)*width*bpp:]
		out := img.Pix[y*img.Stride:]
		for x := range width {
			out[x*4+0] = row[x*bpp+0]
			out[x*4+1] = row[x*bpp+1]
			out[x*4+2] = row[x*bpp+2]
			out[x*4+3] = 255
		}
	}

	err = jpeg.Encode(fp, img, &jpeg.Options{Quality: quality})
	if cerr := fp.Close(); err == nil {
		err = cerr
	}
	return err
}
