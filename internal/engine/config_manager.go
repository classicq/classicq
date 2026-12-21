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

package engine

// config_manager.c -- cfg_save, cfg_load and cfg_reset

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"sort"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

var cfg_save_unchanged = cvar.Var{Name: "cfg_save_unchanged", Default: "0"}
var cfg_save_userinfo = cvar.Var{Name: "cfg_save_userinfo", Default: "2"}
var cfg_save_cvars = cvar.Var{Name: "cfg_save_cvars", Default: "1"}
var cfg_save_aliases = cvar.Var{Name: "cfg_save_aliases", Default: "1"}
var cfg_save_cmds = cvar.Var{Name: "cfg_save_cmds", Default: "1"}
var cfg_save_binds = cvar.Var{Name: "cfg_save_binds", Default: "1"}
var cfg_save_sysinfo = cvar.Var{Name: "cfg_save_sysinfo", Default: "0"}
var cfg_save_cmdline = cvar.Var{Name: "cfg_save_cmdline", Default: "1"}
var cfg_backup = cvar.Var{Name: "cfg_backup", Default: "0"}

/************************************ DUMP FUNCTIONS ************************************/

const BIND_ALIGN_COL = 20

// a binding that is unset prints as C's "(null)"
func bindingText(i int) string {
	if b, ok := input.Binding(input.Key(i)); ok {
		return b
	}
	return "(null)"
}

func DumpBindings(f io.Writer) {
	var i, leftright int
	var str string
	var stringlen int
	printed := false

	for i = 0; i < 256; i++ {
		leftright = qmath.Btoi(input.SidesMatch(input.Key(i)))
		if _, bound := input.Binding(input.Key(i)); bound || leftright != 0 {
			printed = true
			str = input.Key(i).String()
			stringlen = BIND_ALIGN_COL - len(str) - 6
			if i == ';' {
				fmt.Fprintf(f, "bind  \";\"%*s\"%s\"\n", stringlen, "", bindingText(i))
			} else {
				idx := i
				if leftright != 0 {
					idx = i + 1
				}
				fmt.Fprintf(f, "bind  %s%*s\"%s\"\n", str, stringlen, "", bindingText(idx))
			}
			if leftright != 0 {
				i += 2
			}
		}
	}

	if !printed {
		fmt.Fprintf(f, "//no bindings\n")
	}
}

const CONFIG_MAX_COL = 60

func cvarSkipsConfig(v *cvar.Var) bool {
	return v.Flags&(cvar.UserCreated|cvar.ROM|cvar.InitOnly) != 0 ||
		(v.Group != nil && (v.Group.Name == cvar.GroupNone || v.Group.Name == cvar.GroupServerInfo))
}

func cvarIsUserinfoKey(v *cvar.Var) bool {
	return v.Name == "team" || v.Name == "skin" ||
		v.Name == "spectator" || v.Name == "name" ||
		v.Name == "topcolor" || v.Name == "bottomcolor"
}

func sortCvars(vars []*cvar.Var) {
	sort.Slice(vars, func(a, b int) bool { return cvar.CompareNames(vars[a], vars[b]) < 0 })
}

func DumpVariables(f io.Writer) {
	var v *cvar.Var
	var sorted_vars [256]*cvar.Var
	var group *cvar.Group
	var count, i, col_size int
	skip_userinfo := false

	col_size = 0
	for v = cvar.Vars; v != nil; v = v.Next {
		if !cvarSkipsConfig(v) {
			col_size = max(col_size, len(v.Name))
		}
	}
	col_size = min(col_size+2, CONFIG_MAX_COL)

	if cfg_save_unchanged.Float() != 0 {
		fmt.Fprintf(f, "//All variables (even those with default values) are listed below.\n")
		fmt.Fprintf(f, "//You can use \"cfg_save_unchanged 0\" to save only changed variables.\n\n")
	} else {
		fmt.Fprintf(f, "//Only variables with non-default values are listed below.\n")
		fmt.Fprintf(f, "//You can use \"cfg_save_unchanged 1\" to save all variables.\n\n")
	}

	for group = cvar.Groups; group != nil; group = group.Next {
		if group.Name == cvar.GroupNone ||
			group.Name == cvar.GroupServerInfo ||
			(cfg_save_userinfo.Float() == 0 && group.Name == cvar.GroupUserInfo) {
			continue
		}

		skip_userinfo = cfg_save_userinfo.Float() == 1 && group.Name == cvar.GroupUserInfo

		for count, v = 0, group.Head; v != nil && count < 256; v = v.NextInGroup {
			if skip_userinfo && cvarIsUserinfoKey(v) {
				continue
			}

			if v.Flags&(cvar.UserCreated|cvar.ROM|cvar.InitOnly) == 0 {
				if cfg_save_unchanged.Float() != 0 || v.String() != v.Default {
					sorted_vars[count] = v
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
			sortCvars(sorted_vars[:count])
		}

		fmt.Fprintf(f, "//%s\n", group.Name)
		for i = 0; i < count; i++ {
			v = sorted_vars[i]
			if cfg_save_unchanged.Float() != 0 || v.String() != v.Default {
				fmt.Fprintf(f, "%s%*s\"%s\"\n", v.Name, col_size-len(v.Name), "", v.String())
			}
		}
		fmt.Fprintf(f, "\n")
	}

	for count, v = 0, cvar.Vars; v != nil && count < 256; v = v.Next {
		if v.Group == nil && v.Flags&(cvar.UserCreated|cvar.ROM|cvar.InitOnly) == 0 {
			if cfg_save_unchanged.Float() != 0 || v.String() != v.Default {
				sorted_vars[count] = v
				count++
			}
		}
	}

	if count != 0 {
		sortCvars(sorted_vars[:count])

		fmt.Fprintf(f, "//Unsorted Variables\n")
		for i = 0; i < count; i++ {
			v = sorted_vars[i]
			fmt.Fprintf(f, "%s%*s\"%s\"\n", v.Name, col_size-len(v.Name), "", v.String())
		}
		fmt.Fprintf(f, "\n")
	}

	col_size = col_size - 2
	for count, v = 0, cvar.Vars; v != nil && count < 256; v = v.Next {
		if v.Flags&cvar.UserCreated != 0 {
			sorted_vars[count] = v
			count++
			col_size = max(col_size, len(v.Name))
		}
	}

	if count == 0 {
		return
	}

	col_size = min(col_size+2, CONFIG_MAX_COL)

	sortCvars(sorted_vars[:count])

	fmt.Fprintf(f, "//User Created Variables\n")
	for i = 0; i < count; i++ {
		v = sorted_vars[i]
		set := "set "
		if v.Flags&cvar.UserArchive != 0 {
			set = "seta"
		}
		fmt.Fprintf(f, "%s %s%*s\"%s\"\n", set, v.Name, col_size-len(v.Name)-5, "", v.String())
	}
}

const MAX_ALIGN_COL = 60

func dumpAlias(f io.Writer, a *cmd.Alias, maxlen int) {
	fmt.Fprintf(f, "alias %s%*s\"%s\"\n", a.Name, maxlen+3-len(a.Name), "", a.Value)
}

func DumpAliases(f io.Writer) {
	var maxlen, i, j, count, lonely_count, minus_index, minus_count int
	var b, a *cmd.Alias
	var sorted_aliases, lonely_pluses [2048]*cmd.Alias
	var partner, printed bool

	count = 0
	maxlen = 0
	for a = cmd.Aliases; count < len(sorted_aliases) && a != nil; a = a.Next {
		if a.Flags&(cmd.AliasServer|cmd.AliasTemp) == 0 {
			maxlen = max(maxlen, len(a.Name))
			count++
		}
	}

	if count == 0 {
		fmt.Fprintf(f, "//no aliases\n")
		return
	}

	for i, a = 0, cmd.Aliases; i < count; a = a.Next {
		if a.Flags&(cmd.AliasServer|cmd.AliasTemp) == 0 {
			sorted_aliases[i] = a
			i++
		}
	}

	sort.Slice(sorted_aliases[:count], func(x, y int) bool { return cmd.CompareAliases(sorted_aliases[x], sorted_aliases[y]) < 0 })

	minus_index = -1
	minus_count = 0
	for i = 0; i < count; i++ {
		a = sorted_aliases[i]
		if qtext.At(a.Name, 0) == '-' {
			if minus_index == -1 {
				minus_index = i
			}
			minus_count++
		} else if qtext.At(a.Name, 0) != '+' {
			break
		}
	}

	printed = false
	lonely_count = 0
	for i = 0; i < count; i++ {
		a = sorted_aliases[i]
		if qtext.At(a.Name, 0) != '+' {
			break
		}

		partner = false
		for j = minus_index; j >= 0 && j < minus_index+minus_count; j++ {
			b = sorted_aliases[j]
			if qtext.CompareFold(b.Name[1:], a.Name[1:]) == 0 {
				dumpAlias(f, a, maxlen)
				dumpAlias(f, b, maxlen)
				printed = true
				partner = true
				break
			}
		}

		if !partner {
			lonely_pluses[lonely_count] = a
			lonely_count++
		}
	}

	for i = 0; i < lonely_count; i++ {
		a = lonely_pluses[i]
		dumpAlias(f, a, maxlen)
		printed = true
	}

	for i = minus_index; i >= 0 && i < minus_index+minus_count; i++ {
		a = sorted_aliases[i]
		partner = false
		for j = 0; j < minus_index; j++ {
			b = sorted_aliases[j]
			if qtext.CompareFold(b.Name[1:], a.Name[1:]) == 0 {
				partner = true
				break
			}
		}

		if !partner {
			dumpAlias(f, a, maxlen)
			printed = true
		}
	}

	if minus_index == -1 {
		i = 0
	} else {
		i = minus_index + minus_count
	}
	for ; i < count; i++ {
		a = sorted_aliases[i]
		if minus_index != -1 || qtext.At(a.Name, 0) != '+' {
			if printed {
				fmt.Fprintf(f, "\n")
			}
			printed = false
			dumpAlias(f, a, maxlen)
		}
	}
}

func DumpPlusCommand(f io.Writer, b *kbutton_t, name string) {
	if b.state&1 != 0 && b.down[0] < 0 {
		fmt.Fprintf(f, "+%s\n", name)
	} else {
		fmt.Fprintf(f, "-%s\n", name)
	}
}

func DumpPlusCommands(f io.Writer) {
	DumpPlusCommand(f, &client.in_up, "moveup")
	DumpPlusCommand(f, &client.in_down, "movedown")
	DumpPlusCommand(f, &client.in_forward, "forward")
	DumpPlusCommand(f, &client.in_back, "back")
	DumpPlusCommand(f, &client.in_moveleft, "moveleft")
	DumpPlusCommand(f, &client.in_moveright, "moveright")
	DumpPlusCommand(f, &client.in_attack, "attack")
	DumpPlusCommand(f, &client.in_use, "use")
	DumpPlusCommand(f, &client.in_jump, "jump")
	if sb_showscores {
		fmt.Fprintf(f, "+showscores\n")
	} else {
		fmt.Fprintf(f, "-showscores\n")
	}
	if sb_showteamscores {
		fmt.Fprintf(f, "+showteamscores\n")
	} else {
		fmt.Fprintf(f, "-showteamscores\n")
	}
}

func DumpColorForcing(f io.Writer, name string, topcolor, bottomcolor int) {
	if topcolor < 0 {
		if cfg_save_unchanged.Float() != 0 {
			fmt.Fprintf(f, "%s%*soff\n", name, 13-len(name), "")
		}
	} else {
		if topcolor != bottomcolor {
			fmt.Fprintf(f, "%s%*s%d %d\n", name, 13-len(name), "", topcolor, bottomcolor)
		} else {
			fmt.Fprintf(f, "%s%*s%d\n", name, 13-len(name), "", topcolor)
		}
	}
}

func DumpTeamplay(f io.Writer) {
	DumpColorForcing(f, "teamcolor", client.cl_teamtopcolor, client.cl_teambottomcolor)
	DumpColorForcing(f, "enemycolor", client.cl_enemytopcolor, client.cl_enemybottomcolor)
	fmt.Fprintf(f, "\n")
	client.DumpFlagCommands(f)
	fmt.Fprintf(f, "\n")
	client.TP_DumpMsgFilters(f)
	fmt.Fprintf(f, "\n")
	client.TP_DumpTriggers(f)
}

func DumpMisc(f io.Writer) {
	client.DumpMapGroups(f)
	fmt.Fprintf(f, "\n")

	if client.cl.teamfortress {
		if qtext.CompareFold(protocol.InfoValue(client.cls.userinfo, "ec"), "on") == 0 ||
			qtext.CompareFold(protocol.InfoValue(client.cls.userinfo, "exec_class"), "on") == 0 {
			fmt.Fprintf(f, "setinfo ec on\n")
		}
		if qtext.CompareFold(protocol.InfoValue(client.cls.userinfo, "em"), "on") == 0 ||
			qtext.CompareFold(protocol.InfoValue(client.cls.userinfo, "exec_map"), "on") == 0 {
			fmt.Fprintf(f, "setinfo em on\n")
		}
	}
}

func DumpCmdLine(f io.Writer) {
	fmt.Fprintf(f, "// %s\n", cl_cmdline.String())
}

/************************************ RESET FUNCTIONS ************************************/

func ResetVariables(cvar_flags cvar.Flag, userinfo bool) {
	var v *cvar.Var
	check_userinfos := false

	if userinfo {
		if cfg_save_userinfo.Float() == 0 {
			cvar_flags |= cvar.UserInfo
		} else if userinfo && cfg_save_userinfo.Float() == 1 {
			check_userinfos = true
		}
	}

	for v = cvar.Vars; v != nil; v = v.Next {
		if !(v.Flags&(cvar_flags|cvar.ROM|cvar.InitOnly|cvar.UserCreated) != 0 ||
			(v.Group != nil && v.Group.Name == cvar.GroupNone)) {
			if check_userinfos && cvarIsUserinfoKey(v) {
				continue
			}
			v.Reset()
		}
	}
}

func DeleteUserAliases() {
	var a *cmd.Alias

	for a = cmd.Aliases; a != nil; a = a.Next {
		if a.Flags&(cmd.AliasServer|cmd.AliasTemp) == 0 {
			cmd.DeleteAlias(a.Name)
		}
	}
}

func DeleteUserVariables() {
	var v *cvar.Var

	for v = cvar.Vars; v != nil; v = v.Next {
		if v.Flags&cvar.UserCreated != 0 {
			cvar.Delete(v.Name)
		}
	}
}

func ResetPlusCommands() {
	cmd.AddText("-moveup;-movedown\n")
	cmd.AddText("-forward;-back\n")
	cmd.AddText("-moveleft;-moveright\n")
	cmd.AddText("-attack\n")
	cmd.AddText("-use\n")
	cmd.AddText("-jump\n")
	cmd.AddText("-showscores\n")
	cmd.AddText("-showteamscores\n")
}

func ResetTeamplayCommands() {
	cmd.AddText("enemycolor off\nteamcolor	off\n")
	cmd.AddText("filter clear\n")
	client.TP_ResetAllTriggers()
	cmd.AddText("tp_took default\ntp_pickup default\ntp_point default\n")
}

func ResetMiscCommands() {
	cmd.AddText("mapgroup clear\n")
	client.cls.userinfo = protocol.InfoRemove(client.cls.userinfo, "ec")
	client.cls.userinfo = protocol.InfoRemove(client.cls.userinfo, "exec_class")
	client.cls.userinfo = protocol.InfoRemove(client.cls.userinfo, "em")
	client.cls.userinfo = protocol.InfoRemove(client.cls.userinfo, "exec_map")
}

/************************************ PRINTING FUNCTIONS ************************************/

const CONFIG_WIDTH = 100

func Config_PrintBorder(f io.Writer) {
	buf := make([]byte, CONFIG_WIDTH)
	for i := range buf {
		buf[i] = '/'
	}
	fmt.Fprintf(f, "%s\n", buf)
}

func Config_PrintLine(f io.Writer, title string, width int) {
	buf := make([]byte, CONFIG_WIDTH)
	var title_len, i int

	width = qtext.Bound(1, width, CONFIG_WIDTH<<3)
	for i = 0; i < width; i++ {
		buf[i] = '/'
		buf[CONFIG_WIDTH-1-i] = '/'
	}
	for i = width; i < CONFIG_WIDTH-width; i++ {
		buf[i] = ' '
	}

	if len(title) > CONFIG_WIDTH-(2*width+4) {
		title = "Config_PrintLine : TITLE TOO BIG"
	}
	title_len = len(title)
	copy(buf[width+((CONFIG_WIDTH-title_len-2*width)>>1):], title)
	fmt.Fprintf(f, "%s\n", buf)
}

func Config_PrintHeading(f io.Writer, title string) {
	Config_PrintBorder(f)
	Config_PrintLine(f, "", 2)
	Config_PrintLine(f, title, 2)
	Config_PrintLine(f, "", 2)
	Config_PrintBorder(f)
	fmt.Fprintf(f, "\n\n")
}

func Config_PrintPreamble(f io.Writer) {
	Config_PrintBorder(f)
	Config_PrintBorder(f)
	Config_PrintLine(f, "", 3)
	Config_PrintLine(f, "", 3)
	Config_PrintLine(f, "C L A S S I C Q   C O N F I G U R A T I O N", 3)
	Config_PrintLine(f, "", 3)
	Config_PrintLine(f, "https://classicq.github.io/", 3)
	Config_PrintLine(f, "", 3)
	Config_PrintLine(f, "", 3)
	Config_PrintBorder(f)
	Config_PrintBorder(f)
	fmt.Fprintf(f, "\n\n\n")
}

/************************************ MAIN FUCTIONS	************************************/

func ResetConfigs(resetall bool) {
	ResetVariables(cvar.ServerInfo, !resetall)

	DeleteUserAliases()

	DeleteUserVariables()

	cmd.AddText("unbindall\n")

	ResetPlusCommands()
	ResetTeamplayCommands()
	ResetMiscCommands()

	cmd.AddText("cl_warncmd 0\n")
	cmd.AddText("exec default.cfg\n")
	if fs.Exists("autoexec.cfg") {
		cmd.AddText("exec autoexec.cfg\n")
	}
	cmd.AddText("cl_warncmd 1\n")
}

func DumpConfig(name string) {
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

	Config_PrintPreamble(f)

	if cfg_save_cmdline.Float() != 0 {
		Config_PrintHeading(f, "C O M M A N D   L I N E")
		DumpCmdLine(f)
		fmt.Fprint(f, newlines)
	}

	if cfg_save_cvars.Float() != 0 {
		Config_PrintHeading(f, "V A R I A B L E S")
		DumpVariables(f)
		fmt.Fprint(f, newlines)
	}

	if cfg_save_aliases.Float() != 0 {
		Config_PrintHeading(f, "A L I A S E S")
		DumpAliases(f)
		fmt.Fprint(f, newlines)
	}

	if cfg_save_cmds.Float() != 0 {
		Config_PrintHeading(f, "T E A M P L A Y   C O M M A N D S")
		DumpTeamplay(f)
		fmt.Fprint(f, newlines)

		Config_PrintHeading(f, "M I S C E L L A N E O U S   C O M M A N D S")
		DumpMisc(f)
		fmt.Fprint(f, newlines)

		Config_PrintHeading(f, "P L U S   C O M M A N D S")
		DumpPlusCommands(f)
		fmt.Fprint(f, newlines)
	}

	if cfg_save_binds.Float() != 0 {
		Config_PrintHeading(f, "K E Y   B I N D I N G S")
		DumpBindings(f)
	}

	f.Flush()
	fh.Close()
}

/************************************ API ************************************/

var saveconfig_call_count = 0

func SaveConfig_f() {
	var filename, filename_ext, backupname_ext string
	var namebuf string

	if qtext.Argc() > 2 {
		console.Printf("Usage: %s <filename>\n", qtext.Argv(0))
		return
	}

	if qtext.Argc() == 2 {
		namebuf = qtext.Truncate(qtext.FileName(qtext.Argv(1)), qtext.MaxOSPath)
		namebuf = qtext.ForceExt(namebuf, ".cfg")
		filename = namebuf
		saveconfig_call_count = 0
	} else {
		if saveconfig_call_count == 0 {
			console.Printf("please call %s again to save your current setup as default\n", qtext.Argv(0))
			saveconfig_call_count++
			return
		}
		filename = "default.cfg"
		saveconfig_call_count = 0
	}

	if cfg_backup.Float() != 0 {
		filename_ext = fmt.Sprintf("%s/classicq/configs/%s", fs.BaseDir, filename)
		if fh, err := os.Open(filename_ext); err == nil {
			fh.Close()
			backupname_ext = filename_ext + ".bak"
			if fh, err := os.Open(backupname_ext); err == nil {
				fh.Close()
				os.Remove(backupname_ext)
			}
			sys.Rename(filename_ext, backupname_ext)
		}
	}

	DumpConfig(filename)
	console.Printf("Saving configuration to %s\n", filename)
}

func ResetConfigs_f() {
	if qtext.Argc() != 1 {
		console.Printf("Usage: %s \n", qtext.Argv(0))
		return
	}

	console.Printf("Resetting configuration to default state...\n")
	ResetConfigs(true)
}

func LoadConfig_f() {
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
	ResetConfigs(false)
	console.Unsuppress()

	console.Printf("Loading config %s ...\n", filename)

	cmd.AddText("cl_warncmd 0\n")
	cmd.AddText(fmt.Sprintf("exec configs/%s\n", filename))
	cmd.AddText("cl_warncmd 1\n")
}

func ConfigManager_CvarInit() {
	cmd.AddCommand("cfg_save", SaveConfig_f)
	cmd.AddCommand("cfg_load", LoadConfig_f)
	cmd.AddCommand("cfg_reset", ResetConfigs_f)

	cvar.SetGroup(cvar.GroupConfig)
	cvar.Register(&cfg_save_unchanged)
	cvar.Register(&cfg_save_userinfo)
	cvar.Register(&cfg_legacy_exec)
	cvar.Register(&cfg_legacy_write)
	cvar.Register(&cfg_save_cvars)
	cvar.Register(&cfg_save_aliases)
	cvar.Register(&cfg_save_cmds)
	cvar.Register(&cfg_save_binds)
	cvar.Register(&cfg_save_cmdline)
	cvar.Register(&cfg_save_sysinfo)
	cvar.Register(&cfg_backup)

	cvar.ResetGroup()
}
