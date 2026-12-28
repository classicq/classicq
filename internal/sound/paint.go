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
	"encoding/binary"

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

func (m *Mixer) transferStereo(endTime int) {
	vol := int32(Volume.Float() * 256)

	pairs := m.paintBuffer[:endTime-m.paintedTime]
	out := m.dev.buffer[4*(m.paintedTime-m.mixBase):]
	out = out[:4*len(pairs)]

	if swapStereo.Float() != 0 {
		for i := range pairs {
			frame := out[4*i : 4*i+4]
			binary.LittleEndian.PutUint16(frame, uint16(qtext.Bound(-32768, (pairs[i].right*vol)>>8, 32767)))
			binary.LittleEndian.PutUint16(frame[2:], uint16(qtext.Bound(-32768, (pairs[i].left*vol)>>8, 32767)))
		}
	} else {
		for i := range pairs {
			frame := out[4*i : 4*i+4]
			binary.LittleEndian.PutUint16(frame, uint16(qtext.Bound(-32768, (pairs[i].left*vol)>>8, 32767)))
			binary.LittleEndian.PutUint16(frame[2:], uint16(qtext.Bound(-32768, (pairs[i].right*vol)>>8, 32767)))
		}
	}
}

func (m *Mixer) transfer(endTime int) {
	if m.dev.channels == 2 {
		m.transferStereo(endTime)
		return
	}

	// a mono device gets the left side
	vol := int32(Volume.Float() * 256)
	pairs := m.paintBuffer[:endTime-m.paintedTime]
	out := m.dev.buffer[2*(m.paintedTime-m.mixBase):]
	for i := range pairs {
		val := (pairs[i].left * vol) >> 8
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
