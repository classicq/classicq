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

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
)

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
	for i := range numItemFlags {
		if flags&(1<<i) != 0 {
			fmt.Fprintf(f, "%s ", pickupNames[i])
		}
	}
	fmt.Fprintf(f, "\n")
}

// WriteFlagCommands writes the tp_pickup, tp_took and tp_point settings as
// commands, for the configuration file.
func (c *Client) WriteFlagCommands(f io.Writer) {
	dumpFlagCommand(f, "tp_pickup   ", c.pickupFlags, defaultPickupFlags)
	dumpFlagCommand(f, "tp_took     ", c.tookFlags, defaultTookFlags)
	dumpFlagCommand(f, "tp_point    ", c.pointFlags, defaultPointFlags)
}

func (c *Client) flagCommand(flags *int, defaultFlags int) {
	var argc, flag int
	var p, str string
	removeFlag := false

	argc = qtext.Argc()
	if argc == 1 {
		if *flags == 0 {
			str = "none"
		}
		for i := range numItemFlags {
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

	for i := 1; i < argc; i++ {
		p = qtext.Argv(i)
		if qtext.At(p, 0) == '+' {
			removeFlag = false
			p = p[1:]
		} else if qtext.At(p, 0) == '-' {
			removeFlag = true
			p = p[1:]
		}

		flag = 0
		for j := range numItemFlags {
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
				flag = defaultFlags
			} else if qtext.CompareFold(p, "all") == 0 {
				flag = (1 << numItemFlags) - 1
			}
		}

		if flags != &c.pointFlags {
			flag &^= itemSentry | itemDisp | itemPlayers
		}

		if removeFlag {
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
	var s string

	for i := range protocol.MaxModels {
		c.modelItems[i] = nil
		s = c.Game.ModelNames[i]
		if s == "" {
			continue
		}
		for j := range numItems {
			if s == items[j].modelName {
				c.modelItems[i] = &items[j]
			}
		}
	}
}

// on success, result is non-zero
// on failure, result is zero
// for armors, returns skinnum+1 on success
func (c *Client) findNearestItem(flags int, found **item) int {
	var frame *Frame
	var pak *protocol.PacketEntities
	var ent, bestEnt *protocol.EntityState
	var bestDist, dist float32
	var org, v qmath.Vec3
	var item *item

	org = c.Game.Frames[c.Game.ValidSequence&protocol.UpdateMask].Players[c.Game.PlayerNum].Origin

	// look in previous frame
	frame = &c.Game.Frames[c.Game.oldValidSequence&protocol.UpdateMask]
	pak = &frame.packetEntities
	bestDist = 100 * 100
	*found = nil
	for i := 0; i < pak.Count; i++ {
		ent = &pak.Entities[i]
		item = c.modelItems[ent.ModelIndex]
		if item == nil || item.flag&flags == 0 {
			continue
		}

		v = qmath.Sub(ent.Origin, org)
		v = qmath.Add(v, item.offset)
		dist = qmath.Dot(&v, &v)

		if dist <= bestDist {
			bestDist = dist
			bestEnt = ent
			*found = item
		}
	}

	if bestEnt != nil {
		c.teamVars.nearestItemLoc = qtext.Truncate(c.locationName(bestEnt.Origin), maxLocName)
	} else {
		c.teamVars.nearestItemLoc = ""
	}

	if bestEnt != nil && (*found).flag == itemArmor {
		return bestEnt.SkinNum + 1 // 1 = green, 2 = yellow, 3 = red
	}

	if bestEnt != nil {
		return bestEnt.ModelIndex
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
	var count int
	var player *Player
	var myTeam string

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
	myTeam = c.Game.Players[c.Game.PlayerNum].Team
	for i := range protocol.MaxClients {
		player = &c.Game.Players[i]
		if player.Name != "" && player.Spectator == 0 && i != c.Game.PlayerNum && player.Team == myTeam {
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

func (c *Client) watchPlayerInfo(oldState, state *PlayerState, info *Player) {
	if state.effects&(effectBlue|effectRed) != oldState.effects&(effectBlue|effectRed) {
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
		if state.effects&(effectFlag1|effectFlag2) != 0 && oldState.effects&(effectFlag1|effectFlag2) == 0 {
			c.execTookTrigger(nameFlag.String(), itemFlag, c.Game.Frames[c.Game.ValidSequence&protocol.UpdateMask].Players[c.Game.PlayerNum].Origin)
		} else if state.effects&(effectFlag1|effectFlag2) == 0 && oldState.effects&(effectFlag1|effectFlag2) != 0 {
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
		var armorType int

		armorUpdated = (c.teamVars.statFrameCounts[protocol.StatArmor] == c.Session.FrameCount)
		armorType = c.findNearestItem(itemArmor, &item)
		if armorType == 1 || (armorType == 0 && armorUpdated && c.Game.Stats[protocol.StatArmor] == 100) {
			c.execTookTrigger(nameGA.String(), itemGA, org)
		} else if armorType == 2 || (armorType == 0 && armorUpdated && c.Game.Stats[protocol.StatArmor] == 150) {
			c.execTookTrigger(nameYA.String(), itemYA, org)
		} else if armorType == 3 || (armorType == 0 && armorUpdated && c.Game.Stats[protocol.StatArmor] == 200) {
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
func (c *Client) ItemVisible(item *ItemVis) bool {
	var end, v qmath.Vec3

	if item.Dist <= item.Radius {
		return true
	}

	v = qmath.Neg(item.Dir)
	v.NormalizeFast()
	end = qmath.MA(item.EntityOrigin, item.Radius, v)
	trace := c.moveState.TraceLine(&item.ViewOrigin, &end)
	if trace.Fraction == 1 {
		return true
	}

	end = qmath.MA(item.EntityOrigin, item.Radius, item.Right)
	v = qmath.Sub(item.ViewOrigin, end)
	v.NormalizeFast()
	end = qmath.MA(end, item.Radius, v)
	trace = c.moveState.TraceLine(&item.ViewOrigin, &end)
	if trace.Fraction == 1 {
		return true
	}

	end = qmath.MA(item.EntityOrigin, -item.Radius, item.Right)
	v = qmath.Sub(item.ViewOrigin, end)
	v.NormalizeFast()
	end = qmath.MA(end, item.Radius, v)
	trace = c.moveState.TraceLine(&item.ViewOrigin, &end)
	if trace.Fraction == 1 {
		return true
	}

	end = qmath.MA(item.EntityOrigin, item.Radius, item.Up)
	v = qmath.Sub(item.ViewOrigin, end)
	v.NormalizeFast()
	end = qmath.MA(end, item.Radius, v)
	trace = c.moveState.TraceLine(&item.ViewOrigin, &end)
	if trace.Fraction == 1 {
		return true
	}

	// use half the radius, otherwise it's possible to see through floor in some places
	end = qmath.MA(item.EntityOrigin, -item.Radius/2, item.Up)
	v = qmath.Sub(item.ViewOrigin, end)
	v.NormalizeFast()
	end = qmath.MA(end, item.Radius, v)
	trace = c.moveState.TraceLine(&item.ViewOrigin, &end)
	return trace.Fraction == 1
}

func rankPoint(visItem *ItemVis) float32 {
	var v2, v3 qmath.Vec3
	var miss float32

	if visItem.Dist < 10 {
		return -1
	}

	v2 = qmath.Scale(visItem.Forward, visItem.Dist)
	v3 = qmath.Sub(v2, visItem.Dir)
	miss = v3.Length()
	if miss > 300 {
		return -1
	}
	if float64(miss) > float64(visItem.Dist)*1.7 {
		return -1 // over 60 degrees off
	}

	if visItem.Dist < 3000.0/8.0 {
		return float32(float64(miss) * (float64(visItem.Dist)*8.0*float64(float32(0.0002)) + float64(float32(0.3))))
	}
	return miss
}

func (c *Client) findPoint() {
	var pak *protocol.PacketEntities
	var ent *protocol.EntityState
	var pointFlagsDMM int
	var best, rank float32 = -1, 0
	var bestEnt *protocol.EntityState
	var ang qmath.Vec3
	var item, bestItem *item
	var state, bestState *PlayerState
	var info, bestInfo *Player
	var visItem ItemVis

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
	qmath.AngleVectors(ang, &visItem.Forward, &visItem.Right, &visItem.Up)
	visItem.ViewOrigin = c.Game.simOrigin
	var height float32
	if viewHeight.Float() != 0 {
		height = qtext.Bound(-7, viewHeight.Float(), 4)
	}
	visItem.ViewOrigin[2] += 22 + height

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
	for i := 0; i < pak.Count; i++ {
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

		visItem.EntityOrigin = qmath.Add(ent.Origin, item.offset)
		visItem.Dir = qmath.Sub(visItem.EntityOrigin, visItem.ViewOrigin)
		visItem.Dist = qmath.Dot(&visItem.Dir, &visItem.Forward)
		if ent.Effects&(effectBlue|effectRed|effectDimLight|effectBrightLight) != 0 {
			visItem.Radius = 200
		} else {
			visItem.Radius = item.radius
		}

		if rank = rankPoint(&visItem); rank < 0 {
			continue
		}

		// check if we can actually see the object
		if (rank < best || best < 0) && c.ItemVisible(&visItem) {
			best = rank
			bestEnt = ent
			bestItem = item
		}
	}

	for j := range protocol.MaxClients {
		state = &c.Game.Frames[c.Game.ParseCount&protocol.UpdateMask].Players[j]
		info = &c.Game.Players[j]
		if state.MessageNum != c.Game.ParseCount || j == c.Game.PlayerNum || info.Spectator != 0 {
			continue
		}

		if (state.ModelIndex == c.ModelIndices[ModelPlayer] && IsDead(state.Frame)) ||
			state.ModelIndex == c.ModelIndices[ModelHPlayer] {
			continue
		}

		visItem.EntityOrigin = state.Origin
		visItem.EntityOrigin[2] += 30
		visItem.Dir = qmath.Sub(visItem.EntityOrigin, visItem.ViewOrigin)
		visItem.Dist = qmath.Dot(&visItem.Dir, &visItem.Forward)
		if state.effects&(effectBlue|effectRed|effectDimLight|effectBrightLight) != 0 {
			visItem.Radius = 200
		} else {
			visItem.Radius = 27
		}

		if rank = rankPoint(&visItem); rank < 0 {
			continue
		}

		// check if we can actually see the object
		if (rank < best || best < 0) && c.ItemVisible(&visItem) {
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
			bestInfo = info
			bestState = state
		}
	}

	if best >= 0 && bestInfo != nil {
		var teammate, eyes bool
		var name, buf string

		eyes = bestState.ModelIndex != 0 && c.Game.Models[bestState.ModelIndex] != nil &&
			c.Game.Models[bestState.ModelIndex].Hint == model.HintEyes
		if c.Game.TeamFortress {
			teammate = c.TFColorToTeam(int(bestInfo.RealBottomColor)) == c.playerTeam()

			if eyes {
				name = nameEyes.String() // duck on 2night2
			} else if c.Game.Spectator != 0 {
				name = bestInfo.Name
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
				name = fmt.Sprintf("%s%s%s", name, sep, c.skinToTFSkin(bestInfo.userInfo.Value("skin")))
			}
		} else {
			teammate = (c.Game.Teamplay != 0 && bestInfo.Team == c.playerTeam())

			if eyes {
				name = nameEyes.String()
			} else if c.Game.Spectator != 0 || (teammate && nameTeammate.String() == "") {
				name = bestInfo.Name
			} else if teammate {
				name = nameTeammate.String()
			} else {
				name = nameEnemy.String()
			}
		}
		if bestState.effects&effectBlue != 0 {
			buf = qtext.Append(buf, nameQuaded.String(), 256)
		}
		if bestState.effects&effectRed != 0 {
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
		c.teamVars.pointLoc = qtext.Truncate(c.locationName(bestState.Origin), maxLocName)

		if teammate && !eyes {
			c.teamVars.pointType = pointTeammate
		} else {
			c.teamVars.pointType = pointEnemy
		}
	} else if best >= 0 {
		var p string

		if bestItem.cvar == nil {
			// armors are special
			switch bestEnt.SkinNum {
			case 0:
				p = nameGA.String()
			case 1:
				p = nameYA.String()
			default:
				p = nameRA.String()
			}
		} else {
			p = bestItem.cvar.String()
		}

		if bestItem.flag&(itemPowerups|itemFlag) != 0 {
			c.teamVars.pointType = pointPowerup
		} else {
			c.teamVars.pointType = pointItem
		}
		c.teamVars.pointName = qtext.Truncate(p, 32)
		c.teamVars.pointLoc = qtext.Truncate(c.locationName(bestEnt.Origin), maxLocName)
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
