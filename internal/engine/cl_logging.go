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
	log_dir      = cvar.Cvar_t{Name: "log_dir", String: "", OnChange: OnChange_log_dir}
	log_readable = cvar.Cvar_t{Name: "log_readable", String: "0"}
)

const LOG_FILENAME_MAXSIZE = qtext.MAX_OSPATH * 2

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
	if log_dir.String != "" {
		return qtext.Strlcpy(qtext.Va("%s/%s", fs.Com_basedir, log_dir.String), LOG_FILENAME_MAXSIZE)
	}
	return qtext.Strlcpy(cls.gamedir, LOG_FILENAME_MAXSIZE)
}

func Log_Stop() {
	if !Log_IsLogging() {
		return
	}

	logwriter.Flush()
	logfile.Close()
	logfile = nil
	logwriter = nil
	console.Con_log = nil
}

func OnChange_log_dir(v *cvar.Cvar_t, str string) bool {
	if str == "" {
		return false
	}

	// C cleans the incoming string in place; here the cleaned value goes
	// in through a nested Cvar_Set, which skips OnChange, and the original
	// is vetoed.
	processed := qtext.Util_Process_Filename(str)
	if !qtext.Util_Is_Valid_Filename(processed) {
		console.Com_Printf("%s", qtext.Util_Invalid_Filename_Msg(v.Name))

		return true
	}

	if processed != str {
		cvar.Cvar_Set(v, processed)
		return true
	}

	return false
}

func logOpen(fullname string) (*os.File, error) {
	templog, err := os.Create(fullname)
	if err != nil {
		fs.FS_CreatePath(fullname)
		templog, err = os.Create(fullname)
	}
	return templog, err
}

func Log_log_f() {
	switch qtext.Cmd_Argc() {
	case 1:
		if autologging {
			console.Com_Printf("Auto console logging is in progress\n")
		} else if Log_IsLogging() {
			console.Com_Printf("Logging to %s\n", logfilename)
		} else {
			console.Com_Printf("Not logging\n")
		}

		return
	case 2:
		if qtext.Q_strcasecmp(qtext.Cmd_Argv(1), "stop") == 0 {
			if autologging {
				Log_AutoLogging_StopMatch()
			} else {
				if Log_IsLogging() {
					Log_Stop()
					console.Com_Printf("Stopped logging to %s\n", logfilename)
				} else {
					console.Com_Printf("Not logging\n")
				}
			}

			return
		}

		if autologging {
			console.Com_Printf("Auto console logging must be stopped first!\n")

			return
		}

		if Log_IsLogging() {
			Log_Stop()
			console.Com_Printf("Stopped logging to %s\n", logfilename)
		}

		logfilename = qtext.Strlcpy(qtext.Cmd_Argv(1), LOG_FILENAME_MAXSIZE-4)
		logfilename = qtext.Util_Process_Filename(logfilename)
		if !qtext.Util_Is_Valid_Filename(logfilename) {
			console.Com_Printf("%s", qtext.Util_Invalid_Filename_Msg("filename"))

			return
		}

		logfilename = qtext.COM_ForceExtension(logfilename, ".log")
		fulllogname := qtext.Va("%s/%s", Log_LogDirectory(), logfilename)
		templog, err := logOpen(fulllogname)
		if err != nil {
			console.Com_Printf("Error: Couldn't open %s\n", logfilename)

			return
		}

		console.Com_Printf("Logging to %s\n", logfilename)
		logfile = templog
		logwriter = bufio.NewWriter(templog)
		console.Con_log = logwriter
	default:
		console.Com_Printf("Usage: %s [filename | stop]\n", qtext.Cmd_Argv(0))

		return
	}
}

func Log_CvarInit() {
	cvar.Cvar_SetCurrentGroup(cvar.CVAR_GROUP_CONSOLE)
	cvar.Cvar_Register(&log_dir)
	cvar.Cvar_Register(&log_readable)

	cvar.Cvar_ResetCurrentGroup()

	cmd.Cmd_AddCommand("log", Log_log_f)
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

func Log_AutoLogging_StopMatch() {
	if !autologging {
		return
	}

	autologging = false
	Log_Stop()
	temp_log_ready = true

	if match_auto_logconsole.Value == 2 {
		Log_AutoLogging_SaveMatch()
	} else {
		console.Com_Printf("Auto console logging completed\n")
	}
}

func Log_AutoLogging_CancelMatch() {
	if !autologging {
		return
	}

	autologging = false
	Log_Stop()
	temp_log_ready = true

	if match_auto_logconsole.Value == 2 {
		if cls.realtime-float64(log_auto_starttime) > float64(match_auto_minlength.Value) {
			Log_AutoLogging_SaveMatch()
		} else {
			console.Com_Printf("Auto console logging cancelled\n")
		}
	} else {
		console.Com_Printf("Auto console logging completed\n")
	}
}

func Log_AutoLogging_StartMatch(logname string) {
	temp_log_ready = false

	if match_auto_logconsole.Value == 0 {
		return
	}

	if Log_IsLogging() {
		if autologging {
			autologging = false
			Log_Stop()
		} else {
			console.Com_Printf("Auto console logging skipped (already logging)\n")
			return
		}
	}

	log_auto_matchname = qtext.Strlcpy(logname, 2*qtext.MAX_OSPATH)

	extendedname := qtext.COM_ForceExtension(qtext.Strlcpy(TEMP_LOG_NAME, qtext.MAX_OSPATH*2), ".log")
	fullname := qtext.Va("%s/%s", MT_TempDirectory(), extendedname)

	templog, err := logOpen(fullname)
	if err != nil {
		console.Com_Printf("Error: Couldn't open %s\n", fullname)
		return
	}

	console.Com_Printf("Auto console logging commenced\n")

	logfile = templog
	logwriter = bufio.NewWriter(templog)
	console.Con_log = logwriter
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

func Log_AutoLogging_SaveMatch() {
	exts := []string{"log"}

	if !temp_log_ready {
		return
	}

	temp_log_ready = false

	dir := Log_LogDirectory()
	tempname := qtext.Va("%s/%s", MT_TempDirectory(), TEMP_LOG_NAME)

	fullsavedname := qtext.Va("%s/%s", dir, log_auto_matchname)
	num := fs.Util_Extend_Filename(fullsavedname, exts)
	if num == -1 {
		console.Com_Printf("Error: no available filenames\n")
		return
	}
	savedname := qtext.Snprintf(2*qtext.MAX_OSPATH, "%s_%03d.log", log_auto_matchname, num)

	fullsavedname = qtext.Va("%s/%s", dir, savedname)

	f, err := os.Open(tempname)
	if err != nil {
		return
	}

	f.Close()

	if err = sys.Sys_rename(tempname, fullsavedname); err != nil {
		fs.FS_CreatePath(fullsavedname)
		err = sys.Sys_rename(tempname, fullsavedname)
	}

	if err == nil {
		console.Com_Printf("Match console log saved to %s\n", savedname)
	}
}
