// Copyright (C) 2001-2002		  A	Nourai
// Copyright (C) 2005-2007, 2009 Mark Olsen
//
// This program is	free software; you can redistribute	it and/or
// modify it under	the	terms of the GNU General Public	License
// as published by	the	Free Software Foundation; either version 2
// of the License,	or (at your	option)	any	later version.
//
// This program is	distributed	in the hope	that it	will be	useful,
// but	WITHOUT	ANY	WARRANTY; without even the implied warranty	of
// MERCHANTABILITY	or FITNESS FOR A PARTICULAR	PURPOSE.
//
// See	the	included (GNU.txt) GNU General Public License for more details.
//
// You	should have	received a copy	of the GNU General Public License
// along with this	program; if	not, write to the Free Software
// Foundation,	Inc., 59 Temple	Place -	Suite 330, Boston, MA  02111-1307, USA.

package host

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"sort"

	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

var saveUnchanged = cvar.Var{Name: "cfg_save_unchanged", Default: "0"}
var saveUserInfo = cvar.Var{Name: "cfg_save_userinfo", Default: "2"}
var saveVars = cvar.Var{Name: "cfg_save_cvars", Default: "1"}
var saveAliases = cvar.Var{Name: "cfg_save_aliases", Default: "1"}
var saveCommands = cvar.Var{Name: "cfg_save_cmds", Default: "1"}
var saveBinds = cvar.Var{Name: "cfg_save_binds", Default: "1"}
var saveSysInfo = cvar.Var{Name: "cfg_save_sysinfo", Default: "0"}
var saveCmdLine = cvar.Var{Name: "cfg_save_cmdline", Default: "1"}
var backupConfig = cvar.Var{Name: "cfg_backup", Default: "0"}

const bindColumn = 20

// bindingText gives "(null)" for an unbound key: that is what the
// configuration files of the C client have there.
func bindingText(i int) string {
	if b, ok := input.Binding(input.Key(i)); ok {
		return b
	}
	return "(null)"
}

func writeBindings(f io.Writer) {
	var i, sides int
	var name string
	var pad int
	printed := false

	for i = 0; i < 256; i++ {
		sides = qmath.Btoi(input.SidesMatch(input.Key(i)))
		if _, bound := input.Binding(input.Key(i)); bound || sides != 0 {
			printed = true
			name = input.Key(i).String()
			pad = bindColumn - len(name) - 6
			if i == ';' {
				fmt.Fprintf(f, "bind  \";\"%*s\"%s\"\n", pad, "", bindingText(i))
			} else {
				idx := i
				if sides != 0 {
					idx = i + 1
				}
				fmt.Fprintf(f, "bind  %s%*s\"%s\"\n", name, pad, "", bindingText(idx))
			}
			if sides != 0 {
				i += 2
			}
		}
	}

	if !printed {
		fmt.Fprintf(f, "//no bindings\n")
	}
}

const maxNameColumn = 60

func cvarSkipsConfig(v *cvar.Var) bool {
	return v.Flags&(cvar.UserCreated|cvar.ROM|cvar.InitOnly) != 0 ||
		(v.Group != nil && (v.Group.Name == cvar.GroupNone || v.Group.Name == cvar.GroupServerInfo))
}

func isUserInfoKey(v *cvar.Var) bool {
	return v.Name == "team" || v.Name == "skin" ||
		v.Name == "spectator" || v.Name == "name" ||
		v.Name == "topcolor" || v.Name == "bottomcolor"
}

func sortVars(vars []*cvar.Var) {
	sort.Slice(vars, func(a, b int) bool { return cvar.CompareNames(vars[a], vars[b]) < 0 })
}

// writeVariables writes the variables group by group, then the ones without
// a group and the ones the user created.
func writeVariables(f io.Writer) {
	var v *cvar.Var
	var sorted [256]*cvar.Var
	var group *cvar.Group
	var count, i, column int
	skipUserInfo := false

	column = 0
	for v = cvar.Vars; v != nil; v = v.Next {
		if !cvarSkipsConfig(v) {
			column = max(column, len(v.Name))
		}
	}
	column = min(column+2, maxNameColumn)

	if saveUnchanged.Float() != 0 {
		fmt.Fprintf(f, "//All variables (even those with default values) are listed below.\n")
		fmt.Fprintf(f, "//You can use \"cfg_save_unchanged 0\" to save only changed variables.\n\n")
	} else {
		fmt.Fprintf(f, "//Only variables with non-default values are listed below.\n")
		fmt.Fprintf(f, "//You can use \"cfg_save_unchanged 1\" to save all variables.\n\n")
	}

	for group = cvar.Groups; group != nil; group = group.Next {
		if group.Name == cvar.GroupNone ||
			group.Name == cvar.GroupServerInfo ||
			(saveUserInfo.Float() == 0 && group.Name == cvar.GroupUserInfo) {
			continue
		}

		skipUserInfo = saveUserInfo.Float() == 1 && group.Name == cvar.GroupUserInfo

		for count, v = 0, group.Head; v != nil && count < 256; v = v.NextInGroup {
			if skipUserInfo && isUserInfoKey(v) {
				continue
			}

			if v.Flags&(cvar.UserCreated|cvar.ROM|cvar.InitOnly) == 0 {
				if saveUnchanged.Float() != 0 || v.String() != v.Default {
					sorted[count] = v
					count++
				}
			}
		}

		if count == 0 {
			continue
		}

		if group.Name != cvar.GroupItemNames &&
			group.Name != cvar.GroupItemNeed &&
			group.Name != cvar.GroupUserInfo &&
			group.Name != cvar.GroupSkin {
			sortVars(sorted[:count])
		}

		fmt.Fprintf(f, "//%s\n", group.Name)
		for i = 0; i < count; i++ {
			v = sorted[i]
			if saveUnchanged.Float() != 0 || v.String() != v.Default {
				fmt.Fprintf(f, "%s%*s\"%s\"\n", v.Name, column-len(v.Name), "", v.String())
			}
		}
		fmt.Fprintf(f, "\n")
	}

	for count, v = 0, cvar.Vars; v != nil && count < 256; v = v.Next {
		if v.Group == nil && v.Flags&(cvar.UserCreated|cvar.ROM|cvar.InitOnly) == 0 {
			if saveUnchanged.Float() != 0 || v.String() != v.Default {
				sorted[count] = v
				count++
			}
		}
	}

	if count != 0 {
		sortVars(sorted[:count])

		fmt.Fprintf(f, "//Unsorted Variables\n")
		for i = 0; i < count; i++ {
			v = sorted[i]
			fmt.Fprintf(f, "%s%*s\"%s\"\n", v.Name, column-len(v.Name), "", v.String())
		}
		fmt.Fprintf(f, "\n")
	}

	column = column - 2
	for count, v = 0, cvar.Vars; v != nil && count < 256; v = v.Next {
		if v.Flags&cvar.UserCreated != 0 {
			sorted[count] = v
			count++
			column = max(column, len(v.Name))
		}
	}

	if count == 0 {
		return
	}

	column = min(column+2, maxNameColumn)

	sortVars(sorted[:count])

	fmt.Fprintf(f, "//User Created Variables\n")
	for i = 0; i < count; i++ {
		v = sorted[i]
		set := "set "
		if v.Flags&cvar.UserArchive != 0 {
			set = "seta"
		}
		fmt.Fprintf(f, "%s %s%*s\"%s\"\n", set, v.Name, column-len(v.Name)-5, "", v.String())
	}
}

func writeAlias(f io.Writer, a *cmd.Alias, maxLen int) {
	fmt.Fprintf(f, "alias %s%*s\"%s\"\n", a.Name, maxLen+3-len(a.Name), "", a.Value)
}

// writeAliases writes the aliases by name, each +name next to its -name.
func writeAliases(f io.Writer) {
	var maxLen, i, j, count, lonelyCount, minusIndex, minusCount int
	var b, a *cmd.Alias
	var sorted, lonelyPluses [2048]*cmd.Alias
	var partner, printed bool

	count = 0
	maxLen = 0
	for a = cmd.Aliases; count < len(sorted) && a != nil; a = a.Next {
		if a.Flags&(cmd.AliasServer|cmd.AliasTemp) == 0 {
			maxLen = max(maxLen, len(a.Name))
			count++
		}
	}

	if count == 0 {
		fmt.Fprintf(f, "//no aliases\n")
		return
	}

	for i, a = 0, cmd.Aliases; i < count; a = a.Next {
		if a.Flags&(cmd.AliasServer|cmd.AliasTemp) == 0 {
			sorted[i] = a
			i++
		}
	}

	sort.Slice(sorted[:count], func(x, y int) bool { return cmd.CompareAliases(sorted[x], sorted[y]) < 0 })

	minusIndex = -1
	minusCount = 0
	for i = 0; i < count; i++ {
		a = sorted[i]
		if qtext.At(a.Name, 0) == '-' {
			if minusIndex == -1 {
				minusIndex = i
			}
			minusCount++
		} else if qtext.At(a.Name, 0) != '+' {
			break
		}
	}

	printed = false
	lonelyCount = 0
	for i = 0; i < count; i++ {
		a = sorted[i]
		if qtext.At(a.Name, 0) != '+' {
			break
		}

		partner = false
		for j = minusIndex; j >= 0 && j < minusIndex+minusCount; j++ {
			b = sorted[j]
			if qtext.CompareFold(b.Name[1:], a.Name[1:]) == 0 {
				writeAlias(f, a, maxLen)
				writeAlias(f, b, maxLen)
				printed = true
				partner = true
				break
			}
		}

		if !partner {
			lonelyPluses[lonelyCount] = a
			lonelyCount++
		}
	}

	for i = 0; i < lonelyCount; i++ {
		a = lonelyPluses[i]
		writeAlias(f, a, maxLen)
		printed = true
	}

	for i = minusIndex; i >= 0 && i < minusIndex+minusCount; i++ {
		a = sorted[i]
		partner = false
		for j = 0; j < minusIndex; j++ {
			b = sorted[j]
			if qtext.CompareFold(b.Name[1:], a.Name[1:]) == 0 {
				partner = true
				break
			}
		}

		if !partner {
			writeAlias(f, a, maxLen)
			printed = true
		}
	}

	if minusIndex == -1 {
		i = 0
	} else {
		i = minusIndex + minusCount
	}
	for ; i < count; i++ {
		a = sorted[i]
		if minusIndex != -1 || qtext.At(a.Name, 0) != '+' {
			if printed {
				fmt.Fprintf(f, "\n")
			}
			printed = false
			writeAlias(f, a, maxLen)
		}
	}
}

func writeButton(f io.Writer, b *client.Button, name string) {
	if b.State&1 != 0 && b.Down[0] < 0 {
		fmt.Fprintf(f, "+%s\n", name)
	} else {
		fmt.Fprintf(f, "-%s\n", name)
	}
}

func writeButtons(f io.Writer) {
	writeButton(f, &cl.UpButton, "moveup")
	writeButton(f, &cl.DownButton, "movedown")
	writeButton(f, &cl.ForwardButton, "forward")
	writeButton(f, &cl.BackButton, "back")
	writeButton(f, &cl.MoveLeftButton, "moveleft")
	writeButton(f, &cl.MoveRightButton, "moveright")
	writeButton(f, &cl.AttackButton, "attack")
	writeButton(f, &cl.UseButton, "use")
	writeButton(f, &cl.JumpButton, "jump")
	if statusBar.ScoresShown() {
		fmt.Fprintf(f, "+showscores\n")
	} else {
		fmt.Fprintf(f, "-showscores\n")
	}
	if statusBar.TeamScoresShown() {
		fmt.Fprintf(f, "+showteamscores\n")
	} else {
		fmt.Fprintf(f, "-showteamscores\n")
	}
}

func writeForcedColors(f io.Writer, name string, top, bottom int) {
	if top < 0 {
		if saveUnchanged.Float() != 0 {
			fmt.Fprintf(f, "%s%*soff\n", name, 13-len(name), "")
		}
	} else {
		if top != bottom {
			fmt.Fprintf(f, "%s%*s%d %d\n", name, 13-len(name), "", top, bottom)
		} else {
			fmt.Fprintf(f, "%s%*s%d\n", name, 13-len(name), "", top)
		}
	}
}

func writeTeamplay(f io.Writer) {
	writeForcedColors(f, "teamcolor", cl.TeamTopColor, cl.TeamBottomColor)
	writeForcedColors(f, "enemycolor", cl.EnemyTopColor, cl.EnemyBottomColor)
	fmt.Fprintf(f, "\n")
	cl.WriteFlagCommands(f)
	fmt.Fprintf(f, "\n")
	cl.WriteMsgFilters(f)
	fmt.Fprintf(f, "\n")
	cl.WriteTriggers(f)
}

func writeMisc(f io.Writer) {
	cl.WriteMapGroups(f)
	fmt.Fprintf(f, "\n")

	if cl.Game.TeamFortress {
		if qtext.CompareFold(cl.Session.UserInfo.Value("ec"), "on") == 0 ||
			qtext.CompareFold(cl.Session.UserInfo.Value("exec_class"), "on") == 0 {
			fmt.Fprintf(f, "setinfo ec on\n")
		}
		if qtext.CompareFold(cl.Session.UserInfo.Value("em"), "on") == 0 ||
			qtext.CompareFold(cl.Session.UserInfo.Value("exec_map"), "on") == 0 {
			fmt.Fprintf(f, "setinfo em on\n")
		}
	}
}

func writeCmdLine(f io.Writer) {
	fmt.Fprintf(f, "// %s\n", client.CmdLine.String())
}

func resetVariables(flags cvar.Flag, userinfo bool) {
	var v *cvar.Var
	checkUserInfo := false

	if userinfo {
		if saveUserInfo.Float() == 0 {
			flags |= cvar.UserInfo
		} else if userinfo && saveUserInfo.Float() == 1 {
			checkUserInfo = true
		}
	}

	for v = cvar.Vars; v != nil; v = v.Next {
		if !(v.Flags&(flags|cvar.ROM|cvar.InitOnly|cvar.UserCreated) != 0 ||
			(v.Group != nil && v.Group.Name == cvar.GroupNone)) {
			if checkUserInfo && isUserInfoKey(v) {
				continue
			}
			v.Reset()
		}
	}
}

func deleteUserAliases() {
	var a *cmd.Alias

	for a = cmd.Aliases; a != nil; a = a.Next {
		if a.Flags&(cmd.AliasServer|cmd.AliasTemp) == 0 {
			cmd.DeleteAlias(a.Name)
		}
	}
}

func deleteUserVariables() {
	var v *cvar.Var

	for v = cvar.Vars; v != nil; v = v.Next {
		if v.Flags&cvar.UserCreated != 0 {
			cvar.Delete(v.Name)
		}
	}
}

func resetButtons() {
	cmd.AddText("-moveup;-movedown\n")
	cmd.AddText("-forward;-back\n")
	cmd.AddText("-moveleft;-moveright\n")
	cmd.AddText("-attack\n")
	cmd.AddText("-use\n")
	cmd.AddText("-jump\n")
	cmd.AddText("-showscores\n")
	cmd.AddText("-showteamscores\n")
}

func resetTeamplay() {
	cmd.AddText("enemycolor off\nteamcolor	off\n")
	cmd.AddText("filter clear\n")
	cl.ResetTriggers()
	cmd.AddText("tp_took default\ntp_pickup default\ntp_point default\n")
}

func resetMisc() {
	cmd.AddText("mapgroup clear\n")
	cl.Session.UserInfo = cl.Session.UserInfo.Remove("ec")
	cl.Session.UserInfo = cl.Session.UserInfo.Remove("exec_class")
	cl.Session.UserInfo = cl.Session.UserInfo.Remove("em")
	cl.Session.UserInfo = cl.Session.UserInfo.Remove("exec_map")
}

const bannerWidth = 100

func writeBorder(f io.Writer) {
	buf := make([]byte, bannerWidth)
	for i := range buf {
		buf[i] = '/'
	}
	fmt.Fprintf(f, "%s\n", buf)
}

func writeBannerLine(f io.Writer, title string, width int) {
	buf := make([]byte, bannerWidth)
	var titleLen, i int

	width = qtext.Bound(1, width, bannerWidth<<3)
	for i = 0; i < width; i++ {
		buf[i] = '/'
		buf[bannerWidth-1-i] = '/'
	}
	for i = width; i < bannerWidth-width; i++ {
		buf[i] = ' '
	}

	if len(title) > bannerWidth-(2*width+4) {
		title = "Config_PrintLine : TITLE TOO BIG"
	}
	titleLen = len(title)
	copy(buf[width+((bannerWidth-titleLen-2*width)>>1):], title)
	fmt.Fprintf(f, "%s\n", buf)
}

func writeHeading(f io.Writer, title string) {
	writeBorder(f)
	writeBannerLine(f, "", 2)
	writeBannerLine(f, title, 2)
	writeBannerLine(f, "", 2)
	writeBorder(f)
	fmt.Fprintf(f, "\n\n")
}

func writePreamble(f io.Writer) {
	writeBorder(f)
	writeBorder(f)
	writeBannerLine(f, "", 3)
	writeBannerLine(f, "", 3)
	writeBannerLine(f, "C L A S S I C Q   C O N F I G U R A T I O N", 3)
	writeBannerLine(f, "", 3)
	writeBannerLine(f, "https://classicq.github.io/", 3)
	writeBannerLine(f, "", 3)
	writeBannerLine(f, "", 3)
	writeBorder(f)
	writeBorder(f)
	fmt.Fprintf(f, "\n\n\n")
}

// resetConfig puts variables, aliases, bindings and the teamplay settings
// back to their defaults and queues default.cfg.
func resetConfig(resetAll bool) {
	resetVariables(cvar.ServerInfo, !resetAll)

	deleteUserAliases()

	deleteUserVariables()

	cmd.AddText("unbindall\n")

	resetButtons()
	resetTeamplay()
	resetMisc()

	cmd.AddText("cl_warncmd 0\n")
	cmd.AddText("exec default.cfg\n")
	if fs.Exists("autoexec.cfg") {
		cmd.AddText("exec autoexec.cfg\n")
	}
	cmd.AddText("cl_warncmd 1\n")
}

// writeConfig writes the configuration file name under classicq/configs.
func writeConfig(name string) {
	var fh *os.File
	var err error
	var outfile string
	newlines := "\n\n\n\n"

	outfile = fmt.Sprintf("%s/classicq/configs/%s", fs.BaseDir, name)

	if fh, err = os.Create(outfile); err != nil {
		fs.CreatePath(outfile)
		if fh, err = os.Create(outfile); err != nil {
			console.ErrorPrintf("Couldn't write \"%s\".\n", name)
			return
		}
	}
	f := bufio.NewWriter(fh)

	writePreamble(f)

	if saveCmdLine.Float() != 0 {
		writeHeading(f, "C O M M A N D   L I N E")
		writeCmdLine(f)
		fmt.Fprint(f, newlines)
	}

	if saveVars.Float() != 0 {
		writeHeading(f, "V A R I A B L E S")
		writeVariables(f)
		fmt.Fprint(f, newlines)
	}

	if saveAliases.Float() != 0 {
		writeHeading(f, "A L I A S E S")
		writeAliases(f)
		fmt.Fprint(f, newlines)
	}

	if saveCommands.Float() != 0 {
		writeHeading(f, "T E A M P L A Y   C O M M A N D S")
		writeTeamplay(f)
		fmt.Fprint(f, newlines)

		writeHeading(f, "M I S C E L L A N E O U S   C O M M A N D S")
		writeMisc(f)
		fmt.Fprint(f, newlines)

		writeHeading(f, "P L U S   C O M M A N D S")
		writeButtons(f)
		fmt.Fprint(f, newlines)
	}

	if saveBinds.Float() != 0 {
		writeHeading(f, "K E Y   B I N D I N G S")
		writeBindings(f)
	}

	f.Flush()
	fh.Close()
}

var saveCalls = 0

// saveConfigCommand is cfg_save. Without a name it wants to be called twice
// before it overwrites default.cfg.
func saveConfigCommand() {
	var filename, path, backup string
	var namebuf string

	if qtext.Argc() > 2 {
		console.Printf("Usage: %s <filename>\n", qtext.Argv(0))
		return
	}

	if qtext.Argc() == 2 {
		namebuf = qtext.Truncate(qtext.FileName(qtext.Argv(1)), qtext.MaxOSPath)
		namebuf = qtext.ForceExt(namebuf, ".cfg")
		filename = namebuf
		saveCalls = 0
	} else {
		if saveCalls == 0 {
			console.Printf("please call %s again to save your current setup as default\n", qtext.Argv(0))
			saveCalls++
			return
		}
		filename = "default.cfg"
		saveCalls = 0
	}

	if backupConfig.Float() != 0 {
		path = fmt.Sprintf("%s/classicq/configs/%s", fs.BaseDir, filename)
		if fh, err := os.Open(path); err == nil {
			fh.Close()
			backup = path + ".bak"
			if fh, err := os.Open(backup); err == nil {
				fh.Close()
				os.Remove(backup)
			}
			sys.Rename(path, backup)
		}
	}

	writeConfig(filename)
	console.Printf("Saving configuration to %s\n", filename)
}

func resetConfigCommand() {
	if qtext.Argc() != 1 {
		console.Printf("Usage: %s \n", qtext.Argv(0))
		return
	}

	console.Printf("Resetting configuration to default state...\n")
	resetConfig(true)
}

func loadConfigCommand() {
	var filename string
	var namebuf string

	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <filename>\n", qtext.Argv(0))
		return
	}

	namebuf = qtext.Truncate(qtext.FileName(qtext.Argv(1)), qtext.MaxOSPath)
	namebuf = qtext.ForceExt(namebuf, ".cfg")
	filename = namebuf

	fh, err := os.Open(fmt.Sprintf("%s/classicq/configs/%s", fs.BaseDir, filename))
	if err != nil {
		console.Printf("Couldn't load config %s\n", filename)
		return
	}
	fh.Close()

	console.Suppress()
	resetConfig(false)
	console.Unsuppress()

	console.Printf("Loading config %s ...\n", filename)

	cmd.AddText("cl_warncmd 0\n")
	cmd.AddText(fmt.Sprintf("exec configs/%s\n", filename))
	cmd.AddText("cl_warncmd 1\n")
}

func registerConfig() {
	cmd.AddCommand("cfg_save", saveConfigCommand)
	cmd.AddCommand("cfg_load", loadConfigCommand)
	cmd.AddCommand("cfg_reset", resetConfigCommand)

	cvar.SetGroup(cvar.GroupConfig)
	cvar.Register(&saveUnchanged)
	cvar.Register(&saveUserInfo)
	cvar.Register(&client.LegacyExec)
	cvar.Register(&client.LegacyWrite)
	cvar.Register(&saveVars)
	cvar.Register(&saveAliases)
	cvar.Register(&saveCommands)
	cvar.Register(&saveBinds)
	cvar.Register(&saveCmdLine)
	cvar.Register(&saveSysInfo)
	cvar.Register(&backupConfig)

	cvar.ResetGroup()
}
