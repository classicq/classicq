// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

package sound

import (
	"encoding/binary"
	"math"

	"github.com/classicq/classicq/internal/qtext"
)

const paintBufferSize = 512

// scaleTable[v][s] is the 8 bit sample s at volume step v.
var scaleTable [32][256]int32

func init() {
	for i := range scaleTable {
		for j := range scaleTable[i] {
			scaleTable[i][j] = int32(int8(j)) * int32(i) * 8
		}
	}
}

const (
	// fullVolume is the gain at volume 1. A busy fight stays just under the
	// clamp there.
	fullVolume = 0.2

	// volumeCurve is the power the volume is raised to on its way to a gain.
	// Half the volume then sounds about half as loud.
	volumeCurve = 1.67

	// gainBits is the number of fraction bits of the output gain. More would
	// overflow 32 bits when every channel is loud at volume 1.
	gainBits = 10
)

// outputGain returns what the mix is multiplied by on its way out, with
// gainBits fraction bits. It is worked out again only when the volume is
// another one.
func (m *Mixer) outputGain() int32 {
	if v := Volume.Float(); v != m.gainVolume {
		m.gainVolume = v
		gain := math.Pow(max(float64(v), 0), volumeCurve) * fullVolume
		// the cap keeps the conversion in range
		m.gain = int32(min(math.Round(gain*(1<<gainBits)), 1<<20))
	}
	return m.gain
}

func (m *Mixer) transferStereo(endTime int) {
	gain := m.outputGain()

	pairs := m.paintBuffer[:endTime-m.paintedTime]
	out := m.dev.buffer[4*(m.paintedTime-m.mixBase):]
	out = out[:4*len(pairs)]

	if swapStereo.Float() != 0 {
		for i := range pairs {
			frame := out[4*i : 4*i+4]
			binary.LittleEndian.PutUint16(frame, uint16(qtext.Bound(-32768, (pairs[i].right*gain)>>gainBits, 32767)))
			binary.LittleEndian.PutUint16(frame[2:], uint16(qtext.Bound(-32768, (pairs[i].left*gain)>>gainBits, 32767)))
		}
	} else {
		for i := range pairs {
			frame := out[4*i : 4*i+4]
			binary.LittleEndian.PutUint16(frame, uint16(qtext.Bound(-32768, (pairs[i].left*gain)>>gainBits, 32767)))
			binary.LittleEndian.PutUint16(frame[2:], uint16(qtext.Bound(-32768, (pairs[i].right*gain)>>gainBits, 32767)))
		}
	}
}

func (m *Mixer) transfer(endTime int) {
	if m.dev.channels == 2 {
		m.transferStereo(endTime)
		return
	}

	// a mono device gets the left side
	gain := m.outputGain()
	pairs := m.paintBuffer[:endTime-m.paintedTime]
	out := m.dev.buffer[2*(m.paintedTime-m.mixBase):]
	for i := range pairs {
		val := (pairs[i].left * gain) >> gainBits
		if val > 0x7fff {
			val = 0x7fff
		} else if val < -0x8000 {
			val = -0x8000
		}
		binary.LittleEndian.PutUint16(out[2*i:], uint16(val))
	}
}

func (m *Mixer) paint(endTime int) {
	for m.paintedTime < endTime {
		// the paint buffer can be smaller than what was asked for
		end := min(endTime, m.paintedTime+paintBufferSize)

		clear(m.paintBuffer[:end-m.paintedTime])

		for i := range m.numChannels {
			ch := &m.channels[i]
			if ch.sfx == nil {
				continue
			}
			if ch.leftVol == 0 && ch.rightVol == 0 {
				continue
			}
			// an ambient channel can be on a sound that was never loaded
			sc := ch.sfx.cache
			if sc == nil {
				ch.sfx = nil
				continue
			}

			painted := m.paintedTime
			for painted < end {
				count := min(ch.end, end) - painted
				if count > 0 {
					if sc.width == 1 {
						m.paintFrom8(ch, sc, count)
					} else {
						m.paintFrom16(ch, sc, count)
					}

					painted += count
				}

				// if at end of loop, restart
				if painted >= ch.end {
					if sc.loopStart >= 0 {
						ch.pos = sc.loopStart
						ch.end = painted + sc.length - ch.pos
					} else { // channel just stopped
						ch.sfx = nil
						break
					}
				}
			}
		}

		// write it out in the format of the device
		m.transfer(end)
		m.paintedTime = end
	}
}

func (m *Mixer) paintFrom8(ch *channel, sc *cache, count int) {
	if ch.leftVol > 255 {
		ch.leftVol = 255
	}
	if ch.rightVol > 255 {
		ch.rightVol = 255
	}

	leftScale := &scaleTable[ch.leftVol>>3]
	rightScale := &scaleTable[ch.rightVol>>3]
	samples := sc.data[ch.pos:][:count]
	out := m.paintBuffer[:len(samples)]

	for i, s := range samples {
		out[i].left += leftScale[s]
		out[i].right += rightScale[s]
	}

	ch.pos += count
}

func (m *Mixer) paintFrom16(ch *channel, sc *cache, count int) {
	leftVol := int32(ch.leftVol)
	rightVol := int32(ch.rightVol)
	samples := sc.data[2*ch.pos:][:2*count]
	out := m.paintBuffer[:count]

	for i := range out {
		s := int32(int16(binary.LittleEndian.Uint16(samples[2*i:])))
		out[i].left += (s * leftVol) >> 8
		out[i].right += (s * rightVol) >> 8
	}

	ch.pos += count
}
