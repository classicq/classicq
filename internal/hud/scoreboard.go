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
	"fmt"
	"math"

	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
)

func (h *HUD) lastScoreboardRow() int { return int(h.renderer.ConHeight) - 34 }

const (
	rankWidthBasicStats = 11 * 8
	rankWidthTeamStats  = 4 * 8
	rankWidthTouchStats = 5 * 8
	rankWidthCapStats   = 5 * 8

	rankWidthDM   = -8 + 168 + (client.MaxScoreboardName * 8)
	rankWidthTeam = -8 + 208 + (client.MaxScoreboardName * 8)
)

func fillAlpha() float64 {
	return 0.5 * float64(qtext.Bound(0, scoreboardFillAlpha.Float(), 1))
}
func headingAlpha() float32 { return qtext.Bound(0, scoreboardFillAlpha.Float(), 1) }

// scoreboardName cuts a name to its column, shorter by the pixels the
// screen is too narrow by.
func scoreboardName(s *client.Player, leftover int) string {
	name := qtext.Truncate(s.Name, client.MaxScoreboardName)
	if leftover > 0 {
		truncate := (leftover / 8) + qmath.Btoi(leftover%8 != 0)

		truncate = qtext.Bound(0, truncate, client.MaxScoreboardName-1)
		if len(name) > client.MaxScoreboardName-1-truncate {
			name = name[:client.MaxScoreboardName-1-truncate]
		}
	}
	return name
}

func (h *HUD) drawDeathmatchOverlay() {
	var statsTeam, statsTouches, statsCaps int
	var playerStats [7]int
	var scoreboardSize, colorsThickness, statsWidth, statsOffset int
	var i, k, top, bottom, x, y, left, total, minutes, p int
	skip := 10
	var rankWidth, leftover, startX, colorsX, myNum int
	var num, scoreRow, team, name string
	var s *client.Player
	var start int
	var topY int
	var midY int

	if h.client.Game.Teamplay != 0 && (h.showTeamScores || h.client.Game.Intermission != 0) {
		start = h.drawTeamOverlay()
	} else {
		start = 0
	}

	if h.client.Session.State == client.Active && !h.client.Session.DemoPlayback {
		// request new ping times every two seconds
		if h.client.Session.RealTime-h.client.Game.LastPingRequest >= 2 {
			h.client.Game.LastPingRequest = h.client.Session.RealTime

			h.client.Session.Conn.AppendReliable(append([]byte{protocol.ClcStringCmd}, "pings\x00"...))
		}
	}

	myNum = h.playerNum()

	if h.client.Game.Teamplay != 0 {
		rankWidth = rankWidthTeam
	} else {
		rankWidth = rankWidthDM
	}

	statsWidth = 0
	statsTeam, statsTouches, statsCaps = 0, 0, 0
	if scoreboardShowFrags.Float() != 0 && h.client.StatsActive() {
		if rankWidth+statsWidth+rankWidthBasicStats < int(h.renderer.ConWidth)-16 {
			statsWidth += rankWidthBasicStats
			if h.client.Game.Teamplay != 0 {
				if rankWidth+statsWidth+rankWidthTeamStats < int(h.renderer.ConWidth)-16 {
					if (h.client.Game.TeamFortress || h.client.Game.Teamplay != 3) &&
						(!h.client.Game.TeamFortress || (h.client.Game.Teamplay&21) != 21) {
						statsWidth += rankWidthTeamStats
						statsTeam++
					}
				}
				if h.client.FlagStatsParsed() {
					if rankWidth+statsWidth+rankWidthTouchStats < int(h.renderer.ConWidth)-16 {
						statsWidth += rankWidthTouchStats
						statsTouches++
					}
					if rankWidth+statsWidth+rankWidthCapStats < int(h.renderer.ConWidth)-16 {
						statsWidth += rankWidthCapStats
						statsCaps++
					}
				}
			}
		}
	}

	rankWidth += statsWidth

	leftover = rankWidth
	rankWidth = qtext.Bound(0, rankWidth, int(h.renderer.ConWidth)-16)
	leftover = max(0, leftover-rankWidth)
	left = (int(h.renderer.ConWidth) - rankWidth) >> 1

	if start == 0 {
		if scoreboardDrawTitle.Float() != 0 {
			h.renderer.DrawPicture(h.rankingPic, left+(rankWidth-168)/2, 0, 168, 24)
			start = 36
		} else {
			start = 12
		}
	}

	y = start

	topY = y - 9

	headingHeight := 9
	if scoreboardTitleSeparator.Float() != 0 {
		headingHeight += 8
	}
	h.renderer.AlphaFill(left, y-8, rankWidth, headingHeight, 1, headingAlpha()) // Draw heading row

	if h.client.Game.Teamplay != 0 {
		h.renderer.DrawString(left+1, y-8, " ping pl time frags team name")
	} else {
		h.renderer.DrawString(left+1, y-8, " ping pl time frags name")
	}

	if statsWidth != 0 {
		temp := ""

		if statsTeam != 0 {
			temp += "kills tks dths"
		} else {
			temp += "kills dths"
		}
		if statsTouches != 0 {
			temp += " tchs"
		}
		if statsCaps != 0 {
			temp += " caps"
		}

		if h.client.Game.Teamplay != 0 {
			statsOffset = 41 * 8
		} else {
			statsOffset = 36 * 8
		}
		h.renderer.DrawString(left+1+statsOffset, y-8, temp)
	}

	if scoreboardTitleSeparator.Float() != 0 {
		if h.client.Game.Teamplay != 0 {
			h.renderer.DrawString(left+1, y, " \x1d\x1e\x1e\x1f \x1d\x1f \x1d\x1e\x1e\x1f \x1d\x1e\x1e\x1e\x1f \x1d\x1e\x1e\x1f \x1d\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1f")
		} else {
			h.renderer.DrawString(left+1, y, " \x1d\x1e\x1e\x1f \x1d\x1f \x1d\x1e\x1e\x1f \x1d\x1e\x1e\x1e\x1f \x1d\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1f")
		}

		y += 8
	}

	midY = y + 1

	y += 2 // dont go over the black border, move the rest down

	startX = left + 8
	x = startX

	colorsX = left + rankWidth - client.MaxScoreboardName*8 - (48 + statsWidth) + leftover

	h.sortTeamsAndFrags(true) // scores

	scoreboardSize = 0
	for i = 0; i < h.scoreboardLines; i++ {
		k = h.fragSort[i]
		s = &h.client.Game.Players[k]

		if s.Name != "" {
			scoreboardSize++
		}
	}

	if y+(scoreboardSize-1)*skip > h.lastScoreboardRow() {
		colorsThickness = 3
		skip = 8
	} else {
		colorsThickness = 4
	}

	for i = 0; i < h.scoreboardLines && y <= h.lastScoreboardRow(); i++ {
		k = h.fragSort[i]
		s = &h.client.Game.Players[k]

		if s.Name == "" {
			continue
		}

		// render the main background transparencies behind players row
		top, bottom = playerColors(s)

		if h.client.Game.Teamplay == 0 ||
			s.Spectator != 0 ||
			scoreboardFillColored.Float() == 0 ||
			(scoreboardFillColored.Float() == 2 && scoreboardTeamSort.Float() == 0) {
			h.renderer.AlphaFill(left, y, rankWidth, skip, 2, float32(fillAlpha()))
		} else {
			if k == myNum {
				var alpha float32
				alpha = float32(1.7 * fillAlpha())
				alpha = float32(math.Min(float64(alpha), 0.75))
				h.renderer.AlphaFill(left, y, rankWidth, skip, paletteColor(bottom), alpha)
			} else {
				h.renderer.AlphaFill(left, y, rankWidth, skip, paletteColor(bottom), float32(fillAlpha()))
			}
		}

		// draw ping
		p = s.Ping
		if p < 0 || p > 999 {
			p = 999
		}

		num = qtext.Scratchf(12, "&cAAD%4d", p)
		h.renderer.DrawColoredString(x, y, num, false)
		x += 32 // move it forward, ready to print next column

		// draw pl
		p = int(s.PacketLoss)

		if p > 25 {
			num = qtext.Scratchf(12, "&cD33%3d", p)
			h.renderer.DrawColoredString(x, y, num, true)
		} else {
			num = qtext.Scratchf(12, "&cDB0%3d", p)
			h.renderer.DrawColoredString(x, y, num, false)
		}

		x += 32

		if s.Spectator != 0 {
			h.renderer.DrawColoredString(x, y, "&cF20s&cF50p&cF80e&c883c&cA85t&c668a&c55At&c33Bo&c22Dr", false)

			if h.client.Game.Teamplay != 0 { // move across to print the name
				x += 128
			} else {
				x += 88
			}

			name = scoreboardName(s, leftover)

			h.renderer.DrawString(x, y, name) // draw name

			y += skip
			x = startX
		} else {
			// draw time
			var t float64
			if h.client.Game.Intermission != 0 {
				t = float64(h.client.Game.CompletedTime)
			} else if h.client.Session.DemoPlayback {
				t = h.client.Session.DemoTime
			} else {
				t = h.client.Session.RealTime
			}
			total = int(t - float64(s.EnterTime))
			minutes = total / 60

			// print the shirt/pants colour bars
			cx := colorsX
			if h.client.Game.Teamplay != 0 {
				cx = colorsX - 40
			}
			h.renderer.Fill(cx, y+4-colorsThickness, 40, colorsThickness, paletteColor(top))
			h.renderer.Fill(cx, y+4, 40, 4, paletteColor(bottom))

			// name
			name = scoreboardName(s, leftover)

			bl, br := byte(' '), byte(' ')
			if k == myNum {
				bl, br = 16, 17
			}

			// team
			if h.client.Game.Teamplay != 0 {
				team = qtext.Truncate(s.Team, 5)
				scoreRow = qtext.Scratchf(64, " %3d %c%3d%c %-4s %s", minutes, bl, s.Frags, br, team, name)
			} else {
				scoreRow = qtext.Scratchf(64, " %3d %c%3d%c %s", minutes, bl, s.Frags, br, name)
			}

			h.renderer.DrawString(x, y, scoreRow)

			if statsWidth != 0 {
				h.client.BasicStats(k, playerStats[:])
				if statsTouches != 0 || statsCaps != 0 {
					h.client.FlagStats(k, playerStats[4:])
				}

				scoreRow = ""

				if statsTeam != 0 {
					scoreRow = qtext.Scratchf(64, " &c0B4%3d  &cF60%3d &cF00%3d ", playerStats[0], playerStats[2], playerStats[1])
				} else {
					scoreRow = qtext.Scratchf(64, " &c0B4%3d  &cF00%3d ", playerStats[0], playerStats[1])
				}

				if statsTouches != 0 {
					scoreRow += fmt.Sprintf("  &cFD0%2d ", playerStats[4])
				}
				if statsCaps != 0 {
					scoreRow += fmt.Sprintf("  &c24F%2d ", playerStats[6])
				}

				h.renderer.DrawColoredString(x+statsOffset-9*8, y, scoreRow, false)
			}

			y += skip
			x = startX
		}
	}

	if scoreboardBorderless.Float() == 0 {
		h.renderer.Fill(left, topY, rankWidth, 1, 0) // Border - Top
		h.renderer.Fill(left, midY, rankWidth, 1, 0) // Border - Top (under header)
		h.renderer.Fill(left, y-1, rankWidth, 1, 0)  // Border - Bottom

		h.renderer.Fill(left-1, topY, 1, y-topY, 0)             // Border - Left
		h.renderer.Fill(left-1+rankWidth+1, topY, 1, y-topY, 0) // Border - Right
	}
}

func (h *HUD) drawTeamOverlay() int {
	var i, k, x, y, left, pingLow, pingHigh, pingAvg, rankWidth int
	skip := 10
	var num, team string
	var tm *teamScore
	var topY int

	if h.client.Game.Teamplay != 0 {
		rankWidth = rankWidthTeam
	} else {
		rankWidth = rankWidthDM
	}
	rankWidth = qtext.Bound(0, rankWidth, int(h.renderer.ConWidth)-16)

	left = (int(h.renderer.ConWidth) - rankWidth) >> 1

	if scoreboardDrawTitle.Float() != 0 {
		h.renderer.DrawPicture(h.rankingPic, left+(rankWidth-168)/2, 0, 168, 24)
		y = 26
	} else {
		y = 2
	}

	topY = y + 1

	h.renderer.AlphaFill(left, y+2, rankWidth, skip, 1, headingAlpha()) // draw heading row
	y += 2                                                              // dont go over the black border, move the rest down

	x = int(float64(left) + float64(rankWidth)*0.1 + 8)

	h.renderer.DrawString(x, y, "low/avg/high team total players")

	y += 10

	h.sortTeams() // sort the teams

	for i = 0; i < h.scoreboardTeams && y <= h.lastScoreboardRow(); i++ {
		k = h.teamSort[i]
		tm = &h.teams[k]

		h.renderer.AlphaFill(left, y, rankWidth, skip, 2, float32(fillAlpha()))

		// draw pings
		pingLow = tm.pingLow
		if pingLow < 0 || pingLow > 999 {
			pingLow = 999
		}

		pingHigh = tm.pingHigh
		if pingHigh < 0 || pingHigh > 999 {
			pingHigh = 999
		}

		if tm.players != 0 {
			pingAvg = tm.pingTotal / tm.players
		} else {
			pingAvg = 999
		}
		if pingAvg < 0 || pingAvg > 999 {
			pingAvg = 999
		}

		num = qtext.Scratchf(12, "%3d/%3d/%3d", pingLow, pingAvg, pingHigh)
		h.renderer.DrawString(x, y, num)

		// draw team
		team = qtext.Truncate(tm.name, 5)
		h.renderer.DrawString(x+104, y, team)

		// draw total
		num = qtext.Scratchf(12, "%5d", tm.frags)
		h.renderer.DrawString(x+104+40, y, num)

		// draw players
		num = qtext.Scratchf(12, "%5d", tm.players)
		h.renderer.DrawString(x+104+88, y, num)

		if tm.mine {
			h.renderer.DrawCharacter(x+104-8, y, 16)
			h.renderer.DrawCharacter(x+104+32, y, 17)
		}

		y += skip
	}

	if scoreboardBorderless.Float() == 0 {
		h.renderer.Fill(left, topY, rankWidth, 1, 0)    // Border - Top
		h.renderer.Fill(left, topY+10, rankWidth, 1, 0) // Border - Top (under header)
		h.renderer.Fill(left, y-1, rankWidth, 1, 0)     // Border - Bottom

		h.renderer.Fill(left-1, topY, 1, y-topY, 0)             // Border - Left
		h.renderer.Fill(left-1+rankWidth+1, topY, 1, y-topY, 0) // Border - Right
	}

	y += 14

	return y
}

func (h *HUD) drawMiniOverlay() {
	var i, k, top, bottom, x, y, myNum, numLines int
	var num, name, team string
	var s *client.Player
	var tm *teamScore

	if verticalFrags.Float() == 0 {
		return
	}

	if h.Lines == 0 {
		return // not enuff room
	}

	myNum = h.playerNum()

	x = 324

	// a narrow screen in a team game with scr_drawVFrags 2 gets the team
	// list alone
	if !(h.renderer.ConWidth < 640 && h.client.Game.Teamplay != 0 && verticalFrags.Float() == 2) {
		// scores
		h.sortFrags(false)

		if h.scoreboardLines == 0 {
			return // no one there?
		}

		// draw the text
		y = int(h.renderer.ConHeight) - h.Lines - 1
		numLines = h.Lines / 8
		if numLines < 3 {
			return // not enough room
		}

		// find us
		for i = 0; i < h.scoreboardLines; i++ {
			if h.fragSort[i] == myNum {
				break
			}
		}

		if i == h.scoreboardLines { // we're not there, we are probably a spectator, just display top
			i = 0
		} else { // figure out start
			i = i - numLines/2
		}

		i = qtext.Bound(0, i, h.scoreboardLines-numLines)

		for ; i < h.scoreboardLines && y < int(h.renderer.ConHeight)-8+1; i++ {
			k = h.fragSort[i]
			s = &h.client.Game.Players[k]

			if s.Name == "" {
				continue
			}

			top, bottom = playerColors(s)

			h.renderer.Fill(x, y+1, 40, 3, paletteColor(top))
			h.renderer.Fill(x, y+4, 40, 4, paletteColor(bottom))

			// draw number
			bl, br := byte(' '), byte(' ')
			if k == myNum {
				bl, br = 16, 17
			}
			num = qtext.Scratchf(6+1, "%c%3d%c", bl, s.Frags, br)

			h.renderer.DrawString(x, y, num)

			// team
			if h.client.Game.Teamplay != 0 {
				team = qtext.Truncate(s.Team, 4+1)
				h.renderer.DrawString(x+48, y, team)
			}

			// draw name
			name = qtext.Truncate(s.Name, 16+1)
			if h.client.Game.Teamplay != 0 {
				h.renderer.DrawString(x+48+40, y, name)
			} else {
				h.renderer.DrawString(x+48, y, name)
			}

			y += 8
		}

		// draw teams if room
		if h.renderer.ConWidth < 640 || h.client.Game.Teamplay == 0 {
			return
		}

		h.sortTeams()
		if h.scoreboardTeams == 0 {
			return
		}

		// draw seperator
		x += 208
		for y = int(h.renderer.ConHeight) - h.Lines; y < int(h.renderer.ConHeight)-6; y += 2 {
			h.renderer.DrawCharacter(x, y, 14)
		}

		x += 16
	}

	h.sortTeams()

	y = int(h.renderer.ConHeight) - h.Lines
	for i = 0; i < h.scoreboardTeams && y < int(h.renderer.ConHeight)-8+1; i++ {
		k = h.teamSort[i]
		tm = &h.teams[k]

		// draw name
		team = qtext.Truncate(tm.name, 4+1)
		h.renderer.DrawString(x, y, team)

		// draw total
		h.renderer.Fill(x+40, y+1, 48, 3, paletteColor(tm.topColor))
		h.renderer.Fill(x+40, y+4, 48, 4, paletteColor(tm.bottomColor))
		num = qtext.Scratchf(6+1, "%4d", tm.frags)
		h.renderer.DrawCharacter(x+40+8, y, num[0])
		h.renderer.DrawCharacter(x+40+16, y, num[1])
		h.renderer.DrawCharacter(x+40+24, y, num[2])
		h.renderer.DrawCharacter(x+40+32, y, num[3])

		if tm.mine {
			h.renderer.DrawCharacter(x+40, y, 16)
			h.renderer.DrawCharacter(x+40+40, y, 17)
		}

		y += 8
	}
}
