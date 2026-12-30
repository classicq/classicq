// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

package sys

import (
	"os"
	"syscall"
)

var setStdHandle = kernel32.NewProc("SetStdHandle")

// a GUI subsystem process without redirection has no standard handles
func stderrHandleOK() bool {
	h, err := syscall.GetStdHandle(syscall.STD_ERROR_HANDLE)
	return err == nil && h != 0 && h != syscall.InvalidHandle
}

// replaceStderr makes f the standard error handle. Panics go to f as well
// because the runtime looks the handle up on every write.
func replaceStderr(f *os.File) error {
	which := int32(syscall.STD_ERROR_HANDLE) // a negative constant passed as a DWORD
	r, _, err := setStdHandle.Call(uintptr(uint32(which)), f.Fd())
	if r == 0 {
		return err
	}
	os.Stderr = f
	return nil
}
