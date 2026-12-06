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
	"os"
	"strings"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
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
	cmd.Cmd_serverCommand = CL_CheckServerCommand
	cmd.Cmd_forward = Cmd_ForwardToServer
}

func Cmd_ForwardToServer() {
	if cls.state == ca_disconnected || cls.netqw == nil {
		console.Com_Printf("Can't \"%s\", not connected\n", qtext.Cmd_Argv(0))
		return
	}

	// lowercase command
	qtext.Cmd_argv[0] = asciiLower(qtext.Cmd_argv[0])

	var buf string
	if qtext.Cmd_Argc() > 1 {
		buf = fmt.Sprintf("%c%s %s", clc_stringcmd, qtext.Cmd_Argv(0), qtext.Cmd_Args())
	} else {
		buf = fmt.Sprintf("%c%s", clc_stringcmd, qtext.Cmd_Argv(0))
	}

	if len(buf) < 1500 {
		NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
	}
}

// don't forward the first argument
func CL_ForwardToServer_f() {
	if cls.state == ca_disconnected || cls.netqw == nil {
		console.Com_Printf("Can't \"%s\", not connected\n", qtext.Cmd_Argv(0))
		return
	}

	if qtext.Q_strcasecmp(qtext.Cmd_Argv(1), "snap") == 0 {
		SCR_RSShot_f()
		return
	}

	if cls.demoplayback {
		return // not really connected
	}

	if qtext.Cmd_Argc() > 1 {
		buf := fmt.Sprintf("%c%s", clc_stringcmd, qtext.Cmd_Args())
		if len(buf) < 1500 {
			NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
		}
	}
}

// Handles both say and say_team
func CL_Say_f() {
	qizmo := false

	if qtext.Cmd_Argc() < 2 {
		return
	}

	if cls.state == ca_disconnected || cls.netqw == nil {
		console.Com_Printf("Can't \"%s\", not connected\n", qtext.Cmd_Argv(0))
		return
	}

	// lowercase command
	qtext.Cmd_argv[0] = asciiLower(qtext.Cmd_argv[0])

	if CL_ConnectedToProxy() {
		s := strings.TrimLeft(qtext.Cmd_Argv(1), " ")
		if strings.HasPrefix(s, ".stuff") || strings.HasPrefix(s, ",stuff") || strings.Contains(s, ":stuff") {
			return
		}
		qizmo = strings.HasPrefix(s, "proxy:") || qtext.At(s, 0) == ',' || qtext.At(s, 0) == '.'
	}

	if !qizmo && cl_floodprot.Value != 0 && cl_fp_messages.Value > 0 && cl_fp_persecond.Value > 0 {
		tmp := cl.whensaidhead - int(min(cl_fp_messages.Value, 10)) + 1
		if tmp < 0 {
			tmp += 10
		}
		if cl.whensaid[tmp] != 0 && (cls.realtime-cl.whensaid[tmp]) < 1.02*float64(cl_fp_persecond.Value) {
			console.Com_Printf("Flood Protection\n")
			return
		}
	}

	s := TP_ParseMacroString(qtext.Cmd_Args())
	s = TP_ParseFunChars(s, true)

	var buf string
	if qtext.At(s, 0) != 0 && qtext.At(s, 0) < 32 {
		buf = fmt.Sprintf("%c%s \"%s\"", clc_stringcmd, qtext.Cmd_Argv(0), s)
	} else {
		buf = fmt.Sprintf("%c%s %s", clc_stringcmd, qtext.Cmd_Argv(0), s)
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
	var adr sys.Netaddr

	if qtext.Cmd_Argc() != 3 {
		console.Com_Printf("packet <destination> <contents>\n")
		return
	}

	if cmd.Cbuf_current != nil && cmd.Cbuf_current != cmd.Cbuf_svc && !Ruleset_AllowPacketCmd() {
		console.Com_Printf("Packet commands is disabled during match\n")
		return
	}

	if !NET_StringToAdr(nil, qtext.Cmd_Argv(1), &adr) {
		console.Com_Printf("Bad address\n")
		return
	}

	if adr.Type_ == sys.NA_IPV4 && adr.Ipv4.Port == 0 {
		adr.Ipv4.Port = uint16(BigShort(PORT_SERVER))
	} else if adr.Type_ == sys.NA_IPV6 && adr.Ipv6.Port == 0 {
		// C tests the ipv4 half of the union here
		adr.Ipv6.Port = uint16(BigShort(PORT_SERVER))
	}

	send := make([]byte, 4, 2048)
	send[0], send[1], send[2], send[3] = 0xFF, 0xFF, 0xFF, 0xFF

	in := qtext.Cmd_Argv(2)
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

	NET_SendPacket(NS_CLIENT, send, &adr)
}

// Send the rest of the command line over as an unconnected command.
func CL_Rcon_f() {
	var to sys.Netaddr

	message := "\xff\xff\xff\xff"
	message = qtext.Strlcat(message, "rcon ", 1024)

	if rcon_password.String != "" {
		message = qtext.Strlcat(message, rcon_password.String, 1024)
		message = qtext.Strlcat(message, " ", 1024)
	}

	for i := 1; i < qtext.Cmd_Argc(); i++ {
		message = qtext.Strlcat(message, qtext.Cmd_Argv(i), 1024)
		message = qtext.Strlcat(message, " ", 1024)
	}

	if cls.state >= ca_connected {
		to = cls.server_adr
	} else {
		if rcon_address.String == "" {
			console.Com_Printf("You must either be connected or set 'rcon_address' to issue rcon commands\n")
			return
		}
		NET_StringToAdr(nil, rcon_address.String, &to)
		if to.Type_ == sys.NA_IPV4 && to.Ipv4.Port == 0 {
			to.Ipv4.Port = uint16(BigShort(PORT_SERVER))
		} else if to.Type_ == sys.NA_IPV6 && to.Ipv6.Port == 0 {
			to.Ipv6.Port = uint16(BigShort(PORT_SERVER))
		}
	}

	NET_SendPacket(NS_CLIENT, append([]byte(message), 0), &to)
}

func CL_Download_f() {
	if cls.state == ca_disconnected || cls.netqw == nil {
		console.Com_Printf("Must be connected.\n")
		return
	}

	if qtext.Cmd_Argc() != 2 {
		console.Com_Printf("Usage: %s <datafile>\n", qtext.Cmd_Argv(0))
		return
	}

	cls.downloadname = qtext.Strlcpy(qtext.Cmd_Argv(1), qtext.MAX_OSPATH)
	for p := 0; ; {
		q := strings.IndexByte(cls.downloadname[p:], '/')
		if q < 0 {
			break
		}
		sys.Sys_IO_Create_Directory(cls.downloadname[:p+q])
		p += q + 1
	}
	cls.downloadtempname = cls.downloadname
	cls.downloadtype = dl_single

	buf := fmt.Sprintf("%cdownload %s", clc_stringcmd, qtext.Cmd_Argv(1))
	if len(buf) < 1500 {
		NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
	}
}

func CL_User_f() {
	if qtext.Cmd_Argc() != 2 {
		console.Com_Printf("Usage: %s <username / userid>\n", qtext.Cmd_Argv(0))
		return
	}

	uid := qtext.Atoi(qtext.Cmd_Argv(1))

	for i := 0; i < MAX_CLIENTS; i++ {
		if cl.players[i].name == "" {
			continue
		}
		if cl.players[i].userid == uid || cl.players[i].name == qtext.Cmd_Argv(1) {
			Info_Print(cl.players[i].userinfo)
			return
		}
	}
	console.Com_Printf("User not in server.\n")
}

func CL_Users_f() {
	c := 0
	console.Com_Printf("userid frags name\n")
	console.Com_Printf("------ ----- ----\n")
	for i := 0; i < MAX_CLIENTS; i++ {
		if cl.players[i].name != "" {
			console.Com_Printf("%6d %4d %s\n", cl.players[i].userid, cl.players[i].frags, cl.players[i].name)
			c++
		}
	}

	console.Com_Printf("%d total users\n", c)
}

func CL_Color_f() {
	var top, bottom int

	if qtext.Cmd_Argc() == 1 {
		console.Com_Printf("\"color\" is \"%s %s\"\n",
			Info_ValueForKey(cls.userinfo, "topcolor"),
			Info_ValueForKey(cls.userinfo, "bottomcolor"))
		console.Com_Printf("color <0-13> [0-13]\n")
		return
	}

	if qtext.Cmd_Argc() == 2 {
		top = qtext.Atoi(qtext.Cmd_Argv(1))
		bottom = top
	} else {
		top = qtext.Atoi(qtext.Cmd_Argv(1))
		bottom = qtext.Atoi(qtext.Cmd_Argv(2))
	}

	top &= 15
	top = min(top, 13)
	bottom &= 15
	bottom = min(bottom, 13)

	cvar.Cvar_SetValue(&topcolor, float32(top))
	cvar.Cvar_SetValue(&bottomcolor, float32(bottom))

	cl.players[cl.playernum].real_topcolor = byte(top)
	cl.players[cl.playernum].real_bottomcolor = byte(bottom)

	TP_CalculateColoursForPlayer(uint(cl.playernum))
}

// usage: fullinfo \name\unnamed\topcolor\0\bottomcolor\1, etc
func CL_FullInfo_f() {
	if qtext.Cmd_Argc() != 2 {
		console.Com_Printf("fullinfo <complete info string>\n")
		return
	}

	s := qtext.Cmd_Argv(1)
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
			console.Com_Printf("MISSING VALUE\n")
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

		if qtext.Q_strcasecmp(key, pmodel_name) == 0 || qtext.Q_strcasecmp(key, emodel_name) == 0 {
			continue
		}

		cls.userinfo = Info_SetValueForKey(cls.userinfo, key, value, MAX_INFO_STRING)
	}
}

// Allow clients to change userinfo
func CL_SetInfo_f() {
	if qtext.Cmd_Argc() == 1 {
		Info_Print(cls.userinfo)
		return
	}
	if qtext.Cmd_Argc() != 3 {
		console.Com_Printf("Usage: %s [ <key> <value> ]\n", qtext.Cmd_Argv(0))
		return
	}
	if qtext.Q_strcasecmp(qtext.Cmd_Argv(1), pmodel_name) == 0 || qtext.Cmd_Argv(1) == emodel_name {
		return
	}

	cls.userinfo = Info_SetValueForKey(cls.userinfo, qtext.Cmd_Argv(1), qtext.Cmd_Argv(2), MAX_INFO_STRING)
	if cls.state >= ca_connected {
		Cmd_ForwardToServer()
	}
}

func CL_UserInfo_f() {
	if qtext.Cmd_Argc() != 1 {
		console.Com_Printf("%s : no arguments expected\n", qtext.Cmd_Argv(0))
		return
	}
	Info_Print(cls.userinfo)
}

func CL_Quit_f() {
	if cl_confirmquit.Value != 0 {
		M_Menu_Quit_f()
	} else {
		Host_Quit()
	}
}

func CL_Serverinfo_f() {
	if cls.state >= ca_onserver {
		Info_Print(cl.serverinfo)
	} else {
		console.Com_Printf("Can't \"%s\", not connected\n", qtext.Cmd_Argv(0))
	}
}

//============================================================================

func CL_WriteConfig(name string) {
	f, err := os.Create(qtext.Va("%s/%s", cls.gamedir, name))
	if err != nil {
		console.Com_Printf("Couldn't write %s.\n", name)
		return
	}

	fmt.Fprintf(f, "// Generated by classicQ\n")
	fmt.Fprintf(f, "\n// Key bindings\n")
	Key_WriteBindings(f)
	fmt.Fprintf(f, "\n// Variables\n")
	cvar.Cvar_WriteVariables(f)
	fmt.Fprintf(f, "\n// Aliases\n")
	cmd.Cmd_WriteAliases(f)
	f.Close()
}

// Writes key bindings and archived cvars to config.cfg
func CL_WriteConfiguration() {
	if cvar.Host_initialized && cfg_legacy_write.Value != 0 {
		CL_WriteConfig("config.cfg")
	}
}

// Writes key bindings and archived cvars to a custom config file
func CL_WriteConfig_f() {
	if qtext.Cmd_Argc() != 2 {
		console.Com_Printf("Usage: %s <filename>\n", qtext.Cmd_Argv(0))
		return
	}

	name := qtext.Strlcpy(qtext.Cmd_Argv(1), qtext.MAX_OSPATH)
	name = qtext.COM_ForceExtension(name, ".cfg")
	console.Com_Printf("Writing %s\n", name)
	CL_WriteConfig(name)
}

func Skin_Skins_f() {
	if cls.state == ca_onserver && cmd.Cbuf_current != cmd.Cbuf_main { // only download when connecting
		if cls.netqw != nil {
			buf := fmt.Sprintf("%cbegin %d", clc_stringcmd, cl.servercount)
			if len(buf) < 128 {
				NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
			}
		}
	} else {
		Skin_FreeAll()
	}
}

func CL_Version_f() {
	console.Com_Printf("classicQ v%s\n", version.VersionString())
	console.Com_Printf("Exe: %s\n", version.BuildTime())
}

func CL_InitCommands() {
	// general commands
	cmd.Cmd_AddCommand("cmd", CL_ForwardToServer_f)
	cmd.Cmd_AddCommand("download", CL_Download_f)
	cmd.Cmd_AddCommand("packet", CL_Packet_f)
	cmd.Cmd_AddCommand("pause", CL_Pause_f)
	cmd.Cmd_AddCommand("quit", CL_Quit_f)
	cmd.Cmd_AddCommand("rcon", CL_Rcon_f)
	cmd.Cmd_AddCommand("say", CL_Say_f)
	cmd.Cmd_AddCommand("say_team", CL_Say_f)
	cmd.Cmd_AddCommand("serverinfo", CL_Serverinfo_f)
	cmd.Cmd_AddCommand("skins", Skin_Skins_f)
	cmd.Cmd_AddCommand("user", CL_User_f)
	cmd.Cmd_AddCommand("users", CL_Users_f)
	cmd.Cmd_AddCommand("version", CL_Version_f)
	cmd.Cmd_AddCommand("writeconfig", CL_WriteConfig_f)

	// client info setting
	cmd.Cmd_AddCommand("color", CL_Color_f)
	cmd.Cmd_AddCommand("fullinfo", CL_FullInfo_f)
	cmd.Cmd_AddCommand("setinfo", CL_SetInfo_f)
	cmd.Cmd_AddCommand("userinfo", CL_UserInfo_f)

	// forward to server commands
	cmd.Cmd_AddCommand("kill", nil)
	cmd.Cmd_AddCommand("god", nil)
	cmd.Cmd_AddCommand("give", nil)
	cmd.Cmd_AddCommand("noclip", nil)
	cmd.Cmd_AddCommand("fly", nil)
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

	S_StopAllSounds(true)
	cls.state = ca_connected // not active anymore, but not disconnected

	Ignore_PreNewMap()

	if cls.netqw != nil {
		NetQW_SetDeltaPoint(cls.netqw, -1)
	}

	console.Com_Printf("\nChanging map...\n")
}

// Sent by server when serverinfo changes
func CL_FullServerinfo_f() {
	if qtext.Cmd_Argc() != 2 {
		return
	}

	cl.serverinfo = qtext.Strlcpy(qtext.Cmd_Argv(1), MAX_SERVERINFO_STRING)

	if Info_ValueForKey(cl.serverinfo, "*cheats") != "" {
		console.Com_Printf("== Cheats are enabled ==\n")
	}

	CL_ProcessServerInfo()
}

func CL_Fov_f() {
	if qtext.Cmd_Argc() == 1 {
		console.Com_Printf("\"fov\" is \"%s\"\n", scr_fov.String)
		return
	}
	if qtext.Q_atof(qtext.Cmd_Argv(1)) == 90.0 && default_fov.Value != 0 {
		cvar.Cvar_SetValue(&scr_fov, default_fov.Value)
	} else {
		cvar.Cvar_Set(&scr_fov, qtext.Cmd_Argv(1))
	}
}

func CL_R_DrawViewModel_f() {
	if cl_filterdrawviewmodel.Value != 0 {
		return
	}
	cvar.Cvar_Command()
}

func InterceptServerRateSet() {
	if qtext.Cmd_Argc() == 2 {
		CL_UserinfoChanged("rate", qtext.Cmd_Argv(1))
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
	s := qtext.Cmd_Argv(0)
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
