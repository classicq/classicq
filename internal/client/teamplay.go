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
	"time"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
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

/********************************** TRIGGERS **********************************/

type fTrigger struct {
	name     string
	teamplay bool
}

var fTriggers = []fTrigger{
	{"f_newmap", false},
	{"f_spawn", false},
	{"f_mapend", false},
	{"f_reloadstart", false},
	{"f_reloadend", false},

	{"f_weaponchange", false},

	{"f_took", true},
	{"f_respawn", true},
	{"f_death", true},
	{"f_flagdeath", true},
}

var numFTriggers = len(fTriggers)

func (c *Client) execTrigger(trigger string) {
	var i, j, numteammates int
	var alias *cmd.Alias

	if useTriggers.Float() == 0 || c.Session.DemoPlayback || c.Game.Spectator != 0 {
		return
	}

	for i = 0; i < numFTriggers; i++ {
		if fTriggers[i].name == trigger {
			break
		}
	}
	if i == numFTriggers {
		sys.Fatalf("Unknown f_trigger \"%s\"", trigger)
	}

	if fTriggers[i].teamplay && forceTriggers.Float() == 0 {
		if c.Game.Teamplay == 0 {
			return
		}

		numteammates = 0
		for j = 0; j < protocol.MaxClients; j++ {
			if c.Game.Players[j].Name != "" && c.Game.Players[j].Spectator == 0 && j != c.Game.PlayerNum {
				if c.Game.Players[j].Team == c.Game.Players[c.Game.PlayerNum].Team {
					numteammates++
				}
			}
		}

		if numteammates == 0 {
			return
		}
	}

	if alias = cmd.FindAlias(trigger); alias != nil {
		if c.allowFTrigger(trigger) {
			cmd.MainBuffer.AddText(fmt.Sprintf("%s\n", alias.Value))
		}
	}
}

/*********************************** MACROS ***********************************/

const maxMacroValue = 256

// the "separator, then the name" step the item macros repeat
func (c *Client) macroAppend(name string) {
	if c.macroBuf != "" {
		c.macroBuf = qtext.Append(c.macroBuf, nameSeparator.String(), maxMacroValue)
	}
	c.macroBuf = qtext.Append(c.macroBuf, name, maxMacroValue)
}

func macroQuote() string {
	return "\""
}

func (c *Client) macroLatency() string {
	c.macroBuf = qtext.Snprintf(maxMacroValue, "%d", qmath.Rint(float64(c.Session.latency*1000)))
	return c.macroBuf
}

func (c *Client) macroHealth() string {
	c.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatHealth])
	return c.macroBuf
}

func (c *Client) macroArmor() string {
	c.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatArmor])
	return c.macroBuf
}

func (c *Client) macroShells() string {
	c.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatShells])
	return c.macroBuf
}

func (c *Client) macroNails() string {
	c.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatNails])
	return c.macroBuf
}

func (c *Client) macroRockets() string {
	c.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatRockets])
	return c.macroBuf
}

func (c *Client) macroCells() string {
	c.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatCells])
	return c.macroBuf
}

func (c *Client) macroAmmo() string {
	c.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatAmmo])
	return c.macroBuf
}

func weaponNumToString(num int) string {
	switch num {
	case protocol.ItemAxe:
		return nameAxe.String()
	case protocol.ItemShotgun:
		return nameSG.String()
	case protocol.ItemSuperShotgun:
		return nameSSG.String()
	case protocol.ItemNailgun:
		return nameNG.String()
	case protocol.ItemSuperNailgun:
		return nameSNG.String()
	case protocol.ItemGrenadeLauncher:
		return nameGL.String()
	case protocol.ItemRocketLauncher:
		return nameRL.String()
	case protocol.ItemLightning:
		return nameLG.String()
	default:
		return nameNone.String()
	}
}

func (c *Client) macroWeapon() string {
	return weaponNumToString(c.Game.Stats[protocol.StatActiveWeapon])
}

func (c *Client) macroWeaponAndAmmo() string {
	weapon := c.macroWeapon()
	c.macroBuf = qtext.Snprintf(maxMacroValue, "%s:%s", weapon, c.macroAmmo())
	return c.macroBuf
}

func (c *Client) macroWeaponNum() string {
	switch c.Game.Stats[protocol.StatActiveWeapon] {

	case protocol.ItemAxe:
		return "1"
	case protocol.ItemShotgun:
		return "2"
	case protocol.ItemSuperShotgun:
		return "3"
	case protocol.ItemNailgun:
		return "4"
	case protocol.ItemSuperNailgun:
		return "5"
	case protocol.ItemGrenadeLauncher:
		return "6"
	case protocol.ItemRocketLauncher:
		return "7"
	case protocol.ItemLightning:
		return "8"
	default:
		return "0"
	}
}

func (c *Client) bestWeapon() int {
	var i int
	t := []string{weaponOrder.String(), "78654321"}

	for _, s := range t {
		for i = 0; i < len(s); i++ {
			switch s[i] {
			case '1':
				if c.Game.Stats[protocol.StatItems]&protocol.ItemAxe != 0 {
					return protocol.ItemAxe
				}
			case '2':
				if c.Game.Stats[protocol.StatItems]&protocol.ItemShotgun != 0 {
					return protocol.ItemShotgun
				}
			case '3':
				if c.Game.Stats[protocol.StatItems]&protocol.ItemSuperShotgun != 0 {
					return protocol.ItemSuperShotgun
				}
			case '4':
				if c.Game.Stats[protocol.StatItems]&protocol.ItemNailgun != 0 {
					return protocol.ItemNailgun
				}
			case '5':
				if c.Game.Stats[protocol.StatItems]&protocol.ItemSuperNailgun != 0 {
					return protocol.ItemSuperNailgun
				}
			case '6':
				if c.Game.Stats[protocol.StatItems]&protocol.ItemGrenadeLauncher != 0 {
					return protocol.ItemGrenadeLauncher
				}
			case '7':
				if c.Game.Stats[protocol.StatItems]&protocol.ItemRocketLauncher != 0 {
					return protocol.ItemRocketLauncher
				}
			case '8':
				if c.Game.Stats[protocol.StatItems]&protocol.ItemLightning != 0 {
					return protocol.ItemLightning
				}
			}
		}
	}
	return 0
}

func (c *Client) macroBestWeapon() string {
	switch c.bestWeapon() {
	case protocol.ItemAxe:
		return nameAxe.String()
	case protocol.ItemShotgun:
		return nameSG.String()
	case protocol.ItemSuperShotgun:
		return nameSSG.String()
	case protocol.ItemNailgun:
		return nameNG.String()
	case protocol.ItemSuperNailgun:
		return nameSNG.String()
	case protocol.ItemGrenadeLauncher:
		return nameGL.String()
	case protocol.ItemRocketLauncher:
		return nameRL.String()
	case protocol.ItemLightning:
		return nameLG.String()
	default:
		return nameNone.String()
	}
}

func (c *Client) macroBestAmmo() string {
	switch c.bestWeapon() {
	case protocol.ItemShotgun, protocol.ItemSuperShotgun:
		c.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatShells])
		return c.macroBuf

	case protocol.ItemNailgun, protocol.ItemSuperNailgun:
		c.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatNails])
		return c.macroBuf

	case protocol.ItemGrenadeLauncher, protocol.ItemRocketLauncher:
		c.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatRockets])
		return c.macroBuf

	case protocol.ItemLightning:
		c.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatCells])
		return c.macroBuf

	default:
		return "0"
	}
}

// needed for %b parsing
func (c *Client) macroBestWeaponAndAmmo() string {
	weapon := c.macroBestWeapon()
	c.macroBuf = qtext.Snprintf(maxMacroValue, "%s:%s", weapon, c.macroBestAmmo())
	return c.macroBuf
}

func (c *Client) macroArmorType() string {
	if c.Game.Stats[protocol.StatItems]&protocol.ItemArmor1 != 0 {
		return nameArmorTypeGA.String()
	} else if c.Game.Stats[protocol.StatItems]&protocol.ItemArmor2 != 0 {
		return nameArmorTypeYA.String()
	} else if c.Game.Stats[protocol.StatItems]&protocol.ItemArmor3 != 0 {
		return nameArmorTypeRA.String()
	} else {
		return nameNone.String()
	}
}

func (c *Client) macroPowerups() string {
	var effects int

	c.macroBuf = ""

	if c.Game.Stats[protocol.StatItems]&protocol.ItemQuad != 0 {
		c.macroBuf = qtext.Truncate(nameQuad.String(), maxMacroValue)
	}

	if c.Game.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		c.macroAppend(namePent.String())
	}

	if c.Game.Stats[protocol.StatItems]&protocol.ItemInvisibility != 0 {
		c.macroAppend(nameRing.String())
	}

	effects = c.Game.Frames[c.Game.ParseCount&protocol.UpdateMask].Players[c.Game.PlayerNum].effects
	if effects&(effectFlag1|effectFlag2) != 0 /* CTF */ ||
		(c.Game.TeamFortress && c.Game.Stats[protocol.StatItems]&(protocol.ItemKey1|protocol.ItemKey2) != 0) /* TF */ {
		c.macroAppend(nameFlag.String())
	}

	if c.macroBuf == "" {
		c.macroBuf = qtext.Truncate(nameNone.String(), maxMacroValue)
	}

	return c.macroBuf
}

func (c *Client) macroLocation() string {
	c.teamVars.lastReportedLoc = qtext.Truncate(c.locationName(c.Game.simOrigin), maxLocName)
	return c.teamVars.lastReportedLoc
}

func (c *Client) macroLastDeath() string {
	if c.teamVars.deathTriggerTime != 0 {
		return c.teamVars.lastDeathLoc
	}
	return nameSomeplace.String()
}

func (c *Client) macroLastLocation() string {
	if c.teamVars.deathTriggerTime != 0 && c.Session.RealTime-c.teamVars.deathTriggerTime <= 5 {
		c.teamVars.lastReportedLoc = qtext.Truncate(c.teamVars.lastDeathLoc, maxLocName)
	} else {
		c.teamVars.lastReportedLoc = qtext.Truncate(c.locationName(c.Game.simOrigin), maxLocName)
	}
	return c.teamVars.lastReportedLoc
}

func (c *Client) macroLastReportedLoc() string {
	if c.teamVars.lastReportedLoc == "" {
		return nameSomeplace.String()
	}
	return c.teamVars.lastReportedLoc
}

func (c *Client) macroTime() string {
	c.macroBuf = time.Now().Format("15:04")
	return c.macroBuf
}

func (c *Client) macroDate() string {
	c.macroBuf = time.Now().Format("02.01.06")
	return c.macroBuf
}

// returns the last item picked up
func (c *Client) macroTook() string {
	if c.teamVars.tookTime == 0 || c.Session.RealTime > c.teamVars.tookTime+tookExpireTime {
		c.macroBuf = qtext.Truncate(nameNothing.String(), maxMacroValue)
	} else {
		c.macroBuf = qtext.Truncate(c.teamVars.tookName, maxMacroValue)
	}
	return c.macroBuf
}

// returns location of the last item picked up
func (c *Client) macroTookLoc() string {
	if c.teamVars.tookTime == 0 || c.Session.RealTime > c.teamVars.tookTime+tookExpireTime {
		c.macroBuf = qtext.Truncate(nameSomeplace.String(), maxMacroValue)
	} else {
		c.macroBuf = qtext.Truncate(c.teamVars.tookLoc, maxMacroValue)
	}
	return c.macroBuf
}

// %i macro - last item picked up in "name at location" style
func (c *Client) macroTookAtLoc() string {
	if c.teamVars.tookTime == 0 || c.Session.RealTime > c.teamVars.tookTime+tookExpireTime {
		c.macroBuf = qtext.Truncate(nameNothing.String(), maxMacroValue)
	} else {
		c.macroBuf = qtext.Truncate(fmt.Sprintf("%s %s %s", c.teamVars.tookName, nameAt.String(), c.teamVars.tookLoc), maxMacroValue)
	}
	return c.macroBuf
}

// pointing calculations are CPU expensive, so the results are cached
// in vars.pointname & vars.pointloc
func (c *Client) macroPointName() string {
	c.findPoint()
	return c.teamVars.pointName
}

func (c *Client) macroPointLocation() string {
	c.findPoint()
	if c.teamVars.pointLoc != "" {
		return c.teamVars.pointLoc
	}
	return c.macroLocation()
}

func (c *Client) macroLastPointAtLoc() string {
	if c.teamVars.pointTime == 0 || c.Session.RealTime-c.teamVars.pointTime > pointExpireTime {
		c.macroBuf = qtext.Truncate(nameNothing.String(), maxMacroValue)
	} else {
		loc := c.teamVars.pointLoc
		if loc == "" {
			loc = c.macroLocation()
		}
		c.macroBuf = qtext.Snprintf(maxMacroValue, "%s %s %s", c.teamVars.pointName, nameAt.String(), loc)
	}
	return c.macroBuf
}

func (c *Client) macroPointNameAtLocation() string {
	c.findPoint()
	return c.macroLastPointAtLoc()
}

func (c *Client) macroWeapons() string {
	c.macroBuf = ""

	if c.Game.Stats[protocol.StatItems]&protocol.ItemLightning != 0 {
		c.macroBuf = qtext.Truncate(nameLG.String(), maxMacroValue)
	}

	if c.Game.Stats[protocol.StatItems]&protocol.ItemRocketLauncher != 0 {
		c.macroAppend(nameRL.String())
	}
	if c.Game.Stats[protocol.StatItems]&protocol.ItemGrenadeLauncher != 0 {
		c.macroAppend(nameGL.String())
	}
	if c.Game.Stats[protocol.StatItems]&protocol.ItemSuperNailgun != 0 {
		c.macroAppend(nameSNG.String())
	}
	if c.Game.Stats[protocol.StatItems]&protocol.ItemNailgun != 0 {
		c.macroAppend(nameNG.String())
	}
	if c.Game.Stats[protocol.StatItems]&protocol.ItemSuperShotgun != 0 {
		c.macroAppend(nameSSG.String())
	}
	if c.Game.Stats[protocol.StatItems]&protocol.ItemShotgun != 0 {
		c.macroAppend(nameSG.String())
	}
	if c.Game.Stats[protocol.StatItems]&protocol.ItemAxe != 0 {
		c.macroAppend(nameAxe.String())
	}

	if c.macroBuf == "" {
		c.macroBuf = qtext.Truncate(nameNone.String(), maxMacroValue)
	}

	return c.macroBuf
}

func (c *Client) skinToTFSkin(myskin string) string {
	if !c.Game.TeamFortress || c.Game.Spectator != 0 || qtext.CompareFoldN(myskin, "tf_", 3) != 0 {
		c.macroBuf = qtext.Truncate(myskin, maxMacroValue)
	} else {
		if qtext.CompareFold(myskin, "tf_demo") == 0 {
			c.macroBuf = qtext.Truncate("demoman", maxMacroValue)
		} else if qtext.CompareFold(myskin, "tf_eng") == 0 {
			c.macroBuf = qtext.Truncate("engineer", maxMacroValue)
		} else if qtext.CompareFold(myskin, "tf_snipe") == 0 {
			c.macroBuf = qtext.Truncate("sniper", maxMacroValue)
		} else if qtext.CompareFold(myskin, "tf_sold") == 0 {
			c.macroBuf = qtext.Truncate("soldier", maxMacroValue)
		} else {
			c.macroBuf = qtext.Truncate(myskin[3:], maxMacroValue)
		}
	}
	return c.macroBuf
}

func (c *Client) macroTFSkin() string {
	return c.skinToTFSkin(protocol.InfoValue(c.Game.Players[c.Game.PlayerNum].userInfo, "skin"))
}

func (c *Client) macroLastDrop() string {
	if c.teamVars.lastDropTime != 0 {
		return c.teamVars.lastDropLoc
	} else {
		return nameSomeplace.String()
	}
}

func (c *Client) macroLastTriggerMatch() string {
	return c.teamVars.lastTriggerMatch
}

func (c *Client) macroLastDropTime() string {
	if c.teamVars.lastDropTime != 0 {
		c.macroBuf = qtext.Snprintf(32, "%d", int(c.Session.RealTime-c.teamVars.lastDropTime))
	} else {
		c.macroBuf = qtext.Snprintf(32, "%d", -1)
	}
	return c.macroBuf
}

func (c *Client) macroNeed() string {
	var i, weapon int
	var needammo string
	var haveammo bool

	c.macroBuf = ""

	// check armor
	if (c.Game.Stats[protocol.StatItems]&protocol.ItemArmor1 != 0 && float32(c.Game.Stats[protocol.StatArmor]) < needGA.Float()) ||
		(c.Game.Stats[protocol.StatItems]&protocol.ItemArmor2 != 0 && float32(c.Game.Stats[protocol.StatArmor]) < needYA.Float()) ||
		(c.Game.Stats[protocol.StatItems]&protocol.ItemArmor3 != 0 && float32(c.Game.Stats[protocol.StatArmor]) < needRA.Float()) ||
		(c.Game.Stats[protocol.StatItems]&(protocol.ItemArmor1|protocol.ItemArmor2|protocol.ItemArmor3) == 0 &&
			(needGA.Float() != 0 || needYA.Float() != 0 || needRA.Float() != 0)) {
		c.macroBuf = qtext.Truncate(nameArmor.String(), maxMacroValue)
	}

	// check health
	if needHealth.Float() != 0 && float32(c.Game.Stats[protocol.StatHealth]) < needHealth.Float() {
		c.macroAppend(nameHealth.String())
	}

	if c.Game.TeamFortress {
		if float32(c.Game.Stats[protocol.StatRockets]) < needRockets.Float() {
			c.macroAppend(nameRockets.String())
		}
		if float32(c.Game.Stats[protocol.StatShells]) < needShells.Float() {
			c.macroAppend(nameShells.String())
		}
		if float32(c.Game.Stats[protocol.StatNails]) < needNails.Float() {
			c.macroAppend(nameNails.String())
		}
		if float32(c.Game.Stats[protocol.StatCells]) < needCells.Float() {
			c.macroAppend(nameCells.String())
		}
		goto done
	}
	// check weapon
	weapon = 0
	for i = len(needWeapon.String()) - 1; i >= 0; i-- {
		switch needWeapon.String()[i] {
		case '2':
			if c.Game.Stats[protocol.StatItems]&protocol.ItemShotgun != 0 {
				weapon = 2
			}
		case '3':
			if c.Game.Stats[protocol.StatItems]&protocol.ItemSuperShotgun != 0 {
				weapon = 3
			}
		case '4':
			if c.Game.Stats[protocol.StatItems]&protocol.ItemNailgun != 0 {
				weapon = 4
			}
		case '5':
			if c.Game.Stats[protocol.StatItems]&protocol.ItemSuperNailgun != 0 {
				weapon = 5
			}
		case '6':
			if c.Game.Stats[protocol.StatItems]&protocol.ItemGrenadeLauncher != 0 {
				weapon = 6
			}
		case '7':
			if c.Game.Stats[protocol.StatItems]&protocol.ItemRocketLauncher != 0 {
				weapon = 7
			}
		case '8':
			if c.Game.Stats[protocol.StatItems]&protocol.ItemLightning != 0 {
				weapon = 8
			}
		}
		if weapon != 0 {
			break
		}
	}

	if weapon == 0 {
		c.macroAppend(nameWeapon.String())
	} else {
		if needRL.Float() != 0 && c.Game.Stats[protocol.StatItems]&protocol.ItemRocketLauncher == 0 {
			c.macroAppend(nameRL.String())
		}

		switch weapon {
		case 2, 3:
			if float32(c.Game.Stats[protocol.StatShells]) < needShells.Float() {
				needammo = nameShells.String()
				haveammo = true
			}
		case 4, 5:
			if float32(c.Game.Stats[protocol.StatNails]) < needNails.Float() {
				needammo = nameNails.String()
				haveammo = true
			}
		case 6, 7:
			if float32(c.Game.Stats[protocol.StatRockets]) < needRockets.Float() {
				needammo = nameRockets.String()
				haveammo = true
			}
		case 8:
			if float32(c.Game.Stats[protocol.StatCells]) < needCells.Float() {
				needammo = nameCells.String()
				haveammo = true
			}
		}

		if haveammo {
			c.macroAppend(needammo)
		}
	}

done:
	if c.macroBuf == "" {
		c.macroBuf = qtext.Truncate(nameNothing.String(), maxMacroValue)
	}

	return c.macroBuf
}

func (c *Client) macroPointLED() string {
	c.findPoint()

	if c.teamVars.pointType == pointEnemy {
		return nameStatusRed.String()
	} else if c.teamVars.pointType == pointTeammate {
		return nameStatusGreen.String()
	} else if c.teamVars.pointType == pointPowerup {
		return nameStatusYellow.String()
	} else { // pointItem
		return nameStatusBlue.String()
	}
}

func (c *Client) macroMyStatusLED() string {
	var count int
	var saveNeedRL float32
	var s string
	var saveSeparator string
	const separator = "/"

	saveNeedRL = needRL.Float()
	saveSeparator = nameSeparator.String()
	needRL.SetFloatRaw(0)
	nameSeparator.SetStringRaw(separator)
	s = c.macroNeed()
	needRL.SetFloatRaw(saveNeedRL)
	nameSeparator.SetStringRaw(saveSeparator)

	if s == nameNothing.String() {
		count = 0
	} else {
		count = 1
		for i := 0; i < len(s); i++ {
			if s[i] == separator[0] {
				count++
			}
		}
	}

	if count == 0 {
		c.macroBuf = qtext.Snprintf(maxMacroValue, "%s", nameStatusGreen.String())
	} else if count <= 1 {
		c.macroBuf = qtext.Snprintf(maxMacroValue, "%s", nameStatusYellow.String())
	} else {
		c.macroBuf = qtext.Snprintf(maxMacroValue, "%s", nameStatusRed.String())
	}

	return c.macroBuf
}

func (c *Client) macroEnemyStatusLED() string {
	c.countNearbyPlayers(false)
	if c.teamVars.numEnemies == 0 {
		c.macroBuf = qtext.Snprintf(maxMacroValue, "\xffl%s\xff", nameStatusGreen.String())
	} else if c.teamVars.numEnemies <= c.teamVars.numFriendlies {
		c.macroBuf = qtext.Snprintf(maxMacroValue, "\xffl%s\xff", nameStatusYellow.String())
	} else {
		c.macroBuf = qtext.Snprintf(maxMacroValue, "\xffl%s\xff", nameStatusRed.String())
	}

	c.suppress = true
	return c.macroBuf
}

const (
	seenPent = 1
	seenQuad = 2
	seenRing = 4
)

func (c *Client) macroLastSeenPowerup() string {
	if c.teamVars.enemyPowerupsTime == 0 || c.Session.RealTime-c.teamVars.enemyPowerupsTime > 5 {
		c.macroBuf = qtext.Truncate(nameQuad.String(), maxMacroValue)
	} else {
		c.macroBuf = ""
		if c.teamVars.enemyPowerups&seenQuad != 0 {
			c.macroBuf = qtext.Append(c.macroBuf, nameQuad.String(), maxMacroValue)
		}
		if c.teamVars.enemyPowerups&seenPent != 0 {
			c.macroAppend(namePent.String())
		}
		if c.teamVars.enemyPowerups&seenRing != 0 {
			c.macroAppend(nameRing.String())
		}
	}
	return c.macroBuf
}

// C trims the "\x7f!<player>\n" marker in place; the result goes back through buf
func (c *Client) suppressMessage(buf *string) bool {
	var length int

	if length = len(*buf); length < 4 {
		return false
	}

	s := (*buf)[length-4:]

	if s[0] == 0x7F && s[1] == '!' && s[3] == '\n' {
		*buf = (*buf)[:length-4] + "\n"
		return !c.Session.DemoPlayback && c.Game.Spectator == 0 && int(s[2])-'A' == c.Game.PlayerNum
	}

	return false
}

// strips the quotes and the hidden-text markers from buf and prints the
// visible part locally
func (c *Client) printHiddenMessage(buf *string) {
	var team, hide bool
	var dest []byte
	var length, offset, flags int
	var name string

	b := *buf
	if length = len(b); length == 0 {
		return
	}

	team = qtext.CompareFold("say_team", qtext.Argv(0)) == 0

	if length >= 2 && b[0] == '"' && b[length-1] == '"' {
		b = b[1 : length-1]
	}

	var out []byte
	for i := 0; i < len(b); i++ {
		ch := b[i]
		if ch == 0xff {
			hide = !hide
			if hide {
				if qtext.At(b, i+1) == 'z' {
					dest = append(dest, 'x')
				} else {
					dest = append(dest, 139)
				}
				i++
			}
		} else {
			if !hide {
				dest = append(dest, ch)
			}
			out = append(out, ch)
		}
	}
	*buf = string(out)

	if c.Session.DemoPlayback {
		return
	}

	name = protocol.InfoValue(c.Game.Players[c.Game.PlayerNum].userInfo, "name")
	if len(name) >= 32 {
		name = name[:31]
	}

	var msg string
	if team {
		msg = qtext.Snprintf(4096, "(%s): %s\n", name, parseFunChars(string(dest), true))
	} else {
		msg = qtext.Snprintf(4096, "%s: %s\n", name, parseFunChars(string(dest), true))
	}

	flags = c.categorizeMessage(msg, &offset)

	if flags == 2 {
		tail, ok := c.filterMessage(msg[offset:])
		msg = msg[:offset] + tail
		if !ok {
			return
		}
	}

	if chatSound.Float() != 0 {
		c.mixer.StartLocal("misc/talk.wav")
	}

	if noFake.Float() == 1 || (noFake.Float() == 2 && flags != 2) {
		m := []byte(msg)
		for i := range m {
			if m[i] == 0x0D || (m[i] == 0x0A && i+1 < len(m)) {
				m[i] = ' '
			}
		}
		msg = string(m)
	}

	console.Printf("%s", parseWhiteText(msg, team, offset))
}

func (c *Client) countNearbyPlayers(dead bool) {
	var i int
	var state *PlayerState
	var info *Player

	if c.Session.FrameCount == c.nearbyFrameCount {
		return
	}
	c.nearbyFrameCount = c.Session.FrameCount

	c.teamVars.numEnemies = 0
	c.teamVars.numFriendlies = 0

	if c.Game.Spectator == 0 && !dead {
		c.teamVars.numFriendlies++
	}

	if c.Game.oldParseCount == 0 || c.Game.ParseCount == 0 || c.Session.State < Active {
		return
	}

	for i = 0; i < protocol.MaxClients; i++ {
		state = &c.Game.Frames[c.Game.oldParseCount&protocol.UpdateMask].Players[i]
		info = &c.Game.Players[i]
		if i != c.Game.PlayerNum && state.MessageNum == c.Game.oldParseCount && info.Spectator == 0 && !IsDead(state.Frame) {
			if c.Game.Teamplay != 0 && info.Team == c.playerTeam() {
				c.teamVars.numFriendlies++
			} else {
				c.teamVars.numEnemies++
			}
		}
	}
}

func (c *Client) macroCountNearbyEnemyPlayers() string {
	c.countNearbyPlayers(false)
	c.macroBuf = fmt.Sprintf("\xffz%d\xff", c.teamVars.numEnemies)
	c.suppress = true
	return c.macroBuf
}

func (c *Client) macroCountLastNearbyEnemyPlayers() string {
	if c.teamVars.deathTriggerTime != 0 && c.Session.RealTime-c.teamVars.deathTriggerTime <= 5 {
		c.macroBuf = fmt.Sprintf("\xffz%d\xff", c.teamVars.lastNumEnemies)
	} else {
		c.countNearbyPlayers(false)
		c.macroBuf = fmt.Sprintf("\xffz%d\xff", c.teamVars.numEnemies)
	}
	c.suppress = true
	return c.macroBuf
}

func (c *Client) macroCountNearbyFriendlyPlayers() string {
	c.countNearbyPlayers(false)
	c.macroBuf = fmt.Sprintf("\xffz%d\xff", c.teamVars.numFriendlies)
	c.suppress = true
	return c.macroBuf
}

func (c *Client) macroCountLastNearbyFriendlyPlayers() string {
	if c.teamVars.deathTriggerTime != 0 && c.Session.RealTime-c.teamVars.deathTriggerTime <= 5 {
		c.macroBuf = fmt.Sprintf("\xffz%d\xff", c.teamVars.lastNumFriendlies)
	} else {
		c.countNearbyPlayers(false)
		c.macroBuf = fmt.Sprintf("\xffz%d\xff", c.teamVars.numFriendlies)
	}
	c.suppress = true
	return c.macroBuf
}

// Note: longer macro names like "armortype" must be defined
// _before_ the shorter ones like "armor" to be parsed properly
func (c *Client) addMacros() {
	teamplay := true /* Yeah, I should fix this up some day */

	cmd.AddMacro("qt", macroQuote)
	cmd.AddMacro("latency", c.macroLatency)
	cmd.AddMacro("time", c.macroTime)
	cmd.AddMacro("date", c.macroDate)

	cmd.AddMacroFlags("health", c.macroHealth, teamplay)
	cmd.AddMacroFlags("armortype", c.macroArmorType, teamplay)
	cmd.AddMacroFlags("armor", c.macroArmor, teamplay)

	cmd.AddMacroFlags("shells", c.macroShells, teamplay)
	cmd.AddMacroFlags("nails", c.macroNails, teamplay)
	cmd.AddMacroFlags("rockets", c.macroRockets, teamplay)
	cmd.AddMacroFlags("cells", c.macroCells, teamplay)

	cmd.AddMacro("weaponnum", c.macroWeaponNum)
	cmd.AddMacroFlags("weapons", c.macroWeapons, teamplay)
	cmd.AddMacro("weapon", c.macroWeapon)

	cmd.AddMacroFlags("ammo", c.macroAmmo, teamplay)

	cmd.AddMacroFlags("bestweapon", c.macroBestWeapon, teamplay)
	cmd.AddMacroFlags("bestammo", c.macroBestAmmo, teamplay)

	cmd.AddMacroFlags("powerups", c.macroPowerups, teamplay)

	cmd.AddMacroFlags("location", c.macroLocation, teamplay)
	cmd.AddMacroFlags("deathloc", c.macroLastDeath, teamplay)

	cmd.AddMacroFlags("tookatloc", c.macroTookAtLoc, teamplay)
	cmd.AddMacroFlags("tookloc", c.macroTookLoc, teamplay)
	cmd.AddMacroFlags("took", c.macroTook, teamplay)

	cmd.AddMacroFlags("pointatloc", c.macroPointNameAtLocation, teamplay)
	cmd.AddMacroFlags("pointloc", c.macroPointLocation, teamplay)
	cmd.AddMacroFlags("point", c.macroPointName, teamplay)

	cmd.AddMacroFlags("need", c.macroNeed, teamplay)

	cmd.AddMacroFlags("droploc", c.macroLastDrop, teamplay)
	cmd.AddMacroFlags("droptime", c.macroLastDropTime, teamplay)

	cmd.AddMacro("tf_skin", c.macroTFSkin)

	cmd.AddMacro("triggermatch", c.macroLastTriggerMatch)

	cmd.AddMacroFlags("ledpoint", c.macroPointLED, teamplay)
	cmd.AddMacroFlags("ledstatus", c.macroMyStatusLED, teamplay)
}

/********************** MACRO/FUNCHAR/WHITE TEXT PARSING **********************/

const maxMacroString = 2048

func parseWhiteText(s string, team bool, offset int) string {
	var out []byte

	parsewhite := whiteText.Float() == 1 || (whiteText.Float() == 2 && team)

	for p := 0; p < len(s); p++ {
		if parsewhite && s[p] == '{' && p >= offset {
			if p1 := strings.IndexByte(s[p+1:], '}'); p1 != -1 {
				p1 += p + 1
				out = append(out, s[p+1:p1]...)
				p = p1
				continue
			}
		}
		if s[p] != 10 && s[p] != 13 && !(p == 0 && (s[p] == 1 || s[p] == 2)) {
			out = append(out, s[p]|128) // convert to red
		} else {
			out = append(out, s[p])
		}
	}
	return string(out)
}

// Parses %a-like expressions
func (c *Client) parseMacroString(s string) string {
	var buf []byte
	var macroString string
	var mbuf string

	if parseSay.Float() == 0 {
		return s
	}

	c.suppress = false

	p := 0
	for p < len(s) && len(buf) < maxMacroString-1 {
		// check %[P], etc
		if s[p] == '%' && qtext.At(s, p+1) == '[' && qtext.At(s, p+2) != 0 && qtext.At(s, p+3) == ']' {
			switch s[p+2] {
			case 'a':
				macroString = c.macroArmorType()
				if macroString == nameNone.String() {
					macroString = "a"
				}
				if c.Game.Stats[protocol.StatArmor] < 30 {
					mbuf = qtext.Snprintf(maxMacroValue, "\x10%s:%d\x11", macroString, c.Game.Stats[protocol.StatArmor])
				} else {
					mbuf = qtext.Snprintf(maxMacroValue, "%s:%d", macroString, c.Game.Stats[protocol.StatArmor])
				}
				macroString = mbuf

			case 'h':
				if c.Game.Stats[protocol.StatHealth] >= 50 {
					c.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatHealth])
				} else {
					c.macroBuf = qtext.Snprintf(maxMacroValue, "\x10%d\x11", c.Game.Stats[protocol.StatHealth])
				}
				macroString = c.macroBuf

			case 'p', 'P':
				macroString = c.macroPowerups()
				if macroString != nameNone.String() {
					mbuf = qtext.Snprintf(maxMacroValue, "\x10%s\x11", macroString)
				} else {
					mbuf = ""
				}
				macroString = mbuf

			default:
				buf = append(buf, s[p])
				p++
				continue
			}
			if len(buf)+len(macroString) >= maxMacroString-1 {
				sys.Fatalf("TP_ParseMacroString: macro string length > MAX_MACRO_STRING)")
			}
			buf = append(buf, macroString...)
			p += 4 // skip %[<char>]
			continue
		}

		// check %a, etc
		if s[p] == '%' {
			switch qtext.At(s, p+1) {
			case 'a':
				macroString = c.macroArmor()
			case 'A':
				macroString = c.macroArmorType()
			case 'b':
				macroString = c.macroBestWeaponAndAmmo()
			case 'c':
				macroString = c.macroCells()
			case 'd':
				macroString = c.macroLastDeath()
			case 'h':
				macroString = c.macroHealth()
			case 'i':
				macroString = c.macroTookAtLoc()
			case 'j':
				macroString = c.macroLastPointAtLoc()
			case 'k':
				macroString = c.macroLastTookOrPointed()
			case 'l':
				macroString = c.macroLocation()
			case 'L':
				macroString = c.macroLastLocation()
			case 'm':
				macroString = c.macroLastTookOrPointed()

			case 'o':
				macroString = c.macroCountNearbyFriendlyPlayers()
			case 'e':
				macroString = c.macroCountNearbyEnemyPlayers()
			case 'O':
				macroString = c.macroCountLastNearbyFriendlyPlayers()
			case 'E':
				macroString = c.macroCountLastNearbyEnemyPlayers()

			case 'P', 'p':
				macroString = c.macroPowerups()
			case 'q':
				macroString = c.macroLastSeenPowerup()
			case 'r':
				macroString = c.macroLastReportedLoc()
			case 's':
				macroString = c.macroEnemyStatusLED()
			case 'S':
				macroString = c.macroTFSkin()
			case 't':
				macroString = c.macroPointNameAtLocation()
			case 'u':
				macroString = c.macroNeed()
			case 'w':
				macroString = c.macroWeaponAndAmmo()
			case 'x':
				macroString = c.macroPointName()
			case 'X':
				macroString = c.macroTook()
			case 'y':
				macroString = c.macroPointLocation()
			case 'Y':
				macroString = c.macroTookLoc()
			case '%':
				macroString = "%"
			default:
				buf = append(buf, s[p])
				p++
				continue
			}
			if len(buf)+len(macroString) >= maxMacroString-1 {
				sys.Fatalf("TP_ParseMacroString: macro string length > MAX_MACRO_STRING)")
			}
			buf = append(buf, macroString...)
			p += 2 // skip % and letter
			continue
		}
		buf = append(buf, s[p])
		p++
	}

	if c.suppress {
		quotes := false

		str := string(buf)
		c.printHiddenMessage(&str)
		if len(str) > 0 && str[len(str)-1] == '"' {
			str = str[:len(str)-1]
			quotes = true
		}
		str += string([]byte{0x7f, '!', byte('A' + c.Game.PlayerNum)})
		if quotes {
			str += "\""
		}
		return str
	}

	return string(buf)
}

// Doesn't check for overflows, so strlen(s) should be < maxMacroString
func parseFunChars(s string, chat bool) string {
	var out []byte
	var c byte

	if funChars.Float() == 0 {
		return s
	}

	for p := 0; p < len(s) && len(out) < maxMacroString; {
		if s[p] == '$' && qtext.At(s, p+1) == 'x' {
			var i int
			// check for $x10, $x8a, etc
			ok := true
			c = qtext.ToLower(qtext.At(s, p+2))
			if c >= '0' && c <= '9' {
				i = int(c-'0') << 4
			} else if c >= 'a' && c <= 'f' {
				i = int(c-'a'+10) << 4
			} else {
				ok = false
			}
			if ok {
				c = qtext.ToLower(qtext.At(s, p+3))
				if c >= '0' && c <= '9' {
					i += int(c - '0')
				} else if c >= 'a' && c <= 'f' {
					i += int(c - 'a' + 10)
				} else {
					ok = false
				}
			}
			if ok {
				if i == 0 {
					i = ' '
				}
				out = append(out, byte(i))
				p += 4
				continue
			}
			// goto skip
		} else {
			if s[p] == '$' && qtext.At(s, p+1) != 0 {
				c = 0
				switch s[p+1] {
				case '\\':
					c = 0x0D
				case ':':
					c = 0x0A
				case '[':
					c = 0x10
				case ']':
					c = 0x11
				case 'G':
					c = 0x86
				case 'R':
					c = 0x87
				case 'Y':
					c = 0x88
				case 'B':
					c = 0x89
				case '(':
					c = 0x80
				case '=':
					c = 0x81
				case ')':
					c = 0x82
				case 'a':
					c = 0x83
				case '<':
					c = 0x1d
				case '-':
					c = 0x1e
				case '>':
					c = 0x1f
				case ',':
					c = 0x1c
				case '.':
					c = 0x9c
				case 'b':
					c = 0x8b
				case 'c', 'd':
					c = 0x8d
				case '$':
					c = '$'
				case '^':
					c = '^'
				}
				if s[p+1] >= '0' && s[p+1] <= '9' {
					c = s[p+1] - '0' + 0x12
				}
				if c != 0 {
					out = append(out, c)
					p += 2
					continue
				}
			}
			if !chat && s[p] == '^' && qtext.At(s, p+1) != 0 && s[p+1] != ' ' {
				out = append(out, s[p+1]|128)
				p += 2
				continue
			}
		}
		// skip:
		out = append(out, s[p])
		p++
	}

	return string(out)
}

/************************* SKIN FORCING & REFRESHING *************************/

func (c *Client) calculateSkinForPlayer(slot uint) {
	var ourplayernum int
	var isteam bool
	var skin string
	var state *PlayerState
	var effects uint

	skin = protocol.InfoValue(c.Game.Players[slot].userInfo, "skin")

	if c.Game.Spectator != 0 {
		ourplayernum = c.TrackNum()
	} else {
		ourplayernum = c.Game.PlayerNum
	}

	if !c.Game.TeamFortress && c.Game.fpd&fpdNoForceSkin == 0 {
		if ourplayernum == -1 {
			ourplayernum = c.ourLastPlayerNum
		} else {
			c.ourLastPlayerNum = ourplayernum
		}

		if ourplayernum == -1 {
			isteam = false
		} else {
			isteam = c.Game.Teamplay != 0 && c.Game.Players[ourplayernum].Team == c.Game.Players[slot].Team
		}

		if isteam && teamSkin.String() != "" {
			skin = teamSkin.String()
		} else if !isteam && enemySkin.String() != "" {
			skin = enemySkin.String()
		}

		state = &c.Game.Frames[c.Game.ParseCount&protocol.UpdateMask].Players[slot]
		if state.MessageNum == c.Game.ParseCount {
			effects = uint(state.effects)

			if effects&(effectBlue|effectRed) == (effectBlue | effectRed) {
				if isteam && teamBothSkin.String() != "" {
					skin = teamBothSkin.String()
				} else if !isteam && enemyBothSkin.String() != "" {
					skin = enemyBothSkin.String()
				}
			} else if effects&effectBlue != 0 {
				if isteam && teamQuadSkin.String() != "" {
					skin = teamQuadSkin.String()
				} else if !isteam && enemyQuadSkin.String() != "" {
					skin = enemyQuadSkin.String()
				}
			} else if effects&effectRed != 0 {
				if isteam && teamPentSkin.String() != "" {
					skin = teamPentSkin.String()
				} else if !isteam && enemyPentSkin.String() != "" {
					skin = enemyPentSkin.String()
				}
			}
		}
	}

	c.Game.Players[slot].Skin = qtext.Truncate(skin, 64)
}

func (c *Client) calculateColorsForPlayer(slot uint) {
	var ourplayernum int
	var isteam bool

	if c.Game.Spectator != 0 {
		ourplayernum = c.TrackNum()
	} else {
		ourplayernum = c.Game.PlayerNum
	}

	if ourplayernum == -1 {
		ourplayernum = c.ourLastPlayerNum
	} else {
		c.ourLastPlayerNum = ourplayernum
	}

	if ourplayernum == -1 {
		isteam = false
	} else {
		isteam = c.Game.Teamplay != 0 && c.Game.Players[ourplayernum].Team == c.Game.Players[slot].Team
	}

	if isteam {
		if c.TeamTopColor != -1 {
			c.Game.Players[slot].TopColor = byte(c.TeamTopColor)
			c.Game.Players[slot].BottomColor = byte(c.TeamBottomColor)
		} else {
			c.Game.Players[slot].TopColor = c.Game.Players[slot].RealTopColor
			c.Game.Players[slot].BottomColor = c.Game.Players[slot].RealBottomColor
		}
	} else {
		if c.EnemyTopColor != -1 {
			c.Game.Players[slot].TopColor = byte(c.EnemyTopColor)
			c.Game.Players[slot].BottomColor = byte(c.EnemyBottomColor)
		} else {
			c.Game.Players[slot].TopColor = c.Game.Players[slot].RealTopColor
			c.Game.Players[slot].BottomColor = c.Game.Players[slot].RealBottomColor
		}
	}
}

func (c *Client) recalculateSkins() {
	var i uint

	for i = 0; i < protocol.MaxClients; i++ {
		if c.Game.Players[i].Name != "" && c.Game.Players[i].Spectator == 0 {
			c.calculateSkinForPlayer(i)
		}
	}
}

func (c *Client) recalculateColors() {
	var i uint

	for i = 0; i < protocol.MaxClients; i++ {
		if c.Game.Players[i].Name != "" && c.Game.Players[i].Spectator == 0 {
			c.calculateColorsForPlayer(i)
		}
	}
}

func (c *Client) skinForcingChanged(v *cvar.Var) {
	c.recalculateSkins()
}

func (c *Client) teamplayFrame() {
	var num int

	if c.Game.Spectator != 0 {
		num = c.TrackNum()
		if num != -1 && num != c.ourLastPlayerNum {
			c.recalculateSkins()
			c.recalculateColors()
		}
	}
}

func (c *Client) colorForcing(topcolor, bottomcolor *int) {
	var top, bottom int

	if qtext.Argc() == 1 {
		if *topcolor < 0 {
			console.Printf("\"%s\" is \"off\"\n", qtext.Argv(0))
		} else {
			console.Printf("\"%s\" is \"%d %d\"\n", qtext.Argv(0), *topcolor, *bottomcolor)
		}
		return
	}

	if qtext.CompareFold(qtext.Argv(1), "off") == 0 {
		*topcolor = -1

		c.recalculateColors()
		return
	}

	if qtext.Argc() == 2 {
		top = qtext.Atoi(qtext.Argv(1))
		bottom = top
	} else {
		top = qtext.Atoi(qtext.Argv(1))
		bottom = qtext.Atoi(qtext.Argv(2))
	}

	top &= 15
	top = min(13, top)
	bottom &= 15
	bottom = min(13, bottom)

	*topcolor = top
	*bottomcolor = bottom

	c.recalculateColors()
}

func (c *Client) teamColorCommand() {
	c.colorForcing(&c.TeamTopColor, &c.TeamBottomColor)
}

func (c *Client) enemyColorCommand() {
	c.colorForcing(&c.EnemyTopColor, &c.EnemyBottomColor)
}

/********************************* .LOC FILES *********************************/

type location struct {
	coord qmath.Vec3
	name  string
	next  *location
}

func (c *Client) clearLocs() {
	c.locations = nil
}

func (c *Client) addLocNode(coord qmath.Vec3, name string) {
	var newnode, node *location

	newnode = &location{}
	newnode.name = name
	newnode.next = nil
	newnode.coord = coord

	if c.locations == nil {
		c.locations = newnode
		return
	}

	for node = c.locations; node.next != nil; node = node.next {
	}

	node.next = newnode
}

func locSkipBlanks(buf []byte, p *int) {
	for byteAt(buf, *p) == ' ' || byteAt(buf, *p) == '\t' || byteAt(buf, *p) == '\r' {
		*p++
	}
}

func locSkipToEOL(buf []byte, p *int) {
	for byteAt(buf, *p) != '\n' && byteAt(buf, *p) != 0 {
		*p++
	}
	if byteAt(buf, *p) == '\n' {
		*p++
	}
}

// at for a byte buffer: 0 past the end, like the NUL FS_LoadFile appends in C
func byteAt(b []byte, i int) byte {
	if i < len(b) {
		return b[i]
	}
	return 0
}

func (c *Client) loadLocFile(path string, quiet bool) bool {
	var buf []byte
	var p int
	var locname string
	var location []byte
	var i, n, sign, line, numEntries int
	var overflow bool
	var coord qmath.Vec3

	if path == "" {
		return false
	}

	locname = "locs/"
	if len(path)+len(locname)+2+4 > qtext.MaxOSPath {
		console.Printf("TP_LoadLocFile: path name > MAX_OSPATH\n")
		return false
	}
	locname = qtext.Append(locname, path, qtext.MaxOSPath)
	locname = qtext.DefaultExt(locname, ".loc", qtext.MaxOSPath)

	if buf = fs.Load(locname); buf == nil {
		if !quiet {
			console.Printf("Could not load %s\n", locname)
		}

		return false
	}

	c.clearLocs()
	numEntries = 0

	// Parse the whole file now
	p = 0
	line = 0

	for {
		line++
		locSkipBlanks(buf, &p)

		if byteAt(buf, p) == 0 {
			break
		} else if buf[p] == '\n' {
			p++
			continue
		} else if buf[p] == '/' && byteAt(buf, p+1) == '/' {
			locSkipToEOL(buf, &p)
			continue
		}

		// parse three ints
		for i = 0; i < 3; i++ {
			n = 0
			sign = 1
		parse:
			for {
				if byteAt(buf, p) == 0 {
					break
				}

				ch := buf[p]
				p++
				switch ch {
				case ' ', '\t':
					break parse
				case '-':
					if n != 0 {
						console.Printf("Locfile error (line %d): unexpected '-'\n", line)
						locSkipToEOL(buf, &p)
						continue
					}
					sign = -1
				case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
					n = n*10 + int(ch-'0')
				default: // including eol or eof
					console.Printf("Locfile error (line %d): couldn't parse coords\n", line)
					locSkipToEOL(buf, &p)
					continue
				}
			}
			n *= sign
			coord[i] = float32(float64(n) / 8.0)

			locSkipBlanks(buf, &p)
		}

		if byteAt(buf, p) == 0 {
			break
		}

		// parse location name
		overflow = false
		location = location[:0]
	name:
		for {
			switch ch := byteAt(buf, p); ch {
			case '\r':
				p++
			case '\n', 0:
				c.addLocNode(coord, string(location))
				numEntries++
				if ch == '\n' {
					p++
				}

				break name
			default:
				if len(location) < maxLocName-1 {
					location = append(location, ch)
				} else if !overflow {
					overflow = true
					console.Printf("Locfile warning (line %d): truncating loc name to %d chars\n", line, maxLocName-1)
				}
				p++
			}
		}
	}

	if numEntries != 0 {
		if !quiet {
			console.Printf("Loaded locfile \"%s\" (%d loc points)\n", qtext.FileName(locname), numEntries)
		}
	} else {
		c.clearLocs()
		if !quiet {
			console.Printf("Locfile \"%s\" was empty\n", qtext.FileName(locname))
		}
	}

	return true
}

func (c *Client) loadLocFileCommand() {
	if qtext.Argc() != 2 {
		console.Printf("loadloc <filename> : load a loc file\n")
		return
	}
	c.loadLocFile(qtext.Argv(1), false)
}

type locMacro struct {
	macro string
	val   string
}

var locMacros = []locMacro{
	{"ssg", "ssg"},
	{"ng", "ng"},
	{"sng", "sng"},
	{"gl", "gl"},
	{"rl", "rl"},
	{"lg", "lg"},
	{"separator", "-"},
	{"ga", "ga"},
	{"ya", "ya"},
	{"ra", "ra"},
	{"quad", "quad"},
	{"pent", "pent"},
	{"ring", "ring"},
	{"suit", "suit"},
	{"mh", "mega"},
}

var numLocMacros = len(locMacros)

func (c *Client) locationName(origin qmath.Vec3) string {
	var in string
	var ii int
	var out []byte
	var value string
	var i int
	var dist, mindist float32
	var vec qmath.Vec3
	var node, best *location
	var v *cvar.Var

	if c.locations == nil || c.Session.State != Active {
		return nameSomeplace.String()
	}

	if c.locationNameRecursive {
		return ""
	}

	best = nil
	mindist = 0

	for node = c.locations; node != nil; node = node.next {
		vec = qmath.Sub(origin, node.coord)
		dist = vec[0]*vec[0] + vec[1]*vec[1] + vec[2]*vec[2]
		if best == nil || dist < mindist {
			best = node
			mindist = dist
		}
	}

	in = best.name
	for ii < len(in) && len(out) < maxLocName-1 {
		if qtext.CompareFoldN(in[ii:], "$loc_name_", 10) == 0 {
			ii += 10
			for i = 0; i < numLocMacros; i++ {
				if qtext.CompareFoldN(in[ii:], locMacros[i].macro, uint(len(locMacros[i].macro))) == 0 {
					if v = cvar.Find(fmt.Sprintf("loc_name_%s", locMacros[i].macro)); v != nil {
						value = v.String()
					} else {
						value = locMacros[i].val
					}
					if len(out) >= maxLocName-len(value)-1 {
						goto done_locmacros
					}
					out = append(out, value...)
					ii += len(locMacros[i].macro)
					break
				}
			}
			if i == numLocMacros {
				if len(out) >= maxLocName-10-1 {
					goto done_locmacros
				}
				out = append(out, "$loc_name_"...)
			}
		} else {
			out = append(out, in[ii])
			ii++
		}
	}
done_locmacros:

	c.locationNameRecursive = true
	buf := cmd.Expand(string(out), 1024)
	c.locationNameRecursive = false

	return buf
}
