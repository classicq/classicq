// Copyright (C) 2001-2002       A Nourai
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
// See the included (GNU.txt) GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program; if not, write to the Free Software
// Foundation, Inc., 59 Temple Place - Suite 330, Boston, MA  02111-1307, USA.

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

func (c *Client) logging() bool {
	return c.logFile != nil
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

	c.logWriter.Flush()
	c.logFile.Close()
	c.logFile = nil
	c.logWriter = nil
	console.Log = nil
}

func logDirChanged(v *cvar.Var, str string) bool {
	if str == "" {
		return false
	}

	// C cleans the incoming string in place; here the cleaned value goes
	// in through a nested Set, which skips OnChange, and the original
	// is vetoed.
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
		if c.autoLogging {
			console.Printf("Auto console logging is in progress\n")
		} else if c.logging() {
			console.Printf("Logging to %s\n", c.logFilename)
		} else {
			console.Printf("Not logging\n")
		}

		return
	case 2:
		if qtext.CompareFold(qtext.Argv(1), "stop") == 0 {
			if c.autoLogging {
				c.autoLogStopMatch()
			} else {
				if c.logging() {
					c.logStop()
					console.Printf("Stopped logging to %s\n", c.logFilename)
				} else {
					console.Printf("Not logging\n")
				}
			}

			return
		}

		if c.autoLogging {
			console.Printf("Auto console logging must be stopped first!\n")

			return
		}

		if c.logging() {
			c.logStop()
			console.Printf("Stopped logging to %s\n", c.logFilename)
		}

		c.logFilename = qtext.Truncate(qtext.Argv(1), logFilenameMaxSize-4)
		c.logFilename = qtext.CleanFileName(c.logFilename)
		if !qtext.ValidFileName(c.logFilename) {
			console.Printf("%s", qtext.InvalidFileNameMsg("filename"))

			return
		}

		c.logFilename = qtext.ForceExt(c.logFilename, ".log")
		fullLogName := fmt.Sprintf("%s/%s", c.logDirectory(), c.logFilename)
		tempLog, err := logOpen(fullLogName)
		if err != nil {
			console.Printf("Error: Couldn't open %s\n", c.logFilename)

			return
		}

		console.Printf("Logging to %s\n", c.logFilename)
		c.logFile = tempLog
		c.logWriter = bufio.NewWriter(tempLog)
		console.Log = c.logWriter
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
	if !c.autoLogging {
		return
	}

	c.autoLogging = false
	c.logStop()
	c.tempLogReady = true

	if matchAutoLogConsole.Float() == 2 {
		c.autoLogSaveMatch()
	} else {
		console.Printf("Auto console logging completed\n")
	}
}

func (c *Client) autoLogCancelMatch() {
	if !c.autoLogging {
		return
	}

	c.autoLogging = false
	c.logStop()
	c.tempLogReady = true

	if matchAutoLogConsole.Float() == 2 {
		if c.Session.RealTime-float64(c.logAutoStartTime) > float64(matchAutoMinLength.Float()) {
			c.autoLogSaveMatch()
		} else {
			console.Printf("Auto console logging cancelled\n")
		}
	} else {
		console.Printf("Auto console logging completed\n")
	}
}

func (c *Client) autoLogStartMatch(logName string) {
	c.tempLogReady = false

	if matchAutoLogConsole.Float() == 0 {
		return
	}

	if c.logging() {
		if c.autoLogging {
			c.autoLogging = false
			c.logStop()
		} else {
			console.Printf("Auto console logging skipped (already logging)\n")
			return
		}
	}

	c.logAutoMatchName = qtext.Truncate(logName, 2*qtext.MaxOSPath)

	extendedName := qtext.ForceExt(qtext.Truncate(tempLogName, qtext.MaxOSPath*2), ".log")
	fullName := fmt.Sprintf("%s/%s", c.matchTempDirectory(), extendedName)

	tempLog, err := logOpen(fullName)
	if err != nil {
		console.Printf("Error: Couldn't open %s\n", fullName)
		return
	}

	console.Printf("Auto console logging commenced\n")

	c.logFile = tempLog
	c.logWriter = bufio.NewWriter(tempLog)
	console.Log = c.logWriter
	c.autoLogging = true
	c.logAutoStartTime = float32(c.Session.RealTime)
}

func (c *Client) autoLogStatus() int {
	if c.tempLogReady {
		return 2
	}
	if c.autoLogging {
		return 1
	}
	return 0
}

func (c *Client) autoLogSaveMatch() {
	exts := []string{"log"}

	if !c.tempLogReady {
		return
	}

	c.tempLogReady = false

	dir := c.logDirectory()
	tempName := fmt.Sprintf("%s/%s", c.matchTempDirectory(), tempLogName)

	fullSavedName := fmt.Sprintf("%s/%s", dir, c.logAutoMatchName)
	num := fs.NextFreeSuffix(fullSavedName, exts)
	if num == -1 {
		console.Printf("Error: no available filenames\n")
		return
	}
	savedName := qtext.Snprintf(2*qtext.MaxOSPath, "%s_%03d.log", c.logAutoMatchName, num)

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
