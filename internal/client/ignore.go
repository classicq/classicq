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
	game    *Game
	session *Session

	teams      [maxTeamIgnoreList]string // 16 chars each
	flood      [floodListSize]floodEntry
	floodIndex int
	// names of the ignored players across a map change, replayed newest first
	saved []string
}

func (ig *ignore) isIgnored(slot int) bool {
	return ig.game.Players[slot].ignored
}

func (ig *ignore) printLists() {
	console.Printf("\x02" + "User Ignore List:\n")
	tp := console.NewTable(true)
	for i := range protocol.MaxClients {
		if ig.game.Players[i].Name != "" && ig.game.Players[i].ignored {
			tp.Add(ig.game.Players[i].Name)
		}
	}
	tp.Print()

	console.Printf("\x02" + "Team Ignore List:\n")
	tp = console.NewTable(true)
	for i := 0; i < maxTeamIgnoreList && ig.teams[i] != ""; i++ {
		tp.Add(ig.teams[i])
	}
	tp.Print()

	if ignoreOpponents.Float() != 0 {
		console.Printf("\x02" + "Opponents are Ignored\n")
	}

	if ignoreSpec.Float() == 2 || (ignoreSpec.Float() == 1 && ig.game.Spectator == 0) {
		console.Printf("\x02" + "Spectators are Ignored\n")
	}
	console.Printf("\n")
}

func (ig *ignore) add(slot int) bool {
	if ig.isIgnored(slot) {
		return false
	}

	ig.game.Players[slot].ignored = true
	return true
}

func (ig *ignore) remove(slot int) bool {
	if !ig.game.Players[slot].ignored {
		return false
	}

	ig.game.Players[slot].ignored = false
	return true
}

func (ig *ignore) ignoreCommand() {
	argc := qtext.Argc()
	if argc == 1 {
		ig.printLists()
		return
	} else if argc != 2 {
		console.Printf("Usage: %s [userid | name]\n", qtext.Argv(0))
		return
	}

	slot := ig.game.playerStringToSlot(qtext.Argv(1))
	if slot == playerIDNoMatch {
		console.Printf("%s : no player with userid %d\n", qtext.Argv(0), qtext.ParseInt(qtext.Argv(1)))
	} else if slot == playerNameNoMatch {
		console.Printf("%s : no player with name %s\n", qtext.Argv(0), qtext.Argv(1))
	} else {
		if ig.add(slot) {
			console.Printf("Added user %s to ignore list\n", ig.game.Players[slot].Name)
		} else {
			console.Printf("User %s is already ignored\n", ig.game.Players[slot].Name)
		}
	}
}

func (ig *ignore) ignoreListCommand() {
	if qtext.Argc() != 1 {
		console.Printf("%s : no arguments expected\n", qtext.Argv(0))
	} else {
		ig.printLists()
	}
}

func (ig *ignore) ignoreIDCommand() {
	argc := qtext.Argc()
	if argc == 1 {
		ig.printLists()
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
	slot := ig.game.playerIDToSlot(userID)
	if slot == playerIDNoMatch {
		console.Printf("%s : no player with userid %d\n", qtext.Argv(0), userID)
		return
	}
	if ig.add(slot) {
		console.Printf("Added user %s to ignore list\n", ig.game.Players[slot].Name)
	} else {
		console.Printf("User %s is already ignored\n", ig.game.Players[slot].Name)
	}
}

func (ig *ignore) unignoreCommand() {
	argc := qtext.Argc()
	if argc == 1 {
		ig.printLists()
		return
	} else if argc != 2 {
		console.Printf("Usage: %s [userid | name]\n", qtext.Argv(0))
		return
	}

	slot := ig.game.playerStringToSlot(qtext.Argv(1))
	if slot == playerIDNoMatch {
		console.Printf("%s : no player with userid %d\n", qtext.Argv(0), qtext.ParseInt(qtext.Argv(1)))
	} else if slot == playerNameNoMatch {
		console.Printf("%s : no player with name %s\n", qtext.Argv(0), qtext.Argv(1))
	} else {
		if ig.remove(slot) {
			console.Printf("Removed user %s from ignore list\n", ig.game.Players[slot].Name)
		} else {
			console.Printf("User %s is not being ignored\n", ig.game.Players[slot].Name)
		}
	}
}

func (ig *ignore) unignoreIDCommand() {
	argc := qtext.Argc()
	if argc == 1 {
		ig.printLists()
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
	slot := ig.game.playerIDToSlot(userID)
	if slot == playerIDNoMatch {
		console.Printf("%s : no player with userid %d\n", qtext.Argv(0), userID)
		return
	}
	if ig.remove(slot) {
		console.Printf("Removed user %s from ignore list\n", ig.game.Players[slot].Name)
	} else {
		console.Printf("User %s is not being ignored\n", ig.game.Players[slot].Name)
	}
}

func (ig *ignore) ignoreTeamCommand() {
	argc := qtext.Argc()
	if argc == 1 {
		ig.printLists()
		return
	} else if argc != 2 {
		console.Printf("Usage: %s [team]\n", qtext.Argv(0))
		return
	}
	arg := qtext.Argv(1)
	for i := range protocol.MaxClients {
		if ig.game.Players[i].Name != "" && ig.game.Players[i].Spectator == 0 && arg == ig.game.Players[i].Team {
			j := 0
			for ; j < maxTeamIgnoreList && ig.teams[j] != ""; j++ {
				if qtext.EqualN(arg, ig.teams[j], 16) {
					console.Printf("Team %s is already ignored\n", arg)
					return
				}
			}

			if j == maxTeamIgnoreList {
				console.Printf("You cannot ignore more than %d teams\n", maxTeamIgnoreList)
			}

			if j < maxTeamIgnoreList {
				ig.teams[j] = qtext.Truncate(arg, 17)
			}

			if j+1 < maxTeamIgnoreList {
				ig.teams[j+1] = ""
			}

			console.Printf("Added team %s to ignore list\n", arg)

			return
		}
	}

	console.Printf("%s : no team with name %s\n", qtext.Argv(0), arg)
}

func (ig *ignore) unignoreTeamCommand() {
	argc := qtext.Argc()
	if argc == 1 {
		ig.printLists()
		return
	} else if argc != 2 {
		console.Printf("Usage: %s [team]\n", qtext.Argv(0))
		return
	}

	arg := qtext.Argv(1)
	for i := 0; i < maxTeamIgnoreList && ig.teams[i] != ""; i++ {
		if qtext.EqualN(arg, ig.teams[i], 16) {
			j := i
			for ; j < maxTeamIgnoreList && ig.teams[j] != ""; j++ {
			}

			j--
			if j > i {
				ig.teams[i] = qtext.Truncate(ig.teams[j], 17)
			}

			ig.teams[j] = ""
			console.Printf("Removed team %s from ignore list\n", arg)

			return
		}
	}

	console.Printf("Team %s is not being ignored\n", arg)
}

func (ig *ignore) unignoreAllCommand() {
	if qtext.Argc() != 1 {
		console.Printf("%s : no arguments expected\n", qtext.Argv(0))
		return
	}

	for i := range protocol.MaxClients {
		ig.game.Players[i].ignored = false
	}

	console.Printf("User ignore list cleared\n")
}

func (ig *ignore) unignoreTeamAllCommand() {
	if qtext.Argc() != 1 {
		console.Printf("%s : no arguments expected\n", qtext.Argv(0))
		return
	}
	ig.teams[0] = ""
	console.Printf("Team ignore list cleared\n")
}

func (ig *ignore) myName() string {
	if ig.session.DemoPlayback {
		return ig.session.UserInfo.Value("name")
	}
	return ig.game.Players[ig.game.PlayerNum].userInfo.Value("name")
}

func (ig *ignore) checkFlood(s string, flags, offset int) int {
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
	if !ig.session.DemoPlayback && name == ig.myName() {
		return noIgnoreNoAdd
	}
	for i := range floodListSize {
		if ig.flood[i].data != "" && qtext.EqualN(ig.flood[i].data, s, 2047) && ig.session.RealTime-float64(ig.flood[i].time) < float64(ignoreFloodDuration.Float()) {
			return ignoreNoAdd
		}
	}

	return noIgnoreAdd
}

func (ig *ignore) addFlood(s string) {
	ig.flood[ig.floodIndex].data = qtext.Truncate(s, 2048)
	ig.flood[ig.floodIndex].time = float32(ig.session.RealTime)
	ig.floodIndex++
	if ig.floodIndex == floodListSize {
		ig.floodIndex = 0
	}
}

func (ig *ignore) matches(s string, flags, offset int) bool {
	if ignoreMode.Float() == 0 && flags&2 != 0 {
		return false
	}

	if ignoreSpec.Float() == 2 && (flags == 4 || (flags == 8 && ignoreMode.Float() != 0)) {
		return true
	} else if ignoreSpec.Float() == 1 && flags == 4 && ig.game.Spectator == 0 {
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

	slot := ig.game.playerNameToSlot(name)
	if slot == playerNameNoMatch {
		return false
	}

	if ig.game.Players[slot].ignored {
		return true
	}

	if ignoreOpponents.Float() != 0 && flags == 1 && ig.game.Spectator == 0 && slot != ig.game.PlayerNum &&
		(ig.game.Teamplay == 0 || ig.game.Players[slot].Team != ig.game.Players[ig.game.PlayerNum].Team) {
		return true
	}

	if ig.game.Teamplay == 0 {
		return false
	}

	if ig.game.Players[slot].Spectator != 0 || ig.myName() == name {
		return false
	}

	for i := 0; i < maxTeamIgnoreList && ig.teams[i] != ""; i++ {
		if qtext.EqualN(ig.game.Players[slot].Team, ig.teams[i], 16) {
			return true
		}
	}

	return false
}

func (ig *ignore) resetFlood() {
	for i := range floodListSize {
		ig.flood[i].data = ""
	}

	ig.floodIndex = 0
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

	cmd.AddCommand("ignore", c.ignore.ignoreCommand)
	cmd.AddCommand("ignorelist", c.ignore.ignoreListCommand)
	cmd.AddCommand("unignore", c.ignore.unignoreCommand)
	cmd.AddCommand("ignore_team", c.ignore.ignoreTeamCommand)
	cmd.AddCommand("unignore_team", c.ignore.unignoreTeamCommand)
	cmd.AddCommand("unignoreAll", c.ignore.unignoreAllCommand)
	cmd.AddCommand("unignoreAll_team", c.ignore.unignoreTeamAllCommand)
	cmd.AddCommand("unignore_id", c.ignore.unignoreIDCommand)
	cmd.AddCommand("ignore_id", c.ignore.ignoreIDCommand)
}

func (ig *ignore) clear() {
	for i := range maxTeamIgnoreList {
		ig.teams[i] = ""
	}

	ig.resetFlood()
}

func (ig *ignore) saveNames() {
	for i := range protocol.MaxClients {
		if ig.game.Players[i].ignored {
			ig.saved = append(ig.saved, ig.game.Players[i].Name)
		}
	}
}

func (ig *ignore) restoreNames() {
	for _, v := range slices.Backward(ig.saved) {
		slot := ig.game.playerStringToSlot(v)

		if slot != playerIDNoMatch && slot != playerNameNoMatch {
			ig.add(slot)
		}
	}

	ig.saved = nil
}
