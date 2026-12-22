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
func (c *Client) Cmd_ForwardToServer() {
	if c.Cls.State == Ca_disconnected || c.Cls.Netqw == nil {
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
		NetQW_AppendReliableBuffer(c.Cls.Netqw, append([]byte(buf), 0))
	}
}

// don't forward the first argument
func (c *Client) CL_ForwardToServer_f() {
	if c.Cls.State == Ca_disconnected || c.Cls.Netqw == nil {
		console.Printf("Can't \"%s\", not connected\n", qtext.Argv(0))
		return
	}

	if qtext.CompareFold(qtext.Argv(1), "snap") == 0 {
		c.SCR_RSShot_f()
		return
	}

	if c.Cls.Demoplayback {
		return // not really connected
	}

	if qtext.Argc() > 1 {
		buf := fmt.Sprintf("%c%s", protocol.ClcStringCmd, qtext.Args())
		if len(buf) < 1500 {
			NetQW_AppendReliableBuffer(c.Cls.Netqw, append([]byte(buf), 0))
		}
	}
}

var Scr_allowsnap = cvar.Var{Name: "scr_allowsnap", Default: "0"}
var Image_png_compression_level = cvar.Var{Name: "image_png_compression_level", Default: "1"}

func (c *Client) OnChange_scr_allowsnap(v *cvar.Var, s string) bool {
	return c.Cls.State >= Ca_connected && cmd.CurrentBuffer == cmd.ServerBuffer
}

const (
	SSHOT_FAILED       = -1
	SSHOT_FAILED_QUIET = -2 // failed but don't print an error message
	SSHOT_SUCCESS      = 0
)

func (c *Client) SCR_RSShot_f() {
	success := SSHOT_FAILED

	if c.CL_IsUploading() {
		return // already one pending
	}

	if c.Cls.State < ca_onserver {
		return // gotta be connected
	}

	if Scr_allowsnap.Float() == 0 {
		NetQW_AppendReliableBuffer(c.Cls.Netqw, []byte{protocol.ClcStringCmd, 's', 'n', 'a', 'p', '\n', 0})
		console.Printf("Refusing remote screen shot request.\n")
		return
	}

	console.Printf("Remote screenshot requested.\n")

	filename := "classicq/temp/__rsshot__"

	width, height := 400, 300
	base := make([]byte, c.renderer.FrameWidth*c.renderer.FrameHeight*3)
	pixels := make([]byte, width*height*3)

	c.renderer.ReadPixels(base, uint32(c.renderer.FrameWidth), uint32(c.renderer.FrameHeight))
	image.Resample(base, c.renderer.FrameWidth, c.renderer.FrameHeight, pixels, width, height, 3, false)
	if image.WritePNG(filename, int(Image_png_compression_level.Float()), pixels, width, height) {
		success = SSHOT_SUCCESS
	} else {
		success = SSHOT_FAILED
	}

	if success == SSHOT_SUCCESS {
		console.Printf("Sending screenshot to server...\n")
		c.CL_StartUpload(filename)
	}

	os.Remove(fmt.Sprintf("%s/%s", fs.BaseDir, filename))
}

// Handles both say and say_team
func (c *Client) CL_Say_f() {
	qizmo := false

	if qtext.Argc() < 2 {
		return
	}

	if c.Cls.State == Ca_disconnected || c.Cls.Netqw == nil {
		console.Printf("Can't \"%s\", not connected\n", qtext.Argv(0))
		return
	}

	// lowercase command
	qtext.SetArgv(0, asciiLower(qtext.Argv(0)))

	if c.CL_ConnectedToProxy() {
		s := strings.TrimLeft(qtext.Argv(1), " ")
		if strings.HasPrefix(s, ".stuff") || strings.HasPrefix(s, ",stuff") || strings.Contains(s, ":stuff") {
			return
		}
		qizmo = strings.HasPrefix(s, "proxy:") || qtext.At(s, 0) == ',' || qtext.At(s, 0) == '.'
	}

	if !qizmo && cl_floodprot.Float() != 0 && cl_fp_messages.Float() > 0 && cl_fp_persecond.Float() > 0 {
		tmp := c.Cl.whensaidhead - int(min(cl_fp_messages.Float(), 10)) + 1
		if tmp < 0 {
			tmp += 10
		}
		if c.Cl.whensaid[tmp] != 0 && (c.Cls.Realtime-c.Cl.whensaid[tmp]) < 1.02*float64(cl_fp_persecond.Float()) {
			console.Printf("Flood Protection\n")
			return
		}
	}

	s := c.TP_ParseMacroString(qtext.Args())
	s = TP_ParseFunChars(s, true)

	var buf string
	if qtext.At(s, 0) != 0 && qtext.At(s, 0) < 32 {
		buf = fmt.Sprintf("%c%s \"%s\"", protocol.ClcStringCmd, qtext.Argv(0), s)
	} else {
		buf = fmt.Sprintf("%c%s %s", protocol.ClcStringCmd, qtext.Argv(0), s)
	}
	if len(buf) < 1500 {
		NetQW_AppendReliableBuffer(c.Cls.Netqw, append([]byte(buf), 0))
	}

	if !qizmo {
		c.Cl.whensaidhead++
		if c.Cl.whensaidhead > 9 {
			c.Cl.whensaidhead = 0
		}
		c.Cl.whensaid[c.Cl.whensaidhead] = c.Cls.Realtime
	}
}

func (c *Client) CL_Pause_f() {
	if c.Cls.Demoplayback {
		c.Cl.Paused ^= PAUSED_DEMO
	} else {
		c.Cmd_ForwardToServer()
	}
}

// packet <destination> <contents>
// Contents allows \n escape character
func (c *Client) CL_Packet_f() {
	var adr sys.Addr

	if qtext.Argc() != 3 {
		console.Printf("packet <destination> <contents>\n")
		return
	}

	if cmd.CurrentBuffer != nil && cmd.CurrentBuffer != cmd.ServerBuffer && !c.Ruleset_AllowPacketCmd() {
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
func (c *Client) CL_Rcon_f() {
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

	if c.Cls.State >= Ca_connected {
		to = c.Cls.server_adr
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

func (c *Client) CL_Download_f() {
	if c.Cls.State == Ca_disconnected || c.Cls.Netqw == nil {
		console.Printf("Must be connected.\n")
		return
	}

	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <datafile>\n", qtext.Argv(0))
		return
	}

	c.Cls.Downloadname = qtext.Truncate(qtext.Argv(1), qtext.MaxOSPath)
	for p := 0; ; {
		q := strings.IndexByte(c.Cls.Downloadname[p:], '/')
		if q < 0 {
			break
		}
		sys.Mkdir(c.Cls.Downloadname[:p+q])
		p += q + 1
	}
	c.Cls.downloadtempname = c.Cls.Downloadname
	c.Cls.downloadtype = dl_single

	buf := fmt.Sprintf("%cdownload %s", protocol.ClcStringCmd, qtext.Argv(1))
	if len(buf) < 1500 {
		NetQW_AppendReliableBuffer(c.Cls.Netqw, append([]byte(buf), 0))
	}
}

func (c *Client) CL_User_f() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <username / userid>\n", qtext.Argv(0))
		return
	}

	uid := qtext.Atoi(qtext.Argv(1))

	for i := 0; i < protocol.MaxClients; i++ {
		if c.Cl.Players[i].Name == "" {
			continue
		}
		if c.Cl.Players[i].userid == uid || c.Cl.Players[i].Name == qtext.Argv(1) {
			protocol.InfoPrint(c.Cl.Players[i].userinfo)
			return
		}
	}
	console.Printf("User not in server.\n")
}

func (c *Client) CL_Users_f() {
	count := 0
	console.Printf("userid frags name\n")
	console.Printf("------ ----- ----\n")
	for i := 0; i < protocol.MaxClients; i++ {
		if c.Cl.Players[i].Name != "" {
			console.Printf("%6d %4d %s\n", c.Cl.Players[i].userid, c.Cl.Players[i].Frags, c.Cl.Players[i].Name)
			count++
		}
	}

	console.Printf("%d total users\n", count)
}

func (c *Client) CL_Color_f() {
	var top, bottom int

	if qtext.Argc() == 1 {
		console.Printf("\"color\" is \"%s %s\"\n",
			protocol.InfoValue(c.Cls.Userinfo, "topcolor"),
			protocol.InfoValue(c.Cls.Userinfo, "bottomcolor"))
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

	Topcolor.SetFloat(float32(top))
	Bottomcolor.SetFloat(float32(bottom))

	c.Cl.Players[c.Cl.Playernum].Real_topcolor = byte(top)
	c.Cl.Players[c.Cl.Playernum].Real_bottomcolor = byte(bottom)

	c.TP_CalculateColoursForPlayer(uint(c.Cl.Playernum))
}

// usage: fullinfo \name\unnamed\topcolor\0\bottomcolor\1, etc
func (c *Client) CL_FullInfo_f() {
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

		c.Cls.Userinfo = protocol.InfoSet(c.Cls.Userinfo, key, value, protocol.MaxInfoString)
	}
}

// Allow clients to change userinfo
func (c *Client) CL_SetInfo_f() {
	if qtext.Argc() == 1 {
		protocol.InfoPrint(c.Cls.Userinfo)
		return
	}
	if qtext.Argc() != 3 {
		console.Printf("Usage: %s [ <key> <value> ]\n", qtext.Argv(0))
		return
	}
	if qtext.CompareFold(qtext.Argv(1), pmodel_name) == 0 || qtext.Argv(1) == emodel_name {
		return
	}

	c.Cls.Userinfo = protocol.InfoSet(c.Cls.Userinfo, qtext.Argv(1), qtext.Argv(2), protocol.MaxInfoString)
	if c.Cls.State >= Ca_connected {
		c.Cmd_ForwardToServer()
	}
}

func (c *Client) CL_UserInfo_f() {
	if qtext.Argc() != 1 {
		console.Printf("%s : no arguments expected\n", qtext.Argv(0))
		return
	}
	protocol.InfoPrint(c.Cls.Userinfo)
}

func (c *Client) CL_Quit_f() {
	c.host.Quit()
}

func (c *Client) CL_Serverinfo_f() {
	if c.Cls.State >= ca_onserver {
		protocol.InfoPrint(c.Cl.Serverinfo)
	} else {
		console.Printf("Can't \"%s\", not connected\n", qtext.Argv(0))
	}
}

//============================================================================

func (c *Client) CL_WriteConfig(name string) {
	f, err := os.Create(fmt.Sprintf("%s/%s", c.Cls.gamedir, name))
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
func (c *Client) CL_WriteConfiguration() {
	if cvar.HostInitialized && Cfg_legacy_write.Float() != 0 {
		c.CL_WriteConfig("config.cfg")
	}
}

// Writes key bindings and archived cvars to a custom config file
func (c *Client) CL_WriteConfig_f() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <filename>\n", qtext.Argv(0))
		return
	}

	name := qtext.Truncate(qtext.Argv(1), qtext.MaxOSPath)
	name = qtext.ForceExt(name, ".cfg")
	console.Printf("Writing %s\n", name)
	c.CL_WriteConfig(name)
}

func (c *Client) Skin_Skins_f() {
	if c.Cls.State == ca_onserver && cmd.CurrentBuffer != cmd.MainBuffer { // only download when connecting
		if c.Cls.Netqw != nil {
			buf := fmt.Sprintf("%cbegin %d", protocol.ClcStringCmd, c.Cl.servercount)
			if len(buf) < 128 {
				NetQW_AppendReliableBuffer(c.Cls.Netqw, append([]byte(buf), 0))
			}
		}
	} else {
		c.renderer.FreeSkins()
	}
}

func CL_Version_f() {
	console.Printf("classicQ v%s\n", version.Number)
	console.Printf("Exe: %s\n", version.BuildTime())
}

func (c *Client) CL_InitCommands() {
	// general commands
	cmd.AddCommand("cmd", c.CL_ForwardToServer_f)
	cmd.AddCommand("download", c.CL_Download_f)
	cmd.AddCommand("packet", c.CL_Packet_f)
	cmd.AddCommand("pause", c.CL_Pause_f)
	cmd.AddCommand("quit", c.CL_Quit_f)
	cmd.AddCommand("rcon", c.CL_Rcon_f)
	cmd.AddCommand("say", c.CL_Say_f)
	cmd.AddCommand("say_team", c.CL_Say_f)
	cmd.AddCommand("serverinfo", c.CL_Serverinfo_f)
	cmd.AddCommand("skins", c.Skin_Skins_f)
	cmd.AddCommand("user", c.CL_User_f)
	cmd.AddCommand("users", c.CL_Users_f)
	cmd.AddCommand("version", CL_Version_f)
	cmd.AddCommand("writeconfig", c.CL_WriteConfig_f)

	// client info setting
	cmd.AddCommand("color", c.CL_Color_f)
	cmd.AddCommand("fullinfo", c.CL_FullInfo_f)
	cmd.AddCommand("setinfo", c.CL_SetInfo_f)
	cmd.AddCommand("userinfo", c.CL_UserInfo_f)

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
func (c *Client) CL_Changing_f() {
	c.Cl.Intermission = 0

	if c.Cls.Download != nil { // don't change when downloading
		return
	}

	c.mixer.StopAll()
	c.Cls.State = Ca_connected // not active anymore, but not disconnected

	c.Ignore_PreNewMap()

	if c.Cls.Netqw != nil {
		NetQW_SetDeltaPoint(c.Cls.Netqw, -1)
	}

	console.Printf("\nChanging map...\n")
}

// Sent by server when serverinfo changes
func (c *Client) CL_FullServerinfo_f() {
	if qtext.Argc() != 2 {
		return
	}

	c.Cl.Serverinfo = qtext.Truncate(qtext.Argv(1), protocol.MaxServerInfoString)

	if protocol.InfoValue(c.Cl.Serverinfo, "*cheats") != "" {
		console.Printf("== Cheats are enabled ==\n")
	}

	c.CL_ProcessServerInfo()
}

func CL_Fov_f() {
	if qtext.Argc() == 1 {
		console.Printf("\"fov\" is \"%s\"\n", Scr_fov.String())
		return
	}
	if qtext.ParseFloat(qtext.Argv(1)) == 90.0 && default_fov.Float() != 0 {
		Scr_fov.SetFloat(default_fov.Float())
	} else {
		Scr_fov.Set(qtext.Argv(1))
	}
}

func CL_R_DrawViewModel_f() {
	if cl_filterdrawviewmodel.Float() != 0 {
		return
	}
	cvar.Command()
}

func (c *Client) InterceptServerRateSet() {
	if qtext.Argc() == 2 {
		c.CL_UserinfoChanged("rate", qtext.Argv(1))
	}
}

// Called by Cmd_ExecuteString if cbuf_current == cbuf_svc
func (c *Client) CL_CheckServerCommand() bool {
	switch qtext.Argv(0) {
	case "changing":
		c.CL_Changing_f()
	case "fullserverinfo":
		c.CL_FullServerinfo_f()
	case "nextul":
		c.CL_NextUpload()
	case "stopul":
		c.CL_StopUpload()
	case "fov":
		CL_Fov_f()
	case "r_drawviewmodel":
		CL_R_DrawViewModel_f()
	case "rate":
		c.InterceptServerRateSet()
	default:
		return false
	}
	return true
}
