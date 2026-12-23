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
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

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

// page is a screen made of a list of items with a cursor.
type page struct {
	failed int

	items         *item
	selectable    []*item
	numSelectable uint

	cursorRight int
	parent      menuState

	cursor  uint
	cursorX uint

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

func (p *page) clear() {
	if p == nil {
		return
	}

	p.items = nil
	p.selectable = nil
}

func (p *page) add(it *item) {
	var mi *item

	if it == nil {
		p.failed = 1
		return
	}

	it.next = nil

	if p.items != nil {
		mi = p.items
		for mi.next != nil {
			mi = mi.next
		}

		mi.next = it
	} else {
		p.items = it
	}
}

func (p *page) layout() {
	var it *item
	var numselectableitems uint
	var labelwidth uint
	var labelstart uint
	var y uint
	var i uint

	if p == nil {
		return
	}

	labelwidth = 0
	numselectableitems = 0
	it = p.items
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

	p.numSelectable = numselectableitems

	p.selectable = make([]*item, numselectableitems)

	labelstart = 56
	y = 32
	i = 0

	if p.cursorRight != 0 {
		p.cursorX = labelstart + labelwidth*8 + 8
	} else {
		p.cursorX = labelstart + 8
		labelstart += 8 * 3
	}

	it = p.items
	for it != nil {
		if it.hidden == 0 {
			if it.selectable != 0 {
				it.selectIndex = int(i)
				p.selectable[i] = it
				i++
			}

			if p.cursorRight != 0 {
				it.x = labelstart + (labelwidth-it.labelLen)*8
			} else {
				it.x = labelstart
			}
			it.y = y

			y += 8
		}

		it = it.next
	}

	p.extraX = p.cursorX + 16
	p.extraWidth = 320 - p.extraX - 8
}

func (p *page) show(it *item) {
	if p == nil || it == nil {
		return
	}

	it.hidden = 0

	p.layout()

	if it.selectable != 0 && uint(it.selectIndex) <= p.cursor {
		p.cursor++
	}
}

func (p *page) hide(it *item) {
	if p == nil || it == nil {
		return
	}

	it.hidden = 1

	if it.selectable != 0 && p.cursor != 0 && uint(it.selectIndex) <= p.cursor {
		p.cursor--
	}

	p.layout()
}

func (it *item) setLabel(label string, white int) int {
	it.labelLen = uint(len(label))
	it.whiteLabel = white
	it.label = label

	return 1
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

func drawButton(it *item, extraX, extraWidth uint) {
}

func (m *Menu) buttonKey(it *item, key int) {
	menuitembutton := it.sub.(*buttonItem)

	if key == int(input.KeyEnter) {
		m.mixer.StartLocal("misc/menu2.wav")
		menuitembutton.callback()
	}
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
