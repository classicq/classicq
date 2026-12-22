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
	"fmt"
	"runtime"
	"time"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/qtext"
)

var (
	movieFPS       = cvar.Var{Name: "demo_capture_fps", Default: "30.0"}
	movieDir       = cvar.Var{Name: "demo_capture_dir", Default: "capture"}
	movieSteadyCam = cvar.Var{Name: "demo_capture_steadycam", Default: "0"}
)

func (c *Client) movieCapturing() bool {
	return c.Session.DemoPlayback && !c.Session.timeDemo && c.capturing
}

func (c *Client) movieStart(at float64) {
	c.movieStartDate = time.Now()
	c.movieFirstFrame, c.capturing = true, true
	c.movieLen = at
	c.movieStartTime = c.Session.RealTime

	c.movieFrameCount = 0
	c.imageExt = "tga"
}

func (c *Client) movieStop() {
	c.capturing = false
	console.Printf("Captured %d frames (%.2fs).\n", c.movieFrameCount, float32(c.Session.RealTime-c.movieStartTime))
}

func (c *Client) demoCaptureCommand() {
	usage := fmt.Sprintf("Usage: %s <start time | stop>\n", qtext.Argv(0))
	argc := qtext.Argc()
	if argc != 2 && argc != 3 {
		console.Printf("%s", usage)
		return
	}
	if argc == 2 {
		if qtext.CompareFoldN("stop", qtext.Argv(1), 4) != 0 {
			console.Printf("%s", usage)
		} else if c.movieCapturing() {
			c.movieStop()
		} else {
			console.Printf("%s : Not capturing\n", qtext.Argv(0))
		}
		return
	}
	if qtext.CompareFoldN("start", qtext.Argv(1), 5) != 0 {
		console.Printf("%s", usage)
		return
	} else if c.movieCapturing() {
		console.Printf("%s : Already capturing\n", qtext.Argv(0))
		return
	}
	if !c.Session.DemoPlayback || c.Session.timeDemo {
		console.Printf("%s : Must be playing a demo to capture\n", qtext.Argv(0))
		return
	}
	at := float64(qtext.ParseFloat(qtext.Argv(2)))
	if at <= 0 {
		console.Printf("%s : Time argument must be positive\n", qtext.Argv(0))
		return
	}
	c.movieStart(at)
}

// RegisterMovie registers the variables and the command of demo capture.
func (c *Client) RegisterMovie() {
	movieDir.OnChange = c.movieDirChanged

	cvar.SetGroup(cvar.GroupDemo)
	cvar.Register(&movieFPS)
	cvar.Register(&movieDir)
	cvar.Register(&movieSteadyCam)

	cvar.ResetGroup()

	cmd.AddCommand("demo_capture", c.demoCaptureCommand)
}

func movieStartFrame() float64 {
	at := 1 / 30.0
	if movieFPS.Float() > 0 {
		at = 1.0 / float64(movieFPS.Float())
	}
	return qtext.Bound(1.0/1000, at, 1.0)
}

func (c *Client) movieFinishFrame() {
	if !c.movieCapturing() {
		return
	}

	// latch here, the real time is not valid yet when capture starts from the command line
	if c.movieFirstFrame {
		c.movieStartTime = c.Session.RealTime
		c.movieFirstFrame = false
	}

	// Windows prints the calendar date, the others print the raw struct tm
	// fields: month from 0 and years since 1900
	day, month, year := c.movieStartDate.Day(), int(c.movieStartDate.Month()), c.movieStartDate.Year()
	if runtime.GOOS != "windows" {
		month--
		year -= 1900
	}
	fname := qtext.Snprintf(128, "%s/capture_%02d-%02d-%04d_%02d-%02d-%02d/shot-%06d.%s",
		movieDir.String(), day, month, year,
		c.movieStartDate.Hour(), c.movieStartDate.Minute(), c.movieStartDate.Second(), c.movieFrameCount, c.imageExt)
	c.host.Screenshot(fname)
	c.movieFrameCount++
	// movieLen is demo time; the wall clock runs slower than the demo while writing frames
	if float64(c.movieFrameCount)*movieStartFrame() >= c.movieLen {
		c.movieStop()
	}
}

func (c *Client) movieDirChanged(v *cvar.Var, str string) bool {
	if c.movieCapturing() {
		console.Printf("Cannot change demo_capture_dir whilst capturing.  Use 'demo_capture stop' to cease capturing first.\n")
		return true
	} else if len(str) > 31 {
		console.Printf("demo_capture_dir can only contain a maximum of 31 characters\n")
		return true
	}

	// C cleans the incoming string in place; here the cleaned value goes
	// in through a nested Set, which skips OnChange, and the original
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
