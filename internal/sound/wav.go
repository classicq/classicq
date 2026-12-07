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

func (m *Mixer) resample(sc *cache, inrate, inwidth int, data []byte) {
	var outcount int
	var srcsample int
	var stepscale float32
	var i int
	var sample, samplefrac, fracstep int

	stepscale = float32(inrate) / float32(m.dev.speed) // this is usually 0.5, 1, or 2

	outcount = int(float32(sc.length) / stepscale)
	sc.length = outcount
	if sc.loopStart != -1 {
		sc.loopStart = int(float32(sc.loopStart) / stepscale)
	}

	sc.speed = m.dev.speed
	if loadAs8Bit.Float() != 0 {
		sc.width = 1
	} else {
		sc.width = inwidth
	}
	sc.stereo = 0

	// resample / decimate to the current source rate

	if stepscale == 1 && inwidth == 1 && sc.width == 1 {
		// fast special case
		for i = 0; i < outcount; i++ {
			sc.data[i] = byte(int(data[i]) - 128)
		}
	} else {
		// general case
		samplefrac = 0
		fracstep = int(stepscale * 256)
		for i = 0; i < outcount; i++ {
			srcsample = samplefrac >> 8
			samplefrac += fracstep
			if inwidth == 2 {
				sample = int(int16(uint16(data[2*srcsample]) | uint16(data[2*srcsample+1])<<8))
			} else {
				sample = (int(data[srcsample]) - 128) << 8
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
	var namebuffer string
	var data []byte
	var info wavInfo
	var size int
	var stepscale float32
	var sc *cache

	if m.dev == nil {
		return nil
	}

	// see if still in memory
	if s.cache != nil {
		return s.cache
	}

	// load it in
	namebuffer = fmt.Sprintf("sound/%s", s.name)

	data = fs.Load(namebuffer)

	sc = nil

	if data == nil {
		console.Printf("Couldn't load %s\n", namebuffer)
	} else {
		if m.FileLoaded != nil {
			m.FileLoaded(namebuffer, data)
		}

		info = parseWav(s.name, data, fs.FileSize)
		if info.channels != 1 {
			console.Printf("%s is a stereo sample\n", s.name)
		} else {
			stepscale = float32(info.rate) / float32(m.dev.speed)
			size = int(float32(info.samples) / stepscale)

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
	var dataleft uint

	for {
		wavPos = lastChunk
		dataleft = uint(wavEnd - wavPos)

		if dataleft < 8 { // didn't find the chunk
			wavPos = -1
			return
		}

		wavPos += 4
		chunkLen = wavInt32()
		dataleft -= 8
		if chunkLen < 0 || uint(chunkLen) > dataleft {
			wavPos = -1
			return
		}
		dataleft -= uint(chunkLen)
		wavPos -= 8
		lastChunk = wavPos + 8 + chunkLen
		if chunkLen&1 != 0 && dataleft != 0 {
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

func parseWav(name string, wav []byte, wavlength int) wavInfo {
	var info wavInfo
	var i int
	var format int
	var samples int

	if wav == nil {
		return info
	}

	wavData = wav
	wavStart = 0
	wavEnd = wavlength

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
