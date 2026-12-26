// Copyright (C) 2001-2002       A Nourai
// Copyright (C) 2006-2008, 2010-2011 Mark Olsen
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

package fs

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/classicq/classicq/internal/qtext"
)

// NextFreeSuffix returns the lowest n for which no file filename_NNN exists
// with any of the extensions; ok is false when all are taken. A relative
// name is looked up under the base directory.
func NextFreeSuffix(filename string, ext []string) (n int, ok bool) {
	maxExtLen := 0
	for _, e := range ext {
		if len(e) > maxExtLen {
			maxExtLen = len(e)
		}
	}

	var base string
	if qtext.At(filename, 0) == '/' || filepath.IsAbs(filename) {
		base = filename
	} else {
		base = BaseDir + "/" + filename
	}

	if len(base)+5+maxExtLen >= 1024 {
		return 0, false
	}

	for i := range 1000 {
		taken := false
		for _, e := range ext {
			f, err := os.Open(fmt.Sprintf("%s_%03d.%s", base, i, e))
			if err == nil {
				f.Close()
				taken = true
				break
			}
		}
		if !taken {
			return i, true
		}
	}
	return 0, false
}
