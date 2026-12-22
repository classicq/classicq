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

// cl_logging.c: console logging to a file, by hand and per match

var (
	log_dir      = cvar.Var{Name: "log_dir", Default: "", OnChange: OnChange_log_dir}
	log_readable = cvar.Var{Name: "log_readable", Default: "0"}
)

const LOG_FILENAME_MAXSIZE = qtext.MaxOSPath * 2

func (c *Client) Log_IsLogging() bool {
	return c.logfile != nil
}

func (c *Client) Log_LogDirectory() string {
	if log_dir.String() != "" {
		return qtext.Truncate(fmt.Sprintf("%s/%s", fs.BaseDir, log_dir.String()), LOG_FILENAME_MAXSIZE)
	}
	return qtext.Truncate(c.Cls.gamedir, LOG_FILENAME_MAXSIZE)
}

func (c *Client) Log_Stop() {
	if !c.Log_IsLogging() {
		return
	}

	c.logwriter.Flush()
	c.logfile.Close()
	c.logfile = nil
	c.logwriter = nil
	console.Log = nil
}

func OnChange_log_dir(v *cvar.Var, str string) bool {
	if str == "" {
		return false
	}

	// C cleans the incoming string in place; here the cleaned value goes
	// in through a nested Cvar_Set, which skips OnChange, and the original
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

func logOpen(fullname string) (*os.File, error) {
	templog, err := os.Create(fullname)
	if err != nil {
		fs.CreatePath(fullname)
		templog, err = os.Create(fullname)
	}
	return templog, err
}

func (c *Client) Log_log_f() {
	switch qtext.Argc() {
	case 1:
		if c.autologging {
			console.Printf("Auto console logging is in progress\n")
		} else if c.Log_IsLogging() {
			console.Printf("Logging to %s\n", c.logfilename)
		} else {
			console.Printf("Not logging\n")
		}

		return
	case 2:
		if qtext.CompareFold(qtext.Argv(1), "stop") == 0 {
			if c.autologging {
				c.Log_AutoLogging_StopMatch()
			} else {
				if c.Log_IsLogging() {
					c.Log_Stop()
					console.Printf("Stopped logging to %s\n", c.logfilename)
				} else {
					console.Printf("Not logging\n")
				}
			}

			return
		}

		if c.autologging {
			console.Printf("Auto console logging must be stopped first!\n")

			return
		}

		if c.Log_IsLogging() {
			c.Log_Stop()
			console.Printf("Stopped logging to %s\n", c.logfilename)
		}

		c.logfilename = qtext.Truncate(qtext.Argv(1), LOG_FILENAME_MAXSIZE-4)
		c.logfilename = qtext.CleanFileName(c.logfilename)
		if !qtext.ValidFileName(c.logfilename) {
			console.Printf("%s", qtext.InvalidFileNameMsg("filename"))

			return
		}

		c.logfilename = qtext.ForceExt(c.logfilename, ".log")
		fulllogname := fmt.Sprintf("%s/%s", c.Log_LogDirectory(), c.logfilename)
		templog, err := logOpen(fulllogname)
		if err != nil {
			console.Printf("Error: Couldn't open %s\n", c.logfilename)

			return
		}

		console.Printf("Logging to %s\n", c.logfilename)
		c.logfile = templog
		c.logwriter = bufio.NewWriter(templog)
		console.Log = c.logwriter
	default:
		console.Printf("Usage: %s [filename | stop]\n", qtext.Argv(0))

		return
	}
}

func (c *Client) Log_CvarInit() {
	cvar.SetGroup(cvar.GroupConsole)
	cvar.Register(&log_dir)
	cvar.Register(&log_readable)

	cvar.ResetGroup()

	cmd.AddCommand("log", c.Log_log_f)
}

func (c *Client) Log_Shutdown() {
	if c.Log_IsLogging() {
		c.Log_Stop()
	}
}

//=============================================================================
//							AUTO CONSOLE LOGGING
//=============================================================================

const TEMP_LOG_NAME = "_!_temp_!_.log"

func (c *Client) Log_AutoLogging_StopMatch() {
	if !c.autologging {
		return
	}

	c.autologging = false
	c.Log_Stop()
	c.temp_log_ready = true

	if match_auto_logconsole.Float() == 2 {
		c.Log_AutoLogging_SaveMatch()
	} else {
		console.Printf("Auto console logging completed\n")
	}
}

func (c *Client) Log_AutoLogging_CancelMatch() {
	if !c.autologging {
		return
	}

	c.autologging = false
	c.Log_Stop()
	c.temp_log_ready = true

	if match_auto_logconsole.Float() == 2 {
		if c.Cls.Realtime-float64(c.log_auto_starttime) > float64(match_auto_minlength.Float()) {
			c.Log_AutoLogging_SaveMatch()
		} else {
			console.Printf("Auto console logging cancelled\n")
		}
	} else {
		console.Printf("Auto console logging completed\n")
	}
}

func (c *Client) Log_AutoLogging_StartMatch(logname string) {
	c.temp_log_ready = false

	if match_auto_logconsole.Float() == 0 {
		return
	}

	if c.Log_IsLogging() {
		if c.autologging {
			c.autologging = false
			c.Log_Stop()
		} else {
			console.Printf("Auto console logging skipped (already logging)\n")
			return
		}
	}

	c.log_auto_matchname = qtext.Truncate(logname, 2*qtext.MaxOSPath)

	extendedname := qtext.ForceExt(qtext.Truncate(TEMP_LOG_NAME, qtext.MaxOSPath*2), ".log")
	fullname := fmt.Sprintf("%s/%s", c.MT_TempDirectory(), extendedname)

	templog, err := logOpen(fullname)
	if err != nil {
		console.Printf("Error: Couldn't open %s\n", fullname)
		return
	}

	console.Printf("Auto console logging commenced\n")

	c.logfile = templog
	c.logwriter = bufio.NewWriter(templog)
	console.Log = c.logwriter
	c.autologging = true
	c.log_auto_starttime = float32(c.Cls.Realtime)
}

func (c *Client) Log_AutoLogging_Status() int {
	if c.temp_log_ready {
		return 2
	}
	if c.autologging {
		return 1
	}
	return 0
}

func (c *Client) Log_AutoLogging_SaveMatch() {
	exts := []string{"log"}

	if !c.temp_log_ready {
		return
	}

	c.temp_log_ready = false

	dir := c.Log_LogDirectory()
	tempname := fmt.Sprintf("%s/%s", c.MT_TempDirectory(), TEMP_LOG_NAME)

	fullsavedname := fmt.Sprintf("%s/%s", dir, c.log_auto_matchname)
	num := fs.NextFreeSuffix(fullsavedname, exts)
	if num == -1 {
		console.Printf("Error: no available filenames\n")
		return
	}
	savedname := qtext.Snprintf(2*qtext.MaxOSPath, "%s_%03d.log", c.log_auto_matchname, num)

	fullsavedname = fmt.Sprintf("%s/%s", dir, savedname)

	f, err := os.Open(tempname)
	if err != nil {
		return
	}

	f.Close()

	if err = sys.Rename(tempname, fullsavedname); err != nil {
		fs.CreatePath(fullsavedname)
		err = sys.Rename(tempname, fullsavedname)
	}

	if err == nil {
		console.Printf("Match console log saved to %s\n", savedname)
	}
}
