// Copyright (C) 2001-2002       A Nourai
// Copyright (C) 2006-2008, 2010-2011 Mark Olsen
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

package engine

import (
	"sort"
	"strings"

	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
)

// utils.c -- string and filename helpers

// utils.h
const (
	PLAYER_ID_NOMATCH   = -1
	PLAYER_NAME_NOMATCH = -2
	PLAYER_NUM_NOMATCH  = -3
)

func (c *Client) Utils_TF_ColorToTeam_Failsafe(color int) string {
	var i, j int
	var teamcounts [protocol.MaxClients]int // 8 in C, which overflows past eight teams
	numteamsseen := 0
	best := -1
	var teams [protocol.MaxClients]string

	for i = 0; i < protocol.MaxClients; i++ {
		if c.Cl.Players[i].Name == "" || c.Cl.Players[i].Spectator != 0 {
			continue
		}
		if int(c.Cl.Players[i].Real_bottomcolor) != color {
			continue
		}
		for j = 0; j < numteamsseen; j++ {
			if c.Cl.Players[i].Team == teams[j] {
				break
			}
		}
		if j == numteamsseen {
			teams[numteamsseen] = c.Cl.Players[i].Team
			teamcounts[numteamsseen] = 1
			numteamsseen++
		} else {
			teamcounts[j]++
		}
	}
	for i = 0; i < numteamsseen; i++ {
		if best == -1 || teamcounts[i] > teamcounts[best] {
			best = i
		}
	}
	if best == -1 {
		return ""
	}
	return teams[best]
}

func (c *Client) Utils_TF_ColorToTeam(color int) string {
	var s string

	switch color {
	case 13:
		if s = protocol.InfoValue(c.Cl.Serverinfo, "team1"); s != "" {
			return s
		}
		if s = protocol.InfoValue(c.Cl.Serverinfo, "t1"); s != "" {
			return s
		}
	case 4:
		if s = protocol.InfoValue(c.Cl.Serverinfo, "team2"); s != "" {
			return s
		}
		if s = protocol.InfoValue(c.Cl.Serverinfo, "t2"); s != "" {
			return s
		}
	case 12:
		if s = protocol.InfoValue(c.Cl.Serverinfo, "team3"); s != "" {
			return s
		}
		if s = protocol.InfoValue(c.Cl.Serverinfo, "t3"); s != "" {
			return s
		}
	case 11:
		if s = protocol.InfoValue(c.Cl.Serverinfo, "team4"); s != "" {
			return s
		}
		if s = protocol.InfoValue(c.Cl.Serverinfo, "t4"); s != "" {
			return s
		}
	}

	return c.Utils_TF_ColorToTeam_Failsafe(color)
}

func (c *Client) Utils_TF_TeamToColor(team string) int {
	if qtext.CompareFold(team, c.Utils_TF_ColorToTeam(13)) == 0 {
		return 13
	}
	if qtext.CompareFold(team, c.Utils_TF_ColorToTeam(4)) == 0 {
		return 4
	}
	if qtext.CompareFold(team, c.Utils_TF_ColorToTeam(12)) == 0 {
		return 12
	}
	if qtext.CompareFold(team, c.Utils_TF_ColorToTeam(11)) == 0 {
		return 11
	}
	return 0
}

/************************************* Player Utils *************************************/

// qsort comparator over player pointers; the pointer difference is the slot
// difference
func (c *Client) Player_Compare(p1, p2 int) int {
	player1 := &c.Cl.Players[p1]
	player2 := &c.Cl.Players[p2]

	if player1.Spectator != 0 {
		if player2.Spectator != 0 {
			return p1 - p2
		}
		return 1
	}
	if player2.Spectator != 0 {
		return -1
	}

	if c.Cl.Teamplay != 0 {
		if team_comp := strings.Compare(player1.Team, player2.Team); team_comp != 0 {
			return team_comp
		}
	}

	return p1 - p2
}

func (c *Client) Player_NumtoSlot(num int) int {
	players := make([]int, 0, protocol.MaxClients)
	for i := 0; i < protocol.MaxClients; i++ {
		if c.Cl.Players[i].Name != "" {
			players = append(players, i)
		}
	}

	sort.Slice(players, func(a, b int) bool { return c.Player_Compare(players[a], players[b]) < 0 })

	if num < 1 || num > len(players) {
		return PLAYER_NUM_NOMATCH
	}

	return players[num-1]
}

func (c *Client) Player_IdtoSlot(id int) int {
	for j := 0; j < protocol.MaxClients; j++ {
		if c.Cl.Players[j].Name != "" && c.Cl.Players[j].userid == id {
			return j
		}
	}
	return -1
}

func (c *Client) Player_StringtoSlot(arg string) int {
	for i := 0; i < protocol.MaxClients; i++ {
		if c.Cl.Players[i].Name != "" && qtext.EqualN(arg, c.Cl.Players[i].Name, MAX_SCOREBOARDNAME-1) {
			return i
		}
	}

	if arg == "" {
		return PLAYER_NAME_NOMATCH
	}

	for i := 0; i < len(arg); i++ {
		if !qtext.IsDigit(arg[i]) {
			return PLAYER_NAME_NOMATCH
		}
	}
	if slot := c.Player_IdtoSlot(qtext.ParseInt(arg)); slot >= 0 {
		return slot
	}
	return PLAYER_ID_NOMATCH
}

func (c *Client) Player_NametoSlot(name string) int {
	for i := 0; i < protocol.MaxClients; i++ {
		if c.Cl.Players[i].Name != "" && qtext.EqualN(protocol.InfoValue(c.Cl.Players[i].userinfo, "name"), name, 31) {
			return i
		}
	}
	return PLAYER_NAME_NOMATCH
}

func (c *Client) Player_SlottoId(slot int) int {
	if slot >= 0 && slot < protocol.MaxClients && c.Cl.Players[slot].Name != "" {
		return c.Cl.Players[slot].userid
	}
	return -1
}

func (c *Client) Player_MyName() string {
	if c.Cls.Demoplayback {
		return protocol.InfoValue(c.Cls.Userinfo, "name")
	}
	return protocol.InfoValue(c.Cl.Players[c.Cl.Playernum].userinfo, "name")
}

func (c *Client) Player_GetSlot(arg string) int {
	response := c.Player_StringtoSlot(arg)
	if response >= 0 || response == PLAYER_ID_NOMATCH {
		return response
	}

	if qtext.At(arg, 0) != '#' {
		return response
	}

	for i := 1; i < len(arg); i++ {
		if !qtext.IsDigit(arg[i]) {
			return PLAYER_NAME_NOMATCH
		}
	}

	if response = c.Player_NumtoSlot(qtext.ParseInt(arg[1:])); response >= 0 {
		return response
	}

	return PLAYER_NUM_NOMATCH
}

func (c *Client) Util_F_Match(_msg, f_request string) bool {
	var offset int

	flags := c.TP_CategorizeMessage(_msg, &offset)

	if flags != 1 && flags != 4 {
		return false
	}

	b := []byte(_msg[offset:])
	for i := range b {
		b[i] &^= 128
	}
	s := string(b)

	if !strings.HasPrefix(s, f_request) {
		return false
	}
	status := 0
	for i := len(f_request); i < len(s); i++ {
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
