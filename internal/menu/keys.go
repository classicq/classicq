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

package menu

import (
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/sys"
)

// an empty command is the NULL separator row of C
var bindNames = [][2]string{
	{"+forward", "move forward"},
	{"+back", "move back"},
	{"+moveleft", "move left"},
	{"+moveright", "move right"},
	{"+jump", "jump"},
	{"", ""},
	{"+weapon_rocket", "rocket launcher"},
	{"+weapon_thunderbolt", "thunderbolt"},
	{"+weapon_grenade", "grenade launcher"},
	{"", ""},
	{"+weapon_axe", "axe"},
	{"+weapon_shotgun", "shotgun"},
	{"+weapon_nailgun", "nailgun"},
	{"", ""},
	{"+moveup", "swim up"},
	{"+movedown", "swim down"},
	{"", ""},
	{"+weapon_hook", "CTF grapple hook"},
	{"tossflag", "CTF toss the flag"},
	{"tossrune", "CTF toss the rune"},
	{"", ""},
	{"impulse 12", "noob: prev weapon"},
	{"impulse 10", "noob: next weapon"},
	{"+attack", "noob: attack"},
	{"", ""},
	{"+use", "use"},
	{"messagemode", "say"},
}

func (m *Menu) keysCommand() {
	m.enter(stateKeys)
}

func (m *Menu) drawKeys() {
	m.drawBindings(bindNames, m.keysCursor, m.bindGrab)
}

func (m *Menu) keysKey(k int) {
	m.bindingsKey(bindNames, &m.keysCursor, &m.bindGrab, k)
}

var teamCommsBindNames = [][2]string{
	{"tp_msgreport", "report"},
	{"tp_msgpoint", "point at location"},
	{"tp_msgtook", "took item"},
	{"tp_msgreplace", "replace"},
	{"", ""},
	{"tp_msgquaddead", "quad dead"},
	{"tp_msglost", "lost location"},
	{"tp_msgneed", "need item"},
	{"tp_msgkillme", "kill me"},
	{"", ""},
	{"tp_msggetquad", "get quad"},
	{"tp_msggetpent", "get pent"},
	{"tp_msgenemypwr", "enemy quad"},
	{"tp_msgteampwr", "team power"},
	{"", ""},
	{"tp_msgyesok", "yes/ok"},
	{"tp_msgnocancel", "no/cancel"},
	{"tp_msghelp", "help"},
	{"tp_msgcoming", "coming"},
	{"tp_msgwaiting", "waiting"},
	{"tp_msgsafe", "safe"},
	{"tp_msgslipped", "enemy slipped"},
	{"tp_msgtrick", "trick"},
	{"tp_msgutake", "you take"},
	{"", ""},
	{"messagemode2", "say (team)"},
}

func (m *Menu) teamCommsCommand() {
	m.enter(stateTeamComms)
}

func (m *Menu) drawTeamComms() {
	m.drawBindings(teamCommsBindNames, m.teamCommsCursor, m.teamCommsGrab)
}

func (m *Menu) teamCommsKey(k int) {
	m.bindingsKey(teamCommsBindNames, &m.teamCommsCursor, &m.teamCommsGrab, k)
}

// the keys and team comms screens share their drawing and key handling
func (m *Menu) drawBindings(names [][2]string, cursor int, grab bool) {
	var x, y, i int
	var keys [2]int
	var name string

	m.drawPic(m.customizeTitlePic, (320-184)/2, 4, 184, 24)

	if grab {
		m.print(12, 32, "Press a key or button for this action")
	} else {
		m.print(18, 32, "Enter to change, del to clear")
	}

	// search for known bindings
	for i = 0; i < len(names); i++ {
		y = 48 + 8*i

		if names[i][0] == "" {
			continue
		}

		m.print(16, y, names[i][1])

		findKeysForCommand(names[i][0], &keys)

		if keys[0] == -1 {
			m.print(172, y, "???")
		} else {
			name = input.Key(keys[0]).String()
			m.print(172, y, name)
			x = len(name) * 8
			if keys[1] != -1 {
				m.print(172+x+8, y, "or")
				m.print(172+x+32, y, input.Key(keys[1]).String())
			}
		}
	}

	if grab {
		m.drawCharacter(158, 48+cursor*8, '=')
	} else {
		m.drawCharacter(158, 48+cursor*8, 12+(int(sys.CurTime*4)&1))
	}
}

func (m *Menu) bindingsKey(names [][2]string, cursor *int, grab *bool, k int) {
	var keys [2]int

	if *grab {
		// defining a key
		m.mixer.StartLocal("misc/menu1.wav")
		if k == int(input.KeyEscape) {
			*grab = false
		} else if k != '`' {
			input.Bind(input.Key(k), names[*cursor][0])
		}

		*grab = false
		return
	}

	switch k {
	case int(input.KeyBackspace), int(input.KeyEscape):
		if k == int(input.KeyBackspace) {
			m.topMenu = stateNone
		}
		m.leave(stateOptions)

	case int(input.KeyLeftArrow), int(input.KeyUpArrow):
		m.mixer.StartLocal("misc/menu1.wav")
		for {
			*cursor--
			if *cursor < 0 {
				*cursor = len(names) - 1
			}
			if names[*cursor][0] != "" {
				break
			}
		}

	case int(input.KeyDownArrow), int(input.KeyRightArrow):
		m.mixer.StartLocal("misc/menu1.wav")
		for {
			*cursor++
			if *cursor >= len(names) {
				*cursor = 0
			}
			if names[*cursor][0] != "" {
				break
			}
		}

	case int(input.KeyHome), int(input.KeyPgUp):
		m.mixer.StartLocal("misc/menu1.wav")
		*cursor = 0
		for names[*cursor][0] == "" {
			*cursor++
		}

	case int(input.KeyEnd), int(input.KeyPgDn):
		m.mixer.StartLocal("misc/menu1.wav")
		*cursor = len(names) - 1
		for names[*cursor][0] == "" {
			*cursor--
		}

	case int(input.KeyEnter): // go into bind mode
		findKeysForCommand(names[*cursor][0], &keys)
		m.mixer.StartLocal("misc/menu2.wav")
		if keys[1] != -1 {
			unbindCommand(names[*cursor][0])
		}
		*grab = true

	case int(input.KeyDel): // delete bindings
		m.mixer.StartLocal("misc/menu2.wav")
		unbindCommand(names[*cursor][0])
	}
}

func findKeysForCommand(command string, pair *[2]int) {
	var count, j int

	pair[0] = -1
	pair[1] = -1
	count = 0

	for j = 0; j < 256; j++ {
		b, ok := input.Binding(input.Key(j))
		if !ok {
			continue
		}
		if b == command {
			if count != 0 {
				if j == pair[0]+1 && (pair[0] == int(input.KeyLCtrl) || pair[0] == int(input.KeyLShift) || pair[0] == int(input.KeyLAlt)) {

					pair[0]--
					continue
				}
			}
			pair[count] = j
			count++
			if count == 2 {

				if input.SidesMatch(input.Key(pair[1])) {
					pair[1]++
				}
				break
			}
		}
	}
}

func unbindCommand(command string) {
	var j int

	for j = 0; j < 256; j++ {
		b, ok := input.Binding(input.Key(j))
		if !ok {
			continue
		}
		if b == command {
			input.Unbind(input.Key(j))
		}
	}
}
