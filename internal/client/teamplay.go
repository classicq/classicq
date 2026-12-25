// Copyright (C) 2000-2003       Anton Gavrilov, A Nourai
// Copyright (C) 2005-2012 Mark Olsen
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

package client

import (
	"fmt"
	"strings"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
)

var parseSay = cvar.Var{Name: "cl_parseSay", Default: "1"}
var funChars = cvar.Var{Name: "cl_parseFunChars", Default: "1"}
var useTriggers = cvar.Var{Name: "tp_triggers", Default: "1"}
var useMsgTriggers = cvar.Var{Name: "tp_msgtriggers", Default: "1"}
var forceTriggers = cvar.Var{Name: "tp_forceTriggers", Default: "0"}
var noFake = cvar.Var{Name: "cl_nofake", Default: "0"}
var loadLocs = cvar.Var{Name: "tp_loadlocs", Default: "1"}

// The variables of the forced skins and of the names the team messages use.
var (
	NameShort = cvar.Var{Name: "name_short", Default: "unn", Flags: cvar.Archive}

	teamSkin      = cvar.Var{Name: "teamskin", Default: ""}
	enemySkin     = cvar.Var{Name: "enemyskin", Default: ""}
	teamQuadSkin  = cvar.Var{Name: "teamquadskin", Default: ""}
	enemyQuadSkin = cvar.Var{Name: "enemyquadskin", Default: ""}
	teamPentSkin  = cvar.Var{Name: "teampentskin", Default: ""}
	enemyPentSkin = cvar.Var{Name: "enemypentskin", Default: ""}
	teamBothSkin  = cvar.Var{Name: "teambothskin", Default: ""}
	enemyBothSkin = cvar.Var{Name: "enemybothskin", Default: ""}

	soundTrigger = cvar.Var{Name: "tp_soundtrigger", Default: "~"}

	nameAxe         = cvar.Var{Name: "tp_name_axe", Default: "axe"}
	nameSG          = cvar.Var{Name: "tp_name_sg", Default: "sg"}
	nameSSG         = cvar.Var{Name: "tp_name_ssg", Default: "ssg"}
	nameNG          = cvar.Var{Name: "tp_name_ng", Default: "ng"}
	nameSNG         = cvar.Var{Name: "tp_name_sng", Default: "sng"}
	nameGL          = cvar.Var{Name: "tp_name_gl", Default: "gl"}
	nameRL          = cvar.Var{Name: "tp_name_rl", Default: "rl"}
	nameLG          = cvar.Var{Name: "tp_name_lg", Default: "lg"}
	nameArmorTypeRA = cvar.Var{Name: "tp_name_armortype_ra", Default: "r"}
	nameArmorTypeYA = cvar.Var{Name: "tp_name_armortype_ya", Default: "y"}
	nameArmorTypeGA = cvar.Var{Name: "tp_name_armortype_ga", Default: "g"}
	nameRA          = cvar.Var{Name: "tp_name_ra", Default: "ra"}
	nameYA          = cvar.Var{Name: "tp_name_ya", Default: "ya"}
	nameGA          = cvar.Var{Name: "tp_name_ga", Default: "ga"}
	nameQuad        = cvar.Var{Name: "tp_name_quad", Default: "quad"}
	namePent        = cvar.Var{Name: "tp_name_pent", Default: "pent"}
	nameRing        = cvar.Var{Name: "tp_name_ring", Default: "ring"}
	nameSuit        = cvar.Var{Name: "tp_name_suit", Default: "suit"}
	nameShells      = cvar.Var{Name: "tp_name_shells", Default: "shells"}
	nameNails       = cvar.Var{Name: "tp_name_nails", Default: "nails"}
	nameRockets     = cvar.Var{Name: "tp_name_rockets", Default: "rockets"}
	nameCells       = cvar.Var{Name: "tp_name_cells", Default: "cells"}
	nameMH          = cvar.Var{Name: "tp_name_mh", Default: "mega"}
	nameHealth      = cvar.Var{Name: "tp_name_health", Default: "health"}
	nameArmor       = cvar.Var{Name: "tp_name_armor", Default: "armor"}
	nameWeapon      = cvar.Var{Name: "tp_name_weapon", Default: "weapon"}
	nameBackpack    = cvar.Var{Name: "tp_name_backpack", Default: "pack"}
	nameFlag        = cvar.Var{Name: "tp_name_flag", Default: "flag"}
	nameSentry      = cvar.Var{Name: "tp_name_sentry", Default: "sentry gun"}
	nameDisp        = cvar.Var{Name: "tp_name_disp", Default: "dispenser"}
	nameRune1       = cvar.Var{Name: "tp_name_rune1", Default: "resistance rune"}
	nameRune2       = cvar.Var{Name: "tp_name_rune2", Default: "strength rune"}
	nameRune3       = cvar.Var{Name: "tp_name_rune3", Default: "haste rune"}
	nameRune4       = cvar.Var{Name: "tp_name_rune4", Default: "regeneration rune"}
	nameTeammate    = cvar.Var{Name: "tp_name_teammate", Default: ""}
	nameEnemy       = cvar.Var{Name: "tp_name_enemy", Default: "enemy"}
	nameEyes        = cvar.Var{Name: "tp_name_eyes", Default: "eyes"}
	nameQuaded      = cvar.Var{Name: "tp_name_quaded", Default: "quaded"}
	namePented      = cvar.Var{Name: "tp_name_pented", Default: "pented"}
	nameNothing     = cvar.Var{Name: "tp_name_nothing", Default: "nothing"}
	nameSomeplace   = cvar.Var{Name: "tp_name_someplace", Default: "someplace"}
	nameAt          = cvar.Var{Name: "tp_name_at", Default: "at"}
	nameNone        = cvar.Var{Name: "tp_name_none", Default: ""}
	nameSeparator   = cvar.Var{Name: "tp_name_separator", Default: "/"}
	weaponOrder     = cvar.Var{Name: "tp_weapon_order", Default: "78654321"}

	nameStatusGreen  = cvar.Var{Name: "tp_name_status_green", Default: "$G"}
	nameStatusYellow = cvar.Var{Name: "tp_name_status_yellow", Default: "$Y"}
	nameStatusRed    = cvar.Var{Name: "tp_name_status_red", Default: "$R"}
	nameStatusBlue   = cvar.Var{Name: "tp_name_status_blue", Default: "$B"}

	needRA      = cvar.Var{Name: "tp_need_ra", Default: "50"}
	needYA      = cvar.Var{Name: "tp_need_ya", Default: "50"}
	needGA      = cvar.Var{Name: "tp_need_ga", Default: "50"}
	needHealth  = cvar.Var{Name: "tp_need_health", Default: "50"}
	needWeapon  = cvar.Var{Name: "tp_need_weapon", Default: "35687"}
	needRL      = cvar.Var{Name: "tp_need_rl", Default: "1"}
	needRockets = cvar.Var{Name: "tp_need_rockets", Default: "5"}
	needCells   = cvar.Var{Name: "tp_need_cells", Default: "20"}
	needNails   = cvar.Var{Name: "tp_need_nails", Default: "40"}
	needShells  = cvar.Var{Name: "tp_need_shells", Default: "10"}
)

const (
	pointItem     = 1
	pointPowerup  = 2
	pointTeammate = 3
	pointEnemy    = 4
)

const tookExpireTime = 15
const pointExpireTime = tookExpireTime

const maxLocName = 64

// this structure is cleared after entering a new map
type teamVars struct {
	health           int
	items            int
	oldItems         int
	activeWeapon     int
	statFrameCounts  [protocol.MaxStats]int
	deathTriggerTime float64
	lastDeathLoc     string // maxLocName
	tookName         string // 32
	tookLoc          string // maxLocName
	tookTime         float64
	pointTime        float64 // real time for which the point item and loc are valid
	pointName        string  // 32
	pointLoc         string  // maxLocName
	pointType        int
	nearestItemLoc   string // maxLocName
	lastReportedLoc  string // maxLocName
	lastDropTime     float64
	lastDropLoc      string // maxLocName
	lastTriggerMatch string // 256

	numEnemies        int
	numFriendlies     int
	lastNumEnemies    int
	lastNumFriendlies int

	enemyPowerups     int
	enemyPowerupsTime float64
}

const (
	fpdNoForceSkin  = 256
	fpdNoForceColor = 512
	fpdLimitPitch   = 1 << 14
	fpdLimitYaw     = 1 << 15
)

func (c *Client) playerName() string {
	return c.Game.Players[c.Game.PlayerNum].userInfo.Value("name")
}

func (c *Client) playerTeam() string {
	return c.Game.Players[c.Game.PlayerNum].Team
}

// CountPlayers is the number of players in the game, spectators aside.
func (c *Client) CountPlayers() int {
	count := 0

	for i := range protocol.MaxClients {
		if c.Game.Players[i].Name != "" && c.Game.Players[i].Spectator == 0 {
			count++
		}
	}
	return count
}

func mapName() string {
	return MapName.String()
}

func (c *Client) teamplayNewMap() {
	c.teamVars = teamVars{}
	c.findModelNumbers()

	level := mapName()
	if level != c.lastMap { // map name has changed
		c.clearLocs() // clear loc file
		if loadLocs.Float() != 0 && c.Game.deathmatch != 0 && !c.Session.DemoPlayback {
			if !c.loadLocFile(fmt.Sprintf("%s.loc", level), true) {
				if group, system := c.MapGroupName(level); group != "" && !system {
					c.loadLocFile(fmt.Sprintf("%s.loc", group), true)
				}
			}
			c.lastMap = qtext.Truncate(level, qtext.MaxQPath)
		} else {
			c.lastMap = ""
		}
	}
	c.execTrigger("f_newmap")
	c.ignoreResetFloodList()
}

/*
returns a combination of these values:
0 -- unknown (probably generated by the server)
1 -- normal
2 -- team message
4 -- spectator
8 -- spec team message
Note that sometimes we can't be sure who really sent the message,  e.g. when there's a
player "unnamed" in your team and "(unnamed)" in the enemy team. The result will be 3 (1+2)
*/
func (c *Client) categorizeMessage(s string, offset *int) int {
	var msgLen, length, flags, trackNum int
	var player *Player
	var name, team string

	trackNum = -1
	if c.Game.Spectator != 0 {
		trackNum = c.TrackNum()
	}
	if c.Game.Spectator != 0 && trackNum != -1 {
		team = c.Game.Players[trackNum].Team
	} else if c.Game.Spectator == 0 {
		team = c.Game.Players[c.Game.PlayerNum].Team
	} else {
		team = ""
	}

	flags = 0
	*offset = 0
	if msgLen = len(s); msgLen == 0 {
		return 0
	}

	for i := range protocol.MaxClients {
		player = &c.Game.Players[i]
		if player.Name == "" {
			continue
		}
		name = player.userInfo.Value("name")
		length = qtext.Bound(0, len(name), 31)
		// check messagemode1
		if length+2 <= msgLen && s[length] == ':' && s[length+1] == ' ' && name[:length] == s[:length] {
			if player.Spectator != 0 {
				flags |= 4
			} else {
				flags |= 1
			}
			*offset = length + 2
		} else if s[0] == '(' && length+4 <= msgLen && s[length+1:length+4] == "): " && name[:length] == s[1:1+length] &&
			(c.Game.Spectator == 0 || trackNum != -1) { // check messagemode2
			// no team messages in teamplay 0, except for our own
			if i == c.Game.PlayerNum || (c.Game.Teamplay != 0 && team == player.Team) {
				flags |= 2
			}
			*offset = length + 4
		} else if c.Game.Spectator != 0 && strings.HasPrefix(s, "[SPEC] ") && player.Spectator != 0 &&
			length+9 <= msgLen && s[length+7] == ':' && s[length+8] == ' ' && name[:length] == s[7:7+length] { // check spec mm2
			flags |= 8
			*offset = length + 9
		}
	}
	return flags
}

// RegisterTeamplay registers the variables, commands and macros of the team
// messages.
func (c *Client) RegisterTeamplay() {
	// the callback reads these variables back, which their literals cannot name
	for _, v := range []*cvar.Var{&teamSkin, &enemySkin, &teamQuadSkin, &enemyQuadSkin, &teamPentSkin, &enemyPentSkin, &teamBothSkin, &enemyBothSkin} {
		v.PostChange = c.skinForcingChanged
	}

	c.addMacros()

	cvar.SetGroup(cvar.GroupChat)
	cvar.Register(&funChars)
	cvar.Register(&parseSay)
	cvar.Register(&noFake)

	cvar.SetGroup(cvar.GroupSkin)
	cvar.Register(&enemyBothSkin)
	cvar.Register(&teamBothSkin)
	cvar.Register(&enemyPentSkin)
	cvar.Register(&teamPentSkin)
	cvar.Register(&enemyQuadSkin)
	cvar.Register(&teamQuadSkin)
	cvar.Register(&enemySkin)
	cvar.Register(&teamSkin)

	cvar.SetGroup(cvar.GroupCommunication)
	cvar.Register(&useTriggers)
	cvar.Register(&useMsgTriggers)
	cvar.Register(&forceTriggers)
	cvar.Register(&loadLocs)
	cvar.Register(&soundTrigger)
	cvar.Register(&weaponOrder)
	cvar.Register(&NameShort)

	cvar.SetGroup(cvar.GroupItemNames)
	cvar.Register(&nameSeparator)
	cvar.Register(&nameNone)
	cvar.Register(&nameNothing)
	cvar.Register(&nameAt)
	cvar.Register(&nameSomeplace)

	cvar.Register(&nameStatusBlue)
	cvar.Register(&nameStatusRed)
	cvar.Register(&nameStatusYellow)
	cvar.Register(&nameStatusGreen)

	cvar.Register(&namePented)
	cvar.Register(&nameQuaded)
	cvar.Register(&nameEyes)
	cvar.Register(&nameEnemy)
	cvar.Register(&nameTeammate)
	cvar.Register(&nameDisp)
	cvar.Register(&nameSentry)
	cvar.Register(&nameRune4)
	cvar.Register(&nameRune3)
	cvar.Register(&nameRune2)
	cvar.Register(&nameRune1)
	cvar.Register(&nameFlag)
	cvar.Register(&nameBackpack)
	cvar.Register(&nameWeapon)
	cvar.Register(&nameArmor)
	cvar.Register(&nameHealth)
	cvar.Register(&nameMH)
	cvar.Register(&nameSuit)
	cvar.Register(&nameRing)
	cvar.Register(&namePent)
	cvar.Register(&nameQuad)
	cvar.Register(&nameCells)
	cvar.Register(&nameRockets)
	cvar.Register(&nameNails)
	cvar.Register(&nameShells)
	cvar.Register(&nameArmorTypeRA)
	cvar.Register(&nameArmorTypeYA)
	cvar.Register(&nameArmorTypeGA)
	cvar.Register(&nameRA)
	cvar.Register(&nameYA)
	cvar.Register(&nameGA)
	cvar.Register(&nameLG)
	cvar.Register(&nameRL)
	cvar.Register(&nameGL)
	cvar.Register(&nameSNG)
	cvar.Register(&nameNG)
	cvar.Register(&nameSSG)
	cvar.Register(&nameSG)
	cvar.Register(&nameAxe)

	cvar.SetGroup(cvar.GroupItemNeed)
	cvar.Register(&needHealth)
	cvar.Register(&needCells)
	cvar.Register(&needRockets)
	cvar.Register(&needNails)
	cvar.Register(&needShells)
	cvar.Register(&needRA)
	cvar.Register(&needYA)
	cvar.Register(&needGA)
	cvar.Register(&needWeapon)
	cvar.Register(&needRL)

	cvar.ResetGroup()

	cmd.AddCommand("loadloc", c.loadLocFileCommand)
	cmd.AddCommand("filter", c.msgFilterCommand)
	cmd.AddCommand("msg_trigger", c.msgTriggerCommand)
	cmd.AddCommand("teamcolor", c.teamColorCommand)
	cmd.AddCommand("enemycolor", c.enemyColorCommand)
	cmd.AddCommand("tp_took", c.tookCommand)
	cmd.AddCommand("tp_pickup", c.pickupCommand)
	cmd.AddCommand("tp_point", c.pointCommand)
}

func (c *Client) shutdownTeamplay() {
	c.clearLocs()
}
