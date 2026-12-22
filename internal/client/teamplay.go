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

// teamplay.c, first half: triggers, macros, macro and fun char parsing, skin
// and colour forcing, loc files. The rest is in teamplay_items.go.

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

var cl_parseSay = cvar.Var{Name: "cl_parseSay", Default: "1"}
var cl_parseFunChars = cvar.Var{Name: "cl_parseFunChars", Default: "1"}
var tp_triggers = cvar.Var{Name: "tp_triggers", Default: "1"}
var tp_msgtriggers = cvar.Var{Name: "tp_msgtriggers", Default: "1"}
var tp_forceTriggers = cvar.Var{Name: "tp_forceTriggers", Default: "0"}
var cl_nofake = cvar.Var{Name: "cl_nofake", Default: "0"}
var tp_loadlocs = cvar.Var{Name: "tp_loadlocs", Default: "1"}
var Name_short = cvar.Var{Name: "name_short", Default: "unn", Flags: cvar.Archive}

var cl_teamskin = cvar.Var{Name: "teamskin", Default: ""}
var cl_enemyskin = cvar.Var{Name: "enemyskin", Default: ""}
var cl_teamquadskin = cvar.Var{Name: "teamquadskin", Default: ""}
var cl_enemyquadskin = cvar.Var{Name: "enemyquadskin", Default: ""}
var cl_teampentskin = cvar.Var{Name: "teampentskin", Default: ""}
var cl_enemypentskin = cvar.Var{Name: "enemypentskin", Default: ""}
var cl_teambothskin = cvar.Var{Name: "teambothskin", Default: ""}
var cl_enemybothskin = cvar.Var{Name: "enemybothskin", Default: ""}

var tp_soundtrigger = cvar.Var{Name: "tp_soundtrigger", Default: "~"}

var tp_name_axe = cvar.Var{Name: "tp_name_axe", Default: "axe"}
var tp_name_sg = cvar.Var{Name: "tp_name_sg", Default: "sg"}
var tp_name_ssg = cvar.Var{Name: "tp_name_ssg", Default: "ssg"}
var tp_name_ng = cvar.Var{Name: "tp_name_ng", Default: "ng"}
var tp_name_sng = cvar.Var{Name: "tp_name_sng", Default: "sng"}
var tp_name_gl = cvar.Var{Name: "tp_name_gl", Default: "gl"}
var tp_name_rl = cvar.Var{Name: "tp_name_rl", Default: "rl"}
var tp_name_lg = cvar.Var{Name: "tp_name_lg", Default: "lg"}
var tp_name_armortype_ra = cvar.Var{Name: "tp_name_armortype_ra", Default: "r"}
var tp_name_armortype_ya = cvar.Var{Name: "tp_name_armortype_ya", Default: "y"}
var tp_name_armortype_ga = cvar.Var{Name: "tp_name_armortype_ga", Default: "g"}
var tp_name_ra = cvar.Var{Name: "tp_name_ra", Default: "ra"}
var tp_name_ya = cvar.Var{Name: "tp_name_ya", Default: "ya"}
var tp_name_ga = cvar.Var{Name: "tp_name_ga", Default: "ga"}
var tp_name_quad = cvar.Var{Name: "tp_name_quad", Default: "quad"}
var tp_name_pent = cvar.Var{Name: "tp_name_pent", Default: "pent"}
var tp_name_ring = cvar.Var{Name: "tp_name_ring", Default: "ring"}
var tp_name_suit = cvar.Var{Name: "tp_name_suit", Default: "suit"}
var tp_name_shells = cvar.Var{Name: "tp_name_shells", Default: "shells"}
var tp_name_nails = cvar.Var{Name: "tp_name_nails", Default: "nails"}
var tp_name_rockets = cvar.Var{Name: "tp_name_rockets", Default: "rockets"}
var tp_name_cells = cvar.Var{Name: "tp_name_cells", Default: "cells"}
var tp_name_mh = cvar.Var{Name: "tp_name_mh", Default: "mega"}
var tp_name_health = cvar.Var{Name: "tp_name_health", Default: "health"}
var tp_name_armor = cvar.Var{Name: "tp_name_armor", Default: "armor"}
var tp_name_weapon = cvar.Var{Name: "tp_name_weapon", Default: "weapon"}
var tp_name_backpack = cvar.Var{Name: "tp_name_backpack", Default: "pack"}
var tp_name_flag = cvar.Var{Name: "tp_name_flag", Default: "flag"}
var tp_name_sentry = cvar.Var{Name: "tp_name_sentry", Default: "sentry gun"}
var tp_name_disp = cvar.Var{Name: "tp_name_disp", Default: "dispenser"}
var tp_name_rune1 = cvar.Var{Name: "tp_name_rune1", Default: "resistance rune"}
var tp_name_rune2 = cvar.Var{Name: "tp_name_rune2", Default: "strength rune"}
var tp_name_rune3 = cvar.Var{Name: "tp_name_rune3", Default: "haste rune"}
var tp_name_rune4 = cvar.Var{Name: "tp_name_rune4", Default: "regeneration rune"}
var tp_name_teammate = cvar.Var{Name: "tp_name_teammate", Default: ""}
var tp_name_enemy = cvar.Var{Name: "tp_name_enemy", Default: "enemy"}
var tp_name_eyes = cvar.Var{Name: "tp_name_eyes", Default: "eyes"}
var tp_name_quaded = cvar.Var{Name: "tp_name_quaded", Default: "quaded"}
var tp_name_pented = cvar.Var{Name: "tp_name_pented", Default: "pented"}
var tp_name_nothing = cvar.Var{Name: "tp_name_nothing", Default: "nothing"}
var tp_name_someplace = cvar.Var{Name: "tp_name_someplace", Default: "someplace"}
var tp_name_at = cvar.Var{Name: "tp_name_at", Default: "at"}
var tp_name_none = cvar.Var{Name: "tp_name_none", Default: ""}
var tp_name_separator = cvar.Var{Name: "tp_name_separator", Default: "/"}
var tp_weapon_order = cvar.Var{Name: "tp_weapon_order", Default: "78654321"}

var tp_name_status_green = cvar.Var{Name: "tp_name_status_green", Default: "$G"}
var tp_name_status_yellow = cvar.Var{Name: "tp_name_status_yellow", Default: "$Y"}
var tp_name_status_red = cvar.Var{Name: "tp_name_status_red", Default: "$R"}
var tp_name_status_blue = cvar.Var{Name: "tp_name_status_blue", Default: "$B"}

var tp_need_ra = cvar.Var{Name: "tp_need_ra", Default: "50"}
var tp_need_ya = cvar.Var{Name: "tp_need_ya", Default: "50"}
var tp_need_ga = cvar.Var{Name: "tp_need_ga", Default: "50"}
var tp_need_health = cvar.Var{Name: "tp_need_health", Default: "50"}
var tp_need_weapon = cvar.Var{Name: "tp_need_weapon", Default: "35687"}
var tp_need_rl = cvar.Var{Name: "tp_need_rl", Default: "1"}
var tp_need_rockets = cvar.Var{Name: "tp_need_rockets", Default: "5"}
var tp_need_cells = cvar.Var{Name: "tp_need_cells", Default: "20"}
var tp_need_nails = cvar.Var{Name: "tp_need_nails", Default: "40"}
var tp_need_shells = cvar.Var{Name: "tp_need_shells", Default: "10"}

const (
	POINT_TYPE_ITEM     = 1
	POINT_TYPE_POWERUP  = 2
	POINT_TYPE_TEAMMATE = 3
	POINT_TYPE_ENEMY    = 4
)

const TP_TOOK_EXPIRE_TIME = 15
const TP_POINT_EXPIRE_TIME = TP_TOOK_EXPIRE_TIME

const MAX_LOC_NAME = 64

// this structure is cleared after entering a new map
type tvars_t struct {
	health            int
	items             int
	olditems          int
	activeweapon      int
	stat_framecounts  [protocol.MaxStats]int
	deathtrigger_time float64
	lastdeathloc      string // MAX_LOC_NAME
	tookname          string // 32
	tookloc           string // MAX_LOC_NAME
	tooktime          float64
	pointtime         float64 // cls.realtime for which pointitem & pointloc are valid
	pointname         string  // 32
	pointloc          string  // MAX_LOC_NAME
	pointtype         int
	nearestitemloc    string // MAX_LOC_NAME
	lastreportedloc   string // MAX_LOC_NAME
	lastdrop_time     float64
	lastdroploc       string // MAX_LOC_NAME
	lasttrigger_match string // 256

	numenemies         int
	numfriendlies      int
	last_numenemies    int
	last_numfriendlies int

	enemy_powerups      int
	enemy_powerups_time float64
}

/********************************** TRIGGERS **********************************/

type f_trigger_t struct {
	name     string
	teamplay bool
}

var f_triggers = []f_trigger_t{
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

var num_f_triggers = len(f_triggers)

func (c *Client) TP_ExecTrigger(trigger string) {
	var i, j, numteammates int
	var alias *cmd.Alias

	if tp_triggers.Float() == 0 || c.Cls.Demoplayback || c.Cl.Spectator != 0 {
		return
	}

	for i = 0; i < num_f_triggers; i++ {
		if f_triggers[i].name == trigger {
			break
		}
	}
	if i == num_f_triggers {
		sys.Fatalf("Unknown f_trigger \"%s\"", trigger)
	}

	if f_triggers[i].teamplay && tp_forceTriggers.Float() == 0 {
		if c.Cl.Teamplay == 0 {
			return
		}

		numteammates = 0
		for j = 0; j < protocol.MaxClients; j++ {
			if c.Cl.Players[j].Name != "" && c.Cl.Players[j].Spectator == 0 && j != c.Cl.Playernum {
				if c.Cl.Players[j].Team == c.Cl.Players[c.Cl.Playernum].Team {
					numteammates++
				}
			}
		}

		if numteammates == 0 {
			return
		}
	}

	if alias = cmd.FindAlias(trigger); alias != nil {
		if c.Ruleset_AllowFTrigger(trigger) {
			cmd.MainBuffer.AddText(fmt.Sprintf("%s\n", alias.Value))
		}
	}
}

/*********************************** MACROS ***********************************/

const MAX_MACRO_VALUE = 256

// the "separator, then the name" step the item macros repeat
func (c *Client) macroAppend(name string) {
	if c.macro_buf != "" {
		c.macro_buf = qtext.Append(c.macro_buf, tp_name_separator.String(), MAX_MACRO_VALUE)
	}
	c.macro_buf = qtext.Append(c.macro_buf, name, MAX_MACRO_VALUE)
}

func Macro_Quote_f() string {
	return "\""
}

func (c *Client) Macro_Latency() string {
	c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", qmath.Rint(float64(c.Cls.latency*1000)))
	return c.macro_buf
}

func (c *Client) Macro_Health() string {
	c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", c.Cl.Stats[protocol.StatHealth])
	return c.macro_buf
}

func (c *Client) Macro_Armor() string {
	c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", c.Cl.Stats[protocol.StatArmor])
	return c.macro_buf
}

func (c *Client) Macro_Shells() string {
	c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", c.Cl.Stats[protocol.StatShells])
	return c.macro_buf
}

func (c *Client) Macro_Nails() string {
	c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", c.Cl.Stats[protocol.StatNails])
	return c.macro_buf
}

func (c *Client) Macro_Rockets() string {
	c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", c.Cl.Stats[protocol.StatRockets])
	return c.macro_buf
}

func (c *Client) Macro_Cells() string {
	c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", c.Cl.Stats[protocol.StatCells])
	return c.macro_buf
}

func (c *Client) Macro_Ammo() string {
	c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", c.Cl.Stats[protocol.StatAmmo])
	return c.macro_buf
}

func Weapon_NumToString(num int) string {
	switch num {
	case protocol.ItemAxe:
		return tp_name_axe.String()
	case protocol.ItemShotgun:
		return tp_name_sg.String()
	case protocol.ItemSuperShotgun:
		return tp_name_ssg.String()
	case protocol.ItemNailgun:
		return tp_name_ng.String()
	case protocol.ItemSuperNailgun:
		return tp_name_sng.String()
	case protocol.ItemGrenadeLauncher:
		return tp_name_gl.String()
	case protocol.ItemRocketLauncher:
		return tp_name_rl.String()
	case protocol.ItemLightning:
		return tp_name_lg.String()
	default:
		return tp_name_none.String()
	}
}

func (c *Client) Macro_Weapon() string {
	return Weapon_NumToString(c.Cl.Stats[protocol.StatActiveWeapon])
}

func (c *Client) Macro_WeaponAndAmmo() string {
	weapon := c.Macro_Weapon()
	c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%s:%s", weapon, c.Macro_Ammo())
	return c.macro_buf
}

func (c *Client) Macro_WeaponNum() string {
	switch c.Cl.Stats[protocol.StatActiveWeapon] {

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

func (c *Client) BestWeapon() int {
	var i int
	t := []string{tp_weapon_order.String(), "78654321"}

	for _, s := range t {
		for i = 0; i < len(s); i++ {
			switch s[i] {
			case '1':
				if c.Cl.Stats[protocol.StatItems]&protocol.ItemAxe != 0 {
					return protocol.ItemAxe
				}
			case '2':
				if c.Cl.Stats[protocol.StatItems]&protocol.ItemShotgun != 0 {
					return protocol.ItemShotgun
				}
			case '3':
				if c.Cl.Stats[protocol.StatItems]&protocol.ItemSuperShotgun != 0 {
					return protocol.ItemSuperShotgun
				}
			case '4':
				if c.Cl.Stats[protocol.StatItems]&protocol.ItemNailgun != 0 {
					return protocol.ItemNailgun
				}
			case '5':
				if c.Cl.Stats[protocol.StatItems]&protocol.ItemSuperNailgun != 0 {
					return protocol.ItemSuperNailgun
				}
			case '6':
				if c.Cl.Stats[protocol.StatItems]&protocol.ItemGrenadeLauncher != 0 {
					return protocol.ItemGrenadeLauncher
				}
			case '7':
				if c.Cl.Stats[protocol.StatItems]&protocol.ItemRocketLauncher != 0 {
					return protocol.ItemRocketLauncher
				}
			case '8':
				if c.Cl.Stats[protocol.StatItems]&protocol.ItemLightning != 0 {
					return protocol.ItemLightning
				}
			}
		}
	}
	return 0
}

func (c *Client) Macro_BestWeapon() string {
	switch c.BestWeapon() {
	case protocol.ItemAxe:
		return tp_name_axe.String()
	case protocol.ItemShotgun:
		return tp_name_sg.String()
	case protocol.ItemSuperShotgun:
		return tp_name_ssg.String()
	case protocol.ItemNailgun:
		return tp_name_ng.String()
	case protocol.ItemSuperNailgun:
		return tp_name_sng.String()
	case protocol.ItemGrenadeLauncher:
		return tp_name_gl.String()
	case protocol.ItemRocketLauncher:
		return tp_name_rl.String()
	case protocol.ItemLightning:
		return tp_name_lg.String()
	default:
		return tp_name_none.String()
	}
}

func (c *Client) Macro_BestAmmo() string {
	switch c.BestWeapon() {
	case protocol.ItemShotgun, protocol.ItemSuperShotgun:
		c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", c.Cl.Stats[protocol.StatShells])
		return c.macro_buf

	case protocol.ItemNailgun, protocol.ItemSuperNailgun:
		c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", c.Cl.Stats[protocol.StatNails])
		return c.macro_buf

	case protocol.ItemGrenadeLauncher, protocol.ItemRocketLauncher:
		c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", c.Cl.Stats[protocol.StatRockets])
		return c.macro_buf

	case protocol.ItemLightning:
		c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", c.Cl.Stats[protocol.StatCells])
		return c.macro_buf

	default:
		return "0"
	}
}

// needed for %b parsing
func (c *Client) Macro_BestWeaponAndAmmo() string {
	weapon := c.Macro_BestWeapon()
	c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%s:%s", weapon, c.Macro_BestAmmo())
	return c.macro_buf
}

func (c *Client) Macro_ArmorType() string {
	if c.Cl.Stats[protocol.StatItems]&protocol.ItemArmor1 != 0 {
		return tp_name_armortype_ga.String()
	} else if c.Cl.Stats[protocol.StatItems]&protocol.ItemArmor2 != 0 {
		return tp_name_armortype_ya.String()
	} else if c.Cl.Stats[protocol.StatItems]&protocol.ItemArmor3 != 0 {
		return tp_name_armortype_ra.String()
	} else {
		return tp_name_none.String()
	}
}

func (c *Client) Macro_Powerups() string {
	var effects int

	c.macro_buf = ""

	if c.Cl.Stats[protocol.StatItems]&protocol.ItemQuad != 0 {
		c.macro_buf = qtext.Truncate(tp_name_quad.String(), MAX_MACRO_VALUE)
	}

	if c.Cl.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		c.macroAppend(tp_name_pent.String())
	}

	if c.Cl.Stats[protocol.StatItems]&protocol.ItemInvisibility != 0 {
		c.macroAppend(tp_name_ring.String())
	}

	effects = c.Cl.Frames[c.Cl.Parsecount&protocol.UpdateMask].Playerstate[c.Cl.Playernum].effects
	if effects&(EF_FLAG1|EF_FLAG2) != 0 /* CTF */ ||
		(c.Cl.Teamfortress && c.Cl.Stats[protocol.StatItems]&(protocol.ItemKey1|protocol.ItemKey2) != 0) /* TF */ {
		c.macroAppend(tp_name_flag.String())
	}

	if c.macro_buf == "" {
		c.macro_buf = qtext.Truncate(tp_name_none.String(), MAX_MACRO_VALUE)
	}

	return c.macro_buf
}

func (c *Client) Macro_Location() string {
	c.vars.lastreportedloc = qtext.Truncate(c.TP_LocationName(c.Cl.simorg), MAX_LOC_NAME)
	return c.vars.lastreportedloc
}

func (c *Client) Macro_LastDeath() string {
	if c.vars.deathtrigger_time != 0 {
		return c.vars.lastdeathloc
	}
	return tp_name_someplace.String()
}

func (c *Client) Macro_Last_Location() string {
	if c.vars.deathtrigger_time != 0 && c.Cls.Realtime-c.vars.deathtrigger_time <= 5 {
		c.vars.lastreportedloc = qtext.Truncate(c.vars.lastdeathloc, MAX_LOC_NAME)
	} else {
		c.vars.lastreportedloc = qtext.Truncate(c.TP_LocationName(c.Cl.simorg), MAX_LOC_NAME)
	}
	return c.vars.lastreportedloc
}

func (c *Client) Macro_LastReportedLoc() string {
	if c.vars.lastreportedloc == "" {
		return tp_name_someplace.String()
	}
	return c.vars.lastreportedloc
}

func (c *Client) Macro_Time() string {
	c.macro_buf = time.Now().Format("15:04")
	return c.macro_buf
}

func (c *Client) Macro_Date() string {
	c.macro_buf = time.Now().Format("02.01.06")
	return c.macro_buf
}

// returns the last item picked up
func (c *Client) Macro_Took() string {
	if c.vars.tooktime == 0 || c.Cls.Realtime > c.vars.tooktime+TP_TOOK_EXPIRE_TIME {
		c.macro_buf = qtext.Truncate(tp_name_nothing.String(), MAX_MACRO_VALUE)
	} else {
		c.macro_buf = qtext.Truncate(c.vars.tookname, MAX_MACRO_VALUE)
	}
	return c.macro_buf
}

// returns location of the last item picked up
func (c *Client) Macro_TookLoc() string {
	if c.vars.tooktime == 0 || c.Cls.Realtime > c.vars.tooktime+TP_TOOK_EXPIRE_TIME {
		c.macro_buf = qtext.Truncate(tp_name_someplace.String(), MAX_MACRO_VALUE)
	} else {
		c.macro_buf = qtext.Truncate(c.vars.tookloc, MAX_MACRO_VALUE)
	}
	return c.macro_buf
}

// %i macro - last item picked up in "name at location" style
func (c *Client) Macro_TookAtLoc() string {
	if c.vars.tooktime == 0 || c.Cls.Realtime > c.vars.tooktime+TP_TOOK_EXPIRE_TIME {
		c.macro_buf = qtext.Truncate(tp_name_nothing.String(), MAX_MACRO_VALUE)
	} else {
		c.macro_buf = qtext.Truncate(fmt.Sprintf("%s %s %s", c.vars.tookname, tp_name_at.String(), c.vars.tookloc), MAX_MACRO_VALUE)
	}
	return c.macro_buf
}

// pointing calculations are CPU expensive, so the results are cached
// in vars.pointname & vars.pointloc
func (c *Client) Macro_PointName() string {
	c.TP_FindPoint()
	return c.vars.pointname
}

func (c *Client) Macro_PointLocation() string {
	c.TP_FindPoint()
	if c.vars.pointloc != "" {
		return c.vars.pointloc
	}
	return c.Macro_Location()
}

func (c *Client) Macro_LastPointAtLoc() string {
	if c.vars.pointtime == 0 || c.Cls.Realtime-c.vars.pointtime > TP_POINT_EXPIRE_TIME {
		c.macro_buf = qtext.Truncate(tp_name_nothing.String(), MAX_MACRO_VALUE)
	} else {
		loc := c.vars.pointloc
		if loc == "" {
			loc = c.Macro_Location()
		}
		c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%s %s %s", c.vars.pointname, tp_name_at.String(), loc)
	}
	return c.macro_buf
}

func (c *Client) Macro_PointNameAtLocation() string {
	c.TP_FindPoint()
	return c.Macro_LastPointAtLoc()
}

func (c *Client) Macro_Weapons() string {
	c.macro_buf = ""

	if c.Cl.Stats[protocol.StatItems]&protocol.ItemLightning != 0 {
		c.macro_buf = qtext.Truncate(tp_name_lg.String(), MAX_MACRO_VALUE)
	}

	if c.Cl.Stats[protocol.StatItems]&protocol.ItemRocketLauncher != 0 {
		c.macroAppend(tp_name_rl.String())
	}
	if c.Cl.Stats[protocol.StatItems]&protocol.ItemGrenadeLauncher != 0 {
		c.macroAppend(tp_name_gl.String())
	}
	if c.Cl.Stats[protocol.StatItems]&protocol.ItemSuperNailgun != 0 {
		c.macroAppend(tp_name_sng.String())
	}
	if c.Cl.Stats[protocol.StatItems]&protocol.ItemNailgun != 0 {
		c.macroAppend(tp_name_ng.String())
	}
	if c.Cl.Stats[protocol.StatItems]&protocol.ItemSuperShotgun != 0 {
		c.macroAppend(tp_name_ssg.String())
	}
	if c.Cl.Stats[protocol.StatItems]&protocol.ItemShotgun != 0 {
		c.macroAppend(tp_name_sg.String())
	}
	if c.Cl.Stats[protocol.StatItems]&protocol.ItemAxe != 0 {
		c.macroAppend(tp_name_axe.String())
	}

	if c.macro_buf == "" {
		c.macro_buf = qtext.Truncate(tp_name_none.String(), MAX_MACRO_VALUE)
	}

	return c.macro_buf
}

func (c *Client) Skin_To_TFSkin(myskin string) string {
	if !c.Cl.Teamfortress || c.Cl.Spectator != 0 || qtext.CompareFoldN(myskin, "tf_", 3) != 0 {
		c.macro_buf = qtext.Truncate(myskin, MAX_MACRO_VALUE)
	} else {
		if qtext.CompareFold(myskin, "tf_demo") == 0 {
			c.macro_buf = qtext.Truncate("demoman", MAX_MACRO_VALUE)
		} else if qtext.CompareFold(myskin, "tf_eng") == 0 {
			c.macro_buf = qtext.Truncate("engineer", MAX_MACRO_VALUE)
		} else if qtext.CompareFold(myskin, "tf_snipe") == 0 {
			c.macro_buf = qtext.Truncate("sniper", MAX_MACRO_VALUE)
		} else if qtext.CompareFold(myskin, "tf_sold") == 0 {
			c.macro_buf = qtext.Truncate("soldier", MAX_MACRO_VALUE)
		} else {
			c.macro_buf = qtext.Truncate(myskin[3:], MAX_MACRO_VALUE)
		}
	}
	return c.macro_buf
}

func (c *Client) Macro_TF_Skin() string {
	return c.Skin_To_TFSkin(protocol.InfoValue(c.Cl.Players[c.Cl.Playernum].userinfo, "skin"))
}

func (c *Client) Macro_LastDrop() string {
	if c.vars.lastdrop_time != 0 {
		return c.vars.lastdroploc
	} else {
		return tp_name_someplace.String()
	}
}

func (c *Client) Macro_LastTrigger_Match() string {
	return c.vars.lasttrigger_match
}

func (c *Client) Macro_LastDropTime() string {
	if c.vars.lastdrop_time != 0 {
		c.macro_buf = qtext.Snprintf(32, "%d", int(c.Cls.Realtime-c.vars.lastdrop_time))
	} else {
		c.macro_buf = qtext.Snprintf(32, "%d", -1)
	}
	return c.macro_buf
}

func (c *Client) Macro_Need() string {
	var i, weapon int
	var needammo string
	var haveammo bool

	c.macro_buf = ""

	// check armor
	if (c.Cl.Stats[protocol.StatItems]&protocol.ItemArmor1 != 0 && float32(c.Cl.Stats[protocol.StatArmor]) < tp_need_ga.Float()) ||
		(c.Cl.Stats[protocol.StatItems]&protocol.ItemArmor2 != 0 && float32(c.Cl.Stats[protocol.StatArmor]) < tp_need_ya.Float()) ||
		(c.Cl.Stats[protocol.StatItems]&protocol.ItemArmor3 != 0 && float32(c.Cl.Stats[protocol.StatArmor]) < tp_need_ra.Float()) ||
		(c.Cl.Stats[protocol.StatItems]&(protocol.ItemArmor1|protocol.ItemArmor2|protocol.ItemArmor3) == 0 &&
			(tp_need_ga.Float() != 0 || tp_need_ya.Float() != 0 || tp_need_ra.Float() != 0)) {
		c.macro_buf = qtext.Truncate(tp_name_armor.String(), MAX_MACRO_VALUE)
	}

	// check health
	if tp_need_health.Float() != 0 && float32(c.Cl.Stats[protocol.StatHealth]) < tp_need_health.Float() {
		c.macroAppend(tp_name_health.String())
	}

	if c.Cl.Teamfortress {
		if float32(c.Cl.Stats[protocol.StatRockets]) < tp_need_rockets.Float() {
			c.macroAppend(tp_name_rockets.String())
		}
		if float32(c.Cl.Stats[protocol.StatShells]) < tp_need_shells.Float() {
			c.macroAppend(tp_name_shells.String())
		}
		if float32(c.Cl.Stats[protocol.StatNails]) < tp_need_nails.Float() {
			c.macroAppend(tp_name_nails.String())
		}
		if float32(c.Cl.Stats[protocol.StatCells]) < tp_need_cells.Float() {
			c.macroAppend(tp_name_cells.String())
		}
		goto done
	}
	// check weapon
	weapon = 0
	for i = len(tp_need_weapon.String()) - 1; i >= 0; i-- {
		switch tp_need_weapon.String()[i] {
		case '2':
			if c.Cl.Stats[protocol.StatItems]&protocol.ItemShotgun != 0 {
				weapon = 2
			}
		case '3':
			if c.Cl.Stats[protocol.StatItems]&protocol.ItemSuperShotgun != 0 {
				weapon = 3
			}
		case '4':
			if c.Cl.Stats[protocol.StatItems]&protocol.ItemNailgun != 0 {
				weapon = 4
			}
		case '5':
			if c.Cl.Stats[protocol.StatItems]&protocol.ItemSuperNailgun != 0 {
				weapon = 5
			}
		case '6':
			if c.Cl.Stats[protocol.StatItems]&protocol.ItemGrenadeLauncher != 0 {
				weapon = 6
			}
		case '7':
			if c.Cl.Stats[protocol.StatItems]&protocol.ItemRocketLauncher != 0 {
				weapon = 7
			}
		case '8':
			if c.Cl.Stats[protocol.StatItems]&protocol.ItemLightning != 0 {
				weapon = 8
			}
		}
		if weapon != 0 {
			break
		}
	}

	if weapon == 0 {
		c.macroAppend(tp_name_weapon.String())
	} else {
		if tp_need_rl.Float() != 0 && c.Cl.Stats[protocol.StatItems]&protocol.ItemRocketLauncher == 0 {
			c.macroAppend(tp_name_rl.String())
		}

		switch weapon {
		case 2, 3:
			if float32(c.Cl.Stats[protocol.StatShells]) < tp_need_shells.Float() {
				needammo = tp_name_shells.String()
				haveammo = true
			}
		case 4, 5:
			if float32(c.Cl.Stats[protocol.StatNails]) < tp_need_nails.Float() {
				needammo = tp_name_nails.String()
				haveammo = true
			}
		case 6, 7:
			if float32(c.Cl.Stats[protocol.StatRockets]) < tp_need_rockets.Float() {
				needammo = tp_name_rockets.String()
				haveammo = true
			}
		case 8:
			if float32(c.Cl.Stats[protocol.StatCells]) < tp_need_cells.Float() {
				needammo = tp_name_cells.String()
				haveammo = true
			}
		}

		if haveammo {
			c.macroAppend(needammo)
		}
	}

done:
	if c.macro_buf == "" {
		c.macro_buf = qtext.Truncate(tp_name_nothing.String(), MAX_MACRO_VALUE)
	}

	return c.macro_buf
}

func (c *Client) Macro_Point_LED() string {
	c.TP_FindPoint()

	if c.vars.pointtype == POINT_TYPE_ENEMY {
		return tp_name_status_red.String()
	} else if c.vars.pointtype == POINT_TYPE_TEAMMATE {
		return tp_name_status_green.String()
	} else if c.vars.pointtype == POINT_TYPE_POWERUP {
		return tp_name_status_yellow.String()
	} else { // POINT_TYPE_ITEM
		return tp_name_status_blue.String()
	}
}

func (c *Client) Macro_MyStatus_LED() string {
	var count int
	var save_need_rl float32
	var s string
	var save_separator string
	const separator = "/"

	save_need_rl = tp_need_rl.Float()
	save_separator = tp_name_separator.String()
	tp_need_rl.SetFloatRaw(0)
	tp_name_separator.SetStringRaw(separator)
	s = c.Macro_Need()
	tp_need_rl.SetFloatRaw(save_need_rl)
	tp_name_separator.SetStringRaw(save_separator)

	if s == tp_name_nothing.String() {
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
		c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%s", tp_name_status_green.String())
	} else if count <= 1 {
		c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%s", tp_name_status_yellow.String())
	} else {
		c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%s", tp_name_status_red.String())
	}

	return c.macro_buf
}

func (c *Client) Macro_EnemyStatus_LED() string {
	c.CountNearbyPlayers(false)
	if c.vars.numenemies == 0 {
		c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "\xffl%s\xff", tp_name_status_green.String())
	} else if c.vars.numenemies <= c.vars.numfriendlies {
		c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "\xffl%s\xff", tp_name_status_yellow.String())
	} else {
		c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "\xffl%s\xff", tp_name_status_red.String())
	}

	c.suppress = true
	return c.macro_buf
}

const (
	TP_PENT = 1
	TP_QUAD = 2
	TP_RING = 4
)

func (c *Client) Macro_LastSeenPowerup() string {
	if c.vars.enemy_powerups_time == 0 || c.Cls.Realtime-c.vars.enemy_powerups_time > 5 {
		c.macro_buf = qtext.Truncate(tp_name_quad.String(), MAX_MACRO_VALUE)
	} else {
		c.macro_buf = ""
		if c.vars.enemy_powerups&TP_QUAD != 0 {
			c.macro_buf = qtext.Append(c.macro_buf, tp_name_quad.String(), MAX_MACRO_VALUE)
		}
		if c.vars.enemy_powerups&TP_PENT != 0 {
			c.macroAppend(tp_name_pent.String())
		}
		if c.vars.enemy_powerups&TP_RING != 0 {
			c.macroAppend(tp_name_ring.String())
		}
	}
	return c.macro_buf
}

// C trims the "\x7f!<player>\n" marker in place; the result goes back through buf
func (c *Client) TP_SuppressMessage(buf *string) bool {
	var len_ int

	if len_ = len(*buf); len_ < 4 {
		return false
	}

	s := (*buf)[len_-4:]

	if s[0] == 0x7F && s[1] == '!' && s[3] == '\n' {
		*buf = (*buf)[:len_-4] + "\n"
		return !c.Cls.Demoplayback && c.Cl.Spectator == 0 && int(s[2])-'A' == c.Cl.Playernum
	}

	return false
}

// strips the quotes and the hidden-text markers from buf and prints the
// visible part locally
func (c *Client) TP_PrintHiddenMessage(buf *string) {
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

	if c.Cls.Demoplayback {
		return
	}

	name = protocol.InfoValue(c.Cl.Players[c.Cl.Playernum].userinfo, "name")
	if len(name) >= 32 {
		name = name[:31]
	}

	var msg string
	if team {
		msg = qtext.Snprintf(4096, "(%s): %s\n", name, TP_ParseFunChars(string(dest), true))
	} else {
		msg = qtext.Snprintf(4096, "%s: %s\n", name, TP_ParseFunChars(string(dest), true))
	}

	flags = c.TP_CategorizeMessage(msg, &offset)

	if flags == 2 {
		tail, ok := c.TP_FilterMessage(msg[offset:])
		msg = msg[:offset] + tail
		if !ok {
			return
		}
	}

	if cl_chatsound.Float() != 0 {
		c.mixer.StartLocal("misc/talk.wav")
	}

	if cl_nofake.Float() == 1 || (cl_nofake.Float() == 2 && flags != 2) {
		m := []byte(msg)
		for i := range m {
			if m[i] == 0x0D || (m[i] == 0x0A && i+1 < len(m)) {
				m[i] = ' '
			}
		}
		msg = string(m)
	}

	console.Printf("%s", TP_ParseWhiteText(msg, team, offset))
}

func (c *Client) CountNearbyPlayers(dead bool) {
	var i int
	var state *player_state_t
	var info *Player_info_t

	if c.Cls.Framecount == c.countnearby_lastframecount {
		return
	}
	c.countnearby_lastframecount = c.Cls.Framecount

	c.vars.numenemies = 0
	c.vars.numfriendlies = 0

	if c.Cl.Spectator == 0 && !dead {
		c.vars.numfriendlies++
	}

	if c.Cl.oldparsecount == 0 || c.Cl.Parsecount == 0 || c.Cls.State < Ca_active {
		return
	}

	for i = 0; i < protocol.MaxClients; i++ {
		state = &c.Cl.Frames[c.Cl.oldparsecount&protocol.UpdateMask].Playerstate[i]
		info = &c.Cl.Players[i]
		if i != c.Cl.Playernum && state.Messagenum == c.Cl.oldparsecount && info.Spectator == 0 && !ISDEAD(state.Frame) {
			if c.Cl.Teamplay != 0 && info.Team == c.TP_PlayerTeam() {
				c.vars.numfriendlies++
			} else {
				c.vars.numenemies++
			}
		}
	}
}

func (c *Client) Macro_CountNearbyEnemyPlayers() string {
	c.CountNearbyPlayers(false)
	c.macro_buf = fmt.Sprintf("\xffz%d\xff", c.vars.numenemies)
	c.suppress = true
	return c.macro_buf
}

func (c *Client) Macro_Count_Last_NearbyEnemyPlayers() string {
	if c.vars.deathtrigger_time != 0 && c.Cls.Realtime-c.vars.deathtrigger_time <= 5 {
		c.macro_buf = fmt.Sprintf("\xffz%d\xff", c.vars.last_numenemies)
	} else {
		c.CountNearbyPlayers(false)
		c.macro_buf = fmt.Sprintf("\xffz%d\xff", c.vars.numenemies)
	}
	c.suppress = true
	return c.macro_buf
}

func (c *Client) Macro_CountNearbyFriendlyPlayers() string {
	c.CountNearbyPlayers(false)
	c.macro_buf = fmt.Sprintf("\xffz%d\xff", c.vars.numfriendlies)
	c.suppress = true
	return c.macro_buf
}

func (c *Client) Macro_Count_Last_NearbyFriendlyPlayers() string {
	if c.vars.deathtrigger_time != 0 && c.Cls.Realtime-c.vars.deathtrigger_time <= 5 {
		c.macro_buf = fmt.Sprintf("\xffz%d\xff", c.vars.last_numfriendlies)
	} else {
		c.CountNearbyPlayers(false)
		c.macro_buf = fmt.Sprintf("\xffz%d\xff", c.vars.numfriendlies)
	}
	c.suppress = true
	return c.macro_buf
}

// Note: longer macro names like "armortype" must be defined
// _before_ the shorter ones like "armor" to be parsed properly
func (c *Client) TP_AddMacros() {
	teamplay := true /* Yeah, I should fix this up some day */

	cmd.AddMacro("qt", Macro_Quote_f)
	cmd.AddMacro("latency", c.Macro_Latency)
	cmd.AddMacro("time", c.Macro_Time)
	cmd.AddMacro("date", c.Macro_Date)

	cmd.AddMacroFlags("health", c.Macro_Health, teamplay)
	cmd.AddMacroFlags("armortype", c.Macro_ArmorType, teamplay)
	cmd.AddMacroFlags("armor", c.Macro_Armor, teamplay)

	cmd.AddMacroFlags("shells", c.Macro_Shells, teamplay)
	cmd.AddMacroFlags("nails", c.Macro_Nails, teamplay)
	cmd.AddMacroFlags("rockets", c.Macro_Rockets, teamplay)
	cmd.AddMacroFlags("cells", c.Macro_Cells, teamplay)

	cmd.AddMacro("weaponnum", c.Macro_WeaponNum)
	cmd.AddMacroFlags("weapons", c.Macro_Weapons, teamplay)
	cmd.AddMacro("weapon", c.Macro_Weapon)

	cmd.AddMacroFlags("ammo", c.Macro_Ammo, teamplay)

	cmd.AddMacroFlags("bestweapon", c.Macro_BestWeapon, teamplay)
	cmd.AddMacroFlags("bestammo", c.Macro_BestAmmo, teamplay)

	cmd.AddMacroFlags("powerups", c.Macro_Powerups, teamplay)

	cmd.AddMacroFlags("location", c.Macro_Location, teamplay)
	cmd.AddMacroFlags("deathloc", c.Macro_LastDeath, teamplay)

	cmd.AddMacroFlags("tookatloc", c.Macro_TookAtLoc, teamplay)
	cmd.AddMacroFlags("tookloc", c.Macro_TookLoc, teamplay)
	cmd.AddMacroFlags("took", c.Macro_Took, teamplay)

	cmd.AddMacroFlags("pointatloc", c.Macro_PointNameAtLocation, teamplay)
	cmd.AddMacroFlags("pointloc", c.Macro_PointLocation, teamplay)
	cmd.AddMacroFlags("point", c.Macro_PointName, teamplay)

	cmd.AddMacroFlags("need", c.Macro_Need, teamplay)

	cmd.AddMacroFlags("droploc", c.Macro_LastDrop, teamplay)
	cmd.AddMacroFlags("droptime", c.Macro_LastDropTime, teamplay)

	cmd.AddMacro("tf_skin", c.Macro_TF_Skin)

	cmd.AddMacro("triggermatch", c.Macro_LastTrigger_Match)

	cmd.AddMacroFlags("ledpoint", c.Macro_Point_LED, teamplay)
	cmd.AddMacroFlags("ledstatus", c.Macro_MyStatus_LED, teamplay)
}

/********************** MACRO/FUNCHAR/WHITE TEXT PARSING **********************/

const MAX_MACRO_STRING = 2048

func TP_ParseWhiteText(s string, team bool, offset int) string {
	var out []byte

	parsewhite := cl_parseWhiteText.Float() == 1 || (cl_parseWhiteText.Float() == 2 && team)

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
func (c *Client) TP_ParseMacroString(s string) string {
	var buf []byte
	var macro_string string
	var mbuf string

	if cl_parseSay.Float() == 0 {
		return s
	}

	c.suppress = false

	p := 0
	for p < len(s) && len(buf) < MAX_MACRO_STRING-1 {
		// check %[P], etc
		if s[p] == '%' && qtext.At(s, p+1) == '[' && qtext.At(s, p+2) != 0 && qtext.At(s, p+3) == ']' {
			switch s[p+2] {
			case 'a':
				macro_string = c.Macro_ArmorType()
				if macro_string == tp_name_none.String() {
					macro_string = "a"
				}
				if c.Cl.Stats[protocol.StatArmor] < 30 {
					mbuf = qtext.Snprintf(MAX_MACRO_VALUE, "\x10%s:%d\x11", macro_string, c.Cl.Stats[protocol.StatArmor])
				} else {
					mbuf = qtext.Snprintf(MAX_MACRO_VALUE, "%s:%d", macro_string, c.Cl.Stats[protocol.StatArmor])
				}
				macro_string = mbuf

			case 'h':
				if c.Cl.Stats[protocol.StatHealth] >= 50 {
					c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", c.Cl.Stats[protocol.StatHealth])
				} else {
					c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "\x10%d\x11", c.Cl.Stats[protocol.StatHealth])
				}
				macro_string = c.macro_buf

			case 'p', 'P':
				macro_string = c.Macro_Powerups()
				if macro_string != tp_name_none.String() {
					mbuf = qtext.Snprintf(MAX_MACRO_VALUE, "\x10%s\x11", macro_string)
				} else {
					mbuf = ""
				}
				macro_string = mbuf

			default:
				buf = append(buf, s[p])
				p++
				continue
			}
			if len(buf)+len(macro_string) >= MAX_MACRO_STRING-1 {
				sys.Fatalf("TP_ParseMacroString: macro string length > MAX_MACRO_STRING)")
			}
			buf = append(buf, macro_string...)
			p += 4 // skip %[<char>]
			continue
		}

		// check %a, etc
		if s[p] == '%' {
			switch qtext.At(s, p+1) {
			case 'a':
				macro_string = c.Macro_Armor()
			case 'A':
				macro_string = c.Macro_ArmorType()
			case 'b':
				macro_string = c.Macro_BestWeaponAndAmmo()
			case 'c':
				macro_string = c.Macro_Cells()
			case 'd':
				macro_string = c.Macro_LastDeath()
			case 'h':
				macro_string = c.Macro_Health()
			case 'i':
				macro_string = c.Macro_TookAtLoc()
			case 'j':
				macro_string = c.Macro_LastPointAtLoc()
			case 'k':
				macro_string = c.Macro_LastTookOrPointed()
			case 'l':
				macro_string = c.Macro_Location()
			case 'L':
				macro_string = c.Macro_Last_Location()
			case 'm':
				macro_string = c.Macro_LastTookOrPointed()

			case 'o':
				macro_string = c.Macro_CountNearbyFriendlyPlayers()
			case 'e':
				macro_string = c.Macro_CountNearbyEnemyPlayers()
			case 'O':
				macro_string = c.Macro_Count_Last_NearbyFriendlyPlayers()
			case 'E':
				macro_string = c.Macro_Count_Last_NearbyEnemyPlayers()

			case 'P', 'p':
				macro_string = c.Macro_Powerups()
			case 'q':
				macro_string = c.Macro_LastSeenPowerup()
			case 'r':
				macro_string = c.Macro_LastReportedLoc()
			case 's':
				macro_string = c.Macro_EnemyStatus_LED()
			case 'S':
				macro_string = c.Macro_TF_Skin()
			case 't':
				macro_string = c.Macro_PointNameAtLocation()
			case 'u':
				macro_string = c.Macro_Need()
			case 'w':
				macro_string = c.Macro_WeaponAndAmmo()
			case 'x':
				macro_string = c.Macro_PointName()
			case 'X':
				macro_string = c.Macro_Took()
			case 'y':
				macro_string = c.Macro_PointLocation()
			case 'Y':
				macro_string = c.Macro_TookLoc()
			case '%':
				macro_string = "%"
			default:
				buf = append(buf, s[p])
				p++
				continue
			}
			if len(buf)+len(macro_string) >= MAX_MACRO_STRING-1 {
				sys.Fatalf("TP_ParseMacroString: macro string length > MAX_MACRO_STRING)")
			}
			buf = append(buf, macro_string...)
			p += 2 // skip % and letter
			continue
		}
		buf = append(buf, s[p])
		p++
	}

	if c.suppress {
		quotes := false

		str := string(buf)
		c.TP_PrintHiddenMessage(&str)
		if len(str) > 0 && str[len(str)-1] == '"' {
			str = str[:len(str)-1]
			quotes = true
		}
		str += string([]byte{0x7f, '!', byte('A' + c.Cl.Playernum)})
		if quotes {
			str += "\""
		}
		return str
	}

	return string(buf)
}

// Doesn't check for overflows, so strlen(s) should be < MAX_MACRO_STRING
func TP_ParseFunChars(s string, chat bool) string {
	var out []byte
	var c byte

	if cl_parseFunChars.Float() == 0 {
		return s
	}

	for p := 0; p < len(s) && len(out) < MAX_MACRO_STRING; {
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

func (c *Client) TP_CalculateSkinForPlayer(slot uint) {
	var ourplayernum int
	var isteam bool
	var skin string
	var state *player_state_t
	var effects uint

	skin = protocol.InfoValue(c.Cl.Players[slot].userinfo, "skin")

	if c.Cl.Spectator != 0 {
		ourplayernum = c.Cam_TrackNum()
	} else {
		ourplayernum = c.Cl.Playernum
	}

	if !c.Cl.Teamfortress && c.Cl.fpd&FPD_NO_FORCE_SKIN == 0 {
		if ourplayernum == -1 {
			ourplayernum = c.ourlastplayernum
		} else {
			c.ourlastplayernum = ourplayernum
		}

		if ourplayernum == -1 {
			isteam = false
		} else {
			isteam = c.Cl.Teamplay != 0 && c.Cl.Players[ourplayernum].Team == c.Cl.Players[slot].Team
		}

		if isteam && cl_teamskin.String() != "" {
			skin = cl_teamskin.String()
		} else if !isteam && cl_enemyskin.String() != "" {
			skin = cl_enemyskin.String()
		}

		state = &c.Cl.Frames[c.Cl.Parsecount&protocol.UpdateMask].Playerstate[slot]
		if state.Messagenum == c.Cl.Parsecount {
			effects = uint(state.effects)

			if effects&(EF_BLUE|EF_RED) == (EF_BLUE | EF_RED) {
				if isteam && cl_teambothskin.String() != "" {
					skin = cl_teambothskin.String()
				} else if !isteam && cl_enemybothskin.String() != "" {
					skin = cl_enemybothskin.String()
				}
			} else if effects&EF_BLUE != 0 {
				if isteam && cl_teamquadskin.String() != "" {
					skin = cl_teamquadskin.String()
				} else if !isteam && cl_enemyquadskin.String() != "" {
					skin = cl_enemyquadskin.String()
				}
			} else if effects&EF_RED != 0 {
				if isteam && cl_teampentskin.String() != "" {
					skin = cl_teampentskin.String()
				} else if !isteam && cl_enemypentskin.String() != "" {
					skin = cl_enemypentskin.String()
				}
			}
		}
	}

	c.Cl.Players[slot].Skin = qtext.Truncate(skin, 64)
}

func (c *Client) TP_CalculateColoursForPlayer(slot uint) {
	var ourplayernum int
	var isteam bool

	if c.Cl.Spectator != 0 {
		ourplayernum = c.Cam_TrackNum()
	} else {
		ourplayernum = c.Cl.Playernum
	}

	if ourplayernum == -1 {
		ourplayernum = c.ourlastplayernum
	} else {
		c.ourlastplayernum = ourplayernum
	}

	if ourplayernum == -1 {
		isteam = false
	} else {
		isteam = c.Cl.Teamplay != 0 && c.Cl.Players[ourplayernum].Team == c.Cl.Players[slot].Team
	}

	if isteam {
		if c.Cl_teamtopcolor != -1 {
			c.Cl.Players[slot].TopColor = byte(c.Cl_teamtopcolor)
			c.Cl.Players[slot].BottomColor = byte(c.Cl_teambottomcolor)
		} else {
			c.Cl.Players[slot].TopColor = c.Cl.Players[slot].Real_topcolor
			c.Cl.Players[slot].BottomColor = c.Cl.Players[slot].Real_bottomcolor
		}
	} else {
		if c.Cl_enemytopcolor != -1 {
			c.Cl.Players[slot].TopColor = byte(c.Cl_enemytopcolor)
			c.Cl.Players[slot].BottomColor = byte(c.Cl_enemybottomcolor)
		} else {
			c.Cl.Players[slot].TopColor = c.Cl.Players[slot].Real_topcolor
			c.Cl.Players[slot].BottomColor = c.Cl.Players[slot].Real_bottomcolor
		}
	}
}

func (c *Client) TP_RecalculateSkins() {
	var i uint

	for i = 0; i < protocol.MaxClients; i++ {
		if c.Cl.Players[i].Name != "" && c.Cl.Players[i].Spectator == 0 {
			c.TP_CalculateSkinForPlayer(i)
		}
	}
}

func (c *Client) TP_RecalculateColours() {
	var i uint

	for i = 0; i < protocol.MaxClients; i++ {
		if c.Cl.Players[i].Name != "" && c.Cl.Players[i].Spectator == 0 {
			c.TP_CalculateColoursForPlayer(i)
		}
	}
}

func (c *Client) OnChangeSkinForcing(v *cvar.Var) {
	c.TP_RecalculateSkins()
}

func (c *Client) TP_Frame() {
	var num int

	if c.Cl.Spectator != 0 {
		num = c.Cam_TrackNum()
		if num != -1 && num != c.ourlastplayernum {
			c.TP_RecalculateSkins()
			c.TP_RecalculateColours()
		}
	}
}

func (c *Client) TP_ColorForcing(topcolor, bottomcolor *int) {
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

		c.TP_RecalculateColours()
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

	c.TP_RecalculateColours()
}

func (c *Client) TP_TeamColor_f() {
	c.TP_ColorForcing(&c.Cl_teamtopcolor, &c.Cl_teambottomcolor)
}

func (c *Client) TP_EnemyColor_f() {
	c.TP_ColorForcing(&c.Cl_enemytopcolor, &c.Cl_enemybottomcolor)
}

/********************************* .LOC FILES *********************************/

type locdata_t struct {
	coord qmath.Vec3
	name  string
	next  *locdata_t
}

func (c *Client) TP_ClearLocs() {
	c.locdata = nil
}

func (c *Client) TP_AddLocNode(coord qmath.Vec3, name string) {
	var newnode, node *locdata_t

	newnode = &locdata_t{}
	newnode.name = name
	newnode.next = nil
	newnode.coord = coord

	if c.locdata == nil {
		c.locdata = newnode
		return
	}

	for node = c.locdata; node.next != nil; node = node.next {
	}

	node.next = newnode
}

func locSkipBlanks(buf []byte, p *int) {
	for at2(buf, *p) == ' ' || at2(buf, *p) == '\t' || at2(buf, *p) == '\r' {
		*p++
	}
}

func locSkipToEOL(buf []byte, p *int) {
	for at2(buf, *p) != '\n' && at2(buf, *p) != 0 {
		*p++
	}
	if at2(buf, *p) == '\n' {
		*p++
	}
}

// at for a byte buffer: 0 past the end, like the NUL FS_LoadFile appends in C
func at2(b []byte, i int) byte {
	if i < len(b) {
		return b[i]
	}
	return 0
}

func (c *Client) TP_LoadLocFile(path string, quiet bool) bool {
	var buf []byte
	var p int
	var locname string
	var location []byte
	var i, n, sign, line, loc_numentries int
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

	c.TP_ClearLocs()
	loc_numentries = 0

	// Parse the whole file now
	p = 0
	line = 0

	for {
		line++
		locSkipBlanks(buf, &p)

		if at2(buf, p) == 0 {
			break
		} else if buf[p] == '\n' {
			p++
			continue
		} else if buf[p] == '/' && at2(buf, p+1) == '/' {
			locSkipToEOL(buf, &p)
			continue
		}

		// parse three ints
		for i = 0; i < 3; i++ {
			n = 0
			sign = 1
		parse:
			for {
				if at2(buf, p) == 0 {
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

		if at2(buf, p) == 0 {
			break
		}

		// parse location name
		overflow = false
		location = location[:0]
	name:
		for {
			switch ch := at2(buf, p); ch {
			case '\r':
				p++
			case '\n', 0:
				c.TP_AddLocNode(coord, string(location))
				loc_numentries++
				if ch == '\n' {
					p++
				}

				break name
			default:
				if len(location) < MAX_LOC_NAME-1 {
					location = append(location, ch)
				} else if !overflow {
					overflow = true
					console.Printf("Locfile warning (line %d): truncating loc name to %d chars\n", line, MAX_LOC_NAME-1)
				}
				p++
			}
		}
	}

	if loc_numentries != 0 {
		if !quiet {
			console.Printf("Loaded locfile \"%s\" (%d loc points)\n", qtext.FileName(locname), loc_numentries)
		}
	} else {
		c.TP_ClearLocs()
		if !quiet {
			console.Printf("Locfile \"%s\" was empty\n", qtext.FileName(locname))
		}
	}

	return true
}

func (c *Client) TP_LoadLocFile_f() {
	if qtext.Argc() != 2 {
		console.Printf("loadloc <filename> : load a loc file\n")
		return
	}
	c.TP_LoadLocFile(qtext.Argv(1), false)
}

type locmacro_t struct {
	macro string
	val   string
}

var locmacros = []locmacro_t{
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

var NUM_LOCMACROS = len(locmacros)

func (c *Client) TP_LocationName(location qmath.Vec3) string {
	var in string
	var ii int
	var out []byte
	var value string
	var i int
	var dist, mindist float32
	var vec qmath.Vec3
	var node, best *locdata_t
	var v *cvar.Var

	if c.locdata == nil || c.Cls.State != Ca_active {
		return tp_name_someplace.String()
	}

	if c.tp_locationname_recursive {
		return ""
	}

	best = nil
	mindist = 0

	for node = c.locdata; node != nil; node = node.next {
		vec = qmath.Sub(location, node.coord)
		dist = vec[0]*vec[0] + vec[1]*vec[1] + vec[2]*vec[2]
		if best == nil || dist < mindist {
			best = node
			mindist = dist
		}
	}

	in = best.name
	for ii < len(in) && len(out) < MAX_LOC_NAME-1 {
		if qtext.CompareFoldN(in[ii:], "$loc_name_", 10) == 0 {
			ii += 10
			for i = 0; i < NUM_LOCMACROS; i++ {
				if qtext.CompareFoldN(in[ii:], locmacros[i].macro, uint(len(locmacros[i].macro))) == 0 {
					if v = cvar.Find(fmt.Sprintf("loc_name_%s", locmacros[i].macro)); v != nil {
						value = v.String()
					} else {
						value = locmacros[i].val
					}
					if len(out) >= MAX_LOC_NAME-len(value)-1 {
						goto done_locmacros
					}
					out = append(out, value...)
					ii += len(locmacros[i].macro)
					break
				}
			}
			if i == NUM_LOCMACROS {
				if len(out) >= MAX_LOC_NAME-10-1 {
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

	c.tp_locationname_recursive = true
	buf := cmd.Expand(string(out), 1024)
	c.tp_locationname_recursive = false

	return buf
}
