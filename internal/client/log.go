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
	logFile          *os.File
	logWriter        *bufio.Writer // stdio buffering
	logFilename      string
	autoLogging      bool
	logAutoMatchName string
	tempLogReady     bool
	logAutoStartTime float32
}

func (c *Client) logging() bool {
	return c.log.logFile != nil
}

func (c *Client) logDirectory() string {
	if logDir.String() != "" {
		return qtext.Truncate(fmt.Sprintf("%s/%s", fs.BaseDir, logDir.String()), logFilenameMaxSize)
	}
	return qtext.Truncate(c.Session.gameDir, logFilenameMaxSize)
}

func (c *Client) logStop() {
	if !c.logging() {
		return
	}

	c.log.logWriter.Flush()
	c.log.logFile.Close()
	c.log.logFile = nil
	c.log.logWriter = nil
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

func (c *Client) logCommand() {
	switch qtext.Argc() {
	case 1:
		if c.log.autoLogging {
			console.Printf("Auto console logging is in progress\n")
		} else if c.logging() {
			console.Printf("Logging to %s\n", c.log.logFilename)
		} else {
			console.Printf("Not logging\n")
		}

		return
	case 2:
		if qtext.CompareFold(qtext.Argv(1), "stop") == 0 {
			if c.log.autoLogging {
				c.autoLogStopMatch()
			} else {
				if c.logging() {
					c.logStop()
					console.Printf("Stopped logging to %s\n", c.log.logFilename)
				} else {
					console.Printf("Not logging\n")
				}
			}

			return
		}

		if c.log.autoLogging {
			console.Printf("Auto console logging must be stopped first!\n")

			return
		}

		if c.logging() {
			c.logStop()
			console.Printf("Stopped logging to %s\n", c.log.logFilename)
		}

		c.log.logFilename = qtext.Truncate(qtext.Argv(1), logFilenameMaxSize-4)
		c.log.logFilename = qtext.CleanFileName(c.log.logFilename)
		if !qtext.ValidFileName(c.log.logFilename) {
			console.Printf("%s", qtext.InvalidFileNameMsg("filename"))

			return
		}

		c.log.logFilename = qtext.ForceExt(c.log.logFilename, ".log")
		fullLogName := fmt.Sprintf("%s/%s", c.logDirectory(), c.log.logFilename)
		tempLog, err := logOpen(fullLogName)
		if err != nil {
			console.Printf("Error: Couldn't open %s\n", c.log.logFilename)

			return
		}

		console.Printf("Logging to %s\n", c.log.logFilename)
		c.log.logFile = tempLog
		c.log.logWriter = bufio.NewWriter(tempLog)
		console.Log = c.log.logWriter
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

	cmd.AddCommand("log", c.logCommand)
}

func (c *Client) logShutdown() {
	if c.logging() {
		c.logStop()
	}
}

const tempLogName = "_!_temp_!_.log"

func (c *Client) autoLogStopMatch() {
	if !c.log.autoLogging {
		return
	}

	c.log.autoLogging = false
	c.logStop()
	c.log.tempLogReady = true

	if matchAutoLogConsole.Float() == 2 {
		c.autoLogSaveMatch()
	} else {
		console.Printf("Auto console logging completed\n")
	}
}

func (c *Client) autoLogCancelMatch() {
	if !c.log.autoLogging {
		return
	}

	c.log.autoLogging = false
	c.logStop()
	c.log.tempLogReady = true

	if matchAutoLogConsole.Float() == 2 {
		if c.Session.RealTime-float64(c.log.logAutoStartTime) > float64(matchAutoMinLength.Float()) {
			c.autoLogSaveMatch()
		} else {
			console.Printf("Auto console logging cancelled\n")
		}
	} else {
		console.Printf("Auto console logging completed\n")
	}
}

func (c *Client) autoLogStartMatch(logName string) {
	c.log.tempLogReady = false

	if matchAutoLogConsole.Float() == 0 {
		return
	}

	if c.logging() {
		if c.log.autoLogging {
			c.log.autoLogging = false
			c.logStop()
		} else {
			console.Printf("Auto console logging skipped (already logging)\n")
			return
		}
	}

	c.log.logAutoMatchName = qtext.Truncate(logName, 2*qtext.MaxOSPath)

	extendedName := qtext.ForceExt(qtext.Truncate(tempLogName, qtext.MaxOSPath*2), ".log")
	fullName := fmt.Sprintf("%s/%s", matchTempDirectory(), extendedName)

	tempLog, err := logOpen(fullName)
	if err != nil {
		console.Printf("Error: Couldn't open %s\n", fullName)
		return
	}

	console.Printf("Auto console logging commenced\n")

	c.log.logFile = tempLog
	c.log.logWriter = bufio.NewWriter(tempLog)
	console.Log = c.log.logWriter
	c.log.autoLogging = true
	c.log.logAutoStartTime = float32(c.Session.RealTime)
}

func (c *Client) autoLogStatus() int {
	if c.log.tempLogReady {
		return 2
	}
	if c.log.autoLogging {
		return 1
	}
	return 0
}

func (c *Client) autoLogSaveMatch() {
	exts := []string{"log"}

	if !c.log.tempLogReady {
		return
	}

	c.log.tempLogReady = false

	dir := c.logDirectory()
	tempName := fmt.Sprintf("%s/%s", matchTempDirectory(), tempLogName)

	fullSavedName := fmt.Sprintf("%s/%s", dir, c.log.logAutoMatchName)
	num, ok := fs.NextFreeSuffix(fullSavedName, exts)
	if !ok {
		console.Printf("Error: no available filenames\n")
		return
	}
	savedName := qtext.Snprintf(2*qtext.MaxOSPath, "%s_%03d.log", c.log.logAutoMatchName, num)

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
