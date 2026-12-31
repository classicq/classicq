// Copyright (C) 2001-2002 A Nourai
// Copyright (C) 2006-2008, 2010-2011 Mark Olsen
// SPDX-License-Identifier: GPL-2.0-or-later

package client

import (
	"sort"
	"strings"

	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
)

const (
	playerIDNoMatch   = -1
	playerNameNoMatch = -2
	playerNumNoMatch  = -3
)

func (g *Game) tfColorToTeamFailsafe(color int) string {
	var j int
	var teamCounts [protocol.MaxClients]int
	numTeamsSeen := 0
	best := -1
	var teams [protocol.MaxClients]string

	for i := range protocol.MaxClients {
		if g.Players[i].Name == "" || g.Players[i].Spectator != 0 {
			continue
		}
		if int(g.Players[i].RealBottomColor) != color {
			continue
		}
		for j = 0; j < numTeamsSeen; j++ {
			if g.Players[i].Team == teams[j] {
				break
			}
		}
		if j == numTeamsSeen {
			teams[numTeamsSeen] = g.Players[i].Team
			teamCounts[numTeamsSeen] = 1
			numTeamsSeen++
		} else {
			teamCounts[j]++
		}
	}
	for i := 0; i < numTeamsSeen; i++ {
		if best == -1 || teamCounts[i] > teamCounts[best] {
			best = i
		}
	}
	if best == -1 {
		return ""
	}
	return teams[best]
}

// TFColorToTeam is the Team Fortress team of a bottom color.
func (g *Game) TFColorToTeam(color int) string {
	switch color {
	case 13:
		if s := g.ServerInfo.Value("team1"); s != "" {
			return s
		}
		if s := g.ServerInfo.Value("t1"); s != "" {
			return s
		}
	case 4:
		if s := g.ServerInfo.Value("team2"); s != "" {
			return s
		}
		if s := g.ServerInfo.Value("t2"); s != "" {
			return s
		}
	case 12:
		if s := g.ServerInfo.Value("team3"); s != "" {
			return s
		}
		if s := g.ServerInfo.Value("t3"); s != "" {
			return s
		}
	case 11:
		if s := g.ServerInfo.Value("team4"); s != "" {
			return s
		}
		if s := g.ServerInfo.Value("t4"); s != "" {
			return s
		}
	}

	return g.tfColorToTeamFailsafe(color)
}

// TFTeamToColor is the bottom color of a Team Fortress team.
func (g *Game) TFTeamToColor(team string) int {
	if qtext.CompareFold(team, g.TFColorToTeam(13)) == 0 {
		return 13
	}
	if qtext.CompareFold(team, g.TFColorToTeam(4)) == 0 {
		return 4
	}
	if qtext.CompareFold(team, g.TFColorToTeam(12)) == 0 {
		return 12
	}
	if qtext.CompareFold(team, g.TFColorToTeam(11)) == 0 {
		return 11
	}
	return 0
}

// playerCompare orders two player slots: players before spectators, by team
// in a team game, and by slot when nothing else tells them apart.
func (g *Game) playerCompare(p1, p2 int) int {
	player1 := &g.Players[p1]
	player2 := &g.Players[p2]

	if player1.Spectator != 0 {
		if player2.Spectator != 0 {
			return p1 - p2
		}
		return 1
	}
	if player2.Spectator != 0 {
		return -1
	}

	if g.Teamplay != 0 {
		if teamComp := strings.Compare(player1.Team, player2.Team); teamComp != 0 {
			return teamComp
		}
	}

	return p1 - p2
}

func (g *Game) playerNumToSlot(num int) int {
	players := make([]int, 0, protocol.MaxClients)
	for i := range protocol.MaxClients {
		if g.Players[i].Name != "" {
			players = append(players, i)
		}
	}

	sort.Slice(players, func(a, b int) bool { return g.playerCompare(players[a], players[b]) < 0 })

	if num < 1 || num > len(players) {
		return playerNumNoMatch
	}

	return players[num-1]
}

func (g *Game) playerIDToSlot(id int) int {
	for j := range protocol.MaxClients {
		if g.Players[j].Name != "" && g.Players[j].userID == id {
			return j
		}
	}
	return -1
}

func (g *Game) playerStringToSlot(arg string) int {
	for i := range protocol.MaxClients {
		if g.Players[i].Name != "" && qtext.EqualN(arg, g.Players[i].Name, MaxScoreboardName-1) {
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
	if slot := g.playerIDToSlot(qtext.ParseInt(arg)); slot >= 0 {
		return slot
	}
	return playerIDNoMatch
}

func (g *Game) playerNameToSlot(name string) int {
	for i := range protocol.MaxClients {
		if g.Players[i].Name != "" && qtext.EqualN(g.Players[i].userInfo.Value("name"), name, 31) {
			return i
		}
	}
	return playerNameNoMatch
}

// slotOf is the slot of an element of Players.
func (g *Game) slotOf(player *Player) int {
	for i := range g.Players {
		if &g.Players[i] == player {
			return i
		}
	}
	return -1
}

func (g *Game) playerName() string {
	return g.Players[g.PlayerNum].userInfo.Value("name")
}

func (g *Game) playerTeam() string {
	return g.Players[g.PlayerNum].Team
}

// CountPlayers is the number of players in the game, spectators aside.
func (g *Game) CountPlayers() int {
	count := 0

	for i := range protocol.MaxClients {
		if g.Players[i].Name != "" && g.Players[i].Spectator == 0 {
			count++
		}
	}
	return count
}

func (c *Client) myName() string {
	if c.Session.DemoPlayback {
		return c.Session.UserInfo.Value("name")
	}
	return c.Game.Players[c.Game.PlayerNum].userInfo.Value("name")
}

func (g *Game) playerArgSlot(arg string) int {
	response := g.playerStringToSlot(arg)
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

	if response = g.playerNumToSlot(qtext.ParseInt(arg[1:])); response >= 0 {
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
