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

	logFile          *os.File
	logWriter        *bufio.Writer // stdio buffering
	logFilename      string
	autoLogging      bool
	logAutoMatchName string
	tempLogReady     bool
	logAutoStartTime float32
}

func (l *consoleLog) logging() bool {
	return l.logFile != nil
}

func (l *consoleLog) logDirectory() string {
	if logDir.String() != "" {
		return qtext.Truncate(fmt.Sprintf("%s/%s", fs.BaseDir, logDir.String()), logFilenameMaxSize)
	}
	return qtext.Truncate(l.session.gameDir, logFilenameMaxSize)
}

func (l *consoleLog) logStop() {
	if !l.logging() {
		return
	}

	l.logWriter.Flush()
	l.logFile.Close()
	l.logFile = nil
	l.logWriter = nil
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

func (l *consoleLog) logCommand() {
	switch qtext.Argc() {
	case 1:
		if l.autoLogging {
			console.Printf("Auto console logging is in progress\n")
		} else if l.logging() {
			console.Printf("Logging to %s\n", l.logFilename)
		} else {
			console.Printf("Not logging\n")
		}

		return
	case 2:
		if qtext.CompareFold(qtext.Argv(1), "stop") == 0 {
			if l.autoLogging {
				l.autoLogStopMatch()
			} else {
				if l.logging() {
					l.logStop()
					console.Printf("Stopped logging to %s\n", l.logFilename)
				} else {
					console.Printf("Not logging\n")
				}
			}

			return
		}

		if l.autoLogging {
			console.Printf("Auto console logging must be stopped first!\n")

			return
		}

		if l.logging() {
			l.logStop()
			console.Printf("Stopped logging to %s\n", l.logFilename)
		}

		l.logFilename = qtext.Truncate(qtext.Argv(1), logFilenameMaxSize-4)
		l.logFilename = qtext.CleanFileName(l.logFilename)
		if !qtext.ValidFileName(l.logFilename) {
			console.Printf("%s", qtext.InvalidFileNameMsg("filename"))

			return
		}

		l.logFilename = qtext.ForceExt(l.logFilename, ".log")
		fullLogName := fmt.Sprintf("%s/%s", l.logDirectory(), l.logFilename)
		tempLog, err := logOpen(fullLogName)
		if err != nil {
			console.Printf("Error: Couldn't open %s\n", l.logFilename)

			return
		}

		console.Printf("Logging to %s\n", l.logFilename)
		l.logFile = tempLog
		l.logWriter = bufio.NewWriter(tempLog)
		console.Log = l.logWriter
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

	cmd.AddCommand("log", c.log.logCommand)
}

func (l *consoleLog) logShutdown() {
	if l.logging() {
		l.logStop()
	}
}

const tempLogName = "_!_temp_!_.log"

func (l *consoleLog) autoLogStopMatch() {
	if !l.autoLogging {
		return
	}

	l.autoLogging = false
	l.logStop()
	l.tempLogReady = true

	if matchAutoLogConsole.Float() == 2 {
		l.autoLogSaveMatch()
	} else {
		console.Printf("Auto console logging completed\n")
	}
}

func (l *consoleLog) autoLogCancelMatch() {
	if !l.autoLogging {
		return
	}

	l.autoLogging = false
	l.logStop()
	l.tempLogReady = true

	if matchAutoLogConsole.Float() == 2 {
		if l.session.RealTime-float64(l.logAutoStartTime) > float64(matchAutoMinLength.Float()) {
			l.autoLogSaveMatch()
		} else {
			console.Printf("Auto console logging cancelled\n")
		}
	} else {
		console.Printf("Auto console logging completed\n")
	}
}

func (l *consoleLog) autoLogStartMatch(logName string) {
	l.tempLogReady = false

	if matchAutoLogConsole.Float() == 0 {
		return
	}

	if l.logging() {
		if l.autoLogging {
			l.autoLogging = false
			l.logStop()
		} else {
			console.Printf("Auto console logging skipped (already logging)\n")
			return
		}
	}

	l.logAutoMatchName = qtext.Truncate(logName, 2*qtext.MaxOSPath)

	extendedName := qtext.ForceExt(qtext.Truncate(tempLogName, qtext.MaxOSPath*2), ".log")
	fullName := fmt.Sprintf("%s/%s", matchTempDirectory(), extendedName)

	tempLog, err := logOpen(fullName)
	if err != nil {
		console.Printf("Error: Couldn't open %s\n", fullName)
		return
	}

	console.Printf("Auto console logging commenced\n")

	l.logFile = tempLog
	l.logWriter = bufio.NewWriter(tempLog)
	console.Log = l.logWriter
	l.autoLogging = true
	l.logAutoStartTime = float32(l.session.RealTime)
}

func (l *consoleLog) autoLogStatus() int {
	if l.tempLogReady {
		return 2
	}
	if l.autoLogging {
		return 1
	}
	return 0
}

func (l *consoleLog) autoLogSaveMatch() {
	exts := []string{"log"}

	if !l.tempLogReady {
		return
	}

	l.tempLogReady = false

	dir := l.logDirectory()
	tempName := fmt.Sprintf("%s/%s", matchTempDirectory(), tempLogName)

	fullSavedName := fmt.Sprintf("%s/%s", dir, l.logAutoMatchName)
	num, ok := fs.NextFreeSuffix(fullSavedName, exts)
	if !ok {
		console.Printf("Error: no available filenames\n")
		return
	}
	savedName := qtext.Snprintf(2*qtext.MaxOSPath, "%s_%03d.log", l.logAutoMatchName, num)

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
