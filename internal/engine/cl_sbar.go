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

package engine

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

	sb_inited int

	sb_lines  int // scan lines to draw
	sbar_xofs int

	sb_showscores     bool
	sb_showteamscores bool

	sb_nums     [2][11]*render.Picture
	sb_colon    *render.Picture
	sb_slash    *render.Picture
	sb_ibar     *render.Picture
	sb_sbar     *render.Picture
	sb_scorebar *render.Picture

	sb_weapons      [7][8]*render.Picture // 0 is active, 1 is owned, 2-5 are flashes
	sb_ammo         [4]*render.Picture
	sb_sigil        [4]*render.Picture
	sb_armor        [3]*render.Picture
	sb_armor_invuln *render.Picture
	sb_items        [32]*render.Picture

	// 0 is dead, 1-4 are alive; 0 is static, 1 is temporary animation
	sb_faces             [5][2]*render.Picture
	sb_face_invis        *render.Picture
	sb_face_quad         *render.Picture
	sb_face_invuln       *render.Picture
	sb_face_invis_invuln *render.Picture

	rankingpic  *render.Picture
	completepic *render.Picture
	interpic    *render.Picture
	finalepic   *render.Picture

	// static buffer, the result lives until the next call
	sbar_itoa_str [12]byte

	fragsort                      [protocol.MaxClients]int
	scoreboardlines               int
	sbar_sortfrags_lastframecount int

	teams                         [protocol.MaxClients]team_t
	teamsort                      [protocol.MaxClients]int
	scoreboardteams               int
	sbar_sortteams_lastframecount int
}

// NewHUD returns a HUD that shows the state of c through r.
func NewHUD(r *render.Renderer, c *client.Client) *HUD {
	return &HUD{renderer: r, client: c}
}

const STAT_MINUS = 10 // num frame for '-' stats digit

const SBAR_HEIGHT = 24

var scr_centerSbar = cvar.Var{Name: "scr_centerSbar", Default: "1"}

var scr_compactHud = cvar.Var{Name: "scr_compactHud", Default: "0"}
var scr_compactHudAlign = cvar.Var{Name: "scr_compactHudAlign", Default: "0"}

var scr_drawHFrags = cvar.Var{Name: "scr_drawHFrags", Default: "1"}
var scr_drawVFrags = cvar.Var{Name: "scr_drawVFrags", Default: "1"}

var scr_scoreboard_teamsort = cvar.Var{Name: "scr_scoreboard_teamsort", Default: "1"}
var scr_scoreboard_forcecolors = cvar.Var{Name: "scr_scoreboard_forcecolors", Default: "0"}
var scr_scoreboard_showfrags = cvar.Var{Name: "scr_scoreboard_showfrags", Default: "1"}
var scr_scoreboard_drawtitle = cvar.Var{Name: "scr_scoreboard_drawtitle", Default: "1"}
var scr_scoreboard_borderless = cvar.Var{Name: "scr_scoreboard_borderless", Default: "1"}
var scr_scoreboard_titleseperator = cvar.Var{Name: "scr_scoreboard_titleseperator", Default: "1"}

var scr_scoreboard_fillalpha = cvar.Var{Name: "scr_scoreboard_fillalpha", Default: "0"}
var scr_scoreboard_fillcolored = cvar.Var{Name: "scr_scoreboard_fillcolored", Default: "0"}

/********************************** CONTROL **********************************/

// Tab key down
func (h *HUD) Sbar_ShowTeamScores() {
	if h.sb_showteamscores {
		return
	}

	h.sb_showteamscores = true
	h.client.StatusBarUpdates = 0
}

// Tab key up
func (h *HUD) Sbar_DontShowTeamScores() {
	h.sb_showteamscores = false
	h.client.StatusBarUpdates = 0
}

// Tab key down
func (h *HUD) Sbar_ShowScores() {
	if h.sb_showscores {
		return
	}

	h.sb_showscores = true
	h.client.StatusBarUpdates = 0
}

// Tab key up
func (h *HUD) Sbar_DontShowScores() {
	h.sb_showscores = false
	h.client.StatusBarUpdates = 0
}

// ScoresShown reports whether +showscores is held.
func (h *HUD) ScoresShown() bool { return h.sb_showscores }

// TeamScoresShown reports whether +showteamscores is held.
func (h *HUD) TeamScoresShown() bool { return h.sb_showteamscores }

func (h *HUD) Sbar_Changed() {
	h.client.StatusBarUpdates = 0 // update next frame
}

/************************************ INIT ************************************/

func (h *HUD) Sbar_CvarInit() {
	cvar.SetGroup(cvar.GroupSbar)
	cvar.Register(&scr_centerSbar)

	cvar.Register(&scr_compactHud)
	cvar.Register(&scr_compactHudAlign)

	cvar.Register(&scr_drawHFrags)
	cvar.Register(&scr_drawVFrags)
	cvar.Register(&scr_scoreboard_teamsort)
	cvar.Register(&scr_scoreboard_forcecolors)
	cvar.Register(&scr_scoreboard_showfrags)
	cvar.Register(&scr_scoreboard_drawtitle)
	cvar.Register(&scr_scoreboard_borderless)
	cvar.Register(&scr_scoreboard_titleseperator)
	cvar.Register(&scr_scoreboard_fillalpha)
	cvar.Register(&scr_scoreboard_fillcolored)

	cvar.ResetGroup()

	cmd.AddCommand("+showscores", h.Sbar_ShowScores)
	cmd.AddCommand("-showscores", h.Sbar_DontShowScores)

	cmd.AddCommand("+showteamscores", h.Sbar_ShowTeamScores)
	cmd.AddCommand("-showteamscores", h.Sbar_DontShowTeamScores)
}

func (h *HUD) Sbar_Init() {
	var i int

	for i = 0; i < 10; i++ {
		h.sb_nums[0][i] = h.renderer.LoadPicture(fmt.Sprintf("wad:num_%d", i), render.DummyFallback)
		h.sb_nums[1][i] = h.renderer.LoadPicture(fmt.Sprintf("wad:anum_%d", i), render.DummyFallback)
	}

	h.sb_nums[0][10] = h.renderer.LoadPicture("wad:num_minus", render.DummyFallback)
	h.sb_nums[1][10] = h.renderer.LoadPicture("wad:anum_minus", render.DummyFallback)

	h.sb_colon = h.renderer.LoadPicture("wad:num_colon", render.DummyFallback)
	h.sb_slash = h.renderer.LoadPicture("wad:num_slash", render.DummyFallback)

	h.sb_weapons[0][0] = h.renderer.LoadPicture("wad:inv_shotgun", render.DummyFallback)
	h.sb_weapons[0][1] = h.renderer.LoadPicture("wad:inv_sshotgun", render.DummyFallback)
	h.sb_weapons[0][2] = h.renderer.LoadPicture("wad:inv_nailgun", render.DummyFallback)
	h.sb_weapons[0][3] = h.renderer.LoadPicture("wad:inv_snailgun", render.DummyFallback)
	h.sb_weapons[0][4] = h.renderer.LoadPicture("wad:inv_rlaunch", render.DummyFallback)
	h.sb_weapons[0][5] = h.renderer.LoadPicture("wad:inv_srlaunch", render.DummyFallback)
	h.sb_weapons[0][6] = h.renderer.LoadPicture("wad:inv_lightng", render.DummyFallback)

	h.sb_weapons[1][0] = h.renderer.LoadPicture("wad:inv2_shotgun", render.DummyFallback)
	h.sb_weapons[1][1] = h.renderer.LoadPicture("wad:inv2_sshotgun", render.DummyFallback)
	h.sb_weapons[1][2] = h.renderer.LoadPicture("wad:inv2_nailgun", render.DummyFallback)
	h.sb_weapons[1][3] = h.renderer.LoadPicture("wad:inv2_snailgun", render.DummyFallback)
	h.sb_weapons[1][4] = h.renderer.LoadPicture("wad:inv2_rlaunch", render.DummyFallback)
	h.sb_weapons[1][5] = h.renderer.LoadPicture("wad:inv2_srlaunch", render.DummyFallback)
	h.sb_weapons[1][6] = h.renderer.LoadPicture("wad:inv2_lightng", render.DummyFallback)

	for i = 0; i < 5; i++ {
		h.sb_weapons[2+i][0] = h.renderer.LoadPicture(fmt.Sprintf("wad:inva%d_shotgun", i+1), render.DummyFallback)
		h.sb_weapons[2+i][1] = h.renderer.LoadPicture(fmt.Sprintf("wad:inva%d_sshotgun", i+1), render.DummyFallback)
		h.sb_weapons[2+i][2] = h.renderer.LoadPicture(fmt.Sprintf("wad:inva%d_nailgun", i+1), render.DummyFallback)
		h.sb_weapons[2+i][3] = h.renderer.LoadPicture(fmt.Sprintf("wad:inva%d_snailgun", i+1), render.DummyFallback)
		h.sb_weapons[2+i][4] = h.renderer.LoadPicture(fmt.Sprintf("wad:inva%d_rlaunch", i+1), render.DummyFallback)
		h.sb_weapons[2+i][5] = h.renderer.LoadPicture(fmt.Sprintf("wad:inva%d_srlaunch", i+1), render.DummyFallback)
		h.sb_weapons[2+i][6] = h.renderer.LoadPicture(fmt.Sprintf("wad:inva%d_lightng", i+1), render.DummyFallback)
	}

	h.sb_ammo[0] = h.renderer.LoadPicture("wad:sb_shells", render.DummyFallback)
	h.sb_ammo[1] = h.renderer.LoadPicture("wad:sb_nails", render.DummyFallback)
	h.sb_ammo[2] = h.renderer.LoadPicture("wad:sb_rocket", render.DummyFallback)
	h.sb_ammo[3] = h.renderer.LoadPicture("wad:sb_cells", render.DummyFallback)

	h.sb_armor[0] = h.renderer.LoadPicture("wad:sb_armor1", render.DummyFallback)
	h.sb_armor[1] = h.renderer.LoadPicture("wad:sb_armor2", render.DummyFallback)
	h.sb_armor[2] = h.renderer.LoadPicture("wad:sb_armor3", render.DummyFallback)
	h.sb_armor_invuln = h.renderer.LoadPicture("wad:disc", render.DummyFallback)

	h.sb_items[0] = h.renderer.LoadPicture("wad:sb_key1", render.DummyFallback)
	h.sb_items[1] = h.renderer.LoadPicture("wad:sb_key2", render.DummyFallback)
	h.sb_items[2] = h.renderer.LoadPicture("wad:sb_invis", render.DummyFallback)
	h.sb_items[3] = h.renderer.LoadPicture("wad:sb_invuln", render.DummyFallback)
	h.sb_items[4] = h.renderer.LoadPicture("wad:sb_suit", render.DummyFallback)
	h.sb_items[5] = h.renderer.LoadPicture("wad:sb_quad", render.DummyFallback)

	h.sb_sigil[0] = h.renderer.LoadPicture("wad:sb_sigil1", render.DummyFallback)
	h.sb_sigil[1] = h.renderer.LoadPicture("wad:sb_sigil2", render.DummyFallback)
	h.sb_sigil[2] = h.renderer.LoadPicture("wad:sb_sigil3", render.DummyFallback)
	h.sb_sigil[3] = h.renderer.LoadPicture("wad:sb_sigil4", render.DummyFallback)

	h.sb_faces[4][0] = h.renderer.LoadPicture("wad:face1", render.DummyFallback)
	h.sb_faces[4][1] = h.renderer.LoadPicture("wad:face_p1", render.DummyFallback)
	h.sb_faces[3][0] = h.renderer.LoadPicture("wad:face2", render.DummyFallback)
	h.sb_faces[3][1] = h.renderer.LoadPicture("wad:face_p2", render.DummyFallback)
	h.sb_faces[2][0] = h.renderer.LoadPicture("wad:face3", render.DummyFallback)
	h.sb_faces[2][1] = h.renderer.LoadPicture("wad:face_p3", render.DummyFallback)
	h.sb_faces[1][0] = h.renderer.LoadPicture("wad:face4", render.DummyFallback)
	h.sb_faces[1][1] = h.renderer.LoadPicture("wad:face_p4", render.DummyFallback)
	h.sb_faces[0][0] = h.renderer.LoadPicture("wad:face5", render.DummyFallback)
	h.sb_faces[0][1] = h.renderer.LoadPicture("wad:face_p5", render.DummyFallback)

	h.sb_face_invis = h.renderer.LoadPicture("wad:face_invis", render.DummyFallback)
	h.sb_face_invuln = h.renderer.LoadPicture("wad:face_invul2", render.DummyFallback)
	h.sb_face_invis_invuln = h.renderer.LoadPicture("wad:face_inv2", render.DummyFallback)
	h.sb_face_quad = h.renderer.LoadPicture("wad:face_quad", render.DummyFallback)

	h.sb_sbar = h.renderer.LoadPicture("wad:sbar", render.DummyFallback)
	h.sb_ibar = h.renderer.LoadPicture("wad:ibar", render.DummyFallback)
	h.sb_scorebar = h.renderer.LoadPicture("wad:scorebar", render.DummyFallback)

	h.rankingpic = h.renderer.LoadPicture("gfx/ranking.lmp", render.DummyFallback)

	h.sb_inited = 1
}

func (h *HUD) Sbar_Shutdown() {
	var i, j int

	if h.sb_inited == 0 {
		return
	}

	h.sb_inited = 0

	if h.finalepic != nil {
		h.renderer.FreePicture(h.finalepic)
		h.finalepic = nil
	}

	if h.completepic != nil {
		h.renderer.FreePicture(h.completepic)
		h.completepic = nil
	}

	if h.interpic != nil {
		h.renderer.FreePicture(h.interpic)
		h.interpic = nil
	}

	h.renderer.FreePicture(h.rankingpic)

	for i = 0; i < 11; i++ {
		h.renderer.FreePicture(h.sb_nums[0][i])
		h.renderer.FreePicture(h.sb_nums[1][i])
	}

	h.renderer.FreePicture(h.sb_colon)
	h.renderer.FreePicture(h.sb_slash)

	for i = 0; i < 7; i++ {
		for j = 0; j < 7; j++ {
			h.renderer.FreePicture(h.sb_weapons[i][j])
		}
	}

	for i = 0; i < 4; i++ {
		h.renderer.FreePicture(h.sb_ammo[i])
	}

	h.renderer.FreePicture(h.sb_armor_invuln)

	for i = 0; i < 3; i++ {
		h.renderer.FreePicture(h.sb_armor[i])
	}
	for i = 0; i < 6; i++ {
		h.renderer.FreePicture(h.sb_items[i])
	}

	for i = 0; i < 4; i++ {
		h.renderer.FreePicture(h.sb_sigil[i])
	}

	for i = 0; i < 5; i++ {
		h.renderer.FreePicture(h.sb_faces[i][0])
		h.renderer.FreePicture(h.sb_faces[i][1])
	}

	h.renderer.FreePicture(h.sb_face_invis)
	h.renderer.FreePicture(h.sb_face_invuln)
	h.renderer.FreePicture(h.sb_face_invis_invuln)
	h.renderer.FreePicture(h.sb_face_quad)

	h.renderer.FreePicture(h.sb_sbar)
	h.renderer.FreePicture(h.sb_ibar)
	h.renderer.FreePicture(h.sb_scorebar)
}

/****************************** SUPPORT ROUTINES ******************************/

// drawing routines are relative to the status bar location

func (h *HUD) Sbar_DrawPic(x, y int, pic *render.Picture, width, height int) {
	h.renderer.DrawPicture(pic, x+h.sbar_xofs, y+(int(h.renderer.ConHeight)-SBAR_HEIGHT), width, height)
}

// JACK: Draws a portion of the picture in the status bar.
func (h *HUD) Sbar_DrawSubPicNormalised(x, y, width, height int, pic *render.Picture, srcx, srcy, srcwidth, srcheight float32) {
	h.renderer.DrawSubPicture(pic, srcx, srcy, srcwidth, srcheight, x, y+(int(h.renderer.ConHeight)-SBAR_HEIGHT), width, height)
}

func (h *HUD) Sbar_DrawTransPic(x, y int, pic *render.Picture, width, height int) {
	h.renderer.DrawPicture(pic, x+h.sbar_xofs, y+(int(h.renderer.ConHeight)-SBAR_HEIGHT), width, height)
}

// Draws one solid graphics character
func (h *HUD) Sbar_DrawCharacter(x, y, num int) {
	h.renderer.DrawCharacter(x+4+h.sbar_xofs, y+int(h.renderer.ConHeight)-SBAR_HEIGHT, byte(num))
}

func (h *HUD) Sbar_DrawString(x, y int, str string) {
	h.renderer.DrawString(x+h.sbar_xofs, y+int(h.renderer.ConHeight)-SBAR_HEIGHT, str)
}

func (h *HUD) Sbar_DrawAltString(x, y int, str string) {
	h.renderer.DrawAltString(x+h.sbar_xofs, y+int(h.renderer.ConHeight)-SBAR_HEIGHT, str)
}

func (h *HUD) Sbar_itoa(num int) string {
	str := h.sbar_itoa_str[:0]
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

func (h *HUD) Sbar_DrawNum(x, y, num, digits, color int) {
	var str, ptr string
	var l, frame int

	str = h.Sbar_itoa(num)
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
			frame = STAT_MINUS
		} else {
			frame = int(ptr[i] - '0')
		}

		h.Sbar_DrawTransPic(x, y, h.sb_nums[color][frame], 24, 24)
		x += 24
	}
}

func Sbar_ColorForMap(m int) int {
	m = qtext.Bound(0, m, 13)

	return 16*m + 8
}

// scr_scoreboard_forcecolors picks between the forced and the real colours
func sbarPlayerColors(s *client.Player) (top, bottom int) {
	if scr_scoreboard_forcecolors.Float() != 0 {
		return int(s.TopColor), int(s.BottomColor)
	}
	return int(s.RealTopColor), int(s.RealBottomColor)
}

/********************************* FRAG SORT *********************************/

const SCR_TEAM_T_MAXTEAMSIZE = 16 + 1

type team_t struct {
	team                  string // SCR_TEAM_T_MAXTEAMSIZE
	frags                 int
	players               int
	plow, phigh, ptotal   int
	topcolor, bottomcolor int
	myteam                bool
}

func (h *HUD) Sbar_PlayerNum() int {
	mynum := -1

	if h.client.Game.Spectator != 0 {
		mynum = h.client.TrackNum()
	}
	if h.client.Game.Spectator == 0 || mynum == -1 {
		mynum = h.client.Game.PlayerNum
	}

	return mynum
}

func (h *HUD) Sbar_IsSpectator(mynum int) bool {
	if mynum == h.client.Game.PlayerNum {
		return h.client.Game.Spectator != 0
	}
	return h.client.Game.Players[mynum].Spectator != 0
}

func (h *HUD) Sbar_SortFrags(spec bool) {
	var i, j, k int

	if !spec && h.sbar_sortfrags_lastframecount != 0 && h.sbar_sortfrags_lastframecount == h.client.Session.FrameCount {
		return
	}

	if spec {
		h.sbar_sortfrags_lastframecount = 0
	} else {
		h.sbar_sortfrags_lastframecount = h.client.Session.FrameCount
	}

	// sort by frags
	h.scoreboardlines = 0
	for i = 0; i < protocol.MaxClients; i++ {
		if h.client.Game.Players[i].Name != "" && (spec || h.client.Game.Players[i].Spectator == 0) {
			h.fragsort[h.scoreboardlines] = i
			h.scoreboardlines++
			if h.client.Game.Players[i].Spectator != 0 {
				h.client.Game.Players[i].Frags = -999
			}
		}
	}

	for i = 0; i < h.scoreboardlines; i++ {
		for j = 0; j < h.scoreboardlines-1-i; j++ {
			if h.client.Game.Players[h.fragsort[j]].Frags < h.client.Game.Players[h.fragsort[j+1]].Frags {
				k = h.fragsort[j]
				h.fragsort[j] = h.fragsort[j+1]
				h.fragsort[j+1] = k
			}
		}
	}
}

func (h *HUD) Sbar_SortTeams() {
	var i, j, k, mynum int
	var playertoteam [protocol.MaxClients]int
	var s *client.Player
	var t string

	if h.client.Game.Teamplay == 0 {
		return
	}

	if h.sbar_sortteams_lastframecount != 0 && h.sbar_sortteams_lastframecount == h.client.Session.FrameCount {
		return
	}
	h.sbar_sortteams_lastframecount = h.client.Session.FrameCount

	h.scoreboardteams = 0

	for i = 0; i < protocol.MaxClients; i++ {
		playertoteam[i] = -1
	}

	// sort the teams
	h.teams = [protocol.MaxClients]team_t{}
	for i = 0; i < protocol.MaxClients; i++ {
		h.teams[i].plow = 999
	}

	mynum = h.Sbar_PlayerNum()

	for i = 0; i < protocol.MaxClients; i++ {
		s = &h.client.Game.Players[i]
		if s.Name == "" || s.Spectator != 0 {
			continue
		}

		// find his team in the list
		t = qtext.Truncate(s.Team, SCR_TEAM_T_MAXTEAMSIZE)
		if t == "" {
			continue // not on team
		}

		for j = 0; j < h.scoreboardteams; j++ {
			if h.teams[j].team == t {
				playertoteam[i] = j

				h.teams[j].frags += s.Frags
				h.teams[j].players++
				if !h.client.Game.TeamFortress && i == mynum {
					h.teams[j].topcolor, h.teams[j].bottomcolor = sbarPlayerColors(s)
				}
				break
			}
		}
		if j == h.scoreboardteams { // must add him
			j = h.scoreboardteams
			h.scoreboardteams++
			playertoteam[i] = j

			h.teams[j].frags = s.Frags
			h.teams[j].players = 1
			if h.client.Game.TeamFortress {
				h.teams[j].topcolor = h.client.TFTeamToColor(t)
				h.teams[j].bottomcolor = h.teams[j].topcolor
			} else {
				h.teams[j].topcolor, h.teams[j].bottomcolor = sbarPlayerColors(s)
			}
			h.teams[j].team = qtext.Truncate(t, SCR_TEAM_T_MAXTEAMSIZE)

			// strncmp over sizeof(t) - 1 characters
			if !h.Sbar_IsSpectator(mynum) && qtext.Truncate(h.client.Game.Players[mynum].Team, SCR_TEAM_T_MAXTEAMSIZE) == t {
				h.teams[j].myteam = true
			} else {
				h.teams[j].myteam = false
			}
		}
		h.teams[j].plow = min(s.Ping, h.teams[j].plow)
		h.teams[j].phigh = max(s.Ping, h.teams[j].phigh)
		h.teams[j].ptotal += s.Ping
	}

	// prepare for sort
	for i = 0; i < h.scoreboardteams; i++ {
		h.teamsort[i] = i
	}

	// good 'ol bubble sort
	for i = 0; i < h.scoreboardteams-1; i++ {
		for j = i + 1; j < h.scoreboardteams; j++ {
			if h.teams[h.teamsort[i]].frags < h.teams[h.teamsort[j]].frags {
				k = h.teamsort[i]
				h.teamsort[i] = h.teamsort[j]
				h.teamsort[j] = k
			}
		}
	}

	if h.client.Game.TeamFortress {
		for i = 0; i < h.scoreboardteams; i++ {
			frags := float32(h.teams[i].frags) / float32(h.teams[i].players)

			if frags != float32(int(frags)) {
				return
			}

			for j = 0; j < protocol.MaxClients; j++ {
				s = &h.client.Game.Players[j]
				if s.Name == "" || s.Spectator != 0 || playertoteam[j] != i {
					continue
				}

				if float32(s.Frags) != frags {
					return
				}
			}
		}

		for i = 0; i < h.scoreboardteams; i++ {
			h.teams[i].frags /= h.teams[i].players
		}
	}
}

func (h *HUD) Sbar_SortTeamsAndFrags_Compare(a, b int) int {
	var team_comp, frag_comp int
	var team_one, team_two string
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
		team_one = h.client.TFColorToTeam(int(p1.RealBottomColor))
		team_two = h.client.TFColorToTeam(int(p2.RealBottomColor))
	} else {
		team_one = p1.Team
		team_two = p2.Team
	}

	if team_comp = strings.Compare(team_one, team_two); team_comp != 0 {
		var i int
		var t1, t2 *team_t

		for i = 0; i < h.scoreboardteams; i++ {
			if team_one == h.teams[i].team {
				t1 = &h.teams[i]
				break
			}
		}
		for i = 0; i < h.scoreboardteams; i++ {
			if team_two == h.teams[i].team {
				t2 = &h.teams[i]
				break
			}
		}
		if t1 != nil && t2 != nil && t1.frags != t2.frags {
			return t2.frags - t1.frags
		}
		return team_comp
	} else {
		if frag_comp = p2.Frags - p1.Frags; frag_comp != 0 {
			return frag_comp
		}
		return qtext.CompareFold(p1.Name, p2.Name)
	}
}

func (h *HUD) Sbar_SortTeamsAndFrags(specs bool) {
	var i, j, k int

	real_teamplay := h.client.Game.Teamplay != 0 && (h.client.CountPlayers() > 2)

	if !real_teamplay || scr_scoreboard_teamsort.Float() == 0 {
		h.Sbar_SortFrags(specs)
		return
	}

	h.scoreboardlines = 0
	for i = 0; i < protocol.MaxClients; i++ {
		if h.client.Game.Players[i].Name != "" && (specs || h.client.Game.Players[i].Spectator == 0) {
			h.fragsort[h.scoreboardlines] = i
			h.scoreboardlines++
			if h.client.Game.Players[i].Spectator != 0 {
				h.client.Game.Players[i].Frags = -999
			}
		}
	}

	h.Sbar_SortTeams()

	for i = 0; i < h.scoreboardlines; i++ {
		for j = 0; j < h.scoreboardlines-1-i; j++ {
			if h.Sbar_SortTeamsAndFrags_Compare(h.fragsort[j], h.fragsort[j+1]) > 0 {
				k = h.fragsort[j]
				h.fragsort[j] = h.fragsort[j+1]
				h.fragsort[j+1] = k
			}
		}
	}
}

/********************************* INVENTORY *********************************/

func (h *HUD) Sbar_DrawInventory() {
	var i, flashon int
	var num string
	var time float32
	var headsup, hudswap bool

	headsup = !(client.StatusBar.Float() != 0 || client.ViewSize.Float() < 100)
	hudswap = client.HUDSwap.Float() != 0 // Get that nasty float out :)

	if !headsup {
		h.Sbar_DrawPic(0, -24, h.sb_ibar, 320, 24)
	}

	// weapons
	for i = 0; i < 7; i++ {
		if h.client.Game.Stats[protocol.StatItems]&(protocol.ItemShotgun<<i) != 0 {
			time = h.client.Game.ItemGetTime[i]
			flashon = int((h.client.Game.Time - float64(time)) * 10)
			if flashon < 0 {
				flashon = 0
			}
			if flashon >= 10 {
				if h.client.PreselectedWeapon == i+2 || (h.client.PreselectedWeapon == 0 && h.client.Game.Stats[protocol.StatActiveWeapon] == (protocol.ItemShotgun<<i)) {
					flashon = 1
				} else {
					flashon = 0
				}
			} else {
				flashon = (flashon % 5) + 2
			}

			if headsup {
				if i != 0 || h.renderer.ConHeight > 200 {
					x := int(h.renderer.ConWidth) - 32
					if hudswap {
						x = 0
					}
					if i == 6 {
						h.Sbar_DrawSubPicNormalised(x, -92-(7-i)*16, 24, 16, h.sb_weapons[flashon][i], 0, 0, 0.5, 1)
					} else {
						h.Sbar_DrawPic(x-h.sbar_xofs, -92-(7-i)*16, h.sb_weapons[flashon][i], 24, 16)
					}
				}
			} else {
				w := 24
				if i == 6 {
					w = 48
				}
				h.Sbar_DrawPic(i*24-h.sbar_xofs, -16, h.sb_weapons[flashon][i], w, 16)
			}

			if flashon > 1 {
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

		if headsup {
			x := int(h.renderer.ConWidth) - 42
			if hudswap {
				x = 0
			}
			h.Sbar_DrawSubPicNormalised(x, -24-(4-i)*11, 42, 11, h.sb_ibar, float32(float64(3+(i*48))/320), 0, float32(float64(42.0)/320), float32(float64(11.0)/24))
			x = int(h.renderer.ConWidth) - 35
			if hudswap {
				x = 7
			}
			h.renderer.DrawString(x, int(h.renderer.ConHeight)-SBAR_HEIGHT-24-(4-i)*11, num)
		} else {
			h.Sbar_DrawString((6*i+1)*8-2+4, -24, num)
		}
	}

	flashon = 0
	// items
	for i = 0; i < 6; i++ {
		if h.client.Game.Stats[protocol.StatItems]&(1<<(17+i)) != 0 {
			time = h.client.Game.ItemGetTime[17+i]
			if time != 0 && float64(time) > h.client.Game.Time-2 && flashon != 0 {
				// flash frame
				h.client.StatusBarUpdates = 0
			} else {
				h.Sbar_DrawPic(192+i*16, -16, h.sb_items[i], 16, 16)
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
			if time != 0 && float64(time) > h.client.Game.Time-2 && flashon != 0 {
				// flash frame
				h.client.StatusBarUpdates = 0
			} else {
				h.Sbar_DrawPic(320-32+i*8, -16, h.sb_sigil[i], 8, 16)
			}

			if time != 0 && float64(time) > h.client.Game.Time-2 {
				h.client.StatusBarUpdates = 0
			}
		}
	}
}

/************************************ HUD ************************************/

func (h *HUD) Sbar_DrawFrags_DrawCell(x, y, topcolor, bottomcolor, frags int, brackets bool) {
	var num string

	// draw background
	h.renderer.Fill(h.sbar_xofs+x*8+10, y, 28, 4, Sbar_ColorForMap(topcolor))
	h.renderer.Fill(h.sbar_xofs+x*8+10, y+4, 28, 3, Sbar_ColorForMap(bottomcolor))

	// draw number
	if brackets {
		num = qtext.Scratchf(6, "%c%3d%c", 16, frags, 17)

		h.Sbar_DrawString(x*8+4, -24, num)
		h.Sbar_DrawCharacter(x*8+0, -24, 16)
	} else {
		num = qtext.Scratchf(6, "%3d", frags)

		h.Sbar_DrawString((x+1)*8+4, -24, num)
	}
}

func (h *HUD) Sbar_DrawFrags() {
	var i, k, l, top, bottom, x, y, mynum int
	myteam := -1
	var s *client.Player
	var tm *team_t
	drawn_self, drawn_self_team := false, false

	if scr_drawHFrags.Float() == 0 {
		return
	}

	x = 23
	y = int(h.renderer.ConHeight) - SBAR_HEIGHT - 23

	mynum = h.Sbar_PlayerNum()

	if h.client.Game.Teamplay == 0 || scr_drawHFrags.Float() == 1 {

		h.Sbar_SortFrags(false)
		l = min(h.scoreboardlines, 4)

		for i = 0; i < l; i++ {
			if i+1 == l && !drawn_self && !h.Sbar_IsSpectator(mynum) {
				k = mynum
			} else {
				k = h.fragsort[i]
			}

			s = &h.client.Game.Players[k]

			if s.Name == "" || s.Spectator != 0 {
				continue
			}

			top, bottom = sbarPlayerColors(s)
			top = qtext.Bound(0, top, 13)
			bottom = qtext.Bound(0, bottom, 13)

			h.Sbar_DrawFrags_DrawCell(x, y, top, bottom, s.Frags, k == mynum)

			if k == mynum {
				drawn_self = true
			}

			x += 4
		}
	} else {
		h.Sbar_SortTeams()

		for i = 0; i < h.scoreboardteams; i++ {
			if h.teams[i].myteam {
				myteam = i
				break
			}
		}

		l = min(h.scoreboardteams, 4)
		for i = 0; i < l; i++ {
			if myteam != -1 && i+1 == l && !drawn_self_team {
				k = myteam
			} else {
				k = h.teamsort[i]
			}

			tm = &h.teams[k]
			h.Sbar_DrawFrags_DrawCell(x, y, tm.topcolor, tm.bottomcolor, tm.frags, tm.myteam)

			if k == myteam {
				drawn_self_team = true
			}

			x += 4
		}

		if scr_drawHFrags.Float() != 3 && l <= 2 && !h.Sbar_IsSpectator(mynum) {

			x += 4 * (3 - l)

			s = &h.client.Game.Players[mynum]

			top, bottom = sbarPlayerColors(s)
			top = qtext.Bound(0, top, 13)
			bottom = qtext.Bound(0, bottom, 13)

			h.Sbar_DrawFrags_DrawCell(x, y, top, bottom, s.Frags, true)
		}
	}
}

func (h *HUD) Sbar_DrawFace() {
	var f, anim int

	if (h.client.Game.Stats[protocol.StatItems] & (protocol.ItemInvisibility | protocol.ItemInvulnerability)) == (protocol.ItemInvisibility | protocol.ItemInvulnerability) {
		h.Sbar_DrawPic(112, 0, h.sb_face_invis_invuln, 24, 24)
		return
	}
	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemQuad != 0 {
		h.Sbar_DrawPic(112, 0, h.sb_face_quad, 24, 24)
		return
	}
	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemInvisibility != 0 {
		h.Sbar_DrawPic(112, 0, h.sb_face_invis, 24, 24)
		return
	}
	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		h.Sbar_DrawPic(112, 0, h.sb_face_invuln, 24, 24)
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
	h.Sbar_DrawPic(112, 0, h.sb_faces[f][anim], 24, 24)
}

func (h *HUD) Sbar_DrawNormal() {
	if client.StatusBar.Float() != 0 || client.ViewSize.Float() < 100 {
		h.Sbar_DrawPic(0, 0, h.sb_sbar, 320, 24)
	}

	// armor
	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		h.Sbar_DrawNum(24, 0, 666, 3, 1)
		h.Sbar_DrawPic(0, 0, h.sb_armor_invuln, 24, 24)
	} else {
		h.Sbar_DrawNum(24, 0, h.client.Game.Stats[protocol.StatArmor], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatArmor] <= 25))
		if h.client.Game.Stats[protocol.StatItems]&protocol.ItemArmor3 != 0 {
			h.Sbar_DrawPic(0, 0, h.sb_armor[2], 24, 24)
		} else if h.client.Game.Stats[protocol.StatItems]&protocol.ItemArmor2 != 0 {
			h.Sbar_DrawPic(0, 0, h.sb_armor[1], 24, 24)
		} else if h.client.Game.Stats[protocol.StatItems]&protocol.ItemArmor1 != 0 {
			h.Sbar_DrawPic(0, 0, h.sb_armor[0], 24, 24)
		}
	}

	// face
	h.Sbar_DrawFace()

	// health
	h.Sbar_DrawNum(136, 0, h.client.Game.Stats[protocol.StatHealth], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatHealth] <= 25))

	// ammo icon
	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemShells != 0 {
		h.Sbar_DrawPic(224, 0, h.sb_ammo[0], 24, 24)
	} else if h.client.Game.Stats[protocol.StatItems]&protocol.ItemNails != 0 {
		h.Sbar_DrawPic(224, 0, h.sb_ammo[1], 24, 24)
	} else if h.client.Game.Stats[protocol.StatItems]&protocol.ItemRockets != 0 {
		h.Sbar_DrawPic(224, 0, h.sb_ammo[2], 24, 24)
	} else if h.client.Game.Stats[protocol.StatItems]&protocol.ItemCells != 0 {
		h.Sbar_DrawPic(224, 0, h.sb_ammo[3], 24, 24)
	}

	h.Sbar_DrawNum(248, 0, h.client.Game.Stats[protocol.StatAmmo], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatAmmo] <= 10))
}

var sbar_compact_weapons = [7]string{"sg", "bs", "ng", "sn", "gl", "rl", "lg"}

func (h *HUD) Sbar_DrawCompact() {
	var i, align, old_sbar_xofs int
	var str string

	if client.StatusBar.Float() != 0 || client.ViewSize.Float() < 100 {
		h.Sbar_DrawPic(0, 0, h.sb_sbar, 320, 24)
	}

	old_sbar_xofs = h.sbar_xofs
	if scr_centerSbar.Float() != 0 {
		h.sbar_xofs = int((h.renderer.ConWidth - 306) >> 1)
	} else {
		h.sbar_xofs = 0
	}

	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		h.Sbar_DrawNum(2, 0, 666, 3, 1)
	} else {
		h.Sbar_DrawNum(2, 0, h.client.Game.Stats[protocol.StatArmor], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatArmor] <= 25))
	}

	h.Sbar_DrawNum(86, 0, h.client.Game.Stats[protocol.StatHealth], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatHealth] <= 25))

	h.renderer.BeginText()

	align = qmath.Btoi(scr_compactHudAlign.Float() != 0)
	for i = 0; i < 4; i++ {
		str = qtext.Scratchf(4, "%d", h.client.Game.Stats[protocol.StatShells+i])
		if h.client.Game.Stats[protocol.StatShells+i] < 5 {
			h.Sbar_DrawAltString(align*8*(3-len(str))+174+32*i, 3, str)
		} else {
			h.Sbar_DrawString(align*8*(3-len(str))+174+32*i, 3, str)
		}
	}
	for i = 0; i < 7; i++ {
		if h.client.Game.Stats[protocol.StatItems]&(protocol.ItemShotgun<<i) != 0 {
			if h.client.PreselectedWeapon == i+2 {
				h.Sbar_DrawAltString(166+5*4*i, 14, sbar_compact_weapons[i])
			} else if h.client.PreselectedWeapon == 0 && h.client.Game.Stats[protocol.StatActiveWeapon] == (protocol.ItemShotgun<<i) {
				h.Sbar_DrawAltString(166+5*4*i, 14, sbar_compact_weapons[i])
			} else {
				h.Sbar_DrawString(166+5*4*i, 14, sbar_compact_weapons[i])
			}
		}
	}
	h.sbar_xofs = old_sbar_xofs

	h.renderer.EndText()
}

func (h *HUD) Sbar_DrawCompact_TF() {
	var i, align, old_sbar_xofs int
	var str string

	if client.StatusBar.Float() != 0 || client.ViewSize.Float() < 100 {
		h.Sbar_DrawPic(0, 0, h.sb_sbar, 320, 24)
	}

	old_sbar_xofs = h.sbar_xofs
	if scr_centerSbar.Float() != 0 {
		h.sbar_xofs = int((h.renderer.ConWidth - 222) >> 1)
	} else {
		h.sbar_xofs = 0
	}

	align = qmath.Btoi(scr_compactHudAlign.Float() != 0)
	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		h.Sbar_DrawNum(2, 0, 666, 3, 1)
	} else {
		h.Sbar_DrawNum(2, 0, h.client.Game.Stats[protocol.StatArmor], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatArmor] <= 25))
	}
	h.Sbar_DrawNum(86, 0, h.client.Game.Stats[protocol.StatHealth], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatHealth] <= 25))
	for i = 0; i < 4; i++ {
		str = qtext.Scratchf(4, "%d", h.client.Game.Stats[protocol.StatShells+i])
		y := 3
		if i >= 2 {
			y = 14
		}
		if h.client.Game.Stats[protocol.StatShells+i] < 5 {
			h.Sbar_DrawAltString(align*8*(3-len(str))+166+32*(i%2), y, str)
		} else {
			h.Sbar_DrawString(align*8*(3-len(str))+166+32*(i%2), y, str)
		}
	}
	h.sbar_xofs = old_sbar_xofs
}

func (h *HUD) Sbar_DrawCompact_Bare() {
	var old_sbar_xofs int

	if client.StatusBar.Float() != 0 || client.ViewSize.Float() < 100 {
		h.Sbar_DrawPic(0, 0, h.sb_sbar, 320, 24)
	}

	old_sbar_xofs = h.sbar_xofs
	if scr_centerSbar.Float() != 0 {
		h.sbar_xofs = int((h.renderer.ConWidth - 158) >> 1)
	} else {
		h.sbar_xofs = 0
	}

	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		h.Sbar_DrawNum(2, 0, 666, 3, 1)
	} else {
		h.Sbar_DrawNum(2, 0, h.client.Game.Stats[protocol.StatArmor], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatArmor] <= 25))
	}
	h.Sbar_DrawNum(86, 0, h.client.Game.Stats[protocol.StatHealth], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatHealth] <= 25))
	h.sbar_xofs = old_sbar_xofs
}

/******************************** SCOREBOARD ********************************/

func (h *HUD) Sbar_SoloScoreboard() {
	var str string
	var time float64
	var minutes, seconds, tens, units int

	h.client.StatusBarUpdates = 0 // because time display changes every second

	h.Sbar_DrawPic(0, 0, h.sb_scorebar, 320, 24)

	if h.client.Game.GameType == protocol.GameCoop {
		str = fmt.Sprintf("Monsters:%3d /%3d", h.client.Game.Stats[protocol.StatMonsters], h.client.Game.Stats[protocol.StatTotalMonsters])
		h.Sbar_DrawString(8, 4, str)

		str = fmt.Sprintf("Secrets :%3d /%3d", h.client.Game.Stats[protocol.StatSecrets], h.client.Game.Stats[protocol.StatTotalSecrets])
		h.Sbar_DrawString(8, 12, str)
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
	h.Sbar_DrawString(184, 4, str)

	if h.client.Game.GameType == protocol.GameCoop {
		// draw level name
		l := len(h.client.Game.LevelName)
		if l < 22 && !strings.Contains(h.client.Game.LevelName, "\n") {
			h.Sbar_DrawString(232-l*4, 12, h.client.Game.LevelName)
		}
	}
}

func (h *HUD) SCOREBOARD_LASTROW() int { return int(h.renderer.ConHeight) - 34 }

const (
	RANK_WIDTH_BASICSTATS = 11 * 8
	RANK_WIDTH_TEAMSTATS  = 4 * 8
	RANK_WIDTH_TCHSTATS   = 5 * 8
	RANK_WIDTH_CAPSTATS   = 5 * 8

	RANK_WIDTH_DM   = -8 + 168 + (client.MaxScoreboardName * 8)
	RANK_WIDTH_TEAM = -8 + 208 + (client.MaxScoreboardName * 8)
)

func SCOREBOARD_ALPHA() float64 {
	return 0.5 * float64(qtext.Bound(0, scr_scoreboard_fillalpha.Float(), 1))
}
func SCOREBOARD_HEADINGALPHA() float32 { return qtext.Bound(0, scr_scoreboard_fillalpha.Float(), 1) }

// the scoreboard name buffer is MAX_SCOREBOARDNAME, shortened further by leftover pixels
func sbarScoreboardName(s *client.Player, leftover int) string {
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

func (h *HUD) Sbar_DeathmatchOverlay() {
	var stats_team, stats_touches, stats_caps int
	var playerstats [7]int
	var scoreboardsize, colors_thickness, statswidth, stats_xoffset int
	var i, k, top, bottom, x, y, xofs, total, minutes, p int
	skip := 10
	var rank_width, leftover, startx, tempx, mynum int
	var num, scorerow, team, name string
	var s *client.Player
	var start int
	var topy int
	var midy int

	if h.client.Game.Teamplay != 0 && (h.sb_showteamscores || h.client.Game.Intermission != 0) {
		start = h.Sbar_TeamOverlay()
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

	mynum = h.Sbar_PlayerNum()

	if h.client.Game.Teamplay != 0 {
		rank_width = RANK_WIDTH_TEAM
	} else {
		rank_width = RANK_WIDTH_DM
	}

	statswidth = 0
	stats_team, stats_touches, stats_caps = 0, 0, 0
	if scr_scoreboard_showfrags.Float() != 0 && h.client.StatsActive() {
		if rank_width+statswidth+RANK_WIDTH_BASICSTATS < int(h.renderer.ConWidth)-16 {
			statswidth += RANK_WIDTH_BASICSTATS
			if h.client.Game.Teamplay != 0 {
				if rank_width+statswidth+RANK_WIDTH_TEAMSTATS < int(h.renderer.ConWidth)-16 {
					if (h.client.Game.TeamFortress || h.client.Game.Teamplay != 3) &&
						(!h.client.Game.TeamFortress || (h.client.Game.Teamplay&21) != 21) {
						statswidth += RANK_WIDTH_TEAMSTATS
						stats_team++
					}
				}
				if h.client.FlagStatsParsed() {
					if rank_width+statswidth+RANK_WIDTH_TCHSTATS < int(h.renderer.ConWidth)-16 {
						statswidth += RANK_WIDTH_TCHSTATS
						stats_touches++
					}
					if rank_width+statswidth+RANK_WIDTH_CAPSTATS < int(h.renderer.ConWidth)-16 {
						statswidth += RANK_WIDTH_CAPSTATS
						stats_caps++
					}
				}
			}
		}
	}

	rank_width += statswidth

	leftover = rank_width
	rank_width = qtext.Bound(0, rank_width, int(h.renderer.ConWidth)-16)
	leftover = max(0, leftover-rank_width)
	xofs = (int(h.renderer.ConWidth) - rank_width) >> 1

	if start == 0 {
		if scr_scoreboard_drawtitle.Float() != 0 {
			h.renderer.DrawPicture(h.rankingpic, xofs+(rank_width-168)/2, 0, 168, 24)
			start = 36
		} else {
			start = 12
		}
	}

	y = start

	topy = y - 9

	headingheight := 9
	if scr_scoreboard_titleseperator.Float() != 0 {
		headingheight += 8
	}
	h.renderer.AlphaFill(xofs, y-8, rank_width, headingheight, 1, SCOREBOARD_HEADINGALPHA()) // Draw heading row

	if h.client.Game.Teamplay != 0 {
		h.renderer.DrawString(xofs+1, y-8, " ping pl time frags team name")
	} else {
		h.renderer.DrawString(xofs+1, y-8, " ping pl time frags name")
	}

	if statswidth != 0 {
		temp := ""

		if stats_team != 0 {
			temp += "kills tks dths"
		} else {
			temp += "kills dths"
		}
		if stats_touches != 0 {
			temp += " tchs"
		}
		if stats_caps != 0 {
			temp += " caps"
		}

		if h.client.Game.Teamplay != 0 {
			stats_xoffset = 41 * 8
		} else {
			stats_xoffset = 36 * 8
		}
		h.renderer.DrawString(xofs+1+stats_xoffset, y-8, temp)
	}

	if scr_scoreboard_titleseperator.Float() != 0 {
		if h.client.Game.Teamplay != 0 {
			h.renderer.DrawString(xofs+1, y, " \x1d\x1e\x1e\x1f \x1d\x1f \x1d\x1e\x1e\x1f \x1d\x1e\x1e\x1e\x1f \x1d\x1e\x1e\x1f \x1d\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1f")
		} else {
			h.renderer.DrawString(xofs+1, y, " \x1d\x1e\x1e\x1f \x1d\x1f \x1d\x1e\x1e\x1f \x1d\x1e\x1e\x1e\x1f \x1d\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1f")
		}

		y += 8
	}

	midy = y + 1

	y += 2 // dont go over the black border, move the rest down

	startx = xofs + 8
	x = startx

	tempx = xofs + rank_width - client.MaxScoreboardName*8 - (48 + statswidth) + leftover

	h.Sbar_SortTeamsAndFrags(true) // scores

	scoreboardsize = 0
	for i = 0; i < h.scoreboardlines; i++ {
		k = h.fragsort[i]
		s = &h.client.Game.Players[k]

		if s.Name != "" {
			scoreboardsize++
		}
	}

	if y+(scoreboardsize-1)*skip > h.SCOREBOARD_LASTROW() {
		colors_thickness = 3
		skip = 8
	} else {
		colors_thickness = 4
	}

	for i = 0; i < h.scoreboardlines && y <= h.SCOREBOARD_LASTROW(); i++ {
		k = h.fragsort[i]
		s = &h.client.Game.Players[k]

		if s.Name == "" {
			continue
		}

		// render the main background transparencies behind players row
		top, bottom = sbarPlayerColors(s)

		if h.client.Game.Teamplay == 0 ||
			s.Spectator != 0 ||
			scr_scoreboard_fillcolored.Float() == 0 ||
			(scr_scoreboard_fillcolored.Float() == 2 && scr_scoreboard_teamsort.Float() == 0) {
			h.renderer.AlphaFill(xofs, y, rank_width, skip, 2, float32(SCOREBOARD_ALPHA()))
		} else {
			if k == mynum {
				var alpha float32
				alpha = float32(1.7 * SCOREBOARD_ALPHA())
				alpha = float32(math.Min(float64(alpha), 0.75))
				h.renderer.AlphaFill(xofs, y, rank_width, skip, Sbar_ColorForMap(bottom), alpha)
			} else {
				h.renderer.AlphaFill(xofs, y, rank_width, skip, Sbar_ColorForMap(bottom), float32(SCOREBOARD_ALPHA()))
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

			name = sbarScoreboardName(s, leftover)

			h.renderer.DrawString(x, y, name) // draw name

			y += skip
			x = startx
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
			cx := tempx
			if h.client.Game.Teamplay != 0 {
				cx = tempx - 40
			}
			h.renderer.Fill(cx, y+4-colors_thickness, 40, colors_thickness, Sbar_ColorForMap(top))
			h.renderer.Fill(cx, y+4, 40, 4, Sbar_ColorForMap(bottom))

			// name
			name = sbarScoreboardName(s, leftover)

			bl, br := byte(' '), byte(' ')
			if k == mynum {
				bl, br = 16, 17
			}

			// team
			if h.client.Game.Teamplay != 0 {
				team = qtext.Truncate(s.Team, 5)
				scorerow = qtext.Scratchf(64, " %3d %c%3d%c %-4s %s", minutes, bl, s.Frags, br, team, name)
			} else {
				scorerow = qtext.Scratchf(64, " %3d %c%3d%c %s", minutes, bl, s.Frags, br, name)
			}

			h.renderer.DrawString(x, y, scorerow)

			if statswidth != 0 {
				h.client.BasicStats(k, playerstats[:])
				if stats_touches != 0 || stats_caps != 0 {
					h.client.FlagStats(k, playerstats[4:])
				}

				scorerow = ""

				if stats_team != 0 {
					scorerow = qtext.Scratchf(64, " &c0B4%3d  &cF60%3d &cF00%3d ", playerstats[0], playerstats[2], playerstats[1])
				} else {
					scorerow = qtext.Scratchf(64, " &c0B4%3d  &cF00%3d ", playerstats[0], playerstats[1])
				}

				if stats_touches != 0 {
					scorerow += fmt.Sprintf("  &cFD0%2d ", playerstats[4])
				}
				if stats_caps != 0 {
					scorerow += fmt.Sprintf("  &c24F%2d ", playerstats[6])
				}

				h.renderer.DrawColoredString(x+stats_xoffset-9*8, y, scorerow, 0)
			}

			y += skip
			x = startx
		}
	}

	if scr_scoreboard_borderless.Float() == 0 {
		h.renderer.Fill(xofs, topy, rank_width, 1, 0) // Border - Top
		h.renderer.Fill(xofs, midy, rank_width, 1, 0) // Border - Top (under header)
		h.renderer.Fill(xofs, y-1, rank_width, 1, 0)  // Border - Bottom

		h.renderer.Fill(xofs-1, topy, 1, y-topy, 0)              // Border - Left
		h.renderer.Fill(xofs-1+rank_width+1, topy, 1, y-topy, 0) // Border - Right
	}
}

func (h *HUD) Sbar_TeamOverlay() int {
	var i, k, x, y, xofs, plow, phigh, pavg, rank_width int
	skip := 10
	var num, team string
	var tm *team_t
	var topy int

	if h.client.Game.Teamplay != 0 {
		rank_width = RANK_WIDTH_TEAM
	} else {
		rank_width = RANK_WIDTH_DM
	}
	rank_width = qtext.Bound(0, rank_width, int(h.renderer.ConWidth)-16)

	xofs = (int(h.renderer.ConWidth) - rank_width) >> 1

	if scr_scoreboard_drawtitle.Float() != 0 {
		h.renderer.DrawPicture(h.rankingpic, xofs+(rank_width-168)/2, 0, 168, 24)
		y = 26
	} else {
		y = 2
	}

	topy = y + 1

	h.renderer.AlphaFill(xofs, y+2, rank_width, skip, 1, SCOREBOARD_HEADINGALPHA()) // draw heading row
	y += 2                                                                          // dont go over the black border, move the rest down

	x = int(float64(xofs) + float64(rank_width)*0.1 + 8)

	h.renderer.DrawString(x, y, "low/avg/high team total players")

	y += 10

	h.Sbar_SortTeams() // sort the teams

	for i = 0; i < h.scoreboardteams && y <= h.SCOREBOARD_LASTROW(); i++ {
		k = h.teamsort[i]
		tm = &h.teams[k]

		h.renderer.AlphaFill(xofs, y, rank_width, skip, 2, float32(SCOREBOARD_ALPHA()))

		// draw pings
		plow = tm.plow
		if plow < 0 || plow > 999 {
			plow = 999
		}

		phigh = tm.phigh
		if phigh < 0 || phigh > 999 {
			phigh = 999
		}

		if tm.players != 0 {
			pavg = tm.ptotal / tm.players
		} else {
			pavg = 999
		}
		if pavg < 0 || pavg > 999 {
			pavg = 999
		}

		num = qtext.Scratchf(12, "%3d/%3d/%3d", plow, pavg, phigh)
		h.renderer.DrawString(x, y, num)

		// draw team
		team = qtext.Truncate(tm.team, 5)
		h.renderer.DrawString(x+104, y, team)

		// draw total
		num = qtext.Scratchf(12, "%5d", tm.frags)
		h.renderer.DrawString(x+104+40, y, num)

		// draw players
		num = qtext.Scratchf(12, "%5d", tm.players)
		h.renderer.DrawString(x+104+88, y, num)

		if tm.myteam {
			h.renderer.DrawCharacter(x+104-8, y, 16)
			h.renderer.DrawCharacter(x+104+32, y, 17)
		}

		y += skip
	}

	if scr_scoreboard_borderless.Float() == 0 {
		h.renderer.Fill(xofs, topy, rank_width, 1, 0)    // Border - Top
		h.renderer.Fill(xofs, topy+10, rank_width, 1, 0) // Border - Top (under header)
		h.renderer.Fill(xofs, y-1, rank_width, 1, 0)     // Border - Bottom

		h.renderer.Fill(xofs-1, topy, 1, y-topy, 0)              // Border - Left
		h.renderer.Fill(xofs-1+rank_width+1, topy, 1, y-topy, 0) // Border - Right
	}

	y += 14

	return y
}

func (h *HUD) Sbar_MiniDeathmatchOverlay() {
	var i, k, top, bottom, x, y, mynum, numlines int
	var num, name, team string
	var s *client.Player
	var tm *team_t

	if scr_drawVFrags.Float() == 0 {
		return
	}

	if h.sb_lines == 0 {
		return // not enuff room
	}

	mynum = h.Sbar_PlayerNum()

	x = 324

	// C jumps straight to the team list here
	if !(h.renderer.ConWidth < 640 && h.client.Game.Teamplay != 0 && scr_drawVFrags.Float() == 2) {
		// scores
		h.Sbar_SortFrags(false)

		if h.scoreboardlines == 0 {
			return // no one there?
		}

		// draw the text
		y = int(h.renderer.ConHeight) - h.sb_lines - 1
		numlines = h.sb_lines / 8
		if numlines < 3 {
			return // not enough room
		}

		// find us
		for i = 0; i < h.scoreboardlines; i++ {
			if h.fragsort[i] == mynum {
				break
			}
		}

		if i == h.scoreboardlines { // we're not there, we are probably a spectator, just display top
			i = 0
		} else { // figure out start
			i = i - numlines/2
		}

		i = qtext.Bound(0, i, h.scoreboardlines-numlines)

		for ; i < h.scoreboardlines && y < int(h.renderer.ConHeight)-8+1; i++ {
			k = h.fragsort[i]
			s = &h.client.Game.Players[k]

			if s.Name == "" {
				continue
			}

			top, bottom = sbarPlayerColors(s)

			h.renderer.Fill(x, y+1, 40, 3, Sbar_ColorForMap(top))
			h.renderer.Fill(x, y+4, 40, 4, Sbar_ColorForMap(bottom))

			// draw number
			bl, br := byte(' '), byte(' ')
			if k == mynum {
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

		h.Sbar_SortTeams()
		if h.scoreboardteams == 0 {
			return
		}

		// draw seperator
		x += 208
		for y = int(h.renderer.ConHeight) - h.sb_lines; y < int(h.renderer.ConHeight)-6; y += 2 {
			h.renderer.DrawCharacter(x, y, 14)
		}

		x += 16
	}

	// drawteams:
	h.Sbar_SortTeams()

	y = int(h.renderer.ConHeight) - h.sb_lines
	for i = 0; i < h.scoreboardteams && y < int(h.renderer.ConHeight)-8+1; i++ {
		k = h.teamsort[i]
		tm = &h.teams[k]

		// draw name
		team = qtext.Truncate(tm.team, 4+1)
		h.renderer.DrawString(x, y, team)

		// draw total
		h.renderer.Fill(x+40, y+1, 48, 3, Sbar_ColorForMap(tm.topcolor))
		h.renderer.Fill(x+40, y+4, 48, 4, Sbar_ColorForMap(tm.bottomcolor))
		num = qtext.Scratchf(6+1, "%4d", tm.frags)
		h.renderer.DrawCharacter(x+40+8, y, num[0])
		h.renderer.DrawCharacter(x+40+16, y, num[1])
		h.renderer.DrawCharacter(x+40+24, y, num[2])
		h.renderer.DrawCharacter(x+40+32, y, num[3])

		if tm.myteam {
			h.renderer.DrawCharacter(x+40, y, 16)
			h.renderer.DrawCharacter(x+40+40, y, 17)
		}

		y += 8
	}
}

func (h *HUD) Sbar_IntermissionNumber(x, y, num, digits, color int, rightadjustify bool) {
	var str, ptr string
	var l, frame int

	str = h.Sbar_itoa(num)
	l = len(str)
	ptr = str
	if l > digits {
		ptr = ptr[l-digits:]
	}
	if rightadjustify && l < digits {
		x += (digits - l) * 24
	}

	for i := 0; i < len(ptr); i++ {
		if ptr[i] == '-' {
			frame = STAT_MINUS
		} else {
			frame = int(ptr[i] - '0')
		}
		h.renderer.DrawPicture(h.sb_nums[color][frame], x, y, 24, 24)
		x += 24
	}
}

func (h *HUD) Sbar_IntermissionOverlay() {
	var time float32
	var dig, num, xofs int

	if h.client.Game.GameType == protocol.GameDeathmatch {
		h.Sbar_DeathmatchOverlay()

		return
	}

	xofs = int((h.renderer.ConWidth - 320) >> 1)

	if h.completepic == nil {
		h.completepic = h.renderer.LoadPicture("gfx/complete.lmp", render.DummyFallback)
	}

	h.renderer.DrawPicture(h.completepic, xofs+64, 24, 192, 24)

	if h.interpic == nil {
		h.interpic = h.renderer.LoadPicture("gfx/inter.lmp", render.DummyFallback)
	}

	h.renderer.DrawPicture(h.interpic, xofs, 56, 160, 144)

	if h.client.Game.ServerTimeWorks {
		time = float32(h.client.Game.SoloCompletedTime) // we know the exact time
	} else {
		time = float32(h.client.Game.CompletedTime) - h.client.Game.Players[h.client.Game.PlayerNum].EnterTime // use an estimate
	}

	// time
	dig = int(time / 60)
	dig = max(dig, 0)
	h.Sbar_IntermissionNumber(xofs+152, 64, dig, 3, 0, true)
	// both times come from the server, and it can send an enter time past
	// the end of the level
	num = max(int(time-float32(dig*60)), 0)
	h.renderer.DrawPicture(h.sb_colon, xofs+224, 64, 24, 24)
	h.renderer.DrawPicture(h.sb_nums[0][num/10], xofs+248, 64, 24, 24)
	h.renderer.DrawPicture(h.sb_nums[0][num%10], xofs+272, 64, 24, 24)

	// secrets
	h.Sbar_IntermissionNumber(xofs+152, 104, h.client.Game.Stats[protocol.StatSecrets], 3, 0, true)
	h.renderer.DrawPicture(h.sb_slash, xofs+224, 104, 24, 24)
	h.Sbar_IntermissionNumber(xofs+248, 104, h.client.Game.Stats[protocol.StatTotalSecrets], 3, 0, false)

	// monsters
	h.Sbar_IntermissionNumber(xofs+152, 144, h.client.Game.Stats[protocol.StatMonsters], 3, 0, true)
	h.renderer.DrawPicture(h.sb_slash, xofs+224, 144, 24, 24)
	h.Sbar_IntermissionNumber(xofs+248, 144, h.client.Game.Stats[protocol.StatTotalMonsters], 3, 0, false)
}

func (h *HUD) Sbar_FinaleOverlay() {
	if h.finalepic == nil {
		h.finalepic = h.renderer.LoadPicture("gfx/finale.lmp", render.DummyFallback)
	}

	h.renderer.DrawPicture(h.finalepic, int((h.renderer.ConWidth-288)/2), 16, 288, 24)
}

/********************************* INTERFACE *********************************/

// the main area, drawn the same way for players and for tracked spectators
func (h *HUD) sbarDrawMainArea() {
	if h.sb_showscores || h.sb_showteamscores || h.client.Game.Stats[protocol.StatHealth] <= 0 {
		h.Sbar_SoloScoreboard()
	} else if scr_compactHud.Float() == 3 {
		h.Sbar_DrawCompact_Bare()
	} else if scr_compactHud.Float() == 2 {
		h.Sbar_DrawCompact_TF()
	} else if scr_compactHud.Float() == 1 {
		h.Sbar_DrawCompact()
	} else {
		h.Sbar_DrawNormal()
	}
}

func (h *HUD) Sbar_Draw() {
	var headsup bool
	var st string

	headsup = !(client.StatusBar.Float() != 0 || client.ViewSize.Float() < 100)
	if h.client.StatusBarUpdates >= h.renderer.NumPages && !headsup {
		return
	}

	h.client.StatusBarUpdates++

	if scr_centerSbar.Float() != 0 {
		h.sbar_xofs = int((h.renderer.ConWidth - 320) >> 1)
	} else {
		h.sbar_xofs = 0
	}

	// top line
	if h.sb_lines > 24 {
		if h.client.Game.Spectator == 0 || h.client.AutoCam == client.CamTrack {
			h.Sbar_DrawInventory()
		}

		if h.client.Game.GameType == protocol.GameDeathmatch && (!headsup || h.renderer.ConWidth < 512) {
			h.Sbar_DrawFrags()
		}
	}

	// main area
	if h.sb_lines > 0 {
		if h.client.Game.Spectator != 0 {
			if h.client.AutoCam != client.CamTrack {
				h.Sbar_DrawPic(0, 0, h.sb_scorebar, 320, 24)
				h.Sbar_DrawString(160-7*8, 4, "SPECTATOR MODE")
				h.Sbar_DrawString(160-14*8+4, 12, "Press [ATTACK] for AutoCamera")
			} else {
				h.sbarDrawMainArea()

				st = fmt.Sprintf("Tracking %-.13s", h.client.Game.Players[h.client.SpecTrack].Name)
				if !h.client.Session.DemoPlayback {
					st = qtext.Append(st, ", [JUMP] for next", 64)
				}

				h.Sbar_DrawString(0, -8, st)
			}
		} else {
			h.sbarDrawMainArea()
		}
	}

	// main screen deathmatch rankings
	// if we're dead show team scores in team games
	if (h.client.Game.Stats[protocol.StatHealth] <= 0 && h.client.Game.Spectator == 0) || h.sb_showscores || h.sb_showteamscores {
		h.Sbar_DeathmatchOverlay()
	}

	if h.sb_showscores || h.sb_showteamscores || h.client.Game.Stats[protocol.StatHealth] <= 0 {
		h.client.StatusBarUpdates = 0
	}

	// clear unused areas in GL
	if h.renderer.ConWidth > 320 && !headsup {
		if scr_centerSbar.Float() != 0 { // left
			h.renderer.TileClear(0, int(h.renderer.ConHeight)-h.sb_lines, h.sbar_xofs, h.sb_lines)
		}

		h.renderer.TileClear(320+h.sbar_xofs, int(h.renderer.ConHeight)-h.sb_lines, int(h.renderer.ConWidth)-(320+h.sbar_xofs), h.sb_lines) // right
	}
	if !headsup && h.client.Game.Spectator != 0 && h.client.AutoCam != client.CamTrack && h.sb_lines > SBAR_HEIGHT {
		h.renderer.TileClear(h.sbar_xofs, int(h.renderer.ConHeight)-h.sb_lines, 320, h.sb_lines-SBAR_HEIGHT)
	}

	if h.renderer.ConWidth >= 512 && h.sb_lines > 0 && h.client.Game.GameType == protocol.GameDeathmatch && scr_centerSbar.Float() == 0 {
		h.Sbar_MiniDeathmatchOverlay()
	}
}
