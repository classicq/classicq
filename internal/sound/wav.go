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
	"errors"
	"fmt"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/fs"
)

func (m *Mixer) resample(sc *cache, inRate, inWidth int, data []byte) {
	var outCount int
	var srcSample int
	var stepScale float32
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
		for i := 0; i < outCount; i++ {
			sc.data[i] = byte(int(data[i]) - 128)
		}
	} else {
		// general case
		sampleFrac = 0
		fracStep = int(stepScale * 256)
		for i := 0; i < outCount; i++ {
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

	data, err := fs.Load(path)

	sc = nil

	if err != nil {
		console.Printf("Couldn't load %s\n", path)
	} else {
		if m.FileLoaded != nil {
			m.FileLoaded(path, data)
		}

		info, err = parseWav(data)
		if err != nil {
			console.Printf("%s: %v\n", path, err)
		} else if info.channels != 1 {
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

// wavReader walks the chunks of a wav file. Positions are offsets into data,
// -1 for a chunk that is not there, and reads past the end give zeros.
type wavReader struct {
	data      []byte
	pos       int
	start     int // where a search from the top begins
	lastChunk int // where the next search goes on
}

func (r *wavReader) byteAt(i int) byte {
	if i >= 0 && i < len(r.data) {
		return r.data[i]
	}
	return 0
}

func (r *wavReader) tagAt(i int, name string) bool {
	if i < 0 || i+4 > len(r.data) {
		return false
	}
	return string(r.data[i:i+4]) == name
}

func (r *wavReader) int16() int16 {
	val := int16(uint16(r.byteAt(r.pos)) | uint16(r.byteAt(r.pos+1))<<8)
	r.pos += 2
	return val
}

func (r *wavReader) int32() int {
	val := int(int32(uint32(r.byteAt(r.pos)) | uint32(r.byteAt(r.pos+1))<<8 | uint32(r.byteAt(r.pos+2))<<16 | uint32(r.byteAt(r.pos+3))<<24))
	r.pos += 4
	return val
}

func (r *wavReader) findNextChunk(name string) {
	for {
		r.pos = r.lastChunk
		dataLeft := uint(len(r.data) - r.pos)

		if dataLeft < 8 { // didn't find the chunk
			r.pos = -1
			return
		}

		r.pos += 4
		chunkLen := r.int32()
		dataLeft -= 8
		if chunkLen < 0 || uint(chunkLen) > dataLeft {
			r.pos = -1
			return
		}
		dataLeft -= uint(chunkLen)
		r.pos -= 8
		r.lastChunk = r.pos + 8 + chunkLen
		if chunkLen&1 != 0 && dataLeft != 0 {
			r.lastChunk++
		}
		if r.tagAt(r.pos, name) {
			return
		}
	}
}

func (r *wavReader) findChunk(name string) {
	r.lastChunk = r.start
	r.findNextChunk(name)
}

func parseWav(wav []byte) (wavInfo, error) {
	var info wavInfo
	r := wavReader{data: wav}

	// find "RIFF" chunk
	r.findChunk("RIFF")
	if !(r.pos >= 0 && r.tagAt(r.pos+8, "WAVE")) {
		return info, errors.New("missing RIFF/WAVE chunks")
	}

	// get "fmt " chunk
	r.start = r.pos + 12

	r.findChunk("fmt ")
	if r.pos < 0 {
		return info, errors.New("missing fmt chunk")
	}

	r.pos += 8
	if format := r.int16(); format != 1 {
		return info, errors.New("not in Microsoft PCM format")
	}

	info.channels = int(r.int16())
	info.rate = r.int32()
	r.pos += 4 + 2
	info.width = int(r.int16()) / 8
	if info.width == 0 {
		return info, errors.New("bad sample width")
	}

	// get cue chunk
	r.findChunk("cue ")
	if r.pos >= 0 {
		r.pos += 32
		info.loopStart = r.int32()

		// if the next chunk is a LIST chunk, look for a cue length marker
		r.findNextChunk("LIST")
		if r.pos >= 0 {
			if r.tagAt(r.pos+28, "mark") { // this is not a proper parse, but it works with cooledit...
				r.pos += 24
				info.samples = info.loopStart + r.int32() // samples in loop
			}
		}
	} else {
		info.loopStart = -1
	}

	// find data chunk
	r.findChunk("data")
	if r.pos < 0 {
		return info, errors.New("missing data chunk")
	}

	r.pos += 4
	samples := r.int32() / info.width

	if info.samples != 0 {
		if samples < info.samples {
			return info, errors.New("bad loop length")
		}
	} else {
		info.samples = samples
	}

	info.dataOffset = r.pos

	return info, nil
}
