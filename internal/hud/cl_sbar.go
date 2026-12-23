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

// sbar.c -- status bar code

import (
	"fmt"
	"math"
	"strings"
	"unsafe"

	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
)

// HUD draws the status bar, the scoreboards and the intermission screens.
type HUD struct {
	renderer *render.Renderer
	client   *client.Client

	loaded int

	Lines   int // scan lines to draw
	xOffset int

	showScores     bool
	showTeamScores bool

	numbers      [2][11]*render.Picture
	colon        *render.Picture
	slash        *render.Picture
	inventoryBar *render.Picture
	statusBar    *render.Picture
	scoreBar     *render.Picture

	weapons     [7][8]*render.Picture // 0 is active, 1 is owned, 2-5 are flashes
	ammo        [4]*render.Picture
	sigils      [4]*render.Picture
	armor       [3]*render.Picture
	armorInvuln *render.Picture
	items       [32]*render.Picture

	// 0 is dead, 1-4 are alive; 0 is static, 1 is temporary animation
	faces           [5][2]*render.Picture
	faceInvis       *render.Picture
	faceQuad        *render.Picture
	faceInvuln      *render.Picture
	faceInvisInvuln *render.Picture

	rankingPic  *render.Picture
	completePic *render.Picture
	interPic    *render.Picture
	finalePic   *render.Picture

	// static buffer, the result lives until the next call
	itoaBuf [12]byte

	fragSort        [protocol.MaxClients]int
	scoreboardLines int
	fragSortFrame   int

	teams           [protocol.MaxClients]teamScore
	teamSort        [protocol.MaxClients]int
	scoreboardTeams int
	teamSortFrame   int
}

// New returns a HUD that shows the state of c through r.
func New(r *render.Renderer, c *client.Client) *HUD {
	return &HUD{renderer: r, client: c}
}

const digitMinus = 10 // num frame for '-' stats digit

const barHeight = 24

var centerBar = cvar.Var{Name: "scr_centerSbar", Default: "1"}

var compactHUD = cvar.Var{Name: "scr_compactHud", Default: "0"}
var compactHUDAlign = cvar.Var{Name: "scr_compactHudAlign", Default: "0"}

var horizontalFrags = cvar.Var{Name: "scr_drawHFrags", Default: "1"}
var verticalFrags = cvar.Var{Name: "scr_drawVFrags", Default: "1"}

var scoreboardTeamSort = cvar.Var{Name: "scr_scoreboard_teamsort", Default: "1"}
var scoreboardForceColors = cvar.Var{Name: "scr_scoreboard_forcecolors", Default: "0"}
var scoreboardShowFrags = cvar.Var{Name: "scr_scoreboard_showfrags", Default: "1"}
var scoreboardDrawTitle = cvar.Var{Name: "scr_scoreboard_drawtitle", Default: "1"}
var scoreboardBorderless = cvar.Var{Name: "scr_scoreboard_borderless", Default: "1"}
var scoreboardTitleSeparator = cvar.Var{Name: "scr_scoreboard_titleseperator", Default: "1"}

var scoreboardFillAlpha = cvar.Var{Name: "scr_scoreboard_fillalpha", Default: "0"}
var scoreboardFillColored = cvar.Var{Name: "scr_scoreboard_fillcolored", Default: "0"}

/********************************** CONTROL **********************************/

// Tab key down
func (h *HUD) showTeamScoresCommand() {
	if h.showTeamScores {
		return
	}

	h.showTeamScores = true
	h.client.StatusBarUpdates = 0
}

// Tab key up
func (h *HUD) hideTeamScoresCommand() {
	h.showTeamScores = false
	h.client.StatusBarUpdates = 0
}

// Tab key down
func (h *HUD) showScoresCommand() {
	if h.showScores {
		return
	}

	h.showScores = true
	h.client.StatusBarUpdates = 0
}

// Tab key up
func (h *HUD) hideScoresCommand() {
	h.showScores = false
	h.client.StatusBarUpdates = 0
}

// ScoresShown reports whether +showscores is held.
func (h *HUD) ScoresShown() bool { return h.showScores }

// TeamScoresShown reports whether +showteamscores is held.
func (h *HUD) TeamScoresShown() bool { return h.showTeamScores }

func (h *HUD) Invalidate() {
	h.client.StatusBarUpdates = 0 // update next frame
}

/************************************ INIT ************************************/

func (h *HUD) Register() {
	cvar.SetGroup(cvar.GroupSbar)
	cvar.Register(&centerBar)

	cvar.Register(&compactHUD)
	cvar.Register(&compactHUDAlign)

	cvar.Register(&horizontalFrags)
	cvar.Register(&verticalFrags)
	cvar.Register(&scoreboardTeamSort)
	cvar.Register(&scoreboardForceColors)
	cvar.Register(&scoreboardShowFrags)
	cvar.Register(&scoreboardDrawTitle)
	cvar.Register(&scoreboardBorderless)
	cvar.Register(&scoreboardTitleSeparator)
	cvar.Register(&scoreboardFillAlpha)
	cvar.Register(&scoreboardFillColored)

	cvar.ResetGroup()

	cmd.AddCommand("+showscores", h.showScoresCommand)
	cmd.AddCommand("-showscores", h.hideScoresCommand)

	cmd.AddCommand("+showteamscores", h.showTeamScoresCommand)
	cmd.AddCommand("-showteamscores", h.hideTeamScoresCommand)
}

func (h *HUD) LoadPictures() {
	var i int

	for i = 0; i < 10; i++ {
		h.numbers[0][i] = h.renderer.LoadPicture(fmt.Sprintf("wad:num_%d", i), render.DummyFallback)
		h.numbers[1][i] = h.renderer.LoadPicture(fmt.Sprintf("wad:anum_%d", i), render.DummyFallback)
	}

	h.numbers[0][10] = h.renderer.LoadPicture("wad:num_minus", render.DummyFallback)
	h.numbers[1][10] = h.renderer.LoadPicture("wad:anum_minus", render.DummyFallback)

	h.colon = h.renderer.LoadPicture("wad:num_colon", render.DummyFallback)
	h.slash = h.renderer.LoadPicture("wad:num_slash", render.DummyFallback)

	h.weapons[0][0] = h.renderer.LoadPicture("wad:inv_shotgun", render.DummyFallback)
	h.weapons[0][1] = h.renderer.LoadPicture("wad:inv_sshotgun", render.DummyFallback)
	h.weapons[0][2] = h.renderer.LoadPicture("wad:inv_nailgun", render.DummyFallback)
	h.weapons[0][3] = h.renderer.LoadPicture("wad:inv_snailgun", render.DummyFallback)
	h.weapons[0][4] = h.renderer.LoadPicture("wad:inv_rlaunch", render.DummyFallback)
	h.weapons[0][5] = h.renderer.LoadPicture("wad:inv_srlaunch", render.DummyFallback)
	h.weapons[0][6] = h.renderer.LoadPicture("wad:inv_lightng", render.DummyFallback)

	h.weapons[1][0] = h.renderer.LoadPicture("wad:inv2_shotgun", render.DummyFallback)
	h.weapons[1][1] = h.renderer.LoadPicture("wad:inv2_sshotgun", render.DummyFallback)
	h.weapons[1][2] = h.renderer.LoadPicture("wad:inv2_nailgun", render.DummyFallback)
	h.weapons[1][3] = h.renderer.LoadPicture("wad:inv2_snailgun", render.DummyFallback)
	h.weapons[1][4] = h.renderer.LoadPicture("wad:inv2_rlaunch", render.DummyFallback)
	h.weapons[1][5] = h.renderer.LoadPicture("wad:inv2_srlaunch", render.DummyFallback)
	h.weapons[1][6] = h.renderer.LoadPicture("wad:inv2_lightng", render.DummyFallback)

	for i = 0; i < 5; i++ {
		h.weapons[2+i][0] = h.renderer.LoadPicture(fmt.Sprintf("wad:inva%d_shotgun", i+1), render.DummyFallback)
		h.weapons[2+i][1] = h.renderer.LoadPicture(fmt.Sprintf("wad:inva%d_sshotgun", i+1), render.DummyFallback)
		h.weapons[2+i][2] = h.renderer.LoadPicture(fmt.Sprintf("wad:inva%d_nailgun", i+1), render.DummyFallback)
		h.weapons[2+i][3] = h.renderer.LoadPicture(fmt.Sprintf("wad:inva%d_snailgun", i+1), render.DummyFallback)
		h.weapons[2+i][4] = h.renderer.LoadPicture(fmt.Sprintf("wad:inva%d_rlaunch", i+1), render.DummyFallback)
		h.weapons[2+i][5] = h.renderer.LoadPicture(fmt.Sprintf("wad:inva%d_srlaunch", i+1), render.DummyFallback)
		h.weapons[2+i][6] = h.renderer.LoadPicture(fmt.Sprintf("wad:inva%d_lightng", i+1), render.DummyFallback)
	}

	h.ammo[0] = h.renderer.LoadPicture("wad:sb_shells", render.DummyFallback)
	h.ammo[1] = h.renderer.LoadPicture("wad:sb_nails", render.DummyFallback)
	h.ammo[2] = h.renderer.LoadPicture("wad:sb_rocket", render.DummyFallback)
	h.ammo[3] = h.renderer.LoadPicture("wad:sb_cells", render.DummyFallback)

	h.armor[0] = h.renderer.LoadPicture("wad:sb_armor1", render.DummyFallback)
	h.armor[1] = h.renderer.LoadPicture("wad:sb_armor2", render.DummyFallback)
	h.armor[2] = h.renderer.LoadPicture("wad:sb_armor3", render.DummyFallback)
	h.armorInvuln = h.renderer.LoadPicture("wad:disc", render.DummyFallback)

	h.items[0] = h.renderer.LoadPicture("wad:sb_key1", render.DummyFallback)
	h.items[1] = h.renderer.LoadPicture("wad:sb_key2", render.DummyFallback)
	h.items[2] = h.renderer.LoadPicture("wad:sb_invis", render.DummyFallback)
	h.items[3] = h.renderer.LoadPicture("wad:sb_invuln", render.DummyFallback)
	h.items[4] = h.renderer.LoadPicture("wad:sb_suit", render.DummyFallback)
	h.items[5] = h.renderer.LoadPicture("wad:sb_quad", render.DummyFallback)

	h.sigils[0] = h.renderer.LoadPicture("wad:sb_sigil1", render.DummyFallback)
	h.sigils[1] = h.renderer.LoadPicture("wad:sb_sigil2", render.DummyFallback)
	h.sigils[2] = h.renderer.LoadPicture("wad:sb_sigil3", render.DummyFallback)
	h.sigils[3] = h.renderer.LoadPicture("wad:sb_sigil4", render.DummyFallback)

	h.faces[4][0] = h.renderer.LoadPicture("wad:face1", render.DummyFallback)
	h.faces[4][1] = h.renderer.LoadPicture("wad:face_p1", render.DummyFallback)
	h.faces[3][0] = h.renderer.LoadPicture("wad:face2", render.DummyFallback)
	h.faces[3][1] = h.renderer.LoadPicture("wad:face_p2", render.DummyFallback)
	h.faces[2][0] = h.renderer.LoadPicture("wad:face3", render.DummyFallback)
	h.faces[2][1] = h.renderer.LoadPicture("wad:face_p3", render.DummyFallback)
	h.faces[1][0] = h.renderer.LoadPicture("wad:face4", render.DummyFallback)
	h.faces[1][1] = h.renderer.LoadPicture("wad:face_p4", render.DummyFallback)
	h.faces[0][0] = h.renderer.LoadPicture("wad:face5", render.DummyFallback)
	h.faces[0][1] = h.renderer.LoadPicture("wad:face_p5", render.DummyFallback)

	h.faceInvis = h.renderer.LoadPicture("wad:face_invis", render.DummyFallback)
	h.faceInvuln = h.renderer.LoadPicture("wad:face_invul2", render.DummyFallback)
	h.faceInvisInvuln = h.renderer.LoadPicture("wad:face_inv2", render.DummyFallback)
	h.faceQuad = h.renderer.LoadPicture("wad:face_quad", render.DummyFallback)

	h.statusBar = h.renderer.LoadPicture("wad:sbar", render.DummyFallback)
	h.inventoryBar = h.renderer.LoadPicture("wad:ibar", render.DummyFallback)
	h.scoreBar = h.renderer.LoadPicture("wad:scorebar", render.DummyFallback)

	h.rankingPic = h.renderer.LoadPicture("gfx/ranking.lmp", render.DummyFallback)

	h.loaded = 1
}

func (h *HUD) FreePictures() {
	var i, j int

	if h.loaded == 0 {
		return
	}

	h.loaded = 0

	if h.finalePic != nil {
		h.renderer.FreePicture(h.finalePic)
		h.finalePic = nil
	}

	if h.completePic != nil {
		h.renderer.FreePicture(h.completePic)
		h.completePic = nil
	}

	if h.interPic != nil {
		h.renderer.FreePicture(h.interPic)
		h.interPic = nil
	}

	h.renderer.FreePicture(h.rankingPic)

	for i = 0; i < 11; i++ {
		h.renderer.FreePicture(h.numbers[0][i])
		h.renderer.FreePicture(h.numbers[1][i])
	}

	h.renderer.FreePicture(h.colon)
	h.renderer.FreePicture(h.slash)

	for i = 0; i < 7; i++ {
		for j = 0; j < 7; j++ {
			h.renderer.FreePicture(h.weapons[i][j])
		}
	}

	for i = 0; i < 4; i++ {
		h.renderer.FreePicture(h.ammo[i])
	}

	h.renderer.FreePicture(h.armorInvuln)

	for i = 0; i < 3; i++ {
		h.renderer.FreePicture(h.armor[i])
	}
	for i = 0; i < 6; i++ {
		h.renderer.FreePicture(h.items[i])
	}

	for i = 0; i < 4; i++ {
		h.renderer.FreePicture(h.sigils[i])
	}

	for i = 0; i < 5; i++ {
		h.renderer.FreePicture(h.faces[i][0])
		h.renderer.FreePicture(h.faces[i][1])
	}

	h.renderer.FreePicture(h.faceInvis)
	h.renderer.FreePicture(h.faceInvuln)
	h.renderer.FreePicture(h.faceInvisInvuln)
	h.renderer.FreePicture(h.faceQuad)

	h.renderer.FreePicture(h.statusBar)
	h.renderer.FreePicture(h.inventoryBar)
	h.renderer.FreePicture(h.scoreBar)
}

/****************************** SUPPORT ROUTINES ******************************/

// drawing routines are relative to the status bar location

func (h *HUD) drawPic(x, y int, pic *render.Picture, width, height int) {
	h.renderer.DrawPicture(pic, x+h.xOffset, y+(int(h.renderer.ConHeight)-barHeight), width, height)
}

// JACK: Draws a portion of the picture in the status bar.
func (h *HUD) drawSubPic(x, y, width, height int, pic *render.Picture, srcX, srcY, srcWidth, srcHeight float32) {
	h.renderer.DrawSubPicture(pic, srcX, srcY, srcWidth, srcHeight, x, y+(int(h.renderer.ConHeight)-barHeight), width, height)
}

func (h *HUD) drawTransPic(x, y int, pic *render.Picture, width, height int) {
	h.renderer.DrawPicture(pic, x+h.xOffset, y+(int(h.renderer.ConHeight)-barHeight), width, height)
}

// Draws one solid graphics character
func (h *HUD) drawCharacter(x, y, num int) {
	h.renderer.DrawCharacter(x+4+h.xOffset, y+int(h.renderer.ConHeight)-barHeight, byte(num))
}

func (h *HUD) drawString(x, y int, str string) {
	h.renderer.DrawString(x+h.xOffset, y+int(h.renderer.ConHeight)-barHeight, str)
}

func (h *HUD) drawAltString(x, y int, str string) {
	h.renderer.DrawAltString(x+h.xOffset, y+int(h.renderer.ConHeight)-barHeight, str)
}

func (h *HUD) itoa(num int) string {
	str := h.itoaBuf[:0]
	var pow10, dig int

	if num < 0 {
		str = append(str, '-')
		num = -num
	}

	for pow10 = 10; num >= pow10; pow10 *= 10 {
	}

	for {
		pow10 /= 10
		dig = num / pow10
		str = append(str, byte('0'+dig))
		num -= dig * pow10
		if pow10 == 1 {
			break
		}
	}

	return unsafe.String(&str[0], len(str))
}

func (h *HUD) drawNum(x, y, num, digits, color int) {
	var str, ptr string
	var l, frame int

	str = h.itoa(num)
	l = len(str)
	ptr = str
	if l > digits {
		ptr = ptr[l-digits:]
	}
	if l < digits {
		x += (digits - l) * 24
	}

	for i := 0; i < len(ptr); i++ {
		if ptr[i] == '-' {
			frame = digitMinus
		} else {
			frame = int(ptr[i] - '0')
		}

		h.drawTransPic(x, y, h.numbers[color][frame], 24, 24)
		x += 24
	}
}

func paletteColor(m int) int {
	m = qtext.Bound(0, m, 13)

	return 16*m + 8
}

// scr_scoreboard_forcecolors picks between the forced and the real colours
func playerColors(s *client.Player) (top, bottom int) {
	if scoreboardForceColors.Float() != 0 {
		return int(s.TopColor), int(s.BottomColor)
	}
	return int(s.RealTopColor), int(s.RealBottomColor)
}

/********************************* FRAG SORT *********************************/

const maxTeamName = 16 + 1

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

			// strncmp over sizeof(t) - 1 characters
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

/********************************* INVENTORY *********************************/

func (h *HUD) drawInventory() {
	var i, flashOn int
	var num string
	var time float32
	var headsUp, hudSwap bool

	headsUp = !(client.StatusBar.Float() != 0 || client.ViewSize.Float() < 100)
	hudSwap = client.HUDSwap.Float() != 0 // Get that nasty float out :)

	if !headsUp {
		h.drawPic(0, -24, h.inventoryBar, 320, 24)
	}

	// weapons
	for i = 0; i < 7; i++ {
		if h.client.Game.Stats[protocol.StatItems]&(protocol.ItemShotgun<<i) != 0 {
			time = h.client.Game.ItemGetTime[i]
			flashOn = int((h.client.Game.Time - float64(time)) * 10)
			if flashOn < 0 {
				flashOn = 0
			}
			if flashOn >= 10 {
				if h.client.PreselectedWeapon == i+2 || (h.client.PreselectedWeapon == 0 && h.client.Game.Stats[protocol.StatActiveWeapon] == (protocol.ItemShotgun<<i)) {
					flashOn = 1
				} else {
					flashOn = 0
				}
			} else {
				flashOn = (flashOn % 5) + 2
			}

			if headsUp {
				if i != 0 || h.renderer.ConHeight > 200 {
					x := int(h.renderer.ConWidth) - 32
					if hudSwap {
						x = 0
					}
					if i == 6 {
						h.drawSubPic(x, -92-(7-i)*16, 24, 16, h.weapons[flashOn][i], 0, 0, 0.5, 1)
					} else {
						h.drawPic(x-h.xOffset, -92-(7-i)*16, h.weapons[flashOn][i], 24, 16)
					}
				}
			} else {
				w := 24
				if i == 6 {
					w = 48
				}
				h.drawPic(i*24-h.xOffset, -16, h.weapons[flashOn][i], w, 16)
			}

			if flashOn > 1 {
				h.client.StatusBarUpdates = 0 // force update to remove flash
			}
		}
	}

	// ammo counts
	for i = 0; i < 4; i++ {
		b := qtext.Scratchfb(6, "%3d", h.client.Game.Stats[protocol.StatShells+i])
		if b[0] != ' ' {
			b[0] = 18 + b[0] - '0'
		}
		if b[1] != ' ' {
			b[1] = 18 + b[1] - '0'
		}
		if b[2] != ' ' {
			b[2] = 18 + b[2] - '0'
		}
		num = unsafe.String(&b[0], len(b))

		if headsUp {
			x := int(h.renderer.ConWidth) - 42
			if hudSwap {
				x = 0
			}
			h.drawSubPic(x, -24-(4-i)*11, 42, 11, h.inventoryBar, float32(float64(3+(i*48))/320), 0, float32(float64(42.0)/320), float32(float64(11.0)/24))
			x = int(h.renderer.ConWidth) - 35
			if hudSwap {
				x = 7
			}
			h.renderer.DrawString(x, int(h.renderer.ConHeight)-barHeight-24-(4-i)*11, num)
		} else {
			h.drawString((6*i+1)*8-2+4, -24, num)
		}
	}

	flashOn = 0
	// items
	for i = 0; i < 6; i++ {
		if h.client.Game.Stats[protocol.StatItems]&(1<<(17+i)) != 0 {
			time = h.client.Game.ItemGetTime[17+i]
			if time != 0 && float64(time) > h.client.Game.Time-2 && flashOn != 0 {
				// flash frame
				h.client.StatusBarUpdates = 0
			} else {
				h.drawPic(192+i*16, -16, h.items[i], 16, 16)
			}

			if time != 0 && float64(time) > h.client.Game.Time-2 {
				h.client.StatusBarUpdates = 0
			}
		}
	}

	// sigils
	for i = 0; i < 4; i++ {
		if h.client.Game.Stats[protocol.StatItems]&(1<<(28+i)) != 0 {
			time = h.client.Game.ItemGetTime[28+i]
			if time != 0 && float64(time) > h.client.Game.Time-2 && flashOn != 0 {
				// flash frame
				h.client.StatusBarUpdates = 0
			} else {
				h.drawPic(320-32+i*8, -16, h.sigils[i], 8, 16)
			}

			if time != 0 && float64(time) > h.client.Game.Time-2 {
				h.client.StatusBarUpdates = 0
			}
		}
	}
}

/************************************ HUD ************************************/

func (h *HUD) drawFragCell(x, y, topColor, bottomColor, frags int, brackets bool) {
	var num string

	// draw background
	h.renderer.Fill(h.xOffset+x*8+10, y, 28, 4, paletteColor(topColor))
	h.renderer.Fill(h.xOffset+x*8+10, y+4, 28, 3, paletteColor(bottomColor))

	// draw number
	if brackets {
		num = qtext.Scratchf(6, "%c%3d%c", 16, frags, 17)

		h.drawString(x*8+4, -24, num)
		h.drawCharacter(x*8+0, -24, 16)
	} else {
		num = qtext.Scratchf(6, "%3d", frags)

		h.drawString((x+1)*8+4, -24, num)
	}
}

func (h *HUD) drawFrags() {
	var i, k, l, top, bottom, x, y, myNum int
	myTeam := -1
	var s *client.Player
	var tm *teamScore
	drawnSelf, drawnSelfTeam := false, false

	if horizontalFrags.Float() == 0 {
		return
	}

	x = 23
	y = int(h.renderer.ConHeight) - barHeight - 23

	myNum = h.playerNum()

	if h.client.Game.Teamplay == 0 || horizontalFrags.Float() == 1 {

		h.sortFrags(false)
		l = min(h.scoreboardLines, 4)

		for i = 0; i < l; i++ {
			if i+1 == l && !drawnSelf && !h.isSpectator(myNum) {
				k = myNum
			} else {
				k = h.fragSort[i]
			}

			s = &h.client.Game.Players[k]

			if s.Name == "" || s.Spectator != 0 {
				continue
			}

			top, bottom = playerColors(s)
			top = qtext.Bound(0, top, 13)
			bottom = qtext.Bound(0, bottom, 13)

			h.drawFragCell(x, y, top, bottom, s.Frags, k == myNum)

			if k == myNum {
				drawnSelf = true
			}

			x += 4
		}
	} else {
		h.sortTeams()

		for i = 0; i < h.scoreboardTeams; i++ {
			if h.teams[i].mine {
				myTeam = i
				break
			}
		}

		l = min(h.scoreboardTeams, 4)
		for i = 0; i < l; i++ {
			if myTeam != -1 && i+1 == l && !drawnSelfTeam {
				k = myTeam
			} else {
				k = h.teamSort[i]
			}

			tm = &h.teams[k]
			h.drawFragCell(x, y, tm.topColor, tm.bottomColor, tm.frags, tm.mine)

			if k == myTeam {
				drawnSelfTeam = true
			}

			x += 4
		}

		if horizontalFrags.Float() != 3 && l <= 2 && !h.isSpectator(myNum) {

			x += 4 * (3 - l)

			s = &h.client.Game.Players[myNum]

			top, bottom = playerColors(s)
			top = qtext.Bound(0, top, 13)
			bottom = qtext.Bound(0, bottom, 13)

			h.drawFragCell(x, y, top, bottom, s.Frags, true)
		}
	}
}

func (h *HUD) drawFace() {
	var f, anim int

	if (h.client.Game.Stats[protocol.StatItems] & (protocol.ItemInvisibility | protocol.ItemInvulnerability)) == (protocol.ItemInvisibility | protocol.ItemInvulnerability) {
		h.drawPic(112, 0, h.faceInvisInvuln, 24, 24)
		return
	}
	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemQuad != 0 {
		h.drawPic(112, 0, h.faceQuad, 24, 24)
		return
	}
	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemInvisibility != 0 {
		h.drawPic(112, 0, h.faceInvis, 24, 24)
		return
	}
	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		h.drawPic(112, 0, h.faceInvuln, 24, 24)
		return
	}

	f = h.client.Game.Stats[protocol.StatHealth] / 20
	f = qtext.Bound(0, f, 4)

	if h.client.Game.Time <= float64(h.client.Game.FaceAnimTime) {
		anim = 1
		h.client.StatusBarUpdates = 0 // make sure the anim gets drawn over
	} else {
		anim = 0
	}
	h.drawPic(112, 0, h.faces[f][anim], 24, 24)
}

func (h *HUD) drawNormal() {
	if client.StatusBar.Float() != 0 || client.ViewSize.Float() < 100 {
		h.drawPic(0, 0, h.statusBar, 320, 24)
	}

	// armor
	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		h.drawNum(24, 0, 666, 3, 1)
		h.drawPic(0, 0, h.armorInvuln, 24, 24)
	} else {
		h.drawNum(24, 0, h.client.Game.Stats[protocol.StatArmor], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatArmor] <= 25))
		if h.client.Game.Stats[protocol.StatItems]&protocol.ItemArmor3 != 0 {
			h.drawPic(0, 0, h.armor[2], 24, 24)
		} else if h.client.Game.Stats[protocol.StatItems]&protocol.ItemArmor2 != 0 {
			h.drawPic(0, 0, h.armor[1], 24, 24)
		} else if h.client.Game.Stats[protocol.StatItems]&protocol.ItemArmor1 != 0 {
			h.drawPic(0, 0, h.armor[0], 24, 24)
		}
	}

	// face
	h.drawFace()

	// health
	h.drawNum(136, 0, h.client.Game.Stats[protocol.StatHealth], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatHealth] <= 25))

	// ammo icon
	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemShells != 0 {
		h.drawPic(224, 0, h.ammo[0], 24, 24)
	} else if h.client.Game.Stats[protocol.StatItems]&protocol.ItemNails != 0 {
		h.drawPic(224, 0, h.ammo[1], 24, 24)
	} else if h.client.Game.Stats[protocol.StatItems]&protocol.ItemRockets != 0 {
		h.drawPic(224, 0, h.ammo[2], 24, 24)
	} else if h.client.Game.Stats[protocol.StatItems]&protocol.ItemCells != 0 {
		h.drawPic(224, 0, h.ammo[3], 24, 24)
	}

	h.drawNum(248, 0, h.client.Game.Stats[protocol.StatAmmo], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatAmmo] <= 10))
}

var compactWeapons = [7]string{"sg", "bs", "ng", "sn", "gl", "rl", "lg"}

func (h *HUD) drawCompact() {
	var i, align, oldOffset int
	var str string

	if client.StatusBar.Float() != 0 || client.ViewSize.Float() < 100 {
		h.drawPic(0, 0, h.statusBar, 320, 24)
	}

	oldOffset = h.xOffset
	if centerBar.Float() != 0 {
		h.xOffset = int((h.renderer.ConWidth - 306) >> 1)
	} else {
		h.xOffset = 0
	}

	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		h.drawNum(2, 0, 666, 3, 1)
	} else {
		h.drawNum(2, 0, h.client.Game.Stats[protocol.StatArmor], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatArmor] <= 25))
	}

	h.drawNum(86, 0, h.client.Game.Stats[protocol.StatHealth], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatHealth] <= 25))

	h.renderer.BeginText()

	align = qmath.Btoi(compactHUDAlign.Float() != 0)
	for i = 0; i < 4; i++ {
		str = qtext.Scratchf(4, "%d", h.client.Game.Stats[protocol.StatShells+i])
		if h.client.Game.Stats[protocol.StatShells+i] < 5 {
			h.drawAltString(align*8*(3-len(str))+174+32*i, 3, str)
		} else {
			h.drawString(align*8*(3-len(str))+174+32*i, 3, str)
		}
	}
	for i = 0; i < 7; i++ {
		if h.client.Game.Stats[protocol.StatItems]&(protocol.ItemShotgun<<i) != 0 {
			if h.client.PreselectedWeapon == i+2 {
				h.drawAltString(166+5*4*i, 14, compactWeapons[i])
			} else if h.client.PreselectedWeapon == 0 && h.client.Game.Stats[protocol.StatActiveWeapon] == (protocol.ItemShotgun<<i) {
				h.drawAltString(166+5*4*i, 14, compactWeapons[i])
			} else {
				h.drawString(166+5*4*i, 14, compactWeapons[i])
			}
		}
	}
	h.xOffset = oldOffset

	h.renderer.EndText()
}

func (h *HUD) drawCompactTF() {
	var i, align, oldOffset int
	var str string

	if client.StatusBar.Float() != 0 || client.ViewSize.Float() < 100 {
		h.drawPic(0, 0, h.statusBar, 320, 24)
	}

	oldOffset = h.xOffset
	if centerBar.Float() != 0 {
		h.xOffset = int((h.renderer.ConWidth - 222) >> 1)
	} else {
		h.xOffset = 0
	}

	align = qmath.Btoi(compactHUDAlign.Float() != 0)
	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		h.drawNum(2, 0, 666, 3, 1)
	} else {
		h.drawNum(2, 0, h.client.Game.Stats[protocol.StatArmor], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatArmor] <= 25))
	}
	h.drawNum(86, 0, h.client.Game.Stats[protocol.StatHealth], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatHealth] <= 25))
	for i = 0; i < 4; i++ {
		str = qtext.Scratchf(4, "%d", h.client.Game.Stats[protocol.StatShells+i])
		y := 3
		if i >= 2 {
			y = 14
		}
		if h.client.Game.Stats[protocol.StatShells+i] < 5 {
			h.drawAltString(align*8*(3-len(str))+166+32*(i%2), y, str)
		} else {
			h.drawString(align*8*(3-len(str))+166+32*(i%2), y, str)
		}
	}
	h.xOffset = oldOffset
}

func (h *HUD) drawCompactBare() {
	var oldOffset int

	if client.StatusBar.Float() != 0 || client.ViewSize.Float() < 100 {
		h.drawPic(0, 0, h.statusBar, 320, 24)
	}

	oldOffset = h.xOffset
	if centerBar.Float() != 0 {
		h.xOffset = int((h.renderer.ConWidth - 158) >> 1)
	} else {
		h.xOffset = 0
	}

	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		h.drawNum(2, 0, 666, 3, 1)
	} else {
		h.drawNum(2, 0, h.client.Game.Stats[protocol.StatArmor], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatArmor] <= 25))
	}
	h.drawNum(86, 0, h.client.Game.Stats[protocol.StatHealth], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatHealth] <= 25))
	h.xOffset = oldOffset
}

/******************************** SCOREBOARD ********************************/

func (h *HUD) drawSoloScoreboard() {
	var str string
	var time float64
	var minutes, seconds, tens, units int

	h.client.StatusBarUpdates = 0 // because time display changes every second

	h.drawPic(0, 0, h.scoreBar, 320, 24)

	if h.client.Game.GameType == protocol.GameCoop {
		str = fmt.Sprintf("Monsters:%3d /%3d", h.client.Game.Stats[protocol.StatMonsters], h.client.Game.Stats[protocol.StatTotalMonsters])
		h.drawString(8, 4, str)

		str = fmt.Sprintf("Secrets :%3d /%3d", h.client.Game.Stats[protocol.StatSecrets], h.client.Game.Stats[protocol.StatTotalSecrets])
		h.drawString(8, 12, str)
	}

	// time
	if h.client.Game.ServerTimeWorks {
		time = h.client.Game.ServerTime // good, we know real time spent on level
	} else {
		if h.client.Session.DemoPlayback {
			time = h.client.Session.DemoTime
		} else {
			time = h.client.Session.RealTime
		}
		if h.client.Game.GameType == protocol.GameCoop {
			time -= float64(h.client.Game.Players[h.client.Game.PlayerNum].EnterTime)
		}
	}

	minutes = int(time / 60)
	seconds = int(time - float64(60*minutes))
	tens = seconds / 10
	units = seconds - 10*tens
	str = fmt.Sprintf("Time :%3d:%d%d", minutes, tens, units)
	h.drawString(184, 4, str)

	if h.client.Game.GameType == protocol.GameCoop {
		// draw level name
		l := len(h.client.Game.LevelName)
		if l < 22 && !strings.Contains(h.client.Game.LevelName, "\n") {
			h.drawString(232-l*4, 12, h.client.Game.LevelName)
		}
	}
}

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
		h.renderer.DrawColoredString(x, y, num, 0)
		x += 32 // move it forward, ready to print next column

		// draw pl
		p = int(s.PacketLoss)

		if p > 25 {
			num = qtext.Scratchf(12, "&cD33%3d", p)
			h.renderer.DrawColoredString(x, y, num, 1)
		} else {
			num = qtext.Scratchf(12, "&cDB0%3d", p)
			h.renderer.DrawColoredString(x, y, num, 0)
		}

		x += 32

		if s.Spectator != 0 {
			h.renderer.DrawColoredString(x, y, "&cF20s&cF50p&cF80e&c883c&cA85t&c668a&c55At&c33Bo&c22Dr", 0)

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

				h.renderer.DrawColoredString(x+statsOffset-9*8, y, scoreRow, 0)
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

	// C jumps straight to the team list here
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

	// drawteams:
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

func (h *HUD) drawIntermissionNumber(x, y, num, digits, color int, rightAlign bool) {
	var str, ptr string
	var l, frame int

	str = h.itoa(num)
	l = len(str)
	ptr = str
	if l > digits {
		ptr = ptr[l-digits:]
	}
	if rightAlign && l < digits {
		x += (digits - l) * 24
	}

	for i := 0; i < len(ptr); i++ {
		if ptr[i] == '-' {
			frame = digitMinus
		} else {
			frame = int(ptr[i] - '0')
		}
		h.renderer.DrawPicture(h.numbers[color][frame], x, y, 24, 24)
		x += 24
	}
}

func (h *HUD) DrawIntermission() {
	var time float32
	var dig, num, left int

	if h.client.Game.GameType == protocol.GameDeathmatch {
		h.drawDeathmatchOverlay()

		return
	}

	left = int((h.renderer.ConWidth - 320) >> 1)

	if h.completePic == nil {
		h.completePic = h.renderer.LoadPicture("gfx/complete.lmp", render.DummyFallback)
	}

	h.renderer.DrawPicture(h.completePic, left+64, 24, 192, 24)

	if h.interPic == nil {
		h.interPic = h.renderer.LoadPicture("gfx/inter.lmp", render.DummyFallback)
	}

	h.renderer.DrawPicture(h.interPic, left, 56, 160, 144)

	if h.client.Game.ServerTimeWorks {
		time = float32(h.client.Game.SoloCompletedTime) // we know the exact time
	} else {
		time = float32(h.client.Game.CompletedTime) - h.client.Game.Players[h.client.Game.PlayerNum].EnterTime // use an estimate
	}

	// time
	dig = int(time / 60)
	dig = max(dig, 0)
	h.drawIntermissionNumber(left+152, 64, dig, 3, 0, true)
	// both times come from the server, and it can send an enter time past
	// the end of the level
	num = max(int(time-float32(dig*60)), 0)
	h.renderer.DrawPicture(h.colon, left+224, 64, 24, 24)
	h.renderer.DrawPicture(h.numbers[0][num/10], left+248, 64, 24, 24)
	h.renderer.DrawPicture(h.numbers[0][num%10], left+272, 64, 24, 24)

	// secrets
	h.drawIntermissionNumber(left+152, 104, h.client.Game.Stats[protocol.StatSecrets], 3, 0, true)
	h.renderer.DrawPicture(h.slash, left+224, 104, 24, 24)
	h.drawIntermissionNumber(left+248, 104, h.client.Game.Stats[protocol.StatTotalSecrets], 3, 0, false)

	// monsters
	h.drawIntermissionNumber(left+152, 144, h.client.Game.Stats[protocol.StatMonsters], 3, 0, true)
	h.renderer.DrawPicture(h.slash, left+224, 144, 24, 24)
	h.drawIntermissionNumber(left+248, 144, h.client.Game.Stats[protocol.StatTotalMonsters], 3, 0, false)
}

func (h *HUD) DrawFinale() {
	if h.finalePic == nil {
		h.finalePic = h.renderer.LoadPicture("gfx/finale.lmp", render.DummyFallback)
	}

	h.renderer.DrawPicture(h.finalePic, int((h.renderer.ConWidth-288)/2), 16, 288, 24)
}

/********************************* INTERFACE *********************************/

// the main area, drawn the same way for players and for tracked spectators
func (h *HUD) drawMainArea() {
	if h.showScores || h.showTeamScores || h.client.Game.Stats[protocol.StatHealth] <= 0 {
		h.drawSoloScoreboard()
	} else if compactHUD.Float() == 3 {
		h.drawCompactBare()
	} else if compactHUD.Float() == 2 {
		h.drawCompactTF()
	} else if compactHUD.Float() == 1 {
		h.drawCompact()
	} else {
		h.drawNormal()
	}
}

func (h *HUD) Draw() {
	var headsUp bool
	var st string

	headsUp = !(client.StatusBar.Float() != 0 || client.ViewSize.Float() < 100)
	if h.client.StatusBarUpdates >= h.renderer.NumPages && !headsUp {
		return
	}

	h.client.StatusBarUpdates++

	if centerBar.Float() != 0 {
		h.xOffset = int((h.renderer.ConWidth - 320) >> 1)
	} else {
		h.xOffset = 0
	}

	// top line
	if h.Lines > 24 {
		if h.client.Game.Spectator == 0 || h.client.AutoCam == client.CamTrack {
			h.drawInventory()
		}

		if h.client.Game.GameType == protocol.GameDeathmatch && (!headsUp || h.renderer.ConWidth < 512) {
			h.drawFrags()
		}
	}

	// main area
	if h.Lines > 0 {
		if h.client.Game.Spectator != 0 {
			if h.client.AutoCam != client.CamTrack {
				h.drawPic(0, 0, h.scoreBar, 320, 24)
				h.drawString(160-7*8, 4, "SPECTATOR MODE")
				h.drawString(160-14*8+4, 12, "Press [ATTACK] for AutoCamera")
			} else {
				h.drawMainArea()

				st = fmt.Sprintf("Tracking %-.13s", h.client.Game.Players[h.client.SpecTrack].Name)
				if !h.client.Session.DemoPlayback {
					st = qtext.Append(st, ", [JUMP] for next", 64)
				}

				h.drawString(0, -8, st)
			}
		} else {
			h.drawMainArea()
		}
	}

	// main screen deathmatch rankings
	// if we're dead show team scores in team games
	if (h.client.Game.Stats[protocol.StatHealth] <= 0 && h.client.Game.Spectator == 0) || h.showScores || h.showTeamScores {
		h.drawDeathmatchOverlay()
	}

	if h.showScores || h.showTeamScores || h.client.Game.Stats[protocol.StatHealth] <= 0 {
		h.client.StatusBarUpdates = 0
	}

	// clear unused areas in GL
	if h.renderer.ConWidth > 320 && !headsUp {
		if centerBar.Float() != 0 { // left
			h.renderer.TileClear(0, int(h.renderer.ConHeight)-h.Lines, h.xOffset, h.Lines)
		}

		h.renderer.TileClear(320+h.xOffset, int(h.renderer.ConHeight)-h.Lines, int(h.renderer.ConWidth)-(320+h.xOffset), h.Lines) // right
	}
	if !headsUp && h.client.Game.Spectator != 0 && h.client.AutoCam != client.CamTrack && h.Lines > barHeight {
		h.renderer.TileClear(h.xOffset, int(h.renderer.ConHeight)-h.Lines, 320, h.Lines-barHeight)
	}

	if h.renderer.ConWidth >= 512 && h.Lines > 0 && h.client.Game.GameType == protocol.GameDeathmatch && centerBar.Float() == 0 {
		h.drawMiniOverlay()
	}
}
