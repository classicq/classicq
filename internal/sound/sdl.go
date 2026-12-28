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

// feed tops the stream up to s_mixahead. The main thread does it once per
// frame instead of mixing in an SDL callback: no Go code runs on a foreign
// thread and the mixer needs no lock. The price is s_mixahead of latency,
// and a gap when a frame takes longer than that.
func (m *Mixer) feed() {
	dev := m.dev
	if dev.stream == nil {
		return
	}

	frameBytes := dev.channels * (sampleBits / 8)
	ahead := max(int(float64(dev.speed)*float64(mixAhead.Float())), 2*dev.fragment)
	frames := ahead - int(sdl.GetAudioStreamQueued(dev.stream))/frameBytes
	maxFrames := len(dev.queue) / frameBytes

	for frames > 0 {
		n := min(frames, maxFrames)
		m.mix(dev.queue[:], n)
		sdl.PutAudioStreamData(dev.stream, unsafe.Pointer(&dev.queue[0]), int32(n*frameBytes))
		frames -= n
	}
}

func (d *device) close() {
	if d.stream == nil {
		return
	}
	sdl.DestroyAudioStream(d.stream)
	d.stream = nil
	sdl.QuitSubSystem(sdl.INIT_AUDIO)
}

// openDevice opens the default playback device, nil when there is none. The
// device can come up at another rate and with one channel.
func openDevice(rate, channels int) *device {
	if desiredSamples.Float() > 0 {
		sdl.SetHint(sdl.HINT_AUDIO_DEVICE_SAMPLE_FRAMES, fmt.Sprintf("%d", int(desiredSamples.Float())))
	} else {
		sdl.ResetHint(sdl.HINT_AUDIO_DEVICE_SAMPLE_FRAMES)
	}

	if !sdl.InitSubSystem(sdl.INIT_AUDIO) {
		console.Printf("SDL_InitSubSystem(AUDIO) failed: %s\n", sdl.GetError())
		return nil
	}

	// match device rate to avoid resampling, like SDL2 ALLOW_FREQUENCY_CHANGE
	var devSpec sdl.AudioSpec
	if sdl.GetAudioDeviceFormat(sdl.AUDIO_DEVICE_DEFAULT_PLAYBACK, &devSpec, nil) {
		if devSpec.Freq > 0 {
			rate = int(devSpec.Freq)
		}
		if devSpec.Channels == 1 {
			channels = 1
		}
	}

	spec := sdl.AudioSpec{Freq: int32(rate), Format: sdl.AUDIO_S16, Channels: int32(channels)}
	stream := sdl.OpenAudioDeviceStream(sdl.AUDIO_DEVICE_DEFAULT_PLAYBACK, &spec, 0, nil)
	if stream == nil {
		console.Printf("SDL_OpenAudioDeviceStream failed: %s\n", sdl.GetError())
		sdl.QuitSubSystem(sdl.INIT_AUDIO)
		return nil
	}

	var devFrames int32
	sdl.GetAudioDeviceFormat(sdl.GetAudioStreamDevice(stream), &devSpec, &devFrames)

	sdl.ResumeAudioStreamDevice(stream)

	console.Printf("SDL audio: %d Hz, %d ch, %d-sample fragments\n",
		rate, channels, devFrames)

	return &device{
		channels: channels,
		speed:    rate,
		stream:   stream,
		fragment: max(int(devFrames), 128), // 0 when the query fails
	}
}
