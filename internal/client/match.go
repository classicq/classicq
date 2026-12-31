// Copyright (C) 2002-2003 A Nourai
// SPDX-License-Identifier: GPL-2.0-or-later

package client

import (
	"fmt"
	"strings"
	"time"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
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

func (m *Match) matchPlayerName() string {
	return m.game.playerName()
}

func (m *Match) matchPlayerTeam() string {
	return m.game.playerTeam()
}

func (m *Match) enemyName() string {
	myName := m.matchPlayerName()

	for i := range protocol.MaxClients {
		if m.game.Players[i].Name != "" && m.game.Players[i].Spectator == 0 {
			name := m.game.Players[i].userInfo.Value("name")
			if name != myName {
				return name
			}
		}
	}

	return ""
}

func (m *Match) enemyTeam() string {
	myTeam := m.matchPlayerTeam()

	for i := range protocol.MaxClients {
		if m.game.Players[i].Name != "" && m.game.Players[i].Spectator == 0 {
			team := m.game.Players[i].Team
			if team != "" && team != myTeam {
				return team
			}
		}
	}

	return ""
}

func (m *Match) matchCountPlayers() int {
	return m.game.CountPlayers()
}

func (m *Match) countTeamMembers(team string) int {
	count := 0

	for i := range protocol.MaxClients {
		if m.game.Players[i].Name == "" || m.game.Players[i].Spectator != 0 {
			continue
		}
		if m.game.Players[i].Team == team {
			count++
		}
	}

	return count
}

func (m *Match) nameAndCleanTeamMembers(team string) string {
	nameBuf := ""

	for i := range protocol.MaxClients {
		if m.game.Players[i].Name == "" || m.game.Players[i].Spectator != 0 {
			continue
		}

		if m.game.Players[i].Team == team {
			if nameBuf != "" {
				nameBuf = qtext.Append(nameBuf, matchNameAnd.String(), maxStaticString)
			}

			nameBuf = qtext.Append(nameBuf, cleanString(m.game.Players[i].Name, false), maxStaticString)
		}
	}

	return nameBuf
}

func matchMapName() string {
	return qtext.Truncate(MapName.String(), qtext.MaxOSPath)
}

func (m *Match) playerNames() (name1, name2 string) {
	var s1, s2 *string

	for i := range protocol.MaxClients {
		if m.game.Players[i].Name == "" || m.game.Players[i].Spectator != 0 {
			continue
		}

		if s1 == nil {
			s1 = &m.game.Players[i].Name
		} else {
			s2 = &m.game.Players[i].Name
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

func (m *Match) teamNames(teams *[protocol.MaxClients]string, max int) int {
	count := 0

	*teams = [protocol.MaxClients]string{}

	for i := range protocol.MaxClients {
		if m.game.Players[i].Name == "" || m.game.Players[i].Spectator != 0 {
			continue
		}

		j := 0
		for ; j < i; j++ {
			if m.game.Players[j].Name == "" || m.game.Players[j].Spectator != 0 {
				continue
			}

			if m.game.Players[i].Team == m.game.Players[j].Team {
				break
			}
		}
		if j == i {
			teams[count] = m.game.Players[i].Team
			count++
		}
		if count == max {
			break
		}
	}
	return count
}

func (m *Match) serverInfoRace() string {
	return qtext.Truncate(m.game.ServerInfo.Value("race"), qtext.MaxOSPath)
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

func (m *Match) currentMatchType(info *matchInfo) matchType {
	if info.numPlayers < 1 {
		return matchEmpty
	}

	if qtext.CompareFold(info.gameDir, "qw") == 0 && m.serverInfoRace() == info.mapName {
		return matchRace
	}

	if info.numPlayers < 2 {
		return matchSolo
	}

	if m.game.TeamFortress {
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

func (m *Match) readMatchInfo() *matchInfo {
	m.matchInfo = matchInfo{}
	info := &m.matchInfo
	var teamNames [protocol.MaxClients]string
	numTeams := m.teamNames(&teamNames, protocol.MaxClients)

	info.spectator = m.game.Spectator != 0
	info.myName = qtext.Truncate(m.matchPlayerName(), protocol.MaxInfoString)

	if m.game.Spectator != 0 {
		info.player1, info.player2 = m.playerNames()
		info.team1 = qtext.Truncate(teamNames[0], protocol.MaxInfoString)
		info.team2 = qtext.Truncate(teamNames[1], protocol.MaxInfoString)
	} else {
		info.player1 = qtext.Truncate(m.matchPlayerName(), protocol.MaxInfoString)
		info.player2 = qtext.Truncate(m.enemyName(), protocol.MaxInfoString)
		info.team1 = qtext.Truncate(m.matchPlayerTeam(), protocol.MaxInfoString)
		info.team2 = qtext.Truncate(m.enemyTeam(), protocol.MaxInfoString)
	}

	info.team1Count = m.countTeamMembers(info.team1)
	info.team2Count = m.countTeamMembers(info.team2)
	info.numTeams = numTeams
	info.team1Names = qtext.Truncate(m.nameAndCleanTeamMembers(info.team1), maxStaticString)
	info.team2Names = qtext.Truncate(m.nameAndCleanTeamMembers(info.team2), maxStaticString)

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
		teamSize := m.countTeamMembers(teamNames[i])
		if teamNames[i] != "" {
			maxTeamSize = max(maxTeamSize, teamSize)
		}
		info.multiTeamCounts = qtext.Append(info.multiTeamCounts, fmt.Sprintf("%d", teamSize), 128)
		if i < numTeams-1 {
			info.multiTeamCounts = qtext.Append(info.multiTeamCounts, matchNameOn.String(), 128)
		}
	}
	info.maxTeamSize = maxTeamSize

	info.numPlayers = m.matchCountPlayers()

	info.timeLimit = qtext.ParseInt(m.game.ServerInfo.Value("timelimit"))
	info.fragLimit = qtext.ParseInt(m.game.ServerInfo.Value("fraglimit"))
	info.teamplay = qtext.ParseInt(m.game.ServerInfo.Value("teamplay"))
	info.deathmatch = m.game.deathmatch

	info.mapName = qtext.Truncate(matchMapName(), qtext.MaxOSPath)
	info.gameDir = qtext.Truncate(m.session.GameDirFile, qtext.MaxOSPath)

	info.matchType = m.currentMatchType(info)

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

func (m *Match) parseFormat(format string, info *matchInfo) string {
	buf := make([]byte, 0, maxStaticString)
	in := 0

	for in < len(format) && len(buf) < maxStaticString-1 {
		ch := format[in]
		in++
		if ch == '%' && in < len(format) {
			ch = format[in]
			in++
			var temp string
			switch ch {
			case '%':
				temp = "%"
			case 'n':
				if matchNameNick.String() != "" {
					temp = matchNameNick.String()
				} else {
					temp = info.myName
				}
				if m.game.Spectator != 0 {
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

func (m *Match) nameForMatchInfo(info *matchInfo) string {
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
				sys.Fatalf("client: match type without a name format")
			}
			format = matchVars[info.matchType].format.String()
		} else {
			sys.Fatalf("client: unknown match type %d", info.matchType)
		}
	}

	return cleanString(m.parseFormat(format, info), true)
}

func (m *Match) macroMatchName() string {
	if m.session.State < Active {
		return "No match in progress"
	}
	return m.nameForMatchInfo(m.readMatchInfo())
}

func (m *Match) matchName() string {
	return qtext.Truncate(m.macroMatchName(), maxStaticString)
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

// Match follows the match being played. It names the match and starts and
// stops the demo, the console log and the screenshot kept of it.
type Match struct {
	game     *Game
	session  *Session
	renderer *render.Renderer
	log      *consoleLog
	recorder *recorder
	stats    *FragStats

	matchInfo  matchInfo
	matchState matchState

	// The screen takes the screenshot of the match when the countdown, in
	// frames, runs out.
	AutoShotCountdown int
	AutoMatchName     string
}

func (m *Match) delayedEndMatch() {
	m.matchState.endTime = 0

	m.log.stopMatch()
	m.recorder.stopMatch()
}

func (m *Match) endMatch() {
	m.takeScreenshot()

	if m.matchState.status == 0 {
		return
	}

	m.matchState.startTime = 0
	m.matchState.status = 0
	m.matchState.endTime = float32(m.session.RealTime)
}

func (m *Match) cancelMatch() {
	if m.matchState.endTime != 0 {
		m.delayedEndMatch()
	}

	if m.matchState.status == 0 {
		return
	}

	m.matchState.startTime = 0
	m.matchState.status = 0
	m.matchState.endTime = 0

	m.log.cancelMatch()
	m.recorder.cancelMatch()
}

func (m *Match) startMatch() {
	if m.matchState.endTime != 0 {
		m.delayedEndMatch()
	}

	if m.matchState.status != 0 {
		m.cancelMatch()
	}

	m.matchState.status = 1
	m.matchState.startTime = float32(m.session.RealTime)
	m.matchState.endTime = 0

	if m.session.State < Active {
		m.matchState.matchType = matchEmpty
		m.matchState.matchName = qtext.Truncate("No match in progress", 2*qtext.MaxOSPath)
	} else {
		info := m.readMatchInfo()
		m.matchState.matchType = info.matchType
		m.matchState.matchName = qtext.Truncate(m.nameForMatchInfo(info), 2*qtext.MaxOSPath)
	}

	m.recorder.startMatch(m.matchState.matchName)
	m.log.startMatch(m.matchState.matchName)

	m.stats.reset()
}

func (m *Match) matchClearState() {
	m.matchState = matchState{}
}

func (m *Match) matchFrame() {
	if m.matchState.endTime != 0 && m.session.RealTime >= float64(m.matchState.endTime+scoreboardShowTime) {
		m.delayedEndMatch()
	}

	if m.session.State != Active || m.session.DemoPlayback {
		return
	}

	if m.matchState.standby && !m.game.Standby && m.game.Intermission == 0 {
		if m.game.Spectator == 0 || matchAutoSpectating.Float() != 0 {
			m.startMatch()
		}
	}

	if m.matchState.intermission == 0 && m.game.Intermission != 0 {
		m.endMatch()
	} else if m.matchState.status != 0 && !m.matchState.standby && m.game.Standby {
		m.cancelMatch()
	}

	m.matchState.standby = m.game.Standby
	m.matchState.intermission = m.game.Intermission
}

func (m *Match) matchNewMap() {
	m.cancelMatch()
	m.matchClearState()
}

func (m *Match) matchDisconnect() {
	m.cancelMatch()
	m.matchClearState()
}

// matchTempDirectory is where the demo and the log of a match wait to be
// saved.
func matchTempDirectory() string {
	return qtext.Snprintf(qtext.MaxOSPath*2, "%s/classicq/temp", fs.BaseDir)
}

func (m *Match) saveMatchCommand() {
	demoStatus := m.recorder.matchStatus()
	logStatus := m.log.matchStatus()

	if (demoStatus&2) != 0 || (logStatus&2) != 0 {
		console.Printf("\x02Saving match...\n")
		m.recorder.saveMatch()
		m.log.saveMatch()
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

func (m *Match) matchForceStartCommand() {
	switch qtext.Argc() {
	case 1:
		if m.session.State != Active || m.session.DemoPlayback {
			console.Printf("You must be connected to a server before using \"%s\"\n", qtext.Argv(0))
			return
		}
		m.startMatch()
	default:
		console.Printf("%s : no arguments expected\n", qtext.Argv(0))
	}
}

func (m *Match) takeScreenshot() {
	if matchAutoShot.Float() == 0 || (m.game.Spectator != 0 && matchAutoSpectating.Float() == 0) {
		return
	}

	// don't bother screen-shotting solo games etc
	if !matchVars[m.matchState.matchType].autoShot {
		return
	}

	// make sure there are actually some frags on the board, and somebody besides us
	haveOpponent := false
	for i := range protocol.MaxClients {
		if m.game.Players[i].Name == "" || m.game.Players[i].Spectator != 0 {
			continue
		}
		if i != m.game.PlayerNum {
			haveOpponent = true
		}
	}
	if !haveOpponent {
		console.Printf("Auto screenshot cancelled\n")
		return
	}

	if m.matchState.status == 0 {
		info := m.readMatchInfo()
		m.matchState.matchType = info.matchType
		m.matchState.matchName = qtext.Truncate(m.nameForMatchInfo(info), 2*qtext.MaxOSPath)
	}
	m.autoScreenshot(m.matchState.matchName)
}

func (m *Match) autoScreenshot(matchName string) {
	if m.game.Intermission == 1 {
		m.AutoShotCountdown = m.renderer.NumPages
		m.AutoMatchName = qtext.Truncate(matchName, 2*qtext.MaxOSPath)
	}
}

func (m *Match) macroMatchType() string {
	if m.session.State < Active {
		return "No match in progress"
	}

	info := m.readMatchInfo()

	return matchVars[info.matchType].nickname
}

// RegisterMatch registers the variables and commands of the match tools.
func (c *Client) RegisterMatch() {
	cmd.AddMacro("matchname", c.Match.macroMatchName)
	cmd.AddMacro("matchtype", c.Match.macroMatchType)

	cmd.AddCommand("match_format_macrolist", matchMacroListCommand)
	cmd.AddCommand("match_forcestart", c.Match.matchForceStartCommand)
	cmd.AddCommand("match_save", c.Match.saveMatchCommand)
	cmd.AddCommand("mapgroup", c.MapGroups.command)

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

	c.Match.matchClearState()

	c.MapGroups.addSystem()
}
