// Copyright (C) 1996-1997 Id Software, Inc.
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
// See the GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program; if not, write to the Free Software
// Foundation, Inc., 59 Temple Place - Suite 330, Boston, MA  02111-1307, USA.

package host

import (
	"fmt"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/dump"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// Frame runs one frame, dt seconds after the last one: the keys, the client
// and the screen. A host error inside it gives up the rest of the frame.
func Frame(dt float64) {
	defer func() {
		// something bad happened, or the server disconnected
		if r := recover(); r != nil {
			if _, ok := r.(qerr.Abort); !ok {
				panic(r)
			}
		}
	}()

	sys.Rand()

	sys.CurTime += dt

	if !cl.BeginFrame(dt) {
		return
	}

	focusChanged := renderer.FocusChanged()

	menus.Frame()

	var key input.Key
	var down bool
	for renderer.KeyEvent(&key, &down) {
		scr.KeyEvent(key, down)
	}

	if focusChanged {
		scr.ClearKeyStates()
	}

	cl.Update()

	// update video
	if scr.Update() {
		autoShot()
	}

	cl.EndFrame()
}

// RunDump runs the frames of a -dump run on its fixed clock: one to start
// the demo from the command line, then on until the demo is over.
func RunDump() {
	dt := dump.FrameTime()

	Frame(dt)
	for frames := 0; cl.Session.DemoPlayback && frames < 1000000; frames++ {
		Frame(dt)
	}
}

var autoShotFrames int
var autoShotAt = -1

// autoShot is the hook of the screenshot scripts: -autoshot [frame] takes a
// screenshot at that frame, the 60th by default, and quits ten frames later.
func autoShot() {
	if autoShotAt == -1 {
		parm := sys.Param("-autoshot")
		autoShotAt = 0
		if parm != 0 {
			autoShotAt = 60
			if parm+1 < len(sys.Args()) && qtext.At(sys.Args()[parm+1], 0) != '-' && qtext.At(sys.Args()[parm+1], 0) != '+' {
				autoShotAt = max(10, qtext.ParseInt(sys.Args()[parm+1]))
			}
		}
	}
	if autoShotAt != 0 {
		autoShotFrames++
		// -testrestart exercises vid_restart mid-run
		if sys.Param("-testrestart") != 0 {
			if autoShotFrames == 150 {
				cmd.AddText("menu_video\n")
			}
			if autoShotFrames == 200 {
				cmd.AddText("vid_fullscreen 0\nvid_width 1280\nvid_height 720\nvid_restart\n")
			}
			if autoShotFrames == 300 {
				cmd.AddText("vid_fullscreen 1\nvid_mode \"\"\nvid_restart\n")
			}
			if autoShotFrames == 380 {
				cmd.AddText("vid_fullscreen 0\nvid_width 1600\nvid_height 900\nvid_restart\n")
			}
		}
		// -autoshotstep K: ten screenshots, K frames apart
		if autoShotFrames >= autoShotAt {
			step := 0
			if parm := sys.Param("-autoshotstep"); parm != 0 && parm+1 < len(sys.Args()) {
				step = max(1, qtext.ParseInt(sys.Args()[parm+1]))
			}
			if step != 0 {
				if (autoShotFrames-autoShotAt)%step == 0 && autoShotFrames < autoShotAt+10*step {
					cmd.AddText(fmt.Sprintf("screenshot autoshot_%d\n", autoShotFrames))
				}
				if autoShotFrames == autoShotAt+10*step {
					Quit()
				}
			} else {
				if autoShotFrames == autoShotAt {
					cmd.AddText("screenshot autoshot\n")
				}
				if autoShotFrames == autoShotAt+10 {
					Quit()
				}
			}
		}
	}
}
