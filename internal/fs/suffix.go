// Copyright (C) 2001-2002 A Nourai
// Copyright (C) 2006-2008, 2010-2011 Mark Olsen
// SPDX-License-Identifier: GPL-2.0-or-later

package fs

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/classicq/classicq/internal/qtext"
)

// NextFreeSuffix returns the lowest n for which no file name_NNN exists
// with any of the extensions, and ok is false when all are taken. A relative
// name is looked up under the base directory.
func NextFreeSuffix(name string, ext []string) (n int, ok bool) {
	maxExtLen := 0
	for _, e := range ext {
		if len(e) > maxExtLen {
			maxExtLen = len(e)
		}
	}

	var base string
	if qtext.At(name, 0) == '/' || filepath.IsAbs(name) {
		base = name
	} else {
		base = BaseDir + "/" + name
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
