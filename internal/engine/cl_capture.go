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
	"fmt"
	"runtime"
	"time"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/qtext"
)

// cl_capture.c: demo capture as a numbered series of screenshots

var (
	movie_fps       = cvar.Var{Name: "demo_capture_fps", Default: "30.0"}
	movie_dir       = cvar.Var{Name: "demo_capture_dir", Default: "capture"}
	movie_steadycam = cvar.Var{Name: "demo_capture_steadycam", Default: "0"}
)

func (c *Client) Movie_IsCapturing() bool {
	return c.cls.demoplayback && !c.cls.timedemo && c.movie_is_capturing
}

func (c *Client) Movie_Start(_time float64) {
	c.movie_start_date = time.Now()
	c.movie_first_frame, c.movie_is_capturing = true, true
	c.movie_len = _time
	c.movie_start_time = c.cls.realtime

	c.movie_frame_count = 0
	c.image_ext = "tga"
}

func (c *Client) Movie_Stop() {
	c.movie_is_capturing = false
	console.Printf("Captured %d frames (%.2fs).\n", c.movie_frame_count, float32(c.cls.realtime-c.movie_start_time))
}

func (c *Client) Movie_Demo_Capture_f() {
	error_ := fmt.Sprintf("Usage: %s <start time | stop>\n", qtext.Argv(0))
	argc := qtext.Argc()
	if argc != 2 && argc != 3 {
		console.Printf("%s", error_)
		return
	}
	if argc == 2 {
		if qtext.CompareFoldN("stop", qtext.Argv(1), 4) != 0 {
			console.Printf("%s", error_)
		} else if c.Movie_IsCapturing() {
			c.Movie_Stop()
		} else {
			console.Printf("%s : Not capturing\n", qtext.Argv(0))
		}
		return
	}
	if qtext.CompareFoldN("start", qtext.Argv(1), 5) != 0 {
		console.Printf("%s", error_)
		return
	} else if c.Movie_IsCapturing() {
		console.Printf("%s : Already capturing\n", qtext.Argv(0))
		return
	}
	if !c.cls.demoplayback || c.cls.timedemo {
		console.Printf("%s : Must be playing a demo to capture\n", qtext.Argv(0))
		return
	}
	time_ := float64(qtext.ParseFloat(qtext.Argv(2)))
	if time_ <= 0 {
		console.Printf("%s : Time argument must be positive\n", qtext.Argv(0))
		return
	}
	c.Movie_Start(time_)
}

func (c *Client) Movie_CvarInit() {
	movie_dir.OnChange = c.OnChange_movie_dir

	cvar.SetGroup(cvar.GroupDemo)
	cvar.Register(&movie_fps)
	cvar.Register(&movie_dir)
	cvar.Register(&movie_steadycam)

	cvar.ResetGroup()

	cmd.AddCommand("demo_capture", c.Movie_Demo_Capture_f)
}

func Movie_StartFrame() float64 {
	time_ := 1 / 30.0
	if movie_fps.Float() > 0 {
		time_ = 1.0 / float64(movie_fps.Float())
	}
	return qtext.Bound(1.0/1000, time_, 1.0)
}

func (c *Client) Movie_FinishFrame() {
	if !c.Movie_IsCapturing() {
		return
	}

	// latch here, cls.realtime is not valid yet when capture starts from the command line
	if c.movie_first_frame {
		c.movie_start_time = c.cls.realtime
		c.movie_first_frame = false
	}

	// Windows prints the calendar date, the others print the raw struct tm
	// fields: month from 0 and years since 1900
	day, month, year := c.movie_start_date.Day(), int(c.movie_start_date.Month()), c.movie_start_date.Year()
	if runtime.GOOS != "windows" {
		month--
		year -= 1900
	}
	fname := qtext.Snprintf(128, "%s/capture_%02d-%02d-%04d_%02d-%02d-%02d/shot-%06d.%s",
		movie_dir.String(), day, month, year,
		c.movie_start_date.Hour(), c.movie_start_date.Minute(), c.movie_start_date.Second(), c.movie_frame_count, c.image_ext)
	c.host.Screenshot(fname)
	c.movie_frame_count++
	// movie_len is demo time; the wall clock runs slower than the demo while writing frames
	if float64(c.movie_frame_count)*Movie_StartFrame() >= c.movie_len {
		c.Movie_Stop()
	}
}

func (c *Client) OnChange_movie_dir(v *cvar.Var, str string) bool {
	if c.Movie_IsCapturing() {
		console.Printf("Cannot change demo_capture_dir whilst capturing.  Use 'demo_capture stop' to cease capturing first.\n")
		return true
	} else if len(str) > 31 {
		console.Printf("demo_capture_dir can only contain a maximum of 31 characters\n")
		return true
	}

	// C cleans the incoming string in place; here the cleaned value goes
	// in through a nested Cvar_Set, which skips OnChange, and the original
	// is vetoed.
	processed := qtext.CleanFileName(str)
	if !qtext.ValidFileName(processed) {
		console.Printf("%s", qtext.InvalidFileNameMsg("demo_capture_dir"))
		return true
	}

	if processed != str {
		v.Set(processed)
		return true
	}

	return false
}
