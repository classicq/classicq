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

package menu

import (
	"fmt"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/render"
	"github.com/classicq/classicq/internal/sys"
)

var windowedResolutions = [...]struct {
	width  uint
	height uint
}{
	{320, 200},
	{320, 240},
	{512, 384},
	{640, 400},
	{640, 480},
	{800, 600},
	{1024, 768},
	{1280, 800},
	{1280, 1024},
	{1440, 900},
	{1600, 1200},
	{1680, 1050},
	{1920, 1080},
	{2560, 1440},
}

var windowedResolutionNames = [...]string{
	"320x200",
	"320x240",
	"512x384",
	"640x400",
	"640x480",
	"800x600",
	"1024x768",
	"1280x800",
	"1280x1024",
	"1440x900",
	"1600x1200",
	"1680x1050",
	"1920x1080",
	"2560x1440",
}

const numWindowedResolutions = uint(len(windowedResolutions))

var videoDisplayTypes = [...]string{
	"Windowed",
	"Fullscreen, native desktop",
	"Fullscreen, custom mode",
}

func (m *Menu) videoCommand() {
	m.enter(stateVideo)

	if render.VideoFullscreen.Float() != 0 {
		if render.VideoMode.String() != "" {
			m.videoType = 2
		} else {
			m.videoType = 1
		}
	} else {
		m.videoType = 0
	}

	m.videoWindowBegin = 0
}

func (m *Menu) drawVideo() {
	var modestring string
	var i uint
	var j uint
	var maxwidth uint
	var bottom uint
	var modelines uint

	if centerMenu.Float() != 0 {
		bottom = 200
	} else {
		bottom = uint(m.height)
	}

	m.drawPic(m.videoTitlePic, (320-216)/2, 4, 216, 24)

	m.print(160-(6*8)-4, 36, "Current mode:")
	if m.renderer.Fullscreen() {
		modestring = fmt.Sprintf("Fullscreen, %dx%d", m.renderer.WindowWidth(), m.renderer.WindowHeight())
	} else {
		modestring = fmt.Sprintf("Windowed, %dx%d", m.renderer.WindowWidth(), m.renderer.WindowHeight())
	}

	m.print(160-(len(modestring)*4), 44, modestring)

	m.print(160-(6*8)-4, 60, "Display type:")
	m.print(160-((len(videoDisplayTypes[m.videoType])*8)/2), 68, videoDisplayTypes[m.videoType])

	modelines = (bottom - 32 - 92) / 8

	if m.videoType == 0 {
		if m.videoWindowCursor >= numWindowedResolutions {
			m.videoWindowCursor = numWindowedResolutions - 1
		}

		if m.videoWindowCursor < m.videoWindowBegin {
			m.videoWindowBegin = m.videoWindowCursor
		} else if m.videoWindowCursor >= modelines+m.videoWindowBegin {
			m.videoWindowBegin = m.videoWindowCursor - modelines + 1
		}

		maxwidth = 0 /* 16 */
		for i = 0; i < numWindowedResolutions; i++ {
			if uint(len(windowedResolutionNames[i])) > maxwidth {
				maxwidth = uint(len(windowedResolutionNames[i]))
			}
		}

		m.print(160-((16*8)/2), 84, "Available modes:")
		for i, j = m.videoWindowBegin, 0; i < numWindowedResolutions && j < modelines; i, j = i+1, j+1 {
			if !m.renderer.Fullscreen() && m.renderer.WindowWidth() == windowedResolutions[i].width && m.renderer.WindowHeight() == windowedResolutions[i].height {
				m.printWhite(160-int((maxwidth*8)/2), 92+int(j)*8, windowedResolutionNames[i])
			} else {
				m.print(160-int((maxwidth*8)/2), 92+int(j)*8, windowedResolutionNames[i])
			}
		}

		m.drawCharacter(160-int((maxwidth*8)/2)-16, 92+int(m.videoWindowCursor-m.videoWindowBegin)*8, 12+(int(sys.CurTime*4)&1))
	}

	m.print(160-(37*4), int(bottom)-24, "Left/right arrows change display type")
	m.print(160-(35*4), int(bottom)-16, "Up/down arrows scroll the mode list")
	m.print(160-(20*4), int(bottom)-8, "Enter selects a mode")
}

func (m *Menu) videoKey(key int) {
	switch key {
	case int(input.KeyBackspace), int(input.KeyEscape):
		if key == int(input.KeyBackspace) {
			m.topMenu = stateNone
		}
		m.leave(stateOptions)

	case int(input.KeyUpArrow):
		m.mixer.StartLocal("misc/menu1.wav")

		if m.videoType == 0 && m.videoWindowCursor != 0 {
			m.videoWindowCursor--
		}
	case int(input.KeyDownArrow):
		m.mixer.StartLocal("misc/menu1.wav")

		if m.videoType == 0 && m.videoWindowCursor < numWindowedResolutions-1 {
			m.videoWindowCursor++
		}

	case int(input.KeyLeftArrow):
		m.mixer.StartLocal("misc/menu1.wav")

		if m.videoType != 0 {
			m.videoType--
		} else {
			m.videoType = 1
		}

	case int(input.KeyRightArrow):
		m.mixer.StartLocal("misc/menu1.wav")

		m.videoType++
		if m.videoType > 1 {
			m.videoType = 0
		}

	case int(input.KeyEnter):
		m.enterSound = true

		if m.videoType == 0 {
			if !(!m.renderer.Fullscreen() && m.renderer.WindowWidth() == windowedResolutions[m.videoWindowCursor].width && m.renderer.WindowHeight() == windowedResolutions[m.videoWindowCursor].height) {
				render.VideoWidth.SetFloat(float32(windowedResolutions[m.videoWindowCursor].width))
				render.VideoHeight.SetFloat(float32(windowedResolutions[m.videoWindowCursor].height))
				render.VideoFullscreen.SetFloat(0)
				cmd.AddText("vid_restart\n")
			}
		} else if m.videoType == 1 {
			render.VideoFullscreen.SetFloat(1)
			render.VideoMode.Set("")
			cmd.AddText("vid_restart\n")
		}
	}
}
