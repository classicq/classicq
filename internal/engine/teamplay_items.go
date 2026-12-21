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

// teamplay.c, second half: message triggers, match info, message
// categorising, item flags and tracking, pointing, stat and sound triggers,
// message filters, init.

import (
	"fmt"
	"io"
	"strings"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
)

const (
	FPD_NO_FORCE_SKIN  = 256
	FPD_NO_FORCE_COLOR = 512
	FPD_LIMIT_PITCH    = 1 << 14
	FPD_LIMIT_YAW      = 1 << 15
)

/****************************** MESSAGE TRIGGERS ******************************/

type msg_trigger_t struct {
	name   string // 32
	string string // 64
	level  int
	next   *msg_trigger_t
}

func (c *Client) TP_ResetAllTriggers() {
	c.msg_triggers = nil
}

func (c *Client) TP_DumpTriggers(f io.Writer) {
	var t *msg_trigger_t

	for t = c.msg_triggers; t != nil; t = t.next {
		if t.level == protocol.PrintHigh {
			fmt.Fprintf(f, "msg_trigger  %s \"%s\"\n", t.name, t.string)
		} else {
			level := byte('0' + t.level)
			if t.level == 4 {
				level = 't'
			}
			fmt.Fprintf(f, "msg_trigger  %s \"%s\" -l %c\n", t.name, t.string, level)
		}
	}
}

func (c *Client) TP_FindTrigger(name string) *msg_trigger_t {
	var t *msg_trigger_t

	for t = c.msg_triggers; t != nil; t = t.next {
		if t.name == name {
			return t
		}
	}

	return nil
}

func (c *Client) TP_MsgTrigger_f() {
	var argc int
	var name string
	var trig *msg_trigger_t

	argc = qtext.Argc()

	if argc > 5 {
		console.Printf("msg_trigger <trigger name> \"string\" [-l <level>]\n")
		return
	}

	if argc == 1 {
		if c.msg_triggers == nil {
			console.Printf("no triggers defined\n")
		} else {
			for trig = c.msg_triggers; trig != nil; trig = trig.next {
				console.Printf("%s : \"%s\"\n", trig.name, trig.string)
			}
		}
		return
	}

	name = qtext.Argv(1)
	if len(name) > 31 {
		console.Printf("trigger name too long\n")
		return
	}

	if argc == 2 {
		trig = c.TP_FindTrigger(name)
		if trig != nil {
			console.Printf("%s: \"%s\"\n", trig.name, trig.string)
		} else {
			console.Printf("trigger \"%s\" not found\n", name)
		}
		return
	}

	if argc >= 3 {
		if len(qtext.Argv(2)) > 63 {
			console.Printf("trigger string too long\n")
			return
		}

		if trig = c.TP_FindTrigger(name); trig == nil {
			// allocate new trigger
			trig = &msg_trigger_t{}
			trig.next = c.msg_triggers
			c.msg_triggers = trig
			trig.name = name
			trig.level = protocol.PrintHigh
		}

		trig.string = qtext.Truncate(qtext.Argv(2), 64)
		if argc == 5 && qtext.CompareFold(qtext.Argv(3), "-l") == 0 {
			if qtext.Argv(4) == "t" {
				trig.level = 4
			} else {
				trig.level = qtext.ParseInt(qtext.Argv(4))
				if uint(trig.level) > protocol.PrintChat {
					trig.level = protocol.PrintHigh
				}
			}
		}
	}
}

// the source has U+FFFD where the original high-bit Quake characters were
func TP_IsFlagMessage(message string) bool {
	if strings.Contains(message, " has your key!") ||
		strings.Contains(message, " has taken your Key") ||
		strings.Contains(message, " has your flag") ||
		strings.Contains(message, " took your flag!") ||
		strings.Contains(message, " ���� ���� flag!") ||
		strings.Contains(message, " ��� ���� ����") || strings.Contains(message, " ��� ����� ����") ||
		strings.Contains(message, " took the blue flag") || strings.Contains(message, " took the red flag") ||
		strings.Contains(message, " Has the Red Flag") || strings.Contains(message, " Has the Blue Flag") {
		return true
	}

	return false
}

func (c *Client) TP_SearchForMsgTriggers(s string, level int) {
	var t *msg_trigger_t

	if c.cls.demoplayback {
		return
	}
	if tp_msgtriggers.Float() == 0 || !c.Ruleset_AllowMsgTriggers() {
		return
	}

	for t = c.msg_triggers; t != nil; t = t.next {
		if (t.level == level || (t.level == 3 && level == 4)) && t.string != "" && strings.Contains(s, t.string) {
			if level == protocol.PrintChat && (strings.Contains(s, "f_version") || strings.Contains(s, "f_system") ||
				strings.Contains(s, "f_server") || strings.Contains(s, "f_speed") || strings.Contains(s, "f_modified")) {
				continue // don't let llamas fake proxy replies
			}

			if c.cl.teamfortress && level == protocol.PrintHigh && TP_IsFlagMessage(s) {
				continue
			}

			if str, ok := cmd.AliasValue(t.name); ok {
				c.vars.lasttrigger_match = qtext.Truncate(s, 256)
				cmd.SafeBuffer.AddText(str)
			} else {
				console.Printf("trigger \"%s\" has no matching alias\n", t.name)
			}
		}
	}
}

/************************* BASIC MATCH INFO FUNCTIONS *************************/

func (c *Client) TP_PlayerName() string {
	return protocol.InfoValue(c.cl.players[c.cl.playernum].userinfo, "name")
}

func (c *Client) TP_PlayerTeam() string {
	return c.cl.players[c.cl.playernum].team
}

func (c *Client) TP_CountPlayers() int {
	var i int
	count := 0

	for i = 0; i < protocol.MaxClients; i++ {
		if c.cl.players[i].name != "" && c.cl.players[i].spectator == 0 {
			count++
		}
	}
	return count
}

func TP_MapName() string {
	return mapname.String()
}

func (c *Client) TP_GetMapGroupName(mapname string, system *bool) string {
	return c.MT_GetMapGroupName(mapname, system)
}

/****************************** PUBLIC FUNCTIONS ******************************/

func (c *Client) TP_NewMap() {
	var groupname, mapname_ string
	var system bool

	c.vars = tvars_t{}
	c.TP_FindModelNumbers()

	mapname_ = TP_MapName()
	if mapname_ != c.tp_last_map { // map name has changed
		c.TP_ClearLocs() // clear loc file
		if tp_loadlocs.Float() != 0 && c.cl.deathmatch != 0 && !c.cls.demoplayback {
			if !c.TP_LoadLocFile(fmt.Sprintf("%s.loc", mapname_), true) {
				if groupname = c.TP_GetMapGroupName(mapname_, &system); groupname != "" && !system {
					c.TP_LoadLocFile(fmt.Sprintf("%s.loc", groupname), true)
				}
			}
			c.tp_last_map = qtext.Truncate(mapname_, qtext.MaxQPath)
		} else {
			c.tp_last_map = ""
		}
	}
	c.TP_ExecTrigger("f_newmap")
	c.Ignore_ResetFloodList()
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
func (c *Client) TP_CategorizeMessage(s string, offset *int) int {
	var i, msglen, len_, flags, tracknum int
	var player *player_info_t
	var name, team string

	tracknum = -1
	if c.cl.spectator != 0 {
		tracknum = c.Cam_TrackNum()
	}
	if c.cl.spectator != 0 && tracknum != -1 {
		team = c.cl.players[tracknum].team
	} else if c.cl.spectator == 0 {
		team = c.cl.players[c.cl.playernum].team
	} else {
		team = ""
	}

	flags = 0
	*offset = 0
	if msglen = len(s); msglen == 0 {
		return 0
	}

	for i = 0; i < protocol.MaxClients; i++ {
		player = &c.cl.players[i]
		if player.name == "" {
			continue
		}
		name = protocol.InfoValue(player.userinfo, "name")
		len_ = qtext.Bound(0, len(name), 31)
		// check messagemode1
		if len_+2 <= msglen && s[len_] == ':' && s[len_+1] == ' ' && name[:len_] == s[:len_] {
			if player.spectator != 0 {
				flags |= 4
			} else {
				flags |= 1
			}
			*offset = len_ + 2
		} else if s[0] == '(' && len_+4 <= msglen && s[len_+1:len_+4] == "): " && name[:len_] == s[1:1+len_] &&
			(c.cl.spectator == 0 || tracknum != -1) { // check messagemode2
			// no team messages in teamplay 0, except for our own
			if i == c.cl.playernum || (c.cl.teamplay != 0 && team == player.team) {
				flags |= 2
			}
			*offset = len_ + 4
		} else if c.cl.spectator != 0 && strings.HasPrefix(s, "[SPEC] ") && player.spectator != 0 &&
			len_+9 <= msglen && s[len_+7] == ':' && s[len_+8] == ' ' && name[:len_] == s[7:7+len_] { // check spec mm2
			flags |= 8
			*offset = len_ + 9
		}
	}
	return flags
}

/****************************** POINTING & TOOK ******************************/

// symbolic names used in tp_took, tp_pickup, tp_point commands
var pknames = []string{"quad", "pent", "ring", "suit", "ra", "ya", "ga",
	"mh", "health", "lg", "rl", "gl", "sng", "ng", "ssg", "pack",
	"cells", "rockets", "nails", "shells", "flag",
	"teammate", "enemy", "eyes", "sentry", "disp", "runes"}

const (
	it_quad     = 1 << 0
	it_pent     = 1 << 1
	it_ring     = 1 << 2
	it_suit     = 1 << 3
	it_ra       = 1 << 4
	it_ya       = 1 << 5
	it_ga       = 1 << 6
	it_mh       = 1 << 7
	it_health   = 1 << 8
	it_lg       = 1 << 9
	it_rl       = 1 << 10
	it_gl       = 1 << 11
	it_sng      = 1 << 12
	it_ng       = 1 << 13
	it_ssg      = 1 << 14
	it_pack     = 1 << 15
	it_cells    = 1 << 16
	it_rockets  = 1 << 17
	it_nails    = 1 << 18
	it_shells   = 1 << 19
	it_flag     = 1 << 20
	it_teammate = 1 << 21
	it_enemy    = 1 << 22
	it_eyes     = 1 << 23
	it_sentry   = 1 << 24
	it_disp     = 1 << 25
	it_runes    = 1 << 26

	NUM_ITEMFLAGS = 27

	it_powerups = it_quad | it_pent | it_ring
	it_weapons  = it_lg | it_rl | it_gl | it_sng | it_ng | it_ssg
	it_armor    = it_ra | it_ya | it_ga
	it_ammo     = it_cells | it_rockets | it_nails | it_shells
	it_players  = it_teammate | it_enemy | it_eyes

	default_pkflags = it_powerups | it_suit | it_armor | it_weapons | it_mh |
		it_rockets | it_pack | it_flag

	default_tookflags = it_powerups | it_ra | it_ya | it_lg | it_rl | it_mh | it_flag

	default_pointflags = it_powerups | it_suit | it_armor | it_mh |
		it_lg | it_rl | it_gl | it_sng | it_rockets | it_pack | it_flag | it_players
)

func DumpFlagCommand(f io.Writer, name string, flags, default_flags int) {
	var i int
	all_flags := (1 << NUM_ITEMFLAGS) - 1

	fmt.Fprintf(f, "%s ", name)

	if flags == 0 {
		fmt.Fprintf(f, "none\n")
		return
	}
	if flags == all_flags {
		fmt.Fprintf(f, "all\n")
		return
	} else if flags == default_flags {
		fmt.Fprintf(f, "default\n")
		return
	}

	if flags&it_powerups == it_powerups {
		fmt.Fprintf(f, "powerups ")
		flags &^= it_powerups
	}
	if flags&it_weapons == it_weapons {
		fmt.Fprintf(f, "weapons ")
		flags &^= it_weapons
	}
	if flags&it_armor == it_armor {
		fmt.Fprintf(f, "armor ")
		flags &^= it_armor
	}
	if flags&it_ammo == it_ammo {
		fmt.Fprintf(f, "ammo ")
		flags &^= it_ammo
	}
	if flags&it_players == it_players {
		fmt.Fprintf(f, "players ")
		flags &^= it_players
	}
	for i = 0; i < NUM_ITEMFLAGS; i++ {
		if flags&(1<<i) != 0 {
			fmt.Fprintf(f, "%s ", pknames[i])
		}
	}
	fmt.Fprintf(f, "\n")
}

func (c *Client) DumpFlagCommands(f io.Writer) {
	DumpFlagCommand(f, "tp_pickup   ", c.pkflags, default_pkflags)
	DumpFlagCommand(f, "tp_took     ", c.tookflags, default_tookflags)
	DumpFlagCommand(f, "tp_point    ", c.pointflags, default_pointflags)
}

func (c *Client) FlagCommand(flags *int, defaultflags int) {
	var i, j, argc, flag int
	var p, str string
	removeflag := false

	argc = qtext.Argc()
	if argc == 1 {
		if *flags == 0 {
			str = "none"
		}
		for i = 0; i < NUM_ITEMFLAGS; i++ {
			if *flags&(1<<i) != 0 {
				if str != "" {
					str = qtext.Append(str, " ", 255)
				}
				str = qtext.Append(str, pknames[i], 255)
			}
		}
		console.Printf("%s\n", str)
		return
	}

	if argc == 2 && qtext.CompareFold(qtext.Argv(1), "none") == 0 {
		*flags = 0
		return
	}

	if qtext.At(qtext.Argv(1), 0) != '+' && qtext.At(qtext.Argv(1), 0) != '-' {
		*flags = 0
	}

	for i = 1; i < argc; i++ {
		p = qtext.Argv(i)
		if qtext.At(p, 0) == '+' {
			removeflag = false
			p = p[1:]
		} else if qtext.At(p, 0) == '-' {
			removeflag = true
			p = p[1:]
		}

		flag = 0
		for j = 0; j < NUM_ITEMFLAGS; j++ {
			if qtext.CompareFoldN(p, pknames[j], 3) == 0 {
				flag = 1 << j
				break
			}
		}

		if flag == 0 {
			if qtext.CompareFold(p, "armor") == 0 {
				flag = it_armor
			} else if qtext.CompareFold(p, "weapons") == 0 {
				flag = it_weapons
			} else if qtext.CompareFold(p, "powerups") == 0 {
				flag = it_powerups
			} else if qtext.CompareFold(p, "ammo") == 0 {
				flag = it_ammo
			} else if qtext.CompareFold(p, "players") == 0 {
				flag = it_players
			} else if qtext.CompareFold(p, "default") == 0 {
				flag = defaultflags
			} else if qtext.CompareFold(p, "all") == 0 {
				flag = (1 << NUM_ITEMFLAGS) - 1
			}
		}

		if flags != &c.pointflags {
			flag &^= it_sentry | it_disp | it_players
		}

		if removeflag {
			*flags &^= flag
		} else {
			*flags |= flag
		}
	}
}

func (c *Client) TP_Took_f() {
	c.FlagCommand(&c.tookflags, default_tookflags)
}

func (c *Client) TP_Pickup_f() {
	c.FlagCommand(&c.pkflags, default_pkflags)
}

func (c *Client) TP_Point_f() {
	c.FlagCommand(&c.pointflags, default_pointflags)
}

type item_t struct {
	itemflag  int
	cvar      *cvar.Var
	modelname string
	offset    qmath.Vec3 // offset of model graphics center
	radius    float32    // model graphics radius
	flags     int        // TODO: "NOPICKUP" (disp), "TEAMENEMY" (flag, disp)
}

var tp_items = []item_t{
	{it_quad, &tp_name_quad, "progs/quaddama.mdl", qmath.Vec3{0, 0, 24}, 25, 0},
	{it_pent, &tp_name_pent, "progs/invulner.mdl", qmath.Vec3{0, 0, 22}, 25, 0},
	{it_ring, &tp_name_ring, "progs/invisibl.mdl", qmath.Vec3{0, 0, 16}, 12, 0},
	{it_suit, &tp_name_suit, "progs/suit.mdl", qmath.Vec3{0, 0, 24}, 20, 0},
	{it_lg, &tp_name_lg, "progs/g_light.mdl", qmath.Vec3{0, 0, 30}, 20, 0},
	{it_rl, &tp_name_rl, "progs/g_rock2.mdl", qmath.Vec3{0, 0, 30}, 20, 0},
	{it_gl, &tp_name_gl, "progs/g_rock.mdl", qmath.Vec3{0, 0, 30}, 20, 0},
	{it_sng, &tp_name_sng, "progs/g_nail2.mdl", qmath.Vec3{0, 0, 30}, 20, 0},
	{it_ng, &tp_name_ng, "progs/g_nail.mdl", qmath.Vec3{0, 0, 30}, 20, 0},
	{it_ssg, &tp_name_ssg, "progs/g_shot.mdl", qmath.Vec3{0, 0, 30}, 20, 0},
	{it_cells, &tp_name_cells, "maps/b_batt0.bsp", qmath.Vec3{16, 16, 24}, 18, 0},
	{it_cells, &tp_name_cells, "maps/b_batt1.bsp", qmath.Vec3{16, 16, 24}, 18, 0},
	{it_rockets, &tp_name_rockets, "maps/b_rock0.bsp", qmath.Vec3{8, 8, 20}, 18, 0},
	{it_rockets, &tp_name_rockets, "maps/b_rock1.bsp", qmath.Vec3{16, 8, 20}, 18, 0},
	{it_nails, &tp_name_nails, "maps/b_nail0.bsp", qmath.Vec3{16, 16, 10}, 18, 0},
	{it_nails, &tp_name_nails, "maps/b_nail1.bsp", qmath.Vec3{16, 16, 10}, 18, 0},
	{it_shells, &tp_name_shells, "maps/b_shell0.bsp", qmath.Vec3{16, 16, 10}, 18, 0},
	{it_shells, &tp_name_shells, "maps/b_shell1.bsp", qmath.Vec3{16, 16, 10}, 18, 0},
	{it_health, &tp_name_health, "maps/b_bh10.bsp", qmath.Vec3{16, 16, 8}, 18, 0},
	{it_health, &tp_name_health, "maps/b_bh25.bsp", qmath.Vec3{16, 16, 8}, 18, 0},
	{it_mh, &tp_name_mh, "maps/b_bh100.bsp", qmath.Vec3{16, 16, 14}, 20, 0},
	{it_pack, &tp_name_backpack, "progs/backpack.mdl", qmath.Vec3{0, 0, 18}, 18, 0},
	{it_flag, &tp_name_flag, "progs/tf_flag.mdl", qmath.Vec3{0, 0, 14}, 25, 0},
	{it_flag, &tp_name_flag, "progs/tf_stan.mdl", qmath.Vec3{0, 0, 45}, 40, 0},
	{it_flag, &tp_name_flag, "progs/w_g_key.mdl", qmath.Vec3{0, 0, 20}, 18, 0},
	{it_flag, &tp_name_flag, "progs/w_s_key.mdl", qmath.Vec3{0, 0, 20}, 18, 0},
	{it_flag, &tp_name_flag, "progs/m_g_key.mdl", qmath.Vec3{0, 0, 20}, 18, 0},
	{it_flag, &tp_name_flag, "progs/m_s_key.mdl", qmath.Vec3{0, 0, 20}, 18, 0},
	{it_flag, &tp_name_flag, "progs/b_s_key.mdl", qmath.Vec3{0, 0, 20}, 18, 0},
	{it_flag, &tp_name_flag, "progs/b_g_key.mdl", qmath.Vec3{0, 0, 20}, 18, 0},
	{it_flag, &tp_name_flag, "progs/flag.mdl", qmath.Vec3{0, 0, 14}, 25, 0},
	{it_runes, &tp_name_rune1, "progs/end1.mdl", qmath.Vec3{0, 0, 20}, 18, 0},
	{it_runes, &tp_name_rune2, "progs/end2.mdl", qmath.Vec3{0, 0, 20}, 18, 0},
	{it_runes, &tp_name_rune3, "progs/end3.mdl", qmath.Vec3{0, 0, 20}, 18, 0},
	{it_runes, &tp_name_rune4, "progs/end4.mdl", qmath.Vec3{0, 0, 20}, 18, 0},
	{it_ra | it_ya | it_ga, nil, "progs/armor.mdl", qmath.Vec3{0, 0, 24}, 22, 0},
	{it_sentry, &tp_name_sentry, "progs/turrgun.mdl", qmath.Vec3{0, 0, 23}, 25, 0},
	{it_disp, &tp_name_disp, "progs/disp.mdl", qmath.Vec3{0, 0, 24}, 25, 0},
}

var NUMITEMS = len(tp_items)

func (c *Client) TP_FindModelNumbers() {
	var i, j int
	var s string

	for i = 0; i < protocol.MaxModels; i++ {
		c.model2item[i] = nil
		s = c.cl.model_name[i]
		if s == "" {
			continue
		}
		for j = 0; j < NUMITEMS; j++ {
			if s == tp_items[j].modelname {
				c.model2item[i] = &tp_items[j]
			}
		}
	}
}

// on success, result is non-zero
// on failure, result is zero
// for armors, returns skinnum+1 on success
func (c *Client) FindNearestItem(flags int, pitem **item_t) int {
	var frame *frame_t
	var pak *protocol.PacketEntities
	var ent, bestent *protocol.EntityState
	var i int
	var bestdist, dist float32
	var org, v qmath.Vec3
	var item *item_t

	org = c.cl.frames[c.cl.validsequence&protocol.UpdateMask].playerstate[c.cl.playernum].origin

	// look in previous frame
	frame = &c.cl.frames[c.cl.oldvalidsequence&protocol.UpdateMask]
	pak = &frame.packet_entities
	bestdist = 100 * 100
	*pitem = nil
	for i = 0; i < pak.Count; i++ {
		ent = &pak.Entities[i]
		item = c.model2item[ent.ModelIndex]
		if item == nil || item.itemflag&flags == 0 {
			continue
		}

		v = qmath.Sub(ent.Origin, org)
		v = qmath.Add(v, item.offset)
		dist = qmath.Dot(&v, &v)

		if dist <= bestdist {
			bestdist = dist
			bestent = ent
			*pitem = item
		}
	}

	if bestent != nil {
		c.vars.nearestitemloc = qtext.Truncate(c.TP_LocationName(bestent.Origin), MAX_LOC_NAME)
	} else {
		c.vars.nearestitemloc = ""
	}

	if bestent != nil && (*pitem).itemflag == it_armor {
		return bestent.SkinNum + 1 // 1 = green, 2 = yellow, 3 = red
	}

	if bestent != nil {
		return bestent.ModelIndex
	}
	return 0
}

func (c *Client) Macro_LastTookOrPointed() string {
	if c.vars.tooktime != 0 && c.vars.tooktime > c.vars.pointtime && c.cls.realtime-c.vars.tooktime < 5 {
		return c.Macro_TookAtLoc()
	} else if c.vars.pointtime != 0 && c.vars.tooktime <= c.vars.pointtime && c.cls.realtime-c.vars.pointtime < 5 {
		return c.Macro_LastPointAtLoc()
	}

	c.macro_buf = qtext.Snprintf(MAX_MACRO_VALUE, "%s %s %s", tp_name_nothing.String(), tp_name_at.String(), tp_name_someplace.String())

	return c.macro_buf
}

func (c *Client) CheckTrigger() bool {
	var i, count int
	var player *player_info_t
	var myteam string

	if c.cl.spectator != 0 {
		return false
	}

	if tp_forceTriggers.Float() != 0 {
		return true
	}

	if c.cl.teamplay == 0 {
		return false
	}

	count = 0
	myteam = c.cl.players[c.cl.playernum].team
	for i = 0; i < protocol.MaxClients; i++ {
		player = &c.cl.players[i]
		if player.name != "" && player.spectator == 0 && i != c.cl.playernum && player.team == myteam {
			count++
		}
	}

	return count != 0
}

func (c *Client) ExecTookTrigger(s string, flag int, org qmath.Vec3) {
	var pkflags_dmm, tookflags_dmm int

	pkflags_dmm = c.pkflags
	tookflags_dmm = c.tookflags

	if !c.cl.teamfortress && c.cl.deathmatch >= 1 && c.cl.deathmatch <= 4 {
		if c.cl.deathmatch == 4 {
			pkflags_dmm &^= it_ammo | it_weapons
			tookflags_dmm &^= it_ammo | it_weapons
		}
	}
	if (pkflags_dmm|tookflags_dmm)&flag == 0 {
		return
	}

	c.vars.tooktime = c.cls.realtime
	c.vars.tookname = qtext.Truncate(s, 32)
	c.vars.tookloc = qtext.Truncate(c.TP_LocationName(org), MAX_LOC_NAME)

	if tookflags_dmm&flag != 0 && c.CheckTrigger() {
		c.TP_ExecTrigger("f_took")
	}
}

// info - cl.players
func (c *Client) playerSlot(info *player_info_t) int {
	for i := range c.cl.players {
		if &c.cl.players[i] == info {
			return i
		}
	}
	return -1
}

func (c *Client) TP_ParsePlayerInfo(oldstate, state *player_state_t, info *player_info_t) {
	if state.effects&(EF_BLUE|EF_RED) != oldstate.effects&(EF_BLUE|EF_RED) {
		c.TP_CalculateSkinForPlayer(uint(c.playerSlot(info)))
	}

	if c.cl.spectator == 0 && c.cl.teamplay != 0 && info.team != c.TP_PlayerTeam() {
		eyes := state.modelindex != 0 && c.cl.model_precache[state.modelindex] != nil && c.cl.model_precache[state.modelindex].Hint == model.HintEyes

		if state.effects&(EF_BLUE|EF_RED) != 0 || eyes {
			c.vars.enemy_powerups = 0
			c.vars.enemy_powerups_time = c.cls.realtime

			if state.effects&EF_BLUE != 0 {
				c.vars.enemy_powerups |= TP_QUAD
			}
			if state.effects&EF_RED != 0 {
				c.vars.enemy_powerups |= TP_PENT
			}
			if eyes {
				c.vars.enemy_powerups |= TP_RING
			}
		}
	}
	if c.cl.spectator == 0 && !c.cl.teamfortress && c.playerSlot(info) == c.cl.playernum {
		if state.effects&(EF_FLAG1|EF_FLAG2) != 0 && oldstate.effects&(EF_FLAG1|EF_FLAG2) == 0 {
			c.ExecTookTrigger(tp_name_flag.String(), it_flag, c.cl.frames[c.cl.validsequence&protocol.UpdateMask].playerstate[c.cl.playernum].origin)
		} else if state.effects&(EF_FLAG1|EF_FLAG2) == 0 && oldstate.effects&(EF_FLAG1|EF_FLAG2) != 0 {
			c.vars.lastdrop_time = c.cls.realtime
			c.vars.lastdroploc = c.Macro_Location()
		}
	}
}

func (c *Client) TP_CheckPickupSound(s string, org qmath.Vec3) {
	var item *item_t

	if c.cl.spectator != 0 {
		return
	}

	switch {
	case s == "items/damage.wav":
		c.ExecTookTrigger(tp_name_quad.String(), it_quad, org)
		return
	case s == "items/protect.wav":
		c.ExecTookTrigger(tp_name_pent.String(), it_pent, org)
		return
	case s == "items/inv1.wav":
		c.ExecTookTrigger(tp_name_ring.String(), it_ring, org)
		return
	case s == "items/suit.wav":
		c.ExecTookTrigger(tp_name_suit.String(), it_suit, org)
		return
	case s == "items/health1.wav" || s == "items/r_item1.wav":
		c.ExecTookTrigger(tp_name_health.String(), it_health, org)
		return
	case s == "items/r_item2.wav":
		c.ExecTookTrigger(tp_name_mh.String(), it_mh, org)
		return
	}

	// more:
	if c.cl.validsequence == 0 || c.cl.oldvalidsequence == 0 {
		return
	}

	// weapons
	if s == "weapons/pkup.wav" {
		if c.FindNearestItem(it_weapons, &item) != 0 {
			c.ExecTookTrigger(item.cvar.String(), item.itemflag, org)
		} else if c.vars.stat_framecounts[protocol.StatItems] == c.cls.framecount {
			if c.vars.items&^c.vars.olditems&protocol.ItemLightning != 0 {
				c.ExecTookTrigger(tp_name_lg.String(), it_lg, c.cl.simorg)
			} else if c.vars.items&^c.vars.olditems&protocol.ItemRocketLauncher != 0 {
				c.ExecTookTrigger(tp_name_rl.String(), it_rl, c.cl.simorg)
			} else if c.vars.items&^c.vars.olditems&protocol.ItemGrenadeLauncher != 0 {
				c.ExecTookTrigger(tp_name_gl.String(), it_gl, c.cl.simorg)
			} else if c.vars.items&^c.vars.olditems&protocol.ItemSuperNailgun != 0 {
				c.ExecTookTrigger(tp_name_sng.String(), it_sng, c.cl.simorg)
			} else if c.vars.items&^c.vars.olditems&protocol.ItemNailgun != 0 {
				c.ExecTookTrigger(tp_name_ng.String(), it_ng, c.cl.simorg)
			} else if c.vars.items&^c.vars.olditems&protocol.ItemSuperShotgun != 0 {
				c.ExecTookTrigger(tp_name_ssg.String(), it_ssg, c.cl.simorg)
			}
		}
		return
	}

	// armor
	if s == "items/armor1.wav" {
		var armor_updated bool
		var armortype int

		armor_updated = (c.vars.stat_framecounts[protocol.StatArmor] == c.cls.framecount)
		armortype = c.FindNearestItem(it_armor, &item)
		if armortype == 1 || (armortype == 0 && armor_updated && c.cl.stats[protocol.StatArmor] == 100) {
			c.ExecTookTrigger(tp_name_ga.String(), it_ga, org)
		} else if armortype == 2 || (armortype == 0 && armor_updated && c.cl.stats[protocol.StatArmor] == 150) {
			c.ExecTookTrigger(tp_name_ya.String(), it_ya, org)
		} else if armortype == 3 || (armortype == 0 && armor_updated && c.cl.stats[protocol.StatArmor] == 200) {
			c.ExecTookTrigger(tp_name_ra.String(), it_ra, org)
		}
		return
	}

	// backpack, ammo or runes
	if s == "weapons/lock4.wav" {
		if c.FindNearestItem(it_ammo|it_pack|it_runes, &item) == 0 {
			return
		}
		c.ExecTookTrigger(item.cvar.String(), item.itemflag, org)
	}
}

type item_vis_t struct {
	vieworg qmath.Vec3
	forward qmath.Vec3
	right   qmath.Vec3
	up      qmath.Vec3
	entorg  qmath.Vec3
	radius  float32
	dir     qmath.Vec3
	dist    float32
}

func (c *Client) TP_IsItemVisible(visitem *item_vis_t) bool {
	var end, v qmath.Vec3

	if visitem.dist <= visitem.radius {
		return true
	}

	v = qmath.Neg(visitem.dir)
	v.NormalizeFast()
	end = qmath.MA(visitem.entorg, visitem.radius, v)
	trace := c.cl_pmove.TraceLine(&visitem.vieworg, &end)
	if trace.Fraction == 1 {
		return true
	}

	end = qmath.MA(visitem.entorg, visitem.radius, visitem.right)
	v = qmath.Sub(visitem.vieworg, end)
	v.NormalizeFast()
	end = qmath.MA(end, visitem.radius, v)
	trace = c.cl_pmove.TraceLine(&visitem.vieworg, &end)
	if trace.Fraction == 1 {
		return true
	}

	end = qmath.MA(visitem.entorg, -visitem.radius, visitem.right)
	v = qmath.Sub(visitem.vieworg, end)
	v.NormalizeFast()
	end = qmath.MA(end, visitem.radius, v)
	trace = c.cl_pmove.TraceLine(&visitem.vieworg, &end)
	if trace.Fraction == 1 {
		return true
	}

	end = qmath.MA(visitem.entorg, visitem.radius, visitem.up)
	v = qmath.Sub(visitem.vieworg, end)
	v.NormalizeFast()
	end = qmath.MA(end, visitem.radius, v)
	trace = c.cl_pmove.TraceLine(&visitem.vieworg, &end)
	if trace.Fraction == 1 {
		return true
	}

	// use half the radius, otherwise it's possible to see through floor in some places
	end = qmath.MA(visitem.entorg, -visitem.radius/2, visitem.up)
	v = qmath.Sub(visitem.vieworg, end)
	v.NormalizeFast()
	end = qmath.MA(end, visitem.radius, v)
	trace = c.cl_pmove.TraceLine(&visitem.vieworg, &end)
	return trace.Fraction == 1
}

func TP_RankPoint(visitem *item_vis_t) float32 {
	var v2, v3 qmath.Vec3
	var miss float32

	if visitem.dist < 10 {
		return -1
	}

	v2 = qmath.Scale(visitem.forward, visitem.dist)
	v3 = qmath.Sub(v2, visitem.dir)
	miss = v3.Length()
	if miss > 300 {
		return -1
	}
	if float64(miss) > float64(visitem.dist)*1.7 {
		return -1 // over 60 degrees off
	}

	if visitem.dist < 3000.0/8.0 {
		return float32(float64(miss) * (float64(visitem.dist)*8.0*float64(float32(0.0002)) + float64(float32(0.3))))
	}
	return miss
}

func (c *Client) TP_FindPoint() {
	var pak *protocol.PacketEntities
	var ent *protocol.EntityState
	var i, j, pointflags_dmm int
	var best, rank float32 = -1, 0
	var bestent *protocol.EntityState
	var ang qmath.Vec3
	var item, bestitem *item_t
	var state, beststate *player_state_t
	var info, bestinfo *player_info_t
	var visitem item_vis_t

	if c.vars.pointtime == c.cls.realtime {
		return
	}

	nothing := func() {
		c.vars.pointname = qtext.Truncate(tp_name_nothing.String(), 32)
		c.vars.pointloc = ""
		c.vars.pointtype = POINT_TYPE_ITEM
	}

	if c.cl.validsequence == 0 {
		nothing()
		c.vars.pointtime = c.cls.realtime
		return
	}

	ang[0] = c.cl.viewangles[0]
	ang[1] = c.cl.viewangles[1]
	ang[2] = 0
	qmath.AngleVectors(ang, &visitem.forward, &visitem.right, &visitem.up)
	visitem.vieworg = c.cl.simorg
	var viewheight float32
	if v_viewheight.Float() != 0 {
		viewheight = qtext.Bound(-7, v_viewheight.Float(), 4)
	}
	visitem.vieworg[2] += 22 + viewheight

	pointflags_dmm = c.pointflags
	if !c.cl.teamfortress && c.cl.deathmatch >= 1 && c.cl.deathmatch <= 4 {
		if c.cl.deathmatch == 4 {
			pointflags_dmm &^= it_ammo
		}
		if c.cl.deathmatch != 1 {
			pointflags_dmm &^= it_weapons
		}
	}

	pak = &c.cl.frames[c.cl.validsequence&protocol.UpdateMask].packet_entities
	for i = 0; i < pak.Count; i++ {
		ent = &pak.Entities[i]
		item = c.model2item[ent.ModelIndex]
		if item == nil || item.itemflag&pointflags_dmm == 0 {
			continue
		}
		// special check for armors; the C switch falls through, so green needs
		// all three flags and yellow the last two
		if item.itemflag == (it_ra | it_ya | it_ga) {
			if ent.SkinNum == 0 && pointflags_dmm&it_ga == 0 {
				continue
			}
			if (ent.SkinNum == 0 || ent.SkinNum == 1) && pointflags_dmm&it_ya == 0 {
				continue
			}
			if pointflags_dmm&it_ra == 0 {
				continue
			}
		}

		visitem.entorg = qmath.Add(ent.Origin, item.offset)
		visitem.dir = qmath.Sub(visitem.entorg, visitem.vieworg)
		visitem.dist = qmath.Dot(&visitem.dir, &visitem.forward)
		if ent.Effects&(EF_BLUE|EF_RED|EF_DIMLIGHT|EF_BRIGHTLIGHT) != 0 {
			visitem.radius = 200
		} else {
			visitem.radius = item.radius
		}

		if rank = TP_RankPoint(&visitem); rank < 0 {
			continue
		}

		// check if we can actually see the object
		if (rank < best || best < 0) && c.TP_IsItemVisible(&visitem) {
			best = rank
			bestent = ent
			bestitem = item
		}
	}

	for j = 0; j < protocol.MaxClients; j++ {
		state = &c.cl.frames[c.cl.parsecount&protocol.UpdateMask].playerstate[j]
		info = &c.cl.players[j]
		if state.messagenum != c.cl.parsecount || j == c.cl.playernum || info.spectator != 0 {
			continue
		}

		if (state.modelindex == c.cl_modelindices[mi_player] && ISDEAD(state.frame)) ||
			state.modelindex == c.cl_modelindices[mi_h_player] {
			continue
		}

		visitem.entorg = state.origin
		visitem.entorg[2] += 30
		visitem.dir = qmath.Sub(visitem.entorg, visitem.vieworg)
		visitem.dist = qmath.Dot(&visitem.dir, &visitem.forward)
		if state.effects&(EF_BLUE|EF_RED|EF_DIMLIGHT|EF_BRIGHTLIGHT) != 0 {
			visitem.radius = 200
		} else {
			visitem.radius = 27
		}

		if rank = TP_RankPoint(&visitem); rank < 0 {
			continue
		}

		// check if we can actually see the object
		if (rank < best || best < 0) && c.TP_IsItemVisible(&visitem) {
			if c.TP_ISEYESMODEL(state.modelindex) {
				if pointflags_dmm&it_eyes == 0 {
					continue
				}
			} else {
				if c.cl.teamplay != 0 && info.team == c.TP_PlayerTeam() {
					if pointflags_dmm&it_teammate == 0 {
						continue
					}
				} else {
					if pointflags_dmm&it_enemy == 0 {
						continue
					}
				}
			}

			best = rank
			bestinfo = info
			beststate = state
		}
	}

	if best >= 0 && bestinfo != nil {
		var teammate, eyes bool
		var name, buf string

		eyes = beststate.modelindex != 0 && c.cl.model_precache[beststate.modelindex] != nil &&
			c.cl.model_precache[beststate.modelindex].Hint == model.HintEyes
		if c.cl.teamfortress {
			teammate = c.Utils_TF_ColorToTeam(int(bestinfo.real_bottomcolor)) == c.TP_PlayerTeam()

			if eyes {
				name = tp_name_eyes.String() // duck on 2night2
			} else if c.cl.spectator != 0 {
				name = bestinfo.name
			} else if teammate {
				if tp_name_teammate.String() != "" {
					name = tp_name_teammate.String()
				} else {
					name = "teammate"
				}
			} else {
				name = tp_name_enemy.String()
			}

			if !eyes {
				sep := ""
				if name != "" {
					sep = " "
				}
				name = fmt.Sprintf("%s%s%s", name, sep, c.Skin_To_TFSkin(protocol.InfoValue(bestinfo.userinfo, "skin")))
			}
		} else {
			teammate = (c.cl.teamplay != 0 && bestinfo.team == c.TP_PlayerTeam())

			if eyes {
				name = tp_name_eyes.String()
			} else if c.cl.spectator != 0 || (teammate && tp_name_teammate.String() == "") {
				name = bestinfo.name
			} else if teammate {
				name = tp_name_teammate.String()
			} else {
				name = tp_name_enemy.String()
			}
		}
		if beststate.effects&EF_BLUE != 0 {
			buf = qtext.Append(buf, tp_name_quaded.String(), 256)
		}
		if beststate.effects&EF_RED != 0 {
			sep := ""
			if buf != "" {
				sep = " "
			}
			buf = qtext.Append(buf, fmt.Sprintf("%s%s", sep, tp_name_pented.String()), 256)
		}
		sep := ""
		if buf != "" {
			sep = " "
		}
		buf = qtext.Append(buf, fmt.Sprintf("%s%s", sep, name), 256)
		c.vars.pointname = qtext.Truncate(buf, 32)
		c.vars.pointloc = qtext.Truncate(c.TP_LocationName(beststate.origin), MAX_LOC_NAME)

		if teammate && !eyes {
			c.vars.pointtype = POINT_TYPE_TEAMMATE
		} else {
			c.vars.pointtype = POINT_TYPE_ENEMY
		}
	} else if best >= 0 {
		var p string

		if bestitem.cvar == nil {
			// armors are special
			switch bestent.SkinNum {
			case 0:
				p = tp_name_ga.String()
			case 1:
				p = tp_name_ya.String()
			default:
				p = tp_name_ra.String()
			}
		} else {
			p = bestitem.cvar.String()
		}

		if bestitem.itemflag&(it_powerups|it_flag) != 0 {
			c.vars.pointtype = POINT_TYPE_POWERUP
		} else {
			c.vars.pointtype = POINT_TYPE_ITEM
		}
		c.vars.pointname = qtext.Truncate(p, 32)
		c.vars.pointloc = qtext.Truncate(c.TP_LocationName(bestent.Origin), MAX_LOC_NAME)
	} else {
		nothing()
	}
	c.vars.pointtime = c.cls.realtime
}

func (c *Client) TP_ISEYESMODEL(x int) bool {
	return x != 0 && c.cl.model_precache[x] != nil && c.cl.model_precache[x].Hint == model.HintEyes
}

func (c *Client) TP_ParseWeaponModel(mod *model.Model) {
	if c.cl.teamfortress && (c.cl.spectator == 0 || c.Cam_TrackNum() != -1) {
		if mod != nil && c.tp_last_weaponmodel == nil {
			c.TP_ExecTrigger("f_reloadend")
		} else if mod == nil && c.tp_last_weaponmodel != nil {
			c.TP_ExecTrigger("f_reloadstart")
		}
	}
	c.tp_last_weaponmodel = mod
}

func (c *Client) TP_StatChanged(stat, value int) {
	effects := c.cl.frames[c.cl.parsecount&protocol.UpdateMask].playerstate[c.cl.playernum].effects

	switch stat {
	case protocol.StatHealth:
		if value > 0 {
			if c.vars.health <= 0 {
				if c.cl.teamfortress {
					c.cshift_empty = cshift_t{}
				}
				if c.CheckTrigger() {
					c.TP_ExecTrigger("f_respawn")
				}
			}
			c.vars.health = value
			return
		}
		if c.vars.health > 0 { // We have just died
			c.vars.deathtrigger_time = c.cls.realtime
			c.vars.lastdeathloc = c.Macro_Location()

			c.CountNearbyPlayers(true)
			c.vars.last_numenemies = c.vars.numenemies
			c.vars.last_numfriendlies = c.vars.numfriendlies

			if c.CheckTrigger() {
				if c.cl.teamfortress && c.cl.stats[protocol.StatItems]&(protocol.ItemKey1|protocol.ItemKey2) != 0 {
					c.TP_ExecTrigger("f_flagdeath")
				} else if effects&(EF_FLAG1|EF_FLAG2) != 0 {
					c.TP_ExecTrigger("f_flagdeath")
				} else {
					c.TP_ExecTrigger("f_death")
				}
			}
		}
		c.vars.health = value
	case protocol.StatItems:
		if value&^c.vars.items&(protocol.ItemKey1|protocol.ItemKey2) != 0 {
			if c.cl.teamfortress && c.cl.spectator == 0 {
				c.ExecTookTrigger(tp_name_flag.String(), it_flag, c.cl.frames[c.cl.validsequence&protocol.UpdateMask].playerstate[c.cl.playernum].origin)
			}
		}
		if c.cl.spectator == 0 && c.cl.teamfortress && ^value&c.vars.items&(protocol.ItemKey1|protocol.ItemKey2) != 0 {
			c.vars.lastdrop_time = c.cls.realtime
			c.vars.lastdroploc = c.Macro_Location()
		}
		c.vars.olditems = c.vars.items
		c.vars.items = value
	case protocol.StatActiveWeapon:
		if c.cl.stats[protocol.StatActiveWeapon] != c.vars.activeweapon {
			c.TP_ExecTrigger("f_weaponchange")
			c.vars.activeweapon = c.cl.stats[protocol.StatActiveWeapon]
		}
	}
	c.vars.stat_framecounts[stat] = c.cls.framecount
}

/******************************* SOUND TRIGGERS *******************************/

// Find and execute sound triggers. A sound trigger must be terminated by either a CR or LF.
// Returns true if a sound was found and played. The trigger is cut out of the
// message, which comes back as the first result.
func (c *Client) TP_CheckSoundTrigger(str string) (string, bool) {
	var i, j, start, length int
	var soundname string

	if tp_soundtrigger.String() == "" {
		return str, false
	}

	b := []byte(str)

	for i = len(b) - 1; i > 0; i-- {
		if b[i] != 0x0A && b[i] != 0x0D {
			continue
		}

		for j = i - 1; j >= 0; j-- {
			// quick check for chars that cannot be used
			// as sound triggers but might be part of a file name
			if qtext.IsAlnum(b[j]) {
				continue // file name or chat
			}

			if strings.IndexByte(tp_soundtrigger.String(), b[j]) != -1 {
				// this might be a sound trigger

				start = j + 1
				length = i - start

				if length == 0 {
					break
				}
				if length >= qtext.MaxQPath {
					break
				}

				soundname = string(b[start : start+length])
				if strings.Contains(soundname, "..") {
					break // no thank you
				}

				// clean up the message
				b = append(b[:j], b[i:]...)

				if !c.mixer.Registered() {
					return string(b), false
				}

				soundname = qtext.DefaultExt(soundname, ".wav", qtext.MaxOSPath)

				// make sure we have it on disk (FIXME)
				if !fs.Exists(fmt.Sprintf("sound/%s", soundname)) {
					return string(b), false
				}

				// now play the sound
				c.mixer.StartLocal(soundname)
				return string(b), true
			}
			if b[j] == '\\' {
				b[j] = '/'
			}
			if b[j] <= ' ' || strings.IndexByte("\"&'*,:;<>?\\|\x7f", b[j]) != -1 {
				break // we don't allow these in a file name
			}
		}
	}

	return string(b), false
}

/****************************** MESSAGE FILTERS ******************************/

const MAX_FILTER_LENGTH = 4

// returns false if the message shouldn't be printed.
// Matching filters are stripped from the message, which comes back as the first result
func (c *Client) TP_FilterMessage(s string) (string, bool) {
	var i, j, len_, maxlen int

	if c.num_filters == 0 {
		return s, true
	}

	len_ = len(s)
	if len_ < 2 || s[len_-1] != '\n' || s[len_-2] == '#' {
		return s, true
	}

	maxlen = MAX_FILTER_LENGTH + 1
	for i = len_ - 2; i >= 0 && maxlen > 0; i, maxlen = i-1, maxlen-1 {
		if s[i] == ' ' {
			return s, true
		}
		if s[i] == '#' {
			break
		}
	}
	if i < 0 || maxlen == 0 {
		return s, true // no filter at all
	}

	for j = 0; j < c.num_filters; j++ {
		if qtext.CompareFold(s[i+1:len_-1], c.filter_strings[j]) == 0 {
			// strip the filter from message
			if i != 0 && s[i-1] == ' ' {
				// there's a space just before the filter, remove it
				// so that soundtriggers like ^blah #att work
				return s[:i-1] + "\n", true
			}
			return s[:i] + "\n", true
		}
	}

	return s, false // this message is not for us, don't print it
}

func (c *Client) TP_MsgFilter_f() {
	var argc, i int
	var s string

	if argc = qtext.Argc(); argc == 1 {
		if c.num_filters == 0 {
			console.Printf("No filters defined\n")
			return
		}
		for i = 0; i < c.num_filters; i++ {
			sep := ""
			if i != 0 {
				sep = " "
			}
			console.Printf("%s#%s", sep, c.filter_strings[i])
		}
		console.Printf("\n")
		return
	}

	if argc == 2 && (qtext.Argv(1) == "" || qtext.CompareFold(qtext.Argv(1), "clear") == 0) {
		c.num_filters = 0
		return
	}

	c.num_filters = 0
	for i = 1; i < argc; i++ {
		s = qtext.Argv(i)
		if qtext.At(s, 0) != '#' {
			console.Printf("A filter must start with \"#\"\n")
			return
		}
		if strings.IndexByte(s[1:], ' ') != -1 {
			console.Printf("A filter may not contain spaces\n")
			return
		}
		c.filter_strings[c.num_filters] = qtext.Truncate(s[1:], MAX_FILTER_LENGTH+1)
		c.num_filters++
		if c.num_filters >= 8 {
			break
		}
	}
}

func (c *Client) TP_DumpMsgFilters(f io.Writer) {
	var i int

	fmt.Fprintf(f, "filter       ")
	if c.num_filters == 0 {
		fmt.Fprintf(f, "clear")
	}

	for i = 0; i < c.num_filters; i++ {
		fmt.Fprintf(f, "#%s ", c.filter_strings[i])
	}

	fmt.Fprintf(f, "\n")
}

/************************************ INIT ************************************/

func (c *Client) TP_CvarInit() {
	// the callback reads these variables back, which their literals cannot name
	for _, v := range []*cvar.Var{&cl_teamskin, &cl_enemyskin, &cl_teamquadskin, &cl_enemyquadskin, &cl_teampentskin, &cl_enemypentskin, &cl_teambothskin, &cl_enemybothskin} {
		v.PostChange = c.OnChangeSkinForcing
	}

	c.TP_AddMacros()

	cvar.SetGroup(cvar.GroupChat)
	cvar.Register(&cl_parseFunChars)
	cvar.Register(&cl_parseSay)
	cvar.Register(&cl_nofake)

	cvar.SetGroup(cvar.GroupSkin)
	cvar.Register(&cl_enemybothskin)
	cvar.Register(&cl_teambothskin)
	cvar.Register(&cl_enemypentskin)
	cvar.Register(&cl_teampentskin)
	cvar.Register(&cl_enemyquadskin)
	cvar.Register(&cl_teamquadskin)
	cvar.Register(&cl_enemyskin)
	cvar.Register(&cl_teamskin)

	cvar.SetGroup(cvar.GroupCommunication)
	cvar.Register(&tp_triggers)
	cvar.Register(&tp_msgtriggers)
	cvar.Register(&tp_forceTriggers)
	cvar.Register(&tp_loadlocs)
	cvar.Register(&tp_soundtrigger)
	cvar.Register(&tp_weapon_order)
	cvar.Register(&name_short)

	cvar.SetGroup(cvar.GroupItemNames)
	cvar.Register(&tp_name_separator)
	cvar.Register(&tp_name_none)
	cvar.Register(&tp_name_nothing)
	cvar.Register(&tp_name_at)
	cvar.Register(&tp_name_someplace)

	cvar.Register(&tp_name_status_blue)
	cvar.Register(&tp_name_status_red)
	cvar.Register(&tp_name_status_yellow)
	cvar.Register(&tp_name_status_green)

	cvar.Register(&tp_name_pented)
	cvar.Register(&tp_name_quaded)
	cvar.Register(&tp_name_eyes)
	cvar.Register(&tp_name_enemy)
	cvar.Register(&tp_name_teammate)
	cvar.Register(&tp_name_disp)
	cvar.Register(&tp_name_sentry)
	cvar.Register(&tp_name_rune4)
	cvar.Register(&tp_name_rune3)
	cvar.Register(&tp_name_rune2)
	cvar.Register(&tp_name_rune1)
	cvar.Register(&tp_name_flag)
	cvar.Register(&tp_name_backpack)
	cvar.Register(&tp_name_weapon)
	cvar.Register(&tp_name_armor)
	cvar.Register(&tp_name_health)
	cvar.Register(&tp_name_mh)
	cvar.Register(&tp_name_suit)
	cvar.Register(&tp_name_ring)
	cvar.Register(&tp_name_pent)
	cvar.Register(&tp_name_quad)
	cvar.Register(&tp_name_cells)
	cvar.Register(&tp_name_rockets)
	cvar.Register(&tp_name_nails)
	cvar.Register(&tp_name_shells)
	cvar.Register(&tp_name_armortype_ra)
	cvar.Register(&tp_name_armortype_ya)
	cvar.Register(&tp_name_armortype_ga)
	cvar.Register(&tp_name_ra)
	cvar.Register(&tp_name_ya)
	cvar.Register(&tp_name_ga)
	cvar.Register(&tp_name_lg)
	cvar.Register(&tp_name_rl)
	cvar.Register(&tp_name_gl)
	cvar.Register(&tp_name_sng)
	cvar.Register(&tp_name_ng)
	cvar.Register(&tp_name_ssg)
	cvar.Register(&tp_name_sg)
	cvar.Register(&tp_name_axe)

	cvar.SetGroup(cvar.GroupItemNeed)
	cvar.Register(&tp_need_health)
	cvar.Register(&tp_need_cells)
	cvar.Register(&tp_need_rockets)
	cvar.Register(&tp_need_nails)
	cvar.Register(&tp_need_shells)
	cvar.Register(&tp_need_ra)
	cvar.Register(&tp_need_ya)
	cvar.Register(&tp_need_ga)
	cvar.Register(&tp_need_weapon)
	cvar.Register(&tp_need_rl)

	cvar.ResetGroup()

	cmd.AddCommand("loadloc", c.TP_LoadLocFile_f)
	cmd.AddCommand("filter", c.TP_MsgFilter_f)
	cmd.AddCommand("msg_trigger", c.TP_MsgTrigger_f)
	cmd.AddCommand("teamcolor", c.TP_TeamColor_f)
	cmd.AddCommand("enemycolor", c.TP_EnemyColor_f)
	cmd.AddCommand("tp_took", c.TP_Took_f)
	cmd.AddCommand("tp_pickup", c.TP_Pickup_f)
	cmd.AddCommand("tp_point", c.TP_Point_f)
}

func (c *Client) TP_Shutdown() {
	c.TP_ClearLocs()
}
