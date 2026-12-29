// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

package pmove

import (
	"testing"

	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
)

// Prediction runs moves every frame.
func TestMoveAllocs(t *testing.T) {
	// a world that is one floor
	floor := model.Hull{
		ClipNodes: []model.ClipNode{{PlaneNum: 0, Children: [2]int{model.ContentsEmpty, model.ContentsSolid}}},
		Planes:    []qmath.Plane{{Normal: qmath.Vec3{0, 0, 1}, Type: 2}},
		ClipMins:  PlayerMins,
		ClipMaxs:  PlayerMaxs,
	}
	var world model.Model
	world.Hulls[0], world.Hulls[1] = floor, floor

	var pm State
	pm.PhysEnts[0] = PhysEnt{Model: &world}
	pm.NumPhysEnts = 1
	pm.Vars = Vars{
		Gravity:           800,
		StopSpeed:         100,
		MaxSpeed:          320,
		SpectatorMaxSpeed: 500,
		Accelerate:        10,
		AirAccelerate:     0.7,
		WaterAccelerate:   10,
		Friction:          4,
		WaterFriction:     4,
		EntGravity:        1,
	}
	pm.Cmd = protocol.UserCmd{Msec: 13, ForwardMove: 400, SideMove: 200, Buttons: protocol.ButtonJump}

	for _, kind := range []Type{Normal, Spectator, Fly} {
		pm.Type = kind
		pm.Origin = qmath.Vec3{0, 0, 100}
		pm.Velocity = qmath.Vec3{}
		if n := testing.AllocsPerRun(200, pm.Move); n != 0 {
			t.Errorf("move type %d: %v allocations", kind, n)
		}
		if pm.Origin == (qmath.Vec3{0, 0, 100}) {
			t.Errorf("move type %d went nowhere", kind)
		}
	}
}
