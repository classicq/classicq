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
	"errors"
	"io"

	"github.com/classicq/classicq/internal/fs"
)

// maxDimension is the largest width or height the loaders accept.
const maxDimension = 4096

// Why a loader turns down a file that is there.
var (
	errFormat = errors.New("unsupported or damaged image")
	errSize   = errors.New("image of another size than asked for")
)

// readFile returns the whole file.
func readFile(name string) ([]byte, error) {
	fin, size, err := fs.Open(name)
	if err != nil {
		return nil, err
	}
	buf := make([]byte, size)
	n, _ := io.ReadFull(fin, buf)
	fin.Close()
	return buf[:n], nil
}
