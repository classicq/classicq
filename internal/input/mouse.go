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

package input

import (
	"math"
	"sync"

	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
)

// Sensitivity scales all mouse movement.
var Sensitivity = cvar.Var{Name: "sensitivity", Default: "4", Flags: cvar.Archive}

// MousePitch is the pitch per unit of mouse movement; a negative value
// inverts the mouse.
var MousePitch = cvar.Var{Name: "m_pitch", Default: "0.022", Flags: cvar.Archive}

var mouseYaw = cvar.Var{Name: "m_yaw", Default: "0.022"}
var mouseAccel = cvar.Var{Name: "m_accel", Default: "0"}
var mouseFilter = cvar.Var{Name: "m_filter", Default: "0"}

// Mouse turns mouse movement into view angles. The network goroutine asks
// for the angles as well as the main thread, hence the lock.
type Mouse struct {
	// Motion returns the mouse movement since its last call.
	Motion func() (dx, dy int)

	mu     sync.Mutex
	active bool
	angles qmath.Vec3
	oldX   int
	oldY   int

	// copies of the cvars, changed under the lock
	sensitivity float32
	pitch       float32
	yaw         float32
	accel       float32
	filter      float32
}

func (m *Mouse) cvarChanged(v *cvar.Var, value string) bool {
	v.Set(value)

	if m.active {
		m.mu.Lock()

		switch v {
		case &Sensitivity:
			m.sensitivity = Sensitivity.Float()
		case &MousePitch:
			m.pitch = MousePitch.Float()
		case &mouseYaw:
			m.yaw = mouseYaw.Float()
		case &mouseAccel:
			m.accel = mouseAccel.Float()
		case &mouseFilter:
			m.filter = mouseFilter.Float()
		}

		m.mu.Unlock()
	}

	return true
}

func (m *Mouse) update() {
	var mx, my float64
	var frac float32
	var speed float32

	dx, dy := m.Motion()

	if m.filter != 0 {
		frac = float32(float64(qtext.Bound(float32(0), m.filter, float32(1))) / 2.0)
		mx = float64(float32(dx)*(1-frac) + float32(m.oldX)*frac)
		my = float64(float32(dy)*(1-frac) + float32(m.oldY)*frac)
	} else {
		mx = float64(dx)
		my = float64(dy)
	}

	m.oldX = dx
	m.oldY = dy

	if m.accel != 0 {
		speed = float32(math.Sqrt(float64(dx*dx + dy*dy)))
		mx *= float64(speed*m.accel + m.sensitivity)
		my *= float64(speed*m.accel + m.sensitivity)
	} else {
		mx *= float64(m.sensitivity)
		my *= float64(m.sensitivity)
	}

	m.angles[qmath.Yaw] = float32(float64(m.angles[qmath.Yaw]) - float64(m.yaw)*mx)

	if m.angles[qmath.Yaw] < 0 {
		m.angles[qmath.Yaw] = float32(360 - math.Mod(float64(-m.angles[qmath.Yaw]), 360))
	} else if m.angles[qmath.Yaw] >= 360 {
		m.angles[qmath.Yaw] = float32(math.Mod(float64(m.angles[qmath.Yaw]), 360))
	}

	m.angles[qmath.Pitch] = float32(float64(m.angles[qmath.Pitch]) + float64(m.pitch)*my)
	m.angles[qmath.Pitch] = qtext.Bound(float32(-70), m.angles[qmath.Pitch], float32(80))
}

// Angles applies the movement since the last call and returns the view
// angles.
func (m *Mouse) Angles() qmath.Vec3 {
	m.mu.Lock()

	m.update()

	angles := m.angles

	m.mu.Unlock()

	return angles
}

// SetAngles replaces the view angles.
func (m *Mouse) SetAngles(angles qmath.Vec3) {
	m.mu.Lock()

	m.angles = angles

	m.mu.Unlock()
}

// AddAngles turns the view by the given angles.
func (m *Mouse) AddAngles(angles qmath.Vec3) {
	m.mu.Lock()

	m.angles = qmath.Add(angles, m.angles)

	m.mu.Unlock()
}

// Init clears the angles and reads the cvars.
func (m *Mouse) Init() {
	m.mu.Lock()

	m.angles = qmath.Vec3{}
	m.oldX = 0
	m.oldY = 0

	m.sensitivity = Sensitivity.Float()
	m.pitch = MousePitch.Float()
	m.yaw = mouseYaw.Float()
	m.accel = mouseAccel.Float()
	m.filter = mouseFilter.Float()

	m.mu.Unlock()

	m.active = true
}

// Shutdown stops cvar changes from reaching the mouse.
func (m *Mouse) Shutdown() {
	m.active = false
}

// Register registers the mouse cvars and takes over their changes.
func (m *Mouse) Register() {
	for _, v := range []*cvar.Var{&Sensitivity, &MousePitch, &mouseYaw, &mouseAccel, &mouseFilter} {
		v.OnChange = m.cvarChanged
	}

	cvar.SetGroup(cvar.GroupInputMouse)
	cvar.Register(&Sensitivity)
	cvar.Register(&MousePitch)
	cvar.Register(&mouseYaw)
	cvar.Register(&mouseAccel)
	cvar.Register(&mouseFilter)
}
