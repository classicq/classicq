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
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
	"github.com/classicq/classicq/internal/version"
)

// host.c -- this is the client only build, so dedicated is a constant.

const dedicated = false

// hostAbort is what longjmp(host_abort) carries in C.
type hostAbort struct{}

func Host_Abort() {
	panic(hostAbort{})
}

func Host_EndGame() {
	CL_Disconnect()

	// clear disconnect messages from loopback
	NET_ClearLoopback()
}

var host_inerror = false

// This shuts down both the client and server
func Host_Error(format string, a ...any) {
	if host_inerror {
		sys.Sys_Error("Host_Error: recursively entered")
	}
	host_inerror = true

	str := qtext.Strlcpy(qtext.Va(format, a...), 1024)

	console.Com_Printf("\n===========================\n")
	console.Com_Printf("Host_Error: %s\n", str)
	console.Com_Printf("===========================\n\n")

	CL_Disconnect()

	if !cvar.Host_initialized {
		sys.Sys_Error("Host_Error: %s", str)
	}

	host_inerror = false

	Host_Abort()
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
			if _, ok := r.(hostAbort); !ok {
				panic(r)
			}
		}
	}()

	sys.Rand()

	sys.Curtime += time

	CL_Frame(time) // will also call SV_Frame
}

func Cmd_ParseLegacyCmdLineCmds() {
	for i := 1; i < sys.Com_argc; i++ {
		if sys.Com_argv[i] == "-width" && i+1 < sys.Com_argc {
			cvar.Cvar_Set(&vid_width, sys.Com_argv[i+1])
		} else if sys.Com_argv[i] == "-height" && i+1 < sys.Com_argc {
			cvar.Cvar_Set(&vid_height, sys.Com_argv[i+1])
		} else if sys.Com_argv[i] == "-conwidth" && i+1 < sys.Com_argc {
			cvar.Cvar_Set(&vid_conwidth, sys.Com_argv[i+1])
		} else if sys.Com_argv[i] == "-conheight" && i+1 < sys.Com_argc {
			cvar.Cvar_Set(&vid_conheight, sys.Com_argv[i+1])
		} else if sys.Com_argv[i] == "-fullscreen" {
			cvar.Cvar_Set(&vid_fullscreen, "1")
		} else if sys.Com_argv[i] == "-window" {
			cvar.Cvar_Set(&vid_fullscreen, "0")
		} else if sys.Com_argv[i] == "-nosound" {
			cvar.Cvar_Set(&s_nosound, "1")
		}
	}
}

func Host_Init(argv []string) {
	sys.COM_InitArgv(argv)

	if i := sys.COM_CheckParm("-dumpfps"); i != 0 && i+1 < sys.Com_argc {
		if v := qtext.Q_atoi(sys.Com_argv[i+1]); v > 0 {
			dump.Dump_fps = v
		}
	}
	if i := sys.COM_CheckParm("-dumpseed"); i != 0 && i+1 < sys.Com_argc {
		dump.Dump_seed = qtext.Q_atoi(sys.Com_argv[i+1])
	}
	dumpfile := ""
	if i := sys.COM_CheckParm("-dump"); i != 0 && i+1 < sys.Com_argc {
		dumpfile = sys.Com_argv[i+1]
	}
	if err := dump.Dump_Init(dumpfile); err != nil {
		sys.Sys_Error("Dump_Init: can't create %s", dumpfile)
	}
	if dump.Dump_Active() {
		sys.Srand(uint32(dump.Dump_seed))
	} else {
		sys.Srand(uint32(time.Now().Unix()))
	}

	Host_InitMemory()

	qtext.ReadableChars_Init()

	cmd.Cbuf_Init()
	cmd.Cmd_Init()
	cvar.Cvar_Init()
	COM_Init()
	cmd.Cmd_AddCommand("path", fs.FS_Path_f)

	VID_CvarInit()
	S_CvarInit()
	R_CommonCvarInit()
	Image_CvarInit()
	R_CvarInit()
	Con_CvarInit()
	SCR_CvarInit()
	if !dedicated {
		CL_CvarInit()
		CL_CvarInitInput()
		CL_CvarInitPrediction()
		CL_CvarInitCam()
		CL_CvarDemoInit()
	}
	Mouse_CvarInit()
	ConfigManager_CvarInit()
	Movie_CvarInit()
	MT_CvarInit()
	Sbar_CvarInit()
	TP_CvarInit()
	Ignore_CvarInit()
	V_CvarInit()
	Log_CvarInit()
	Netchan_CvarInit()
	Stats_CvarInit()
	Draw_CvarInit()
	Key_CvarInit()
	M_CvarInit()
	FMod_CvarInit()
	FChecks_CvarInit()
	sys.Sys_CvarInit()
	SB_CvarInit()
	Ruleset_CvarInit()

	cvar.Cvarsregged = 1

	console.Con_Init()

	fs.FS_InitFilesystem()

	if !dedicated && (fs.FS_FileExists("gfx/palette.lmp") == 0 || fs.FS_FileExists("gfx/pop.lmp") == 0) {
		sys.Sys_Error("Missing id1/pak0.pak or id1/pak1.pak")
	}

	COM_CheckRegistered()

	console.Con_Suppress()

	if dedicated {
		cmd.Cbuf_AddText("exec server.cfg\n")
		cmd.Cmd_StuffCmds_f() // process command line arguments
		cmd.Cbuf_Execute()
	} else {
		cmd.Cbuf_AddText("exec default.cfg\n")
		if fs.FS_FileExists("config.cfg") != 0 {
			cmd.Cbuf_AddText("exec config.cfg\n")
		}
		if fs.FS_FileExists("autoexec.cfg") != 0 {
			cmd.Cbuf_AddText("exec autoexec.cfg\n")
		}
		cmd.Cbuf_AddText("cfg_load default.cfg\n")
		cmd.Cbuf_Execute()
		cmd.Cmd_StuffCmds_f() // process command line arguments
		cmd.Cbuf_AddText("cl_warncmd 1\n")
	}

	Cmd_ParseLegacyCmdLineCmds()

	cmd.Cbuf_Execute()

	console.Con_Unsuppress()

	if !Mouse_Init() {
		Host_Error("Unable to initialise mouse input\n")
	}

	NET_Init()
	QLib_Init()
	sys.Sys_Init()
	PM_Init()
	Mod_Init()
	SB_Init()

	CL_Init()

	if !dedicated {
		CL_SaveArgv(argv)
	}

	cvar.Host_initialized = true

	cmd.Cmd_EnableFunctionExecution()

	console.Com_Printf("Exe: %s\n", version.BuildTime())
	console.Com_Printf("\nclassicQ v%s\n\n", version.VersionString())

	if dedicated {
		// if a map wasn't specified on the command line, spawn start map
		if !com_serveractive {
			cmd.Cmd_ExecuteString("map start")
		}
		if !com_serveractive {
			Host_Error("Couldn't spawn a server")
		}
	} else {
		VID_Open()
	}
}

func init() {
	sys.Sys_OnShutdown = Host_Shutdown
}

var host_isdown = false

// FIXME: this is a callback from Sys_Quit and Sys_Error. It would be better
// to run quit through here before the final handoff to the sys code.
func Host_Shutdown() {
	if host_isdown {
		sys.Sys_Printf("recursive shutdown\n")
		return
	}
	host_isdown = true

	SB_Quit()
	QLib_Shutdown()
	CL_Shutdown()
	Mod_Shutdown()
	fs.FS_ShutdownFilesystem()
	NET_Shutdown()
	Mouse_Shutdown()
	console.Con_Shutdown()
	COM_Shutdown()
	cvar.Cvar_Shutdown()
	cmd.Cmd_Shutdown()
	cmd.Cbuf_Shutdown()
	Host_ShutdownMemory()
}

func Host_Quit() {
	Host_Shutdown()
	sys.Sys_Quit()
}
