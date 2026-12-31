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
	game      *Game
	session   *Session
	ruleset   *ruleset
	imitation *imitation

	rulesetReplyTime float32
	modReplyTime     float32
	versionReplyTime float32
	skinsReplyTime   float32
	serverReplyTime  float32
	fileWarnTime     float32
	fileChecks       [numCheckedFiles]fileCheck
}

func (ck *checks) serverReply() {
	var addr sys.Addr

	if !netchan.ResolveAddr(ck.session.serverName, &addr) {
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

func (ck *checks) versionRequest(s string) bool {
	if ck.game.Spectator != 0 || (ck.versionReplyTime != 0 && ck.session.RealTime-float64(ck.versionReplyTime) < 20) {
		return false
	}

	if fMatch(s, "f_version") || fMatch(s, "fuh_version") {
		ck.imitation.versionReply()
		ck.versionReplyTime = float32(ck.session.RealTime)
		return true
	}
	return false
}

func (ck *checks) skinsRequest(s string) bool {
	fbSkins := qtext.Bound(0, render.FullbrightSkins.Float(), ck.game.fullbrightSkins)
	if ck.game.Spectator != 0 || fbSkins == 0 || (ck.skinsReplyTime != 0 && ck.session.RealTime-float64(ck.skinsReplyTime) < 20) {
		return false
	}

	if fMatch(s, "f_skins") {
		skinsReply(fbSkins)
		ck.skinsReplyTime = float32(ck.session.RealTime)
		return true
	}
	return false
}

func (ck *checks) checkModRequest(s string) bool {
	if ck.game.Spectator != 0 || (ck.modReplyTime != 0 && ck.session.RealTime-float64(ck.modReplyTime) < 20) {
		return false
	}

	if fMatch(s, "f_modified") {
		ck.modifiedReply()
		ck.modReplyTime = float32(ck.session.RealTime)
		return true
	}
	return false
}

func (ck *checks) checkServerRequest(s string) bool {
	if ck.game.Spectator != 0 || (ck.serverReplyTime != 0 && ck.session.RealTime-float64(ck.serverReplyTime) < 20) {
		return false
	}

	var addr sys.Addr
	if fMatch(s, "f_server") && netchan.ResolveAddr(ck.session.serverName, &addr) {
		ck.serverReply()
		ck.serverReplyTime = float32(ck.session.RealTime)
		return true
	}
	return false
}

func (ck *checks) checkRulesetRequest(s string) bool {
	if ck.game.Spectator != 0 || (ck.rulesetReplyTime != 0 && ck.session.RealTime-float64(ck.rulesetReplyTime) < 20) {
		return false
	}

	if fMatch(s, "f_ruleset") {
		cmd.AddText(fmt.Sprintf("say classicQ Ruleset: %s\n", ck.ruleset.name))
		ck.rulesetReplyTime = float32(ck.session.RealTime)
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
func (ck *checks) checkRequest(s string, flags, offset int) {
	if flags != 1 && flags != 4 {
		return
	}

	b := []byte(s[offset:])
	for i := range b {
		b[i] &^= 128
	}
	s = string(b)

	ck.versionRequest(s)
	ck.skinsRequest(s)
	ck.checkModRequest(s)
	ck.checkServerRequest(s)
	ck.checkRulesetRequest(s)
}

// RegisterChecks registers what the answers to the f_ requests in chat need.
func (c *Client) RegisterChecks() {
	cmd.AddCommand("fuh_version", c.imitation.versionReply)
	cmd.AddCommand("f_server", c.checks.serverReply)
}

func initChecks() {
}
