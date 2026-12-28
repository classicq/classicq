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

package sound

import (
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/sdl"
)

type samplePair struct {
	left  int32
	right int32
}

type cache struct {
	length    int
	loopStart int
	speed     int
	width     int
	stereo    int
	data      []byte // variable sized
}

// Effect is a sound by name. Its samples are loaded when they are first
// needed, at the rate of the device.
type Effect struct {
	name  string
	cache *cache
}

type channel struct {
	sfx        *Effect
	leftVol    int // 0-255 volume
	rightVol   int // 0-255 volume
	end        int // end time in global paintsamples
	pos        int // sample position in sfx
	entity     int // to allow overriding a specific sound
	entChannel int
	origin     qmath.Vec3 // origin of sound effect
	distMult   float32    // distance multiplier (attenuation/clipK)
	masterVol  int        // 0-255 master volume
}

type wavInfo struct {
	rate       int
	width      int
	channels   int
	loopStart  int
	samples    int
	dataOffset int // chunk starts this many bytes from file start
}

// device is the audio stream and the format it takes.
type device struct {
	channels int
	speed    int
	buffer   []byte // where the mix in progress goes

	stream   *sdl.AudioStream // nil when nothing takes the output
	fragment int              // device period in sample frames
	queue    [4096 * 2]byte   // mixed audio on its way to the stream
}

// Listener is where the sound is heard from. Update gets a fresh one every
// frame.
type Listener struct {
	Origin    qmath.Vec3
	Right     qmath.Vec3
	World     *model.Model // gives the ambient levels, nil outside a map
	FrameTime float64      // seconds since the last update
}

// Mixer is the sound system: the device, the loaded sounds and the channels
// they play on.
type Mixer struct {
	// FileLoaded, when set, is given every sound file before it is parsed.
	FileLoaded func(name string, data []byte)

	// ViewEntity is the entity the listener is. Its sounds play at full
	// volume wherever they are and other entities do not take its channels.
	ViewEntity int

	// NoDevice keeps the mixer from opening a sound device.
	NoDevice bool

	dev *device

	channels    [maxChannels]channel
	numChannels int

	registered bool
	started    bool

	listenerOrigin qmath.Vec3
	listenerRight  qmath.Vec3

	paintedTime int // in sample frames

	effects    []Effect
	numEffects int

	ambients [model.NumAmbients]*Effect

	plays, volPlays int

	// scratch of the mix in progress
	paintBuffer [paintBufferSize]samplePair
	mixBase     int
}

// the device always takes 16 bit samples
const sampleBits = 16

const (
	maxChannels        = 128
	maxDynamicChannels = 32
)

// The first model.NumAmbients channels are the ambient sounds of the leaf
// the listener is in, the next maxDynamicChannels carry the sounds of
// entities, and the rest up to numChannels are static sounds of the map.
