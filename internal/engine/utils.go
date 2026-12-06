// Copyright (C) 2001-2002       A Nourai
// Copyright (C) 2006-2008, 2010-2011 Mark Olsen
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
// See the included (GNU.txt) GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program; if not, write to the Free Software
// Foundation, Inc., 59 Temple Place - Suite 330, Boston, MA  02111-1307, USA.

package engine

import (
	"sort"
	"strings"

	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
)

// utils.c -- string and filename helpers

// utils.h
const (
	PLAYER_ID_NOMATCH   = -1
	PLAYER_NAME_NOMATCH = -2
	PLAYER_NUM_NOMATCH  = -3
)

// A colour as "r g b" or as a palette index, with full alpha.
func StringToRGB(s string) [4]byte {
	var rgb [4]byte

	qtext.Tokenize(s)
	if qtext.Argc() == 3 {
		rgb[0] = byte(qtext.ParseInt(qtext.Argv(0)))
		rgb[1] = byte(qtext.ParseInt(qtext.Argv(1)))
		rgb[2] = byte(qtext.ParseInt(qtext.Argv(2)))
	} else {
		col := d_8to24table[byte(qtext.ParseInt(s))]
		rgb[0] = byte(col)
		rgb[1] = byte(col >> 8)
		rgb[2] = byte(col >> 16)
	}
	rgb[3] = 255
	return rgb
}

func Utils_TF_ColorToTeam_Failsafe(color int) string {
	var i, j int
	var teamcounts [protocol.MAX_CLIENTS]int // 8 in C, which overflows past eight teams
	numteamsseen := 0
	best := -1
	var teams [protocol.MAX_CLIENTS]string

	for i = 0; i < protocol.MAX_CLIENTS; i++ {
		if cl.players[i].name == "" || cl.players[i].spectator != 0 {
			continue
		}
		if int(cl.players[i].real_bottomcolor) != color {
			continue
		}
		for j = 0; j < numteamsseen; j++ {
			if cl.players[i].team == teams[j] {
				break
			}
		}
		if j == numteamsseen {
			teams[numteamsseen] = cl.players[i].team
			teamcounts[numteamsseen] = 1
			numteamsseen++
		} else {
			teamcounts[j]++
		}
	}
	for i = 0; i < numteamsseen; i++ {
		if best == -1 || teamcounts[i] > teamcounts[best] {
			best = i
		}
	}
	if best == -1 {
		return ""
	}
	return teams[best]
}

func Utils_TF_ColorToTeam(color int) string {
	var s string

	switch color {
	case 13:
		if s = protocol.Info_ValueForKey(cl.serverinfo, "team1"); s != "" {
			return s
		}
		if s = protocol.Info_ValueForKey(cl.serverinfo, "t1"); s != "" {
			return s
		}
	case 4:
		if s = protocol.Info_ValueForKey(cl.serverinfo, "team2"); s != "" {
			return s
		}
		if s = protocol.Info_ValueForKey(cl.serverinfo, "t2"); s != "" {
			return s
		}
	case 12:
		if s = protocol.Info_ValueForKey(cl.serverinfo, "team3"); s != "" {
			return s
		}
		if s = protocol.Info_ValueForKey(cl.serverinfo, "t3"); s != "" {
			return s
		}
	case 11:
		if s = protocol.Info_ValueForKey(cl.serverinfo, "team4"); s != "" {
			return s
		}
		if s = protocol.Info_ValueForKey(cl.serverinfo, "t4"); s != "" {
			return s
		}
	}

	return Utils_TF_ColorToTeam_Failsafe(color)
}

func Utils_TF_TeamToColor(team string) int {
	if qtext.CompareFold(team, Utils_TF_ColorToTeam(13)) == 0 {
		return 13
	}
	if qtext.CompareFold(team, Utils_TF_ColorToTeam(4)) == 0 {
		return 4
	}
	if qtext.CompareFold(team, Utils_TF_ColorToTeam(12)) == 0 {
		return 12
	}
	if qtext.CompareFold(team, Utils_TF_ColorToTeam(11)) == 0 {
		return 11
	}
	return 0
}

/************************************* Player Utils *************************************/

// qsort comparator over player pointers; the pointer difference is the slot
// difference
func Player_Compare(p1, p2 int) int {
	player1 := &cl.players[p1]
	player2 := &cl.players[p2]

	if player1.spectator != 0 {
		if player2.spectator != 0 {
			return p1 - p2
		}
		return 1
	}
	if player2.spectator != 0 {
		return -1
	}

	if cl.teamplay != 0 {
		if team_comp := strings.Compare(player1.team, player2.team); team_comp != 0 {
			return team_comp
		}
	}

	return p1 - p2
}

func Player_NumtoSlot(num int) int {
	players := make([]int, 0, protocol.MAX_CLIENTS)
	for i := 0; i < protocol.MAX_CLIENTS; i++ {
		if cl.players[i].name != "" {
			players = append(players, i)
		}
	}

	sort.Slice(players, func(a, b int) bool { return Player_Compare(players[a], players[b]) < 0 })

	if num < 1 || num > len(players) {
		return PLAYER_NUM_NOMATCH
	}

	return players[num-1]
}

func Player_IdtoSlot(id int) int {
	for j := 0; j < protocol.MAX_CLIENTS; j++ {
		if cl.players[j].name != "" && cl.players[j].userid == id {
			return j
		}
	}
	return -1
}

func Player_StringtoSlot(arg string) int {
	for i := 0; i < protocol.MAX_CLIENTS; i++ {
		if cl.players[i].name != "" && qtext.EqualN(arg, cl.players[i].name, MAX_SCOREBOARDNAME-1) {
			return i
		}
	}

	if arg == "" {
		return PLAYER_NAME_NOMATCH
	}

	for i := 0; i < len(arg); i++ {
		if !qtext.IsDigit(arg[i]) {
			return PLAYER_NAME_NOMATCH
		}
	}
	if slot := Player_IdtoSlot(qtext.ParseInt(arg)); slot >= 0 {
		return slot
	}
	return PLAYER_ID_NOMATCH
}

func Player_NametoSlot(name string) int {
	for i := 0; i < protocol.MAX_CLIENTS; i++ {
		if cl.players[i].name != "" && qtext.EqualN(protocol.Info_ValueForKey(cl.players[i].userinfo, "name"), name, 31) {
			return i
		}
	}
	return PLAYER_NAME_NOMATCH
}

func Player_SlottoId(slot int) int {
	if slot >= 0 && slot < protocol.MAX_CLIENTS && cl.players[slot].name != "" {
		return cl.players[slot].userid
	}
	return -1
}

func Player_MyName() string {
	if cls.demoplayback {
		return protocol.Info_ValueForKey(cls.userinfo, "name")
	}
	return protocol.Info_ValueForKey(cl.players[cl.playernum].userinfo, "name")
}

func Player_GetSlot(arg string) int {
	response := Player_StringtoSlot(arg)
	if response >= 0 || response == PLAYER_ID_NOMATCH {
		return response
	}

	if qtext.At(arg, 0) != '#' {
		return response
	}

	for i := 1; i < len(arg); i++ {
		if !qtext.IsDigit(arg[i]) {
			return PLAYER_NAME_NOMATCH
		}
	}

	if response = Player_NumtoSlot(qtext.ParseInt(arg[1:])); response >= 0 {
		return response
	}

	return PLAYER_NUM_NOMATCH
}

func Util_F_Match(_msg, f_request string) bool {
	var offset int

	flags := TP_CategorizeMessage(_msg, &offset)

	if flags != 1 && flags != 4 {
		return false
	}

	b := []byte(_msg[offset:])
	for i := range b {
		b[i] &^= 128
	}
	s := string(b)

	if !strings.HasPrefix(s, f_request) {
		return false
	}
	status := 0
	for i := len(f_request); i < len(s); i++ {
		if qtext.IsDigit(s[i]) && status <= 1 {
			status = 1
		} else if qtext.IsSpace(s[i]) {
			if status == 1 {
				status = 2
			}
		} else {
			return false
		}
	}
	return true
}
