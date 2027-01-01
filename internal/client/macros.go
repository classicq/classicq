// Copyright (C) 2000-2003 Anton Gavrilov, A Nourai
// Copyright (C) 2005-2012 Mark Olsen
// SPDX-License-Identifier: GPL-2.0-or-later

package client

import (
	"fmt"
	"time"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
)

const maxMacroValue = 256

// the "separator, then the name" step the item macros repeat
func (tp *Teamplay) macroAppend(name string) {
	if tp.macroBuf != "" {
		tp.macroBuf = qtext.Append(tp.macroBuf, nameSeparator.String(), maxMacroValue)
	}
	tp.macroBuf = qtext.Append(tp.macroBuf, name, maxMacroValue)
}

func macroQuote() string {
	return "\""
}

func (tp *Teamplay) macroLatency() string {
	tp.macroBuf = qtext.Snprintf(maxMacroValue, "%d", qmath.Rint(float64(tp.session.latency*1000)))
	return tp.macroBuf
}

func (tp *Teamplay) macroHealth() string {
	tp.macroBuf = qtext.Snprintf(maxMacroValue, "%d", tp.game.Stats[protocol.StatHealth])
	return tp.macroBuf
}

func (tp *Teamplay) macroArmor() string {
	tp.macroBuf = qtext.Snprintf(maxMacroValue, "%d", tp.game.Stats[protocol.StatArmor])
	return tp.macroBuf
}

func (tp *Teamplay) macroShells() string {
	tp.macroBuf = qtext.Snprintf(maxMacroValue, "%d", tp.game.Stats[protocol.StatShells])
	return tp.macroBuf
}

func (tp *Teamplay) macroNails() string {
	tp.macroBuf = qtext.Snprintf(maxMacroValue, "%d", tp.game.Stats[protocol.StatNails])
	return tp.macroBuf
}

func (tp *Teamplay) macroRockets() string {
	tp.macroBuf = qtext.Snprintf(maxMacroValue, "%d", tp.game.Stats[protocol.StatRockets])
	return tp.macroBuf
}

func (tp *Teamplay) macroCells() string {
	tp.macroBuf = qtext.Snprintf(maxMacroValue, "%d", tp.game.Stats[protocol.StatCells])
	return tp.macroBuf
}

func (tp *Teamplay) macroAmmo() string {
	tp.macroBuf = qtext.Snprintf(maxMacroValue, "%d", tp.game.Stats[protocol.StatAmmo])
	return tp.macroBuf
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

func (tp *Teamplay) macroWeapon() string {
	return weaponNumToString(tp.game.Stats[protocol.StatActiveWeapon])
}

func (tp *Teamplay) macroWeaponAndAmmo() string {
	weapon := tp.macroWeapon()
	tp.macroBuf = qtext.Snprintf(maxMacroValue, "%s:%s", weapon, tp.macroAmmo())
	return tp.macroBuf
}

func (tp *Teamplay) macroWeaponNum() string {
	switch tp.game.Stats[protocol.StatActiveWeapon] {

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

func (tp *Teamplay) bestWeapon() int {
	t := []string{weaponOrder.String(), "78654321"}

	for _, s := range t {
		for i := 0; i < len(s); i++ {
			switch s[i] {
			case '1':
				if tp.game.Stats[protocol.StatItems]&protocol.ItemAxe != 0 {
					return protocol.ItemAxe
				}
			case '2':
				if tp.game.Stats[protocol.StatItems]&protocol.ItemShotgun != 0 {
					return protocol.ItemShotgun
				}
			case '3':
				if tp.game.Stats[protocol.StatItems]&protocol.ItemSuperShotgun != 0 {
					return protocol.ItemSuperShotgun
				}
			case '4':
				if tp.game.Stats[protocol.StatItems]&protocol.ItemNailgun != 0 {
					return protocol.ItemNailgun
				}
			case '5':
				if tp.game.Stats[protocol.StatItems]&protocol.ItemSuperNailgun != 0 {
					return protocol.ItemSuperNailgun
				}
			case '6':
				if tp.game.Stats[protocol.StatItems]&protocol.ItemGrenadeLauncher != 0 {
					return protocol.ItemGrenadeLauncher
				}
			case '7':
				if tp.game.Stats[protocol.StatItems]&protocol.ItemRocketLauncher != 0 {
					return protocol.ItemRocketLauncher
				}
			case '8':
				if tp.game.Stats[protocol.StatItems]&protocol.ItemLightning != 0 {
					return protocol.ItemLightning
				}
			}
		}
	}
	return 0
}

func (tp *Teamplay) macroBestWeapon() string {
	switch tp.bestWeapon() {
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

func (tp *Teamplay) macroBestAmmo() string {
	switch tp.bestWeapon() {
	case protocol.ItemShotgun, protocol.ItemSuperShotgun:
		tp.macroBuf = qtext.Snprintf(maxMacroValue, "%d", tp.game.Stats[protocol.StatShells])
		return tp.macroBuf

	case protocol.ItemNailgun, protocol.ItemSuperNailgun:
		tp.macroBuf = qtext.Snprintf(maxMacroValue, "%d", tp.game.Stats[protocol.StatNails])
		return tp.macroBuf

	case protocol.ItemGrenadeLauncher, protocol.ItemRocketLauncher:
		tp.macroBuf = qtext.Snprintf(maxMacroValue, "%d", tp.game.Stats[protocol.StatRockets])
		return tp.macroBuf

	case protocol.ItemLightning:
		tp.macroBuf = qtext.Snprintf(maxMacroValue, "%d", tp.game.Stats[protocol.StatCells])
		return tp.macroBuf

	default:
		return "0"
	}
}

// needed for %b parsing
func (tp *Teamplay) macroBestWeaponAndAmmo() string {
	weapon := tp.macroBestWeapon()
	tp.macroBuf = qtext.Snprintf(maxMacroValue, "%s:%s", weapon, tp.macroBestAmmo())
	return tp.macroBuf
}

func (tp *Teamplay) macroArmorType() string {
	if tp.game.Stats[protocol.StatItems]&protocol.ItemArmor1 != 0 {
		return nameArmorTypeGA.String()
	} else if tp.game.Stats[protocol.StatItems]&protocol.ItemArmor2 != 0 {
		return nameArmorTypeYA.String()
	} else if tp.game.Stats[protocol.StatItems]&protocol.ItemArmor3 != 0 {
		return nameArmorTypeRA.String()
	} else {
		return nameNone.String()
	}
}

func (tp *Teamplay) macroPowerups() string {
	tp.macroBuf = ""

	if tp.game.Stats[protocol.StatItems]&protocol.ItemQuad != 0 {
		tp.macroBuf = qtext.Truncate(nameQuad.String(), maxMacroValue)
	}

	if tp.game.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		tp.macroAppend(namePent.String())
	}

	if tp.game.Stats[protocol.StatItems]&protocol.ItemInvisibility != 0 {
		tp.macroAppend(nameRing.String())
	}

	effects := tp.game.Frames[tp.game.ParseCount&protocol.UpdateMask].Players[tp.game.PlayerNum].effects
	if effects&(effectFlag1|effectFlag2) != 0 /* CTF */ ||
		(tp.game.TeamFortress && tp.game.Stats[protocol.StatItems]&(protocol.ItemKey1|protocol.ItemKey2) != 0) /* TF */ {
		tp.macroAppend(nameFlag.String())
	}

	if tp.macroBuf == "" {
		tp.macroBuf = qtext.Truncate(nameNone.String(), maxMacroValue)
	}

	return tp.macroBuf
}

func (tp *Teamplay) macroLocation() string {
	tp.teamVars.lastReportedLoc = qtext.Truncate(tp.locations.name(tp.game.simOrigin), maxLocName)
	return tp.teamVars.lastReportedLoc
}

func (tp *Teamplay) macroLastDeath() string {
	if tp.teamVars.deathTriggerTime != 0 {
		return tp.teamVars.lastDeathLoc
	}
	return nameSomeplace.String()
}

func (tp *Teamplay) macroLastLocation() string {
	if tp.teamVars.deathTriggerTime != 0 && tp.session.RealTime-tp.teamVars.deathTriggerTime <= 5 {
		tp.teamVars.lastReportedLoc = qtext.Truncate(tp.teamVars.lastDeathLoc, maxLocName)
	} else {
		tp.teamVars.lastReportedLoc = qtext.Truncate(tp.locations.name(tp.game.simOrigin), maxLocName)
	}
	return tp.teamVars.lastReportedLoc
}

func (tp *Teamplay) macroLastReportedLoc() string {
	if tp.teamVars.lastReportedLoc == "" {
		return nameSomeplace.String()
	}
	return tp.teamVars.lastReportedLoc
}

func (tp *Teamplay) macroTime() string {
	tp.macroBuf = time.Now().Format("15:04")
	return tp.macroBuf
}

func (tp *Teamplay) macroDate() string {
	tp.macroBuf = time.Now().Format("02.01.06")
	return tp.macroBuf
}

// returns the last item picked up
func (tp *Teamplay) macroTook() string {
	if tp.teamVars.tookTime == 0 || tp.session.RealTime > tp.teamVars.tookTime+tookExpireTime {
		tp.macroBuf = qtext.Truncate(nameNothing.String(), maxMacroValue)
	} else {
		tp.macroBuf = qtext.Truncate(tp.teamVars.tookName, maxMacroValue)
	}
	return tp.macroBuf
}

// returns location of the last item picked up
func (tp *Teamplay) macroTookLoc() string {
	if tp.teamVars.tookTime == 0 || tp.session.RealTime > tp.teamVars.tookTime+tookExpireTime {
		tp.macroBuf = qtext.Truncate(nameSomeplace.String(), maxMacroValue)
	} else {
		tp.macroBuf = qtext.Truncate(tp.teamVars.tookLoc, maxMacroValue)
	}
	return tp.macroBuf
}

// %i macro - last item picked up in "name at location" style
func (tp *Teamplay) macroTookAtLoc() string {
	if tp.teamVars.tookTime == 0 || tp.session.RealTime > tp.teamVars.tookTime+tookExpireTime {
		tp.macroBuf = qtext.Truncate(nameNothing.String(), maxMacroValue)
	} else {
		tp.macroBuf = qtext.Truncate(fmt.Sprintf("%s %s %s", tp.teamVars.tookName, nameAt.String(), tp.teamVars.tookLoc), maxMacroValue)
	}
	return tp.macroBuf
}

// pointing calculations are CPU expensive and the results are cached
// in teamVars.pointName and pointLoc
func (tp *Teamplay) macroPointName() string {
	tp.findPoint()
	return tp.teamVars.pointName
}

func (tp *Teamplay) macroPointLocation() string {
	tp.findPoint()
	if tp.teamVars.pointLoc != "" {
		return tp.teamVars.pointLoc
	}
	return tp.macroLocation()
}

func (tp *Teamplay) macroLastPointAtLoc() string {
	if tp.teamVars.pointTime == 0 || tp.session.RealTime-tp.teamVars.pointTime > pointExpireTime {
		tp.macroBuf = qtext.Truncate(nameNothing.String(), maxMacroValue)
	} else {
		loc := tp.teamVars.pointLoc
		if loc == "" {
			loc = tp.macroLocation()
		}
		tp.macroBuf = qtext.Snprintf(maxMacroValue, "%s %s %s", tp.teamVars.pointName, nameAt.String(), loc)
	}
	return tp.macroBuf
}

func (tp *Teamplay) macroPointNameAtLocation() string {
	tp.findPoint()
	return tp.macroLastPointAtLoc()
}

func (tp *Teamplay) macroWeapons() string {
	tp.macroBuf = ""

	if tp.game.Stats[protocol.StatItems]&protocol.ItemLightning != 0 {
		tp.macroBuf = qtext.Truncate(nameLG.String(), maxMacroValue)
	}

	if tp.game.Stats[protocol.StatItems]&protocol.ItemRocketLauncher != 0 {
		tp.macroAppend(nameRL.String())
	}
	if tp.game.Stats[protocol.StatItems]&protocol.ItemGrenadeLauncher != 0 {
		tp.macroAppend(nameGL.String())
	}
	if tp.game.Stats[protocol.StatItems]&protocol.ItemSuperNailgun != 0 {
		tp.macroAppend(nameSNG.String())
	}
	if tp.game.Stats[protocol.StatItems]&protocol.ItemNailgun != 0 {
		tp.macroAppend(nameNG.String())
	}
	if tp.game.Stats[protocol.StatItems]&protocol.ItemSuperShotgun != 0 {
		tp.macroAppend(nameSSG.String())
	}
	if tp.game.Stats[protocol.StatItems]&protocol.ItemShotgun != 0 {
		tp.macroAppend(nameSG.String())
	}
	if tp.game.Stats[protocol.StatItems]&protocol.ItemAxe != 0 {
		tp.macroAppend(nameAxe.String())
	}

	if tp.macroBuf == "" {
		tp.macroBuf = qtext.Truncate(nameNone.String(), maxMacroValue)
	}

	return tp.macroBuf
}

func (tp *Teamplay) skinToTFSkin(mySkin string) string {
	if !tp.game.TeamFortress || tp.game.Spectator != 0 || qtext.CompareFoldN(mySkin, "tf_", 3) != 0 {
		tp.macroBuf = qtext.Truncate(mySkin, maxMacroValue)
	} else {
		if qtext.CompareFold(mySkin, "tf_demo") == 0 {
			tp.macroBuf = qtext.Truncate("demoman", maxMacroValue)
		} else if qtext.CompareFold(mySkin, "tf_eng") == 0 {
			tp.macroBuf = qtext.Truncate("engineer", maxMacroValue)
		} else if qtext.CompareFold(mySkin, "tf_snipe") == 0 {
			tp.macroBuf = qtext.Truncate("sniper", maxMacroValue)
		} else if qtext.CompareFold(mySkin, "tf_sold") == 0 {
			tp.macroBuf = qtext.Truncate("soldier", maxMacroValue)
		} else {
			tp.macroBuf = qtext.Truncate(mySkin[3:], maxMacroValue)
		}
	}
	return tp.macroBuf
}

func (tp *Teamplay) macroTFSkin() string {
	return tp.skinToTFSkin(tp.game.Players[tp.game.PlayerNum].userInfo.Value("skin"))
}

func (tp *Teamplay) macroLastDrop() string {
	if tp.teamVars.lastDropTime != 0 {
		return tp.teamVars.lastDropLoc
	} else {
		return nameSomeplace.String()
	}
}

func (tp *Teamplay) macroLastTriggerMatch() string {
	return tp.triggers.lastMatch
}

func (tp *Teamplay) macroLastDropTime() string {
	if tp.teamVars.lastDropTime != 0 {
		tp.macroBuf = qtext.Snprintf(32, "%d", int(tp.session.RealTime-tp.teamVars.lastDropTime))
	} else {
		tp.macroBuf = qtext.Snprintf(32, "%d", -1)
	}
	return tp.macroBuf
}

func (tp *Teamplay) macroNeed() string {
	var weapon int

	tp.macroBuf = ""

	// check armor
	if (tp.game.Stats[protocol.StatItems]&protocol.ItemArmor1 != 0 && float32(tp.game.Stats[protocol.StatArmor]) < needGA.Float()) ||
		(tp.game.Stats[protocol.StatItems]&protocol.ItemArmor2 != 0 && float32(tp.game.Stats[protocol.StatArmor]) < needYA.Float()) ||
		(tp.game.Stats[protocol.StatItems]&protocol.ItemArmor3 != 0 && float32(tp.game.Stats[protocol.StatArmor]) < needRA.Float()) ||
		(tp.game.Stats[protocol.StatItems]&(protocol.ItemArmor1|protocol.ItemArmor2|protocol.ItemArmor3) == 0 &&
			(needGA.Float() != 0 || needYA.Float() != 0 || needRA.Float() != 0)) {
		tp.macroBuf = qtext.Truncate(nameArmor.String(), maxMacroValue)
	}

	// check health
	if needHealth.Float() != 0 && float32(tp.game.Stats[protocol.StatHealth]) < needHealth.Float() {
		tp.macroAppend(nameHealth.String())
	}

	if tp.game.TeamFortress {
		if float32(tp.game.Stats[protocol.StatRockets]) < needRockets.Float() {
			tp.macroAppend(nameRockets.String())
		}
		if float32(tp.game.Stats[protocol.StatShells]) < needShells.Float() {
			tp.macroAppend(nameShells.String())
		}
		if float32(tp.game.Stats[protocol.StatNails]) < needNails.Float() {
			tp.macroAppend(nameNails.String())
		}
		if float32(tp.game.Stats[protocol.StatCells]) < needCells.Float() {
			tp.macroAppend(nameCells.String())
		}
		goto done
	}
	// check weapon
	weapon = 0
	for i := len(needWeapon.String()) - 1; i >= 0; i-- {
		switch needWeapon.String()[i] {
		case '2':
			if tp.game.Stats[protocol.StatItems]&protocol.ItemShotgun != 0 {
				weapon = 2
			}
		case '3':
			if tp.game.Stats[protocol.StatItems]&protocol.ItemSuperShotgun != 0 {
				weapon = 3
			}
		case '4':
			if tp.game.Stats[protocol.StatItems]&protocol.ItemNailgun != 0 {
				weapon = 4
			}
		case '5':
			if tp.game.Stats[protocol.StatItems]&protocol.ItemSuperNailgun != 0 {
				weapon = 5
			}
		case '6':
			if tp.game.Stats[protocol.StatItems]&protocol.ItemGrenadeLauncher != 0 {
				weapon = 6
			}
		case '7':
			if tp.game.Stats[protocol.StatItems]&protocol.ItemRocketLauncher != 0 {
				weapon = 7
			}
		case '8':
			if tp.game.Stats[protocol.StatItems]&protocol.ItemLightning != 0 {
				weapon = 8
			}
		}
		if weapon != 0 {
			break
		}
	}

	if weapon == 0 {
		tp.macroAppend(nameWeapon.String())
	} else {
		if needRL.Float() != 0 && tp.game.Stats[protocol.StatItems]&protocol.ItemRocketLauncher == 0 {
			tp.macroAppend(nameRL.String())
		}

		var needAmmo string
		var haveAmmo bool
		switch weapon {
		case 2, 3:
			if float32(tp.game.Stats[protocol.StatShells]) < needShells.Float() {
				needAmmo = nameShells.String()
				haveAmmo = true
			}
		case 4, 5:
			if float32(tp.game.Stats[protocol.StatNails]) < needNails.Float() {
				needAmmo = nameNails.String()
				haveAmmo = true
			}
		case 6, 7:
			if float32(tp.game.Stats[protocol.StatRockets]) < needRockets.Float() {
				needAmmo = nameRockets.String()
				haveAmmo = true
			}
		case 8:
			if float32(tp.game.Stats[protocol.StatCells]) < needCells.Float() {
				needAmmo = nameCells.String()
				haveAmmo = true
			}
		}

		if haveAmmo {
			tp.macroAppend(needAmmo)
		}
	}

done:
	if tp.macroBuf == "" {
		tp.macroBuf = qtext.Truncate(nameNothing.String(), maxMacroValue)
	}

	return tp.macroBuf
}

func (tp *Teamplay) macroPointLED() string {
	tp.findPoint()

	if tp.teamVars.pointType == pointEnemy {
		return nameStatusRed.String()
	} else if tp.teamVars.pointType == pointTeammate {
		return nameStatusGreen.String()
	} else if tp.teamVars.pointType == pointPowerup {
		return nameStatusYellow.String()
	} else { // pointItem
		return nameStatusBlue.String()
	}
}

func (tp *Teamplay) macroMyStatusLED() string {
	const separator = "/"

	saveNeedRL := needRL.Float()
	saveSeparator := nameSeparator.String()
	needRL.SetFloatRaw(0)
	nameSeparator.SetStringRaw(separator)
	s := tp.macroNeed()
	needRL.SetFloatRaw(saveNeedRL)
	nameSeparator.SetStringRaw(saveSeparator)

	var count int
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
		tp.macroBuf = qtext.Snprintf(maxMacroValue, "%s", nameStatusGreen.String())
	} else if count <= 1 {
		tp.macroBuf = qtext.Snprintf(maxMacroValue, "%s", nameStatusYellow.String())
	} else {
		tp.macroBuf = qtext.Snprintf(maxMacroValue, "%s", nameStatusRed.String())
	}

	return tp.macroBuf
}

func (tp *Teamplay) macroEnemyStatusLED() string {
	tp.countNearbyPlayers(false)
	if tp.teamVars.numEnemies == 0 {
		tp.macroBuf = qtext.Snprintf(maxMacroValue, "\xffl%s\xff", nameStatusGreen.String())
	} else if tp.teamVars.numEnemies <= tp.teamVars.numFriendlies {
		tp.macroBuf = qtext.Snprintf(maxMacroValue, "\xffl%s\xff", nameStatusYellow.String())
	} else {
		tp.macroBuf = qtext.Snprintf(maxMacroValue, "\xffl%s\xff", nameStatusRed.String())
	}

	tp.suppress = true
	return tp.macroBuf
}

const (
	seenPent = 1
	seenQuad = 2
	seenRing = 4
)

func (tp *Teamplay) macroLastSeenPowerup() string {
	if tp.teamVars.enemyPowerupsTime == 0 || tp.session.RealTime-tp.teamVars.enemyPowerupsTime > 5 {
		tp.macroBuf = qtext.Truncate(nameQuad.String(), maxMacroValue)
	} else {
		tp.macroBuf = ""
		if tp.teamVars.enemyPowerups&seenQuad != 0 {
			tp.macroBuf = qtext.Append(tp.macroBuf, nameQuad.String(), maxMacroValue)
		}
		if tp.teamVars.enemyPowerups&seenPent != 0 {
			tp.macroAppend(namePent.String())
		}
		if tp.teamVars.enemyPowerups&seenRing != 0 {
			tp.macroAppend(nameRing.String())
		}
	}
	return tp.macroBuf
}

// suppressMessage trims the "\x7f!<player>\n" marker off buf and reports
// whether the marker names this player.
func (tp *Teamplay) suppressMessage(buf *string) bool {
	length := len(*buf)
	if length < 4 {
		return false
	}

	s := (*buf)[length-4:]

	if s[0] == 0x7F && s[1] == '!' && s[3] == '\n' {
		*buf = (*buf)[:length-4] + "\n"
		return !tp.session.DemoPlayback && tp.game.Spectator == 0 && int(s[2])-'A' == tp.game.PlayerNum
	}

	return false
}

// strips the quotes and the hidden-text markers from buf and prints the
// visible part locally
func (tp *Teamplay) printHiddenMessage(buf *string) {
	b := *buf
	length := len(b)
	if length == 0 {
		return
	}

	team := qtext.CompareFold("say_team", qtext.Argv(0)) == 0

	if length >= 2 && b[0] == '"' && b[length-1] == '"' {
		b = b[1 : length-1]
	}

	var out []byte
	var hide bool
	var dest []byte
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

	if tp.session.DemoPlayback {
		return
	}

	name := tp.game.Players[tp.game.PlayerNum].userInfo.Value("name")
	if len(name) >= 32 {
		name = name[:31]
	}

	var line string
	if team {
		line = qtext.Snprintf(4096, "(%s): %s\n", name, parseFunChars(string(dest), true))
	} else {
		line = qtext.Snprintf(4096, "%s: %s\n", name, parseFunChars(string(dest), true))
	}

	var offset int
	flags := tp.categorizeMessage(line, &offset)

	if flags == 2 {
		tail, ok := tp.filters.filter(line[offset:])
		line = line[:offset] + tail
		if !ok {
			return
		}
	}

	if chatSound.Float() != 0 {
		tp.mixer.StartLocal("misc/talk.wav")
	}

	if noFake.Float() == 1 || (noFake.Float() == 2 && flags != 2) {
		m := []byte(line)
		for i := range m {
			if m[i] == 0x0D || (m[i] == 0x0A && i+1 < len(m)) {
				m[i] = ' '
			}
		}
		line = string(m)
	}

	console.Printf("%s", parseWhiteText(line, team, offset))
}

func (tp *Teamplay) countNearbyPlayers(dead bool) {
	if tp.session.FrameCount == tp.nearbyFrameCount {
		return
	}
	tp.nearbyFrameCount = tp.session.FrameCount

	tp.teamVars.numEnemies = 0
	tp.teamVars.numFriendlies = 0

	if tp.game.Spectator == 0 && !dead {
		tp.teamVars.numFriendlies++
	}

	if tp.game.oldParseCount == 0 || tp.game.ParseCount == 0 || tp.session.State < Active {
		return
	}

	for i := range protocol.MaxClients {
		state := &tp.game.Frames[tp.game.oldParseCount&protocol.UpdateMask].Players[i]
		info := &tp.game.Players[i]
		if i != tp.game.PlayerNum && state.MessageNum == tp.game.oldParseCount && info.Spectator == 0 && !IsDead(state.Frame) {
			if tp.game.Teamplay != 0 && info.Team == tp.game.playerTeam() {
				tp.teamVars.numFriendlies++
			} else {
				tp.teamVars.numEnemies++
			}
		}
	}
}

func (tp *Teamplay) macroCountNearbyEnemyPlayers() string {
	tp.countNearbyPlayers(false)
	tp.macroBuf = fmt.Sprintf("\xffz%d\xff", tp.teamVars.numEnemies)
	tp.suppress = true
	return tp.macroBuf
}

func (tp *Teamplay) macroCountLastNearbyEnemyPlayers() string {
	if tp.teamVars.deathTriggerTime != 0 && tp.session.RealTime-tp.teamVars.deathTriggerTime <= 5 {
		tp.macroBuf = fmt.Sprintf("\xffz%d\xff", tp.teamVars.lastNumEnemies)
	} else {
		tp.countNearbyPlayers(false)
		tp.macroBuf = fmt.Sprintf("\xffz%d\xff", tp.teamVars.numEnemies)
	}
	tp.suppress = true
	return tp.macroBuf
}

func (tp *Teamplay) macroCountNearbyFriendlyPlayers() string {
	tp.countNearbyPlayers(false)
	tp.macroBuf = fmt.Sprintf("\xffz%d\xff", tp.teamVars.numFriendlies)
	tp.suppress = true
	return tp.macroBuf
}

func (tp *Teamplay) macroCountLastNearbyFriendlyPlayers() string {
	if tp.teamVars.deathTriggerTime != 0 && tp.session.RealTime-tp.teamVars.deathTriggerTime <= 5 {
		tp.macroBuf = fmt.Sprintf("\xffz%d\xff", tp.teamVars.lastNumFriendlies)
	} else {
		tp.countNearbyPlayers(false)
		tp.macroBuf = fmt.Sprintf("\xffz%d\xff", tp.teamVars.numFriendlies)
	}
	tp.suppress = true
	return tp.macroBuf
}

// Note: longer macro names like "armortype" must be defined
// _before_ the shorter ones like "armor" to be parsed properly
func (tp *Teamplay) addMacros() {
	cmd.AddMacro("qt", macroQuote)
	cmd.AddMacro("latency", tp.macroLatency)
	cmd.AddMacro("time", tp.macroTime)
	cmd.AddMacro("date", tp.macroDate)

	cmd.AddTeamplayMacro("health", tp.macroHealth)
	cmd.AddTeamplayMacro("armortype", tp.macroArmorType)
	cmd.AddTeamplayMacro("armor", tp.macroArmor)

	cmd.AddTeamplayMacro("shells", tp.macroShells)
	cmd.AddTeamplayMacro("nails", tp.macroNails)
	cmd.AddTeamplayMacro("rockets", tp.macroRockets)
	cmd.AddTeamplayMacro("cells", tp.macroCells)

	cmd.AddMacro("weaponnum", tp.macroWeaponNum)
	cmd.AddTeamplayMacro("weapons", tp.macroWeapons)
	cmd.AddMacro("weapon", tp.macroWeapon)

	cmd.AddTeamplayMacro("ammo", tp.macroAmmo)

	cmd.AddTeamplayMacro("bestweapon", tp.macroBestWeapon)
	cmd.AddTeamplayMacro("bestammo", tp.macroBestAmmo)

	cmd.AddTeamplayMacro("powerups", tp.macroPowerups)

	cmd.AddTeamplayMacro("location", tp.macroLocation)
	cmd.AddTeamplayMacro("deathloc", tp.macroLastDeath)

	cmd.AddTeamplayMacro("tookatloc", tp.macroTookAtLoc)
	cmd.AddTeamplayMacro("tookloc", tp.macroTookLoc)
	cmd.AddTeamplayMacro("took", tp.macroTook)

	cmd.AddTeamplayMacro("pointatloc", tp.macroPointNameAtLocation)
	cmd.AddTeamplayMacro("pointloc", tp.macroPointLocation)
	cmd.AddTeamplayMacro("point", tp.macroPointName)

	cmd.AddTeamplayMacro("need", tp.macroNeed)

	cmd.AddTeamplayMacro("droploc", tp.macroLastDrop)
	cmd.AddTeamplayMacro("droptime", tp.macroLastDropTime)

	cmd.AddMacro("tf_skin", tp.macroTFSkin)

	cmd.AddMacro("triggermatch", tp.macroLastTriggerMatch)

	cmd.AddTeamplayMacro("ledpoint", tp.macroPointLED)
	cmd.AddTeamplayMacro("ledstatus", tp.macroMyStatusLED)
}
