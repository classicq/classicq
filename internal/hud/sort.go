// Copyright (C) 1996-1997 Id Software, Inc.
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
// See the GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program; if not, write to the Free Software
// Foundation, Inc., 59 Temple Place - Suite 330, Boston, MA  02111-1307, USA.

package hud

import (
	"strings"

	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
)

const maxTeamName = 16 + 1

// teamScore is a team's row of the scoreboard.
type teamScore struct {
	name                         string // cut to maxTeamName
	frags                        int
	players                      int
	pingLow, pingHigh, pingTotal int
	topColor, bottomColor        int
	mine                         bool
}

func (h *HUD) playerNum() int {
	myNum := -1

	if h.client.Game.Spectator != 0 {
		myNum = h.client.TrackNum()
	}
	if h.client.Game.Spectator == 0 || myNum == -1 {
		myNum = h.client.Game.PlayerNum
	}

	return myNum
}

func (h *HUD) isSpectator(myNum int) bool {
	if myNum == h.client.Game.PlayerNum {
		return h.client.Game.Spectator != 0
	}
	return h.client.Game.Players[myNum].Spectator != 0
}

func (h *HUD) sortFrags(spec bool) {
	var i, j, k int

	if !spec && h.fragSortFrame != 0 && h.fragSortFrame == h.client.Session.FrameCount {
		return
	}

	if spec {
		h.fragSortFrame = 0
	} else {
		h.fragSortFrame = h.client.Session.FrameCount
	}

	// sort by frags
	h.scoreboardLines = 0
	for i = 0; i < protocol.MaxClients; i++ {
		if h.client.Game.Players[i].Name != "" && (spec || h.client.Game.Players[i].Spectator == 0) {
			h.fragSort[h.scoreboardLines] = i
			h.scoreboardLines++
			if h.client.Game.Players[i].Spectator != 0 {
				h.client.Game.Players[i].Frags = -999
			}
		}
	}

	for i = 0; i < h.scoreboardLines; i++ {
		for j = 0; j < h.scoreboardLines-1-i; j++ {
			if h.client.Game.Players[h.fragSort[j]].Frags < h.client.Game.Players[h.fragSort[j+1]].Frags {
				k = h.fragSort[j]
				h.fragSort[j] = h.fragSort[j+1]
				h.fragSort[j+1] = k
			}
		}
	}
}

func (h *HUD) sortTeams() {
	var i, j, k, myNum int
	var playerTeam [protocol.MaxClients]int
	var s *client.Player
	var t string

	if h.client.Game.Teamplay == 0 {
		return
	}

	if h.teamSortFrame != 0 && h.teamSortFrame == h.client.Session.FrameCount {
		return
	}
	h.teamSortFrame = h.client.Session.FrameCount

	h.scoreboardTeams = 0

	for i = 0; i < protocol.MaxClients; i++ {
		playerTeam[i] = -1
	}

	// sort the teams
	h.teams = [protocol.MaxClients]teamScore{}
	for i = 0; i < protocol.MaxClients; i++ {
		h.teams[i].pingLow = 999
	}

	myNum = h.playerNum()

	for i = 0; i < protocol.MaxClients; i++ {
		s = &h.client.Game.Players[i]
		if s.Name == "" || s.Spectator != 0 {
			continue
		}

		// find his team in the list
		t = qtext.Truncate(s.Team, maxTeamName)
		if t == "" {
			continue // not on team
		}

		for j = 0; j < h.scoreboardTeams; j++ {
			if h.teams[j].name == t {
				playerTeam[i] = j

				h.teams[j].frags += s.Frags
				h.teams[j].players++
				if !h.client.Game.TeamFortress && i == myNum {
					h.teams[j].topColor, h.teams[j].bottomColor = playerColors(s)
				}
				break
			}
		}
		if j == h.scoreboardTeams { // must add him
			j = h.scoreboardTeams
			h.scoreboardTeams++
			playerTeam[i] = j

			h.teams[j].frags = s.Frags
			h.teams[j].players = 1
			if h.client.Game.TeamFortress {
				h.teams[j].topColor = h.client.TFTeamToColor(t)
				h.teams[j].bottomColor = h.teams[j].topColor
			} else {
				h.teams[j].topColor, h.teams[j].bottomColor = playerColors(s)
			}
			h.teams[j].name = qtext.Truncate(t, maxTeamName)

			// compared the way the list keeps names, cut to maxTeamName
			if !h.isSpectator(myNum) && qtext.Truncate(h.client.Game.Players[myNum].Team, maxTeamName) == t {
				h.teams[j].mine = true
			} else {
				h.teams[j].mine = false
			}
		}
		h.teams[j].pingLow = min(s.Ping, h.teams[j].pingLow)
		h.teams[j].pingHigh = max(s.Ping, h.teams[j].pingHigh)
		h.teams[j].pingTotal += s.Ping
	}

	// prepare for sort
	for i = 0; i < h.scoreboardTeams; i++ {
		h.teamSort[i] = i
	}

	// good 'ol bubble sort
	for i = 0; i < h.scoreboardTeams-1; i++ {
		for j = i + 1; j < h.scoreboardTeams; j++ {
			if h.teams[h.teamSort[i]].frags < h.teams[h.teamSort[j]].frags {
				k = h.teamSort[i]
				h.teamSort[i] = h.teamSort[j]
				h.teamSort[j] = k
			}
		}
	}

	if h.client.Game.TeamFortress {
		for i = 0; i < h.scoreboardTeams; i++ {
			frags := float32(h.teams[i].frags) / float32(h.teams[i].players)

			if frags != float32(int(frags)) {
				return
			}

			for j = 0; j < protocol.MaxClients; j++ {
				s = &h.client.Game.Players[j]
				if s.Name == "" || s.Spectator != 0 || playerTeam[j] != i {
					continue
				}

				if float32(s.Frags) != frags {
					return
				}
			}
		}

		for i = 0; i < h.scoreboardTeams; i++ {
			h.teams[i].frags /= h.teams[i].players
		}
	}
}

func (h *HUD) compareTeamsAndFrags(a, b int) int {
	var teamComp, fragComp int
	var teamOne, teamTwo string
	var p1, p2 *client.Player

	p1 = &h.client.Game.Players[a]
	p2 = &h.client.Game.Players[b]

	if p1.Spectator != 0 {
		if p2.Spectator != 0 {
			return qtext.CompareFold(p1.Name, p2.Name)
		}
		return 1
	} else if p2.Spectator != 0 {
		return -1
	}

	if h.client.Game.TeamFortress {
		teamOne = h.client.TFColorToTeam(int(p1.RealBottomColor))
		teamTwo = h.client.TFColorToTeam(int(p2.RealBottomColor))
	} else {
		teamOne = p1.Team
		teamTwo = p2.Team
	}

	if teamComp = strings.Compare(teamOne, teamTwo); teamComp != 0 {
		var i int
		var t1, t2 *teamScore

		for i = 0; i < h.scoreboardTeams; i++ {
			if teamOne == h.teams[i].name {
				t1 = &h.teams[i]
				break
			}
		}
		for i = 0; i < h.scoreboardTeams; i++ {
			if teamTwo == h.teams[i].name {
				t2 = &h.teams[i]
				break
			}
		}
		if t1 != nil && t2 != nil && t1.frags != t2.frags {
			return t2.frags - t1.frags
		}
		return teamComp
	} else {
		if fragComp = p2.Frags - p1.Frags; fragComp != 0 {
			return fragComp
		}
		return qtext.CompareFold(p1.Name, p2.Name)
	}
}

func (h *HUD) sortTeamsAndFrags(specs bool) {
	var i, j, k int

	realTeamplay := h.client.Game.Teamplay != 0 && (h.client.CountPlayers() > 2)

	if !realTeamplay || scoreboardTeamSort.Float() == 0 {
		h.sortFrags(specs)
		return
	}

	h.scoreboardLines = 0
	for i = 0; i < protocol.MaxClients; i++ {
		if h.client.Game.Players[i].Name != "" && (specs || h.client.Game.Players[i].Spectator == 0) {
			h.fragSort[h.scoreboardLines] = i
			h.scoreboardLines++
			if h.client.Game.Players[i].Spectator != 0 {
				h.client.Game.Players[i].Frags = -999
			}
		}
	}

	h.sortTeams()

	for i = 0; i < h.scoreboardLines; i++ {
		for j = 0; j < h.scoreboardLines-1-i; j++ {
			if h.compareTeamsAndFrags(h.fragSort[j], h.fragSort[j+1]) > 0 {
				k = h.fragSort[j]
				h.fragSort[j] = h.fragSort[j+1]
				h.fragSort[j+1] = k
			}
		}
	}
}
