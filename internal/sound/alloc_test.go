// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

package sound

import (
	"testing"

	"github.com/classicq/classicq/internal/qmath"
)

// The mixer runs every frame: placing the channels and painting them must
// not allocate.
func TestMixAllocs(t *testing.T) {
	m := &Mixer{NoDevice: true, ViewEntity: 1}
	m.Init()
	m.dev = &device{channels: 2, speed: 11025}
	m.started = true

	wave := make([]byte, 8000)
	for i := range wave {
		wave[i] = byte(7 * i)
	}
	narrow := &Effect{name: "narrow", cache: &cache{length: 8000, speed: 11025, width: 1, data: wave}}
	wide := &Effect{name: "wide", cache: &cache{length: 4000, speed: 11025, width: 2, data: wave}}
	m.Start(1, 0, narrow, qmath.Vec3{}, 1, 0)
	m.Start(2, 0, wide, qmath.Vec3{100, 50, 0}, 1, 1)
	m.StartStatic(narrow, qmath.Vec3{-200, 0, 0}, 255, 1)

	listener := Listener{Right: qmath.Vec3{0, 1, 0}, FrameTime: 0.013}
	buf := make([]byte, 4*512)
	n := testing.AllocsPerRun(100, func() {
		m.Update(&listener)
		m.mix(buf, 512)
	})
	if n != 0 {
		t.Errorf("%v allocations", n)
	}

	playing := 0
	for i := range m.channels[:m.numChannels] {
		if m.channels[i].sfx != nil {
			playing++
		}
	}
	if playing != 3 {
		t.Errorf("%d channels playing, not 3", playing)
	}
}
