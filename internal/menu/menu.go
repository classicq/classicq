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

const numHelpPages = 6

// Host is what the menu asks of the layers above it.
type Host interface {
	// Quit ends the program.
	Quit()
	// RestartVideo reopens the display with the current video settings.
	RestartVideo()
	// HideConsole takes the console off the screen at once.
	HideConsole()
}

// Menu is the menu: its screens with their cursors and pictures.
type Menu struct {
	host     Host
	renderer *render.Renderer
	mixer    *sound.Mixer
	browser  *browser.Browser

	state      menuState
	topMenu    menuState // set if a submenu was entered via a menu_* command
	enterSound bool      // play after drawing a frame, so caching won't disrupt the sound

	width   int
	height  int
	yOffset int

	multiplayerPage *page
	optionsPage     *page
	fpsPage         *page
	useMouseItem    *item

	mainCursor        int
	optionsFullscreen int
	keysCursor        int
	bindGrab          bool
	teamCommsCursor   int
	teamCommsGrab     bool
	helpPage          int
	quitPrevState     menuState
	wasInMenus        bool

	videoType             uint
	videoFullscreenCursor uint
	videoFullscreenBegin  uint
	videoWindowCursor     uint
	videoWindowBegin      uint
	videoSelectedMode     string // "" is C's null pointer

	verifyOldCvarWidth        string
	verifyOldCvarHeight       string
	verifyOldCvarFullscreen   string
	verifyOldCvarMode         string
	verifyOldActiveWidth      uint
	verifyOldActiveHeight     uint
	verifyOldActiveFullscreen bool
	verifyOldActiveMode       string
	verifyFailTime            float64

	setupCursor    int
	setupName      string // char[16]
	setupTeam      string
	setupNameShort string
	setupTop       int
	setupBottom    int

	plaquePic         *render.Picture
	mainTitlePic      *render.Picture
	mainMenuPic       *render.Picture
	dotPics           [6]*render.Picture
	optionsTitlePic   *render.Picture
	customizeTitlePic *render.Picture
	videoTitlePic     *render.Picture
	helpPics          [numHelpPages]*render.Picture
	singleTitlePic    *render.Picture
	singleMenuPic     *render.Picture
	loadTitlePic      *render.Picture
	saveTitlePic      *render.Picture
	multiTitlePic     *render.Picture
	bigBoxPic         *render.Picture
	playerPic         *render.Picture

	demoDir        string
	demoDirInit    bool
	demoPrev       string
	demoCursor     int
	demoBase       int
	demoSort       demoSortType
	demoReverse    bool
	lastDemoName   string
	lastDemoIndex  int
	lastDemoLength int
	lastDemoTime   float32
	demoCount      int
	demoList       [maxDemoFiles]*dirEntry
	demoData       [maxDemoFiles]dirEntry
}

// New returns a menu that draws through r, plays its sounds on mixer and
// opens b from the multiplayer screen. What it needs from above goes through
// host.
func New(host Host, r *render.Renderer, mixer *sound.Mixer, b *browser.Browser) *Menu {
	return &Menu{
		host:              host,
		renderer:          r,
		mixer:             mixer,
		browser:           b,
		width:             320,
		height:            240,
		optionsFullscreen: 2,
	}
}

type menuState int

const (
	stateNone menuState = iota
	stateMain
	stateSinglePlayer
	stateLoad
	stateSave
	stateMultiplayer
	stateSetup
	stateOptions
	stateVideo
	stateVideoVerify
	stateKeys
	stateHelp
	stateQuit
	stateGameOptions
	stateFPS
	stateDemos
	stateTeamComms
)

//=============================================================================
/* Support Routines */

var scaleMenu = cvar.Var{Name: "scr_scaleMenu", Default: "0"}

var centerMenu = cvar.Var{Name: "scr_centerMenu", Default: "1"}

func (m *Menu) drawCharacter(cx, line int, num int) {
	m.renderer.DrawCharacter(cx+((m.width-320)>>1), line+m.yOffset, byte(num))
}

func (m *Menu) print(cx, cy int, str string) {
	m.renderer.DrawAltString(cx+((m.width-320)>>1), cy+m.yOffset, str)
}

func (m *Menu) printWhite(cx, cy int, str string) {
	m.renderer.DrawString(cx+((m.width-320)>>1), cy+m.yOffset, str)
}

func (m *Menu) drawPic(pic *render.Picture, x, y int, width, height int) {
	m.renderer.DrawPicture(pic, x+((m.width-320)>>1), y+m.yOffset, width, height)
}

func (m *Menu) fill(x, y int, width, height int, color int) {
	m.renderer.Fill(x+((m.width-320)>>1), y+m.yOffset, width, height, color)
}

func (m *Menu) drawTextBox(x, y int, width, lines int) {
	m.renderer.DrawTextBox(x+((m.width-320)>>1), y+m.yOffset, width, lines)
}

//=============================================================================

func (m *Menu) Toggle() {
	m.enterSound = true

	if input.KeyDest == input.DestMenu {
		if m.state != stateMain {
			m.mainCommand()
			return
		}
		input.KeyDest = input.DestGame
		m.state = stateNone
		m.renderer.SetMouseGrab(1)
		return
	} else {
		m.renderer.SetMouseGrab(0)
		m.mainCommand()
	}
}

func (m *Menu) enter(state menuState) {
	if input.KeyDest != input.DestMenu {
		m.topMenu = state
		console.ClearNotify()
		m.host.HideConsole()
	} else {
		m.topMenu = stateNone
	}

	input.KeyDest = input.DestMenu
	m.state = state
	m.enterSound = true
}

func (m *Menu) leave(parent menuState) {
	if m.topMenu == m.state {
		m.state = stateNone
		input.KeyDest = input.DestGame
		m.renderer.SetMouseGrab(1)
	} else {
		m.state = parent
		m.enterSound = true
	}
}

/* Some less ugly menu crapola */

// item is one line of a page. sub is what it is a part of: the button, the
// slider and so on.
type item struct {
	next       *item
	label      string
	labelLen   uint
	whiteLabel int
	selectable int
	hidden     int

	selectIndex int

	x uint
	y uint

	draw      func(it *item, extraX, extraWidth uint)
	handleKey func(it *item, key int)

	sub any
}

type buttonItem struct {
	item item

	callback func()
}

type rangeItem struct {
	item item

	min  float32
	max  float32
	step float32
	cvar *cvar.Var
}

type boolItem struct {
	item item

	cvar   *cvar.Var
	invert int
}

type signItem struct {
	item item

	cvar *cvar.Var
}

type selectItem struct {
	item item

	cvar      *cvar.Var
	values    []string
	numValues int
}

type presetItem struct {
	item item

	cvar      *cvar.Var
	values    []int
	numValues uint
}

type page struct {
	failed int

	items         *item
	selectable    []*item
	numSelectable uint

	cursorRight int
	parent      menuState

	cursor  uint
	cursorX uint
	cursorY uint

	extraX     uint
	extraWidth uint
}

func newPage(cursorRight int, parent menuState) *page {
	menu := &page{}
	menu.items = nil
	menu.selectable = nil
	menu.numSelectable = 0
	menu.failed = 0
	menu.cursor = 0

	menu.cursorRight = cursorRight
	menu.parent = parent

	return menu
}

func (menu *page) clear() {
	if menu == nil {
		return
	}

	menu.items = nil
	menu.selectable = nil
}

func (menu *page) layout() {
	var it *item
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
	it = menu.items
	for it != nil {
		if it.hidden == 0 {
			if it.labelLen > labelwidth {
				labelwidth = it.labelLen
			}

			if it.selectable != 0 {
				numselectableitems++
			}
		}

		it = it.next
	}

	menu.numSelectable = numselectableitems

	menu.selectable = make([]*item, numselectableitems)

	labelstart = 56
	y = 32
	i = 0

	if menu.cursorRight != 0 {
		menu.cursorX = labelstart + labelwidth*8 + 8
	} else {
		menu.cursorX = labelstart + 8
		labelstart += 8 * 3
	}

	it = menu.items
	for it != nil {
		if it.hidden == 0 {
			if it.selectable != 0 {
				it.selectIndex = int(i)
				menu.selectable[i] = it
				i++
			}

			if menu.cursorRight != 0 {
				it.x = labelstart + (labelwidth-it.labelLen)*8
			} else {
				it.x = labelstart
			}
			it.y = y

			y += 8
		}

		it = it.next
	}

	menu.cursorY = 32

	menu.extraX = menu.cursorX + 16
	menu.extraWidth = 320 - menu.extraX - 8
}

func (m *Menu) drawPage(menu *page) {
	var it *item

	if menu == nil || menu.failed != 0 {
		return
	}

	it = menu.items
	for it != nil {
		if it.hidden == 0 {
			if it.whiteLabel != 0 {
				m.printWhite(int(it.x), int(it.y), it.label)
			} else {
				m.print(int(it.x), int(it.y), it.label)
			}

			it.draw(it, menu.extraX, menu.extraWidth)
		}

		it = it.next
	}

	m.drawCharacter(int(menu.cursorX), int(menu.selectable[menu.cursor].y), 12+(int(sys.CurTime*4)&1))
}

func (menu *page) show(it *item) {
	if menu == nil || it == nil {
		return
	}

	it.hidden = 0

	menu.layout()

	if it.selectable != 0 && uint(it.selectIndex) <= menu.cursor {
		menu.cursor++
	}
}

func (menu *page) hide(it *item) {
	if menu == nil || it == nil {
		return
	}

	it.hidden = 1

	if it.selectable != 0 && menu.cursor != 0 && uint(it.selectIndex) <= menu.cursor {
		menu.cursor--
	}

	menu.layout()
}

func (m *Menu) pageKey(menu *page, key int) {
	switch key {
	case int(input.KeyBackspace), int(input.KeyEscape):
		if key == int(input.KeyBackspace) {
			m.topMenu = stateNone
		}
		if menu != nil {
			m.leave(menu.parent)
		} else {
			m.leave(stateMain)
		}
	}

	if menu == nil || menu.failed != 0 {
		return
	}

	switch key {
	case int(input.KeyHome), int(input.KeyPgUp):
		menu.cursor = 0

	case int(input.KeyEnd), int(input.KeyPgDn):
		menu.cursor = menu.numSelectable - 1

	case int(input.KeyUpArrow):
		if menu.cursor == 0 {
			menu.cursor = menu.numSelectable - 1
		} else {
			menu.cursor--
		}

	case int(input.KeyDownArrow):
		if menu.cursor == menu.numSelectable-1 {
			menu.cursor = 0
		} else {
			menu.cursor++
		}

	default:
		menu.selectable[menu.cursor].handleKey(menu.selectable[menu.cursor], key)

		return
	}

	m.mixer.StartLocal("misc/menu1.wav")
}

func (it *item) setLabel(label string, white int) int {
	it.labelLen = uint(len(label))
	it.whiteLabel = white
	it.label = label

	return 1
}

func (menu *page) add(it *item) {
	var mi *item

	if it == nil {
		menu.failed = 1
		return
	}

	it.next = nil

	if menu.items != nil {
		mi = menu.items
		for mi.next != nil {
			mi = mi.next
		}

		mi.next = it
	} else {
		menu.items = it
	}
}

func (m *Menu) buttonKey(it *item, key int) {
	menuitembutton := it.sub.(*buttonItem)

	if key == int(input.KeyEnter) {
		m.mixer.StartLocal("misc/menu2.wav")
		menuitembutton.callback()
	}
}

func drawButton(it *item, extraX, extraWidth uint) {
}

func (m *Menu) newButton(label string, white int, callback func()) *item {
	menuitembutton := &buttonItem{}
	if menuitembutton.item.setLabel(label, white) != 0 {
		menuitembutton.item.draw = drawButton
		menuitembutton.item.handleKey = m.buttonKey
		menuitembutton.item.selectable = 1
		menuitembutton.item.hidden = 0
		menuitembutton.item.sub = menuitembutton

		menuitembutton.callback = callback

		return &menuitembutton.item
	}

	return nil
}

func (m *Menu) drawRange(it *item, extraX, extraWidth uint) {
	var i int
	var position float32

	menuitemcvarrange := it.sub.(*rangeItem)

	position = (qtext.Bound(menuitemcvarrange.min, menuitemcvarrange.cvar.Float(), menuitemcvarrange.max) - menuitemcvarrange.min) / (menuitemcvarrange.max - menuitemcvarrange.min)
	if menuitemcvarrange.step < 0 {
		position = 1 - position
	}

	m.drawCharacter(int(extraX), int(menuitemcvarrange.item.y), 128)
	for i = 0; uint(i) < (extraWidth/8)-2; i++ {
		m.drawCharacter(int(extraX)+8+i*8, int(menuitemcvarrange.item.y), 129)
	}
	m.drawCharacter(int(extraX)+8+i*8, int(menuitemcvarrange.item.y), 130)
	m.drawCharacter(int(float32(extraX+8)+(position*float32((i-1)*8))), int(menuitemcvarrange.item.y), 131)
}

func (m *Menu) rangeKey(it *item, key int) {
	menuitemcvarrange := it.sub.(*rangeItem)

	switch key {
	case int(input.KeyEnter), int(input.KeyRightArrow):
		menuitemcvarrange.cvar.SetFloat(qtext.Bound(menuitemcvarrange.min, menuitemcvarrange.cvar.Float()+menuitemcvarrange.step, menuitemcvarrange.max))

	case int(input.KeyLeftArrow):
		menuitemcvarrange.cvar.SetFloat(qtext.Bound(menuitemcvarrange.min, menuitemcvarrange.cvar.Float()-menuitemcvarrange.step, menuitemcvarrange.max))

	default:
		return
	}

	m.mixer.StartLocal("misc/menu3.wav")
}

func (m *Menu) newRange(label string, minvalue, maxvalue, step float32, cvar *cvar.Var) *item {
	menuitemcvarrange := &rangeItem{}
	if menuitemcvarrange.item.setLabel(label, 0) != 0 {
		menuitemcvarrange.item.draw = m.drawRange
		menuitemcvarrange.item.handleKey = m.rangeKey
		menuitemcvarrange.item.selectable = 1
		menuitemcvarrange.item.hidden = 0
		menuitemcvarrange.item.sub = menuitemcvarrange

		menuitemcvarrange.min = minvalue
		menuitemcvarrange.max = maxvalue
		menuitemcvarrange.step = step
		menuitemcvarrange.cvar = cvar

		return &menuitemcvarrange.item
	}

	return nil
}

func (m *Menu) drawBool(it *item, extraX, extraWidth uint) {
	menuitemcvarboolean := it.sub.(*boolItem)

	if (qmath.Btoi(menuitemcvarboolean.cvar.Float() != 0) ^ menuitemcvarboolean.invert) != 0 {
		m.print(int(extraX+8), int(it.y), "on")
	} else {
		m.print(int(extraX+8), int(it.y), "off")
	}
}

func (m *Menu) boolKey(it *item, key int) {
	menuitemcvarboolean := it.sub.(*boolItem)

	switch key {
	case int(input.KeyEnter), int(input.KeyRightArrow), int(input.KeyLeftArrow):
		m.mixer.StartLocal("misc/menu3.wav")
		menuitemcvarboolean.cvar.SetFloat(float32(qmath.Btoi(menuitemcvarboolean.cvar.Float() == 0)))
	}
}

func (m *Menu) newBool(label string, cvar *cvar.Var, invert int) *item {
	menuitemcvarboolean := &boolItem{}
	if menuitemcvarboolean.item.setLabel(label, 0) != 0 {
		menuitemcvarboolean.item.draw = m.drawBool
		menuitemcvarboolean.item.handleKey = m.boolKey
		menuitemcvarboolean.item.selectable = 1
		menuitemcvarboolean.item.hidden = 0
		menuitemcvarboolean.item.sub = menuitemcvarboolean

		menuitemcvarboolean.cvar = cvar
		menuitemcvarboolean.invert = invert

		return &menuitemcvarboolean.item
	}

	return nil
}

func (m *Menu) drawSign(it *item, extraX, extraWidth uint) {
	menuitemcvarposnegboolean := it.sub.(*signItem)

	if menuitemcvarposnegboolean.cvar.Float() < 0 {
		m.print(int(extraX+8), int(it.y), "on")
	} else {
		m.print(int(extraX+8), int(it.y), "off")
	}
}

func (m *Menu) signKey(it *item, key int) {
	menuitemcvarposnegboolean := it.sub.(*signItem)

	switch key {
	case int(input.KeyEnter), int(input.KeyRightArrow), int(input.KeyLeftArrow):
		m.mixer.StartLocal("misc/menu3.wav")
		menuitemcvarposnegboolean.cvar.SetFloat(-menuitemcvarposnegboolean.cvar.Float())
	}
}

func (m *Menu) newSign(label string, cvar *cvar.Var) *item {
	menuitemcvarposnegboolean := &signItem{}
	if menuitemcvarposnegboolean.item.setLabel(label, 0) != 0 {
		menuitemcvarposnegboolean.item.draw = m.drawSign
		menuitemcvarposnegboolean.item.handleKey = m.signKey
		menuitemcvarposnegboolean.item.selectable = 1
		menuitemcvarposnegboolean.item.hidden = 0
		menuitemcvarposnegboolean.item.sub = menuitemcvarposnegboolean

		menuitemcvarposnegboolean.cvar = cvar

		return &menuitemcvarposnegboolean.item
	}

	return nil
}

func (m *Menu) drawSelect(it *item, extraX, extraWidth uint) {
	var value int

	menuitemcvarmultiselect := it.sub.(*selectItem)

	value = int(menuitemcvarmultiselect.cvar.Float())
	if value < 0 || value >= menuitemcvarmultiselect.numValues {
		value = 0
	}

	m.print(int(extraX+8), int(it.y), menuitemcvarmultiselect.values[value])
}

func (m *Menu) selectKey(it *item, key int) {
	var value int

	menuitemcvarmultiselect := it.sub.(*selectItem)

	value = int(menuitemcvarmultiselect.cvar.Float())

	switch key {
	case int(input.KeyEnter), int(input.KeyRightArrow):
		m.mixer.StartLocal("misc/menu2.wav")
		value++
		if value >= menuitemcvarmultiselect.numValues {
			value = 0
		}

		menuitemcvarmultiselect.cvar.SetFloat(float32(value))

	case int(input.KeyLeftArrow):
		m.mixer.StartLocal("misc/menu2.wav")
		value--
		if value < 0 {
			value = menuitemcvarmultiselect.numValues - 1
		}

		menuitemcvarmultiselect.cvar.SetFloat(float32(value))
	}
}

func (m *Menu) newSelect(label string, cvar *cvar.Var, values []string) *item {
	menuitemcvarmultiselect := &selectItem{}
	if menuitemcvarmultiselect.item.setLabel(label, 0) != 0 {
		menuitemcvarmultiselect.item.draw = m.drawSelect
		menuitemcvarmultiselect.item.handleKey = m.selectKey
		menuitemcvarmultiselect.item.selectable = 1
		menuitemcvarmultiselect.item.hidden = 0
		menuitemcvarmultiselect.item.sub = menuitemcvarmultiselect

		menuitemcvarmultiselect.cvar = cvar
		menuitemcvarmultiselect.values = values

		menuitemcvarmultiselect.numValues = len(values)

		return &menuitemcvarmultiselect.item
	}

	return nil
}

func (m *Menu) drawPreset(it *item, extraX, extraWidth uint) {
	var v, lo, hi, i int
	var sliderChars int
	var position float32
	var buf string

	preset := it.sub.(*presetItem)
	v = int(preset.cvar.Float())
	lo = preset.values[0]
	hi = preset.values[preset.numValues-1]

	sliderChars = int(extraWidth/8) - 5
	if sliderChars < 5 {
		sliderChars = 5
	}

	position = float32(qtext.Bound(lo, v, hi)-lo) / float32(hi-lo)

	m.drawCharacter(int(extraX), int(it.y), 128)
	for i = 0; i < sliderChars-2; i++ {
		m.drawCharacter(int(extraX)+8+i*8, int(it.y), 129)
	}
	m.drawCharacter(int(extraX)+8+i*8, int(it.y), 130)
	m.drawCharacter(int(float32(extraX+8)+(position*float32((sliderChars-3)*8))), int(it.y), 131)

	buf = qtext.Snprintf(16, "%d", v)
	m.print(int(extraX)+(sliderChars+1)*8, int(it.y), buf)
}

func (m *Menu) presetKey(it *item, key int) {
	var v, next int
	var i uint

	preset := it.sub.(*presetItem)
	v = int(preset.cvar.Float())
	next = v

	switch key {
	case int(input.KeyEnter), int(input.KeyRightArrow):
		next = preset.values[preset.numValues-1]
		for i = 0; i < preset.numValues; i++ {
			if preset.values[i] > v {
				next = preset.values[i]
				break
			}
		}

	case int(input.KeyLeftArrow):
		next = preset.values[0]
		for i = preset.numValues; i > 0; i-- {
			if preset.values[i-1] < v {
				next = preset.values[i-1]
				break
			}
		}

	default:
		return
	}

	if next != v {
		preset.cvar.SetFloat(float32(next))
		m.mixer.StartLocal("misc/menu3.wav")
	}
}

func (m *Menu) newPreset(label string, cvar *cvar.Var, values []int, numvalues uint) *item {
	preset := &presetItem{}
	if preset.item.setLabel(label, 0) != 0 {
		preset.item.draw = m.drawPreset
		preset.item.handleKey = m.presetKey
		preset.item.selectable = 1
		preset.item.hidden = 0
		preset.item.sub = preset

		preset.cvar = cvar
		preset.values = values
		preset.numValues = numvalues

		return &preset.item
	}

	return nil
}

func newSpacer() *item {
	it := &item{}
	if it.setLabel("", 0) != 0 {
		it.draw = drawButton
		it.selectable = 0
		it.hidden = 0

		return it
	}

	return nil
}

//=============================================================================
/* MAIN MENU */

const mainItems = 4

func (m *Menu) mainCommand() {
	m.enter(stateMain)
}

func (m *Menu) drawMain() {
	var f int

	m.drawPic(m.plaquePic, 16, 4, 32, 144)
	m.drawPic(m.mainTitlePic, (320-96)/2, 4, 96, 24)
	m.drawPic(m.mainMenuPic, 72, 32, 240, 112)

	f = int(sys.CurTime*10) % 6
	m.drawPic(m.dotPics[f], 54, 32+m.mainCursor*20, 16, 24)
}

func (m *Menu) mainKey(key int) {
	switch key {
	case int(input.KeyEscape):
		input.KeyDest = input.DestGame
		m.state = stateNone
		m.renderer.SetMouseGrab(1)

	case int(input.KeyUpArrow):
		m.mixer.StartLocal("misc/menu1.wav")
		m.mainCursor--
		if m.mainCursor < 0 {
			m.mainCursor = mainItems - 1
		}

	case int(input.KeyDownArrow):
		m.mixer.StartLocal("misc/menu1.wav")
		m.mainCursor++
		if m.mainCursor >= mainItems {
			m.mainCursor = 0
		}

	case int(input.KeyHome), int(input.KeyPgUp):
		m.mixer.StartLocal("misc/menu1.wav")
		m.mainCursor = 0

	case int(input.KeyEnd), int(input.KeyPgDn):
		m.mixer.StartLocal("misc/menu1.wav")
		m.mainCursor = mainItems - 1

	case int(input.KeyEnter):
		m.enterSound = true

		switch m.mainCursor {
		case 0:
			m.singlePlayerCommand()

		case 1:
			m.multiplayerCommand()

		case 2:
			m.optionsCommand()

		case 3:
			m.AskQuit()
		}
	}
}

//=============================================================================
/* OPTIONS MENU */

func (m *Menu) optionsCommand() {
	m.enter(stateOptions)
}

func (m *Menu) goToConsole() {
	m.state = stateNone
	input.KeyDest = input.DestConsole
}

func resetToDefaults() {
	cmd.AddText("exec default.cfg\n")
}

func saveConfiguration() {
	cmd.AddText("cfg_save default.cfg\n")
}

func (m *Menu) drawOptions() {
	var newfs int

	m.drawPic(m.plaquePic, 16, 4, 32, 144)
	m.drawPic(m.optionsTitlePic, (320-144)/2, 4, 144, 24)

	newfs = qmath.Btoi(m.renderer.Fullscreen())
	if newfs != m.optionsFullscreen {
		if newfs != 0 {
			m.optionsPage.hide(m.useMouseItem)
		} else {
			m.optionsPage.show(m.useMouseItem)
		}

		m.optionsFullscreen = newfs
	}

	m.drawPage(m.optionsPage)
}

//=============================================================================
/* KEYS MENU */

// an empty command is the NULL separator row of C
var bindNames = [][2]string{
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

var NUMCOMMANDS = len(bindNames)

func (m *Menu) keysCommand() {
	m.enter(stateKeys)
}

func findKeysForCommand(command string, pair *[2]int) {
	var count, j int

	pair[0] = -1
	pair[1] = -1
	count = 0

	for j = 0; j < 256; j++ {
		b, ok := input.Binding(input.Key(j))
		if !ok {
			continue
		}
		if b == command {
			if count != 0 {
				if j == pair[0]+1 && (pair[0] == int(input.KeyLCtrl) || pair[0] == int(input.KeyLShift) || pair[0] == int(input.KeyLAlt)) {

					pair[0]--
					continue
				}
			}
			pair[count] = j
			count++
			if count == 2 {

				if input.SidesMatch(input.Key(pair[1])) {
					pair[1]++
				}
				break
			}
		}
	}
}

func unbindCommand(command string) {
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
func (m *Menu) drawBindings(names [][2]string, cursor int, grab bool) {
	var x, y, i int
	var keys [2]int
	var name string

	m.drawPic(m.customizeTitlePic, (320-184)/2, 4, 184, 24)

	if grab {
		m.print(12, 32, "Press a key or button for this action")
	} else {
		m.print(18, 32, "Enter to change, del to clear")
	}

	// search for known bindings
	for i = 0; i < len(names); i++ {
		y = 48 + 8*i

		if names[i][0] == "" {
			continue
		}

		m.print(16, y, names[i][1])

		findKeysForCommand(names[i][0], &keys)

		if keys[0] == -1 {
			m.print(172, y, "???")
		} else {
			name = input.Key(keys[0]).String()
			m.print(172, y, name)
			x = len(name) * 8
			if keys[1] != -1 {
				m.print(172+x+8, y, "or")
				m.print(172+x+32, y, input.Key(keys[1]).String())
			}
		}
	}

	if grab {
		m.drawCharacter(158, 48+cursor*8, '=')
	} else {
		m.drawCharacter(158, 48+cursor*8, 12+(int(sys.CurTime*4)&1))
	}
}

func (m *Menu) bindingsKey(names [][2]string, cursor *int, grab *bool, k int) {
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
			m.topMenu = stateNone
		}
		m.leave(stateOptions)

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
		findKeysForCommand(names[*cursor][0], &keys)
		m.mixer.StartLocal("misc/menu2.wav")
		if keys[1] != -1 {
			unbindCommand(names[*cursor][0])
		}
		*grab = true

	case int(input.KeyDel): // delete bindings
		m.mixer.StartLocal("misc/menu2.wav")
		unbindCommand(names[*cursor][0])
	}
}

func (m *Menu) drawKeys() {
	m.drawBindings(bindNames, m.keysCursor, m.bindGrab)
}

func (m *Menu) keysKey(k int) {
	m.bindingsKey(bindNames, &m.keysCursor, &m.bindGrab, k)
}

//=============================================================================
/* TEAM COMMUNICATION MENU */

var teamCommsBindNames = [][2]string{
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

var NUMTEAMCOMMS = len(teamCommsBindNames)

func (m *Menu) teamCommsCommand() {
	m.enter(stateTeamComms)
}

func (m *Menu) drawTeamComms() {
	m.drawBindings(teamCommsBindNames, m.teamCommsCursor, m.teamCommsGrab)
}

func (m *Menu) teamCommsKey(k int) {
	m.bindingsKey(teamCommsBindNames, &m.teamCommsCursor, &m.teamCommsGrab, k)
}

//=============================================================================
/* FPS SETTINGS MENU */

func (m *Menu) fpsCommand() {
	m.enter(stateFPS)
}

var explosionTypeValues = []string{
	"fire + sparks",
	"fire only",
	"teleport",
	"blood",
	"big blood",
	"dbl gunshot",
	"blob effect",
	"big explosion",
}

var muzzleFlashValues = []string{
	"off",
	"on",
	"own off",
}

var deadBodyFilterValues = []string{
	"off",
	"on (normal)",
	"on (instant)",
}

var rocketToGrenadeValues = []string{
	"normal",
	"grenade",
}

var rocketTrailValues = []string{
	"off",
	"normal",
	"grenade",
	"alt normal",
	"slight blood",
	"big blood",
	"tracer 1",
	"tracer 2",
}

var powerupGlowValues = []string{
	"off",
	"on",
	"own off",
}

func fpsFastMode() {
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

func fpsHighQuality() {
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

func (m *Menu) drawFPS() {
	m.drawPic(m.plaquePic, 16, 4, 32, 144)
	m.drawPic(m.customizeTitlePic, (320-184)/2, 4, 184, 24)

	m.drawPage(m.fpsPage)
}

//=============================================================================
/* VIDEO MENU */

func (m *Menu) videoVerifyRevert() {
	render.VideoWidth.SetFloat(float32(m.verifyOldActiveWidth))
	render.VideoHeight.SetFloat(float32(m.verifyOldActiveHeight))
	render.VideoFullscreen.SetFloat(float32(qmath.Btoi(m.verifyOldActiveFullscreen)))
	render.VideoMode.Set(m.verifyOldActiveMode)
	m.host.RestartVideo()
	render.VideoWidth.Set(m.verifyOldCvarWidth)
	render.VideoHeight.Set(m.verifyOldCvarHeight)
	render.VideoFullscreen.Set(m.verifyOldCvarFullscreen)
	render.VideoMode.Set(m.verifyOldCvarMode)
}

func (m *Menu) videoVerifyCleanup() {
	m.verifyOldCvarWidth = ""
	m.verifyOldCvarHeight = ""
	m.verifyOldCvarFullscreen = ""
	m.verifyOldCvarMode = ""
	m.verifyOldActiveMode = ""
}

func (m *Menu) videoVerifyCommand() {
	m.verifyOldCvarWidth = render.VideoWidth.String()
	m.verifyOldCvarHeight = render.VideoHeight.String()
	m.verifyOldCvarFullscreen = render.VideoFullscreen.String()
	m.verifyOldCvarMode = render.VideoMode.String()

	m.verifyOldActiveWidth = m.renderer.WindowWidth()
	m.verifyOldActiveHeight = m.renderer.WindowHeight()
	m.verifyOldActiveFullscreen = m.renderer.Fullscreen()
	m.verifyOldActiveMode = m.renderer.Mode()

	render.VideoMode.Set(m.videoSelectedMode)
	render.VideoFullscreen.SetFloat(1)
	m.host.RestartVideo()

	m.verifyFailTime = sys.CurTime + 15

	m.enter(stateVideoVerify)
}

func (m *Menu) drawVideoVerify() {
	var timeremaining int
	var buf string
	var middle uint

	if centerMenu.Float() != 0 {
		middle = 100
	} else {
		middle = 36 + 8
	}

	m.print(160-(32*4), int(middle)-36, "Testing your selected video mode")
	m.print(160-(38*4), int(middle)-28, "If you can see this text, then press y")
	m.print(160-(36*4), int(middle)-20, "to verify that this video mode works")

	timeremaining = int(m.verifyFailTime - sys.CurTime)
	if timeremaining < 0 {
		timeremaining = 0
	}

	buf = qtext.Snprintf(40, "Reverting in %d seconds", timeremaining)

	m.printWhite(160-(len(buf)*4), int(middle)-4, buf)

	m.print(160-(35*4), int(middle)+12, "Press escape or n to cancel setting")
	m.print(160-(15*4), int(middle)+20, "this video mode")

}

func (m *Menu) videoVerifyKey(key int) {
	switch key {
	case int(input.KeyBackspace), int(input.KeyEscape), 'n':
		m.videoVerifyRevert()
		m.videoVerifyCleanup()
		m.leave(stateVideo)

	case 'y':
		m.videoVerifyCleanup()
		m.leave(stateVideo)
	}
}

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

	m.videoFullscreenBegin = 0
	m.videoWindowBegin = 0
}

var videoDisplayTypes = [...]string{
	"Windowed",
	"Fullscreen, native desktop",
	"Fullscreen, custom mode",
}

func (m *Menu) drawVideo() {
	var vidmodes []string
	var t string
	var modestring string
	var i uint
	var j uint
	var maxwidth uint
	var bottom uint
	var modelines uint
	var curmode string

	if centerMenu.Float() != 0 {
		bottom = 200
	} else {
		bottom = uint(m.height)
	}

	m.drawPic(m.videoTitlePic, (320-216)/2, 4, 216, 24)

	curmode = m.renderer.Mode()

	m.print(160-(6*8)-4, 36, "Current mode:")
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
	} else if m.videoType == 2 {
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

			if m.videoFullscreenCursor >= i {
				if i > 0 {
					m.videoFullscreenCursor = i - 1
				} else {
					m.videoFullscreenCursor = 0
				}
			}

			if m.videoFullscreenCursor < m.videoFullscreenBegin {
				m.videoFullscreenBegin = m.videoFullscreenCursor
			} else if m.videoFullscreenCursor >= modelines+m.videoFullscreenBegin {
				m.videoFullscreenBegin = m.videoFullscreenCursor - modelines + 1
			}

			if maxwidth > uint((m.width/8)-4) {
				maxwidth = uint((m.width / 8) - 4)
			}

			m.print(160-int((maxwidth*8)/2), 84, "Available modes:")
			for i, j = m.videoFullscreenBegin, 0; i < uint(len(vidmodes)) && j < modelines; i, j = i+1, j+1 {
				t = render.ModeDescription(vidmodes[i])
				if t != "" {
					if curmode == vidmodes[i] {
						m.printWhite(160-int((maxwidth*8)/2), 92+int(j)*8, t)
					} else {
						m.print(160-int((maxwidth*8)/2), 92+int(j)*8, t)
					}
				} else {
					m.print(160-int((maxwidth*8)/2), 92+int(j)*8, "Unknown")
				}
			}

			m.videoSelectedMode = vidmodes[m.videoFullscreenCursor]

			if m.videoFullscreenCursor < m.videoFullscreenBegin {
				m.videoFullscreenBegin = m.videoFullscreenCursor
			} else if m.videoFullscreenCursor >= modelines+m.videoFullscreenBegin {
				m.videoFullscreenBegin = m.videoFullscreenCursor - modelines + 1
			}

			m.drawCharacter(160-int((maxwidth*8)/2)-16, 92+int(m.videoFullscreenCursor-m.videoFullscreenBegin)*8, 12+(int(sys.CurTime*4)&1))
		}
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
		m.videoSelectedMode = ""
		m.leave(stateOptions)

	case int(input.KeyUpArrow):
		m.mixer.StartLocal("misc/menu1.wav")

		if m.videoType == 0 {
			if m.videoWindowCursor != 0 {
				m.videoWindowCursor--
			}
		} else if m.videoType == 2 {
			if m.videoFullscreenCursor != 0 {
				m.videoFullscreenCursor--
			}
		}
	case int(input.KeyDownArrow):
		m.mixer.StartLocal("misc/menu1.wav")

		if m.videoType == 0 && m.videoWindowCursor < numWindowedResolutions-1 {
			m.videoWindowCursor++
		} else if m.videoType == 2 {
			m.videoFullscreenCursor++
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
		} else if m.videoType == 2 && m.videoSelectedMode != "" {
			m.videoVerifyCommand()
		}
	}
}

//=============================================================================
/* HELP MENU */

func (m *Menu) helpCommand() {
	m.enter(stateHelp)
	m.helpPage = 0
}

func (m *Menu) drawHelp() {
	m.drawPic(m.helpPics[m.helpPage], 0, 0, 320, 200)
}

func (m *Menu) helpKey(key int) {
	switch key {
	case int(input.KeyBackspace), int(input.KeyEscape):
		if key == int(input.KeyBackspace) {
			m.topMenu = stateNone
		}
		m.leave(stateMain)

	case int(input.KeyUpArrow), int(input.KeyRightArrow):
		m.enterSound = true
		m.helpPage++
		if m.helpPage >= numHelpPages {
			m.helpPage = 0
		}

	case int(input.KeyDownArrow), int(input.KeyLeftArrow):
		m.enterSound = true
		m.helpPage--
		if m.helpPage < 0 {
			m.helpPage = numHelpPages - 1
		}
	}

}

//=============================================================================
/* QUIT MENU */

func (m *Menu) AskQuit() {
	if client.ConfirmQuit.Float() != 0 {
		if m.state == stateQuit {
			return
		}
		m.wasInMenus = (input.KeyDest == input.DestMenu)
		m.quitPrevState = m.state
		sys.Rand() // keeps the rand() sequence of C, which picks a quit message here
		m.enter(stateQuit)
	} else {
		m.host.Quit()
	}
}

func (m *Menu) quitKey(key int) {
	switch key {
	case int(input.KeyEscape), 'n', 'N':
		if m.wasInMenus {
			m.state = m.quitPrevState
			m.enterSound = true
		} else {
			input.KeyDest = input.DestGame
			m.state = stateNone
			m.renderer.SetMouseGrab(1)
		}

	case int(input.KeyEnter), 'Y', 'y':
		input.KeyDest = input.DestConsole
		m.host.Quit()

	default:
	}
}
