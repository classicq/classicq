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
	"fmt"
	"io"

	"github.com/classicq/classicq/internal/fs"
)

// maxDimension is the largest width or height the loaders accept.
const maxDimension = 4096

// decoder turns the bytes of an image file into pixels. A nonzero matchWidth
// or matchHeight refuses any other size.
type decoder func(buf []byte, matchWidth, matchHeight int) (pixels []byte, width, height int, err error)

// load reads the file from the search path and decodes it.
func load(name string, matchWidth, matchHeight int, decode decoder) (pixels []byte, width, height int, err error) {
	f, size, err := fs.Open(name)
	if err != nil {
		return nil, 0, 0, err
	}
	buf := make([]byte, size)
	_, err = io.ReadFull(f, buf)
	f.Close()
	if err != nil {
		return nil, 0, 0, fmt.Errorf("reading %s: %w", name, err)
	}

	pixels, width, height, err = decode(buf, matchWidth, matchHeight)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("%s: %w", name, err)
	}
	return pixels, width, height, nil
}

// checkSize refuses a size the loaders do not take or other than the one
// asked for.
func checkSize(width, height, matchWidth, matchHeight int) error {
	if width <= 0 || height <= 0 || width > maxDimension || height > maxDimension {
		return fmt.Errorf("unsupported size %dx%d", width, height)
	}
	if (matchWidth != 0 && width != matchWidth) || (matchHeight != 0 && height != matchHeight) {
		return fmt.Errorf("size %dx%d is not the one asked for", width, height)
	}
	return nil
}
