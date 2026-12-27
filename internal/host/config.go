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
	"bytes"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

var (
	saveUnchanged = cvar.Var{Name: "cfg_save_unchanged", Default: "0"}
	saveUserInfo  = cvar.Var{Name: "cfg_save_userinfo", Default: "2"}
	saveVars      = cvar.Var{Name: "cfg_save_cvars", Default: "1"}
	saveAliases   = cvar.Var{Name: "cfg_save_aliases", Default: "1"}
	saveCommands  = cvar.Var{Name: "cfg_save_cmds", Default: "1"}
	saveBinds     = cvar.Var{Name: "cfg_save_binds", Default: "1"}
	saveSysInfo   = cvar.Var{Name: "cfg_save_sysinfo", Default: "0"}
	saveCmdLine   = cvar.Var{Name: "cfg_save_cmdline", Default: "1"}
	backupConfig  = cvar.Var{Name: "cfg_backup", Default: "0"}
)

const (
	bindColumn    = 20
	maxNameColumn = 60

	// A saved file takes this many variables in a section and this many
	// aliases; what is over stays out of it.
	maxSectionVars  = 256
	maxSavedAliases = 2048
)

// unsaved marks the variables a saved file never has and a reset leaves
// alone.
const unsaved = cvar.UserCreated | cvar.ROM | cvar.InitOnly

func writeBindings(f io.Writer) {
	printed := false
	for k := input.Key(0); k < 256; k++ {
		sides := input.SidesMatch(k)
		command, bound := input.Binding(k)
		if !bound && !sides {
			continue
		}
		printed = true

		name := k.String()
		pad := bindColumn - len(name) - 6
		if k == ';' {
			name = `";"`
		}
		if sides {
			// one line stands for the left key and the right one
			command, _ = input.Binding(k + 1)
			k += 2
		}
		fmt.Fprintf(f, "bind  %s%*s\"%s\"\n", name, pad, "", command)
	}

	if !printed {
		fmt.Fprintf(f, "//no bindings\n")
	}
}

func cvarSkipsConfig(v *cvar.Var) bool {
	return v.Flags&unsaved != 0 ||
		(v.Group != nil && (v.Group.Name == cvar.GroupNone || v.Group.Name == cvar.GroupServerInfo))
}

func isUserInfoKey(v *cvar.Var) bool {
	switch v.Name {
	case "team", "skin", "spectator", "name", "topcolor", "bottomcolor":
		return true
	}
	return false
}

func writeVariable(f io.Writer, v *cvar.Var, column int) {
	fmt.Fprintf(f, "%s%*s\"%s\"\n", v.Name, column-len(v.Name), "", v.String())
}

// writeVariables writes the variables group by group, then the ones without
// a group and the ones the user created.
func writeVariables(f io.Writer) {
	all := saveUnchanged.Bool()
	saved := func(v *cvar.Var) bool {
		return v.Flags&unsaved == 0 && (all || v.String() != v.Default)
	}

	column := 0
	for v := range cvar.Vars() {
		if !cvarSkipsConfig(v) {
			column = max(column, len(v.Name))
		}
	}
	column = min(column+2, maxNameColumn)

	if all {
		fmt.Fprintf(f, "//All variables (even those with default values) are listed below.\n")
		fmt.Fprintf(f, "//You can use \"cfg_save_unchanged 0\" to save only changed variables.\n\n")
	} else {
		fmt.Fprintf(f, "//Only variables with non-default values are listed below.\n")
		fmt.Fprintf(f, "//You can use \"cfg_save_unchanged 1\" to save all variables.\n\n")
	}

	listed := make([]*cvar.Var, 0, maxSectionVars)

	for group := range cvar.Groups() {
		userInfo := group.Name == cvar.GroupUserInfo
		if group.Name == cvar.GroupNone || group.Name == cvar.GroupServerInfo ||
			(userInfo && saveUserInfo.Float() == 0) {
			continue
		}
		withoutKeys := userInfo && saveUserInfo.Float() == 1

		listed = listed[:0]
		for v := range group.Vars() {
			if len(listed) == maxSectionVars {
				break
			}
			if saved(v) && !(withoutKeys && isUserInfoKey(v)) {
				listed = append(listed, v)
			}
		}
		if len(listed) == 0 {
			continue
		}

		switch group.Name {
		case cvar.GroupItemNames, cvar.GroupItemNeed, cvar.GroupUserInfo, cvar.GroupSkin:
			// these keep the order of the group
		default:
			slices.SortFunc(listed, cvar.CompareNames)
		}

		fmt.Fprintf(f, "//%s\n", group.Name)
		for _, v := range listed {
			writeVariable(f, v, column)
		}
		fmt.Fprintln(f)
	}

	listed = listed[:0]
	for v := range cvar.Vars() {
		if len(listed) == maxSectionVars {
			break
		}
		if v.Group == nil && saved(v) {
			listed = append(listed, v)
		}
	}
	if len(listed) != 0 {
		slices.SortFunc(listed, cvar.CompareNames)

		fmt.Fprintf(f, "//Unsorted Variables\n")
		for _, v := range listed {
			writeVariable(f, v, column)
		}
		fmt.Fprintln(f)
	}

	column -= 2
	listed = listed[:0]
	for v := range cvar.Vars() {
		if len(listed) == maxSectionVars {
			break
		}
		if v.Flags&cvar.UserCreated != 0 {
			listed = append(listed, v)
			column = max(column, len(v.Name))
		}
	}
	if len(listed) == 0 {
		return
	}
	column = min(column+2, maxNameColumn)

	slices.SortFunc(listed, cvar.CompareNames)

	fmt.Fprintf(f, "//User Created Variables\n")
	for _, v := range listed {
		fmt.Fprintf(f, "set  %s%*s\"%s\"\n", v.Name, column-len(v.Name)-5, "", v.String())
	}
}

func writeAlias(f io.Writer, a *cmd.Alias, width int) {
	fmt.Fprintf(f, "alias %s%*s\"%s\"\n", a.Name, width+3-len(a.Name), "", a.Value)
}

// cutSigned splits off the leading aliases whose names start with sign.
func cutSigned(aliases []*cmd.Alias, sign byte) (signed, rest []*cmd.Alias) {
	n := 0
	for n < len(aliases) && qtext.At(aliases[n].Name, 0) == sign {
		n++
	}
	return aliases[:n], aliases[n:]
}

// aliasPartner returns the alias in others that has the name of a after
// the sign, nil when there is none.
func aliasPartner(a *cmd.Alias, others []*cmd.Alias) *cmd.Alias {
	for _, b := range others {
		if qtext.CompareFold(b.Name[1:], a.Name[1:]) == 0 {
			return b
		}
	}
	return nil
}

// writeAliases writes the aliases by name: every +name with its -name, the
// +names and the -names that have no partner, then the rest.
func writeAliases(f io.Writer) {
	var saved []*cmd.Alias
	width := 0
	for a := range cmd.Aliases() {
		if len(saved) == maxSavedAliases {
			break
		}
		if a.Flags&(cmd.AliasServer|cmd.AliasTemp) == 0 {
			saved = append(saved, a)
			width = max(width, len(a.Name))
		}
	}
	if len(saved) == 0 {
		fmt.Fprintf(f, "//no aliases\n")
		return
	}

	// the order has the +names first and the -names right after them
	slices.SortFunc(saved, cmd.CompareAliases)
	pluses, rest := cutSigned(saved, '+')
	minuses, rest := cutSigned(rest, '-')

	for _, plus := range pluses {
		if minus := aliasPartner(plus, minuses); minus != nil {
			writeAlias(f, plus, width)
			writeAlias(f, minus, width)
		}
	}
	for _, plus := range pluses {
		if aliasPartner(plus, minuses) == nil {
			writeAlias(f, plus, width)
		}
	}
	for _, minus := range minuses {
		if aliasPartner(minus, pluses) == nil {
			writeAlias(f, minus, width)
		}
	}

	if len(pluses)+len(minuses) != 0 && len(rest) != 0 {
		fmt.Fprintln(f)
	}
	for _, a := range rest {
		writeAlias(f, a, width)
	}
}

func writeHeld(f io.Writer, name string, held bool) {
	if held {
		fmt.Fprintf(f, "+%s\n", name)
	} else {
		fmt.Fprintf(f, "-%s\n", name)
	}
}

// writeButton writes a button as held only when the console holds it: one
// held by a key comes back with the key.
func writeButton(f io.Writer, b *client.Button, name string) {
	writeHeld(f, name, b.State&1 != 0 && b.Down[0] < 0)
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
	writeHeld(f, "showscores", statusBar.ScoresShown())
	writeHeld(f, "showteamscores", statusBar.TeamScoresShown())
}

func writeForcedColors(f io.Writer, name string, top, bottom int) {
	pad := 13 - len(name)
	switch {
	case top < 0:
		if saveUnchanged.Bool() {
			fmt.Fprintf(f, "%s%*soff\n", name, pad, "")
		}
	case top != bottom:
		fmt.Fprintf(f, "%s%*s%d %d\n", name, pad, "", top, bottom)
	default:
		fmt.Fprintf(f, "%s%*s%d\n", name, pad, "", top)
	}
}

func writeTeamplay(f io.Writer) {
	writeForcedColors(f, "teamcolor", cl.TeamTopColor, cl.TeamBottomColor)
	writeForcedColors(f, "enemycolor", cl.EnemyTopColor, cl.EnemyBottomColor)
	fmt.Fprintln(f)
	cl.WriteFlagCommands(f)
	fmt.Fprintln(f)
	cl.WriteMsgFilters(f)
	fmt.Fprintln(f)
	cl.WriteTriggers(f)
}

func writeMisc(f io.Writer) {
	cl.WriteMapGroups(f)
	fmt.Fprintln(f)

	if cl.Game.TeamFortress {
		on := func(key string) bool {
			return qtext.CompareFold(cl.Session.UserInfo.Value(key), "on") == 0
		}
		if on("ec") || on("exec_class") {
			fmt.Fprintf(f, "setinfo ec on\n")
		}
		if on("em") || on("exec_map") {
			fmt.Fprintf(f, "setinfo em on\n")
		}
	}
}

// resetVariables puts the variables back to their defaults. Unless all is
// set, the userinfo variables that cfg_save_userinfo keeps out of a saved
// file stay as they are.
func resetVariables(all bool) {
	kept := cvar.ServerInfo | unsaved
	keepKeys := false
	if !all {
		switch saveUserInfo.Float() {
		case 0:
			kept |= cvar.UserInfo
		case 1:
			keepKeys = true
		}
	}

	for v := range cvar.Vars() {
		if v.Flags&kept != 0 || (v.Group != nil && v.Group.Name == cvar.GroupNone) {
			continue
		}
		if keepKeys && isUserInfoKey(v) {
			continue
		}
		v.Reset()
	}
}

func deleteUserAliases() {
	for a := range cmd.Aliases() {
		if a.Flags&(cmd.AliasServer|cmd.AliasTemp) == 0 {
			cmd.DeleteAlias(a.Name)
		}
	}
}

func deleteUserVariables() {
	for v := range cvar.Vars() {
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
	for _, key := range []string{"ec", "exec_class", "em", "exec_map"} {
		cl.Session.UserInfo = cl.Session.UserInfo.Remove(key)
	}
}

const bannerWidth = 100

func writeBorder(f io.Writer) {
	fmt.Fprintln(f, strings.Repeat("/", bannerWidth))
}

// writeBannerLine writes title in the middle of a line that has edge
// slashes at either end.
func writeBannerLine(f io.Writer, title string, edge int) {
	line := bytes.Repeat([]byte{' '}, bannerWidth)
	for i := range edge {
		line[i] = '/'
		line[bannerWidth-1-i] = '/'
	}
	copy(line[(bannerWidth-len(title))/2:], title)
	fmt.Fprintf(f, "%s\n", line)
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
// back to their defaults and queues default.cfg. A load passes all as false:
// see resetVariables.
func resetConfig(all bool) {
	resetVariables(all)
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

// configName makes the file name out of an argument of cfg_save or
// cfg_load: no directories, and .cfg at the end.
func configName(arg string) string {
	return qtext.ForceExt(qtext.Truncate(qtext.FileName(arg), qtext.MaxOSPath), ".cfg")
}

func configPath(name string) string {
	return fs.BaseDir + "/classicq/configs/" + name
}

const sectionGap = "\n\n\n\n"

// writeConfig writes the configuration file name under classicq/configs.
func writeConfig(name string) error {
	path := configPath(name)
	fh, err := os.Create(path)
	if err != nil {
		fs.CreatePath(path)
		if fh, err = os.Create(path); err != nil {
			return err
		}
	}
	f := bufio.NewWriter(fh)

	writePreamble(f)

	if saveCmdLine.Bool() {
		writeHeading(f, "C O M M A N D   L I N E")
		fmt.Fprintf(f, "// %s\n", client.CmdLine.String())
		fmt.Fprint(f, sectionGap)
	}

	if saveVars.Bool() {
		writeHeading(f, "V A R I A B L E S")
		writeVariables(f)
		fmt.Fprint(f, sectionGap)
	}

	if saveAliases.Bool() {
		writeHeading(f, "A L I A S E S")
		writeAliases(f)
		fmt.Fprint(f, sectionGap)
	}

	if saveCommands.Bool() {
		writeHeading(f, "T E A M P L A Y   C O M M A N D S")
		writeTeamplay(f)
		fmt.Fprint(f, sectionGap)

		writeHeading(f, "M I S C E L L A N E O U S   C O M M A N D S")
		writeMisc(f)
		fmt.Fprint(f, sectionGap)

		writeHeading(f, "P L U S   C O M M A N D S")
		writeButtons(f)
		fmt.Fprint(f, sectionGap)
	}

	if saveBinds.Bool() {
		writeHeading(f, "K E Y   B I N D I N G S")
		writeBindings(f)
	}

	err = f.Flush()
	if closeErr := fh.Close(); err == nil {
		err = closeErr
	}
	return err
}

// saveAsked is set once cfg_save without a name has asked to be called
// again.
var saveAsked bool

// saveConfigCommand is cfg_save. Without a name it wants to be called twice
// before it overwrites default.cfg.
func saveConfigCommand() {
	if qtext.Argc() > 2 {
		console.Printf("Usage: %s <filename>\n", qtext.Argv(0))
		return
	}

	name := "default.cfg"
	if qtext.Argc() == 2 {
		name = configName(qtext.Argv(1))
	} else if !saveAsked {
		console.Printf("Call %s again to save the current setup as default.cfg\n", qtext.Argv(0))
		saveAsked = true
		return
	}
	saveAsked = false

	if backupConfig.Bool() {
		path := configPath(name)
		if _, err := os.Stat(path); err == nil {
			backup := path + ".bak"
			os.Remove(backup)
			sys.Rename(path, backup)
		}
	}

	if err := writeConfig(name); err != nil {
		console.ErrorPrintf("Couldn't save the configuration: %v\n", err)
		return
	}
	console.Printf("Saved the configuration to %s\n", name)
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
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <filename>\n", qtext.Argv(0))
		return
	}

	name := configName(qtext.Argv(1))
	fh, err := os.Open(configPath(name))
	if err != nil {
		console.Printf("Couldn't load config %s\n", name)
		return
	}
	fh.Close()

	console.Suppress()
	resetConfig(false)
	console.Unsuppress()

	console.Printf("Loading config %s ...\n", name)

	cmd.AddText("cl_warncmd 0\n")
	cmd.AddText(fmt.Sprintf("exec configs/%s\n", name))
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
