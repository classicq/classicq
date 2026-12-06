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

// The callback compares against these cvars, which Go rejects as an
// initialization cycle in the literals above.
func init() {
	for _, v := range []*cvar.Var{&sensitivity, &m_pitch, &m_yaw, &m_accel, &m_filter} {
		v.OnChange = mouse_cvar_callback
	}
}

type Mouse struct {
	mutex      sync.Mutex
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

var mouse_global *Mouse

func mouse_cvar_callback(v *cvar.Var, value string) bool {
	v.Set(value)

	if mouse_global != nil {
		mouse_global.mutex.Lock()

		switch v {
		case &sensitivity:
			mouse_global.sensitivity = sensitivity.Float()
		case &m_pitch:
			mouse_global.m_pitch = m_pitch.Float()
		case &m_yaw:
			mouse_global.m_yaw = m_yaw.Float()
		case &m_accel:
			mouse_global.m_accel = m_accel.Float()
		case &m_filter:
			mouse_global.m_filter = m_filter.Float()
		}

		mouse_global.mutex.Unlock()
	}

	return true
}

func Mouse_UpdateValues(mouse *Mouse) {
	var mx, my float64
	var mousex, mousey int
	var filterfrac float32
	var mousespeed float32

	VID_GetMouseMovement(&mousex, &mousey)

	if mouse.m_filter != 0 {
		filterfrac = float32(float64(qtext.Bound(float32(0), mouse.m_filter, float32(1))) / 2.0)
		mx = float64(float32(mousex)*(1-filterfrac) + float32(mouse.oldmousex)*filterfrac)
		my = float64(float32(mousey)*(1-filterfrac) + float32(mouse.oldmousey)*filterfrac)
	} else {
		mx = float64(mousex)
		my = float64(mousey)
	}

	mouse.oldmousex = mousex
	mouse.oldmousey = mousey

	if mouse.m_accel != 0 {
		mousespeed = float32(math.Sqrt(float64(mousex*mousex + mousey*mousey)))
		mx *= float64(mousespeed*mouse.m_accel + mouse.sensitivity)
		my *= float64(mousespeed*mouse.m_accel + mouse.sensitivity)
	} else {
		mx *= float64(mouse.sensitivity)
		my *= float64(mouse.sensitivity)
	}

	mouse.viewangles[qmath.Yaw] = float32(float64(mouse.viewangles[qmath.Yaw]) - float64(mouse.m_yaw)*mx)

	if mouse.viewangles[qmath.Yaw] < 0 {
		mouse.viewangles[qmath.Yaw] = float32(360 - math.Mod(float64(-mouse.viewangles[qmath.Yaw]), 360))
	} else if mouse.viewangles[qmath.Yaw] >= 360 {
		mouse.viewangles[qmath.Yaw] = float32(math.Mod(float64(mouse.viewangles[qmath.Yaw]), 360))
	}

	mouse.viewangles[qmath.Pitch] = float32(float64(mouse.viewangles[qmath.Pitch]) + float64(mouse.m_pitch)*my)
	mouse.viewangles[qmath.Pitch] = qtext.Bound(float32(-70), mouse.viewangles[qmath.Pitch], float32(80))
}

func Mouse_GetViewAngles(viewangles *qmath.Vec3) {
	mouse_global.mutex.Lock()

	Mouse_UpdateValues(mouse_global)

	*viewangles = mouse_global.viewangles

	mouse_global.mutex.Unlock()
}

func Mouse_SetViewAngles(viewangles qmath.Vec3) {
	mouse_global.mutex.Lock()

	mouse_global.viewangles = viewangles

	mouse_global.mutex.Unlock()
}

func Mouse_AddViewAngles(viewangles qmath.Vec3) {
	mouse_global.mutex.Lock()

	mouse_global.viewangles = qmath.Add(viewangles, mouse_global.viewangles)

	mouse_global.mutex.Unlock()
}

func Mouse_Init() bool {
	mouse_global = &Mouse{}

	mouse_global.mutex.Lock()

	mouse_global.sensitivity = sensitivity.Float()
	mouse_global.m_pitch = m_pitch.Float()
	mouse_global.m_yaw = m_yaw.Float()
	mouse_global.m_accel = m_accel.Float()
	mouse_global.m_filter = m_filter.Float()

	mouse_global.mutex.Unlock()

	return true
}

func Mouse_Shutdown() {
	mouse_global = nil
}

func Mouse_CvarInit() {
	cvar.SetGroup(cvar.GroupInputMouse)
	cvar.Register(&sensitivity)
	cvar.Register(&m_pitch)
	cvar.Register(&m_yaw)
	cvar.Register(&m_accel)
	cvar.Register(&m_filter)
}
