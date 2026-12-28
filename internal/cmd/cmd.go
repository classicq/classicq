// Copyright (C) 1996-1997 Id Software, Inc.
// Copyright (C) 2005-2010 Mark Olsen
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

package cmd

import (
	"fmt"
	"io"
	"iter"
	"slices"
	"strings"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

const maxBuf = 1 << 18

// Buffer is a queue of command text waiting to run.
type Buffer struct {
	buf     [maxBuf]byte
	start   int
	end     int
	wait    bool
	runaway int
}

// Handler is the function behind a command. It reads its arguments from
// the qtext tokenizer.
type Handler = func()

// Command is a registered console command.
type Command struct {
	hashNext *Command
	next     *Command
	Name     string
	fn       Handler
}

const maxAliasName = 32

// AliasFlag tells where an alias came from and whether it is saved.
type AliasFlag uint

const (
	AliasArchive AliasFlag = 1 << iota // written to the config
	AliasServer                        // stuffed by the server
	AliasTemp                          // a tempalias
)

// Alias is a named piece of command text.
type Alias struct {
	hashNext *Alias
	next     *Alias
	Name     string
	Value    string
	Flags    AliasFlag
}

// Hooks set at init by the client: the frame time behind the wait command,
// the filter for commands stuffed by the server and the forwarding of
// commands without a function.
var (
	FrameTime     func() float64
	ServerCommand func() bool
	Forward       func()
)

var functionsEnabled bool

// The command buffers. Where a line comes from decides what it may run.
var (
	MainBuffer    *Buffer // the console, configs and binds
	ServerBuffer  *Buffer // text stuffed by the server
	SafeBuffer    *Buffer // message triggers
	commsBuffer   *Buffer // lines that used a teamplay macro
	savedBuffer   *Buffer // startup text held back until EnableFunctions
	CurrentBuffer *Buffer // the buffer of the line being run
)

// Causes execution of the remainder of the command buffer to be delayed until
// next frame. This allows commands like:
// bind g "impulse 5 ; +attack ; wait ; -attack ; impulse 2"
func waitCommand() {
	if CurrentBuffer != nil {
		CurrentBuffer.wait = true
	}
}

/*
=============================================================================
						COMMAND BUFFER
=============================================================================
*/

// AddText queues text at the end of the main buffer.
func AddText(text string) {
	MainBuffer.AddText(text)
}

// InsertText queues text at the front of the main buffer.
func InsertText(text string) {
	MainBuffer.InsertText(text)
}

// Execute runs every buffer but the server's, which the client runs
// itself.
func Execute() {
	// drain startup commands stranded by a wait during the one-shot replay
	if functionsEnabled {
		savedBuffer.Execute()
	}
	MainBuffer.Execute()
	SafeBuffer.Execute()
	commsBuffer.Execute()
}

func newBuffer() *Buffer {
	return &Buffer{start: maxBuf >> 1, end: maxBuf >> 1}
}

// InitBuffers allocates the buffers.
func InitBuffers() {
	MainBuffer = newBuffer()
	ServerBuffer = newBuffer()
	SafeBuffer = newBuffer()
	commsBuffer = newBuffer()
	savedBuffer = newBuffer()
}

// ShutdownBuffers frees the buffers.
func ShutdownBuffers() {
	MainBuffer = nil
	ServerBuffer = nil
	SafeBuffer = nil
	commsBuffer = nil
	savedBuffer = nil
}

// Pending is the text queued and not run yet.
func (b *Buffer) Pending() string {
	return string(b.buf[b.start:b.end])
}

// Clear drops the queued text.
func (b *Buffer) Clear() {
	b.start, b.end = maxBuf>>1, maxBuf>>1
}

// AddText queues text at the end of the buffer.
func (b *Buffer) AddText(text string) {
	n := len(text)

	if b.end+n <= maxBuf {
		copy(b.buf[b.end:], text)
		b.end += n
		return
	}

	newSize := b.end - b.start + n
	if newSize > maxBuf {
		console.Printf("Command buffer overflow\n")
		return
	}

	// Calculate optimal position of text in buffer
	newStart := (maxBuf - newSize) >> 1

	copy(b.buf[newStart:], b.buf[b.start:b.end])
	copy(b.buf[newStart+b.end-b.start:], text)
	b.start = newStart
	b.end = b.start + newSize
}

// InsertText queues text at the front of the buffer, to run next.
func (b *Buffer) InsertText(text string) {
	n := len(text)

	if n <= b.start {
		copy(b.buf[b.start-n:], text)
		b.start -= n
		return
	}

	newSize := b.end - b.start + n
	if newSize > maxBuf {
		console.Printf("Command buffer overflow\n")
		return
	}

	// Calculate optimal position of text in buffer
	newStart := (maxBuf - newSize) >> 1

	copy(b.buf[newStart+n:], b.buf[b.start:b.end])
	copy(b.buf[newStart:], text)
	b.start = newStart
	b.end = b.start + newSize
}

const maxRunaway = 1000

// Execute runs the buffered commands until the buffer is empty or a wait
// stops it for this frame.
func (b *Buffer) Execute() {
	for b.end > b.start {
		// find a \n or ; line break
		text := b.buf[b.start:b.end]
		curSize := len(text)

		comment, quotes := false, false
		i := 0
		for ; i < curSize; i++ {
			if text[i] == '\n' {
				break
			}
			if text[i] == '"' {
				quotes = !quotes
				continue
			}
			if comment || quotes {
				continue
			}
			if text[i] == '/' && i+1 < curSize && text[i+1] == '/' {
				comment = true
			} else if text[i] == ';' {
				break
			}
		}

		// don't execute lines without ending \n; this fixes problems with
		// partially stuffed aliases not being executed properly
		if b == ServerBuffer && i == curSize {
			break
		}

		// Copy text to line, skipping carriage return chars
		j := min(i, 1400-1)
		line := make([]byte, 0, j)
		for k := range j {
			if text[k] != '\r' {
				line = append(line, text[k])
			}
		}

		// delete the text from the command buffer and move remaining commands down
		// This is necessary because commands (exec, alias) can insert data at the
		// beginning of the text buffer
		if i == curSize {
			b.start = maxBuf >> 1
			b.end = maxBuf >> 1
		} else {
			i++
			b.start += i
		}

		curSize = b.end - b.start
		executeIn(b, string(line)) // execute the command line

		if b.end-b.start > curSize {
			b.runaway++
		}

		if b.runaway > maxRunaway {
			console.Printf("\x02" + "A recursive alias has caused an infinite loop.")
			console.Printf("\x02" + " Clearing execution buffer to prevent lockup.\n")
			b.start = maxBuf >> 1
			b.end = maxBuf >> 1
			b.runaway = 0
		}

		if b.wait {
			// skip out while text still remains in buffer, leaving it for next frame
			b.wait = false
			frameTime := 0.0
			if FrameTime != nil {
				frameTime = FrameTime()
			}
			b.runaway += qmath.Rint(0.5 * frameTime * maxRunaway)
			return
		}
	}

	b.runaway = 0
}

/*
==============================================================================
						SCRIPT COMMANDS
==============================================================================
*/

// StuffCommandLine queues the +commands of the program arguments. A
// command runs from its + to the next + or -.
func StuffCommandLine() {
	// build the combined string to parse from
	if len(sys.Args()) <= 1 {
		return
	}
	text := strings.Join(sys.Args()[1:len(sys.Args())], " ")

	// pull out the commands
	i := 0
	for qtext.At(text, i) != 0 {
		if text[i] == '+' {
			var token []byte
			for i++; qtext.At(text, i) != 0 && (text[i] != ' ' || (qtext.At(text, i+1) != '-' && qtext.At(text, i+1) != '+')); i++ {
				token = append(token, text[i])
			}
			token = append(token, '\n')
			AddText(string(token))
		} else if text[i] == '-' {
			for i++; qtext.At(text, i) != 0 && text[i] != ' '; i++ {
			}
		} else {
			i++
		}
	}
}

func execCommand() {
	if qtext.Argc() != 2 {
		console.Printf("exec <filename> : execute a script file\n")
		return
	}

	name := qtext.Truncate(qtext.Argv(1), qtext.MaxOSPath-4)
	f, err := fs.Load(name)
	if err != nil {
		p := qtext.FileName(name)
		if !strings.Contains(p, ".") {
			// no extension, so try the default (.cfg)
			name += ".cfg"
			f, err = fs.Load(name)
		}
		if err != nil {
			console.Printf("couldn't exec %s\n", qtext.Argv(1))
			return
		}
	}
	if cvar.WarnCmd.Float() != 0 || cvar.Developer.Float() != 0 {
		console.Printf("execing %s\n", name)
	}

	if CurrentBuffer == ServerBuffer {
		AddText(qtext.CString(f))
		AddText("\n")
	} else {
		InsertText("\n")
		InsertText(qtext.CString(f))
	}
}

// Just prints the rest of the line to the console
func echoCommand() {
	for i := 1; i < qtext.Argc(); i++ {
		console.Printf("%s ", qtext.Argv(i))
	}
	console.Printf("\n")
}

/*
=============================================================================
								ALIASES
=============================================================================
*/

var aliasHash [32]*Alias

var aliases *Alias

// Aliases iterates over the aliases, newest first. Deleting the alias in
// hand does not stop the walk.
func Aliases() iter.Seq[*Alias] {
	return func(yield func(*Alias) bool) {
		for a := aliases; a != nil; a = a.next {
			if !yield(a) {
				return
			}
		}
	}
}

// FindAlias returns the alias with that name, nil when there is none.
func FindAlias(name string) *Alias {
	key := qtext.Hash(name)
	for alias := aliasHash[key]; alias != nil; alias = alias.hashNext {
		if qtext.CompareFold(name, alias.Name) == 0 {
			return alias
		}
	}
	return nil
}

// AliasValue returns the text of the named alias and whether it exists.
func AliasValue(name string) (string, bool) {
	key := qtext.Hash(name)
	for alias := aliasHash[key]; alias != nil; alias = alias.hashNext {
		if qtext.CompareFold(name, alias.Name) == 0 {
			return alias.Value, true
		}
	}
	return "", false
}

func viewAliasCommand() {
	if qtext.Argc() < 2 {
		console.Printf("viewalias <aliasname> : view body of alias\n")
		return
	}

	alias := FindAlias(qtext.Argv(1))
	if alias != nil {
		console.Printf("%s : \"%s\"\n", qtext.Argv(1), alias.Value)
	} else {
		console.Printf("No such alias: %s\n", qtext.Argv(1))
	}
}

// CompareAliases orders aliases for listing: +names first, then -names,
// then the rest.
func CompareAliases(a, b *Alias) int {
	if qtext.At(a.Name, 0) == '+' {
		if qtext.At(b.Name, 0) == '+' {
			return qtext.CompareFold(a.Name[1:], b.Name[1:])
		}
		return -1
	} else if qtext.At(a.Name, 0) == '-' {
		if qtext.At(b.Name, 0) == '+' {
			return 1
		} else if qtext.At(b.Name, 0) == '-' {
			return qtext.CompareFold(a.Name[1:], b.Name[1:])
		}
		return -1
	} else if qtext.At(b.Name, 0) == '+' || qtext.At(b.Name, 0) == '-' {
		return 1
	}
	return qtext.CompareFold(a.Name, b.Name)
}

const maxSortedAliases = 512

func aliasListCommand() {
	var sorted []*Alias
	for a := aliases; a != nil && len(sorted) < maxSortedAliases; a = a.next {
		sorted = append(sorted, a)
	}
	slices.SortFunc(sorted, CompareAliases)

	for _, a := range sorted {
		console.Printf("\x02%s :", a.Name)
		console.Printf(" %s\n\n", a.Value)
	}
	console.Printf("----------\n%d aliases\n", len(sorted))
}

// Creates a new command that executes a command string (possibly ; separated)
func aliasCommand() {
	c := qtext.Argc()
	if c == 1 {
		console.Printf("%s <name> <command> : create or modify an alias\n", qtext.Argv(0))
		console.Printf("aliaslist : list all aliases\n")
		return
	}

	s := qtext.Argv(1)
	if len(s) >= maxAliasName {
		console.Printf("Alias name is too long\n")
		return
	}

	key := qtext.Hash(s)

	// if the alias already exists, reuse it
	var a *Alias
	for a = aliasHash[key]; a != nil; a = a.hashNext {
		if qtext.CompareFold(a.Name, s) == 0 {
			break
		}
	}

	if a == nil {
		a = &Alias{}
		a.next = aliases
		aliases = a
		a.hashNext = aliasHash[key]
		aliasHash[key] = a
	}
	a.Name = s

	a.Flags = 0
	if qtext.CompareFold(qtext.Argv(0), "aliasa") == 0 {
		a.Flags |= AliasArchive
	}
	if CurrentBuffer == ServerBuffer {
		a.Flags |= AliasServer
	}
	if qtext.CompareFold(qtext.Argv(0), "tempalias") == 0 {
		a.Flags |= AliasTemp
	}

	// copy the rest of the command line
	a.Value = qtext.ArgsFrom(2)
}

// DeleteAlias removes the named alias and reports whether it was there.
func DeleteAlias(name string) bool {
	key := qtext.Hash(name)

	var prev *Alias
	var a *Alias
	for a = aliasHash[key]; a != nil; a = a.hashNext {
		if qtext.CompareFold(a.Name, name) == 0 {
			// unlink from hash
			if prev != nil {
				prev.hashNext = a.hashNext
			} else {
				aliasHash[key] = a.hashNext
			}
			break
		}
		prev = a
	}

	if a == nil {
		return false // not found
	}

	prev = nil
	for a = aliases; a != nil; a = a.next {
		if qtext.CompareFold(a.Name, name) == 0 {
			// unlink from alias list
			if prev != nil {
				prev.next = a.next
			} else {
				aliases = a.next
			}
			return true
		}
		prev = a
	}

	sys.Fatalf("cmd: alias list broken")
	return false
}

func unaliasCommand() {
	if qtext.Argc() != 2 {
		console.Printf("unalias <alias>: erase an existing alias\n")
		return
	}

	s := qtext.Argv(1)
	if len(s) >= maxAliasName {
		console.Printf("Alias name is too long\n")
		return
	}

	DeleteAlias(s)
}

// UnaliasAll removes every alias.
func UnaliasAll() {
	aliases = nil

	// clear hash
	for i := range aliasHash {
		aliasHash[i] = nil
	}
}

// DeleteServerAliases removes the aliases the server stuffed.
func DeleteServerAliases() {
	for a := aliases; a != nil; a = a.next {
		if a.Flags&AliasServer != 0 {
			DeleteAlias(a.Name)
		}
	}
}

// WriteAliases writes the archived aliases as config lines.
func WriteAliases(f io.Writer) {
	for a := aliases; a != nil; a = a.next {
		if a.Flags&AliasArchive != 0 {
			fmt.Fprintf(f, "aliasa %s \"%s\"\n", a.Name, a.Value)
		}
	}
}

/*
=============================================================================
					LEGACY COMMANDS
=============================================================================
*/

type legacy struct {
	oldName, newName string
	next             *legacy
}

var legacies *legacy

// AddLegacy makes oldName run as newName, for commands and variables
// that were renamed.
func AddLegacy(oldName, newName string) {
	cmd := &legacy{oldName: oldName, newName: newName}
	cmd.next = legacies
	legacies = cmd
}

// IsLegacy reports whether name was added with AddLegacy.
func IsLegacy(name string) bool {
	for cmd := legacies; cmd != nil; cmd = cmd.next {
		if qtext.CompareFold(cmd.oldName, name) == 0 {
			return true
		}
	}
	return false
}

var legacyRecursive = false

func runLegacy() bool {
	var cmd *legacy
	for cmd = legacies; cmd != nil; cmd = cmd.next {
		if qtext.CompareFold(cmd.oldName, qtext.Argv(0)) == 0 {
			break
		}
	}
	if cmd == nil {
		return false
	}

	if cmd.newName == "" {
		return true // just ignore this command
	}

	// build new command string
	text := qtext.Truncate(cmd.newName+" "+qtext.Args(), 1024)

	if legacyRecursive {
		sys.Fatalf("cmd: legacy command run recursively")
	}
	legacyRecursive = true
	ExecuteString(text)
	legacyRecursive = false
	return true
}

/*
=============================================================================
					COMMAND EXECUTION
=============================================================================
*/

var hash [32]*Command

var commands *Command

// Commands iterates over the commands, newest first.
func Commands() iter.Seq[*Command] {
	return func(yield func(*Command) bool) {
		for c := commands; c != nil; c = c.next {
			if !yield(c) {
				return
			}
		}
	}
}

// AddCommand registers a command. One with a nil handler is forwarded
// to the server.
func AddCommand(name string, handler Handler) {
	if cvar.Sealed {
		fmt.Printf("Command \"%s\" registered too late\n", name)
	}

	// fail if the command is a variable name
	if cvar.Find(name) != nil {
		console.Printf("Can't add command %s, already defined as a variable\n", name)
		return
	}

	key := qtext.Hash(name)

	// fail if the command already exists
	for cmd := hash[key]; cmd != nil; cmd = cmd.hashNext {
		if qtext.CompareFold(name, cmd.Name) == 0 {
			console.Printf("Can't add command %s, already defined\n", name)
			return
		}
	}

	cmd := &Command{Name: name, fn: handler}
	cmd.next = commands
	commands = cmd
	cmd.hashNext = hash[key]
	hash[key] = cmd
}

func init() {
	cvar.CmdExists = exists
}

func exists(name string) bool {
	key := qtext.Hash(name)
	for cmd := hash[key]; cmd != nil; cmd = cmd.hashNext {
		if qtext.CompareFold(name, cmd.Name) == 0 {
			return true
		}
	}
	return false
}

// Find returns the command with that name, nil when there is none.
func Find(name string) *Command {
	key := qtext.Hash(name)
	for cmd := hash[key]; cmd != nil; cmd = cmd.hashNext {
		if qtext.CompareFold(name, cmd.Name) == 0 {
			return cmd
		}
	}
	return nil
}

// Complete returns the command or alias name partial completes to: an
// exact match first, then the first name starting with it, "" for none.
func Complete(partial string) string {
	n := len(partial)
	if n == 0 {
		return ""
	}

	// check for exact match
	for cmd := commands; cmd != nil; cmd = cmd.next {
		if qtext.CompareFold(partial, cmd.Name) == 0 {
			return cmd.Name
		}
	}
	for alias := aliases; alias != nil; alias = alias.next {
		if qtext.CompareFold(partial, alias.Name) == 0 {
			return alias.Name
		}
	}

	// check for partial match
	for cmd := commands; cmd != nil; cmd = cmd.next {
		if qtext.CompareFoldN(partial, cmd.Name, uint(n)) == 0 {
			return cmd.Name
		}
	}
	for alias := aliases; alias != nil; alias = alias.next {
		if qtext.CompareFoldN(partial, alias.Name, uint(n)) == 0 {
			return alias.Name
		}
	}

	return ""
}

// CompleteCount returns how many command names start with partial.
func CompleteCount(partial string) int {
	n := len(partial)
	if n == 0 {
		return 0
	}
	c := 0
	for cmd := commands; cmd != nil; cmd = cmd.next {
		if qtext.CompareFoldN(partial, cmd.Name, uint(n)) == 0 {
			c++
		}
	}
	return c
}

// AliasCompleteCount returns how many alias names start with partial.
func AliasCompleteCount(partial string) int {
	n := len(partial)
	if n == 0 {
		return 0
	}
	c := 0
	for alias := aliases; alias != nil; alias = alias.next {
		if qtext.CompareFoldN(partial, alias.Name, uint(n)) == 0 {
			c++
		}
	}
	return c
}

func cmdListCommand() {
	var sorted []*Command
	for cmd := commands; cmd != nil; cmd = cmd.next {
		sorted = append(sorted, cmd)
	}
	slices.SortFunc(sorted, func(a, b *Command) int { return strings.Compare(a.Name, b.Name) })

	for _, cmd := range sorted {
		console.Printf("%s\n", cmd.Name)
	}
	console.Printf("------------\n%d commands\n", len(sorted))
}

const maxMacros = 64

type macro struct {
	name     string
	function func() string
	teamplay bool
}

var macros [maxMacros]macro
var numMacros = 0

func addMacro(name string, f func() string, teamplay bool) {
	if numMacros == maxMacros {
		sys.Fatalf("cmd: too many macros")
	}
	macros[numMacros].name = qtext.Truncate(name, 32)
	macros[numMacros].function = f
	macros[numMacros].teamplay = teamplay
	numMacros++
}

// AddMacro registers a $macro; f gives its text when a line is expanded.
func AddMacro(name string, f func() string) {
	addMacro(name, f, false)
}

// AddTeamplayMacro registers a $macro of the team messages. A line that
// uses one may only run the commands meant for team messages.
func AddTeamplayMacro(name string, f func() string) {
	addMacro(name, f, true)
}

// MacroValue returns the text of the macro s starts with, the length of
// its name and whether there is one.
func MacroValue(s string) (value string, nameLen int, ok bool) {
	for i := 0; i < numMacros; i++ {
		m := &macros[i]
		if qtext.CompareFoldN(s, m.name, uint(len(m.name))) == 0 {
			if CurrentBuffer == MainBuffer && m.teamplay {
				CurrentBuffer = commsBuffer
			}
			return m.function(), len(m.name), true
		}
	}
	return "", 0, false
}

var sortedMacros []*macro

func macroListCommand() {
	if numMacros == 0 {
		console.Printf("No macros!")
		return
	}

	if sortedMacros == nil {
		for i := 0; i < numMacros; i++ {
			sortedMacros = append(sortedMacros, &macros[i])
		}
		slices.SortFunc(sortedMacros, func(a, b *macro) int { return strings.Compare(a.name, b.name) })
	}

	for i := 0; i < numMacros; i++ {
		console.Printf("$%s\n", sortedMacros[i].name)
	}
	console.Printf("---------\n%d macros\n", numMacros)
}

// Expand replaces the $cvar and $macro expressions of a command line with
// their values.
func Expand(data string, maxLen int) string {
	dest := make([]byte, 0, len(data))
	quotes := 0

	i := 0
	for {
		c := qtext.At(data, i)
		if c == 0 {
			break
		}

		if c == '"' {
			quotes++
		}

		if c == '$' && quotes&1 == 0 {
			i++

			// Copy the text after '$' to a temporary buffer and look for the
			// longest cvar match in the process
			buf := make([]byte, 0, 255)
			var bestVar *cvar.Var
			for {
				c = qtext.At(data, i)
				if !(c > 32 && len(buf) < 255-1) {
					break
				}
				if c == '$' {
					break
				}
				i++
				buf = append(buf, c)
				if v := cvar.Find(string(buf)); v != nil {
					bestVar = v
				}
			}

			str, macroLen, have := MacroValue(string(buf))
			nameLen := macroLen
			if bestVar != nil && (!have || len(bestVar.Name) > macroLen) {
				str = bestVar.String()
				have = true
				nameLen = len(bestVar.Name)
			}

			if have {
				// check buffer size
				if len(dest)+len(str)+len(buf)-nameLen >= maxLen-1 {
					break
				}
				dest = append(dest, str...)
				dest = append(dest, buf[nameLen:]...)
			} else {
				// no matching cvar or macro
				dest = append(dest, '$')
				if len(dest)+len(buf) >= maxLen-1 {
					break
				}
				dest = append(dest, buf...)
			}
		} else {
			dest = append(dest, c)
			i++
			if len(dest) >= maxLen-1 {
				break
			}
		}
	}

	return string(dest)
}

var msgTriggerCommands = []string{
	"play", "playvol", "stopsound", "set", "echo", "say", "say_team",
	"alias", "unalias", "msg_trigger", "inc", "bind", "unbind", "record",
	"easyrecord", "stop", "if", "wait", "log", "match_forcestart",
}

var commsCommands = []string{
	"if", "wait", "echo", "say", "say_team",
	"tp_point", "tp_pickup", "tp_took",
}

func inList(list []string, name string) bool {
	for _, s := range list {
		if qtext.CompareFold(name, s) == 0 {
			return true
		}
	}
	return false
}

// A complete command line has been parsed, so try to execute it
func executeIn(context *Buffer, text string) {
	oldContext := CurrentBuffer
	CurrentBuffer = context
	defer func() { CurrentBuffer = oldContext }()

	buf := Expand(text, 2048)
	qtext.Tokenize(buf)

	if qtext.Argc() == 0 {
		return // no tokens
	}

	if CurrentBuffer == ServerBuffer && ServerCommand != nil {
		if ServerCommand() {
			return
		}
	}

	// check functions
	if cmd := Find(qtext.Argv(0)); cmd != nil {
		if functionsEnabled || qtext.Argv(0) == "cfg_load" || qtext.Argv(0) == "exec" || qtext.Argv(0) == "alias" {
			if CurrentBuffer == SafeBuffer {
				if !inList(msgTriggerCommands, qtext.Argv(0)) {
					console.Printf("\"%s\" cannot be used in message triggers\n", qtext.Argv(0))
					return
				}
			} else if CurrentBuffer == commsBuffer {
				if !inList(commsCommands, qtext.Argv(0)) {
					console.Printf("\"%s\" cannot be used in combination with teamplay $macros\n", qtext.Argv(0))
					return
				}
			}

			if cmd.fn != nil {
				cmd.fn()
			} else if Forward != nil {
				Forward()
			}
			return
		}

		savedBuffer.AddText(text)
		savedBuffer.AddText("\n")
		return
	}

	// some bright guy decided to use "skill" as a mod command in Custom TF, sigh
	if !(qtext.Argv(0) == "skill" && qtext.Argc() == 1 && FindAlias("skill") != nil) {
		// check cvars
		if cvar.Find(qtext.Argv(0)) != nil {
			if CurrentBuffer == commsBuffer {
				console.Printf("\"%s\" cannot be used in combination with teamplay $macros\n", qtext.Argv(0))
				return
			}
			if cvar.Command() {
				return
			}
		}
	}

	// check aliases
	if a := FindAlias(qtext.Argv(0)); a != nil {
		if CurrentBuffer == ServerBuffer {
			AddText(a.Value)
			AddText("\n")
		} else {
			insertTarget := CurrentBuffer
			if insertTarget == nil {
				insertTarget = MainBuffer
			}

			insertTarget.InsertText("\n")

			// if the alias value is a command or cvar and
			// the alias is called with parameters, add them
			if qtext.Argc() > 1 && !strings.ContainsAny(a.Value, " \t") &&
				(cvar.Find(a.Value) != nil || (Find(a.Value) != nil && qtext.At(a.Value, 0) != '+' && qtext.At(a.Value, 0) != '-')) {
				insertTarget.InsertText(qtext.Args())
				insertTarget.InsertText(" ")
			}
			insertTarget.InsertText(a.Value)
		}
		return
	}

	if runLegacy() {
		return
	}

	if CurrentBuffer != ServerBuffer {
		if cvar.WarnCmd.Float() != 0 || cvar.Developer.Float() != 0 {
			console.Printf("Unknown command \"%s\"\n", qtext.Argv(0))
		}
	}
}

// ExecuteString runs one command line right away: a command, a variable,
// an alias or a legacy name.
func ExecuteString(text string) {
	executeIn(nil, text)
}

func isNumeric(c string) bool {
	c0, c1 := qtext.At(c, 0), qtext.At(c, 1)
	return (c0 >= '0' && c0 <= '9') ||
		((c0 == '-' || c0 == '+') && (c1 == '.' || (c1 >= '0' && c1 <= '9'))) ||
		(c0 == '.' && (c1 >= '0' && c1 <= '9'))
}

func ifCommand() {
	c := qtext.Argc()
	if c < 5 {
		console.Printf("Usage: if <expr1> <op> <expr2> <command> [else <command>]\n")
		return
	}

	var result bool
	op := qtext.Argv(2)
	if op == "==" || op == "=" || op == "!=" || op == "<>" {
		if isNumeric(qtext.Argv(1)) && isNumeric(qtext.Argv(3)) {
			result = qtext.ParseFloat(qtext.Argv(1)) == qtext.ParseFloat(qtext.Argv(3))
		} else {
			result = qtext.Argv(1) == qtext.Argv(3)
		}

		if op[0] != '=' {
			result = !result
		}
	} else if op == ">" {
		result = qtext.ParseFloat(qtext.Argv(1)) > qtext.ParseFloat(qtext.Argv(3))
	} else if op == "<" {
		result = qtext.ParseFloat(qtext.Argv(1)) < qtext.ParseFloat(qtext.Argv(3))
	} else if op == ">=" {
		result = qtext.ParseFloat(qtext.Argv(1)) >= qtext.ParseFloat(qtext.Argv(3))
	} else if op == "<=" {
		result = qtext.ParseFloat(qtext.Argv(1)) <= qtext.ParseFloat(qtext.Argv(3))
	} else if op == "isin" {
		result = strings.Contains(qtext.Argv(3), qtext.Argv(1))
	} else if op == "!isin" {
		result = !strings.Contains(qtext.Argv(3), qtext.Argv(1))
	} else {
		console.Printf("unknown operator: %s\n", op)
		console.Printf("valid operators are ==, =, !=, <>, >, <, >=, <=, isin, !isin\n")
		return
	}

	buf := ""
	if result {
		for i := 4; i < c; i++ {
			if i == 4 && qtext.CompareFold(qtext.Argv(i), "then") == 0 {
				continue
			}
			if qtext.CompareFold(qtext.Argv(i), "else") == 0 {
				break
			}
			if buf != "" {
				buf = qtext.Append(buf, " ", 1024)
			}
			buf = qtext.Append(buf, qtext.Argv(i), 1024)
		}
	} else {
		i := 4
		for ; i < c; i++ {
			if qtext.CompareFold(qtext.Argv(i), "else") == 0 {
				break
			}
		}
		if i == c {
			return
		}
		for i++; i < c; i++ {
			if buf != "" {
				buf = qtext.Append(buf, " ", 1024)
			}
			buf = qtext.Append(buf, qtext.Argv(i), 1024)
		}
	}

	buf = qtext.Append(buf, "\n", 1024)
	if CurrentBuffer != nil {
		CurrentBuffer.InsertText(buf)
	} else {
		MainBuffer.InsertText(buf)
	}
}

// EnableFunctions lets all commands run. Until the host calls it only
// config loading does, and the other startup lines are held back; they
// run here.
func EnableFunctions() {
	functionsEnabled = true
	savedBuffer.Execute()
}

// Init registers the commands of this package and of the cvar package.
func Init() {
	// register our commands
	AddCommand("exec", execCommand)
	AddCommand("echo", echoCommand)
	AddCommand("aliaslist", aliasListCommand)
	AddCommand("alias", aliasCommand)
	AddCommand("tempalias", aliasCommand)
	AddCommand("viewalias", viewAliasCommand)
	AddCommand("unaliasall", UnaliasAll)
	AddCommand("unalias", unaliasCommand)
	AddCommand("wait", waitCommand)
	AddCommand("cmdlist", cmdListCommand)
	AddCommand("if", ifCommand)
	AddCommand("macrolist", macroListCommand)

	// the cvar commands; the order of registration shows in completion
	AddCommand("cvarlist", cvar.ListCommand)
	AddCommand("toggle", cvar.ToggleCommand)
	AddCommand("set", cvar.SetCommand)
	AddCommand("inc", cvar.IncCommand)
	AddCommand("cvar_reset", cvar.ResetCommand)
}

// Shutdown drops the command list.
func Shutdown() {
	commands = nil
}
