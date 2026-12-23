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

	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/render"
)

// HUD draws the status bar, the scoreboards and the intermission screens.
type HUD struct {
	renderer *render.Renderer
	client   *client.Client

	loaded bool

	// Lines is the height of the bar in screen lines. The screen sets it
	// from the size of the view.
	Lines   int
	xOffset int

	showScores     bool
	showTeamScores bool

	numbers      [2][11]*render.Picture
	colon        *render.Picture
	slash        *render.Picture
	inventoryBar *render.Picture
	statusBar    *render.Picture
	scoreBar     *render.Picture

	weapons     [7][7]*render.Picture // 0 is active, 1 is owned, 2-6 are flashes
	ammo        [4]*render.Picture
	sigils      [4]*render.Picture
	armor       [3]*render.Picture
	armorInvuln *render.Picture
	items       [6]*render.Picture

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

	// itoa formats into it; a result lives until the next call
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

// Register registers the variables and the commands of the status bar.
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

func (h *HUD) showTeamScoresCommand() {
	if h.showTeamScores {
		return
	}

	h.showTeamScores = true
	h.client.StatusBarUpdates = 0
}

func (h *HUD) hideTeamScoresCommand() {
	h.showTeamScores = false
	h.client.StatusBarUpdates = 0
}

func (h *HUD) showScoresCommand() {
	if h.showScores {
		return
	}

	h.showScores = true
	h.client.StatusBarUpdates = 0
}

func (h *HUD) hideScoresCommand() {
	h.showScores = false
	h.client.StatusBarUpdates = 0
}

// ScoresShown reports whether +showscores is held.
func (h *HUD) ScoresShown() bool { return h.showScores }

// TeamScoresShown reports whether +showteamscores is held.
func (h *HUD) TeamScoresShown() bool { return h.showTeamScores }

// Invalidate has the next frame draw the whole bar again.
func (h *HUD) Invalidate() {
	h.client.StatusBarUpdates = 0 // update next frame
}

// LoadPictures loads the pictures of the bar. The host calls it when the
// display opens.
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

	h.loaded = true
}

// FreePictures frees what LoadPictures loaded and the intermission pictures
// loaded since.
func (h *HUD) FreePictures() {
	if !h.loaded {
		return
	}

	h.loaded = false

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

	for i := range h.numbers[0] {
		h.renderer.FreePicture(h.numbers[0][i])
		h.renderer.FreePicture(h.numbers[1][i])
	}

	h.renderer.FreePicture(h.colon)
	h.renderer.FreePicture(h.slash)

	for i := range h.weapons {
		for j := range h.weapons[i] {
			h.renderer.FreePicture(h.weapons[i][j])
		}
	}

	for i := range h.ammo {
		h.renderer.FreePicture(h.ammo[i])
	}

	h.renderer.FreePicture(h.armorInvuln)

	for i := range h.armor {
		h.renderer.FreePicture(h.armor[i])
	}
	for i := range h.items {
		h.renderer.FreePicture(h.items[i])
	}

	for i := range h.sigils {
		h.renderer.FreePicture(h.sigils[i])
	}

	for i := range h.faces {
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

// Draw draws the status bar and, while the scores are held or the player
// is dead, the scoreboard over the view.
func (h *HUD) Draw() {
	headsUp := !(client.StatusBar.Float() != 0 || client.ViewSize.Float() < 100)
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
				h.drawTracking()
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

	// clear the sides the bar leaves uncovered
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

// drawTracking names the tracked player in the line over the bar. It draws
// in pieces because a formatted line would allocate every frame.
func (h *HUD) drawTracking() {
	name := h.client.Game.Players[h.client.SpecTrack].Name
	name = name[:min(len(name), 13)]

	h.drawString(0, -8, "Tracking ")
	h.drawString(9*8, -8, name)
	if !h.client.Session.DemoPlayback {
		h.drawString((9+len(name))*8, -8, ", [JUMP] for next")
	}
}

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
