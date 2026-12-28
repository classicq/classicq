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

package host

import (
	"time"

	"github.com/classicq/classicq/internal/browser"
	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/dump"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/hud"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/menu"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/netchan"
	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
	"github.com/classicq/classicq/internal/screen"
	"github.com/classicq/classicq/internal/sound"
	"github.com/classicq/classicq/internal/sys"
	"github.com/classicq/classicq/internal/version"
	"github.com/classicq/classicq/internal/window"
)

// cl is the one client.
var cl client.Client

// renderer draws the game and everything on top of it.
var renderer render.Renderer

// mixer is the one sound mixer.
var mixer sound.Mixer

// win is the window of the game.
var win window.Window

var mouse = input.Mouse{Motion: win.MouseMovement}

// statusBar draws the status bar and the scoreboards.
var statusBar = hud.New(&renderer, &cl)

// serverBrowser is the server browser screen.
var serverBrowser = browser.New(&renderer, &win)

// menus is the menu with all its screens.
var menus = menu.New(menuHost{}, &renderer, &win, &mixer, serverBrowser)

// scr puts the frame together and routes the keys.
var scr = screen.New(&renderer, &win, &cl, statusBar, menus, serverBrowser)

var registered = cvar.Var{Name: "registered", Default: "0"}

// Init starts the game from the command line: it registers every variable
// and command, runs the configuration files and opens the display.
func Init(args []string) {
	// first, because a fatal error shuts the client down
	cl.Setup(clientHost{}, &renderer, &win, &mixer, &mouse)
	sys.OnShutdown = shutdown
	qerr.OnError = handleError

	sys.InitArgs(args)

	if i := sys.Param("-dumpfps"); i != 0 && i+1 < len(sys.Args()) {
		if v := qtext.ParseInt(sys.Args()[i+1]); v > 0 {
			dump.FPS = v
		}
	}
	if i := sys.Param("-dumpseed"); i != 0 && i+1 < len(sys.Args()) {
		dump.Seed = qtext.ParseInt(sys.Args()[i+1])
	}
	dumpFile := ""
	if i := sys.Param("-dump"); i != 0 && i+1 < len(sys.Args()) {
		dumpFile = sys.Args()[i+1]
	}
	if err := dump.Open(dumpFile); err != nil {
		sys.Fatalf("%v", err)
	}
	if dump.Active() {
		sys.Srand(uint32(dump.Seed))
	} else {
		sys.Srand(uint32(time.Now().Unix()))
	}

	cmd.InitBuffers()
	cmd.Init()
	cvar.Init()
	registerVars()
	cmd.AddCommand("path", fs.PathCommand)

	win.Register()
	renderer.RegisterVideo()
	win.RegisterMouse()
	renderer.RegisterVsync()
	cmd.AddCommand("vid_restart", restartVideo)
	mixer.Register()
	screen.RegisterImage()
	renderer.Register()
	cmd.AddCommand("timerefresh", scr.TimeRefresh)
	screen.RegisterConsole()
	scr.Register()
	cl.Register()
	cmd.AddCommand("toggleconsole", scr.ToggleConsole)
	cl.RegisterInput()
	client.RegisterPrediction()
	cl.RegisterCamera()
	cl.RegisterDemo()
	mouse.Register()
	registerConfig()
	cl.RegisterMovie()
	cl.RegisterMatch()
	statusBar.Register()
	cl.RegisterTeamplay()
	cl.RegisterIgnore()
	cl.RegisterView()
	cl.RegisterLog()
	netchan.Register()
	cl.RegisterStats()
	render.RegisterDraw()
	screen.RegisterKeys()
	menus.Register()
	cl.RegisterFileChecks()
	cl.RegisterChecks()
	serverBrowser.Register()
	client.RegisterRuleset()

	cvar.Sealed = true

	console.Init()

	fs.Init()

	if !fs.Exists("gfx/palette.lmp") || !fs.Exists("gfx/pop.lmp") {
		sys.Fatalf("Missing id1/pak0.pak or id1/pak1.pak")
	}

	checkRegistered()

	console.Suppress()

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

	applyLegacySwitches()

	cmd.Execute()

	console.Unsuppress()

	mouse.Init()

	netchan.Init()
	model.Init(modelHost{})
	serverBrowser.Init()

	scr.InitKeys()
	cl.Init()

	client.SaveArgv(args)

	cvar.HostInitialized = true

	cmd.EnableFunctions()

	console.Printf("Exe: %s\n", version.BuildTime())
	console.Printf("\nclassicQ v%s\n\n", version.Number)

	openVideo()
}

func registerVars() {
	cvar.SetGroup(cvar.GroupNone)
	cvar.Register(&cvar.Developer)
	cvar.Register(&registered)
	cvar.Register(&client.MapName)
	cvar.ResetGroup()
}

// checkRegistered sets registered when the data of the full game is there.
func checkRegistered() {
	if fs.Exists("gfx/pop.lmp") {
		registered.Set("1")
	}
}

// applyLegacySwitches sets the variables that took over from the old
// command line switches.
func applyLegacySwitches() {
	for i := 1; i < len(sys.Args()); i++ {
		if sys.Args()[i] == "-width" && i+1 < len(sys.Args()) {
			window.VideoWidth.Set(sys.Args()[i+1])
		} else if sys.Args()[i] == "-height" && i+1 < len(sys.Args()) {
			window.VideoHeight.Set(sys.Args()[i+1])
		} else if sys.Args()[i] == "-conwidth" && i+1 < len(sys.Args()) {
			render.VideoConWidth.Set(sys.Args()[i+1])
		} else if sys.Args()[i] == "-conheight" && i+1 < len(sys.Args()) {
			render.VideoConHeight.Set(sys.Args()[i+1])
		} else if sys.Args()[i] == "-fullscreen" {
			window.VideoFullscreen.Set("1")
		} else if sys.Args()[i] == "-window" {
			window.VideoFullscreen.Set("0")
		} else if sys.Args()[i] == "-nosound" {
			sound.NoSound.Set("1")
		}
	}
}

var inError = false

// handleError is the hook of qerr: it prints the error and drops the
// connection. Before the host is up the error is fatal.
func handleError(msg string) {
	if inError {
		sys.Fatalf("host: error while another one is being handled")
	}
	inError = true

	str := qtext.Truncate(msg, 1024)

	console.Printf("\n===========================\n")
	console.Printf("Host error: %s\n", str)
	console.Printf("===========================\n\n")

	cl.Disconnect()

	if !cvar.HostInitialized {
		sys.Fatalf("%s", str)
	}

	inError = false
}

var isDown = false

// shutdown stops every part. sys calls it when the process quits and on a
// fatal error, which may come from inside it.
func shutdown() {
	if isDown {
		sys.Printf("recursive shutdown\n")
		return
	}
	isDown = true

	serverBrowser.Shutdown()
	cl.Shutdown()
	if cl.VideoInitialized {
		closeVideo()
		renderer.Shutdown()
		win.Shutdown()
	}
	model.Shutdown()
	fs.Shutdown()
	netchan.Shutdown()
	mouse.Shutdown()
	console.Shutdown()
	cvar.Shutdown()
	cmd.Shutdown()
	cmd.ShutdownBuffers()
}

// Quit shuts the game down and ends the process.
func Quit() {
	shutdown()
	sys.Quit()
}
