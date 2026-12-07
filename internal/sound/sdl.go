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

package sound

import (
	"fmt"
	"unsafe"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/sdl"
)

var desiredSamples = cvar.Var{Name: "s_desiredsamples", Default: "512", Flags: cvar.Archive}

// seconds of mixed audio kept queued ahead of the device, never under two fragments
var mixAhead = cvar.Var{Name: "s_mixahead", Default: "0.03", Flags: cvar.Archive}

var sdlStream *sdl.AudioStream

var sdlBuffer [4096 * 2]byte

var sdlFragment int // device period in sample frames

// The main thread tops the stream up once per frame instead of mixing in
// an SDL callback: no Go code runs on a foreign thread and the mixer needs
// no lock. The price is s_mixahead of latency, and a gap when a frame
// takes longer than that.
func sdlUpdate(m *Mixer) {
	sc := m.dev
	framebytes := sc.channels * (sampleBits / 8)
	ahead := max(int(float64(sc.speed)*float64(mixAhead.Float())), 2*sdlFragment)
	frames := ahead - int(sdl.GetAudioStreamQueued(sdlStream))/framebytes
	maxframes := len(sdlBuffer) / framebytes

	for frames > 0 {
		n := min(frames, maxframes)
		m.mix(sdlBuffer[:], n)
		sdl.PutAudioStreamData(sdlStream, unsafe.Pointer(&sdlBuffer[0]), int32(n*framebytes))
		frames -= n
	}
}

func sdlClose(sc *device) {
	if sdlStream != nil {
		sdl.DestroyAudioStream(sdlStream)
		sdlStream = nil
	}
	sdl.QuitSubSystem(sdl.INIT_AUDIO)
}

func sdlOpen(sc *device, rate, channels int) bool {
	var spec, devspec sdl.AudioSpec
	var devframes int32

	if desiredSamples.Float() > 0 {
		sdl.SetHint(sdl.HINT_AUDIO_DEVICE_SAMPLE_FRAMES, fmt.Sprintf("%d", int(desiredSamples.Float())))
	} else {
		sdl.ResetHint(sdl.HINT_AUDIO_DEVICE_SAMPLE_FRAMES)
	}

	if !sdl.InitSubSystem(sdl.INIT_AUDIO) {
		console.Printf("SDL_InitSubSystem(AUDIO) failed: %s\n", sdl.GetError())
		return false
	}

	// match device rate to avoid resampling, like SDL2 ALLOW_FREQUENCY_CHANGE
	if sdl.GetAudioDeviceFormat(sdl.AUDIO_DEVICE_DEFAULT_PLAYBACK, &devspec, nil) {
		if devspec.Freq > 0 {
			rate = int(devspec.Freq)
		}
		if devspec.Channels == 1 {
			channels = 1
		}
	}

	spec = sdl.AudioSpec{}
	spec.Freq = int32(rate)
	spec.Format = sdl.AUDIO_S16
	spec.Channels = int32(channels)

	sc.channels = channels
	sc.speed = rate
	sc.shutdown = sdlClose
	sc.update = sdlUpdate

	sdlStream = sdl.OpenAudioDeviceStream(sdl.AUDIO_DEVICE_DEFAULT_PLAYBACK, &spec, 0, nil)
	if sdlStream == nil {
		console.Printf("SDL_OpenAudioDeviceStream failed: %s\n", sdl.GetError())
		sdl.QuitSubSystem(sdl.INIT_AUDIO)
		return false
	}

	sdl.GetAudioDeviceFormat(sdl.GetAudioStreamDevice(sdlStream), &devspec, &devframes)
	sdlFragment = max(int(devframes), 128) // 0 when the query fails

	sdl.ResumeAudioStreamDevice(sdlStream)

	console.Printf("SDL audio: %d Hz, %d ch, %d-sample fragments\n",
		rate, channels, devframes)

	return true
}

func sdlRegisterVars() {
	cvar.SetGroup(cvar.GroupSound)
	cvar.Register(&desiredSamples)
	cvar.Register(&mixAhead)
	cvar.ResetGroup()
}
