// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows && !linux && !darwin

package sys

import (
	"errors"
	"os"
)

func sysStderrHandleOK() bool {
	return true
}

func sysReplaceStderr(f *os.File) error {
	return errors.New("stderr redirection not supported")
}
