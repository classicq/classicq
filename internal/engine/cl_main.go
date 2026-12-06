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

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/dump"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
	"github.com/classicq/classicq/internal/version"
)

// cl_main.c -- client main loop

var movementkey int

var rcon_password = cvar.Cvar_t{Name: "rcon_password", String: ""}
var rcon_address = cvar.Cvar_t{Name: "rcon_address", String: ""}

var con_clearnotify = cvar.Cvar_t{Name: "con_clearnotify", String: "1"}

var cl_timeout = cvar.Cvar_t{Name: "cl_timeout", String: "60"}

var cl_shownet = cvar.Cvar_t{Name: "cl_shownet", String: "0"} // can be 0, 1, or 2

var cl_sbar = cvar.Cvar_t{Name: "cl_sbar", String: "0", Flags: cvar.CVAR_ARCHIVE}
var cl_hudswap = cvar.Cvar_t{Name: "cl_hudswap", String: "0", Flags: cvar.CVAR_ARCHIVE}
var cl_maxfps = cvar.Cvar_t{Name: "cl_maxfps", String: "616", Flags: cvar.CVAR_ARCHIVE}

var cl_predictPlayers = cvar.Cvar_t{Name: "cl_predictPlayers", String: "1"}
var cl_solidPlayers = cvar.Cvar_t{Name: "cl_solidPlayers", String: "1"}

var localid = cvar.Cvar_t{Name: "localid", String: ""}

var allowremotecmd = true

var cl_deadbodyfilter = cvar.Cvar_t{Name: "cl_deadbodyFilter", String: "0"}
var cl_gibfilter = cvar.Cvar_t{Name: "cl_gibFilter", String: "0"}
var cl_muzzleflash = cvar.Cvar_t{Name: "cl_muzzleflash", String: "1"}
var cl_rocket2grenade = cvar.Cvar_t{Name: "cl_r2g", String: "1"}
var cl_demospeed = cvar.Cvar_t{Name: "cl_demospeed", String: "1"}
var cl_staticsounds = cvar.Cvar_t{Name: "cl_staticSounds", String: "1"}
var cl_trueLightning = cvar.Cvar_t{Name: "cl_trueLightning", String: "1"}
var cl_parseWhiteText = cvar.Cvar_t{Name: "cl_parseWhiteText", String: "1"}
var cl_filterdrawviewmodel = cvar.Cvar_t{Name: "cl_filterdrawviewmodel", String: "0"}
var cl_oldPL = cvar.Cvar_t{Name: "cl_oldPL", String: "0"}
var cl_demoPingInterval = cvar.Cvar_t{Name: "cl_demoPingInterval", String: "5"}
var cl_chatsound = cvar.Cvar_t{Name: "cl_chatsound", String: "1"}
var qtv_chatprefix = cvar.Cvar_t{Name: "qtv_chatprefix", String: "$[QTV$] "}
var qtv_gamechatprefix = cvar.Cvar_t{Name: "qtv_gamechatprefix", String: "$[QTV>game$] "}
var qtv_skipchained = cvar.Cvar_t{Name: "qtv_skipchained", String: "1"}
var cl_confirmquit = cvar.Cvar_t{Name: "cl_confirmquit", String: "0"}
var default_fov = cvar.Cvar_t{Name: "default_fov", String: "0"}
var qizmo_dir = cvar.Cvar_t{Name: "qizmo_dir", String: "qizmo"}

var cl_floodprot = cvar.Cvar_t{Name: "cl_floodprot", String: "0"}
var cl_fp_messages = cvar.Cvar_t{Name: "cl_fp_messages", String: "4"}
var cl_fp_persecond = cvar.Cvar_t{Name: "cl_fp_persecond", String: "4"}
var cl_cmdline = cvar.Cvar_t{Name: "cl_cmdline", String: "", Flags: cvar.CVAR_ROM}
var cl_useproxy = cvar.Cvar_t{Name: "cl_useproxy", String: "0"}

var net_maxfps = cvar.Cvar_t{Name: "net_maxfps", String: "0", OnChange: net_maxfps_callback}
var net_lag = cvar.Cvar_t{Name: "net_lag", String: "0", OnChange: net_lag_callback}
var net_lag_ezcheat = cvar.Cvar_t{Name: "net_lag_ezcheat", String: "0", OnChange: net_lag_ezcheat_callback}

var cl_imitate_client = cvar.Cvar_t{Name: "cl_imitate_client", String: "none", OnChange: cl_imitate_client_callback}
var cl_imitate_os = cvar.Cvar_t{Name: "cl_imitate_os", String: "none", OnChange: cl_imitate_os_callback}

var cl_model_bobbing = cvar.Cvar_t{Name: "cl_model_bobbing", String: "0"}
var cl_nolerp = cvar.Cvar_t{Name: "cl_nolerp", String: "0"}

var r_rocketlight = cvar.Cvar_t{Name: "r_rocketLight", String: "1"}
var r_rocketlightcolor = cvar.Cvar_t{Name: "r_rocketLightColor", String: "0"}
var r_explosionlightcolor = cvar.Cvar_t{Name: "r_explosionLightColor", String: "0"}
var r_explosionlight = cvar.Cvar_t{Name: "r_explosionLight", String: "1"}
var r_explosiontype = cvar.Cvar_t{Name: "r_explosionType", String: "8"}
var r_flagcolor = cvar.Cvar_t{Name: "r_flagColor", String: "0"}
var r_lightflicker = cvar.Cvar_t{Name: "r_lightflicker", String: "0"}
var r_rockettrail = cvar.Cvar_t{Name: "r_rocketTrail", String: "3"}
var r_grenadetrail = cvar.Cvar_t{Name: "r_grenadeTrail", String: "1"}
var r_powerupglow = cvar.Cvar_t{Name: "r_powerupGlow", String: "1"}

var r_drawflat_enable = cvar.Cvar_t{Name: "r_drawflat_enable", String: "0", OnChange: r_drawflat_enable_callback}
var r_drawflat_walls = cvar.Cvar_t{Name: "r_drawflat_walls", String: "off", OnChange: r_drawflat_walls_callback}
var r_drawflat_floors_ceilings = cvar.Cvar_t{Name: "r_drawflat_floors_ceilings", String: "off", OnChange: r_drawflat_floors_ceilings_callback}
var r_drawflat_slopes = cvar.Cvar_t{Name: "r_drawflat_slopes", String: "off", OnChange: r_drawflat_slopes_callback}

// info mirrors
var password = cvar.Cvar_t{Name: "password", String: "", Flags: cvar.CVAR_USERINFO}
var spectator = cvar.Cvar_t{Name: "spectator", String: "0", Flags: cvar.CVAR_USERINFO}
var name = cvar.Cvar_t{Name: "name", String: "unnamed", Flags: cvar.CVAR_ARCHIVE | cvar.CVAR_USERINFO}
var team = cvar.Cvar_t{Name: "team", String: "icq", Flags: cvar.CVAR_ARCHIVE | cvar.CVAR_USERINFO}
var topcolor = cvar.Cvar_t{Name: "topcolor", String: "1", Flags: cvar.CVAR_ARCHIVE | cvar.CVAR_USERINFO}
var bottomcolor = cvar.Cvar_t{Name: "bottomcolor", String: "6", Flags: cvar.CVAR_ARCHIVE | cvar.CVAR_USERINFO}
var skin = cvar.Cvar_t{Name: "skin", String: "", Flags: cvar.CVAR_ARCHIVE | cvar.CVAR_USERINFO}
var rate = cvar.Cvar_t{Name: "rate", String: "50000", Flags: cvar.CVAR_ARCHIVE | cvar.CVAR_USERINFO}
var msg = cvar.Cvar_t{Name: "msg", String: "1", Flags: cvar.CVAR_ARCHIVE | cvar.CVAR_USERINFO}
var noaim = cvar.Cvar_t{Name: "noaim", String: "0", Flags: cvar.CVAR_ARCHIVE | cvar.CVAR_USERINFO}
var w_switch = cvar.Cvar_t{Name: "w_switch", String: "", Flags: cvar.CVAR_ARCHIVE | cvar.CVAR_USERINFO}
var b_switch = cvar.Cvar_t{Name: "b_switch", String: "", Flags: cvar.CVAR_ARCHIVE | cvar.CVAR_USERINFO}

var imitatedclientnum int
var imitatedosnum int

// draw flat globals
var draw_flat [3][3]float32

var host_skipframe bool // used in demo playback

var fps_count int

var cl_vidinitialised bool

var cl_net_message_buffer [MAX_MSGLEN * 2]byte

func net_maxfps_callback(v *cvar.Cvar_t, str string) bool {
	value := qtext.Q_atof(str)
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

func net_lag_callback(v *cvar.Cvar_t, str string) bool {
	value := qtext.Q_atof(str)
	if cls.netqw != nil {
		NetQW_SetLag(cls.netqw, uint(value*1000))
	}
	return false
}

func net_lag_ezcheat_callback(v *cvar.Cvar_t, str string) bool {
	value := qtext.Q_atof(str)
	if cls.netqw != nil {
		NetQW_SetLagEzcheat(cls.netqw, qmath.B2i(value != 0))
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
	"classicQ v" + version.CLASSICQ_VERSION,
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
	version.QW_PLATFORM,
	"Cygwin",
	"Linux",
	"MorphOS",
	"Win32",
}

func cl_imitate_client_callback(v *cvar.Cvar_t, str string) bool {
	i := 0
	for ; i < len(validclientnames); i++ {
		if qtext.Q_strcasecmp(validclientnames[i], str) == 0 {
			break
		}
	}

	if i == len(validclientnames) {
		console.Com_Printf("Client name \"%s\" is invalid. Valid client names are:\n", str)
		for i := 0; i < len(validclientnames); i++ {
			console.Com_Printf(" - %s\n", validclientnames[i])
		}
		return true
	}

	if qtext.Q_strcasecmp(str, validclientnames[imitatedclientnum]) == 0 {
		return false
	}

	imitatedclientnum = i

	CL_InitClientVersionInfo()

	console.Com_Printf("Client information will be updated after (re)connecting to a server.\n")

	return false
}

func cl_imitate_os_callback(v *cvar.Cvar_t, str string) bool {
	i := 0
	for ; i < len(validosnames); i++ {
		if qtext.Q_strcasecmp(validosnames[i], str) == 0 {
			break
		}
	}

	if i == len(validosnames) {
		console.Com_Printf("OS name \"%s\" is invalid. Valid OS names are:\n", str)
		for i := 0; i < len(validosnames); i++ {
			console.Com_Printf(" - %s\n", validosnames[i])
		}
		return true
	}

	imitatedosnum = i

	return false
}

var emodel_name = "emodel"
var pmodel_name = "pmodel"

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
	return qtext.Strlcpy(s, 16)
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
	return qtext.Strlcpy(s, 16)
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
	return qtext.Strlcpy(s, 16)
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
		VID_SetCaption(qtext.Va("classicQ: %s", cls.servername))
	}

	console.Con_ClearNotify()
	TP_ExecTrigger("f_spawn")
	Ignore_PostNewMap()

	if key_dest == key_game {
		VID_SetMouseGrab(1)
	}
}

// Cvar system calls this when a CVAR_USERINFO cvar changes
func init() {
	cvar.Cvar_onUserinfo = CL_UserinfoChanged
	cmd.Cmd_frametime = func() float64 { return cls.frametime }
}

func CL_UserinfoChanged(key, str string) {
	s := TP_ParseFunChars(str, false)

	if s != Info_ValueForKey(cls.userinfo, key) {
		cls.userinfo = Info_SetValueForKey(cls.userinfo, key, s, MAX_INFO_STRING)

		if cls.state >= ca_connected {
			if cls.netqw != nil {
				buf := fmt.Sprintf("%csetinfo \"%s\" \"%s\"\n", clc_stringcmd, key, s)
				if len(buf) < 1400 {
					NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
				}
			}
		}
	}
}

func CL_BeginServerConnect() {
	Ruleset_Activate()

	cls.netqw = NetQW_Create(cls.servername, cls.userinfo, uint16(sys.Rand()&0xffff), FTEX_SUPPORTED)
	if cls.netqw != nil {
		console.Com_Printf("Connecting to %s...\n", cls.servername)
		NetQW_SetLag(cls.netqw, uint(net_lag.Value*1000))
		NetQW_SetLagEzcheat(cls.netqw, qmath.B2i(net_lag_ezcheat.Value != 0))
	} else {
		console.Com_Printf("Unable to create connection\n")
	}

	// This is currently needed for /packet to work.
	if !NET_StringToAdr(nil, cls.servername, &cls.server_adr) {
		console.Com_Printf("Bad server address\n")
		return
	}

	if !NET_OpenSocket(NS_CLIENT, cls.server_adr.Type_) {
		console.Com_Printf("Unable to create socket\n")
		return
	}
}

func CL_Connect_f() {
	if qtext.Cmd_Argc() != 2 {
		console.Com_Printf("Usage: %s <server>\n", qtext.Cmd_Argv(0))
		return
	}

	proxy := cl_useproxy.Value != 0 && CL_ConnectedToProxy()

	if proxy {
		cmd.Cbuf_AddText(qtext.Va("say ,connect %s", qtext.Cmd_Argv(1)))
	} else {
		Host_EndGame()
		cls.servername = qtext.Strlcpy(qtext.Cmd_Argv(1), qtext.MAX_OSPATH)
		CL_BeginServerConnect()
	}
}

func CL_ConnectedToProxy() bool {
	qizmo_aliases := []string{"ezcomp", "ezcomp2", "ezcomp3", "f_sens", "f_fps", "f_tj", "f_ta"}

	if cls.state < ca_active {
		return false
	}

	for _, s := range qizmo_aliases {
		alias := cmd.Cmd_FindAlias(s)
		if alias == nil || alias.Flags&cmd.ALIAS_SERVER == 0 {
			return false
		}
	}

	return true
}

func CL_Join_f() {
	if cls.demoplayback {
		console.Com_Printf("Playing a demo, can't join.\n")
		return
	}

	proxy := cl_useproxy.Value != 0 && CL_ConnectedToProxy()

	if qtext.Cmd_Argc() > 2 {
		console.Com_Printf("Usage: %s [server]\n", qtext.Cmd_Argv(0))
		return
	}

	cvar.Cvar_Set(&spectator, "")

	if qtext.Cmd_Argc() == 2 {
		if proxy {
			cmd.Cbuf_AddText(qtext.Va("say ,connect %s\n", qtext.Cmd_Argv(1)))
		} else {
			cmd.Cbuf_AddText(qtext.Va("connect %s\n", qtext.Cmd_Argv(1)))
		}
	} else if cl.z_ext&Z_EXT_JOIN_OBSERVE != 0 {
		cmd.Cbuf_AddText("cmd join\n")
	} else if proxy {
		cmd.Cbuf_AddText("say ,reconnect\n")
	} else {
		cmd.Cbuf_AddText("reconnect\n")
	}
}

func CL_Observe_f() {
	if cls.demoplayback {
		console.Com_Printf("Playing a demo, can't observe.\n")
		return
	}

	proxy := cl_useproxy.Value != 0 && CL_ConnectedToProxy()

	if qtext.Cmd_Argc() > 2 {
		console.Com_Printf("Usage: %s [server]\n", qtext.Cmd_Argv(0))
		return
	}

	if spectator.String == "" || spectator.String == "0" {
		cvar.Cvar_SetValue(&spectator, 1)
	}

	if qtext.Cmd_Argc() == 2 {
		if proxy {
			cmd.Cbuf_AddText(qtext.Va("say ,connect %s\n", qtext.Cmd_Argv(1)))
		} else {
			cmd.Cbuf_AddText(qtext.Va("connect %s\n", qtext.Cmd_Argv(1)))
		}
	} else if cl.z_ext&Z_EXT_JOIN_OBSERVE != 0 {
		cmd.Cbuf_AddText("cmd observe\n")
	} else if proxy {
		cmd.Cbuf_AddText("say ,reconnect\n")
	} else {
		cmd.Cbuf_AddText("reconnect\n")
	}
}

func CL_QTVPlay_f() {
	if qtext.Cmd_Argc() != 2 {
		console.Com_Printf("Usage: %s <stream>\n", qtext.Cmd_Argv(0))
		return
	}

	buf := qtext.Strlcpy(fmt.Sprintf("alias f_qtv \"say .qtv %s\"; connect $sb_qtv_proxy\n", qtext.Cmd_Argv(1)), 512)
	cmd.Cbuf_AddText(buf)
}

func CL_DNS_f() {
	var addr sys.Netaddr

	if qtext.Cmd_Argc() != 2 {
		console.Com_Printf("Usage: %s <address>\n", qtext.Cmd_Argv(0))
		return
	}

	address := qtext.Strlcpy(qtext.Cmd_Argv(1), 128)

	if !NET_StringToAdr(nil, address, &addr) {
		console.Com_Printf("Couldn't look up \"%s\"\n", address)
	} else {
		console.Com_Printf("IP: %s\n", sys.NET_BaseAdrToString(&addr))
		if cname, ok := NET_GetHostnameForAddress(&addr); ok {
			console.Com_Printf("Hostname: %s\n", cname)
		}
	}
}

func CL_ClearState() {
	S_StopAllSounds(true)

	Com_DPrintf("Clearing memory\n")

	CL_CleanupActiveDownload(false)
	cls.downloadtype = dl_none
	cls.downloadnumber = 0

	CL_ClearTEnts()
	CL_ClearScene()
	CL_FreeStatics()

	// wipe the entire cl structure
	cl = clientState_t{}

	SZ_Clear(&cls.netchan.message)

	// clear other arrays
	cl_efrags = [MAX_EFRAGS]efrag_t{}
	cl_dlight_active = [MAX_DLIGHTS / 32]uint32{}
	cl_lightstyle = [MAX_LIGHTSTYLES]lightstyle_t{}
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
// This is also called on Host_Error, so it shouldn't cause any errors
func CL_Disconnect() {
	cl.teamfortress = false
	cls.ftexsupported = 0
	cls.fte2supported = 0
	cls.mvdprotocolextensions1 = 0

	VID_SetCaption("classicQ")

	// stop sounds (especially looping!)
	S_StopAllSounds(true)

	MT_Disconnect()

	if cls.demorecording && cls.state != ca_disconnected {
		CL_Stop_f()
	}

	if cls.demoplayback {
		CL_StopPlayback()
	} else if cls.state != ca_disconnected {
		final := []byte{clc_stringcmd, 'd', 'r', 'o', 'p', 0}
		Netchan_Transmit(&cls.netchan, final)
		Netchan_Transmit(&cls.netchan, final)
		Netchan_Transmit(&cls.netchan, final)
	}

	cls.netchan = netchan_t{}
	cls.server_adr = sys.Netaddr{}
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
	if Info_ValueForKey(cls.userinfo, "rate") != rate.String {
		CL_UserinfoChanged("rate", rate.String)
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

	S_StopAllSounds(true)

	if cls.state == ca_connected {
		console.Com_Printf("reconnecting...\n")
		if cls.netqw != nil {
			NetQW_AppendReliableBuffer(cls.netqw, []byte{clc_stringcmd, 'n', 'e', 'w', 0})
		}
		return
	}

	if cls.servername == "" {
		console.Com_Printf("No server to reconnect to.\n")
		return
	}

	Host_EndGame()
	CL_BeginServerConnect()
}

// the leading int of the current network message, as C reads it in place
func cl_net_message_id() int32 {
	return int32(binary.LittleEndian.Uint32(cl_net_message.data[:4]))
}

// Responses to broadcasts, etc
func CL_ConnectionlessPacket() {
	MSG_BeginReading(&cl_net_message)
	MSG_ReadLong() // skip the -1

	c := MSG_ReadByte()
	if msg_badread {
		return // runt packet
	}

	switch c {
	case A2C_CLIENT_COMMAND: // remote command from gui front end
		console.Com_Printf("%s: client command\n", sys.NET_AdrToString(&cl_net_from))

		if !sys.NET_IsLocalAddress(&cl_net_from) {
			console.Com_Printf("Command packet from remote host.  Ignored.\n")
			return
		}

		cmdtext := qtext.Strlcpy(MSG_ReadString(), 2048)

		s := strings.Trim(MSG_ReadString(), " \t\n\v\f\r")

		if !allowremotecmd && (localid.String == "" || localid.String != s) {
			if localid.String == "" {
				console.Com_Printf("===========================\n")
				console.Com_Printf("Command packet received from local host, but no " +
					"localid has been set.  You may need to upgrade your server " +
					"browser.\n")
				console.Com_Printf("===========================\n")
			} else {
				console.Com_Printf("===========================\n")
				console.Com_Printf("Invalid localid on command packet received from local host. "+
					"\n|%s| != |%s|\n"+
					"You may need to reload your server browser and FuhQuake.\n",
					s, localid.String)
				console.Com_Printf("===========================\n")
				cvar.Cvar_Set(&localid, "")
			}
		} else {
			cmd.Cbuf_AddText(cmdtext)
			cmd.Cbuf_AddText("\n")
			allowremotecmd = false
		}

	case A2C_PRINT: // print command from somewhere
		remaining := cl_net_message.cursize - msg_readcount
		if remaining >= 6 && string(cl_net_message.data[msg_readcount:msg_readcount+6]) == "\\chunk" {
			msg_readcount += 6
			CL_ParseChunkedDownloadOOB()
			break
		}
		console.Com_Printf("%s: print\n", sys.NET_AdrToString(&cl_net_from))
		console.Com_Printf("%s", MSG_ReadString())

	case svc_disconnect:
		if cls.demoplayback {
			console.Com_Printf("\n======== End of demo ========\n\n")
			Host_EndGame()
			Host_Abort()
		}
	}
}

func CL_DoNetQWStuff() {
	var startframe, numframes uint

	NetQW_GenerateFrames(cls.netqw)
	NetQW_CopyFrames(cls.netqw, &cl.frames, &cls.netchan.outgoing_sequence, &startframe, &numframes)

	for numframes != 0 {
		Cam_FinishMove(&cl.frames[startframe].cmd)

		if cls.demorecording {
			CL_WriteDemoCmd(&cl.frames[startframe].cmd)
		}

		startframe++
		startframe &= UPDATE_MASK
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

			SZ_Init(&cl_net_message, cl_net_message_buffer[:], len(cl_net_message_buffer))
			cl_net_message.cursize = int(size)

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
	for NET_GetPacket(NS_CLIENT, &cl_net_message, &cl_net_from) {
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

		if cl_net_message.cursize < 8 && !cls.mvdplayback {
			Com_DPrintf("%s: Runt packet\n", sys.NET_AdrToString(&cl_net_from))
			continue
		}

		if cls.mvdplayback {
			MSG_BeginReading(&cl_net_message)
		} else {
			MSG_BeginReading(&cl_net_message)
			cls.netchan.incoming_sequence = MSG_ReadLong() & 0x7fffffff
			cls.netchan.incoming_acknowledged = MSG_ReadLong() & 0x7fffffff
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

	if con_clearnotify.Value != 0 {
		console.Con_ClearNotify()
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

	cvar.Cvar_ForceSet(&cl_cmdline, saved_args)
}

func CL_CvarInit() {
	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_CHAT)
	cvar.Cvar_Register(&cl_parseWhiteText)
	cvar.Cvar_Register(&cl_chatsound)
	cvar.Cvar_Register(&qtv_chatprefix)
	cvar.Cvar_Register(&qtv_gamechatprefix)
	cvar.Cvar_Register(&qtv_skipchained)
	cvar.Cvar_Register(&cl_floodprot)
	cvar.Cvar_Register(&cl_fp_messages)
	cvar.Cvar_Register(&cl_fp_persecond)

	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_SCREEN)
	cvar.Cvar_Register(&cl_shownet)

	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_SBAR)
	cvar.Cvar_Register(&cl_sbar)
	cvar.Cvar_Register(&cl_hudswap)

	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_VIEWMODEL)
	cvar.Cvar_Register(&cl_filterdrawviewmodel)

	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_EYECANDY)
	cvar.Cvar_Register(&cl_model_bobbing)
	cvar.Cvar_Register(&cl_nolerp)
	cvar.Cvar_Register(&cl_maxfps)
	cvar.Cvar_Register(&cl_deadbodyfilter)
	cvar.Cvar_Register(&cl_gibfilter)
	cvar.Cvar_Register(&cl_muzzleflash)
	cvar.Cvar_Register(&cl_rocket2grenade)
	cvar.Cvar_Register(&r_explosiontype)
	cvar.Cvar_Register(&r_lightflicker)
	cvar.Cvar_Register(&r_rockettrail)
	cvar.Cvar_Register(&r_grenadetrail)
	cvar.Cvar_Register(&r_powerupglow)
	cvar.Cvar_Register(&r_rocketlight)
	cvar.Cvar_Register(&r_explosionlight)
	cvar.Cvar_Register(&r_rocketlightcolor)
	cvar.Cvar_Register(&r_explosionlightcolor)
	cvar.Cvar_Register(&r_flagcolor)
	cvar.Cvar_Register(&cl_trueLightning)

	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_DEMO)
	cvar.Cvar_Register(&cl_demospeed)
	cvar.Cvar_Register(&cl_demoPingInterval)
	cvar.Cvar_Register(&qizmo_dir)

	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_SOUND)
	cvar.Cvar_Register(&cl_staticsounds)

	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_USERINFO)
	cvar.Cvar_Register(&team)
	cvar.Cvar_Register(&spectator)
	cvar.Cvar_Register(&skin)
	cvar.Cvar_Register(&rate)
	cvar.Cvar_Register(&noaim)
	cvar.Cvar_Register(&name)
	cvar.Cvar_Register(&msg)
	cvar.Cvar_Register(&topcolor)
	cvar.Cvar_Register(&bottomcolor)
	cvar.Cvar_Register(&w_switch)
	cvar.Cvar_Register(&b_switch)

	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_VIEW)
	cvar.Cvar_Register(&default_fov)

	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_NETWORK)
	cvar.Cvar_Register(&cl_predictPlayers)
	cvar.Cvar_Register(&cl_solidPlayers)
	cvar.Cvar_Register(&cl_oldPL)
	cvar.Cvar_Register(&cl_timeout)
	cvar.Cvar_Register(&cl_useproxy)
	cvar.Cvar_Register(&net_maxfps)
	cvar.Cvar_Register(&net_lag)
	cvar.Cvar_Register(&net_lag_ezcheat)

	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_CONSOLE)
	cvar.Cvar_Register(&con_clearnotify)

	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_NO_GROUP)
	cvar.Cvar_Register(&password)
	cvar.Cvar_Register(&rcon_password)
	cvar.Cvar_Register(&rcon_address)
	cvar.Cvar_Register(&localid)
	cvar.Cvar_Register(&cvar.Cl_warncmd)
	cvar.Cvar_Register(&cl_cmdline)
	cvar.Cvar_ResetCurrentGroup()

	cvar.Cvar_Register(&cl_confirmquit)

	cvar.Cvar_Register(&cl_imitate_client)
	cvar.Cvar_Register(&cl_imitate_os)

	cvar.Cvar_Register(&r_drawflat_enable)
	cvar.Cvar_Register(&r_drawflat_floors_ceilings)
	cvar.Cvar_Register(&r_drawflat_slopes)
	cvar.Cvar_Register(&r_drawflat_walls)

	cmd.Cmd_AddLegacyCommand("demotimescale", "cl_demospeed")
	cmd.Cmd_AddLegacyCommand("cl_fakeshaft", "cl_trueLightning")

	CL_InitCommands()

	cmd.Cmd_AddCommand("r_drawflat", R_DrawFlat_f)
	cmd.Cmd_AddCommand("r_drawflat_shoot", R_DrawFlatShoot_f)
	cmd.Cmd_AddCommand("r_drawflat_shoot_unset", R_DrawFlatShootUnset_f)
	cmd.Cmd_AddCommand("r_drawflat_set", R_DrawFlat_Set_f)
	cmd.Cmd_AddCommand("r_drawflat_unset", R_DrawFlat_Unset_f)
	cmd.Cmd_AddCommand("r_drawflat_writeconfig", R_DrawFlat_Write_Config)
	cmd.Cmd_AddCommand("disconnect", CL_Disconnect_f)
	cmd.Cmd_AddCommand("connect", CL_Connect_f)
	cmd.Cmd_AddCommand("join", CL_Join_f)
	cmd.Cmd_AddCommand("observe", CL_Observe_f)
	cmd.Cmd_AddCommand("qtvplay", CL_QTVPlay_f)
	cmd.Cmd_AddCommand("dns", CL_DNS_f)
	cmd.Cmd_AddCommand("reconnect", CL_Reconnect_f)
	cmd.Cmd_AddMacro("connectiontype", CL_Macro_ConnectionType)
	cmd.Cmd_AddMacro("demoplayback", CL_Macro_Demoplayback)
	cmd.Cmd_AddMacro("matchstatus", CL_Macro_Serverstatus)
	cmd.Cmd_AddCommand("toggleconsole", ToggleConsole_f)
}

func CL_InitClientVersionInfo() {
	cls.userinfo = Info_RemoveKey(cls.userinfo, "*FuhQuake")
	cls.userinfo = Info_RemoveKey(cls.userinfo, "*client")
	cls.userinfo = Info_RemoveKey(cls.userinfo, "*Fodquake")
	cls.userinfo = Info_RemoveKey(cls.userinfo, "*classicQ")

	if imitatedclientnum == CLIENT_EZQUAKE_1144 {
		cls.userinfo = Info_SetValueForStarKey(cls.userinfo, "*client", "ezQuake 1144", MAX_INFO_STRING)
	} else if imitatedclientnum == CLIENT_EZQUAKE_1517 {
		cls.userinfo = Info_SetValueForStarKey(cls.userinfo, "*client", "ezQuake 1517", MAX_INFO_STRING)
	} else if imitatedclientnum == CLIENT_EZQUAKE_1_8_2 {
		cls.userinfo = Info_SetValueForStarKey(cls.userinfo, "*client", "ezQuake 2029", MAX_INFO_STRING)
	} else if imitatedclientnum == CLIENT_FUHQUAKE_0_31_675 {
		cls.userinfo = Info_SetValueForStarKey(cls.userinfo, "*FuhQuake", "0.31", MAX_INFO_STRING)
	} else {
		cls.userinfo = Info_SetValueForStarKey(cls.userinfo, "*classicQ", version.CLASSICQ_VERSION, MAX_INFO_STRING)
	}
}

func CL_Init() {
	if dedicated {
		return
	}

	SZ_Init(&cl_net_message, cl_net_message_buffer[:], len(cl_net_message_buffer))

	cls.state = ca_disconnected
	cls.gamedirfile = fs.Com_gamedirfile
	cls.gamedir = fs.Com_gamedir

	W_LoadWadFile("gfx.wad")

	FChecks_Init()

	host_basepal = fs.FS_LoadMallocFile("gfx/palette.lmp")
	if host_basepal == nil {
		sys.Sys_Error("Couldn't load gfx/palette.lmp")
	}
	FMod_CheckModel("gfx/palette.lmp", host_basepal, fs.Com_filesize)
	host_colormap = fs.FS_LoadMallocFile("gfx/colormap.lmp")
	if host_colormap == nil {
		sys.Sys_Error("Couldn't load gfx/colormap.lmp")
	}
	FMod_CheckModel("gfx/colormap.lmp", host_colormap, fs.Com_filesize)

	sys.Sys_IO_Create_Directory(qtext.Va("%s/qw", fs.Com_basedir))
	sys.Sys_IO_Create_Directory(qtext.Va("%s/classicq", fs.Com_basedir))

	Key_Init()
	V_Init()

	VID_Init(host_basepal)
	cl_vidinitialised = true
	Image_Init()
	S_Init()
	CDAudio_Init()

	cls.userinfo = Info_SetValueForStarKey(cls.userinfo, "*z_ext", qtext.Va("%d", SUPPORTED_EXTENSIONS), MAX_SERVERINFO_STRING)

	CL_InitClientVersionInfo()

	if !CL_InitEnts() {
		sys.Sys_Error("CL_InitEnts() failed\n")
	}
	CL_InitTEnts()

	MT_Init()
	CL_Demo_Init()
	Ignore_Init()
	Stats_Init()
	console.Com_Printf("System sleep granularity: %d us\n", sys.Sleep_Init())
	M_Init()
}

//============================================================================

func CL_BeginLocalConnection() {
	S_StopAllSounds(true)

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
		if cl_maxfps.Value == 0 {
			return 0
		}
		fps = max(30.0, float64(cl_maxfps.Value))
	} else {
		if cl_maxfps.Value == 0 {
			return 0
		}
		fps = max(30.0, float64(cl_maxfps.Value))
	}

	return 1 / fps
}

var cl_extratime = 0.001

func CL_Frame(time float64) {
	var key keynum_t
	var down bool

	cl_extratime += time

	minframetime := CL_MinFrameTime()

	if cl_extratime < minframetime {
		sys.Sleep_Sleep(uint((minframetime - cl_extratime) * 1000000))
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
			cls.frametime *= float64(qtext.Bound(float32(0), cl_demospeed.Value, float32(20)))
		}
		if !host_skipframe {
			cls.demotime += cls.frametime
		}
		host_skipframe = false
	}

	// a -dump run uses the frame clock, not the wall clock
	if dump.Dump_Active() {
		cls.realtime += cls.frametime
	} else {
		cls.realtime = sys.Sys_DoubleTime()
	}

	if cl.paused == 0 {
		cl.time += cls.frametime
		cl.servertime += cls.frametime
		cl.stats[STAT_TIME] = int(cl.servertime * 1000)
		cl.gametime += cls.frametime
	}

	if cls.demoplayback {
		cl.gametime = cls.realactualdemotime - cls.demotimeoffset
	}

	focuschanged := VID_FocusChanged()

	M_PerFramePreRender()

	for VID_GetKeyEvent(&key, &down) {
		Key_Event(int(key), down)
	}

	if focuschanged {
		Key_ClearStates()
	}

	// process console commands
	cmd.Cbuf_Execute()

	// fetch results from server
	CL_ReadPackets()

	if cls.mvdplayback {
		MVD_Interpolate()
	}

	// process stuffed commands
	cmd.Cbuf_ExecuteEx(cmd.Cbuf_svc)

	if !cls.demoplayback || cls.mvdplayback {
		Mouse_GetViewAngles(&cl.viewangles)
	}

	if cls.netqw != nil {
		CL_DoNetQWStuff()
		CL_SendChunkedDownloadRequests()
		if cl.spectator != 0 {
			var cmd usercmd_t
			Cam_Track(&cmd)
		}
	} else if cls.mvdplayback {
		frame := &cl.frames[cls.netchan.outgoing_sequence&UPDATE_MASK]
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

		cls.netchan.outgoing_sequence++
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
	if cls.state == ca_active {
		S_Update(r_origin, vpn, vright, vup)
	} else {
		S_Update(qmath.Vec3_origin, qmath.Vec3_origin, qmath.Vec3_origin, qmath.Vec3_origin)
	}

	CDAudio_Update()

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
	CDAudio_Shutdown()
	S_Shutdown()
	TP_Shutdown()
	Log_Shutdown()
	if cl_vidinitialised {
		VID_Shutdown()
	}
	host_basepal = nil
	host_colormap = nil
	W_UnloadWadFile()
}

// ---- r_drawflat ----

func Point_On_Surface(points []qmath.Vec3_t, count int, point qmath.Vec3_t) int {
	var temp3, temp4, p, q qmath.Vec3_t

	qmath.VectorSubtract(points[count-1], point, &temp3)
	qmath.VectorSubtract(points[0], point, &temp4)

	qmath.CrossProduct(temp3, temp4, &p)

	for i := 0; i < count-1; i++ {
		qmath.VectorSubtract(points[i], point, &temp3)
		qmath.VectorSubtract(points[i+1], point, &temp4)
		qmath.CrossProduct(temp3, temp4, &q)
		if qmath.DotProduct(p, q) < 0 {
			return 0
		}
	}

	return 1
}

func r_drawflat_enable_callback(v *cvar.Cvar_t, str string) bool {
	return false
}

func r_drawflat_walls_callback(v *cvar.Cvar_t, str string) bool {
	ts := qtext.Tokenize_String(str)
	if ts == nil {
		return true
	}

	if ts.Count != 1 && ts.Count != 3 {
		console.Com_Printf("usage: %s [r] [g] [b] or off, colors should be in the range of 0 to 1.\n", v.Name)
		return true
	}

	if ts.Count == 1 {
		if ts.Tokens[0] != "off" {
			console.Com_Printf("usage: %s [r] [g] [b] or off, colors should be in the range of 0 to 1.\n", v.Name)
			return true
		}
		R_Draw_Flat(-1, 1, -1, 1, 0, 0, 0, 0, 0, true)
		return false
	}

	if ts.Count == 3 {
		r := float32(qtext.Bound(0, qtext.Atof(ts.Tokens[0]), 1))
		g := float32(qtext.Bound(0, qtext.Atof(ts.Tokens[1]), 1))
		b := float32(qtext.Bound(0, qtext.Atof(ts.Tokens[2]), 1))

		draw_flat[0][0] = r
		draw_flat[0][1] = g
		draw_flat[0][2] = b

		R_Draw_Flat(-1, 1, -1, 1, 0, 0, r, g, b, false)
		return false
	}

	return true
}

func r_drawflat_floors_ceilings_callback(v *cvar.Cvar_t, str string) bool {
	ts := qtext.Tokenize_String(str)
	if ts == nil {
		return true
	}

	if ts.Count != 1 && ts.Count != 3 {
		console.Com_Printf("usage: %s [r] [g] [b] or off, colors should be in the range of 0 to 1.\n", v.Name)
		return true
	}

	if ts.Count == 1 {
		if ts.Tokens[0] != "off" {
			console.Com_Printf("usage: %s [r] [g] [b] or off, colors should be in the range of 0 to 1.\n", v.Name)
			return true
		}
		R_Draw_Flat(-1, 1, -1, 1, -1, -1, 0, 0, 0, true)
		R_Draw_Flat(-1, 1, -1, 1, 1, 1, 0, 0, 0, true)
		return false
	}

	if ts.Count == 3 {
		r := float32(qtext.Bound(0, qtext.Atof(ts.Tokens[0]), 1))
		g := float32(qtext.Bound(0, qtext.Atof(ts.Tokens[1]), 1))
		b := float32(qtext.Bound(0, qtext.Atof(ts.Tokens[2]), 1))

		draw_flat[1][0] = r
		draw_flat[1][1] = g
		draw_flat[1][2] = b

		R_Draw_Flat(-1, 1, -1, 1, -1, -1, r, g, b, false)
		R_Draw_Flat(-1, 1, -1, 1, 1, 1, r, g, b, false)
		return false
	}

	return true
}

func r_drawflat_slopes_callback(v *cvar.Cvar_t, str string) bool {
	ts := qtext.Tokenize_String(str)
	if ts == nil {
		return true
	}

	if ts.Count != 1 && ts.Count != 3 {
		console.Com_Printf("usage: %s [r] [g] [b] or off, colors should be in the range of 0 to 1.\n", v.Name)
		return true
	}

	if ts.Count == 1 {
		if ts.Tokens[0] != "off" {
			console.Com_Printf("usage: %s [r] [g] [b] or off, colors should be in the range of 0 to 1.\n", v.Name)
			return true
		}
		R_Draw_Flat(-1, 1, -1, 1, -0.99999, -0.00001, 0, 0, 0, true)
		R_Draw_Flat(-1, 1, -1, 1, 0.00001, 0.99999, 0, 0, 0, true)
		return false
	}

	if ts.Count == 3 {
		r := float32(qtext.Bound(0, qtext.Atof(ts.Tokens[0]), 1))
		g := float32(qtext.Bound(0, qtext.Atof(ts.Tokens[1]), 1))
		b := float32(qtext.Bound(0, qtext.Atof(ts.Tokens[2]), 1))

		draw_flat[2][0] = r
		draw_flat[2][1] = g
		draw_flat[2][2] = b

		R_Draw_Flat(-1, 1, -1, 1, -0.99999, -0.00001, r, g, b, false)
		R_Draw_Flat(-1, 1, -1, 1, 0.00001, 0.99999, r, g, b, false)
		return false
	}

	return true
}

func R_DrawFlat_UpdateSurface(model *model_t, surface *msurface_t) {
	if model.vertcolours != nil {
		if surface.polys != nil {
			for i := surface.polys.firstindex; i < surface.polys.firstindex+surface.polys.numverts; i++ {
				model.vertcolours[i*3+0] = surface.color[0]
				model.vertcolours[i*3+1] = surface.color[1]
				model.vertcolours[i*3+2] = surface.color[2]
			}

			model.surface_colours_dirty = true
		}
	}
}

// the surface polygon the view ray ends on, as in the two shoot commands
func drawflatShotSurfaces(model *model_t, trace *pmtrace_t, hit func(*msurface_t)) {
	leaf := Mod_PointInLeaf(trace.endpos, model)

	if leaf == nil {
		console.Com_Printf("no leaf returned\n")
		return
	}

	marksurface := leaf.firstmarksurfacenum
	for i := 0; i < leaf.nummarksurfaces; i, marksurface = i+1, marksurface+1 {
		surface := &model.surfaces[model.marksurfaces[marksurface]]

		points := make([]qmath.Vec3_t, surface.numedges)
		for x := 0; x < surface.numedges; x++ {
			e := model.surfedges[surface.firstedge+x]
			if ae := e; (ae < 0 && -ae >= model.numedges) || ae >= model.numedges {
				return
			}

			var vertex *mvertex_t
			if e >= 0 {
				vertex = &model.vertexes[model.edges[e].v[0]]
			} else {
				vertex = &model.vertexes[model.edges[-e].v[1]]
			}
			points[x] = vertex.position
		}

		if Point_On_Surface(points, surface.numedges, trace.endpos) != 0 && trace.draw_plane == surface.plane {
			hit(surface)
		}
	}
}

func R_DrawFlatShoot_f() {
	var vec, vec1 qmath.Vec3_t
	var color [3]float32

	if qtext.Cmd_Argc() != 4 {
		console.Com_Printf("Usage: r_drawflat_shoot [r] [g] [b], colors should be in range of 0 to 1\n")
		return
	}

	if cl.worldmodel == nil {
		console.Com_Printf("No map loaded, can't set surface color\n")
		return
	}

	color[0] = float32(qtext.Bound(0, qtext.Atof(qtext.Cmd_Argv(1)), 1))
	color[1] = float32(qtext.Bound(0, qtext.Atof(qtext.Cmd_Argv(2)), 1))
	color[2] = float32(qtext.Bound(0, qtext.Atof(qtext.Cmd_Argv(3)), 1))

	model := cl.worldmodel
	qmath.AngleVectors(r_refdef.viewangles, &vec1, nil, nil)

	qmath.VectorMA(r_refdef.vieworg, 10000.0, vec1, &vec)

	trace := PM_TraceLine(r_refdef.vieworg, vec)

	drawflatShotSurfaces(model, &trace, func(surface *msurface_t) {
		surface.is_drawflat = 1
		surface.color[0] = color[0]
		surface.color[1] = color[1]
		surface.color[2] = color[2]

		R_DrawFlat_UpdateSurface(model, surface)
	})
}

func R_DrawFlatShootUnset_f() {
	var vec, vec1 qmath.Vec3_t

	if cl.worldmodel == nil {
		console.Com_Printf("No map loaded, can't set surface color\n")
		return
	}

	model := cl.worldmodel
	qmath.AngleVectors(r_refdef.viewangles, &vec1, nil, nil)

	qmath.VectorMA(r_refdef.vieworg, 10000.0, vec1, &vec)

	trace := PM_TraceLine(r_refdef.vieworg, vec)

	drawflatShotSurfaces(model, &trace, func(surface *msurface_t) {
		surface.is_drawflat = 0

		R_DrawFlat_UpdateSurface(model, surface)
	})
}

func R_Draw_Flat(x_lower_limit, x_upper_limit, y_lower_limit, y_upper_limit, z_lower_limit, z_upper_limit, r, g, b float32, unset bool) {
	if cl.worldmodel == nil {
		return
	}

	model := cl.worldmodel

	for i := 0; i < model.numsurfaces; i++ {
		vec := model.surfaces[i].plane.Normal
		qmath.VectorNormalize(&vec)
		if vec[2] <= z_upper_limit && vec[2] >= z_lower_limit &&
			vec[1] <= y_upper_limit && vec[1] >= y_lower_limit &&
			vec[0] <= x_upper_limit && vec[0] >= x_lower_limit {
			if unset {
				model.surfaces[i].is_drawflat = 0
			} else {
				model.surfaces[i].is_drawflat = 1
				model.surfaces[i].color[0] = r
				model.surfaces[i].color[1] = g
				model.surfaces[i].color[2] = b
			}

			R_DrawFlat_UpdateSurface(model, &model.surfaces[i])
		}
	}
}

func R_DrawFlat_f() {
	var limit [6]float32
	var color [3]float32

	if qtext.Cmd_Argc() != 10 {
		console.Com_Printf("Usage: r_drawflat [x_lower_limit] [x_upper_limit] [y_lower_limit] [y_upper_limit] [z_lower_limit] [z_upper_limit] [r] [g] [b], limits go from -1 to 1, colors should be in the range of 0 to 1.\n")
		return
	}

	limit[0] = float32(qtext.Atof(qtext.Cmd_Argv(1)))
	limit[1] = float32(qtext.Atof(qtext.Cmd_Argv(2)))
	limit[2] = float32(qtext.Atof(qtext.Cmd_Argv(3)))
	limit[3] = float32(qtext.Atof(qtext.Cmd_Argv(4)))
	limit[4] = float32(qtext.Atof(qtext.Cmd_Argv(5)))
	limit[5] = float32(qtext.Atof(qtext.Cmd_Argv(6)))
	color[0] = float32(qtext.Bound(0, qtext.Atof(qtext.Cmd_Argv(7)), 1))
	color[1] = float32(qtext.Bound(0, qtext.Atof(qtext.Cmd_Argv(8)), 1))
	color[2] = float32(qtext.Bound(0, qtext.Atof(qtext.Cmd_Argv(9)), 1))

	R_Draw_Flat(limit[0], limit[1], limit[2], limit[3], limit[4], limit[5], color[0], color[1], color[2], true)
}

func R_DrawFlat_Set_f() {
	if qtext.Cmd_Argc() != 5 {
		console.Com_Printf("Usage: r_drawflat_set [surface] [r] [g] [b], colors should be in range of 0 to 1\n")
		return
	}

	if cl.worldmodel == nil {
		console.Com_Printf("No map loaded, can't set surface color\n")
		return
	}

	model := cl.worldmodel

	surface := qtext.Atoi(qtext.Cmd_Argv(1))
	r := float32(qtext.Bound(0, qtext.Atof(qtext.Cmd_Argv(2)), 1))
	g := float32(qtext.Bound(0, qtext.Atof(qtext.Cmd_Argv(3)), 1))
	b := float32(qtext.Bound(0, qtext.Atof(qtext.Cmd_Argv(4)), 1))

	if surface < 0 || surface >= model.numsurfaces {
		console.Com_Printf("Surface out of range.\n")
		return
	}

	model.surfaces[surface].is_drawflat = 1
	model.surfaces[surface].color[0] = r
	model.surfaces[surface].color[1] = g
	model.surfaces[surface].color[2] = b

	R_DrawFlat_UpdateSurface(model, &model.surfaces[surface])
}

func R_DrawFlat_Unset_f() {
	if cl.worldmodel == nil {
		return
	}

	if qtext.Cmd_Argc() != 2 {
		console.Com_Printf("Usage: r_drawflat_unset [surface number]\n")
		return
	}

	model := cl.worldmodel

	surface := qtext.Atoi(qtext.Cmd_Argv(1))

	if surface < 0 || surface >= model.numsurfaces {
		console.Com_Printf("Surface out of range.\n")
		return
	}

	model.surfaces[surface].is_drawflat = 0
}

func R_DrawFlat_Write_Config() {
	if cl.worldmodel == nil {
		return
	}

	model := cl.worldmodel

	file := qtext.Va("%s/qw/%s.dfcfg", fs.Com_basedir, mapname.String)

	if f, err := os.Open(file); err == nil {
		f.Close()
		if qtext.Cmd_Argc() != 2 {
			console.Com_Printf("File \"%s\" exists. Please use \"r_drawflat_writeconfig overwrite\" to overwrite the old file.\n", mapname.String)
			return
		} else {
			if qtext.Cmd_Argv(1) != "overwrite" {
				console.Com_Printf("If you really want to overwrite please spell overwrite right.\n")
				return
			}
		}
	}

	f, err := os.Create(file)
	if err != nil {
		return
	}

	for i := 0; i < model.numsurfaces; i++ {
		if model.surfaces[i].is_drawflat == 1 {
			fmt.Fprintf(f, "r_drawflat_set %d %f %f %f\n", i, model.surfaces[i].color[0], model.surfaces[i].color[1], model.surfaces[i].color[2])
		}
	}
	f.Close()
}

func R_DrawFlat_NewMap() {
	if r_drawflat_enable.Value != 1 {
		return
	}

	if r_drawflat_walls.String != "off" {
		R_Draw_Flat(-1, 1, -1, 1, 0, 0, draw_flat[0][0], draw_flat[0][1], draw_flat[0][2], false)
	}

	if r_drawflat_floors_ceilings.String != "off" {
		R_Draw_Flat(-1, 1, -1, 1, -1, -1, draw_flat[1][0], draw_flat[1][1], draw_flat[1][2], false)
		R_Draw_Flat(-1, 1, -1, 1, 1, 1, draw_flat[1][0], draw_flat[1][1], draw_flat[1][2], false)
	}

	if r_drawflat_slopes.String != "off" {
		R_Draw_Flat(-1, 1, -1, 1, -0.99999, -0.00001, draw_flat[2][0], draw_flat[2][1], draw_flat[2][2], false)
		R_Draw_Flat(-1, 1, -1, 1, 0.00001, 0.99999, draw_flat[2][0], draw_flat[2][1], draw_flat[2][2], false)
	}

	cmd.Cbuf_AddText(qtext.Va("exec %s.dfcfg\n", mapname.String))
}
