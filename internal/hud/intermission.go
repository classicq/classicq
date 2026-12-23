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
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/render"
)

func (h *HUD) drawIntermissionNumber(x, y, num, digits, color int, rightAlign bool) {
	var str, ptr string
	var l, frame int

	str = h.itoa(num)
	l = len(str)
	ptr = str
	if l > digits {
		ptr = ptr[l-digits:]
	}
	if rightAlign && l < digits {
		x += (digits - l) * 24
	}

	for i := 0; i < len(ptr); i++ {
		if ptr[i] == '-' {
			frame = digitMinus
		} else {
			frame = int(ptr[i] - '0')
		}
		h.renderer.DrawPicture(h.numbers[color][frame], x, y, 24, 24)
		x += 24
	}
}

// DrawIntermission draws the screen between levels: the scoreboard in a
// deathmatch, the time, secrets and monsters of the level otherwise.
func (h *HUD) DrawIntermission() {
	var time float32
	var dig, num, left int

	if h.client.Game.GameType == protocol.GameDeathmatch {
		h.drawDeathmatchOverlay()

		return
	}

	left = int((h.renderer.ConWidth - 320) >> 1)

	if h.completePic == nil {
		h.completePic = h.renderer.LoadPicture("gfx/complete.lmp", render.DummyFallback)
	}

	h.renderer.DrawPicture(h.completePic, left+64, 24, 192, 24)

	if h.interPic == nil {
		h.interPic = h.renderer.LoadPicture("gfx/inter.lmp", render.DummyFallback)
	}

	h.renderer.DrawPicture(h.interPic, left, 56, 160, 144)

	if h.client.Game.ServerTimeWorks {
		time = float32(h.client.Game.SoloCompletedTime) // we know the exact time
	} else {
		time = float32(h.client.Game.CompletedTime) - h.client.Game.Players[h.client.Game.PlayerNum].EnterTime // use an estimate
	}

	// time
	dig = int(time / 60)
	dig = max(dig, 0)
	h.drawIntermissionNumber(left+152, 64, dig, 3, 0, true)
	// both times come from the server, and it can send an enter time past
	// the end of the level
	num = max(int(time-float32(dig*60)), 0)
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
		h.finalePic = h.renderer.LoadPicture("gfx/finale.lmp", render.DummyFallback)
	}

	h.renderer.DrawPicture(h.finalePic, int((h.renderer.ConWidth-288)/2), 16, 288, 24)
}
