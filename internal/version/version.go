// 	version.c
//
// 	Build number and version strings
//
// 	Copyright (C) 1996-1997 Id Software, Inc.
//
// 	This program is free software; you can redistribute it and/or
// 	modify it under the terms of the GNU General Public License
// 	as published by the Free Software Foundation; either version 2
// 	of the License, or (at your option) any later version.
//
// 	This program is distributed in the hope that it will be useful,
// 	but WITHOUT ANY WARRANTY; without even the implied warranty of
// 	MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.
//
// 	See the GNU General Public License for more details.
//
// 	You should have received a copy of the GNU General Public License
// 	along with this program; if not, write to:
//
// 		Free Software Foundation, Inc.
// 		59 Temple Place - Suite 330
// 		Boston, MA  02111-1307, USA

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
