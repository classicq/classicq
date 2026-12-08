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
	"os"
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
	"github.com/classicq/classicq/internal/pmove"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sound"
	"github.com/classicq/classicq/internal/sys"
	"github.com/classicq/classicq/internal/version"
	"github.com/classicq/classicq/internal/wad"
)

// cl_main.c -- client main loop

// The client's one sound mixer.
var snd sound.Mixer

var mouse = input.Mouse{Motion: VID_GetMouseMovement}

var movementkey int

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

var allowremotecmd = true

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

var net_maxfps = cvar.Var{Name: "net_maxfps", Default: "0", OnChange: net_maxfps_callback}
var net_lag = cvar.Var{Name: "net_lag", Default: "0", OnChange: net_lag_callback}
var net_lag_ezcheat = cvar.Var{Name: "net_lag_ezcheat", Default: "0", OnChange: net_lag_ezcheat_callback}

var cl_imitate_client = cvar.Var{Name: "cl_imitate_client", Default: "none", OnChange: cl_imitate_client_callback}
var cl_imitate_os = cvar.Var{Name: "cl_imitate_os", Default: "none", OnChange: cl_imitate_os_callback}

var cl_model_bobbing = cvar.Var{Name: "cl_model_bobbing", Default: "0"}
var cl_nolerp = cvar.Var{Name: "cl_nolerp", Default: "0"}

var r_rocketlight = cvar.Var{Name: "r_rocketLight", Default: "1"}
var r_rocketlightcolor = cvar.Var{Name: "r_rocketLightColor", Default: "0"}
var r_explosionlightcolor = cvar.Var{Name: "r_explosionLightColor", Default: "0"}
var r_explosionlight = cvar.Var{Name: "r_explosionLight", Default: "1"}
var r_explosiontype = cvar.Var{Name: "r_explosionType", Default: "8"}
var r_flagcolor = cvar.Var{Name: "r_flagColor", Default: "0"}
var r_lightflicker = cvar.Var{Name: "r_lightflicker", Default: "0"}
var r_rockettrail = cvar.Var{Name: "r_rocketTrail", Default: "3"}
var r_grenadetrail = cvar.Var{Name: "r_grenadeTrail", Default: "1"}
var r_powerupglow = cvar.Var{Name: "r_powerupGlow", Default: "1"}

var r_drawflat_enable = cvar.Var{Name: "r_drawflat_enable", Default: "0", OnChange: r_drawflat_enable_callback}
var r_drawflat_walls = cvar.Var{Name: "r_drawflat_walls", Default: "off", OnChange: r_drawflat_walls_callback}
var r_drawflat_floors_ceilings = cvar.Var{Name: "r_drawflat_floors_ceilings", Default: "off", OnChange: r_drawflat_floors_ceilings_callback}
var r_drawflat_slopes = cvar.Var{Name: "r_drawflat_slopes", Default: "off", OnChange: r_drawflat_slopes_callback}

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

var imitatedclientnum int
var imitatedosnum int

// draw flat globals
var draw_flat [3][3]float32

var host_skipframe bool // used in demo playback

var fps_count int

var cl_vidinitialised bool

var cl_net_message_buffer [protocol.MaxMsgLen * 2]byte

func net_maxfps_callback(v *cvar.Var, str string) bool {
	value := qtext.ParseFloat(str)
	maxfps := cl.maxfps
	if maxfps == 0 {
		maxfps = 72
	}
	if value != 0 && value < maxfps {
		maxfps = value
	}
	if maxfps < 30 {
		maxfps = 30
	}
	if cls.netqw != nil {
		NetQW_SetFPS(cls.netqw, uint(maxfps))
	}
	return false
}

func net_lag_callback(v *cvar.Var, str string) bool {
	value := qtext.ParseFloat(str)
	if cls.netqw != nil {
		NetQW_SetLag(cls.netqw, uint(value*1000))
	}
	return false
}

func net_lag_ezcheat_callback(v *cvar.Var, str string) bool {
	value := qtext.ParseFloat(str)
	if cls.netqw != nil {
		NetQW_SetLagEzcheat(cls.netqw, qmath.Btoi(value != 0))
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

func cl_imitate_client_callback(v *cvar.Var, str string) bool {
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

	if qtext.CompareFold(str, validclientnames[imitatedclientnum]) == 0 {
		return false
	}

	imitatedclientnum = i

	CL_InitClientVersionInfo()

	console.Printf("Client information will be updated after (re)connecting to a server.\n")

	return false
}

func cl_imitate_os_callback(v *cvar.Var, str string) bool {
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

	imitatedosnum = i

	return false
}

var emodel_name = "emodel"
var pmodel_name = "pmodel"

// Called with every model file before it is parsed.
func CL_ModelFileLoaded(name string, data []byte) {
	FMod_CheckModel(name, data, len(data))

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
	cls.userinfo = protocol.InfoSet(cls.userinfo, key, st, protocol.MaxInfoString)

	if cls.state >= ca_connected {
		if cls.netqw != nil {
			st = fmt.Sprintf("%csetinfo %s %d", protocol.ClcStringCmd, key, int(crc))

			if len(st) < 128 {
				NetQW_AppendReliableBuffer(cls.netqw, append([]byte(st), 0))
			}
		}
	}
}

//============================================================================

func CL_Macro_ConnectionType() string {
	var s string
	if cls.state < ca_connected {
		s = "disconnected"
	} else if cl.spectator != 0 {
		s = "spectator"
	} else {
		s = "player"
	}
	return qtext.Truncate(s, 16)
}

func CL_Macro_Demoplayback() string {
	var s string
	if cls.mvdplayback {
		s = "mvdplayback"
	} else if cls.demoplayback {
		s = "qwdplayback"
	} else {
		s = "0"
	}
	return qtext.Truncate(s, 16)
}

func CL_Macro_Serverstatus() string {
	var s string
	if cls.state < ca_connected {
		s = "disconnected"
	} else if cl.standby {
		s = "standby"
	} else {
		s = "normal"
	}
	return qtext.Truncate(s, 16)
}

func CL_ClientState() int {
	return int(cls.state)
}

func CL_MakeActive() {
	cls.state = ca_active
	if cls.demoplayback {
		host_skipframe = true
		demostarttime = cls.demotime
	}

	if !cls.demoplayback {
		VID_SetCaption(fmt.Sprintf("classicQ: %s", cls.servername))
	}

	console.ClearNotify()
	TP_ExecTrigger("f_spawn")
	Ignore_PostNewMap()

	if key_dest == key_game {
		VID_SetMouseGrab(1)
	}
}

// Cvar system calls this when a CVAR_USERINFO cvar changes
func init() {
	cvar.OnUserinfo = CL_UserinfoChanged
	cmd.FrameTime = func() float64 { return cls.frametime }
}

func CL_UserinfoChanged(key, str string) {
	s := TP_ParseFunChars(str, false)

	if s != protocol.InfoValue(cls.userinfo, key) {
		cls.userinfo = protocol.InfoSet(cls.userinfo, key, s, protocol.MaxInfoString)

		if cls.state >= ca_connected {
			if cls.netqw != nil {
				buf := fmt.Sprintf("%csetinfo \"%s\" \"%s\"\n", protocol.ClcStringCmd, key, s)
				if len(buf) < 1400 {
					NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
				}
			}
		}
	}
}

func CL_BeginServerConnect() {
	Ruleset_Activate()

	cls.netqw = NetQW_Create(cls.servername, cls.userinfo, uint16(sys.Rand()&0xffff), protocol.FTEXSupported)
	if cls.netqw != nil {
		console.Printf("Connecting to %s...\n", cls.servername)
		NetQW_SetLag(cls.netqw, uint(net_lag.Float()*1000))
		NetQW_SetLagEzcheat(cls.netqw, qmath.Btoi(net_lag_ezcheat.Float() != 0))
	} else {
		console.Printf("Unable to create connection\n")
	}

	// This is currently needed for /packet to work.
	if !netchan.ResolveAddr(cls.servername, &cls.server_adr) {
		console.Printf("Bad server address\n")
		return
	}

	if !netchan.OpenSocket(netchan.ClientSide, cls.server_adr.Type) {
		console.Printf("Unable to create socket\n")
		return
	}
}

func CL_Connect_f() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <server>\n", qtext.Argv(0))
		return
	}

	proxy := cl_useproxy.Float() != 0 && CL_ConnectedToProxy()

	if proxy {
		cmd.AddText(fmt.Sprintf("say ,connect %s", qtext.Argv(1)))
	} else {
		Host_EndGame()
		cls.servername = qtext.Truncate(qtext.Argv(1), qtext.MaxOSPath)
		CL_BeginServerConnect()
	}
}

func CL_ConnectedToProxy() bool {
	qizmo_aliases := []string{"ezcomp", "ezcomp2", "ezcomp3", "f_sens", "f_fps", "f_tj", "f_ta"}

	if cls.state < ca_active {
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

func CL_Join_f() {
	if cls.demoplayback {
		console.Printf("Playing a demo, can't join.\n")
		return
	}

	proxy := cl_useproxy.Float() != 0 && CL_ConnectedToProxy()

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
	} else if cl.z_ext&protocol.ZExtJoinObserve != 0 {
		cmd.AddText("cmd join\n")
	} else if proxy {
		cmd.AddText("say ,reconnect\n")
	} else {
		cmd.AddText("reconnect\n")
	}
}

func CL_Observe_f() {
	if cls.demoplayback {
		console.Printf("Playing a demo, can't observe.\n")
		return
	}

	proxy := cl_useproxy.Float() != 0 && CL_ConnectedToProxy()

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
	} else if cl.z_ext&protocol.ZExtJoinObserve != 0 {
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

func CL_ClearState() {
	snd.StopAll()

	console.DPrintf("Clearing memory\n")

	CL_CleanupActiveDownload(false)
	cls.downloadtype = dl_none
	cls.downloadnumber = 0

	CL_ClearTEnts()
	CL_ClearScene()
	CL_FreeStatics()

	// wipe the entire cl structure
	cl = clientState_t{}
	snd.ViewEntity = cl.playernum + 1

	cls.netchan.Message.Clear()

	// clear other arrays
	cl_efrags = [MAX_EFRAGS]efrag_t{}
	cl_dlight_active = [MAX_DLIGHTS / 32]uint32{}
	cl_lightstyle = [protocol.MaxLightStyles]lightstyle_t{}
	cl_entities = [CL_MAX_EDICTS]centity_t{}

	// make sure no centerprint messages are left from previous level
	scr_centertime_off = 0

	// allocate the efrags and chain together into a free list
	cl.free_efrags = &cl_efrags[0]
	for i := 0; i < MAX_EFRAGS-1; i++ {
		cl_efrags[i].entnext = &cl_efrags[i+1]
	}
	cl_efrags[MAX_EFRAGS-1].entnext = nil
}

// Sends a disconnect message to the server
// This is also called on a host error, so it shouldn't cause any errors
func CL_Disconnect() {
	cl.teamfortress = false
	cls.ftexsupported = 0
	cls.fte2supported = 0
	cls.mvdprotocolextensions1 = 0

	VID_SetCaption("classicQ")

	// stop sounds (especially looping!)
	snd.StopAll()

	MT_Disconnect()

	if cls.demorecording && cls.state != ca_disconnected {
		CL_Stop_f()
	}

	if cls.demoplayback {
		CL_StopPlayback()
	} else if cls.state != ca_disconnected {
		final := []byte{protocol.ClcStringCmd, 'd', 'r', 'o', 'p', 0}
		cls.netchan.Transmit(final)
		cls.netchan.Transmit(final)
		cls.netchan.Transmit(final)
	}

	cls.netchan = netchan.Chan{}
	cls.server_adr = sys.Addr{}
	cls.state = ca_disconnected

	VID_SetMouseGrab(0)

	if cls.netqw != nil {
		NetQW_Delete(cls.netqw)
		cls.netqw = nil
	}

	Cam_Reset()

	CL_CleanupActiveDownload(false)
	cls.downloadtype = dl_none
	cls.downloadnumber = 0

	CL_StopUpload()
	cmd.DeleteServerAliases()

	// Restore the rate if it has been overridden by the server
	if protocol.InfoValue(cls.userinfo, "rate") != rate.String() {
		CL_UserinfoChanged("rate", rate.String())
	}
}

func CL_Disconnect_f() {
	cl.intermission = 0
	Host_EndGame()
}

// The server is changing levels
func CL_Reconnect_f() {
	if cls.download != nil { // don't change when downloading
		return
	}

	snd.StopAll()

	if cls.state == ca_connected {
		console.Printf("reconnecting...\n")
		if cls.netqw != nil {
			NetQW_AppendReliableBuffer(cls.netqw, []byte{protocol.ClcStringCmd, 'n', 'e', 'w', 0})
		}
		return
	}

	if cls.servername == "" {
		console.Printf("No server to reconnect to.\n")
		return
	}

	Host_EndGame()
	CL_BeginServerConnect()
}

// the leading int of the current network message, as C reads it in place
func cl_net_message_id() int32 {
	return int32(binary.LittleEndian.Uint32(cl_net_message.Data[:4]))
}

// Responses to broadcasts, etc
func CL_ConnectionlessPacket() {
	cl_net_message.BeginReading()
	cl_net_message.ReadInt32() // skip the -1

	c := cl_net_message.ReadUint8()
	if cl_net_message.BadRead {
		return // runt packet
	}

	switch c {
	case protocol.A2CClientCommand: // remote command from gui front end
		console.Printf("%s: client command\n", cl_net_from.String())

		if !cl_net_from.IsLocal() {
			console.Printf("Command packet from remote host.  Ignored.\n")
			return
		}

		cmdtext := qtext.Truncate(cl_net_message.ReadString(), 2048)

		s := strings.Trim(cl_net_message.ReadString(), " \t\n\v\f\r")

		if !allowremotecmd && (localid.String() == "" || localid.String() != s) {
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
			allowremotecmd = false
		}

	case protocol.A2CPrint: // print command from somewhere
		remaining := cl_net_message.Size - cl_net_message.ReadPos
		if remaining >= 6 && string(cl_net_message.Data[cl_net_message.ReadPos:cl_net_message.ReadPos+6]) == "\\chunk" {
			cl_net_message.ReadPos += 6
			CL_ParseChunkedDownloadOOB()
			break
		}
		console.Printf("%s: print\n", cl_net_from.String())
		console.Printf("%s", cl_net_message.ReadString())

	case protocol.SvcDisconnect:
		if cls.demoplayback {
			console.Printf("\n======== End of demo ========\n\n")
			Host_EndGame()
			panic(qerr.Abort{})
		}
	}
}

func CL_DoNetQWStuff() {
	var startframe, numframes uint

	NetQW_GenerateFrames(cls.netqw)
	NetQW_CopyFrames(cls.netqw, &cl.frames, &cls.netchan.OutgoingSequence, &startframe, &numframes)

	for numframes != 0 {
		Cam_FinishMove(&cl.frames[startframe].cmd)

		if cls.demorecording {
			CL_WriteDemoCmd(&cl.frames[startframe].cmd)
		}

		startframe++
		startframe &= protocol.UpdateMask
		numframes--
	}
}

// Handles playback of demos, on top of NET_ code
func CL_GetMessage() bool {
	if runtime.GOOS == "windows" {
		CL_CheckQizmoCompletion()
	}

	if cls.demoplayback {
		return CL_GetDemoMessage()
	}

	if cls.netqw != nil {
		if !cls.extensionsqueried {
			if NetQW_GetExtensions(cls.netqw, &cls.ftexsupported) {
				cls.extensionsqueried = true
			}
		}

		size := NetQW_GetPacketLength(cls.netqw)
		if size != 0 {
			if size > uint(len(cl_net_message_buffer)) {
				size = uint(len(cl_net_message_buffer))
			}

			p := NetQW_GetPacketData(cls.netqw)
			copy(cl_net_message_buffer[:], p[:size])
			NetQW_FreePacket(cls.netqw)

			cl_net_message.Init(cl_net_message_buffer[:])
			cl_net_message.Size = int(size)

			if cls.state == ca_disconnected {
				cls.state = ca_connected
			}

			CL_DoNetQWStuff()

			return true
		}
	}

	return false
}

func CL_ReadPackets() {
	// Check connectionless messages (such as rcon) over the non-game socket
	for netchan.Receive(netchan.ClientSide, &cl_net_message, &cl_net_from) {
		if cl_net_message_id() == -1 {
			CL_ConnectionlessPacket()
		}
	}

	for CL_GetMessage() {
		// remote command packet
		if cl_net_message_id() == -1 {
			CL_ConnectionlessPacket()
			continue
		}

		if cl_net_message.Size < 8 && !cls.mvdplayback {
			console.DPrintf("%s: Runt packet\n", cl_net_from.String())
			continue
		}

		if cls.mvdplayback {
			cl_net_message.BeginReading()
		} else {
			cl_net_message.BeginReading()
			cls.netchan.IncomingSequence = cl_net_message.ReadInt32() & 0x7fffffff
			cls.netchan.IncomingAcknowledged = cl_net_message.ReadInt32() & 0x7fffffff
		}

		CL_ParseServerMessage()
	}
}

func ToggleConsole_f() {
	Key_ClearTyping()

	if key_dest == key_console {
		if !SCR_NEED_CONSOLE_BACKGROUND() {
			key_dest = key_game
			VID_SetMouseGrab(1)
		}
	} else {
		key_dest = key_console
		VID_SetMouseGrab(0)
	}

	if con_clearnotify.Float() != 0 {
		console.ClearNotify()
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

func CL_CvarInit() {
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
	cvar.Register(&r_explosiontype)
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

	cvar.Register(&r_drawflat_enable)
	cvar.Register(&r_drawflat_floors_ceilings)
	cvar.Register(&r_drawflat_slopes)
	cvar.Register(&r_drawflat_walls)

	cmd.AddLegacy("demotimescale", "cl_demospeed")
	cmd.AddLegacy("cl_fakeshaft", "cl_trueLightning")

	CL_InitCommands()

	cmd.AddCommand("r_drawflat", R_DrawFlat_f)
	cmd.AddCommand("r_drawflat_shoot", R_DrawFlatShoot_f)
	cmd.AddCommand("r_drawflat_shoot_unset", R_DrawFlatShootUnset_f)
	cmd.AddCommand("r_drawflat_set", R_DrawFlat_Set_f)
	cmd.AddCommand("r_drawflat_unset", R_DrawFlat_Unset_f)
	cmd.AddCommand("r_drawflat_writeconfig", R_DrawFlat_Write_Config)
	cmd.AddCommand("disconnect", CL_Disconnect_f)
	cmd.AddCommand("connect", CL_Connect_f)
	cmd.AddCommand("join", CL_Join_f)
	cmd.AddCommand("observe", CL_Observe_f)
	cmd.AddCommand("qtvplay", CL_QTVPlay_f)
	cmd.AddCommand("dns", CL_DNS_f)
	cmd.AddCommand("reconnect", CL_Reconnect_f)
	cmd.AddMacro("connectiontype", CL_Macro_ConnectionType)
	cmd.AddMacro("demoplayback", CL_Macro_Demoplayback)
	cmd.AddMacro("matchstatus", CL_Macro_Serverstatus)
	cmd.AddCommand("toggleconsole", ToggleConsole_f)
}

func CL_InitClientVersionInfo() {
	cls.userinfo = protocol.InfoRemove(cls.userinfo, "*FuhQuake")
	cls.userinfo = protocol.InfoRemove(cls.userinfo, "*client")
	cls.userinfo = protocol.InfoRemove(cls.userinfo, "*Fodquake")
	cls.userinfo = protocol.InfoRemove(cls.userinfo, "*classicQ")

	if imitatedclientnum == CLIENT_EZQUAKE_1144 {
		cls.userinfo = protocol.InfoSetStar(cls.userinfo, "*client", "ezQuake 1144", protocol.MaxInfoString)
	} else if imitatedclientnum == CLIENT_EZQUAKE_1517 {
		cls.userinfo = protocol.InfoSetStar(cls.userinfo, "*client", "ezQuake 1517", protocol.MaxInfoString)
	} else if imitatedclientnum == CLIENT_EZQUAKE_1_8_2 {
		cls.userinfo = protocol.InfoSetStar(cls.userinfo, "*client", "ezQuake 2029", protocol.MaxInfoString)
	} else if imitatedclientnum == CLIENT_FUHQUAKE_0_31_675 {
		cls.userinfo = protocol.InfoSetStar(cls.userinfo, "*FuhQuake", "0.31", protocol.MaxInfoString)
	} else {
		cls.userinfo = protocol.InfoSetStar(cls.userinfo, "*classicQ", version.Number, protocol.MaxInfoString)
	}
}

func CL_Init() {
	if dedicated {
		return
	}

	cl_net_message.Init(cl_net_message_buffer[:])

	cls.state = ca_disconnected
	cls.gamedirfile = fs.GameDirName
	cls.gamedir = fs.GameDir

	draw_wad = wad.Load("gfx.wad")

	FChecks_Init()

	host_basepal = fs.Load("gfx/palette.lmp")
	if host_basepal == nil {
		sys.Fatalf("Couldn't load gfx/palette.lmp")
	}
	FMod_CheckModel("gfx/palette.lmp", host_basepal, fs.FileSize)
	host_colormap = fs.Load("gfx/colormap.lmp")
	if host_colormap == nil {
		sys.Fatalf("Couldn't load gfx/colormap.lmp")
	}
	FMod_CheckModel("gfx/colormap.lmp", host_colormap, fs.FileSize)

	sys.Mkdir(fmt.Sprintf("%s/qw", fs.BaseDir))
	sys.Mkdir(fmt.Sprintf("%s/classicq", fs.BaseDir))

	Key_Init()
	V_Init()

	VID_Init(host_basepal)
	cl_vidinitialised = true
	Image_Init()
	snd.FileLoaded = func(name string, data []byte) {
		FMod_CheckModel(name, data, len(data))
	}
	snd.ViewEntity = cl.playernum + 1
	snd.NoDevice = vid_nodisplay // no SDL to open one with
	snd.Init()

	cls.userinfo = protocol.InfoSetStar(cls.userinfo, "*z_ext", fmt.Sprintf("%d", protocol.ZExtSupported), protocol.MaxServerInfoString)

	CL_InitClientVersionInfo()

	if !CL_InitEnts() {
		sys.Fatalf("CL_InitEnts() failed\n")
	}
	CL_InitTEnts()

	MT_Init()
	CL_Demo_Init()
	Ignore_Init()
	Stats_Init()
	console.Printf("System sleep granularity: %d us\n", sys.CalibrateSleep()/time.Microsecond)
	M_Init()
}

//============================================================================

func CL_BeginLocalConnection() {
	snd.StopAll()

	// make sure we're not connected to an external server,
	// and demo playback is stopped
	if !com_serveractive {
		CL_Disconnect()
	}

	cl.worldmodel = nil

	if cls.state == ca_active {
		cls.state = ca_connected
	}
}

func CL_MinFrameTime() float64 {
	var fps float64

	if cls.timedemo || Movie_IsCapturing() {
		return 0
	}

	if cls.demoplayback {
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

var cl_extratime = 0.001

func CL_Frame(dt float64) {
	var key input.Keynum_t
	var down bool

	cl_extratime += dt

	minframetime := CL_MinFrameTime()

	if cl_extratime < minframetime {
		sys.PreciseSleep(time.Duration((minframetime-cl_extratime)*1e6) * time.Microsecond)
		return
	}

	cls.trueframetime = minframetime
	cl_extratime -= minframetime
	if cl_extratime > minframetime {
		cls.trueframetime += cl_extratime - minframetime
		cl_extratime = minframetime
	}

	cls.framedev = cl_extratime

	// Ugliest hack ever
	movementkey = sys.Rand()

	if Movie_IsCapturing() {
		cls.frametime = Movie_StartFrame()
	} else {
		cls.frametime = min(0.2, cls.trueframetime)
	}

	if cls.demoplayback {
		if cl.paused&PAUSED_DEMO != 0 {
			cls.frametime = 0
		} else if !cls.timedemo {
			cls.frametime *= float64(qtext.Bound(float32(0), cl_demospeed.Float(), float32(20)))
		}
		if !host_skipframe {
			cls.demotime += cls.frametime
		}
		host_skipframe = false
	}

	// a -dump run uses the frame clock, not the wall clock
	if dump.Active() {
		cls.realtime += cls.frametime
	} else {
		cls.realtime = sys.Seconds()
	}

	if cl.paused == 0 {
		cl.time += cls.frametime
		cl.servertime += cls.frametime
		cl.stats[protocol.StatTime] = int(cl.servertime * 1000)
		cl.gametime += cls.frametime
	}

	if cls.demoplayback {
		cl.gametime = cls.realactualdemotime - cls.demotimeoffset
	}

	focuschanged := VID_FocusChanged()

	M_PerFramePreRender()

	for VID_GetKeyEvent(&key, &down) {
		Key_Event(key, down)
	}

	if focuschanged {
		Key_ClearStates()
	}

	// process console commands
	cmd.Execute()

	// fetch results from server
	CL_ReadPackets()

	if cls.mvdplayback {
		MVD_Interpolate()
	}

	// process stuffed commands
	cmd.ServerBuffer.Execute()

	if !cls.demoplayback || cls.mvdplayback {
		cl.viewangles = mouse.Angles()
	}

	if cls.netqw != nil {
		CL_DoNetQWStuff()
		CL_SendChunkedDownloadRequests()
		if cl.spectator != 0 {
			var cmd protocol.UserCmd
			Cam_Track(&cmd)
		}
	} else if cls.mvdplayback {
		frame := &cl.frames[cls.netchan.OutgoingSequence&protocol.UpdateMask]
		cmd := &frame.cmd
		frame.senttime = cls.realtime
		frame.receivedtime = -1

		CL_BaseMove(cmd)

		// if we are spectator, try autocam
		if cl.spectator != 0 {
			Cam_Track(cmd)
		}

		CL_FinishMove(cmd)
		Cam_FinishMove(cmd)

		cls.netchan.OutgoingSequence++
	}

	TP_Frame()

	if cls.state >= ca_onserver { // !!! Tonik
		Cam_SetViewPlayer()

		// Set up prediction for other players
		CL_SetUpPlayerPrediction(false)

		// do client side motion prediction
		CL_PredictMove()

		// Set up prediction for other players
		CL_SetUpPlayerPrediction(true)

		// build a refresh entity list
		CL_EmitEntities()
	}

	Dump_Frame()

	// update video
	SCR_UpdateScreen()

	CL_DecayLights()

	// update audio
	listener := sound.Listener{World: cl.worldmodel, FrameTime: cls.frametime}
	if cls.state == ca_active {
		listener.Origin = r_origin
		listener.Right = vright
	}
	snd.Update(&listener)

	MT_Frame()

	if Movie_IsCapturing() {
		Movie_FinishFrame()
	}

	cls.framecount++

	fps_count++
}

//============================================================================

func CL_Shutdown() {
	M_Shutdown()
	CL_Disconnect()
	CL_WriteConfiguration()
	CL_ShutdownEnts()
	Skin_Shutdown()
	snd.Shutdown()
	TP_Shutdown()
	Log_Shutdown()
	if cl_vidinitialised {
		VID_Shutdown()
	}
	host_basepal = nil
	host_colormap = nil
	draw_wad = nil
}

// ---- r_drawflat ----

func Point_On_Surface(points []qmath.Vec3, count int, point qmath.Vec3) int {
	var temp3, temp4, p, q qmath.Vec3

	temp3 = qmath.Sub(points[count-1], point)
	temp4 = qmath.Sub(points[0], point)

	p = qmath.Cross(temp3, temp4)

	for i := 0; i < count-1; i++ {
		temp3 = qmath.Sub(points[i], point)
		temp4 = qmath.Sub(points[i+1], point)
		q = qmath.Cross(temp3, temp4)
		if qmath.Dot(&p, &q) < 0 {
			return 0
		}
	}

	return 1
}

func r_drawflat_enable_callback(v *cvar.Var, str string) bool {
	return false
}

func r_drawflat_walls_callback(v *cvar.Var, str string) bool {
	ts := qtext.Split(str)
	if ts == nil {
		return true
	}

	if len(ts) != 1 && len(ts) != 3 {
		console.Printf("usage: %s [r] [g] [b] or off, colors should be in the range of 0 to 1.\n", v.Name)
		return true
	}

	if len(ts) == 1 {
		if ts[0] != "off" {
			console.Printf("usage: %s [r] [g] [b] or off, colors should be in the range of 0 to 1.\n", v.Name)
			return true
		}
		R_Draw_Flat(-1, 1, -1, 1, 0, 0, 0, 0, 0, true)
		return false
	}

	if len(ts) == 3 {
		r := float32(qtext.Bound(0, qtext.Atof(ts[0]), 1))
		g := float32(qtext.Bound(0, qtext.Atof(ts[1]), 1))
		b := float32(qtext.Bound(0, qtext.Atof(ts[2]), 1))

		draw_flat[0][0] = r
		draw_flat[0][1] = g
		draw_flat[0][2] = b

		R_Draw_Flat(-1, 1, -1, 1, 0, 0, r, g, b, false)
		return false
	}

	return true
}

func r_drawflat_floors_ceilings_callback(v *cvar.Var, str string) bool {
	ts := qtext.Split(str)
	if ts == nil {
		return true
	}

	if len(ts) != 1 && len(ts) != 3 {
		console.Printf("usage: %s [r] [g] [b] or off, colors should be in the range of 0 to 1.\n", v.Name)
		return true
	}

	if len(ts) == 1 {
		if ts[0] != "off" {
			console.Printf("usage: %s [r] [g] [b] or off, colors should be in the range of 0 to 1.\n", v.Name)
			return true
		}
		R_Draw_Flat(-1, 1, -1, 1, -1, -1, 0, 0, 0, true)
		R_Draw_Flat(-1, 1, -1, 1, 1, 1, 0, 0, 0, true)
		return false
	}

	if len(ts) == 3 {
		r := float32(qtext.Bound(0, qtext.Atof(ts[0]), 1))
		g := float32(qtext.Bound(0, qtext.Atof(ts[1]), 1))
		b := float32(qtext.Bound(0, qtext.Atof(ts[2]), 1))

		draw_flat[1][0] = r
		draw_flat[1][1] = g
		draw_flat[1][2] = b

		R_Draw_Flat(-1, 1, -1, 1, -1, -1, r, g, b, false)
		R_Draw_Flat(-1, 1, -1, 1, 1, 1, r, g, b, false)
		return false
	}

	return true
}

func r_drawflat_slopes_callback(v *cvar.Var, str string) bool {
	ts := qtext.Split(str)
	if ts == nil {
		return true
	}

	if len(ts) != 1 && len(ts) != 3 {
		console.Printf("usage: %s [r] [g] [b] or off, colors should be in the range of 0 to 1.\n", v.Name)
		return true
	}

	if len(ts) == 1 {
		if ts[0] != "off" {
			console.Printf("usage: %s [r] [g] [b] or off, colors should be in the range of 0 to 1.\n", v.Name)
			return true
		}
		R_Draw_Flat(-1, 1, -1, 1, -0.99999, -0.00001, 0, 0, 0, true)
		R_Draw_Flat(-1, 1, -1, 1, 0.00001, 0.99999, 0, 0, 0, true)
		return false
	}

	if len(ts) == 3 {
		r := float32(qtext.Bound(0, qtext.Atof(ts[0]), 1))
		g := float32(qtext.Bound(0, qtext.Atof(ts[1]), 1))
		b := float32(qtext.Bound(0, qtext.Atof(ts[2]), 1))

		draw_flat[2][0] = r
		draw_flat[2][1] = g
		draw_flat[2][2] = b

		R_Draw_Flat(-1, 1, -1, 1, -0.99999, -0.00001, r, g, b, false)
		R_Draw_Flat(-1, 1, -1, 1, 0.00001, 0.99999, r, g, b, false)
		return false
	}

	return true
}

func R_DrawFlat_UpdateSurface(mod *model.Model, surface *model.Surface) {
	if mod.VertColors != nil {
		if surface.Polys != nil {
			for i := surface.Polys.FirstIndex; i < surface.Polys.FirstIndex+surface.Polys.NumVerts; i++ {
				mod.VertColors[i*3+0] = surface.Color[0]
				mod.VertColors[i*3+1] = surface.Color[1]
				mod.VertColors[i*3+2] = surface.Color[2]
			}

			mod.ColorsDirty = true
		}
	}
}

// the surface polygon the view ray ends on, as in the two shoot commands
func drawflatShotSurfaces(mod *model.Model, trace *pmove.Trace, hit func(*model.Surface)) {
	leaf := mod.PointInLeaf(trace.EndPos)

	if leaf == nil {
		console.Printf("no leaf returned\n")
		return
	}

	marksurface := leaf.FirstMarkSurface
	for i := 0; i < leaf.NumMarkSurfaces; i, marksurface = i+1, marksurface+1 {
		surface := &mod.Surfaces[mod.MarkSurfaces[marksurface]]

		points := make([]qmath.Vec3, surface.NumEdges)
		for x := 0; x < surface.NumEdges; x++ {
			e := mod.SurfEdges[surface.FirstEdge+x]
			if ae := e; (ae < 0 && -ae >= mod.NumEdges) || ae >= mod.NumEdges {
				return
			}

			var vertex *model.Vertex
			if e >= 0 {
				vertex = &mod.Vertexes[mod.Edges[e].V[0]]
			} else {
				vertex = &mod.Vertexes[mod.Edges[-e].V[1]]
			}
			points[x] = vertex.Position
		}

		if Point_On_Surface(points, surface.NumEdges, trace.EndPos) != 0 && trace.DrawPlane == surface.Plane {
			hit(surface)
		}
	}
}

func R_DrawFlatShoot_f() {
	var vec, vec1 qmath.Vec3
	var color [3]float32

	if qtext.Argc() != 4 {
		console.Printf("Usage: r_drawflat_shoot [r] [g] [b], colors should be in range of 0 to 1\n")
		return
	}

	if cl.worldmodel == nil {
		console.Printf("No map loaded, can't set surface color\n")
		return
	}

	color[0] = float32(qtext.Bound(0, qtext.Atof(qtext.Argv(1)), 1))
	color[1] = float32(qtext.Bound(0, qtext.Atof(qtext.Argv(2)), 1))
	color[2] = float32(qtext.Bound(0, qtext.Atof(qtext.Argv(3)), 1))

	mod := cl.worldmodel
	qmath.AngleVectors(r_refdef.viewangles, &vec1, nil, nil)

	vec = qmath.MA(r_refdef.vieworg, 10000.0, vec1)

	trace := cl_pmove.TraceLine(&r_refdef.vieworg, &vec)

	drawflatShotSurfaces(mod, &trace, func(surface *model.Surface) {
		surface.IsDrawFlat = 1
		surface.Color[0] = color[0]
		surface.Color[1] = color[1]
		surface.Color[2] = color[2]

		R_DrawFlat_UpdateSurface(mod, surface)
	})
}

func R_DrawFlatShootUnset_f() {
	var vec, vec1 qmath.Vec3

	if cl.worldmodel == nil {
		console.Printf("No map loaded, can't set surface color\n")
		return
	}

	mod := cl.worldmodel
	qmath.AngleVectors(r_refdef.viewangles, &vec1, nil, nil)

	vec = qmath.MA(r_refdef.vieworg, 10000.0, vec1)

	trace := cl_pmove.TraceLine(&r_refdef.vieworg, &vec)

	drawflatShotSurfaces(mod, &trace, func(surface *model.Surface) {
		surface.IsDrawFlat = 0

		R_DrawFlat_UpdateSurface(mod, surface)
	})
}

func R_Draw_Flat(x_lower_limit, x_upper_limit, y_lower_limit, y_upper_limit, z_lower_limit, z_upper_limit, r, g, b float32, unset bool) {
	if cl.worldmodel == nil {
		return
	}

	mod := cl.worldmodel

	for i := 0; i < mod.NumSurfaces; i++ {
		vec := mod.Surfaces[i].Plane.Normal
		vec.Normalize()
		if vec[2] <= z_upper_limit && vec[2] >= z_lower_limit &&
			vec[1] <= y_upper_limit && vec[1] >= y_lower_limit &&
			vec[0] <= x_upper_limit && vec[0] >= x_lower_limit {
			if unset {
				mod.Surfaces[i].IsDrawFlat = 0
			} else {
				mod.Surfaces[i].IsDrawFlat = 1
				mod.Surfaces[i].Color[0] = r
				mod.Surfaces[i].Color[1] = g
				mod.Surfaces[i].Color[2] = b
			}

			R_DrawFlat_UpdateSurface(mod, &mod.Surfaces[i])
		}
	}
}

func R_DrawFlat_f() {
	var limit [6]float32
	var color [3]float32

	if qtext.Argc() != 10 {
		console.Printf("Usage: r_drawflat [x_lower_limit] [x_upper_limit] [y_lower_limit] [y_upper_limit] [z_lower_limit] [z_upper_limit] [r] [g] [b], limits go from -1 to 1, colors should be in the range of 0 to 1.\n")
		return
	}

	limit[0] = float32(qtext.Atof(qtext.Argv(1)))
	limit[1] = float32(qtext.Atof(qtext.Argv(2)))
	limit[2] = float32(qtext.Atof(qtext.Argv(3)))
	limit[3] = float32(qtext.Atof(qtext.Argv(4)))
	limit[4] = float32(qtext.Atof(qtext.Argv(5)))
	limit[5] = float32(qtext.Atof(qtext.Argv(6)))
	color[0] = float32(qtext.Bound(0, qtext.Atof(qtext.Argv(7)), 1))
	color[1] = float32(qtext.Bound(0, qtext.Atof(qtext.Argv(8)), 1))
	color[2] = float32(qtext.Bound(0, qtext.Atof(qtext.Argv(9)), 1))

	R_Draw_Flat(limit[0], limit[1], limit[2], limit[3], limit[4], limit[5], color[0], color[1], color[2], true)
}

func R_DrawFlat_Set_f() {
	if qtext.Argc() != 5 {
		console.Printf("Usage: r_drawflat_set [surface] [r] [g] [b], colors should be in range of 0 to 1\n")
		return
	}

	if cl.worldmodel == nil {
		console.Printf("No map loaded, can't set surface color\n")
		return
	}

	mod := cl.worldmodel

	surface := qtext.Atoi(qtext.Argv(1))
	r := float32(qtext.Bound(0, qtext.Atof(qtext.Argv(2)), 1))
	g := float32(qtext.Bound(0, qtext.Atof(qtext.Argv(3)), 1))
	b := float32(qtext.Bound(0, qtext.Atof(qtext.Argv(4)), 1))

	if surface < 0 || surface >= mod.NumSurfaces {
		console.Printf("Surface out of range.\n")
		return
	}

	mod.Surfaces[surface].IsDrawFlat = 1
	mod.Surfaces[surface].Color[0] = r
	mod.Surfaces[surface].Color[1] = g
	mod.Surfaces[surface].Color[2] = b

	R_DrawFlat_UpdateSurface(mod, &mod.Surfaces[surface])
}

func R_DrawFlat_Unset_f() {
	if cl.worldmodel == nil {
		return
	}

	if qtext.Argc() != 2 {
		console.Printf("Usage: r_drawflat_unset [surface number]\n")
		return
	}

	mod := cl.worldmodel

	surface := qtext.Atoi(qtext.Argv(1))

	if surface < 0 || surface >= mod.NumSurfaces {
		console.Printf("Surface out of range.\n")
		return
	}

	mod.Surfaces[surface].IsDrawFlat = 0
}

func R_DrawFlat_Write_Config() {
	if cl.worldmodel == nil {
		return
	}

	mod := cl.worldmodel

	file := fmt.Sprintf("%s/qw/%s.dfcfg", fs.BaseDir, mapname.String())

	if f, err := os.Open(file); err == nil {
		f.Close()
		if qtext.Argc() != 2 {
			console.Printf("File \"%s\" exists. Please use \"r_drawflat_writeconfig overwrite\" to overwrite the old file.\n", mapname.String())
			return
		} else {
			if qtext.Argv(1) != "overwrite" {
				console.Printf("If you really want to overwrite please spell overwrite right.\n")
				return
			}
		}
	}

	f, err := os.Create(file)
	if err != nil {
		return
	}

	for i := 0; i < mod.NumSurfaces; i++ {
		if mod.Surfaces[i].IsDrawFlat == 1 {
			fmt.Fprintf(f, "r_drawflat_set %d %f %f %f\n", i, mod.Surfaces[i].Color[0], mod.Surfaces[i].Color[1], mod.Surfaces[i].Color[2])
		}
	}
	f.Close()
}

func R_DrawFlat_NewMap() {
	if r_drawflat_enable.Float() != 1 {
		return
	}

	if r_drawflat_walls.String() != "off" {
		R_Draw_Flat(-1, 1, -1, 1, 0, 0, draw_flat[0][0], draw_flat[0][1], draw_flat[0][2], false)
	}

	if r_drawflat_floors_ceilings.String() != "off" {
		R_Draw_Flat(-1, 1, -1, 1, -1, -1, draw_flat[1][0], draw_flat[1][1], draw_flat[1][2], false)
		R_Draw_Flat(-1, 1, -1, 1, 1, 1, draw_flat[1][0], draw_flat[1][1], draw_flat[1][2], false)
	}

	if r_drawflat_slopes.String() != "off" {
		R_Draw_Flat(-1, 1, -1, 1, -0.99999, -0.00001, draw_flat[2][0], draw_flat[2][1], draw_flat[2][2], false)
		R_Draw_Flat(-1, 1, -1, 1, 0.00001, 0.99999, draw_flat[2][0], draw_flat[2][1], draw_flat[2][2], false)
	}

	cmd.AddText(fmt.Sprintf("exec %s.dfcfg\n", mapname.String()))
}
