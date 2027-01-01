// Copyright (C) 2000-2003 Anton Gavrilov, A Nourai
// Copyright (C) 2005-2012 Mark Olsen
// SPDX-License-Identifier: GPL-2.0-or-later

package client

import (
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
)

// TeamSkins forces skins and colors on the other players: teammates get one
// look and enemies another.
type TeamSkins struct {
	game   *Game
	camera *Camera

	ourLastPlayerNum int
	// The forced colors. A top color of -1 leaves the side its own colors.
	TeamTopColor     int
	TeamBottomColor  int
	EnemyTopColor    int
	EnemyBottomColor int
}

func (ts *TeamSkins) calculateSkinForPlayer(slot uint) {
	var ourPlayerNum int

	name := ts.game.Players[slot].userInfo.Value("skin")

	if ts.game.Spectator != 0 {
		ourPlayerNum = ts.camera.TrackNum()
	} else {
		ourPlayerNum = ts.game.PlayerNum
	}

	if !ts.game.TeamFortress && ts.game.fpd&fpdNoForceSkin == 0 {
		if ourPlayerNum == -1 {
			ourPlayerNum = ts.ourLastPlayerNum
		} else {
			ts.ourLastPlayerNum = ourPlayerNum
		}

		var isTeam bool
		if ourPlayerNum == -1 {
			isTeam = false
		} else {
			isTeam = ts.game.Teamplay != 0 && ts.game.Players[ourPlayerNum].Team == ts.game.Players[slot].Team
		}

		if isTeam && teamSkin.String() != "" {
			name = teamSkin.String()
		} else if !isTeam && enemySkin.String() != "" {
			name = enemySkin.String()
		}

		state := &ts.game.Frames[ts.game.ParseCount&protocol.UpdateMask].Players[slot]
		if state.MessageNum == ts.game.ParseCount {
			effects := uint(state.effects)

			if effects&(effectBlue|effectRed) == (effectBlue | effectRed) {
				if isTeam && teamBothSkin.String() != "" {
					name = teamBothSkin.String()
				} else if !isTeam && enemyBothSkin.String() != "" {
					name = enemyBothSkin.String()
				}
			} else if effects&effectBlue != 0 {
				if isTeam && teamQuadSkin.String() != "" {
					name = teamQuadSkin.String()
				} else if !isTeam && enemyQuadSkin.String() != "" {
					name = enemyQuadSkin.String()
				}
			} else if effects&effectRed != 0 {
				if isTeam && teamPentSkin.String() != "" {
					name = teamPentSkin.String()
				} else if !isTeam && enemyPentSkin.String() != "" {
					name = enemyPentSkin.String()
				}
			}
		}
	}

	ts.game.Players[slot].Skin = qtext.Truncate(name, 64)
}

func (ts *TeamSkins) calculateColorsForPlayer(slot uint) {
	var ourPlayerNum int

	if ts.game.Spectator != 0 {
		ourPlayerNum = ts.camera.TrackNum()
	} else {
		ourPlayerNum = ts.game.PlayerNum
	}

	if ourPlayerNum == -1 {
		ourPlayerNum = ts.ourLastPlayerNum
	} else {
		ts.ourLastPlayerNum = ourPlayerNum
	}

	var isTeam bool
	if ourPlayerNum == -1 {
		isTeam = false
	} else {
		isTeam = ts.game.Teamplay != 0 && ts.game.Players[ourPlayerNum].Team == ts.game.Players[slot].Team
	}

	if isTeam {
		if ts.TeamTopColor != -1 {
			ts.game.Players[slot].TopColor = byte(ts.TeamTopColor)
			ts.game.Players[slot].BottomColor = byte(ts.TeamBottomColor)
		} else {
			ts.game.Players[slot].TopColor = ts.game.Players[slot].RealTopColor
			ts.game.Players[slot].BottomColor = ts.game.Players[slot].RealBottomColor
		}
	} else {
		if ts.EnemyTopColor != -1 {
			ts.game.Players[slot].TopColor = byte(ts.EnemyTopColor)
			ts.game.Players[slot].BottomColor = byte(ts.EnemyBottomColor)
		} else {
			ts.game.Players[slot].TopColor = ts.game.Players[slot].RealTopColor
			ts.game.Players[slot].BottomColor = ts.game.Players[slot].RealBottomColor
		}
	}
}

func (ts *TeamSkins) recalculateSkins() {
	var i uint

	for i = range protocol.MaxClients {
		if ts.game.Players[i].Name != "" && ts.game.Players[i].Spectator == 0 {
			ts.calculateSkinForPlayer(i)
		}
	}
}

func (ts *TeamSkins) recalculateColors() {
	var i uint

	for i = range protocol.MaxClients {
		if ts.game.Players[i].Name != "" && ts.game.Players[i].Spectator == 0 {
			ts.calculateColorsForPlayer(i)
		}
	}
}

func (ts *TeamSkins) skinForcingChanged(v *cvar.Var) {
	ts.recalculateSkins()
}

func (ts *TeamSkins) teamplayFrame() {
	if ts.game.Spectator != 0 {
		num := ts.camera.TrackNum()
		if num != -1 && num != ts.ourLastPlayerNum {
			ts.recalculateSkins()
			ts.recalculateColors()
		}
	}
}

func (ts *TeamSkins) colorForcing(topColor, bottomColor *int) {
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

		ts.recalculateColors()
		return
	}

	var top, bottom int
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

	ts.recalculateColors()
}

func (ts *TeamSkins) teamColorCommand() {
	ts.colorForcing(&ts.TeamTopColor, &ts.TeamBottomColor)
}

func (ts *TeamSkins) enemyColorCommand() {
	ts.colorForcing(&ts.EnemyTopColor, &ts.EnemyBottomColor)
}
