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

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
)

var sb_inited int

var sb_updates int // if >= vid.numpages, no update needed

const STAT_MINUS = 10 // num frame for '-' stats digit
var sb_nums [2][11]*render.Picture
var sb_colon, sb_slash *render.Picture
var sb_ibar *render.Picture
var sb_sbar *render.Picture
var sb_scorebar *render.Picture

var sb_weapons [7][8]*render.Picture // 0 is active, 1 is owned, 2-5 are flashes
var sb_ammo [4]*render.Picture
var sb_sigil [4]*render.Picture
var sb_armor [3]*render.Picture
var sb_armor_invuln *render.Picture
var sb_items [32]*render.Picture

var sb_faces [5][2]*render.Picture // 0 is dead, 1-4 are alive
// 0 is static, 1 is temporary animation
var sb_face_invis *render.Picture
var sb_face_quad *render.Picture
var sb_face_invuln *render.Picture
var sb_face_invis_invuln *render.Picture

var rankingpic *render.Picture

var completepic *render.Picture
var interpic *render.Picture
var finalepic *render.Picture

var sb_showscores bool
var sb_showteamscores bool

var sb_lines int // scan lines to draw

var sbar_xofs int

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
func Sbar_ShowTeamScores() {
	if sb_showteamscores {
		return
	}

	sb_showteamscores = true
	sb_updates = 0
}

// Tab key up
func Sbar_DontShowTeamScores() {
	sb_showteamscores = false
	sb_updates = 0
}

// Tab key down
func Sbar_ShowScores() {
	if sb_showscores {
		return
	}

	sb_showscores = true
	sb_updates = 0
}

// Tab key up
func Sbar_DontShowScores() {
	sb_showscores = false
	sb_updates = 0
}

func Sbar_Changed() {
	sb_updates = 0 // update next frame
}

/************************************ INIT ************************************/

func Sbar_CvarInit() {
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

	cmd.AddCommand("+showscores", Sbar_ShowScores)
	cmd.AddCommand("-showscores", Sbar_DontShowScores)

	cmd.AddCommand("+showteamscores", Sbar_ShowTeamScores)
	cmd.AddCommand("-showteamscores", Sbar_DontShowTeamScores)
}

func Sbar_Init() {
	var i int

	for i = 0; i < 10; i++ {
		sb_nums[0][i] = renderer.Draw_LoadPicture(fmt.Sprintf("wad:num_%d", i), render.DRAW_LOADPICTURE_DUMMYFALLBACK)
		sb_nums[1][i] = renderer.Draw_LoadPicture(fmt.Sprintf("wad:anum_%d", i), render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	}

	sb_nums[0][10] = renderer.Draw_LoadPicture("wad:num_minus", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_nums[1][10] = renderer.Draw_LoadPicture("wad:anum_minus", render.DRAW_LOADPICTURE_DUMMYFALLBACK)

	sb_colon = renderer.Draw_LoadPicture("wad:num_colon", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_slash = renderer.Draw_LoadPicture("wad:num_slash", render.DRAW_LOADPICTURE_DUMMYFALLBACK)

	sb_weapons[0][0] = renderer.Draw_LoadPicture("wad:inv_shotgun", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_weapons[0][1] = renderer.Draw_LoadPicture("wad:inv_sshotgun", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_weapons[0][2] = renderer.Draw_LoadPicture("wad:inv_nailgun", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_weapons[0][3] = renderer.Draw_LoadPicture("wad:inv_snailgun", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_weapons[0][4] = renderer.Draw_LoadPicture("wad:inv_rlaunch", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_weapons[0][5] = renderer.Draw_LoadPicture("wad:inv_srlaunch", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_weapons[0][6] = renderer.Draw_LoadPicture("wad:inv_lightng", render.DRAW_LOADPICTURE_DUMMYFALLBACK)

	sb_weapons[1][0] = renderer.Draw_LoadPicture("wad:inv2_shotgun", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_weapons[1][1] = renderer.Draw_LoadPicture("wad:inv2_sshotgun", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_weapons[1][2] = renderer.Draw_LoadPicture("wad:inv2_nailgun", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_weapons[1][3] = renderer.Draw_LoadPicture("wad:inv2_snailgun", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_weapons[1][4] = renderer.Draw_LoadPicture("wad:inv2_rlaunch", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_weapons[1][5] = renderer.Draw_LoadPicture("wad:inv2_srlaunch", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_weapons[1][6] = renderer.Draw_LoadPicture("wad:inv2_lightng", render.DRAW_LOADPICTURE_DUMMYFALLBACK)

	for i = 0; i < 5; i++ {
		sb_weapons[2+i][0] = renderer.Draw_LoadPicture(fmt.Sprintf("wad:inva%d_shotgun", i+1), render.DRAW_LOADPICTURE_DUMMYFALLBACK)
		sb_weapons[2+i][1] = renderer.Draw_LoadPicture(fmt.Sprintf("wad:inva%d_sshotgun", i+1), render.DRAW_LOADPICTURE_DUMMYFALLBACK)
		sb_weapons[2+i][2] = renderer.Draw_LoadPicture(fmt.Sprintf("wad:inva%d_nailgun", i+1), render.DRAW_LOADPICTURE_DUMMYFALLBACK)
		sb_weapons[2+i][3] = renderer.Draw_LoadPicture(fmt.Sprintf("wad:inva%d_snailgun", i+1), render.DRAW_LOADPICTURE_DUMMYFALLBACK)
		sb_weapons[2+i][4] = renderer.Draw_LoadPicture(fmt.Sprintf("wad:inva%d_rlaunch", i+1), render.DRAW_LOADPICTURE_DUMMYFALLBACK)
		sb_weapons[2+i][5] = renderer.Draw_LoadPicture(fmt.Sprintf("wad:inva%d_srlaunch", i+1), render.DRAW_LOADPICTURE_DUMMYFALLBACK)
		sb_weapons[2+i][6] = renderer.Draw_LoadPicture(fmt.Sprintf("wad:inva%d_lightng", i+1), render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	}

	sb_ammo[0] = renderer.Draw_LoadPicture("wad:sb_shells", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_ammo[1] = renderer.Draw_LoadPicture("wad:sb_nails", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_ammo[2] = renderer.Draw_LoadPicture("wad:sb_rocket", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_ammo[3] = renderer.Draw_LoadPicture("wad:sb_cells", render.DRAW_LOADPICTURE_DUMMYFALLBACK)

	sb_armor[0] = renderer.Draw_LoadPicture("wad:sb_armor1", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_armor[1] = renderer.Draw_LoadPicture("wad:sb_armor2", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_armor[2] = renderer.Draw_LoadPicture("wad:sb_armor3", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_armor_invuln = renderer.Draw_LoadPicture("wad:disc", render.DRAW_LOADPICTURE_DUMMYFALLBACK)

	sb_items[0] = renderer.Draw_LoadPicture("wad:sb_key1", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_items[1] = renderer.Draw_LoadPicture("wad:sb_key2", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_items[2] = renderer.Draw_LoadPicture("wad:sb_invis", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_items[3] = renderer.Draw_LoadPicture("wad:sb_invuln", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_items[4] = renderer.Draw_LoadPicture("wad:sb_suit", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_items[5] = renderer.Draw_LoadPicture("wad:sb_quad", render.DRAW_LOADPICTURE_DUMMYFALLBACK)

	sb_sigil[0] = renderer.Draw_LoadPicture("wad:sb_sigil1", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_sigil[1] = renderer.Draw_LoadPicture("wad:sb_sigil2", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_sigil[2] = renderer.Draw_LoadPicture("wad:sb_sigil3", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_sigil[3] = renderer.Draw_LoadPicture("wad:sb_sigil4", render.DRAW_LOADPICTURE_DUMMYFALLBACK)

	sb_faces[4][0] = renderer.Draw_LoadPicture("wad:face1", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_faces[4][1] = renderer.Draw_LoadPicture("wad:face_p1", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_faces[3][0] = renderer.Draw_LoadPicture("wad:face2", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_faces[3][1] = renderer.Draw_LoadPicture("wad:face_p2", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_faces[2][0] = renderer.Draw_LoadPicture("wad:face3", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_faces[2][1] = renderer.Draw_LoadPicture("wad:face_p3", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_faces[1][0] = renderer.Draw_LoadPicture("wad:face4", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_faces[1][1] = renderer.Draw_LoadPicture("wad:face_p4", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_faces[0][0] = renderer.Draw_LoadPicture("wad:face5", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_faces[0][1] = renderer.Draw_LoadPicture("wad:face_p5", render.DRAW_LOADPICTURE_DUMMYFALLBACK)

	sb_face_invis = renderer.Draw_LoadPicture("wad:face_invis", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_face_invuln = renderer.Draw_LoadPicture("wad:face_invul2", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_face_invis_invuln = renderer.Draw_LoadPicture("wad:face_inv2", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_face_quad = renderer.Draw_LoadPicture("wad:face_quad", render.DRAW_LOADPICTURE_DUMMYFALLBACK)

	sb_sbar = renderer.Draw_LoadPicture("wad:sbar", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_ibar = renderer.Draw_LoadPicture("wad:ibar", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	sb_scorebar = renderer.Draw_LoadPicture("wad:scorebar", render.DRAW_LOADPICTURE_DUMMYFALLBACK)

	rankingpic = renderer.Draw_LoadPicture("gfx/ranking.lmp", render.DRAW_LOADPICTURE_DUMMYFALLBACK)

	sb_inited = 1
}

func Sbar_Shutdown() {
	var i, j int

	if sb_inited == 0 {
		return
	}

	sb_inited = 0

	if finalepic != nil {
		renderer.Draw_FreePicture(finalepic)
		finalepic = nil
	}

	if completepic != nil {
		renderer.Draw_FreePicture(completepic)
		completepic = nil
	}

	if interpic != nil {
		renderer.Draw_FreePicture(interpic)
		interpic = nil
	}

	renderer.Draw_FreePicture(rankingpic)

	for i = 0; i < 11; i++ {
		renderer.Draw_FreePicture(sb_nums[0][i])
		renderer.Draw_FreePicture(sb_nums[1][i])
	}

	renderer.Draw_FreePicture(sb_colon)
	renderer.Draw_FreePicture(sb_slash)

	for i = 0; i < 7; i++ {
		for j = 0; j < 7; j++ {
			renderer.Draw_FreePicture(sb_weapons[i][j])
		}
	}

	for i = 0; i < 4; i++ {
		renderer.Draw_FreePicture(sb_ammo[i])
	}

	renderer.Draw_FreePicture(sb_armor_invuln)

	for i = 0; i < 3; i++ {
		renderer.Draw_FreePicture(sb_armor[i])
	}
	for i = 0; i < 6; i++ {
		renderer.Draw_FreePicture(sb_items[i])
	}

	for i = 0; i < 4; i++ {
		renderer.Draw_FreePicture(sb_sigil[i])
	}

	for i = 0; i < 5; i++ {
		renderer.Draw_FreePicture(sb_faces[i][0])
		renderer.Draw_FreePicture(sb_faces[i][1])
	}

	renderer.Draw_FreePicture(sb_face_invis)
	renderer.Draw_FreePicture(sb_face_invuln)
	renderer.Draw_FreePicture(sb_face_invis_invuln)
	renderer.Draw_FreePicture(sb_face_quad)

	renderer.Draw_FreePicture(sb_sbar)
	renderer.Draw_FreePicture(sb_ibar)
	renderer.Draw_FreePicture(sb_scorebar)
}

/****************************** SUPPORT ROUTINES ******************************/

// drawing routines are relative to the status bar location

func Sbar_DrawPic(x, y int, pic *render.Picture, width, height int) {
	renderer.Draw_DrawPicture(pic, x+sbar_xofs, y+(int(renderer.Vid.Conheight)-SBAR_HEIGHT), uint(width), uint(height))
}

// JACK: Draws a portion of the picture in the status bar.
func Sbar_DrawSubPicNormalised(x, y, width, height int, pic *render.Picture, srcx, srcy, srcwidth, srcheight float32) {
	renderer.Draw_DrawSubPicture(pic, srcx, srcy, srcwidth, srcheight, x, y+(int(renderer.Vid.Conheight)-SBAR_HEIGHT), uint(width), uint(height))
}

func Sbar_DrawTransPic(x, y int, pic *render.Picture, width, height int) {
	renderer.Draw_DrawPicture(pic, x+sbar_xofs, y+(int(renderer.Vid.Conheight)-SBAR_HEIGHT), uint(width), uint(height))
}

// Draws one solid graphics character
func Sbar_DrawCharacter(x, y, num int) {
	renderer.Draw_Character(x+4+sbar_xofs, y+int(renderer.Vid.Conheight)-SBAR_HEIGHT, byte(num))
}

func Sbar_DrawString(x, y int, str string) {
	renderer.Draw_String(x+sbar_xofs, y+int(renderer.Vid.Conheight)-SBAR_HEIGHT, str)
}

func Sbar_DrawAltString(x, y int, str string) {
	renderer.Draw_Alt_String(x+sbar_xofs, y+int(renderer.Vid.Conheight)-SBAR_HEIGHT, str)
}

// static buffer, the result lives until the next call
var sbar_itoa_str [12]byte

func Sbar_itoa(num int) string {
	str := sbar_itoa_str[:0]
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

func Sbar_DrawNum(x, y, num, digits, color int) {
	var str, ptr string
	var l, frame int

	str = Sbar_itoa(num)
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

		Sbar_DrawTransPic(x, y, sb_nums[color][frame], 24, 24)
		x += 24
	}
}

func Sbar_ColorForMap(m int) int {
	m = qtext.Bound(0, m, 13)

	return 16*m + 8
}

// scr_scoreboard_forcecolors picks between the forced and the real colours
func sbarPlayerColors(s *player_info_t) (top, bottom int) {
	if scr_scoreboard_forcecolors.Float() != 0 {
		return int(s.Topcolor), int(s.Bottomcolor)
	}
	return int(s.real_topcolor), int(s.real_bottomcolor)
}

/********************************* FRAG SORT *********************************/

var fragsort [protocol.MaxClients]int
var scoreboardlines int

const SCR_TEAM_T_MAXTEAMSIZE = 16 + 1

type team_t struct {
	team                  string // SCR_TEAM_T_MAXTEAMSIZE
	frags                 int
	players               int
	plow, phigh, ptotal   int
	topcolor, bottomcolor int
	myteam                bool
}

var teams [protocol.MaxClients]team_t

var teamsort [protocol.MaxClients]int
var scoreboardteams int

func Sbar_PlayerNum() int {
	mynum := -1

	if cl.spectator != 0 {
		mynum = Cam_TrackNum()
	}
	if cl.spectator == 0 || mynum == -1 {
		mynum = cl.playernum
	}

	return mynum
}

func Sbar_IsSpectator(mynum int) bool {
	if mynum == cl.playernum {
		return cl.spectator != 0
	}
	return cl.players[mynum].spectator != 0
}

var sbar_sortfrags_lastframecount = 0

func Sbar_SortFrags(spec bool) {
	var i, j, k int

	if !spec && sbar_sortfrags_lastframecount != 0 && sbar_sortfrags_lastframecount == cls.framecount {
		return
	}

	if spec {
		sbar_sortfrags_lastframecount = 0
	} else {
		sbar_sortfrags_lastframecount = cls.framecount
	}

	// sort by frags
	scoreboardlines = 0
	for i = 0; i < protocol.MaxClients; i++ {
		if cl.players[i].name != "" && (spec || cl.players[i].spectator == 0) {
			fragsort[scoreboardlines] = i
			scoreboardlines++
			if cl.players[i].spectator != 0 {
				cl.players[i].frags = -999
			}
		}
	}

	for i = 0; i < scoreboardlines; i++ {
		for j = 0; j < scoreboardlines-1-i; j++ {
			if cl.players[fragsort[j]].frags < cl.players[fragsort[j+1]].frags {
				k = fragsort[j]
				fragsort[j] = fragsort[j+1]
				fragsort[j+1] = k
			}
		}
	}
}

var sbar_sortteams_lastframecount = 0

func Sbar_SortTeams() {
	var i, j, k, mynum int
	var playertoteam [protocol.MaxClients]int
	var s *player_info_t
	var t string

	if cl.teamplay == 0 {
		return
	}

	if sbar_sortteams_lastframecount != 0 && sbar_sortteams_lastframecount == cls.framecount {
		return
	}
	sbar_sortteams_lastframecount = cls.framecount

	scoreboardteams = 0

	for i = 0; i < protocol.MaxClients; i++ {
		playertoteam[i] = -1
	}

	// sort the teams
	teams = [protocol.MaxClients]team_t{}
	for i = 0; i < protocol.MaxClients; i++ {
		teams[i].plow = 999
	}

	mynum = Sbar_PlayerNum()

	for i = 0; i < protocol.MaxClients; i++ {
		s = &cl.players[i]
		if s.name == "" || s.spectator != 0 {
			continue
		}

		// find his team in the list
		t = qtext.Truncate(s.team, SCR_TEAM_T_MAXTEAMSIZE)
		if t == "" {
			continue // not on team
		}

		for j = 0; j < scoreboardteams; j++ {
			if teams[j].team == t {
				playertoteam[i] = j

				teams[j].frags += s.frags
				teams[j].players++
				if !cl.teamfortress && i == mynum {
					teams[j].topcolor, teams[j].bottomcolor = sbarPlayerColors(s)
				}
				break
			}
		}
		if j == scoreboardteams { // must add him
			j = scoreboardteams
			scoreboardteams++
			playertoteam[i] = j

			teams[j].frags = s.frags
			teams[j].players = 1
			if cl.teamfortress {
				teams[j].topcolor = Utils_TF_TeamToColor(t)
				teams[j].bottomcolor = teams[j].topcolor
			} else {
				teams[j].topcolor, teams[j].bottomcolor = sbarPlayerColors(s)
			}
			teams[j].team = qtext.Truncate(t, SCR_TEAM_T_MAXTEAMSIZE)

			// strncmp over sizeof(t) - 1 characters
			if !Sbar_IsSpectator(mynum) && qtext.Truncate(cl.players[mynum].team, SCR_TEAM_T_MAXTEAMSIZE) == t {
				teams[j].myteam = true
			} else {
				teams[j].myteam = false
			}
		}
		teams[j].plow = min(s.ping, teams[j].plow)
		teams[j].phigh = max(s.ping, teams[j].phigh)
		teams[j].ptotal += s.ping
	}

	// prepare for sort
	for i = 0; i < scoreboardteams; i++ {
		teamsort[i] = i
	}

	// good 'ol bubble sort
	for i = 0; i < scoreboardteams-1; i++ {
		for j = i + 1; j < scoreboardteams; j++ {
			if teams[teamsort[i]].frags < teams[teamsort[j]].frags {
				k = teamsort[i]
				teamsort[i] = teamsort[j]
				teamsort[j] = k
			}
		}
	}

	if cl.teamfortress {
		for i = 0; i < scoreboardteams; i++ {
			frags := float32(teams[i].frags) / float32(teams[i].players)

			if frags != float32(int(frags)) {
				return
			}

			for j = 0; j < protocol.MaxClients; j++ {
				s = &cl.players[j]
				if s.name == "" || s.spectator != 0 || playertoteam[j] != i {
					continue
				}

				if float32(s.frags) != frags {
					return
				}
			}
		}

		for i = 0; i < scoreboardteams; i++ {
			teams[i].frags /= teams[i].players
		}
	}
}

func Sbar_SortTeamsAndFrags_Compare(a, b int) int {
	var team_comp, frag_comp int
	var team_one, team_two string
	var p1, p2 *player_info_t

	p1 = &cl.players[a]
	p2 = &cl.players[b]

	if p1.spectator != 0 {
		if p2.spectator != 0 {
			return qtext.CompareFold(p1.name, p2.name)
		}
		return 1
	} else if p2.spectator != 0 {
		return -1
	}

	if cl.teamfortress {
		team_one = Utils_TF_ColorToTeam(int(p1.real_bottomcolor))
		team_two = Utils_TF_ColorToTeam(int(p2.real_bottomcolor))
	} else {
		team_one = p1.team
		team_two = p2.team
	}

	if team_comp = strings.Compare(team_one, team_two); team_comp != 0 {
		var i int
		var t1, t2 *team_t

		for i = 0; i < scoreboardteams; i++ {
			if team_one == teams[i].team {
				t1 = &teams[i]
				break
			}
		}
		for i = 0; i < scoreboardteams; i++ {
			if team_two == teams[i].team {
				t2 = &teams[i]
				break
			}
		}
		if t1 != nil && t2 != nil && t1.frags != t2.frags {
			return t2.frags - t1.frags
		}
		return team_comp
	} else {
		if frag_comp = p2.frags - p1.frags; frag_comp != 0 {
			return frag_comp
		}
		return qtext.CompareFold(p1.name, p2.name)
	}
}

func Sbar_SortTeamsAndFrags(specs bool) {
	var i, j, k int

	real_teamplay := cl.teamplay != 0 && (TP_CountPlayers() > 2)

	if !real_teamplay || scr_scoreboard_teamsort.Float() == 0 {
		Sbar_SortFrags(specs)
		return
	}

	scoreboardlines = 0
	for i = 0; i < protocol.MaxClients; i++ {
		if cl.players[i].name != "" && (specs || cl.players[i].spectator == 0) {
			fragsort[scoreboardlines] = i
			scoreboardlines++
			if cl.players[i].spectator != 0 {
				cl.players[i].frags = -999
			}
		}
	}

	Sbar_SortTeams()

	for i = 0; i < scoreboardlines; i++ {
		for j = 0; j < scoreboardlines-1-i; j++ {
			if Sbar_SortTeamsAndFrags_Compare(fragsort[j], fragsort[j+1]) > 0 {
				k = fragsort[j]
				fragsort[j] = fragsort[j+1]
				fragsort[j+1] = k
			}
		}
	}
}

/********************************* INVENTORY *********************************/

func Sbar_DrawInventory() {
	var i, flashon int
	var num string
	var time float32
	var headsup, hudswap bool

	headsup = !(cl_sbar.Float() != 0 || scr_viewsize.Float() < 100)
	hudswap = cl_hudswap.Float() != 0 // Get that nasty float out :)

	if !headsup {
		Sbar_DrawPic(0, -24, sb_ibar, 320, 24)
	}

	// weapons
	for i = 0; i < 7; i++ {
		if cl.stats[protocol.StatItems]&(protocol.ItemShotgun<<i) != 0 {
			time = cl.item_gettime[i]
			flashon = int((cl.time - float64(time)) * 10)
			if flashon < 0 {
				flashon = 0
			}
			if flashon >= 10 {
				if cl_preselectedweapon == i+2 || (cl_preselectedweapon == 0 && cl.stats[protocol.StatActiveWeapon] == (protocol.ItemShotgun<<i)) {
					flashon = 1
				} else {
					flashon = 0
				}
			} else {
				flashon = (flashon % 5) + 2
			}

			if headsup {
				if i != 0 || renderer.Vid.Conheight > 200 {
					x := int(renderer.Vid.Conwidth) - 32
					if hudswap {
						x = 0
					}
					if i == 6 {
						Sbar_DrawSubPicNormalised(x, -92-(7-i)*16, 24, 16, sb_weapons[flashon][i], 0, 0, 0.5, 1)
					} else {
						Sbar_DrawPic(x-sbar_xofs, -92-(7-i)*16, sb_weapons[flashon][i], 24, 16)
					}
				}
			} else {
				w := 24
				if i == 6 {
					w = 48
				}
				Sbar_DrawPic(i*24-sbar_xofs, -16, sb_weapons[flashon][i], w, 16)
			}

			if flashon > 1 {
				sb_updates = 0 // force update to remove flash
			}
		}
	}

	// ammo counts
	for i = 0; i < 4; i++ {
		b := qtext.Scratchfb(6, "%3d", cl.stats[protocol.StatShells+i])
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
			x := int(renderer.Vid.Conwidth) - 42
			if hudswap {
				x = 0
			}
			Sbar_DrawSubPicNormalised(x, -24-(4-i)*11, 42, 11, sb_ibar, float32(float64(3+(i*48))/320), 0, float32(float64(42.0)/320), float32(float64(11.0)/24))
			x = int(renderer.Vid.Conwidth) - 35
			if hudswap {
				x = 7
			}
			renderer.Draw_String(x, int(renderer.Vid.Conheight)-SBAR_HEIGHT-24-(4-i)*11, num)
		} else {
			Sbar_DrawString((6*i+1)*8-2+4, -24, num)
		}
	}

	flashon = 0
	// items
	for i = 0; i < 6; i++ {
		if cl.stats[protocol.StatItems]&(1<<(17+i)) != 0 {
			time = cl.item_gettime[17+i]
			if time != 0 && float64(time) > cl.time-2 && flashon != 0 {
				// flash frame
				sb_updates = 0
			} else {
				Sbar_DrawPic(192+i*16, -16, sb_items[i], 16, 16)
			}

			if time != 0 && float64(time) > cl.time-2 {
				sb_updates = 0
			}
		}
	}

	// sigils
	for i = 0; i < 4; i++ {
		if cl.stats[protocol.StatItems]&(1<<(28+i)) != 0 {
			time = cl.item_gettime[28+i]
			if time != 0 && float64(time) > cl.time-2 && flashon != 0 {
				// flash frame
				sb_updates = 0
			} else {
				Sbar_DrawPic(320-32+i*8, -16, sb_sigil[i], 8, 16)
			}

			if time != 0 && float64(time) > cl.time-2 {
				sb_updates = 0
			}
		}
	}
}

/************************************ HUD ************************************/

func Sbar_DrawFrags_DrawCell(x, y, topcolor, bottomcolor, frags int, brackets bool) {
	var num string

	// draw background
	renderer.Draw_Fill(sbar_xofs+x*8+10, y, 28, 4, Sbar_ColorForMap(topcolor))
	renderer.Draw_Fill(sbar_xofs+x*8+10, y+4, 28, 3, Sbar_ColorForMap(bottomcolor))

	// draw number
	if brackets {
		num = qtext.Scratchf(6, "%c%3d%c", 16, frags, 17)

		Sbar_DrawString(x*8+4, -24, num)
		Sbar_DrawCharacter(x*8+0, -24, 16)
	} else {
		num = qtext.Scratchf(6, "%3d", frags)

		Sbar_DrawString((x+1)*8+4, -24, num)
	}
}

func Sbar_DrawFrags() {
	var i, k, l, top, bottom, x, y, mynum int
	myteam := -1
	var s *player_info_t
	var tm *team_t
	drawn_self, drawn_self_team := false, false

	if scr_drawHFrags.Float() == 0 {
		return
	}

	x = 23
	y = int(renderer.Vid.Conheight) - SBAR_HEIGHT - 23

	mynum = Sbar_PlayerNum()

	if cl.teamplay == 0 || scr_drawHFrags.Float() == 1 {

		Sbar_SortFrags(false)
		l = min(scoreboardlines, 4)

		for i = 0; i < l; i++ {
			if i+1 == l && !drawn_self && !Sbar_IsSpectator(mynum) {
				k = mynum
			} else {
				k = fragsort[i]
			}

			s = &cl.players[k]

			if s.name == "" || s.spectator != 0 {
				continue
			}

			top, bottom = sbarPlayerColors(s)
			top = qtext.Bound(0, top, 13)
			bottom = qtext.Bound(0, bottom, 13)

			Sbar_DrawFrags_DrawCell(x, y, top, bottom, s.frags, k == mynum)

			if k == mynum {
				drawn_self = true
			}

			x += 4
		}
	} else {
		Sbar_SortTeams()

		for i = 0; i < scoreboardteams; i++ {
			if teams[i].myteam {
				myteam = i
				break
			}
		}

		l = min(scoreboardteams, 4)
		for i = 0; i < l; i++ {
			if myteam != -1 && i+1 == l && !drawn_self_team {
				k = myteam
			} else {
				k = teamsort[i]
			}

			tm = &teams[k]
			Sbar_DrawFrags_DrawCell(x, y, tm.topcolor, tm.bottomcolor, tm.frags, tm.myteam)

			if k == myteam {
				drawn_self_team = true
			}

			x += 4
		}

		if scr_drawHFrags.Float() != 3 && l <= 2 && !Sbar_IsSpectator(mynum) {

			x += 4 * (3 - l)

			s = &cl.players[mynum]

			top, bottom = sbarPlayerColors(s)
			top = qtext.Bound(0, top, 13)
			bottom = qtext.Bound(0, bottom, 13)

			Sbar_DrawFrags_DrawCell(x, y, top, bottom, s.frags, true)
		}
	}
}

func Sbar_DrawFace() {
	var f, anim int

	if (cl.stats[protocol.StatItems] & (protocol.ItemInvisibility | protocol.ItemInvulnerability)) == (protocol.ItemInvisibility | protocol.ItemInvulnerability) {
		Sbar_DrawPic(112, 0, sb_face_invis_invuln, 24, 24)
		return
	}
	if cl.stats[protocol.StatItems]&protocol.ItemQuad != 0 {
		Sbar_DrawPic(112, 0, sb_face_quad, 24, 24)
		return
	}
	if cl.stats[protocol.StatItems]&protocol.ItemInvisibility != 0 {
		Sbar_DrawPic(112, 0, sb_face_invis, 24, 24)
		return
	}
	if cl.stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		Sbar_DrawPic(112, 0, sb_face_invuln, 24, 24)
		return
	}

	f = cl.stats[protocol.StatHealth] / 20
	f = qtext.Bound(0, f, 4)

	if cl.time <= float64(cl.faceanimtime) {
		anim = 1
		sb_updates = 0 // make sure the anim gets drawn over
	} else {
		anim = 0
	}
	Sbar_DrawPic(112, 0, sb_faces[f][anim], 24, 24)
}

func Sbar_DrawNormal() {
	if cl_sbar.Float() != 0 || scr_viewsize.Float() < 100 {
		Sbar_DrawPic(0, 0, sb_sbar, 320, 24)
	}

	// armor
	if cl.stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		Sbar_DrawNum(24, 0, 666, 3, 1)
		Sbar_DrawPic(0, 0, sb_armor_invuln, 24, 24)
	} else {
		Sbar_DrawNum(24, 0, cl.stats[protocol.StatArmor], 3, qmath.Btoi(cl.stats[protocol.StatArmor] <= 25))
		if cl.stats[protocol.StatItems]&protocol.ItemArmor3 != 0 {
			Sbar_DrawPic(0, 0, sb_armor[2], 24, 24)
		} else if cl.stats[protocol.StatItems]&protocol.ItemArmor2 != 0 {
			Sbar_DrawPic(0, 0, sb_armor[1], 24, 24)
		} else if cl.stats[protocol.StatItems]&protocol.ItemArmor1 != 0 {
			Sbar_DrawPic(0, 0, sb_armor[0], 24, 24)
		}
	}

	// face
	Sbar_DrawFace()

	// health
	Sbar_DrawNum(136, 0, cl.stats[protocol.StatHealth], 3, qmath.Btoi(cl.stats[protocol.StatHealth] <= 25))

	// ammo icon
	if cl.stats[protocol.StatItems]&protocol.ItemShells != 0 {
		Sbar_DrawPic(224, 0, sb_ammo[0], 24, 24)
	} else if cl.stats[protocol.StatItems]&protocol.ItemNails != 0 {
		Sbar_DrawPic(224, 0, sb_ammo[1], 24, 24)
	} else if cl.stats[protocol.StatItems]&protocol.ItemRockets != 0 {
		Sbar_DrawPic(224, 0, sb_ammo[2], 24, 24)
	} else if cl.stats[protocol.StatItems]&protocol.ItemCells != 0 {
		Sbar_DrawPic(224, 0, sb_ammo[3], 24, 24)
	}

	Sbar_DrawNum(248, 0, cl.stats[protocol.StatAmmo], 3, qmath.Btoi(cl.stats[protocol.StatAmmo] <= 10))
}

var sbar_compact_weapons = [7]string{"sg", "bs", "ng", "sn", "gl", "rl", "lg"}

func Sbar_DrawCompact() {
	var i, align, old_sbar_xofs int
	var str string

	if cl_sbar.Float() != 0 || scr_viewsize.Float() < 100 {
		Sbar_DrawPic(0, 0, sb_sbar, 320, 24)
	}

	old_sbar_xofs = sbar_xofs
	if scr_centerSbar.Float() != 0 {
		sbar_xofs = int((renderer.Vid.Conwidth - 306) >> 1)
	} else {
		sbar_xofs = 0
	}

	if cl.stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		Sbar_DrawNum(2, 0, 666, 3, 1)
	} else {
		Sbar_DrawNum(2, 0, cl.stats[protocol.StatArmor], 3, qmath.Btoi(cl.stats[protocol.StatArmor] <= 25))
	}

	Sbar_DrawNum(86, 0, cl.stats[protocol.StatHealth], 3, qmath.Btoi(cl.stats[protocol.StatHealth] <= 25))

	renderer.Draw_BeginTextRendering()

	align = qmath.Btoi(scr_compactHudAlign.Float() != 0)
	for i = 0; i < 4; i++ {
		str = qtext.Scratchf(4, "%d", cl.stats[protocol.StatShells+i])
		if cl.stats[protocol.StatShells+i] < 5 {
			Sbar_DrawAltString(align*8*(3-len(str))+174+32*i, 3, str)
		} else {
			Sbar_DrawString(align*8*(3-len(str))+174+32*i, 3, str)
		}
	}
	for i = 0; i < 7; i++ {
		if cl.stats[protocol.StatItems]&(protocol.ItemShotgun<<i) != 0 {
			if cl_preselectedweapon == i+2 {
				Sbar_DrawAltString(166+5*4*i, 14, sbar_compact_weapons[i])
			} else if cl_preselectedweapon == 0 && cl.stats[protocol.StatActiveWeapon] == (protocol.ItemShotgun<<i) {
				Sbar_DrawAltString(166+5*4*i, 14, sbar_compact_weapons[i])
			} else {
				Sbar_DrawString(166+5*4*i, 14, sbar_compact_weapons[i])
			}
		}
	}
	sbar_xofs = old_sbar_xofs

	renderer.Draw_EndTextRendering()
}

func Sbar_DrawCompact_TF() {
	var i, align, old_sbar_xofs int
	var str string

	if cl_sbar.Float() != 0 || scr_viewsize.Float() < 100 {
		Sbar_DrawPic(0, 0, sb_sbar, 320, 24)
	}

	old_sbar_xofs = sbar_xofs
	if scr_centerSbar.Float() != 0 {
		sbar_xofs = int((renderer.Vid.Conwidth - 222) >> 1)
	} else {
		sbar_xofs = 0
	}

	align = qmath.Btoi(scr_compactHudAlign.Float() != 0)
	if cl.stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		Sbar_DrawNum(2, 0, 666, 3, 1)
	} else {
		Sbar_DrawNum(2, 0, cl.stats[protocol.StatArmor], 3, qmath.Btoi(cl.stats[protocol.StatArmor] <= 25))
	}
	Sbar_DrawNum(86, 0, cl.stats[protocol.StatHealth], 3, qmath.Btoi(cl.stats[protocol.StatHealth] <= 25))
	for i = 0; i < 4; i++ {
		str = qtext.Scratchf(4, "%d", cl.stats[protocol.StatShells+i])
		y := 3
		if i >= 2 {
			y = 14
		}
		if cl.stats[protocol.StatShells+i] < 5 {
			Sbar_DrawAltString(align*8*(3-len(str))+166+32*(i%2), y, str)
		} else {
			Sbar_DrawString(align*8*(3-len(str))+166+32*(i%2), y, str)
		}
	}
	sbar_xofs = old_sbar_xofs
}

func Sbar_DrawCompact_Bare() {
	var old_sbar_xofs int

	if cl_sbar.Float() != 0 || scr_viewsize.Float() < 100 {
		Sbar_DrawPic(0, 0, sb_sbar, 320, 24)
	}

	old_sbar_xofs = sbar_xofs
	if scr_centerSbar.Float() != 0 {
		sbar_xofs = int((renderer.Vid.Conwidth - 158) >> 1)
	} else {
		sbar_xofs = 0
	}

	if cl.stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		Sbar_DrawNum(2, 0, 666, 3, 1)
	} else {
		Sbar_DrawNum(2, 0, cl.stats[protocol.StatArmor], 3, qmath.Btoi(cl.stats[protocol.StatArmor] <= 25))
	}
	Sbar_DrawNum(86, 0, cl.stats[protocol.StatHealth], 3, qmath.Btoi(cl.stats[protocol.StatHealth] <= 25))
	sbar_xofs = old_sbar_xofs
}

/******************************** SCOREBOARD ********************************/

func Sbar_SoloScoreboard() {
	var str string
	var time float64
	var minutes, seconds, tens, units int

	sb_updates = 0 // because time display changes every second

	Sbar_DrawPic(0, 0, sb_scorebar, 320, 24)

	if cl.gametype == protocol.GameCoop {
		str = fmt.Sprintf("Monsters:%3d /%3d", cl.stats[protocol.StatMonsters], cl.stats[protocol.StatTotalMonsters])
		Sbar_DrawString(8, 4, str)

		str = fmt.Sprintf("Secrets :%3d /%3d", cl.stats[protocol.StatSecrets], cl.stats[protocol.StatTotalSecrets])
		Sbar_DrawString(8, 12, str)
	}

	// time
	if cl.servertime_works {
		time = cl.servertime // good, we know real time spent on level
	} else {
		if cls.demoplayback {
			time = cls.demotime
		} else {
			time = cls.realtime
		}
		if cl.gametype == protocol.GameCoop {
			time -= float64(cl.players[cl.playernum].entertime)
		}
	}

	minutes = int(time / 60)
	seconds = int(time - float64(60*minutes))
	tens = seconds / 10
	units = seconds - 10*tens
	str = fmt.Sprintf("Time :%3d:%d%d", minutes, tens, units)
	Sbar_DrawString(184, 4, str)

	if cl.gametype == protocol.GameCoop {
		// draw level name
		l := len(cl.levelname)
		if l < 22 && !strings.Contains(cl.levelname, "\n") {
			Sbar_DrawString(232-l*4, 12, cl.levelname)
		}
	}
}

func SCOREBOARD_LASTROW() int { return int(renderer.Vid.Conheight) - 34 }

const (
	RANK_WIDTH_BASICSTATS = 11 * 8
	RANK_WIDTH_TEAMSTATS  = 4 * 8
	RANK_WIDTH_TCHSTATS   = 5 * 8
	RANK_WIDTH_CAPSTATS   = 5 * 8

	RANK_WIDTH_DM   = -8 + 168 + (MAX_SCOREBOARDNAME * 8)
	RANK_WIDTH_TEAM = -8 + 208 + (MAX_SCOREBOARDNAME * 8)
)

func SCOREBOARD_ALPHA() float64 {
	return 0.5 * float64(qtext.Bound(0, scr_scoreboard_fillalpha.Float(), 1))
}
func SCOREBOARD_HEADINGALPHA() float32 { return qtext.Bound(0, scr_scoreboard_fillalpha.Float(), 1) }

// the scoreboard name buffer is MAX_SCOREBOARDNAME, shortened further by leftover pixels
func sbarScoreboardName(s *player_info_t, leftover int) string {
	name := qtext.Truncate(s.name, MAX_SCOREBOARDNAME)
	if leftover > 0 {
		truncate := (leftover / 8) + qmath.Btoi(leftover%8 != 0)

		truncate = qtext.Bound(0, truncate, MAX_SCOREBOARDNAME-1)
		if len(name) > MAX_SCOREBOARDNAME-1-truncate {
			name = name[:MAX_SCOREBOARDNAME-1-truncate]
		}
	}
	return name
}

func Sbar_DeathmatchOverlay() {
	var stats_team, stats_touches, stats_caps int
	var playerstats [7]int
	var scoreboardsize, colors_thickness, statswidth, stats_xoffset int
	var i, k, top, bottom, x, y, xofs, total, minutes, p int
	skip := 10
	var rank_width, leftover, startx, tempx, mynum int
	var num, scorerow, team, name string
	var s *player_info_t
	var start int
	var topy int
	var midy int

	if cl.teamplay != 0 && (sb_showteamscores || cl.intermission != 0) {
		start = Sbar_TeamOverlay()
	} else {
		start = 0
	}

	if cls.state == ca_active && !cls.demoplayback {
		// request new ping times every two seconds
		if cls.realtime-cl.last_ping_request >= 2 {
			cl.last_ping_request = cls.realtime

			NetQW_AppendReliableBuffer(cls.netqw, append([]byte{protocol.ClcStringCmd}, "pings\x00"...))
		}
	}

	mynum = Sbar_PlayerNum()

	if cl.teamplay != 0 {
		rank_width = RANK_WIDTH_TEAM
	} else {
		rank_width = RANK_WIDTH_DM
	}

	statswidth = 0
	stats_team, stats_touches, stats_caps = 0, 0, 0
	if scr_scoreboard_showfrags.Float() != 0 && Stats_IsActive() {
		if rank_width+statswidth+RANK_WIDTH_BASICSTATS < int(renderer.Vid.Conwidth)-16 {
			statswidth += RANK_WIDTH_BASICSTATS
			if cl.teamplay != 0 {
				if rank_width+statswidth+RANK_WIDTH_TEAMSTATS < int(renderer.Vid.Conwidth)-16 {
					if (cl.teamfortress || cl.teamplay != 3) &&
						(!cl.teamfortress || (cl.teamplay&21) != 21) {
						statswidth += RANK_WIDTH_TEAMSTATS
						stats_team++
					}
				}
				if Stats_IsFlagsParsed() {
					if rank_width+statswidth+RANK_WIDTH_TCHSTATS < int(renderer.Vid.Conwidth)-16 {
						statswidth += RANK_WIDTH_TCHSTATS
						stats_touches++
					}
					if rank_width+statswidth+RANK_WIDTH_CAPSTATS < int(renderer.Vid.Conwidth)-16 {
						statswidth += RANK_WIDTH_CAPSTATS
						stats_caps++
					}
				}
			}
		}
	}

	rank_width += statswidth

	leftover = rank_width
	rank_width = qtext.Bound(0, rank_width, int(renderer.Vid.Conwidth)-16)
	leftover = max(0, leftover-rank_width)
	xofs = (int(renderer.Vid.Conwidth) - rank_width) >> 1

	if start == 0 {
		if scr_scoreboard_drawtitle.Float() != 0 {
			renderer.Draw_DrawPicture(rankingpic, xofs+(rank_width-168)/2, 0, 168, 24)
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
	renderer.Draw_AlphaFill(xofs, y-8, rank_width, headingheight, 1, SCOREBOARD_HEADINGALPHA()) // Draw heading row

	if cl.teamplay != 0 {
		renderer.Draw_String(xofs+1, y-8, " ping pl time frags team name")
	} else {
		renderer.Draw_String(xofs+1, y-8, " ping pl time frags name")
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

		if cl.teamplay != 0 {
			stats_xoffset = 41 * 8
		} else {
			stats_xoffset = 36 * 8
		}
		renderer.Draw_String(xofs+1+stats_xoffset, y-8, temp)
	}

	if scr_scoreboard_titleseperator.Float() != 0 {
		if cl.teamplay != 0 {
			renderer.Draw_String(xofs+1, y, " \x1d\x1e\x1e\x1f \x1d\x1f \x1d\x1e\x1e\x1f \x1d\x1e\x1e\x1e\x1f \x1d\x1e\x1e\x1f \x1d\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1f")
		} else {
			renderer.Draw_String(xofs+1, y, " \x1d\x1e\x1e\x1f \x1d\x1f \x1d\x1e\x1e\x1f \x1d\x1e\x1e\x1e\x1f \x1d\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1f")
		}

		y += 8
	}

	midy = y + 1

	y += 2 // dont go over the black border, move the rest down

	startx = xofs + 8
	x = startx

	tempx = xofs + rank_width - MAX_SCOREBOARDNAME*8 - (48 + statswidth) + leftover

	Sbar_SortTeamsAndFrags(true) // scores

	scoreboardsize = 0
	for i = 0; i < scoreboardlines; i++ {
		k = fragsort[i]
		s = &cl.players[k]

		if s.name != "" {
			scoreboardsize++
		}
	}

	if y+(scoreboardsize-1)*skip > SCOREBOARD_LASTROW() {
		colors_thickness = 3
		skip = 8
	} else {
		colors_thickness = 4
	}

	for i = 0; i < scoreboardlines && y <= SCOREBOARD_LASTROW(); i++ {
		k = fragsort[i]
		s = &cl.players[k]

		if s.name == "" {
			continue
		}

		// render the main background transparencies behind players row
		top, bottom = sbarPlayerColors(s)

		if cl.teamplay == 0 ||
			s.spectator != 0 ||
			scr_scoreboard_fillcolored.Float() == 0 ||
			(scr_scoreboard_fillcolored.Float() == 2 && scr_scoreboard_teamsort.Float() == 0) {
			renderer.Draw_AlphaFill(xofs, y, rank_width, skip, 2, float32(SCOREBOARD_ALPHA()))
		} else {
			if k == mynum {
				var alpha float32
				alpha = float32(1.7 * SCOREBOARD_ALPHA())
				alpha = float32(math.Min(float64(alpha), 0.75))
				renderer.Draw_AlphaFill(xofs, y, rank_width, skip, Sbar_ColorForMap(bottom), alpha)
			} else {
				renderer.Draw_AlphaFill(xofs, y, rank_width, skip, Sbar_ColorForMap(bottom), float32(SCOREBOARD_ALPHA()))
			}
		}

		// draw ping
		p = s.ping
		if p < 0 || p > 999 {
			p = 999
		}

		num = qtext.Scratchf(12, "&cAAD%4d", p)
		renderer.Draw_ColoredString(x, y, num, 0)
		x += 32 // move it forward, ready to print next column

		// draw pl
		p = int(s.pl)

		if p > 25 {
			num = qtext.Scratchf(12, "&cD33%3d", p)
			renderer.Draw_ColoredString(x, y, num, 1)
		} else {
			num = qtext.Scratchf(12, "&cDB0%3d", p)
			renderer.Draw_ColoredString(x, y, num, 0)
		}

		x += 32

		if s.spectator != 0 {
			renderer.Draw_ColoredString(x, y, "&cF20s&cF50p&cF80e&c883c&cA85t&c668a&c55At&c33Bo&c22Dr", 0)

			if cl.teamplay != 0 { // move across to print the name
				x += 128
			} else {
				x += 88
			}

			name = sbarScoreboardName(s, leftover)

			renderer.Draw_String(x, y, name) // draw name

			y += skip
			x = startx
		} else {
			// draw time
			var t float64
			if cl.intermission != 0 {
				t = float64(cl.completed_time)
			} else if cls.demoplayback {
				t = cls.demotime
			} else {
				t = cls.realtime
			}
			total = int(t - float64(s.entertime))
			minutes = total / 60

			// print the shirt/pants colour bars
			cx := tempx
			if cl.teamplay != 0 {
				cx = tempx - 40
			}
			renderer.Draw_Fill(cx, y+4-colors_thickness, 40, colors_thickness, Sbar_ColorForMap(top))
			renderer.Draw_Fill(cx, y+4, 40, 4, Sbar_ColorForMap(bottom))

			// name
			name = sbarScoreboardName(s, leftover)

			bl, br := byte(' '), byte(' ')
			if k == mynum {
				bl, br = 16, 17
			}

			// team
			if cl.teamplay != 0 {
				team = qtext.Truncate(s.team, 5)
				scorerow = qtext.Scratchf(64, " %3d %c%3d%c %-4s %s", minutes, bl, s.frags, br, team, name)
			} else {
				scorerow = qtext.Scratchf(64, " %3d %c%3d%c %s", minutes, bl, s.frags, br, name)
			}

			renderer.Draw_String(x, y, scorerow)

			if statswidth != 0 {
				Stats_GetBasicStats(k, playerstats[:])
				if stats_touches != 0 || stats_caps != 0 {
					Stats_GetFlagStats(k, playerstats[4:])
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

				renderer.Draw_ColoredString(x+stats_xoffset-9*8, y, scorerow, 0)
			}

			y += skip
			x = startx
		}
	}

	if scr_scoreboard_borderless.Float() == 0 {
		renderer.Draw_Fill(xofs, topy, rank_width, 1, 0) // Border - Top
		renderer.Draw_Fill(xofs, midy, rank_width, 1, 0) // Border - Top (under header)
		renderer.Draw_Fill(xofs, y-1, rank_width, 1, 0)  // Border - Bottom

		renderer.Draw_Fill(xofs-1, topy, 1, y-topy, 0)              // Border - Left
		renderer.Draw_Fill(xofs-1+rank_width+1, topy, 1, y-topy, 0) // Border - Right
	}
}

func Sbar_TeamOverlay() int {
	var i, k, x, y, xofs, plow, phigh, pavg, rank_width int
	skip := 10
	var num, team string
	var tm *team_t
	var topy int

	if cl.teamplay != 0 {
		rank_width = RANK_WIDTH_TEAM
	} else {
		rank_width = RANK_WIDTH_DM
	}
	rank_width = qtext.Bound(0, rank_width, int(renderer.Vid.Conwidth)-16)

	xofs = (int(renderer.Vid.Conwidth) - rank_width) >> 1

	if scr_scoreboard_drawtitle.Float() != 0 {
		renderer.Draw_DrawPicture(rankingpic, xofs+(rank_width-168)/2, 0, 168, 24)
		y = 26
	} else {
		y = 2
	}

	topy = y + 1

	renderer.Draw_AlphaFill(xofs, y+2, rank_width, skip, 1, SCOREBOARD_HEADINGALPHA()) // draw heading row
	y += 2                                                                             // dont go over the black border, move the rest down

	x = int(float64(xofs) + float64(rank_width)*0.1 + 8)

	renderer.Draw_String(x, y, "low/avg/high team total players")

	y += 10

	Sbar_SortTeams() // sort the teams

	for i = 0; i < scoreboardteams && y <= SCOREBOARD_LASTROW(); i++ {
		k = teamsort[i]
		tm = &teams[k]

		renderer.Draw_AlphaFill(xofs, y, rank_width, skip, 2, float32(SCOREBOARD_ALPHA()))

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
		renderer.Draw_String(x, y, num)

		// draw team
		team = qtext.Truncate(tm.team, 5)
		renderer.Draw_String(x+104, y, team)

		// draw total
		num = qtext.Scratchf(12, "%5d", tm.frags)
		renderer.Draw_String(x+104+40, y, num)

		// draw players
		num = qtext.Scratchf(12, "%5d", tm.players)
		renderer.Draw_String(x+104+88, y, num)

		if tm.myteam {
			renderer.Draw_Character(x+104-8, y, 16)
			renderer.Draw_Character(x+104+32, y, 17)
		}

		y += skip
	}

	if scr_scoreboard_borderless.Float() == 0 {
		renderer.Draw_Fill(xofs, topy, rank_width, 1, 0)    // Border - Top
		renderer.Draw_Fill(xofs, topy+10, rank_width, 1, 0) // Border - Top (under header)
		renderer.Draw_Fill(xofs, y-1, rank_width, 1, 0)     // Border - Bottom

		renderer.Draw_Fill(xofs-1, topy, 1, y-topy, 0)              // Border - Left
		renderer.Draw_Fill(xofs-1+rank_width+1, topy, 1, y-topy, 0) // Border - Right
	}

	y += 14

	return y
}

func Sbar_MiniDeathmatchOverlay() {
	var i, k, top, bottom, x, y, mynum, numlines int
	var num, name, team string
	var s *player_info_t
	var tm *team_t

	if scr_drawVFrags.Float() == 0 {
		return
	}

	if sb_lines == 0 {
		return // not enuff room
	}

	mynum = Sbar_PlayerNum()

	x = 324

	// C jumps straight to the team list here
	if !(renderer.Vid.Conwidth < 640 && cl.teamplay != 0 && scr_drawVFrags.Float() == 2) {
		// scores
		Sbar_SortFrags(false)

		if scoreboardlines == 0 {
			return // no one there?
		}

		// draw the text
		y = int(renderer.Vid.Conheight) - sb_lines - 1
		numlines = sb_lines / 8
		if numlines < 3 {
			return // not enough room
		}

		// find us
		for i = 0; i < scoreboardlines; i++ {
			if fragsort[i] == mynum {
				break
			}
		}

		if i == scoreboardlines { // we're not there, we are probably a spectator, just display top
			i = 0
		} else { // figure out start
			i = i - numlines/2
		}

		i = qtext.Bound(0, i, scoreboardlines-numlines)

		for ; i < scoreboardlines && y < int(renderer.Vid.Conheight)-8+1; i++ {
			k = fragsort[i]
			s = &cl.players[k]

			if s.name == "" {
				continue
			}

			top, bottom = sbarPlayerColors(s)

			renderer.Draw_Fill(x, y+1, 40, 3, Sbar_ColorForMap(top))
			renderer.Draw_Fill(x, y+4, 40, 4, Sbar_ColorForMap(bottom))

			// draw number
			bl, br := byte(' '), byte(' ')
			if k == mynum {
				bl, br = 16, 17
			}
			num = qtext.Scratchf(6+1, "%c%3d%c", bl, s.frags, br)

			renderer.Draw_String(x, y, num)

			// team
			if cl.teamplay != 0 {
				team = qtext.Truncate(s.team, 4+1)
				renderer.Draw_String(x+48, y, team)
			}

			// draw name
			name = qtext.Truncate(s.name, 16+1)
			if cl.teamplay != 0 {
				renderer.Draw_String(x+48+40, y, name)
			} else {
				renderer.Draw_String(x+48, y, name)
			}

			y += 8
		}

		// draw teams if room
		if renderer.Vid.Conwidth < 640 || cl.teamplay == 0 {
			return
		}

		Sbar_SortTeams()
		if scoreboardteams == 0 {
			return
		}

		// draw seperator
		x += 208
		for y = int(renderer.Vid.Conheight) - sb_lines; y < int(renderer.Vid.Conheight)-6; y += 2 {
			renderer.Draw_Character(x, y, 14)
		}

		x += 16
	}

	// drawteams:
	Sbar_SortTeams()

	y = int(renderer.Vid.Conheight) - sb_lines
	for i = 0; i < scoreboardteams && y < int(renderer.Vid.Conheight)-8+1; i++ {
		k = teamsort[i]
		tm = &teams[k]

		// draw name
		team = qtext.Truncate(tm.team, 4+1)
		renderer.Draw_String(x, y, team)

		// draw total
		renderer.Draw_Fill(x+40, y+1, 48, 3, Sbar_ColorForMap(tm.topcolor))
		renderer.Draw_Fill(x+40, y+4, 48, 4, Sbar_ColorForMap(tm.bottomcolor))
		num = qtext.Scratchf(6+1, "%4d", tm.frags)
		renderer.Draw_Character(x+40+8, y, num[0])
		renderer.Draw_Character(x+40+16, y, num[1])
		renderer.Draw_Character(x+40+24, y, num[2])
		renderer.Draw_Character(x+40+32, y, num[3])

		if tm.myteam {
			renderer.Draw_Character(x+40, y, 16)
			renderer.Draw_Character(x+40+40, y, 17)
		}

		y += 8
	}
}

func Sbar_IntermissionNumber(x, y, num, digits, color int, rightadjustify bool) {
	var str, ptr string
	var l, frame int

	str = Sbar_itoa(num)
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
		renderer.Draw_DrawPicture(sb_nums[color][frame], x, y, 24, 24)
		x += 24
	}
}

func Sbar_IntermissionOverlay() {
	var time float32
	var dig, num, xofs int

	if cl.gametype == protocol.GameDeathmatch {
		Sbar_DeathmatchOverlay()

		return
	}

	xofs = int((renderer.Vid.Conwidth - 320) >> 1)

	if completepic == nil {
		completepic = renderer.Draw_LoadPicture("gfx/complete.lmp", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	}

	renderer.Draw_DrawPicture(completepic, xofs+64, 24, 192, 24)

	if interpic == nil {
		interpic = renderer.Draw_LoadPicture("gfx/inter.lmp", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	}

	renderer.Draw_DrawPicture(interpic, xofs, 56, 160, 144)

	if cl.servertime_works {
		time = float32(cl.solo_completed_time) // we know the exact time
	} else {
		time = float32(cl.completed_time) - cl.players[cl.playernum].entertime // use an estimate
	}

	// time
	dig = int(time / 60)
	dig = max(dig, 0)
	Sbar_IntermissionNumber(xofs+152, 64, dig, 3, 0, true)
	num = int(time - float32(dig*60))
	renderer.Draw_DrawPicture(sb_colon, xofs+224, 64, 24, 24)
	renderer.Draw_DrawPicture(sb_nums[0][num/10], xofs+248, 64, 24, 24)
	renderer.Draw_DrawPicture(sb_nums[0][num%10], xofs+272, 64, 24, 24)

	// secrets
	Sbar_IntermissionNumber(xofs+152, 104, cl.stats[protocol.StatSecrets], 3, 0, true)
	renderer.Draw_DrawPicture(sb_slash, xofs+224, 104, 24, 24)
	Sbar_IntermissionNumber(xofs+248, 104, cl.stats[protocol.StatTotalSecrets], 3, 0, false)

	// monsters
	Sbar_IntermissionNumber(xofs+152, 144, cl.stats[protocol.StatMonsters], 3, 0, true)
	renderer.Draw_DrawPicture(sb_slash, xofs+224, 144, 24, 24)
	Sbar_IntermissionNumber(xofs+248, 144, cl.stats[protocol.StatTotalMonsters], 3, 0, false)
}

func Sbar_FinaleOverlay() {
	if finalepic == nil {
		finalepic = renderer.Draw_LoadPicture("gfx/finale.lmp", render.DRAW_LOADPICTURE_DUMMYFALLBACK)
	}

	renderer.Draw_DrawPicture(finalepic, int((renderer.Vid.Conwidth-288)/2), 16, 288, 24)
}

/********************************* INTERFACE *********************************/

// the main area, drawn the same way for players and for tracked spectators
func sbarDrawMainArea() {
	if sb_showscores || sb_showteamscores || cl.stats[protocol.StatHealth] <= 0 {
		Sbar_SoloScoreboard()
	} else if scr_compactHud.Float() == 3 {
		Sbar_DrawCompact_Bare()
	} else if scr_compactHud.Float() == 2 {
		Sbar_DrawCompact_TF()
	} else if scr_compactHud.Float() == 1 {
		Sbar_DrawCompact()
	} else {
		Sbar_DrawNormal()
	}
}

func Sbar_Draw() {
	var headsup bool
	var st string

	headsup = !(cl_sbar.Float() != 0 || scr_viewsize.Float() < 100)
	if sb_updates >= renderer.Vid.Numpages && !headsup {
		return
	}

	sb_updates++

	if scr_centerSbar.Float() != 0 {
		sbar_xofs = int((renderer.Vid.Conwidth - 320) >> 1)
	} else {
		sbar_xofs = 0
	}

	// top line
	if sb_lines > 24 {
		if cl.spectator == 0 || autocam == CAM_TRACK {
			Sbar_DrawInventory()
		}

		if cl.gametype == protocol.GameDeathmatch && (!headsup || renderer.Vid.Conwidth < 512) {
			Sbar_DrawFrags()
		}
	}

	// main area
	if sb_lines > 0 {
		if cl.spectator != 0 {
			if autocam != CAM_TRACK {
				Sbar_DrawPic(0, 0, sb_scorebar, 320, 24)
				Sbar_DrawString(160-7*8, 4, "SPECTATOR MODE")
				Sbar_DrawString(160-14*8+4, 12, "Press [ATTACK] for AutoCamera")
			} else {
				sbarDrawMainArea()

				st = fmt.Sprintf("Tracking %-.13s", cl.players[spec_track].name)
				if !cls.demoplayback {
					st = qtext.Append(st, ", [JUMP] for next", 64)
				}

				Sbar_DrawString(0, -8, st)
			}
		} else {
			sbarDrawMainArea()
		}
	}

	// main screen deathmatch rankings
	// if we're dead show team scores in team games
	if (cl.stats[protocol.StatHealth] <= 0 && cl.spectator == 0) || sb_showscores || sb_showteamscores {
		Sbar_DeathmatchOverlay()
	}

	if sb_showscores || sb_showteamscores || cl.stats[protocol.StatHealth] <= 0 {
		sb_updates = 0
	}

	// clear unused areas in GL
	if renderer.Vid.Conwidth > 320 && !headsup {
		if scr_centerSbar.Float() != 0 { // left
			renderer.Draw_TileClear(0, int(renderer.Vid.Conheight)-sb_lines, sbar_xofs, sb_lines)
		}

		renderer.Draw_TileClear(320+sbar_xofs, int(renderer.Vid.Conheight)-sb_lines, int(renderer.Vid.Conwidth)-(320+sbar_xofs), sb_lines) // right
	}
	if !headsup && cl.spectator != 0 && autocam != CAM_TRACK && sb_lines > SBAR_HEIGHT {
		renderer.Draw_TileClear(sbar_xofs, int(renderer.Vid.Conheight)-sb_lines, 320, sb_lines-SBAR_HEIGHT)
	}

	if renderer.Vid.Conwidth >= 512 && sb_lines > 0 && cl.gametype == protocol.GameDeathmatch && scr_centerSbar.Float() == 0 {
		Sbar_MiniDeathmatchOverlay()
	}
}
