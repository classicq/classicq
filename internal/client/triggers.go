// Copyright (C) 2000-2003 Anton Gavrilov, A Nourai
// Copyright (C) 2005-2012 Mark Olsen
// SPDX-License-Identifier: GPL-2.0-or-later

package client

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sound"
	"github.com/classicq/classicq/internal/sys"
)

// Triggers runs the aliases set off by events of the game and by lines the
// server prints.
type Triggers struct {
	game    *Game
	session *Session
	ruleset *ruleset
	mixer   *sound.Mixer

	msgTriggers      *msgTrigger
	lastTriggerMatch string // the line the last message trigger fired on
}

type fTrigger struct {
	name     string
	teamplay bool
}

var fTriggers = []fTrigger{
	{"f_newmap", false},
	{"f_spawn", false},
	{"f_mapend", false},
	{"f_reloadstart", false},
	{"f_reloadend", false},

	{"f_weaponchange", false},

	{"f_took", true},
	{"f_respawn", true},
	{"f_death", true},
	{"f_flagdeath", true},
}

var numFTriggers = len(fTriggers)

func (tr *Triggers) execTrigger(trigger string) {
	if useTriggers.Float() == 0 || tr.session.DemoPlayback || tr.game.Spectator != 0 {
		return
	}

	var i int
	for i = 0; i < numFTriggers; i++ {
		if fTriggers[i].name == trigger {
			break
		}
	}
	if i == numFTriggers {
		sys.Fatalf("client: unknown trigger \"%s\"", trigger)
	}

	if fTriggers[i].teamplay && forceTriggers.Float() == 0 {
		if tr.game.Teamplay == 0 {
			return
		}

		numTeammates := 0
		for j := range protocol.MaxClients {
			if tr.game.Players[j].Name != "" && tr.game.Players[j].Spectator == 0 && j != tr.game.PlayerNum {
				if tr.game.Players[j].Team == tr.game.Players[tr.game.PlayerNum].Team {
					numTeammates++
				}
			}
		}

		if numTeammates == 0 {
			return
		}
	}

	if alias := cmd.FindAlias(trigger); alias != nil {
		if !slices.Contains(tr.ruleset.noFTriggers, trigger) {
			cmd.MainBuffer.AddText(fmt.Sprintf("%s\n", alias.Value))
		}
	}
}

func (tr *Triggers) triggersNewMap() {
	tr.lastTriggerMatch = ""
	tr.execTrigger("f_newmap")
}

type msgTrigger struct {
	name  string // 32
	text  string // 64
	level int
	next  *msgTrigger
}

// ResetTriggers forgets every message trigger.
func (tr *Triggers) ResetTriggers() {
	tr.msgTriggers = nil
}

// WriteTriggers writes the message triggers as commands, for the
// configuration file.
func (tr *Triggers) WriteTriggers(f io.Writer) {
	for t := tr.msgTriggers; t != nil; t = t.next {
		if t.level == protocol.PrintHigh {
			fmt.Fprintf(f, "msg_trigger  %s \"%s\"\n", t.name, t.text)
		} else {
			level := byte('0' + t.level)
			if t.level == 4 {
				level = 't'
			}
			fmt.Fprintf(f, "msg_trigger  %s \"%s\" -l %c\n", t.name, t.text, level)
		}
	}
}

func (tr *Triggers) findTrigger(name string) *msgTrigger {
	for t := tr.msgTriggers; t != nil; t = t.next {
		if t.name == name {
			return t
		}
	}

	return nil
}

func (tr *Triggers) msgTriggerCommand() {
	argc := qtext.Argc()

	if argc > 5 {
		console.Printf("msg_trigger <trigger name> \"string\" [-l <level>]\n")
		return
	}

	if argc == 1 {
		if tr.msgTriggers == nil {
			console.Printf("no triggers defined\n")
		} else {
			for trig := tr.msgTriggers; trig != nil; trig = trig.next {
				console.Printf("%s : \"%s\"\n", trig.name, trig.text)
			}
		}
		return
	}

	name := qtext.Argv(1)
	if len(name) > 31 {
		console.Printf("trigger name too long\n")
		return
	}

	if argc == 2 {
		trig := tr.findTrigger(name)
		if trig != nil {
			console.Printf("%s: \"%s\"\n", trig.name, trig.text)
		} else {
			console.Printf("trigger \"%s\" not found\n", name)
		}
		return
	}

	if argc >= 3 {
		if len(qtext.Argv(2)) > 63 {
			console.Printf("trigger string too long\n")
			return
		}

		trig := tr.findTrigger(name)
		if trig == nil {
			// allocate new trigger
			trig = &msgTrigger{}
			trig.next = tr.msgTriggers
			tr.msgTriggers = trig
			trig.name = name
			trig.level = protocol.PrintHigh
		}

		trig.text = qtext.Truncate(qtext.Argv(2), 64)
		if argc == 5 && qtext.CompareFold(qtext.Argv(3), "-l") == 0 {
			if qtext.Argv(4) == "t" {
				trig.level = 4
			} else {
				trig.level = qtext.ParseInt(qtext.Argv(4))
				if uint(trig.level) > protocol.PrintChat {
					trig.level = protocol.PrintHigh
				}
			}
		}
	}
}

// the source has U+FFFD where the original high-bit Quake characters were
func isFlagMessage(message string) bool {
	if strings.Contains(message, " has your key!") ||
		strings.Contains(message, " has taken your Key") ||
		strings.Contains(message, " has your flag") ||
		strings.Contains(message, " took your flag!") ||
		strings.Contains(message, " ���� ���� flag!") ||
		strings.Contains(message, " ��� ���� ����") || strings.Contains(message, " ��� ����� ����") ||
		strings.Contains(message, " took the blue flag") || strings.Contains(message, " took the red flag") ||
		strings.Contains(message, " Has the Red Flag") || strings.Contains(message, " Has the Blue Flag") {
		return true
	}

	return false
}

func (tr *Triggers) searchForMsgTriggers(s string, level int) {
	if tr.session.DemoPlayback {
		return
	}
	if useMsgTriggers.Float() == 0 || !tr.ruleset.msgTriggers {
		return
	}

	for t := tr.msgTriggers; t != nil; t = t.next {
		if (t.level == level || (t.level == 3 && level == 4)) && t.text != "" && strings.Contains(s, t.text) {
			if level == protocol.PrintChat && (strings.Contains(s, "f_version") || strings.Contains(s, "f_system") ||
				strings.Contains(s, "f_server") || strings.Contains(s, "f_speed") || strings.Contains(s, "f_modified")) {
				continue // don't let llamas fake proxy replies
			}

			if tr.game.TeamFortress && level == protocol.PrintHigh && isFlagMessage(s) {
				continue
			}

			if str, ok := cmd.AliasValue(t.name); ok {
				tr.lastTriggerMatch = qtext.Truncate(s, 256)
				cmd.SafeBuffer.AddText(str)
			} else {
				console.Printf("trigger \"%s\" has no matching alias\n", t.name)
			}
		}
	}
}

// Find and execute sound triggers. A sound trigger must be terminated by either a CR or LF.
// Returns the message with the trigger cut out, and true if a sound was
// found and played.
func (tr *Triggers) checkSoundTrigger(str string) (string, bool) {
	if soundTrigger.String() == "" {
		return str, false
	}

	b := []byte(str)

	for i := len(b) - 1; i > 0; i-- {
		if b[i] != 0x0A && b[i] != 0x0D {
			continue
		}

		for j := i - 1; j >= 0; j-- {
			// quick check for chars that cannot be used
			// as sound triggers but might be part of a file name
			if qtext.IsAlnum(b[j]) {
				continue // file name or chat
			}

			if strings.IndexByte(soundTrigger.String(), b[j]) != -1 {
				// this might be a sound trigger

				start := j + 1
				length := i - start

				if length == 0 {
					break
				}
				if length >= qtext.MaxQPath {
					break
				}

				soundName := string(b[start : start+length])
				if strings.Contains(soundName, "..") {
					break // no thank you
				}

				// clean up the message
				b = append(b[:j], b[i:]...)

				if !tr.mixer.Registered() {
					return string(b), false
				}

				soundName = qtext.DefaultExt(soundName, ".wav", qtext.MaxOSPath)

				// make sure we have it on disk (FIXME)
				if !fs.Exists(fmt.Sprintf("sound/%s", soundName)) {
					return string(b), false
				}

				// now play the sound
				tr.mixer.StartLocal(soundName)
				return string(b), true
			}
			if b[j] == '\\' {
				b[j] = '/'
			}
			if b[j] <= ' ' || strings.IndexByte("\"&'*,:;<>?\\|\x7f", b[j]) != -1 {
				break // we don't allow these in a file name
			}
		}
	}

	return string(b), false
}
