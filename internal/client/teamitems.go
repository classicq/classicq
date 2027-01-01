// Copyright (C) 2000-2003 Anton Gavrilov, A Nourai
// Copyright (C) 2005-2012 Mark Olsen
// SPDX-License-Identifier: GPL-2.0-or-later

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
func (tp *Teamplay) WriteFlagCommands(f io.Writer) {
	dumpFlagCommand(f, "tp_pickup   ", tp.pickupFlags, defaultPickupFlags)
	dumpFlagCommand(f, "tp_took     ", tp.tookFlags, defaultTookFlags)
	dumpFlagCommand(f, "tp_point    ", tp.pointFlags, defaultPointFlags)
}

func (tp *Teamplay) flagCommand(flags *int, defaultFlags int) {
	removeFlag := false

	argc := qtext.Argc()
	if argc == 1 {
		var str string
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
		p := qtext.Argv(i)
		if qtext.At(p, 0) == '+' {
			removeFlag = false
			p = p[1:]
		} else if qtext.At(p, 0) == '-' {
			removeFlag = true
			p = p[1:]
		}

		flag := 0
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

		if flags != &tp.pointFlags {
			flag &^= itemSentry | itemDisp | itemPlayers
		}

		if removeFlag {
			*flags &^= flag
		} else {
			*flags |= flag
		}
	}
}

func (tp *Teamplay) tookCommand() {
	tp.flagCommand(&tp.tookFlags, defaultTookFlags)
}

func (tp *Teamplay) pickupCommand() {
	tp.flagCommand(&tp.pickupFlags, defaultPickupFlags)
}

func (tp *Teamplay) pointCommand() {
	tp.flagCommand(&tp.pointFlags, defaultPointFlags)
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

func (tp *Teamplay) findModelNumbers() {
	for i := range protocol.MaxModels {
		tp.modelItems[i] = nil
		s := tp.game.ModelNames[i]
		if s == "" {
			continue
		}
		for j := range numItems {
			if s == items[j].modelName {
				tp.modelItems[i] = &items[j]
			}
		}
	}
}

// on success, result is non-zero
// on failure, result is zero
// for armors, returns skinnum+1 on success
func (tp *Teamplay) findNearestItem(flags int, found **item) int {
	org := tp.game.Frames[tp.game.ValidSequence&protocol.UpdateMask].Players[tp.game.PlayerNum].Origin

	// look in previous frame
	frame := &tp.game.Frames[tp.game.oldValidSequence&protocol.UpdateMask]
	pak := &frame.packetEntities
	var bestDist float32 = 100 * 100
	*found = nil
	var bestEnt *protocol.EntityState
	for i := 0; i < pak.Count; i++ {
		ent := &pak.Entities[i]
		it := tp.modelItems[ent.ModelIndex]
		if it == nil || it.flag&flags == 0 {
			continue
		}

		v := qmath.Sub(ent.Origin, org)
		v = qmath.Add(v, it.offset)
		dist := qmath.Dot(&v, &v)

		if dist <= bestDist {
			bestDist = dist
			bestEnt = ent
			*found = it
		}
	}

	if bestEnt != nil {
		tp.teamVars.nearestItemLoc = qtext.Truncate(tp.locations.name(bestEnt.Origin), maxLocName)
	} else {
		tp.teamVars.nearestItemLoc = ""
	}

	if bestEnt != nil && (*found).flag == itemArmor {
		return bestEnt.SkinNum + 1 // 1 = green, 2 = yellow, 3 = red
	}

	if bestEnt != nil {
		return bestEnt.ModelIndex
	}
	return 0
}

func (tp *Teamplay) macroLastTookOrPointed() string {
	if tp.teamVars.tookTime != 0 && tp.teamVars.tookTime > tp.teamVars.pointTime && tp.session.RealTime-tp.teamVars.tookTime < 5 {
		return tp.macroTookAtLoc()
	} else if tp.teamVars.pointTime != 0 && tp.teamVars.tookTime <= tp.teamVars.pointTime && tp.session.RealTime-tp.teamVars.pointTime < 5 {
		return tp.macroLastPointAtLoc()
	}

	tp.macroBuf = qtext.Snprintf(maxMacroValue, "%s %s %s", nameNothing.String(), nameAt.String(), nameSomeplace.String())

	return tp.macroBuf
}

func (tp *Teamplay) checkTrigger() bool {
	if tp.game.Spectator != 0 {
		return false
	}

	if forceTriggers.Float() != 0 {
		return true
	}

	if tp.game.Teamplay == 0 {
		return false
	}

	count := 0
	myTeam := tp.game.Players[tp.game.PlayerNum].Team
	for i := range protocol.MaxClients {
		player := &tp.game.Players[i]
		if player.Name != "" && player.Spectator == 0 && i != tp.game.PlayerNum && player.Team == myTeam {
			count++
		}
	}

	return count != 0
}

func (tp *Teamplay) execTookTrigger(s string, flag int, org qmath.Vec3) {
	pickupFlagsDMM := tp.pickupFlags
	tookFlagsDMM := tp.tookFlags

	if !tp.game.TeamFortress && tp.game.deathmatch >= 1 && tp.game.deathmatch <= 4 {
		if tp.game.deathmatch == 4 {
			pickupFlagsDMM &^= itemAmmo | itemWeapons
			tookFlagsDMM &^= itemAmmo | itemWeapons
		}
	}
	if (pickupFlagsDMM|tookFlagsDMM)&flag == 0 {
		return
	}

	tp.teamVars.tookTime = tp.session.RealTime
	tp.teamVars.tookName = qtext.Truncate(s, 32)
	tp.teamVars.tookLoc = qtext.Truncate(tp.locations.name(org), maxLocName)

	if tookFlagsDMM&flag != 0 && tp.checkTrigger() {
		tp.triggers.exec("f_took")
	}
}

func (tp *Teamplay) watchPlayerInfo(oldState, state *PlayerState, info *Player) {
	if state.effects&(effectBlue|effectRed) != oldState.effects&(effectBlue|effectRed) {
		tp.skins.calculateSkin(uint(tp.game.slotOf(info)))
	}

	if tp.game.Spectator == 0 && tp.game.Teamplay != 0 && info.Team != tp.game.playerTeam() {
		eyes := state.ModelIndex != 0 && tp.game.Models[state.ModelIndex] != nil && tp.game.Models[state.ModelIndex].Hint == model.HintEyes

		if state.effects&(effectBlue|effectRed) != 0 || eyes {
			tp.teamVars.enemyPowerups = 0
			tp.teamVars.enemyPowerupsTime = tp.session.RealTime

			if state.effects&effectBlue != 0 {
				tp.teamVars.enemyPowerups |= seenQuad
			}
			if state.effects&effectRed != 0 {
				tp.teamVars.enemyPowerups |= seenPent
			}
			if eyes {
				tp.teamVars.enemyPowerups |= seenRing
			}
		}
	}
	if tp.game.Spectator == 0 && !tp.game.TeamFortress && tp.game.slotOf(info) == tp.game.PlayerNum {
		if state.effects&(effectFlag1|effectFlag2) != 0 && oldState.effects&(effectFlag1|effectFlag2) == 0 {
			tp.execTookTrigger(nameFlag.String(), itemFlag, tp.game.Frames[tp.game.ValidSequence&protocol.UpdateMask].Players[tp.game.PlayerNum].Origin)
		} else if state.effects&(effectFlag1|effectFlag2) == 0 && oldState.effects&(effectFlag1|effectFlag2) != 0 {
			tp.teamVars.lastDropTime = tp.session.RealTime
			tp.teamVars.lastDropLoc = tp.macroLocation()
		}
	}
}

func (tp *Teamplay) checkPickupSound(s string, org qmath.Vec3) {
	if tp.game.Spectator != 0 {
		return
	}

	switch {
	case s == "items/damage.wav":
		tp.execTookTrigger(nameQuad.String(), itemQuad, org)
		return
	case s == "items/protect.wav":
		tp.execTookTrigger(namePent.String(), itemPent, org)
		return
	case s == "items/inv1.wav":
		tp.execTookTrigger(nameRing.String(), itemRing, org)
		return
	case s == "items/suit.wav":
		tp.execTookTrigger(nameSuit.String(), itemSuit, org)
		return
	case s == "items/health1.wav" || s == "items/r_item1.wav":
		tp.execTookTrigger(nameHealth.String(), itemHealth, org)
		return
	case s == "items/r_item2.wav":
		tp.execTookTrigger(nameMH.String(), itemMH, org)
		return
	}

	// more:
	if tp.game.ValidSequence == 0 || tp.game.oldValidSequence == 0 {
		return
	}

	// weapons
	var it *item
	if s == "weapons/pkup.wav" {
		if tp.findNearestItem(itemWeapons, &it) != 0 {
			tp.execTookTrigger(it.cvar.String(), it.flag, org)
		} else if tp.teamVars.statFrameCounts[protocol.StatItems] == tp.session.FrameCount {
			if tp.teamVars.items&^tp.teamVars.oldItems&protocol.ItemLightning != 0 {
				tp.execTookTrigger(nameLG.String(), itemLG, tp.game.simOrigin)
			} else if tp.teamVars.items&^tp.teamVars.oldItems&protocol.ItemRocketLauncher != 0 {
				tp.execTookTrigger(nameRL.String(), itemRL, tp.game.simOrigin)
			} else if tp.teamVars.items&^tp.teamVars.oldItems&protocol.ItemGrenadeLauncher != 0 {
				tp.execTookTrigger(nameGL.String(), itemGL, tp.game.simOrigin)
			} else if tp.teamVars.items&^tp.teamVars.oldItems&protocol.ItemSuperNailgun != 0 {
				tp.execTookTrigger(nameSNG.String(), itemSNG, tp.game.simOrigin)
			} else if tp.teamVars.items&^tp.teamVars.oldItems&protocol.ItemNailgun != 0 {
				tp.execTookTrigger(nameNG.String(), itemNG, tp.game.simOrigin)
			} else if tp.teamVars.items&^tp.teamVars.oldItems&protocol.ItemSuperShotgun != 0 {
				tp.execTookTrigger(nameSSG.String(), itemSSG, tp.game.simOrigin)
			}
		}
		return
	}

	// armor
	if s == "items/armor1.wav" {
		armorUpdated := (tp.teamVars.statFrameCounts[protocol.StatArmor] == tp.session.FrameCount)
		armorType := tp.findNearestItem(itemArmor, &it)
		if armorType == 1 || (armorType == 0 && armorUpdated && tp.game.Stats[protocol.StatArmor] == 100) {
			tp.execTookTrigger(nameGA.String(), itemGA, org)
		} else if armorType == 2 || (armorType == 0 && armorUpdated && tp.game.Stats[protocol.StatArmor] == 150) {
			tp.execTookTrigger(nameYA.String(), itemYA, org)
		} else if armorType == 3 || (armorType == 0 && armorUpdated && tp.game.Stats[protocol.StatArmor] == 200) {
			tp.execTookTrigger(nameRA.String(), itemRA, org)
		}
		return
	}

	// backpack, ammo or runes
	if s == "weapons/lock4.wav" {
		if tp.findNearestItem(itemAmmo|itemPack|itemRunes, &it) == 0 {
			return
		}
		tp.execTookTrigger(it.cvar.String(), it.flag, org)
	}
}

// ItemVis is a thing looked for from the view: the eye, its direction and
// the place of the thing.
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
func (tp *Teamplay) ItemVisible(vis *ItemVis) bool {
	if vis.Dist <= vis.Radius {
		return true
	}

	v := qmath.Neg(vis.Dir)
	v.NormalizeFast()
	end := qmath.MA(vis.EntityOrigin, vis.Radius, v)
	trace := tp.move.TraceLine(&vis.ViewOrigin, &end)
	if trace.Fraction == 1 {
		return true
	}

	end = qmath.MA(vis.EntityOrigin, vis.Radius, vis.Right)
	v = qmath.Sub(vis.ViewOrigin, end)
	v.NormalizeFast()
	end = qmath.MA(end, vis.Radius, v)
	trace = tp.move.TraceLine(&vis.ViewOrigin, &end)
	if trace.Fraction == 1 {
		return true
	}

	end = qmath.MA(vis.EntityOrigin, -vis.Radius, vis.Right)
	v = qmath.Sub(vis.ViewOrigin, end)
	v.NormalizeFast()
	end = qmath.MA(end, vis.Radius, v)
	trace = tp.move.TraceLine(&vis.ViewOrigin, &end)
	if trace.Fraction == 1 {
		return true
	}

	end = qmath.MA(vis.EntityOrigin, vis.Radius, vis.Up)
	v = qmath.Sub(vis.ViewOrigin, end)
	v.NormalizeFast()
	end = qmath.MA(end, vis.Radius, v)
	trace = tp.move.TraceLine(&vis.ViewOrigin, &end)
	if trace.Fraction == 1 {
		return true
	}

	// use half the radius, otherwise it's possible to see through floor in some places
	end = qmath.MA(vis.EntityOrigin, -vis.Radius/2, vis.Up)
	v = qmath.Sub(vis.ViewOrigin, end)
	v.NormalizeFast()
	end = qmath.MA(end, vis.Radius, v)
	trace = tp.move.TraceLine(&vis.ViewOrigin, &end)
	return trace.Fraction == 1
}

func rankPoint(visItem *ItemVis) float32 {
	if visItem.Dist < 10 {
		return -1
	}

	v2 := qmath.Scale(visItem.Forward, visItem.Dist)
	v3 := qmath.Sub(v2, visItem.Dir)
	miss := v3.Length()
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

func (tp *Teamplay) findPoint() {
	var best, rank float32 = -1, 0

	if tp.teamVars.pointTime == tp.session.RealTime {
		return
	}

	nothing := func() {
		tp.teamVars.pointName = qtext.Truncate(nameNothing.String(), 32)
		tp.teamVars.pointLoc = ""
		tp.teamVars.pointType = pointItem
	}

	if tp.game.ValidSequence == 0 {
		nothing()
		tp.teamVars.pointTime = tp.session.RealTime
		return
	}

	var ang qmath.Vec3
	ang[0] = tp.game.viewAngles[0]
	ang[1] = tp.game.viewAngles[1]
	ang[2] = 0
	var visItem ItemVis
	qmath.AngleVectors(ang, &visItem.Forward, &visItem.Right, &visItem.Up)
	visItem.ViewOrigin = tp.game.simOrigin
	var height float32
	if viewHeight.Float() != 0 {
		height = qtext.Bound(-7, viewHeight.Float(), 4)
	}
	visItem.ViewOrigin[2] += 22 + height

	pointFlagsDMM := tp.pointFlags
	if !tp.game.TeamFortress && tp.game.deathmatch >= 1 && tp.game.deathmatch <= 4 {
		if tp.game.deathmatch == 4 {
			pointFlagsDMM &^= itemAmmo
		}
		if tp.game.deathmatch != 1 {
			pointFlagsDMM &^= itemWeapons
		}
	}

	pak := &tp.game.Frames[tp.game.ValidSequence&protocol.UpdateMask].packetEntities
	var bestEnt *protocol.EntityState
	var bestItem *item
	for i := 0; i < pak.Count; i++ {
		ent := &pak.Entities[i]
		it := tp.modelItems[ent.ModelIndex]
		if it == nil || it.flag&pointFlagsDMM == 0 {
			continue
		}
		// special check for armors: green needs all three flags and yellow
		// the last two
		if it.flag == (itemRA | itemYA | itemGA) {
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

		visItem.EntityOrigin = qmath.Add(ent.Origin, it.offset)
		visItem.Dir = qmath.Sub(visItem.EntityOrigin, visItem.ViewOrigin)
		visItem.Dist = qmath.Dot(&visItem.Dir, &visItem.Forward)
		if ent.Effects&(effectBlue|effectRed|effectDimLight|effectBrightLight) != 0 {
			visItem.Radius = 200
		} else {
			visItem.Radius = it.radius
		}

		if rank = rankPoint(&visItem); rank < 0 {
			continue
		}

		// check if we can actually see the object
		if (rank < best || best < 0) && tp.ItemVisible(&visItem) {
			best = rank
			bestEnt = ent
			bestItem = it
		}
	}

	var bestState *PlayerState
	var bestInfo *Player
	for j := range protocol.MaxClients {
		state := &tp.game.Frames[tp.game.ParseCount&protocol.UpdateMask].Players[j]
		info := &tp.game.Players[j]
		if state.MessageNum != tp.game.ParseCount || j == tp.game.PlayerNum || info.Spectator != 0 {
			continue
		}

		if (state.ModelIndex == tp.modelIndices[ModelPlayer] && IsDead(state.Frame)) ||
			state.ModelIndex == tp.modelIndices[ModelHPlayer] {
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
		if (rank < best || best < 0) && tp.ItemVisible(&visItem) {
			if tp.isEyesModel(state.ModelIndex) {
				if pointFlagsDMM&itemEyes == 0 {
					continue
				}
			} else {
				if tp.game.Teamplay != 0 && info.Team == tp.game.playerTeam() {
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
		var teammate bool
		var name string

		eyes := bestState.ModelIndex != 0 && tp.game.Models[bestState.ModelIndex] != nil &&
			tp.game.Models[bestState.ModelIndex].Hint == model.HintEyes
		if tp.game.TeamFortress {
			teammate = tp.game.TFColorToTeam(int(bestInfo.RealBottomColor)) == tp.game.playerTeam()

			if eyes {
				name = nameEyes.String() // duck on 2night2
			} else if tp.game.Spectator != 0 {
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
				name = fmt.Sprintf("%s%s%s", name, sep, tp.skinToTFSkin(bestInfo.userInfo.Value("skin")))
			}
		} else {
			teammate = (tp.game.Teamplay != 0 && bestInfo.Team == tp.game.playerTeam())

			if eyes {
				name = nameEyes.String()
			} else if tp.game.Spectator != 0 || (teammate && nameTeammate.String() == "") {
				name = bestInfo.Name
			} else if teammate {
				name = nameTeammate.String()
			} else {
				name = nameEnemy.String()
			}
		}
		var buf string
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
		tp.teamVars.pointName = qtext.Truncate(buf, 32)
		tp.teamVars.pointLoc = qtext.Truncate(tp.locations.name(bestState.Origin), maxLocName)

		if teammate && !eyes {
			tp.teamVars.pointType = pointTeammate
		} else {
			tp.teamVars.pointType = pointEnemy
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
			tp.teamVars.pointType = pointPowerup
		} else {
			tp.teamVars.pointType = pointItem
		}
		tp.teamVars.pointName = qtext.Truncate(p, 32)
		tp.teamVars.pointLoc = qtext.Truncate(tp.locations.name(bestEnt.Origin), maxLocName)
	} else {
		nothing()
	}
	tp.teamVars.pointTime = tp.session.RealTime
}

func (tp *Teamplay) isEyesModel(x int) bool {
	return x != 0 && tp.game.Models[x] != nil && tp.game.Models[x].Hint == model.HintEyes
}

func (tp *Teamplay) parseWeaponModel(mod *model.Model) {
	if tp.game.TeamFortress && (tp.game.Spectator == 0 || tp.camera.TrackNum() != -1) {
		if mod != nil && tp.lastWeaponModel == nil {
			tp.triggers.exec("f_reloadend")
		} else if mod == nil && tp.lastWeaponModel != nil {
			tp.triggers.exec("f_reloadstart")
		}
	}
	tp.lastWeaponModel = mod
}

func (tp *Teamplay) statChanged(stat, value int) {
	effects := tp.game.Frames[tp.game.ParseCount&protocol.UpdateMask].Players[tp.game.PlayerNum].effects

	switch stat {
	case protocol.StatHealth:
		if value > 0 {
			if tp.teamVars.health <= 0 {
				if tp.game.TeamFortress {
					*tp.shiftEmpty = colorShift{}
				}
				if tp.checkTrigger() {
					tp.triggers.exec("f_respawn")
				}
			}
			tp.teamVars.health = value
			return
		}
		if tp.teamVars.health > 0 { // We have just died
			tp.teamVars.deathTriggerTime = tp.session.RealTime
			tp.teamVars.lastDeathLoc = tp.macroLocation()

			tp.countNearbyPlayers(true)
			tp.teamVars.lastNumEnemies = tp.teamVars.numEnemies
			tp.teamVars.lastNumFriendlies = tp.teamVars.numFriendlies

			if tp.checkTrigger() {
				if tp.game.TeamFortress && tp.game.Stats[protocol.StatItems]&(protocol.ItemKey1|protocol.ItemKey2) != 0 {
					tp.triggers.exec("f_flagdeath")
				} else if effects&(effectFlag1|effectFlag2) != 0 {
					tp.triggers.exec("f_flagdeath")
				} else {
					tp.triggers.exec("f_death")
				}
			}
		}
		tp.teamVars.health = value
	case protocol.StatItems:
		if value&^tp.teamVars.items&(protocol.ItemKey1|protocol.ItemKey2) != 0 {
			if tp.game.TeamFortress && tp.game.Spectator == 0 {
				tp.execTookTrigger(nameFlag.String(), itemFlag, tp.game.Frames[tp.game.ValidSequence&protocol.UpdateMask].Players[tp.game.PlayerNum].Origin)
			}
		}
		if tp.game.Spectator == 0 && tp.game.TeamFortress && ^value&tp.teamVars.items&(protocol.ItemKey1|protocol.ItemKey2) != 0 {
			tp.teamVars.lastDropTime = tp.session.RealTime
			tp.teamVars.lastDropLoc = tp.macroLocation()
		}
		tp.teamVars.oldItems = tp.teamVars.items
		tp.teamVars.items = value
	case protocol.StatActiveWeapon:
		if tp.game.Stats[protocol.StatActiveWeapon] != tp.teamVars.activeWeapon {
			tp.triggers.exec("f_weaponchange")
			tp.teamVars.activeWeapon = tp.game.Stats[protocol.StatActiveWeapon]
		}
	}
	tp.teamVars.statFrameCounts[stat] = tp.session.FrameCount
}
