// Copyright (C) 2003 A Nourai
// SPDX-License-Identifier: GPL-2.0-or-later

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
	keyword string
	name    string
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

// FragStats counts the frags, deaths and flag events of every player from
// the messages the server prints, as the loaded fragfile describes them.
type FragStats struct {
	numWeaponClasses int
	fragMsgIndexes   [26]int
	flagDropped      bool
	flagTouched      bool
	flagCaptured     bool
	statsLastGameDir string
	weaponClasses    [maxWeaponClasses]weaponClass
	fragFile         fragFile
	fragStats        [protocol.MaxClients]fragStats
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

	for i := 0; i < c.FragStats.fragFile.numMsgs; i++ {
		key := fragMsgKey(c.FragStats.fragFile.msgs[i].msg1)
		if !isLower(key) {
			continue
		}

		if key == 'a'+j {
			continue
		}
		for j++; j < key-'a'; j++ {
			c.FragStats.fragMsgIndexes[j] = -1
		}

		c.FragStats.fragMsgIndexes[j] = i
	}

	for j++; j <= 'z'-'a'; j++ {
		c.FragStats.fragMsgIndexes[j] = -1
	}
}

func (c *Client) initFragDefs() {
	c.FragStats.fragFile = fragFile{}
	c.FragStats.weaponClasses = [maxWeaponClasses]weaponClass{}

	c.FragStats.weaponClasses[0].name = "Unknown"
	c.FragStats.numWeaponClasses = 1
}

func (c *Client) loadFragFile(filename string, quiet bool) {
	gotVersion, warnedFlagmsgOverflow := false, false

	c.initFragDefs()

	fragFileName := qtext.ForceExt(qtext.Truncate(filename, qtext.MaxOSPath), ".dat")
	buffer, err := fs.Load(fragFileName)
	if err != nil {
		if !quiet {
			console.Printf("Couldn't load fragfile \"%s\"\n", fragFileName)
		}
		return
	}

	var argc int
	checkArgs := func(line, x int) bool {
		if argc != x {
			console.Printf("Fragfile warning (line %d): %d tokens expected\n", line, x)
			return false
		}
		return true
	}
	checkArgs2 := func(line, x, y int) bool {
		if argc != x && argc != y {
			console.Printf("Fragfile warning (line %d): %d or %d tokens expected\n", line, x, y)
			return false
		}
		return true
	}
	checkVersionDefined := func() bool {
		if !gotVersion {
			console.Printf("Fragfile error: #FRAGFILE VERSION must be defined at the head of the file\n")
		}
		return gotVersion
	}

	aborted := false
	var i int
	var msgType fragMsgType
nextLine:
	for lineIndex, text := range strings.Split(string(buffer), "\n") {
		line := lineIndex + 1
		qtext.Tokenize(text)

		if argc = qtext.Argc(); argc == 0 {
			continue
		}

		if qtext.CompareFold(qtext.Argv(0), "#FRAGFILE") == 0 {
			if !checkArgs(line, 3) {
				continue
			}
			if qtext.CompareFold(qtext.Argv(1), "VERSION") == 0 {
				if gotVersion {
					console.Printf("Fragfile error (line %d): VERSION redefined\n", line)
					aborted = true
					break
				}
				token := qtext.Argv(2)
				if qtext.CompareFold(token, fragFileVersion) == 0 {
					c.FragStats.fragFile.version = int(100 * qtext.ParseFloat(token))
					gotVersion = true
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
					c.FragStats.fragFile.gameDir = ""
				} else {
					c.FragStats.fragFile.gameDir = qtext.Argv(2)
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
			if !checkArgs(line, 3) {
				continue
			}
			if qtext.CompareFold(qtext.Argv(1), "TITLE") == 0 {
				c.FragStats.fragFile.title = qtext.Argv(2)
			} else if qtext.CompareFold(qtext.Argv(1), "AUTHOR") == 0 {
				c.FragStats.fragFile.author = qtext.Argv(2)
			} else if qtext.CompareFold(qtext.Argv(1), "DESCRIPTION") == 0 {
				c.FragStats.fragFile.description = qtext.Argv(2)
			} else if qtext.CompareFold(qtext.Argv(1), "EMAIL") == 0 {
				c.FragStats.fragFile.email = qtext.Argv(2)
			} else if qtext.CompareFold(qtext.Argv(1), "WEBPAGE") == 0 {
				c.FragStats.fragFile.webpage = qtext.Argv(2)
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
				if !checkArgs2(line, 4, 5) {
					continue
				}
				token := qtext.Argv(2)
				if qtext.CompareFold(token, "NOWEAPON") == 0 || qtext.CompareFold(token, "NONE") == 0 || qtext.CompareFold(token, "NULL") == 0 {
					console.Printf("Fragfile warning (line %d): \"%s\" is a reserved keyword\n", line, token)
					continue
				}
				for i = 1; i < c.FragStats.numWeaponClasses; i++ {
					if qtext.CompareFold(token, c.FragStats.weaponClasses[i].keyword) == 0 {
						console.Printf("Fragfile warning (line %d): WEAPON_CLASS \"%s\" already defined\n", line, c.FragStats.weaponClasses[i].keyword)
						continue nextLine
					}
				}
				if c.FragStats.numWeaponClasses == maxWeaponClasses {
					console.Printf("Fragfile warning (line %d): only %d WEAPON_CLASS's may be #DEFINE'd\n", line, maxWeaponClasses)
					continue
				}
				c.FragStats.weaponClasses[c.FragStats.numWeaponClasses].keyword = token
				c.FragStats.weaponClasses[c.FragStats.numWeaponClasses].name = qtext.Argv(3)
				// kept as is: the fifth argument, meant as a short name, replaces the name
				if argc == 5 {
					c.FragStats.weaponClasses[c.FragStats.numWeaponClasses].name = qtext.Argv(4)
				}
				c.FragStats.numWeaponClasses++
			} else if qtext.CompareFold(qtext.Argv(1), "OBITUARY") == 0 || qtext.CompareFold(qtext.Argv(1), "OBIT") == 0 {
				if qtext.CompareFold(qtext.Argv(2), "PLAYER_DEATH") == 0 {
					if !checkArgs(line, 5) {
						continue
					}
					msgType = msgDeath
				} else if qtext.CompareFold(qtext.Argv(2), "PLAYER_SUICIDE") == 0 {
					if !checkArgs(line, 5) {
						continue
					}
					msgType = msgSuicide
				} else if qtext.CompareFold(qtext.Argv(2), "X_FRAGS_UNKNOWN") == 0 {
					if !checkArgs(line, 5) {
						continue
					}
					msgType = msgFrag
				} else if qtext.CompareFold(qtext.Argv(2), "X_TEAMKILLS_UNKNOWN") == 0 {
					if !checkArgs(line, 5) {
						continue
					}
					msgType = msgTeamKill
				} else if qtext.CompareFold(qtext.Argv(2), "X_FRAGS_Y") == 0 {
					if !checkArgs2(line, 5, 6) {
						continue
					}
					msgType = msgFrags
				} else if qtext.CompareFold(qtext.Argv(2), "X_FRAGGED_BY_Y") == 0 {
					if !checkArgs2(line, 5, 6) {
						continue
					}
					msgType = msgFragged
				} else if qtext.CompareFold(qtext.Argv(2), "X_TEAMKILLS_Y") == 0 {
					if !checkArgs2(line, 5, 6) {
						continue
					}
					msgType = msgTeamKills
				} else if qtext.CompareFold(qtext.Argv(2), "X_TEAMKILLED_BY_Y") == 0 {
					if !checkArgs2(line, 5, 6) {
						continue
					}
					msgType = msgTeamKilled
				} else {
					console.Printf("Fragfile warning (line %d): unexpected token \"%s\"\n", line, qtext.Argv(2))
					continue
				}

				if c.FragStats.fragFile.numMsgs == maxFragDefinitions {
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

				token := qtext.Argv(3)
				if qtext.CompareFold(token, "NOWEAPON") == 0 || qtext.CompareFold(token, "NONE") == 0 || qtext.CompareFold(token, "NULL") == 0 {
					c.FragStats.fragFile.msgData[c.FragStats.fragFile.numMsgs].weaponClass = 0
				} else {
					for i = 1; i < c.FragStats.numWeaponClasses; i++ {
						if qtext.CompareFold(token, c.FragStats.weaponClasses[i].keyword) == 0 {
							c.FragStats.fragFile.msgData[c.FragStats.fragFile.numMsgs].weaponClass = i
							break
						}
					}
					if i == c.FragStats.numWeaponClasses {
						console.Printf("Fragfile warning (line %d): \"%s\" is not a defined WEAPON_CLASS\n", line, token)
						continue
					}
				}

				c.FragStats.fragFile.msgData[c.FragStats.fragFile.numMsgs].kind = msgType
				c.FragStats.fragFile.msgData[c.FragStats.fragFile.numMsgs].msg1 = qtext.Argv(4)
				c.FragStats.fragFile.msgData[c.FragStats.fragFile.numMsgs].msg2 = ""
				c.FragStats.fragFile.msgData[c.FragStats.fragFile.numMsgs].hasMsg2 = argc == 6
				if argc == 6 {
					c.FragStats.fragFile.msgData[c.FragStats.fragFile.numMsgs].msg2 = qtext.Argv(5)
				}
				c.FragStats.fragFile.numMsgs++
			} else if qtext.CompareFold(qtext.Argv(1), "FLAG_ALERT") == 0 || qtext.CompareFold(qtext.Argv(1), "FLAG_MSG") == 0 {
				if !checkArgs(line, 4) {
					continue
				}
				if qtext.CompareFold(qtext.Argv(2), "X_TOUCHES_FLAG") == 0 ||
					qtext.CompareFold(qtext.Argv(2), "X_GETS_FLAG") == 0 ||
					qtext.CompareFold(qtext.Argv(2), "X_TAKES_FLAG") == 0 {
					msgType = msgFlagTouch
				} else if qtext.CompareFold(qtext.Argv(2), "X_DROPS_FLAG") == 0 ||
					qtext.CompareFold(qtext.Argv(2), "X_FUMBLES_FLAG") == 0 ||
					qtext.CompareFold(qtext.Argv(2), "X_LOSES_FLAG") == 0 {
					msgType = msgFlagDrop
				} else if qtext.CompareFold(qtext.Argv(2), "X_CAPTURES_FLAG") == 0 ||
					qtext.CompareFold(qtext.Argv(2), "X_CAPS_FLAG") == 0 ||
					qtext.CompareFold(qtext.Argv(2), "X_SCORES") == 0 {
					msgType = msgFlagCap
				} else {
					console.Printf("Fragfile warning (line/ %d): unexpected token \"%s\"\n", line, qtext.Argv(2))
					continue
				}

				if c.FragStats.fragFile.numMsgs == maxFragDefinitions {
					if !warnedFlagmsgOverflow {
						console.Printf("Fragfile warning (line %d): only %d OBITUARY's and FLAG_ALERT's's may be #DEFINE'd\n",
							line, maxFragDefinitions)
					}
					warnedFlagmsgOverflow = true
					continue
				}
				c.FragStats.fragFile.msgData[c.FragStats.fragFile.numMsgs].kind = msgType
				c.FragStats.fragFile.msgData[c.FragStats.fragFile.numMsgs].msg1 = qtext.Argv(3)
				c.FragStats.fragFile.msgData[c.FragStats.fragFile.numMsgs].msg2 = ""
				c.FragStats.fragFile.msgData[c.FragStats.fragFile.numMsgs].hasMsg2 = false
				c.FragStats.fragFile.numMsgs++

				c.FragStats.fragFile.flagAlerts = true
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

	if c.FragStats.fragFile.numMsgs != 0 {
		c.FragStats.fragFile.msgs = make([]*fragMsg, c.FragStats.fragFile.numMsgs)
		for i = 0; i < c.FragStats.fragFile.numMsgs; i++ {
			c.FragStats.fragFile.msgs[i] = &c.FragStats.fragFile.msgData[i]
		}
		sort.SliceStable(c.FragStats.fragFile.msgs, func(a, b int) bool {
			return compareFragMsg(c.FragStats.fragFile.msgs[a], c.FragStats.fragFile.msgs[b]) < 0
		})
		c.buildFragMsgIndexes()

		c.FragStats.fragFile.active = true
		if !quiet {
			console.Printf("Loaded fragfile \"%s\" (%d frag defs)\n", fragFileName, c.FragStats.fragFile.numMsgs)
		}
	} else {
		if !quiet {
			console.Printf("Fragfile \"%s\" was empty\n", fragFileName)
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
	var startSearch, endSearch, i, j int
	var entry *fragMsg
	var player1, player2 *Player

	for i = 0; i < protocol.MaxClients; i++ {
		player1 = &c.Game.Players[i]
		if player1.Name == "" || player1.Spectator != 0 {
			continue
		}
		name1 := player1.userInfo.Value("name")
		p1Len := min(len(name1), 31)
		if qtext.EqualN(s, name1, p1Len) {
			t := p1Len
			for t < len(s) && qtext.IsSpace(s[t]&127) {
				t++
			}
			k := int(qtext.ToLower(qtext.At(s, t) & 127))
			if isLower(k) {
				startSearch = c.FragStats.fragMsgIndexes[k-'a']
				if k == 'z' {
					endSearch = c.FragStats.fragFile.numMsgs
				} else {
					endSearch = c.FragStats.fragMsgIndexes[k-'a'+1]
				}
			} else {
				startSearch = 0
				endSearch = c.FragStats.fragMsgIndexes[0]
			}
			if startSearch == -1 {
				continue
			}
			if endSearch == -1 {
				endSearch = c.FragStats.fragFile.numMsgs
			}

			for j = startSearch; j < endSearch; j++ {
				entry = c.FragStats.fragFile.msgs[j]
				msg1Len := len(entry.msg1)
				if qtext.EqualN(s[p1Len:], entry.msg1, msg1Len) {
					if entry.kind == msgFragged || entry.kind == msgFrags ||
						entry.kind == msgTeamKills || entry.kind == msgTeamKilled {
						for k = range protocol.MaxClients {
							start := p1Len + msg1Len
							player2 = &c.Game.Players[k]
							if player2.Name == "" || player2.Spectator != 0 {
								continue
							}
							name2 := player2.userInfo.Value("name")
							p2Len := min(len(name2), 31)
							if qtext.EqualN(s[start:], name2, p2Len) {
								if entry.hasMsg2 {
									start = p1Len + msg1Len + p2Len
									if start >= len(s) {
										continue
									}

									msg2Len := len(entry.msg2)
									if qtext.EqualN(s[start:], entry.msg2, msg2Len) {
										goto foundMatch
									}
								} else {
									goto foundMatch
								}
							}
						}
					} else {
						goto foundMatch
					}
				}
			}
		}
	}

	return

foundMatch:
	i = c.Game.slotOf(player1)
	if player2 != nil {
		j = c.Game.slotOf(player2)
	}

	var killer, victim int
	switch entry.kind {
	case msgDeath:
		c.FragStats.fragStats[i].totalDeaths++
		c.FragStats.fragStats[i].weaponDeaths[entry.weaponClass]++

	case msgSuicide:
		c.FragStats.fragStats[i].totalSuicides++
		c.FragStats.fragStats[i].totalDeaths++

	case msgFragged, msgFrags:
		if entry.kind == msgFragged {
			killer, victim = j, i
		} else {
			killer, victim = i, j
		}

		c.FragStats.fragStats[killer].kills[victim]++
		c.FragStats.fragStats[killer].totalFrags++
		c.FragStats.fragStats[killer].weaponKills[entry.weaponClass]++

		c.FragStats.fragStats[victim].deaths[killer]++
		c.FragStats.fragStats[victim].totalDeaths++
		c.FragStats.fragStats[victim].weaponDeaths[entry.weaponClass]++

	case msgFrag:
		c.FragStats.fragStats[i].totalFrags++
		c.FragStats.fragStats[i].weaponKills[entry.weaponClass]++

	case msgTeamKilled, msgTeamKills:
		if entry.kind == msgTeamKilled {
			killer, victim = j, i
		} else {
			killer, victim = i, j
		}

		c.FragStats.fragStats[killer].teamKills[victim]++
		c.FragStats.fragStats[killer].totalTeamKills++

		c.FragStats.fragStats[victim].teamDeaths[killer]++
		c.FragStats.fragStats[victim].totalDeaths++

	case msgTeamKill:
		c.FragStats.fragStats[i].totalTeamKills++

	case msgFlagTouch:
		c.FragStats.fragStats[i].touches++
		c.FragStats.flagTouched = true

	case msgFlagDrop:
		c.FragStats.fragStats[i].fumbles++
		c.FragStats.flagDropped = true

	case msgFlagCap:
		c.FragStats.fragStats[i].captures++
		c.FragStats.flagCaptured = true
	}
}

func (c *Client) statsParsePrint(s string, level int) {
	if !c.StatsActive() {
		return
	}

	if level != protocol.PrintMedium && level != protocol.PrintHigh {
		return
	}

	// each line keeps its newline, and the tail after the last one is parsed too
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
	c.FragStats.fragStats = [protocol.MaxClients]fragStats{}
	c.FragStats.flagTouched, c.FragStats.flagDropped, c.FragStats.flagCaptured = false, false, false
}

func (c *Client) statsNewMap() {
	if c.FragStats.statsLastGameDir == "" || qtext.CompareFold(c.FragStats.statsLastGameDir, c.Session.GameDirFile) != 0 {
		if loadFragFiles.Float() != 0 {
			c.FragStats.statsLastGameDir = qtext.Truncate(c.Session.GameDirFile, qtext.MaxOSPath)
			c.loadFragFile("fragfile", true)
		} else {
			c.initFragDefs()
		}
	}

	c.statsReset()
}

func (c *Client) statsEnterSlot(num int) {
	if num < 0 || num >= protocol.MaxClients {
		sys.Fatalf("client: frag stats of a bad player number")
	}

	c.FragStats.fragStats[num] = fragStats{}

	for i := range protocol.MaxClients {
		if c.Game.Players[i].Name == "" || c.Game.Players[i].Spectator != 0 {
			continue
		}
		if i == num {
			continue
		}

		c.FragStats.fragStats[i].teamDeaths[num], c.FragStats.fragStats[i].deaths[num] = 0, 0
		c.FragStats.fragStats[i].teamKills[num], c.FragStats.fragStats[i].kills[num] = 0, 0
	}
}

// BasicStats fills in the frags, deaths, team kills and suicides of a player.
func (c *Client) BasicStats(num int, stats []int) {
	if num < 0 || num >= protocol.MaxClients {
		sys.Fatalf("client: frag stats of a bad player number")
	}

	stats[0] = c.FragStats.fragStats[num].totalFrags
	stats[1] = c.FragStats.fragStats[num].totalDeaths
	stats[2] = c.FragStats.fragStats[num].totalTeamKills
	stats[3] = c.FragStats.fragStats[num].totalSuicides
}

// FlagStats fills in the flag touches, fumbles and captures of a player.
func (c *Client) FlagStats(num int, stats []int) {
	if num < 0 || num >= protocol.MaxClients {
		sys.Fatalf("client: frag stats of a bad player number")
	}

	if !c.FragStats.flagTouched && c.FragStats.flagDropped && c.FragStats.flagCaptured {
		stats[0] = c.FragStats.fragStats[num].fumbles + c.FragStats.fragStats[num].captures
	} else {
		stats[0] = c.FragStats.fragStats[num].touches
	}

	stats[1] = c.FragStats.fragStats[num].fumbles
	stats[2] = c.FragStats.fragStats[num].captures
}

// StatsActive reports whether a fragfile is loaded and frags are counted.
func (c *Client) StatsActive() bool {
	return c.FragStats.fragFile.active && parseFrags.Float() != 0
}

// FlagStatsParsed reports whether the flags are counted too.
func (c *Client) FlagStatsParsed() bool {
	return c.StatsActive() && c.FragStats.fragFile.flagAlerts
}

// RegisterStats registers the variables and the command of the frag
// statistics.
func (c *Client) RegisterStats() {
	cvar.Register(&parseFrags)
	cvar.Register(&loadFragFiles)
	cmd.AddCommand("loadFragfile", c.loadFragFileCommand)
}

func (c *Client) initStats() {
	c.initFragDefs()
}
