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

package engine

// menu.c, second half: single player, multiplayer, demos, setup, quit
// screen, the dispatchers and init. The server-side screens (load, save,
// game options) are outside CLIENTONLY and left out.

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

func (m *Menu) M_Menu_SinglePlayer_f() {
	m.M_EnterMenu(m_singleplayer)
}

func (m *Menu) M_SinglePlayer_Draw() {
	m.M_DrawPic(m.qplaquepic, 16, 4, 32, 144)
	m.M_DrawPic(m.ttl_sglpic, (320-128)/2, 4, 128, 24)
	//	M_DrawPic(sp_menupic, 72, 32, 232, 64);

	m.M_DrawTextBox(60, 10*8, 23, 4)
	m.M_PrintWhite(100, 12*8, "classicQ is for")
	m.M_PrintWhite(88, 13*8, "Internet play only")
}

func (m *Menu) M_SinglePlayer_Key(key int) {
	switch key {
	case int(input.KeyBackspace), int(input.KeyEscape), int(input.KeyEnter):
		if key == int(input.KeyBackspace) {
			m.m_topmenu = m_none
		}
		m.M_LeaveMenu(m_main)
	}
}

//=============================================================================
/* MULTIPLAYER MENU */

func (m *Menu) M_Menu_MultiPlayer_f() {
	m.M_EnterMenu(m_multiplayer)
}

func (m *Menu) M_MultiPlayer_ServerBrowser() {
	input.KeyDest = input.DestGame
	m.m_state = m_none
	m.renderer.SetMouseGrab(1)
	m.browser.SB_Activate_f()
}

func (m *Menu) M_MultiPlayer_Draw() {
	m.M_DrawPic(m.qplaquepic, 16, 4, 32, 144)
	m.M_DrawPic(m.p_multipic, (320-216)/2, 4, 216, 24)

	m.Menu_Draw(m.multiplayermenu)
}

//=============================================================================
/* DEMO MENU */

const MAX_DEMO_NAME = qtext.MaxOSPath
const MAX_DEMO_FILES = 2048
const DEMO_MAXLINES = 17

type direntry_type_t int

const (
	dt_file direntry_type_t = iota
	dt_dir
	dt_up
	dt_msg
)

type demo_sort_t int

const (
	ds_name demo_sort_t = iota
	ds_size
	ds_time
)

type direntry_t struct {
	type_ direntry_type_t
	name  string // "" is C's null pointer
	size  int
	time  time.Time
}

func (m *Menu) Demo_SortCompare(d1, d2 *direntry_t) int {
	var retval int
	var sign int

	if retval = int(d2.type_ - d1.type_); retval != 0 || d1.type_ > dt_dir {
		return retval
	}

	if d1.type_ == dt_dir {
		return qtext.CompareFold(d1.name, d2.name)
	}

	if m.demo_reversesort {
		sign = -1
	} else {
		sign = 1
	}

	switch m.demo_sorttype {
	case ds_name:
		return sign * qtext.CompareFold(d1.name, d2.name)
	case ds_size:
		return sign * (d1.size - d2.size)
	case ds_time:
		return -sign * d1.time.Compare(d2.time)
	default:
		sys.Fatalf("Demo_SortCompare: unknown demo_sorttype (%d)", m.demo_sorttype)
		return 0
	}
}

func (m *Menu) Demo_SortDemos() {
	var i int

	m.last_demo_time = 0

	for i = 0; i < m.demolist_count; i++ {
		m.demolist[i] = &m.demolist_data[i]
	}

	sort.Slice(m.demolist[:m.demolist_count], func(a, b int) bool {
		return m.Demo_SortCompare(m.demolist[a], m.demolist[b]) < 0
	})
}

func (m *Menu) Demo_PositionCursor() {
	var i int

	m.last_demo_time = 0
	m.demo_base = 0
	m.demo_cursor = 0

	if m.demo_prevdemo != "" {
		for i = 0; i < m.demolist_count; i++ {
			if m.demolist[i].name == m.demo_prevdemo {
				m.demo_cursor = i
				if m.demo_cursor >= DEMO_MAXLINES {
					m.demo_base += m.demo_cursor - (DEMO_MAXLINES - 1)
					m.demo_cursor = DEMO_MAXLINES - 1
				}
				break
			}
		}
	}
	m.demo_prevdemo = ""
}

// the Win32 scan also lists qwz and reads nFileSizeLow; the POSIX scan uses stat
func demoExtension(ext string) bool {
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
func (m *Menu) demoScanDirectory(base string, dedupe bool) {
	var i, size int
	var type_ direntry_type_t
	var t time.Time
	var name string

	entries, err := os.ReadDir(base + m.demo_currentdir)
	if err != nil {
		return
	}

	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}

		if info.IsDir() {
			type_ = dt_dir
			size = 0
			t = time.Time{}
		} else {
			i = len(e.Name())
			if i < 5 || !demoExtension(e.Name()[i-4:]) {
				continue
			}
			type_ = dt_file
			size = demoFileSize(info.Size())
			t = info.ModTime()
		}

		name = qtext.Truncate(e.Name(), MAX_DEMO_NAME)

		if dedupe {
			dup := false
			for j := 0; j < m.demolist_count; j++ {
				if m.demolist_data[j].name != "" && m.demolist_data[j].name == name {
					dup = true
					break
				}
			}
			if dup {
				continue
			}
		}

		if m.demolist_count == MAX_DEMO_FILES {
			break
		}

		m.demolist_data[m.demolist_count].name = name
		m.demolist_data[m.demolist_count].type_ = type_
		m.demolist_data[m.demolist_count].size = size
		m.demolist_data[m.demolist_count].time = t
		m.demolist_count++
	}
}

func (m *Menu) Demo_ReadDirectory() {
	var i int

	m.demolist_count = 0
	m.demo_base = 0
	m.demo_cursor = 0

	for i = 0; i < MAX_DEMO_FILES; i++ {
		m.demolist_data[i].name = ""
	}

	if m.demo_currentdir != "" {
		m.demolist_data[0].name = ".."
		m.demolist_data[0].type_ = dt_up
		m.demolist_count = 1
	}

	m.demoScanDirectory(fs.BaseDir, false)

	// scan ro_data_path for shipped demos, dedupe by name
	if fs.ReadOnlyDir != "" && fs.ReadOnlyDir != fs.BaseDir {
		m.demoScanDirectory(fs.ReadOnlyDir, true)
	}

	if m.demolist_count == 0 {
		m.demolist_data[0].name = "[ no files ]"
		m.demolist_data[0].type_ = dt_msg
		m.demolist_count = 1
	}

	m.Demo_SortDemos()
	m.Demo_PositionCursor()
}

func (m *Menu) M_Menu_Demos_f() {
	var s string

	m.M_EnterMenu(m_demos)

	if !m.demo_currentdir_init {
		m.demo_currentdir_init = true
		if client.DemoDir.String() != "" {
			s = client.DemoDir.String()
			for s != "" && (s[0] == '/' || s[0] == '\\') {
				s = s[1:]
			}
			if s != "" {
				m.demo_currentdir = "/"
				m.demo_currentdir = qtext.Append(m.demo_currentdir, s, qtext.MaxOSPath)

				for m.demo_currentdir[len(m.demo_currentdir)-1] == '/' || m.demo_currentdir[len(m.demo_currentdir)-1] == '\\' {
					m.demo_currentdir = m.demo_currentdir[:len(m.demo_currentdir)-1]
				}
			}
		} else {
			m.demo_currentdir = "/qw"
		}
	}

	m.Demo_ReadDirectory()
}

func Demo_FormatSize(t string) string {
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

const DEMOLIST_NAME_WIDTH = 29

func (m *Menu) M_Demos_Draw() {
	var i, y int
	var d *direntry_t
	var demoname, demosize string

	var demoname_scroll string
	var demoindex, scroll_index int
	var frac, time_, elapsed float32

	m.M_Print(140, 8, "DEMOS")
	if m.demo_currentdir != "" {
		demoname_scroll = qtext.Truncate(m.demo_currentdir, 38+1)
	} else {
		demoname_scroll = "/"
	}
	m.M_PrintWhite(16, 16, demoname_scroll)
	m.M_Print(8, 24, "\x1d\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1e\x1f \x1d\x1e\x1e\x1e\x1e\x1e\x1f")

	for i = 0; i < m.demolist_count-m.demo_base && i < DEMO_MAXLINES; i++ {
		d = m.demolist[m.demo_base+i]
		y = 32 + 8*i
		demoname = qtext.Truncate(d.name, DEMOLIST_NAME_WIDTH)

		switch d.type_ {
		case dt_file:
			m.M_Print(24, y, demoname)
			if d.size > 99999*1024 {
				demosize = qtext.Snprintf(36-DEMOLIST_NAME_WIDTH, "%5dM", d.size>>20)
			} else {
				demosize = qtext.Snprintf(36-DEMOLIST_NAME_WIDTH, "%5dK", d.size>>10)
			}
			demosize = Demo_FormatSize(demosize)
			m.M_PrintWhite(24+8*DEMOLIST_NAME_WIDTH, y, demosize)
		case dt_dir:
			m.M_PrintWhite(24, y, demoname)
			m.M_PrintWhite(24+8*DEMOLIST_NAME_WIDTH, y, "folder")
		case dt_up:
			m.M_PrintWhite(24, y, demoname)
			m.M_PrintWhite(24+8*DEMOLIST_NAME_WIDTH, y, "    up")
		case dt_msg:
			m.M_Print(24, y, demoname)
		default:
			sys.Fatalf("M_Demos_Draw: unknown d->type (%d)", d.type_)
		}
	}

	m.M_DrawCharacter(8, 32+m.demo_cursor*8, 12+(int(sys.CurTime*4)&1))

	demoindex = m.demo_base + m.demo_cursor
	if m.demolist[demoindex].type_ == dt_file {
		time_ = float32(sys.Seconds())
		if m.last_demo_time == 0 || m.last_demo_index != demoindex {
			m.last_demo_index = demoindex
			m.last_demo_time = time_
			frac = 0
			scroll_index = 0
			m.last_demo_name = qtext.Snprintf(MAX_DEMO_NAME+7, "%s  ***  ", m.demolist[demoindex].name)
			m.last_demo_length = len(m.last_demo_name)
		} else {

			elapsed = float32(3.5 * math.Max(float64(time_-m.last_demo_time)-0.75, 0))
			scroll_index = int(elapsed)
			frac = qtext.Bound(0, elapsed-float32(scroll_index), 1)
			scroll_index = scroll_index % m.last_demo_length
		}

		if m.last_demo_length <= 38+7 {
			demoname_scroll = qtext.Truncate(m.demolist[demoindex].name, 38+1)
			m.M_PrintWhite(160-len(demoname_scroll)*4, 40+8*DEMO_MAXLINES, demoname_scroll)
		} else {
			b := make([]byte, 38)
			for i = 0; i < 38; i++ {
				b[i] = m.last_demo_name[(scroll_index+i)%m.last_demo_length]
			}
			demoname_scroll = string(b)
			m.M_PrintWhite(12-int(8*frac), 40+8*DEMO_MAXLINES, demoname_scroll)
		}
	} else {
		m.last_demo_time = 0
	}

}

func (m *Menu) M_Demos_Key(key int) {
	var sort_target demo_sort_t

	switch key {
	case int(input.KeyBackspace), int(input.KeyEscape):
		if key == int(input.KeyBackspace) {
			m.m_topmenu = m_none
		}
		m.demo_prevdemo = qtext.Truncate(m.demolist[m.demo_cursor+m.demo_base].name, MAX_DEMO_NAME)
		m.M_LeaveMenu(m_multiplayer)

	case int(input.KeyUpArrow):
		m.mixer.StartLocal("misc/menu1.wav")
		if m.demo_cursor > 0 {
			m.demo_cursor--
		} else if m.demo_base > 0 {
			m.demo_base--
		}

	case int(input.KeyDownArrow):
		m.mixer.StartLocal("misc/menu1.wav")
		if m.demo_cursor+m.demo_base < m.demolist_count-1 {
			if m.demo_cursor < DEMO_MAXLINES-1 {
				m.demo_cursor++
			} else {
				m.demo_base++
			}
		}

	case int(input.KeyHome):
		m.mixer.StartLocal("misc/menu1.wav")
		m.demo_cursor = 0
		m.demo_base = 0

	case int(input.KeyEnd):
		m.mixer.StartLocal("misc/menu1.wav")
		if m.demolist_count > DEMO_MAXLINES {
			m.demo_cursor = DEMO_MAXLINES - 1
			m.demo_base = m.demolist_count - m.demo_cursor - 1
		} else {
			m.demo_base = 0
			m.demo_cursor = m.demolist_count - 1
		}

	case int(input.KeyPgUp):
		m.mixer.StartLocal("misc/menu1.wav")
		m.demo_cursor -= DEMO_MAXLINES - 1
		if m.demo_cursor < 0 {
			m.demo_base += m.demo_cursor
			if m.demo_base < 0 {
				m.demo_base = 0
			}
			m.demo_cursor = 0
		}

	case int(input.KeyPgDn):
		m.mixer.StartLocal("misc/menu1.wav")
		m.demo_cursor += DEMO_MAXLINES - 1
		if m.demo_base+m.demo_cursor >= m.demolist_count {
			m.demo_cursor = m.demolist_count - m.demo_base - 1
		}
		if m.demo_cursor >= DEMO_MAXLINES {
			m.demo_base += m.demo_cursor - (DEMO_MAXLINES - 1)
			m.demo_cursor = DEMO_MAXLINES - 1
			if m.demo_base+m.demo_cursor >= m.demolist_count {
				m.demo_base = m.demolist_count - m.demo_cursor - 1
			}
		}

	case int(input.KeyEnter):
		if m.demolist_count == 0 || m.demolist[m.demo_base+m.demo_cursor].type_ == dt_msg {
			break
		}

		if m.demolist[m.demo_base+m.demo_cursor].type_ != dt_file {
			if m.demolist[m.demo_base+m.demo_cursor].type_ == dt_up {
				if p := strings.LastIndexByte(m.demo_currentdir, '/'); p != -1 {
					m.demo_prevdemo = qtext.Truncate(m.demo_currentdir[p+1:], MAX_DEMO_NAME)
					m.demo_currentdir = m.demo_currentdir[:p]
				}
			} else {
				m.demo_currentdir = qtext.Append(m.demo_currentdir, "/", qtext.MaxOSPath)
				m.demo_currentdir = qtext.Append(m.demo_currentdir, m.demolist[m.demo_base+m.demo_cursor].name, qtext.MaxOSPath)
			}
			m.demo_cursor = 0
			m.Demo_ReadDirectory()
		} else {
			input.KeyDest = input.DestGame
			m.m_state = m_none
			m.renderer.SetMouseGrab(1)
			if input.Down(input.KeyCtrl) {
				cmd.AddText(fmt.Sprintf("timedemo \"..%s/%s\"\n", m.demo_currentdir, m.demolist[m.demo_cursor+m.demo_base].name))
			} else {
				cmd.AddText(fmt.Sprintf("playdemo \"..%s/%s\"\n", m.demo_currentdir, m.demolist[m.demo_cursor+m.demo_base].name))
			}
			m.demo_prevdemo = qtext.Truncate(m.demolist[m.demo_base+m.demo_cursor].name, MAX_DEMO_NAME)
		}

	case 'n', 's', 't':
		if !input.Down(input.KeyCtrl) {
			break
		}

		if key == 'n' {
			sort_target = ds_name
		} else if key == 's' {
			sort_target = ds_size
		} else {
			sort_target = ds_time
		}
		if m.demo_sorttype == sort_target {
			m.demo_reversesort = !m.demo_reversesort
		} else {
			m.demo_sorttype = sort_target
			m.demo_reversesort = false
		}
		m.demo_prevdemo = qtext.Truncate(m.demolist[m.demo_cursor+m.demo_base].name, MAX_DEMO_NAME)
		m.Demo_SortDemos()
		m.Demo_PositionCursor()

	case int(input.KeySpace):
		m.demo_prevdemo = qtext.Truncate(m.demolist[m.demo_cursor+m.demo_base].name, MAX_DEMO_NAME)
		m.Demo_ReadDirectory()
	}
}

//=============================================================================
/* SETUP MENU */

var setup_cursor_table = []int{40, 64, 88, 112, 136, 172}

const NUM_SETUP_CMDS = 6

func (m *Menu) M_Menu_Setup_f() {
	m.M_EnterMenu(m_setup)
	m.setup_name = qtext.Truncate(client.Name.String(), 16)
	m.setup_team = qtext.Truncate(client.Team.String(), 16)
	{
		src := client.NameShort.String()
		for src != "" && src[0] == ' ' {
			src = src[1:]
		}
		m.setup_name_short = qtext.Truncate(src, 16)
		if len(m.setup_name_short) > 3 {
			m.setup_name_short = m.setup_name_short[:3]
		}
	}
	m.setup_top = int(client.TopColor.Float())
	m.setup_bottom = int(client.BottomColor.Float())
}

func (m *Menu) M_Setup_Draw() {
	m.M_DrawPic(m.qplaquepic, 16, 4, 32, 144)
	m.M_DrawPic(m.p_multipic, (320-216)/2, 4, 216, 24)

	m.M_Print(64, 40, "Your name")
	m.M_DrawTextBox(160, 32, 16, 1)
	m.M_PrintWhite(168, 40, m.setup_name)

	m.M_Print(64, 64, "Your team")
	m.M_DrawTextBox(160, 56, 16, 1)
	m.M_PrintWhite(168, 64, m.setup_team)

	m.M_Print(64, 88, "Short name")
	m.M_DrawTextBox(160, 80, 16, 1)
	m.M_PrintWhite(168, 88, m.setup_name_short)

	m.M_Print(64, 112, "Shirt color")
	m.M_Print(64, 136, "Pants color")

	m.M_DrawTextBox(64, 172-8, 14, 1)
	m.M_Print(72, 172, "Accept Changes")

	m.M_DrawPic(m.bigboxpic, 160, 96, 72, 72)

	{
		plyr := m.renderer.TranslatedMenuPlayer(m.setup_top*16, m.setup_bottom*16)

		if plyr != nil {
			m.M_DrawPic(plyr, 174, 106, 44, 52)
		} else {
			// no menuplyr.lmp - fall back to colour swatches
			m.M_DrawFill(172, 104, 48, 28, 16*m.setup_top+8)
			m.M_DrawFill(172, 132, 48, 28, 16*m.setup_bottom+8)
		}
	}

	m.M_DrawCharacter(56, setup_cursor_table[m.setup_cursor], 12+(int(sys.CurTime*4)&1))

	if m.setup_cursor == 0 {
		m.M_DrawCharacter(168+8*len(m.setup_name), setup_cursor_table[m.setup_cursor], 10+(int(sys.CurTime*4)&1))
	}

	if m.setup_cursor == 1 {
		m.M_DrawCharacter(168+8*len(m.setup_team), setup_cursor_table[m.setup_cursor], 10+(int(sys.CurTime*4)&1))
	}

	if m.setup_cursor == 2 {
		m.M_DrawCharacter(168+8*len(m.setup_name_short), setup_cursor_table[m.setup_cursor], 10+(int(sys.CurTime*4)&1))
	}
}

func (m *Menu) M_Setup_Key(k int) {
	var l int

	switch k {
	case int(input.KeyEscape):
		m.M_LeaveMenu(m_multiplayer)

	case int(input.KeyUpArrow):
		m.mixer.StartLocal("misc/menu1.wav")
		m.setup_cursor--
		if m.setup_cursor < 0 {
			m.setup_cursor = NUM_SETUP_CMDS - 1
		}

	case int(input.KeyDownArrow):
		m.mixer.StartLocal("misc/menu1.wav")
		m.setup_cursor++
		if m.setup_cursor >= NUM_SETUP_CMDS {
			m.setup_cursor = 0
		}

	case int(input.KeyHome):
		m.mixer.StartLocal("misc/menu1.wav")
		m.setup_cursor = 0

	case int(input.KeyEnd):
		m.mixer.StartLocal("misc/menu1.wav")
		m.setup_cursor = NUM_SETUP_CMDS - 1

	case int(input.KeyLeftArrow):
		if m.setup_cursor < 3 || m.setup_cursor > 4 {
			return
		}
		m.mixer.StartLocal("misc/menu3.wav")
		if m.setup_cursor == 3 {
			m.setup_top = m.setup_top - 1
		}
		if m.setup_cursor == 4 {
			m.setup_bottom = m.setup_bottom - 1
		}
	case int(input.KeyRightArrow):
		if m.setup_cursor < 3 || m.setup_cursor > 4 {
			return
		}
		m.mixer.StartLocal("misc/menu3.wav")
		if m.setup_cursor == 3 {
			m.setup_top = m.setup_top + 1
		}
		if m.setup_cursor == 4 {
			m.setup_bottom = m.setup_bottom + 1
		}

	case int(input.KeyEnter):
		client.Name.Set(m.setup_name)
		client.Team.Set(m.setup_team)
		client.NameShort.Set(fmt.Sprintf("%3s", m.setup_name_short))
		client.TopColor.Set(fmt.Sprintf("%d", m.setup_top))
		client.BottomColor.Set(fmt.Sprintf("%d", m.setup_bottom))
		m.m_entersound = true
		m.M_Menu_MultiPlayer_f()

	case int(input.KeyBackspace):
		if m.setup_cursor == 0 {
			if len(m.setup_name) != 0 {
				m.setup_name = m.setup_name[:len(m.setup_name)-1]
			}
		} else if m.setup_cursor == 1 {
			if len(m.setup_team) != 0 {
				m.setup_team = m.setup_team[:len(m.setup_team)-1]
			}
		} else if m.setup_cursor == 2 {
			if len(m.setup_name_short) != 0 {
				m.setup_name_short = m.setup_name_short[:len(m.setup_name_short)-1]
			}
		} else {
			m.m_topmenu = m_none
			m.M_LeaveMenu(m_multiplayer)
		}

	default:
		if k < 32 || k > 127 {
			break
		}
		if m.setup_cursor == 0 {
			l = len(m.setup_name)
			if l < 15 {
				m.setup_name += string(byte(k))
			}
		}
		if m.setup_cursor == 1 {
			l = len(m.setup_team)
			if l < 4 {
				m.setup_team += string(byte(k))
			}
		}
		if m.setup_cursor == 2 {
			l = len(m.setup_name_short)
			if l < 3 {
				m.setup_name_short += string(byte(k))
			}
		}
	}

	if m.setup_top > 13 {
		m.setup_top = 0
	}
	if m.setup_top < 0 {
		m.setup_top = 13
	}
	if m.setup_bottom > 13 {
		m.setup_bottom = 0
	}
	if m.setup_bottom < 0 {
		m.setup_bottom = 13
	}
}

var quitmsg = []string{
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

func (m *Menu) M_Quit_Draw() {
	var x, y int

	m.M_DrawTextBox(0, 11, 38, 21)
	y = 24
	for _, p := range quitmsg {
		x = 18 + (36-len(p[1:]))*4
		if p[0] == '0' {
			m.M_PrintWhite(x, y, p[1:])
		} else {
			m.M_Print(x, y, p[1:])
		}
		y += 8
	}
}

//=============================================================================
/* Menu Subsystem */

func (m *Menu) M_CvarInit() {
	cvar.SetGroup(cvar.GroupScreen)
	cvar.Register(&scr_centerMenu)
	cvar.Register(&scr_scaleMenu)

	cvar.ResetGroup()

	cmd.AddCommand("togglemenu", m.M_ToggleMenu_f)

	cmd.AddCommand("menu_main", m.M_Menu_Main_f)
	cmd.AddCommand("menu_multiplayer", m.M_Menu_MultiPlayer_f)
	cmd.AddCommand("menu_setup", m.M_Menu_Setup_f)
	cmd.AddCommand("menu_demos", m.M_Menu_Demos_f)
	cmd.AddCommand("menu_options", m.M_Menu_Options_f)
	cmd.AddCommand("menu_keys", m.M_Menu_Keys_f)
	cmd.AddCommand("menu_fps", m.M_Menu_Fps_f)
	cmd.AddCommand("menu_video", m.M_Menu_Video_f)
	cmd.AddCommand("help", m.M_Menu_Help_f)
	cmd.AddCommand("menu_help", m.M_Menu_Help_f)
	cmd.AddCommand("menu_quit", m.M_Menu_Quit_f)
}

// menuVisible reports whether a menu is up and has the keys.
func (m *Menu) menuVisible() bool {
	return m.m_state != m_none && input.KeyDest == input.DestMenu
}

func (m *Menu) M_Draw() {
	var oldconwidth int
	var oldconheight int

	if !m.menuVisible() {
		return
	}

	if scr_scaleMenu.Float() != 0 {
		oldconwidth = int(m.renderer.ConWidth)
		oldconheight = int(m.renderer.ConHeight)

		if float64(m.renderer.ConWidth)/320 > float64(m.renderer.ConHeight)/200 {
			m.menuwidth = int(float64(m.renderer.ConWidth) * (200.0 / float64(m.renderer.ConHeight)))
			m.menuheight = 200
		} else {
			m.menuwidth = 320
			m.menuheight = int(float64(m.renderer.ConHeight) * (320.0 / float64(m.renderer.ConWidth)))
		}

		m.renderer.ConWidth = uint32(m.menuwidth)
		m.renderer.ConHeight = uint32(m.menuheight)
	} else {
		m.menuwidth = int(m.renderer.ConWidth)
		m.menuheight = int(m.renderer.ConHeight)
	}

	if scr_centerMenu.Float() != 0 {
		m.m_yofs = (m.menuheight-200)/2 - 16
	} else {
		m.m_yofs = -16
	}

	switch m.m_state {
	case m_none:

	case m_main:
		m.M_Main_Draw()

	case m_singleplayer:
		m.M_SinglePlayer_Draw()

	case m_multiplayer:
		m.M_MultiPlayer_Draw()

	case m_setup:
		m.M_Setup_Draw()

	case m_options:
		m.M_Options_Draw()

	case m_keys:
		m.M_Keys_Draw()

	case m_teamcomms:
		m.M_TeamComms_Draw()

	case m_fps:
		m.M_Fps_Draw()

	case m_video:
		m.M_Video_Draw()

	case m_video_verify:
		m.M_Video_Verify_Draw()

	case m_help:
		m.M_Help_Draw()

	case m_quit:
		m.M_Quit_Draw()

	case m_demos:
		m.M_Demos_Draw()
	}

	if scr_scaleMenu.Float() != 0 {
		m.renderer.ConWidth = uint32(oldconwidth)
		m.renderer.ConHeight = uint32(oldconheight)
	}

	if m.m_entersound {
		m.mixer.StartLocal("misc/menu2.wav")
		m.m_entersound = false
	}
}

func (m *Menu) M_Keydown(key int) {
	switch m.m_state {
	case m_none:
		return

	case m_main:
		m.M_Main_Key(key)
		return

	case m_singleplayer:
		m.M_SinglePlayer_Key(key)
		return

	case m_multiplayer:
		m.Menu_HandleKey(m.multiplayermenu, key)
		return

	case m_setup:
		m.M_Setup_Key(key)
		return

	case m_options:
		m.Menu_HandleKey(m.optionsmenu, key)
		return

	case m_keys:
		m.M_Keys_Key(key)
		return

	case m_teamcomms:
		m.M_TeamComms_Key(key)
		return

	case m_fps:
		m.Menu_HandleKey(m.fpsmenu, key)
		return

	case m_video:
		m.M_Video_Key(key)
		return

	case m_video_verify:
		m.M_Video_Verify_Key(key)
		return

	case m_help:
		m.M_Help_Key(key)
		return

	case m_quit:
		m.M_Quit_Key(key)
		return

	case m_demos:
		m.M_Demos_Key(key)
	}
}

func (m *Menu) M_PerFramePreRender() {
	if m.m_state == m_video_verify {
		if sys.CurTime >= m.video_verify_fail_time {
			m.M_Menu_Video_Verify_Revert()
			m.M_Menu_Video_Verify_Cleanup()
			m.M_LeaveMenu(m_video)
		}
	}
}

var maxfps_presets = []int{77, 154, 231, 308, 385, 462, 616, 770, 924, 1001}

func (m *Menu) M_Init() {
	m.optionsmenu = Menu_Create(1, m_main)
	if m.optionsmenu != nil {
		Menu_AddItem(m.optionsmenu, m.MenuItemButton_Create("Customize controls", 0, m.M_Menu_Keys_f))
		Menu_AddItem(m.optionsmenu, m.MenuItemButton_Create("Customize teamplay", 0, m.M_Menu_TeamComms_f))
		Menu_AddItem(m.optionsmenu, m.MenuItemButton_Create("Go to console", 0, m.M_Options_GoToConsole))
		Menu_AddItem(m.optionsmenu, MenuItemSpacer_Create())
		Menu_AddItem(m.optionsmenu, m.MenuItemButton_Create("Reset to defaults", 0, M_Options_ResetToDefaults))
		Menu_AddItem(m.optionsmenu, m.MenuItemButton_Create("Save configuration", 1, M_Options_SaveConfiguration))
		Menu_AddItem(m.optionsmenu, MenuItemSpacer_Create())
		Menu_AddItem(m.optionsmenu, m.MenuItemCvarRange_Create("Sound volume", 0, 0.5, 0.05, &sound.Volume))
		Menu_AddItem(m.optionsmenu, MenuItemSpacer_Create())
		Menu_AddItem(m.optionsmenu, m.MenuItemCvarPosNegBoolean_Create("Invert mouse", &input.MousePitch))
		Menu_AddItem(m.optionsmenu, m.MenuItemCvarRange_Create("Mouse speed", 1, 11, 0.5, &input.Sensitivity))
		Menu_AddItem(m.optionsmenu, MenuItemSpacer_Create())
		Menu_AddItem(m.optionsmenu, m.MenuItemCvarRange_Create("In-game view size", 30, 100, 10, &client.ViewSize))
		Menu_AddItem(m.optionsmenu, m.MenuItemCvarRange_Create("Gamma", 0.5, 1, -0.05, &client.Gamma))
		Menu_AddItem(m.optionsmenu, m.MenuItemCvarRange_Create("Contrast", 1, 2, 0.1, &client.Contrast))
		Menu_AddItem(m.optionsmenu, m.MenuItemCvarValuePreset_Create("fps limit", &client.MaxFPS, maxfps_presets, uint(len(maxfps_presets))))
		Menu_AddItem(m.optionsmenu, m.MenuItemCvarBoolean_Create("CRT phosphor", &render.CRTPhosphor, 0))
		Menu_AddItem(m.optionsmenu, m.MenuItemCvarBoolean_Create("CRT dot & bloom", &render.CRTDotBloom, 0))
		Menu_AddItem(m.optionsmenu, m.MenuItemButton_Create("Video modes", 0, m.M_Menu_Video_f))

		m.optionsmenu_usemouse = m.MenuItemCvarBoolean_Create("Use mouse", &render.GrabWindowedMouse, 0)
		Menu_AddItem(m.optionsmenu, m.optionsmenu_usemouse)

		Menu_Layout(m.optionsmenu)
	}

	/* FPS menu */
	m.fpsmenu = Menu_Create(1, m_options)
	if m.fpsmenu != nil {
		Menu_AddItem(m.fpsmenu, m.MenuItemCvarMultiSelect_Create("Explosions", &render.ExplosionType, explosiontypevalues))
		Menu_AddItem(m.fpsmenu, m.MenuItemCvarMultiSelect_Create("Muzzleflashes", &client.MuzzleFlash, muzzleflashvalues))
		Menu_AddItem(m.fpsmenu, m.MenuItemCvarBoolean_Create("Gib filter", &client.GibFilter, 0))
		Menu_AddItem(m.fpsmenu, m.MenuItemCvarMultiSelect_Create("Dead body filter", &client.DeadBodyFilter, deadbodyfiltervalues))
		Menu_AddItem(m.fpsmenu, m.MenuItemCvarMultiSelect_Create("Rocket model", &client.RocketToGrenade, rocket2grenadevalues))
		Menu_AddItem(m.fpsmenu, m.MenuItemCvarMultiSelect_Create("Rocket trail", &client.RocketTrail, rockettrailvalues))
		Menu_AddItem(m.fpsmenu, m.MenuItemCvarBoolean_Create("Rocket light", &client.RocketLight, 0))
		Menu_AddItem(m.fpsmenu, m.MenuItemCvarBoolean_Create("Damage filter", &client.DamageShift, 1))
		Menu_AddItem(m.fpsmenu, m.MenuItemCvarBoolean_Create("Pickup flashes", &client.BonusFlash, 0))
		Menu_AddItem(m.fpsmenu, m.MenuItemCvarMultiSelect_Create("Powerup glow", &client.PowerupGlow, powerupglowvalues))
		Menu_AddItem(m.fpsmenu, m.MenuItemCvarBoolean_Create("Draw torches", &render.DrawFlame, 0))
		Menu_AddItem(m.fpsmenu, m.MenuItemCvarBoolean_Create("Fast sky", &render.FastSky, 0))
		Menu_AddItem(m.fpsmenu, m.MenuItemCvarPosNegBoolean_Create("Fast lights", &render.FlashBlend))

		Menu_AddItem(m.fpsmenu, MenuItemSpacer_Create())

		Menu_AddItem(m.fpsmenu, m.MenuItemButton_Create("Fast mode", 1, M_Fps_FastMode))
		Menu_AddItem(m.fpsmenu, m.MenuItemButton_Create("High quality", 1, M_Fps_HighQuality))

		Menu_Layout(m.fpsmenu)
	}

	/* Multiplayer menu */
	m.multiplayermenu = Menu_Create(0, m_main)
	if m.multiplayermenu != nil {
		Menu_AddItem(m.multiplayermenu, m.MenuItemButton_Create("Server Browser", 0, m.M_MultiPlayer_ServerBrowser))
		Menu_AddItem(m.multiplayermenu, m.MenuItemButton_Create("Player Setup", 0, m.M_Menu_Setup_f))
		Menu_AddItem(m.multiplayermenu, m.MenuItemButton_Create("Demos", 0, m.M_Menu_Demos_f))

		Menu_Layout(m.multiplayermenu)
	}
}

func (m *Menu) M_Shutdown() {
	Menu_Delete(m.optionsmenu)
	m.optionsmenu = nil

	Menu_Delete(m.fpsmenu)
	m.fpsmenu = nil

	Menu_Delete(m.multiplayermenu)
	m.multiplayermenu = nil
}

func (m *Menu) M_VidInit() {
	var i uint
	var buf string

	m.qplaquepic = m.renderer.LoadPicture("gfx/qplaque.lmp", render.DummyFallback)
	m.ttl_mainpic = m.renderer.LoadPicture("gfx/ttl_main.lmp", render.DummyFallback)
	m.mainmenupic = m.renderer.LoadPicture("gfx/mainmenu.lmp", render.DummyFallback)

	for i = 0; i < 6; i++ {
		buf = fmt.Sprintf("gfx/menudot%d.lmp", i+1)
		m.menudotpic[i] = m.renderer.LoadPicture(buf, render.DummyFallback)
	}

	m.p_optionpic = m.renderer.LoadPicture("gfx/p_option.lmp", render.DummyFallback)

	m.ttl_cstmpic = m.renderer.LoadPicture("gfx/ttl_cstm.lmp", render.DummyFallback)

	m.vidmodespic = m.renderer.LoadPicture("gfx/vidmodes.lmp", render.DummyFallback)

	for i = 0; i < NUM_HELP_PAGES; i++ {
		buf = fmt.Sprintf("gfx/help%d.lmp", i)
		m.helppic[i] = m.renderer.LoadPicture(buf, render.DummyFallback)
	}

	m.ttl_sglpic = m.renderer.LoadPicture("gfx/ttl_sgl.lmp", render.DummyFallback)

	m.sp_menupic = m.renderer.LoadPicture("gfx/sp_menu.lmp", render.DummyFallback)

	m.p_loadpic = m.renderer.LoadPicture("gfx/p_load.lmp", render.DummyFallback)

	m.p_savepic = m.renderer.LoadPicture("gfx/p_save.lmp", render.DummyFallback)

	m.p_multipic = m.renderer.LoadPicture("gfx/p_multi.lmp", render.DummyFallback)

	m.bigboxpic = m.renderer.LoadPicture("gfx/bigbox.lmp", render.DummyFallback)

	m.menuplyrpic = m.renderer.LoadPicture("gfx/menuplyr.lmp", render.DummyFallback)
}

func (m *Menu) M_VidShutdown() {
	var i uint

	m.renderer.FreePicture(m.menuplyrpic)

	m.renderer.FreePicture(m.bigboxpic)

	m.renderer.FreePicture(m.p_multipic)

	m.renderer.FreePicture(m.p_savepic)

	m.renderer.FreePicture(m.p_loadpic)

	m.renderer.FreePicture(m.sp_menupic)

	m.renderer.FreePicture(m.ttl_sglpic)

	for i = 0; i < NUM_HELP_PAGES; i++ {
		m.renderer.FreePicture(m.helppic[i])
	}

	m.renderer.FreePicture(m.vidmodespic)

	m.renderer.FreePicture(m.ttl_cstmpic)

	m.renderer.FreePicture(m.p_optionpic)

	for i = 0; i < 6; i++ {
		m.renderer.FreePicture(m.menudotpic[i])
	}

	m.renderer.FreePicture(m.mainmenupic)
	m.renderer.FreePicture(m.ttl_mainpic)
	m.renderer.FreePicture(m.qplaquepic)
}
