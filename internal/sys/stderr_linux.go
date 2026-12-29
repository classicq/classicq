// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

package sys

import (
	"os"
	"syscall"
)

func stderrHandleOK() bool {
	return true
}

func replaceStderr(f *os.File) error {
	return syscall.Dup3(int(f.Fd()), 2, 0)
}
