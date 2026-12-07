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
	"io"

	"github.com/classicq/classicq/internal/fs"
)

// image.c. PNG goes through image/png instead of a dynamically loaded
// libpng; JPEG (USE_JPEG=0 in the C build) is left out.

const maxDimension = 4096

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
