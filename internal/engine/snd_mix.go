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

package engine

// snd_mix.c -- portable code to mix sounds for snd_dma.c

import (
	"encoding/binary"
	"unsafe"

	"github.com/classicq/classicq/internal/qtext"
)

const PAINTBUFFER_SIZE = 512

var snd_scaletable [32][256]int32

func (m *Mixer) Snd_WriteLinearBlastStereo16() {
	var i int
	var val int32

	for i = 0; i < m.snd_linear_count; i += 2 {
		val = (m.snd_p[i] * m.snd_vol) >> 8
		binary.LittleEndian.PutUint16(m.snd_out[2*i:], uint16(qtext.Bound(-32768, val, 32767)))
		val = (m.snd_p[i+1] * m.snd_vol) >> 8
		binary.LittleEndian.PutUint16(m.snd_out[2*(i+1):], uint16(qtext.Bound(-32768, val, 32767)))
	}
}

func (m *Mixer) Snd_WriteLinearBlastStereo16_SwapStereo() {
	var i int
	var val int32

	for i = 0; i < m.snd_linear_count; i += 2 {
		val = (m.snd_p[i+1] * m.snd_vol) >> 8
		binary.LittleEndian.PutUint16(m.snd_out[2*i:], uint16(qtext.Bound(-32768, val, 32767)))
		val = (m.snd_p[i] * m.snd_vol) >> 8
		binary.LittleEndian.PutUint16(m.snd_out[2*(i+1):], uint16(qtext.Bound(-32768, val, 32767)))
	}
}

func (m *Mixer) S_TransferStereo16(endtime int) {
	m.snd_vol = int32(s_volume.Float() * 256)

	m.snd_p = unsafe.Slice(&m.paintbuffer[0].left, 2*PAINTBUFFER_SIZE)
	m.snd_out = m.soundcard.buffer[((m.paintedtime-m.snd_mixbase)<<1)*2:]
	m.snd_linear_count = (endtime - m.paintedtime) << 1

	if s_swapstereo.Float() != 0 {
		m.Snd_WriteLinearBlastStereo16_SwapStereo()
	} else {
		m.Snd_WriteLinearBlastStereo16()
	}
}

func (m *Mixer) S_TransferPaintBuffer(endtime int) {
	var out_idx int
	var count int
	var p []int32
	var pi int
	var step int
	var val int32
	var vol int32

	if m.soundcard.samplebits == 16 && m.soundcard.channels == 2 {
		m.S_TransferStereo16(endtime)
		return
	}

	p = unsafe.Slice(&m.paintbuffer[0].left, 2*PAINTBUFFER_SIZE)
	count = (endtime - m.paintedtime) * m.soundcard.channels
	out_idx = (m.paintedtime - m.snd_mixbase) * m.soundcard.channels
	step = 3 - m.soundcard.channels
	vol = int32(s_volume.Float() * 256)

	if m.soundcard.samplebits == 16 {
		out := m.soundcard.buffer
		for ; count > 0; count-- {
			val = (p[pi] * vol) >> 8
			pi += step
			if val > 0x7fff {
				val = 0x7fff
			} else if val < -0x8000 {
				val = -0x8000
			}
			binary.LittleEndian.PutUint16(out[2*out_idx:], uint16(val))
			out_idx++
		}
	} else if m.soundcard.samplebits == 8 {
		out := m.soundcard.buffer
		for ; count > 0; count-- {
			val = (p[pi] * vol) >> 8
			pi += step
			if val > 0x7fff {
				val = 0x7fff
			} else if val < -0x8000 {
				val = -0x8000
			}
			out[out_idx] = byte((val >> 8) + 128)
			out_idx++
		}
	}
}

/*
===============================================================================

CHANNEL MIXING

===============================================================================
*/

func (m *Mixer) S_PaintChannels(endtime int) {
	var i int
	var end int
	var ch *channel_t
	var sc *sfxcache_t
	var ltime, count int

	for m.paintedtime < endtime {
		// if paintbuffer is smaller than DMA buffer
		end = endtime
		if endtime-m.paintedtime > PAINTBUFFER_SIZE {
			end = m.paintedtime + PAINTBUFFER_SIZE
		}

		// clear the paint buffer
		clear(m.paintbuffer[:end-m.paintedtime])

		// paint in the channels.
		for i = 0; i < m.total_channels; i++ {
			ch = &m.channels[i]
			if ch.sfx == nil {
				continue
			}
			if ch.leftvol == 0 && ch.rightvol == 0 {
				continue
			}
			// an ambient channel can be on a sound that was never loaded
			sc = ch.sfx.sfxcache
			if sc == nil {
				ch.sfx = nil
				continue
			}

			ltime = m.paintedtime

			for ltime < end { // paint up to end
				if ch.end < end {
					count = ch.end - ltime
				} else {
					count = end - ltime
				}

				if count > 0 {
					if sc.width == 1 {
						m.SND_PaintChannelFrom8(ch, sc, count)
					} else {
						m.SND_PaintChannelFrom16(ch, sc, count)
					}

					ltime += count
				}

				// if at end of loop, restart
				if ltime >= ch.end {
					if sc.loopstart >= 0 {
						ch.pos = sc.loopstart
						ch.end = ltime + sc.length - ch.pos
					} else { // channel just stopped
						ch.sfx = nil
						break
					}
				}
			}
		}

		// transfer out according to DMA format
		m.S_TransferPaintBuffer(end)
		m.paintedtime = end
	}
}

func SND_InitScaletable() {
	var i, j int

	for i = 0; i < 32; i++ {
		for j = 0; j < 256; j++ {
			snd_scaletable[i][j] = int32(int8(j)) * int32(i) * 8
		}
	}
}

func (m *Mixer) SND_PaintChannelFrom8(ch *channel_t, sc *sfxcache_t, count int) {
	var data int
	var lscale, rscale *[256]int32
	var sfx []byte
	var i int

	if ch.leftvol > 255 {
		ch.leftvol = 255
	}
	if ch.rightvol > 255 {
		ch.rightvol = 255
	}

	lscale = &snd_scaletable[ch.leftvol>>3]
	rscale = &snd_scaletable[ch.rightvol>>3]
	sfx = sc.data[ch.pos:]

	for i = 0; i < count; i++ {
		data = int(sfx[i])
		m.paintbuffer[i].left += lscale[data]
		m.paintbuffer[i].right += rscale[data]
	}

	ch.pos += count
}

func (m *Mixer) SND_PaintChannelFrom16(ch *channel_t, sc *sfxcache_t, count int) {
	var data int32
	var left, right int32
	var leftvol, rightvol int32
	var sfx []byte
	var i int

	leftvol = int32(ch.leftvol)
	rightvol = int32(ch.rightvol)
	sfx = sc.data[2*ch.pos:]

	for i = 0; i < count; i++ {
		data = int32(int16(uint16(sfx[2*i]) | uint16(sfx[2*i+1])<<8))
		left = (data * leftvol) >> 8
		right = (data * rightvol) >> 8
		m.paintbuffer[i].left += left
		m.paintbuffer[i].right += right
	}

	ch.pos += count
}
