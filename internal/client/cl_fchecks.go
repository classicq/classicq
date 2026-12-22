// Copyright (C) 2001-2002       A Nourai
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
// See the included (GNU.txt) GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program; if not, write to the Free Software
// Foundation, Inc., 59 Temple Place - Suite 330, Boston, MA  02111-1307, USA.

package client

import (
	"fmt"
	"math/bits"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/netchan"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
	"github.com/classicq/classicq/internal/sys"
	"github.com/classicq/classicq/internal/version"
)

// cl_fchecks.c: answers to the f_version, f_skins, f_modified, f_server and
// f_ruleset requests in chat

func (c *Client) FChecks_VersionResponse() {
	reply := fmt.Sprintf("%s %s:"+version.Arch, fversion_clientnames[c.imitatedclientnum], fversion_osnames[c.imitatedosnum])
	if c.imitatedclientnum == CLIENT_CLASSICQ {
		// braces make the text white in the chat of the clients that parse them
		reply = "{" + reply + "}"
	}
	cmd.AddText("say " + reply + "\n")
}

func (c *Client) FChecks_FServerResponse() {
	var adr sys.Addr

	if !netchan.ResolveAddr(c.Cls.servername, &adr) {
		return
	}

	if adr.Type == sys.IPv4 && adr.V4.Port == 0 {
		adr.V4.Port = bits.ReverseBytes16(protocol.PortServer)
	} else if adr.Type == sys.IPv6 && adr.V6.Port == 0 {
		adr.V6.Port = bits.ReverseBytes16(protocol.PortServer)
	}

	cmd.AddText(fmt.Sprintf("say classicQ f_server response: %s\n", adr.String()))
}

func FChecks_SkinsResponse(fbskins float32) {
	cmd.AddText(fmt.Sprintf("say All skins %d%% fullbright\n", int(fbskins*100)))
}

func (c *Client) FChecks_VersionRequest(s string) bool {
	if c.Cl.Spectator != 0 || (c.f_version_reply_time != 0 && c.Cls.Realtime-float64(c.f_version_reply_time) < 20) {
		return false
	}

	if c.Util_F_Match(s, "f_version") || c.Util_F_Match(s, "fuh_version") {
		c.FChecks_VersionResponse()
		c.f_version_reply_time = float32(c.Cls.Realtime)
		return true
	}
	return false
}

func (c *Client) FChecks_SkinRequest(s string) bool {
	fbskins := qtext.Bound(0, render.FullbrightSkins.Float(), c.Cl.fbskins)
	if c.Cl.Spectator != 0 || fbskins == 0 || (c.f_skins_reply_time != 0 && c.Cls.Realtime-float64(c.f_skins_reply_time) < 20) {
		return false
	}

	if c.Util_F_Match(s, "f_skins") {
		FChecks_SkinsResponse(fbskins)
		c.f_skins_reply_time = float32(c.Cls.Realtime)
		return true
	}
	return false
}

func (c *Client) FChecks_CheckFModRequest(s string) bool {
	if c.Cl.Spectator != 0 || (c.f_mod_reply_time != 0 && c.Cls.Realtime-float64(c.f_mod_reply_time) < 20) {
		return false
	}

	if c.Util_F_Match(s, "f_modified") {
		c.FMod_Response()
		c.f_mod_reply_time = float32(c.Cls.Realtime)
		return true
	}
	return false
}

func (c *Client) FChecks_CheckFServerRequest(s string) bool {
	var adr sys.Addr

	if c.Cl.Spectator != 0 || (c.f_server_reply_time != 0 && c.Cls.Realtime-float64(c.f_server_reply_time) < 20) {
		return false
	}

	if c.Util_F_Match(s, "f_server") && netchan.ResolveAddr(c.Cls.servername, &adr) {
		c.FChecks_FServerResponse()
		c.f_server_reply_time = float32(c.Cls.Realtime)
		return true
	}
	return false
}

func (c *Client) FChecks_CheckFRulesetRequest(s string) bool {
	if c.Cl.Spectator != 0 || (c.f_ruleset_reply_time != 0 && c.Cls.Realtime-float64(c.f_ruleset_reply_time) < 20) {
		return false
	}

	if c.Util_F_Match(s, "f_ruleset") {
		cmd.AddText(fmt.Sprintf("say classicQ Ruleset: %s\n", c.Ruleset_GetName()))
		c.f_ruleset_reply_time = float32(c.Cls.Realtime)
		return true
	}
	return false
}

func (c *Client) FChecks_CheckRequest(s string) {
	c.FChecks_VersionRequest(s)
	c.FChecks_SkinRequest(s)
	c.FChecks_CheckFModRequest(s)
	c.FChecks_CheckFServerRequest(s)
	c.FChecks_CheckFRulesetRequest(s)
}

func (c *Client) FChecks_CvarInit() {
	cmd.AddCommand("fuh_version", c.FChecks_VersionResponse)
	cmd.AddCommand("f_server", c.FChecks_FServerResponse)
}

func FChecks_Init() {
}
