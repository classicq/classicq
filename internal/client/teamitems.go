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
	fpdNoForceSkin  = 256
	fpdNoForceColor = 512
	fpdLimitPitch   = 1 << 14
	fpdLimitYaw     = 1 << 15
)

/****************************** MESSAGE TRIGGERS ******************************/

type msgTrigger struct {
	name  string // 32
	text  string // 64
	level int
	next  *msgTrigger
}

// ResetTriggers forgets every message trigger.
func (c *Client) ResetTriggers() {
	c.msgTriggers = nil
}

// DumpTriggers writes the message triggers as commands, for the
// configuration file.
func (c *Client) DumpTriggers(f io.Writer) {
	var t *msgTrigger

	for t = c.msgTriggers; t != nil; t = t.next {
		if t.level == protocol.PrintHigh {
			fmt.Fprintf(f, "msg_trigger  %s \"%s\"\n", t.name, t.text)
		} else {
			level := byte('0' + t.level)
			if t.level == 4 {
				level = 't'
			}
			fmt.Fprintf(f, "msg_trigger  %s \"%s\" -l %c\n", t.name, t.text, level)
		}
	}
}

func (c *Client) findTrigger(name string) *msgTrigger {
	var t *msgTrigger

	for t = c.msgTriggers; t != nil; t = t.next {
		if t.name == name {
			return t
		}
	}

	return nil
}

func (c *Client) msgTriggerCommand() {
	var argc int
	var name string
	var trig *msgTrigger

	argc = qtext.Argc()

	if argc > 5 {
		console.Printf("msg_trigger <trigger name> \"string\" [-l <level>]\n")
		return
	}

	if argc == 1 {
		if c.msgTriggers == nil {
			console.Printf("no triggers defined\n")
		} else {
			for trig = c.msgTriggers; trig != nil; trig = trig.next {
				console.Printf("%s : \"%s\"\n", trig.name, trig.text)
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
		trig = c.findTrigger(name)
		if trig != nil {
			console.Printf("%s: \"%s\"\n", trig.name, trig.text)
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

		if trig = c.findTrigger(name); trig == nil {
			// allocate new trigger
			trig = &msgTrigger{}
			trig.next = c.msgTriggers
			c.msgTriggers = trig
			trig.name = name
			trig.level = protocol.PrintHigh
		}

		trig.text = qtext.Truncate(qtext.Argv(2), 64)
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
func isFlagMessage(message string) bool {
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

func (c *Client) searchForMsgTriggers(s string, level int) {
	var t *msgTrigger

	if c.Session.DemoPlayback {
		return
	}
	if useMsgTriggers.Float() == 0 || !c.allowMsgTriggers() {
		return
	}

	for t = c.msgTriggers; t != nil; t = t.next {
		if (t.level == level || (t.level == 3 && level == 4)) && t.text != "" && strings.Contains(s, t.text) {
			if level == protocol.PrintChat && (strings.Contains(s, "f_version") || strings.Contains(s, "f_system") ||
				strings.Contains(s, "f_server") || strings.Contains(s, "f_speed") || strings.Contains(s, "f_modified")) {
				continue // don't let llamas fake proxy replies
			}

			if c.Game.TeamFortress && level == protocol.PrintHigh && isFlagMessage(s) {
				continue
			}

			if str, ok := cmd.AliasValue(t.name); ok {
				c.teamVars.lastTriggerMatch = qtext.Truncate(s, 256)
				cmd.SafeBuffer.AddText(str)
			} else {
				console.Printf("trigger \"%s\" has no matching alias\n", t.name)
			}
		}
	}
}

/************************* BASIC MATCH INFO FUNCTIONS *************************/

func (c *Client) playerName() string {
	return protocol.InfoValue(c.Game.Players[c.Game.PlayerNum].userInfo, "name")
}

func (c *Client) playerTeam() string {
	return c.Game.Players[c.Game.PlayerNum].Team
}

// CountPlayers is the number of players in the game, spectators aside.
func (c *Client) CountPlayers() int {
	var i int
	count := 0

	for i = 0; i < protocol.MaxClients; i++ {
		if c.Game.Players[i].Name != "" && c.Game.Players[i].Spectator == 0 {
			count++
		}
	}
	return count
}

func mapName() string {
	return MapName.String()
}

// MapGroupName is the group a map belongs to, or "". system tells whether
// the group is a built-in one.
func (c *Client) MapGroupName(mapname string, system *bool) string {
	return c.mapGroupName(mapname, system)
}

/****************************** PUBLIC FUNCTIONS ******************************/

func (c *Client) teamplayNewMap() {
	var groupname, level string
	var system bool

	c.teamVars = teamVars{}
	c.findModelNumbers()

	level = mapName()
	if level != c.lastMap { // map name has changed
		c.clearLocs() // clear loc file
		if loadLocs.Float() != 0 && c.Game.deathmatch != 0 && !c.Session.DemoPlayback {
			if !c.loadLocFile(fmt.Sprintf("%s.loc", level), true) {
				if groupname = c.MapGroupName(level, &system); groupname != "" && !system {
					c.loadLocFile(fmt.Sprintf("%s.loc", groupname), true)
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
	var i, msglen, length, flags, tracknum int
	var player *Player
	var name, team string

	tracknum = -1
	if c.Game.Spectator != 0 {
		tracknum = c.TrackNum()
	}
	if c.Game.Spectator != 0 && tracknum != -1 {
		team = c.Game.Players[tracknum].Team
	} else if c.Game.Spectator == 0 {
		team = c.Game.Players[c.Game.PlayerNum].Team
	} else {
		team = ""
	}

	flags = 0
	*offset = 0
	if msglen = len(s); msglen == 0 {
		return 0
	}

	for i = 0; i < protocol.MaxClients; i++ {
		player = &c.Game.Players[i]
		if player.Name == "" {
			continue
		}
		name = protocol.InfoValue(player.userInfo, "name")
		length = qtext.Bound(0, len(name), 31)
		// check messagemode1
		if length+2 <= msglen && s[length] == ':' && s[length+1] == ' ' && name[:length] == s[:length] {
			if player.Spectator != 0 {
				flags |= 4
			} else {
				flags |= 1
			}
			*offset = length + 2
		} else if s[0] == '(' && length+4 <= msglen && s[length+1:length+4] == "): " && name[:length] == s[1:1+length] &&
			(c.Game.Spectator == 0 || tracknum != -1) { // check messagemode2
			// no team messages in teamplay 0, except for our own
			if i == c.Game.PlayerNum || (c.Game.Teamplay != 0 && team == player.Team) {
				flags |= 2
			}
			*offset = length + 4
		} else if c.Game.Spectator != 0 && strings.HasPrefix(s, "[SPEC] ") && player.Spectator != 0 &&
			length+9 <= msglen && s[length+7] == ':' && s[length+8] == ' ' && name[:length] == s[7:7+length] { // check spec mm2
			flags |= 8
			*offset = length + 9
		}
	}
	return flags
}

/****************************** POINTING & TOOK ******************************/

// symbolic names used in tp_took, tp_pickup, tp_point commands
var pickupNames = []string{"quad", "pent", "ring", "suit", "ra", "ya", "ga",
	"mh", "health", "lg", "rl", "gl", "sng", "ng", "ssg", "pack",
	"cells", "rockets", "nails", "shells", "flag",
	"teammate", "enemy", "eyes", "sentry", "disp", "runes"}

const (
	itemQuad     = 1 << 0
	itemPent     = 1 << 1
	itemRing     = 1 << 2
	itemSuit     = 1 << 3
	itemRA       = 1 << 4
	itemYA       = 1 << 5
	itemGA       = 1 << 6
	itemMH       = 1 << 7
	itemHealth   = 1 << 8
	itemLG       = 1 << 9
	itemRL       = 1 << 10
	itemGL       = 1 << 11
	itemSNG      = 1 << 12
	itemNG       = 1 << 13
	itemSSG      = 1 << 14
	itemPack     = 1 << 15
	itemCells    = 1 << 16
	itemRockets  = 1 << 17
	itemNails    = 1 << 18
	itemShells   = 1 << 19
	itemFlag     = 1 << 20
	itemTeammate = 1 << 21
	itemEnemy    = 1 << 22
	itemEyes     = 1 << 23
	itemSentry   = 1 << 24
	itemDisp     = 1 << 25
	itemRunes    = 1 << 26

	numItemFlags = 27

	itemPowerups = itemQuad | itemPent | itemRing
	itemWeapons  = itemLG | itemRL | itemGL | itemSNG | itemNG | itemSSG
	itemArmor    = itemRA | itemYA | itemGA
	itemAmmo     = itemCells | itemRockets | itemNails | itemShells
	itemPlayers  = itemTeammate | itemEnemy | itemEyes

	defaultPickupFlags = itemPowerups | itemSuit | itemArmor | itemWeapons | itemMH |
		itemRockets | itemPack | itemFlag

	defaultTookFlags = itemPowerups | itemRA | itemYA | itemLG | itemRL | itemMH | itemFlag

	defaultPointFlags = itemPowerups | itemSuit | itemArmor | itemMH |
		itemLG | itemRL | itemGL | itemSNG | itemRockets | itemPack | itemFlag | itemPlayers
)

func dumpFlagCommand(f io.Writer, name string, flags, defaultFlags int) {
	var i int
	allFlags := (1 << numItemFlags) - 1

	fmt.Fprintf(f, "%s ", name)

	if flags == 0 {
		fmt.Fprintf(f, "none\n")
		return
	}
	if flags == allFlags {
		fmt.Fprintf(f, "all\n")
		return
	} else if flags == defaultFlags {
		fmt.Fprintf(f, "default\n")
		return
	}

	if flags&itemPowerups == itemPowerups {
		fmt.Fprintf(f, "powerups ")
		flags &^= itemPowerups
	}
	if flags&itemWeapons == itemWeapons {
		fmt.Fprintf(f, "weapons ")
		flags &^= itemWeapons
	}
	if flags&itemArmor == itemArmor {
		fmt.Fprintf(f, "armor ")
		flags &^= itemArmor
	}
	if flags&itemAmmo == itemAmmo {
		fmt.Fprintf(f, "ammo ")
		flags &^= itemAmmo
	}
	if flags&itemPlayers == itemPlayers {
		fmt.Fprintf(f, "players ")
		flags &^= itemPlayers
	}
	for i = 0; i < numItemFlags; i++ {
		if flags&(1<<i) != 0 {
			fmt.Fprintf(f, "%s ", pickupNames[i])
		}
	}
	fmt.Fprintf(f, "\n")
}

// DumpFlagCommands writes the tp_pickup, tp_took and tp_point settings as
// commands, for the configuration file.
func (c *Client) DumpFlagCommands(f io.Writer) {
	dumpFlagCommand(f, "tp_pickup   ", c.pickupFlags, defaultPickupFlags)
	dumpFlagCommand(f, "tp_took     ", c.tookFlags, defaultTookFlags)
	dumpFlagCommand(f, "tp_point    ", c.pointFlags, defaultPointFlags)
}

func (c *Client) flagCommand(flags *int, defaultflags int) {
	var i, j, argc, flag int
	var p, str string
	removeflag := false

	argc = qtext.Argc()
	if argc == 1 {
		if *flags == 0 {
			str = "none"
		}
		for i = 0; i < numItemFlags; i++ {
			if *flags&(1<<i) != 0 {
				if str != "" {
					str = qtext.Append(str, " ", 255)
				}
				str = qtext.Append(str, pickupNames[i], 255)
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
		for j = 0; j < numItemFlags; j++ {
			if qtext.CompareFoldN(p, pickupNames[j], 3) == 0 {
				flag = 1 << j
				break
			}
		}

		if flag == 0 {
			if qtext.CompareFold(p, "armor") == 0 {
				flag = itemArmor
			} else if qtext.CompareFold(p, "weapons") == 0 {
				flag = itemWeapons
			} else if qtext.CompareFold(p, "powerups") == 0 {
				flag = itemPowerups
			} else if qtext.CompareFold(p, "ammo") == 0 {
				flag = itemAmmo
			} else if qtext.CompareFold(p, "players") == 0 {
				flag = itemPlayers
			} else if qtext.CompareFold(p, "default") == 0 {
				flag = defaultflags
			} else if qtext.CompareFold(p, "all") == 0 {
				flag = (1 << numItemFlags) - 1
			}
		}

		if flags != &c.pointFlags {
			flag &^= itemSentry | itemDisp | itemPlayers
		}

		if removeflag {
			*flags &^= flag
		} else {
			*flags |= flag
		}
	}
}

func (c *Client) tookCommand() {
	c.flagCommand(&c.tookFlags, defaultTookFlags)
}

func (c *Client) pickupCommand() {
	c.flagCommand(&c.pickupFlags, defaultPickupFlags)
}

func (c *Client) pointCommand() {
	c.flagCommand(&c.pointFlags, defaultPointFlags)
}

type item struct {
	flag      int
	cvar      *cvar.Var
	modelName string
	offset    qmath.Vec3 // offset of model graphics center
	radius    float32    // model graphics radius
	flags     int        // TODO: "NOPICKUP" (disp), "TEAMENEMY" (flag, disp)
}

var items = []item{
	{itemQuad, &nameQuad, "progs/quaddama.mdl", qmath.Vec3{0, 0, 24}, 25, 0},
	{itemPent, &namePent, "progs/invulner.mdl", qmath.Vec3{0, 0, 22}, 25, 0},
	{itemRing, &nameRing, "progs/invisibl.mdl", qmath.Vec3{0, 0, 16}, 12, 0},
	{itemSuit, &nameSuit, "progs/suit.mdl", qmath.Vec3{0, 0, 24}, 20, 0},
	{itemLG, &nameLG, "progs/g_light.mdl", qmath.Vec3{0, 0, 30}, 20, 0},
	{itemRL, &nameRL, "progs/g_rock2.mdl", qmath.Vec3{0, 0, 30}, 20, 0},
	{itemGL, &nameGL, "progs/g_rock.mdl", qmath.Vec3{0, 0, 30}, 20, 0},
	{itemSNG, &nameSNG, "progs/g_nail2.mdl", qmath.Vec3{0, 0, 30}, 20, 0},
	{itemNG, &nameNG, "progs/g_nail.mdl", qmath.Vec3{0, 0, 30}, 20, 0},
	{itemSSG, &nameSSG, "progs/g_shot.mdl", qmath.Vec3{0, 0, 30}, 20, 0},
	{itemCells, &nameCells, "maps/b_batt0.bsp", qmath.Vec3{16, 16, 24}, 18, 0},
	{itemCells, &nameCells, "maps/b_batt1.bsp", qmath.Vec3{16, 16, 24}, 18, 0},
	{itemRockets, &nameRockets, "maps/b_rock0.bsp", qmath.Vec3{8, 8, 20}, 18, 0},
	{itemRockets, &nameRockets, "maps/b_rock1.bsp", qmath.Vec3{16, 8, 20}, 18, 0},
	{itemNails, &nameNails, "maps/b_nail0.bsp", qmath.Vec3{16, 16, 10}, 18, 0},
	{itemNails, &nameNails, "maps/b_nail1.bsp", qmath.Vec3{16, 16, 10}, 18, 0},
	{itemShells, &nameShells, "maps/b_shell0.bsp", qmath.Vec3{16, 16, 10}, 18, 0},
	{itemShells, &nameShells, "maps/b_shell1.bsp", qmath.Vec3{16, 16, 10}, 18, 0},
	{itemHealth, &nameHealth, "maps/b_bh10.bsp", qmath.Vec3{16, 16, 8}, 18, 0},
	{itemHealth, &nameHealth, "maps/b_bh25.bsp", qmath.Vec3{16, 16, 8}, 18, 0},
	{itemMH, &nameMH, "maps/b_bh100.bsp", qmath.Vec3{16, 16, 14}, 20, 0},
	{itemPack, &nameBackpack, "progs/backpack.mdl", qmath.Vec3{0, 0, 18}, 18, 0},
	{itemFlag, &nameFlag, "progs/tf_flag.mdl", qmath.Vec3{0, 0, 14}, 25, 0},
	{itemFlag, &nameFlag, "progs/tf_stan.mdl", qmath.Vec3{0, 0, 45}, 40, 0},
	{itemFlag, &nameFlag, "progs/w_g_key.mdl", qmath.Vec3{0, 0, 20}, 18, 0},
	{itemFlag, &nameFlag, "progs/w_s_key.mdl", qmath.Vec3{0, 0, 20}, 18, 0},
	{itemFlag, &nameFlag, "progs/m_g_key.mdl", qmath.Vec3{0, 0, 20}, 18, 0},
	{itemFlag, &nameFlag, "progs/m_s_key.mdl", qmath.Vec3{0, 0, 20}, 18, 0},
	{itemFlag, &nameFlag, "progs/b_s_key.mdl", qmath.Vec3{0, 0, 20}, 18, 0},
	{itemFlag, &nameFlag, "progs/b_g_key.mdl", qmath.Vec3{0, 0, 20}, 18, 0},
	{itemFlag, &nameFlag, "progs/flag.mdl", qmath.Vec3{0, 0, 14}, 25, 0},
	{itemRunes, &nameRune1, "progs/end1.mdl", qmath.Vec3{0, 0, 20}, 18, 0},
	{itemRunes, &nameRune2, "progs/end2.mdl", qmath.Vec3{0, 0, 20}, 18, 0},
	{itemRunes, &nameRune3, "progs/end3.mdl", qmath.Vec3{0, 0, 20}, 18, 0},
	{itemRunes, &nameRune4, "progs/end4.mdl", qmath.Vec3{0, 0, 20}, 18, 0},
	{itemRA | itemYA | itemGA, nil, "progs/armor.mdl", qmath.Vec3{0, 0, 24}, 22, 0},
	{itemSentry, &nameSentry, "progs/turrgun.mdl", qmath.Vec3{0, 0, 23}, 25, 0},
	{itemDisp, &nameDisp, "progs/disp.mdl", qmath.Vec3{0, 0, 24}, 25, 0},
}

var numItems = len(items)

func (c *Client) findModelNumbers() {
	var i, j int
	var s string

	for i = 0; i < protocol.MaxModels; i++ {
		c.modelItems[i] = nil
		s = c.Game.ModelNames[i]
		if s == "" {
			continue
		}
		for j = 0; j < numItems; j++ {
			if s == items[j].modelName {
				c.modelItems[i] = &items[j]
			}
		}
	}
}

// on success, result is non-zero
// on failure, result is zero
// for armors, returns skinnum+1 on success
func (c *Client) findNearestItem(flags int, pitem **item) int {
	var frame *Frame
	var pak *protocol.PacketEntities
	var ent, bestent *protocol.EntityState
	var i int
	var bestdist, dist float32
	var org, v qmath.Vec3
	var item *item

	org = c.Game.Frames[c.Game.ValidSequence&protocol.UpdateMask].Players[c.Game.PlayerNum].Origin

	// look in previous frame
	frame = &c.Game.Frames[c.Game.oldValidSequence&protocol.UpdateMask]
	pak = &frame.packetEntities
	bestdist = 100 * 100
	*pitem = nil
	for i = 0; i < pak.Count; i++ {
		ent = &pak.Entities[i]
		item = c.modelItems[ent.ModelIndex]
		if item == nil || item.flag&flags == 0 {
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
		c.teamVars.nearestItemLoc = qtext.Truncate(c.locationName(bestent.Origin), maxLocName)
	} else {
		c.teamVars.nearestItemLoc = ""
	}

	if bestent != nil && (*pitem).flag == itemArmor {
		return bestent.SkinNum + 1 // 1 = green, 2 = yellow, 3 = red
	}

	if bestent != nil {
		return bestent.ModelIndex
	}
	return 0
}

func (c *Client) macroLastTookOrPointed() string {
	if c.teamVars.tookTime != 0 && c.teamVars.tookTime > c.teamVars.pointTime && c.Session.RealTime-c.teamVars.tookTime < 5 {
		return c.macroTookAtLoc()
	} else if c.teamVars.pointTime != 0 && c.teamVars.tookTime <= c.teamVars.pointTime && c.Session.RealTime-c.teamVars.pointTime < 5 {
		return c.macroLastPointAtLoc()
	}

	c.macroBuf = qtext.Snprintf(maxMacroValue, "%s %s %s", nameNothing.String(), nameAt.String(), nameSomeplace.String())

	return c.macroBuf
}

func (c *Client) checkTrigger() bool {
	var i, count int
	var player *Player
	var myteam string

	if c.Game.Spectator != 0 {
		return false
	}

	if forceTriggers.Float() != 0 {
		return true
	}

	if c.Game.Teamplay == 0 {
		return false
	}

	count = 0
	myteam = c.Game.Players[c.Game.PlayerNum].Team
	for i = 0; i < protocol.MaxClients; i++ {
		player = &c.Game.Players[i]
		if player.Name != "" && player.Spectator == 0 && i != c.Game.PlayerNum && player.Team == myteam {
			count++
		}
	}

	return count != 0
}

func (c *Client) execTookTrigger(s string, flag int, org qmath.Vec3) {
	var pickupFlagsDMM, tookFlagsDMM int

	pickupFlagsDMM = c.pickupFlags
	tookFlagsDMM = c.tookFlags

	if !c.Game.TeamFortress && c.Game.deathmatch >= 1 && c.Game.deathmatch <= 4 {
		if c.Game.deathmatch == 4 {
			pickupFlagsDMM &^= itemAmmo | itemWeapons
			tookFlagsDMM &^= itemAmmo | itemWeapons
		}
	}
	if (pickupFlagsDMM|tookFlagsDMM)&flag == 0 {
		return
	}

	c.teamVars.tookTime = c.Session.RealTime
	c.teamVars.tookName = qtext.Truncate(s, 32)
	c.teamVars.tookLoc = qtext.Truncate(c.locationName(org), maxLocName)

	if tookFlagsDMM&flag != 0 && c.checkTrigger() {
		c.execTrigger("f_took")
	}
}

// info is an element of Game.Players
func (c *Client) playerSlot(info *Player) int {
	for i := range c.Game.Players {
		if &c.Game.Players[i] == info {
			return i
		}
	}
	return -1
}

func (c *Client) watchPlayerInfo(oldstate, state *PlayerState, info *Player) {
	if state.effects&(effectBlue|effectRed) != oldstate.effects&(effectBlue|effectRed) {
		c.calculateSkinForPlayer(uint(c.playerSlot(info)))
	}

	if c.Game.Spectator == 0 && c.Game.Teamplay != 0 && info.Team != c.playerTeam() {
		eyes := state.ModelIndex != 0 && c.Game.Models[state.ModelIndex] != nil && c.Game.Models[state.ModelIndex].Hint == model.HintEyes

		if state.effects&(effectBlue|effectRed) != 0 || eyes {
			c.teamVars.enemyPowerups = 0
			c.teamVars.enemyPowerupsTime = c.Session.RealTime

			if state.effects&effectBlue != 0 {
				c.teamVars.enemyPowerups |= seenQuad
			}
			if state.effects&effectRed != 0 {
				c.teamVars.enemyPowerups |= seenPent
			}
			if eyes {
				c.teamVars.enemyPowerups |= seenRing
			}
		}
	}
	if c.Game.Spectator == 0 && !c.Game.TeamFortress && c.playerSlot(info) == c.Game.PlayerNum {
		if state.effects&(effectFlag1|effectFlag2) != 0 && oldstate.effects&(effectFlag1|effectFlag2) == 0 {
			c.execTookTrigger(nameFlag.String(), itemFlag, c.Game.Frames[c.Game.ValidSequence&protocol.UpdateMask].Players[c.Game.PlayerNum].Origin)
		} else if state.effects&(effectFlag1|effectFlag2) == 0 && oldstate.effects&(effectFlag1|effectFlag2) != 0 {
			c.teamVars.lastDropTime = c.Session.RealTime
			c.teamVars.lastDropLoc = c.macroLocation()
		}
	}
}

func (c *Client) checkPickupSound(s string, org qmath.Vec3) {
	var item *item

	if c.Game.Spectator != 0 {
		return
	}

	switch {
	case s == "items/damage.wav":
		c.execTookTrigger(nameQuad.String(), itemQuad, org)
		return
	case s == "items/protect.wav":
		c.execTookTrigger(namePent.String(), itemPent, org)
		return
	case s == "items/inv1.wav":
		c.execTookTrigger(nameRing.String(), itemRing, org)
		return
	case s == "items/suit.wav":
		c.execTookTrigger(nameSuit.String(), itemSuit, org)
		return
	case s == "items/health1.wav" || s == "items/r_item1.wav":
		c.execTookTrigger(nameHealth.String(), itemHealth, org)
		return
	case s == "items/r_item2.wav":
		c.execTookTrigger(nameMH.String(), itemMH, org)
		return
	}

	// more:
	if c.Game.ValidSequence == 0 || c.Game.oldValidSequence == 0 {
		return
	}

	// weapons
	if s == "weapons/pkup.wav" {
		if c.findNearestItem(itemWeapons, &item) != 0 {
			c.execTookTrigger(item.cvar.String(), item.flag, org)
		} else if c.teamVars.statFrameCounts[protocol.StatItems] == c.Session.FrameCount {
			if c.teamVars.items&^c.teamVars.oldItems&protocol.ItemLightning != 0 {
				c.execTookTrigger(nameLG.String(), itemLG, c.Game.simOrigin)
			} else if c.teamVars.items&^c.teamVars.oldItems&protocol.ItemRocketLauncher != 0 {
				c.execTookTrigger(nameRL.String(), itemRL, c.Game.simOrigin)
			} else if c.teamVars.items&^c.teamVars.oldItems&protocol.ItemGrenadeLauncher != 0 {
				c.execTookTrigger(nameGL.String(), itemGL, c.Game.simOrigin)
			} else if c.teamVars.items&^c.teamVars.oldItems&protocol.ItemSuperNailgun != 0 {
				c.execTookTrigger(nameSNG.String(), itemSNG, c.Game.simOrigin)
			} else if c.teamVars.items&^c.teamVars.oldItems&protocol.ItemNailgun != 0 {
				c.execTookTrigger(nameNG.String(), itemNG, c.Game.simOrigin)
			} else if c.teamVars.items&^c.teamVars.oldItems&protocol.ItemSuperShotgun != 0 {
				c.execTookTrigger(nameSSG.String(), itemSSG, c.Game.simOrigin)
			}
		}
		return
	}

	// armor
	if s == "items/armor1.wav" {
		var armorUpdated bool
		var armortype int

		armorUpdated = (c.teamVars.statFrameCounts[protocol.StatArmor] == c.Session.FrameCount)
		armortype = c.findNearestItem(itemArmor, &item)
		if armortype == 1 || (armortype == 0 && armorUpdated && c.Game.Stats[protocol.StatArmor] == 100) {
			c.execTookTrigger(nameGA.String(), itemGA, org)
		} else if armortype == 2 || (armortype == 0 && armorUpdated && c.Game.Stats[protocol.StatArmor] == 150) {
			c.execTookTrigger(nameYA.String(), itemYA, org)
		} else if armortype == 3 || (armortype == 0 && armorUpdated && c.Game.Stats[protocol.StatArmor] == 200) {
			c.execTookTrigger(nameRA.String(), itemRA, org)
		}
		return
	}

	// backpack, ammo or runes
	if s == "weapons/lock4.wav" {
		if c.findNearestItem(itemAmmo|itemPack|itemRunes, &item) == 0 {
			return
		}
		c.execTookTrigger(item.cvar.String(), item.flag, org)
	}
}

// ItemVis is a thing looked for from the view: where the eye is, which way it
// looks and where the thing is.
type ItemVis struct {
	ViewOrigin   qmath.Vec3
	Forward      qmath.Vec3
	Right        qmath.Vec3
	Up           qmath.Vec3
	EntityOrigin qmath.Vec3
	Radius       float32
	Dir          qmath.Vec3
	Dist         float32
}

// ItemVisible reports whether the thing is in view with nothing solid in the
// way.
func (c *Client) ItemVisible(visitem *ItemVis) bool {
	var end, v qmath.Vec3

	if visitem.Dist <= visitem.Radius {
		return true
	}

	v = qmath.Neg(visitem.Dir)
	v.NormalizeFast()
	end = qmath.MA(visitem.EntityOrigin, visitem.Radius, v)
	trace := c.moveState.TraceLine(&visitem.ViewOrigin, &end)
	if trace.Fraction == 1 {
		return true
	}

	end = qmath.MA(visitem.EntityOrigin, visitem.Radius, visitem.Right)
	v = qmath.Sub(visitem.ViewOrigin, end)
	v.NormalizeFast()
	end = qmath.MA(end, visitem.Radius, v)
	trace = c.moveState.TraceLine(&visitem.ViewOrigin, &end)
	if trace.Fraction == 1 {
		return true
	}

	end = qmath.MA(visitem.EntityOrigin, -visitem.Radius, visitem.Right)
	v = qmath.Sub(visitem.ViewOrigin, end)
	v.NormalizeFast()
	end = qmath.MA(end, visitem.Radius, v)
	trace = c.moveState.TraceLine(&visitem.ViewOrigin, &end)
	if trace.Fraction == 1 {
		return true
	}

	end = qmath.MA(visitem.EntityOrigin, visitem.Radius, visitem.Up)
	v = qmath.Sub(visitem.ViewOrigin, end)
	v.NormalizeFast()
	end = qmath.MA(end, visitem.Radius, v)
	trace = c.moveState.TraceLine(&visitem.ViewOrigin, &end)
	if trace.Fraction == 1 {
		return true
	}

	// use half the radius, otherwise it's possible to see through floor in some places
	end = qmath.MA(visitem.EntityOrigin, -visitem.Radius/2, visitem.Up)
	v = qmath.Sub(visitem.ViewOrigin, end)
	v.NormalizeFast()
	end = qmath.MA(end, visitem.Radius, v)
	trace = c.moveState.TraceLine(&visitem.ViewOrigin, &end)
	return trace.Fraction == 1
}

func rankPoint(visitem *ItemVis) float32 {
	var v2, v3 qmath.Vec3
	var miss float32

	if visitem.Dist < 10 {
		return -1
	}

	v2 = qmath.Scale(visitem.Forward, visitem.Dist)
	v3 = qmath.Sub(v2, visitem.Dir)
	miss = v3.Length()
	if miss > 300 {
		return -1
	}
	if float64(miss) > float64(visitem.Dist)*1.7 {
		return -1 // over 60 degrees off
	}

	if visitem.Dist < 3000.0/8.0 {
		return float32(float64(miss) * (float64(visitem.Dist)*8.0*float64(float32(0.0002)) + float64(float32(0.3))))
	}
	return miss
}

func (c *Client) findPoint() {
	var pak *protocol.PacketEntities
	var ent *protocol.EntityState
	var i, j, pointFlagsDMM int
	var best, rank float32 = -1, 0
	var bestent *protocol.EntityState
	var ang qmath.Vec3
	var item, bestitem *item
	var state, beststate *PlayerState
	var info, bestinfo *Player
	var visitem ItemVis

	if c.teamVars.pointTime == c.Session.RealTime {
		return
	}

	nothing := func() {
		c.teamVars.pointName = qtext.Truncate(nameNothing.String(), 32)
		c.teamVars.pointLoc = ""
		c.teamVars.pointType = pointItem
	}

	if c.Game.ValidSequence == 0 {
		nothing()
		c.teamVars.pointTime = c.Session.RealTime
		return
	}

	ang[0] = c.Game.viewAngles[0]
	ang[1] = c.Game.viewAngles[1]
	ang[2] = 0
	qmath.AngleVectors(ang, &visitem.Forward, &visitem.Right, &visitem.Up)
	visitem.ViewOrigin = c.Game.simOrigin
	var viewheight float32
	if viewHeight.Float() != 0 {
		viewheight = qtext.Bound(-7, viewHeight.Float(), 4)
	}
	visitem.ViewOrigin[2] += 22 + viewheight

	pointFlagsDMM = c.pointFlags
	if !c.Game.TeamFortress && c.Game.deathmatch >= 1 && c.Game.deathmatch <= 4 {
		if c.Game.deathmatch == 4 {
			pointFlagsDMM &^= itemAmmo
		}
		if c.Game.deathmatch != 1 {
			pointFlagsDMM &^= itemWeapons
		}
	}

	pak = &c.Game.Frames[c.Game.ValidSequence&protocol.UpdateMask].packetEntities
	for i = 0; i < pak.Count; i++ {
		ent = &pak.Entities[i]
		item = c.modelItems[ent.ModelIndex]
		if item == nil || item.flag&pointFlagsDMM == 0 {
			continue
		}
		// special check for armors; the C switch falls through, so green needs
		// all three flags and yellow the last two
		if item.flag == (itemRA | itemYA | itemGA) {
			if ent.SkinNum == 0 && pointFlagsDMM&itemGA == 0 {
				continue
			}
			if (ent.SkinNum == 0 || ent.SkinNum == 1) && pointFlagsDMM&itemYA == 0 {
				continue
			}
			if pointFlagsDMM&itemRA == 0 {
				continue
			}
		}

		visitem.EntityOrigin = qmath.Add(ent.Origin, item.offset)
		visitem.Dir = qmath.Sub(visitem.EntityOrigin, visitem.ViewOrigin)
		visitem.Dist = qmath.Dot(&visitem.Dir, &visitem.Forward)
		if ent.Effects&(effectBlue|effectRed|effectDimLight|effectBrightLight) != 0 {
			visitem.Radius = 200
		} else {
			visitem.Radius = item.radius
		}

		if rank = rankPoint(&visitem); rank < 0 {
			continue
		}

		// check if we can actually see the object
		if (rank < best || best < 0) && c.ItemVisible(&visitem) {
			best = rank
			bestent = ent
			bestitem = item
		}
	}

	for j = 0; j < protocol.MaxClients; j++ {
		state = &c.Game.Frames[c.Game.ParseCount&protocol.UpdateMask].Players[j]
		info = &c.Game.Players[j]
		if state.MessageNum != c.Game.ParseCount || j == c.Game.PlayerNum || info.Spectator != 0 {
			continue
		}

		if (state.ModelIndex == c.ModelIndices[ModelPlayer] && IsDead(state.Frame)) ||
			state.ModelIndex == c.ModelIndices[ModelHPlayer] {
			continue
		}

		visitem.EntityOrigin = state.Origin
		visitem.EntityOrigin[2] += 30
		visitem.Dir = qmath.Sub(visitem.EntityOrigin, visitem.ViewOrigin)
		visitem.Dist = qmath.Dot(&visitem.Dir, &visitem.Forward)
		if state.effects&(effectBlue|effectRed|effectDimLight|effectBrightLight) != 0 {
			visitem.Radius = 200
		} else {
			visitem.Radius = 27
		}

		if rank = rankPoint(&visitem); rank < 0 {
			continue
		}

		// check if we can actually see the object
		if (rank < best || best < 0) && c.ItemVisible(&visitem) {
			if c.isEyesModel(state.ModelIndex) {
				if pointFlagsDMM&itemEyes == 0 {
					continue
				}
			} else {
				if c.Game.Teamplay != 0 && info.Team == c.playerTeam() {
					if pointFlagsDMM&itemTeammate == 0 {
						continue
					}
				} else {
					if pointFlagsDMM&itemEnemy == 0 {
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

		eyes = beststate.ModelIndex != 0 && c.Game.Models[beststate.ModelIndex] != nil &&
			c.Game.Models[beststate.ModelIndex].Hint == model.HintEyes
		if c.Game.TeamFortress {
			teammate = c.TFColorToTeam(int(bestinfo.RealBottomColor)) == c.playerTeam()

			if eyes {
				name = nameEyes.String() // duck on 2night2
			} else if c.Game.Spectator != 0 {
				name = bestinfo.Name
			} else if teammate {
				if nameTeammate.String() != "" {
					name = nameTeammate.String()
				} else {
					name = "teammate"
				}
			} else {
				name = nameEnemy.String()
			}

			if !eyes {
				sep := ""
				if name != "" {
					sep = " "
				}
				name = fmt.Sprintf("%s%s%s", name, sep, c.skinToTFSkin(protocol.InfoValue(bestinfo.userInfo, "skin")))
			}
		} else {
			teammate = (c.Game.Teamplay != 0 && bestinfo.Team == c.playerTeam())

			if eyes {
				name = nameEyes.String()
			} else if c.Game.Spectator != 0 || (teammate && nameTeammate.String() == "") {
				name = bestinfo.Name
			} else if teammate {
				name = nameTeammate.String()
			} else {
				name = nameEnemy.String()
			}
		}
		if beststate.effects&effectBlue != 0 {
			buf = qtext.Append(buf, nameQuaded.String(), 256)
		}
		if beststate.effects&effectRed != 0 {
			sep := ""
			if buf != "" {
				sep = " "
			}
			buf = qtext.Append(buf, fmt.Sprintf("%s%s", sep, namePented.String()), 256)
		}
		sep := ""
		if buf != "" {
			sep = " "
		}
		buf = qtext.Append(buf, fmt.Sprintf("%s%s", sep, name), 256)
		c.teamVars.pointName = qtext.Truncate(buf, 32)
		c.teamVars.pointLoc = qtext.Truncate(c.locationName(beststate.Origin), maxLocName)

		if teammate && !eyes {
			c.teamVars.pointType = pointTeammate
		} else {
			c.teamVars.pointType = pointEnemy
		}
	} else if best >= 0 {
		var p string

		if bestitem.cvar == nil {
			// armors are special
			switch bestent.SkinNum {
			case 0:
				p = nameGA.String()
			case 1:
				p = nameYA.String()
			default:
				p = nameRA.String()
			}
		} else {
			p = bestitem.cvar.String()
		}

		if bestitem.flag&(itemPowerups|itemFlag) != 0 {
			c.teamVars.pointType = pointPowerup
		} else {
			c.teamVars.pointType = pointItem
		}
		c.teamVars.pointName = qtext.Truncate(p, 32)
		c.teamVars.pointLoc = qtext.Truncate(c.locationName(bestent.Origin), maxLocName)
	} else {
		nothing()
	}
	c.teamVars.pointTime = c.Session.RealTime
}

func (c *Client) isEyesModel(x int) bool {
	return x != 0 && c.Game.Models[x] != nil && c.Game.Models[x].Hint == model.HintEyes
}

func (c *Client) parseWeaponModel(mod *model.Model) {
	if c.Game.TeamFortress && (c.Game.Spectator == 0 || c.TrackNum() != -1) {
		if mod != nil && c.lastWeaponModel == nil {
			c.execTrigger("f_reloadend")
		} else if mod == nil && c.lastWeaponModel != nil {
			c.execTrigger("f_reloadstart")
		}
	}
	c.lastWeaponModel = mod
}

func (c *Client) statChanged(stat, value int) {
	effects := c.Game.Frames[c.Game.ParseCount&protocol.UpdateMask].Players[c.Game.PlayerNum].effects

	switch stat {
	case protocol.StatHealth:
		if value > 0 {
			if c.teamVars.health <= 0 {
				if c.Game.TeamFortress {
					c.shiftEmpty = colorShift{}
				}
				if c.checkTrigger() {
					c.execTrigger("f_respawn")
				}
			}
			c.teamVars.health = value
			return
		}
		if c.teamVars.health > 0 { // We have just died
			c.teamVars.deathTriggerTime = c.Session.RealTime
			c.teamVars.lastDeathLoc = c.macroLocation()

			c.countNearbyPlayers(true)
			c.teamVars.lastNumEnemies = c.teamVars.numEnemies
			c.teamVars.lastNumFriendlies = c.teamVars.numFriendlies

			if c.checkTrigger() {
				if c.Game.TeamFortress && c.Game.Stats[protocol.StatItems]&(protocol.ItemKey1|protocol.ItemKey2) != 0 {
					c.execTrigger("f_flagdeath")
				} else if effects&(effectFlag1|effectFlag2) != 0 {
					c.execTrigger("f_flagdeath")
				} else {
					c.execTrigger("f_death")
				}
			}
		}
		c.teamVars.health = value
	case protocol.StatItems:
		if value&^c.teamVars.items&(protocol.ItemKey1|protocol.ItemKey2) != 0 {
			if c.Game.TeamFortress && c.Game.Spectator == 0 {
				c.execTookTrigger(nameFlag.String(), itemFlag, c.Game.Frames[c.Game.ValidSequence&protocol.UpdateMask].Players[c.Game.PlayerNum].Origin)
			}
		}
		if c.Game.Spectator == 0 && c.Game.TeamFortress && ^value&c.teamVars.items&(protocol.ItemKey1|protocol.ItemKey2) != 0 {
			c.teamVars.lastDropTime = c.Session.RealTime
			c.teamVars.lastDropLoc = c.macroLocation()
		}
		c.teamVars.oldItems = c.teamVars.items
		c.teamVars.items = value
	case protocol.StatActiveWeapon:
		if c.Game.Stats[protocol.StatActiveWeapon] != c.teamVars.activeWeapon {
			c.execTrigger("f_weaponchange")
			c.teamVars.activeWeapon = c.Game.Stats[protocol.StatActiveWeapon]
		}
	}
	c.teamVars.statFrameCounts[stat] = c.Session.FrameCount
}

/******************************* SOUND TRIGGERS *******************************/

// Find and execute sound triggers. A sound trigger must be terminated by either a CR or LF.
// Returns true if a sound was found and played. The trigger is cut out of the
// message, which comes back as the first result.
func (c *Client) checkSoundTrigger(str string) (string, bool) {
	var i, j, start, length int
	var soundname string

	if soundTrigger.String() == "" {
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

			if strings.IndexByte(soundTrigger.String(), b[j]) != -1 {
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

const maxFilterLength = 4

// returns false if the message shouldn't be printed.
// Matching filters are stripped from the message, which comes back as the first result
func (c *Client) filterMessage(s string) (string, bool) {
	var i, j, length, maxlen int

	if c.numFilters == 0 {
		return s, true
	}

	length = len(s)
	if length < 2 || s[length-1] != '\n' || s[length-2] == '#' {
		return s, true
	}

	maxlen = maxFilterLength + 1
	for i = length - 2; i >= 0 && maxlen > 0; i, maxlen = i-1, maxlen-1 {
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

	for j = 0; j < c.numFilters; j++ {
		if qtext.CompareFold(s[i+1:length-1], c.filterStrings[j]) == 0 {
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

func (c *Client) msgFilterCommand() {
	var argc, i int
	var s string

	if argc = qtext.Argc(); argc == 1 {
		if c.numFilters == 0 {
			console.Printf("No filters defined\n")
			return
		}
		for i = 0; i < c.numFilters; i++ {
			sep := ""
			if i != 0 {
				sep = " "
			}
			console.Printf("%s#%s", sep, c.filterStrings[i])
		}
		console.Printf("\n")
		return
	}

	if argc == 2 && (qtext.Argv(1) == "" || qtext.CompareFold(qtext.Argv(1), "clear") == 0) {
		c.numFilters = 0
		return
	}

	c.numFilters = 0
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
		c.filterStrings[c.numFilters] = qtext.Truncate(s[1:], maxFilterLength+1)
		c.numFilters++
		if c.numFilters >= 8 {
			break
		}
	}
}

// DumpMsgFilters writes the message filters as a command, for the
// configuration file.
func (c *Client) DumpMsgFilters(f io.Writer) {
	var i int

	fmt.Fprintf(f, "filter       ")
	if c.numFilters == 0 {
		fmt.Fprintf(f, "clear")
	}

	for i = 0; i < c.numFilters; i++ {
		fmt.Fprintf(f, "#%s ", c.filterStrings[i])
	}

	fmt.Fprintf(f, "\n")
}

/************************************ INIT ************************************/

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
