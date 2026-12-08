// Copyright (C) 2009 Mark Olsen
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
	"math"
	"sync"

	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
)

var sensitivity = cvar.Var{Name: "sensitivity", Default: "4", Flags: cvar.Archive}
var m_pitch = cvar.Var{Name: "m_pitch", Default: "0.022", Flags: cvar.Archive}
var m_yaw = cvar.Var{Name: "m_yaw", Default: "0.022"}
var m_accel = cvar.Var{Name: "m_accel", Default: "0"}
var m_filter = cvar.Var{Name: "m_filter", Default: "0"}

type Mouse struct {
	// Motion returns the mouse movement since its last call.
	Motion func() (mousex, mousey int)

	mutex      sync.Mutex
	active     bool
	viewangles qmath.Vec3
	oldmousex  int
	oldmousey  int

	// cvar shadowing
	sensitivity float32
	m_pitch     float32
	m_yaw       float32
	m_accel     float32
	m_filter    float32
}

func (m *Mouse) cvarChanged(v *cvar.Var, value string) bool {
	v.Set(value)

	if m.active {
		m.mutex.Lock()

		switch v {
		case &sensitivity:
			m.sensitivity = sensitivity.Float()
		case &m_pitch:
			m.m_pitch = m_pitch.Float()
		case &m_yaw:
			m.m_yaw = m_yaw.Float()
		case &m_accel:
			m.m_accel = m_accel.Float()
		case &m_filter:
			m.m_filter = m_filter.Float()
		}

		m.mutex.Unlock()
	}

	return true
}

func (m *Mouse) update() {
	var mx, my float64
	var filterfrac float32
	var mousespeed float32

	mousex, mousey := m.Motion()

	if m.m_filter != 0 {
		filterfrac = float32(float64(qtext.Bound(float32(0), m.m_filter, float32(1))) / 2.0)
		mx = float64(float32(mousex)*(1-filterfrac) + float32(m.oldmousex)*filterfrac)
		my = float64(float32(mousey)*(1-filterfrac) + float32(m.oldmousey)*filterfrac)
	} else {
		mx = float64(mousex)
		my = float64(mousey)
	}

	m.oldmousex = mousex
	m.oldmousey = mousey

	if m.m_accel != 0 {
		mousespeed = float32(math.Sqrt(float64(mousex*mousex + mousey*mousey)))
		mx *= float64(mousespeed*m.m_accel + m.sensitivity)
		my *= float64(mousespeed*m.m_accel + m.sensitivity)
	} else {
		mx *= float64(m.sensitivity)
		my *= float64(m.sensitivity)
	}

	m.viewangles[qmath.Yaw] = float32(float64(m.viewangles[qmath.Yaw]) - float64(m.m_yaw)*mx)

	if m.viewangles[qmath.Yaw] < 0 {
		m.viewangles[qmath.Yaw] = float32(360 - math.Mod(float64(-m.viewangles[qmath.Yaw]), 360))
	} else if m.viewangles[qmath.Yaw] >= 360 {
		m.viewangles[qmath.Yaw] = float32(math.Mod(float64(m.viewangles[qmath.Yaw]), 360))
	}

	m.viewangles[qmath.Pitch] = float32(float64(m.viewangles[qmath.Pitch]) + float64(m.m_pitch)*my)
	m.viewangles[qmath.Pitch] = qtext.Bound(float32(-70), m.viewangles[qmath.Pitch], float32(80))
}

func (m *Mouse) Angles() qmath.Vec3 {
	m.mutex.Lock()

	m.update()

	viewangles := m.viewangles

	m.mutex.Unlock()

	return viewangles
}

func (m *Mouse) SetAngles(viewangles qmath.Vec3) {
	m.mutex.Lock()

	m.viewangles = viewangles

	m.mutex.Unlock()
}

func (m *Mouse) AddAngles(viewangles qmath.Vec3) {
	m.mutex.Lock()

	m.viewangles = qmath.Add(viewangles, m.viewangles)

	m.mutex.Unlock()
}

func (m *Mouse) Init() {
	m.mutex.Lock()

	m.viewangles = qmath.Vec3{}
	m.oldmousex = 0
	m.oldmousey = 0

	m.sensitivity = sensitivity.Float()
	m.m_pitch = m_pitch.Float()
	m.m_yaw = m_yaw.Float()
	m.m_accel = m_accel.Float()
	m.m_filter = m_filter.Float()

	m.mutex.Unlock()

	m.active = true
}

func (m *Mouse) Shutdown() {
	m.active = false
}

func (m *Mouse) Register() {
	for _, v := range []*cvar.Var{&sensitivity, &m_pitch, &m_yaw, &m_accel, &m_filter} {
		v.OnChange = m.cvarChanged
	}

	cvar.SetGroup(cvar.GroupInputMouse)
	cvar.Register(&sensitivity)
	cvar.Register(&m_pitch)
	cvar.Register(&m_yaw)
	cvar.Register(&m_accel)
	cvar.Register(&m_filter)
}
