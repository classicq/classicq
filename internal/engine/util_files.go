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

package engine

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/classicq/classicq/internal/qtext"
)

// utils.c: the free file name search over the base directory

// Finds the first free _NNN suffix for filename with any of the extensions,
// -1 when none is free. C only knows '/' as the start of an absolute path,
// so on Windows it prepends com_basedir to an already absolute path and
// never finds the earlier saves.
func Util_Extend_Filename(filename string, ext []string) int {
	maxextlen := 0
	for _, e := range ext {
		if len(e) > maxextlen {
			maxextlen = len(e)
		}
	}

	var base string
	if qtext.At(filename, 0) == '/' || filepath.IsAbs(filename) {
		base = filename
	} else {
		base = Com_basedir + "/" + filename
	}

	if len(base)+5+maxextlen >= 1024 {
		return -1
	}

	for i := 0; i < 1000; i++ {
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
			return i
		}
	}
	return -1
}
