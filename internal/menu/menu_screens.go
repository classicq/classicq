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
	"math"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
	"github.com/classicq/classicq/internal/sound"
	"github.com/classicq/classicq/internal/sys"
	"github.com/classicq/classicq/internal/version"
)

//=============================================================================
/* SINGLE PLAYER MENU */

func (m *Menu) singlePlayerCommand() {
	m.enter(stateSinglePlayer)
}

func (m *Menu) drawSinglePlayer() {
	m.drawPic(m.plaquePic, 16, 4, 32, 144)
	m.drawPic(m.singleTitlePic, (320-128)/2, 4, 128, 24)

	m.drawTextBox(60, 10*8, 23, 4)
	m.printWhite(100, 12*8, "classicQ is for")
	m.printWhite(88, 13*8, "Internet play only")
}

func (m *Menu) singlePlayerKey(key int) {
	switch key {
	case int(input.KeyBackspace), int(input.KeyEscape), int(input.KeyEnter):
		if key == int(input.KeyBackspace) {
			m.topMenu = stateNone
		}
		m.leave(stateMain)
	}
}

//=============================================================================
/* MULTIPLAYER MENU */

func (m *Menu) multiplayerCommand() {
	m.enter(stateMultiplayer)
}

func (m *Menu) openBrowser() {
	input.KeyDest = input.DestGame
	m.state = stateNone
	m.renderer.SetMouseGrab(1)
	m.browser.Activate()
}

func (m *Menu) drawMultiplayer() {
	m.drawPic(m.plaquePic, 16, 4, 32, 144)
	m.drawPic(m.multiTitlePic, (320-216)/2, 4, 216, 24)

	m.drawPage(m.multiplayerPage)
}

//=============================================================================
/* DEMO MENU */

const maxDemoName = qtext.MaxOSPath
const maxDemoFiles = 2048
const demoMaxLines = 17

type entryType int

const (
	entryFile entryType = iota
	entryDir
	entryUp
	entryMessage
)

type demoSortType int

const (
	sortByName demoSortType = iota
	sortBySize
	sortByTime
)

type dirEntry struct {
	kind entryType
	name string // "" is C's null pointer
	size int
	time time.Time
}

func (m *Menu) compareDemos(d1, d2 *dirEntry) int {
	var retval int
	var sign int

	if retval = int(d2.kind - d1.kind); retval != 0 || d1.kind > entryDir {
		return retval
	}

	if d1.kind == entryDir {
		return qtext.CompareFold(d1.name, d2.name)
	}

	if m.demoReverse {
		sign = -1
	} else {
		sign = 1
	}

	switch m.demoSort {
	case sortByName:
		return sign * qtext.CompareFold(d1.name, d2.name)
	case sortBySize:
		return sign * (d1.size - d2.size)
	case sortByTime:
		return -sign * d1.time.Compare(d2.time)
	default:
		sys.Fatalf("Demo_SortCompare: unknown demo_sorttype (%d)", m.demoSort)
		return 0
	}
}

func (m *Menu) sortDemos() {
	var i int

	m.lastDemoTime = 0

	for i = 0; i < m.demoCount; i++ {
		m.demoList[i] = &m.demoData[i]
	}

	sort.Slice(m.demoList[:m.demoCount], func(a, b int) bool {
		return m.compareDemos(m.demoList[a], m.demoList[b]) < 0
	})
}

func (m *Menu) positionDemoCursor() {
	var i int

	m.lastDemoTime = 0
	m.demoBase = 0
	m.demoCursor = 0

	if m.demoPrev != "" {
		for i = 0; i < m.demoCount; i++ {
			if m.demoList[i].name == m.demoPrev {
				m.demoCursor = i
				if m.demoCursor >= demoMaxLines {
					m.demoBase += m.demoCursor - (demoMaxLines - 1)
					m.demoCursor = demoMaxLines - 1
				}
				break
			}
		}
	}
	m.demoPrev = ""
}

// the Win32 scan also lists qwz and reads nFileSizeLow; the POSIX scan uses stat
func isDemoExtension(ext string) bool {
	if qtext.CompareFold(ext, ".qwd") == 0 || qtext.CompareFold(ext, ".mvd") == 0 {
		return true
	}
	return runtime.GOOS == "windows" && qtext.CompareFold(ext, ".qwz") == 0
}

func demoFileSize(size int64) int {
	if runtime.GOOS == "windows" {
		return int(uint32(size))
	}
	return int(size)
}

// one directory scan of Demo_ReadDirectory; the shipped data path dedupes by name
func (m *Menu) scanDemoDirectory(base string, dedupe bool) {
	var i, size int
	var kind entryType
	var t time.Time
	var name string

	entries, err := os.ReadDir(base + m.demoDir)
	if err != nil {
		return
	}

	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}

		if info.IsDir() {
			kind = entryDir
			size = 0
			t = time.Time{}
		} else {
			i = len(e.Name())
			if i < 5 || !isDemoExtension(e.Name()[i-4:]) {
				continue
			}
			kind = entryFile
			size = demoFileSize(info.Size())
			t = info.ModTime()
		}

		name = qtext.Truncate(e.Name(), maxDemoName)

		if dedupe {
			dup := false
			for j := 0; j < m.demoCount; j++ {
				if m.demoData[j].name != "" && m.demoData[j].name == name {
					dup = true
					break
				}
			}
			if dup {
				continue
			}
		}

		if m.demoCount == maxDemoFiles {
			break
		}

		m.demoData[m.demoCount].name = name
		m.demoData[m.demoCount].kind = kind
		m.demoData[m.demoCount].size = size
		m.demoData[m.demoCount].time = t
		m.demoCount++
	}
}

func (m *Menu) readDemoDirectory() {
	var i int

	m.demoCount = 0
	m.demoBase = 0
	m.demoCursor = 0

	for i = 0; i < maxDemoFiles; i++ {
		m.demoData[i].name = ""
	}

	if m.demoDir != "" {
		m.demoData[0].name = ".."
		m.demoData[0].kind = entryUp
		m.demoCount = 1
	}

	m.scanDemoDirectory(fs.BaseDir, false)

	// scan ro_data_path for shipped demos, dedupe by name
	if fs.ReadOnlyDir != "" && fs.ReadOnlyDir != fs.BaseDir {
		m.scanDemoDirectory(fs.ReadOnlyDir, true)
	}

	if m.demoCount == 0 {
		m.demoData[0].name = "[ no files ]"
		m.demoData[0].kind = entryMessage
		m.demoCount = 1
	}

	m.sortDemos()
	m.positionDemoCursor()
}

func (m *Menu) demosCommand() {
	var s string

	m.enter(stateDemos)

	if !m.demoDirInit {
		m.demoDirInit = true
		if client.DemoDir.String() != "" {
			s = client.DemoDir.String()
			for s != "" && (s[0] == '/' || s[0] == '\\') {
				s = s[1:]
			}
			if s != "" {
				m.demoDir = "/"
				m.demoDir = qtext.Append(m.demoDir, s, qtext.MaxOSPath)

				for m.demoDir[len(m.demoDir)-1] == '/' || m.demoDir[len(m.demoDir)-1] == '\\' {
					m.demoDir = m.demoDir[:len(m.demoDir)-1]
				}
			}
		} else {
			m.demoDir = "/qw"
		}
	}

	m.readDemoDirectory()
}

func formatDemoSize(t string) string {
	b := []byte(t)

	for i := range b {
		if b[i] >= '0' && b[i] <= '9' {
			b[i] = b[i] - '0' + 18
		} else {
			b[i] |= 128
		}
	}
	return string(b)
}

const demoNameWidth = 29

func (m *Menu) drawDemos() {
	var i, y int
	var d *dirEntry
	var demoname, demosize string

	var nameScroll string
	var demoindex, scrollIndex int
	var frac, stamp, elapsed float32

	m.print(140, 8, "DEMOS")
	if m.demoDir != "" {
		nameScroll = qtext.Truncate(m.demoDir, 38+1)
	} else {
		nameScroll = "/"
	}
	m.printWhite(16, 16, nameScroll)
	m.print(8, 24, "\x1d\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1f \x1d\x1e\x1e\x1e\x1e\x1e\x1f")

	for i = 0; i < m.demoCount-m.demoBase && i < demoMaxLines; i++ {
		d = m.demoList[m.demoBase+i]
		y = 32 + 8*i
		demoname = qtext.Truncate(d.name, demoNameWidth)

		switch d.kind {
		case entryFile:
			m.print(24, y, demoname)
			if d.size > 99999*1024 {
				demosize = qtext.Snprintf(36-demoNameWidth, "%5dM", d.size>>20)
			} else {
				demosize = qtext.Snprintf(36-demoNameWidth, "%5dK", d.size>>10)
			}
			demosize = formatDemoSize(demosize)
			m.printWhite(24+8*demoNameWidth, y, demosize)
		case entryDir:
			m.printWhite(24, y, demoname)
			m.printWhite(24+8*demoNameWidth, y, "folder")
		case entryUp:
			m.printWhite(24, y, demoname)
			m.printWhite(24+8*demoNameWidth, y, "    up")
		case entryMessage:
			m.print(24, y, demoname)
		default:
			sys.Fatalf("M_Demos_Draw: unknown d->type (%d)", d.kind)
		}
	}

	m.drawCharacter(8, 32+m.demoCursor*8, 12+(int(sys.CurTime*4)&1))

	demoindex = m.demoBase + m.demoCursor
	if m.demoList[demoindex].kind == entryFile {
		stamp = float32(sys.Seconds())
		if m.lastDemoTime == 0 || m.lastDemoIndex != demoindex {
			m.lastDemoIndex = demoindex
			m.lastDemoTime = stamp
			frac = 0
			scrollIndex = 0
			m.lastDemoName = qtext.Snprintf(maxDemoName+7, "%s  ***  ", m.demoList[demoindex].name)
			m.lastDemoLength = len(m.lastDemoName)
		} else {

			elapsed = float32(3.5 * math.Max(float64(stamp-m.lastDemoTime)-0.75, 0))
			scrollIndex = int(elapsed)
			frac = qtext.Bound(0, elapsed-float32(scrollIndex), 1)
			scrollIndex = scrollIndex % m.lastDemoLength
		}

		if m.lastDemoLength <= 38+7 {
			nameScroll = qtext.Truncate(m.demoList[demoindex].name, 38+1)
			m.printWhite(160-len(nameScroll)*4, 40+8*demoMaxLines, nameScroll)
		} else {
			b := make([]byte, 38)
			for i = 0; i < 38; i++ {
				b[i] = m.lastDemoName[(scrollIndex+i)%m.lastDemoLength]
			}
			nameScroll = string(b)
			m.printWhite(12-int(8*frac), 40+8*demoMaxLines, nameScroll)
		}
	} else {
		m.lastDemoTime = 0
	}

}

func (m *Menu) demosKey(key int) {
	var sortTarget demoSortType

	switch key {
	case int(input.KeyBackspace), int(input.KeyEscape):
		if key == int(input.KeyBackspace) {
			m.topMenu = stateNone
		}
		m.demoPrev = qtext.Truncate(m.demoList[m.demoCursor+m.demoBase].name, maxDemoName)
		m.leave(stateMultiplayer)

	case int(input.KeyUpArrow):
		m.mixer.StartLocal("misc/menu1.wav")
		if m.demoCursor > 0 {
			m.demoCursor--
		} else if m.demoBase > 0 {
			m.demoBase--
		}

	case int(input.KeyDownArrow):
		m.mixer.StartLocal("misc/menu1.wav")
		if m.demoCursor+m.demoBase < m.demoCount-1 {
			if m.demoCursor < demoMaxLines-1 {
				m.demoCursor++
			} else {
				m.demoBase++
			}
		}

	case int(input.KeyHome):
		m.mixer.StartLocal("misc/menu1.wav")
		m.demoCursor = 0
		m.demoBase = 0

	case int(input.KeyEnd):
		m.mixer.StartLocal("misc/menu1.wav")
		if m.demoCount > demoMaxLines {
			m.demoCursor = demoMaxLines - 1
			m.demoBase = m.demoCount - m.demoCursor - 1
		} else {
			m.demoBase = 0
			m.demoCursor = m.demoCount - 1
		}

	case int(input.KeyPgUp):
		m.mixer.StartLocal("misc/menu1.wav")
		m.demoCursor -= demoMaxLines - 1
		if m.demoCursor < 0 {
			m.demoBase += m.demoCursor
			if m.demoBase < 0 {
				m.demoBase = 0
			}
			m.demoCursor = 0
		}

	case int(input.KeyPgDn):
		m.mixer.StartLocal("misc/menu1.wav")
		m.demoCursor += demoMaxLines - 1
		if m.demoBase+m.demoCursor >= m.demoCount {
			m.demoCursor = m.demoCount - m.demoBase - 1
		}
		if m.demoCursor >= demoMaxLines {
			m.demoBase += m.demoCursor - (demoMaxLines - 1)
			m.demoCursor = demoMaxLines - 1
			if m.demoBase+m.demoCursor >= m.demoCount {
				m.demoBase = m.demoCount - m.demoCursor - 1
			}
		}

	case int(input.KeyEnter):
		if m.demoCount == 0 || m.demoList[m.demoBase+m.demoCursor].kind == entryMessage {
			break
		}

		if m.demoList[m.demoBase+m.demoCursor].kind != entryFile {
			if m.demoList[m.demoBase+m.demoCursor].kind == entryUp {
				if p := strings.LastIndexByte(m.demoDir, '/'); p != -1 {
					m.demoPrev = qtext.Truncate(m.demoDir[p+1:], maxDemoName)
					m.demoDir = m.demoDir[:p]
				}
			} else {
				m.demoDir = qtext.Append(m.demoDir, "/", qtext.MaxOSPath)
				m.demoDir = qtext.Append(m.demoDir, m.demoList[m.demoBase+m.demoCursor].name, qtext.MaxOSPath)
			}
			m.demoCursor = 0
			m.readDemoDirectory()
		} else {
			input.KeyDest = input.DestGame
			m.state = stateNone
			m.renderer.SetMouseGrab(1)
			if input.Down(input.KeyCtrl) {
				cmd.AddText(fmt.Sprintf("timedemo \"..%s/%s\"\n", m.demoDir, m.demoList[m.demoCursor+m.demoBase].name))
			} else {
				cmd.AddText(fmt.Sprintf("playdemo \"..%s/%s\"\n", m.demoDir, m.demoList[m.demoCursor+m.demoBase].name))
			}
			m.demoPrev = qtext.Truncate(m.demoList[m.demoBase+m.demoCursor].name, maxDemoName)
		}

	case 'n', 's', 't':
		if !input.Down(input.KeyCtrl) {
			break
		}

		if key == 'n' {
			sortTarget = sortByName
		} else if key == 's' {
			sortTarget = sortBySize
		} else {
			sortTarget = sortByTime
		}
		if m.demoSort == sortTarget {
			m.demoReverse = !m.demoReverse
		} else {
			m.demoSort = sortTarget
			m.demoReverse = false
		}
		m.demoPrev = qtext.Truncate(m.demoList[m.demoCursor+m.demoBase].name, maxDemoName)
		m.sortDemos()
		m.positionDemoCursor()

	case int(input.KeySpace):
		m.demoPrev = qtext.Truncate(m.demoList[m.demoCursor+m.demoBase].name, maxDemoName)
		m.readDemoDirectory()
	}
}

//=============================================================================
/* SETUP MENU */

var setupCursorTable = []int{40, 64, 88, 112, 136, 172}

const numSetupCommands = 6

func (m *Menu) setupCommand() {
	m.enter(stateSetup)
	m.setupName = qtext.Truncate(client.Name.String(), 16)
	m.setupTeam = qtext.Truncate(client.Team.String(), 16)
	{
		src := client.NameShort.String()
		for src != "" && src[0] == ' ' {
			src = src[1:]
		}
		m.setupNameShort = qtext.Truncate(src, 16)
		if len(m.setupNameShort) > 3 {
			m.setupNameShort = m.setupNameShort[:3]
		}
	}
	m.setupTop = int(client.TopColor.Float())
	m.setupBottom = int(client.BottomColor.Float())
}

func (m *Menu) drawSetup() {
	m.drawPic(m.plaquePic, 16, 4, 32, 144)
	m.drawPic(m.multiTitlePic, (320-216)/2, 4, 216, 24)

	m.print(64, 40, "Your name")
	m.drawTextBox(160, 32, 16, 1)
	m.printWhite(168, 40, m.setupName)

	m.print(64, 64, "Your team")
	m.drawTextBox(160, 56, 16, 1)
	m.printWhite(168, 64, m.setupTeam)

	m.print(64, 88, "Short name")
	m.drawTextBox(160, 80, 16, 1)
	m.printWhite(168, 88, m.setupNameShort)

	m.print(64, 112, "Shirt color")
	m.print(64, 136, "Pants color")

	m.drawTextBox(64, 172-8, 14, 1)
	m.print(72, 172, "Accept Changes")

	m.drawPic(m.bigBoxPic, 160, 96, 72, 72)

	{
		plyr := m.renderer.TranslatedMenuPlayer(m.setupTop*16, m.setupBottom*16)

		if plyr != nil {
			m.drawPic(plyr, 174, 106, 44, 52)
		} else {
			// no menuplyr.lmp - fall back to colour swatches
			m.fill(172, 104, 48, 28, 16*m.setupTop+8)
			m.fill(172, 132, 48, 28, 16*m.setupBottom+8)
		}
	}

	m.drawCharacter(56, setupCursorTable[m.setupCursor], 12+(int(sys.CurTime*4)&1))

	if m.setupCursor == 0 {
		m.drawCharacter(168+8*len(m.setupName), setupCursorTable[m.setupCursor], 10+(int(sys.CurTime*4)&1))
	}

	if m.setupCursor == 1 {
		m.drawCharacter(168+8*len(m.setupTeam), setupCursorTable[m.setupCursor], 10+(int(sys.CurTime*4)&1))
	}

	if m.setupCursor == 2 {
		m.drawCharacter(168+8*len(m.setupNameShort), setupCursorTable[m.setupCursor], 10+(int(sys.CurTime*4)&1))
	}
}

func (m *Menu) setupKey(k int) {
	var l int

	switch k {
	case int(input.KeyEscape):
		m.leave(stateMultiplayer)

	case int(input.KeyUpArrow):
		m.mixer.StartLocal("misc/menu1.wav")
		m.setupCursor--
		if m.setupCursor < 0 {
			m.setupCursor = numSetupCommands - 1
		}

	case int(input.KeyDownArrow):
		m.mixer.StartLocal("misc/menu1.wav")
		m.setupCursor++
		if m.setupCursor >= numSetupCommands {
			m.setupCursor = 0
		}

	case int(input.KeyHome):
		m.mixer.StartLocal("misc/menu1.wav")
		m.setupCursor = 0

	case int(input.KeyEnd):
		m.mixer.StartLocal("misc/menu1.wav")
		m.setupCursor = numSetupCommands - 1

	case int(input.KeyLeftArrow):
		if m.setupCursor < 3 || m.setupCursor > 4 {
			return
		}
		m.mixer.StartLocal("misc/menu3.wav")
		if m.setupCursor == 3 {
			m.setupTop = m.setupTop - 1
		}
		if m.setupCursor == 4 {
			m.setupBottom = m.setupBottom - 1
		}
	case int(input.KeyRightArrow):
		if m.setupCursor < 3 || m.setupCursor > 4 {
			return
		}
		m.mixer.StartLocal("misc/menu3.wav")
		if m.setupCursor == 3 {
			m.setupTop = m.setupTop + 1
		}
		if m.setupCursor == 4 {
			m.setupBottom = m.setupBottom + 1
		}

	case int(input.KeyEnter):
		client.Name.Set(m.setupName)
		client.Team.Set(m.setupTeam)
		client.NameShort.Set(fmt.Sprintf("%3s", m.setupNameShort))
		client.TopColor.Set(fmt.Sprintf("%d", m.setupTop))
		client.BottomColor.Set(fmt.Sprintf("%d", m.setupBottom))
		m.enterSound = true
		m.multiplayerCommand()

	case int(input.KeyBackspace):
		if m.setupCursor == 0 {
			if len(m.setupName) != 0 {
				m.setupName = m.setupName[:len(m.setupName)-1]
			}
		} else if m.setupCursor == 1 {
			if len(m.setupTeam) != 0 {
				m.setupTeam = m.setupTeam[:len(m.setupTeam)-1]
			}
		} else if m.setupCursor == 2 {
			if len(m.setupNameShort) != 0 {
				m.setupNameShort = m.setupNameShort[:len(m.setupNameShort)-1]
			}
		} else {
			m.topMenu = stateNone
			m.leave(stateMultiplayer)
		}

	default:
		if k < 32 || k > 127 {
			break
		}
		if m.setupCursor == 0 {
			l = len(m.setupName)
			if l < 15 {
				m.setupName += string(byte(k))
			}
		}
		if m.setupCursor == 1 {
			l = len(m.setupTeam)
			if l < 4 {
				m.setupTeam += string(byte(k))
			}
		}
		if m.setupCursor == 2 {
			l = len(m.setupNameShort)
			if l < 3 {
				m.setupNameShort += string(byte(k))
			}
		}
	}

	if m.setupTop > 13 {
		m.setupTop = 0
	}
	if m.setupTop < 0 {
		m.setupTop = 13
	}
	if m.setupBottom > 13 {
		m.setupBottom = 0
	}
	if m.setupBottom < 0 {
		m.setupBottom = 13
	}
}

var quitMessages = []string{
	"0classicQ v" + version.Number,
	"0",
	"1Programming:",
	"0David Walton",
	"0Florian Zwoch",
	"0Jacek Piszczek",
	"0Jonny Tornbom",
	"0Juergen Legler",
	"0Mark Olsen",
	"0Morten Bojsen-Hansen",
	"0",
	"1Artwork:",
	"0Marcin Kornas",
	"0",
	"1Based on:",
	"0FuhQuake by A Nourai",
	"0ZQuake by Anton Gavrilov",
	"0Quakeworld by Id Software",
	"0",
	"1Press 'y' to exit classicQ",
}

func (m *Menu) drawQuit() {
	var x, y int

	m.drawTextBox(0, 11, 38, 21)
	y = 24
	for _, p := range quitMessages {
		x = 18 + (36-len(p[1:]))*4
		if p[0] == '0' {
			m.printWhite(x, y, p[1:])
		} else {
			m.print(x, y, p[1:])
		}
		y += 8
	}
}

//=============================================================================
/* Menu Subsystem */

func (m *Menu) Register() {
	cvar.SetGroup(cvar.GroupScreen)
	cvar.Register(&centerMenu)
	cvar.Register(&scaleMenu)

	cvar.ResetGroup()

	cmd.AddCommand("togglemenu", m.Toggle)

	cmd.AddCommand("menu_main", m.mainCommand)
	cmd.AddCommand("menu_multiplayer", m.multiplayerCommand)
	cmd.AddCommand("menu_setup", m.setupCommand)
	cmd.AddCommand("menu_demos", m.demosCommand)
	cmd.AddCommand("menu_options", m.optionsCommand)
	cmd.AddCommand("menu_keys", m.keysCommand)
	cmd.AddCommand("menu_fps", m.fpsCommand)
	cmd.AddCommand("menu_video", m.videoCommand)
	cmd.AddCommand("help", m.helpCommand)
	cmd.AddCommand("menu_help", m.helpCommand)
	cmd.AddCommand("menu_quit", m.AskQuit)
}

// MenuVisible reports whether a menu is up and has the keys.
func (m *Menu) Visible() bool {
	return m.state != stateNone && input.KeyDest == input.DestMenu
}

func (m *Menu) Draw() {
	var oldconwidth int
	var oldconheight int

	if !m.Visible() {
		return
	}

	if scaleMenu.Float() != 0 {
		oldconwidth = int(m.renderer.ConWidth)
		oldconheight = int(m.renderer.ConHeight)

		if float64(m.renderer.ConWidth)/320 > float64(m.renderer.ConHeight)/200 {
			m.width = int(float64(m.renderer.ConWidth) * (200.0 / float64(m.renderer.ConHeight)))
			m.height = 200
		} else {
			m.width = 320
			m.height = int(float64(m.renderer.ConHeight) * (320.0 / float64(m.renderer.ConWidth)))
		}

		m.renderer.ConWidth = uint32(m.width)
		m.renderer.ConHeight = uint32(m.height)
	} else {
		m.width = int(m.renderer.ConWidth)
		m.height = int(m.renderer.ConHeight)
	}

	if centerMenu.Float() != 0 {
		m.yOffset = (m.height-200)/2 - 16
	} else {
		m.yOffset = -16
	}

	switch m.state {
	case stateNone:

	case stateMain:
		m.drawMain()

	case stateSinglePlayer:
		m.drawSinglePlayer()

	case stateMultiplayer:
		m.drawMultiplayer()

	case stateSetup:
		m.drawSetup()

	case stateOptions:
		m.drawOptions()

	case stateKeys:
		m.drawKeys()

	case stateTeamComms:
		m.drawTeamComms()

	case stateFPS:
		m.drawFPS()

	case stateVideo:
		m.drawVideo()

	case stateVideoVerify:
		m.drawVideoVerify()

	case stateHelp:
		m.drawHelp()

	case stateQuit:
		m.drawQuit()

	case stateDemos:
		m.drawDemos()
	}

	if scaleMenu.Float() != 0 {
		m.renderer.ConWidth = uint32(oldconwidth)
		m.renderer.ConHeight = uint32(oldconheight)
	}

	if m.enterSound {
		m.mixer.StartLocal("misc/menu2.wav")
		m.enterSound = false
	}
}

func (m *Menu) Key(key int) {
	switch m.state {
	case stateNone:
		return

	case stateMain:
		m.mainKey(key)
		return

	case stateSinglePlayer:
		m.singlePlayerKey(key)
		return

	case stateMultiplayer:
		m.pageKey(m.multiplayerPage, key)
		return

	case stateSetup:
		m.setupKey(key)
		return

	case stateOptions:
		m.pageKey(m.optionsPage, key)
		return

	case stateKeys:
		m.keysKey(key)
		return

	case stateTeamComms:
		m.teamCommsKey(key)
		return

	case stateFPS:
		m.pageKey(m.fpsPage, key)
		return

	case stateVideo:
		m.videoKey(key)
		return

	case stateVideoVerify:
		m.videoVerifyKey(key)
		return

	case stateHelp:
		m.helpKey(key)
		return

	case stateQuit:
		m.quitKey(key)
		return

	case stateDemos:
		m.demosKey(key)
	}
}

func (m *Menu) Frame() {
	if m.state == stateVideoVerify {
		if sys.CurTime >= m.verifyFailTime {
			m.videoVerifyRevert()
			m.videoVerifyCleanup()
			m.leave(stateVideo)
		}
	}
}

var maxFPSPresets = []int{77, 154, 231, 308, 385, 462, 616, 770, 924, 1001}

func (m *Menu) Init() {
	m.optionsPage = newPage(1, stateMain)
	if m.optionsPage != nil {
		m.optionsPage.add(m.newButton("Customize controls", 0, m.keysCommand))
		m.optionsPage.add(m.newButton("Customize teamplay", 0, m.teamCommsCommand))
		m.optionsPage.add(m.newButton("Go to console", 0, m.goToConsole))
		m.optionsPage.add(newSpacer())
		m.optionsPage.add(m.newButton("Reset to defaults", 0, resetToDefaults))
		m.optionsPage.add(m.newButton("Save configuration", 1, saveConfiguration))
		m.optionsPage.add(newSpacer())
		m.optionsPage.add(m.newRange("Sound volume", 0, 0.5, 0.05, &sound.Volume))
		m.optionsPage.add(newSpacer())
		m.optionsPage.add(m.newSign("Invert mouse", &input.MousePitch))
		m.optionsPage.add(m.newRange("Mouse speed", 1, 11, 0.5, &input.Sensitivity))
		m.optionsPage.add(newSpacer())
		m.optionsPage.add(m.newRange("In-game view size", 30, 100, 10, &client.ViewSize))
		m.optionsPage.add(m.newRange("Gamma", 0.5, 1, -0.05, &client.Gamma))
		m.optionsPage.add(m.newRange("Contrast", 1, 2, 0.1, &client.Contrast))
		m.optionsPage.add(m.newPreset("fps limit", &client.MaxFPS, maxFPSPresets, uint(len(maxFPSPresets))))
		m.optionsPage.add(m.newBool("CRT phosphor", &render.CRTPhosphor, 0))
		m.optionsPage.add(m.newBool("CRT dot & bloom", &render.CRTDotBloom, 0))
		m.optionsPage.add(m.newButton("Video modes", 0, m.videoCommand))

		m.useMouseItem = m.newBool("Use mouse", &render.GrabWindowedMouse, 0)
		m.optionsPage.add(m.useMouseItem)

		m.optionsPage.layout()
	}

	/* FPS menu */
	m.fpsPage = newPage(1, stateOptions)
	if m.fpsPage != nil {
		m.fpsPage.add(m.newSelect("Explosions", &render.ExplosionType, explosionTypeValues))
		m.fpsPage.add(m.newSelect("Muzzleflashes", &client.MuzzleFlash, muzzleFlashValues))
		m.fpsPage.add(m.newBool("Gib filter", &client.GibFilter, 0))
		m.fpsPage.add(m.newSelect("Dead body filter", &client.DeadBodyFilter, deadBodyFilterValues))
		m.fpsPage.add(m.newSelect("Rocket model", &client.RocketToGrenade, rocketToGrenadeValues))
		m.fpsPage.add(m.newSelect("Rocket trail", &client.RocketTrail, rocketTrailValues))
		m.fpsPage.add(m.newBool("Rocket light", &client.RocketLight, 0))
		m.fpsPage.add(m.newBool("Damage filter", &client.DamageShift, 1))
		m.fpsPage.add(m.newBool("Pickup flashes", &client.BonusFlash, 0))
		m.fpsPage.add(m.newSelect("Powerup glow", &client.PowerupGlow, powerupGlowValues))
		m.fpsPage.add(m.newBool("Draw torches", &render.DrawFlame, 0))
		m.fpsPage.add(m.newBool("Fast sky", &render.FastSky, 0))
		m.fpsPage.add(m.newSign("Fast lights", &render.FlashBlend))

		m.fpsPage.add(newSpacer())

		m.fpsPage.add(m.newButton("Fast mode", 1, fpsFastMode))
		m.fpsPage.add(m.newButton("High quality", 1, fpsHighQuality))

		m.fpsPage.layout()
	}

	/* Multiplayer menu */
	m.multiplayerPage = newPage(0, stateMain)
	if m.multiplayerPage != nil {
		m.multiplayerPage.add(m.newButton("Server Browser", 0, m.openBrowser))
		m.multiplayerPage.add(m.newButton("Player Setup", 0, m.setupCommand))
		m.multiplayerPage.add(m.newButton("Demos", 0, m.demosCommand))

		m.multiplayerPage.layout()
	}
}

func (m *Menu) Shutdown() {
	m.optionsPage.clear()
	m.optionsPage = nil

	m.fpsPage.clear()
	m.fpsPage = nil

	m.multiplayerPage.clear()
	m.multiplayerPage = nil
}

func (m *Menu) LoadPictures() {
	var i uint
	var buf string

	m.plaquePic = m.renderer.LoadPicture("gfx/qplaque.lmp", render.DummyFallback)
	m.mainTitlePic = m.renderer.LoadPicture("gfx/ttl_main.lmp", render.DummyFallback)
	m.mainMenuPic = m.renderer.LoadPicture("gfx/mainmenu.lmp", render.DummyFallback)

	for i = 0; i < 6; i++ {
		buf = fmt.Sprintf("gfx/menudot%d.lmp", i+1)
		m.dotPics[i] = m.renderer.LoadPicture(buf, render.DummyFallback)
	}

	m.optionsTitlePic = m.renderer.LoadPicture("gfx/p_option.lmp", render.DummyFallback)

	m.customizeTitlePic = m.renderer.LoadPicture("gfx/ttl_cstm.lmp", render.DummyFallback)

	m.videoTitlePic = m.renderer.LoadPicture("gfx/vidmodes.lmp", render.DummyFallback)

	for i = 0; i < numHelpPages; i++ {
		buf = fmt.Sprintf("gfx/help%d.lmp", i)
		m.helpPics[i] = m.renderer.LoadPicture(buf, render.DummyFallback)
	}

	m.singleTitlePic = m.renderer.LoadPicture("gfx/ttl_sgl.lmp", render.DummyFallback)

	m.singleMenuPic = m.renderer.LoadPicture("gfx/sp_menu.lmp", render.DummyFallback)

	m.loadTitlePic = m.renderer.LoadPicture("gfx/p_load.lmp", render.DummyFallback)

	m.saveTitlePic = m.renderer.LoadPicture("gfx/p_save.lmp", render.DummyFallback)

	m.multiTitlePic = m.renderer.LoadPicture("gfx/p_multi.lmp", render.DummyFallback)

	m.bigBoxPic = m.renderer.LoadPicture("gfx/bigbox.lmp", render.DummyFallback)

	m.playerPic = m.renderer.LoadPicture("gfx/menuplyr.lmp", render.DummyFallback)
}

func (m *Menu) FreePictures() {
	var i uint

	m.renderer.FreePicture(m.playerPic)

	m.renderer.FreePicture(m.bigBoxPic)

	m.renderer.FreePicture(m.multiTitlePic)

	m.renderer.FreePicture(m.saveTitlePic)

	m.renderer.FreePicture(m.loadTitlePic)

	m.renderer.FreePicture(m.singleMenuPic)

	m.renderer.FreePicture(m.singleTitlePic)

	for i = 0; i < numHelpPages; i++ {
		m.renderer.FreePicture(m.helpPics[i])
	}

	m.renderer.FreePicture(m.videoTitlePic)

	m.renderer.FreePicture(m.customizeTitlePic)

	m.renderer.FreePicture(m.optionsTitlePic)

	for i = 0; i < 6; i++ {
		m.renderer.FreePicture(m.dotPics[i])
	}

	m.renderer.FreePicture(m.mainMenuPic)
	m.renderer.FreePicture(m.mainTitlePic)
	m.renderer.FreePicture(m.plaquePic)
}
