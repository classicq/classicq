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
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
)

func (c *Client) calculateSkinForPlayer(slot uint) {
	var ourPlayerNum int
	var isTeam bool
	var skin string
	var state *PlayerState
	var effects uint

	skin = c.Game.Players[slot].userInfo.Value("skin")

	if c.Game.Spectator != 0 {
		ourPlayerNum = c.TrackNum()
	} else {
		ourPlayerNum = c.Game.PlayerNum
	}

	if !c.Game.TeamFortress && c.Game.fpd&fpdNoForceSkin == 0 {
		if ourPlayerNum == -1 {
			ourPlayerNum = c.ourLastPlayerNum
		} else {
			c.ourLastPlayerNum = ourPlayerNum
		}

		if ourPlayerNum == -1 {
			isTeam = false
		} else {
			isTeam = c.Game.Teamplay != 0 && c.Game.Players[ourPlayerNum].Team == c.Game.Players[slot].Team
		}

		if isTeam && teamSkin.String() != "" {
			skin = teamSkin.String()
		} else if !isTeam && enemySkin.String() != "" {
			skin = enemySkin.String()
		}

		state = &c.Game.Frames[c.Game.ParseCount&protocol.UpdateMask].Players[slot]
		if state.MessageNum == c.Game.ParseCount {
			effects = uint(state.effects)

			if effects&(effectBlue|effectRed) == (effectBlue | effectRed) {
				if isTeam && teamBothSkin.String() != "" {
					skin = teamBothSkin.String()
				} else if !isTeam && enemyBothSkin.String() != "" {
					skin = enemyBothSkin.String()
				}
			} else if effects&effectBlue != 0 {
				if isTeam && teamQuadSkin.String() != "" {
					skin = teamQuadSkin.String()
				} else if !isTeam && enemyQuadSkin.String() != "" {
					skin = enemyQuadSkin.String()
				}
			} else if effects&effectRed != 0 {
				if isTeam && teamPentSkin.String() != "" {
					skin = teamPentSkin.String()
				} else if !isTeam && enemyPentSkin.String() != "" {
					skin = enemyPentSkin.String()
				}
			}
		}
	}

	c.Game.Players[slot].Skin = qtext.Truncate(skin, 64)
}

func (c *Client) calculateColorsForPlayer(slot uint) {
	var ourPlayerNum int
	var isTeam bool

	if c.Game.Spectator != 0 {
		ourPlayerNum = c.TrackNum()
	} else {
		ourPlayerNum = c.Game.PlayerNum
	}

	if ourPlayerNum == -1 {
		ourPlayerNum = c.ourLastPlayerNum
	} else {
		c.ourLastPlayerNum = ourPlayerNum
	}

	if ourPlayerNum == -1 {
		isTeam = false
	} else {
		isTeam = c.Game.Teamplay != 0 && c.Game.Players[ourPlayerNum].Team == c.Game.Players[slot].Team
	}

	if isTeam {
		if c.TeamTopColor != -1 {
			c.Game.Players[slot].TopColor = byte(c.TeamTopColor)
			c.Game.Players[slot].BottomColor = byte(c.TeamBottomColor)
		} else {
			c.Game.Players[slot].TopColor = c.Game.Players[slot].RealTopColor
			c.Game.Players[slot].BottomColor = c.Game.Players[slot].RealBottomColor
		}
	} else {
		if c.EnemyTopColor != -1 {
			c.Game.Players[slot].TopColor = byte(c.EnemyTopColor)
			c.Game.Players[slot].BottomColor = byte(c.EnemyBottomColor)
		} else {
			c.Game.Players[slot].TopColor = c.Game.Players[slot].RealTopColor
			c.Game.Players[slot].BottomColor = c.Game.Players[slot].RealBottomColor
		}
	}
}

func (c *Client) recalculateSkins() {
	var i uint

	for i = range protocol.MaxClients {
		if c.Game.Players[i].Name != "" && c.Game.Players[i].Spectator == 0 {
			c.calculateSkinForPlayer(i)
		}
	}
}

func (c *Client) recalculateColors() {
	var i uint

	for i = range protocol.MaxClients {
		if c.Game.Players[i].Name != "" && c.Game.Players[i].Spectator == 0 {
			c.calculateColorsForPlayer(i)
		}
	}
}

func (c *Client) skinForcingChanged(v *cvar.Var) {
	c.recalculateSkins()
}

func (c *Client) teamplayFrame() {
	var num int

	if c.Game.Spectator != 0 {
		num = c.TrackNum()
		if num != -1 && num != c.ourLastPlayerNum {
			c.recalculateSkins()
			c.recalculateColors()
		}
	}
}

func (c *Client) colorForcing(topColor, bottomColor *int) {
	var top, bottom int

	if qtext.Argc() == 1 {
		if *topColor < 0 {
			console.Printf("\"%s\" is \"off\"\n", qtext.Argv(0))
		} else {
			console.Printf("\"%s\" is \"%d %d\"\n", qtext.Argv(0), *topColor, *bottomColor)
		}
		return
	}

	if qtext.CompareFold(qtext.Argv(1), "off") == 0 {
		*topColor = -1

		c.recalculateColors()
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

	*topColor = top
	*bottomColor = bottom

	c.recalculateColors()
}

func (c *Client) teamColorCommand() {
	c.colorForcing(&c.TeamTopColor, &c.TeamBottomColor)
}

func (c *Client) enemyColorCommand() {
	c.colorForcing(&c.EnemyTopColor, &c.EnemyBottomColor)
}
