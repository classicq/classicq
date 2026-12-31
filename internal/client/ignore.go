// Copyright (C) 2001-2002 A Nourai
// SPDX-License-Identifier: GPL-2.0-or-later

package client

import (
	"slices"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
)

const (
	noIgnoreNoAdd = 0
	noIgnoreAdd   = 1
	ignoreNoAdd   = 2
)

const (
	maxTeamIgnoreList = 4
	floodListSize     = 10
)

var (
	ignoreSpec          = cvar.Var{Name: "ignore_spec", Default: "0"}
	ignoreMode          = cvar.Var{Name: "ignore_mode", Default: "0"}
	ignoreFloodDuration = cvar.Var{Name: "ignore_flood_duration", Default: "4"}
	ignoreFlood         = cvar.Var{Name: "ignore_flood", Default: "0"}
	ignoreOpponents     = cvar.Var{Name: "ignore_opponents", Default: "0"}
)

type floodEntry struct {
	data string // 2047 chars
	time float32
}

// ignore holds the chat ignore lists. The ignored players themselves are
// flagged in Game.Players.
type ignore struct {
	ignoreTeamList [maxTeamIgnoreList]string // 16 chars each
	floodList      [floodListSize]floodEntry
	floodIndex     int
	// ignored names, replayed newest first
	ignoredNames []string
}

func (c *Client) isIgnored(slot int) bool {
	return c.Game.Players[slot].ignored
}

func (c *Client) displayIgnoreList() {
	console.Printf("\x02" + "User Ignore List:\n")
	tp := console.NewTable(true)
	for i := range protocol.MaxClients {
		if c.Game.Players[i].Name != "" && c.Game.Players[i].ignored {
			tp.Add(c.Game.Players[i].Name)
		}
	}
	tp.Print()

	console.Printf("\x02" + "Team Ignore List:\n")
	tp = console.NewTable(true)
	for i := 0; i < maxTeamIgnoreList && c.ignore.ignoreTeamList[i] != ""; i++ {
		tp.Add(c.ignore.ignoreTeamList[i])
	}
	tp.Print()

	if ignoreOpponents.Float() != 0 {
		console.Printf("\x02" + "Opponents are Ignored\n")
	}

	if ignoreSpec.Float() == 2 || (ignoreSpec.Float() == 1 && c.Game.Spectator == 0) {
		console.Printf("\x02" + "Spectators are Ignored\n")
	}
	console.Printf("\n")
}

func (c *Client) ignoreListAdd(slot int) bool {
	if c.isIgnored(slot) {
		return false
	}

	c.Game.Players[slot].ignored = true
	return true
}

func (c *Client) ignoreListDel(slot int) bool {
	if !c.Game.Players[slot].ignored {
		return false
	}

	c.Game.Players[slot].ignored = false
	return true
}

func (c *Client) ignoreCommand() {
	argc := qtext.Argc()
	if argc == 1 {
		c.displayIgnoreList()
		return
	} else if argc != 2 {
		console.Printf("Usage: %s [userid | name]\n", qtext.Argv(0))
		return
	}

	slot := c.Game.playerStringToSlot(qtext.Argv(1))
	if slot == playerIDNoMatch {
		console.Printf("%s : no player with userid %d\n", qtext.Argv(0), qtext.ParseInt(qtext.Argv(1)))
	} else if slot == playerNameNoMatch {
		console.Printf("%s : no player with name %s\n", qtext.Argv(0), qtext.Argv(1))
	} else {
		if c.ignoreListAdd(slot) {
			console.Printf("Added user %s to ignore list\n", c.Game.Players[slot].Name)
		} else {
			console.Printf("User %s is already ignored\n", c.Game.Players[slot].Name)
		}
	}
}

func (c *Client) ignoreListCommand() {
	if qtext.Argc() != 1 {
		console.Printf("%s : no arguments expected\n", qtext.Argv(0))
	} else {
		c.displayIgnoreList()
	}
}

func (c *Client) ignoreIDCommand() {
	argc := qtext.Argc()
	if argc == 1 {
		c.displayIgnoreList()
		return
	} else if argc != 2 {
		console.Printf("Usage: %s [userid]\n", qtext.Argv(0))
		return
	}
	arg := qtext.Argv(1)
	for i := 0; i < len(arg); i++ {
		if !qtext.IsDigit(arg[i]) {
			console.Printf("Usage: %s [userid]\n", qtext.Argv(0))
			return
		}
	}
	userID := qtext.ParseInt(arg)
	slot := c.Game.playerIDToSlot(userID)
	if slot == playerIDNoMatch {
		console.Printf("%s : no player with userid %d\n", qtext.Argv(0), userID)
		return
	}
	if c.ignoreListAdd(slot) {
		console.Printf("Added user %s to ignore list\n", c.Game.Players[slot].Name)
	} else {
		console.Printf("User %s is already ignored\n", c.Game.Players[slot].Name)
	}
}

func (c *Client) unignoreCommand() {
	argc := qtext.Argc()
	if argc == 1 {
		c.displayIgnoreList()
		return
	} else if argc != 2 {
		console.Printf("Usage: %s [userid | name]\n", qtext.Argv(0))
		return
	}

	slot := c.Game.playerStringToSlot(qtext.Argv(1))
	if slot == playerIDNoMatch {
		console.Printf("%s : no player with userid %d\n", qtext.Argv(0), qtext.ParseInt(qtext.Argv(1)))
	} else if slot == playerNameNoMatch {
		console.Printf("%s : no player with name %s\n", qtext.Argv(0), qtext.Argv(1))
	} else {
		if c.ignoreListDel(slot) {
			console.Printf("Removed user %s from ignore list\n", c.Game.Players[slot].Name)
		} else {
			console.Printf("User %s is not being ignored\n", c.Game.Players[slot].Name)
		}
	}
}

func (c *Client) unignoreIDCommand() {
	argc := qtext.Argc()
	if argc == 1 {
		c.displayIgnoreList()
		return
	} else if argc != 2 {
		console.Printf("Usage: %s [userid]\n", qtext.Argv(0))
		return
	}
	arg := qtext.Argv(1)
	for i := 0; i < len(arg); i++ {
		if !qtext.IsDigit(arg[i]) {
			console.Printf("Usage: %s [userid]\n", qtext.Argv(0))
			return
		}
	}
	userID := qtext.ParseInt(arg)
	slot := c.Game.playerIDToSlot(userID)
	if slot == playerIDNoMatch {
		console.Printf("%s : no player with userid %d\n", qtext.Argv(0), userID)
		return
	}
	if c.ignoreListDel(slot) {
		console.Printf("Removed user %s from ignore list\n", c.Game.Players[slot].Name)
	} else {
		console.Printf("User %s is not being ignored\n", c.Game.Players[slot].Name)
	}
}

func (c *Client) ignoreTeamCommand() {
	argc := qtext.Argc()
	if argc == 1 {
		c.displayIgnoreList()
		return
	} else if argc != 2 {
		console.Printf("Usage: %s [team]\n", qtext.Argv(0))
		return
	}
	arg := qtext.Argv(1)
	for i := range protocol.MaxClients {
		if c.Game.Players[i].Name != "" && c.Game.Players[i].Spectator == 0 && arg == c.Game.Players[i].Team {
			j := 0
			for ; j < maxTeamIgnoreList && c.ignore.ignoreTeamList[j] != ""; j++ {
				if qtext.EqualN(arg, c.ignore.ignoreTeamList[j], 16) {
					console.Printf("Team %s is already ignored\n", arg)
					return
				}
			}

			if j == maxTeamIgnoreList {
				console.Printf("You cannot ignore more than %d teams\n", maxTeamIgnoreList)
			}

			if j < maxTeamIgnoreList {
				c.ignore.ignoreTeamList[j] = qtext.Truncate(arg, 17)
			}

			if j+1 < maxTeamIgnoreList {
				c.ignore.ignoreTeamList[j+1] = ""
			}

			console.Printf("Added team %s to ignore list\n", arg)

			return
		}
	}

	console.Printf("%s : no team with name %s\n", qtext.Argv(0), arg)
}

func (c *Client) unignoreTeamCommand() {
	argc := qtext.Argc()
	if argc == 1 {
		c.displayIgnoreList()
		return
	} else if argc != 2 {
		console.Printf("Usage: %s [team]\n", qtext.Argv(0))
		return
	}

	arg := qtext.Argv(1)
	for i := 0; i < maxTeamIgnoreList && c.ignore.ignoreTeamList[i] != ""; i++ {
		if qtext.EqualN(arg, c.ignore.ignoreTeamList[i], 16) {
			j := i
			for ; j < maxTeamIgnoreList && c.ignore.ignoreTeamList[j] != ""; j++ {
			}

			j--
			if j > i {
				c.ignore.ignoreTeamList[i] = qtext.Truncate(c.ignore.ignoreTeamList[j], 17)
			}

			c.ignore.ignoreTeamList[j] = ""
			console.Printf("Removed team %s from ignore list\n", arg)

			return
		}
	}

	console.Printf("Team %s is not being ignored\n", arg)
}

func (c *Client) unignoreAllCommand() {
	if qtext.Argc() != 1 {
		console.Printf("%s : no arguments expected\n", qtext.Argv(0))
		return
	}

	for i := range protocol.MaxClients {
		c.Game.Players[i].ignored = false
	}

	console.Printf("User ignore list cleared\n")
}

func (c *Client) unignoreTeamAllCommand() {
	if qtext.Argc() != 1 {
		console.Printf("%s : no arguments expected\n", qtext.Argv(0))
		return
	}
	c.ignore.ignoreTeamList[0] = ""
	console.Printf("Team ignore list cleared\n")
}

func (c *Client) ignoreCheckFlood(s string, flags, offset int) int {
	if !((ignoreFlood.Float() == 1 && (flags == 1 || flags == 4)) ||
		(ignoreFlood.Float() == 2 && flags != 0)) {
		return noIgnoreNoAdd
	}

	var p, q int
	if flags == 1 || flags == 4 {
		p = 0
		q = offset - 3
	} else if flags == 2 {
		p = 1
		q = offset - 4
	} else if flags == 8 {
		p = 7
		q = offset - 3
	} else {
		return noIgnoreNoAdd
	}

	length := qtext.Bound(0, q-p+1, protocol.MaxInfoString-1)

	name := qtext.Substr(s, p, length)
	if !c.Session.DemoPlayback && name == c.myName() {
		return noIgnoreNoAdd
	}
	for i := range floodListSize {
		if c.ignore.floodList[i].data != "" && qtext.EqualN(c.ignore.floodList[i].data, s, 2047) && c.Session.RealTime-float64(c.ignore.floodList[i].time) < float64(ignoreFloodDuration.Float()) {
			return ignoreNoAdd
		}
	}

	return noIgnoreAdd
}

func (c *Client) ignoreFloodAdd(s string) {
	c.ignore.floodList[c.ignore.floodIndex].data = qtext.Truncate(s, 2048)
	c.ignore.floodList[c.ignore.floodIndex].time = float32(c.Session.RealTime)
	c.ignore.floodIndex++
	if c.ignore.floodIndex == floodListSize {
		c.ignore.floodIndex = 0
	}
}

func (c *Client) ignoreMessage(s string, flags, offset int) bool {
	if ignoreMode.Float() == 0 && flags&2 != 0 {
		return false
	}

	if ignoreSpec.Float() == 2 && (flags == 4 || (flags == 8 && ignoreMode.Float() != 0)) {
		return true
	} else if ignoreSpec.Float() == 1 && flags == 4 && c.Game.Spectator == 0 {
		return true
	}

	var p, q int
	if flags == 1 || flags == 4 {
		p = 0
		q = offset - 3
	} else if flags == 2 {
		p = 1
		q = offset - 4
	} else if flags == 8 {
		p = 7
		q = offset - 3
	} else {
		return false
	}

	length := qtext.Bound(0, q-p+1, 31)
	name := qtext.Substr(s, p, length)

	slot := c.Game.playerNameToSlot(name)
	if slot == playerNameNoMatch {
		return false
	}

	if c.Game.Players[slot].ignored {
		return true
	}

	if ignoreOpponents.Float() != 0 && flags == 1 && c.Game.Spectator == 0 && slot != c.Game.PlayerNum &&
		(c.Game.Teamplay == 0 || c.Game.Players[slot].Team != c.Game.Players[c.Game.PlayerNum].Team) {
		return true
	}

	if c.Game.Teamplay == 0 {
		return false
	}

	if c.Game.Players[slot].Spectator != 0 || c.myName() == name {
		return false
	}

	for i := 0; i < maxTeamIgnoreList && c.ignore.ignoreTeamList[i] != ""; i++ {
		if qtext.EqualN(c.Game.Players[slot].Team, c.ignore.ignoreTeamList[i], 16) {
			return true
		}
	}

	return false
}

func (c *Client) ignoreResetFloodList() {
	for i := range floodListSize {
		c.ignore.floodList[i].data = ""
	}

	c.ignore.floodIndex = 0
}

// RegisterIgnore registers the variables and commands of the ignore lists.
func (c *Client) RegisterIgnore() {
	cvar.SetGroup(cvar.GroupChat)
	cvar.Register(&ignoreFloodDuration)
	cvar.Register(&ignoreFlood)
	cvar.Register(&ignoreSpec)
	cvar.Register(&ignoreMode)
	cvar.Register(&ignoreOpponents)

	cvar.ResetGroup()

	cmd.AddCommand("ignore", c.ignoreCommand)
	cmd.AddCommand("ignorelist", c.ignoreListCommand)
	cmd.AddCommand("unignore", c.unignoreCommand)
	cmd.AddCommand("ignore_team", c.ignoreTeamCommand)
	cmd.AddCommand("unignore_team", c.unignoreTeamCommand)
	cmd.AddCommand("unignoreAll", c.unignoreAllCommand)
	cmd.AddCommand("unignoreAll_team", c.unignoreTeamAllCommand)
	cmd.AddCommand("unignore_id", c.unignoreIDCommand)
	cmd.AddCommand("ignore_id", c.ignoreIDCommand)
}

func (c *Client) initIgnore() {
	for i := range maxTeamIgnoreList {
		c.ignore.ignoreTeamList[i] = ""
	}

	c.ignoreResetFloodList()
}

func (c *Client) ignorePreNewMap() {
	for i := range protocol.MaxClients {
		if c.Game.Players[i].ignored {
			c.ignore.ignoredNames = append(c.ignore.ignoredNames, c.Game.Players[i].Name)
		}
	}
}

func (c *Client) ignorePostNewMap() {
	for _, v := range slices.Backward(c.ignore.ignoredNames) {
		slot := c.Game.playerStringToSlot(v)

		if slot != playerIDNoMatch && slot != playerNameNoMatch {
			c.ignoreListAdd(slot)
		}
	}

	c.ignore.ignoredNames = nil
}
