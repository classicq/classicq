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
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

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
	name string
	size int
	time time.Time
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

	// the demos shipped with the game, unless one of the same name is there already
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

// scanDemoDirectory adds the demos and directories under base to the list,
// with dedupe leaving out the names that are on it already.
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

// Windows lists compressed qwz demos as well, and keeps the low 32 bits of a
// file size.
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
