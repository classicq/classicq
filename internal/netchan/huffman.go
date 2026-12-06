// Copyright (C) 2006-2007 Mark Olsen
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

package netchan

import "github.com/classicq/classicq/internal/protocol"

type encEntry struct {
	bits byte
	code uint16
}

type decEntry struct {
	value byte
	bits  byte
}

// Huffman is a static Huffman coder for packet payloads. A server offers
// it by the checksum of its table.
type Huffman struct {
	enc *[256]encEntry
	dec *[2048]decEntry
}

var q3Huffman = Huffman{&q3Enc, &q3Dec}

func encodeByte(table *[256]encEntry, b byte, dst []byte, length *uint) {
	l := *length
	o := l / 8
	bitsLeft := byte(8 - (l % 8))
	if bitsLeft == 8 {
		dst[o] = 0
	}

	size := table[b].bits
	code := table[b].code

	for size != 0 {
		n := size
		if bitsLeft < size {
			n = bitsLeft
		}
		// incompressible input runs past the end before the caller falls
		// back to a raw copy; C has slack in its buffers, Go needs the check
		if o < uint(len(dst)) {
			dst[o] |= bitSwap[code>>(16-bitsLeft)]
		}
		code <<= n
		size -= n
		o++
		if o < uint(len(dst)) {
			dst[o] = 0
		}
		l += uint(n)
		bitsLeft = 8
	}

	*length = l
}

func decodeByte(table *[2048]decEntry, src []byte, length *uint) byte {
	l := *length
	o := l / 8

	index := uint16(bitSwap[src[o]]) << ((l % 8) + 8)
	index |= uint16(bitSwap[src[o+1]]) << (l % 8)
	index |= uint16(bitSwap[src[o+2]]) >> (8 - (l % 8))
	index >>= 16 - 11

	*length += uint(table[index].bits)

	return table[index].value
}

// FindHuffman returns the coder for the table checksum a server announced,
// nil when the table is not known.
func FindHuffman(tableCRC uint32) *Huffman {
	// The first value is from FTE with broken CRC generation
	if tableCRC == 0x5ed5c4e4 || tableCRC == 0x286f2e8d {
		return &q3Huffman
	}
	return nil
}

// Compress packs src into dst and returns the length written, 0 when dst
// is not larger than src. Data that does not shrink is stored as it is.
func (h *Huffman) Compress(src, dst []byte) uint {
	srcLen := uint(len(src))
	dstLen := uint(len(dst))

	if !(dstLen > srcLen) {
		return 0
	}

	buffer := dst[1:]

	var outLen uint
	for i := uint(0); i < srcLen && outLen/8 < srcLen; i++ {
		encodeByte(h.enc, src[i], buffer, &outLen)
	}

	if outLen/8 >= srcLen {
		copy(buffer, src)
		dst[0] = 0x80
		return srcLen + 1
	}

	// Wasting 1 byte, but we must be compatible...
	dst[0] = byte(8 - (outLen % 8))

	outLen += 8
	outLen /= 8

	return outLen + 1
}

// Decompress unpacks src into dst and returns the length written.
func (h *Huffman) Decompress(src, dst []byte) uint {
	srcLen := uint(len(src))

	if uint(len(dst)) < srcLen {
		return 0
	}

	if src[0] == 0x80 {
		copy(dst, src[1:])
		return srcLen - 1
	}

	// the decoder peeks up to two bytes past the data, as C does in its
	// larger scratch buffer
	var padded [protocol.MaxMsgLen + 1 + 4]byte
	copy(padded[:], src[1:])

	bits := (srcLen-1)*8 - uint(src[0])

	var outLen uint
	i := 0
	for outLen < bits && i < protocol.MaxMsgLen && i < len(dst) {
		dst[i] = decodeByte(h.dec, padded[:], &outLen)
		i++
	}

	return uint(i)
}

// compressBuffer packs the message from offset on, in place, when the
// result fits.
func (h *Huffman) compressBuffer(msg *protocol.Buffer, offset int) {
	var buf [protocol.MaxMsgLen + 1]byte

	if offset > msg.Size {
		return
	}

	size := int(h.Compress(msg.Data[offset:msg.Size], buf[:]))
	if size+offset > msg.MaxSize {
		return
	}

	copy(msg.Data[offset:], buf[:size])
	msg.Size = size + offset
}

// decompressBuffer unpacks the message from offset on, in place.
func (h *Huffman) decompressBuffer(msg *protocol.Buffer, offset int) {
	var buf [protocol.MaxMsgLen + 1]byte

	if msg.Size > len(buf) || msg.Size < offset+1 {
		return
	}

	n := copy(buf[:], msg.Data[offset:msg.Size])
	msg.Size = int(h.Decompress(buf[:n], msg.Data[offset:msg.MaxSize])) + offset
}
