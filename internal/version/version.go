// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

package version

import (
	"runtime"
	"runtime/debug"
)

// Number is the client version, as shown in the window title and sent
// in the userinfo.
const Number = "3.7.0"

// Platform names the operating system the way the version strings do.
var Platform = map[string]string{
	"windows": "Windows",
	"linux":   "Linux",
	"darwin":  "macOS",
}[runtime.GOOS]

// BuildTime returns the commit time because the build records no compile
// time.
func BuildTime() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.time" {
				return s.Value
			}
		}
	}
	return "unknown"
}

// Arch names the processor the way the version strings do.
var Arch = archName()

func archName() string {
	switch runtime.GOARCH {
	case "amd64":
		return "amd64"
	case "arm64":
		return "arm64"
	case "386":
		return "i386"
	case "arm":
		return "arm"
	}
	return "unknown"
}
