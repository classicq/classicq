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

package cvar

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// Flag marks what a variable is for.
type Flag uint

const (
	Archive     Flag = 1 << iota // written to the config
	UserInfo                     // mirrored to the userinfo
	ServerInfo                   // mirrored to the serverinfo
	ROM                          // read only
	InitOnly                     // set only from the command line
	UserCreated                  // created by a set command
	UserArchive                  // created by a seta command
	Changed
)

// Var is a console variable. A declaration gives Name, Default, Flags and
// the callbacks; Register takes it from there.
type Var struct {
	Name    string
	Default string
	Flags   Flag
	// OnChange sees a change first; returning true keeps the old value.
	OnChange func(v *Var, value string) bool
	// PostChange runs after the value changed.
	PostChange func(v *Var)

	str         string
	val         float32
	live        bool // set once registered or written: before that String is Default
	Group       *Group
	NextInGroup *Var
	hashNext    *Var
	Next        *Var
}

// String is the current value; before the variable is registered or set
// it is the declared default, as the C static was.
func (v *Var) String() string {
	if !v.live {
		return v.Default
	}
	return v.str
}

// Float is the current value as a number, parsed like atof.
func (v *Var) Float() float32 { return v.val }

// Int is Float truncated.
func (v *Var) Int() int { return int(v.val) }

// Bool is true for any value but zero.
func (v *Var) Bool() bool { return v.val != 0 }

// SetStringRaw stores the string without callbacks, userinfo or the
// number: for a value put back right after.
func (v *Var) SetStringRaw(s string) { v.str, v.live = s, true }

// SetFloatRaw stores the number alone, the way a callback overrides a
// change or a temporary switch is made.
func (v *Var) SetFloatRaw(f float32) { v.val = f }

type Group struct {
	Name  string
	count int
	Head  *Var
	Next  *Group
}

// cvar_groups.h
const (
	GroupNone              = "#No Group#"
	GroupServerPermissions = "Serverside Permissions"
	GroupServerPhysics     = "Serverside Physics"
	GroupServerInfo        = "Serverinfo Keys"
	GroupServerMain        = "Server Settings"
	GroupItemNeed          = "Item Need Amounts"
	GroupItemNames         = "Item Names"
	GroupSpectator         = "Spectator Tracking"
	GroupScreenshots       = "Screenshot Settings"
	GroupDemo              = "Demo Handling"
	GroupMatchTools        = "Match Tools"
	GroupView              = "View Settings"
	GroupBlend             = "Screen & Powerup Blends"
	GroupScreen            = "Screen Settings"
	GroupCrosshair         = "Crosshair Settings"
	GroupSbar              = "Status Bar and Scoreboard"
	GroupNetwork           = "Network Settings"
	GroupInputMisc         = "Input - Misc"
	GroupInputJoy          = "Input - Joystick"
	GroupInputMouse        = "Input - Mouse"
	GroupInputKeyboard     = "Input - Keyboard"
	GroupMP3               = "MP3 Settings"
	GroupSound             = "Sound Settings"
	GroupVideo             = "Video Settings"
	GroupSystem            = "System Settings"
	GroupOpenGL            = "OpenGL Rendering"
	GroupTextures          = "Texture Settings"
	GroupViewModel         = "Weapon View Model Settings"
	GroupTurb              = "Water and Sky Settings"
	GroupLighting          = "Lighting"
	GroupParticles         = "Particle Effects"
	GroupEyeCandy          = "FPS and EyeCandy Settings"
	GroupChat              = "Chat Settings"
	GroupConsole           = "Console Settings"
	GroupSkin              = "Skin Settings"
	GroupCommunication     = "Teamplay Communications"
	GroupUserInfo          = "Player Settings"
	GroupConfig            = "Config Management"
)

var groupNames = []string{
	GroupNone,
	GroupServerPermissions,
	GroupServerPhysics,
	GroupServerInfo,
	GroupServerMain,
	GroupItemNeed,
	GroupItemNames,
	GroupSpectator,
	GroupScreenshots,
	GroupDemo,
	GroupMatchTools,
	GroupView,
	GroupBlend,
	GroupScreen,
	GroupCrosshair,
	GroupSbar,
	GroupNetwork,
	GroupInputMisc,
	GroupInputJoy,
	GroupInputMouse,
	GroupInputKeyboard,
	GroupMP3,
	GroupSound,
	GroupVideo,
	GroupSystem,
	GroupOpenGL,
	GroupTextures,
	GroupViewModel,
	GroupTurb,
	GroupLighting,
	GroupParticles,
	GroupEyeCandy,
	GroupChat,
	GroupConsole,
	GroupSkin,
	GroupCommunication,
	GroupUserInfo,
	GroupConfig,
}

// cvar.c -- dynamic variable tracking

// registration state, set by the host
var (
	Sealed          bool
	HostInitialized bool // true if into command execution
)

// set at init by the packages above: the command registry, the client's
// userinfo and the ruleset check
var (
	CmdExists  func(name string) bool
	OnUserinfo func(key, value string)
	Validate   func(v *Var, value string, floatvalue float32) bool
)

// read by the layers below the client
var (
	Developer = Var{Name: "developer", str: "0"}
	WarnCmd   = Var{Name: "cl_warncmd", str: "0"}
)

var hash [32]*Var
var Vars *Var

var viewDefault = Var{Name: "cvar_viewdefault", str: "1"}

func Find(var_name string) *Var {
	key := qtext.Hash(var_name)
	for v := hash[key]; v != nil; v = v.hashNext {
		if qtext.CompareFold(var_name, v.Name) == 0 {
			return v
		}
	}
	return nil
}

// Reset puts the default back.
func (v *Var) Reset() {
	if v.str != v.Default {
		v.Set(v.Default)
	}
	v.Flags &^= Changed
}

func ResetCommand() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <variable>\n", qtext.Argv(0))
		return
	}
	s := qtext.Argv(1)
	if v := Find(s); v != nil {
		v.Reset()
	} else {
		console.Printf("%s : No variable with name %s\n", qtext.Argv(0), s)
	}
}

// "%f" with trailing zeros and a bare dot stripped, as cvar.c does by hand.
func floatString(value float32) string {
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

// SetDefault changes the default and, unless the user changed the
// variable, the value.
func (v *Var) SetDefault(value float32) {
	val := floatString(value)
	v.Default = val
	if v.Flags&Changed == 0 {
		v.Set(val)
		v.Flags &^= Changed
	}
}

func FloatOf(var_name string) float32 {
	v := Find(var_name)
	if v == nil {
		return 0
	}
	return qtext.ParseFloat(v.str)
}

func StringOf(var_name string) string {
	v := Find(var_name)
	if v == nil {
		return ""
	}
	return v.str
}

// Returns "" where C returns NULL.
func Complete(partial string) string {
	n := len(partial)
	if n == 0 {
		return ""
	}

	// check exact match
	for cvar := Vars; cvar != nil; cvar = cvar.Next {
		if qtext.CompareFold(partial, cvar.Name) == 0 {
			return cvar.Name
		}
	}

	// check partial match
	for cvar := Vars; cvar != nil; cvar = cvar.Next {
		if qtext.CompareFoldN(partial, cvar.Name, uint(n)) == 0 {
			return cvar.Name
		}
	}

	return ""
}

func CompleteCount(partial string) int {
	n := len(partial)
	if n == 0 {
		return 0
	}
	c := 0
	for cvar := Vars; cvar != nil; cvar = cvar.Next {
		if qtext.CompareFoldN(partial, cvar.Name, uint(n)) == 0 {
			c++
		}
	}
	return c
}

var changing = false

// Set changes the value: callbacks, ruleset and userinfo included.
func (v *Var) Set(value string) {
	if v == nil {
		return
	}

	if v.Flags&ROM != 0 {
		console.Printf("\"%s\" is write protected\n", v.Name)
		return
	}

	if v.Flags&InitOnly != 0 && HostInitialized {
		if WarnCmd.val != 0 || Developer.val != 0 {
			console.Printf("\"%s\" can only be changed with \"+set %s %s\" on the command line.\n", v.Name, v.Name, value)
		}
		return
	}

	floatvalue := qtext.ParseFloat(value)

	if Validate != nil && !Validate(v, value, floatvalue) {
		console.Printf("Ruleset disallows setting \"%s\" variable to \"%s\".\n", v.Name, value)
		return
	}

	v.Flags |= Changed

	if v.OnChange != nil && !changing {
		changing = true
		if v.OnChange(v, value) {
			changing = false
			return
		}
		changing = false
	}

	v.str = value
	v.val = floatvalue
	v.live = true

	if v.Flags&UserInfo != 0 {
		if OnUserinfo != nil {
			OnUserinfo(v.Name, v.str)
		}
	}

	if v.PostChange != nil {
		v.PostChange(v)
	}
}

// ForceSet is Set past the read-only flag.
func (v *Var) ForceSet(value string) {
	if v == nil {
		return
	}
	saved_flags := v.Flags
	v.Flags &^= ROM
	v.Set(value)
	v.Flags = saved_flags
}

// SetFloat is Set with the number printed like cvar.c does.
func (v *Var) SetFloat(value float32) {
	v.Set(floatString(value))
}

var currentGroup *Group
var Groups *Group

var groupsReady = false

func addGroup(name string) *Group {
	if !groupsReady {
		groupsReady = true
		for _, s := range groupNames {
			addGroup(s)
		}
	}

	for g := Groups; g != nil; g = g.Next {
		if qtext.CompareFold(g.Name, name) == 0 {
			return g
		}
	}

	newgroup := &Group{Name: qtext.Truncate(name, 65)}
	newgroup.Next = Groups
	Groups = newgroup
	return newgroup
}

func SetGroup(name string) {
	for g := Groups; g != nil; g = g.Next {
		if g.Name == name {
			currentGroup = g
			return
		}
	}
	currentGroup = addGroup(name)
}

func ResetGroup() {
	currentGroup = nil
}

func addToGroup(v *Var) {
	v.Group = currentGroup
	if v.Group != nil {
		v.NextInGroup = v.Group.Head
		v.Group.Head = v
		v.Group.count++
	} else {
		v.NextInGroup = nil
	}
}

// Adds a freestanding variable to the variable list.
// If the variable already exists, the value will not be set.
// The flags will be or'ed in if the variable exists.
func Register(v *Var) {
	if Sealed {
		fmt.Printf("Cvar \"%s\" registered too late\n", v.Name)
	}

	// first check to see if it has already been defined
	old := Find(v.Name)
	if old != nil && old.Flags&UserCreated == 0 {
		console.Printf("Can't register variable %s, already defined\n", v.Name)
		return
	}

	// check for overlap with a command
	if CmdExists != nil && CmdExists(v.Name) {
		console.Printf("Cvar_Register: %s is a command\n", v.Name)
		return
	}

	v.str = v.Default
	v.live = true
	if old != nil {
		v.Flags |= old.Flags &^ UserCreated
		s := qtext.Truncate(old.str, 512)
		Delete(old.Name)
		if v.Flags&ROM == 0 {
			v.str = s
		}
	}

	v.val = qtext.ParseFloat(v.str)

	// link the variable in
	key := qtext.Hash(v.Name)
	v.hashNext = hash[key]
	hash[key] = v
	v.Next = Vars
	Vars = v

	addToGroup(v)

	if v.Flags&UserInfo != 0 {
		if OnUserinfo != nil {
			OnUserinfo(v.Name, v.str)
		}
	}
}

func Command() bool {
	// check variables
	v := Find(qtext.Argv(0))
	if v == nil {
		return false
	}

	if qtext.Argc() == 1 {
		if viewDefault.val != 0 {
			console.Printf("%s : default value is \"%s\"\n", v.Name, v.Default)
			console.Printf("%*s current value is \"%s\"\n", len(v.Name)+2, "", v.str)
		} else {
			console.Printf("\"%s\" is \"%s\"\n", v.Name, v.str)
		}
	} else {
		v.Set(qtext.ArgsFrom(1))
	}

	return true
}

// Writes lines containing "set variable value" for all variables with the
// archive flag set to true.
func WriteArchive(f io.Writer) {
	// write builtin cvars in a QW compatible way
	for v := Vars; v != nil; v = v.Next {
		if v.Flags&Archive != 0 {
			fmt.Fprintf(f, "%s \"%s\"\n", v.Name, v.str)
		}
	}

	// write everything else
	for v := Vars; v != nil; v = v.Next {
		if v.Flags&UserArchive != 0 {
			fmt.Fprintf(f, "seta %s \"%s\"\n", v.Name, v.str)
		}
	}
}

func ToggleCommand() {
	if qtext.Argc() != 2 {
		console.Printf("toggle <cvar> : toggle a cvar on/off\n")
		return
	}

	v := Find(qtext.Argv(1))
	if v == nil {
		console.Printf("Unknown variable \"%s\"\n", qtext.Argv(1))
		return
	}

	if v.val != 0 {
		v.Set("0")
	} else {
		v.Set("1")
	}
}

func ListCommand() {
	var sorted_cvars []*Var
	for v := Vars; v != nil; v = v.Next {
		sorted_cvars = append(sorted_cvars, v)
	}
	slices.SortFunc(sorted_cvars, func(a, b *Var) int { return strings.Compare(a.Name, b.Name) })

	flag := func(set bool, c byte) byte {
		if set {
			return c
		}
		return ' '
	}
	for _, v := range sorted_cvars {
		console.Printf("%c%c%c %s\n",
			flag(v.Flags&(Archive|UserArchive) != 0, '*'),
			flag(v.Flags&UserInfo != 0, 'u'),
			flag(v.Flags&ServerInfo != 0, 's'),
			v.Name)
	}
	console.Printf("-------------\n%d variables\n", len(sorted_cvars))
}

func Create(name, str string, flags Flag) *Var {
	if v := Find(name); v != nil {
		return v
	}

	// Cvar doesn't exist, so we create it
	v := &Var{}
	v.Next = Vars
	Vars = v

	key := qtext.Hash(name)
	v.hashNext = hash[key]
	hash[key] = v

	v.Name = name
	v.str = str
	v.Default = str
	v.live = true
	v.Flags = flags
	v.val = qtext.ParseFloat(v.str)

	return v
}

// returns true if the cvar was found (and deleted)
func Delete(name string) bool {
	key := qtext.Hash(name)

	var prev *Var
	var v *Var
	for v = hash[key]; v != nil; v = v.hashNext {
		if qtext.CompareFold(v.Name, name) == 0 {
			// unlink from hash
			if prev != nil {
				prev.hashNext = v.hashNext
			} else {
				hash[key] = v.hashNext
			}
			break
		}
		prev = v
	}

	if v == nil {
		return false
	}

	prev = nil
	for v = Vars; v != nil; v = v.Next {
		if qtext.CompareFold(v.Name, name) == 0 {
			// unlink from cvar list
			if prev != nil {
				prev.Next = v.Next
			} else {
				Vars = v.Next
			}
			return true
		}
		prev = v
	}

	sys.Fatalf("Cvar list broken")
	return false
}

var seta = false

func SetCommand() {
	if qtext.Argc() != 3 {
		console.Printf("Usage: %s <cvar> <value>\n", qtext.Argv(0))
		return
	}

	var_name := qtext.Argv(1)
	v := Find(var_name)

	if v != nil {
		v.Set(qtext.Argv(2))
	} else {
		if CmdExists != nil && CmdExists(var_name) {
			console.Printf("\"%s\" is a command\n", var_name)
			return
		}
		v = Create(var_name, qtext.Argv(2), UserCreated|Changed)
	}

	if seta {
		v.Flags |= UserArchive
	}
}

func SetaCommand() {
	seta = true
	SetCommand()
	seta = false
}

func IncCommand() {
	c := qtext.Argc()
	if c != 2 && c != 3 {
		console.Printf("inc <cvar> [value]\n")
		return
	}

	v := Find(qtext.Argv(1))
	if v == nil {
		console.Printf("Unknown variable \"%s\"\n", qtext.Argv(1))
		return
	}

	var delta float32 = 1
	if c == 3 {
		delta = float32(qtext.Atof(qtext.Argv(2)))
	}
	v.SetFloat(v.val + delta)
}

func Init() {
	SetGroup(GroupConsole)
	Register(&viewDefault)
	ResetGroup()
}

func Shutdown() {
	Groups = nil
}

func CompareNames(v1, v2 *Var) int {
	return strings.Compare(v1.Name, v2.Name)
}
