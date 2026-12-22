// Copyright (C) 2002-2003       A Nourai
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
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// match_tools.c: match naming macros, automatic demo/log/screenshot per
// match and the map groups

const MAX_STATIC_STRING = 1024

var (
	match_format_solo = cvar.Var{Name: "match_format_solo", Default: "solo/%n - [%M]"}
	match_format_coop = cvar.Var{Name: "match_format_coop", Default: "coop/%n - [%C_player_coop] - [%M]"}
	match_format_race = cvar.Var{Name: "match_format_race", Default: "race/%n - [race] - [%M]"}

	match_format_duel      = cvar.Var{Name: "match_format_duel", Default: "duel/%n - %p%v%e - [dmm%D] - [%M]"}
	match_format_ffa       = cvar.Var{Name: "match_format_ffa", Default: "ffa/%n - [%C_player_ffa] - [%M]"}
	match_format_2on2      = cvar.Var{Name: "match_format_2on2", Default: "2on2/%n - [%k%v%l] - [%M]"}
	match_format_3on3      = cvar.Var{Name: "match_format_3on3", Default: "tdm/%n - [%Oon%E_%t%v%e] - [%M]"}
	match_format_4on4      = cvar.Var{Name: "match_format_4on4", Default: "tdm/%n - [%Oon%E_%t%v%e] - [%M]"}
	match_format_tdm       = cvar.Var{Name: "match_format_tdm", Default: "tdm/%n - [%Oon%E_%t%v%e] - [%M]"}
	match_format_multiteam = cvar.Var{Name: "match_format_multiteam", Default: "tdm/%n - [%a_%b] - [%M]"}

	match_format_arena      = cvar.Var{Name: "match_format_arena", Default: "arena/%n - %p%v%e - [%F_frags] - [%M]"}
	match_format_tf_duel    = cvar.Var{Name: "match_format_tf_duel", Default: "tfduel/%n - %p%v%e [%M]"}
	match_format_tf_clanwar = cvar.Var{Name: "match_format_tf_clanwar", Default: "tfwar/%n - [%Oon%E_%t%v%e] - [%M]"}

	match_name_and    = cvar.Var{Name: "match_name_and", Default: "_&_"}
	match_name_versus = cvar.Var{Name: "match_name_versus", Default: "_vs_"}
	match_name_on     = cvar.Var{Name: "match_name_on", Default: "on"}
	match_name_nick   = cvar.Var{Name: "match_name_nick", Default: ""}
	match_name_spec   = cvar.Var{Name: "match_name_spec", Default: "(SPEC)"}
)

func MT_CleanString(str string, allow_spaces_and_slashes bool) string {
	badchars := " \\/?*:<>\"|"

	disallowed := badchars
	if allow_spaces_and_slashes {
		disallowed = badchars[3:]
	}

	cleanchar := func(c byte) byte {
		r := qtext.Readable[c]
		if r < ' ' || strings.IndexByte(disallowed, r) >= 0 {
			return '_'
		}
		return r
	}

	out := make([]byte, 0, len(str))
	in := 0
	for in < len(str) && len(out) < MAX_STATIC_STRING-1 {
		c := str[in]
		in++
		d := cleanchar(c)
		out = append(out, d)
		if d == '_' {
			for in < len(str) && cleanchar(str[in]) == '_' {
				in++
			}
		}
	}

	return qtext.CleanFileName(string(out))
}

func (c *Client) MT_PlayerName() string {
	return c.TP_PlayerName()
}

func (c *Client) MT_PlayerTeam() string {
	return c.TP_PlayerTeam()
}

func (c *Client) MT_EnemyName() string {
	myname := c.MT_PlayerName()

	for i := 0; i < protocol.MaxClients; i++ {
		if c.Cl.Players[i].Name != "" && c.Cl.Players[i].Spectator == 0 {
			name := protocol.InfoValue(c.Cl.Players[i].userinfo, "name")
			if name != myname {
				return name
			}
		}
	}

	return ""
}

func (c *Client) MT_EnemyTeam() string {
	myteam := c.MT_PlayerTeam()

	for i := 0; i < protocol.MaxClients; i++ {
		if c.Cl.Players[i].Name != "" && c.Cl.Players[i].Spectator == 0 {
			team := c.Cl.Players[i].Team
			if team != "" && team != myteam {
				return team
			}
		}
	}

	return ""
}

func (c *Client) MT_CountPlayers() int {
	return c.TP_CountPlayers()
}

func (c *Client) MT_CountTeamMembers(team string) int {
	count := 0

	for i := 0; i < protocol.MaxClients; i++ {
		if c.Cl.Players[i].Name == "" || c.Cl.Players[i].Spectator != 0 {
			continue
		}
		if c.Cl.Players[i].Team == team {
			count++
		}
	}

	return count
}

func (c *Client) MT_NameAndClean_TeamMembers(team string) string {
	namebuf := ""

	for i := 0; i < protocol.MaxClients; i++ {
		if c.Cl.Players[i].Name == "" || c.Cl.Players[i].Spectator != 0 {
			continue
		}

		if c.Cl.Players[i].Team == team {
			if namebuf != "" {
				namebuf = qtext.Append(namebuf, match_name_and.String(), MAX_STATIC_STRING)
			}

			namebuf = qtext.Append(namebuf, MT_CleanString(c.Cl.Players[i].Name, false), MAX_STATIC_STRING)
		}
	}

	return namebuf
}

func MT_MapName() string {
	return qtext.Truncate(TP_MapName(), qtext.MaxOSPath)
}

func (c *Client) MT_GetPlayerNames() (name1, name2 string) {
	var s1, s2 *string

	for i := 0; i < protocol.MaxClients; i++ {
		if c.Cl.Players[i].Name == "" || c.Cl.Players[i].Spectator != 0 {
			continue
		}

		if s1 == nil {
			s1 = &c.Cl.Players[i].Name
		} else {
			s2 = &c.Cl.Players[i].Name
			break
		}
	}

	if s1 != nil {
		name1 = *s1
	}

	if s2 != nil {
		name2 = *s2
	}
	return
}

func (c *Client) MT_GetTeamNames(teams *[protocol.MaxClients]string, max int) int {
	count := 0

	// C clears only sizeof(pointer) bytes here and leaves the rest of the
	// caller's array as it was
	*teams = [protocol.MaxClients]string{}

	for i := 0; i < protocol.MaxClients; i++ {
		if c.Cl.Players[i].Name == "" || c.Cl.Players[i].Spectator != 0 {
			continue
		}

		j := 0
		for ; j < i; j++ {
			if c.Cl.Players[j].Name == "" || c.Cl.Players[j].Spectator != 0 {
				continue
			}

			if c.Cl.Players[i].Team == c.Cl.Players[j].Team {
				break
			}
		}
		if j == i {
			teams[count] = c.Cl.Players[i].Team
			count++
		}
		if count == max {
			break
		}
	}
	return count
}

func (c *Client) MT_Serverinfo_Race() string {
	return qtext.Truncate(protocol.InfoValue(c.Cl.Serverinfo, "race"), qtext.MaxOSPath)
}

type matchtype_t int

const (
	mt_duel matchtype_t = iota
	mt_ffa
	mt_2on2
	mt_3on3
	mt_4on4
	mt_tdm
	mt_multiteam
	mt_arena
	mt_tf_duel
	mt_tf_clanwar
	mt_solo
	mt_coop
	mt_race
	mt_empty
	mt_unknown_gamedir
	mt_unknown
	mt_numtypes
)

type matchcvar_t struct {
	matchtype matchtype_t
	nickname  string
	format    *cvar.Var
	autosshot bool
}

var matchcvars = [mt_numtypes]matchcvar_t{
	{mt_duel, "duel", &match_format_duel, true},
	{mt_ffa, "ffa", &match_format_ffa, true},
	{mt_2on2, "2on2", &match_format_2on2, true},
	{mt_3on3, "3on3", &match_format_3on3, true},
	{mt_4on4, "4on4", &match_format_4on4, true},
	{mt_tdm, "tdm", &match_format_tdm, true},
	{mt_multiteam, "tdm", &match_format_multiteam, true},
	{mt_arena, "arena", &match_format_arena, true},
	{mt_tf_duel, "tfduel", &match_format_tf_duel, true},
	{mt_tf_clanwar, "tfclanwar", &match_format_tf_clanwar, true},
	{mt_solo, "solo", &match_format_solo, false},
	{mt_coop, "coop", &match_format_coop, false},
	{mt_race, "race", &match_format_race, false},
	{mt_empty, "empty", nil, false},
	{mt_unknown_gamedir, "unknown", nil, false},
	{mt_unknown, "unknown", nil, false},
}

type matchinfo_t struct {
	spectator       bool
	myname          string
	player1         string
	player2         string
	team1           string
	team2           string
	team1count      int
	team2count      int
	numteams        int
	team1names      string
	team2names      string
	multiteamnames  string
	multiteamcounts string
	maxteamsize     int
	numplayers      int
	timelimit       int
	fraglimit       int
	teamplay        int
	deathmatch      int
	mapname         string
	gamedir         string
	matchtype       matchtype_t
	day             string
	month           string
	year            string
	bigyear         string
	hour            string
	minute          string
	second          string
}

func (c *Client) MT_GetMatchType(matchinfo *matchinfo_t) matchtype_t {
	if matchinfo.numplayers < 1 {
		return mt_empty
	}

	if qtext.CompareFold(matchinfo.gamedir, "qw") == 0 && c.MT_Serverinfo_Race() == matchinfo.mapname {
		return mt_race
	}

	if matchinfo.numplayers < 2 {
		return mt_solo
	}

	if c.Cl.Teamfortress {
		if matchinfo.numplayers == 2 {
			return mt_tf_duel
		}
		if matchinfo.numteams < 2 {
			return mt_unknown
		}
		return mt_tf_clanwar
	}

	if strings.Contains(matchinfo.gamedir, "arena") {
		return mt_arena
	}

	if matchinfo.deathmatch == 0 {
		return mt_coop
	}

	if matchinfo.numplayers == 2 {
		if matchinfo.teamplay == 0 || matchinfo.numteams == 2 {
			return mt_duel
		}
		return mt_unknown
	}

	if matchinfo.teamplay == 0 || matchinfo.maxteamsize <= 1 {
		return mt_ffa
	}

	if matchinfo.numteams != 2 {
		if matchinfo.numteams > 2 {
			return mt_multiteam
		}
		return mt_unknown
	}

	switch matchinfo.maxteamsize {
	case 2:
		return mt_2on2
	case 3:
		return mt_3on3
	case 4:
		return mt_4on4
	default:
		return mt_tdm
	}
}

func (c *Client) MT_GetMatchInfo() *matchinfo_t {
	var teamnames [protocol.MaxClients]string

	c.mt_matchinfo = matchinfo_t{}
	matchinfo := &c.mt_matchinfo
	numteams := c.MT_GetTeamNames(&teamnames, protocol.MaxClients)

	matchinfo.spectator = c.Cl.Spectator != 0
	matchinfo.myname = qtext.Truncate(c.MT_PlayerName(), protocol.MaxInfoString)

	if c.Cl.Spectator != 0 {
		matchinfo.player1, matchinfo.player2 = c.MT_GetPlayerNames()
		matchinfo.team1 = qtext.Truncate(teamnames[0], protocol.MaxInfoString)
		matchinfo.team2 = qtext.Truncate(teamnames[1], protocol.MaxInfoString)
	} else {
		matchinfo.player1 = qtext.Truncate(c.MT_PlayerName(), protocol.MaxInfoString)
		matchinfo.player2 = qtext.Truncate(c.MT_EnemyName(), protocol.MaxInfoString)
		matchinfo.team1 = qtext.Truncate(c.MT_PlayerTeam(), protocol.MaxInfoString)
		matchinfo.team2 = qtext.Truncate(c.MT_EnemyTeam(), protocol.MaxInfoString)
	}

	matchinfo.team1count = c.MT_CountTeamMembers(matchinfo.team1)
	matchinfo.team2count = c.MT_CountTeamMembers(matchinfo.team2)
	matchinfo.numteams = numteams
	matchinfo.team1names = qtext.Truncate(c.MT_NameAndClean_TeamMembers(matchinfo.team1), MAX_STATIC_STRING)
	matchinfo.team2names = qtext.Truncate(c.MT_NameAndClean_TeamMembers(matchinfo.team2), MAX_STATIC_STRING)

	matchinfo.myname = qtext.Truncate(MT_CleanString(matchinfo.myname, false), protocol.MaxInfoString)
	matchinfo.player1 = qtext.Truncate(MT_CleanString(matchinfo.player1, false), protocol.MaxInfoString)
	matchinfo.player2 = qtext.Truncate(MT_CleanString(matchinfo.player2, false), protocol.MaxInfoString)
	matchinfo.team1 = qtext.Truncate(MT_CleanString(matchinfo.team1, false), protocol.MaxInfoString)
	matchinfo.team2 = qtext.Truncate(MT_CleanString(matchinfo.team2, false), protocol.MaxInfoString)

	for i := 0; i < numteams; i++ {
		matchinfo.multiteamnames = qtext.Append(matchinfo.multiteamnames, MT_CleanString(teamnames[i], false), MAX_STATIC_STRING)
		if i < numteams-1 {
			matchinfo.multiteamnames = qtext.Append(matchinfo.multiteamnames, match_name_versus.String(), MAX_STATIC_STRING)
		}
	}

	maxteamsize := 0
	for i := 0; i < numteams; i++ {
		teamsize := c.MT_CountTeamMembers(teamnames[i])
		if teamnames[i] != "" {
			maxteamsize = max(maxteamsize, teamsize)
		}
		matchinfo.multiteamcounts = qtext.Append(matchinfo.multiteamcounts, fmt.Sprintf("%d", teamsize), 128)
		if i < numteams-1 {
			matchinfo.multiteamcounts = qtext.Append(matchinfo.multiteamcounts, match_name_on.String(), 128)
		}
	}
	matchinfo.maxteamsize = maxteamsize

	matchinfo.numplayers = c.MT_CountPlayers()

	matchinfo.timelimit = qtext.ParseInt(protocol.InfoValue(c.Cl.Serverinfo, "timelimit"))
	matchinfo.fraglimit = qtext.ParseInt(protocol.InfoValue(c.Cl.Serverinfo, "fraglimit"))
	matchinfo.teamplay = qtext.ParseInt(protocol.InfoValue(c.Cl.Serverinfo, "teamplay"))
	matchinfo.deathmatch = c.Cl.deathmatch

	matchinfo.mapname = qtext.Truncate(MT_MapName(), qtext.MaxOSPath)
	matchinfo.gamedir = qtext.Truncate(c.Cls.Gamedirfile, qtext.MaxOSPath)

	matchinfo.matchtype = c.MT_GetMatchType(matchinfo)

	// strftime with %d %m %y %Y %H %M %S
	now := time.Now()
	matchinfo.day = now.Format("02")
	matchinfo.month = now.Format("01")
	matchinfo.year = now.Format("06")
	matchinfo.bigyear = now.Format("2006")
	matchinfo.hour = now.Format("15")
	matchinfo.minute = now.Format("04")
	matchinfo.second = now.Format("05")

	return matchinfo
}

func MT_Macrolist_f() {
	if qtext.Argc() != 1 {
		console.Printf("%s: no arguments expected\n", qtext.Argv(0))
	}

	console.Printf("\x02The following macros can be used to name your matches\n")
	console.Printf("\x02The square brackets apply when spectating a match\n\n")
	console.Printf("\x02%%n")
	console.Printf(" - your nick [followed by match_name_spec]\n")
	console.Printf("\x02%%p")
	console.Printf(" - your name [player1's name]\n")
	console.Printf("\x02%%t")
	console.Printf(" - your team [team1's name]\n")
	console.Printf("\x02%%e")
	console.Printf(" - enemy nick in duels, enemy team in tp [player2/team2]\n")

	console.Printf("\x02%%k")
	console.Printf(" - names of players on your team [team1]\n")
	console.Printf("\x02%%l")
	console.Printf(" - names of players on enemy team [team2]\n")

	console.Printf("\x02%%O")
	console.Printf(" - number of teammates [number on team1]\n")
	console.Printf("\x02%%E")
	console.Printf(" - number of enemies [number on team2]\n")
	console.Printf("\x02%%C")
	console.Printf(" - number of players on the server\n")

	console.Printf("\x02%%a")
	console.Printf(" - team counts separated by match_name_on (eg 4on3on4)\n")
	console.Printf("\x02%%b")
	console.Printf(" - team names separated by match_name_versus\n")
	console.Printf("\x02%%v")
	console.Printf(" - shortcut for $match_name_versus\n")

	console.Printf("\x02%%T")
	console.Printf(" - timelimit on the server\n")
	console.Printf("\x02%%F")
	console.Printf(" - fraglimit n the server\n")
	console.Printf("\x02%%p")
	console.Printf(" - teamplay setting on the server\n")
	console.Printf("\x02%%D")
	console.Printf(" - deathmatch mode on the server\n")

	console.Printf("\x02%%M")
	console.Printf(" - mapname\n")
	console.Printf("\x02%%G")
	console.Printf(" - gamedir (eg. qw, fortress, arena, etc)\n")

	console.Printf("\x02%%d")
	console.Printf(" - day\n")
	console.Printf("\x02%%m")
	console.Printf(" - month\n")
	console.Printf("\x02%%H")
	console.Printf(" - hour\n")
	console.Printf("\x02%%Q")
	console.Printf(" - minute\n")
	console.Printf("\x02%%S")
	console.Printf(" - second\n")
	console.Printf("\x02%%y")
	console.Printf(" - year (without century)\n")
	console.Printf("\x02%%Y")
	console.Printf(" - year (with century)\n")
}

func (c *Client) MT_ParseFormat(format string, matchinfo *matchinfo_t) string {
	buf := make([]byte, 0, MAX_STATIC_STRING)
	in := 0

	for in < len(format) && len(buf) < MAX_STATIC_STRING-1 {
		ch := format[in]
		in++
		if ch == '%' && in < len(format) {
			var temp string
			ch = format[in]
			in++
			switch ch {
			case '%':
				temp = "%"
			case 'n':
				if match_name_nick.String() != "" {
					temp = match_name_nick.String()
				} else {
					temp = matchinfo.myname
				}
				if c.Cl.Spectator != 0 {
					temp = fmt.Sprintf("%s%s", temp, match_name_spec.String())
				}
			case 'p':
				temp = matchinfo.player1
			case 't':
				temp = matchinfo.team1
			case 'e':
				if matchinfo.numplayers == 2 {
					temp = matchinfo.player2
				} else {
					temp = matchinfo.team2
				}
			case 'k':
				temp = matchinfo.team1names
			case 'l':
				temp = matchinfo.team2names
			case 'O':
				if matchinfo.teamplay != 0 {
					temp = fmt.Sprintf("%d", matchinfo.team1count)
				} else {
					temp = "1"
				}
			case 'E':
				if matchinfo.teamplay != 0 {
					temp = fmt.Sprintf("%d", matchinfo.team2count)
				} else {
					temp = fmt.Sprintf("%d", matchinfo.numplayers-1)
				}
			case 'C':
				temp = fmt.Sprintf("%d", matchinfo.numplayers)
			case 'a':
				temp = matchinfo.multiteamcounts
			case 'b':
				temp = matchinfo.multiteamnames
			case 'v':
				temp = match_name_versus.String()
			case 'T':
				temp = fmt.Sprintf("%d", matchinfo.timelimit)
			case 'F':
				temp = fmt.Sprintf("%d", matchinfo.fraglimit)
			case 'N':
				temp = fmt.Sprintf("%d", matchinfo.teamplay)
			case 'D':
				temp = fmt.Sprintf("%d", matchinfo.deathmatch)
			case 'M':
				temp = matchinfo.mapname
			case 'G':
				temp = matchinfo.gamedir
			case 'd':
				temp = matchinfo.day
			case 'm':
				temp = matchinfo.month
			case 'y':
				temp = matchinfo.year
			case 'Y':
				temp = matchinfo.bigyear
			case 'H':
				temp = matchinfo.hour
			case 'Q':
				temp = matchinfo.minute
			case 'S':
				temp = matchinfo.second
			default:
				temp = fmt.Sprintf("%%%c", ch)
			}
			buf = append(buf, qtext.Truncate(temp, MAX_STATIC_STRING-len(buf))...)
		} else {
			buf = append(buf, ch)
		}
	}

	return string(buf)
}

func (c *Client) MT_NameForMatchInfo(matchinfo *matchinfo_t) string {
	var format string

	switch matchinfo.matchtype {
	case mt_empty:
		format = "%n - [%M]"
	case mt_unknown_gamedir:
		format = "%n - [gamedir - %G, %C players] - [%M]"
	case mt_unknown:
		format = "%n - [Unknown Game, gamedir - %G, %C players] - [%M]"
	default:
		if matchinfo.matchtype >= 0 && matchinfo.matchtype < mt_numtypes {
			if matchcvars[matchinfo.matchtype].format == nil {
				sys.Fatalf("MT_NameForMatchInfo: NULL format")
			}
			format = matchcvars[matchinfo.matchtype].format.String()
		} else {
			sys.Fatalf("Macro_Matchdesc : Unknown match type %d", matchinfo.matchtype)
		}
	}

	return MT_CleanString(c.MT_ParseFormat(format, matchinfo), true)
}

func (c *Client) Macro_MatchName() string {
	if c.Cls.State < Ca_active {
		return "No match in progress"
	}
	return c.MT_NameForMatchInfo(c.MT_GetMatchInfo())
}

func (c *Client) MT_MatchName() string {
	return qtext.Truncate(c.Macro_MatchName(), MAX_STATIC_STRING)
}

const MT_SCOREBOARD_SHOWIME = 4

var (
	match_auto_record     = cvar.Var{Name: "match_auto_record", Default: "0"}
	match_auto_logconsole = cvar.Var{Name: "match_auto_logconsole", Default: "0"}
	match_auto_sshot      = cvar.Var{Name: "match_auto_sshot", Default: "0"}
	match_auto_minlength  = cvar.Var{Name: "match_auto_minlength", Default: "30"}
	match_auto_spectating = cvar.Var{Name: "match_auto_spectating", Default: "0"}
)

type mt_matchstate_t struct {
	standby      bool
	intermission int
	status       int
	starttime    float32
	endtime      float32
	matchname    string
	matchtype    matchtype_t
}

func (c *Client) MT_Delayed_EndMatch() {
	c.matchstate.endtime = 0

	c.Log_AutoLogging_StopMatch()
	c.CL_AutoRecord_StopMatch()
}

func (c *Client) MT_EndMatch() {
	c.MT_TakeScreenshot()

	if c.matchstate.status == 0 {
		return
	}

	c.matchstate.starttime = 0
	c.matchstate.status = 0
	c.matchstate.endtime = float32(c.Cls.Realtime)
}

func (c *Client) MT_CancelMatch() {
	if c.matchstate.endtime != 0 {
		c.MT_Delayed_EndMatch()
	}

	if c.matchstate.status == 0 {
		return
	}

	c.matchstate.starttime = 0
	c.matchstate.status = 0
	c.matchstate.endtime = 0

	c.Log_AutoLogging_CancelMatch()
	c.CL_AutoRecord_CancelMatch()
}

func (c *Client) MT_StartMatch() {
	if c.matchstate.endtime != 0 {
		c.MT_Delayed_EndMatch()
	}

	if c.matchstate.status != 0 {
		c.MT_CancelMatch()
	}

	c.matchstate.status = 1
	c.matchstate.starttime = float32(c.Cls.Realtime)
	c.matchstate.endtime = 0

	if c.Cls.State < Ca_active {
		c.matchstate.matchtype = mt_empty
		c.matchstate.matchname = qtext.Truncate("No match in progress", 2*qtext.MaxOSPath)
	} else {
		matchinfo := c.MT_GetMatchInfo()
		c.matchstate.matchtype = matchinfo.matchtype
		c.matchstate.matchname = qtext.Truncate(c.MT_NameForMatchInfo(matchinfo), 2*qtext.MaxOSPath)
	}

	c.CL_AutoRecord_StartMatch(c.matchstate.matchname)
	c.Log_AutoLogging_StartMatch(c.matchstate.matchname)

	c.Stats_Reset()
}

func (c *Client) MT_ClearClientState() {
	c.matchstate = mt_matchstate_t{}
}

func (c *Client) MT_Frame() {
	if c.matchstate.endtime != 0 && c.Cls.Realtime >= float64(c.matchstate.endtime+MT_SCOREBOARD_SHOWIME) {
		c.MT_Delayed_EndMatch()
	}

	if c.Cls.State != Ca_active || c.Cls.Demoplayback {
		return
	}

	if c.matchstate.standby && !c.Cl.Standby && c.Cl.Intermission == 0 {
		if c.Cl.Spectator == 0 || match_auto_spectating.Float() != 0 {
			c.MT_StartMatch()
		}
	}

	if c.matchstate.intermission == 0 && c.Cl.Intermission != 0 {
		c.MT_EndMatch()
	} else if c.matchstate.status != 0 && !c.matchstate.standby && c.Cl.Standby {
		c.MT_CancelMatch()
	}

	c.matchstate.standby = c.Cl.Standby
	c.matchstate.intermission = c.Cl.Intermission
}

func (c *Client) MT_NewMap() {
	c.MT_CancelMatch()
	c.MT_ClearClientState()
}

func (c *Client) MT_Disconnect() {
	c.MT_CancelMatch()
	c.MT_ClearClientState()
}

func (c *Client) MT_TempDirectory() string {
	if c.mt_tempdir == "" {
		c.mt_tempdir = qtext.Snprintf(qtext.MaxOSPath*2, "%s/classicq/temp", fs.BaseDir)
	}

	return c.mt_tempdir
}

func (c *Client) MT_SaveMatch_f() {
	demo_status := c.CL_AutoRecord_Status()
	log_status := c.Log_AutoLogging_Status()

	if (demo_status&2) != 0 || (log_status&2) != 0 {
		console.Printf("\x02Saving match...\n")
		c.CL_AutoRecord_SaveMatch()
		c.Log_AutoLogging_SaveMatch()
	} else {
		if (demo_status&1) != 0 || (log_status&1) != 0 {
			if (demo_status&1) != 0 && (log_status&1) != 0 {
				console.Printf("Auto demo recording and console logging still in progress\n")
			} else if (demo_status & 1) != 0 {
				console.Printf("Auto demo recording still in progress\n")
			} else if (log_status & 1) != 0 {
				console.Printf("Auto console logging still in progress\n")
			}
		} else {
			console.Printf("Nothing to save!\n")
		}
	}
}

func (c *Client) MT_Match_ForceStart_f() {
	switch qtext.Argc() {
	case 1:
		if c.Cls.State != Ca_active || c.Cls.Demoplayback {
			console.Printf("You must be connected to a server before using \"%s\"\n", qtext.Argv(0))
			return
		}
		c.MT_StartMatch()
	default:
		console.Printf("%s : no arguments expected\n", qtext.Argv(0))
	}
}

func (c *Client) MT_TakeScreenshot() {
	if match_auto_sshot.Float() == 0 || (c.Cl.Spectator != 0 && match_auto_spectating.Float() == 0) {
		return
	}

	// don't bother screen-shotting solo games etc
	if !matchcvars[c.matchstate.matchtype].autosshot {
		return
	}

	// make sure there are actually some frags on the board, and somebody besides us
	have_opponent := false
	for i := 0; i < protocol.MaxClients; i++ {
		if c.Cl.Players[i].Name == "" || c.Cl.Players[i].Spectator != 0 {
			continue
		}
		if i != c.Cl.Playernum {
			have_opponent = true
		}
	}
	if !have_opponent {
		console.Printf("Auto screenshot cancelled\n")
		return
	}

	if c.matchstate.status == 0 {
		matchinfo := c.MT_GetMatchInfo()
		c.matchstate.matchtype = matchinfo.matchtype
		c.matchstate.matchname = qtext.Truncate(c.MT_NameForMatchInfo(matchinfo), 2*qtext.MaxOSPath)
	}
	c.SCR_AutoScreenshot(c.matchstate.matchname)
}

func (c *Client) SCR_AutoScreenshot(matchname string) {
	if c.Cl.Intermission == 1 {
		c.Scr_autosshot_countdown = c.renderer.NumPages
		c.Auto_matchname = qtext.Truncate(matchname, 2*qtext.MaxOSPath)
	}
}

const MAX_GROUP_MEMBERS = 36

type mapgroup_t struct {
	groupname  string
	members    [MAX_GROUP_MEMBERS]string
	next, prev *mapgroup_t
	system     bool
	nummembers int
}

func (c *Client) FIRSTUSERGROUP() *mapgroup_t {
	if c.last_system_mapgroup != nil {
		return c.last_system_mapgroup.next
	}
	return c.mapgroups
}

func (c *Client) GetGroupWithName(groupname string) *mapgroup_t {
	for node := c.mapgroups; node != nil; node = node.next {
		if qtext.CompareFold(node.groupname, groupname) == 0 {
			return node
		}
	}
	return nil
}

func (c *Client) GetGroupWithMember(member string) *mapgroup_t {
	for node := c.mapgroups; node != nil; node = node.next {
		for j := 0; j < node.nummembers; j++ {
			if qtext.CompareFold(node.members[j], member) == 0 {
				return node
			}
		}
	}
	return nil
}

func (c *Client) DeleteMapGroup(group *mapgroup_t) {
	if group == nil {
		return
	}

	if group.prev != nil {
		group.prev.next = group.next
	}
	if group.next != nil {
		group.next.prev = group.prev
	}

	if group == c.mapgroups {
		c.mapgroups = c.mapgroups.next
		if group == c.last_system_mapgroup {
			c.last_system_mapgroup = nil
		}
	} else if group == c.last_system_mapgroup {
		c.last_system_mapgroup = c.last_system_mapgroup.prev
	}
}

func ResetGroupMembers(group *mapgroup_t) {
	if group == nil {
		return
	}

	for i := 0; i < group.nummembers; i++ {
		group.members[i] = ""
	}

	group.nummembers = 0
}

func DeleteGroupMember(group *mapgroup_t, member string) {
	if group == nil {
		return
	}

	i := 0
	for ; i < group.nummembers; i++ {
		if qtext.CompareFold(member, group.members[i]) == 0 {
			break
		}
	}

	if i == group.nummembers {
		return
	}

	if i < group.nummembers-1 {
		copy(group.members[i:], group.members[i+1:group.nummembers])
	}

	group.nummembers--
}

func AddGroupMember(group *mapgroup_t, member string) {
	if group == nil || group.nummembers == MAX_GROUP_MEMBERS {
		return
	}

	for i := 0; i < group.nummembers; i++ {
		if qtext.CompareFold(member, group.members[i]) == 0 {
			return
		}
	}

	group.members[group.nummembers] = qtext.Truncate(member, qtext.MaxQPath)
	group.nummembers++
}

func (c *Client) MT_MapGroup_f() {
	removeflag := false

	argc := qtext.Argc()
	if argc == 1 {
		if c.FIRSTUSERGROUP() == nil {
			console.Printf("No map groups defined\n")
		} else {
			for node := c.FIRSTUSERGROUP(); node != nil; node = node.next {
				console.Printf("\x02%s: ", node.groupname)
				for j := 0; j < node.nummembers; j++ {
					console.Printf("%s ", node.members[j])
				}
				console.Printf("\n")
			}
		}
		return
	}

	groupname := qtext.Argv(1)

	if argc == 2 && qtext.CompareFold(groupname, "clear") == 0 {
		var tempnode *mapgroup_t
		for node := c.FIRSTUSERGROUP(); node != nil; node = tempnode {
			tempnode = node.next
			c.DeleteMapGroup(node)
		}
		return
	}

	if !qtext.ValidFileName(groupname) {
		console.Printf("Error: %s is not a valid map group name\n", groupname)
		return
	}

	group := c.GetGroupWithName(groupname)

	if argc == 2 {
		if group == nil {
			console.Printf("No map group named \"%s\"\n", groupname)
		} else {
			console.Printf("\x02%s: ", groupname)
			for j := 0; j < group.nummembers; j++ {
				console.Printf("%s ", group.members[j])
			}
			console.Printf("\n")
		}
		return
	}

	if group != nil && group.system {
		console.Printf("Cannot modify system group \"%s\"\n", groupname)
		return
	}

	if argc == 3 && qtext.CompareFold(qtext.Argv(2), "clear") == 0 {
		if group == nil {
			console.Printf("\"%s\" is not a map group name\n", groupname)
		} else {
			c.DeleteMapGroup(group)
		}
		return
	}

	if group == nil {
		group = &mapgroup_t{}
		group.groupname = qtext.Truncate(groupname, qtext.MaxQPath)
		group.system = !c.mapgroups_init
		if c.mapgroups != nil {
			tempnode := c.mapgroups
			for ; tempnode.next != nil; tempnode = tempnode.next {
			}
			tempnode.next = group
			group.prev = tempnode
		} else {
			c.mapgroups = group
		}
	} else {
		member := qtext.Argv(2)
		if qtext.At(member, 0) != '+' && qtext.At(member, 0) != '-' {
			ResetGroupMembers(group)
		}
	}

	for i := 2; i < argc; i++ {
		member := qtext.Argv(i)
		if qtext.At(member, 0) == '+' {
			removeflag = false
			member = member[1:]
		} else if qtext.At(member, 0) == '-' {
			removeflag = true
			member = member[1:]
		}

		if !removeflag {
			if tempnode := c.GetGroupWithMember(member); tempnode != nil && tempnode != group {
				if cvar.WarnCmd.Float() != 0 || cvar.Developer.Float() != 0 {
					console.Printf("Warning: \"%s\" is already a member of group \"%s\"...ignoring\n", member, tempnode.groupname)
				}
				continue
			}
		}

		if removeflag {
			DeleteGroupMember(group, member)
		} else {
			AddGroupMember(group, member)
		}
	}

	if group.nummembers == 0 {
		c.DeleteMapGroup(group)
	}
}

func (c *Client) MT_AddMapGroups() {
	qtext.Tokenize("mapgroup exmy start e1m1 e1m2 e1m3 e1m4 e1m5 e1m6 e1m7 e1m8 e2m1 e2m2 e2m3 e2m4 e2m5 e2m6 e2m7 e3m1 e3m2 e3m3 e3m4 e3m5 e3m6 e3m7 e4m1 e4m2 e4m3 e4m4 e4m5 e4m6 e4m7 e4m8")
	c.MT_MapGroup_f()

	tempnode := c.mapgroups
	for ; tempnode.next != nil; tempnode = tempnode.next {
	}
	c.last_system_mapgroup = tempnode

	c.mapgroups_init = true
}

// "" stands for the NULL of C
func (c *Client) MT_GetMapGroupName(mapname string, system *bool) string {
	group := c.GetGroupWithMember(mapname)
	if group != nil && mapname != group.groupname {
		if system != nil {
			*system = group.system
		}
		return group.groupname
	}
	return ""
}

func (c *Client) DumpMapGroups(f io.Writer) {
	if c.FIRSTUSERGROUP() == nil {
		fmt.Fprintf(f, "mapgroup clear\n")
		return
	}
	for node := c.FIRSTUSERGROUP(); node != nil; node = node.next {
		fmt.Fprintf(f, "mapgroup %s ", node.groupname)
		for j := 0; j < node.nummembers; j++ {
			fmt.Fprintf(f, "%s ", node.members[j])
		}
		fmt.Fprintf(f, "\n")
	}
}

func (c *Client) Macro_MatchType() string {
	if c.Cls.State < Ca_active {
		return "No match in progress"
	}

	matchinfo := c.MT_GetMatchInfo()

	return matchcvars[matchinfo.matchtype].nickname
}

func (c *Client) MT_CvarInit() {
	cmd.AddMacro("matchname", c.Macro_MatchName)
	cmd.AddMacro("matchtype", c.Macro_MatchType)

	cmd.AddCommand("match_format_macrolist", MT_Macrolist_f)
	cmd.AddCommand("match_forcestart", c.MT_Match_ForceStart_f)
	cmd.AddCommand("match_save", c.MT_SaveMatch_f)
	cmd.AddCommand("mapgroup", c.MT_MapGroup_f)

	cvar.SetGroup(cvar.GroupMatchTools)
	cvar.Register(&match_format_solo)
	cvar.Register(&match_format_coop)
	cvar.Register(&match_format_race)
	cvar.Register(&match_format_duel)
	cvar.Register(&match_format_ffa)
	cvar.Register(&match_format_2on2)
	cvar.Register(&match_format_3on3)
	cvar.Register(&match_format_4on4)
	cvar.Register(&match_format_tdm)
	cvar.Register(&match_format_multiteam)
	cvar.Register(&match_format_arena)
	cvar.Register(&match_format_tf_duel)
	cvar.Register(&match_format_tf_clanwar)

	cvar.Register(&match_name_and)
	cvar.Register(&match_name_versus)
	cvar.Register(&match_name_on)

	cvar.Register(&match_name_nick)
	cvar.Register(&match_name_spec)

	cvar.Register(&match_auto_record)
	cvar.Register(&match_auto_logconsole)
	cvar.Register(&match_auto_sshot)
	cvar.Register(&match_auto_minlength)
	cvar.Register(&match_auto_spectating)

	cvar.ResetGroup()
}

func (c *Client) MT_Init() {
	sys.Mkdir(fmt.Sprintf("%s/classicq/temp", fs.BaseDir))

	c.MT_ClearClientState()

	c.MT_AddMapGroups()
}
