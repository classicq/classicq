// Copyright (C) 2000-2003 Anton Gavrilov, A Nourai
// Copyright (C) 2005-2012 Mark Olsen
// SPDX-License-Identifier: GPL-2.0-or-later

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
func (tp *Teamplay) parseMacroString(s string) string {
	if parseSay.Float() == 0 {
		return s
	}

	tp.suppress = false

	p := 0
	var buf []byte
	var macroString string
	var mbuf string
	for p < len(s) && len(buf) < maxMacroString-1 {
		// check %[P], etc
		if s[p] == '%' && qtext.At(s, p+1) == '[' && qtext.At(s, p+2) != 0 && qtext.At(s, p+3) == ']' {
			switch s[p+2] {
			case 'a':
				macroString = tp.macroArmorType()
				if macroString == nameNone.String() {
					macroString = "a"
				}
				if tp.game.Stats[protocol.StatArmor] < 30 {
					mbuf = qtext.Snprintf(maxMacroValue, "\x10%s:%d\x11", macroString, tp.game.Stats[protocol.StatArmor])
				} else {
					mbuf = qtext.Snprintf(maxMacroValue, "%s:%d", macroString, tp.game.Stats[protocol.StatArmor])
				}
				macroString = mbuf

			case 'h':
				if tp.game.Stats[protocol.StatHealth] >= 50 {
					tp.macroBuf = qtext.Snprintf(maxMacroValue, "%d", tp.game.Stats[protocol.StatHealth])
				} else {
					tp.macroBuf = qtext.Snprintf(maxMacroValue, "\x10%d\x11", tp.game.Stats[protocol.StatHealth])
				}
				macroString = tp.macroBuf

			case 'p', 'P':
				macroString = tp.macroPowerups()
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
				macroString = tp.macroArmor()
			case 'A':
				macroString = tp.macroArmorType()
			case 'b':
				macroString = tp.macroBestWeaponAndAmmo()
			case 'c':
				macroString = tp.macroCells()
			case 'd':
				macroString = tp.macroLastDeath()
			case 'h':
				macroString = tp.macroHealth()
			case 'i':
				macroString = tp.macroTookAtLoc()
			case 'j':
				macroString = tp.macroLastPointAtLoc()
			case 'k':
				macroString = tp.macroLastTookOrPointed()
			case 'l':
				macroString = tp.macroLocation()
			case 'L':
				macroString = tp.macroLastLocation()
			case 'm':
				macroString = tp.macroLastTookOrPointed()

			case 'o':
				macroString = tp.macroCountNearbyFriendlyPlayers()
			case 'e':
				macroString = tp.macroCountNearbyEnemyPlayers()
			case 'O':
				macroString = tp.macroCountLastNearbyFriendlyPlayers()
			case 'E':
				macroString = tp.macroCountLastNearbyEnemyPlayers()

			case 'P', 'p':
				macroString = tp.macroPowerups()
			case 'q':
				macroString = tp.macroLastSeenPowerup()
			case 'r':
				macroString = tp.macroLastReportedLoc()
			case 's':
				macroString = tp.macroEnemyStatusLED()
			case 'S':
				macroString = tp.macroTFSkin()
			case 't':
				macroString = tp.macroPointNameAtLocation()
			case 'u':
				macroString = tp.macroNeed()
			case 'w':
				macroString = tp.macroWeaponAndAmmo()
			case 'x':
				macroString = tp.macroPointName()
			case 'X':
				macroString = tp.macroTook()
			case 'y':
				macroString = tp.macroPointLocation()
			case 'Y':
				macroString = tp.macroTookLoc()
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

	if tp.suppress {
		quotes := false

		str := string(buf)
		tp.printHiddenMessage(&str)
		if len(str) > 0 && str[len(str)-1] == '"' {
			str = str[:len(str)-1]
			quotes = true
		}
		str += string([]byte{0x7f, '!', byte('A' + tp.game.PlayerNum)})
		if quotes {
			str += "\""
		}
		return str
	}

	return string(buf)
}

func parseFunChars(s string, chat bool) string {
	if funChars.Float() == 0 {
		return s
	}

	var out []byte
	for p := 0; p < len(s) && len(out) < maxMacroString; {
		if s[p] == '$' && qtext.At(s, p+1) == 'x' {
			var i int
			// check for $x10, $x8a, etc
			ok := true
			c := qtext.ToLower(qtext.At(s, p+2))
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
				var c byte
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
