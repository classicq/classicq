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

package client

import (
	"sort"
	"strings"

	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
)

// utils.c -- string and filename helpers

// utils.h
const (
	playerIDNoMatch   = -1
	playerNameNoMatch = -2
	playerNumNoMatch  = -3
)

func (c *Client) tfColorToTeamFailsafe(color int) string {
	var i, j int
	var teamcounts [protocol.MaxClients]int // 8 in C, which overflows past eight teams
	numteamsseen := 0
	best := -1
	var teams [protocol.MaxClients]string

	for i = 0; i < protocol.MaxClients; i++ {
		if c.Game.Players[i].Name == "" || c.Game.Players[i].Spectator != 0 {
			continue
		}
		if int(c.Game.Players[i].RealBottomColor) != color {
			continue
		}
		for j = 0; j < numteamsseen; j++ {
			if c.Game.Players[i].Team == teams[j] {
				break
			}
		}
		if j == numteamsseen {
			teams[numteamsseen] = c.Game.Players[i].Team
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

func (c *Client) TFColorToTeam(color int) string {
	var s string

	switch color {
	case 13:
		if s = protocol.InfoValue(c.Game.ServerInfo, "team1"); s != "" {
			return s
		}
		if s = protocol.InfoValue(c.Game.ServerInfo, "t1"); s != "" {
			return s
		}
	case 4:
		if s = protocol.InfoValue(c.Game.ServerInfo, "team2"); s != "" {
			return s
		}
		if s = protocol.InfoValue(c.Game.ServerInfo, "t2"); s != "" {
			return s
		}
	case 12:
		if s = protocol.InfoValue(c.Game.ServerInfo, "team3"); s != "" {
			return s
		}
		if s = protocol.InfoValue(c.Game.ServerInfo, "t3"); s != "" {
			return s
		}
	case 11:
		if s = protocol.InfoValue(c.Game.ServerInfo, "team4"); s != "" {
			return s
		}
		if s = protocol.InfoValue(c.Game.ServerInfo, "t4"); s != "" {
			return s
		}
	}

	return c.tfColorToTeamFailsafe(color)
}

func (c *Client) TFTeamToColor(team string) int {
	if qtext.CompareFold(team, c.TFColorToTeam(13)) == 0 {
		return 13
	}
	if qtext.CompareFold(team, c.TFColorToTeam(4)) == 0 {
		return 4
	}
	if qtext.CompareFold(team, c.TFColorToTeam(12)) == 0 {
		return 12
	}
	if qtext.CompareFold(team, c.TFColorToTeam(11)) == 0 {
		return 11
	}
	return 0
}

/************************************* Player Utils *************************************/

// qsort comparator over player pointers; the pointer difference is the slot
// difference
func (c *Client) playerCompare(p1, p2 int) int {
	player1 := &c.Game.Players[p1]
	player2 := &c.Game.Players[p2]

	if player1.Spectator != 0 {
		if player2.Spectator != 0 {
			return p1 - p2
		}
		return 1
	}
	if player2.Spectator != 0 {
		return -1
	}

	if c.Game.Teamplay != 0 {
		if teamComp := strings.Compare(player1.Team, player2.Team); teamComp != 0 {
			return teamComp
		}
	}

	return p1 - p2
}

func (c *Client) playerNumToSlot(num int) int {
	players := make([]int, 0, protocol.MaxClients)
	for i := 0; i < protocol.MaxClients; i++ {
		if c.Game.Players[i].Name != "" {
			players = append(players, i)
		}
	}

	sort.Slice(players, func(a, b int) bool { return c.playerCompare(players[a], players[b]) < 0 })

	if num < 1 || num > len(players) {
		return playerNumNoMatch
	}

	return players[num-1]
}

func (c *Client) playerIDToSlot(id int) int {
	for j := 0; j < protocol.MaxClients; j++ {
		if c.Game.Players[j].Name != "" && c.Game.Players[j].userID == id {
			return j
		}
	}
	return -1
}

func (c *Client) playerStringToSlot(arg string) int {
	for i := 0; i < protocol.MaxClients; i++ {
		if c.Game.Players[i].Name != "" && qtext.EqualN(arg, c.Game.Players[i].Name, MaxScoreboardName-1) {
			return i
		}
	}

	if arg == "" {
		return playerNameNoMatch
	}

	for i := 0; i < len(arg); i++ {
		if !qtext.IsDigit(arg[i]) {
			return playerNameNoMatch
		}
	}
	if slot := c.playerIDToSlot(qtext.ParseInt(arg)); slot >= 0 {
		return slot
	}
	return playerIDNoMatch
}

func (c *Client) playerNameToSlot(name string) int {
	for i := 0; i < protocol.MaxClients; i++ {
		if c.Game.Players[i].Name != "" && qtext.EqualN(protocol.InfoValue(c.Game.Players[i].userInfo, "name"), name, 31) {
			return i
		}
	}
	return playerNameNoMatch
}

func (c *Client) Player_SlottoId(slot int) int {
	if slot >= 0 && slot < protocol.MaxClients && c.Game.Players[slot].Name != "" {
		return c.Game.Players[slot].userID
	}
	return -1
}

func (c *Client) myName() string {
	if c.Session.DemoPlayback {
		return protocol.InfoValue(c.Session.UserInfo, "name")
	}
	return protocol.InfoValue(c.Game.Players[c.Game.PlayerNum].userInfo, "name")
}

func (c *Client) playerArgSlot(arg string) int {
	response := c.playerStringToSlot(arg)
	if response >= 0 || response == playerIDNoMatch {
		return response
	}

	if qtext.At(arg, 0) != '#' {
		return response
	}

	for i := 1; i < len(arg); i++ {
		if !qtext.IsDigit(arg[i]) {
			return playerNameNoMatch
		}
	}

	if response = c.playerNumToSlot(qtext.ParseInt(arg[1:])); response >= 0 {
		return response
	}

	return playerNumNoMatch
}

func (c *Client) fMatch(text, request string) bool {
	var offset int

	flags := c.categorizeMessage(text, &offset)

	if flags != 1 && flags != 4 {
		return false
	}

	b := []byte(text[offset:])
	for i := range b {
		b[i] &^= 128
	}
	s := string(b)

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
