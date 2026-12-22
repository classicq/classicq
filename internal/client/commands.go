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

package client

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
func (c *Client) forwardToServer() {
	if c.Session.State == Disconnected || c.Session.Conn == nil {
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
		c.Session.Conn.AppendReliable(append([]byte(buf), 0))
	}
}

// don't forward the first argument
func (c *Client) forwardToServerCommand() {
	if c.Session.State == Disconnected || c.Session.Conn == nil {
		console.Printf("Can't \"%s\", not connected\n", qtext.Argv(0))
		return
	}

	if qtext.CompareFold(qtext.Argv(1), "snap") == 0 {
		c.snapCommand()
		return
	}

	if c.Session.DemoPlayback {
		return // not really connected
	}

	if qtext.Argc() > 1 {
		buf := fmt.Sprintf("%c%s", protocol.ClcStringCmd, qtext.Args())
		if len(buf) < 1500 {
			c.Session.Conn.AppendReliable(append([]byte(buf), 0))
		}
	}
}

// The screen registers these: whether a server may ask for a screenshot, and
// the compression of the PNG screenshots.
var (
	AllowSnap           = cvar.Var{Name: "scr_allowsnap", Default: "0"}
	PNGCompressionLevel = cvar.Var{Name: "image_png_compression_level", Default: "1"}
)

func (c *Client) allowSnapChanged(v *cvar.Var, s string) bool {
	return c.Session.State >= Connected && cmd.CurrentBuffer == cmd.ServerBuffer
}

// What an attempt at a screenshot answers.
const (
	ShotFailed      = -1
	ShotFailedQuiet = -2 // failed but don't print an error message
	ShotSuccess     = 0
)

// The screenshot for a server is a JPEG of the size and quality ezQuake
// sends, so one admin tool reads both.
const (
	snapWidth   = 800
	snapHeight  = 600
	snapQuality = 70
)

func (c *Client) snapCommand() {
	success := ShotFailed

	if c.uploading() {
		return // already one pending
	}

	if c.Session.State < onServer {
		return // gotta be connected
	}

	if AllowSnap.Float() == 0 {
		c.Session.Conn.AppendReliable([]byte{protocol.ClcStringCmd, 's', 'n', 'a', 'p', '\n', 0})
		console.Printf("Refusing remote screen shot request.\n")
		return
	}

	console.Printf("Remote screenshot requested.\n")

	filename := "classicq/temp/__rsshot__"

	base := make([]byte, c.renderer.FrameWidth*c.renderer.FrameHeight*3)
	pixels := make([]byte, snapWidth*snapHeight*3)

	c.renderer.ReadPixels(base, uint32(c.renderer.FrameWidth), uint32(c.renderer.FrameHeight))
	image.Resample(base, c.renderer.FrameWidth, c.renderer.FrameHeight, pixels, snapWidth, snapHeight, 3, false)
	c.ApplyPost(pixels)
	if image.WriteJPEG(filename, snapQuality, pixels, snapWidth, snapHeight) {
		success = ShotSuccess
	} else {
		success = ShotFailed
	}

	if success == ShotSuccess {
		console.Printf("Sending screenshot to server...\n")
		c.startUpload(filename)
	}

	os.Remove(fmt.Sprintf("%s/%s", fs.BaseDir, filename))
}

// Handles both say and say_team
func (c *Client) sayCommand() {
	qizmo := false

	if qtext.Argc() < 2 {
		return
	}

	if c.Session.State == Disconnected || c.Session.Conn == nil {
		console.Printf("Can't \"%s\", not connected\n", qtext.Argv(0))
		return
	}

	// lowercase command
	qtext.SetArgv(0, asciiLower(qtext.Argv(0)))

	if c.connectedToProxy() {
		s := strings.TrimLeft(qtext.Argv(1), " ")
		if strings.HasPrefix(s, ".stuff") || strings.HasPrefix(s, ",stuff") || strings.Contains(s, ":stuff") {
			return
		}
		qizmo = strings.HasPrefix(s, "proxy:") || qtext.At(s, 0) == ',' || qtext.At(s, 0) == '.'
	}

	if !qizmo && floodProtection.Float() != 0 && floodMessages.Float() > 0 && floodPerSecond.Float() > 0 {
		tmp := c.Game.whenSaidHead - int(min(floodMessages.Float(), 10)) + 1
		if tmp < 0 {
			tmp += 10
		}
		if c.Game.whenSaid[tmp] != 0 && (c.Session.RealTime-c.Game.whenSaid[tmp]) < 1.02*float64(floodPerSecond.Float()) {
			console.Printf("Flood Protection\n")
			return
		}
	}

	s := c.parseMacroString(qtext.Args())
	s = parseFunChars(s, true)

	var buf string
	if qtext.At(s, 0) != 0 && qtext.At(s, 0) < 32 {
		buf = fmt.Sprintf("%c%s \"%s\"", protocol.ClcStringCmd, qtext.Argv(0), s)
	} else {
		buf = fmt.Sprintf("%c%s %s", protocol.ClcStringCmd, qtext.Argv(0), s)
	}
	if len(buf) < 1500 {
		c.Session.Conn.AppendReliable(append([]byte(buf), 0))
	}

	if !qizmo {
		c.Game.whenSaidHead++
		if c.Game.whenSaidHead > 9 {
			c.Game.whenSaidHead = 0
		}
		c.Game.whenSaid[c.Game.whenSaidHead] = c.Session.RealTime
	}
}

func (c *Client) pauseCommand() {
	if c.Session.DemoPlayback {
		c.Game.Paused ^= pausedDemo
	} else {
		c.forwardToServer()
	}
}

// packet <destination> <contents>
// Contents allows \n escape character
func (c *Client) packetCommand() {
	var adr sys.Addr

	if qtext.Argc() != 3 {
		console.Printf("packet <destination> <contents>\n")
		return
	}

	if cmd.CurrentBuffer != nil && cmd.CurrentBuffer != cmd.ServerBuffer && !c.allowPacketCmd() {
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
func (c *Client) rconCommand() {
	var to sys.Addr

	message := "\xff\xff\xff\xff"
	message = qtext.Append(message, "rcon ", 1024)

	if rconPassword.String() != "" {
		message = qtext.Append(message, rconPassword.String(), 1024)
		message = qtext.Append(message, " ", 1024)
	}

	for i := 1; i < qtext.Argc(); i++ {
		message = qtext.Append(message, qtext.Argv(i), 1024)
		message = qtext.Append(message, " ", 1024)
	}

	if c.Session.State >= Connected {
		to = c.Session.serverAddr
	} else {
		if rconAddress.String() == "" {
			console.Printf("You must either be connected or set 'rcon_address' to issue rcon commands\n")
			return
		}
		netchan.ResolveAddr(rconAddress.String(), &to)
		if to.Type == sys.IPv4 && to.V4.Port == 0 {
			to.V4.Port = bits.ReverseBytes16(protocol.PortServer)
		} else if to.Type == sys.IPv6 && to.V6.Port == 0 {
			to.V6.Port = bits.ReverseBytes16(protocol.PortServer)
		}
	}

	netchan.Send(netchan.ClientSide, append([]byte(message), 0), &to)
}

func (c *Client) downloadCommand() {
	if c.Session.State == Disconnected || c.Session.Conn == nil {
		console.Printf("Must be connected.\n")
		return
	}

	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <datafile>\n", qtext.Argv(0))
		return
	}

	c.Session.DownloadName = qtext.Truncate(qtext.Argv(1), qtext.MaxOSPath)
	for p := 0; ; {
		q := strings.IndexByte(c.Session.DownloadName[p:], '/')
		if q < 0 {
			break
		}
		sys.Mkdir(c.Session.DownloadName[:p+q])
		p += q + 1
	}
	c.Session.downloadTempName = c.Session.DownloadName
	c.Session.downloadType = downloadSingle

	buf := fmt.Sprintf("%cdownload %s", protocol.ClcStringCmd, qtext.Argv(1))
	if len(buf) < 1500 {
		c.Session.Conn.AppendReliable(append([]byte(buf), 0))
	}
}

func (c *Client) userCommand() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <username / userid>\n", qtext.Argv(0))
		return
	}

	uid := qtext.Atoi(qtext.Argv(1))

	for i := 0; i < protocol.MaxClients; i++ {
		if c.Game.Players[i].Name == "" {
			continue
		}
		if c.Game.Players[i].userID == uid || c.Game.Players[i].Name == qtext.Argv(1) {
			c.Game.Players[i].userInfo.Print()
			return
		}
	}
	console.Printf("User not in server.\n")
}

func (c *Client) usersCommand() {
	count := 0
	console.Printf("userid frags name\n")
	console.Printf("------ ----- ----\n")
	for i := 0; i < protocol.MaxClients; i++ {
		if c.Game.Players[i].Name != "" {
			console.Printf("%6d %4d %s\n", c.Game.Players[i].userID, c.Game.Players[i].Frags, c.Game.Players[i].Name)
			count++
		}
	}

	console.Printf("%d total users\n", count)
}

func (c *Client) colorCommand() {
	var top, bottom int

	if qtext.Argc() == 1 {
		console.Printf("\"color\" is \"%s %s\"\n",
			c.Session.UserInfo.Value("topcolor"),
			c.Session.UserInfo.Value("bottomcolor"))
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

	TopColor.SetFloat(float32(top))
	BottomColor.SetFloat(float32(bottom))

	c.Game.Players[c.Game.PlayerNum].RealTopColor = byte(top)
	c.Game.Players[c.Game.PlayerNum].RealBottomColor = byte(bottom)

	c.calculateColorsForPlayer(uint(c.Game.PlayerNum))
}

// usage: fullinfo \name\unnamed\topcolor\0\bottomcolor\1, etc
func (c *Client) fullInfoCommand() {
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

		if qtext.CompareFold(key, playerModelName) == 0 || qtext.CompareFold(key, eyesModelName) == 0 {
			continue
		}

		c.Session.UserInfo = c.Session.UserInfo.Set(key, value, protocol.MaxInfoString)
	}
}

// Allow clients to change userinfo
func (c *Client) setInfoCommand() {
	if qtext.Argc() == 1 {
		c.Session.UserInfo.Print()
		return
	}
	if qtext.Argc() != 3 {
		console.Printf("Usage: %s [ <key> <value> ]\n", qtext.Argv(0))
		return
	}
	if qtext.CompareFold(qtext.Argv(1), playerModelName) == 0 || qtext.Argv(1) == eyesModelName {
		return
	}

	c.Session.UserInfo = c.Session.UserInfo.Set(qtext.Argv(1), qtext.Argv(2), protocol.MaxInfoString)
	if c.Session.State >= Connected {
		c.forwardToServer()
	}
}

func (c *Client) userInfoCommand() {
	if qtext.Argc() != 1 {
		console.Printf("%s : no arguments expected\n", qtext.Argv(0))
		return
	}
	c.Session.UserInfo.Print()
}

func (c *Client) quitCommand() {
	c.host.Quit()
}

func (c *Client) serverInfoCommand() {
	if c.Session.State >= onServer {
		c.Game.ServerInfo.Print()
	} else {
		console.Printf("Can't \"%s\", not connected\n", qtext.Argv(0))
	}
}

func (c *Client) writeConfig(name string) {
	f, err := os.Create(fmt.Sprintf("%s/%s", c.Session.gameDir, name))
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
func (c *Client) writeConfiguration() {
	if cvar.HostInitialized && LegacyWrite.Float() != 0 {
		c.writeConfig("config.cfg")
	}
}

// Writes key bindings and archived cvars to a custom config file
func (c *Client) writeConfigCommand() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <filename>\n", qtext.Argv(0))
		return
	}

	name := qtext.Truncate(qtext.Argv(1), qtext.MaxOSPath)
	name = qtext.ForceExt(name, ".cfg")
	console.Printf("Writing %s\n", name)
	c.writeConfig(name)
}

func (c *Client) skinsCommand() {
	if c.Session.State == onServer && cmd.CurrentBuffer != cmd.MainBuffer { // only download when connecting
		if c.Session.Conn != nil {
			buf := fmt.Sprintf("%cbegin %d", protocol.ClcStringCmd, c.Game.serverCount)
			if len(buf) < 128 {
				c.Session.Conn.AppendReliable(append([]byte(buf), 0))
			}
		}
	} else {
		c.renderer.FreeSkins()
	}
}

func versionCommand() {
	console.Printf("classicQ v%s\n", version.Number)
	console.Printf("Exe: %s\n", version.BuildTime())
}

func (c *Client) registerCommands() {
	// general commands
	cmd.AddCommand("cmd", c.forwardToServerCommand)
	cmd.AddCommand("download", c.downloadCommand)
	cmd.AddCommand("packet", c.packetCommand)
	cmd.AddCommand("pause", c.pauseCommand)
	cmd.AddCommand("quit", c.quitCommand)
	cmd.AddCommand("rcon", c.rconCommand)
	cmd.AddCommand("say", c.sayCommand)
	cmd.AddCommand("say_team", c.sayCommand)
	cmd.AddCommand("serverinfo", c.serverInfoCommand)
	cmd.AddCommand("skins", c.skinsCommand)
	cmd.AddCommand("user", c.userCommand)
	cmd.AddCommand("users", c.usersCommand)
	cmd.AddCommand("version", versionCommand)
	cmd.AddCommand("writeconfig", c.writeConfigCommand)

	// client info setting
	cmd.AddCommand("color", c.colorCommand)
	cmd.AddCommand("fullinfo", c.fullInfoCommand)
	cmd.AddCommand("setinfo", c.setInfoCommand)
	cmd.AddCommand("userinfo", c.userInfoCommand)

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
func (c *Client) changingCommand() {
	c.Game.Intermission = 0

	if c.Session.Download != nil { // don't change when downloading
		return
	}

	c.mixer.StopAll()
	c.Session.State = Connected // not active anymore, but not disconnected

	c.ignorePreNewMap()

	if c.Session.Conn != nil {
		c.Session.Conn.setDeltaPoint(-1)
	}

	console.Printf("\nChanging map...\n")
}

// Sent by server when serverinfo changes
func (c *Client) fullServerInfoCommand() {
	if qtext.Argc() != 2 {
		return
	}

	c.Game.ServerInfo = protocol.Info(qtext.Truncate(qtext.Argv(1), protocol.MaxServerInfoString))

	if c.Game.ServerInfo.Value("*cheats") != "" {
		console.Printf("== Cheats are enabled ==\n")
	}

	c.processServerInfo()
}

func fovCommand() {
	if qtext.Argc() == 1 {
		console.Printf("\"fov\" is \"%s\"\n", FOV.String())
		return
	}
	if qtext.ParseFloat(qtext.Argv(1)) == 90.0 && defaultFOV.Float() != 0 {
		FOV.SetFloat(defaultFOV.Float())
	} else {
		FOV.Set(qtext.Argv(1))
	}
}

func drawViewModelCommand() {
	if filterDrawViewModel.Float() != 0 {
		return
	}
	cvar.Command()
}

func (c *Client) interceptServerRateSet() {
	if qtext.Argc() == 2 {
		c.userInfoChanged("rate", qtext.Argv(1))
	}
}

// Called for every command that came from the server.
func (c *Client) checkServerCommand() bool {
	switch qtext.Argv(0) {
	case "changing":
		c.changingCommand()
	case "fullserverinfo":
		c.fullServerInfoCommand()
	case "nextul":
		c.nextUpload()
	case "stopul":
		c.stopUpload()
	case "fov":
		fovCommand()
	case "r_drawviewmodel":
		drawViewModelCommand()
	case "rate":
		c.interceptServerRateSet()
	default:
		return false
	}
	return true
}
