// Copyright (C) 1996-2003 A Nourai, Id Software, Inc.
// Copyright (C) 2005, 2007-2011 Mark Olsen
// SPDX-License-Identifier: GPL-2.0-or-later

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
