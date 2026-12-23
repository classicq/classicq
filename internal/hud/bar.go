// Copyright (C) 1996-1997 Id Software, Inc.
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

package hud

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
)

// digitMinus is the index of the minus sign among the number pictures.
const digitMinus = 10

const barHeight = 24

// drawPic and the helpers after it draw relative to the top left corner of
// the bar.
func (h *HUD) drawPic(x, y int, pic *render.Picture, width, height int) {
	h.renderer.DrawPicture(pic, x+h.xOffset, y+(int(h.renderer.ConHeight)-barHeight), width, height)
}

// drawSubPic draws a part of a picture. Its x is a screen coordinate.
func (h *HUD) drawSubPic(x, y, width, height int, pic *render.Picture, srcX, srcY, srcWidth, srcHeight float32) {
	h.renderer.DrawSubPicture(pic, srcX, srcY, srcWidth, srcHeight, x, y+(int(h.renderer.ConHeight)-barHeight), width, height)
}

func (h *HUD) drawCharacter(x, y, num int) {
	h.renderer.DrawCharacter(x+4+h.xOffset, y+int(h.renderer.ConHeight)-barHeight, byte(num))
}

func (h *HUD) drawString(x, y int, str string) {
	h.renderer.DrawString(x+h.xOffset, y+int(h.renderer.ConHeight)-barHeight, str)
}

func (h *HUD) drawAltString(x, y int, str string) {
	h.renderer.DrawAltString(x+h.xOffset, y+int(h.renderer.ConHeight)-barHeight, str)
}

// digitFrame is the index of the picture for a character of a number.
func digitFrame(c byte) int {
	if c == '-' {
		return digitMinus
	}
	return int(c - '0')
}

func (h *HUD) drawNum(x, y, num, digits, color int) {
	var buf [20]byte

	str := strconv.AppendInt(buf[:0], int64(num), 10)
	l := len(str)
	if l > digits {
		str = str[l-digits:]
	}
	if l < digits {
		x += (digits - l) * 24
	}

	for _, c := range str {
		h.drawPic(x, y, h.numbers[color][digitFrame(c)], 24, 24)
		x += 24
	}
}

func paletteColor(m int) int {
	m = qtext.Bound(0, m, 13)

	return 16*m + 8
}

// scr_scoreboard_forcecolors picks between the forced and the real colours
func playerColors(s *client.Player) (top, bottom int) {
	if scoreboardForceColors.Float() != 0 {
		return int(s.TopColor), int(s.BottomColor)
	}
	return int(s.RealTopColor), int(s.RealBottomColor)
}

func (h *HUD) drawInventory() {
	var i, flashOn int
	var buf [24]byte
	var time float32
	var headsUp, hudSwap bool

	headsUp = !(client.StatusBar.Float() != 0 || client.ViewSize.Float() < 100)
	hudSwap = client.HUDSwap.Float() != 0

	if !headsUp {
		h.drawPic(0, -24, h.inventoryBar, 320, 24)
	}

	// weapons
	for i = 0; i < 7; i++ {
		if h.client.Game.Stats[protocol.StatItems]&(protocol.ItemShotgun<<i) != 0 {
			time = h.client.Game.ItemGetTime[i]
			flashOn = int((h.client.Game.Time - float64(time)) * 10)
			if flashOn < 0 {
				flashOn = 0
			}
			if flashOn >= 10 {
				if h.client.PreselectedWeapon == i+2 || (h.client.PreselectedWeapon == 0 && h.client.Game.Stats[protocol.StatActiveWeapon] == (protocol.ItemShotgun<<i)) {
					flashOn = 1
				} else {
					flashOn = 0
				}
			} else {
				flashOn = (flashOn % 5) + 2
			}

			if headsUp {
				if i != 0 || h.renderer.ConHeight > 200 {
					x := int(h.renderer.ConWidth) - 32
					if hudSwap {
						x = 0
					}
					if i == 6 {
						h.drawSubPic(x, -92-(7-i)*16, 24, 16, h.weapons[flashOn][i], 0, 0, 0.5, 1)
					} else {
						h.drawPic(x-h.xOffset, -92-(7-i)*16, h.weapons[flashOn][i], 24, 16)
					}
				}
			} else {
				w := 24
				if i == 6 {
					w = 48
				}
				h.drawPic(i*24-h.xOffset, -16, h.weapons[flashOn][i], w, 16)
			}

			if flashOn > 1 {
				h.client.StatusBarUpdates = 0 // force update to remove flash
			}
		}
	}

	// ammo counts
	for i = 0; i < 4; i++ {
		num := qtext.AppendPadInt(buf[:0], int64(h.client.Game.Stats[protocol.StatShells+i]), 3)
		num = num[:min(len(num), 5)]
		for j, c := range num[:3] {
			if c != ' ' {
				num[j] = 18 + c - '0' // the small yellow digits
			}
		}

		if headsUp {
			x := int(h.renderer.ConWidth) - 42
			if hudSwap {
				x = 0
			}
			h.drawSubPic(x, -24-(4-i)*11, 42, 11, h.inventoryBar, float32(float64(3+(i*48))/320), 0, float32(float64(42.0)/320), float32(float64(11.0)/24))
			x = int(h.renderer.ConWidth) - 35
			if hudSwap {
				x = 7
			}
			h.renderer.DrawString(x, int(h.renderer.ConHeight)-barHeight-24-(4-i)*11, string(num))
		} else {
			h.drawString((6*i+1)*8-2+4, -24, string(num))
		}
	}

	flashOn = 0
	// items
	for i = 0; i < 6; i++ {
		if h.client.Game.Stats[protocol.StatItems]&(1<<(17+i)) != 0 {
			time = h.client.Game.ItemGetTime[17+i]
			if time != 0 && float64(time) > h.client.Game.Time-2 && flashOn != 0 {
				// flash frame
				h.client.StatusBarUpdates = 0
			} else {
				h.drawPic(192+i*16, -16, h.items[i], 16, 16)
			}

			if time != 0 && float64(time) > h.client.Game.Time-2 {
				h.client.StatusBarUpdates = 0
			}
		}
	}

	// sigils
	for i = 0; i < 4; i++ {
		if h.client.Game.Stats[protocol.StatItems]&(1<<(28+i)) != 0 {
			time = h.client.Game.ItemGetTime[28+i]
			if time != 0 && float64(time) > h.client.Game.Time-2 && flashOn != 0 {
				// flash frame
				h.client.StatusBarUpdates = 0
			} else {
				h.drawPic(320-32+i*8, -16, h.sigils[i], 8, 16)
			}

			if time != 0 && float64(time) > h.client.Game.Time-2 {
				h.client.StatusBarUpdates = 0
			}
		}
	}
}

func (h *HUD) drawFragCell(x, y, topColor, bottomColor, frags int, brackets bool) {
	var buf [24]byte

	// draw background
	h.renderer.Fill(h.xOffset+x*8+10, y, 28, 4, paletteColor(topColor))
	h.renderer.Fill(h.xOffset+x*8+10, y+4, 28, 3, paletteColor(bottomColor))

	// draw number
	if brackets {
		num := append(buf[:0], 16)
		num = qtext.AppendPadInt(num, int64(frags), 3)
		num = append(num, 17)

		h.drawString(x*8+4, -24, string(num[:min(len(num), 5)]))
		h.drawCharacter(x*8+0, -24, 16)
	} else {
		num := qtext.AppendPadInt(buf[:0], int64(frags), 3)

		h.drawString((x+1)*8+4, -24, string(num[:min(len(num), 5)]))
	}
}

func (h *HUD) drawFrags() {
	var i, k, l, top, bottom, x, y, myNum int
	myTeam := -1
	var s *client.Player
	var tm *teamScore
	drawnSelf, drawnSelfTeam := false, false

	if horizontalFrags.Float() == 0 {
		return
	}

	x = 23
	y = int(h.renderer.ConHeight) - barHeight - 23

	myNum = h.playerNum()

	if h.client.Game.Teamplay == 0 || horizontalFrags.Float() == 1 {

		h.sortFrags(false)
		l = min(h.scoreboardLines, 4)

		for i = 0; i < l; i++ {
			if i+1 == l && !drawnSelf && !h.isSpectator(myNum) {
				k = myNum
			} else {
				k = h.fragSort[i]
			}

			s = &h.client.Game.Players[k]

			if s.Name == "" || s.Spectator != 0 {
				continue
			}

			top, bottom = playerColors(s)
			top = qtext.Bound(0, top, 13)
			bottom = qtext.Bound(0, bottom, 13)

			h.drawFragCell(x, y, top, bottom, s.Frags, k == myNum)

			if k == myNum {
				drawnSelf = true
			}

			x += 4
		}
	} else {
		h.sortTeams()

		for i = 0; i < h.scoreboardTeams; i++ {
			if h.teams[i].mine {
				myTeam = i
				break
			}
		}

		l = min(h.scoreboardTeams, 4)
		for i = 0; i < l; i++ {
			if myTeam != -1 && i+1 == l && !drawnSelfTeam {
				k = myTeam
			} else {
				k = h.teamSort[i]
			}

			tm = &h.teams[k]
			h.drawFragCell(x, y, tm.topColor, tm.bottomColor, tm.frags, tm.mine)

			if k == myTeam {
				drawnSelfTeam = true
			}

			x += 4
		}

		if horizontalFrags.Float() != 3 && l <= 2 && !h.isSpectator(myNum) {

			x += 4 * (3 - l)

			s = &h.client.Game.Players[myNum]

			top, bottom = playerColors(s)
			top = qtext.Bound(0, top, 13)
			bottom = qtext.Bound(0, bottom, 13)

			h.drawFragCell(x, y, top, bottom, s.Frags, true)
		}
	}
}

func (h *HUD) drawFace() {
	var f, anim int

	if (h.client.Game.Stats[protocol.StatItems] & (protocol.ItemInvisibility | protocol.ItemInvulnerability)) == (protocol.ItemInvisibility | protocol.ItemInvulnerability) {
		h.drawPic(112, 0, h.faceInvisInvuln, 24, 24)
		return
	}
	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemQuad != 0 {
		h.drawPic(112, 0, h.faceQuad, 24, 24)
		return
	}
	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemInvisibility != 0 {
		h.drawPic(112, 0, h.faceInvis, 24, 24)
		return
	}
	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		h.drawPic(112, 0, h.faceInvuln, 24, 24)
		return
	}

	f = h.client.Game.Stats[protocol.StatHealth] / 20
	f = qtext.Bound(0, f, 4)

	if h.client.Game.Time <= float64(h.client.Game.FaceAnimTime) {
		anim = 1
		h.client.StatusBarUpdates = 0 // make sure the anim gets drawn over
	} else {
		anim = 0
	}
	h.drawPic(112, 0, h.faces[f][anim], 24, 24)
}

func (h *HUD) drawNormal() {
	if client.StatusBar.Float() != 0 || client.ViewSize.Float() < 100 {
		h.drawPic(0, 0, h.statusBar, 320, 24)
	}

	// armor
	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		h.drawNum(24, 0, 666, 3, 1)
		h.drawPic(0, 0, h.armorInvuln, 24, 24)
	} else {
		h.drawNum(24, 0, h.client.Game.Stats[protocol.StatArmor], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatArmor] <= 25))
		if h.client.Game.Stats[protocol.StatItems]&protocol.ItemArmor3 != 0 {
			h.drawPic(0, 0, h.armor[2], 24, 24)
		} else if h.client.Game.Stats[protocol.StatItems]&protocol.ItemArmor2 != 0 {
			h.drawPic(0, 0, h.armor[1], 24, 24)
		} else if h.client.Game.Stats[protocol.StatItems]&protocol.ItemArmor1 != 0 {
			h.drawPic(0, 0, h.armor[0], 24, 24)
		}
	}

	// face
	h.drawFace()

	// health
	h.drawNum(136, 0, h.client.Game.Stats[protocol.StatHealth], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatHealth] <= 25))

	// ammo icon
	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemShells != 0 {
		h.drawPic(224, 0, h.ammo[0], 24, 24)
	} else if h.client.Game.Stats[protocol.StatItems]&protocol.ItemNails != 0 {
		h.drawPic(224, 0, h.ammo[1], 24, 24)
	} else if h.client.Game.Stats[protocol.StatItems]&protocol.ItemRockets != 0 {
		h.drawPic(224, 0, h.ammo[2], 24, 24)
	} else if h.client.Game.Stats[protocol.StatItems]&protocol.ItemCells != 0 {
		h.drawPic(224, 0, h.ammo[3], 24, 24)
	}

	h.drawNum(248, 0, h.client.Game.Stats[protocol.StatAmmo], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatAmmo] <= 10))
}

var compactWeapons = [7]string{"sg", "bs", "ng", "sn", "gl", "rl", "lg"}

// compactCount formats an ammo count for the compact bars, which have three
// columns for it.
func compactCount(buf *[20]byte, count int) []byte {
	str := strconv.AppendInt(buf[:0], int64(count), 10)
	return str[:min(len(str), 3)]
}

func (h *HUD) drawCompact() {
	var i, align, oldOffset int
	var buf [20]byte

	if client.StatusBar.Float() != 0 || client.ViewSize.Float() < 100 {
		h.drawPic(0, 0, h.statusBar, 320, 24)
	}

	oldOffset = h.xOffset
	if centerBar.Float() != 0 {
		h.xOffset = int((h.renderer.ConWidth - 306) >> 1)
	} else {
		h.xOffset = 0
	}

	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		h.drawNum(2, 0, 666, 3, 1)
	} else {
		h.drawNum(2, 0, h.client.Game.Stats[protocol.StatArmor], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatArmor] <= 25))
	}

	h.drawNum(86, 0, h.client.Game.Stats[protocol.StatHealth], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatHealth] <= 25))

	h.renderer.BeginText()

	align = qmath.Btoi(compactHUDAlign.Float() != 0)
	for i = 0; i < 4; i++ {
		str := compactCount(&buf, h.client.Game.Stats[protocol.StatShells+i])
		if h.client.Game.Stats[protocol.StatShells+i] < 5 {
			h.drawAltString(align*8*(3-len(str))+174+32*i, 3, string(str))
		} else {
			h.drawString(align*8*(3-len(str))+174+32*i, 3, string(str))
		}
	}
	for i = 0; i < 7; i++ {
		if h.client.Game.Stats[protocol.StatItems]&(protocol.ItemShotgun<<i) != 0 {
			if h.client.PreselectedWeapon == i+2 {
				h.drawAltString(166+5*4*i, 14, compactWeapons[i])
			} else if h.client.PreselectedWeapon == 0 && h.client.Game.Stats[protocol.StatActiveWeapon] == (protocol.ItemShotgun<<i) {
				h.drawAltString(166+5*4*i, 14, compactWeapons[i])
			} else {
				h.drawString(166+5*4*i, 14, compactWeapons[i])
			}
		}
	}
	h.xOffset = oldOffset

	h.renderer.EndText()
}

func (h *HUD) drawCompactTF() {
	var i, align, oldOffset int
	var buf [20]byte

	if client.StatusBar.Float() != 0 || client.ViewSize.Float() < 100 {
		h.drawPic(0, 0, h.statusBar, 320, 24)
	}

	oldOffset = h.xOffset
	if centerBar.Float() != 0 {
		h.xOffset = int((h.renderer.ConWidth - 222) >> 1)
	} else {
		h.xOffset = 0
	}

	align = qmath.Btoi(compactHUDAlign.Float() != 0)
	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		h.drawNum(2, 0, 666, 3, 1)
	} else {
		h.drawNum(2, 0, h.client.Game.Stats[protocol.StatArmor], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatArmor] <= 25))
	}
	h.drawNum(86, 0, h.client.Game.Stats[protocol.StatHealth], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatHealth] <= 25))
	for i = 0; i < 4; i++ {
		str := compactCount(&buf, h.client.Game.Stats[protocol.StatShells+i])
		y := 3
		if i >= 2 {
			y = 14
		}
		if h.client.Game.Stats[protocol.StatShells+i] < 5 {
			h.drawAltString(align*8*(3-len(str))+166+32*(i%2), y, string(str))
		} else {
			h.drawString(align*8*(3-len(str))+166+32*(i%2), y, string(str))
		}
	}
	h.xOffset = oldOffset
}

func (h *HUD) drawCompactBare() {
	var oldOffset int

	if client.StatusBar.Float() != 0 || client.ViewSize.Float() < 100 {
		h.drawPic(0, 0, h.statusBar, 320, 24)
	}

	oldOffset = h.xOffset
	if centerBar.Float() != 0 {
		h.xOffset = int((h.renderer.ConWidth - 158) >> 1)
	} else {
		h.xOffset = 0
	}

	if h.client.Game.Stats[protocol.StatItems]&protocol.ItemInvulnerability != 0 {
		h.drawNum(2, 0, 666, 3, 1)
	} else {
		h.drawNum(2, 0, h.client.Game.Stats[protocol.StatArmor], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatArmor] <= 25))
	}
	h.drawNum(86, 0, h.client.Game.Stats[protocol.StatHealth], 3, qmath.Btoi(h.client.Game.Stats[protocol.StatHealth] <= 25))
	h.xOffset = oldOffset
}

func (h *HUD) drawSoloScoreboard() {
	var str string
	var time float64
	var minutes, seconds, tens, units int

	h.client.StatusBarUpdates = 0 // because time display changes every second

	h.drawPic(0, 0, h.scoreBar, 320, 24)

	if h.client.Game.GameType == protocol.GameCoop {
		str = fmt.Sprintf("Monsters:%3d /%3d", h.client.Game.Stats[protocol.StatMonsters], h.client.Game.Stats[protocol.StatTotalMonsters])
		h.drawString(8, 4, str)

		str = fmt.Sprintf("Secrets :%3d /%3d", h.client.Game.Stats[protocol.StatSecrets], h.client.Game.Stats[protocol.StatTotalSecrets])
		h.drawString(8, 12, str)
	}

	// time
	if h.client.Game.ServerTimeWorks {
		time = h.client.Game.ServerTime // good, we know real time spent on level
	} else {
		if h.client.Session.DemoPlayback {
			time = h.client.Session.DemoTime
		} else {
			time = h.client.Session.RealTime
		}
		if h.client.Game.GameType == protocol.GameCoop {
			time -= float64(h.client.Game.Players[h.client.Game.PlayerNum].EnterTime)
		}
	}

	minutes = int(time / 60)
	seconds = int(time - float64(60*minutes))
	tens = seconds / 10
	units = seconds - 10*tens
	str = fmt.Sprintf("Time :%3d:%d%d", minutes, tens, units)
	h.drawString(184, 4, str)

	if h.client.Game.GameType == protocol.GameCoop {
		// draw level name
		l := len(h.client.Game.LevelName)
		if l < 22 && !strings.Contains(h.client.Game.LevelName, "\n") {
			h.drawString(232-l*4, 12, h.client.Game.LevelName)
		}
	}
}
