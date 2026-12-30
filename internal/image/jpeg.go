// Copyright (C) 1996-2003 A Nourai, Id Software, Inc.
// Copyright (C) 2005, 2007-2011 Mark Olsen
// SPDX-License-Identifier: GPL-2.0-or-later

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
