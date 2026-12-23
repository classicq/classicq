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

// control is what an item has next to its label: a slider, a switch, a
// choice. A button has nothing there.
type control interface {
	// draw draws the control in the row y, from the column x on.
	draw(m *Menu, x, y, width uint)
	// key handles a key pressed while the cursor is on the item.
	key(m *Menu, k input.Key)
}

// item is one line of a page: a label and its control. An item without a
// control is a spacer or a caption, and the cursor skips it.
type item struct {
	label   string
	white   bool
	hidden  bool
	control control

	x, y  uint
	index uint // among the selectable items of the page
}

func entry(label string, c control) *item {
	return &item{label: label, control: c}
}

func spacer() *item {
	return &item{}
}

// page is a screen made of a list of items with a cursor.
type page struct {
	items      []*item
	selectable []*item // the shown items that have a control

	cursorRight bool
	parent      menuState

	cursor  uint
	cursorX uint

	extraX     uint
	extraWidth uint
}

func newPage(cursorRight bool, parent menuState, items ...*item) *page {
	p := &page{items: items, cursorRight: cursorRight, parent: parent}
	p.layout()

	return p
}

// layout places the items that are shown and numbers the selectable ones.
func (p *page) layout() {
	var labelWidth uint
	for _, it := range p.items {
		if !it.hidden {
			labelWidth = max(labelWidth, uint(len(it.label)))
		}
	}

	labelStart := uint(56)
	if p.cursorRight {
		p.cursorX = labelStart + labelWidth*8 + 8
	} else {
		p.cursorX = labelStart + 8
		labelStart += 8 * 3
	}

	p.selectable = p.selectable[:0]
	y := uint(32)
	for _, it := range p.items {
		if it.hidden {
			continue
		}

		if it.control != nil {
			it.index = uint(len(p.selectable))
			p.selectable = append(p.selectable, it)
		}

		it.x = labelStart
		if p.cursorRight {
			it.x += (labelWidth - uint(len(it.label))) * 8
		}
		it.y = y

		y += 8
	}

	p.extraX = p.cursorX + 16
	p.extraWidth = 320 - p.extraX - 8
}

func (p *page) show(it *item) {
	if !it.hidden {
		return
	}
	it.hidden = false

	p.layout()

	if it.control != nil && it.index <= p.cursor {
		p.cursor++
	}
}

func (p *page) hide(it *item) {
	it.hidden = true

	if it.control != nil && p.cursor != 0 && it.index <= p.cursor {
		p.cursor--
	}

	p.layout()
}

func (m *Menu) drawPage(p *page) {
	for _, it := range p.items {
		if it.hidden {
			continue
		}

		if it.white {
			m.printWhite(int(it.x), int(it.y), it.label)
		} else {
			m.print(int(it.x), int(it.y), it.label)
		}

		if it.control != nil {
			it.control.draw(m, p.extraX, it.y, p.extraWidth)
		}
	}

	m.drawCharacter(int(p.cursorX), int(p.selectable[p.cursor].y), 12+(int(sys.CurTime*4)&1))
}

func (m *Menu) pageKey(p *page, key input.Key) {
	switch key {
	case input.KeyBackspace, input.KeyEscape:
		if key == input.KeyBackspace {
			m.topMenu = stateNone
		}
		m.leave(p.parent)
	}

	last := uint(len(p.selectable)) - 1

	switch key {
	case input.KeyHome, input.KeyPgUp:
		p.cursor = 0

	case input.KeyEnd, input.KeyPgDn:
		p.cursor = last

	case input.KeyUpArrow:
		if p.cursor == 0 {
			p.cursor = last
		} else {
			p.cursor--
		}

	case input.KeyDownArrow:
		if p.cursor == last {
			p.cursor = 0
		} else {
			p.cursor++
		}

	default:
		p.selectable[p.cursor].control.key(m, key)

		return
	}

	m.mixer.StartLocal("misc/menu1.wav")
}

// button runs a function on Enter.
type button struct {
	action func()
}

func (button) draw(m *Menu, x, y, width uint) {}

func (b button) key(m *Menu, k input.Key) {
	if k == input.KeyEnter {
		m.mixer.StartLocal("misc/menu2.wav")
		b.action()
	}
}

// slider moves a variable between two limits, a step a key. With a negative
// step the knob runs from right to left.
type slider struct {
	cvar           *cvar.Var
	min, max, step float32
}

func (s slider) draw(m *Menu, x, y, width uint) {
	var i int

	position := (qtext.Bound(s.min, s.cvar.Float(), s.max) - s.min) / (s.max - s.min)
	if s.step < 0 {
		position = 1 - position
	}

	m.drawCharacter(int(x), int(y), 128)
	for i = 0; uint(i) < (width/8)-2; i++ {
		m.drawCharacter(int(x)+8+i*8, int(y), 129)
	}
	m.drawCharacter(int(x)+8+i*8, int(y), 130)
	m.drawCharacter(int(float32(x+8)+(position*float32((i-1)*8))), int(y), 131)
}

func (s slider) key(m *Menu, k input.Key) {
	switch k {
	case input.KeyEnter, input.KeyRightArrow:
		s.cvar.SetFloat(qtext.Bound(s.min, s.cvar.Float()+s.step, s.max))

	case input.KeyLeftArrow:
		s.cvar.SetFloat(qtext.Bound(s.min, s.cvar.Float()-s.step, s.max))

	default:
		return
	}

	m.mixer.StartLocal("misc/menu3.wav")
}

// toggle switches a variable between 0 and 1. An inverted one shows 0 as
// on.
type toggle struct {
	cvar   *cvar.Var
	invert bool
}

func (t toggle) draw(m *Menu, x, y, width uint) {
	if (t.cvar.Float() != 0) != t.invert {
		m.print(int(x+8), int(y), "on")
	} else {
		m.print(int(x+8), int(y), "off")
	}
}

func (t toggle) key(m *Menu, k input.Key) {
	switch k {
	case input.KeyEnter, input.KeyRightArrow, input.KeyLeftArrow:
		m.mixer.StartLocal("misc/menu3.wav")
		t.cvar.SetFloat(float32(qmath.Btoi(t.cvar.Float() == 0)))
	}
}

// sign flips the sign of a variable and shows a negative one as on.
type sign struct {
	cvar *cvar.Var
}

func (s sign) draw(m *Menu, x, y, width uint) {
	if s.cvar.Float() < 0 {
		m.print(int(x+8), int(y), "on")
	} else {
		m.print(int(x+8), int(y), "off")
	}
}

func (s sign) key(m *Menu, k input.Key) {
	switch k {
	case input.KeyEnter, input.KeyRightArrow, input.KeyLeftArrow:
		m.mixer.StartLocal("misc/menu3.wav")
		s.cvar.SetFloat(-s.cvar.Float())
	}
}

// choice steps a variable through the numbers of a list of names.
type choice struct {
	cvar   *cvar.Var
	values []string
}

func (c choice) draw(m *Menu, x, y, width uint) {
	value := int(c.cvar.Float())
	if value < 0 || value >= len(c.values) {
		value = 0
	}

	m.print(int(x+8), int(y), c.values[value])
}

func (c choice) key(m *Menu, k input.Key) {
	value := int(c.cvar.Float())

	switch k {
	case input.KeyEnter, input.KeyRightArrow:
		m.mixer.StartLocal("misc/menu2.wav")
		value++
		if value >= len(c.values) {
			value = 0
		}

		c.cvar.SetFloat(float32(value))

	case input.KeyLeftArrow:
		m.mixer.StartLocal("misc/menu2.wav")
		value--
		if value < 0 {
			value = len(c.values) - 1
		}

		c.cvar.SetFloat(float32(value))
	}
}

// preset steps a variable through a rising list of values and shows it on
// a slider with the number next to it.
type preset struct {
	cvar   *cvar.Var
	values []int
}

func (p preset) draw(m *Menu, x, y, width uint) {
	var i int

	v := int(p.cvar.Float())
	lo := p.values[0]
	hi := p.values[len(p.values)-1]

	sliderChars := max(int(width/8)-5, 5)

	position := float32(qtext.Bound(lo, v, hi)-lo) / float32(hi-lo)

	m.drawCharacter(int(x), int(y), 128)
	for i = 0; i < sliderChars-2; i++ {
		m.drawCharacter(int(x)+8+i*8, int(y), 129)
	}
	m.drawCharacter(int(x)+8+i*8, int(y), 130)
	m.drawCharacter(int(float32(x+8)+(position*float32((sliderChars-3)*8))), int(y), 131)

	m.print(int(x)+(sliderChars+1)*8, int(y), qtext.Snprintf(16, "%d", v))
}

func (p preset) key(m *Menu, k input.Key) {
	v := int(p.cvar.Float())
	next := v

	switch k {
	case input.KeyEnter, input.KeyRightArrow:
		next = p.values[len(p.values)-1]
		for _, value := range p.values {
			if value > v {
				next = value
				break
			}
		}

	case input.KeyLeftArrow:
		next = p.values[0]
		for i := len(p.values); i > 0; i-- {
			if p.values[i-1] < v {
				next = p.values[i-1]
				break
			}
		}

	default:
		return
	}

	if next != v {
		p.cvar.SetFloat(float32(next))
		m.mixer.StartLocal("misc/menu3.wav")
	}
}
