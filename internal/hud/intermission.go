// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

package hud

import (
	"strconv"

	"github.com/classicq/classicq/internal/protocol"
)

func (h *HUD) drawIntermissionNumber(x, y, num, digits, color int, rightAlign bool) {
	var buf [20]byte

	str := strconv.AppendInt(buf[:0], int64(num), 10)
	l := len(str)
	if l > digits {
		str = str[l-digits:]
	}
	if rightAlign && l < digits {
		x += (digits - l) * 24
	}

	for _, c := range str {
		h.renderer.DrawPicture(h.numbers[color][digitFrame(c)], x, y, 24, 24)
		x += 24
	}
}

// DrawIntermission draws the screen between levels: the scoreboard in a
// deathmatch, the time, secrets and monsters of the level otherwise.
func (h *HUD) DrawIntermission() {
	if h.client.Game.GameType == protocol.GameDeathmatch {
		h.drawDeathmatchOverlay()

		return
	}

	left := int((h.renderer.ConWidth - 320) >> 1)

	if h.completePic == nil {
		h.completePic = h.renderer.LoadPicture("gfx/complete.lmp")
	}

	h.renderer.DrawPicture(h.completePic, left+64, 24, 192, 24)

	if h.interPic == nil {
		h.interPic = h.renderer.LoadPicture("gfx/inter.lmp")
	}

	h.renderer.DrawPicture(h.interPic, left, 56, 160, 144)

	var time float32
	if h.client.Game.ServerTimeWorks {
		time = float32(h.client.Game.SoloCompletedTime) // we know the exact time
	} else {
		time = float32(h.client.Game.CompletedTime) - h.client.Game.Players[h.client.Game.PlayerNum].EnterTime // use an estimate
	}

	// time
	dig := int(time / 60)
	dig = max(dig, 0)
	h.drawIntermissionNumber(left+152, 64, dig, 3, 0, true)
	// both times come from the server, and it can send an enter time past
	// the end of the level
	num := max(int(time-float32(dig*60)), 0)
	h.renderer.DrawPicture(h.colon, left+224, 64, 24, 24)
	h.renderer.DrawPicture(h.numbers[0][num/10], left+248, 64, 24, 24)
	h.renderer.DrawPicture(h.numbers[0][num%10], left+272, 64, 24, 24)

	// secrets
	h.drawIntermissionNumber(left+152, 104, h.client.Game.Stats[protocol.StatSecrets], 3, 0, true)
	h.renderer.DrawPicture(h.slash, left+224, 104, 24, 24)
	h.drawIntermissionNumber(left+248, 104, h.client.Game.Stats[protocol.StatTotalSecrets], 3, 0, false)

	// monsters
	h.drawIntermissionNumber(left+152, 144, h.client.Game.Stats[protocol.StatMonsters], 3, 0, true)
	h.renderer.DrawPicture(h.slash, left+224, 144, 24, 24)
	h.drawIntermissionNumber(left+248, 144, h.client.Game.Stats[protocol.StatTotalMonsters], 3, 0, false)
}

// DrawFinale draws the title of the end of the game.
func (h *HUD) DrawFinale() {
	if h.finalePic == nil {
		h.finalePic = h.renderer.LoadPicture("gfx/finale.lmp")
	}

	h.renderer.DrawPicture(h.finalePic, int((h.renderer.ConWidth-288)/2), 16, 288, 24)
}
