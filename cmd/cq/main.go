// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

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
	stderrPath := sys.CaptureStderr()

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
	host.Init(os.Args)

	if stderrPath != "" {
		console.Printf("stderr goes to %s\n", stderrPath)
	}

	if dump.Active() {
		host.RunDump()
		dump.Close()
		host.Quit()
	}

	last := sys.Seconds()
	for {
		now := sys.Seconds()
		host.Frame(now - last)
		last = now
	}
}

// startProfiles handles the developer flags. -memprofile <file> rewrites
// the allocation profile every few seconds. -cpuprofile <file> samples
// seconds 10 to 40 of the run and must finish before the process is killed.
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
