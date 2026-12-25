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
	badChars := " \\/?*:<>\"|"

	disallowed := badChars
	if allowSpacesAndSlashes {
		disallowed = badChars[3:]
	}

	cleanChar := func(c byte) byte {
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
		d := cleanChar(c)
		out = append(out, d)
		if d == '_' {
			for in < len(str) && cleanChar(str[in]) == '_' {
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
	myName := c.matchPlayerName()

	for i := range protocol.MaxClients {
		if c.Game.Players[i].Name != "" && c.Game.Players[i].Spectator == 0 {
			name := c.Game.Players[i].userInfo.Value("name")
			if name != myName {
				return name
			}
		}
	}

	return ""
}

func (c *Client) enemyTeam() string {
	myTeam := c.matchPlayerTeam()

	for i := range protocol.MaxClients {
		if c.Game.Players[i].Name != "" && c.Game.Players[i].Spectator == 0 {
			team := c.Game.Players[i].Team
			if team != "" && team != myTeam {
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

	for i := range protocol.MaxClients {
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
	nameBuf := ""

	for i := range protocol.MaxClients {
		if c.Game.Players[i].Name == "" || c.Game.Players[i].Spectator != 0 {
			continue
		}

		if c.Game.Players[i].Team == team {
			if nameBuf != "" {
				nameBuf = qtext.Append(nameBuf, matchNameAnd.String(), maxStaticString)
			}

			nameBuf = qtext.Append(nameBuf, cleanString(c.Game.Players[i].Name, false), maxStaticString)
		}
	}

	return nameBuf
}

func matchMapName() string {
	return qtext.Truncate(MapName.String(), qtext.MaxOSPath)
}

func (c *Client) playerNames() (name1, name2 string) {
	var s1, s2 *string

	for i := range protocol.MaxClients {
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

	for i := range protocol.MaxClients {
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
	return qtext.Truncate(c.Game.ServerInfo.Value("race"), qtext.MaxOSPath)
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
	myName          string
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

func (c *Client) currentMatchType(info *matchInfo) matchType {
	if info.numPlayers < 1 {
		return matchEmpty
	}

	if qtext.CompareFold(info.gameDir, "qw") == 0 && c.serverInfoRace() == info.mapName {
		return matchRace
	}

	if info.numPlayers < 2 {
		return matchSolo
	}

	if c.Game.TeamFortress {
		if info.numPlayers == 2 {
			return matchTFDuel
		}
		if info.numTeams < 2 {
			return matchUnknown
		}
		return matchTFClanWar
	}

	if strings.Contains(info.gameDir, "arena") {
		return matchArena
	}

	if info.deathmatch == 0 {
		return matchCoop
	}

	if info.numPlayers == 2 {
		if info.teamplay == 0 || info.numTeams == 2 {
			return matchDuel
		}
		return matchUnknown
	}

	if info.teamplay == 0 || info.maxTeamSize <= 1 {
		return matchFFA
	}

	if info.numTeams != 2 {
		if info.numTeams > 2 {
			return matchMultiTeam
		}
		return matchUnknown
	}

	switch info.maxTeamSize {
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
	var teamNames [protocol.MaxClients]string

	c.matchInfo = matchInfo{}
	info := &c.matchInfo
	numTeams := c.teamNames(&teamNames, protocol.MaxClients)

	info.spectator = c.Game.Spectator != 0
	info.myName = qtext.Truncate(c.matchPlayerName(), protocol.MaxInfoString)

	if c.Game.Spectator != 0 {
		info.player1, info.player2 = c.playerNames()
		info.team1 = qtext.Truncate(teamNames[0], protocol.MaxInfoString)
		info.team2 = qtext.Truncate(teamNames[1], protocol.MaxInfoString)
	} else {
		info.player1 = qtext.Truncate(c.matchPlayerName(), protocol.MaxInfoString)
		info.player2 = qtext.Truncate(c.enemyName(), protocol.MaxInfoString)
		info.team1 = qtext.Truncate(c.matchPlayerTeam(), protocol.MaxInfoString)
		info.team2 = qtext.Truncate(c.enemyTeam(), protocol.MaxInfoString)
	}

	info.team1Count = c.countTeamMembers(info.team1)
	info.team2Count = c.countTeamMembers(info.team2)
	info.numTeams = numTeams
	info.team1Names = qtext.Truncate(c.nameAndCleanTeamMembers(info.team1), maxStaticString)
	info.team2Names = qtext.Truncate(c.nameAndCleanTeamMembers(info.team2), maxStaticString)

	info.myName = qtext.Truncate(cleanString(info.myName, false), protocol.MaxInfoString)
	info.player1 = qtext.Truncate(cleanString(info.player1, false), protocol.MaxInfoString)
	info.player2 = qtext.Truncate(cleanString(info.player2, false), protocol.MaxInfoString)
	info.team1 = qtext.Truncate(cleanString(info.team1, false), protocol.MaxInfoString)
	info.team2 = qtext.Truncate(cleanString(info.team2, false), protocol.MaxInfoString)

	for i := range numTeams {
		info.multiTeamNames = qtext.Append(info.multiTeamNames, cleanString(teamNames[i], false), maxStaticString)
		if i < numTeams-1 {
			info.multiTeamNames = qtext.Append(info.multiTeamNames, matchNameVersus.String(), maxStaticString)
		}
	}

	maxTeamSize := 0
	for i := range numTeams {
		teamSize := c.countTeamMembers(teamNames[i])
		if teamNames[i] != "" {
			maxTeamSize = max(maxTeamSize, teamSize)
		}
		info.multiTeamCounts = qtext.Append(info.multiTeamCounts, fmt.Sprintf("%d", teamSize), 128)
		if i < numTeams-1 {
			info.multiTeamCounts = qtext.Append(info.multiTeamCounts, matchNameOn.String(), 128)
		}
	}
	info.maxTeamSize = maxTeamSize

	info.numPlayers = c.matchCountPlayers()

	info.timeLimit = qtext.ParseInt(c.Game.ServerInfo.Value("timelimit"))
	info.fragLimit = qtext.ParseInt(c.Game.ServerInfo.Value("fraglimit"))
	info.teamplay = qtext.ParseInt(c.Game.ServerInfo.Value("teamplay"))
	info.deathmatch = c.Game.deathmatch

	info.mapName = qtext.Truncate(matchMapName(), qtext.MaxOSPath)
	info.gameDir = qtext.Truncate(c.Session.GameDirFile, qtext.MaxOSPath)

	info.matchType = c.currentMatchType(info)

	// strftime with %d %m %y %Y %H %M %S
	now := time.Now()
	info.day = now.Format("02")
	info.month = now.Format("01")
	info.year = now.Format("06")
	info.bigYear = now.Format("2006")
	info.hour = now.Format("15")
	info.minute = now.Format("04")
	info.second = now.Format("05")

	return info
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

func (c *Client) parseFormat(format string, info *matchInfo) string {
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
					temp = info.myName
				}
				if c.Game.Spectator != 0 {
					temp = fmt.Sprintf("%s%s", temp, matchNameSpec.String())
				}
			case 'p':
				temp = info.player1
			case 't':
				temp = info.team1
			case 'e':
				if info.numPlayers == 2 {
					temp = info.player2
				} else {
					temp = info.team2
				}
			case 'k':
				temp = info.team1Names
			case 'l':
				temp = info.team2Names
			case 'O':
				if info.teamplay != 0 {
					temp = fmt.Sprintf("%d", info.team1Count)
				} else {
					temp = "1"
				}
			case 'E':
				if info.teamplay != 0 {
					temp = fmt.Sprintf("%d", info.team2Count)
				} else {
					temp = fmt.Sprintf("%d", info.numPlayers-1)
				}
			case 'C':
				temp = fmt.Sprintf("%d", info.numPlayers)
			case 'a':
				temp = info.multiTeamCounts
			case 'b':
				temp = info.multiTeamNames
			case 'v':
				temp = matchNameVersus.String()
			case 'T':
				temp = fmt.Sprintf("%d", info.timeLimit)
			case 'F':
				temp = fmt.Sprintf("%d", info.fragLimit)
			case 'N':
				temp = fmt.Sprintf("%d", info.teamplay)
			case 'D':
				temp = fmt.Sprintf("%d", info.deathmatch)
			case 'M':
				temp = info.mapName
			case 'G':
				temp = info.gameDir
			case 'd':
				temp = info.day
			case 'm':
				temp = info.month
			case 'y':
				temp = info.year
			case 'Y':
				temp = info.bigYear
			case 'H':
				temp = info.hour
			case 'Q':
				temp = info.minute
			case 'S':
				temp = info.second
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

func (c *Client) nameForMatchInfo(info *matchInfo) string {
	var format string

	switch info.matchType {
	case matchEmpty:
		format = "%n - [%M]"
	case matchUnknownGameDir:
		format = "%n - [gamedir - %G, %C players] - [%M]"
	case matchUnknown:
		format = "%n - [Unknown Game, gamedir - %G, %C players] - [%M]"
	default:
		if info.matchType >= 0 && info.matchType < numMatchTypes {
			if matchVars[info.matchType].format == nil {
				sys.Fatalf("MT_NameForMatchInfo: NULL format")
			}
			format = matchVars[info.matchType].format.String()
		} else {
			sys.Fatalf("Macro_Matchdesc : Unknown match type %d", info.matchType)
		}
	}

	return cleanString(c.parseFormat(format, info), true)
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
		info := c.readMatchInfo()
		c.matchState.matchType = info.matchType
		c.matchState.matchName = qtext.Truncate(c.nameForMatchInfo(info), 2*qtext.MaxOSPath)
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
	for i := range protocol.MaxClients {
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
		info := c.readMatchInfo()
		c.matchState.matchType = info.matchType
		c.matchState.matchName = qtext.Truncate(c.nameForMatchInfo(info), 2*qtext.MaxOSPath)
	}
	c.autoScreenshot(c.matchState.matchName)
}

func (c *Client) autoScreenshot(matchName string) {
	if c.Game.Intermission == 1 {
		c.AutoShotCountdown = c.renderer.NumPages
		c.AutoMatchName = qtext.Truncate(matchName, 2*qtext.MaxOSPath)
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

func (c *Client) groupWithName(groupName string) *mapGroup {
	for node := c.mapGroups; node != nil; node = node.next {
		if qtext.CompareFold(node.name, groupName) == 0 {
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
	removeFlag := false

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

	groupName := qtext.Argv(1)

	if argc == 2 && qtext.CompareFold(groupName, "clear") == 0 {
		var tempNode *mapGroup
		for node := c.firstUserGroup(); node != nil; node = tempNode {
			tempNode = node.next
			c.deleteMapGroup(node)
		}
		return
	}

	if !qtext.ValidFileName(groupName) {
		console.Printf("Error: %s is not a valid map group name\n", groupName)
		return
	}

	group := c.groupWithName(groupName)

	if argc == 2 {
		if group == nil {
			console.Printf("No map group named \"%s\"\n", groupName)
		} else {
			console.Printf("\x02%s: ", groupName)
			for j := 0; j < group.numMembers; j++ {
				console.Printf("%s ", group.members[j])
			}
			console.Printf("\n")
		}
		return
	}

	if group != nil && group.system {
		console.Printf("Cannot modify system group \"%s\"\n", groupName)
		return
	}

	if argc == 3 && qtext.CompareFold(qtext.Argv(2), "clear") == 0 {
		if group == nil {
			console.Printf("\"%s\" is not a map group name\n", groupName)
		} else {
			c.deleteMapGroup(group)
		}
		return
	}

	if group == nil {
		group = &mapGroup{}
		group.name = qtext.Truncate(groupName, qtext.MaxQPath)
		group.system = !c.mapGroupsInit
		if c.mapGroups != nil {
			tempNode := c.mapGroups
			for ; tempNode.next != nil; tempNode = tempNode.next {
			}
			tempNode.next = group
			group.prev = tempNode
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
			removeFlag = false
			member = member[1:]
		} else if qtext.At(member, 0) == '-' {
			removeFlag = true
			member = member[1:]
		}

		if !removeFlag {
			if tempNode := c.groupWithMember(member); tempNode != nil && tempNode != group {
				if cvar.WarnCmd.Float() != 0 || cvar.Developer.Float() != 0 {
					console.Printf("Warning: \"%s\" is already a member of group \"%s\"...ignoring\n", member, tempNode.name)
				}
				continue
			}
		}

		if removeFlag {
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

	tempNode := c.mapGroups
	for ; tempNode.next != nil; tempNode = tempNode.next {
	}
	c.lastSystemMapGroup = tempNode

	c.mapGroupsInit = true
}

// MapGroupName returns the group a map belongs to, or "", and whether that
// group is a built-in one.
func (c *Client) MapGroupName(mapName string) (name string, system bool) {
	group := c.groupWithMember(mapName)
	if group != nil && mapName != group.name {
		return group.name, group.system
	}
	return "", false
}

// WriteMapGroups writes the map groups of the user as commands, for the
// configuration file.
func (c *Client) WriteMapGroups(f io.Writer) {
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

	info := c.readMatchInfo()

	return matchVars[info.matchType].nickname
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
