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

package client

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

const maxStaticString = 1024

var (
	matchFormatSolo = cvar.Var{Name: "match_format_solo", Default: "solo/%n - [%M]"}
	matchFormatCoop = cvar.Var{Name: "match_format_coop", Default: "coop/%n - [%C_player_coop] - [%M]"}
	matchFormatRace = cvar.Var{Name: "match_format_race", Default: "race/%n - [race] - [%M]"}

	matchFormatDuel      = cvar.Var{Name: "match_format_duel", Default: "duel/%n - %p%v%e - [dmm%D] - [%M]"}
	matchFormatFFA       = cvar.Var{Name: "match_format_ffa", Default: "ffa/%n - [%C_player_ffa] - [%M]"}
	matchFormat2on2      = cvar.Var{Name: "match_format_2on2", Default: "2on2/%n - [%k%v%l] - [%M]"}
	matchFormat3on3      = cvar.Var{Name: "match_format_3on3", Default: "tdm/%n - [%Oon%E_%t%v%e] - [%M]"}
	matchFormat4on4      = cvar.Var{Name: "match_format_4on4", Default: "tdm/%n - [%Oon%E_%t%v%e] - [%M]"}
	matchFormatTDM       = cvar.Var{Name: "match_format_tdm", Default: "tdm/%n - [%Oon%E_%t%v%e] - [%M]"}
	matchFormatMultiTeam = cvar.Var{Name: "match_format_multiteam", Default: "tdm/%n - [%a_%b] - [%M]"}

	matchFormatArena     = cvar.Var{Name: "match_format_arena", Default: "arena/%n - %p%v%e - [%F_frags] - [%M]"}
	matchFormatTFDuel    = cvar.Var{Name: "match_format_tf_duel", Default: "tfduel/%n - %p%v%e [%M]"}
	matchFormatTFClanWar = cvar.Var{Name: "match_format_tf_clanwar", Default: "tfwar/%n - [%Oon%E_%t%v%e] - [%M]"}

	matchNameAnd    = cvar.Var{Name: "match_name_and", Default: "_&_"}
	matchNameVersus = cvar.Var{Name: "match_name_versus", Default: "_vs_"}
	matchNameOn     = cvar.Var{Name: "match_name_on", Default: "on"}
	matchNameNick   = cvar.Var{Name: "match_name_nick", Default: ""}
	matchNameSpec   = cvar.Var{Name: "match_name_spec", Default: "(SPEC)"}
)

func cleanString(str string, allowSpacesAndSlashes bool) string {
	badchars := " \\/?*:<>\"|"

	disallowed := badchars
	if allowSpacesAndSlashes {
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
	for in < len(str) && len(out) < maxStaticString-1 {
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

func (c *Client) matchPlayerName() string {
	return c.playerName()
}

func (c *Client) matchPlayerTeam() string {
	return c.playerTeam()
}

func (c *Client) enemyName() string {
	myname := c.matchPlayerName()

	for i := 0; i < protocol.MaxClients; i++ {
		if c.Game.Players[i].Name != "" && c.Game.Players[i].Spectator == 0 {
			name := protocol.InfoValue(c.Game.Players[i].userInfo, "name")
			if name != myname {
				return name
			}
		}
	}

	return ""
}

func (c *Client) enemyTeam() string {
	myteam := c.matchPlayerTeam()

	for i := 0; i < protocol.MaxClients; i++ {
		if c.Game.Players[i].Name != "" && c.Game.Players[i].Spectator == 0 {
			team := c.Game.Players[i].Team
			if team != "" && team != myteam {
				return team
			}
		}
	}

	return ""
}

func (c *Client) matchCountPlayers() int {
	return c.CountPlayers()
}

func (c *Client) countTeamMembers(team string) int {
	count := 0

	for i := 0; i < protocol.MaxClients; i++ {
		if c.Game.Players[i].Name == "" || c.Game.Players[i].Spectator != 0 {
			continue
		}
		if c.Game.Players[i].Team == team {
			count++
		}
	}

	return count
}

func (c *Client) nameAndCleanTeamMembers(team string) string {
	namebuf := ""

	for i := 0; i < protocol.MaxClients; i++ {
		if c.Game.Players[i].Name == "" || c.Game.Players[i].Spectator != 0 {
			continue
		}

		if c.Game.Players[i].Team == team {
			if namebuf != "" {
				namebuf = qtext.Append(namebuf, matchNameAnd.String(), maxStaticString)
			}

			namebuf = qtext.Append(namebuf, cleanString(c.Game.Players[i].Name, false), maxStaticString)
		}
	}

	return namebuf
}

func matchMapName() string {
	return qtext.Truncate(mapName(), qtext.MaxOSPath)
}

func (c *Client) playerNames() (name1, name2 string) {
	var s1, s2 *string

	for i := 0; i < protocol.MaxClients; i++ {
		if c.Game.Players[i].Name == "" || c.Game.Players[i].Spectator != 0 {
			continue
		}

		if s1 == nil {
			s1 = &c.Game.Players[i].Name
		} else {
			s2 = &c.Game.Players[i].Name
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

func (c *Client) teamNames(teams *[protocol.MaxClients]string, max int) int {
	count := 0

	// C clears only sizeof(pointer) bytes here and leaves the rest of the
	// caller's array as it was
	*teams = [protocol.MaxClients]string{}

	for i := 0; i < protocol.MaxClients; i++ {
		if c.Game.Players[i].Name == "" || c.Game.Players[i].Spectator != 0 {
			continue
		}

		j := 0
		for ; j < i; j++ {
			if c.Game.Players[j].Name == "" || c.Game.Players[j].Spectator != 0 {
				continue
			}

			if c.Game.Players[i].Team == c.Game.Players[j].Team {
				break
			}
		}
		if j == i {
			teams[count] = c.Game.Players[i].Team
			count++
		}
		if count == max {
			break
		}
	}
	return count
}

func (c *Client) serverInfoRace() string {
	return qtext.Truncate(protocol.InfoValue(c.Game.ServerInfo, "race"), qtext.MaxOSPath)
}

type matchType int

const (
	matchDuel matchType = iota
	matchFFA
	match2on2
	match3on3
	match4on4
	matchTDM
	matchMultiTeam
	matchArena
	matchTFDuel
	matchTFClanWar
	matchSolo
	matchCoop
	matchRace
	matchEmpty
	matchUnknownGameDir
	matchUnknown
	numMatchTypes
)

type matchVar struct {
	matchType matchType
	nickname  string
	format    *cvar.Var
	autoShot  bool
}

var matchVars = [numMatchTypes]matchVar{
	{matchDuel, "duel", &matchFormatDuel, true},
	{matchFFA, "ffa", &matchFormatFFA, true},
	{match2on2, "2on2", &matchFormat2on2, true},
	{match3on3, "3on3", &matchFormat3on3, true},
	{match4on4, "4on4", &matchFormat4on4, true},
	{matchTDM, "tdm", &matchFormatTDM, true},
	{matchMultiTeam, "tdm", &matchFormatMultiTeam, true},
	{matchArena, "arena", &matchFormatArena, true},
	{matchTFDuel, "tfduel", &matchFormatTFDuel, true},
	{matchTFClanWar, "tfclanwar", &matchFormatTFClanWar, true},
	{matchSolo, "solo", &matchFormatSolo, false},
	{matchCoop, "coop", &matchFormatCoop, false},
	{matchRace, "race", &matchFormatRace, false},
	{matchEmpty, "empty", nil, false},
	{matchUnknownGameDir, "unknown", nil, false},
	{matchUnknown, "unknown", nil, false},
}

type matchInfo struct {
	spectator       bool
	myname          string
	player1         string
	player2         string
	team1           string
	team2           string
	team1Count      int
	team2Count      int
	numTeams        int
	team1Names      string
	team2Names      string
	multiTeamNames  string
	multiTeamCounts string
	maxTeamSize     int
	numPlayers      int
	timeLimit       int
	fragLimit       int
	teamplay        int
	deathmatch      int
	mapName         string
	gameDir         string
	matchType       matchType
	day             string
	month           string
	year            string
	bigYear         string
	hour            string
	minute          string
	second          string
}

func (c *Client) currentMatchType(matchinfo *matchInfo) matchType {
	if matchinfo.numPlayers < 1 {
		return matchEmpty
	}

	if qtext.CompareFold(matchinfo.gameDir, "qw") == 0 && c.serverInfoRace() == matchinfo.mapName {
		return matchRace
	}

	if matchinfo.numPlayers < 2 {
		return matchSolo
	}

	if c.Game.TeamFortress {
		if matchinfo.numPlayers == 2 {
			return matchTFDuel
		}
		if matchinfo.numTeams < 2 {
			return matchUnknown
		}
		return matchTFClanWar
	}

	if strings.Contains(matchinfo.gameDir, "arena") {
		return matchArena
	}

	if matchinfo.deathmatch == 0 {
		return matchCoop
	}

	if matchinfo.numPlayers == 2 {
		if matchinfo.teamplay == 0 || matchinfo.numTeams == 2 {
			return matchDuel
		}
		return matchUnknown
	}

	if matchinfo.teamplay == 0 || matchinfo.maxTeamSize <= 1 {
		return matchFFA
	}

	if matchinfo.numTeams != 2 {
		if matchinfo.numTeams > 2 {
			return matchMultiTeam
		}
		return matchUnknown
	}

	switch matchinfo.maxTeamSize {
	case 2:
		return match2on2
	case 3:
		return match3on3
	case 4:
		return match4on4
	default:
		return matchTDM
	}
}

func (c *Client) readMatchInfo() *matchInfo {
	var teamnames [protocol.MaxClients]string

	c.matchInfo = matchInfo{}
	matchinfo := &c.matchInfo
	numteams := c.teamNames(&teamnames, protocol.MaxClients)

	matchinfo.spectator = c.Game.Spectator != 0
	matchinfo.myname = qtext.Truncate(c.matchPlayerName(), protocol.MaxInfoString)

	if c.Game.Spectator != 0 {
		matchinfo.player1, matchinfo.player2 = c.playerNames()
		matchinfo.team1 = qtext.Truncate(teamnames[0], protocol.MaxInfoString)
		matchinfo.team2 = qtext.Truncate(teamnames[1], protocol.MaxInfoString)
	} else {
		matchinfo.player1 = qtext.Truncate(c.matchPlayerName(), protocol.MaxInfoString)
		matchinfo.player2 = qtext.Truncate(c.enemyName(), protocol.MaxInfoString)
		matchinfo.team1 = qtext.Truncate(c.matchPlayerTeam(), protocol.MaxInfoString)
		matchinfo.team2 = qtext.Truncate(c.enemyTeam(), protocol.MaxInfoString)
	}

	matchinfo.team1Count = c.countTeamMembers(matchinfo.team1)
	matchinfo.team2Count = c.countTeamMembers(matchinfo.team2)
	matchinfo.numTeams = numteams
	matchinfo.team1Names = qtext.Truncate(c.nameAndCleanTeamMembers(matchinfo.team1), maxStaticString)
	matchinfo.team2Names = qtext.Truncate(c.nameAndCleanTeamMembers(matchinfo.team2), maxStaticString)

	matchinfo.myname = qtext.Truncate(cleanString(matchinfo.myname, false), protocol.MaxInfoString)
	matchinfo.player1 = qtext.Truncate(cleanString(matchinfo.player1, false), protocol.MaxInfoString)
	matchinfo.player2 = qtext.Truncate(cleanString(matchinfo.player2, false), protocol.MaxInfoString)
	matchinfo.team1 = qtext.Truncate(cleanString(matchinfo.team1, false), protocol.MaxInfoString)
	matchinfo.team2 = qtext.Truncate(cleanString(matchinfo.team2, false), protocol.MaxInfoString)

	for i := 0; i < numteams; i++ {
		matchinfo.multiTeamNames = qtext.Append(matchinfo.multiTeamNames, cleanString(teamnames[i], false), maxStaticString)
		if i < numteams-1 {
			matchinfo.multiTeamNames = qtext.Append(matchinfo.multiTeamNames, matchNameVersus.String(), maxStaticString)
		}
	}

	maxteamsize := 0
	for i := 0; i < numteams; i++ {
		teamsize := c.countTeamMembers(teamnames[i])
		if teamnames[i] != "" {
			maxteamsize = max(maxteamsize, teamsize)
		}
		matchinfo.multiTeamCounts = qtext.Append(matchinfo.multiTeamCounts, fmt.Sprintf("%d", teamsize), 128)
		if i < numteams-1 {
			matchinfo.multiTeamCounts = qtext.Append(matchinfo.multiTeamCounts, matchNameOn.String(), 128)
		}
	}
	matchinfo.maxTeamSize = maxteamsize

	matchinfo.numPlayers = c.matchCountPlayers()

	matchinfo.timeLimit = qtext.ParseInt(protocol.InfoValue(c.Game.ServerInfo, "timelimit"))
	matchinfo.fragLimit = qtext.ParseInt(protocol.InfoValue(c.Game.ServerInfo, "fraglimit"))
	matchinfo.teamplay = qtext.ParseInt(protocol.InfoValue(c.Game.ServerInfo, "teamplay"))
	matchinfo.deathmatch = c.Game.deathmatch

	matchinfo.mapName = qtext.Truncate(matchMapName(), qtext.MaxOSPath)
	matchinfo.gameDir = qtext.Truncate(c.Session.GameDirFile, qtext.MaxOSPath)

	matchinfo.matchType = c.currentMatchType(matchinfo)

	// strftime with %d %m %y %Y %H %M %S
	now := time.Now()
	matchinfo.day = now.Format("02")
	matchinfo.month = now.Format("01")
	matchinfo.year = now.Format("06")
	matchinfo.bigYear = now.Format("2006")
	matchinfo.hour = now.Format("15")
	matchinfo.minute = now.Format("04")
	matchinfo.second = now.Format("05")

	return matchinfo
}

func matchMacroListCommand() {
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

func (c *Client) parseFormat(format string, matchinfo *matchInfo) string {
	buf := make([]byte, 0, maxStaticString)
	in := 0

	for in < len(format) && len(buf) < maxStaticString-1 {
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
				if matchNameNick.String() != "" {
					temp = matchNameNick.String()
				} else {
					temp = matchinfo.myname
				}
				if c.Game.Spectator != 0 {
					temp = fmt.Sprintf("%s%s", temp, matchNameSpec.String())
				}
			case 'p':
				temp = matchinfo.player1
			case 't':
				temp = matchinfo.team1
			case 'e':
				if matchinfo.numPlayers == 2 {
					temp = matchinfo.player2
				} else {
					temp = matchinfo.team2
				}
			case 'k':
				temp = matchinfo.team1Names
			case 'l':
				temp = matchinfo.team2Names
			case 'O':
				if matchinfo.teamplay != 0 {
					temp = fmt.Sprintf("%d", matchinfo.team1Count)
				} else {
					temp = "1"
				}
			case 'E':
				if matchinfo.teamplay != 0 {
					temp = fmt.Sprintf("%d", matchinfo.team2Count)
				} else {
					temp = fmt.Sprintf("%d", matchinfo.numPlayers-1)
				}
			case 'C':
				temp = fmt.Sprintf("%d", matchinfo.numPlayers)
			case 'a':
				temp = matchinfo.multiTeamCounts
			case 'b':
				temp = matchinfo.multiTeamNames
			case 'v':
				temp = matchNameVersus.String()
			case 'T':
				temp = fmt.Sprintf("%d", matchinfo.timeLimit)
			case 'F':
				temp = fmt.Sprintf("%d", matchinfo.fragLimit)
			case 'N':
				temp = fmt.Sprintf("%d", matchinfo.teamplay)
			case 'D':
				temp = fmt.Sprintf("%d", matchinfo.deathmatch)
			case 'M':
				temp = matchinfo.mapName
			case 'G':
				temp = matchinfo.gameDir
			case 'd':
				temp = matchinfo.day
			case 'm':
				temp = matchinfo.month
			case 'y':
				temp = matchinfo.year
			case 'Y':
				temp = matchinfo.bigYear
			case 'H':
				temp = matchinfo.hour
			case 'Q':
				temp = matchinfo.minute
			case 'S':
				temp = matchinfo.second
			default:
				temp = fmt.Sprintf("%%%c", ch)
			}
			buf = append(buf, qtext.Truncate(temp, maxStaticString-len(buf))...)
		} else {
			buf = append(buf, ch)
		}
	}

	return string(buf)
}

func (c *Client) nameForMatchInfo(matchinfo *matchInfo) string {
	var format string

	switch matchinfo.matchType {
	case matchEmpty:
		format = "%n - [%M]"
	case matchUnknownGameDir:
		format = "%n - [gamedir - %G, %C players] - [%M]"
	case matchUnknown:
		format = "%n - [Unknown Game, gamedir - %G, %C players] - [%M]"
	default:
		if matchinfo.matchType >= 0 && matchinfo.matchType < numMatchTypes {
			if matchVars[matchinfo.matchType].format == nil {
				sys.Fatalf("MT_NameForMatchInfo: NULL format")
			}
			format = matchVars[matchinfo.matchType].format.String()
		} else {
			sys.Fatalf("Macro_Matchdesc : Unknown match type %d", matchinfo.matchType)
		}
	}

	return cleanString(c.parseFormat(format, matchinfo), true)
}

func (c *Client) macroMatchName() string {
	if c.Session.State < Active {
		return "No match in progress"
	}
	return c.nameForMatchInfo(c.readMatchInfo())
}

func (c *Client) matchName() string {
	return qtext.Truncate(c.macroMatchName(), maxStaticString)
}

const scoreboardShowTime = 4

var (
	matchAutoRecord     = cvar.Var{Name: "match_auto_record", Default: "0"}
	matchAutoLogConsole = cvar.Var{Name: "match_auto_logconsole", Default: "0"}
	matchAutoShot       = cvar.Var{Name: "match_auto_sshot", Default: "0"}
	matchAutoMinLength  = cvar.Var{Name: "match_auto_minlength", Default: "30"}
	matchAutoSpectating = cvar.Var{Name: "match_auto_spectating", Default: "0"}
)

type matchState struct {
	standby      bool
	intermission int
	status       int
	startTime    float32
	endTime      float32
	matchName    string
	matchType    matchType
}

func (c *Client) delayedEndMatch() {
	c.matchState.endTime = 0

	c.autoLogStopMatch()
	c.autoRecordStopMatch()
}

func (c *Client) endMatch() {
	c.takeScreenshot()

	if c.matchState.status == 0 {
		return
	}

	c.matchState.startTime = 0
	c.matchState.status = 0
	c.matchState.endTime = float32(c.Session.RealTime)
}

func (c *Client) cancelMatch() {
	if c.matchState.endTime != 0 {
		c.delayedEndMatch()
	}

	if c.matchState.status == 0 {
		return
	}

	c.matchState.startTime = 0
	c.matchState.status = 0
	c.matchState.endTime = 0

	c.autoLogCancelMatch()
	c.autoRecordCancelMatch()
}

func (c *Client) startMatch() {
	if c.matchState.endTime != 0 {
		c.delayedEndMatch()
	}

	if c.matchState.status != 0 {
		c.cancelMatch()
	}

	c.matchState.status = 1
	c.matchState.startTime = float32(c.Session.RealTime)
	c.matchState.endTime = 0

	if c.Session.State < Active {
		c.matchState.matchType = matchEmpty
		c.matchState.matchName = qtext.Truncate("No match in progress", 2*qtext.MaxOSPath)
	} else {
		matchinfo := c.readMatchInfo()
		c.matchState.matchType = matchinfo.matchType
		c.matchState.matchName = qtext.Truncate(c.nameForMatchInfo(matchinfo), 2*qtext.MaxOSPath)
	}

	c.autoRecordStartMatch(c.matchState.matchName)
	c.autoLogStartMatch(c.matchState.matchName)

	c.statsReset()
}

func (c *Client) matchClearState() {
	c.matchState = matchState{}
}

func (c *Client) matchFrame() {
	if c.matchState.endTime != 0 && c.Session.RealTime >= float64(c.matchState.endTime+scoreboardShowTime) {
		c.delayedEndMatch()
	}

	if c.Session.State != Active || c.Session.DemoPlayback {
		return
	}

	if c.matchState.standby && !c.Game.Standby && c.Game.Intermission == 0 {
		if c.Game.Spectator == 0 || matchAutoSpectating.Float() != 0 {
			c.startMatch()
		}
	}

	if c.matchState.intermission == 0 && c.Game.Intermission != 0 {
		c.endMatch()
	} else if c.matchState.status != 0 && !c.matchState.standby && c.Game.Standby {
		c.cancelMatch()
	}

	c.matchState.standby = c.Game.Standby
	c.matchState.intermission = c.Game.Intermission
}

func (c *Client) matchNewMap() {
	c.cancelMatch()
	c.matchClearState()
}

func (c *Client) matchDisconnect() {
	c.cancelMatch()
	c.matchClearState()
}

func (c *Client) matchTempDirectory() string {
	if c.matchTempDir == "" {
		c.matchTempDir = qtext.Snprintf(qtext.MaxOSPath*2, "%s/classicq/temp", fs.BaseDir)
	}

	return c.matchTempDir
}

func (c *Client) saveMatchCommand() {
	demoStatus := c.autoRecordStatus()
	logStatus := c.autoLogStatus()

	if (demoStatus&2) != 0 || (logStatus&2) != 0 {
		console.Printf("\x02Saving match...\n")
		c.autoRecordSaveMatch()
		c.autoLogSaveMatch()
	} else {
		if (demoStatus&1) != 0 || (logStatus&1) != 0 {
			if (demoStatus&1) != 0 && (logStatus&1) != 0 {
				console.Printf("Auto demo recording and console logging still in progress\n")
			} else if (demoStatus & 1) != 0 {
				console.Printf("Auto demo recording still in progress\n")
			} else if (logStatus & 1) != 0 {
				console.Printf("Auto console logging still in progress\n")
			}
		} else {
			console.Printf("Nothing to save!\n")
		}
	}
}

func (c *Client) matchForceStartCommand() {
	switch qtext.Argc() {
	case 1:
		if c.Session.State != Active || c.Session.DemoPlayback {
			console.Printf("You must be connected to a server before using \"%s\"\n", qtext.Argv(0))
			return
		}
		c.startMatch()
	default:
		console.Printf("%s : no arguments expected\n", qtext.Argv(0))
	}
}

func (c *Client) takeScreenshot() {
	if matchAutoShot.Float() == 0 || (c.Game.Spectator != 0 && matchAutoSpectating.Float() == 0) {
		return
	}

	// don't bother screen-shotting solo games etc
	if !matchVars[c.matchState.matchType].autoShot {
		return
	}

	// make sure there are actually some frags on the board, and somebody besides us
	haveOpponent := false
	for i := 0; i < protocol.MaxClients; i++ {
		if c.Game.Players[i].Name == "" || c.Game.Players[i].Spectator != 0 {
			continue
		}
		if i != c.Game.PlayerNum {
			haveOpponent = true
		}
	}
	if !haveOpponent {
		console.Printf("Auto screenshot cancelled\n")
		return
	}

	if c.matchState.status == 0 {
		matchinfo := c.readMatchInfo()
		c.matchState.matchType = matchinfo.matchType
		c.matchState.matchName = qtext.Truncate(c.nameForMatchInfo(matchinfo), 2*qtext.MaxOSPath)
	}
	c.autoScreenshot(c.matchState.matchName)
}

func (c *Client) autoScreenshot(matchname string) {
	if c.Game.Intermission == 1 {
		c.AutoShotCountdown = c.renderer.NumPages
		c.AutoMatchName = qtext.Truncate(matchname, 2*qtext.MaxOSPath)
	}
}

const maxGroupMembers = 36

type mapGroup struct {
	name       string
	members    [maxGroupMembers]string
	next, prev *mapGroup
	system     bool
	numMembers int
}

func (c *Client) firstUserGroup() *mapGroup {
	if c.lastSystemMapGroup != nil {
		return c.lastSystemMapGroup.next
	}
	return c.mapGroups
}

func (c *Client) groupWithName(groupname string) *mapGroup {
	for node := c.mapGroups; node != nil; node = node.next {
		if qtext.CompareFold(node.name, groupname) == 0 {
			return node
		}
	}
	return nil
}

func (c *Client) groupWithMember(member string) *mapGroup {
	for node := c.mapGroups; node != nil; node = node.next {
		for j := 0; j < node.numMembers; j++ {
			if qtext.CompareFold(node.members[j], member) == 0 {
				return node
			}
		}
	}
	return nil
}

func (c *Client) deleteMapGroup(group *mapGroup) {
	if group == nil {
		return
	}

	if group.prev != nil {
		group.prev.next = group.next
	}
	if group.next != nil {
		group.next.prev = group.prev
	}

	if group == c.mapGroups {
		c.mapGroups = c.mapGroups.next
		if group == c.lastSystemMapGroup {
			c.lastSystemMapGroup = nil
		}
	} else if group == c.lastSystemMapGroup {
		c.lastSystemMapGroup = c.lastSystemMapGroup.prev
	}
}

func resetGroupMembers(group *mapGroup) {
	if group == nil {
		return
	}

	for i := 0; i < group.numMembers; i++ {
		group.members[i] = ""
	}

	group.numMembers = 0
}

func deleteGroupMember(group *mapGroup, member string) {
	if group == nil {
		return
	}

	i := 0
	for ; i < group.numMembers; i++ {
		if qtext.CompareFold(member, group.members[i]) == 0 {
			break
		}
	}

	if i == group.numMembers {
		return
	}

	if i < group.numMembers-1 {
		copy(group.members[i:], group.members[i+1:group.numMembers])
	}

	group.numMembers--
}

func addGroupMember(group *mapGroup, member string) {
	if group == nil || group.numMembers == maxGroupMembers {
		return
	}

	for i := 0; i < group.numMembers; i++ {
		if qtext.CompareFold(member, group.members[i]) == 0 {
			return
		}
	}

	group.members[group.numMembers] = qtext.Truncate(member, qtext.MaxQPath)
	group.numMembers++
}

func (c *Client) mapGroupCommand() {
	removeflag := false

	argc := qtext.Argc()
	if argc == 1 {
		if c.firstUserGroup() == nil {
			console.Printf("No map groups defined\n")
		} else {
			for node := c.firstUserGroup(); node != nil; node = node.next {
				console.Printf("\x02%s: ", node.name)
				for j := 0; j < node.numMembers; j++ {
					console.Printf("%s ", node.members[j])
				}
				console.Printf("\n")
			}
		}
		return
	}

	groupname := qtext.Argv(1)

	if argc == 2 && qtext.CompareFold(groupname, "clear") == 0 {
		var tempnode *mapGroup
		for node := c.firstUserGroup(); node != nil; node = tempnode {
			tempnode = node.next
			c.deleteMapGroup(node)
		}
		return
	}

	if !qtext.ValidFileName(groupname) {
		console.Printf("Error: %s is not a valid map group name\n", groupname)
		return
	}

	group := c.groupWithName(groupname)

	if argc == 2 {
		if group == nil {
			console.Printf("No map group named \"%s\"\n", groupname)
		} else {
			console.Printf("\x02%s: ", groupname)
			for j := 0; j < group.numMembers; j++ {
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
			c.deleteMapGroup(group)
		}
		return
	}

	if group == nil {
		group = &mapGroup{}
		group.name = qtext.Truncate(groupname, qtext.MaxQPath)
		group.system = !c.mapGroupsInit
		if c.mapGroups != nil {
			tempnode := c.mapGroups
			for ; tempnode.next != nil; tempnode = tempnode.next {
			}
			tempnode.next = group
			group.prev = tempnode
		} else {
			c.mapGroups = group
		}
	} else {
		member := qtext.Argv(2)
		if qtext.At(member, 0) != '+' && qtext.At(member, 0) != '-' {
			resetGroupMembers(group)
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
			if tempnode := c.groupWithMember(member); tempnode != nil && tempnode != group {
				if cvar.WarnCmd.Float() != 0 || cvar.Developer.Float() != 0 {
					console.Printf("Warning: \"%s\" is already a member of group \"%s\"...ignoring\n", member, tempnode.name)
				}
				continue
			}
		}

		if removeflag {
			deleteGroupMember(group, member)
		} else {
			addGroupMember(group, member)
		}
	}

	if group.numMembers == 0 {
		c.deleteMapGroup(group)
	}
}

func (c *Client) addMapGroups() {
	qtext.Tokenize("mapgroup exmy start e1m1 e1m2 e1m3 e1m4 e1m5 e1m6 e1m7 e1m8 e2m1 e2m2 e2m3 e2m4 e2m5 e2m6 e2m7 e3m1 e3m2 e3m3 e3m4 e3m5 e3m6 e3m7 e4m1 e4m2 e4m3 e4m4 e4m5 e4m6 e4m7 e4m8")
	c.mapGroupCommand()

	tempnode := c.mapGroups
	for ; tempnode.next != nil; tempnode = tempnode.next {
	}
	c.lastSystemMapGroup = tempnode

	c.mapGroupsInit = true
}

// "" stands for the NULL of C
func (c *Client) mapGroupName(mapname string, system *bool) string {
	group := c.groupWithMember(mapname)
	if group != nil && mapname != group.name {
		if system != nil {
			*system = group.system
		}
		return group.name
	}
	return ""
}

// DumpMapGroups writes the map groups of the user as commands, for the
// configuration file.
func (c *Client) DumpMapGroups(f io.Writer) {
	if c.firstUserGroup() == nil {
		fmt.Fprintf(f, "mapgroup clear\n")
		return
	}
	for node := c.firstUserGroup(); node != nil; node = node.next {
		fmt.Fprintf(f, "mapgroup %s ", node.name)
		for j := 0; j < node.numMembers; j++ {
			fmt.Fprintf(f, "%s ", node.members[j])
		}
		fmt.Fprintf(f, "\n")
	}
}

func (c *Client) macroMatchType() string {
	if c.Session.State < Active {
		return "No match in progress"
	}

	matchinfo := c.readMatchInfo()

	return matchVars[matchinfo.matchType].nickname
}

// RegisterMatch registers the variables and commands of the match tools.
func (c *Client) RegisterMatch() {
	cmd.AddMacro("matchname", c.macroMatchName)
	cmd.AddMacro("matchtype", c.macroMatchType)

	cmd.AddCommand("match_format_macrolist", matchMacroListCommand)
	cmd.AddCommand("match_forcestart", c.matchForceStartCommand)
	cmd.AddCommand("match_save", c.saveMatchCommand)
	cmd.AddCommand("mapgroup", c.mapGroupCommand)

	cvar.SetGroup(cvar.GroupMatchTools)
	cvar.Register(&matchFormatSolo)
	cvar.Register(&matchFormatCoop)
	cvar.Register(&matchFormatRace)
	cvar.Register(&matchFormatDuel)
	cvar.Register(&matchFormatFFA)
	cvar.Register(&matchFormat2on2)
	cvar.Register(&matchFormat3on3)
	cvar.Register(&matchFormat4on4)
	cvar.Register(&matchFormatTDM)
	cvar.Register(&matchFormatMultiTeam)
	cvar.Register(&matchFormatArena)
	cvar.Register(&matchFormatTFDuel)
	cvar.Register(&matchFormatTFClanWar)

	cvar.Register(&matchNameAnd)
	cvar.Register(&matchNameVersus)
	cvar.Register(&matchNameOn)

	cvar.Register(&matchNameNick)
	cvar.Register(&matchNameSpec)

	cvar.Register(&matchAutoRecord)
	cvar.Register(&matchAutoLogConsole)
	cvar.Register(&matchAutoShot)
	cvar.Register(&matchAutoMinLength)
	cvar.Register(&matchAutoSpectating)

	cvar.ResetGroup()
}

func (c *Client) initMatch() {
	sys.Mkdir(fmt.Sprintf("%s/classicq/temp", fs.BaseDir))

	c.matchClearState()

	c.addMapGroups()
}
