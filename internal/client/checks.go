// Copyright (C) 2001-2002 A Nourai
// SPDX-License-Identifier: GPL-2.0-or-later

package client

import (
	"fmt"
	"math/bits"
	"strings"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/netchan"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
	"github.com/classicq/classicq/internal/sys"
)

// checks holds the times of the last f_ replies and what the checked files
// showed.
type checks struct {
	rulesetReplyTime float32
	modReplyTime     float32
	versionReplyTime float32
	skinsReplyTime   float32
	serverReplyTime  float32
	fileWarnTime     float32
	fileChecks       [numCheckedFiles]fileCheck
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
	if c.Game.Spectator != 0 || (c.checks.versionReplyTime != 0 && c.Session.RealTime-float64(c.checks.versionReplyTime) < 20) {
		return false
	}

	if fMatch(s, "f_version") || fMatch(s, "fuh_version") {
		c.versionReply()
		c.checks.versionReplyTime = float32(c.Session.RealTime)
		return true
	}
	return false
}

func (c *Client) skinsRequest(s string) bool {
	fbSkins := qtext.Bound(0, render.FullbrightSkins.Float(), c.Game.fullbrightSkins)
	if c.Game.Spectator != 0 || fbSkins == 0 || (c.checks.skinsReplyTime != 0 && c.Session.RealTime-float64(c.checks.skinsReplyTime) < 20) {
		return false
	}

	if fMatch(s, "f_skins") {
		skinsReply(fbSkins)
		c.checks.skinsReplyTime = float32(c.Session.RealTime)
		return true
	}
	return false
}

func (c *Client) checkModRequest(s string) bool {
	if c.Game.Spectator != 0 || (c.checks.modReplyTime != 0 && c.Session.RealTime-float64(c.checks.modReplyTime) < 20) {
		return false
	}

	if fMatch(s, "f_modified") {
		c.modifiedReply()
		c.checks.modReplyTime = float32(c.Session.RealTime)
		return true
	}
	return false
}

func (c *Client) checkServerRequest(s string) bool {
	if c.Game.Spectator != 0 || (c.checks.serverReplyTime != 0 && c.Session.RealTime-float64(c.checks.serverReplyTime) < 20) {
		return false
	}

	var addr sys.Addr
	if fMatch(s, "f_server") && netchan.ResolveAddr(c.Session.serverName, &addr) {
		c.serverReply()
		c.checks.serverReplyTime = float32(c.Session.RealTime)
		return true
	}
	return false
}

func (c *Client) checkRulesetRequest(s string) bool {
	if c.Game.Spectator != 0 || (c.checks.rulesetReplyTime != 0 && c.Session.RealTime-float64(c.checks.rulesetReplyTime) < 20) {
		return false
	}

	if fMatch(s, "f_ruleset") {
		cmd.AddText(fmt.Sprintf("say classicQ Ruleset: %s\n", c.ruleset.name))
		c.checks.rulesetReplyTime = float32(c.Session.RealTime)
		return true
	}
	return false
}

// fMatch reports whether s is the request, alone or with a number after it.
func fMatch(s, request string) bool {
	if !strings.HasPrefix(s, request) {
		return false
	}
	status := 0
	for i := len(request); i < len(s); i++ {
		if qtext.IsDigit(s[i]) && status <= 1 {
			status = 1
		} else if qtext.IsSpace(s[i]) {
			if status == 1 {
				status = 2
			}
		} else {
			return false
		}
	}
	return true
}

// checkRequest answers an f_ request in a chat line. flags and offset are
// what categorizeMessage made of the line.
func (c *Client) checkRequest(s string, flags, offset int) {
	if flags != 1 && flags != 4 {
		return
	}

	b := []byte(s[offset:])
	for i := range b {
		b[i] &^= 128
	}
	s = string(b)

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
