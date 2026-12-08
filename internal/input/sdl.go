// Copyright (C) 2026 classicQ contributors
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

package input

import (
	"github.com/classicq/classicq/internal/sdl"
)

const queueSize = 256

type keyEvent struct {
	key  Key
	down bool
}

// Queue collects the key events and the mouse movement of a window until
// the client asks for them.
type Queue struct {
	keys [queueSize]keyEvent
	head uint
	tail uint

	dx float32
	dy float32
}

// keyFromSDL returns zero for a key the game has no number for.
func keyFromSDL(sym sdl.Keycode) Key {
	switch sym {
	case sdl.SDLK_TAB:
		return KeyTab
	case sdl.SDLK_RETURN:
		return KeyEnter
	case sdl.SDLK_ESCAPE:
		return KeyEscape
	case sdl.SDLK_SPACE:
		return KeySpace
	case sdl.SDLK_BACKSPACE:
		return KeyBackspace

	case sdl.SDLK_CAPSLOCK:
		return KeyCapsLock
	case sdl.SDLK_PRINTSCREEN:
		return KeyPrintScreen
	case sdl.SDLK_SCROLLLOCK:
		return KeyScrollLock
	case sdl.SDLK_PAUSE:
		return KeyPause

	case sdl.SDLK_UP:
		return KeyUpArrow
	case sdl.SDLK_DOWN:
		return KeyDownArrow
	case sdl.SDLK_LEFT:
		return KeyLeftArrow
	case sdl.SDLK_RIGHT:
		return KeyRightArrow

	case sdl.SDLK_LALT:
		return KeyLAlt
	case sdl.SDLK_RALT:
		return KeyRAlt
	case sdl.SDLK_LCTRL:
		return KeyLCtrl
	case sdl.SDLK_RCTRL:
		return KeyRCtrl
	case sdl.SDLK_LSHIFT:
		return KeyLShift
	case sdl.SDLK_RSHIFT:
		return KeyRShift

	case sdl.SDLK_F1:
		return KeyF1
	case sdl.SDLK_F2:
		return KeyF2
	case sdl.SDLK_F3:
		return KeyF3
	case sdl.SDLK_F4:
		return KeyF4
	case sdl.SDLK_F5:
		return KeyF5
	case sdl.SDLK_F6:
		return KeyF6
	case sdl.SDLK_F7:
		return KeyF7
	case sdl.SDLK_F8:
		return KeyF8
	case sdl.SDLK_F9:
		return KeyF9
	case sdl.SDLK_F10:
		return KeyF10
	case sdl.SDLK_F11:
		return KeyF11
	case sdl.SDLK_F12:
		return KeyF12

	case sdl.SDLK_INSERT:
		return KeyIns
	case sdl.SDLK_DELETE:
		return KeyDel
	case sdl.SDLK_PAGEUP:
		return KeyPgUp
	case sdl.SDLK_PAGEDOWN:
		return KeyPgDn
	case sdl.SDLK_HOME:
		return KeyHome
	case sdl.SDLK_END:
		return KeyEnd

	case sdl.SDLK_LGUI:
		return KeyLWin
	case sdl.SDLK_RGUI:
		return KeyRWin
	case sdl.SDLK_MENU:
		return KeyMenu

	case sdl.SDLK_NUMLOCKCLEAR:
		return KeyKPNumLock
	case sdl.SDLK_KP_DIVIDE:
		return KeyKPSlash
	case sdl.SDLK_KP_MULTIPLY:
		return KeyKPStar
	case sdl.SDLK_KP_MINUS:
		return KeyKPMinus
	case sdl.SDLK_KP_PLUS:
		return KeyKPPlus
	case sdl.SDLK_KP_ENTER:
		return KeyKPEnter
	case sdl.SDLK_KP_PERIOD:
		return KeyKPDel
	case sdl.SDLK_KP_0:
		return KeyKPIns
	case sdl.SDLK_KP_1:
		return KeyKPEnd
	case sdl.SDLK_KP_2:
		return KeyKPDownArrow
	case sdl.SDLK_KP_3:
		return KeyKPPgDn
	case sdl.SDLK_KP_4:
		return KeyKPLeftArrow
	case sdl.SDLK_KP_5:
		return KeyKP5
	case sdl.SDLK_KP_6:
		return KeyKPRightArrow
	case sdl.SDLK_KP_7:
		return KeyKPHome
	case sdl.SDLK_KP_8:
		return KeyKPUpArrow
	case sdl.SDLK_KP_9:
		return KeyKPPgUp

	default:
		if sym >= 32 && sym < 127 {
			return Key(sym)
		}
		return 0
	}
}

func (q *Queue) push(k Key, down bool) {
	next := (q.head + 1) % queueSize
	if next == q.tail {
		return
	}
	q.keys[q.head].key = k
	q.keys[q.head].down = down
	q.head = next
}

// Handle takes a key, mouse button, wheel or mouse motion event. Key events
// are dropped while the queue is full.
func (q *Queue) Handle(ev *sdl.Event) {
	switch ev.Type() {
	case sdl.EVENT_KEY_DOWN, sdl.EVENT_KEY_UP:
		var k Key
		if ev.Key().Scancode == sdl.SCANCODE_GRAVE {
			k = '`'
		} else {
			k = keyFromSDL(ev.Key().Key)
		}
		if k != 0 {
			q.push(k, ev.Type() == sdl.EVENT_KEY_DOWN)
		}

	case sdl.EVENT_MOUSE_BUTTON_DOWN, sdl.EVENT_MOUSE_BUTTON_UP:
		var k Key
		switch int(ev.Button().Button) {
		case sdl.BUTTON_LEFT:
			k = KeyMouse1
		case sdl.BUTTON_RIGHT:
			k = KeyMouse2
		case sdl.BUTTON_MIDDLE:
			k = KeyMouse3
		case sdl.BUTTON_X1:
			k = KeyMouse4
		case sdl.BUTTON_X2:
			k = KeyMouse5
		}
		if k != 0 {
			q.push(k, ev.Type() == sdl.EVENT_MOUSE_BUTTON_DOWN)
		}

	case sdl.EVENT_MOUSE_WHEEL:
		// IntegerY folds fractional touchpad deltas into whole ticks
		ticks := int(ev.Wheel().IntegerY)
		k := KeyWheelDown
		if ticks > 0 {
			k = KeyWheelUp
		}
		if ticks < 0 {
			ticks = -ticks
		}
		for ; ticks > 0; ticks-- {
			q.push(k, true)
			q.push(k, false)
		}

	case sdl.EVENT_MOUSE_MOTION:
		q.dx += ev.Motion().Xrel
		q.dy += ev.Motion().Yrel
	}
}

// Next takes the oldest key event off the queue.
func (q *Queue) Next() (key Key, down, ok bool) {
	if q.head == q.tail {
		return 0, false, false
	}

	e := q.keys[q.tail]
	q.tail = (q.tail + 1) % queueSize
	return e.key, e.down, true
}

// Motion returns the mouse movement gathered so far in whole pixels and
// keeps the fraction.
func (q *Queue) Motion() (x, y int) {
	x = int(q.dx)
	y = int(q.dy)
	q.dx -= float32(x)
	q.dy -= float32(y)
	return x, y
}
