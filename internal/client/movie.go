// Copyright (C) 2001-2002 A Nourai
// SPDX-License-Identifier: GPL-2.0-or-later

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

// movie saves the frames of a demo as numbered screenshots.
type movie struct {
	session *Session
	host    Host

	started    bool
	firstFrame bool
	startTime  float64
	length     float64
	frames     int
	ext        string // 3 chars
	startDate  time.Time
}

func (m *movie) capturing() bool {
	return m.session.DemoPlayback && !m.session.timeDemo && m.started
}

func (m *movie) start(at float64) {
	m.startDate = time.Now()
	m.firstFrame, m.started = true, true
	m.length = at
	m.startTime = m.session.RealTime

	m.frames = 0
	m.ext = "tga"
}

func (m *movie) stop() {
	m.started = false
	console.Printf("Captured %d frames (%.2fs).\n", m.frames, float32(m.session.RealTime-m.startTime))
}

func (m *movie) command() {
	usage := fmt.Sprintf("Usage: %s <start time | stop>\n", qtext.Argv(0))
	argc := qtext.Argc()
	if argc != 2 && argc != 3 {
		console.Printf("%s", usage)
		return
	}
	if argc == 2 {
		if qtext.CompareFoldN("stop", qtext.Argv(1), 4) != 0 {
			console.Printf("%s", usage)
		} else if m.capturing() {
			m.stop()
		} else {
			console.Printf("%s : Not capturing\n", qtext.Argv(0))
		}
		return
	}
	if qtext.CompareFoldN("start", qtext.Argv(1), 5) != 0 {
		console.Printf("%s", usage)
		return
	} else if m.capturing() {
		console.Printf("%s : Already capturing\n", qtext.Argv(0))
		return
	}
	if !m.session.DemoPlayback || m.session.timeDemo {
		console.Printf("%s : Must be playing a demo to capture\n", qtext.Argv(0))
		return
	}
	at := float64(qtext.ParseFloat(qtext.Argv(2)))
	if at <= 0 {
		console.Printf("%s : Time argument must be positive\n", qtext.Argv(0))
		return
	}
	m.start(at)
}

// RegisterMovie registers the variables and the command of demo capture.
func (c *Client) RegisterMovie() {
	movieDir.OnChange = c.movie.dirChanged

	cvar.SetGroup(cvar.GroupDemo)
	cvar.Register(&movieFPS)
	cvar.Register(&movieDir)
	cvar.Register(&movieSteadyCam)

	cvar.ResetGroup()

	cmd.AddCommand("demo_capture", c.movie.command)
}

func movieStartFrame() float64 {
	at := 1 / 30.0
	if movieFPS.Float() > 0 {
		at = 1.0 / float64(movieFPS.Float())
	}
	return qtext.Bound(1.0/1000, at, 1.0)
}

func (m *movie) finishFrame() {
	if !m.capturing() {
		return
	}

	// latch here, the real time is not valid yet when capture starts from the command line
	if m.firstFrame {
		m.startTime = m.session.RealTime
		m.firstFrame = false
	}

	// Windows prints the calendar date, the others print the raw struct tm
	// fields: month from 0 and years since 1900
	day, month, year := m.startDate.Day(), int(m.startDate.Month()), m.startDate.Year()
	if runtime.GOOS != "windows" {
		month--
		year -= 1900
	}
	fname := qtext.Snprintf(128, "%s/capture_%02d-%02d-%04d_%02d-%02d-%02d/shot-%06d.%s",
		movieDir.String(), day, month, year,
		m.startDate.Hour(), m.startDate.Minute(), m.startDate.Second(), m.frames, m.ext)
	m.host.Screenshot(fname)
	m.frames++
	// length is demo time. The wall clock runs slower than the demo while writing frames.
	if float64(m.frames)*movieStartFrame() >= m.length {
		m.stop()
	}
}

func (m *movie) dirChanged(v *cvar.Var, str string) bool {
	if m.capturing() {
		console.Printf("Cannot change demo_capture_dir whilst capturing.  Use 'demo_capture stop' to cease capturing first.\n")
		return true
	} else if len(str) > 31 {
		console.Printf("demo_capture_dir can only contain a maximum of 31 characters\n")
		return true
	}

	// The cleaned value goes in through a nested Set that skips OnChange,
	// and the original is vetoed.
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
