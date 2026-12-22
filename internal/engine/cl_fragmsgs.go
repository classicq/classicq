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

package engine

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
	cl_parsefrags    = cvar.Var{Name: "cl_parseFrags", Default: "0"}
	cl_loadFragfiles = cvar.Var{Name: "cl_loadFragfiles", Default: "0"}
)

const FRAGFILE_VERSION = "1.00"

const (
	MAX_WEAPON_CLASSES   = 64
	MAX_FRAG_DEFINITIONS = 512
	MAX_FRAGMSG_LENGTH   = 256
)

type msgtype_t int

const (
	mt_fragged msgtype_t = iota
	mt_frags
	mt_tkills
	mt_tkilled

	mt_death
	mt_suicide
	mt_frag
	mt_tkill
	mt_flagtouch
	mt_flagdrop
	mt_flagcap
)

type wclass_t struct {
	keyword   string
	name      string
	shortname string
}

type fragmsg_t struct {
	msg1         string
	msg2         string
	hasmsg2      bool // msg2 != NULL
	type_        msgtype_t
	wclass_index int
}

type fragdef_t struct {
	active     bool
	flagalerts bool

	version int
	gamedir string

	title       string
	description string
	author      string
	email       string
	webpage     string

	fragmsgs     []*fragmsg_t
	msgdata      [MAX_FRAG_DEFINITIONS]fragmsg_t
	num_fragmsgs int
}

func MYISLOWER(c int) bool {
	return c >= 'a' && c <= 'z'
}

// first non-space character of msg1
func fragmsgKey(s string) int {
	i := 0
	for i < len(s) && qtext.IsSpace(s[i]&127) {
		i++
	}
	return int(qtext.ToLower(qtext.At(s, i) & 127))
}

func Compare_FragMsg(f1, f2 *fragmsg_t) int {
	s1 := f1.msg1
	s2 := f2.msg1

	a := fragmsgKey(s1)
	b := fragmsgKey(s2)

	if MYISLOWER(a) && MYISLOWER(b) {
		if a != b {
			return a - b
		}
		return -1 * qtext.CompareFold(s1, s2)
	}
	if MYISLOWER(a) {
		return 1
	}
	if MYISLOWER(b) {
		return -1
	}
	if a != b {
		return a - b
	}
	return -1 * qtext.CompareFold(s1, s2)
}

func (c *Client) Build_FragMsg_Indices() {
	j := -1

	for i := 0; i < c.fragdefs.num_fragmsgs; i++ {
		key := fragmsgKey(c.fragdefs.fragmsgs[i].msg1)
		if !MYISLOWER(key) {
			continue
		}

		if key == 'a'+j {
			continue
		}
		for j++; j < key-'a'; j++ {
			c.fragmsg1_indexes[j] = -1
		}

		c.fragmsg1_indexes[j] = i
	}

	for j++; j <= 'z'-'a'; j++ {
		c.fragmsg1_indexes[j] = -1
	}
}

func (c *Client) InitFragDefs() {
	c.fragdefs = fragdef_t{}
	c.wclasses = [MAX_WEAPON_CLASSES]wclass_t{}

	c.wclasses[0].name = "Unknown"
	c.num_wclasses = 1
}

func (c *Client) LoadFragFile(filename string, quiet bool) {
	var argc, i int
	var msgtype msgtype_t
	var token string
	gotversion, warned_flagmsg_overflow := false, false

	c.InitFragDefs()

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
				if qtext.CompareFold(token, FRAGFILE_VERSION) == 0 {
					c.fragdefs.version = int(100 * qtext.ParseFloat(token))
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
					c.fragdefs.gamedir = ""
				} else {
					c.fragdefs.gamedir = qtext.Argv(2)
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
				c.fragdefs.title = qtext.Argv(2)
			} else if qtext.CompareFold(qtext.Argv(1), "AUTHOR") == 0 {
				c.fragdefs.author = qtext.Argv(2)
			} else if qtext.CompareFold(qtext.Argv(1), "DESCRIPTION") == 0 {
				c.fragdefs.description = qtext.Argv(2)
			} else if qtext.CompareFold(qtext.Argv(1), "EMAIL") == 0 {
				c.fragdefs.email = qtext.Argv(2)
			} else if qtext.CompareFold(qtext.Argv(1), "WEBPAGE") == 0 {
				c.fragdefs.webpage = qtext.Argv(2)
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
				for i = 1; i < c.num_wclasses; i++ {
					if qtext.CompareFold(token, c.wclasses[i].keyword) == 0 {
						console.Printf("Fragfile warning (line %d): WEAPON_CLASS \"%s\" already defined\n", line, c.wclasses[i].keyword)
						continue nextline
					}
				}
				if c.num_wclasses == MAX_WEAPON_CLASSES {
					console.Printf("Fragfile warning (line %d): only %d WEAPON_CLASS's may be #DEFINE'd\n", line, MAX_WEAPON_CLASSES)
					continue
				}
				c.wclasses[c.num_wclasses].keyword = token
				c.wclasses[c.num_wclasses].name = qtext.Argv(3)
				// C overwrites the name here and never fills shortname
				if argc == 5 {
					c.wclasses[c.num_wclasses].name = qtext.Argv(4)
				}
				c.num_wclasses++
			} else if qtext.CompareFold(qtext.Argv(1), "OBITUARY") == 0 || qtext.CompareFold(qtext.Argv(1), "OBIT") == 0 {
				if qtext.CompareFold(qtext.Argv(2), "PLAYER_DEATH") == 0 {
					if !checkargs(line, 5) {
						continue
					}
					msgtype = mt_death
				} else if qtext.CompareFold(qtext.Argv(2), "PLAYER_SUICIDE") == 0 {
					if !checkargs(line, 5) {
						continue
					}
					msgtype = mt_suicide
				} else if qtext.CompareFold(qtext.Argv(2), "X_FRAGS_UNKNOWN") == 0 {
					if !checkargs(line, 5) {
						continue
					}
					msgtype = mt_frag
				} else if qtext.CompareFold(qtext.Argv(2), "X_TEAMKILLS_UNKNOWN") == 0 {
					if !checkargs(line, 5) {
						continue
					}
					msgtype = mt_tkill
				} else if qtext.CompareFold(qtext.Argv(2), "X_FRAGS_Y") == 0 {
					if !checkargs2(line, 5, 6) {
						continue
					}
					msgtype = mt_frags
				} else if qtext.CompareFold(qtext.Argv(2), "X_FRAGGED_BY_Y") == 0 {
					if !checkargs2(line, 5, 6) {
						continue
					}
					msgtype = mt_fragged
				} else if qtext.CompareFold(qtext.Argv(2), "X_TEAMKILLS_Y") == 0 {
					if !checkargs2(line, 5, 6) {
						continue
					}
					msgtype = mt_tkills
				} else if qtext.CompareFold(qtext.Argv(2), "X_TEAMKILLED_BY_Y") == 0 {
					if !checkargs2(line, 5, 6) {
						continue
					}
					msgtype = mt_tkilled
				} else {
					console.Printf("Fragfile warning (line %d): unexpected token \"%s\"\n", line, qtext.Argv(2))
					continue
				}

				if c.fragdefs.num_fragmsgs == MAX_FRAG_DEFINITIONS {
					if !warned_flagmsg_overflow {
						console.Printf("Fragfile warning (line %d): only %d OBITUARY's and FLAG_ALERT's's may be #DEFINE'd\n",
							line, MAX_FRAG_DEFINITIONS)
					}
					warned_flagmsg_overflow = true
					continue
				}

				if len(qtext.Argv(4)) >= MAX_FRAGMSG_LENGTH || (argc == 6 && len(qtext.Argv(5)) >= MAX_FRAGMSG_LENGTH) {
					console.Printf("Fragfile warning (line %d): Message token cannot exceed %d characters\n", line, MAX_FRAGMSG_LENGTH-1)
					continue
				}

				token = qtext.Argv(3)
				if qtext.CompareFold(token, "NOWEAPON") == 0 || qtext.CompareFold(token, "NONE") == 0 || qtext.CompareFold(token, "NULL") == 0 {
					c.fragdefs.msgdata[c.fragdefs.num_fragmsgs].wclass_index = 0
				} else {
					for i = 1; i < c.num_wclasses; i++ {
						if qtext.CompareFold(token, c.wclasses[i].keyword) == 0 {
							c.fragdefs.msgdata[c.fragdefs.num_fragmsgs].wclass_index = i
							break
						}
					}
					if i == c.num_wclasses {
						console.Printf("Fragfile warning (line %d): \"%s\" is not a defined WEAPON_CLASS\n", line, token)
						continue
					}
				}

				c.fragdefs.msgdata[c.fragdefs.num_fragmsgs].type_ = msgtype
				c.fragdefs.msgdata[c.fragdefs.num_fragmsgs].msg1 = qtext.Argv(4)
				c.fragdefs.msgdata[c.fragdefs.num_fragmsgs].msg2 = ""
				c.fragdefs.msgdata[c.fragdefs.num_fragmsgs].hasmsg2 = argc == 6
				if argc == 6 {
					c.fragdefs.msgdata[c.fragdefs.num_fragmsgs].msg2 = qtext.Argv(5)
				}
				c.fragdefs.num_fragmsgs++
			} else if qtext.CompareFold(qtext.Argv(1), "FLAG_ALERT") == 0 || qtext.CompareFold(qtext.Argv(1), "FLAG_MSG") == 0 {
				if !checkargs(line, 4) {
					continue
				}
				if qtext.CompareFold(qtext.Argv(2), "X_TOUCHES_FLAG") == 0 ||
					qtext.CompareFold(qtext.Argv(2), "X_GETS_FLAG") == 0 ||
					qtext.CompareFold(qtext.Argv(2), "X_TAKES_FLAG") == 0 {
					msgtype = mt_flagtouch
				} else if qtext.CompareFold(qtext.Argv(2), "X_DROPS_FLAG") == 0 ||
					qtext.CompareFold(qtext.Argv(2), "X_FUMBLES_FLAG") == 0 ||
					qtext.CompareFold(qtext.Argv(2), "X_LOSES_FLAG") == 0 {
					msgtype = mt_flagdrop
				} else if qtext.CompareFold(qtext.Argv(2), "X_CAPTURES_FLAG") == 0 ||
					qtext.CompareFold(qtext.Argv(2), "X_CAPS_FLAG") == 0 ||
					qtext.CompareFold(qtext.Argv(2), "X_SCORES") == 0 {
					msgtype = mt_flagcap
				} else {
					console.Printf("Fragfile warning (line/ %d): unexpected token \"%s\"\n", line, qtext.Argv(2))
					continue
				}

				if c.fragdefs.num_fragmsgs == MAX_FRAG_DEFINITIONS {
					if !warned_flagmsg_overflow {
						console.Printf("Fragfile warning (line %d): only %d OBITUARY's and FLAG_ALERT's's may be #DEFINE'd\n",
							line, MAX_FRAG_DEFINITIONS)
					}
					warned_flagmsg_overflow = true
					continue
				}
				c.fragdefs.msgdata[c.fragdefs.num_fragmsgs].type_ = msgtype
				c.fragdefs.msgdata[c.fragdefs.num_fragmsgs].msg1 = qtext.Argv(3)
				c.fragdefs.msgdata[c.fragdefs.num_fragmsgs].msg2 = ""
				c.fragdefs.msgdata[c.fragdefs.num_fragmsgs].hasmsg2 = false
				c.fragdefs.num_fragmsgs++

				c.fragdefs.flagalerts = true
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

	if c.fragdefs.num_fragmsgs != 0 {
		c.fragdefs.fragmsgs = make([]*fragmsg_t, c.fragdefs.num_fragmsgs)
		for i = 0; i < c.fragdefs.num_fragmsgs; i++ {
			c.fragdefs.fragmsgs[i] = &c.fragdefs.msgdata[i]
		}
		sort.SliceStable(c.fragdefs.fragmsgs, func(a, b int) bool { return Compare_FragMsg(c.fragdefs.fragmsgs[a], c.fragdefs.fragmsgs[b]) < 0 })
		c.Build_FragMsg_Indices()

		c.fragdefs.active = true
		if !quiet {
			console.Printf("Loaded fragfile \"%s\" (%d frag defs)\n", fragfilename, c.fragdefs.num_fragmsgs)
		}
	} else {
		if !quiet {
			console.Printf("Fragfile \"%s\" was empty\n", fragfilename)
		}
	}
}

func (c *Client) Load_FragFile_f() {
	switch qtext.Argc() {
	case 2:
		c.LoadFragFile(qtext.Argv(1), false)
	default:
		console.Printf("Usage: %s <filename>\n", qtext.Argv(0))
	}
}

type fragstats_t struct {
	deaths     [protocol.MaxClients]int
	teamdeaths [protocol.MaxClients]int
	kills      [protocol.MaxClients]int
	teamkills  [protocol.MaxClients]int
	wdeaths    [MAX_WEAPON_CLASSES]int
	wkills     [MAX_WEAPON_CLASSES]int

	totaldeaths    int
	totalfrags     int
	totalteamkills int
	totalsuicides  int

	touches  int
	fumbles  int
	captures int
}

func (c *Client) Stats_ParsePrintLine(s string) {
	var start_search, end_Search, i, j, k, p1len, msg1len, msg2len, p2len, killer, victim int
	var fragmsg *fragmsg_t
	var player1, player2 *Player_info_t

	for i = 0; i < protocol.MaxClients; i++ {
		player1 = &c.Cl.Players[i]
		if player1.Name == "" || player1.Spectator != 0 {
			continue
		}
		name1 := protocol.InfoValue(player1.userinfo, "name")
		p1len = min(len(name1), 31)
		if qtext.EqualN(s, name1, p1len) {
			t := p1len
			for t < len(s) && qtext.IsSpace(s[t]&127) {
				t++
			}
			k = int(qtext.ToLower(qtext.At(s, t) & 127))
			if MYISLOWER(k) {
				start_search = c.fragmsg1_indexes[k-'a']
				if k == 'z' {
					end_Search = c.fragdefs.num_fragmsgs
				} else {
					end_Search = c.fragmsg1_indexes[k-'a'+1]
				}
			} else {
				start_search = 0
				end_Search = c.fragmsg1_indexes[0]
			}
			if start_search == -1 {
				continue
			}
			if end_Search == -1 {
				end_Search = c.fragdefs.num_fragmsgs
			}

			for j = start_search; j < end_Search; j++ {
				fragmsg = c.fragdefs.fragmsgs[j]
				msg1len = len(fragmsg.msg1)
				if qtext.EqualN(s[p1len:], fragmsg.msg1, msg1len) {
					if fragmsg.type_ == mt_fragged || fragmsg.type_ == mt_frags ||
						fragmsg.type_ == mt_tkills || fragmsg.type_ == mt_tkilled {
						for k = 0; k < protocol.MaxClients; k++ {
							start := p1len + msg1len
							player2 = &c.Cl.Players[k]
							if player2.Name == "" || player2.Spectator != 0 {
								continue
							}
							name2 := protocol.InfoValue(player2.userinfo, "name")
							p2len = min(len(name2), 31)
							if qtext.EqualN(s[start:], name2, p2len) {
								if fragmsg.hasmsg2 {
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

	switch fragmsg.type_ {
	case mt_death:
		c.fragstats[i].totaldeaths++
		c.fragstats[i].wdeaths[fragmsg.wclass_index]++

	case mt_suicide:
		c.fragstats[i].totalsuicides++
		c.fragstats[i].totaldeaths++

	case mt_fragged, mt_frags:
		if fragmsg.type_ == mt_fragged {
			killer, victim = j, i
		} else {
			killer, victim = i, j
		}

		c.fragstats[killer].kills[victim]++
		c.fragstats[killer].totalfrags++
		c.fragstats[killer].wkills[fragmsg.wclass_index]++

		c.fragstats[victim].deaths[killer]++
		c.fragstats[victim].totaldeaths++
		c.fragstats[victim].wdeaths[fragmsg.wclass_index]++

	case mt_frag:
		c.fragstats[i].totalfrags++
		c.fragstats[i].wkills[fragmsg.wclass_index]++

	case mt_tkilled, mt_tkills:
		if fragmsg.type_ == mt_tkilled {
			killer, victim = j, i
		} else {
			killer, victim = i, j
		}

		c.fragstats[killer].teamkills[victim]++
		c.fragstats[killer].totalteamkills++

		c.fragstats[victim].teamdeaths[killer]++
		c.fragstats[victim].totaldeaths++

	case mt_tkill:
		c.fragstats[i].totalteamkills++

	case mt_flagtouch:
		c.fragstats[i].touches++
		c.flag_touched = true

	case mt_flagdrop:
		c.fragstats[i].fumbles++
		c.flag_dropped = true

	case mt_flagcap:
		c.fragstats[i].captures++
		c.flag_captured = true
	}
}

func (c *Client) Stats_ParsePrint(s string, level int) {
	if !c.Stats_IsActive() {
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
			c.Stats_ParsePrintLine(s[start:])
			break
		}
		end += start + 1
		c.Stats_ParsePrintLine(s[start:end])
		start = end
	}
}

func (c *Client) Stats_Reset() {
	c.fragstats = [protocol.MaxClients]fragstats_t{}
	c.flag_touched, c.flag_dropped, c.flag_captured = false, false, false
}

func (c *Client) Stats_NewMap() {
	if c.stats_last_gamedir == "" || qtext.CompareFold(c.stats_last_gamedir, c.Cls.Gamedirfile) != 0 {
		if cl_loadFragfiles.Float() != 0 {
			c.stats_last_gamedir = qtext.Truncate(c.Cls.Gamedirfile, qtext.MaxOSPath)
			c.LoadFragFile("fragfile", true)
		} else {
			c.InitFragDefs()
		}
	}

	c.Stats_Reset()
}

func (c *Client) Stats_EnterSlot(num int) {
	if num < 0 || num >= protocol.MaxClients {
		sys.Fatalf("Stats_EnterSlot: num < 0 || num >= MAX_CLIENTS")
	}

	c.fragstats[num] = fragstats_t{}

	for i := 0; i < protocol.MaxClients; i++ {
		if c.Cl.Players[i].Name == "" || c.Cl.Players[i].Spectator != 0 {
			continue
		}
		if i == num {
			continue
		}

		c.fragstats[i].teamdeaths[num], c.fragstats[i].deaths[num] = 0, 0
		c.fragstats[i].teamkills[num], c.fragstats[i].kills[num] = 0, 0
	}
}

func (c *Client) Stats_GetBasicStats(num int, playerstats []int) {
	if num < 0 || num >= protocol.MaxClients {
		sys.Fatalf("Stats_EnterSlot: num < 0 || num >= MAX_CLIENTS")
	}

	playerstats[0] = c.fragstats[num].totalfrags
	playerstats[1] = c.fragstats[num].totaldeaths
	playerstats[2] = c.fragstats[num].totalteamkills
	playerstats[3] = c.fragstats[num].totalsuicides
}

func (c *Client) Stats_GetWeaponKills(num, count int, weaponstats []int) int {
	if num < 0 || num >= protocol.MaxClients {
		sys.Fatalf("Stats_EnterSlot: num < 0 || num >= MAX_CLIENTS")
	}

	if count < 0 || count > c.num_wclasses {
		return 1
	}

	for i := 0; i < count; i++ {
		weaponstats[i] = c.fragstats[num].wkills[i]
	}

	return 0
}

func (c *Client) Stats_GetWeaponKill(num int, weapon string) int {
	if num < 0 || num >= protocol.MaxClients {
		return 0
	}

	for i := 0; i < c.num_wclasses; i++ {
		if c.wclasses[i].shortname != "" {
			if c.wclasses[i].shortname == weapon {
				return c.fragstats[num].wkills[i]
			}
		} else {
			if c.wclasses[i].name == weapon {
				return c.fragstats[num].wkills[i]
			}
		}
	}
	return 0
}

func (c *Client) Stats_GetFlagStats(num int, playerstats []int) {
	if num < 0 || num >= protocol.MaxClients {
		sys.Fatalf("Stats_EnterSlot: num < 0 || num >= MAX_CLIENTS")
	}

	if !c.flag_touched && c.flag_dropped && c.flag_captured {
		playerstats[0] = c.fragstats[num].fumbles + c.fragstats[num].captures
	} else {
		playerstats[0] = c.fragstats[num].touches
	}

	playerstats[1] = c.fragstats[num].fumbles
	playerstats[2] = c.fragstats[num].captures
}

func (c *Client) Stats_IsActive() bool {
	return c.fragdefs.active && cl_parsefrags.Float() != 0
}

func (c *Client) Stats_IsFlagsParsed() bool {
	return c.Stats_IsActive() && c.fragdefs.flagalerts
}

func (c *Client) Stats_CvarInit() {
	cvar.Register(&cl_parsefrags)
	cvar.Register(&cl_loadFragfiles)
	cmd.AddCommand("loadFragfile", c.Load_FragFile_f)
}

func (c *Client) Stats_Init() {
	c.InitFragDefs()
}
