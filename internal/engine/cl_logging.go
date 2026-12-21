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

package engine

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

var (
	logfile     *os.File
	logwriter   *bufio.Writer // stdio buffering
	logfilename string

	autologging = false
)

func Log_IsLogging() bool {
	return logfile != nil
}

func Log_LogDirectory() string {
	if log_dir.String() != "" {
		return qtext.Truncate(fmt.Sprintf("%s/%s", fs.BaseDir, log_dir.String()), LOG_FILENAME_MAXSIZE)
	}
	return qtext.Truncate(cls.gamedir, LOG_FILENAME_MAXSIZE)
}

func Log_Stop() {
	if !Log_IsLogging() {
		return
	}

	logwriter.Flush()
	logfile.Close()
	logfile = nil
	logwriter = nil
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
		if autologging {
			console.Printf("Auto console logging is in progress\n")
		} else if Log_IsLogging() {
			console.Printf("Logging to %s\n", logfilename)
		} else {
			console.Printf("Not logging\n")
		}

		return
	case 2:
		if qtext.CompareFold(qtext.Argv(1), "stop") == 0 {
			if autologging {
				c.Log_AutoLogging_StopMatch()
			} else {
				if Log_IsLogging() {
					Log_Stop()
					console.Printf("Stopped logging to %s\n", logfilename)
				} else {
					console.Printf("Not logging\n")
				}
			}

			return
		}

		if autologging {
			console.Printf("Auto console logging must be stopped first!\n")

			return
		}

		if Log_IsLogging() {
			Log_Stop()
			console.Printf("Stopped logging to %s\n", logfilename)
		}

		logfilename = qtext.Truncate(qtext.Argv(1), LOG_FILENAME_MAXSIZE-4)
		logfilename = qtext.CleanFileName(logfilename)
		if !qtext.ValidFileName(logfilename) {
			console.Printf("%s", qtext.InvalidFileNameMsg("filename"))

			return
		}

		logfilename = qtext.ForceExt(logfilename, ".log")
		fulllogname := fmt.Sprintf("%s/%s", Log_LogDirectory(), logfilename)
		templog, err := logOpen(fulllogname)
		if err != nil {
			console.Printf("Error: Couldn't open %s\n", logfilename)

			return
		}

		console.Printf("Logging to %s\n", logfilename)
		logfile = templog
		logwriter = bufio.NewWriter(templog)
		console.Log = logwriter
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

func Log_Shutdown() {
	if Log_IsLogging() {
		Log_Stop()
	}
}

//=============================================================================
//							AUTO CONSOLE LOGGING
//=============================================================================

var (
	log_auto_matchname string
	temp_log_ready     = false
	log_auto_starttime float32
)

const TEMP_LOG_NAME = "_!_temp_!_.log"

func (c *Client) Log_AutoLogging_StopMatch() {
	if !autologging {
		return
	}

	autologging = false
	Log_Stop()
	temp_log_ready = true

	if match_auto_logconsole.Float() == 2 {
		c.Log_AutoLogging_SaveMatch()
	} else {
		console.Printf("Auto console logging completed\n")
	}
}

func (c *Client) Log_AutoLogging_CancelMatch() {
	if !autologging {
		return
	}

	autologging = false
	Log_Stop()
	temp_log_ready = true

	if match_auto_logconsole.Float() == 2 {
		if cls.realtime-float64(log_auto_starttime) > float64(match_auto_minlength.Float()) {
			c.Log_AutoLogging_SaveMatch()
		} else {
			console.Printf("Auto console logging cancelled\n")
		}
	} else {
		console.Printf("Auto console logging completed\n")
	}
}

func (c *Client) Log_AutoLogging_StartMatch(logname string) {
	temp_log_ready = false

	if match_auto_logconsole.Float() == 0 {
		return
	}

	if Log_IsLogging() {
		if autologging {
			autologging = false
			Log_Stop()
		} else {
			console.Printf("Auto console logging skipped (already logging)\n")
			return
		}
	}

	log_auto_matchname = qtext.Truncate(logname, 2*qtext.MaxOSPath)

	extendedname := qtext.ForceExt(qtext.Truncate(TEMP_LOG_NAME, qtext.MaxOSPath*2), ".log")
	fullname := fmt.Sprintf("%s/%s", c.MT_TempDirectory(), extendedname)

	templog, err := logOpen(fullname)
	if err != nil {
		console.Printf("Error: Couldn't open %s\n", fullname)
		return
	}

	console.Printf("Auto console logging commenced\n")

	logfile = templog
	logwriter = bufio.NewWriter(templog)
	console.Log = logwriter
	autologging = true
	log_auto_starttime = float32(cls.realtime)
}

func Log_AutoLogging_Status() int {
	if temp_log_ready {
		return 2
	}
	if autologging {
		return 1
	}
	return 0
}

func (c *Client) Log_AutoLogging_SaveMatch() {
	exts := []string{"log"}

	if !temp_log_ready {
		return
	}

	temp_log_ready = false

	dir := Log_LogDirectory()
	tempname := fmt.Sprintf("%s/%s", c.MT_TempDirectory(), TEMP_LOG_NAME)

	fullsavedname := fmt.Sprintf("%s/%s", dir, log_auto_matchname)
	num := fs.NextFreeSuffix(fullsavedname, exts)
	if num == -1 {
		console.Printf("Error: no available filenames\n")
		return
	}
	savedname := qtext.Snprintf(2*qtext.MaxOSPath, "%s_%03d.log", log_auto_matchname, num)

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
