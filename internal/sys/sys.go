// Copyright (C) 2026 classicQ contributors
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
// See the GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program; if not, write to the Free Software
// Foundation, Inc., 59 Temple Place - Suite 330, Boston, MA  02111-1307, USA.

package sys

import (
	crand "crypto/rand"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/classicq/classicq/internal/sdl"
)

// CurTime is the host clock: the host advances it every frame, the
// subsystems time their work against it.
var CurTime float64

// Printf writes to standard output.
func Printf(format string, a ...any) {
	fmt.Fprintf(os.Stdout, format, a...)
}

// OnShutdown runs before the process exits through Fatalf or
// Quit; the host sets it to its shutdown.
var OnShutdown func()

var inError bool

// Fatalf reports an error the client cannot survive, shuts down and exits.
func Fatalf(format string, a ...any) {
	text := fmt.Sprintf(format, a...)
	fmt.Fprintf(os.Stderr, "FATAL: %s\n", text)
	if !inError {
		inError = true
		if OnShutdown != nil {
			OnShutdown()
		}
		if sdl.ShowSimpleMessageBox != nil {
			sdl.ShowSimpleMessageBox(sdl.MESSAGEBOX_ERROR, "classicQ fatal error", text, nil)
		}
	}
	os.Exit(1)
}

// StartupFatalf reports a failure before SDL is up. A GUI process has
// no console, so Windows gets a native message box instead.
func StartupFatalf(format string, a ...any) {
	text := fmt.Sprintf(format, a...)
	fmt.Fprintf(os.Stderr, "FATAL: %s\n", text)
	messageBox("classicQ", text)
	os.Exit(1)
}

// Quit shuts down and exits.
func Quit() {
	if OnShutdown != nil {
		OnShutdown()
	}
	os.Exit(0)
}

// Sleep sleeps for about d; on Windows only for whole milliseconds of it.
func Sleep(d time.Duration) {
	// C rounds up to whole milliseconds for Sleep(). Rounding down instead
	// keeps the measured sleep granularity at zero: time.Sleep on Windows
	// is too uneven for the granularity probe, and this way the limiter
	// never sleeps past its deadline and spins the sub-millisecond rest.
	if runtime.GOOS == "windows" {
		time.Sleep(d.Truncate(time.Millisecond))
		return
	}
	time.Sleep(d)
}

// RandomBytes fills target from the system random source.
func RandomBytes(target []byte) {
	crand.Read(target)
}

// userSubdir is the place of the user data under the home directory, on
// Windows under the application data.
func userSubdir() string {
	switch runtime.GOOS {
	case "windows":
		return `\classicQ`
	case "darwin":
		return "/Library/Application Support/classicQ"
	}
	return "/.classicq"
}

// ExeDir returns the directory holding the executable, on macOS the one
// holding the application bundle; "" when it cannot be found.
func ExeDir() string {
	path, err := os.Executable()
	if err != nil {
		return ""
	}
	sep := byte('/')
	if runtime.GOOS == "windows" {
		sep = '\\'
	}
	p := strings.LastIndexByte(path, sep)
	if p < 0 {
		return ""
	}
	path = path[:p]
	if runtime.GOOS == "darwin" {
		const bundleSuffix = "/Contents/MacOS"
		if len(path) > len(bundleSuffix) && strings.HasSuffix(path, bundleSuffix) {
			path = path[:len(path)-len(bundleSuffix)]
			if slash := strings.LastIndexByte(path, '/'); slash >= 0 {
				path = path[:slash]
			}
		}
	}
	return path
}

// UserDir returns the per-user data directory. CLASSICQ_USERDATA
// overrides it.
func UserDir() string {
	if env := os.Getenv("CLASSICQ_USERDATA"); env != "" {
		return env
	}
	if runtime.GOOS == "windows" {
		base, err := os.UserConfigDir()
		if err != nil {
			return ""
		}
		return base + userSubdir()
	}
	home := os.Getenv("HOME")
	if home == "" {
		return ""
	}
	return home + userSubdir()
}

// LegacyDir returns the working directory, where older installs kept
// their data.
func LegacyDir() string {
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}
	return wd
}
