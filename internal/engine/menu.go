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

// menu.c -- the framework and the first half of the screens; the rest (single
// player, multiplayer, demos, setup, M_Draw and M_Keydown) follows in menu_screens.go

import (
	"fmt"

	"github.com/classicq/classicq/internal/browser"
	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
	"github.com/classicq/classicq/internal/sound"
	"github.com/classicq/classicq/internal/sys"
)

const NUM_HELP_PAGES = 6

// menuHost is what the menu asks of the layers above it.
type menuHost interface {
	// Quit ends the program.
	Quit()
	// RestartVideo reopens the display with the current video settings.
	RestartVideo()
	// HideConsole takes the console off the screen at once.
	HideConsole()
}

// Menu is the menu: its screens with their cursors and pictures.
type Menu struct {
	host     menuHost
	renderer *render.Renderer
	mixer    *sound.Mixer
	browser  *browser.Browser

	m_state      menustates
	m_topmenu    menustates // set if a submenu was entered via a menu_* command
	m_entersound bool       // play after drawing a frame, so caching won't disrupt the sound

	menuwidth  int
	menuheight int
	m_yofs     int

	multiplayermenu      *MenuList
	optionsmenu          *MenuList
	fpsmenu              *MenuList
	optionsmenu_usemouse *MenuItem

	m_main_cursor    int
	m_options_fs     int
	keys_cursor      int
	bind_grab        bool
	teamcomms_cursor int
	teamcomms_grab   bool
	help_page        int
	m_quit_prevstate menustates
	wasInMenus       bool

	video_typenum                 uint
	video_fullscreenmodecursor    uint
	video_fullscreenmodelistbegin uint
	video_windowmodecursor        uint
	video_windowmodelistbegin     uint
	video_selectedmodeline        string // "" is C's null pointer

	video_verify_oldcvar_width        string
	video_verify_oldcvar_height       string
	video_verify_oldcvar_fullscreen   string
	video_verify_oldcvar_mode         string
	video_verify_oldactive_width      uint
	video_verify_oldactive_height     uint
	video_verify_oldactive_fullscreen bool
	video_verify_oldactive_mode       string
	video_verify_fail_time            float64

	setup_cursor     int
	setup_name       string // char[16]
	setup_team       string
	setup_name_short string
	setup_top        int
	setup_bottom     int

	qplaquepic  *render.Picture
	ttl_mainpic *render.Picture
	mainmenupic *render.Picture
	menudotpic  [6]*render.Picture
	p_optionpic *render.Picture
	ttl_cstmpic *render.Picture
	vidmodespic *render.Picture
	helppic     [NUM_HELP_PAGES]*render.Picture
	ttl_sglpic  *render.Picture
	sp_menupic  *render.Picture
	p_loadpic   *render.Picture
	p_savepic   *render.Picture
	p_multipic  *render.Picture
	bigboxpic   *render.Picture
	menuplyrpic *render.Picture

	demo_currentdir      string
	demo_currentdir_init bool
	demo_prevdemo        string
	demo_cursor          int
	demo_base            int
	demo_sorttype        demo_sort_t
	demo_reversesort     bool
	last_demo_name       string
	last_demo_index      int
	last_demo_length     int
	last_demo_time       float32
	demolist_count       int
	demolist             [MAX_DEMO_FILES]*direntry_t
	demolist_data        [MAX_DEMO_FILES]direntry_t
}

// NewMenu returns a menu that draws through r, plays its sounds on mixer and
// opens b from the multiplayer screen. What it needs from above goes through
// host.
func NewMenu(host menuHost, r *render.Renderer, mixer *sound.Mixer, b *browser.Browser) *Menu {
	return &Menu{
		host:         host,
		renderer:     r,
		mixer:        mixer,
		browser:      b,
		menuwidth:    320,
		menuheight:   240,
		m_options_fs: 2,
	}
}

type menustates int

const (
	m_none menustates = iota
	m_main
	m_singleplayer
	m_load
	m_save
	m_multiplayer
	m_setup
	m_options
	m_video
	m_video_verify
	m_keys
	m_help
	m_quit
	m_gameoptions
	m_fps
	m_demos
	m_teamcomms
)

//=============================================================================
/* Support Routines */

var scr_scaleMenu = cvar.Var{Name: "scr_scaleMenu", Default: "0"}

var scr_centerMenu = cvar.Var{Name: "scr_centerMenu", Default: "1"}

func (m *Menu) M_DrawCharacter(cx, line int, num int) {
	m.renderer.DrawCharacter(cx+((m.menuwidth-320)>>1), line+m.m_yofs, byte(num))
}

func (m *Menu) M_Print(cx, cy int, str string) {
	m.renderer.DrawAltString(cx+((m.menuwidth-320)>>1), cy+m.m_yofs, str)
}

func (m *Menu) M_PrintWhite(cx, cy int, str string) {
	m.renderer.DrawString(cx+((m.menuwidth-320)>>1), cy+m.m_yofs, str)
}

func (m *Menu) M_DrawPic(pic *render.Picture, x, y int, width, height int) {
	m.renderer.DrawPicture(pic, x+((m.menuwidth-320)>>1), y+m.m_yofs, width, height)
}

func (m *Menu) M_DrawFill(x, y int, width, height int, color int) {
	m.renderer.Fill(x+((m.menuwidth-320)>>1), y+m.m_yofs, width, height, color)
}

func (m *Menu) M_DrawTextBox(x, y int, width, lines int) {
	m.renderer.DrawTextBox(x+((m.menuwidth-320)>>1), y+m.m_yofs, width, lines)
}

//=============================================================================

func (m *Menu) M_ToggleMenu_f() {
	m.m_entersound = true

	if input.KeyDest == input.DestMenu {
		if m.m_state != m_main {
			m.M_Menu_Main_f()
			return
		}
		input.KeyDest = input.DestGame
		m.m_state = m_none
		m.renderer.SetMouseGrab(1)
		return
	} else {
		m.renderer.SetMouseGrab(0)
		m.M_Menu_Main_f()
	}
}

func (m *Menu) M_EnterMenu(state menustates) {
	if input.KeyDest != input.DestMenu {
		m.m_topmenu = state
		console.ClearNotify()
		m.host.HideConsole()
	} else {
		m.m_topmenu = m_none
	}

	input.KeyDest = input.DestMenu
	m.m_state = state
	m.m_entersound = true
}

func (m *Menu) M_LeaveMenu(parent menustates) {
	if m.m_topmenu == m.m_state {
		m.m_state = m_none
		input.KeyDest = input.DestGame
		m.renderer.SetMouseGrab(1)
	} else {
		m.m_state = parent
		m.m_entersound = true
	}
}

/* Some less ugly menu crapola */

// C embeds MenuItem at the start of each item type and casts the pointer
// back; sub holds the enclosing item instead. The delete hook has no job here.
type MenuItem struct {
	next         *MenuItem
	label        string
	labellen     uint
	whitelabel   int
	isselectable int
	hidden       int

	selectindex int

	x uint
	y uint

	draw      func(menuitem *MenuItem, extra_x, extra_width uint)
	handlekey func(menuitem *MenuItem, key int)

	sub any
}

type MenuItemButton struct {
	menuitem MenuItem

	callback func()
}

type MenuItemCvarRange struct {
	menuitem MenuItem

	minvalue float32
	maxvalue float32
	step     float32
	cvar     *cvar.Var
}

type MenuItemCvarBoolean struct {
	menuitem MenuItem

	cvar   *cvar.Var
	invert int
}

type MenuItemCvarPosNegBoolean struct {
	menuitem MenuItem

	cvar *cvar.Var
}

type MenuItemCvarMultiSelect struct {
	menuitem MenuItem

	cvar      *cvar.Var
	values    []string
	numvalues int
}

type MenuItemCvarValuePreset struct {
	menuitem MenuItem

	cvar      *cvar.Var
	values    []int
	numvalues uint
}

type MenuList struct {
	error int

	items               *MenuItem
	selectableitemarray []*MenuItem
	numselectableitems  uint

	cursor_right int
	prevmenu     menustates

	cursor   uint
	cursor_x uint
	cursor_y uint

	extra_x     uint
	extra_width uint
}

func Menu_Create(cursor_right int, prevmenu menustates) *MenuList {
	menu := &MenuList{}
	menu.items = nil
	menu.selectableitemarray = nil
	menu.numselectableitems = 0
	menu.error = 0
	menu.cursor = 0

	menu.cursor_right = cursor_right
	menu.prevmenu = prevmenu

	return menu
}

func Menu_Delete(menu *MenuList) {
	if menu == nil {
		return
	}

	menu.items = nil
	menu.selectableitemarray = nil
}

func Menu_Layout(menu *MenuList) {
	var menuitem *MenuItem
	var numselectableitems uint
	var labelwidth uint
	var labelstart uint
	var y uint
	var i uint

	if menu == nil {
		return
	}

	labelwidth = 0
	numselectableitems = 0
	menuitem = menu.items
	for menuitem != nil {
		if menuitem.hidden == 0 {
			if menuitem.labellen > labelwidth {
				labelwidth = menuitem.labellen
			}

			if menuitem.isselectable != 0 {
				numselectableitems++
			}
		}

		menuitem = menuitem.next
	}

	menu.numselectableitems = numselectableitems

	menu.selectableitemarray = make([]*MenuItem, numselectableitems)

	labelstart = 56
	y = 32
	i = 0

	if menu.cursor_right != 0 {
		menu.cursor_x = labelstart + labelwidth*8 + 8
	} else {
		menu.cursor_x = labelstart + 8
		labelstart += 8 * 3
	}

	menuitem = menu.items
	for menuitem != nil {
		if menuitem.hidden == 0 {
			if menuitem.isselectable != 0 {
				menuitem.selectindex = int(i)
				menu.selectableitemarray[i] = menuitem
				i++
			}

			if menu.cursor_right != 0 {
				menuitem.x = labelstart + (labelwidth-menuitem.labellen)*8
			} else {
				menuitem.x = labelstart
			}
			menuitem.y = y

			y += 8
		}

		menuitem = menuitem.next
	}

	menu.cursor_y = 32

	menu.extra_x = menu.cursor_x + 16
	menu.extra_width = 320 - menu.extra_x - 8
}

func (m *Menu) Menu_Draw(menu *MenuList) {
	var menuitem *MenuItem

	if menu == nil || menu.error != 0 {
		return
	}

	menuitem = menu.items
	for menuitem != nil {
		if menuitem.hidden == 0 {
			if menuitem.whitelabel != 0 {
				m.M_PrintWhite(int(menuitem.x), int(menuitem.y), menuitem.label)
			} else {
				m.M_Print(int(menuitem.x), int(menuitem.y), menuitem.label)
			}

			menuitem.draw(menuitem, menu.extra_x, menu.extra_width)
		}

		menuitem = menuitem.next
	}

	m.M_DrawCharacter(int(menu.cursor_x), int(menu.selectableitemarray[menu.cursor].y), 12+(int(sys.CurTime*4)&1))
}

func Menu_ShowItem(menu *MenuList, menuitem *MenuItem) {
	if menu == nil || menuitem == nil {
		return
	}

	menuitem.hidden = 0

	Menu_Layout(menu)

	if menuitem.isselectable != 0 && uint(menuitem.selectindex) <= menu.cursor {
		menu.cursor++
	}
}

func Menu_HideItem(menu *MenuList, menuitem *MenuItem) {
	if menu == nil || menuitem == nil {
		return
	}

	menuitem.hidden = 1

	if menuitem.isselectable != 0 && menu.cursor != 0 && uint(menuitem.selectindex) <= menu.cursor {
		menu.cursor--
	}

	Menu_Layout(menu)
}

func (m *Menu) Menu_HandleKey(menu *MenuList, key int) {
	switch key {
	case int(input.KeyBackspace), int(input.KeyEscape):
		if key == int(input.KeyBackspace) {
			m.m_topmenu = m_none
		}
		if menu != nil {
			m.M_LeaveMenu(menu.prevmenu)
		} else {
			m.M_LeaveMenu(m_main)
		}
	}

	if menu == nil || menu.error != 0 {
		return
	}

	switch key {
	case int(input.KeyHome), int(input.KeyPgUp):
		menu.cursor = 0

	case int(input.KeyEnd), int(input.KeyPgDn):
		menu.cursor = menu.numselectableitems - 1

	case int(input.KeyUpArrow):
		if menu.cursor == 0 {
			menu.cursor = menu.numselectableitems - 1
		} else {
			menu.cursor--
		}

	case int(input.KeyDownArrow):
		if menu.cursor == menu.numselectableitems-1 {
			menu.cursor = 0
		} else {
			menu.cursor++
		}

	default:
		menu.selectableitemarray[menu.cursor].handlekey(menu.selectableitemarray[menu.cursor], key)

		return
	}

	m.mixer.StartLocal("misc/menu1.wav")
}

func MenuItem_SetLabel(menuitem *MenuItem, label string, white int) int {
	menuitem.labellen = uint(len(label))
	menuitem.whitelabel = white
	menuitem.label = label

	return 1
}

func Menu_AddItem(menu *MenuList, menuitem *MenuItem) {
	var mi *MenuItem

	if menuitem == nil {
		menu.error = 1
		return
	}

	menuitem.next = nil

	if menu.items != nil {
		mi = menu.items
		for mi.next != nil {
			mi = mi.next
		}

		mi.next = menuitem
	} else {
		menu.items = menuitem
	}
}

func (m *Menu) MenuItemButton_HandleKey(menuitem *MenuItem, key int) {
	menuitembutton := menuitem.sub.(*MenuItemButton)

	if key == int(input.KeyEnter) {
		m.mixer.StartLocal("misc/menu2.wav")
		menuitembutton.callback()
	}
}

func MenuItemButton_Draw(menuitem *MenuItem, extra_x, extra_width uint) {
}

func (m *Menu) MenuItemButton_Create(label string, white int, callback func()) *MenuItem {
	menuitembutton := &MenuItemButton{}
	if MenuItem_SetLabel(&menuitembutton.menuitem, label, white) != 0 {
		menuitembutton.menuitem.draw = MenuItemButton_Draw
		menuitembutton.menuitem.handlekey = m.MenuItemButton_HandleKey
		menuitembutton.menuitem.isselectable = 1
		menuitembutton.menuitem.hidden = 0
		menuitembutton.menuitem.sub = menuitembutton

		menuitembutton.callback = callback

		return &menuitembutton.menuitem
	}

	return nil
}

func (m *Menu) MenuItemCvarRange_Draw(menuitem *MenuItem, extra_x, extra_width uint) {
	var i int
	var position float32

	menuitemcvarrange := menuitem.sub.(*MenuItemCvarRange)

	position = (qtext.Bound(menuitemcvarrange.minvalue, menuitemcvarrange.cvar.Float(), menuitemcvarrange.maxvalue) - menuitemcvarrange.minvalue) / (menuitemcvarrange.maxvalue - menuitemcvarrange.minvalue)
	if menuitemcvarrange.step < 0 {
		position = 1 - position
	}

	m.M_DrawCharacter(int(extra_x), int(menuitemcvarrange.menuitem.y), 128)
	for i = 0; uint(i) < (extra_width/8)-2; i++ {
		m.M_DrawCharacter(int(extra_x)+8+i*8, int(menuitemcvarrange.menuitem.y), 129)
	}
	m.M_DrawCharacter(int(extra_x)+8+i*8, int(menuitemcvarrange.menuitem.y), 130)
	m.M_DrawCharacter(int(float32(extra_x+8)+(position*float32((i-1)*8))), int(menuitemcvarrange.menuitem.y), 131)
}

func (m *Menu) MenuItemCvarRange_HandleKey(menuitem *MenuItem, key int) {
	menuitemcvarrange := menuitem.sub.(*MenuItemCvarRange)

	switch key {
	case int(input.KeyEnter), int(input.KeyRightArrow):
		menuitemcvarrange.cvar.SetFloat(qtext.Bound(menuitemcvarrange.minvalue, menuitemcvarrange.cvar.Float()+menuitemcvarrange.step, menuitemcvarrange.maxvalue))

	case int(input.KeyLeftArrow):
		menuitemcvarrange.cvar.SetFloat(qtext.Bound(menuitemcvarrange.minvalue, menuitemcvarrange.cvar.Float()-menuitemcvarrange.step, menuitemcvarrange.maxvalue))

	default:
		return
	}

	m.mixer.StartLocal("misc/menu3.wav")
}

func (m *Menu) MenuItemCvarRange_Create(label string, minvalue, maxvalue, step float32, cvar *cvar.Var) *MenuItem {
	menuitemcvarrange := &MenuItemCvarRange{}
	if MenuItem_SetLabel(&menuitemcvarrange.menuitem, label, 0) != 0 {
		menuitemcvarrange.menuitem.draw = m.MenuItemCvarRange_Draw
		menuitemcvarrange.menuitem.handlekey = m.MenuItemCvarRange_HandleKey
		menuitemcvarrange.menuitem.isselectable = 1
		menuitemcvarrange.menuitem.hidden = 0
		menuitemcvarrange.menuitem.sub = menuitemcvarrange

		menuitemcvarrange.minvalue = minvalue
		menuitemcvarrange.maxvalue = maxvalue
		menuitemcvarrange.step = step
		menuitemcvarrange.cvar = cvar

		return &menuitemcvarrange.menuitem
	}

	return nil
}

func (m *Menu) MenuItemCvarBoolean_Draw(menuitem *MenuItem, extra_x, extra_width uint) {
	menuitemcvarboolean := menuitem.sub.(*MenuItemCvarBoolean)

	if (qmath.Btoi(menuitemcvarboolean.cvar.Float() != 0) ^ menuitemcvarboolean.invert) != 0 {
		m.M_Print(int(extra_x+8), int(menuitem.y), "on")
	} else {
		m.M_Print(int(extra_x+8), int(menuitem.y), "off")
	}
}

func (m *Menu) MenuItemCvarBoolean_HandleKey(menuitem *MenuItem, key int) {
	menuitemcvarboolean := menuitem.sub.(*MenuItemCvarBoolean)

	switch key {
	case int(input.KeyEnter), int(input.KeyRightArrow), int(input.KeyLeftArrow):
		m.mixer.StartLocal("misc/menu3.wav")
		menuitemcvarboolean.cvar.SetFloat(float32(qmath.Btoi(menuitemcvarboolean.cvar.Float() == 0)))
	}
}

func (m *Menu) MenuItemCvarBoolean_Create(label string, cvar *cvar.Var, invert int) *MenuItem {
	menuitemcvarboolean := &MenuItemCvarBoolean{}
	if MenuItem_SetLabel(&menuitemcvarboolean.menuitem, label, 0) != 0 {
		menuitemcvarboolean.menuitem.draw = m.MenuItemCvarBoolean_Draw
		menuitemcvarboolean.menuitem.handlekey = m.MenuItemCvarBoolean_HandleKey
		menuitemcvarboolean.menuitem.isselectable = 1
		menuitemcvarboolean.menuitem.hidden = 0
		menuitemcvarboolean.menuitem.sub = menuitemcvarboolean

		menuitemcvarboolean.cvar = cvar
		menuitemcvarboolean.invert = invert

		return &menuitemcvarboolean.menuitem
	}

	return nil
}

func (m *Menu) MenuItemCvarPosNegBoolean_Draw(menuitem *MenuItem, extra_x, extra_width uint) {
	menuitemcvarposnegboolean := menuitem.sub.(*MenuItemCvarPosNegBoolean)

	if menuitemcvarposnegboolean.cvar.Float() < 0 {
		m.M_Print(int(extra_x+8), int(menuitem.y), "on")
	} else {
		m.M_Print(int(extra_x+8), int(menuitem.y), "off")
	}
}

func (m *Menu) MenuItemCvarPosNegBoolean_HandleKey(menuitem *MenuItem, key int) {
	menuitemcvarposnegboolean := menuitem.sub.(*MenuItemCvarPosNegBoolean)

	switch key {
	case int(input.KeyEnter), int(input.KeyRightArrow), int(input.KeyLeftArrow):
		m.mixer.StartLocal("misc/menu3.wav")
		menuitemcvarposnegboolean.cvar.SetFloat(-menuitemcvarposnegboolean.cvar.Float())
	}
}

func (m *Menu) MenuItemCvarPosNegBoolean_Create(label string, cvar *cvar.Var) *MenuItem {
	menuitemcvarposnegboolean := &MenuItemCvarPosNegBoolean{}
	if MenuItem_SetLabel(&menuitemcvarposnegboolean.menuitem, label, 0) != 0 {
		menuitemcvarposnegboolean.menuitem.draw = m.MenuItemCvarPosNegBoolean_Draw
		menuitemcvarposnegboolean.menuitem.handlekey = m.MenuItemCvarPosNegBoolean_HandleKey
		menuitemcvarposnegboolean.menuitem.isselectable = 1
		menuitemcvarposnegboolean.menuitem.hidden = 0
		menuitemcvarposnegboolean.menuitem.sub = menuitemcvarposnegboolean

		menuitemcvarposnegboolean.cvar = cvar

		return &menuitemcvarposnegboolean.menuitem
	}

	return nil
}

func (m *Menu) MenuItemCvarMultiSelect_Draw(menuitem *MenuItem, extra_x, extra_width uint) {
	var value int

	menuitemcvarmultiselect := menuitem.sub.(*MenuItemCvarMultiSelect)

	value = int(menuitemcvarmultiselect.cvar.Float())
	if value < 0 || value >= menuitemcvarmultiselect.numvalues {
		value = 0
	}

	m.M_Print(int(extra_x+8), int(menuitem.y), menuitemcvarmultiselect.values[value])
}

func (m *Menu) MenuItemCvarMultiSelect_HandleKey(menuitem *MenuItem, key int) {
	var value int

	menuitemcvarmultiselect := menuitem.sub.(*MenuItemCvarMultiSelect)

	value = int(menuitemcvarmultiselect.cvar.Float())

	switch key {
	case int(input.KeyEnter), int(input.KeyRightArrow):
		m.mixer.StartLocal("misc/menu2.wav")
		value++
		if value >= menuitemcvarmultiselect.numvalues {
			value = 0
		}

		menuitemcvarmultiselect.cvar.SetFloat(float32(value))

	case int(input.KeyLeftArrow):
		m.mixer.StartLocal("misc/menu2.wav")
		value--
		if value < 0 {
			value = menuitemcvarmultiselect.numvalues - 1
		}

		menuitemcvarmultiselect.cvar.SetFloat(float32(value))
	}
}

func (m *Menu) MenuItemCvarMultiSelect_Create(label string, cvar *cvar.Var, values []string) *MenuItem {
	menuitemcvarmultiselect := &MenuItemCvarMultiSelect{}
	if MenuItem_SetLabel(&menuitemcvarmultiselect.menuitem, label, 0) != 0 {
		menuitemcvarmultiselect.menuitem.draw = m.MenuItemCvarMultiSelect_Draw
		menuitemcvarmultiselect.menuitem.handlekey = m.MenuItemCvarMultiSelect_HandleKey
		menuitemcvarmultiselect.menuitem.isselectable = 1
		menuitemcvarmultiselect.menuitem.hidden = 0
		menuitemcvarmultiselect.menuitem.sub = menuitemcvarmultiselect

		menuitemcvarmultiselect.cvar = cvar
		menuitemcvarmultiselect.values = values

		menuitemcvarmultiselect.numvalues = len(values)

		return &menuitemcvarmultiselect.menuitem
	}

	return nil
}

func (m *Menu) MenuItemCvarValuePreset_Draw(menuitem *MenuItem, extra_x, extra_width uint) {
	var v, min_, max_, i int
	var slider_chars int
	var position float32
	var buf string

	preset := menuitem.sub.(*MenuItemCvarValuePreset)
	v = int(preset.cvar.Float())
	min_ = preset.values[0]
	max_ = preset.values[preset.numvalues-1]

	slider_chars = int(extra_width/8) - 5
	if slider_chars < 5 {
		slider_chars = 5
	}

	position = float32(qtext.Bound(min_, v, max_)-min_) / float32(max_-min_)

	m.M_DrawCharacter(int(extra_x), int(menuitem.y), 128)
	for i = 0; i < slider_chars-2; i++ {
		m.M_DrawCharacter(int(extra_x)+8+i*8, int(menuitem.y), 129)
	}
	m.M_DrawCharacter(int(extra_x)+8+i*8, int(menuitem.y), 130)
	m.M_DrawCharacter(int(float32(extra_x+8)+(position*float32((slider_chars-3)*8))), int(menuitem.y), 131)

	buf = qtext.Snprintf(16, "%d", v)
	m.M_Print(int(extra_x)+(slider_chars+1)*8, int(menuitem.y), buf)
}

func (m *Menu) MenuItemCvarValuePreset_HandleKey(menuitem *MenuItem, key int) {
	var v, new_v int
	var i uint

	preset := menuitem.sub.(*MenuItemCvarValuePreset)
	v = int(preset.cvar.Float())
	new_v = v

	switch key {
	case int(input.KeyEnter), int(input.KeyRightArrow):
		new_v = preset.values[preset.numvalues-1]
		for i = 0; i < preset.numvalues; i++ {
			if preset.values[i] > v {
				new_v = preset.values[i]
				break
			}
		}

	case int(input.KeyLeftArrow):
		new_v = preset.values[0]
		for i = preset.numvalues; i > 0; i-- {
			if preset.values[i-1] < v {
				new_v = preset.values[i-1]
				break
			}
		}

	default:
		return
	}

	if new_v != v {
		preset.cvar.SetFloat(float32(new_v))
		m.mixer.StartLocal("misc/menu3.wav")
	}
}

func (m *Menu) MenuItemCvarValuePreset_Create(label string, cvar *cvar.Var, values []int, numvalues uint) *MenuItem {
	preset := &MenuItemCvarValuePreset{}
	if MenuItem_SetLabel(&preset.menuitem, label, 0) != 0 {
		preset.menuitem.draw = m.MenuItemCvarValuePreset_Draw
		preset.menuitem.handlekey = m.MenuItemCvarValuePreset_HandleKey
		preset.menuitem.isselectable = 1
		preset.menuitem.hidden = 0
		preset.menuitem.sub = preset

		preset.cvar = cvar
		preset.values = values
		preset.numvalues = numvalues

		return &preset.menuitem
	}

	return nil
}

func MenuItemSpacer_Create() *MenuItem {
	menuitem := &MenuItem{}
	if MenuItem_SetLabel(menuitem, "", 0) != 0 {
		menuitem.draw = MenuItemButton_Draw
		menuitem.isselectable = 0
		menuitem.hidden = 0

		return menuitem
	}

	return nil
}

//=============================================================================
/* MAIN MENU */

const MAIN_ITEMS = 4

func (m *Menu) M_Menu_Main_f() {
	m.M_EnterMenu(m_main)
}

func (m *Menu) M_Main_Draw() {
	var f int

	m.M_DrawPic(m.qplaquepic, 16, 4, 32, 144)
	m.M_DrawPic(m.ttl_mainpic, (320-96)/2, 4, 96, 24)
	m.M_DrawPic(m.mainmenupic, 72, 32, 240, 112)

	f = int(sys.CurTime*10) % 6
	m.M_DrawPic(m.menudotpic[f], 54, 32+m.m_main_cursor*20, 16, 24)
}

func (m *Menu) M_Main_Key(key int) {
	switch key {
	case int(input.KeyEscape):
		input.KeyDest = input.DestGame
		m.m_state = m_none
		m.renderer.SetMouseGrab(1)

	case int(input.KeyUpArrow):
		m.mixer.StartLocal("misc/menu1.wav")
		m.m_main_cursor--
		if m.m_main_cursor < 0 {
			m.m_main_cursor = MAIN_ITEMS - 1
		}

	case int(input.KeyDownArrow):
		m.mixer.StartLocal("misc/menu1.wav")
		m.m_main_cursor++
		if m.m_main_cursor >= MAIN_ITEMS {
			m.m_main_cursor = 0
		}

	case int(input.KeyHome), int(input.KeyPgUp):
		m.mixer.StartLocal("misc/menu1.wav")
		m.m_main_cursor = 0

	case int(input.KeyEnd), int(input.KeyPgDn):
		m.mixer.StartLocal("misc/menu1.wav")
		m.m_main_cursor = MAIN_ITEMS - 1

	case int(input.KeyEnter):
		m.m_entersound = true

		switch m.m_main_cursor {
		case 0:
			m.M_Menu_SinglePlayer_f()

		case 1:
			m.M_Menu_MultiPlayer_f()

		case 2:
			m.M_Menu_Options_f()

		case 3:
			m.M_Menu_Quit_f()
		}
	}
}

//=============================================================================
/* OPTIONS MENU */

func (m *Menu) M_Menu_Options_f() {
	m.M_EnterMenu(m_options)
}

func (m *Menu) M_Options_GoToConsole() {
	m.m_state = m_none
	input.KeyDest = input.DestConsole
}

func M_Options_ResetToDefaults() {
	cmd.AddText("exec default.cfg\n")
}

func M_Options_SaveConfiguration() {
	cmd.AddText("cfg_save default.cfg\n")
}

func (m *Menu) M_Options_Draw() {
	var newfs int

	m.M_DrawPic(m.qplaquepic, 16, 4, 32, 144)
	m.M_DrawPic(m.p_optionpic, (320-144)/2, 4, 144, 24)

	newfs = qmath.Btoi(m.renderer.Fullscreen())
	if newfs != m.m_options_fs {
		if newfs != 0 {
			Menu_HideItem(m.optionsmenu, m.optionsmenu_usemouse)
		} else {
			Menu_ShowItem(m.optionsmenu, m.optionsmenu_usemouse)
		}

		m.m_options_fs = newfs
	}

	m.Menu_Draw(m.optionsmenu)
}

//=============================================================================
/* KEYS MENU */

// an empty command is the NULL separator row of C
var bindnames = [][2]string{
	{"+forward", "move forward"},
	{"+back", "move back"},
	{"+moveleft", "move left"},
	{"+moveright", "move right"},
	{"+jump", "jump"},
	{"", ""},
	{"+weapon_rocket", "rocket launcher"},
	{"+weapon_thunderbolt", "thunderbolt"},
	{"+weapon_grenade", "grenade launcher"},
	{"", ""},
	{"+weapon_axe", "axe"},
	{"+weapon_shotgun", "shotgun"},
	{"+weapon_nailgun", "nailgun"},
	{"", ""},
	{"+moveup", "swim up"},
	{"+movedown", "swim down"},
	{"", ""},
	{"+weapon_hook", "CTF grapple hook"},
	{"tossflag", "CTF toss the flag"},
	{"tossrune", "CTF toss the rune"},
	{"", ""},
	{"impulse 12", "noob: prev weapon"},
	{"impulse 10", "noob: next weapon"},
	{"+attack", "noob: attack"},
	{"", ""},
	{"+use", "use"},
	{"messagemode", "say"},
}

var NUMCOMMANDS = len(bindnames)

func (m *Menu) M_Menu_Keys_f() {
	m.M_EnterMenu(m_keys)
}

func M_FindKeysForCommand(command string, twokeys *[2]int) {
	var count, j int

	twokeys[0] = -1
	twokeys[1] = -1
	count = 0

	for j = 0; j < 256; j++ {
		b, ok := input.Binding(input.Key(j))
		if !ok {
			continue
		}
		if b == command {
			if count != 0 {
				if j == twokeys[0]+1 && (twokeys[0] == int(input.KeyLCtrl) || twokeys[0] == int(input.KeyLShift) || twokeys[0] == int(input.KeyLAlt)) {

					twokeys[0]--
					continue
				}
			}
			twokeys[count] = j
			count++
			if count == 2 {

				if input.SidesMatch(input.Key(twokeys[1])) {
					twokeys[1]++
				}
				break
			}
		}
	}
}

func M_UnbindCommand(command string) {
	var j int

	for j = 0; j < 256; j++ {
		b, ok := input.Binding(input.Key(j))
		if !ok {
			continue
		}
		if b == command {
			input.Unbind(input.Key(j))
		}
	}
}

// the keys and team comms screens share their drawing and key handling
func (m *Menu) menuBindingsDraw(names [][2]string, cursor int, grab bool) {
	var x, y, i int
	var keys [2]int
	var name string

	m.M_DrawPic(m.ttl_cstmpic, (320-184)/2, 4, 184, 24)

	if grab {
		m.M_Print(12, 32, "Press a key or button for this action")
	} else {
		m.M_Print(18, 32, "Enter to change, del to clear")
	}

	// search for known bindings
	for i = 0; i < len(names); i++ {
		y = 48 + 8*i

		if names[i][0] == "" {
			continue
		}

		m.M_Print(16, y, names[i][1])

		M_FindKeysForCommand(names[i][0], &keys)

		if keys[0] == -1 {
			m.M_Print(172, y, "???")
		} else {
			name = input.Key(keys[0]).String()
			m.M_Print(172, y, name)
			x = len(name) * 8
			if keys[1] != -1 {
				m.M_Print(172+x+8, y, "or")
				m.M_Print(172+x+32, y, input.Key(keys[1]).String())
			}
		}
	}

	if grab {
		m.M_DrawCharacter(158, 48+cursor*8, '=')
	} else {
		m.M_DrawCharacter(158, 48+cursor*8, 12+(int(sys.CurTime*4)&1))
	}
}

func (m *Menu) menuBindingsKey(names [][2]string, cursor *int, grab *bool, k int) {
	var keys [2]int

	if *grab {
		// defining a key
		m.mixer.StartLocal("misc/menu1.wav")
		if k == int(input.KeyEscape) {
			*grab = false
		} else if k != '`' {
			input.Bind(input.Key(k), names[*cursor][0])
		}

		*grab = false
		return
	}

	switch k {
	case int(input.KeyBackspace), int(input.KeyEscape):
		if k == int(input.KeyBackspace) {
			m.m_topmenu = m_none
		}
		m.M_LeaveMenu(m_options)

	case int(input.KeyLeftArrow), int(input.KeyUpArrow):
		m.mixer.StartLocal("misc/menu1.wav")
		for {
			*cursor--
			if *cursor < 0 {
				*cursor = len(names) - 1
			}
			if names[*cursor][0] != "" {
				break
			}
		}

	case int(input.KeyDownArrow), int(input.KeyRightArrow):
		m.mixer.StartLocal("misc/menu1.wav")
		for {
			*cursor++
			if *cursor >= len(names) {
				*cursor = 0
			}
			if names[*cursor][0] != "" {
				break
			}
		}

	case int(input.KeyHome), int(input.KeyPgUp):
		m.mixer.StartLocal("misc/menu1.wav")
		*cursor = 0
		for names[*cursor][0] == "" {
			*cursor++
		}

	case int(input.KeyEnd), int(input.KeyPgDn):
		m.mixer.StartLocal("misc/menu1.wav")
		*cursor = len(names) - 1
		for names[*cursor][0] == "" {
			*cursor--
		}

	case int(input.KeyEnter): // go into bind mode
		M_FindKeysForCommand(names[*cursor][0], &keys)
		m.mixer.StartLocal("misc/menu2.wav")
		if keys[1] != -1 {
			M_UnbindCommand(names[*cursor][0])
		}
		*grab = true

	case int(input.KeyDel): // delete bindings
		m.mixer.StartLocal("misc/menu2.wav")
		M_UnbindCommand(names[*cursor][0])
	}
}

func (m *Menu) M_Keys_Draw() {
	m.menuBindingsDraw(bindnames, m.keys_cursor, m.bind_grab)
}

func (m *Menu) M_Keys_Key(k int) {
	m.menuBindingsKey(bindnames, &m.keys_cursor, &m.bind_grab, k)
}

//=============================================================================
/* TEAM COMMUNICATION MENU */

var teamcomms_bindnames = [][2]string{
	{"tp_msgreport", "report"},
	{"tp_msgpoint", "point at location"},
	{"tp_msgtook", "took item"},
	{"tp_msgreplace", "replace"},
	{"", ""},
	{"tp_msgquaddead", "quad dead"},
	{"tp_msglost", "lost location"},
	{"tp_msgneed", "need item"},
	{"tp_msgkillme", "kill me"},
	{"", ""},
	{"tp_msggetquad", "get quad"},
	{"tp_msggetpent", "get pent"},
	{"tp_msgenemypwr", "enemy quad"},
	{"tp_msgteampwr", "team power"},
	{"", ""},
	{"tp_msgyesok", "yes/ok"},
	{"tp_msgnocancel", "no/cancel"},
	{"tp_msghelp", "help"},
	{"tp_msgcoming", "coming"},
	{"tp_msgwaiting", "waiting"},
	{"tp_msgsafe", "safe"},
	{"tp_msgslipped", "enemy slipped"},
	{"tp_msgtrick", "trick"},
	{"tp_msgutake", "you take"},
	{"", ""},
	{"messagemode2", "say (team)"},
}

var NUMTEAMCOMMS = len(teamcomms_bindnames)

func (m *Menu) M_Menu_TeamComms_f() {
	m.M_EnterMenu(m_teamcomms)
}

func (m *Menu) M_TeamComms_Draw() {
	m.menuBindingsDraw(teamcomms_bindnames, m.teamcomms_cursor, m.teamcomms_grab)
}

func (m *Menu) M_TeamComms_Key(k int) {
	m.menuBindingsKey(teamcomms_bindnames, &m.teamcomms_cursor, &m.teamcomms_grab, k)
}

//=============================================================================
/* FPS SETTINGS MENU */

func (m *Menu) M_Menu_Fps_f() {
	m.M_EnterMenu(m_fps)
}

var explosiontypevalues = []string{
	"fire + sparks",
	"fire only",
	"teleport",
	"blood",
	"big blood",
	"dbl gunshot",
	"blob effect",
	"big explosion",
}

var muzzleflashvalues = []string{
	"off",
	"on",
	"own off",
}

var deadbodyfiltervalues = []string{
	"off",
	"on (normal)",
	"on (instant)",
}

var rocket2grenadevalues = []string{
	"normal",
	"grenade",
}

var rockettrailvalues = []string{
	"off",
	"normal",
	"grenade",
	"alt normal",
	"slight blood",
	"big blood",
	"tracer 1",
	"tracer 2",
}

var powerupglowvalues = []string{
	"off",
	"on",
	"own off",
}

func M_Fps_FastMode() {
	render.ExplosionType.SetFloat(1)
	client.ExplosionLight.SetFloat(0)
	client.MuzzleFlash.SetFloat(0)
	client.GibFilter.SetFloat(1)
	client.DeadBodyFilter.SetFloat(1)
	client.RocketLight.SetFloat(0)
	client.PowerupGlow.SetFloat(0)
	render.DrawFlame.SetFloat(0)
	render.FastSky.SetFloat(1)
	client.RocketTrail.SetFloat(1)
	client.DamageShift.SetFloat(0)
	client.BonusFlash.SetFloat(0)
	render.FlashBlend.SetFloat(1)
	render.DynamicLights.SetFloat(0)
	render.PartExplosions.SetFloat(0)
	render.PartTrails.SetFloat(0)
	render.PartSpikes.SetFloat(0)
	render.PartGunshots.SetFloat(0)
	render.PartBlood.SetFloat(0)
	render.PartTeleSplash.SetFloat(0)
	render.PartBlobs.SetFloat(0)
	render.PartLavaSplash.SetFloat(0)
	render.PartInferno.SetFloat(0)
}

func M_Fps_HighQuality() {
	render.ExplosionType.SetFloat(0)
	client.ExplosionLight.SetFloat(1)
	client.MuzzleFlash.SetFloat(1)
	client.GibFilter.SetFloat(0)
	client.DeadBodyFilter.SetFloat(0)
	client.RocketLight.SetFloat(1)
	client.PowerupGlow.SetFloat(2)
	render.DrawFlame.SetFloat(1)
	render.FastSky.SetFloat(0)
	client.RocketTrail.SetFloat(1)
	client.DamageShift.SetFloat(1)
	client.BonusFlash.SetFloat(1)
	render.FlashBlend.SetFloat(0)
	render.DynamicLights.SetFloat(1)
	render.PartExplosions.SetFloat(1)
	render.PartTrails.SetFloat(1)
	render.PartSpikes.SetFloat(1)
	render.PartGunshots.SetFloat(1)
	render.PartBlood.SetFloat(1)
	render.PartTeleSplash.SetFloat(1)
	render.PartBlobs.SetFloat(1)
	render.PartLavaSplash.SetFloat(1)
	render.PartInferno.SetFloat(1)
}

func (m *Menu) M_Fps_Draw() {
	m.M_DrawPic(m.qplaquepic, 16, 4, 32, 144)
	m.M_DrawPic(m.ttl_cstmpic, (320-184)/2, 4, 184, 24)

	m.Menu_Draw(m.fpsmenu)
}

//=============================================================================
/* VIDEO MENU */

func (m *Menu) M_Menu_Video_Verify_Revert() {
	render.VideoWidth.SetFloat(float32(m.video_verify_oldactive_width))
	render.VideoHeight.SetFloat(float32(m.video_verify_oldactive_height))
	render.VideoFullscreen.SetFloat(float32(qmath.Btoi(m.video_verify_oldactive_fullscreen)))
	render.VideoMode.Set(m.video_verify_oldactive_mode)
	m.host.RestartVideo()
	render.VideoWidth.Set(m.video_verify_oldcvar_width)
	render.VideoHeight.Set(m.video_verify_oldcvar_height)
	render.VideoFullscreen.Set(m.video_verify_oldcvar_fullscreen)
	render.VideoMode.Set(m.video_verify_oldcvar_mode)
}

func (m *Menu) M_Menu_Video_Verify_Cleanup() {
	m.video_verify_oldcvar_width = ""
	m.video_verify_oldcvar_height = ""
	m.video_verify_oldcvar_fullscreen = ""
	m.video_verify_oldcvar_mode = ""
	m.video_verify_oldactive_mode = ""
}

func (m *Menu) M_Menu_Video_Verify_f() {
	m.video_verify_oldcvar_width = render.VideoWidth.String()
	m.video_verify_oldcvar_height = render.VideoHeight.String()
	m.video_verify_oldcvar_fullscreen = render.VideoFullscreen.String()
	m.video_verify_oldcvar_mode = render.VideoMode.String()

	m.video_verify_oldactive_width = m.renderer.WindowWidth()
	m.video_verify_oldactive_height = m.renderer.WindowHeight()
	m.video_verify_oldactive_fullscreen = m.renderer.Fullscreen()
	m.video_verify_oldactive_mode = m.renderer.Mode()

	render.VideoMode.Set(m.video_selectedmodeline)
	render.VideoFullscreen.SetFloat(1)
	m.host.RestartVideo()

	m.video_verify_fail_time = sys.CurTime + 15

	m.M_EnterMenu(m_video_verify)
}

func (m *Menu) M_Video_Verify_Draw() {
	var timeremaining int
	var buf string
	var middle uint

	if scr_centerMenu.Float() != 0 {
		middle = 100
	} else {
		middle = 36 + 8
	}

	m.M_Print(160-(32*4), int(middle)-36, "Testing your selected video mode")
	m.M_Print(160-(38*4), int(middle)-28, "If you can see this text, then press y")
	m.M_Print(160-(36*4), int(middle)-20, "to verify that this video mode works")

	timeremaining = int(m.video_verify_fail_time - sys.CurTime)
	if timeremaining < 0 {
		timeremaining = 0
	}

	buf = qtext.Snprintf(40, "Reverting in %d seconds", timeremaining)

	m.M_PrintWhite(160-(len(buf)*4), int(middle)-4, buf)

	m.M_Print(160-(35*4), int(middle)+12, "Press escape or n to cancel setting")
	m.M_Print(160-(15*4), int(middle)+20, "this video mode")

}

func (m *Menu) M_Video_Verify_Key(key int) {
	switch key {
	case int(input.KeyBackspace), int(input.KeyEscape), 'n':
		m.M_Menu_Video_Verify_Revert()
		m.M_Menu_Video_Verify_Cleanup()
		m.M_LeaveMenu(m_video)

	case 'y':
		m.M_Menu_Video_Verify_Cleanup()
		m.M_LeaveMenu(m_video)
	}
}

var windowedresolutions = [...]struct {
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

var windowedresolutionnames = [...]string{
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

const NUMWINDOWEDRESOLUTIONS = uint(len(windowedresolutions))

func (m *Menu) M_Menu_Video_f() {
	m.M_EnterMenu(m_video)

	if render.VideoFullscreen.Float() != 0 {
		if render.VideoMode.String() != "" {
			m.video_typenum = 2
		} else {
			m.video_typenum = 1
		}
	} else {
		m.video_typenum = 0
	}

	m.video_fullscreenmodelistbegin = 0
	m.video_windowmodelistbegin = 0
}

var video_displaytypes = [...]string{
	"Windowed",
	"Fullscreen, native desktop",
	"Fullscreen, custom mode",
}

func (m *Menu) M_Video_Draw() {
	var vidmodes []string
	var t string
	var modestring string
	var i uint
	var j uint
	var maxwidth uint
	var bottom uint
	var modelines uint
	var curmode string

	if scr_centerMenu.Float() != 0 {
		bottom = 200
	} else {
		bottom = uint(m.menuheight)
	}

	m.M_DrawPic(m.vidmodespic, (320-216)/2, 4, 216, 24)

	curmode = m.renderer.Mode()

	m.M_Print(160-(6*8)-4, 36, "Current mode:")
	if m.renderer.Fullscreen() {
		modestring = fmt.Sprintf("Fullscreen, %dx%d", m.renderer.WindowWidth(), m.renderer.WindowHeight())

		if curmode != "" {
			t = render.ModeDescription(curmode)
			if t != "" {
				modestring = qtext.Truncate(t, 40)
			}
		}
	} else {
		modestring = fmt.Sprintf("Windowed, %dx%d", m.renderer.WindowWidth(), m.renderer.WindowHeight())
	}

	m.M_Print(160-(len(modestring)*4), 44, modestring)

	m.M_Print(160-(6*8)-4, 60, "Display type:")
	m.M_Print(160-((len(video_displaytypes[m.video_typenum])*8)/2), 68, video_displaytypes[m.video_typenum])

	modelines = (bottom - 32 - 92) / 8

	if m.video_typenum == 0 {
		if m.video_windowmodecursor >= NUMWINDOWEDRESOLUTIONS {
			m.video_windowmodecursor = NUMWINDOWEDRESOLUTIONS - 1
		}

		if m.video_windowmodecursor < m.video_windowmodelistbegin {
			m.video_windowmodelistbegin = m.video_windowmodecursor
		} else if m.video_windowmodecursor >= modelines+m.video_windowmodelistbegin {
			m.video_windowmodelistbegin = m.video_windowmodecursor - modelines + 1
		}

		maxwidth = 0 /* 16 */
		for i = 0; i < NUMWINDOWEDRESOLUTIONS; i++ {
			if uint(len(windowedresolutionnames[i])) > maxwidth {
				maxwidth = uint(len(windowedresolutionnames[i]))
			}
		}

		m.M_Print(160-((16*8)/2), 84, "Available modes:")
		for i, j = m.video_windowmodelistbegin, 0; i < NUMWINDOWEDRESOLUTIONS && j < modelines; i, j = i+1, j+1 {
			if !m.renderer.Fullscreen() && m.renderer.WindowWidth() == windowedresolutions[i].width && m.renderer.WindowHeight() == windowedresolutions[i].height {
				m.M_PrintWhite(160-int((maxwidth*8)/2), 92+int(j)*8, windowedresolutionnames[i])
			} else {
				m.M_Print(160-int((maxwidth*8)/2), 92+int(j)*8, windowedresolutionnames[i])
			}
		}

		m.M_DrawCharacter(160-int((maxwidth*8)/2)-16, 92+int(m.video_windowmodecursor-m.video_windowmodelistbegin)*8, 12+(int(sys.CurTime*4)&1))
	} else if m.video_typenum == 2 {
		vidmodes = render.ModeList()
		if vidmodes != nil {
			maxwidth = 16
			for i = 0; i < uint(len(vidmodes)); i++ {
				t = render.ModeDescription(vidmodes[i])
				if t != "" {
					if uint(len(t)) > maxwidth {
						maxwidth = uint(len(t))
					}
				}
			}

			if m.video_fullscreenmodecursor >= i {
				if i > 0 {
					m.video_fullscreenmodecursor = i - 1
				} else {
					m.video_fullscreenmodecursor = 0
				}
			}

			if m.video_fullscreenmodecursor < m.video_fullscreenmodelistbegin {
				m.video_fullscreenmodelistbegin = m.video_fullscreenmodecursor
			} else if m.video_fullscreenmodecursor >= modelines+m.video_fullscreenmodelistbegin {
				m.video_fullscreenmodelistbegin = m.video_fullscreenmodecursor - modelines + 1
			}

			if maxwidth > uint((m.menuwidth/8)-4) {
				maxwidth = uint((m.menuwidth / 8) - 4)
			}

			m.M_Print(160-int((maxwidth*8)/2), 84, "Available modes:")
			for i, j = m.video_fullscreenmodelistbegin, 0; i < uint(len(vidmodes)) && j < modelines; i, j = i+1, j+1 {
				t = render.ModeDescription(vidmodes[i])
				if t != "" {
					if curmode == vidmodes[i] {
						m.M_PrintWhite(160-int((maxwidth*8)/2), 92+int(j)*8, t)
					} else {
						m.M_Print(160-int((maxwidth*8)/2), 92+int(j)*8, t)
					}
				} else {
					m.M_Print(160-int((maxwidth*8)/2), 92+int(j)*8, "Unknown")
				}
			}

			m.video_selectedmodeline = vidmodes[m.video_fullscreenmodecursor]

			if m.video_fullscreenmodecursor < m.video_fullscreenmodelistbegin {
				m.video_fullscreenmodelistbegin = m.video_fullscreenmodecursor
			} else if m.video_fullscreenmodecursor >= modelines+m.video_fullscreenmodelistbegin {
				m.video_fullscreenmodelistbegin = m.video_fullscreenmodecursor - modelines + 1
			}

			m.M_DrawCharacter(160-int((maxwidth*8)/2)-16, 92+int(m.video_fullscreenmodecursor-m.video_fullscreenmodelistbegin)*8, 12+(int(sys.CurTime*4)&1))
		}
	}

	m.M_Print(160-(37*4), int(bottom)-24, "Left/right arrows change display type")
	m.M_Print(160-(35*4), int(bottom)-16, "Up/down arrows scroll the mode list")
	m.M_Print(160-(20*4), int(bottom)-8, "Enter selects a mode")
}

func (m *Menu) M_Video_Key(key int) {
	switch key {
	case int(input.KeyBackspace), int(input.KeyEscape):
		if key == int(input.KeyBackspace) {
			m.m_topmenu = m_none
		}
		m.video_selectedmodeline = ""
		m.M_LeaveMenu(m_options)

	case int(input.KeyUpArrow):
		m.mixer.StartLocal("misc/menu1.wav")

		if m.video_typenum == 0 {
			if m.video_windowmodecursor != 0 {
				m.video_windowmodecursor--
			}
		} else if m.video_typenum == 2 {
			if m.video_fullscreenmodecursor != 0 {
				m.video_fullscreenmodecursor--
			}
		}
	case int(input.KeyDownArrow):
		m.mixer.StartLocal("misc/menu1.wav")

		if m.video_typenum == 0 && m.video_windowmodecursor < NUMWINDOWEDRESOLUTIONS-1 {
			m.video_windowmodecursor++
		} else if m.video_typenum == 2 {
			m.video_fullscreenmodecursor++
		}

	case int(input.KeyLeftArrow):
		m.mixer.StartLocal("misc/menu1.wav")

		if m.video_typenum != 0 {
			m.video_typenum--
		} else {
			m.video_typenum = 1
		}

	case int(input.KeyRightArrow):
		m.mixer.StartLocal("misc/menu1.wav")

		m.video_typenum++
		if m.video_typenum > 1 {
			m.video_typenum = 0
		}

	case int(input.KeyEnter):
		m.m_entersound = true

		if m.video_typenum == 0 {
			if !(!m.renderer.Fullscreen() && m.renderer.WindowWidth() == windowedresolutions[m.video_windowmodecursor].width && m.renderer.WindowHeight() == windowedresolutions[m.video_windowmodecursor].height) {
				render.VideoWidth.SetFloat(float32(windowedresolutions[m.video_windowmodecursor].width))
				render.VideoHeight.SetFloat(float32(windowedresolutions[m.video_windowmodecursor].height))
				render.VideoFullscreen.SetFloat(0)
				cmd.AddText("vid_restart\n")
			}
		} else if m.video_typenum == 1 {
			render.VideoFullscreen.SetFloat(1)
			render.VideoMode.Set("")
			cmd.AddText("vid_restart\n")
		} else if m.video_typenum == 2 && m.video_selectedmodeline != "" {
			m.M_Menu_Video_Verify_f()
		}
	}
}

//=============================================================================
/* HELP MENU */

func (m *Menu) M_Menu_Help_f() {
	m.M_EnterMenu(m_help)
	m.help_page = 0
}

func (m *Menu) M_Help_Draw() {
	m.M_DrawPic(m.helppic[m.help_page], 0, 0, 320, 200)
}

func (m *Menu) M_Help_Key(key int) {
	switch key {
	case int(input.KeyBackspace), int(input.KeyEscape):
		if key == int(input.KeyBackspace) {
			m.m_topmenu = m_none
		}
		m.M_LeaveMenu(m_main)

	case int(input.KeyUpArrow), int(input.KeyRightArrow):
		m.m_entersound = true
		m.help_page++
		if m.help_page >= NUM_HELP_PAGES {
			m.help_page = 0
		}

	case int(input.KeyDownArrow), int(input.KeyLeftArrow):
		m.m_entersound = true
		m.help_page--
		if m.help_page < 0 {
			m.help_page = NUM_HELP_PAGES - 1
		}
	}

}

//=============================================================================
/* QUIT MENU */

func (m *Menu) M_Menu_Quit_f() {
	if client.ConfirmQuit.Float() != 0 {
		if m.m_state == m_quit {
			return
		}
		m.wasInMenus = (input.KeyDest == input.DestMenu)
		m.m_quit_prevstate = m.m_state
		sys.Rand() // keeps the rand() sequence of C, which picks a quit message here
		m.M_EnterMenu(m_quit)
	} else {
		m.host.Quit()
	}
}

func (m *Menu) M_Quit_Key(key int) {
	switch key {
	case int(input.KeyEscape), 'n', 'N':
		if m.wasInMenus {
			m.m_state = m.m_quit_prevstate
			m.m_entersound = true
		} else {
			input.KeyDest = input.DestGame
			m.m_state = m_none
			m.renderer.SetMouseGrab(1)
		}

	case int(input.KeyEnter), 'Y', 'y':
		input.KeyDest = input.DestConsole
		m.host.Quit()

	default:
	}
}
