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

// Command cq is the game client. SDL3 is loaded from the shared
// library next to the executable, or from CLASSICQ_SDL3_PATH.
package main

import (
	"os"
	"runtime"
	"runtime/pprof"
	"time"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/dump"
	"github.com/classicq/classicq/internal/host"
	"github.com/classicq/classicq/internal/sdl"
	"github.com/classicq/classicq/internal/sys"
)

func init() {
	// SDL must be driven from the thread that started the process.
	runtime.LockOSThread()
}

func main() {
	stderrpath := sys.CaptureStderr()

	path, err := sdl.DefaultPath()
	if err == nil {
		err = sdl.Load(path)
	}
	if err != nil {
		sys.StartupFatalf("%v\n\nclassicQ needs the SDL3 library next to the executable; CLASSICQ_SDL3_PATH points elsewhere.", err)
	}

	sdl.SetMainReady()

	if !sdl.Init(0) {
		sys.StartupFatalf("SDL_Init failed: %s", sdl.GetError())
	}

	startProfiles(os.Args)
	host.Host_Init(os.Args)

	if stderrpath != "" {
		console.Printf("stderr goes to %s\n", stderrpath)
	}

	if dump.Active() {
		host.RunDump()
		dump.Close()
		host.Host_Quit()
	}

	oldtime := sys.Seconds()
	for {
		newtime := sys.Seconds()
		host.Host_Frame(newtime - oldtime)
		oldtime = newtime
	}
}

// Developer flags. -memprofile <file> rewrites the allocation profile every
// few seconds, so the run can be killed at any point and still leave data
// behind. -cpuprofile <file> samples seconds 10 to 40 of the run, skipping
// the loading phase, and must finish before the process is killed.
func startProfiles(args []string) {
	for i, a := range args {
		if i+1 >= len(args) {
			break
		}
		path := args[i+1]
		switch a {
		case "-memprofile":
			go func() {
				for {
					time.Sleep(10 * time.Second)
					f, err := os.Create(path)
					if err != nil {
						return
					}
					pprof.Lookup("allocs").WriteTo(f, 0)
					f.Close()
				}
			}()
		case "-cpuprofile":
			go func() {
				time.Sleep(10 * time.Second)
				f, err := os.Create(path)
				if err != nil {
					return
				}
				pprof.StartCPUProfile(f)
				time.Sleep(30 * time.Second)
				pprof.StopCPUProfile()
				f.Close()
			}()
		}
	}
}
