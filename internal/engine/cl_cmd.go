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
	"fmt"
	"math/bits"
	"os"
	"strings"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/image"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/netchan"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
	"github.com/classicq/classicq/internal/version"
)

// ASCII tolower per byte, as the C loops do it in place
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

// adds the current command line as a clc_stringcmd to the client message.
// things like kill, say, etc, are commands directed to the server,
// so when they are typed in at the console, they will need to be forwarded.
func init() {
	cmd.ServerCommand = CL_CheckServerCommand
	cmd.Forward = Cmd_ForwardToServer
}

func Cmd_ForwardToServer() {
	if cls.state == ca_disconnected || cls.netqw == nil {
		console.Printf("Can't \"%s\", not connected\n", qtext.Argv(0))
		return
	}

	// lowercase command
	qtext.SetArgv(0, asciiLower(qtext.Argv(0)))

	var buf string
	if qtext.Argc() > 1 {
		buf = fmt.Sprintf("%c%s %s", protocol.ClcStringCmd, qtext.Argv(0), qtext.Args())
	} else {
		buf = fmt.Sprintf("%c%s", protocol.ClcStringCmd, qtext.Argv(0))
	}

	if len(buf) < 1500 {
		NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
	}
}

// don't forward the first argument
func CL_ForwardToServer_f() {
	if cls.state == ca_disconnected || cls.netqw == nil {
		console.Printf("Can't \"%s\", not connected\n", qtext.Argv(0))
		return
	}

	if qtext.CompareFold(qtext.Argv(1), "snap") == 0 {
		SCR_RSShot_f()
		return
	}

	if cls.demoplayback {
		return // not really connected
	}

	if qtext.Argc() > 1 {
		buf := fmt.Sprintf("%c%s", protocol.ClcStringCmd, qtext.Args())
		if len(buf) < 1500 {
			NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
		}
	}
}

var scr_allowsnap = cvar.Var{Name: "scr_allowsnap", Default: "0", OnChange: OnChange_scr_allowsnap}
var image_png_compression_level = cvar.Var{Name: "image_png_compression_level", Default: "1"}

func OnChange_scr_allowsnap(v *cvar.Var, s string) bool {
	return cls.state >= ca_connected && cmd.CurrentBuffer == cmd.ServerBuffer
}

const (
	SSHOT_FAILED       = -1
	SSHOT_FAILED_QUIET = -2 // failed but don't print an error message
	SSHOT_SUCCESS      = 0
)

func SCR_RSShot_f() {
	success := SSHOT_FAILED

	if CL_IsUploading() {
		return // already one pending
	}

	if cls.state < ca_onserver {
		return // gotta be connected
	}

	if scr_allowsnap.Float() == 0 {
		cls.netchan.Message.WriteUint8(protocol.ClcStringCmd)
		cls.netchan.Message.Print("snap\n")
		console.Printf("Refusing remote screen shot request.\n")
		return
	}

	console.Printf("Remote screenshot requested.\n")

	filename := "classicq/temp/__rsshot__"

	width, height := 400, 300
	base := make([]byte, renderer.FrameWidth*renderer.FrameHeight*3)
	pixels := make([]byte, width*height*3)

	renderer.ReadPixels(base, uint32(renderer.FrameWidth), uint32(renderer.FrameHeight))
	image.Resample(base, renderer.FrameWidth, renderer.FrameHeight, pixels, width, height, 3, false)
	if image.WritePNG(filename, int(image_png_compression_level.Float()), pixels, width, height) {
		success = SSHOT_SUCCESS
	} else {
		success = SSHOT_FAILED
	}

	if success == SSHOT_SUCCESS {
		console.Printf("Sending screenshot to server...\n")
		CL_StartUpload(filename)
	}

	os.Remove(fmt.Sprintf("%s/%s", fs.BaseDir, filename))
}

// Handles both say and say_team
func CL_Say_f() {
	qizmo := false

	if qtext.Argc() < 2 {
		return
	}

	if cls.state == ca_disconnected || cls.netqw == nil {
		console.Printf("Can't \"%s\", not connected\n", qtext.Argv(0))
		return
	}

	// lowercase command
	qtext.SetArgv(0, asciiLower(qtext.Argv(0)))

	if CL_ConnectedToProxy() {
		s := strings.TrimLeft(qtext.Argv(1), " ")
		if strings.HasPrefix(s, ".stuff") || strings.HasPrefix(s, ",stuff") || strings.Contains(s, ":stuff") {
			return
		}
		qizmo = strings.HasPrefix(s, "proxy:") || qtext.At(s, 0) == ',' || qtext.At(s, 0) == '.'
	}

	if !qizmo && cl_floodprot.Float() != 0 && cl_fp_messages.Float() > 0 && cl_fp_persecond.Float() > 0 {
		tmp := cl.whensaidhead - int(min(cl_fp_messages.Float(), 10)) + 1
		if tmp < 0 {
			tmp += 10
		}
		if cl.whensaid[tmp] != 0 && (cls.realtime-cl.whensaid[tmp]) < 1.02*float64(cl_fp_persecond.Float()) {
			console.Printf("Flood Protection\n")
			return
		}
	}

	s := TP_ParseMacroString(qtext.Args())
	s = TP_ParseFunChars(s, true)

	var buf string
	if qtext.At(s, 0) != 0 && qtext.At(s, 0) < 32 {
		buf = fmt.Sprintf("%c%s \"%s\"", protocol.ClcStringCmd, qtext.Argv(0), s)
	} else {
		buf = fmt.Sprintf("%c%s %s", protocol.ClcStringCmd, qtext.Argv(0), s)
	}
	if len(buf) < 1500 {
		NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
	}

	if !qizmo {
		cl.whensaidhead++
		if cl.whensaidhead > 9 {
			cl.whensaidhead = 0
		}
		cl.whensaid[cl.whensaidhead] = cls.realtime
	}
}

func CL_Pause_f() {
	if cls.demoplayback {
		cl.paused ^= PAUSED_DEMO
	} else {
		Cmd_ForwardToServer()
	}
}

// packet <destination> <contents>
// Contents allows \n escape character
func CL_Packet_f() {
	var adr sys.Addr

	if qtext.Argc() != 3 {
		console.Printf("packet <destination> <contents>\n")
		return
	}

	if cmd.CurrentBuffer != nil && cmd.CurrentBuffer != cmd.ServerBuffer && !Ruleset_AllowPacketCmd() {
		console.Printf("Packet commands is disabled during match\n")
		return
	}

	if !netchan.ResolveAddr(qtext.Argv(1), &adr) {
		console.Printf("Bad address\n")
		return
	}

	if adr.Type == sys.IPv4 && adr.V4.Port == 0 {
		adr.V4.Port = bits.ReverseBytes16(protocol.PortServer)
	} else if adr.Type == sys.IPv6 && adr.V6.Port == 0 {
		// C tests the ipv4 half of the union here
		adr.V6.Port = bits.ReverseBytes16(protocol.PortServer)
	}

	send := make([]byte, 4, 2048)
	send[0], send[1], send[2], send[3] = 0xFF, 0xFF, 0xFF, 0xFF

	in := qtext.Argv(2)
	i := 0
	for qtext.At(in, i) != 0 && len(send) < 2048-2 {
		if in[i] == '\\' && qtext.At(in, i+1) != 0 {
			switch in[i+1] {
			case 'n':
				send = append(send, '\n')
			case 't':
				send = append(send, '\t')
			case '\\':
				send = append(send, '\\')
			default:
				send = append(send, in[i], in[i+1])
			}
			i += 2
		} else {
			send = append(send, in[i])
			i++
		}
	}

	netchan.Send(netchan.ClientSide, send, &adr)
}

// Send the rest of the command line over as an unconnected command.
func CL_Rcon_f() {
	var to sys.Addr

	message := "\xff\xff\xff\xff"
	message = qtext.Append(message, "rcon ", 1024)

	if rcon_password.String() != "" {
		message = qtext.Append(message, rcon_password.String(), 1024)
		message = qtext.Append(message, " ", 1024)
	}

	for i := 1; i < qtext.Argc(); i++ {
		message = qtext.Append(message, qtext.Argv(i), 1024)
		message = qtext.Append(message, " ", 1024)
	}

	if cls.state >= ca_connected {
		to = cls.server_adr
	} else {
		if rcon_address.String() == "" {
			console.Printf("You must either be connected or set 'rcon_address' to issue rcon commands\n")
			return
		}
		netchan.ResolveAddr(rcon_address.String(), &to)
		if to.Type == sys.IPv4 && to.V4.Port == 0 {
			to.V4.Port = bits.ReverseBytes16(protocol.PortServer)
		} else if to.Type == sys.IPv6 && to.V6.Port == 0 {
			to.V6.Port = bits.ReverseBytes16(protocol.PortServer)
		}
	}

	netchan.Send(netchan.ClientSide, append([]byte(message), 0), &to)
}

func CL_Download_f() {
	if cls.state == ca_disconnected || cls.netqw == nil {
		console.Printf("Must be connected.\n")
		return
	}

	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <datafile>\n", qtext.Argv(0))
		return
	}

	cls.downloadname = qtext.Truncate(qtext.Argv(1), qtext.MaxOSPath)
	for p := 0; ; {
		q := strings.IndexByte(cls.downloadname[p:], '/')
		if q < 0 {
			break
		}
		sys.Mkdir(cls.downloadname[:p+q])
		p += q + 1
	}
	cls.downloadtempname = cls.downloadname
	cls.downloadtype = dl_single

	buf := fmt.Sprintf("%cdownload %s", protocol.ClcStringCmd, qtext.Argv(1))
	if len(buf) < 1500 {
		NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
	}
}

func CL_User_f() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <username / userid>\n", qtext.Argv(0))
		return
	}

	uid := qtext.Atoi(qtext.Argv(1))

	for i := 0; i < protocol.MaxClients; i++ {
		if cl.players[i].name == "" {
			continue
		}
		if cl.players[i].userid == uid || cl.players[i].name == qtext.Argv(1) {
			protocol.InfoPrint(cl.players[i].userinfo)
			return
		}
	}
	console.Printf("User not in server.\n")
}

func CL_Users_f() {
	c := 0
	console.Printf("userid frags name\n")
	console.Printf("------ ----- ----\n")
	for i := 0; i < protocol.MaxClients; i++ {
		if cl.players[i].name != "" {
			console.Printf("%6d %4d %s\n", cl.players[i].userid, cl.players[i].frags, cl.players[i].name)
			c++
		}
	}

	console.Printf("%d total users\n", c)
}

func CL_Color_f() {
	var top, bottom int

	if qtext.Argc() == 1 {
		console.Printf("\"color\" is \"%s %s\"\n",
			protocol.InfoValue(cls.userinfo, "topcolor"),
			protocol.InfoValue(cls.userinfo, "bottomcolor"))
		console.Printf("color <0-13> [0-13]\n")
		return
	}

	if qtext.Argc() == 2 {
		top = qtext.Atoi(qtext.Argv(1))
		bottom = top
	} else {
		top = qtext.Atoi(qtext.Argv(1))
		bottom = qtext.Atoi(qtext.Argv(2))
	}

	top &= 15
	top = min(top, 13)
	bottom &= 15
	bottom = min(bottom, 13)

	topcolor.SetFloat(float32(top))
	bottomcolor.SetFloat(float32(bottom))

	cl.players[cl.playernum].real_topcolor = byte(top)
	cl.players[cl.playernum].real_bottomcolor = byte(bottom)

	TP_CalculateColoursForPlayer(uint(cl.playernum))
}

// usage: fullinfo \name\unnamed\topcolor\0\bottomcolor\1, etc
func CL_FullInfo_f() {
	if qtext.Argc() != 2 {
		console.Printf("fullinfo <complete info string>\n")
		return
	}

	s := qtext.Argv(1)
	i := 0
	if qtext.At(s, i) == '\\' {
		i++
	}
	for qtext.At(s, i) != 0 {
		start := i
		for qtext.At(s, i) != 0 && s[i] != '\\' {
			i++
		}
		key := s[start:i]

		if qtext.At(s, i) == 0 {
			console.Printf("MISSING VALUE\n")
			return
		}

		i++
		start = i
		for qtext.At(s, i) != 0 && s[i] != '\\' {
			i++
		}
		value := s[start:i]

		if qtext.At(s, i) != 0 {
			i++
		}

		if qtext.CompareFold(key, pmodel_name) == 0 || qtext.CompareFold(key, emodel_name) == 0 {
			continue
		}

		cls.userinfo = protocol.InfoSet(cls.userinfo, key, value, protocol.MaxInfoString)
	}
}

// Allow clients to change userinfo
func CL_SetInfo_f() {
	if qtext.Argc() == 1 {
		protocol.InfoPrint(cls.userinfo)
		return
	}
	if qtext.Argc() != 3 {
		console.Printf("Usage: %s [ <key> <value> ]\n", qtext.Argv(0))
		return
	}
	if qtext.CompareFold(qtext.Argv(1), pmodel_name) == 0 || qtext.Argv(1) == emodel_name {
		return
	}

	cls.userinfo = protocol.InfoSet(cls.userinfo, qtext.Argv(1), qtext.Argv(2), protocol.MaxInfoString)
	if cls.state >= ca_connected {
		Cmd_ForwardToServer()
	}
}

func CL_UserInfo_f() {
	if qtext.Argc() != 1 {
		console.Printf("%s : no arguments expected\n", qtext.Argv(0))
		return
	}
	protocol.InfoPrint(cls.userinfo)
}

func CL_Quit_f() {
	if cl_confirmquit.Float() != 0 {
		M_Menu_Quit_f()
	} else {
		Host_Quit()
	}
}

func CL_Serverinfo_f() {
	if cls.state >= ca_onserver {
		protocol.InfoPrint(cl.serverinfo)
	} else {
		console.Printf("Can't \"%s\", not connected\n", qtext.Argv(0))
	}
}

//============================================================================

func CL_WriteConfig(name string) {
	f, err := os.Create(fmt.Sprintf("%s/%s", cls.gamedir, name))
	if err != nil {
		console.Printf("Couldn't write %s.\n", name)
		return
	}

	fmt.Fprintf(f, "// Generated by classicQ\n")
	fmt.Fprintf(f, "\n// Key bindings\n")
	input.WriteBindings(f)
	fmt.Fprintf(f, "\n// Variables\n")
	cvar.WriteArchive(f)
	fmt.Fprintf(f, "\n// Aliases\n")
	cmd.WriteAliases(f)
	f.Close()
}

// Writes key bindings and archived cvars to config.cfg
func CL_WriteConfiguration() {
	if cvar.HostInitialized && cfg_legacy_write.Float() != 0 {
		CL_WriteConfig("config.cfg")
	}
}

// Writes key bindings and archived cvars to a custom config file
func CL_WriteConfig_f() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <filename>\n", qtext.Argv(0))
		return
	}

	name := qtext.Truncate(qtext.Argv(1), qtext.MaxOSPath)
	name = qtext.ForceExt(name, ".cfg")
	console.Printf("Writing %s\n", name)
	CL_WriteConfig(name)
}

func Skin_Skins_f() {
	if cls.state == ca_onserver && cmd.CurrentBuffer != cmd.MainBuffer { // only download when connecting
		if cls.netqw != nil {
			buf := fmt.Sprintf("%cbegin %d", protocol.ClcStringCmd, cl.servercount)
			if len(buf) < 128 {
				NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
			}
		}
	} else {
		renderer.FreeSkins()
	}
}

func CL_Version_f() {
	console.Printf("classicQ v%s\n", version.Number)
	console.Printf("Exe: %s\n", version.BuildTime())
}

func CL_InitCommands() {
	// general commands
	cmd.AddCommand("cmd", CL_ForwardToServer_f)
	cmd.AddCommand("download", CL_Download_f)
	cmd.AddCommand("packet", CL_Packet_f)
	cmd.AddCommand("pause", CL_Pause_f)
	cmd.AddCommand("quit", CL_Quit_f)
	cmd.AddCommand("rcon", CL_Rcon_f)
	cmd.AddCommand("say", CL_Say_f)
	cmd.AddCommand("say_team", CL_Say_f)
	cmd.AddCommand("serverinfo", CL_Serverinfo_f)
	cmd.AddCommand("skins", Skin_Skins_f)
	cmd.AddCommand("user", CL_User_f)
	cmd.AddCommand("users", CL_Users_f)
	cmd.AddCommand("version", CL_Version_f)
	cmd.AddCommand("writeconfig", CL_WriteConfig_f)

	// client info setting
	cmd.AddCommand("color", CL_Color_f)
	cmd.AddCommand("fullinfo", CL_FullInfo_f)
	cmd.AddCommand("setinfo", CL_SetInfo_f)
	cmd.AddCommand("userinfo", CL_UserInfo_f)

	// forward to server commands
	cmd.AddCommand("kill", nil)
	cmd.AddCommand("god", nil)
	cmd.AddCommand("give", nil)
	cmd.AddCommand("noclip", nil)
	cmd.AddCommand("fly", nil)
}

/*
==============================================================================
SERVER COMMANDS

Server commands are commands stuffed by server into client's cbuf
We use a separate command buffer for them -- there are several
reasons for that:
1. So that partially stuffed commands are always executed properly
2. Not to let players cheat in TF (v_cshift etc don't work in console)
3. To hide some commands the user doesn't need to know about, like
changing, fullserverinfo, nextul, stopul
==============================================================================
*/

// Just sent as a hint to the client that they should drop to full console
func CL_Changing_f() {
	cl.intermission = 0

	if cls.download != nil { // don't change when downloading
		return
	}

	snd.StopAll()
	cls.state = ca_connected // not active anymore, but not disconnected

	Ignore_PreNewMap()

	if cls.netqw != nil {
		NetQW_SetDeltaPoint(cls.netqw, -1)
	}

	console.Printf("\nChanging map...\n")
}

// Sent by server when serverinfo changes
func CL_FullServerinfo_f() {
	if qtext.Argc() != 2 {
		return
	}

	cl.serverinfo = qtext.Truncate(qtext.Argv(1), protocol.MaxServerInfoString)

	if protocol.InfoValue(cl.serverinfo, "*cheats") != "" {
		console.Printf("== Cheats are enabled ==\n")
	}

	CL_ProcessServerInfo()
}

func CL_Fov_f() {
	if qtext.Argc() == 1 {
		console.Printf("\"fov\" is \"%s\"\n", scr_fov.String())
		return
	}
	if qtext.ParseFloat(qtext.Argv(1)) == 90.0 && default_fov.Float() != 0 {
		scr_fov.SetFloat(default_fov.Float())
	} else {
		scr_fov.Set(qtext.Argv(1))
	}
}

func CL_R_DrawViewModel_f() {
	if cl_filterdrawviewmodel.Float() != 0 {
		return
	}
	cvar.Command()
}

func InterceptServerRateSet() {
	if qtext.Argc() == 2 {
		CL_UserinfoChanged("rate", qtext.Argv(1))
	}
}

type svcmd_t struct {
	name     string
	function func()
}

var svcmds = []svcmd_t{
	{"changing", CL_Changing_f},
	{"fullserverinfo", CL_FullServerinfo_f},
	{"nextul", CL_NextUpload},
	{"stopul", CL_StopUpload},
	{"fov", CL_Fov_f},
	{"r_drawviewmodel", CL_R_DrawViewModel_f},
	{"rate", InterceptServerRateSet},
}

// Called by Cmd_ExecuteString if cbuf_current == cbuf_svc
func CL_CheckServerCommand() bool {
	s := qtext.Argv(0)
	for i := range svcmds {
		cmd := &svcmds[i]
		if s == cmd.name {
			if cmd.function != nil {
				cmd.function()
			}
			return true
		}
	}
	return false
}
