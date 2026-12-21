// Copyright (C) 1996-1997 Id Software, Inc.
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

package engine

import (
	"time"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/dump"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/netchan"
	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
	"github.com/classicq/classicq/internal/sound"
	"github.com/classicq/classicq/internal/sys"
	"github.com/classicq/classicq/internal/version"
)

// host.c -- this is the client only build, so dedicated is a constant.

const dedicated = false

// client is the one client.
var client Client

// renderer draws the game and everything on top of it.
var renderer render.Renderer

// snd is the one sound mixer.
var snd sound.Mixer

var mouse = input.Mouse{Motion: renderer.MouseMovement}

var host_inerror = false

// This shuts down both the client and server
func hostError(msg string) {
	if host_inerror {
		sys.Fatalf("Host_Error: recursively entered")
	}
	host_inerror = true

	str := qtext.Truncate(msg, 1024)

	console.Printf("\n===========================\n")
	console.Printf("Host_Error: %s\n", str)
	console.Printf("===========================\n\n")

	client.CL_Disconnect()

	if !cvar.HostInitialized {
		sys.Fatalf("Host_Error: %s", str)
	}

	host_inerror = false
}

// The hunk and zone are the Go heap; nothing to set up.
func Host_InitMemory() {
}

func Host_ShutdownMemory() {
}

func Host_Frame(time float64) {
	defer func() {
		// something bad happened, or the server disconnected
		if r := recover(); r != nil {
			if _, ok := r.(qerr.Abort); !ok {
				panic(r)
			}
		}
	}()

	sys.Rand()

	sys.CurTime += time

	if !client.CL_BeginFrame(time) {
		return
	}

	focuschanged := renderer.FocusChanged()

	M_PerFramePreRender()

	var key input.Key
	var down bool
	for renderer.KeyEvent(&key, &down) {
		Key_Event(key, down)
	}

	if focuschanged {
		Key_ClearStates()
	}

	client.CL_Update()

	// update video
	SCR_UpdateScreen()

	client.CL_EndFrame()
}

func Cmd_ParseLegacyCmdLineCmds() {
	for i := 1; i < len(sys.Args()); i++ {
		if sys.Args()[i] == "-width" && i+1 < len(sys.Args()) {
			render.VideoWidth.Set(sys.Args()[i+1])
		} else if sys.Args()[i] == "-height" && i+1 < len(sys.Args()) {
			render.VideoHeight.Set(sys.Args()[i+1])
		} else if sys.Args()[i] == "-conwidth" && i+1 < len(sys.Args()) {
			render.VideoConWidth.Set(sys.Args()[i+1])
		} else if sys.Args()[i] == "-conheight" && i+1 < len(sys.Args()) {
			render.VideoConHeight.Set(sys.Args()[i+1])
		} else if sys.Args()[i] == "-fullscreen" {
			render.VideoFullscreen.Set("1")
		} else if sys.Args()[i] == "-window" {
			render.VideoFullscreen.Set("0")
		} else if sys.Args()[i] == "-nosound" {
			sound.NoSound.Set("1")
		}
	}
}

func Host_Init(argv []string) {
	// first, because a fatal error shuts the client down
	client.Setup(engineHost{}, &renderer, &snd, &mouse)

	sys.InitArgs(argv)

	if i := sys.Param("-dumpfps"); i != 0 && i+1 < len(sys.Args()) {
		if v := qtext.ParseInt(sys.Args()[i+1]); v > 0 {
			dump.FPS = v
		}
	}
	if i := sys.Param("-dumpseed"); i != 0 && i+1 < len(sys.Args()) {
		dump.Seed = qtext.ParseInt(sys.Args()[i+1])
	}
	dumpfile := ""
	if i := sys.Param("-dump"); i != 0 && i+1 < len(sys.Args()) {
		dumpfile = sys.Args()[i+1]
	}
	if err := dump.Open(dumpfile); err != nil {
		sys.Fatalf("Dump_Init: can't create %s", dumpfile)
	}
	if dump.Active() {
		sys.Srand(uint32(dump.Seed))
	} else {
		sys.Srand(uint32(time.Now().Unix()))
	}

	Host_InitMemory()

	cmd.InitBuffers()
	cmd.Init()
	cvar.Init()
	COM_Init()
	cmd.AddCommand("path", fs.PathCommand)

	renderer.RegisterVideo()
	cmd.AddCommand("vid_restart", Host_VideoRestart)
	snd.Register()
	Image_CvarInit()
	renderer.Register()
	cmd.AddCommand("timerefresh", SCR_TimeRefresh_f)
	Con_CvarInit()
	SCR_CvarInit()
	if !dedicated {
		client.CL_CvarInit()
		cmd.AddCommand("toggleconsole", ToggleConsole_f)
		client.CL_CvarInitInput()
		CL_CvarInitPrediction()
		client.CL_CvarInitCam()
		client.CL_CvarDemoInit()
	}
	mouse.Register()
	ConfigManager_CvarInit()
	client.Movie_CvarInit()
	client.MT_CvarInit()
	Sbar_CvarInit()
	client.TP_CvarInit()
	client.Ignore_CvarInit()
	client.V_CvarInit()
	client.Log_CvarInit()
	netchan.RegisterVars()
	client.Stats_CvarInit()
	render.RegisterDraw()
	Key_CvarInit()
	M_CvarInit()
	client.FMod_CvarInit()
	client.FChecks_CvarInit()
	SB_CvarInit()
	Ruleset_CvarInit()

	cvar.Sealed = true

	console.Init()

	fs.Init()

	if !dedicated && (!fs.Exists("gfx/palette.lmp") || !fs.Exists("gfx/pop.lmp")) {
		sys.Fatalf("Missing id1/pak0.pak or id1/pak1.pak")
	}

	COM_CheckRegistered()

	console.Suppress()

	if dedicated {
		cmd.AddText("exec server.cfg\n")
		cmd.StuffCommandLine() // process command line arguments
		cmd.Execute()
	} else {
		cmd.AddText("exec default.cfg\n")
		if fs.Exists("config.cfg") {
			cmd.AddText("exec config.cfg\n")
		}
		if fs.Exists("autoexec.cfg") {
			cmd.AddText("exec autoexec.cfg\n")
		}
		cmd.AddText("cfg_load default.cfg\n")
		cmd.Execute()
		cmd.StuffCommandLine() // process command line arguments
		cmd.AddText("cl_warncmd 1\n")
	}

	Cmd_ParseLegacyCmdLineCmds()

	cmd.Execute()

	console.Unsuppress()

	mouse.Init()

	netchan.Init()
	client.QLib_Init()
	model.Init(modelHost{})
	SB_Init()

	Key_Init()
	client.CL_Init()
	M_Init()

	if !dedicated {
		CL_SaveArgv(argv)
	}

	cvar.HostInitialized = true

	cmd.EnableFunctions()

	console.Printf("Exe: %s\n", version.BuildTime())
	console.Printf("\nclassicQ v%s\n\n", version.Number)

	if dedicated {
		// if a map wasn't specified on the command line, spawn start map
		if !client.com_serveractive {
			cmd.ExecuteString("map start")
		}
		if !client.com_serveractive {
			qerr.Errorf("Couldn't spawn a server")
		}
	} else {
		Host_VideoOpen()
	}
}

func init() {
	sys.OnShutdown = Host_Shutdown
	qerr.OnError = hostError
}

var host_isdown = false

// FIXME: this is a callback from sys.Quit and sys.Fatalf. It would be better
// to run quit through here before the final handoff to the sys code.
func Host_Shutdown() {
	if host_isdown {
		sys.Printf("recursive shutdown\n")
		return
	}
	host_isdown = true

	SB_Quit()
	client.QLib_Shutdown()
	M_Shutdown()
	client.CL_Shutdown()
	if client.cl_vidinitialised {
		Host_VideoClose()
		renderer.Shutdown()
	}
	model.Shutdown()
	fs.Shutdown()
	netchan.Shutdown()
	mouse.Shutdown()
	console.Shutdown()
	COM_Shutdown()
	cvar.Shutdown()
	cmd.Shutdown()
	cmd.ShutdownBuffers()
	Host_ShutdownMemory()
}

func Host_Quit() {
	Host_Shutdown()
	sys.Quit()
}
