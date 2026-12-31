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
	game    *Game
	session *Session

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

func (st *FragStats) buildFragMsgIndexes() {
	j := -1

	for i := 0; i < st.fragFile.numMsgs; i++ {
		key := fragMsgKey(st.fragFile.msgs[i].msg1)
		if !isLower(key) {
			continue
		}

		if key == 'a'+j {
			continue
		}
		for j++; j < key-'a'; j++ {
			st.fragMsgIndexes[j] = -1
		}

		st.fragMsgIndexes[j] = i
	}

	for j++; j <= 'z'-'a'; j++ {
		st.fragMsgIndexes[j] = -1
	}
}

func (st *FragStats) initFragDefs() {
	st.fragFile = fragFile{}
	st.weaponClasses = [maxWeaponClasses]weaponClass{}

	st.weaponClasses[0].name = "Unknown"
	st.numWeaponClasses = 1
}

func (st *FragStats) loadFragFile(filename string, quiet bool) {
	gotVersion, warnedFlagmsgOverflow := false, false

	st.initFragDefs()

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
					st.fragFile.version = int(100 * qtext.ParseFloat(token))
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
					st.fragFile.gameDir = ""
				} else {
					st.fragFile.gameDir = qtext.Argv(2)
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
				st.fragFile.title = qtext.Argv(2)
			} else if qtext.CompareFold(qtext.Argv(1), "AUTHOR") == 0 {
				st.fragFile.author = qtext.Argv(2)
			} else if qtext.CompareFold(qtext.Argv(1), "DESCRIPTION") == 0 {
				st.fragFile.description = qtext.Argv(2)
			} else if qtext.CompareFold(qtext.Argv(1), "EMAIL") == 0 {
				st.fragFile.email = qtext.Argv(2)
			} else if qtext.CompareFold(qtext.Argv(1), "WEBPAGE") == 0 {
				st.fragFile.webpage = qtext.Argv(2)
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
				for i = 1; i < st.numWeaponClasses; i++ {
					if qtext.CompareFold(token, st.weaponClasses[i].keyword) == 0 {
						console.Printf("Fragfile warning (line %d): WEAPON_CLASS \"%s\" already defined\n", line, st.weaponClasses[i].keyword)
						continue nextLine
					}
				}
				if st.numWeaponClasses == maxWeaponClasses {
					console.Printf("Fragfile warning (line %d): only %d WEAPON_CLASS's may be #DEFINE'd\n", line, maxWeaponClasses)
					continue
				}
				st.weaponClasses[st.numWeaponClasses].keyword = token
				st.weaponClasses[st.numWeaponClasses].name = qtext.Argv(3)
				// kept as is: the fifth argument, meant as a short name, replaces the name
				if argc == 5 {
					st.weaponClasses[st.numWeaponClasses].name = qtext.Argv(4)
				}
				st.numWeaponClasses++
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

				if st.fragFile.numMsgs == maxFragDefinitions {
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
					st.fragFile.msgData[st.fragFile.numMsgs].weaponClass = 0
				} else {
					for i = 1; i < st.numWeaponClasses; i++ {
						if qtext.CompareFold(token, st.weaponClasses[i].keyword) == 0 {
							st.fragFile.msgData[st.fragFile.numMsgs].weaponClass = i
							break
						}
					}
					if i == st.numWeaponClasses {
						console.Printf("Fragfile warning (line %d): \"%s\" is not a defined WEAPON_CLASS\n", line, token)
						continue
					}
				}

				st.fragFile.msgData[st.fragFile.numMsgs].kind = msgType
				st.fragFile.msgData[st.fragFile.numMsgs].msg1 = qtext.Argv(4)
				st.fragFile.msgData[st.fragFile.numMsgs].msg2 = ""
				st.fragFile.msgData[st.fragFile.numMsgs].hasMsg2 = argc == 6
				if argc == 6 {
					st.fragFile.msgData[st.fragFile.numMsgs].msg2 = qtext.Argv(5)
				}
				st.fragFile.numMsgs++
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

				if st.fragFile.numMsgs == maxFragDefinitions {
					if !warnedFlagmsgOverflow {
						console.Printf("Fragfile warning (line %d): only %d OBITUARY's and FLAG_ALERT's's may be #DEFINE'd\n",
							line, maxFragDefinitions)
					}
					warnedFlagmsgOverflow = true
					continue
				}
				st.fragFile.msgData[st.fragFile.numMsgs].kind = msgType
				st.fragFile.msgData[st.fragFile.numMsgs].msg1 = qtext.Argv(3)
				st.fragFile.msgData[st.fragFile.numMsgs].msg2 = ""
				st.fragFile.msgData[st.fragFile.numMsgs].hasMsg2 = false
				st.fragFile.numMsgs++

				st.fragFile.flagAlerts = true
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

	if st.fragFile.numMsgs != 0 {
		st.fragFile.msgs = make([]*fragMsg, st.fragFile.numMsgs)
		for i = 0; i < st.fragFile.numMsgs; i++ {
			st.fragFile.msgs[i] = &st.fragFile.msgData[i]
		}
		sort.SliceStable(st.fragFile.msgs, func(a, b int) bool {
			return compareFragMsg(st.fragFile.msgs[a], st.fragFile.msgs[b]) < 0
		})
		st.buildFragMsgIndexes()

		st.fragFile.active = true
		if !quiet {
			console.Printf("Loaded fragfile \"%s\" (%d frag defs)\n", fragFileName, st.fragFile.numMsgs)
		}
	} else {
		if !quiet {
			console.Printf("Fragfile \"%s\" was empty\n", fragFileName)
		}
	}
}

func (st *FragStats) loadFragFileCommand() {
	switch qtext.Argc() {
	case 2:
		st.loadFragFile(qtext.Argv(1), false)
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

func (st *FragStats) statsParsePrintLine(s string) {
	var startSearch, endSearch, i, j int
	var entry *fragMsg
	var player1, player2 *Player

	for i = 0; i < protocol.MaxClients; i++ {
		player1 = &st.game.Players[i]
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
				startSearch = st.fragMsgIndexes[k-'a']
				if k == 'z' {
					endSearch = st.fragFile.numMsgs
				} else {
					endSearch = st.fragMsgIndexes[k-'a'+1]
				}
			} else {
				startSearch = 0
				endSearch = st.fragMsgIndexes[0]
			}
			if startSearch == -1 {
				continue
			}
			if endSearch == -1 {
				endSearch = st.fragFile.numMsgs
			}

			for j = startSearch; j < endSearch; j++ {
				entry = st.fragFile.msgs[j]
				msg1Len := len(entry.msg1)
				if qtext.EqualN(s[p1Len:], entry.msg1, msg1Len) {
					if entry.kind == msgFragged || entry.kind == msgFrags ||
						entry.kind == msgTeamKills || entry.kind == msgTeamKilled {
						for k = range protocol.MaxClients {
							start := p1Len + msg1Len
							player2 = &st.game.Players[k]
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
	i = st.game.slotOf(player1)
	if player2 != nil {
		j = st.game.slotOf(player2)
	}

	var killer, victim int
	switch entry.kind {
	case msgDeath:
		st.fragStats[i].totalDeaths++
		st.fragStats[i].weaponDeaths[entry.weaponClass]++

	case msgSuicide:
		st.fragStats[i].totalSuicides++
		st.fragStats[i].totalDeaths++

	case msgFragged, msgFrags:
		if entry.kind == msgFragged {
			killer, victim = j, i
		} else {
			killer, victim = i, j
		}

		st.fragStats[killer].kills[victim]++
		st.fragStats[killer].totalFrags++
		st.fragStats[killer].weaponKills[entry.weaponClass]++

		st.fragStats[victim].deaths[killer]++
		st.fragStats[victim].totalDeaths++
		st.fragStats[victim].weaponDeaths[entry.weaponClass]++

	case msgFrag:
		st.fragStats[i].totalFrags++
		st.fragStats[i].weaponKills[entry.weaponClass]++

	case msgTeamKilled, msgTeamKills:
		if entry.kind == msgTeamKilled {
			killer, victim = j, i
		} else {
			killer, victim = i, j
		}

		st.fragStats[killer].teamKills[victim]++
		st.fragStats[killer].totalTeamKills++

		st.fragStats[victim].teamDeaths[killer]++
		st.fragStats[victim].totalDeaths++

	case msgTeamKill:
		st.fragStats[i].totalTeamKills++

	case msgFlagTouch:
		st.fragStats[i].touches++
		st.flagTouched = true

	case msgFlagDrop:
		st.fragStats[i].fumbles++
		st.flagDropped = true

	case msgFlagCap:
		st.fragStats[i].captures++
		st.flagCaptured = true
	}
}

func (st *FragStats) statsParsePrint(s string, level int) {
	if !st.StatsActive() {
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
			st.statsParsePrintLine(s[start:])
			break
		}
		end += start + 1
		st.statsParsePrintLine(s[start:end])
		start = end
	}
}

func (st *FragStats) statsReset() {
	st.fragStats = [protocol.MaxClients]fragStats{}
	st.flagTouched, st.flagDropped, st.flagCaptured = false, false, false
}

func (st *FragStats) statsNewMap() {
	if st.statsLastGameDir == "" || qtext.CompareFold(st.statsLastGameDir, st.session.GameDirFile) != 0 {
		if loadFragFiles.Float() != 0 {
			st.statsLastGameDir = qtext.Truncate(st.session.GameDirFile, qtext.MaxOSPath)
			st.loadFragFile("fragfile", true)
		} else {
			st.initFragDefs()
		}
	}

	st.statsReset()
}

func (st *FragStats) statsEnterSlot(num int) {
	if num < 0 || num >= protocol.MaxClients {
		sys.Fatalf("client: frag stats of a bad player number")
	}

	st.fragStats[num] = fragStats{}

	for i := range protocol.MaxClients {
		if st.game.Players[i].Name == "" || st.game.Players[i].Spectator != 0 {
			continue
		}
		if i == num {
			continue
		}

		st.fragStats[i].teamDeaths[num], st.fragStats[i].deaths[num] = 0, 0
		st.fragStats[i].teamKills[num], st.fragStats[i].kills[num] = 0, 0
	}
}

// BasicStats fills in the frags, deaths, team kills and suicides of a player.
func (st *FragStats) BasicStats(num int, stats []int) {
	if num < 0 || num >= protocol.MaxClients {
		sys.Fatalf("client: frag stats of a bad player number")
	}

	stats[0] = st.fragStats[num].totalFrags
	stats[1] = st.fragStats[num].totalDeaths
	stats[2] = st.fragStats[num].totalTeamKills
	stats[3] = st.fragStats[num].totalSuicides
}

// FlagStats fills in the flag touches, fumbles and captures of a player.
func (st *FragStats) FlagStats(num int, stats []int) {
	if num < 0 || num >= protocol.MaxClients {
		sys.Fatalf("client: frag stats of a bad player number")
	}

	if !st.flagTouched && st.flagDropped && st.flagCaptured {
		stats[0] = st.fragStats[num].fumbles + st.fragStats[num].captures
	} else {
		stats[0] = st.fragStats[num].touches
	}

	stats[1] = st.fragStats[num].fumbles
	stats[2] = st.fragStats[num].captures
}

// StatsActive reports whether a fragfile is loaded and frags are counted.
func (st *FragStats) StatsActive() bool {
	return st.fragFile.active && parseFrags.Float() != 0
}

// FlagStatsParsed reports whether the flags are counted too.
func (st *FragStats) FlagStatsParsed() bool {
	return st.StatsActive() && st.fragFile.flagAlerts
}

// RegisterStats registers the variables and the command of the frag
// statistics.
func (c *Client) RegisterStats() {
	cvar.Register(&parseFrags)
	cvar.Register(&loadFragFiles)
	cmd.AddCommand("loadFragfile", c.FragStats.loadFragFileCommand)
}

func (st *FragStats) initStats() {
	st.initFragDefs()
}
