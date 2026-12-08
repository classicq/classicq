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

package engine

import (
	"github.com/classicq/classicq/internal/sdl"
)

const KEYQ_SIZE = 256

type keyqent struct {
	key  keynum_t
	down bool
}

type InputQueue struct {
	keyq      [KEYQ_SIZE]keyqent
	keyq_head uint
	keyq_tail uint

	mouse_dx float32
	mouse_dy float32
}

func sdl_keycode_to_quake(sym sdl.Keycode) keynum_t {
	switch sym {
	case sdl.SDLK_TAB:
		return K_TAB
	case sdl.SDLK_RETURN:
		return K_ENTER
	case sdl.SDLK_ESCAPE:
		return K_ESCAPE
	case sdl.SDLK_SPACE:
		return K_SPACE
	case sdl.SDLK_BACKSPACE:
		return K_BACKSPACE

	case sdl.SDLK_CAPSLOCK:
		return K_CAPSLOCK
	case sdl.SDLK_PRINTSCREEN:
		return K_PRINTSCR
	case sdl.SDLK_SCROLLLOCK:
		return K_SCRLCK
	case sdl.SDLK_PAUSE:
		return K_PAUSE

	case sdl.SDLK_UP:
		return K_UPARROW
	case sdl.SDLK_DOWN:
		return K_DOWNARROW
	case sdl.SDLK_LEFT:
		return K_LEFTARROW
	case sdl.SDLK_RIGHT:
		return K_RIGHTARROW

	case sdl.SDLK_LALT:
		return K_LALT
	case sdl.SDLK_RALT:
		return K_RALT
	case sdl.SDLK_LCTRL:
		return K_LCTRL
	case sdl.SDLK_RCTRL:
		return K_RCTRL
	case sdl.SDLK_LSHIFT:
		return K_LSHIFT
	case sdl.SDLK_RSHIFT:
		return K_RSHIFT

	case sdl.SDLK_F1:
		return K_F1
	case sdl.SDLK_F2:
		return K_F2
	case sdl.SDLK_F3:
		return K_F3
	case sdl.SDLK_F4:
		return K_F4
	case sdl.SDLK_F5:
		return K_F5
	case sdl.SDLK_F6:
		return K_F6
	case sdl.SDLK_F7:
		return K_F7
	case sdl.SDLK_F8:
		return K_F8
	case sdl.SDLK_F9:
		return K_F9
	case sdl.SDLK_F10:
		return K_F10
	case sdl.SDLK_F11:
		return K_F11
	case sdl.SDLK_F12:
		return K_F12

	case sdl.SDLK_INSERT:
		return K_INS
	case sdl.SDLK_DELETE:
		return K_DEL
	case sdl.SDLK_PAGEUP:
		return K_PGUP
	case sdl.SDLK_PAGEDOWN:
		return K_PGDN
	case sdl.SDLK_HOME:
		return K_HOME
	case sdl.SDLK_END:
		return K_END

	case sdl.SDLK_LGUI:
		return K_LWIN
	case sdl.SDLK_RGUI:
		return K_RWIN
	case sdl.SDLK_MENU:
		return K_MENU

	case sdl.SDLK_NUMLOCKCLEAR:
		return KP_NUMLOCK
	case sdl.SDLK_KP_DIVIDE:
		return KP_SLASH
	case sdl.SDLK_KP_MULTIPLY:
		return KP_STAR
	case sdl.SDLK_KP_MINUS:
		return KP_MINUS
	case sdl.SDLK_KP_PLUS:
		return KP_PLUS
	case sdl.SDLK_KP_ENTER:
		return KP_ENTER
	case sdl.SDLK_KP_PERIOD:
		return KP_DEL
	case sdl.SDLK_KP_0:
		return KP_INS
	case sdl.SDLK_KP_1:
		return KP_END
	case sdl.SDLK_KP_2:
		return KP_DOWNARROW
	case sdl.SDLK_KP_3:
		return KP_PGDN
	case sdl.SDLK_KP_4:
		return KP_LEFTARROW
	case sdl.SDLK_KP_5:
		return KP_5
	case sdl.SDLK_KP_6:
		return KP_RIGHTARROW
	case sdl.SDLK_KP_7:
		return KP_HOME
	case sdl.SDLK_KP_8:
		return KP_UPARROW
	case sdl.SDLK_KP_9:
		return KP_PGUP

	default:
		if sym >= 32 && sym < 127 {
			return keynum_t(sym)
		}
		return 0
	}
}

func (q *InputQueue) push(k keynum_t, down bool) {
	next := (q.keyq_head + 1) % KEYQ_SIZE
	if next == q.keyq_tail {
		return
	}
	q.keyq[q.keyq_head].key = k
	q.keyq[q.keyq_head].down = down
	q.keyq_head = next
}

// Handle takes a key, mouse button, wheel or mouse motion event.
func (q *InputQueue) Handle(ev *sdl.Event) {
	switch ev.Type() {
	case sdl.EVENT_KEY_DOWN, sdl.EVENT_KEY_UP:
		var k keynum_t
		if ev.Key().Scancode == sdl.SCANCODE_GRAVE {
			k = '`'
		} else {
			k = sdl_keycode_to_quake(ev.Key().Key)
		}
		if k != 0 {
			q.push(k, ev.Type() == sdl.EVENT_KEY_DOWN)
		}

	case sdl.EVENT_MOUSE_BUTTON_DOWN, sdl.EVENT_MOUSE_BUTTON_UP:
		var k keynum_t
		switch int(ev.Button().Button) {
		case sdl.BUTTON_LEFT:
			k = K_MOUSE1
		case sdl.BUTTON_RIGHT:
			k = K_MOUSE2
		case sdl.BUTTON_MIDDLE:
			k = K_MOUSE3
		case sdl.BUTTON_X1:
			k = K_MOUSE4
		case sdl.BUTTON_X2:
			k = K_MOUSE5
		}
		if k != 0 {
			q.push(k, ev.Type() == sdl.EVENT_MOUSE_BUTTON_DOWN)
		}

	case sdl.EVENT_MOUSE_WHEEL:
		// integer_y folds fractional touchpad deltas into whole ticks
		ticks := int(ev.Wheel().IntegerY)
		k := K_MWHEELDOWN
		if ticks > 0 {
			k = K_MWHEELUP
		}
		if ticks < 0 {
			ticks = -ticks
		}
		for ; ticks > 0; ticks-- {
			q.push(k, true)
			q.push(k, false)
		}

	case sdl.EVENT_MOUSE_MOTION:
		q.mouse_dx += ev.Motion().Xrel
		q.mouse_dy += ev.Motion().Yrel
	}
}

// Next takes the oldest key event off the queue.
func (q *InputQueue) Next() (key keynum_t, down, ok bool) {
	if q.keyq_head == q.keyq_tail {
		return 0, false, false
	}

	e := q.keyq[q.keyq_tail]
	q.keyq_tail = (q.keyq_tail + 1) % KEYQ_SIZE
	return e.key, e.down, true
}

// Motion returns the mouse movement gathered so far in whole pixels and
// keeps the fraction.
func (q *InputQueue) Motion() (mousex, mousey int) {
	dx := int(q.mouse_dx)
	dy := int(q.mouse_dy)
	q.mouse_dx -= float32(dx)
	q.mouse_dy -= float32(dy)
	return dx, dy
}
