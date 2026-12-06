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

package engine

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
var name_short = cvar.Var{Name: "name_short", Default: "unn", Flags: cvar.Archive}

var cl_teamskin = cvar.Var{Name: "teamskin", Default: ""}
var cl_enemyskin = cvar.Var{Name: "enemyskin", Default: ""}
var cl_teamquadskin = cvar.Var{Name: "teamquadskin", Default: ""}
var cl_enemyquadskin = cvar.Var{Name: "enemyquadskin", Default: ""}
var cl_teampentskin = cvar.Var{Name: "teampentskin", Default: ""}
var cl_enemypentskin = cvar.Var{Name: "enemypentskin", Default: ""}
var cl_teambothskin = cvar.Var{Name: "teambothskin", Default: ""}
var cl_enemybothskin = cvar.Var{Name: "enemybothskin", Default: ""}

// the callback reads these cvars back, which Go rejects as an initialisation cycle in the literals
func init() {
	for _, v := range []*cvar.Var{&cl_teamskin, &cl_enemyskin, &cl_teamquadskin, &cl_enemyquadskin, &cl_teampentskin, &cl_enemypentskin, &cl_teambothskin, &cl_enemybothskin} {
		v.PostChange = OnChangeSkinForcing
	}
}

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

var suppress bool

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
	stat_framecounts  [protocol.MAX_CL_STATS]int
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

var vars tvars_t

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

func TP_ExecTrigger(trigger string) {
	var i, j, numteammates int
	var alias *cmd.Alias

	if tp_triggers.Float() == 0 || cls.demoplayback || cl.spectator != 0 {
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
		if cl.teamplay == 0 {
			return
		}

		numteammates = 0
		for j = 0; j < protocol.MAX_CLIENTS; j++ {
			if cl.players[j].name != "" && cl.players[j].spectator == 0 && j != cl.playernum {
				if cl.players[j].team == cl.players[cl.playernum].team {
					numteammates++
				}
			}
		}

		if numteammates == 0 {
			return
		}
	}

	if alias = cmd.FindAlias(trigger); alias != nil {
		if Ruleset_AllowFTrigger(trigger) {
			cmd.MainBuffer.AddText(fmt.Sprintf("%s\n", alias.Value))
		}
	}
}

/*********************************** MACROS ***********************************/

const MAX_MACRO_VALUE = 256

var macro_buf = ""

// the "separator, then the name" step the item macros repeat
func macroAppend(name string) {
	if macro_buf != "" {
		macro_buf = qtext.Append(macro_buf, tp_name_separator.String(), MAX_MACRO_VALUE)
	}
	macro_buf = qtext.Append(macro_buf, name, MAX_MACRO_VALUE)
}

func Macro_Quote_f() string {
	return "\""
}

func Macro_Latency() string {
	macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", qmath.Rint(float64(cls.latency*1000)))
	return macro_buf
}

func Macro_Health() string {
	macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", cl.stats[protocol.STAT_HEALTH])
	return macro_buf
}

func Macro_Armor() string {
	macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", cl.stats[protocol.STAT_ARMOR])
	return macro_buf
}

func Macro_Shells() string {
	macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", cl.stats[protocol.STAT_SHELLS])
	return macro_buf
}

func Macro_Nails() string {
	macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", cl.stats[protocol.STAT_NAILS])
	return macro_buf
}

func Macro_Rockets() string {
	macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", cl.stats[protocol.STAT_ROCKETS])
	return macro_buf
}

func Macro_Cells() string {
	macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", cl.stats[protocol.STAT_CELLS])
	return macro_buf
}

func Macro_Ammo() string {
	macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", cl.stats[protocol.STAT_AMMO])
	return macro_buf
}

func Weapon_NumToString(num int) string {
	switch num {
	case protocol.IT_AXE:
		return tp_name_axe.String()
	case protocol.IT_SHOTGUN:
		return tp_name_sg.String()
	case protocol.IT_SUPER_SHOTGUN:
		return tp_name_ssg.String()
	case protocol.IT_NAILGUN:
		return tp_name_ng.String()
	case protocol.IT_SUPER_NAILGUN:
		return tp_name_sng.String()
	case protocol.IT_GRENADE_LAUNCHER:
		return tp_name_gl.String()
	case protocol.IT_ROCKET_LAUNCHER:
		return tp_name_rl.String()
	case protocol.IT_LIGHTNING:
		return tp_name_lg.String()
	default:
		return tp_name_none.String()
	}
}

func Macro_Weapon() string {
	return Weapon_NumToString(cl.stats[protocol.STAT_ACTIVEWEAPON])
}

func Macro_WeaponAndAmmo() string {
	weapon := Macro_Weapon()
	macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%s:%s", weapon, Macro_Ammo())
	return macro_buf
}

func Macro_WeaponNum() string {
	switch cl.stats[protocol.STAT_ACTIVEWEAPON] {

	case protocol.IT_AXE:
		return "1"
	case protocol.IT_SHOTGUN:
		return "2"
	case protocol.IT_SUPER_SHOTGUN:
		return "3"
	case protocol.IT_NAILGUN:
		return "4"
	case protocol.IT_SUPER_NAILGUN:
		return "5"
	case protocol.IT_GRENADE_LAUNCHER:
		return "6"
	case protocol.IT_ROCKET_LAUNCHER:
		return "7"
	case protocol.IT_LIGHTNING:
		return "8"
	default:
		return "0"
	}
}

func BestWeapon() int {
	var i int
	t := []string{tp_weapon_order.String(), "78654321"}

	for _, s := range t {
		for i = 0; i < len(s); i++ {
			switch s[i] {
			case '1':
				if cl.stats[protocol.STAT_ITEMS]&protocol.IT_AXE != 0 {
					return protocol.IT_AXE
				}
			case '2':
				if cl.stats[protocol.STAT_ITEMS]&protocol.IT_SHOTGUN != 0 {
					return protocol.IT_SHOTGUN
				}
			case '3':
				if cl.stats[protocol.STAT_ITEMS]&protocol.IT_SUPER_SHOTGUN != 0 {
					return protocol.IT_SUPER_SHOTGUN
				}
			case '4':
				if cl.stats[protocol.STAT_ITEMS]&protocol.IT_NAILGUN != 0 {
					return protocol.IT_NAILGUN
				}
			case '5':
				if cl.stats[protocol.STAT_ITEMS]&protocol.IT_SUPER_NAILGUN != 0 {
					return protocol.IT_SUPER_NAILGUN
				}
			case '6':
				if cl.stats[protocol.STAT_ITEMS]&protocol.IT_GRENADE_LAUNCHER != 0 {
					return protocol.IT_GRENADE_LAUNCHER
				}
			case '7':
				if cl.stats[protocol.STAT_ITEMS]&protocol.IT_ROCKET_LAUNCHER != 0 {
					return protocol.IT_ROCKET_LAUNCHER
				}
			case '8':
				if cl.stats[protocol.STAT_ITEMS]&protocol.IT_LIGHTNING != 0 {
					return protocol.IT_LIGHTNING
				}
			}
		}
	}
	return 0
}

func Macro_BestWeapon() string {
	switch BestWeapon() {
	case protocol.IT_AXE:
		return tp_name_axe.String()
	case protocol.IT_SHOTGUN:
		return tp_name_sg.String()
	case protocol.IT_SUPER_SHOTGUN:
		return tp_name_ssg.String()
	case protocol.IT_NAILGUN:
		return tp_name_ng.String()
	case protocol.IT_SUPER_NAILGUN:
		return tp_name_sng.String()
	case protocol.IT_GRENADE_LAUNCHER:
		return tp_name_gl.String()
	case protocol.IT_ROCKET_LAUNCHER:
		return tp_name_rl.String()
	case protocol.IT_LIGHTNING:
		return tp_name_lg.String()
	default:
		return tp_name_none.String()
	}
}

func Macro_BestAmmo() string {
	switch BestWeapon() {
	case protocol.IT_SHOTGUN, protocol.IT_SUPER_SHOTGUN:
		macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", cl.stats[protocol.STAT_SHELLS])
		return macro_buf

	case protocol.IT_NAILGUN, protocol.IT_SUPER_NAILGUN:
		macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", cl.stats[protocol.STAT_NAILS])
		return macro_buf

	case protocol.IT_GRENADE_LAUNCHER, protocol.IT_ROCKET_LAUNCHER:
		macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", cl.stats[protocol.STAT_ROCKETS])
		return macro_buf

	case protocol.IT_LIGHTNING:
		macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", cl.stats[protocol.STAT_CELLS])
		return macro_buf

	default:
		return "0"
	}
}

// needed for %b parsing
func Macro_BestWeaponAndAmmo() string {
	weapon := Macro_BestWeapon()
	macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%s:%s", weapon, Macro_BestAmmo())
	return macro_buf
}

func Macro_ArmorType() string {
	if cl.stats[protocol.STAT_ITEMS]&protocol.IT_ARMOR1 != 0 {
		return tp_name_armortype_ga.String()
	} else if cl.stats[protocol.STAT_ITEMS]&protocol.IT_ARMOR2 != 0 {
		return tp_name_armortype_ya.String()
	} else if cl.stats[protocol.STAT_ITEMS]&protocol.IT_ARMOR3 != 0 {
		return tp_name_armortype_ra.String()
	} else {
		return tp_name_none.String()
	}
}

func Macro_Powerups() string {
	var effects int

	macro_buf = ""

	if cl.stats[protocol.STAT_ITEMS]&protocol.IT_QUAD != 0 {
		macro_buf = qtext.Truncate(tp_name_quad.String(), MAX_MACRO_VALUE)
	}

	if cl.stats[protocol.STAT_ITEMS]&protocol.IT_INVULNERABILITY != 0 {
		macroAppend(tp_name_pent.String())
	}

	if cl.stats[protocol.STAT_ITEMS]&protocol.IT_INVISIBILITY != 0 {
		macroAppend(tp_name_ring.String())
	}

	effects = cl.frames[cl.parsecount&protocol.UPDATE_MASK].playerstate[cl.playernum].effects
	if effects&(EF_FLAG1|EF_FLAG2) != 0 /* CTF */ ||
		(cl.teamfortress && cl.stats[protocol.STAT_ITEMS]&(protocol.IT_KEY1|protocol.IT_KEY2) != 0) /* TF */ {
		macroAppend(tp_name_flag.String())
	}

	if macro_buf == "" {
		macro_buf = qtext.Truncate(tp_name_none.String(), MAX_MACRO_VALUE)
	}

	return macro_buf
}

func Macro_Location() string {
	vars.lastreportedloc = qtext.Truncate(TP_LocationName(cl.simorg), MAX_LOC_NAME)
	return vars.lastreportedloc
}

func Macro_LastDeath() string {
	if vars.deathtrigger_time != 0 {
		return vars.lastdeathloc
	}
	return tp_name_someplace.String()
}

func Macro_Last_Location() string {
	if vars.deathtrigger_time != 0 && cls.realtime-vars.deathtrigger_time <= 5 {
		vars.lastreportedloc = qtext.Truncate(vars.lastdeathloc, MAX_LOC_NAME)
	} else {
		vars.lastreportedloc = qtext.Truncate(TP_LocationName(cl.simorg), MAX_LOC_NAME)
	}
	return vars.lastreportedloc
}

func Macro_LastReportedLoc() string {
	if vars.lastreportedloc == "" {
		return tp_name_someplace.String()
	}
	return vars.lastreportedloc
}

func Macro_Time() string {
	macro_buf = time.Now().Format("15:04")
	return macro_buf
}

func Macro_Date() string {
	macro_buf = time.Now().Format("02.01.06")
	return macro_buf
}

// returns the last item picked up
func Macro_Took() string {
	if vars.tooktime == 0 || cls.realtime > vars.tooktime+TP_TOOK_EXPIRE_TIME {
		macro_buf = qtext.Truncate(tp_name_nothing.String(), MAX_MACRO_VALUE)
	} else {
		macro_buf = qtext.Truncate(vars.tookname, MAX_MACRO_VALUE)
	}
	return macro_buf
}

// returns location of the last item picked up
func Macro_TookLoc() string {
	if vars.tooktime == 0 || cls.realtime > vars.tooktime+TP_TOOK_EXPIRE_TIME {
		macro_buf = qtext.Truncate(tp_name_someplace.String(), MAX_MACRO_VALUE)
	} else {
		macro_buf = qtext.Truncate(vars.tookloc, MAX_MACRO_VALUE)
	}
	return macro_buf
}

// %i macro - last item picked up in "name at location" style
func Macro_TookAtLoc() string {
	if vars.tooktime == 0 || cls.realtime > vars.tooktime+TP_TOOK_EXPIRE_TIME {
		macro_buf = qtext.Truncate(tp_name_nothing.String(), MAX_MACRO_VALUE)
	} else {
		macro_buf = qtext.Truncate(fmt.Sprintf("%s %s %s", vars.tookname, tp_name_at.String(), vars.tookloc), MAX_MACRO_VALUE)
	}
	return macro_buf
}

// pointing calculations are CPU expensive, so the results are cached
// in vars.pointname & vars.pointloc
func Macro_PointName() string {
	TP_FindPoint()
	return vars.pointname
}

func Macro_PointLocation() string {
	TP_FindPoint()
	if vars.pointloc != "" {
		return vars.pointloc
	}
	return Macro_Location()
}

func Macro_LastPointAtLoc() string {
	if vars.pointtime == 0 || cls.realtime-vars.pointtime > TP_POINT_EXPIRE_TIME {
		macro_buf = qtext.Truncate(tp_name_nothing.String(), MAX_MACRO_VALUE)
	} else {
		loc := vars.pointloc
		if loc == "" {
			loc = Macro_Location()
		}
		macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%s %s %s", vars.pointname, tp_name_at.String(), loc)
	}
	return macro_buf
}

func Macro_PointNameAtLocation() string {
	TP_FindPoint()
	return Macro_LastPointAtLoc()
}

func Macro_Weapons() string {
	macro_buf = ""

	if cl.stats[protocol.STAT_ITEMS]&protocol.IT_LIGHTNING != 0 {
		macro_buf = qtext.Truncate(tp_name_lg.String(), MAX_MACRO_VALUE)
	}

	if cl.stats[protocol.STAT_ITEMS]&protocol.IT_ROCKET_LAUNCHER != 0 {
		macroAppend(tp_name_rl.String())
	}
	if cl.stats[protocol.STAT_ITEMS]&protocol.IT_GRENADE_LAUNCHER != 0 {
		macroAppend(tp_name_gl.String())
	}
	if cl.stats[protocol.STAT_ITEMS]&protocol.IT_SUPER_NAILGUN != 0 {
		macroAppend(tp_name_sng.String())
	}
	if cl.stats[protocol.STAT_ITEMS]&protocol.IT_NAILGUN != 0 {
		macroAppend(tp_name_ng.String())
	}
	if cl.stats[protocol.STAT_ITEMS]&protocol.IT_SUPER_SHOTGUN != 0 {
		macroAppend(tp_name_ssg.String())
	}
	if cl.stats[protocol.STAT_ITEMS]&protocol.IT_SHOTGUN != 0 {
		macroAppend(tp_name_sg.String())
	}
	if cl.stats[protocol.STAT_ITEMS]&protocol.IT_AXE != 0 {
		macroAppend(tp_name_axe.String())
	}

	if macro_buf == "" {
		macro_buf = qtext.Truncate(tp_name_none.String(), MAX_MACRO_VALUE)
	}

	return macro_buf
}

func Skin_To_TFSkin(myskin string) string {
	if !cl.teamfortress || cl.spectator != 0 || qtext.CompareFoldN(myskin, "tf_", 3) != 0 {
		macro_buf = qtext.Truncate(myskin, MAX_MACRO_VALUE)
	} else {
		if qtext.CompareFold(myskin, "tf_demo") == 0 {
			macro_buf = qtext.Truncate("demoman", MAX_MACRO_VALUE)
		} else if qtext.CompareFold(myskin, "tf_eng") == 0 {
			macro_buf = qtext.Truncate("engineer", MAX_MACRO_VALUE)
		} else if qtext.CompareFold(myskin, "tf_snipe") == 0 {
			macro_buf = qtext.Truncate("sniper", MAX_MACRO_VALUE)
		} else if qtext.CompareFold(myskin, "tf_sold") == 0 {
			macro_buf = qtext.Truncate("soldier", MAX_MACRO_VALUE)
		} else {
			macro_buf = qtext.Truncate(myskin[3:], MAX_MACRO_VALUE)
		}
	}
	return macro_buf
}

func Macro_TF_Skin() string {
	return Skin_To_TFSkin(protocol.Info_ValueForKey(cl.players[cl.playernum].userinfo, "skin"))
}

func Macro_LastDrop() string {
	if vars.lastdrop_time != 0 {
		return vars.lastdroploc
	} else {
		return tp_name_someplace.String()
	}
}

func Macro_LastTrigger_Match() string {
	return vars.lasttrigger_match
}

func Macro_LastDropTime() string {
	if vars.lastdrop_time != 0 {
		macro_buf = qtext.Snprintf(32, "%d", int(cls.realtime-vars.lastdrop_time))
	} else {
		macro_buf = qtext.Snprintf(32, "%d", -1)
	}
	return macro_buf
}

func Macro_Need() string {
	var i, weapon int
	var needammo string
	var haveammo bool

	macro_buf = ""

	// check armor
	if (cl.stats[protocol.STAT_ITEMS]&protocol.IT_ARMOR1 != 0 && float32(cl.stats[protocol.STAT_ARMOR]) < tp_need_ga.Float()) ||
		(cl.stats[protocol.STAT_ITEMS]&protocol.IT_ARMOR2 != 0 && float32(cl.stats[protocol.STAT_ARMOR]) < tp_need_ya.Float()) ||
		(cl.stats[protocol.STAT_ITEMS]&protocol.IT_ARMOR3 != 0 && float32(cl.stats[protocol.STAT_ARMOR]) < tp_need_ra.Float()) ||
		(cl.stats[protocol.STAT_ITEMS]&(protocol.IT_ARMOR1|protocol.IT_ARMOR2|protocol.IT_ARMOR3) == 0 &&
			(tp_need_ga.Float() != 0 || tp_need_ya.Float() != 0 || tp_need_ra.Float() != 0)) {
		macro_buf = qtext.Truncate(tp_name_armor.String(), MAX_MACRO_VALUE)
	}

	// check health
	if tp_need_health.Float() != 0 && float32(cl.stats[protocol.STAT_HEALTH]) < tp_need_health.Float() {
		macroAppend(tp_name_health.String())
	}

	if cl.teamfortress {
		if float32(cl.stats[protocol.STAT_ROCKETS]) < tp_need_rockets.Float() {
			macroAppend(tp_name_rockets.String())
		}
		if float32(cl.stats[protocol.STAT_SHELLS]) < tp_need_shells.Float() {
			macroAppend(tp_name_shells.String())
		}
		if float32(cl.stats[protocol.STAT_NAILS]) < tp_need_nails.Float() {
			macroAppend(tp_name_nails.String())
		}
		if float32(cl.stats[protocol.STAT_CELLS]) < tp_need_cells.Float() {
			macroAppend(tp_name_cells.String())
		}
		goto done
	}
	// check weapon
	weapon = 0
	for i = len(tp_need_weapon.String()) - 1; i >= 0; i-- {
		switch tp_need_weapon.String()[i] {
		case '2':
			if cl.stats[protocol.STAT_ITEMS]&protocol.IT_SHOTGUN != 0 {
				weapon = 2
			}
		case '3':
			if cl.stats[protocol.STAT_ITEMS]&protocol.IT_SUPER_SHOTGUN != 0 {
				weapon = 3
			}
		case '4':
			if cl.stats[protocol.STAT_ITEMS]&protocol.IT_NAILGUN != 0 {
				weapon = 4
			}
		case '5':
			if cl.stats[protocol.STAT_ITEMS]&protocol.IT_SUPER_NAILGUN != 0 {
				weapon = 5
			}
		case '6':
			if cl.stats[protocol.STAT_ITEMS]&protocol.IT_GRENADE_LAUNCHER != 0 {
				weapon = 6
			}
		case '7':
			if cl.stats[protocol.STAT_ITEMS]&protocol.IT_ROCKET_LAUNCHER != 0 {
				weapon = 7
			}
		case '8':
			if cl.stats[protocol.STAT_ITEMS]&protocol.IT_LIGHTNING != 0 {
				weapon = 8
			}
		}
		if weapon != 0 {
			break
		}
	}

	if weapon == 0 {
		macroAppend(tp_name_weapon.String())
	} else {
		if tp_need_rl.Float() != 0 && cl.stats[protocol.STAT_ITEMS]&protocol.IT_ROCKET_LAUNCHER == 0 {
			macroAppend(tp_name_rl.String())
		}

		switch weapon {
		case 2, 3:
			if float32(cl.stats[protocol.STAT_SHELLS]) < tp_need_shells.Float() {
				needammo = tp_name_shells.String()
				haveammo = true
			}
		case 4, 5:
			if float32(cl.stats[protocol.STAT_NAILS]) < tp_need_nails.Float() {
				needammo = tp_name_nails.String()
				haveammo = true
			}
		case 6, 7:
			if float32(cl.stats[protocol.STAT_ROCKETS]) < tp_need_rockets.Float() {
				needammo = tp_name_rockets.String()
				haveammo = true
			}
		case 8:
			if float32(cl.stats[protocol.STAT_CELLS]) < tp_need_cells.Float() {
				needammo = tp_name_cells.String()
				haveammo = true
			}
		}

		if haveammo {
			macroAppend(needammo)
		}
	}

done:
	if macro_buf == "" {
		macro_buf = qtext.Truncate(tp_name_nothing.String(), MAX_MACRO_VALUE)
	}

	return macro_buf
}

func Macro_Point_LED() string {
	TP_FindPoint()

	if vars.pointtype == POINT_TYPE_ENEMY {
		return tp_name_status_red.String()
	} else if vars.pointtype == POINT_TYPE_TEAMMATE {
		return tp_name_status_green.String()
	} else if vars.pointtype == POINT_TYPE_POWERUP {
		return tp_name_status_yellow.String()
	} else { // POINT_TYPE_ITEM
		return tp_name_status_blue.String()
	}
}

func Macro_MyStatus_LED() string {
	var count int
	var save_need_rl float32
	var s string
	var save_separator string
	const separator = "/"

	save_need_rl = tp_need_rl.Float()
	save_separator = tp_name_separator.String()
	tp_need_rl.SetFloatRaw(0)
	tp_name_separator.SetStringRaw(separator)
	s = Macro_Need()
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
		macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%s", tp_name_status_green.String())
	} else if count <= 1 {
		macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%s", tp_name_status_yellow.String())
	} else {
		macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%s", tp_name_status_red.String())
	}

	return macro_buf
}

func Macro_EnemyStatus_LED() string {
	CountNearbyPlayers(false)
	if vars.numenemies == 0 {
		macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "\xffl%s\xff", tp_name_status_green.String())
	} else if vars.numenemies <= vars.numfriendlies {
		macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "\xffl%s\xff", tp_name_status_yellow.String())
	} else {
		macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "\xffl%s\xff", tp_name_status_red.String())
	}

	suppress = true
	return macro_buf
}

const (
	TP_PENT = 1
	TP_QUAD = 2
	TP_RING = 4
)

func Macro_LastSeenPowerup() string {
	if vars.enemy_powerups_time == 0 || cls.realtime-vars.enemy_powerups_time > 5 {
		macro_buf = qtext.Truncate(tp_name_quad.String(), MAX_MACRO_VALUE)
	} else {
		macro_buf = ""
		if vars.enemy_powerups&TP_QUAD != 0 {
			macro_buf = qtext.Append(macro_buf, tp_name_quad.String(), MAX_MACRO_VALUE)
		}
		if vars.enemy_powerups&TP_PENT != 0 {
			macroAppend(tp_name_pent.String())
		}
		if vars.enemy_powerups&TP_RING != 0 {
			macroAppend(tp_name_ring.String())
		}
	}
	return macro_buf
}

// C trims the "\x7f!<player>\n" marker in place; the result goes back through buf
func TP_SuppressMessage(buf *string) bool {
	var len_ int

	if len_ = len(*buf); len_ < 4 {
		return false
	}

	s := (*buf)[len_-4:]

	if s[0] == 0x7F && s[1] == '!' && s[3] == '\n' {
		*buf = (*buf)[:len_-4] + "\n"
		return !cls.demoplayback && cl.spectator == 0 && int(s[2])-'A' == cl.playernum
	}

	return false
}

// strips the quotes and the hidden-text markers from buf and prints the
// visible part locally
func TP_PrintHiddenMessage(buf *string) {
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
		c := b[i]
		if c == 0xff {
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
				dest = append(dest, c)
			}
			out = append(out, c)
		}
	}
	*buf = string(out)

	if cls.demoplayback {
		return
	}

	name = protocol.Info_ValueForKey(cl.players[cl.playernum].userinfo, "name")
	if len(name) >= 32 {
		name = name[:31]
	}

	var msg string
	if team {
		msg = qtext.Snprintf(4096, "(%s): %s\n", name, TP_ParseFunChars(string(dest), true))
	} else {
		msg = qtext.Snprintf(4096, "%s: %s\n", name, TP_ParseFunChars(string(dest), true))
	}

	flags = TP_CategorizeMessage(msg, &offset)

	if flags == 2 {
		tail, ok := TP_FilterMessage(msg[offset:])
		msg = msg[:offset] + tail
		if !ok {
			return
		}
	}

	if cl_chatsound.Float() != 0 {
		S_LocalSound("misc/talk.wav")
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

var countnearby_lastframecount = -1

func CountNearbyPlayers(dead bool) {
	var i int
	var state *player_state_t
	var info *player_info_t

	if cls.framecount == countnearby_lastframecount {
		return
	}
	countnearby_lastframecount = cls.framecount

	vars.numenemies = 0
	vars.numfriendlies = 0

	if cl.spectator == 0 && !dead {
		vars.numfriendlies++
	}

	if cl.oldparsecount == 0 || cl.parsecount == 0 || cls.state < ca_active {
		return
	}

	for i = 0; i < protocol.MAX_CLIENTS; i++ {
		state = &cl.frames[cl.oldparsecount&protocol.UPDATE_MASK].playerstate[i]
		info = &cl.players[i]
		if i != cl.playernum && state.messagenum == cl.oldparsecount && info.spectator == 0 && !ISDEAD(state.frame) {
			if cl.teamplay != 0 && info.team == TP_PlayerTeam() {
				vars.numfriendlies++
			} else {
				vars.numenemies++
			}
		}
	}
}

func Macro_CountNearbyEnemyPlayers() string {
	CountNearbyPlayers(false)
	macro_buf = fmt.Sprintf("\xffz%d\xff", vars.numenemies)
	suppress = true
	return macro_buf
}

func Macro_Count_Last_NearbyEnemyPlayers() string {
	if vars.deathtrigger_time != 0 && cls.realtime-vars.deathtrigger_time <= 5 {
		macro_buf = fmt.Sprintf("\xffz%d\xff", vars.last_numenemies)
	} else {
		CountNearbyPlayers(false)
		macro_buf = fmt.Sprintf("\xffz%d\xff", vars.numenemies)
	}
	suppress = true
	return macro_buf
}

func Macro_CountNearbyFriendlyPlayers() string {
	CountNearbyPlayers(false)
	macro_buf = fmt.Sprintf("\xffz%d\xff", vars.numfriendlies)
	suppress = true
	return macro_buf
}

func Macro_Count_Last_NearbyFriendlyPlayers() string {
	if vars.deathtrigger_time != 0 && cls.realtime-vars.deathtrigger_time <= 5 {
		macro_buf = fmt.Sprintf("\xffz%d\xff", vars.last_numfriendlies)
	} else {
		CountNearbyPlayers(false)
		macro_buf = fmt.Sprintf("\xffz%d\xff", vars.numfriendlies)
	}
	suppress = true
	return macro_buf
}

// Note: longer macro names like "armortype" must be defined
// _before_ the shorter ones like "armor" to be parsed properly
func TP_AddMacros() {
	teamplay := true /* Yeah, I should fix this up some day */

	cmd.AddMacro("qt", Macro_Quote_f)
	cmd.AddMacro("latency", Macro_Latency)
	cmd.AddMacro("time", Macro_Time)
	cmd.AddMacro("date", Macro_Date)

	cmd.AddMacroFlags("health", Macro_Health, teamplay)
	cmd.AddMacroFlags("armortype", Macro_ArmorType, teamplay)
	cmd.AddMacroFlags("armor", Macro_Armor, teamplay)

	cmd.AddMacroFlags("shells", Macro_Shells, teamplay)
	cmd.AddMacroFlags("nails", Macro_Nails, teamplay)
	cmd.AddMacroFlags("rockets", Macro_Rockets, teamplay)
	cmd.AddMacroFlags("cells", Macro_Cells, teamplay)

	cmd.AddMacro("weaponnum", Macro_WeaponNum)
	cmd.AddMacroFlags("weapons", Macro_Weapons, teamplay)
	cmd.AddMacro("weapon", Macro_Weapon)

	cmd.AddMacroFlags("ammo", Macro_Ammo, teamplay)

	cmd.AddMacroFlags("bestweapon", Macro_BestWeapon, teamplay)
	cmd.AddMacroFlags("bestammo", Macro_BestAmmo, teamplay)

	cmd.AddMacroFlags("powerups", Macro_Powerups, teamplay)

	cmd.AddMacroFlags("location", Macro_Location, teamplay)
	cmd.AddMacroFlags("deathloc", Macro_LastDeath, teamplay)

	cmd.AddMacroFlags("tookatloc", Macro_TookAtLoc, teamplay)
	cmd.AddMacroFlags("tookloc", Macro_TookLoc, teamplay)
	cmd.AddMacroFlags("took", Macro_Took, teamplay)

	cmd.AddMacroFlags("pointatloc", Macro_PointNameAtLocation, teamplay)
	cmd.AddMacroFlags("pointloc", Macro_PointLocation, teamplay)
	cmd.AddMacroFlags("point", Macro_PointName, teamplay)

	cmd.AddMacroFlags("need", Macro_Need, teamplay)

	cmd.AddMacroFlags("droploc", Macro_LastDrop, teamplay)
	cmd.AddMacroFlags("droptime", Macro_LastDropTime, teamplay)

	cmd.AddMacro("tf_skin", Macro_TF_Skin)

	cmd.AddMacro("triggermatch", Macro_LastTrigger_Match)

	cmd.AddMacroFlags("ledpoint", Macro_Point_LED, teamplay)
	cmd.AddMacroFlags("ledstatus", Macro_MyStatus_LED, teamplay)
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
func TP_ParseMacroString(s string) string {
	var buf []byte
	var macro_string string
	var mbuf string

	if cl_parseSay.Float() == 0 {
		return s
	}

	suppress = false

	p := 0
	for p < len(s) && len(buf) < MAX_MACRO_STRING-1 {
		// check %[P], etc
		if s[p] == '%' && qtext.At(s, p+1) == '[' && qtext.At(s, p+2) != 0 && qtext.At(s, p+3) == ']' {
			switch s[p+2] {
			case 'a':
				macro_string = Macro_ArmorType()
				if macro_string == tp_name_none.String() {
					macro_string = "a"
				}
				if cl.stats[protocol.STAT_ARMOR] < 30 {
					mbuf = qtext.Snprintf(MAX_MACRO_VALUE, "\x10%s:%d\x11", macro_string, cl.stats[protocol.STAT_ARMOR])
				} else {
					mbuf = qtext.Snprintf(MAX_MACRO_VALUE, "%s:%d", macro_string, cl.stats[protocol.STAT_ARMOR])
				}
				macro_string = mbuf

			case 'h':
				if cl.stats[protocol.STAT_HEALTH] >= 50 {
					macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%d", cl.stats[protocol.STAT_HEALTH])
				} else {
					macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "\x10%d\x11", cl.stats[protocol.STAT_HEALTH])
				}
				macro_string = macro_buf

			case 'p', 'P':
				macro_string = Macro_Powerups()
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
				macro_string = Macro_Armor()
			case 'A':
				macro_string = Macro_ArmorType()
			case 'b':
				macro_string = Macro_BestWeaponAndAmmo()
			case 'c':
				macro_string = Macro_Cells()
			case 'd':
				macro_string = Macro_LastDeath()
			case 'h':
				macro_string = Macro_Health()
			case 'i':
				macro_string = Macro_TookAtLoc()
			case 'j':
				macro_string = Macro_LastPointAtLoc()
			case 'k':
				macro_string = Macro_LastTookOrPointed()
			case 'l':
				macro_string = Macro_Location()
			case 'L':
				macro_string = Macro_Last_Location()
			case 'm':
				macro_string = Macro_LastTookOrPointed()

			case 'o':
				macro_string = Macro_CountNearbyFriendlyPlayers()
			case 'e':
				macro_string = Macro_CountNearbyEnemyPlayers()
			case 'O':
				macro_string = Macro_Count_Last_NearbyFriendlyPlayers()
			case 'E':
				macro_string = Macro_Count_Last_NearbyEnemyPlayers()

			case 'P', 'p':
				macro_string = Macro_Powerups()
			case 'q':
				macro_string = Macro_LastSeenPowerup()
			case 'r':
				macro_string = Macro_LastReportedLoc()
			case 's':
				macro_string = Macro_EnemyStatus_LED()
			case 'S':
				macro_string = Macro_TF_Skin()
			case 't':
				macro_string = Macro_PointNameAtLocation()
			case 'u':
				macro_string = Macro_Need()
			case 'w':
				macro_string = Macro_WeaponAndAmmo()
			case 'x':
				macro_string = Macro_PointName()
			case 'X':
				macro_string = Macro_Took()
			case 'y':
				macro_string = Macro_PointLocation()
			case 'Y':
				macro_string = Macro_TookLoc()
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

	if suppress {
		quotes := false

		str := string(buf)
		TP_PrintHiddenMessage(&str)
		if len(str) > 0 && str[len(str)-1] == '"' {
			str = str[:len(str)-1]
			quotes = true
		}
		str += string([]byte{0x7f, '!', byte('A' + cl.playernum)})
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

var ourlastplayernum = -1

func TP_CalculateSkinForPlayer(slot uint) {
	var ourplayernum int
	var isteam bool
	var skin string
	var state *player_state_t
	var effects uint

	skin = protocol.Info_ValueForKey(cl.players[slot].userinfo, "skin")

	if cl.spectator != 0 {
		ourplayernum = Cam_TrackNum()
	} else {
		ourplayernum = cl.playernum
	}

	if !cl.teamfortress && cl.fpd&FPD_NO_FORCE_SKIN == 0 {
		if ourplayernum == -1 {
			ourplayernum = ourlastplayernum
		} else {
			ourlastplayernum = ourplayernum
		}

		if ourplayernum == -1 {
			isteam = false
		} else {
			isteam = cl.teamplay != 0 && cl.players[ourplayernum].team == cl.players[slot].team
		}

		if isteam && cl_teamskin.String() != "" {
			skin = cl_teamskin.String()
		} else if !isteam && cl_enemyskin.String() != "" {
			skin = cl_enemyskin.String()
		}

		state = &cl.frames[cl.parsecount&protocol.UPDATE_MASK].playerstate[slot]
		if state.messagenum == cl.parsecount {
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

	cl.players[slot].skin = qtext.Truncate(skin, 64)
}

func TP_CalculateColoursForPlayer(slot uint) {
	var ourplayernum int
	var isteam bool

	if cl.spectator != 0 {
		ourplayernum = Cam_TrackNum()
	} else {
		ourplayernum = cl.playernum
	}

	if ourplayernum == -1 {
		ourplayernum = ourlastplayernum
	} else {
		ourlastplayernum = ourplayernum
	}

	if ourplayernum == -1 {
		isteam = false
	} else {
		isteam = cl.teamplay != 0 && cl.players[ourplayernum].team == cl.players[slot].team
	}

	if isteam {
		if cl_teamtopcolor != -1 {
			cl.players[slot].topcolor = byte(cl_teamtopcolor)
			cl.players[slot].bottomcolor = byte(cl_teambottomcolor)
		} else {
			cl.players[slot].topcolor = cl.players[slot].real_topcolor
			cl.players[slot].bottomcolor = cl.players[slot].real_bottomcolor
		}
	} else {
		if cl_enemytopcolor != -1 {
			cl.players[slot].topcolor = byte(cl_enemytopcolor)
			cl.players[slot].bottomcolor = byte(cl_enemybottomcolor)
		} else {
			cl.players[slot].topcolor = cl.players[slot].real_topcolor
			cl.players[slot].bottomcolor = cl.players[slot].real_bottomcolor
		}
	}
}

func TP_RecalculateSkins() {
	var i uint

	for i = 0; i < protocol.MAX_CLIENTS; i++ {
		if cl.players[i].name != "" && cl.players[i].spectator == 0 {
			TP_CalculateSkinForPlayer(i)
		}
	}
}

func TP_RecalculateColours() {
	var i uint

	for i = 0; i < protocol.MAX_CLIENTS; i++ {
		if cl.players[i].name != "" && cl.players[i].spectator == 0 {
			TP_CalculateColoursForPlayer(i)
		}
	}
}

func OnChangeSkinForcing(v *cvar.Var) {
	TP_RecalculateSkins()
}

func TP_Frame() {
	var num int

	if cl.spectator != 0 {
		num = Cam_TrackNum()
		if num != -1 && num != ourlastplayernum {
			TP_RecalculateSkins()
			TP_RecalculateColours()
		}
	}
}

var cl_teamtopcolor = -1
var cl_teambottomcolor int
var cl_enemytopcolor = -1
var cl_enemybottomcolor int

func TP_ColorForcing(topcolor, bottomcolor *int) {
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

		TP_RecalculateColours()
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

	TP_RecalculateColours()
}

func TP_TeamColor_f() {
	TP_ColorForcing(&cl_teamtopcolor, &cl_teambottomcolor)
}

func TP_EnemyColor_f() {
	TP_ColorForcing(&cl_enemytopcolor, &cl_enemybottomcolor)
}

/********************************* .LOC FILES *********************************/

type locdata_t struct {
	coord qmath.Vec3
	name  string
	next  *locdata_t
}

var locdata *locdata_t

func TP_ClearLocs() {
	locdata = nil
}

func TP_AddLocNode(coord qmath.Vec3, name string) {
	var newnode, node *locdata_t

	newnode = &locdata_t{}
	newnode.name = name
	newnode.next = nil
	newnode.coord = coord

	if locdata == nil {
		locdata = newnode
		return
	}

	for node = locdata; node.next != nil; node = node.next {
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

func TP_LoadLocFile(path string, quiet bool) bool {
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

	TP_ClearLocs()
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

				c := buf[p]
				p++
				switch c {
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
					n = n*10 + int(c-'0')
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
			switch c := at2(buf, p); c {
			case '\r':
				p++
			case '\n', 0:
				TP_AddLocNode(coord, string(location))
				loc_numentries++
				if c == '\n' {
					p++
				}

				break name
			default:
				if len(location) < MAX_LOC_NAME-1 {
					location = append(location, c)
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
		TP_ClearLocs()
		if !quiet {
			console.Printf("Locfile \"%s\" was empty\n", qtext.FileName(locname))
		}
	}

	return true
}

func TP_LoadLocFile_f() {
	if qtext.Argc() != 2 {
		console.Printf("loadloc <filename> : load a loc file\n")
		return
	}
	TP_LoadLocFile(qtext.Argv(1), false)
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

var tp_locationname_recursive bool

func TP_LocationName(location qmath.Vec3) string {
	var in string
	var ii int
	var out []byte
	var value string
	var i int
	var dist, mindist float32
	var vec qmath.Vec3
	var node, best *locdata_t
	var v *cvar.Var

	if locdata == nil || cls.state != ca_active {
		return tp_name_someplace.String()
	}

	if tp_locationname_recursive {
		return ""
	}

	best = nil
	mindist = 0

	for node = locdata; node != nil; node = node.next {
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

	tp_locationname_recursive = true
	buf := cmd.Expand(string(out), 1024)
	tp_locationname_recursive = false

	return buf
}
