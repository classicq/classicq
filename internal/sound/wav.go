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
	"fmt"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/sys"
)

func (m *Mixer) resample(sc *cache, inRate, inWidth int, data []byte) {
	var outCount int
	var srcSample int
	var stepScale float32
	var i int
	var sample, sampleFrac, fracStep int

	stepScale = float32(inRate) / float32(m.dev.speed) // this is usually 0.5, 1, or 2

	outCount = int(float32(sc.length) / stepScale)
	sc.length = outCount
	if sc.loopStart != -1 {
		sc.loopStart = int(float32(sc.loopStart) / stepScale)
	}

	sc.speed = m.dev.speed
	if loadAs8Bit.Float() != 0 {
		sc.width = 1
	} else {
		sc.width = inWidth
	}
	sc.stereo = 0

	// resample / decimate to the current source rate

	if stepScale == 1 && inWidth == 1 && sc.width == 1 {
		// fast special case
		for i = 0; i < outCount; i++ {
			sc.data[i] = byte(int(data[i]) - 128)
		}
	} else {
		// general case
		sampleFrac = 0
		fracStep = int(stepScale * 256)
		for i = 0; i < outCount; i++ {
			srcSample = sampleFrac >> 8
			sampleFrac += fracStep
			if inWidth == 2 {
				sample = int(int16(uint16(data[2*srcSample]) | uint16(data[2*srcSample+1])<<8))
			} else {
				sample = (int(data[srcSample]) - 128) << 8
			}
			if sc.width == 2 {
				sc.data[2*i] = byte(sample)
				sc.data[2*i+1] = byte(sample >> 8)
			} else {
				sc.data[i] = byte(sample >> 8)
			}
		}
	}
}

func (m *Mixer) load(s *Effect) *cache {
	var path string
	var data []byte
	var info wavInfo
	var size int
	var stepScale float32
	var sc *cache

	if m.dev == nil {
		return nil
	}

	// see if still in memory
	if s.cache != nil {
		return s.cache
	}

	// load it in
	path = fmt.Sprintf("sound/%s", s.name)

	data = fs.Load(path)

	sc = nil

	if data == nil {
		console.Printf("Couldn't load %s\n", path)
	} else {
		if m.FileLoaded != nil {
			m.FileLoaded(path, data)
		}

		info = parseWav(s.name, data, fs.FileSize)
		if info.channels != 1 {
			console.Printf("%s is a stereo sample\n", s.name)
		} else {
			stepScale = float32(info.rate) / float32(m.dev.speed)
			size = int(float32(info.samples) / stepScale)

			size = size * info.width * info.channels

			sc = &cache{data: make([]byte, size)}
			sc.length = info.samples
			sc.loopStart = info.loopStart
			sc.speed = info.rate
			sc.width = info.width
			sc.stereo = info.channels

			m.resample(sc, sc.speed, sc.width, data[info.dataOffset:])

			s.cache = sc
		}
	}

	return sc
}

// C walks the file with raw pointers; these are offsets into wavData, with
// -1 standing for NULL. Reads past the end give zeros where C reads garbage.
var (
	wavData   []byte
	wavPos    int
	wavEnd    int
	lastChunk int
	wavStart  int
)

func wavByte(i int) byte {
	if i >= 0 && i < len(wavData) {
		return wavData[i]
	}
	return 0
}

func wavTag(i int, name string) bool {
	if i < 0 || i+4 > len(wavData) {
		return false
	}
	return string(wavData[i:i+4]) == name
}

func wavInt16() int16 {
	val := int16(uint16(wavByte(wavPos)) | uint16(wavByte(wavPos+1))<<8)
	wavPos += 2
	return val
}

func wavInt32() int {
	val := int(int32(uint32(wavByte(wavPos)) | uint32(wavByte(wavPos+1))<<8 | uint32(wavByte(wavPos+2))<<16 | uint32(wavByte(wavPos+3))<<24))
	wavPos += 4
	return val
}

func findNextChunk(name string) {
	var chunkLen int
	var dataLeft uint

	for {
		wavPos = lastChunk
		dataLeft = uint(wavEnd - wavPos)

		if dataLeft < 8 { // didn't find the chunk
			wavPos = -1
			return
		}

		wavPos += 4
		chunkLen = wavInt32()
		dataLeft -= 8
		if chunkLen < 0 || uint(chunkLen) > dataLeft {
			wavPos = -1
			return
		}
		dataLeft -= uint(chunkLen)
		wavPos -= 8
		lastChunk = wavPos + 8 + chunkLen
		if chunkLen&1 != 0 && dataLeft != 0 {
			lastChunk++
		}
		if wavTag(wavPos, name) {
			return
		}
	}
}

func findChunk(name string) {
	lastChunk = wavStart
	findNextChunk(name)
}

func parseWav(name string, wav []byte, wavLength int) wavInfo {
	var info wavInfo
	var i int
	var format int
	var samples int

	if wav == nil {
		return info
	}

	wavData = wav
	wavStart = 0
	wavEnd = wavLength

	// find "RIFF" chunk
	findChunk("RIFF")
	if !(wavPos >= 0 && wavTag(wavPos+8, "WAVE")) {
		console.Printf("Missing RIFF/WAVE chunks\n")
		return info
	}

	// get "fmt " chunk
	wavStart = wavPos + 12

	findChunk("fmt ")
	if wavPos < 0 {
		console.Printf("Missing fmt chunk\n")
		return info
	}

	wavPos += 8
	format = int(wavInt16())
	if format != 1 {
		console.Printf("Microsoft PCM format only\n")
		return info
	}

	info.channels = int(wavInt16())
	info.rate = wavInt32()
	wavPos += 4 + 2
	info.width = int(wavInt16()) / 8

	// get cue chunk
	findChunk("cue ")
	if wavPos >= 0 {
		wavPos += 32
		info.loopStart = wavInt32()

		// if the next chunk is a LIST chunk, look for a cue length marker
		findNextChunk("LIST")
		if wavPos >= 0 {
			if wavTag(wavPos+28, "mark") { // this is not a proper parse, but it works with cooledit...
				wavPos += 24
				i = wavInt32() // samples in loop
				info.samples = info.loopStart + i
			}
		}
	} else {
		info.loopStart = -1
	}

	// find data chunk
	findChunk("data")
	if wavPos < 0 {
		console.Printf("Missing data chunk\n")
		return info
	}

	wavPos += 4
	samples = wavInt32() / info.width

	if info.samples != 0 {
		if samples < info.samples {
			sys.Fatalf("Sound %s has a bad loop length", name)
		}
	} else {
		info.samples = samples
	}

	info.dataOffset = wavPos

	return info
}
