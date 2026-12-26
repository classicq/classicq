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
	"strings"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
)

const maxMacroString = 2048

func parseWhiteText(s string, team bool, offset int) string {
	var out []byte

	parseWhite := whiteText.Float() == 1 || (whiteText.Float() == 2 && team)

	for p := 0; p < len(s); p++ {
		if parseWhite && s[p] == '{' && p >= offset {
			if p1 := strings.IndexByte(s[p+1:], '}'); p1 != -1 {
				p1 += p + 1
				out = append(out, s[p+1:p1]...)
				p = p1
				continue
			}
		}
		if s[p] != 10 && s[p] != 13 && !(p == 0 && (s[p] == 1 || s[p] == 2)) {
			out = append(out, s[p]|128) // convert to red
		} else {
			out = append(out, s[p])
		}
	}
	return string(out)
}

// Parses %a-like expressions
func (c *Client) parseMacroString(s string) string {
	var buf []byte
	var macroString string
	var mbuf string

	if parseSay.Float() == 0 {
		return s
	}

	c.suppress = false

	p := 0
	for p < len(s) && len(buf) < maxMacroString-1 {
		// check %[P], etc
		if s[p] == '%' && qtext.At(s, p+1) == '[' && qtext.At(s, p+2) != 0 && qtext.At(s, p+3) == ']' {
			switch s[p+2] {
			case 'a':
				macroString = c.macroArmorType()
				if macroString == nameNone.String() {
					macroString = "a"
				}
				if c.Game.Stats[protocol.StatArmor] < 30 {
					mbuf = qtext.Snprintf(maxMacroValue, "\x10%s:%d\x11", macroString, c.Game.Stats[protocol.StatArmor])
				} else {
					mbuf = qtext.Snprintf(maxMacroValue, "%s:%d", macroString, c.Game.Stats[protocol.StatArmor])
				}
				macroString = mbuf

			case 'h':
				if c.Game.Stats[protocol.StatHealth] >= 50 {
					c.macroBuf = qtext.Snprintf(maxMacroValue, "%d", c.Game.Stats[protocol.StatHealth])
				} else {
					c.macroBuf = qtext.Snprintf(maxMacroValue, "\x10%d\x11", c.Game.Stats[protocol.StatHealth])
				}
				macroString = c.macroBuf

			case 'p', 'P':
				macroString = c.macroPowerups()
				if macroString != nameNone.String() {
					mbuf = qtext.Snprintf(maxMacroValue, "\x10%s\x11", macroString)
				} else {
					mbuf = ""
				}
				macroString = mbuf

			default:
				buf = append(buf, s[p])
				p++
				continue
			}
			if len(buf)+len(macroString) >= maxMacroString-1 {
				console.Printf("Message cut short, its macros make it too long\n")
				break
			}
			buf = append(buf, macroString...)
			p += 4 // skip %[<char>]
			continue
		}

		// check %a, etc
		if s[p] == '%' {
			switch qtext.At(s, p+1) {
			case 'a':
				macroString = c.macroArmor()
			case 'A':
				macroString = c.macroArmorType()
			case 'b':
				macroString = c.macroBestWeaponAndAmmo()
			case 'c':
				macroString = c.macroCells()
			case 'd':
				macroString = c.macroLastDeath()
			case 'h':
				macroString = c.macroHealth()
			case 'i':
				macroString = c.macroTookAtLoc()
			case 'j':
				macroString = c.macroLastPointAtLoc()
			case 'k':
				macroString = c.macroLastTookOrPointed()
			case 'l':
				macroString = c.macroLocation()
			case 'L':
				macroString = c.macroLastLocation()
			case 'm':
				macroString = c.macroLastTookOrPointed()

			case 'o':
				macroString = c.macroCountNearbyFriendlyPlayers()
			case 'e':
				macroString = c.macroCountNearbyEnemyPlayers()
			case 'O':
				macroString = c.macroCountLastNearbyFriendlyPlayers()
			case 'E':
				macroString = c.macroCountLastNearbyEnemyPlayers()

			case 'P', 'p':
				macroString = c.macroPowerups()
			case 'q':
				macroString = c.macroLastSeenPowerup()
			case 'r':
				macroString = c.macroLastReportedLoc()
			case 's':
				macroString = c.macroEnemyStatusLED()
			case 'S':
				macroString = c.macroTFSkin()
			case 't':
				macroString = c.macroPointNameAtLocation()
			case 'u':
				macroString = c.macroNeed()
			case 'w':
				macroString = c.macroWeaponAndAmmo()
			case 'x':
				macroString = c.macroPointName()
			case 'X':
				macroString = c.macroTook()
			case 'y':
				macroString = c.macroPointLocation()
			case 'Y':
				macroString = c.macroTookLoc()
			case '%':
				macroString = "%"
			default:
				buf = append(buf, s[p])
				p++
				continue
			}
			if len(buf)+len(macroString) >= maxMacroString-1 {
				console.Printf("Message cut short, its macros make it too long\n")
				break
			}
			buf = append(buf, macroString...)
			p += 2 // skip % and letter
			continue
		}
		buf = append(buf, s[p])
		p++
	}

	if c.suppress {
		quotes := false

		str := string(buf)
		c.printHiddenMessage(&str)
		if len(str) > 0 && str[len(str)-1] == '"' {
			str = str[:len(str)-1]
			quotes = true
		}
		str += string([]byte{0x7f, '!', byte('A' + c.Game.PlayerNum)})
		if quotes {
			str += "\""
		}
		return str
	}

	return string(buf)
}

// Doesn't check for overflows, so strlen(s) should be < maxMacroString
func parseFunChars(s string, chat bool) string {
	var out []byte
	var c byte

	if funChars.Float() == 0 {
		return s
	}

	for p := 0; p < len(s) && len(out) < maxMacroString; {
		if s[p] == '$' && qtext.At(s, p+1) == 'x' {
			var i int
			// check for $x10, $x8a, etc
			ok := true
			c = qtext.ToLower(qtext.At(s, p+2))
			if c >= '0' && c <= '9' {
				i = int(c-'0') << 4
			} else if c >= 'a' && c <= 'f' {
				i = int(c-'a'+10) << 4
			} else {
				ok = false
			}
			if ok {
				c = qtext.ToLower(qtext.At(s, p+3))
				if c >= '0' && c <= '9' {
					i += int(c - '0')
				} else if c >= 'a' && c <= 'f' {
					i += int(c - 'a' + 10)
				} else {
					ok = false
				}
			}
			if ok {
				if i == 0 {
					i = ' '
				}
				out = append(out, byte(i))
				p += 4
				continue
			}
			// goto skip
		} else {
			if s[p] == '$' && qtext.At(s, p+1) != 0 {
				c = 0
				switch s[p+1] {
				case '\\':
					c = 0x0D
				case ':':
					c = 0x0A
				case '[':
					c = 0x10
				case ']':
					c = 0x11
				case 'G':
					c = 0x86
				case 'R':
					c = 0x87
				case 'Y':
					c = 0x88
				case 'B':
					c = 0x89
				case '(':
					c = 0x80
				case '=':
					c = 0x81
				case ')':
					c = 0x82
				case 'a':
					c = 0x83
				case '<':
					c = 0x1d
				case '-':
					c = 0x1e
				case '>':
					c = 0x1f
				case ',':
					c = 0x1c
				case '.':
					c = 0x9c
				case 'b':
					c = 0x8b
				case 'c', 'd':
					c = 0x8d
				case '$':
					c = '$'
				case '^':
					c = '^'
				}
				if s[p+1] >= '0' && s[p+1] <= '9' {
					c = s[p+1] - '0' + 0x12
				}
				if c != 0 {
					out = append(out, c)
					p += 2
					continue
				}
			}
			if !chat && s[p] == '^' && qtext.At(s, p+1) != 0 && s[p+1] != ' ' {
				out = append(out, s[p+1]|128)
				p += 2
				continue
			}
		}
		// skip:
		out = append(out, s[p])
		p++
	}

	return string(out)
}
