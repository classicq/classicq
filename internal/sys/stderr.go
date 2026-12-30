// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

package sys

import (
	"fmt"
	"os"
	"time"

	"github.com/classicq/classicq/internal/version"
)

// CaptureStderr sends stderr to classicq/stderr.log in the user data
// directory when the process has none it can use, like a Windows GUI process.
// It returns the file path, or "" when stderr is left alone.
func CaptureStderr() string {
	if stderrUsable() {
		return ""
	}

	dir := UserDir()
	if dir == "" {
		return ""
	}

	dir += "/classicq"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ""
	}

	path := dir + "/stderr.log"
	f, err := os.Create(path)
	if err != nil {
		return ""
	}

	if err := replaceStderr(f); err != nil {
		f.Close()
		return ""
	}

	fmt.Fprintf(os.Stderr, "classicQ %s started %s\n", version.Number, time.Now().Format("2006-01-02 15:04:05"))

	return path
}

func stderrUsable() bool {
	if !stderrHandleOK() {
		return false
	}

	fi, err := os.Stderr.Stat()
	if err != nil {
		return false
	}

	if null, err := os.Stat(os.DevNull); err == nil && os.SameFile(fi, null) {
		return false
	}

	return true
}
