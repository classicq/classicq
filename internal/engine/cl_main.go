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

// cl_main.c -- client main loop

var cfg_legacy_exec = cvar.Var{Name: "cfg_legacy_exec", Default: "1"}
var cfg_legacy_write = cvar.Var{Name: "cfg_legacy_write", Default: "0"}
var rcon_password = cvar.Var{Name: "rcon_password", Default: ""}
var rcon_address = cvar.Var{Name: "rcon_address", Default: ""}

var con_clearnotify = cvar.Var{Name: "con_clearnotify", Default: "1"}

var cl_timeout = cvar.Var{Name: "cl_timeout", Default: "60"}

var cl_shownet = cvar.Var{Name: "cl_shownet", Default: "0"} // can be 0, 1, or 2

var cl_sbar = cvar.Var{Name: "cl_sbar", Default: "0", Flags: cvar.Archive}
var cl_hudswap = cvar.Var{Name: "cl_hudswap", Default: "0", Flags: cvar.Archive}
var cl_maxfps = cvar.Var{Name: "cl_maxfps", Default: "616", Flags: cvar.Archive}

var cl_predictPlayers = cvar.Var{Name: "cl_predictPlayers", Default: "1"}
var cl_solidPlayers = cvar.Var{Name: "cl_solidPlayers", Default: "1"}

var localid = cvar.Var{Name: "localid", Default: ""}

var cl_deadbodyfilter = cvar.Var{Name: "cl_deadbodyFilter", Default: "0"}
var cl_gibfilter = cvar.Var{Name: "cl_gibFilter", Default: "0"}
var cl_muzzleflash = cvar.Var{Name: "cl_muzzleflash", Default: "1"}
var cl_rocket2grenade = cvar.Var{Name: "cl_r2g", Default: "1"}
var cl_demospeed = cvar.Var{Name: "cl_demospeed", Default: "1"}
var cl_staticsounds = cvar.Var{Name: "cl_staticSounds", Default: "1"}
var cl_trueLightning = cvar.Var{Name: "cl_trueLightning", Default: "1"}
var cl_parseWhiteText = cvar.Var{Name: "cl_parseWhiteText", Default: "1"}
var cl_filterdrawviewmodel = cvar.Var{Name: "cl_filterdrawviewmodel", Default: "0"}
var cl_oldPL = cvar.Var{Name: "cl_oldPL", Default: "0"}
var cl_demoPingInterval = cvar.Var{Name: "cl_demoPingInterval", Default: "5"}
var cl_chatsound = cvar.Var{Name: "cl_chatsound", Default: "1"}
var qtv_chatprefix = cvar.Var{Name: "qtv_chatprefix", Default: "$[QTV$] "}
var qtv_gamechatprefix = cvar.Var{Name: "qtv_gamechatprefix", Default: "$[QTV>game$] "}
var qtv_skipchained = cvar.Var{Name: "qtv_skipchained", Default: "1"}
var cl_confirmquit = cvar.Var{Name: "cl_confirmquit", Default: "0"}
var default_fov = cvar.Var{Name: "default_fov", Default: "0"}
var qizmo_dir = cvar.Var{Name: "qizmo_dir", Default: "qizmo"}

var cl_floodprot = cvar.Var{Name: "cl_floodprot", Default: "0"}
var cl_fp_messages = cvar.Var{Name: "cl_fp_messages", Default: "4"}
var cl_fp_persecond = cvar.Var{Name: "cl_fp_persecond", Default: "4"}
var cl_cmdline = cvar.Var{Name: "cl_cmdline", Default: "", Flags: cvar.ROM}
var cl_useproxy = cvar.Var{Name: "cl_useproxy", Default: "0"}

var net_maxfps = cvar.Var{Name: "net_maxfps", Default: "0"}
var net_lag = cvar.Var{Name: "net_lag", Default: "0"}
var net_lag_ezcheat = cvar.Var{Name: "net_lag_ezcheat", Default: "0"}

var cl_imitate_client = cvar.Var{Name: "cl_imitate_client", Default: "none"}
var cl_imitate_os = cvar.Var{Name: "cl_imitate_os", Default: "none"}

var cl_model_bobbing = cvar.Var{Name: "cl_model_bobbing", Default: "0"}
var cl_nolerp = cvar.Var{Name: "cl_nolerp", Default: "0"}

var r_rocketlight = cvar.Var{Name: "r_rocketLight", Default: "1"}
var r_rocketlightcolor = cvar.Var{Name: "r_rocketLightColor", Default: "0"}
var r_explosionlightcolor = cvar.Var{Name: "r_explosionLightColor", Default: "0"}
var r_explosionlight = cvar.Var{Name: "r_explosionLight", Default: "1"}
var r_flagcolor = cvar.Var{Name: "r_flagColor", Default: "0"}
var r_lightflicker = cvar.Var{Name: "r_lightflicker", Default: "0"}
var r_rockettrail = cvar.Var{Name: "r_rocketTrail", Default: "3"}
var r_grenadetrail = cvar.Var{Name: "r_grenadeTrail", Default: "1"}
var r_powerupglow = cvar.Var{Name: "r_powerupGlow", Default: "1"}

// info mirrors
var password = cvar.Var{Name: "password", Default: "", Flags: cvar.UserInfo}
var spectator = cvar.Var{Name: "spectator", Default: "0", Flags: cvar.UserInfo}
var name = cvar.Var{Name: "name", Default: "unnamed", Flags: cvar.Archive | cvar.UserInfo}
var team = cvar.Var{Name: "team", Default: "icq", Flags: cvar.Archive | cvar.UserInfo}
var topcolor = cvar.Var{Name: "topcolor", Default: "1", Flags: cvar.Archive | cvar.UserInfo}
var bottomcolor = cvar.Var{Name: "bottomcolor", Default: "6", Flags: cvar.Archive | cvar.UserInfo}
var skin = cvar.Var{Name: "skin", Default: "", Flags: cvar.Archive | cvar.UserInfo}
var rate = cvar.Var{Name: "rate", Default: "50000", Flags: cvar.Archive | cvar.UserInfo}
var msg = cvar.Var{Name: "msg", Default: "1", Flags: cvar.Archive | cvar.UserInfo}
var noaim = cvar.Var{Name: "noaim", Default: "0", Flags: cvar.Archive | cvar.UserInfo}
var w_switch = cvar.Var{Name: "w_switch", Default: "", Flags: cvar.Archive | cvar.UserInfo}
var b_switch = cvar.Var{Name: "b_switch", Default: "", Flags: cvar.Archive | cvar.UserInfo}

func (c *Client) net_maxfps_callback(v *cvar.Var, str string) bool {
	value := qtext.ParseFloat(str)
	maxfps := c.cl.maxfps
	if maxfps == 0 {
		maxfps = 72
	}
	if value != 0 && value < maxfps {
		maxfps = value
	}
	if maxfps < 30 {
		maxfps = 30
	}
	if c.cls.netqw != nil {
		NetQW_SetFPS(c.cls.netqw, uint(maxfps))
	}
	return false
}

func (c *Client) net_lag_callback(v *cvar.Var, str string) bool {
	value := qtext.ParseFloat(str)
	if c.cls.netqw != nil {
		NetQW_SetLag(c.cls.netqw, uint(value*1000))
	}
	return false
}

func (c *Client) net_lag_ezcheat_callback(v *cvar.Var, str string) bool {
	value := qtext.ParseFloat(str)
	if c.cls.netqw != nil {
		NetQW_SetLagEzcheat(c.cls.netqw, qmath.Btoi(value != 0))
	}
	return false
}

const (
	CLIENT_CLASSICQ = iota
	CLIENT_EZQUAKE_1144
	CLIENT_EZQUAKE_1517
	CLIENT_EZQUAKE_1_8_2
	CLIENT_FUHQUAKE_0_31_675
)

var validclientnames = []string{
	"none",
	"ezquake-1144",
	"ezquake-1517",
	"ezquake-1.8.2",
	"FuhQuake-0.31-675",
}

var fversion_clientnames = []string{
	"classicQ v" + version.Number,
	"ezQuake version 1144",
	"ezQuake version 1517",
	"ezQuake 1.8.2 stable (build 2029)",
	"FuhQuake version 0.31 (build 675)",
}

var validosnames = []string{
	"none",
	"Cygwin",
	"Linux",
	"MorphOS",
	"Win32",
}

var fversion_osnames = []string{
	version.Platform,
	"Cygwin",
	"Linux",
	"MorphOS",
	"Win32",
}

func (c *Client) cl_imitate_client_callback(v *cvar.Var, str string) bool {
	i := 0
	for ; i < len(validclientnames); i++ {
		if qtext.CompareFold(validclientnames[i], str) == 0 {
			break
		}
	}

	if i == len(validclientnames) {
		console.Printf("Client name \"%s\" is invalid. Valid client names are:\n", str)
		for i := 0; i < len(validclientnames); i++ {
			console.Printf(" - %s\n", validclientnames[i])
		}
		return true
	}

	if qtext.CompareFold(str, validclientnames[c.imitatedclientnum]) == 0 {
		return false
	}

	c.imitatedclientnum = i

	c.CL_InitClientVersionInfo()

	console.Printf("Client information will be updated after (re)connecting to a server.\n")

	return false
}

func (c *Client) cl_imitate_os_callback(v *cvar.Var, str string) bool {
	i := 0
	for ; i < len(validosnames); i++ {
		if qtext.CompareFold(validosnames[i], str) == 0 {
			break
		}
	}

	if i == len(validosnames) {
		console.Printf("OS name \"%s\" is invalid. Valid OS names are:\n", str)
		for i := 0; i < len(validosnames); i++ {
			console.Printf(" - %s\n", validosnames[i])
		}
		return true
	}

	c.imitatedosnum = i

	return false
}

var emodel_name = "emodel"
var pmodel_name = "pmodel"

// Called with every model file before it is parsed.
func (c *Client) CL_ModelFileLoaded(name string, data []byte) {
	c.FMod_CheckModel(name, data, len(data))

	// the server compares the player and eyes models with its own
	var key string
	switch name {
	case "progs/player.mdl":
		key = pmodel_name
	case "progs/eyes.mdl":
		key = emodel_name
	default:
		return
	}
	if len(data) < 4 || binary.LittleEndian.Uint32(data) != model.AliasMagic {
		return
	}

	crc := checksum.CRC(data)
	st := fmt.Sprintf("%d", int(crc))
	c.cls.userinfo = protocol.InfoSet(c.cls.userinfo, key, st, protocol.MaxInfoString)

	if c.cls.state >= ca_connected {
		if c.cls.netqw != nil {
			st = fmt.Sprintf("%csetinfo %s %d", protocol.ClcStringCmd, key, int(crc))

			if len(st) < 128 {
				NetQW_AppendReliableBuffer(c.cls.netqw, append([]byte(st), 0))
			}
		}
	}
}

//============================================================================

func (c *Client) CL_Macro_ConnectionType() string {
	var s string
	if c.cls.state < ca_connected {
		s = "disconnected"
	} else if c.cl.spectator != 0 {
		s = "spectator"
	} else {
		s = "player"
	}
	return qtext.Truncate(s, 16)
}

func (c *Client) CL_Macro_Demoplayback() string {
	var s string
	if c.cls.mvdplayback {
		s = "mvdplayback"
	} else if c.cls.demoplayback {
		s = "qwdplayback"
	} else {
		s = "0"
	}
	return qtext.Truncate(s, 16)
}

func (c *Client) CL_Macro_Serverstatus() string {
	var s string
	if c.cls.state < ca_connected {
		s = "disconnected"
	} else if c.cl.standby {
		s = "standby"
	} else {
		s = "normal"
	}
	return qtext.Truncate(s, 16)
}

func (c *Client) CL_ClientState() int {
	return int(c.cls.state)
}

func (c *Client) CL_MakeActive() {
	c.cls.state = ca_active
	if c.cls.demoplayback {
		c.host_skipframe = true
		c.demostarttime = c.cls.demotime
	}

	if !c.cls.demoplayback {
		c.renderer.SetCaption(fmt.Sprintf("classicQ: %s", c.cls.servername))
	}

	console.ClearNotify()
	c.TP_ExecTrigger("f_spawn")
	c.Ignore_PostNewMap()

	if input.KeyDest == input.DestGame {
		c.renderer.SetMouseGrab(1)
	}
}

// Cvar system calls this when a CVAR_USERINFO cvar changes
func (c *Client) CL_UserinfoChanged(key, str string) {
	s := TP_ParseFunChars(str, false)

	if s != protocol.InfoValue(c.cls.userinfo, key) {
		c.cls.userinfo = protocol.InfoSet(c.cls.userinfo, key, s, protocol.MaxInfoString)

		if c.cls.state >= ca_connected {
			if c.cls.netqw != nil {
				buf := fmt.Sprintf("%csetinfo \"%s\" \"%s\"\n", protocol.ClcStringCmd, key, s)
				if len(buf) < 1400 {
					NetQW_AppendReliableBuffer(c.cls.netqw, append([]byte(buf), 0))
				}
			}
		}
	}
}

func (c *Client) CL_BeginServerConnect() {
	c.Ruleset_Activate()

	c.cls.netqw = NetQW_Create(c.cls.servername, c.cls.userinfo, uint16(sys.Rand()&0xffff), protocol.FTEXSupported, c.mouse)
	if c.cls.netqw != nil {
		console.Printf("Connecting to %s...\n", c.cls.servername)
		NetQW_SetLag(c.cls.netqw, uint(net_lag.Float()*1000))
		NetQW_SetLagEzcheat(c.cls.netqw, qmath.Btoi(net_lag_ezcheat.Float() != 0))
	} else {
		console.Printf("Unable to create connection\n")
	}

	// This is currently needed for /packet to work.
	if !netchan.ResolveAddr(c.cls.servername, &c.cls.server_adr) {
		console.Printf("Bad server address\n")
		return
	}

	if !netchan.OpenSocket(netchan.ClientSide, c.cls.server_adr.Type) {
		console.Printf("Unable to create socket\n")
		return
	}
}

func (c *Client) CL_Connect_f() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <server>\n", qtext.Argv(0))
		return
	}

	proxy := cl_useproxy.Float() != 0 && c.CL_ConnectedToProxy()

	if proxy {
		cmd.AddText(fmt.Sprintf("say ,connect %s", qtext.Argv(1)))
	} else {
		c.Host_EndGame()
		c.cls.servername = qtext.Truncate(qtext.Argv(1), qtext.MaxOSPath)
		c.CL_BeginServerConnect()
	}
}

func (c *Client) CL_ConnectedToProxy() bool {
	qizmo_aliases := []string{"ezcomp", "ezcomp2", "ezcomp3", "f_sens", "f_fps", "f_tj", "f_ta"}

	if c.cls.state < ca_active {
		return false
	}

	for _, s := range qizmo_aliases {
		alias := cmd.FindAlias(s)
		if alias == nil || alias.Flags&cmd.AliasServer == 0 {
			return false
		}
	}

	return true
}

func (c *Client) CL_Join_f() {
	if c.cls.demoplayback {
		console.Printf("Playing a demo, can't join.\n")
		return
	}

	proxy := cl_useproxy.Float() != 0 && c.CL_ConnectedToProxy()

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
	} else if c.cl.z_ext&protocol.ZExtJoinObserve != 0 {
		cmd.AddText("cmd join\n")
	} else if proxy {
		cmd.AddText("say ,reconnect\n")
	} else {
		cmd.AddText("reconnect\n")
	}
}

func (c *Client) CL_Observe_f() {
	if c.cls.demoplayback {
		console.Printf("Playing a demo, can't observe.\n")
		return
	}

	proxy := cl_useproxy.Float() != 0 && c.CL_ConnectedToProxy()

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
	} else if c.cl.z_ext&protocol.ZExtJoinObserve != 0 {
		cmd.AddText("cmd observe\n")
	} else if proxy {
		cmd.AddText("say ,reconnect\n")
	} else {
		cmd.AddText("reconnect\n")
	}
}

func CL_QTVPlay_f() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <stream>\n", qtext.Argv(0))
		return
	}

	buf := qtext.Truncate(fmt.Sprintf("alias f_qtv \"say .qtv %s\"; connect $sb_qtv_proxy\n", qtext.Argv(1)), 512)
	cmd.AddText(buf)
}

func CL_DNS_f() {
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

func (c *Client) CL_ClearState() {
	c.mixer.StopAll()

	console.DPrintf("Clearing memory\n")

	c.CL_CleanupActiveDownload(false)
	c.cls.downloadtype = dl_none
	c.cls.downloadnumber = 0

	c.CL_ClearTEnts()
	c.CL_ClearScene()
	c.CL_FreeStatics()

	// wipe the entire cl structure
	c.cl = clientState_t{}
	c.mixer.ViewEntity = c.cl.playernum + 1

	c.cls.netchan.Message.Clear()

	// clear other arrays
	c.cl_scene.ActiveLights = [render.MaxLights / 32]uint32{}
	c.cl_scene.LightStyles = [protocol.MaxLightStyles]render.LightStyle{}
	c.cl_entities = [CL_MAX_EDICTS]centity_t{}

	// make sure no centerprint messages are left from previous level
	c.scr_centertime_off = 0

	c.renderer.ClearMap()
	c.renderer.ClearEfrags()
}

// Sends a disconnect message to the server
// This is also called on a host error, so it shouldn't cause any errors
func (c *Client) CL_Disconnect() {
	c.cl.teamfortress = false
	c.cls.ftexsupported = 0
	c.cls.fte2supported = 0
	c.cls.mvdprotocolextensions1 = 0

	c.renderer.SetCaption("classicQ")

	// stop sounds (especially looping!)
	c.mixer.StopAll()

	c.MT_Disconnect()

	if c.cls.demorecording && c.cls.state != ca_disconnected {
		c.CL_Stop_f()
	}

	if c.cls.demoplayback {
		c.CL_StopPlayback()
	} else if c.cls.state != ca_disconnected {
		final := []byte{protocol.ClcStringCmd, 'd', 'r', 'o', 'p', 0}
		c.cls.netchan.Transmit(final)
		c.cls.netchan.Transmit(final)
		c.cls.netchan.Transmit(final)
	}

	c.cls.netchan = netchan.Chan{}
	c.cls.server_adr = sys.Addr{}
	c.cls.state = ca_disconnected

	c.renderer.SetMouseGrab(0)

	if c.cls.netqw != nil {
		NetQW_Delete(c.cls.netqw)
		c.cls.netqw = nil
	}

	c.Cam_Reset()

	c.CL_CleanupActiveDownload(false)
	c.cls.downloadtype = dl_none
	c.cls.downloadnumber = 0

	c.CL_StopUpload()
	cmd.DeleteServerAliases()

	// Restore the rate if it has been overridden by the server
	if protocol.InfoValue(c.cls.userinfo, "rate") != rate.String() {
		c.CL_UserinfoChanged("rate", rate.String())
	}
}

func (c *Client) Host_EndGame() {
	c.CL_Disconnect()

	// clear disconnect messages from loopback
	netchan.ClearLoopback()
}

func (c *Client) CL_Disconnect_f() {
	c.cl.intermission = 0
	c.Host_EndGame()
}

// The server is changing levels
func (c *Client) CL_Reconnect_f() {
	if c.cls.download != nil { // don't change when downloading
		return
	}

	c.mixer.StopAll()

	if c.cls.state == ca_connected {
		console.Printf("reconnecting...\n")
		if c.cls.netqw != nil {
			NetQW_AppendReliableBuffer(c.cls.netqw, []byte{protocol.ClcStringCmd, 'n', 'e', 'w', 0})
		}
		return
	}

	if c.cls.servername == "" {
		console.Printf("No server to reconnect to.\n")
		return
	}

	c.Host_EndGame()
	c.CL_BeginServerConnect()
}

// the leading int of the current network message, as C reads it in place
func (c *Client) cl_net_message_id() int32 {
	return int32(binary.LittleEndian.Uint32(c.cl_net_message.Data[:4]))
}

// Responses to broadcasts, etc
func (c *Client) CL_ConnectionlessPacket() {
	c.cl_net_message.BeginReading()
	c.cl_net_message.ReadInt32() // skip the -1

	kind := c.cl_net_message.ReadUint8()
	if c.cl_net_message.BadRead {
		return // runt packet
	}

	switch kind {
	case protocol.A2CClientCommand: // remote command from gui front end
		console.Printf("%s: client command\n", c.cl_net_from.String())

		if !c.cl_net_from.IsLocal() {
			console.Printf("Command packet from remote host.  Ignored.\n")
			return
		}

		cmdtext := qtext.Truncate(c.cl_net_message.ReadString(), 2048)

		s := strings.Trim(c.cl_net_message.ReadString(), " \t\n\v\f\r")

		if !c.allowremotecmd && (localid.String() == "" || localid.String() != s) {
			if localid.String() == "" {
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
					s, localid.String())
				console.Printf("===========================\n")
				localid.Set("")
			}
		} else {
			cmd.AddText(cmdtext)
			cmd.AddText("\n")
			c.allowremotecmd = false
		}

	case protocol.A2CPrint: // print command from somewhere
		remaining := c.cl_net_message.Size - c.cl_net_message.ReadPos
		if remaining >= 6 && string(c.cl_net_message.Data[c.cl_net_message.ReadPos:c.cl_net_message.ReadPos+6]) == "\\chunk" {
			c.cl_net_message.ReadPos += 6
			c.CL_ParseChunkedDownloadOOB()
			break
		}
		console.Printf("%s: print\n", c.cl_net_from.String())
		console.Printf("%s", c.cl_net_message.ReadString())

	case protocol.SvcDisconnect:
		if c.cls.demoplayback {
			console.Printf("\n======== End of demo ========\n\n")
			c.Host_EndGame()
			panic(qerr.Abort{})
		}
	}
}

func (c *Client) CL_DoNetQWStuff() {
	var startframe, numframes uint

	NetQW_GenerateFrames(c.cls.netqw)
	NetQW_CopyFrames(c.cls.netqw, &c.cl.frames, &c.cls.netchan.OutgoingSequence, &startframe, &numframes)

	for numframes != 0 {
		c.Cam_FinishMove(&c.cl.frames[startframe].cmd)

		if c.cls.demorecording {
			c.CL_WriteDemoCmd(&c.cl.frames[startframe].cmd)
		}

		startframe++
		startframe &= protocol.UpdateMask
		numframes--
	}
}

// Handles playback of demos, on top of NET_ code
func (c *Client) CL_GetMessage() bool {
	if runtime.GOOS == "windows" {
		CL_CheckQizmoCompletion()
	}

	if c.cls.demoplayback {
		return c.CL_GetDemoMessage()
	}

	if c.cls.netqw != nil {
		if !c.cls.extensionsqueried {
			if NetQW_GetExtensions(c.cls.netqw, &c.cls.ftexsupported) {
				c.cls.extensionsqueried = true
			}
		}

		size := NetQW_GetPacketLength(c.cls.netqw)
		if size != 0 {
			if size > uint(len(c.cl_net_message_buffer)) {
				size = uint(len(c.cl_net_message_buffer))
			}

			p := NetQW_GetPacketData(c.cls.netqw)
			copy(c.cl_net_message_buffer[:], p[:size])
			NetQW_FreePacket(c.cls.netqw)

			c.cl_net_message.Init(c.cl_net_message_buffer[:])
			c.cl_net_message.Size = int(size)

			if c.cls.state == ca_disconnected {
				c.cls.state = ca_connected
			}

			c.CL_DoNetQWStuff()

			return true
		}
	}

	return false
}

func (c *Client) CL_ReadPackets() {
	// Check connectionless messages (such as rcon) over the non-game socket
	for netchan.Receive(netchan.ClientSide, &c.cl_net_message, &c.cl_net_from) {
		if c.cl_net_message_id() == -1 {
			c.CL_ConnectionlessPacket()
		}
	}

	for c.CL_GetMessage() {
		// remote command packet
		if c.cl_net_message_id() == -1 {
			c.CL_ConnectionlessPacket()
			continue
		}

		if c.cl_net_message.Size < 8 && !c.cls.mvdplayback {
			console.DPrintf("%s: Runt packet\n", c.cl_net_from.String())
			continue
		}

		if c.cls.mvdplayback {
			c.cl_net_message.BeginReading()
		} else {
			c.cl_net_message.BeginReading()
			c.cls.netchan.IncomingSequence = c.cl_net_message.ReadInt32() & 0x7fffffff
			c.cls.netchan.IncomingAcknowledged = c.cl_net_message.ReadInt32() & 0x7fffffff
		}

		c.CL_ParseServerMessage()
	}
}

//=============================================================================

func CL_SaveArgv(argv []string) {
	saved_args := ""
	total_length := 0
	first := true

	for _, arg := range argv {
		if arg == "" {
			continue
		}

		if !first && total_length+1 < 512 {
			saved_args += " "
			total_length++
		}
		first = false

		length := len(arg)
		if total_length+length < 512 {
			saved_args += arg
			total_length += length
		}
	}

	cl_cmdline.ForceSet(saved_args)
}

func (c *Client) CL_CvarInit() {
	cvar.OnUserinfo = c.CL_UserinfoChanged
	cvar.Validate = c.Ruleset_ValidateCvarChange
	cmd.FrameTime = func() float64 { return c.cls.frametime }
	cmd.ServerCommand = c.CL_CheckServerCommand
	cmd.Forward = c.Cmd_ForwardToServer

	scr_allowsnap.OnChange = c.OnChange_scr_allowsnap
	net_maxfps.OnChange = c.net_maxfps_callback
	net_lag.OnChange = c.net_lag_callback
	net_lag_ezcheat.OnChange = c.net_lag_ezcheat_callback
	cl_imitate_client.OnChange = c.cl_imitate_client_callback
	cl_imitate_os.OnChange = c.cl_imitate_os_callback

	cvar.SetGroup(cvar.GroupChat)
	cvar.Register(&cl_parseWhiteText)
	cvar.Register(&cl_chatsound)
	cvar.Register(&qtv_chatprefix)
	cvar.Register(&qtv_gamechatprefix)
	cvar.Register(&qtv_skipchained)
	cvar.Register(&cl_floodprot)
	cvar.Register(&cl_fp_messages)
	cvar.Register(&cl_fp_persecond)

	cvar.SetGroup(cvar.GroupScreen)
	cvar.Register(&cl_shownet)

	cvar.SetGroup(cvar.GroupSbar)
	cvar.Register(&cl_sbar)
	cvar.Register(&cl_hudswap)

	cvar.SetGroup(cvar.GroupViewModel)
	cvar.Register(&cl_filterdrawviewmodel)

	cvar.SetGroup(cvar.GroupEyeCandy)
	cvar.Register(&cl_model_bobbing)
	cvar.Register(&cl_nolerp)
	cvar.Register(&cl_maxfps)
	cvar.Register(&cl_deadbodyfilter)
	cvar.Register(&cl_gibfilter)
	cvar.Register(&cl_muzzleflash)
	cvar.Register(&cl_rocket2grenade)
	cvar.Register(&render.ExplosionType)
	cvar.Register(&r_lightflicker)
	cvar.Register(&r_rockettrail)
	cvar.Register(&r_grenadetrail)
	cvar.Register(&r_powerupglow)
	cvar.Register(&r_rocketlight)
	cvar.Register(&r_explosionlight)
	cvar.Register(&r_rocketlightcolor)
	cvar.Register(&r_explosionlightcolor)
	cvar.Register(&r_flagcolor)
	cvar.Register(&cl_trueLightning)

	cvar.SetGroup(cvar.GroupDemo)
	cvar.Register(&cl_demospeed)
	cvar.Register(&cl_demoPingInterval)
	cvar.Register(&qizmo_dir)

	cvar.SetGroup(cvar.GroupSound)
	cvar.Register(&cl_staticsounds)

	cvar.SetGroup(cvar.GroupUserInfo)
	cvar.Register(&team)
	cvar.Register(&spectator)
	cvar.Register(&skin)
	cvar.Register(&rate)
	cvar.Register(&noaim)
	cvar.Register(&name)
	cvar.Register(&msg)
	cvar.Register(&topcolor)
	cvar.Register(&bottomcolor)
	cvar.Register(&w_switch)
	cvar.Register(&b_switch)

	cvar.SetGroup(cvar.GroupView)
	cvar.Register(&default_fov)

	cvar.SetGroup(cvar.GroupNetwork)
	cvar.Register(&cl_predictPlayers)
	cvar.Register(&cl_solidPlayers)
	cvar.Register(&cl_oldPL)
	cvar.Register(&cl_timeout)
	cvar.Register(&cl_useproxy)
	cvar.Register(&net_maxfps)
	cvar.Register(&net_lag)
	cvar.Register(&net_lag_ezcheat)

	cvar.SetGroup(cvar.GroupConsole)
	cvar.Register(&con_clearnotify)

	cvar.SetGroup(cvar.GroupNone)
	cvar.Register(&password)
	cvar.Register(&rcon_password)
	cvar.Register(&rcon_address)
	cvar.Register(&localid)
	cvar.Register(&cvar.WarnCmd)
	cvar.Register(&cl_cmdline)
	cvar.ResetGroup()

	cvar.Register(&cl_confirmquit)

	cvar.Register(&cl_imitate_client)
	cvar.Register(&cl_imitate_os)

	cvar.Register(&render.FlatEnable)
	cvar.Register(&render.FlatFloorsCeilings)
	cvar.Register(&render.FlatSlopes)
	cvar.Register(&render.FlatWalls)

	cmd.AddLegacy("demotimescale", "cl_demospeed")
	cmd.AddLegacy("cl_fakeshaft", "cl_trueLightning")

	c.CL_InitCommands()

	cmd.AddCommand("r_drawflat", c.renderer.FlatCommand)
	cmd.AddCommand("r_drawflat_shoot", c.R_DrawFlatShoot_f)
	cmd.AddCommand("r_drawflat_shoot_unset", c.R_DrawFlatShootUnset_f)
	cmd.AddCommand("r_drawflat_set", c.renderer.FlatSetCommand)
	cmd.AddCommand("r_drawflat_unset", c.renderer.FlatUnsetCommand)
	cmd.AddCommand("r_drawflat_writeconfig", c.renderer.FlatWriteConfig)
	cmd.AddCommand("disconnect", c.CL_Disconnect_f)
	cmd.AddCommand("connect", c.CL_Connect_f)
	cmd.AddCommand("join", c.CL_Join_f)
	cmd.AddCommand("observe", c.CL_Observe_f)
	cmd.AddCommand("qtvplay", CL_QTVPlay_f)
	cmd.AddCommand("dns", CL_DNS_f)
	cmd.AddCommand("reconnect", c.CL_Reconnect_f)
	cmd.AddMacro("connectiontype", c.CL_Macro_ConnectionType)
	cmd.AddMacro("demoplayback", c.CL_Macro_Demoplayback)
	cmd.AddMacro("matchstatus", c.CL_Macro_Serverstatus)
}

func (c *Client) CL_InitClientVersionInfo() {
	c.cls.userinfo = protocol.InfoRemove(c.cls.userinfo, "*FuhQuake")
	c.cls.userinfo = protocol.InfoRemove(c.cls.userinfo, "*client")
	c.cls.userinfo = protocol.InfoRemove(c.cls.userinfo, "*Fodquake")
	c.cls.userinfo = protocol.InfoRemove(c.cls.userinfo, "*classicQ")

	if c.imitatedclientnum == CLIENT_EZQUAKE_1144 {
		c.cls.userinfo = protocol.InfoSetStar(c.cls.userinfo, "*client", "ezQuake 1144", protocol.MaxInfoString)
	} else if c.imitatedclientnum == CLIENT_EZQUAKE_1517 {
		c.cls.userinfo = protocol.InfoSetStar(c.cls.userinfo, "*client", "ezQuake 1517", protocol.MaxInfoString)
	} else if c.imitatedclientnum == CLIENT_EZQUAKE_1_8_2 {
		c.cls.userinfo = protocol.InfoSetStar(c.cls.userinfo, "*client", "ezQuake 2029", protocol.MaxInfoString)
	} else if c.imitatedclientnum == CLIENT_FUHQUAKE_0_31_675 {
		c.cls.userinfo = protocol.InfoSetStar(c.cls.userinfo, "*FuhQuake", "0.31", protocol.MaxInfoString)
	} else {
		c.cls.userinfo = protocol.InfoSetStar(c.cls.userinfo, "*classicQ", version.Number, protocol.MaxInfoString)
	}
}

func (c *Client) CL_Init() {
	c.cl_net_message.Init(c.cl_net_message_buffer[:])

	c.cls.state = ca_disconnected
	c.cls.gamedirfile = fs.GameDirName
	c.cls.gamedir = fs.GameDir

	c.renderer.Wad = wad.Load("gfx.wad")

	FChecks_Init()

	c.host_basepal = fs.Load("gfx/palette.lmp")
	if c.host_basepal == nil {
		sys.Fatalf("Couldn't load gfx/palette.lmp")
	}
	c.FMod_CheckModel("gfx/palette.lmp", c.host_basepal, fs.FileSize)
	c.host_colormap = fs.Load("gfx/colormap.lmp")
	if c.host_colormap == nil {
		sys.Fatalf("Couldn't load gfx/colormap.lmp")
	}
	c.FMod_CheckModel("gfx/colormap.lmp", c.host_colormap, fs.FileSize)

	sys.Mkdir(fmt.Sprintf("%s/qw", fs.BaseDir))
	sys.Mkdir(fmt.Sprintf("%s/classicq", fs.BaseDir))

	c.V_Init()

	c.renderer.Init(c.host_basepal)
	c.cl_vidinitialised = true
	c.Image_Init()
	c.mixer.FileLoaded = func(name string, data []byte) {
		c.FMod_CheckModel(name, data, len(data))
	}
	c.mixer.ViewEntity = c.cl.playernum + 1
	c.mixer.NoDevice = c.renderer.NoDisplay // no SDL to open one with
	c.mixer.Init()

	c.cls.userinfo = protocol.InfoSetStar(c.cls.userinfo, "*z_ext", fmt.Sprintf("%d", protocol.ZExtSupported), protocol.MaxServerInfoString)

	c.CL_InitClientVersionInfo()

	if !c.CL_InitEnts() {
		sys.Fatalf("CL_InitEnts() failed\n")
	}
	c.CL_InitTEnts()

	c.MT_Init()
	c.CL_Demo_Init()
	c.Ignore_Init()
	c.Stats_Init()
	console.Printf("System sleep granularity: %d us\n", sys.CalibrateSleep()/time.Microsecond)
}

//============================================================================

func (c *Client) CL_BeginLocalConnection() {
	c.mixer.StopAll()

	// make sure we're not connected to an external server,
	// and demo playback is stopped
	if !c.com_serveractive {
		c.CL_Disconnect()
	}

	c.cl.worldmodel = nil
	c.renderer.ClearMap()

	if c.cls.state == ca_active {
		c.cls.state = ca_connected
	}
}

func (c *Client) CL_MinFrameTime() float64 {
	var fps float64

	if c.cls.timedemo || c.Movie_IsCapturing() {
		return 0
	}

	if c.cls.demoplayback {
		if cl_maxfps.Float() == 0 {
			return 0
		}
		fps = max(30.0, float64(cl_maxfps.Float()))
	} else {
		if cl_maxfps.Float() == 0 {
			return 0
		}
		fps = max(30.0, float64(cl_maxfps.Float()))
	}

	return 1 / fps
}

// CL_BeginFrame moves the clocks on by dt. A frame that comes too early is
// slept away instead and the result is false.
func (c *Client) CL_BeginFrame(dt float64) bool {
	c.cl_extratime += dt

	minframetime := c.CL_MinFrameTime()

	if c.cl_extratime < minframetime {
		sys.PreciseSleep(time.Duration((minframetime-c.cl_extratime)*1e6) * time.Microsecond)
		return false
	}

	c.cls.trueframetime = minframetime
	c.cl_extratime -= minframetime
	if c.cl_extratime > minframetime {
		c.cls.trueframetime += c.cl_extratime - minframetime
		c.cl_extratime = minframetime
	}

	c.cls.framedev = c.cl_extratime

	// Ugliest hack ever
	c.movementkey = sys.Rand()

	if c.Movie_IsCapturing() {
		c.cls.frametime = Movie_StartFrame()
	} else {
		c.cls.frametime = min(0.2, c.cls.trueframetime)
	}

	if c.cls.demoplayback {
		if c.cl.paused&PAUSED_DEMO != 0 {
			c.cls.frametime = 0
		} else if !c.cls.timedemo {
			c.cls.frametime *= float64(qtext.Bound(float32(0), cl_demospeed.Float(), float32(20)))
		}
		if !c.host_skipframe {
			c.cls.demotime += c.cls.frametime
		}
		c.host_skipframe = false
	}

	// a -dump run uses the frame clock, not the wall clock
	if dump.Active() {
		c.cls.realtime += c.cls.frametime
	} else {
		c.cls.realtime = sys.Seconds()
	}

	if c.cl.paused == 0 {
		c.cl.time += c.cls.frametime
		c.cl.servertime += c.cls.frametime
		c.cl.stats[protocol.StatTime] = int(c.cl.servertime * 1000)
		c.cl.gametime += c.cls.frametime
	}

	if c.cls.demoplayback {
		c.cl.gametime = c.cls.realactualdemotime - c.cls.demotimeoffset
	}

	return true
}

// CL_Update runs the commands and the network and builds the scene of the
// frame.
func (c *Client) CL_Update() {
	// process console commands
	cmd.Execute()

	// fetch results from server
	c.CL_ReadPackets()

	if c.cls.mvdplayback {
		c.MVD_Interpolate()
	}

	// process stuffed commands
	cmd.ServerBuffer.Execute()

	if !c.cls.demoplayback || c.cls.mvdplayback {
		c.cl.viewangles = c.mouse.Angles()
	}

	if c.cls.netqw != nil {
		c.CL_DoNetQWStuff()
		c.CL_SendChunkedDownloadRequests()
		if c.cl.spectator != 0 {
			var cmd protocol.UserCmd
			c.Cam_Track(&cmd)
		}
	} else if c.cls.mvdplayback {
		frame := &c.cl.frames[c.cls.netchan.OutgoingSequence&protocol.UpdateMask]
		cmd := &frame.cmd
		frame.senttime = c.cls.realtime
		frame.receivedtime = -1

		c.CL_BaseMove(cmd)

		// if we are spectator, try autocam
		if c.cl.spectator != 0 {
			c.Cam_Track(cmd)
		}

		c.CL_FinishMove(cmd)
		c.Cam_FinishMove(cmd)

		c.cls.netchan.OutgoingSequence++
	}

	c.TP_Frame()

	if c.cls.state >= ca_onserver { // !!! Tonik
		c.Cam_SetViewPlayer()

		// Set up prediction for other players
		c.CL_SetUpPlayerPrediction(false)

		// do client side motion prediction
		c.CL_PredictMove()

		// Set up prediction for other players
		c.CL_SetUpPlayerPrediction(true)

		// build a refresh entity list
		c.CL_EmitEntities()
	}

	c.Dump_Frame()
}

// CL_EndFrame is what follows the drawing: lights, sound and the match
// tools.
func (c *Client) CL_EndFrame() {
	c.CL_DecayLights()

	// update audio
	listener := sound.Listener{World: c.cl.worldmodel, FrameTime: c.cls.frametime}
	if c.cls.state == ca_active {
		listener.Origin = c.renderer.ViewOrigin
		listener.Right = c.renderer.ViewRight
	}
	c.mixer.Update(&listener)

	c.MT_Frame()

	if c.Movie_IsCapturing() {
		c.Movie_FinishFrame()
	}

	c.cls.framecount++

	c.fps_count++
}

//============================================================================

func (c *Client) CL_Shutdown() {
	c.CL_Disconnect()
	c.CL_WriteConfiguration()
	c.CL_ShutdownEnts()
	c.renderer.ShutdownSkins()
	c.mixer.Shutdown()
	c.TP_Shutdown()
	c.Log_Shutdown()
	c.host_basepal = nil
	c.host_colormap = nil
	c.renderer.Wad = nil
}

func (c *Client) R_DrawFlatShoot_f() {
	var vec, vec1 qmath.Vec3
	var color [3]float32

	if qtext.Argc() != 4 {
		console.Printf("Usage: r_drawflat_shoot [r] [g] [b], colors should be in range of 0 to 1\n")
		return
	}

	if c.cl.worldmodel == nil {
		console.Printf("No map loaded, can't set surface color\n")
		return
	}

	color[0] = float32(qtext.Bound(0, qtext.Atof(qtext.Argv(1)), 1))
	color[1] = float32(qtext.Bound(0, qtext.Atof(qtext.Argv(2)), 1))
	color[2] = float32(qtext.Bound(0, qtext.Atof(qtext.Argv(3)), 1))

	mod := c.cl.worldmodel
	qmath.AngleVectors(c.cl_scene.View.Angles, &vec1, nil, nil)

	vec = qmath.MA(c.cl_scene.View.Origin, 10000.0, vec1)

	trace := c.cl_pmove.TraceLine(&c.cl_scene.View.Origin, &vec)

	render.FlatShotSurfaces(mod, &trace, func(surface *model.Surface) {
		surface.IsDrawFlat = 1
		surface.Color[0] = color[0]
		surface.Color[1] = color[1]
		surface.Color[2] = color[2]

		render.UpdateFlatSurface(mod, surface)
	})
}

func (c *Client) R_DrawFlatShootUnset_f() {
	var vec, vec1 qmath.Vec3

	if c.cl.worldmodel == nil {
		console.Printf("No map loaded, can't set surface color\n")
		return
	}

	mod := c.cl.worldmodel
	qmath.AngleVectors(c.cl_scene.View.Angles, &vec1, nil, nil)

	vec = qmath.MA(c.cl_scene.View.Origin, 10000.0, vec1)

	trace := c.cl_pmove.TraceLine(&c.cl_scene.View.Origin, &vec)

	render.FlatShotSurfaces(mod, &trace, func(surface *model.Surface) {
		surface.IsDrawFlat = 0

		render.UpdateFlatSurface(mod, surface)
	})
}
