// Copyright (C) 1996-1997 Id Software, Inc.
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
// See the GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program; if not, write to the Free Software
// Foundation, Inc., 59 Temple Place - Suite 330, Boston, MA  02111-1307, USA.

package engine

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// cvar flags
const (
	CVAR_ARCHIVE      = 1
	CVAR_USERINFO     = 2 // mirrored to userinfo
	CVAR_SERVERINFO   = 4 // mirrored to serverinfo
	CVAR_ROM          = 8 // read only
	CVAR_INIT         = 16
	CVAR_USER_CREATED = 32 // created by a set command
	CVAR_USER_ARCHIVE = 64 // created by a seta command
	CVAR_CHANGED      = 128
)

type Cvar_t struct {
	Name               string
	String             string
	Flags              int
	OnChange           func(v *Cvar_t, value string) bool
	PostChangeCallback func(v *Cvar_t)
	Value              float32
	Defaultvalue       string
	Group              *Cvar_group_t
	Next_in_group      *Cvar_t
	hash_next          *Cvar_t
	Next               *Cvar_t
}

type Cvar_group_t struct {
	Name  string
	count int
	Head  *Cvar_t
	Next  *Cvar_group_t
}

// cvar_groups.h
const (
	CVAR_GROUP_NO_GROUP           = "#No Group#"
	CVAR_GROUP_SERVER_PERMISSIONS = "Serverside Permissions"
	CVAR_GROUP_SERVER_PHYSICS     = "Serverside Physics"
	CVAR_GROUP_SERVERINFO         = "Serverinfo Keys"
	CVAR_GROUP_SERVER_MAIN        = "Server Settings"
	CVAR_GROUP_ITEM_NEED          = "Item Need Amounts"
	CVAR_GROUP_ITEM_NAMES         = "Item Names"
	CVAR_GROUP_SPECTATOR          = "Spectator Tracking"
	CVAR_GROUP_SCREENSHOTS        = "Screenshot Settings"
	CVAR_GROUP_DEMO               = "Demo Handling"
	CVAR_GROUP_MATCH_TOOLS        = "Match Tools"
	CVAR_GROUP_VIEW               = "View Settings"
	CVAR_GROUP_BLEND              = "Screen & Powerup Blends"
	CVAR_GROUP_SCREEN             = "Screen Settings"
	CVAR_GROUP_CROSSHAIR          = "Crosshair Settings"
	CVAR_GROUP_SBAR               = "Status Bar and Scoreboard"
	CVAR_GROUP_NETWORK            = "Network Settings"
	CVAR_GROUP_INPUT_MISC         = "Input - Misc"
	CVAR_GROUP_INPUT_JOY          = "Input - Joystick"
	CVAR_GROUP_INPUT_MOUSE        = "Input - Mouse"
	CVAR_GROUP_INPUT_KEYBOARD     = "Input - Keyboard"
	CVAR_GROUP_MP3                = "MP3 Settings"
	CVAR_GROUP_SOUND              = "Sound Settings"
	CVAR_GROUP_VIDEO              = "Video Settings"
	CVAR_GROUP_SYSTEM_SETTINGS    = "System Settings"
	CVAR_GROUP_OPENGL             = "OpenGL Rendering"
	CVAR_GROUP_TEXTURES           = "Texture Settings"
	CVAR_GROUP_VIEWMODEL          = "Weapon View Model Settings"
	CVAR_GROUP_TURB               = "Water and Sky Settings"
	CVAR_GROUP_LIGHTING           = "Lighting"
	CVAR_GROUP_PARTICLES          = "Particle Effects"
	CVAR_GROUP_EYECANDY           = "FPS and EyeCandy Settings"
	CVAR_GROUP_CHAT               = "Chat Settings"
	CVAR_GROUP_CONSOLE            = "Console Settings"
	CVAR_GROUP_SKIN               = "Skin Settings"
	CVAR_GROUP_COMMUNICATION      = "Teamplay Communications"
	CVAR_GROUP_USERINFO           = "Player Settings"
	CVAR_GROUP_CONFIG             = "Config Management"
)

var cvar_groups_list = []string{
	CVAR_GROUP_NO_GROUP,
	CVAR_GROUP_SERVER_PERMISSIONS,
	CVAR_GROUP_SERVER_PHYSICS,
	CVAR_GROUP_SERVERINFO,
	CVAR_GROUP_SERVER_MAIN,
	CVAR_GROUP_ITEM_NEED,
	CVAR_GROUP_ITEM_NAMES,
	CVAR_GROUP_SPECTATOR,
	CVAR_GROUP_SCREENSHOTS,
	CVAR_GROUP_DEMO,
	CVAR_GROUP_MATCH_TOOLS,
	CVAR_GROUP_VIEW,
	CVAR_GROUP_BLEND,
	CVAR_GROUP_SCREEN,
	CVAR_GROUP_CROSSHAIR,
	CVAR_GROUP_SBAR,
	CVAR_GROUP_NETWORK,
	CVAR_GROUP_INPUT_MISC,
	CVAR_GROUP_INPUT_JOY,
	CVAR_GROUP_INPUT_MOUSE,
	CVAR_GROUP_INPUT_KEYBOARD,
	CVAR_GROUP_MP3,
	CVAR_GROUP_SOUND,
	CVAR_GROUP_VIDEO,
	CVAR_GROUP_SYSTEM_SETTINGS,
	CVAR_GROUP_OPENGL,
	CVAR_GROUP_TEXTURES,
	CVAR_GROUP_VIEWMODEL,
	CVAR_GROUP_TURB,
	CVAR_GROUP_LIGHTING,
	CVAR_GROUP_PARTICLES,
	CVAR_GROUP_EYECANDY,
	CVAR_GROUP_CHAT,
	CVAR_GROUP_CONSOLE,
	CVAR_GROUP_SKIN,
	CVAR_GROUP_COMMUNICATION,
	CVAR_GROUP_USERINFO,
	CVAR_GROUP_CONFIG,
}

// cvar.c -- dynamic variable tracking

// registration state, set by the host
var (
	Cvarsregged      int
	Host_initialized bool // true if into command execution
)

// set at init by the packages above: the command registry, the client's
// userinfo and the ruleset check
var (
	Cvar_cmdExists  func(name string) bool
	Cvar_onUserinfo func(key, value string)
	Cvar_validate   func(v *Cvar_t, value string, floatvalue float32) bool
)

// read by the layers below the client
var (
	Developer  = Cvar_t{Name: "developer", String: "0"}
	Cl_warncmd = Cvar_t{Name: "cl_warncmd", String: "0"}
)

var cvar_hash [32]*Cvar_t
var Cvar_vars *Cvar_t

var cvar_viewdefault = Cvar_t{Name: "cvar_viewdefault", String: "1"}

func Cvar_FindVar(var_name string) *Cvar_t {
	key := qtext.Com_HashKey(var_name)
	for v := cvar_hash[key]; v != nil; v = v.hash_next {
		if qtext.Q_strcasecmp(var_name, v.Name) == 0 {
			return v
		}
	}
	return nil
}

func Cvar_ResetVar(v *Cvar_t) {
	if v.String != v.Defaultvalue {
		Cvar_Set(v, v.Defaultvalue)
	}
	v.Flags &^= CVAR_CHANGED
}

func Cvar_Reset_f() {
	if qtext.Cmd_Argc() != 2 {
		console.Com_Printf("Usage: %s <variable>\n", qtext.Cmd_Argv(0))
		return
	}
	s := qtext.Cmd_Argv(1)
	if v := Cvar_FindVar(s); v != nil {
		Cvar_ResetVar(v)
	} else {
		console.Com_Printf("%s : No variable with name %s\n", qtext.Cmd_Argv(0), s)
	}
}

// "%f" with trailing zeros and a bare dot stripped, as cvar.c does by hand.
func CvarFloatString(value float32) string {
	val := fmt.Sprintf("%f", float64(value))
	i := len(val) - 1
	for i > 0 && val[i] == '0' {
		i--
	}
	if val[i] == '.' {
		return val[:i]
	}
	return val[:i+1]
}

func Cvar_SetDefault(v *Cvar_t, value float32) {
	val := CvarFloatString(value)
	v.Defaultvalue = val
	if v.Flags&CVAR_CHANGED == 0 {
		Cvar_Set(v, val)
		v.Flags &^= CVAR_CHANGED
	}
}

func Cvar_VariableValue(var_name string) float32 {
	v := Cvar_FindVar(var_name)
	if v == nil {
		return 0
	}
	return qtext.Q_atof(v.String)
}

func Cvar_VariableString(var_name string) string {
	v := Cvar_FindVar(var_name)
	if v == nil {
		return ""
	}
	return v.String
}

// Returns "" where C returns NULL.
func Cvar_CompleteVariable(partial string) string {
	n := len(partial)
	if n == 0 {
		return ""
	}

	// check exact match
	for cvar := Cvar_vars; cvar != nil; cvar = cvar.Next {
		if qtext.Q_strcasecmp(partial, cvar.Name) == 0 {
			return cvar.Name
		}
	}

	// check partial match
	for cvar := Cvar_vars; cvar != nil; cvar = cvar.Next {
		if qtext.Q_strncasecmp(partial, cvar.Name, uint(n)) == 0 {
			return cvar.Name
		}
	}

	return ""
}

func Cvar_CompleteCountPossible(partial string) int {
	n := len(partial)
	if n == 0 {
		return 0
	}
	c := 0
	for cvar := Cvar_vars; cvar != nil; cvar = cvar.Next {
		if qtext.Q_strncasecmp(partial, cvar.Name, uint(n)) == 0 {
			c++
		}
	}
	return c
}

var cvar_changing = false

func Cvar_Set(v *Cvar_t, value string) {
	if v == nil {
		return
	}

	if v.Flags&CVAR_ROM != 0 {
		console.Com_Printf("\"%s\" is write protected\n", v.Name)
		return
	}

	if v.Flags&CVAR_INIT != 0 && Host_initialized {
		if Cl_warncmd.Value != 0 || Developer.Value != 0 {
			console.Com_Printf("\"%s\" can only be changed with \"+set %s %s\" on the command line.\n", v.Name, v.Name, value)
		}
		return
	}

	floatvalue := qtext.Q_atof(value)

	if Cvar_validate != nil && !Cvar_validate(v, value, floatvalue) {
		console.Com_Printf("Ruleset disallows setting \"%s\" variable to \"%s\".\n", v.Name, value)
		return
	}

	v.Flags |= CVAR_CHANGED

	if v.OnChange != nil && !cvar_changing {
		cvar_changing = true
		if v.OnChange(v, value) {
			cvar_changing = false
			return
		}
		cvar_changing = false
	}

	v.String = value
	v.Value = floatvalue

	if v.Flags&CVAR_USERINFO != 0 {
		if Cvar_onUserinfo != nil {
			Cvar_onUserinfo(v.Name, v.String)
		}
	}

	if v.PostChangeCallback != nil {
		v.PostChangeCallback(v)
	}
}

func Cvar_ForceSet(v *Cvar_t, value string) {
	if v == nil {
		return
	}
	saved_flags := v.Flags
	v.Flags &^= CVAR_ROM
	Cvar_Set(v, value)
	v.Flags = saved_flags
}

func Cvar_SetValue(v *Cvar_t, value float32) {
	Cvar_Set(v, CvarFloatString(value))
}

func Cvar_GetFlags(v *Cvar_t) int {
	return v.Flags
}

func Cvar_SetFlags(v *Cvar_t, flags int) {
	v.Flags = flags
}

var cvar_current_group *Cvar_group_t
var Cvar_groups *Cvar_group_t

var cvar_groups_initialised = false

func Cvar_AddGroup(name string) *Cvar_group_t {
	if !cvar_groups_initialised {
		cvar_groups_initialised = true
		for _, s := range cvar_groups_list {
			Cvar_AddGroup(s)
		}
	}

	for g := Cvar_groups; g != nil; g = g.Next {
		if qtext.Q_strcasecmp(g.Name, name) == 0 {
			return g
		}
	}

	newgroup := &Cvar_group_t{Name: qtext.Strlcpy(name, 65)}
	newgroup.Next = Cvar_groups
	Cvar_groups = newgroup
	return newgroup
}

func Cvar_SetCurrentGroup(name string) {
	for g := Cvar_groups; g != nil; g = g.Next {
		if g.Name == name {
			cvar_current_group = g
			return
		}
	}
	cvar_current_group = Cvar_AddGroup(name)
}

func Cvar_ResetCurrentGroup() {
	cvar_current_group = nil
}

func Cvar_AddCvarToGroup(v *Cvar_t) {
	v.Group = cvar_current_group
	if v.Group != nil {
		v.Next_in_group = v.Group.Head
		v.Group.Head = v
		v.Group.count++
	} else {
		v.Next_in_group = nil
	}
}

// Adds a freestanding variable to the variable list.
// If the variable already exists, the value will not be set.
// The flags will be or'ed in if the variable exists.
func Cvar_Register(v *Cvar_t) {
	if Cvarsregged != 0 {
		fmt.Printf("Cvar \"%s\" registered too late\n", v.Name)
	}

	// first check to see if it has already been defined
	old := Cvar_FindVar(v.Name)
	if old != nil && old.Flags&CVAR_USER_CREATED == 0 {
		console.Com_Printf("Can't register variable %s, already defined\n", v.Name)
		return
	}

	// check for overlap with a command
	if Cvar_cmdExists != nil && Cvar_cmdExists(v.Name) {
		console.Com_Printf("Cvar_Register: %s is a command\n", v.Name)
		return
	}

	v.Defaultvalue = v.String
	if old != nil {
		v.Flags |= old.Flags &^ CVAR_USER_CREATED
		s := qtext.Strlcpy(old.String, 512)
		Cvar_Delete(old.Name)
		if v.Flags&CVAR_ROM == 0 {
			v.String = s
		}
	}

	v.Value = qtext.Q_atof(v.String)

	// link the variable in
	key := qtext.Com_HashKey(v.Name)
	v.hash_next = cvar_hash[key]
	cvar_hash[key] = v
	v.Next = Cvar_vars
	Cvar_vars = v

	Cvar_AddCvarToGroup(v)

	if v.Flags&CVAR_USERINFO != 0 {
		if Cvar_onUserinfo != nil {
			Cvar_onUserinfo(v.Name, v.String)
		}
	}
}

func Cvar_Command() bool {
	// check variables
	v := Cvar_FindVar(qtext.Cmd_Argv(0))
	if v == nil {
		return false
	}

	if qtext.Cmd_Argc() == 1 {
		if cvar_viewdefault.Value != 0 {
			console.Com_Printf("%s : default value is \"%s\"\n", v.Name, v.Defaultvalue)
			console.Com_Printf("%*s current value is \"%s\"\n", len(v.Name)+2, "", v.String)
		} else {
			console.Com_Printf("\"%s\" is \"%s\"\n", v.Name, v.String)
		}
	} else {
		Cvar_Set(v, qtext.Cmd_MakeArgs(1))
	}

	return true
}

// Writes lines containing "set variable value" for all variables with the
// archive flag set to true.
func Cvar_WriteVariables(f io.Writer) {
	// write builtin cvars in a QW compatible way
	for v := Cvar_vars; v != nil; v = v.Next {
		if v.Flags&CVAR_ARCHIVE != 0 {
			fmt.Fprintf(f, "%s \"%s\"\n", v.Name, v.String)
		}
	}

	// write everything else
	for v := Cvar_vars; v != nil; v = v.Next {
		if v.Flags&CVAR_USER_ARCHIVE != 0 {
			fmt.Fprintf(f, "seta %s \"%s\"\n", v.Name, v.String)
		}
	}
}

func Cvar_Toggle_f() {
	if qtext.Cmd_Argc() != 2 {
		console.Com_Printf("toggle <cvar> : toggle a cvar on/off\n")
		return
	}

	v := Cvar_FindVar(qtext.Cmd_Argv(1))
	if v == nil {
		console.Com_Printf("Unknown variable \"%s\"\n", qtext.Cmd_Argv(1))
		return
	}

	if v.Value != 0 {
		Cvar_Set(v, "0")
	} else {
		Cvar_Set(v, "1")
	}
}

func Cvar_CvarList_f() {
	var sorted_cvars []*Cvar_t
	for v := Cvar_vars; v != nil; v = v.Next {
		sorted_cvars = append(sorted_cvars, v)
	}
	slices.SortFunc(sorted_cvars, func(a, b *Cvar_t) int { return strings.Compare(a.Name, b.Name) })

	flag := func(set bool, c byte) byte {
		if set {
			return c
		}
		return ' '
	}
	for _, v := range sorted_cvars {
		console.Com_Printf("%c%c%c %s\n",
			flag(v.Flags&(CVAR_ARCHIVE|CVAR_USER_ARCHIVE) != 0, '*'),
			flag(v.Flags&CVAR_USERINFO != 0, 'u'),
			flag(v.Flags&CVAR_SERVERINFO != 0, 's'),
			v.Name)
	}
	console.Com_Printf("-------------\n%d variables\n", len(sorted_cvars))
}

func Cvar_Create(name, str string, cvarflags int) *Cvar_t {
	if v := Cvar_FindVar(name); v != nil {
		return v
	}

	// Cvar doesn't exist, so we create it
	v := &Cvar_t{}
	v.Next = Cvar_vars
	Cvar_vars = v

	key := qtext.Com_HashKey(name)
	v.hash_next = cvar_hash[key]
	cvar_hash[key] = v

	v.Name = name
	v.String = str
	v.Defaultvalue = str
	v.Flags = cvarflags
	v.Value = qtext.Q_atof(v.String)

	return v
}

// returns true if the cvar was found (and deleted)
func Cvar_Delete(name string) bool {
	key := qtext.Com_HashKey(name)

	var prev *Cvar_t
	var v *Cvar_t
	for v = cvar_hash[key]; v != nil; v = v.hash_next {
		if qtext.Q_strcasecmp(v.Name, name) == 0 {
			// unlink from hash
			if prev != nil {
				prev.hash_next = v.hash_next
			} else {
				cvar_hash[key] = v.hash_next
			}
			break
		}
		prev = v
	}

	if v == nil {
		return false
	}

	prev = nil
	for v = Cvar_vars; v != nil; v = v.Next {
		if qtext.Q_strcasecmp(v.Name, name) == 0 {
			// unlink from cvar list
			if prev != nil {
				prev.Next = v.Next
			} else {
				Cvar_vars = v.Next
			}
			return true
		}
		prev = v
	}

	sys.Sys_Error("Cvar list broken")
	return false
}

var cvar_seta = false

func Cvar_Set_f() {
	if qtext.Cmd_Argc() != 3 {
		console.Com_Printf("Usage: %s <cvar> <value>\n", qtext.Cmd_Argv(0))
		return
	}

	var_name := qtext.Cmd_Argv(1)
	v := Cvar_FindVar(var_name)

	if v != nil {
		Cvar_Set(v, qtext.Cmd_Argv(2))
	} else {
		if Cvar_cmdExists != nil && Cvar_cmdExists(var_name) {
			console.Com_Printf("\"%s\" is a command\n", var_name)
			return
		}
		v = Cvar_Create(var_name, qtext.Cmd_Argv(2), CVAR_USER_CREATED|CVAR_CHANGED)
	}

	if cvar_seta {
		v.Flags |= CVAR_USER_ARCHIVE
	}
}

func Cvar_Seta_f() {
	cvar_seta = true
	Cvar_Set_f()
	cvar_seta = false
}

func Cvar_Inc_f() {
	c := qtext.Cmd_Argc()
	if c != 2 && c != 3 {
		console.Com_Printf("inc <cvar> [value]\n")
		return
	}

	v := Cvar_FindVar(qtext.Cmd_Argv(1))
	if v == nil {
		console.Com_Printf("Unknown variable \"%s\"\n", qtext.Cmd_Argv(1))
		return
	}

	var delta float32 = 1
	if c == 3 {
		delta = float32(qtext.Atof(qtext.Cmd_Argv(2)))
	}
	Cvar_SetValue(v, v.Value+delta)
}

func Cvar_Init() {
	Cvar_SetCurrentGroup(CVAR_GROUP_CONSOLE)
	Cvar_Register(&cvar_viewdefault)
	Cvar_ResetCurrentGroup()
}

func Cvar_Shutdown() {
	Cvar_groups = nil
}

func Cvar_CvarCompare(v1, v2 *Cvar_t) int {
	return strings.Compare(v1.Name, v2.Name)
}
