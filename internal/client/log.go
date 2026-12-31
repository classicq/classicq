// Copyright (C) 2001-2002 A Nourai
// SPDX-License-Identifier: GPL-2.0-or-later

package client

import (
	"bufio"
	"fmt"
	"os"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

var (
	logDir      = cvar.Var{Name: "log_dir", Default: "", OnChange: logDirChanged}
	logReadable = cvar.Var{Name: "log_readable", Default: "0"}
)

const logFilenameMaxSize = qtext.MaxOSPath * 2

// consoleLog copies the console into a file, on the log command or for the
// length of a match.
type consoleLog struct {
	session *Session

	file          *os.File
	writer        *bufio.Writer // stdio buffering
	filename      string
	auto          bool
	matchName     string
	tempReady     bool
	autoStartTime float32
}

func (l *consoleLog) active() bool {
	return l.file != nil
}

func (l *consoleLog) directory() string {
	if logDir.String() != "" {
		return qtext.Truncate(fmt.Sprintf("%s/%s", fs.BaseDir, logDir.String()), logFilenameMaxSize)
	}
	return qtext.Truncate(l.session.gameDir, logFilenameMaxSize)
}

func (l *consoleLog) stop() {
	if !l.active() {
		return
	}

	l.writer.Flush()
	l.file.Close()
	l.file = nil
	l.writer = nil
	console.Log = nil
}

func logDirChanged(v *cvar.Var, str string) bool {
	if str == "" {
		return false
	}

	// The cleaned value goes in through a nested Set that skips OnChange,
	// and the original is vetoed.
	processed := qtext.CleanFileName(str)
	if !qtext.ValidFileName(processed) {
		console.Printf("%s", qtext.InvalidFileNameMsg(v.Name))

		return true
	}

	if processed != str {
		v.Set(processed)
		return true
	}

	return false
}

func logOpen(fullName string) (*os.File, error) {
	tempLog, err := os.Create(fullName)
	if err != nil {
		fs.CreatePath(fullName)
		tempLog, err = os.Create(fullName)
	}
	return tempLog, err
}

func (l *consoleLog) command() {
	switch qtext.Argc() {
	case 1:
		if l.auto {
			console.Printf("Auto console logging is in progress\n")
		} else if l.active() {
			console.Printf("Logging to %s\n", l.filename)
		} else {
			console.Printf("Not logging\n")
		}

		return
	case 2:
		if qtext.CompareFold(qtext.Argv(1), "stop") == 0 {
			if l.auto {
				l.stopMatch()
			} else {
				if l.active() {
					l.stop()
					console.Printf("Stopped logging to %s\n", l.filename)
				} else {
					console.Printf("Not logging\n")
				}
			}

			return
		}

		if l.auto {
			console.Printf("Auto console logging must be stopped first!\n")

			return
		}

		if l.active() {
			l.stop()
			console.Printf("Stopped logging to %s\n", l.filename)
		}

		l.filename = qtext.Truncate(qtext.Argv(1), logFilenameMaxSize-4)
		l.filename = qtext.CleanFileName(l.filename)
		if !qtext.ValidFileName(l.filename) {
			console.Printf("%s", qtext.InvalidFileNameMsg("filename"))

			return
		}

		l.filename = qtext.ForceExt(l.filename, ".log")
		fullLogName := fmt.Sprintf("%s/%s", l.directory(), l.filename)
		tempLog, err := logOpen(fullLogName)
		if err != nil {
			console.Printf("Error: Couldn't open %s\n", l.filename)

			return
		}

		console.Printf("Logging to %s\n", l.filename)
		l.file = tempLog
		l.writer = bufio.NewWriter(tempLog)
		console.Log = l.writer
	default:
		console.Printf("Usage: %s [filename | stop]\n", qtext.Argv(0))

		return
	}
}

// RegisterLog registers the variables and the command of the console log.
func (c *Client) RegisterLog() {
	cvar.SetGroup(cvar.GroupConsole)
	cvar.Register(&logDir)
	cvar.Register(&logReadable)

	cvar.ResetGroup()

	cmd.AddCommand("log", c.log.command)
}

func (l *consoleLog) shutdown() {
	if l.active() {
		l.stop()
	}
}

const tempLogName = "_!_temp_!_.log"

func (l *consoleLog) stopMatch() {
	if !l.auto {
		return
	}

	l.auto = false
	l.stop()
	l.tempReady = true

	if matchAutoLogConsole.Float() == 2 {
		l.saveMatch()
	} else {
		console.Printf("Auto console logging completed\n")
	}
}

func (l *consoleLog) cancelMatch() {
	if !l.auto {
		return
	}

	l.auto = false
	l.stop()
	l.tempReady = true

	if matchAutoLogConsole.Float() == 2 {
		if l.session.RealTime-float64(l.autoStartTime) > float64(matchAutoMinLength.Float()) {
			l.saveMatch()
		} else {
			console.Printf("Auto console logging cancelled\n")
		}
	} else {
		console.Printf("Auto console logging completed\n")
	}
}

func (l *consoleLog) startMatch(logName string) {
	l.tempReady = false

	if matchAutoLogConsole.Float() == 0 {
		return
	}

	if l.active() {
		if l.auto {
			l.auto = false
			l.stop()
		} else {
			console.Printf("Auto console logging skipped (already logging)\n")
			return
		}
	}

	l.matchName = qtext.Truncate(logName, 2*qtext.MaxOSPath)

	extendedName := qtext.ForceExt(qtext.Truncate(tempLogName, qtext.MaxOSPath*2), ".log")
	fullName := fmt.Sprintf("%s/%s", matchTempDirectory(), extendedName)

	tempLog, err := logOpen(fullName)
	if err != nil {
		console.Printf("Error: Couldn't open %s\n", fullName)
		return
	}

	console.Printf("Auto console logging commenced\n")

	l.file = tempLog
	l.writer = bufio.NewWriter(tempLog)
	console.Log = l.writer
	l.auto = true
	l.autoStartTime = float32(l.session.RealTime)
}

func (l *consoleLog) matchStatus() int {
	if l.tempReady {
		return 2
	}
	if l.auto {
		return 1
	}
	return 0
}

func (l *consoleLog) saveMatch() {
	exts := []string{"log"}

	if !l.tempReady {
		return
	}

	l.tempReady = false

	dir := l.directory()
	tempName := fmt.Sprintf("%s/%s", matchTempDirectory(), tempLogName)

	fullSavedName := fmt.Sprintf("%s/%s", dir, l.matchName)
	num, ok := fs.NextFreeSuffix(fullSavedName, exts)
	if !ok {
		console.Printf("Error: no available filenames\n")
		return
	}
	savedName := qtext.Snprintf(2*qtext.MaxOSPath, "%s_%03d.log", l.matchName, num)

	fullSavedName = fmt.Sprintf("%s/%s", dir, savedName)

	f, err := os.Open(tempName)
	if err != nil {
		return
	}

	f.Close()

	if err = sys.Rename(tempName, fullSavedName); err != nil {
		fs.CreatePath(fullSavedName)
		err = sys.Rename(tempName, fullSavedName)
	}

	if err == nil {
		console.Printf("Match console log saved to %s\n", savedName)
	}
}
