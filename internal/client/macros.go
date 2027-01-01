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
func (c *Client) macroAppend(name string) {
	if c.Teamplay.macroBuf != "" {
		c.Teamplay.macroBuf = qtext.Append(c.Teamplay.macroBuf, nameSeparator.String(), maxMacroValue)
	}
	c.Teamplay.macroBuf = qtext.Append(c.Teamplay.macroBuf, name, maxMacroValue)
}

func macroQuote() string {
	return "\""
}

func (c *Client) macroLatency() string {
	c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "%d", qmath.Rint(float64(c.Session.latency*1000)))
	return c.Teamplay.macroBuf
}

func (c *Client) macroHealth() string {
	c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatHealth])
	return c.Teamplay.macroBuf
}

func (c *Client) macroArmor() string {
	c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatArmor])
	return c.Teamplay.macroBuf
}

func (c *Client) macroShells() string {
	c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatShells])
	return c.Teamplay.macroBuf
}

func (c *Client) macroNails() string {
	c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatNails])
	return c.Teamplay.macroBuf
}

func (c *Client) macroRockets() string {
	c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatRockets])
	return c.Teamplay.macroBuf
}

func (c *Client) macroCells() string {
	c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatCells])
	return c.Teamplay.macroBuf
}

func (c *Client) macroAmmo() string {
	c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatAmmo])
	return c.Teamplay.macroBuf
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
	c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "%s:%s", weapon, c.macroAmmo())
	return c.Teamplay.macroBuf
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
	t := []string{weaponOrder.String(), "78654321"}

	for _, s := range t {
		for i := 0; i < len(s); i++ {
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
		c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatShells])
		return c.Teamplay.macroBuf

	case protocol.ItemNailgun, protocol.ItemSuperNailgun:
		c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatNails])
		return c.Teamplay.macroBuf

	case protocol.ItemGrenadeLauncher, protocol.ItemRocketLauncher:
		c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatRockets])
		return c.Teamplay.macroBuf

	case protocol.ItemLightning:
		c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatCells])
		return c.Teamplay.macroBuf

	default:
		return "0"
	}
}

// needed for %b parsing
func (c *Client) macroBestWeaponAndAmmo() string {
	weapon := c.macroBestWeapon()
	c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "%s:%s", weapon, c.macroBestAmmo())
	return c.Teamplay.macroBuf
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
	c.Teamplay.macroBuf = ""

	if c.Game.Stats[protocol.StatItems]&protocol.ItemQuad != 0 {
		c.Teamplay.macroBuf = qtext.Truncate(nameQuad.String(), maxMacroValue)
	}

	if c.Game.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		c.macroAppend(namePent.String())
	}

	if c.Game.Stats[protocol.StatItems]&protocol.ItemInvisibility != 0 {
		c.macroAppend(nameRing.String())
	}

	effects := c.Game.Frames[c.Game.ParseCount&protocol.UpdateMask].Players[c.Game.PlayerNum].effects
	if effects&(effectFlag1|effectFlag2) != 0 /* CTF */ ||
		(c.Game.TeamFortress && c.Game.Stats[protocol.StatItems]&(protocol.ItemKey1|protocol.ItemKey2) != 0) /* TF */ {
		c.macroAppend(nameFlag.String())
	}

	if c.Teamplay.macroBuf == "" {
		c.Teamplay.macroBuf = qtext.Truncate(nameNone.String(), maxMacroValue)
	}

	return c.Teamplay.macroBuf
}

func (c *Client) macroLocation() string {
	c.Teamplay.teamVars.lastReportedLoc = qtext.Truncate(c.locations.name(c.Game.simOrigin), maxLocName)
	return c.Teamplay.teamVars.lastReportedLoc
}

func (c *Client) macroLastDeath() string {
	if c.Teamplay.teamVars.deathTriggerTime != 0 {
		return c.Teamplay.teamVars.lastDeathLoc
	}
	return nameSomeplace.String()
}

func (c *Client) macroLastLocation() string {
	if c.Teamplay.teamVars.deathTriggerTime != 0 && c.Session.RealTime-c.Teamplay.teamVars.deathTriggerTime <= 5 {
		c.Teamplay.teamVars.lastReportedLoc = qtext.Truncate(c.Teamplay.teamVars.lastDeathLoc, maxLocName)
	} else {
		c.Teamplay.teamVars.lastReportedLoc = qtext.Truncate(c.locations.name(c.Game.simOrigin), maxLocName)
	}
	return c.Teamplay.teamVars.lastReportedLoc
}

func (c *Client) macroLastReportedLoc() string {
	if c.Teamplay.teamVars.lastReportedLoc == "" {
		return nameSomeplace.String()
	}
	return c.Teamplay.teamVars.lastReportedLoc
}

func (c *Client) macroTime() string {
	c.Teamplay.macroBuf = time.Now().Format("15:04")
	return c.Teamplay.macroBuf
}

func (c *Client) macroDate() string {
	c.Teamplay.macroBuf = time.Now().Format("02.01.06")
	return c.Teamplay.macroBuf
}

// returns the last item picked up
func (c *Client) macroTook() string {
	if c.Teamplay.teamVars.tookTime == 0 || c.Session.RealTime > c.Teamplay.teamVars.tookTime+tookExpireTime {
		c.Teamplay.macroBuf = qtext.Truncate(nameNothing.String(), maxMacroValue)
	} else {
		c.Teamplay.macroBuf = qtext.Truncate(c.Teamplay.teamVars.tookName, maxMacroValue)
	}
	return c.Teamplay.macroBuf
}

// returns location of the last item picked up
func (c *Client) macroTookLoc() string {
	if c.Teamplay.teamVars.tookTime == 0 || c.Session.RealTime > c.Teamplay.teamVars.tookTime+tookExpireTime {
		c.Teamplay.macroBuf = qtext.Truncate(nameSomeplace.String(), maxMacroValue)
	} else {
		c.Teamplay.macroBuf = qtext.Truncate(c.Teamplay.teamVars.tookLoc, maxMacroValue)
	}
	return c.Teamplay.macroBuf
}

// %i macro - last item picked up in "name at location" style
func (c *Client) macroTookAtLoc() string {
	if c.Teamplay.teamVars.tookTime == 0 || c.Session.RealTime > c.Teamplay.teamVars.tookTime+tookExpireTime {
		c.Teamplay.macroBuf = qtext.Truncate(nameNothing.String(), maxMacroValue)
	} else {
		c.Teamplay.macroBuf = qtext.Truncate(fmt.Sprintf("%s %s %s", c.Teamplay.teamVars.tookName, nameAt.String(), c.Teamplay.teamVars.tookLoc), maxMacroValue)
	}
	return c.Teamplay.macroBuf
}

// pointing calculations are CPU expensive and the results are cached
// in teamVars.pointName and pointLoc
func (c *Client) macroPointName() string {
	c.findPoint()
	return c.Teamplay.teamVars.pointName
}

func (c *Client) macroPointLocation() string {
	c.findPoint()
	if c.Teamplay.teamVars.pointLoc != "" {
		return c.Teamplay.teamVars.pointLoc
	}
	return c.macroLocation()
}

func (c *Client) macroLastPointAtLoc() string {
	if c.Teamplay.teamVars.pointTime == 0 || c.Session.RealTime-c.Teamplay.teamVars.pointTime > pointExpireTime {
		c.Teamplay.macroBuf = qtext.Truncate(nameNothing.String(), maxMacroValue)
	} else {
		loc := c.Teamplay.teamVars.pointLoc
		if loc == "" {
			loc = c.macroLocation()
		}
		c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "%s %s %s", c.Teamplay.teamVars.pointName, nameAt.String(), loc)
	}
	return c.Teamplay.macroBuf
}

func (c *Client) macroPointNameAtLocation() string {
	c.findPoint()
	return c.macroLastPointAtLoc()
}

func (c *Client) macroWeapons() string {
	c.Teamplay.macroBuf = ""

	if c.Game.Stats[protocol.StatItems]&protocol.ItemLightning != 0 {
		c.Teamplay.macroBuf = qtext.Truncate(nameLG.String(), maxMacroValue)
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

	if c.Teamplay.macroBuf == "" {
		c.Teamplay.macroBuf = qtext.Truncate(nameNone.String(), maxMacroValue)
	}

	return c.Teamplay.macroBuf
}

func (c *Client) skinToTFSkin(mySkin string) string {
	if !c.Game.TeamFortress || c.Game.Spectator != 0 || qtext.CompareFoldN(mySkin, "tf_", 3) != 0 {
		c.Teamplay.macroBuf = qtext.Truncate(mySkin, maxMacroValue)
	} else {
		if qtext.CompareFold(mySkin, "tf_demo") == 0 {
			c.Teamplay.macroBuf = qtext.Truncate("demoman", maxMacroValue)
		} else if qtext.CompareFold(mySkin, "tf_eng") == 0 {
			c.Teamplay.macroBuf = qtext.Truncate("engineer", maxMacroValue)
		} else if qtext.CompareFold(mySkin, "tf_snipe") == 0 {
			c.Teamplay.macroBuf = qtext.Truncate("sniper", maxMacroValue)
		} else if qtext.CompareFold(mySkin, "tf_sold") == 0 {
			c.Teamplay.macroBuf = qtext.Truncate("soldier", maxMacroValue)
		} else {
			c.Teamplay.macroBuf = qtext.Truncate(mySkin[3:], maxMacroValue)
		}
	}
	return c.Teamplay.macroBuf
}

func (c *Client) macroTFSkin() string {
	return c.skinToTFSkin(c.Game.Players[c.Game.PlayerNum].userInfo.Value("skin"))
}

func (c *Client) macroLastDrop() string {
	if c.Teamplay.teamVars.lastDropTime != 0 {
		return c.Teamplay.teamVars.lastDropLoc
	} else {
		return nameSomeplace.String()
	}
}

func (c *Client) macroLastTriggerMatch() string {
	return c.Triggers.lastMatch
}

func (c *Client) macroLastDropTime() string {
	if c.Teamplay.teamVars.lastDropTime != 0 {
		c.Teamplay.macroBuf = qtext.Snprintf(32, "%d", int(c.Session.RealTime-c.Teamplay.teamVars.lastDropTime))
	} else {
		c.Teamplay.macroBuf = qtext.Snprintf(32, "%d", -1)
	}
	return c.Teamplay.macroBuf
}

func (c *Client) macroNeed() string {
	var weapon int

	c.Teamplay.macroBuf = ""

	// check armor
	if (c.Game.Stats[protocol.StatItems]&protocol.ItemArmor1 != 0 && float32(c.Game.Stats[protocol.StatArmor]) < needGA.Float()) ||
		(c.Game.Stats[protocol.StatItems]&protocol.ItemArmor2 != 0 && float32(c.Game.Stats[protocol.StatArmor]) < needYA.Float()) ||
		(c.Game.Stats[protocol.StatItems]&protocol.ItemArmor3 != 0 && float32(c.Game.Stats[protocol.StatArmor]) < needRA.Float()) ||
		(c.Game.Stats[protocol.StatItems]&(protocol.ItemArmor1|protocol.ItemArmor2|protocol.ItemArmor3) == 0 &&
			(needGA.Float() != 0 || needYA.Float() != 0 || needRA.Float() != 0)) {
		c.Teamplay.macroBuf = qtext.Truncate(nameArmor.String(), maxMacroValue)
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
	for i := len(needWeapon.String()) - 1; i >= 0; i-- {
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

		var needAmmo string
		var haveAmmo bool
		switch weapon {
		case 2, 3:
			if float32(c.Game.Stats[protocol.StatShells]) < needShells.Float() {
				needAmmo = nameShells.String()
				haveAmmo = true
			}
		case 4, 5:
			if float32(c.Game.Stats[protocol.StatNails]) < needNails.Float() {
				needAmmo = nameNails.String()
				haveAmmo = true
			}
		case 6, 7:
			if float32(c.Game.Stats[protocol.StatRockets]) < needRockets.Float() {
				needAmmo = nameRockets.String()
				haveAmmo = true
			}
		case 8:
			if float32(c.Game.Stats[protocol.StatCells]) < needCells.Float() {
				needAmmo = nameCells.String()
				haveAmmo = true
			}
		}

		if haveAmmo {
			c.macroAppend(needAmmo)
		}
	}

done:
	if c.Teamplay.macroBuf == "" {
		c.Teamplay.macroBuf = qtext.Truncate(nameNothing.String(), maxMacroValue)
	}

	return c.Teamplay.macroBuf
}

func (c *Client) macroPointLED() string {
	c.findPoint()

	if c.Teamplay.teamVars.pointType == pointEnemy {
		return nameStatusRed.String()
	} else if c.Teamplay.teamVars.pointType == pointTeammate {
		return nameStatusGreen.String()
	} else if c.Teamplay.teamVars.pointType == pointPowerup {
		return nameStatusYellow.String()
	} else { // pointItem
		return nameStatusBlue.String()
	}
}

func (c *Client) macroMyStatusLED() string {
	const separator = "/"

	saveNeedRL := needRL.Float()
	saveSeparator := nameSeparator.String()
	needRL.SetFloatRaw(0)
	nameSeparator.SetStringRaw(separator)
	s := c.macroNeed()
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
		c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "%s", nameStatusGreen.String())
	} else if count <= 1 {
		c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "%s", nameStatusYellow.String())
	} else {
		c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "%s", nameStatusRed.String())
	}

	return c.Teamplay.macroBuf
}

func (c *Client) macroEnemyStatusLED() string {
	c.countNearbyPlayers(false)
	if c.Teamplay.teamVars.numEnemies == 0 {
		c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "\xffl%s\xff", nameStatusGreen.String())
	} else if c.Teamplay.teamVars.numEnemies <= c.Teamplay.teamVars.numFriendlies {
		c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "\xffl%s\xff", nameStatusYellow.String())
	} else {
		c.Teamplay.macroBuf = qtext.Snprintf(maxMacroValue, "\xffl%s\xff", nameStatusRed.String())
	}

	c.Teamplay.suppress = true
	return c.Teamplay.macroBuf
}

const (
	seenPent = 1
	seenQuad = 2
	seenRing = 4
)

func (c *Client) macroLastSeenPowerup() string {
	if c.Teamplay.teamVars.enemyPowerupsTime == 0 || c.Session.RealTime-c.Teamplay.teamVars.enemyPowerupsTime > 5 {
		c.Teamplay.macroBuf = qtext.Truncate(nameQuad.String(), maxMacroValue)
	} else {
		c.Teamplay.macroBuf = ""
		if c.Teamplay.teamVars.enemyPowerups&seenQuad != 0 {
			c.Teamplay.macroBuf = qtext.Append(c.Teamplay.macroBuf, nameQuad.String(), maxMacroValue)
		}
		if c.Teamplay.teamVars.enemyPowerups&seenPent != 0 {
			c.macroAppend(namePent.String())
		}
		if c.Teamplay.teamVars.enemyPowerups&seenRing != 0 {
			c.macroAppend(nameRing.String())
		}
	}
	return c.Teamplay.macroBuf
}

// suppressMessage trims the "\x7f!<player>\n" marker off buf and reports
// whether the marker names this player.
func (c *Client) suppressMessage(buf *string) bool {
	length := len(*buf)
	if length < 4 {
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

	if c.Session.DemoPlayback {
		return
	}

	name := c.Game.Players[c.Game.PlayerNum].userInfo.Value("name")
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
	flags := c.categorizeMessage(line, &offset)

	if flags == 2 {
		tail, ok := c.MsgFilters.filter(line[offset:])
		line = line[:offset] + tail
		if !ok {
			return
		}
	}

	if chatSound.Float() != 0 {
		c.mixer.StartLocal("misc/talk.wav")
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

func (c *Client) countNearbyPlayers(dead bool) {
	if c.Session.FrameCount == c.Teamplay.nearbyFrameCount {
		return
	}
	c.Teamplay.nearbyFrameCount = c.Session.FrameCount

	c.Teamplay.teamVars.numEnemies = 0
	c.Teamplay.teamVars.numFriendlies = 0

	if c.Game.Spectator == 0 && !dead {
		c.Teamplay.teamVars.numFriendlies++
	}

	if c.Game.oldParseCount == 0 || c.Game.ParseCount == 0 || c.Session.State < Active {
		return
	}

	for i := range protocol.MaxClients {
		state := &c.Game.Frames[c.Game.oldParseCount&protocol.UpdateMask].Players[i]
		info := &c.Game.Players[i]
		if i != c.Game.PlayerNum && state.MessageNum == c.Game.oldParseCount && info.Spectator == 0 && !IsDead(state.Frame) {
			if c.Game.Teamplay != 0 && info.Team == c.Game.playerTeam() {
				c.Teamplay.teamVars.numFriendlies++
			} else {
				c.Teamplay.teamVars.numEnemies++
			}
		}
	}
}

func (c *Client) macroCountNearbyEnemyPlayers() string {
	c.countNearbyPlayers(false)
	c.Teamplay.macroBuf = fmt.Sprintf("\xffz%d\xff", c.Teamplay.teamVars.numEnemies)
	c.Teamplay.suppress = true
	return c.Teamplay.macroBuf
}

func (c *Client) macroCountLastNearbyEnemyPlayers() string {
	if c.Teamplay.teamVars.deathTriggerTime != 0 && c.Session.RealTime-c.Teamplay.teamVars.deathTriggerTime <= 5 {
		c.Teamplay.macroBuf = fmt.Sprintf("\xffz%d\xff", c.Teamplay.teamVars.lastNumEnemies)
	} else {
		c.countNearbyPlayers(false)
		c.Teamplay.macroBuf = fmt.Sprintf("\xffz%d\xff", c.Teamplay.teamVars.numEnemies)
	}
	c.Teamplay.suppress = true
	return c.Teamplay.macroBuf
}

func (c *Client) macroCountNearbyFriendlyPlayers() string {
	c.countNearbyPlayers(false)
	c.Teamplay.macroBuf = fmt.Sprintf("\xffz%d\xff", c.Teamplay.teamVars.numFriendlies)
	c.Teamplay.suppress = true
	return c.Teamplay.macroBuf
}

func (c *Client) macroCountLastNearbyFriendlyPlayers() string {
	if c.Teamplay.teamVars.deathTriggerTime != 0 && c.Session.RealTime-c.Teamplay.teamVars.deathTriggerTime <= 5 {
		c.Teamplay.macroBuf = fmt.Sprintf("\xffz%d\xff", c.Teamplay.teamVars.lastNumFriendlies)
	} else {
		c.countNearbyPlayers(false)
		c.Teamplay.macroBuf = fmt.Sprintf("\xffz%d\xff", c.Teamplay.teamVars.numFriendlies)
	}
	c.Teamplay.suppress = true
	return c.Teamplay.macroBuf
}

// Note: longer macro names like "armortype" must be defined
// _before_ the shorter ones like "armor" to be parsed properly
func (c *Client) addMacros() {
	cmd.AddMacro("qt", macroQuote)
	cmd.AddMacro("latency", c.macroLatency)
	cmd.AddMacro("time", c.macroTime)
	cmd.AddMacro("date", c.macroDate)

	cmd.AddTeamplayMacro("health", c.macroHealth)
	cmd.AddTeamplayMacro("armortype", c.macroArmorType)
	cmd.AddTeamplayMacro("armor", c.macroArmor)

	cmd.AddTeamplayMacro("shells", c.macroShells)
	cmd.AddTeamplayMacro("nails", c.macroNails)
	cmd.AddTeamplayMacro("rockets", c.macroRockets)
	cmd.AddTeamplayMacro("cells", c.macroCells)

	cmd.AddMacro("weaponnum", c.macroWeaponNum)
	cmd.AddTeamplayMacro("weapons", c.macroWeapons)
	cmd.AddMacro("weapon", c.macroWeapon)

	cmd.AddTeamplayMacro("ammo", c.macroAmmo)

	cmd.AddTeamplayMacro("bestweapon", c.macroBestWeapon)
	cmd.AddTeamplayMacro("bestammo", c.macroBestAmmo)

	cmd.AddTeamplayMacro("powerups", c.macroPowerups)

	cmd.AddTeamplayMacro("location", c.macroLocation)
	cmd.AddTeamplayMacro("deathloc", c.macroLastDeath)

	cmd.AddTeamplayMacro("tookatloc", c.macroTookAtLoc)
	cmd.AddTeamplayMacro("tookloc", c.macroTookLoc)
	cmd.AddTeamplayMacro("took", c.macroTook)

	cmd.AddTeamplayMacro("pointatloc", c.macroPointNameAtLocation)
	cmd.AddTeamplayMacro("pointloc", c.macroPointLocation)
	cmd.AddTeamplayMacro("point", c.macroPointName)

	cmd.AddTeamplayMacro("need", c.macroNeed)

	cmd.AddTeamplayMacro("droploc", c.macroLastDrop)
	cmd.AddTeamplayMacro("droptime", c.macroLastDropTime)

	cmd.AddMacro("tf_skin", c.macroTFSkin)

	cmd.AddMacro("triggermatch", c.macroLastTriggerMatch)

	cmd.AddTeamplayMacro("ledpoint", c.macroPointLED)
	cmd.AddTeamplayMacro("ledstatus", c.macroMyStatusLED)
}
