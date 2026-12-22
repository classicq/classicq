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
	"encoding/binary"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/classicq/classicq/internal/checksum"
	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/dump"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/netchan"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
	"github.com/classicq/classicq/internal/sound"
	"github.com/classicq/classicq/internal/sys"
	"github.com/classicq/classicq/internal/version"
	"github.com/classicq/classicq/internal/wad"
)

// The variables of the connection, the chat, the effects and the player's
// own settings. The exported ones are read by the layers above the client.
var (
	LegacyExec   = cvar.Var{Name: "cfg_legacy_exec", Default: "1"}
	LegacyWrite  = cvar.Var{Name: "cfg_legacy_write", Default: "0"}
	rconPassword = cvar.Var{Name: "rcon_password", Default: ""}
	rconAddress  = cvar.Var{Name: "rcon_address", Default: ""}

	ClearNotify = cvar.Var{Name: "con_clearnotify", Default: "1"}

	serverTimeout = cvar.Var{Name: "cl_timeout", Default: "60"}

	showNet = cvar.Var{Name: "cl_shownet", Default: "0"} // can be 0, 1, or 2

	StatusBar = cvar.Var{Name: "cl_sbar", Default: "0", Flags: cvar.Archive}
	HUDSwap   = cvar.Var{Name: "cl_hudswap", Default: "0", Flags: cvar.Archive}
	MaxFPS    = cvar.Var{Name: "cl_maxfps", Default: "616", Flags: cvar.Archive}

	predictPlayers = cvar.Var{Name: "cl_predictPlayers", Default: "1"}
	solidPlayers   = cvar.Var{Name: "cl_solidPlayers", Default: "1"}

	localID = cvar.Var{Name: "localid", Default: ""}

	DeadBodyFilter      = cvar.Var{Name: "cl_deadbodyFilter", Default: "0"}
	GibFilter           = cvar.Var{Name: "cl_gibFilter", Default: "0"}
	MuzzleFlash         = cvar.Var{Name: "cl_muzzleflash", Default: "1"}
	RocketToGrenade     = cvar.Var{Name: "cl_r2g", Default: "1"}
	demoSpeed           = cvar.Var{Name: "cl_demospeed", Default: "1"}
	staticSounds        = cvar.Var{Name: "cl_staticSounds", Default: "1"}
	trueLightning       = cvar.Var{Name: "cl_trueLightning", Default: "1"}
	whiteText           = cvar.Var{Name: "cl_parseWhiteText", Default: "1"}
	filterDrawViewModel = cvar.Var{Name: "cl_filterdrawviewmodel", Default: "0"}
	oldPL               = cvar.Var{Name: "cl_oldPL", Default: "0"}
	demoPingInterval    = cvar.Var{Name: "cl_demoPingInterval", Default: "5"}
	chatSound           = cvar.Var{Name: "cl_chatsound", Default: "1"}
	qtvChatPrefix       = cvar.Var{Name: "qtv_chatprefix", Default: "$[QTV$] "}
	qtvGameChatPrefix   = cvar.Var{Name: "qtv_gamechatprefix", Default: "$[QTV>game$] "}
	qtvSkipChained      = cvar.Var{Name: "qtv_skipchained", Default: "1"}
	ConfirmQuit         = cvar.Var{Name: "cl_confirmquit", Default: "0"}
	defaultFOV          = cvar.Var{Name: "default_fov", Default: "0"}
	qizmoDir            = cvar.Var{Name: "qizmo_dir", Default: "qizmo"}

	floodProtection = cvar.Var{Name: "cl_floodprot", Default: "0"}
	floodMessages   = cvar.Var{Name: "cl_fp_messages", Default: "4"}
	floodPerSecond  = cvar.Var{Name: "cl_fp_persecond", Default: "4"}
	CmdLine         = cvar.Var{Name: "cl_cmdline", Default: "", Flags: cvar.ROM}
	useProxy        = cvar.Var{Name: "cl_useproxy", Default: "0"}

	netMaxFPS     = cvar.Var{Name: "net_maxfps", Default: "0"}
	netLag        = cvar.Var{Name: "net_lag", Default: "0"}
	netLagEzCheat = cvar.Var{Name: "net_lag_ezcheat", Default: "0"}

	imitateClient = cvar.Var{Name: "cl_imitate_client", Default: "none"}
	imitateOS     = cvar.Var{Name: "cl_imitate_os", Default: "none"}

	modelBobbing = cvar.Var{Name: "cl_model_bobbing", Default: "0"}
	noLerp       = cvar.Var{Name: "cl_nolerp", Default: "0"}

	RocketLight         = cvar.Var{Name: "r_rocketLight", Default: "1"}
	rocketLightColor    = cvar.Var{Name: "r_rocketLightColor", Default: "0"}
	explosionLightColor = cvar.Var{Name: "r_explosionLightColor", Default: "0"}
	ExplosionLight      = cvar.Var{Name: "r_explosionLight", Default: "1"}
	flagColor           = cvar.Var{Name: "r_flagColor", Default: "0"}
	lightFlicker        = cvar.Var{Name: "r_lightflicker", Default: "0"}
	RocketTrail         = cvar.Var{Name: "r_rocketTrail", Default: "3"}
	grenadeTrail        = cvar.Var{Name: "r_grenadeTrail", Default: "1"}
	PowerupGlow         = cvar.Var{Name: "r_powerupGlow", Default: "1"}

	// info mirrors
	password    = cvar.Var{Name: "password", Default: "", Flags: cvar.UserInfo}
	spectator   = cvar.Var{Name: "spectator", Default: "0", Flags: cvar.UserInfo}
	Name        = cvar.Var{Name: "name", Default: "unnamed", Flags: cvar.Archive | cvar.UserInfo}
	Team        = cvar.Var{Name: "team", Default: "icq", Flags: cvar.Archive | cvar.UserInfo}
	TopColor    = cvar.Var{Name: "topcolor", Default: "1", Flags: cvar.Archive | cvar.UserInfo}
	BottomColor = cvar.Var{Name: "bottomcolor", Default: "6", Flags: cvar.Archive | cvar.UserInfo}
	skin        = cvar.Var{Name: "skin", Default: "", Flags: cvar.Archive | cvar.UserInfo}
	rate        = cvar.Var{Name: "rate", Default: "50000", Flags: cvar.Archive | cvar.UserInfo}
	msg         = cvar.Var{Name: "msg", Default: "1", Flags: cvar.Archive | cvar.UserInfo}
	noAim       = cvar.Var{Name: "noaim", Default: "0", Flags: cvar.Archive | cvar.UserInfo}
	wSwitch     = cvar.Var{Name: "w_switch", Default: "", Flags: cvar.Archive | cvar.UserInfo}
	bSwitch     = cvar.Var{Name: "b_switch", Default: "", Flags: cvar.Archive | cvar.UserInfo}
)

func (c *Client) netMaxFPSChanged(v *cvar.Var, str string) bool {
	value := qtext.ParseFloat(str)
	maxfps := c.Game.maxFPS
	if maxfps == 0 {
		maxfps = 72
	}
	if value != 0 && value < maxfps {
		maxfps = value
	}
	if maxfps < 30 {
		maxfps = 30
	}
	if c.Session.Conn != nil {
		c.Session.Conn.setFPS(uint(maxfps))
	}
	return false
}

func (c *Client) netLagChanged(v *cvar.Var, str string) bool {
	value := qtext.ParseFloat(str)
	if c.Session.Conn != nil {
		c.Session.Conn.setLag(uint(value * 1000))
	}
	return false
}

func (c *Client) netLagEzCheatChanged(v *cvar.Var, str string) bool {
	value := qtext.ParseFloat(str)
	if c.Session.Conn != nil {
		c.Session.Conn.setLagEzCheat(qmath.Btoi(value != 0))
	}
	return false
}

const (
	clientClassicQ = iota
	clientEzQuake1144
	clientEzQuake1517
	clientEzQuake182
	clientFuhQuake031
)

var validClientNames = []string{
	"none",
	"ezquake-1144",
	"ezquake-1517",
	"ezquake-1.8.2",
	"FuhQuake-0.31-675",
}

var versionClientNames = []string{
	"classicQ v" + version.Number,
	"ezQuake version 1144",
	"ezQuake version 1517",
	"ezQuake 1.8.2 stable (build 2029)",
	"FuhQuake version 0.31 (build 675)",
}

var validOSNames = []string{
	"none",
	"Cygwin",
	"Linux",
	"MorphOS",
	"Win32",
}

var versionOSNames = []string{
	version.Platform,
	"Cygwin",
	"Linux",
	"MorphOS",
	"Win32",
}

func (c *Client) imitateClientChanged(v *cvar.Var, str string) bool {
	i := 0
	for ; i < len(validClientNames); i++ {
		if qtext.CompareFold(validClientNames[i], str) == 0 {
			break
		}
	}

	if i == len(validClientNames) {
		console.Printf("Client name \"%s\" is invalid. Valid client names are:\n", str)
		for i := 0; i < len(validClientNames); i++ {
			console.Printf(" - %s\n", validClientNames[i])
		}
		return true
	}

	if qtext.CompareFold(str, validClientNames[c.imitatedClientNum]) == 0 {
		return false
	}

	c.imitatedClientNum = i

	c.initClientVersionInfo()

	console.Printf("Client information will be updated after (re)connecting to a server.\n")

	return false
}

func (c *Client) imitateOSChanged(v *cvar.Var, str string) bool {
	i := 0
	for ; i < len(validOSNames); i++ {
		if qtext.CompareFold(validOSNames[i], str) == 0 {
			break
		}
	}

	if i == len(validOSNames) {
		console.Printf("OS name \"%s\" is invalid. Valid OS names are:\n", str)
		for i := 0; i < len(validOSNames); i++ {
			console.Printf(" - %s\n", validOSNames[i])
		}
		return true
	}

	c.imitatedOSNum = i

	return false
}

var eyesModelName = "emodel"
var playerModelName = "pmodel"

// ModelFileLoaded sees every model file before it is parsed.
func (c *Client) ModelFileLoaded(name string, data []byte) {
	c.checkModelFile(name, data, len(data))

	// the server compares the player and eyes models with its own
	var key string
	switch name {
	case "progs/player.mdl":
		key = playerModelName
	case "progs/eyes.mdl":
		key = eyesModelName
	default:
		return
	}
	if len(data) < 4 || binary.LittleEndian.Uint32(data) != model.AliasMagic {
		return
	}

	crc := checksum.CRC(data)
	st := fmt.Sprintf("%d", int(crc))
	c.Session.UserInfo = protocol.InfoSet(c.Session.UserInfo, key, st, protocol.MaxInfoString)

	if c.Session.State >= Connected {
		if c.Session.Conn != nil {
			st = fmt.Sprintf("%csetinfo %s %d", protocol.ClcStringCmd, key, int(crc))

			if len(st) < 128 {
				c.Session.Conn.AppendReliable(append([]byte(st), 0))
			}
		}
	}
}

func (c *Client) macroConnectionType() string {
	var s string
	if c.Session.State < Connected {
		s = "disconnected"
	} else if c.Game.Spectator != 0 {
		s = "spectator"
	} else {
		s = "player"
	}
	return qtext.Truncate(s, 16)
}

func (c *Client) macroDemoPlayback() string {
	var s string
	if c.Session.mvdPlayback {
		s = "mvdplayback"
	} else if c.Session.DemoPlayback {
		s = "qwdplayback"
	} else {
		s = "0"
	}
	return qtext.Truncate(s, 16)
}

func (c *Client) macroServerStatus() string {
	var s string
	if c.Session.State < Connected {
		s = "disconnected"
	} else if c.Game.Standby {
		s = "standby"
	} else {
		s = "normal"
	}
	return qtext.Truncate(s, 16)
}

func (c *Client) makeActive() {
	c.Session.State = Active
	if c.Session.DemoPlayback {
		c.skipFrame = true
		c.DemoStartTime = c.Session.DemoTime
	}

	if !c.Session.DemoPlayback {
		c.renderer.SetCaption(fmt.Sprintf("classicQ: %s", c.Session.serverName))
	}

	console.ClearNotify()
	c.execTrigger("f_spawn")
	c.ignorePostNewMap()

	if input.KeyDest == input.DestGame {
		c.renderer.SetMouseGrab(1)
	}
}

// Cvar system calls this when a CVAR_USERINFO cvar changes
func (c *Client) userInfoChanged(key, str string) {
	s := parseFunChars(str, false)

	if s != protocol.InfoValue(c.Session.UserInfo, key) {
		c.Session.UserInfo = protocol.InfoSet(c.Session.UserInfo, key, s, protocol.MaxInfoString)

		if c.Session.State >= Connected {
			if c.Session.Conn != nil {
				buf := fmt.Sprintf("%csetinfo \"%s\" \"%s\"\n", protocol.ClcStringCmd, key, s)
				if len(buf) < 1400 {
					c.Session.Conn.AppendReliable(append([]byte(buf), 0))
				}
			}
		}
	}
}

func (c *Client) beginServerConnect() {
	c.activateRuleset()

	c.Session.Conn = newConn(c.Session.serverName, c.Session.UserInfo, uint16(sys.Rand()&0xffff), protocol.FTEXSupported, c.mouse)
	if c.Session.Conn != nil {
		console.Printf("Connecting to %s...\n", c.Session.serverName)
		c.Session.Conn.setLag(uint(netLag.Float() * 1000))
		c.Session.Conn.setLagEzCheat(qmath.Btoi(netLagEzCheat.Float() != 0))
	} else {
		console.Printf("Unable to create connection\n")
	}

	// This is currently needed for /packet to work.
	if !netchan.ResolveAddr(c.Session.serverName, &c.Session.serverAddr) {
		console.Printf("Bad server address\n")
		return
	}

	if !netchan.OpenSocket(netchan.ClientSide, c.Session.serverAddr.Type) {
		console.Printf("Unable to create socket\n")
		return
	}
}

func (c *Client) connectCommand() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <server>\n", qtext.Argv(0))
		return
	}

	proxy := useProxy.Float() != 0 && c.connectedToProxy()

	if proxy {
		cmd.AddText(fmt.Sprintf("say ,connect %s", qtext.Argv(1)))
	} else {
		c.EndGame()
		c.Session.serverName = qtext.Truncate(qtext.Argv(1), qtext.MaxOSPath)
		c.beginServerConnect()
	}
}

func (c *Client) connectedToProxy() bool {
	qizmoAliases := []string{"ezcomp", "ezcomp2", "ezcomp3", "f_sens", "f_fps", "f_tj", "f_ta"}

	if c.Session.State < Active {
		return false
	}

	for _, s := range qizmoAliases {
		alias := cmd.FindAlias(s)
		if alias == nil || alias.Flags&cmd.AliasServer == 0 {
			return false
		}
	}

	return true
}

func (c *Client) joinCommand() {
	if c.Session.DemoPlayback {
		console.Printf("Playing a demo, can't join.\n")
		return
	}

	proxy := useProxy.Float() != 0 && c.connectedToProxy()

	if qtext.Argc() > 2 {
		console.Printf("Usage: %s [server]\n", qtext.Argv(0))
		return
	}

	spectator.Set("")

	if qtext.Argc() == 2 {
		if proxy {
			cmd.AddText(fmt.Sprintf("say ,connect %s\n", qtext.Argv(1)))
		} else {
			cmd.AddText(fmt.Sprintf("connect %s\n", qtext.Argv(1)))
		}
	} else if c.Game.zExt&protocol.ZExtJoinObserve != 0 {
		cmd.AddText("cmd join\n")
	} else if proxy {
		cmd.AddText("say ,reconnect\n")
	} else {
		cmd.AddText("reconnect\n")
	}
}

func (c *Client) observeCommand() {
	if c.Session.DemoPlayback {
		console.Printf("Playing a demo, can't observe.\n")
		return
	}

	proxy := useProxy.Float() != 0 && c.connectedToProxy()

	if qtext.Argc() > 2 {
		console.Printf("Usage: %s [server]\n", qtext.Argv(0))
		return
	}

	if spectator.String() == "" || spectator.String() == "0" {
		spectator.SetFloat(1)
	}

	if qtext.Argc() == 2 {
		if proxy {
			cmd.AddText(fmt.Sprintf("say ,connect %s\n", qtext.Argv(1)))
		} else {
			cmd.AddText(fmt.Sprintf("connect %s\n", qtext.Argv(1)))
		}
	} else if c.Game.zExt&protocol.ZExtJoinObserve != 0 {
		cmd.AddText("cmd observe\n")
	} else if proxy {
		cmd.AddText("say ,reconnect\n")
	} else {
		cmd.AddText("reconnect\n")
	}
}

func qtvPlayCommand() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <stream>\n", qtext.Argv(0))
		return
	}

	buf := qtext.Truncate(fmt.Sprintf("alias f_qtv \"say .qtv %s\"; connect $sb_qtv_proxy\n", qtext.Argv(1)), 512)
	cmd.AddText(buf)
}

func dnsCommand() {
	var addr sys.Addr

	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <address>\n", qtext.Argv(0))
		return
	}

	address := qtext.Truncate(qtext.Argv(1), 128)

	if !netchan.ResolveAddr(address, &addr) {
		console.Printf("Couldn't look up \"%s\"\n", address)
	} else {
		console.Printf("IP: %s\n", addr.BaseString())
		if cname, ok := sys.ResolveAddr(&addr); ok {
			console.Printf("Hostname: %s\n", cname)
		}
	}
}

func (c *Client) clearState() {
	c.mixer.StopAll()

	console.DPrintf("Clearing memory\n")

	c.cleanupActiveDownload(false)
	c.Session.downloadType = downloadNone
	c.Session.downloadNumber = 0

	c.ClearTempEntities()
	c.clearScene()
	c.freeStatics()

	// wipe the entire cl structure
	c.Game = Game{}
	c.mixer.ViewEntity = c.Game.PlayerNum + 1

	c.Session.NetChan.Message.Clear()

	// clear other arrays
	c.Scene.ActiveLights = [render.MaxLights / 32]uint32{}
	c.Scene.LightStyles = [protocol.MaxLightStyles]render.LightStyle{}
	c.entities = [maxEntities]entity{}

	// make sure no centerprint messages are left from previous level
	c.CenterTimeOff = 0

	c.renderer.ClearMap()
	c.renderer.ClearEfrags()
}

// Disconnect tells the server goodbye and stops whatever was going on. A
// host error calls it too, so it must not cause one.
func (c *Client) Disconnect() {
	c.Game.TeamFortress = false
	c.Session.Extensions = 0
	c.Session.extensions2 = 0
	c.Session.mvdExtensions = 0

	c.renderer.SetCaption("classicQ")

	// stop sounds (especially looping!)
	c.mixer.StopAll()

	c.matchDisconnect()

	if c.Session.demoRecording && c.Session.State != Disconnected {
		c.stopCommand()
	}

	if c.Session.DemoPlayback {
		c.StopPlayback()
	} else if c.Session.State != Disconnected {
		final := []byte{protocol.ClcStringCmd, 'd', 'r', 'o', 'p', 0}
		c.Session.NetChan.Transmit(final)
		c.Session.NetChan.Transmit(final)
		c.Session.NetChan.Transmit(final)
	}

	c.Session.NetChan = netchan.Chan{}
	c.Session.serverAddr = sys.Addr{}
	c.Session.State = Disconnected

	c.renderer.SetMouseGrab(0)

	if c.Session.Conn != nil {
		c.Session.Conn.close()
		c.Session.Conn = nil
	}

	c.camReset()

	c.cleanupActiveDownload(false)
	c.Session.downloadType = downloadNone
	c.Session.downloadNumber = 0

	c.stopUpload()
	cmd.DeleteServerAliases()

	// Restore the rate if it has been overridden by the server
	if protocol.InfoValue(c.Session.UserInfo, "rate") != rate.String() {
		c.userInfoChanged("rate", rate.String())
	}
}

// EndGame disconnects without an error, as the end of a demo does.
func (c *Client) EndGame() {
	c.Disconnect()

	// clear disconnect messages from loopback
	netchan.ClearLoopback()
}

func (c *Client) disconnectCommand() {
	c.Game.Intermission = 0
	c.EndGame()
}

// The server is changing levels
func (c *Client) reconnectCommand() {
	if c.Session.Download != nil { // don't change when downloading
		return
	}

	c.mixer.StopAll()

	if c.Session.State == Connected {
		console.Printf("reconnecting...\n")
		if c.Session.Conn != nil {
			c.Session.Conn.AppendReliable([]byte{protocol.ClcStringCmd, 'n', 'e', 'w', 0})
		}
		return
	}

	if c.Session.serverName == "" {
		console.Printf("No server to reconnect to.\n")
		return
	}

	c.EndGame()
	c.beginServerConnect()
}

// the leading int of the current network message, as C reads it in place
func (c *Client) netMessageID() int32 {
	return int32(binary.LittleEndian.Uint32(c.netMessage.Data[:4]))
}

// Responses to broadcasts, etc
func (c *Client) connectionlessPacket() {
	c.netMessage.BeginReading()
	c.netMessage.ReadInt32() // skip the -1

	kind := c.netMessage.ReadUint8()
	if c.netMessage.BadRead {
		return // runt packet
	}

	switch kind {
	case protocol.A2CClientCommand: // remote command from gui front end
		console.Printf("%s: client command\n", c.netFrom.String())

		if !c.netFrom.IsLocal() {
			console.Printf("Command packet from remote host.  Ignored.\n")
			return
		}

		cmdtext := qtext.Truncate(c.netMessage.ReadString(), 2048)

		s := strings.Trim(c.netMessage.ReadString(), " \t\n\v\f\r")

		if !c.allowRemoteCmd && (localID.String() == "" || localID.String() != s) {
			if localID.String() == "" {
				console.Printf("===========================\n")
				console.Printf("Command packet received from local host, but no " +
					"localid has been set.  You may need to upgrade your server " +
					"browser.\n")
				console.Printf("===========================\n")
			} else {
				console.Printf("===========================\n")
				console.Printf("Invalid localid on command packet received from local host. "+
					"\n|%s| != |%s|\n"+
					"You may need to reload your server browser and FuhQuake.\n",
					s, localID.String())
				console.Printf("===========================\n")
				localID.Set("")
			}
		} else {
			cmd.AddText(cmdtext)
			cmd.AddText("\n")
			c.allowRemoteCmd = false
		}

	case protocol.A2CPrint: // print command from somewhere
		remaining := c.netMessage.Size - c.netMessage.ReadPos
		if remaining >= 6 && string(c.netMessage.Data[c.netMessage.ReadPos:c.netMessage.ReadPos+6]) == "\\chunk" {
			c.netMessage.ReadPos += 6
			c.parseChunkedDownloadOOB()
			break
		}
		console.Printf("%s: print\n", c.netFrom.String())
		console.Printf("%s", c.netMessage.ReadString())

	case protocol.SvcDisconnect:
		if c.Session.DemoPlayback {
			console.Printf("\n======== End of demo ========\n\n")
			c.EndGame()
			panic(qerr.Abort{})
		}
	}
}

func (c *Client) runConnection() {
	var startframe, numframes uint

	c.Session.Conn.generateFrames()
	c.Session.Conn.copyFrames(&c.Game.Frames, &c.Session.NetChan.OutgoingSequence, &startframe, &numframes)

	for numframes != 0 {
		c.camFinishMove(&c.Game.Frames[startframe].cmd)

		if c.Session.demoRecording {
			c.writeDemoCmd(&c.Game.Frames[startframe].cmd)
		}

		startframe++
		startframe &= protocol.UpdateMask
		numframes--
	}
}

// Handles playback of demos, on top of NET_ code
func (c *Client) getMessage() bool {
	if runtime.GOOS == "windows" {
		checkQizmoCompletion()
	}

	if c.Session.DemoPlayback {
		return c.getDemoMessage()
	}

	if c.Session.Conn != nil {
		if !c.Session.extensionsQueried {
			if c.Session.Conn.negotiatedExtensions(&c.Session.Extensions) {
				c.Session.extensionsQueried = true
			}
		}

		size := c.Session.Conn.packetLength()
		if size != 0 {
			if size > uint(len(c.netMessageBuffer)) {
				size = uint(len(c.netMessageBuffer))
			}

			p := c.Session.Conn.packetData()
			copy(c.netMessageBuffer[:], p[:size])
			c.Session.Conn.freePacket()

			c.netMessage.Init(c.netMessageBuffer[:])
			c.netMessage.Size = int(size)

			if c.Session.State == Disconnected {
				c.Session.State = Connected
			}

			c.runConnection()

			return true
		}
	}

	return false
}

func (c *Client) readPackets() {
	// Check connectionless messages (such as rcon) over the non-game socket
	for netchan.Receive(netchan.ClientSide, &c.netMessage, &c.netFrom) {
		if c.netMessageID() == -1 {
			c.connectionlessPacket()
		}
	}

	for c.getMessage() {
		// remote command packet
		if c.netMessageID() == -1 {
			c.connectionlessPacket()
			continue
		}

		if c.netMessage.Size < 8 && !c.Session.mvdPlayback {
			console.DPrintf("%s: Runt packet\n", c.netFrom.String())
			continue
		}

		if c.Session.mvdPlayback {
			c.netMessage.BeginReading()
		} else {
			c.netMessage.BeginReading()
			c.Session.NetChan.IncomingSequence = c.netMessage.ReadInt32() & 0x7fffffff
			c.Session.NetChan.IncomingAcknowledged = c.netMessage.ReadInt32() & 0x7fffffff
		}

		c.parseServerMessage()
	}
}

// SaveArgv keeps the command line for the cl_cmdline variable.
func SaveArgv(argv []string) {
	savedArgs := ""
	totalLength := 0
	first := true

	for _, arg := range argv {
		if arg == "" {
			continue
		}

		if !first && totalLength+1 < 512 {
			savedArgs += " "
			totalLength++
		}
		first = false

		length := len(arg)
		if totalLength+length < 512 {
			savedArgs += arg
			totalLength += length
		}
	}

	CmdLine.ForceSet(savedArgs)
}

// Register registers the variables and commands of the client proper; the
// other Register methods take care of their own files.
func (c *Client) Register() {
	cvar.OnUserinfo = c.userInfoChanged
	cvar.Validate = c.validateCvarChange
	cmd.FrameTime = func() float64 { return c.Session.FrameTime }
	cmd.ServerCommand = c.checkServerCommand
	cmd.Forward = c.forwardToServer

	AllowSnap.OnChange = c.allowSnapChanged
	netMaxFPS.OnChange = c.netMaxFPSChanged
	netLag.OnChange = c.netLagChanged
	netLagEzCheat.OnChange = c.netLagEzCheatChanged
	imitateClient.OnChange = c.imitateClientChanged
	imitateOS.OnChange = c.imitateOSChanged

	cvar.SetGroup(cvar.GroupChat)
	cvar.Register(&whiteText)
	cvar.Register(&chatSound)
	cvar.Register(&qtvChatPrefix)
	cvar.Register(&qtvGameChatPrefix)
	cvar.Register(&qtvSkipChained)
	cvar.Register(&floodProtection)
	cvar.Register(&floodMessages)
	cvar.Register(&floodPerSecond)

	cvar.SetGroup(cvar.GroupScreen)
	cvar.Register(&showNet)

	cvar.SetGroup(cvar.GroupSbar)
	cvar.Register(&StatusBar)
	cvar.Register(&HUDSwap)

	cvar.SetGroup(cvar.GroupViewModel)
	cvar.Register(&filterDrawViewModel)

	cvar.SetGroup(cvar.GroupEyeCandy)
	cvar.Register(&modelBobbing)
	cvar.Register(&noLerp)
	cvar.Register(&MaxFPS)
	cvar.Register(&DeadBodyFilter)
	cvar.Register(&GibFilter)
	cvar.Register(&MuzzleFlash)
	cvar.Register(&RocketToGrenade)
	cvar.Register(&render.ExplosionType)
	cvar.Register(&lightFlicker)
	cvar.Register(&RocketTrail)
	cvar.Register(&grenadeTrail)
	cvar.Register(&PowerupGlow)
	cvar.Register(&RocketLight)
	cvar.Register(&ExplosionLight)
	cvar.Register(&rocketLightColor)
	cvar.Register(&explosionLightColor)
	cvar.Register(&flagColor)
	cvar.Register(&trueLightning)

	cvar.SetGroup(cvar.GroupDemo)
	cvar.Register(&demoSpeed)
	cvar.Register(&demoPingInterval)
	cvar.Register(&qizmoDir)

	cvar.SetGroup(cvar.GroupSound)
	cvar.Register(&staticSounds)

	cvar.SetGroup(cvar.GroupUserInfo)
	cvar.Register(&Team)
	cvar.Register(&spectator)
	cvar.Register(&skin)
	cvar.Register(&rate)
	cvar.Register(&noAim)
	cvar.Register(&Name)
	cvar.Register(&msg)
	cvar.Register(&TopColor)
	cvar.Register(&BottomColor)
	cvar.Register(&wSwitch)
	cvar.Register(&bSwitch)

	cvar.SetGroup(cvar.GroupView)
	cvar.Register(&defaultFOV)

	cvar.SetGroup(cvar.GroupNetwork)
	cvar.Register(&predictPlayers)
	cvar.Register(&solidPlayers)
	cvar.Register(&oldPL)
	cvar.Register(&serverTimeout)
	cvar.Register(&useProxy)
	cvar.Register(&netMaxFPS)
	cvar.Register(&netLag)
	cvar.Register(&netLagEzCheat)

	cvar.SetGroup(cvar.GroupConsole)
	cvar.Register(&ClearNotify)

	cvar.SetGroup(cvar.GroupNone)
	cvar.Register(&password)
	cvar.Register(&rconPassword)
	cvar.Register(&rconAddress)
	cvar.Register(&localID)
	cvar.Register(&cvar.WarnCmd)
	cvar.Register(&CmdLine)
	cvar.ResetGroup()

	cvar.Register(&ConfirmQuit)

	cvar.Register(&imitateClient)
	cvar.Register(&imitateOS)

	cvar.Register(&render.FlatEnable)
	cvar.Register(&render.FlatFloorsCeilings)
	cvar.Register(&render.FlatSlopes)
	cvar.Register(&render.FlatWalls)

	cmd.AddLegacy("demotimescale", "cl_demospeed")
	cmd.AddLegacy("cl_fakeshaft", "cl_trueLightning")

	c.registerCommands()

	cmd.AddCommand("r_drawflat", c.renderer.FlatCommand)
	cmd.AddCommand("r_drawflat_shoot", c.flatShootCommand)
	cmd.AddCommand("r_drawflat_shoot_unset", c.flatShootUnsetCommand)
	cmd.AddCommand("r_drawflat_set", c.renderer.FlatSetCommand)
	cmd.AddCommand("r_drawflat_unset", c.renderer.FlatUnsetCommand)
	cmd.AddCommand("r_drawflat_writeconfig", c.renderer.FlatWriteConfig)
	cmd.AddCommand("disconnect", c.disconnectCommand)
	cmd.AddCommand("connect", c.connectCommand)
	cmd.AddCommand("join", c.joinCommand)
	cmd.AddCommand("observe", c.observeCommand)
	cmd.AddCommand("qtvplay", qtvPlayCommand)
	cmd.AddCommand("dns", dnsCommand)
	cmd.AddCommand("reconnect", c.reconnectCommand)
	cmd.AddMacro("connectiontype", c.macroConnectionType)
	cmd.AddMacro("demoplayback", c.macroDemoPlayback)
	cmd.AddMacro("matchstatus", c.macroServerStatus)
}

func (c *Client) initClientVersionInfo() {
	c.Session.UserInfo = protocol.InfoRemove(c.Session.UserInfo, "*FuhQuake")
	c.Session.UserInfo = protocol.InfoRemove(c.Session.UserInfo, "*client")
	c.Session.UserInfo = protocol.InfoRemove(c.Session.UserInfo, "*Fodquake")
	c.Session.UserInfo = protocol.InfoRemove(c.Session.UserInfo, "*classicQ")

	if c.imitatedClientNum == clientEzQuake1144 {
		c.Session.UserInfo = protocol.InfoSetStar(c.Session.UserInfo, "*client", "ezQuake 1144", protocol.MaxInfoString)
	} else if c.imitatedClientNum == clientEzQuake1517 {
		c.Session.UserInfo = protocol.InfoSetStar(c.Session.UserInfo, "*client", "ezQuake 1517", protocol.MaxInfoString)
	} else if c.imitatedClientNum == clientEzQuake182 {
		c.Session.UserInfo = protocol.InfoSetStar(c.Session.UserInfo, "*client", "ezQuake 2029", protocol.MaxInfoString)
	} else if c.imitatedClientNum == clientFuhQuake031 {
		c.Session.UserInfo = protocol.InfoSetStar(c.Session.UserInfo, "*FuhQuake", "0.31", protocol.MaxInfoString)
	} else {
		c.Session.UserInfo = protocol.InfoSetStar(c.Session.UserInfo, "*classicQ", version.Number, protocol.MaxInfoString)
	}
}

// Init brings the client up once the configuration has run: the palette, the
// renderer, the mixer and what the effects load from the game files.
func (c *Client) Init() {
	c.netMessage.Init(c.netMessageBuffer[:])

	c.Session.State = Disconnected
	c.Session.GameDirFile = fs.GameDirName
	c.Session.gameDir = fs.GameDir

	c.renderer.Wad = wad.Load("gfx.wad")

	initChecks()

	c.basePalette = fs.Load("gfx/palette.lmp")
	if c.basePalette == nil {
		sys.Fatalf("Couldn't load gfx/palette.lmp")
	}
	c.checkModelFile("gfx/palette.lmp", c.basePalette, fs.FileSize)
	c.colormap = fs.Load("gfx/colormap.lmp")
	if c.colormap == nil {
		sys.Fatalf("Couldn't load gfx/colormap.lmp")
	}
	c.checkModelFile("gfx/colormap.lmp", c.colormap, fs.FileSize)

	sys.Mkdir(fmt.Sprintf("%s/qw", fs.BaseDir))
	sys.Mkdir(fmt.Sprintf("%s/classicq", fs.BaseDir))

	c.initView()

	c.renderer.Init(c.basePalette)
	c.VideoInitialized = true
	c.mixer.FileLoaded = func(name string, data []byte) {
		c.checkModelFile(name, data, len(data))
	}
	c.mixer.ViewEntity = c.Game.PlayerNum + 1
	c.mixer.NoDevice = c.renderer.NoDisplay // no SDL to open one with
	c.mixer.Init()

	c.Session.UserInfo = protocol.InfoSetStar(c.Session.UserInfo, "*z_ext", fmt.Sprintf("%d", protocol.ZExtSupported), protocol.MaxServerInfoString)

	c.initClientVersionInfo()

	if !c.initEntities() {
		sys.Fatalf("CL_InitEnts() failed\n")
	}
	c.initTempEntities()

	c.initMatch()
	c.initDemo()
	c.initIgnore()
	c.initStats()
	console.Printf("System sleep granularity: %d us\n", sys.CalibrateSleep()/time.Microsecond)
}

// BeginLocalConnection prepares the client for a server in the same process.
func (c *Client) BeginLocalConnection() {
	c.mixer.StopAll()

	// make sure we're not connected to an external server,
	// and demo playback is stopped
	if !c.ServerActive {
		c.Disconnect()
	}

	c.Game.WorldModel = nil
	c.renderer.ClearMap()

	if c.Session.State == Active {
		c.Session.State = Connected
	}
}

func (c *Client) minFrameTime() float64 {
	var fps float64

	if c.Session.timeDemo || c.movieCapturing() {
		return 0
	}

	if c.Session.DemoPlayback {
		if MaxFPS.Float() == 0 {
			return 0
		}
		fps = max(30.0, float64(MaxFPS.Float()))
	} else {
		if MaxFPS.Float() == 0 {
			return 0
		}
		fps = max(30.0, float64(MaxFPS.Float()))
	}

	return 1 / fps
}

// BeginFrame moves the clocks on by dt. A frame that comes too early is
// slept away instead and the result is false.
func (c *Client) BeginFrame(dt float64) bool {
	c.extraTime += dt

	minframetime := c.minFrameTime()

	if c.extraTime < minframetime {
		sys.PreciseSleep(time.Duration((minframetime-c.extraTime)*1e6) * time.Microsecond)
		return false
	}

	c.Session.TrueFrameTime = minframetime
	c.extraTime -= minframetime
	if c.extraTime > minframetime {
		c.Session.TrueFrameTime += c.extraTime - minframetime
		c.extraTime = minframetime
	}

	c.Session.FrameDev = c.extraTime

	// Ugliest hack ever
	c.MovementKey = sys.Rand()

	if c.movieCapturing() {
		c.Session.FrameTime = movieStartFrame()
	} else {
		c.Session.FrameTime = min(0.2, c.Session.TrueFrameTime)
	}

	if c.Session.DemoPlayback {
		if c.Game.Paused&pausedDemo != 0 {
			c.Session.FrameTime = 0
		} else if !c.Session.timeDemo {
			c.Session.FrameTime *= float64(qtext.Bound(float32(0), demoSpeed.Float(), float32(20)))
		}
		if !c.skipFrame {
			c.Session.DemoTime += c.Session.FrameTime
		}
		c.skipFrame = false
	}

	// a -dump run uses the frame clock, not the wall clock
	if dump.Active() {
		c.Session.RealTime += c.Session.FrameTime
	} else {
		c.Session.RealTime = sys.Seconds()
	}

	if c.Game.Paused == 0 {
		c.Game.Time += c.Session.FrameTime
		c.Game.ServerTime += c.Session.FrameTime
		c.Game.Stats[protocol.StatTime] = int(c.Game.ServerTime * 1000)
		c.Game.GameTime += c.Session.FrameTime
	}

	if c.Session.DemoPlayback {
		c.Game.GameTime = c.Session.actualDemoTime - c.Session.demoTimeOffset
	}

	return true
}

// Update runs the commands and the network and builds the scene of the
// frame.
func (c *Client) Update() {
	// process console commands
	cmd.Execute()

	// fetch results from server
	c.readPackets()

	if c.Session.mvdPlayback {
		c.mvdInterpolate()
	}

	// process stuffed commands
	cmd.ServerBuffer.Execute()

	if !c.Session.DemoPlayback || c.Session.mvdPlayback {
		c.Game.viewAngles = c.mouse.Angles()
	}

	if c.Session.Conn != nil {
		c.runConnection()
		c.sendChunkedDownloadRequests()
		if c.Game.Spectator != 0 {
			var cmd protocol.UserCmd
			c.camTrack(&cmd)
		}
	} else if c.Session.mvdPlayback {
		frame := &c.Game.Frames[c.Session.NetChan.OutgoingSequence&protocol.UpdateMask]
		cmd := &frame.cmd
		frame.sentTime = c.Session.RealTime
		frame.receivedTime = -1

		c.baseMove(cmd)

		// if we are spectator, try autocam
		if c.Game.Spectator != 0 {
			c.camTrack(cmd)
		}

		c.finishMove(cmd)
		c.camFinishMove(cmd)

		c.Session.NetChan.OutgoingSequence++
	}

	c.teamplayFrame()

	if c.Session.State >= onServer { // !!! Tonik
		c.camSetViewPlayer()

		// Set up prediction for other players
		c.setUpPlayerPrediction(false)

		// do client side motion prediction
		c.predictMove()

		// Set up prediction for other players
		c.setUpPlayerPrediction(true)

		// build a refresh entity list
		c.emitEntities()
	}

	c.dumpFrame()
}

// EndFrame is what follows the drawing: lights, sound and the match
// tools.
func (c *Client) EndFrame() {
	c.decayLights()

	// update audio
	listener := sound.Listener{World: c.Game.WorldModel, FrameTime: c.Session.FrameTime}
	if c.Session.State == Active {
		listener.Origin = c.renderer.ViewOrigin
		listener.Right = c.renderer.ViewRight
	}
	c.mixer.Update(&listener)

	c.matchFrame()

	if c.movieCapturing() {
		c.movieFinishFrame()
	}

	c.Session.FrameCount++

	c.FPSCount++
}

// Shutdown takes the client down at exit and writes the configuration.
func (c *Client) Shutdown() {
	c.Disconnect()
	c.writeConfiguration()
	c.shutdownEntities()
	c.renderer.ShutdownSkins()
	c.mixer.Shutdown()
	c.shutdownTeamplay()
	c.logShutdown()
	c.basePalette = nil
	c.colormap = nil
	c.renderer.Wad = nil
}

func (c *Client) flatShootCommand() {
	var vec, vec1 qmath.Vec3
	var color [3]float32

	if qtext.Argc() != 4 {
		console.Printf("Usage: r_drawflat_shoot [r] [g] [b], colors should be in range of 0 to 1\n")
		return
	}

	if c.Game.WorldModel == nil {
		console.Printf("No map loaded, can't set surface color\n")
		return
	}

	color[0] = float32(qtext.Bound(0, qtext.Atof(qtext.Argv(1)), 1))
	color[1] = float32(qtext.Bound(0, qtext.Atof(qtext.Argv(2)), 1))
	color[2] = float32(qtext.Bound(0, qtext.Atof(qtext.Argv(3)), 1))

	mod := c.Game.WorldModel
	qmath.AngleVectors(c.Scene.View.Angles, &vec1, nil, nil)

	vec = qmath.MA(c.Scene.View.Origin, 10000.0, vec1)

	trace := c.moveState.TraceLine(&c.Scene.View.Origin, &vec)

	render.FlatShotSurfaces(mod, &trace, func(surface *model.Surface) {
		surface.IsDrawFlat = 1
		surface.Color[0] = color[0]
		surface.Color[1] = color[1]
		surface.Color[2] = color[2]

		render.UpdateFlatSurface(mod, surface)
	})
}

func (c *Client) flatShootUnsetCommand() {
	var vec, vec1 qmath.Vec3

	if c.Game.WorldModel == nil {
		console.Printf("No map loaded, can't set surface color\n")
		return
	}

	mod := c.Game.WorldModel
	qmath.AngleVectors(c.Scene.View.Angles, &vec1, nil, nil)

	vec = qmath.MA(c.Scene.View.Origin, 10000.0, vec1)

	trace := c.moveState.TraceLine(&c.Scene.View.Origin, &vec)

	render.FlatShotSurfaces(mod, &trace, func(surface *model.Surface) {
		surface.IsDrawFlat = 0

		render.UpdateFlatSurface(mod, surface)
	})
}
