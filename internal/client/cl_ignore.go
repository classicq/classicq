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
	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
)

// cl_ignore.c: per-player, per-team, spectator and flood ignoring of chat

// ignore.h
const (
	NO_IGNORE_NO_ADD = 0
	NO_IGNORE_ADD    = 1
	IGNORE_NO_ADD    = 2
)

const (
	MAX_TEAMIGNORELIST = 4
	FLOODLIST_SIZE     = 10
)

var (
	ignore_spec           = cvar.Var{Name: "ignore_spec", Default: "0"}
	ignore_mode           = cvar.Var{Name: "ignore_mode", Default: "0"}
	ignore_flood_duration = cvar.Var{Name: "ignore_flood_duration", Default: "4"}
	ignore_flood          = cvar.Var{Name: "ignore_flood", Default: "0"}
	ignore_opponents      = cvar.Var{Name: "ignore_opponents", Default: "0"}
)

type flood_t struct {
	data string // 2047 chars
	time float32
}

func (c *Client) IsIgnored(slot int) bool {
	return c.Cl.Players[slot].ignored
}

func (c *Client) Display_Ignorelist() {
	console.Printf("\x02" + "User Ignore List:\n")
	tp := console.NewTable(true)
	for i := 0; i < protocol.MaxClients; i++ {
		if c.Cl.Players[i].Name != "" && c.Cl.Players[i].ignored {
			tp.Add(c.Cl.Players[i].Name)
		}
	}
	tp.Print()

	console.Printf("\x02" + "Team Ignore List:\n")
	tp = console.NewTable(true)
	for i := 0; i < MAX_TEAMIGNORELIST && c.ignoreteamlist[i] != ""; i++ {
		tp.Add(c.ignoreteamlist[i])
	}
	tp.Print()

	if ignore_opponents.Float() != 0 {
		console.Printf("\x02" + "Opponents are Ignored\n")
	}

	if ignore_spec.Float() == 2 || (ignore_spec.Float() == 1 && c.Cl.Spectator == 0) {
		console.Printf("\x02" + "Spectators are Ignored\n")
	}
	console.Printf("\n")
}

func (c *Client) Ignorelist_Add(slot int) bool {
	if c.IsIgnored(slot) {
		return false
	}

	c.Cl.Players[slot].ignored = true
	return true
}

func (c *Client) Ignorelist_Del(slot int) bool {
	if !c.Cl.Players[slot].ignored {
		return false
	}

	c.Cl.Players[slot].ignored = false
	return true
}

func (c *Client) Ignore_f() {
	argc := qtext.Argc()
	if argc == 1 {
		c.Display_Ignorelist()
		return
	} else if argc != 2 {
		console.Printf("Usage: %s [userid | name]\n", qtext.Argv(0))
		return
	}

	slot := c.Player_StringtoSlot(qtext.Argv(1))
	if slot == PLAYER_ID_NOMATCH {
		console.Printf("%s : no player with userid %d\n", qtext.Argv(0), qtext.ParseInt(qtext.Argv(1)))
	} else if slot == PLAYER_NAME_NOMATCH {
		console.Printf("%s : no player with name %s\n", qtext.Argv(0), qtext.Argv(1))
	} else {
		if c.Ignorelist_Add(slot) {
			console.Printf("Added user %s to ignore list\n", c.Cl.Players[slot].Name)
		} else {
			console.Printf("User %s is already ignored\n", c.Cl.Players[slot].Name)
		}
	}
}

func (c *Client) IgnoreList_f() {
	if qtext.Argc() != 1 {
		console.Printf("%s : no arguments expected\n", qtext.Argv(0))
	} else {
		c.Display_Ignorelist()
	}
}

func (c *Client) Ignore_ID_f() {
	argc := qtext.Argc()
	if argc == 1 {
		c.Display_Ignorelist()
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
	userid := qtext.ParseInt(arg)
	slot := c.Player_IdtoSlot(userid)
	if slot == PLAYER_ID_NOMATCH {
		console.Printf("%s : no player with userid %d\n", qtext.Argv(0), userid)
		return
	}
	if c.Ignorelist_Add(slot) {
		console.Printf("Added user %s to ignore list\n", c.Cl.Players[slot].Name)
	} else {
		console.Printf("User %s is already ignored\n", c.Cl.Players[slot].Name)
	}
}

func (c *Client) Unignore_f() {
	argc := qtext.Argc()
	if argc == 1 {
		c.Display_Ignorelist()
		return
	} else if argc != 2 {
		console.Printf("Usage: %s [userid | name]\n", qtext.Argv(0))
		return
	}

	slot := c.Player_StringtoSlot(qtext.Argv(1))
	if slot == PLAYER_ID_NOMATCH {
		console.Printf("%s : no player with userid %d\n", qtext.Argv(0), qtext.ParseInt(qtext.Argv(1)))
	} else if slot == PLAYER_NAME_NOMATCH {
		console.Printf("%s : no player with name %s\n", qtext.Argv(0), qtext.Argv(1))
	} else {
		if c.Ignorelist_Del(slot) {
			console.Printf("Removed user %s from ignore list\n", c.Cl.Players[slot].Name)
		} else {
			console.Printf("User %s is not being ignored\n", c.Cl.Players[slot].Name)
		}
	}
}

func (c *Client) Unignore_ID_f() {
	argc := qtext.Argc()
	if argc == 1 {
		c.Display_Ignorelist()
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
	userid := qtext.ParseInt(arg)
	slot := c.Player_IdtoSlot(userid)
	if slot == PLAYER_ID_NOMATCH {
		console.Printf("%s : no player with userid %d\n", qtext.Argv(0), userid)
		return
	}
	if c.Ignorelist_Del(slot) {
		console.Printf("Removed user %s from ignore list\n", c.Cl.Players[slot].Name)
	} else {
		console.Printf("User %s is not being ignored\n", c.Cl.Players[slot].Name)
	}
}

func (c *Client) Ignoreteam_f() {
	argc := qtext.Argc()
	if argc == 1 {
		c.Display_Ignorelist()
		return
	} else if argc != 2 {
		console.Printf("Usage: %s [team]\n", qtext.Argv(0))
		return
	}
	arg := qtext.Argv(1)
	for i := 0; i < protocol.MaxClients; i++ {
		if c.Cl.Players[i].Name != "" && c.Cl.Players[i].Spectator == 0 && arg == c.Cl.Players[i].Team {
			j := 0
			for ; j < MAX_TEAMIGNORELIST && c.ignoreteamlist[j] != ""; j++ {
				if qtext.EqualN(arg, c.ignoreteamlist[j], 16) {
					console.Printf("Team %s is already ignored\n", arg)
					return
				}
			}

			if j == MAX_TEAMIGNORELIST {
				console.Printf("You cannot ignore more than %d teams\n", MAX_TEAMIGNORELIST)
			}

			// C writes past the array when the list is full
			if j < MAX_TEAMIGNORELIST {
				c.ignoreteamlist[j] = qtext.Truncate(arg, 17)
			}

			if j+1 < MAX_TEAMIGNORELIST {
				c.ignoreteamlist[j+1] = ""
			}

			console.Printf("Added team %s to ignore list\n", arg)

			return
		}
	}

	console.Printf("%s : no team with name %s\n", qtext.Argv(0), arg)
}

func (c *Client) Unignoreteam_f() {
	argc := qtext.Argc()
	if argc == 1 {
		c.Display_Ignorelist()
		return
	} else if argc != 2 {
		console.Printf("Usage: %s [team]\n", qtext.Argv(0))
		return
	}

	arg := qtext.Argv(1)
	for i := 0; i < MAX_TEAMIGNORELIST && c.ignoreteamlist[i] != ""; i++ {
		if qtext.EqualN(arg, c.ignoreteamlist[i], 16) {
			j := i
			for ; j < MAX_TEAMIGNORELIST && c.ignoreteamlist[j] != ""; j++ {
			}

			j--
			if j > i {
				c.ignoreteamlist[i] = qtext.Truncate(c.ignoreteamlist[j], 17)
			}

			c.ignoreteamlist[j] = ""
			console.Printf("Removed team %s from ignore list\n", arg)

			return
		}
	}

	console.Printf("Team %s is not being ignored\n", arg)
}

func (c *Client) UnignoreAll_f() {
	if qtext.Argc() != 1 {
		console.Printf("%s : no arguments expected\n", qtext.Argv(0))
		return
	}

	for i := 0; i < protocol.MaxClients; i++ {
		c.Cl.Players[i].ignored = false
	}

	console.Printf("User ignore list cleared\n")
}

func (c *Client) UnignoreteamAll_f() {
	if qtext.Argc() != 1 {
		console.Printf("%s : no arguments expected\n", qtext.Argv(0))
		return
	}
	c.ignoreteamlist[0] = ""
	console.Printf("Team ignore list cleared\n")
}

func (c *Client) Ignore_Check_Flood(s string, flags, offset int) int {
	if !((ignore_flood.Float() == 1 && (flags == 1 || flags == 4)) ||
		(ignore_flood.Float() == 2 && flags != 0)) {
		return NO_IGNORE_NO_ADD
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
		return NO_IGNORE_NO_ADD
	}

	length := qtext.Bound(0, q-p+1, protocol.MaxInfoString-1)

	name := qtext.Substr(s, p, length)
	if !c.Cls.Demoplayback && name == c.Player_MyName() {
		return NO_IGNORE_NO_ADD
	}
	for i := 0; i < FLOODLIST_SIZE; i++ {
		if c.floodlist[i].data != "" && qtext.EqualN(c.floodlist[i].data, s, 2047) && c.Cls.Realtime-float64(c.floodlist[i].time) < float64(ignore_flood_duration.Float()) {
			return IGNORE_NO_ADD
		}
	}

	return NO_IGNORE_ADD
}

func (c *Client) Ignore_Flood_Add(s string) {
	c.floodlist[c.floodindex].data = qtext.Truncate(s, 2048)
	c.floodlist[c.floodindex].time = float32(c.Cls.Realtime)
	c.floodindex++
	if c.floodindex == FLOODLIST_SIZE {
		c.floodindex = 0
	}
}

func (c *Client) Ignore_Message(s string, flags, offset int) bool {
	if ignore_mode.Float() == 0 && flags&2 != 0 {
		return false
	}

	if ignore_spec.Float() == 2 && (flags == 4 || (flags == 8 && ignore_mode.Float() != 0)) {
		return true
	} else if ignore_spec.Float() == 1 && flags == 4 && c.Cl.Spectator == 0 {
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

	slot := c.Player_NametoSlot(name)
	if slot == PLAYER_NAME_NOMATCH {
		return false
	}

	if c.Cl.Players[slot].ignored {
		return true
	}

	if ignore_opponents.Float() != 0 && flags == 1 && c.Cl.Spectator == 0 && slot != c.Cl.Playernum &&
		(c.Cl.Teamplay == 0 || c.Cl.Players[slot].Team != c.Cl.Players[c.Cl.Playernum].Team) {
		return true
	}

	if c.Cl.Teamplay == 0 {
		return false
	}

	if c.Cl.Players[slot].Spectator != 0 || c.Player_MyName() == name {
		return false
	}

	for i := 0; i < MAX_TEAMIGNORELIST && c.ignoreteamlist[i] != ""; i++ {
		if qtext.EqualN(c.Cl.Players[slot].Team, c.ignoreteamlist[i], 16) {
			return true
		}
	}

	return false
}

func (c *Client) Ignore_ResetFloodList() {
	for i := 0; i < FLOODLIST_SIZE; i++ {
		c.floodlist[i].data = ""
	}

	c.floodindex = 0
}

func (c *Client) Ignore_CvarInit() {
	cvar.SetGroup(cvar.GroupChat)
	cvar.Register(&ignore_flood_duration)
	cvar.Register(&ignore_flood)
	cvar.Register(&ignore_spec)
	cvar.Register(&ignore_mode)
	cvar.Register(&ignore_opponents)

	cvar.ResetGroup()

	cmd.AddCommand("ignore", c.Ignore_f)
	cmd.AddCommand("ignorelist", c.IgnoreList_f)
	cmd.AddCommand("unignore", c.Unignore_f)
	cmd.AddCommand("ignore_team", c.Ignoreteam_f)
	cmd.AddCommand("unignore_team", c.Unignoreteam_f)
	cmd.AddCommand("unignoreAll", c.UnignoreAll_f)
	cmd.AddCommand("unignoreAll_team", c.UnignoreteamAll_f)
	cmd.AddCommand("unignore_id", c.Unignore_ID_f)
	cmd.AddCommand("ignore_id", c.Ignore_ID_f)
}

func (c *Client) Ignore_Init() {
	for i := 0; i < MAX_TEAMIGNORELIST; i++ {
		c.ignoreteamlist[i] = ""
	}

	c.Ignore_ResetFloodList()
}

func (c *Client) Ignore_PreNewMap() {
	for i := 0; i < protocol.MaxClients; i++ {
		if c.Cl.Players[i].ignored {
			c.ignored_names = append(c.ignored_names, c.Cl.Players[i].Name)
		}
	}
}

func (c *Client) Ignore_PostNewMap() {
	for i := len(c.ignored_names) - 1; i >= 0; i-- {
		slot := c.Player_StringtoSlot(c.ignored_names[i])

		if slot != PLAYER_ID_NOMATCH && slot != PLAYER_NAME_NOMATCH {
			c.Ignorelist_Add(slot)
		}
	}

	c.ignored_names = nil
}
