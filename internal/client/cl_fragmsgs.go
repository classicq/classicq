// Copyright (C) 2003       A Nourai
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

package client

import (
	"sort"
	"strings"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// cl_fragmsgs.c: fragfile parsing and the per-player frag statistics that
// feed the scoreboard

var (
	parseFrags    = cvar.Var{Name: "cl_parseFrags", Default: "0"}
	loadFragFiles = cvar.Var{Name: "cl_loadFragfiles", Default: "0"}
)

const fragFileVersion = "1.00"

const (
	maxWeaponClasses   = 64
	maxFragDefinitions = 512
	maxFragMsgLength   = 256
)

type fragMsgType int

const (
	msgFragged fragMsgType = iota
	msgFrags
	msgTeamKills
	msgTeamKilled

	msgDeath
	msgSuicide
	msgFrag
	msgTeamKill
	msgFlagTouch
	msgFlagDrop
	msgFlagCap
)

type weaponClass struct {
	keyword   string
	name      string
	shortName string
}

type fragMsg struct {
	msg1        string
	msg2        string
	hasMsg2     bool // msg2 != NULL
	kind        fragMsgType
	weaponClass int
}

type fragFile struct {
	active     bool
	flagAlerts bool

	version int
	gameDir string

	title       string
	description string
	author      string
	email       string
	webpage     string

	msgs    []*fragMsg
	msgData [maxFragDefinitions]fragMsg
	numMsgs int
}

func isLower(c int) bool {
	return c >= 'a' && c <= 'z'
}

// first non-space character of msg1
func fragMsgKey(s string) int {
	i := 0
	for i < len(s) && qtext.IsSpace(s[i]&127) {
		i++
	}
	return int(qtext.ToLower(qtext.At(s, i) & 127))
}

func compareFragMsg(f1, f2 *fragMsg) int {
	s1 := f1.msg1
	s2 := f2.msg1

	a := fragMsgKey(s1)
	b := fragMsgKey(s2)

	if isLower(a) && isLower(b) {
		if a != b {
			return a - b
		}
		return -1 * qtext.CompareFold(s1, s2)
	}
	if isLower(a) {
		return 1
	}
	if isLower(b) {
		return -1
	}
	if a != b {
		return a - b
	}
	return -1 * qtext.CompareFold(s1, s2)
}

func (c *Client) buildFragMsgIndexes() {
	j := -1

	for i := 0; i < c.fragFile.numMsgs; i++ {
		key := fragMsgKey(c.fragFile.msgs[i].msg1)
		if !isLower(key) {
			continue
		}

		if key == 'a'+j {
			continue
		}
		for j++; j < key-'a'; j++ {
			c.fragMsgIndexes[j] = -1
		}

		c.fragMsgIndexes[j] = i
	}

	for j++; j <= 'z'-'a'; j++ {
		c.fragMsgIndexes[j] = -1
	}
}

func (c *Client) initFragDefs() {
	c.fragFile = fragFile{}
	c.weaponClasses = [maxWeaponClasses]weaponClass{}

	c.weaponClasses[0].name = "Unknown"
	c.numWeaponClasses = 1
}

func (c *Client) loadFragFile(filename string, quiet bool) {
	var argc, i int
	var msgtype fragMsgType
	var token string
	gotversion, warnedFlagmsgOverflow := false, false

	c.initFragDefs()

	fragfilename := qtext.ForceExt(qtext.Truncate(filename, qtext.MaxOSPath), ".dat")
	buffer := fs.Load(fragfilename)
	if buffer == nil {
		if !quiet {
			console.Printf("Couldn't load fragfile \"%s\"\n", fragfilename)
		}
		return
	}

	checkargs := func(line, x int) bool {
		if argc != x {
			console.Printf("Fragfile warning (line %d): %d tokens expected\n", line, x)
			return false
		}
		return true
	}
	checkargs2 := func(line, x, y int) bool {
		if argc != x && argc != y {
			console.Printf("Fragfile warning (line %d): %d or %d tokens expected\n", line, x, y)
			return false
		}
		return true
	}
	checkVersionDefined := func() bool {
		if !gotversion {
			console.Printf("Fragfile error: #FRAGFILE VERSION must be defined at the head of the file\n")
		}
		return gotversion
	}

	aborted := false
nextline:
	for lineidx, text := range strings.Split(string(buffer), "\n") {
		line := lineidx + 1
		qtext.Tokenize(text)

		if argc = qtext.Argc(); argc == 0 {
			continue
		}

		if qtext.CompareFold(qtext.Argv(0), "#FRAGFILE") == 0 {
			if !checkargs(line, 3) {
				continue
			}
			if qtext.CompareFold(qtext.Argv(1), "VERSION") == 0 {
				if gotversion {
					console.Printf("Fragfile error (line %d): VERSION redefined\n", line)
					aborted = true
					break
				}
				token = qtext.Argv(2)
				if qtext.CompareFold(token, fragFileVersion) == 0 {
					c.fragFile.version = int(100 * qtext.ParseFloat(token))
					gotversion = true
				} else {
					console.Printf("Error: fragfile version (\"%s\") unsupported \n", token)
					aborted = true
					break
				}
			} else if qtext.CompareFold(qtext.Argv(1), "GAMEDIR") == 0 {
				if !checkVersionDefined() {
					aborted = true
					break
				}
				if qtext.CompareFold(qtext.Argv(2), "ANY") == 0 {
					c.fragFile.gameDir = ""
				} else {
					c.fragFile.gameDir = qtext.Argv(2)
				}
			} else {
				if !checkVersionDefined() {
					aborted = true
					break
				}
				console.Printf("Fragfile warning (line %d): unexpected token \"%s\"\n", line, qtext.Argv(1))
				continue
			}
		} else if qtext.CompareFold(qtext.Argv(0), "#META") == 0 {
			if !checkVersionDefined() {
				aborted = true
				break
			}
			if !checkargs(line, 3) {
				continue
			}
			if qtext.CompareFold(qtext.Argv(1), "TITLE") == 0 {
				c.fragFile.title = qtext.Argv(2)
			} else if qtext.CompareFold(qtext.Argv(1), "AUTHOR") == 0 {
				c.fragFile.author = qtext.Argv(2)
			} else if qtext.CompareFold(qtext.Argv(1), "DESCRIPTION") == 0 {
				c.fragFile.description = qtext.Argv(2)
			} else if qtext.CompareFold(qtext.Argv(1), "EMAIL") == 0 {
				c.fragFile.email = qtext.Argv(2)
			} else if qtext.CompareFold(qtext.Argv(1), "WEBPAGE") == 0 {
				c.fragFile.webpage = qtext.Argv(2)
			} else {
				console.Printf("Fragfile warning (line %d): unexpected token \"%s\"\n", line, qtext.Argv(1))
				continue
			}
		} else if qtext.CompareFold(qtext.Argv(0), "#DEFINE") == 0 {
			if !checkVersionDefined() {
				aborted = true
				break
			}
			if qtext.CompareFold(qtext.Argv(1), "WEAPON_CLASS") == 0 || qtext.CompareFold(qtext.Argv(1), "WC") == 0 {
				if !checkargs2(line, 4, 5) {
					continue
				}
				token = qtext.Argv(2)
				if qtext.CompareFold(token, "NOWEAPON") == 0 || qtext.CompareFold(token, "NONE") == 0 || qtext.CompareFold(token, "NULL") == 0 {
					console.Printf("Fragfile warning (line %d): \"%s\" is a reserved keyword\n", line, token)
					continue
				}
				for i = 1; i < c.numWeaponClasses; i++ {
					if qtext.CompareFold(token, c.weaponClasses[i].keyword) == 0 {
						console.Printf("Fragfile warning (line %d): WEAPON_CLASS \"%s\" already defined\n", line, c.weaponClasses[i].keyword)
						continue nextline
					}
				}
				if c.numWeaponClasses == maxWeaponClasses {
					console.Printf("Fragfile warning (line %d): only %d WEAPON_CLASS's may be #DEFINE'd\n", line, maxWeaponClasses)
					continue
				}
				c.weaponClasses[c.numWeaponClasses].keyword = token
				c.weaponClasses[c.numWeaponClasses].name = qtext.Argv(3)
				// C overwrites the name here and never fills shortname
				if argc == 5 {
					c.weaponClasses[c.numWeaponClasses].name = qtext.Argv(4)
				}
				c.numWeaponClasses++
			} else if qtext.CompareFold(qtext.Argv(1), "OBITUARY") == 0 || qtext.CompareFold(qtext.Argv(1), "OBIT") == 0 {
				if qtext.CompareFold(qtext.Argv(2), "PLAYER_DEATH") == 0 {
					if !checkargs(line, 5) {
						continue
					}
					msgtype = msgDeath
				} else if qtext.CompareFold(qtext.Argv(2), "PLAYER_SUICIDE") == 0 {
					if !checkargs(line, 5) {
						continue
					}
					msgtype = msgSuicide
				} else if qtext.CompareFold(qtext.Argv(2), "X_FRAGS_UNKNOWN") == 0 {
					if !checkargs(line, 5) {
						continue
					}
					msgtype = msgFrag
				} else if qtext.CompareFold(qtext.Argv(2), "X_TEAMKILLS_UNKNOWN") == 0 {
					if !checkargs(line, 5) {
						continue
					}
					msgtype = msgTeamKill
				} else if qtext.CompareFold(qtext.Argv(2), "X_FRAGS_Y") == 0 {
					if !checkargs2(line, 5, 6) {
						continue
					}
					msgtype = msgFrags
				} else if qtext.CompareFold(qtext.Argv(2), "X_FRAGGED_BY_Y") == 0 {
					if !checkargs2(line, 5, 6) {
						continue
					}
					msgtype = msgFragged
				} else if qtext.CompareFold(qtext.Argv(2), "X_TEAMKILLS_Y") == 0 {
					if !checkargs2(line, 5, 6) {
						continue
					}
					msgtype = msgTeamKills
				} else if qtext.CompareFold(qtext.Argv(2), "X_TEAMKILLED_BY_Y") == 0 {
					if !checkargs2(line, 5, 6) {
						continue
					}
					msgtype = msgTeamKilled
				} else {
					console.Printf("Fragfile warning (line %d): unexpected token \"%s\"\n", line, qtext.Argv(2))
					continue
				}

				if c.fragFile.numMsgs == maxFragDefinitions {
					if !warnedFlagmsgOverflow {
						console.Printf("Fragfile warning (line %d): only %d OBITUARY's and FLAG_ALERT's's may be #DEFINE'd\n",
							line, maxFragDefinitions)
					}
					warnedFlagmsgOverflow = true
					continue
				}

				if len(qtext.Argv(4)) >= maxFragMsgLength || (argc == 6 && len(qtext.Argv(5)) >= maxFragMsgLength) {
					console.Printf("Fragfile warning (line %d): Message token cannot exceed %d characters\n", line, maxFragMsgLength-1)
					continue
				}

				token = qtext.Argv(3)
				if qtext.CompareFold(token, "NOWEAPON") == 0 || qtext.CompareFold(token, "NONE") == 0 || qtext.CompareFold(token, "NULL") == 0 {
					c.fragFile.msgData[c.fragFile.numMsgs].weaponClass = 0
				} else {
					for i = 1; i < c.numWeaponClasses; i++ {
						if qtext.CompareFold(token, c.weaponClasses[i].keyword) == 0 {
							c.fragFile.msgData[c.fragFile.numMsgs].weaponClass = i
							break
						}
					}
					if i == c.numWeaponClasses {
						console.Printf("Fragfile warning (line %d): \"%s\" is not a defined WEAPON_CLASS\n", line, token)
						continue
					}
				}

				c.fragFile.msgData[c.fragFile.numMsgs].kind = msgtype
				c.fragFile.msgData[c.fragFile.numMsgs].msg1 = qtext.Argv(4)
				c.fragFile.msgData[c.fragFile.numMsgs].msg2 = ""
				c.fragFile.msgData[c.fragFile.numMsgs].hasMsg2 = argc == 6
				if argc == 6 {
					c.fragFile.msgData[c.fragFile.numMsgs].msg2 = qtext.Argv(5)
				}
				c.fragFile.numMsgs++
			} else if qtext.CompareFold(qtext.Argv(1), "FLAG_ALERT") == 0 || qtext.CompareFold(qtext.Argv(1), "FLAG_MSG") == 0 {
				if !checkargs(line, 4) {
					continue
				}
				if qtext.CompareFold(qtext.Argv(2), "X_TOUCHES_FLAG") == 0 ||
					qtext.CompareFold(qtext.Argv(2), "X_GETS_FLAG") == 0 ||
					qtext.CompareFold(qtext.Argv(2), "X_TAKES_FLAG") == 0 {
					msgtype = msgFlagTouch
				} else if qtext.CompareFold(qtext.Argv(2), "X_DROPS_FLAG") == 0 ||
					qtext.CompareFold(qtext.Argv(2), "X_FUMBLES_FLAG") == 0 ||
					qtext.CompareFold(qtext.Argv(2), "X_LOSES_FLAG") == 0 {
					msgtype = msgFlagDrop
				} else if qtext.CompareFold(qtext.Argv(2), "X_CAPTURES_FLAG") == 0 ||
					qtext.CompareFold(qtext.Argv(2), "X_CAPS_FLAG") == 0 ||
					qtext.CompareFold(qtext.Argv(2), "X_SCORES") == 0 {
					msgtype = msgFlagCap
				} else {
					console.Printf("Fragfile warning (line/ %d): unexpected token \"%s\"\n", line, qtext.Argv(2))
					continue
				}

				if c.fragFile.numMsgs == maxFragDefinitions {
					if !warnedFlagmsgOverflow {
						console.Printf("Fragfile warning (line %d): only %d OBITUARY's and FLAG_ALERT's's may be #DEFINE'd\n",
							line, maxFragDefinitions)
					}
					warnedFlagmsgOverflow = true
					continue
				}
				c.fragFile.msgData[c.fragFile.numMsgs].kind = msgtype
				c.fragFile.msgData[c.fragFile.numMsgs].msg1 = qtext.Argv(3)
				c.fragFile.msgData[c.fragFile.numMsgs].msg2 = ""
				c.fragFile.msgData[c.fragFile.numMsgs].hasMsg2 = false
				c.fragFile.numMsgs++

				c.fragFile.flagAlerts = true
			}
		} else {
			if !checkVersionDefined() {
				aborted = true
				break
			}
			console.Printf("Fragfile warning (line %d): unexpected token \"%s\"\n", line, qtext.Argv(0))
			continue
		}
	}

	if aborted {
		return
	}

	if c.fragFile.numMsgs != 0 {
		c.fragFile.msgs = make([]*fragMsg, c.fragFile.numMsgs)
		for i = 0; i < c.fragFile.numMsgs; i++ {
			c.fragFile.msgs[i] = &c.fragFile.msgData[i]
		}
		sort.SliceStable(c.fragFile.msgs, func(a, b int) bool { return compareFragMsg(c.fragFile.msgs[a], c.fragFile.msgs[b]) < 0 })
		c.buildFragMsgIndexes()

		c.fragFile.active = true
		if !quiet {
			console.Printf("Loaded fragfile \"%s\" (%d frag defs)\n", fragfilename, c.fragFile.numMsgs)
		}
	} else {
		if !quiet {
			console.Printf("Fragfile \"%s\" was empty\n", fragfilename)
		}
	}
}

func (c *Client) loadFragFileCommand() {
	switch qtext.Argc() {
	case 2:
		c.loadFragFile(qtext.Argv(1), false)
	default:
		console.Printf("Usage: %s <filename>\n", qtext.Argv(0))
	}
}

type fragStats struct {
	deaths       [protocol.MaxClients]int
	teamDeaths   [protocol.MaxClients]int
	kills        [protocol.MaxClients]int
	teamKills    [protocol.MaxClients]int
	weaponDeaths [maxWeaponClasses]int
	weaponKills  [maxWeaponClasses]int

	totalDeaths    int
	totalFrags     int
	totalTeamKills int
	totalSuicides  int

	touches  int
	fumbles  int
	captures int
}

func (c *Client) statsParsePrintLine(s string) {
	var startSearch, endSearch, i, j, k, p1len, msg1len, msg2len, p2len, killer, victim int
	var fragmsg *fragMsg
	var player1, player2 *Player

	for i = 0; i < protocol.MaxClients; i++ {
		player1 = &c.Game.Players[i]
		if player1.Name == "" || player1.Spectator != 0 {
			continue
		}
		name1 := protocol.InfoValue(player1.userInfo, "name")
		p1len = min(len(name1), 31)
		if qtext.EqualN(s, name1, p1len) {
			t := p1len
			for t < len(s) && qtext.IsSpace(s[t]&127) {
				t++
			}
			k = int(qtext.ToLower(qtext.At(s, t) & 127))
			if isLower(k) {
				startSearch = c.fragMsgIndexes[k-'a']
				if k == 'z' {
					endSearch = c.fragFile.numMsgs
				} else {
					endSearch = c.fragMsgIndexes[k-'a'+1]
				}
			} else {
				startSearch = 0
				endSearch = c.fragMsgIndexes[0]
			}
			if startSearch == -1 {
				continue
			}
			if endSearch == -1 {
				endSearch = c.fragFile.numMsgs
			}

			for j = startSearch; j < endSearch; j++ {
				fragmsg = c.fragFile.msgs[j]
				msg1len = len(fragmsg.msg1)
				if qtext.EqualN(s[p1len:], fragmsg.msg1, msg1len) {
					if fragmsg.kind == msgFragged || fragmsg.kind == msgFrags ||
						fragmsg.kind == msgTeamKills || fragmsg.kind == msgTeamKilled {
						for k = 0; k < protocol.MaxClients; k++ {
							start := p1len + msg1len
							player2 = &c.Game.Players[k]
							if player2.Name == "" || player2.Spectator != 0 {
								continue
							}
							name2 := protocol.InfoValue(player2.userInfo, "name")
							p2len = min(len(name2), 31)
							if qtext.EqualN(s[start:], name2, p2len) {
								if fragmsg.hasMsg2 {
									start = p1len + msg1len + p2len
									if start >= len(s) {
										continue
									}

									msg2len = len(fragmsg.msg2)
									if qtext.EqualN(s[start:], fragmsg.msg2, msg2len) {
										goto foundmatch
									}
								} else {
									goto foundmatch
								}
							}
						}
					} else {
						goto foundmatch
					}
				}
			}
		}
	}

	return

foundmatch:
	i = c.playerSlot(player1)
	if player2 != nil {
		j = c.playerSlot(player2)
	}

	switch fragmsg.kind {
	case msgDeath:
		c.fragStats[i].totalDeaths++
		c.fragStats[i].weaponDeaths[fragmsg.weaponClass]++

	case msgSuicide:
		c.fragStats[i].totalSuicides++
		c.fragStats[i].totalDeaths++

	case msgFragged, msgFrags:
		if fragmsg.kind == msgFragged {
			killer, victim = j, i
		} else {
			killer, victim = i, j
		}

		c.fragStats[killer].kills[victim]++
		c.fragStats[killer].totalFrags++
		c.fragStats[killer].weaponKills[fragmsg.weaponClass]++

		c.fragStats[victim].deaths[killer]++
		c.fragStats[victim].totalDeaths++
		c.fragStats[victim].weaponDeaths[fragmsg.weaponClass]++

	case msgFrag:
		c.fragStats[i].totalFrags++
		c.fragStats[i].weaponKills[fragmsg.weaponClass]++

	case msgTeamKilled, msgTeamKills:
		if fragmsg.kind == msgTeamKilled {
			killer, victim = j, i
		} else {
			killer, victim = i, j
		}

		c.fragStats[killer].teamKills[victim]++
		c.fragStats[killer].totalTeamKills++

		c.fragStats[victim].teamDeaths[killer]++
		c.fragStats[victim].totalDeaths++

	case msgTeamKill:
		c.fragStats[i].totalTeamKills++

	case msgFlagTouch:
		c.fragStats[i].touches++
		c.flagTouched = true

	case msgFlagDrop:
		c.fragStats[i].fumbles++
		c.flagDropped = true

	case msgFlagCap:
		c.fragStats[i].captures++
		c.flagCaptured = true
	}
}

func (c *Client) statsParsePrint(s string, level int) {
	if !c.StatsActive() {
		return
	}

	if level != protocol.PrintMedium && level != protocol.PrintHigh {
		return
	}

	// each line keeps its newline; the tail after the last one is parsed too
	start := 0
	for {
		end := strings.IndexByte(s[start:], '\n')
		if end == -1 {
			c.statsParsePrintLine(s[start:])
			break
		}
		end += start + 1
		c.statsParsePrintLine(s[start:end])
		start = end
	}
}

func (c *Client) statsReset() {
	c.fragStats = [protocol.MaxClients]fragStats{}
	c.flagTouched, c.flagDropped, c.flagCaptured = false, false, false
}

func (c *Client) statsNewMap() {
	if c.statsLastGameDir == "" || qtext.CompareFold(c.statsLastGameDir, c.Session.GameDirFile) != 0 {
		if loadFragFiles.Float() != 0 {
			c.statsLastGameDir = qtext.Truncate(c.Session.GameDirFile, qtext.MaxOSPath)
			c.loadFragFile("fragfile", true)
		} else {
			c.initFragDefs()
		}
	}

	c.statsReset()
}

func (c *Client) statsEnterSlot(num int) {
	if num < 0 || num >= protocol.MaxClients {
		sys.Fatalf("Stats_EnterSlot: num < 0 || num >= MAX_CLIENTS")
	}

	c.fragStats[num] = fragStats{}

	for i := 0; i < protocol.MaxClients; i++ {
		if c.Game.Players[i].Name == "" || c.Game.Players[i].Spectator != 0 {
			continue
		}
		if i == num {
			continue
		}

		c.fragStats[i].teamDeaths[num], c.fragStats[i].deaths[num] = 0, 0
		c.fragStats[i].teamKills[num], c.fragStats[i].kills[num] = 0, 0
	}
}

func (c *Client) BasicStats(num int, playerstats []int) {
	if num < 0 || num >= protocol.MaxClients {
		sys.Fatalf("Stats_EnterSlot: num < 0 || num >= MAX_CLIENTS")
	}

	playerstats[0] = c.fragStats[num].totalFrags
	playerstats[1] = c.fragStats[num].totalDeaths
	playerstats[2] = c.fragStats[num].totalTeamKills
	playerstats[3] = c.fragStats[num].totalSuicides
}

func (c *Client) Stats_GetWeaponKills(num, count int, weaponstats []int) int {
	if num < 0 || num >= protocol.MaxClients {
		sys.Fatalf("Stats_EnterSlot: num < 0 || num >= MAX_CLIENTS")
	}

	if count < 0 || count > c.numWeaponClasses {
		return 1
	}

	for i := 0; i < count; i++ {
		weaponstats[i] = c.fragStats[num].weaponKills[i]
	}

	return 0
}

func (c *Client) Stats_GetWeaponKill(num int, weapon string) int {
	if num < 0 || num >= protocol.MaxClients {
		return 0
	}

	for i := 0; i < c.numWeaponClasses; i++ {
		if c.weaponClasses[i].shortName != "" {
			if c.weaponClasses[i].shortName == weapon {
				return c.fragStats[num].weaponKills[i]
			}
		} else {
			if c.weaponClasses[i].name == weapon {
				return c.fragStats[num].weaponKills[i]
			}
		}
	}
	return 0
}

func (c *Client) FlagStats(num int, playerstats []int) {
	if num < 0 || num >= protocol.MaxClients {
		sys.Fatalf("Stats_EnterSlot: num < 0 || num >= MAX_CLIENTS")
	}

	if !c.flagTouched && c.flagDropped && c.flagCaptured {
		playerstats[0] = c.fragStats[num].fumbles + c.fragStats[num].captures
	} else {
		playerstats[0] = c.fragStats[num].touches
	}

	playerstats[1] = c.fragStats[num].fumbles
	playerstats[2] = c.fragStats[num].captures
}

func (c *Client) StatsActive() bool {
	return c.fragFile.active && parseFrags.Float() != 0
}

func (c *Client) FlagStatsParsed() bool {
	return c.StatsActive() && c.fragFile.flagAlerts
}

func (c *Client) RegisterStats() {
	cvar.Register(&parseFrags)
	cvar.Register(&loadFragFiles)
	cmd.AddCommand("loadFragfile", c.loadFragFileCommand)
}

func (c *Client) initStats() {
	c.initFragDefs()
}
