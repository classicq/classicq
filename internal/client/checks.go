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

func (c *Client) versionReply() {
	reply := fmt.Sprintf("%s %s:"+version.Arch, versionClientNames[c.imitatedClientNum], versionOSNames[c.imitatedOSNum])
	if c.imitatedClientNum == clientClassicQ {
		// braces make the text white in the chat of the clients that parse them
		reply = "{" + reply + "}"
	}
	cmd.AddText("say " + reply + "\n")
}

func (c *Client) serverReply() {
	var addr sys.Addr

	if !netchan.ResolveAddr(c.Session.serverName, &addr) {
		return
	}

	if addr.Type == sys.IPv4 && addr.V4.Port == 0 {
		addr.V4.Port = bits.ReverseBytes16(protocol.PortServer)
	} else if addr.Type == sys.IPv6 && addr.V6.Port == 0 {
		addr.V6.Port = bits.ReverseBytes16(protocol.PortServer)
	}

	cmd.AddText(fmt.Sprintf("say classicQ f_server response: %s\n", addr.String()))
}

func skinsReply(fbSkins float32) {
	cmd.AddText(fmt.Sprintf("say All skins %d%% fullbright\n", int(fbSkins*100)))
}

func (c *Client) versionRequest(s string) bool {
	if c.Game.Spectator != 0 || (c.versionReplyTime != 0 && c.Session.RealTime-float64(c.versionReplyTime) < 20) {
		return false
	}

	if c.fMatch(s, "f_version") || c.fMatch(s, "fuh_version") {
		c.versionReply()
		c.versionReplyTime = float32(c.Session.RealTime)
		return true
	}
	return false
}

func (c *Client) skinsRequest(s string) bool {
	fbSkins := qtext.Bound(0, render.FullbrightSkins.Float(), c.Game.fullbrightSkins)
	if c.Game.Spectator != 0 || fbSkins == 0 || (c.skinsReplyTime != 0 && c.Session.RealTime-float64(c.skinsReplyTime) < 20) {
		return false
	}

	if c.fMatch(s, "f_skins") {
		skinsReply(fbSkins)
		c.skinsReplyTime = float32(c.Session.RealTime)
		return true
	}
	return false
}

func (c *Client) checkModRequest(s string) bool {
	if c.Game.Spectator != 0 || (c.modReplyTime != 0 && c.Session.RealTime-float64(c.modReplyTime) < 20) {
		return false
	}

	if c.fMatch(s, "f_modified") {
		c.modifiedReply()
		c.modReplyTime = float32(c.Session.RealTime)
		return true
	}
	return false
}

func (c *Client) checkServerRequest(s string) bool {
	var addr sys.Addr

	if c.Game.Spectator != 0 || (c.serverReplyTime != 0 && c.Session.RealTime-float64(c.serverReplyTime) < 20) {
		return false
	}

	if c.fMatch(s, "f_server") && netchan.ResolveAddr(c.Session.serverName, &addr) {
		c.serverReply()
		c.serverReplyTime = float32(c.Session.RealTime)
		return true
	}
	return false
}

func (c *Client) checkRulesetRequest(s string) bool {
	if c.Game.Spectator != 0 || (c.rulesetReplyTime != 0 && c.Session.RealTime-float64(c.rulesetReplyTime) < 20) {
		return false
	}

	if c.fMatch(s, "f_ruleset") {
		cmd.AddText(fmt.Sprintf("say classicQ Ruleset: %s\n", c.rulesetName()))
		c.rulesetReplyTime = float32(c.Session.RealTime)
		return true
	}
	return false
}

func (c *Client) checkRequest(s string) {
	c.versionRequest(s)
	c.skinsRequest(s)
	c.checkModRequest(s)
	c.checkServerRequest(s)
	c.checkRulesetRequest(s)
}

// RegisterChecks registers what the answers to the f_ requests in chat need.
func (c *Client) RegisterChecks() {
	cmd.AddCommand("fuh_version", c.versionReply)
	cmd.AddCommand("f_server", c.serverReply)
}

func initChecks() {
}
