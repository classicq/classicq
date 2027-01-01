// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

package hud

import (
	"math"

	"github.com/classicq/classicq/internal/client"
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

// drawColoredNum draws num right-justified in width columns, in the color of
// the code. It returns the columns the number took.
func (h *HUD) drawColoredNum(x, y int, code string, num, width int, red bool) int {
	var buf [32]byte

	str := qtext.AppendPadInt(append(buf[:0], code...), int64(num), width)
	h.renderer.DrawColoredString(x, y, string(str), red)

	return len(str) - len(code)
}

func (h *HUD) drawDeathmatchOverlay() {
	skip := 10
	var start int

	if h.client.Game.Teamplay != 0 && (h.showTeamScores || h.client.Game.Intermission != 0) {
		start = h.drawTeamOverlay()
	} else {
		start = 0
	}

	h.client.RequestPings()

	myNum := h.playerNum()

	var rankWidth int
	if h.client.Game.Teamplay != 0 {
		rankWidth = rankWidthTeam
	} else {
		rankWidth = rankWidthDM
	}

	statsWidth := 0
	statsTeam, statsTouches, statsCaps := 0, 0, 0
	if scoreboardShowFrags.Float() != 0 && h.client.FragStats.Active() {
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
				if h.client.FragStats.FlagsParsed() {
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

	leftover := rankWidth
	rankWidth = qtext.Bound(0, rankWidth, int(h.renderer.ConWidth)-16)
	leftover = max(0, leftover-rankWidth)
	left := (int(h.renderer.ConWidth) - rankWidth) >> 1

	if start == 0 {
		if scoreboardDrawTitle.Float() != 0 {
			h.renderer.DrawPicture(h.rankingPic, left+(rankWidth-168)/2, 0, 168, 24)
			start = 36
		} else {
			start = 12
		}
	}

	y := start

	topY := y - 9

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

	var statsOffset int
	if statsWidth != 0 {
		if h.client.Game.Teamplay != 0 {
			statsOffset = 41 * 8
		} else {
			statsOffset = 36 * 8
		}

		title := "kills dths"
		if statsTeam != 0 {
			title = "kills tks dths"
		}
		tx := left + 1 + statsOffset
		h.renderer.DrawString(tx, y-8, title)
		tx += len(title) * 8
		if statsTouches != 0 {
			h.renderer.DrawString(tx, y-8, " tchs")
			tx += 5 * 8
		}
		if statsCaps != 0 {
			h.renderer.DrawString(tx, y-8, " caps")
		}
	}

	if scoreboardTitleSeparator.Float() != 0 {
		if h.client.Game.Teamplay != 0 {
			h.renderer.DrawString(left+1, y, " \x1d\x1e\x1e\x1f \x1d\x1f \x1d\x1e\x1e\x1f \x1d\x1e\x1e\x1e\x1f \x1d\x1e\x1e\x1f \x1d\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1f")
		} else {
			h.renderer.DrawString(left+1, y, " \x1d\x1e\x1e\x1f \x1d\x1f \x1d\x1e\x1e\x1f \x1d\x1e\x1e\x1e\x1f \x1d\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1f")
		}

		y += 8
	}

	midY := y + 1

	y += 2 // dont go over the black border, move the rest down

	startX := left + 8
	x := startX

	colorsX := left + rankWidth - client.MaxScoreboardName*8 - (48 + statsWidth) + leftover

	h.sortTeamsAndFrags(true) // scores

	scoreboardSize := 0
	for i := 0; i < h.scoreboardLines; i++ {
		k := h.fragSort[i]
		s := &h.client.Game.Players[k]

		if s.Name != "" {
			scoreboardSize++
		}
	}

	var colorsThickness int
	if y+(scoreboardSize-1)*skip > h.lastScoreboardRow() {
		colorsThickness = 3
		skip = 8
	} else {
		colorsThickness = 4
	}

	var playerStats [7]int
	var buf [32]byte
	for i := 0; i < h.scoreboardLines && y <= h.lastScoreboardRow(); i++ {
		k := h.fragSort[i]
		s := &h.client.Game.Players[k]

		if s.Name == "" {
			continue
		}

		// render the main background transparencies behind players row
		top, bottom := playerColors(s)

		if h.client.Game.Teamplay == 0 ||
			s.Spectator != 0 ||
			scoreboardFillColored.Float() == 0 ||
			(scoreboardFillColored.Float() == 2 && scoreboardTeamSort.Float() == 0) {
			h.renderer.AlphaFill(left, y, rankWidth, skip, 2, float32(fillAlpha()))
		} else {
			if k == myNum {
				alpha := float32(1.7 * fillAlpha())
				alpha = float32(math.Min(float64(alpha), 0.75))
				h.renderer.AlphaFill(left, y, rankWidth, skip, paletteColor(bottom), alpha)
			} else {
				h.renderer.AlphaFill(left, y, rankWidth, skip, paletteColor(bottom), float32(fillAlpha()))
			}
		}

		// draw ping
		p := s.Ping
		if p < 0 || p > 999 {
			p = 999
		}

		h.drawColoredNum(x, y, "&cAAD", p, 4, false)
		x += 32 // move it forward, ready to print next column

		// draw pl
		p = int(s.PacketLoss)

		if p > 25 {
			h.drawColoredNum(x, y, "&cD33", p, 3, true)
		} else {
			h.drawColoredNum(x, y, "&cDB0", p, 3, false)
		}

		x += 32

		if s.Spectator != 0 {
			h.renderer.DrawColoredString(x, y, "&cF20s&cF50p&cF80e&c883c&cA85t&c668a&c55At&c33Bo&c22Dr", false)

			if h.client.Game.Teamplay != 0 { // move across to print the name
				x += 128
			} else {
				x += 88
			}

			name := scoreboardName(s, leftover)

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
			total := int(t - float64(s.EnterTime))
			minutes := total / 60

			// print the shirt/pants color bars
			cx := colorsX
			if h.client.Game.Teamplay != 0 {
				cx = colorsX - 40
			}
			h.renderer.Fill(cx, y+4-colorsThickness, 40, colorsThickness, paletteColor(top))
			h.renderer.Fill(cx, y+4, 40, 4, paletteColor(bottom))

			// name
			name := scoreboardName(s, leftover)

			bl, br := byte(' '), byte(' ')
			if k == myNum {
				bl, br = 16, 17
			}

			// The row goes out in pieces because a formatted line would
			// allocate every frame.
			row := append(buf[:0], ' ')
			row = qtext.AppendPadInt(row, int64(minutes), 3)
			row = append(row, ' ', bl)
			row = qtext.AppendPadInt(row, int64(s.Frags), 3)
			row = append(row, br, ' ')
			h.renderer.DrawString(x, y, string(row))

			nameX := x + len(row)*8
			if h.client.Game.Teamplay != 0 {
				h.renderer.DrawString(nameX, y, qtext.Truncate(s.Team, 5))
				nameX += 5 * 8
			}
			h.renderer.DrawString(nameX, y, name)

			if statsWidth != 0 {
				h.client.FragStats.Basic(k, playerStats[:])
				if statsTouches != 0 || statsCaps != 0 {
					h.client.FragStats.Flags(k, playerStats[4:])
				}

				// each number, then the blanks up to the next one
				sx := x + statsOffset - 8*8
				sx += (h.drawColoredNum(sx, y, "&c0B4", playerStats[0], 3, false) + 2) * 8
				if statsTeam != 0 {
					sx += (h.drawColoredNum(sx, y, "&cF60", playerStats[2], 3, false) + 1) * 8
				}
				sx += (h.drawColoredNum(sx, y, "&cF00", playerStats[1], 3, false) + 3) * 8
				if statsTouches != 0 {
					sx += (h.drawColoredNum(sx, y, "&cFD0", playerStats[4], 2, false) + 3) * 8
				}
				if statsCaps != 0 {
					h.drawColoredNum(sx, y, "&c24F", playerStats[6], 2, false)
				}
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
	var rankWidth int
	skip := 10

	if h.client.Game.Teamplay != 0 {
		rankWidth = rankWidthTeam
	} else {
		rankWidth = rankWidthDM
	}
	rankWidth = qtext.Bound(0, rankWidth, int(h.renderer.ConWidth)-16)

	left := (int(h.renderer.ConWidth) - rankWidth) >> 1

	var y int
	if scoreboardDrawTitle.Float() != 0 {
		h.renderer.DrawPicture(h.rankingPic, left+(rankWidth-168)/2, 0, 168, 24)
		y = 26
	} else {
		y = 2
	}

	topY := y + 1

	h.renderer.AlphaFill(left, y+2, rankWidth, skip, 1, headingAlpha()) // draw heading row
	y += 2                                                              // dont go over the black border, move the rest down

	x := int(float64(left) + float64(rankWidth)*0.1 + 8)

	h.renderer.DrawString(x, y, "low/avg/high team total players")

	y += 10

	h.sortTeams() // sort the teams

	var pingAvg int
	var buf [32]byte
	for i := 0; i < h.scoreboardTeams && y <= h.lastScoreboardRow(); i++ {
		k := h.teamSort[i]
		tm := &h.teams[k]

		h.renderer.AlphaFill(left, y, rankWidth, skip, 2, float32(fillAlpha()))

		// draw pings
		pingLow := tm.pingLow
		if pingLow < 0 || pingLow > 999 {
			pingLow = 999
		}

		pingHigh := tm.pingHigh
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

		num := qtext.AppendPadInt(buf[:0], int64(pingLow), 3)
		num = append(num, '/')
		num = qtext.AppendPadInt(num, int64(pingAvg), 3)
		num = append(num, '/')
		num = qtext.AppendPadInt(num, int64(pingHigh), 3)
		h.renderer.DrawString(x, y, string(num))

		// draw team
		team := qtext.Truncate(tm.name, 5)
		h.renderer.DrawString(x+104, y, team)

		// draw total
		num = qtext.AppendPadInt(buf[:0], int64(tm.frags), 5)
		h.renderer.DrawString(x+104+40, y, string(num))

		// draw players
		num = qtext.AppendPadInt(buf[:0], int64(tm.players), 5)
		h.renderer.DrawString(x+104+88, y, string(num))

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
	if verticalFrags.Float() == 0 {
		return
	}

	if h.Lines == 0 {
		return // not enuff room
	}

	myNum := h.playerNum()

	x := 324
	var buf [24]byte

	// a narrow screen in a team game with scr_drawVFrags 2 gets the team
	// list alone
	var i int
	if !(h.renderer.ConWidth < 640 && h.client.Game.Teamplay != 0 && verticalFrags.Float() == 2) {
		// scores
		h.sortFrags(false)

		if h.scoreboardLines == 0 {
			return // no one there?
		}

		// draw the text
		y := int(h.renderer.ConHeight) - h.Lines - 1
		numLines := h.Lines / 8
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
			k := h.fragSort[i]
			s := &h.client.Game.Players[k]

			if s.Name == "" {
				continue
			}

			top, bottom := playerColors(s)

			h.renderer.Fill(x, y+1, 40, 3, paletteColor(top))
			h.renderer.Fill(x, y+4, 40, 4, paletteColor(bottom))

			// draw number
			bl, br := byte(' '), byte(' ')
			if k == myNum {
				bl, br = 16, 17
			}
			num := append(buf[:0], bl)
			num = qtext.AppendPadInt(num, int64(s.Frags), 3)
			num = append(num, br)

			h.renderer.DrawString(x, y, string(num[:min(len(num), 6)]))

			// team
			if h.client.Game.Teamplay != 0 {
				team := qtext.Truncate(s.Team, 4+1)
				h.renderer.DrawString(x+48, y, team)
			}

			// draw name
			name := qtext.Truncate(s.Name, 16+1)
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

	y := int(h.renderer.ConHeight) - h.Lines
	for i = 0; i < h.scoreboardTeams && y < int(h.renderer.ConHeight)-8+1; i++ {
		k := h.teamSort[i]
		tm := &h.teams[k]

		// draw name
		team := qtext.Truncate(tm.name, 4+1)
		h.renderer.DrawString(x, y, team)

		// draw total
		h.renderer.Fill(x+40, y+1, 48, 3, paletteColor(tm.topColor))
		h.renderer.Fill(x+40, y+4, 48, 4, paletteColor(tm.bottomColor))
		num := qtext.AppendPadInt(buf[:0], int64(tm.frags), 4)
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
