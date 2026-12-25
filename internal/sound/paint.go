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

var scaleTable [32][256]int32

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
	var i int
	var end int
	var ch *channel
	var sc *cache
	var painted, count int

	for m.paintedTime < endTime {
		// the paint buffer can be smaller than what was asked for
		end = endTime
		if endTime-m.paintedTime > paintBufferSize {
			end = m.paintedTime + paintBufferSize
		}

		// clear the paint buffer
		clear(m.paintBuffer[:end-m.paintedTime])

		// paint in the channels.
		for i = 0; i < m.numChannels; i++ {
			ch = &m.channels[i]
			if ch.sfx == nil {
				continue
			}
			if ch.leftVol == 0 && ch.rightVol == 0 {
				continue
			}
			// an ambient channel can be on a sound that was never loaded
			sc = ch.sfx.cache
			if sc == nil {
				ch.sfx = nil
				continue
			}

			painted = m.paintedTime

			for painted < end { // paint up to end
				if ch.end < end {
					count = ch.end - painted
				} else {
					count = end - painted
				}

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

func initScaleTable() {
	var i, j int

	for i = range 32 {
		for j = range 256 {
			scaleTable[i][j] = int32(int8(j)) * int32(i) * 8
		}
	}
}

func (m *Mixer) paintFrom8(ch *channel, sc *cache, count int) {
	var data int
	var leftScale, rightScale *[256]int32
	var sfx []byte
	var i int

	if ch.leftVol > 255 {
		ch.leftVol = 255
	}
	if ch.rightVol > 255 {
		ch.rightVol = 255
	}

	leftScale = &scaleTable[ch.leftVol>>3]
	rightScale = &scaleTable[ch.rightVol>>3]
	sfx = sc.data[ch.pos:]

	for i = range count {
		data = int(sfx[i])
		m.paintBuffer[i].left += leftScale[data]
		m.paintBuffer[i].right += rightScale[data]
	}

	ch.pos += count
}

func (m *Mixer) paintFrom16(ch *channel, sc *cache, count int) {
	var data int32
	var left, right int32
	var leftVol, rightVol int32
	var sfx []byte
	var i int

	leftVol = int32(ch.leftVol)
	rightVol = int32(ch.rightVol)
	sfx = sc.data[2*ch.pos:]

	for i = range count {
		data = int32(int16(uint16(sfx[2*i]) | uint16(sfx[2*i+1])<<8))
		left = (data * leftVol) >> 8
		right = (data * rightVol) >> 8
		m.paintBuffer[i].left += left
		m.paintBuffer[i].right += right
	}

	ch.pos += count
}
