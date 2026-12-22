// Copyright (C) 2009 Mark Olsen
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

package client

import (
	"encoding/binary"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/netchan"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

const packetLossHistory = 200

const clampToIntegerMs = 1

var zeroCmd protocol.UserCmd

const (
	stateUninitialized int32 = iota
	stateSendChallenge
	stateSendConnection
	stateConnected
)

type reliableBuffer struct {
	next *reliableBuffer
	data []byte
}

// unreliable buffer for fire-and-forget commands (no ack, no retransmit)
type unreliableBuffer struct {
	next *unreliableBuffer
	data []byte
}

type netPacket struct {
	clientNext   *netPacket
	internalNext *netPacket
	delayUntil   uint64
	useCount     uint
	data         []byte
}

type sendPacket struct {
	// Like above, but for sent packets
	next       *sendPacket
	delayUntil uint64
	data       []byte
}

type connFrame struct {
	cmd           protocol.UserCmd
	sentTime      float64
	deltaSequence int
}

// Conn is the connection to a server. Its goroutine sends the movement frames
// at a fixed rate, keeps the reliable stream going and hands the received
// packets to the client.
type Conn struct {
	failed     int
	qport      uint16
	ftex       uint32
	challenge  int
	resendTime uint64
	packetLoss byte
	hostString string
	userInfo   string
	addr       sys.Addr
	done       chan struct{} // the thread
	mu         sync.Mutex
	socket     *sys.Socket
	mouse      *input.Mouse // the view angles of the movement frames

	// QW connection state info
	outgoingSequence uint32
	incomingSequence uint32

	reliableSent     uint32
	reliableSequence uint32

	outgoingReliableXor uint32
	incomingReliableXor uint32

	replyReceived [packetLossHistory]byte

	huffman    *netchan.Huffman
	huffmanCRC uint32

	// packet scratch space, only touched by the net thread
	sendBuf     [1500]byte
	compressBuf [1500]byte

	internalHead *netPacket
	internalTail *netPacket
	sendHead     *sendPacket
	sendTail     *sendPacket

	// Shared between threads
	quit                 atomic.Int32
	state                atomic.Int32
	frameMicros          uint32
	lastMoveSendTime     uint64
	moveTimeCounter      uint64
	sendTeleport         int
	movementLocked       int
	teleport             [12]byte // 6 bytes of shorts or 3 floats
	teleportSize         uint
	forwardSpeed         float32
	sideSpeed            float32
	upSpeed              float32
	onceButtons          byte
	currentButtons       byte
	priorityImpulse      byte
	normalImpulse        byte
	lag                  uint32
	lagEzCheat           int
	reliableHead         *reliableBuffer
	reliableTail         *reliableBuffer
	unreliableHead       *unreliableBuffer
	unreliableTail       *unreliableBuffer
	clientHead           *netPacket
	clientTail           *netPacket
	lastServerPacketTime uint64

	frames                [protocol.UpdateBackup]connFrame
	lastSentFrame         uint32
	framesToSend          uint32
	lastCopiedFrame       uint32
	framesToCopy          uint32
	lastEntityUpdateFrame int
}

/*****/

func writeAngle16(b []byte, f float32) {
	v := uint16(qmath.Rint(float64(f)*65536.0/360.0) & 65535)

	b[0] = byte(v)
	b[1] = byte(v >> 8)
}

func writeDeltaUserCmd(buf []byte, from, cmd *protocol.UserCmd) uint {
	i := uint(0)

	// send the movement message
	bits := 0
	if cmd.Angles[0] != from.Angles[0] {
		bits |= protocol.CMAngle1
	}
	if cmd.Angles[1] != from.Angles[1] {
		bits |= protocol.CMAngle2
	}
	if cmd.Angles[2] != from.Angles[2] {
		bits |= protocol.CMAngle3
	}
	if cmd.ForwardMove != from.ForwardMove {
		bits |= protocol.CMForward
	}
	if cmd.SideMove != from.SideMove {
		bits |= protocol.CMSide
	}
	if cmd.UpMove != from.UpMove {
		bits |= protocol.CMUp
	}
	if cmd.Buttons != from.Buttons {
		bits |= protocol.CMButtons
	}
	if cmd.Impulse != from.Impulse {
		bits |= protocol.CMImpulse
	}

	buf[i] = byte(bits)
	i++

	if bits&protocol.CMAngle1 != 0 {
		writeAngle16(buf[i:], cmd.Angles[0])
		i += 2
	}
	if bits&protocol.CMAngle2 != 0 {
		writeAngle16(buf[i:], cmd.Angles[1])
		i += 2
	}
	if bits&protocol.CMAngle3 != 0 {
		writeAngle16(buf[i:], cmd.Angles[2])
		i += 2
	}

	if bits&protocol.CMForward != 0 {
		buf[i] = byte(cmd.ForwardMove)
		buf[i+1] = byte(cmd.ForwardMove >> 8)
		i += 2
	}
	if bits&protocol.CMSide != 0 {
		buf[i] = byte(cmd.SideMove)
		buf[i+1] = byte(cmd.SideMove >> 8)
		i += 2
	}
	if bits&protocol.CMUp != 0 {
		buf[i] = byte(cmd.UpMove)
		buf[i+1] = byte(cmd.UpMove >> 8)
		i += 2
	}

	if bits&protocol.CMButtons != 0 {
		buf[i] = cmd.Buttons
		i++
	}
	if bits&protocol.CMImpulse != 0 {
		buf[i] = cmd.Impulse
		i++
	}

	buf[i] = cmd.Msec
	i++

	return i
}

/*****/

func (nq *Conn) generateFrames() {
	var hej protocol.UserCmd

	curtime := sys.Micros()

	if nq.state.Load() != stateConnected {
		return
	}

	nq.mu.Lock()

	for nq.lastMoveSendTime+uint64(nq.frameMicros) <= curtime {
		nq.lastMoveSendTime += uint64(nq.frameMicros)
		nq.moveTimeCounter += uint64(nq.frameMicros)

		hej = protocol.UserCmd{}

		hej.ForwardMove = int16(nq.forwardSpeed)
		hej.SideMove = int16(nq.sideSpeed)
		hej.UpMove = int16(nq.upSpeed)

		hej.Buttons = nq.onceButtons | nq.currentButtons
		nq.onceButtons = 0

		if nq.priorityImpulse != 0 {
			hej.Impulse = nq.priorityImpulse
			nq.priorityImpulse = 0
		} else if nq.normalImpulse != 0 {
			hej.Impulse = nq.normalImpulse
			nq.normalImpulse = 0
		}

		for i := 0; i < 3; i++ {
			hej.Angles[i] = float32(float64(qmath.Rint(float64(hej.Angles[i])*65536.0/360.0)&65535) * (360.0 / 65536.0))
		}

		hej.Msec = byte(nq.moveTimeCounter / 1000)
		nq.moveTimeCounter %= 1000
		hej.Angles = nq.mouse.Angles()

		framenum := (nq.lastSentFrame + nq.framesToSend + 1) & protocol.UpdateMask

		if nq.movementLocked != 0 {
			hej.ForwardMove = 0
			hej.SideMove = 0
			hej.UpMove = 0
		}

		nq.frames[framenum].cmd = hej
		nq.frames[framenum].sentTime = sys.Seconds()
		nq.frames[framenum].deltaSequence = -1

		if nq.lastEntityUpdateFrame != -1 && nq.outgoingSequence-uint32(nq.lastEntityUpdateFrame) < protocol.UpdateBackup {
			nq.frames[nq.outgoingSequence&protocol.UpdateMask].deltaSequence = nq.lastEntityUpdateFrame
		}

		nq.framesToSend++
		nq.framesToCopy++
	}

	nq.mu.Unlock()
}

func (nq *Conn) initThread() int {
	b := netchan.ResolveAddr(nq.hostString, &nq.addr)
	if !b {
		sys.Printf("Unable to parse/resolve hoststring\n")
	} else {
		nq.socket = sys.NewSocket(nq.addr.Type)
		if nq.socket != nil {
			nq.resendTime = 0
			nq.state.Store(stateSendChallenge)
			nq.outgoingSequence = 1
			nq.incomingSequence = 0
			nq.incomingReliableXor = 0
			nq.outgoingReliableXor = 0

			return 1
		}
	}

	return 0
}

func (nq *Conn) closeThread() {
	nq.socket.Close()
}

func (nq *Conn) queuePacket(buf []byte) {
	sendpacket := &sendPacket{data: append([]byte(nil), buf...)}
	if nq.lagEzCheat != 0 {
		sendpacket.delayUntil = sys.Micros() + uint64(nq.lag)
	} else {
		sendpacket.delayUntil = sys.Micros() + uint64(nq.lag/2)
	}

	if nq.sendTail != nil {
		nq.sendTail.next = sendpacket
		nq.sendTail = sendpacket
	} else {
		nq.sendHead = sendpacket
		nq.sendTail = sendpacket
	}
}

func (nq *Conn) sendPacket(buf []byte, to *sys.Addr, force int) {
	compressedbuf := &nq.compressBuf

	buflen := len(buf)
	if buflen >= len(compressedbuf) {
		return
	}

	if nq.huffman != nil {
		copy(compressedbuf[:10], buf[:10])
		i := nq.huffman.Compress(buf[10:buflen], compressedbuf[10:])
		if i == 0 {
			console.Printf("Huffman coding failed\n")
		} else {
			if nq.lag != 0 && force == 0 {
				nq.queuePacket(compressedbuf[:i+10])
			} else {
				nq.socket.Send(compressedbuf[:i+10], &nq.addr)
			}
		}
	} else {
		if nq.lag != 0 && force == 0 {
			nq.queuePacket(buf)
		} else {
			nq.socket.Send(buf, &nq.addr)
		}
	}
}

func (nq *Conn) disconnect() {
	var disconnectmessage [10 + 6]byte

	if nq.state.Load() == stateConnected {
		for i := 0; i < 3; i++ {
			binary.LittleEndian.PutUint32(disconnectmessage[0:], nq.outgoingSequence)
			binary.LittleEndian.PutUint32(disconnectmessage[4:], nq.incomingSequence)

			disconnectmessage[8] = byte(nq.qport)
			disconnectmessage[9] = byte(nq.qport >> 8)

			disconnectmessage[10] = protocol.ClcStringCmd
			copy(disconnectmessage[11:], "drop\x00")

			nq.sendPacket(disconnectmessage[:16], &nq.addr, 1)

			nq.outgoingSequence++
		}
	}
}

func (nq *Conn) handlePacket(netpacket *netPacket) {
	buf := netpacket.data

	sequenceNumber := uint32(buf[0])
	sequenceNumber |= uint32(buf[1]) << 8
	sequenceNumber |= uint32(buf[2]) << 16
	sequenceNumber |= uint32(buf[3]&0x7f) << 24

	nq.incomingSequence = sequenceNumber

	if buf[3]&0x80 != 0 {
		nq.outgoingReliableXor ^= 1
	}

	if sequenceNumber+packetLossHistory > nq.outgoingSequence {
		nq.replyReceived[sequenceNumber%packetLossHistory] = 1

		lostpackets := uint32(0)
		j := nq.outgoingSequence
		if j > packetLossHistory {
			j = packetLossHistory
		}

		j -= nq.outgoingSequence - sequenceNumber + 1

		for i := uint32(0); i < j; i++ {
			if nq.replyReceived[(sequenceNumber-i)%packetLossHistory] == 0 {
				lostpackets++
			}
		}

		// svc_chokecount is not taken into account
		nq.packetLoss = byte(((lostpackets * 100) + (packetLossHistory - 1)) / packetLossHistory)
	}

	// A packet the server sends without waiting for one of ours, as on a map
	// change, is numbered past the last one it has seen, so its own sequence
	// number does not tell what it answers.
	acked := binary.LittleEndian.Uint32(buf[4:]) &^ (1 << 31)

	if nq.reliableSent != 0 && acked >= nq.reliableSequence {
		// The server should have seen our reliable packet by now...

		if (nq.incomingReliableXor == 0) != (buf[7]&0x80 == 0) {
			// ... but it hasn't :/

			nq.reliableSent = 0
			nq.incomingReliableXor ^= 1
		} else {
			// And it has! Great, free up the buffers then.

			for i := uint32(0); i < nq.reliableSent; i++ {
				reliablebuffer := nq.reliableHead
				nq.reliableHead = reliablebuffer.next
			}

			if nq.reliableHead == nil {
				nq.reliableTail = nil
			}

			nq.reliableSent = 0
		}
	}
}

func (nq *Conn) queueClientPacket(netpacket *netPacket) {
	nq.mu.Lock()
	if nq.clientTail != nil {
		nq.clientTail.clientNext = netpacket
		nq.clientTail = netpacket
	} else {
		nq.clientHead = netpacket
		nq.clientTail = netpacket
	}
	nq.mu.Unlock()
}

func (nq *Conn) doReceive() {
	var addr sys.Addr
	var buf [1500]byte
	var compressedbuf [1500]byte
	var r int

	for {
		if nq.state.Load() == stateConnected && nq.huffman != nil {
			r = nq.socket.Receive(compressedbuf[:len(compressedbuf)-1], &addr)

			// OOB packets (0xffffffff prefix) skip decompression
			if r >= 4 && compressedbuf[0] == 0xff && compressedbuf[1] == 0xff && compressedbuf[2] == 0xff && compressedbuf[3] == 0xff {
				if r > len(buf) {
					r = len(buf)
				}
				copy(buf[:r], compressedbuf[:r])
			} else {
				copy(buf[:8], compressedbuf[:8])
				if r > 8 {
					r = int(nq.huffman.Decompress(compressedbuf[8:r], buf[8:len(buf)-1]))
					r += 8
				}
			}
		} else {
			r = nq.socket.Receive(buf[:len(buf)-1], &addr)
		}

		if r > 0 {
			if !addr.Equal(&nq.addr) {
				continue
			}

			nq.lastServerPacketTime = sys.Micros()

			if nq.state.Load() == stateSendChallenge {
				if r < 5 || buf[0] != 255 || buf[1] != 255 || buf[2] != 255 || buf[3] != 255 || buf[4] != protocol.S2CChallenge {
					continue
				}

				length := uint(r - 5)

				p := 5
				i := uint(0)
				for buf[p] != 0 && length != 0 {
					p++
					i++
					length--
				}

				if i < 16 {
					// reset wishlist; OR-in per server FTEX advertisement
					wishlist := nq.ftex
					nq.ftex = 0

					nq.challenge = qtext.Atoi(string(buf[5 : 5+i]))

					if length != 0 {
						p++
						length--

						for length >= 8 {
							extension := uint32(buf[p+3])<<24 | uint32(buf[p+2])<<16 | uint32(buf[p+1])<<8 | uint32(buf[p])
							value := uint32(buf[p+7])<<24 | uint32(buf[p+6])<<16 | uint32(buf[p+5])<<8 | uint32(buf[p+4])

							if extension == protocol.ExtHuff {
								console.Printf("Server supports Huffman compression\n")

								nq.huffman = netchan.FindHuffman(value)
								if nq.huffman == nil {
									console.Printf("Unable to initialise Huffman coding\n")
								} else {
									nq.huffmanCRC = value
								}
							} else if extension == protocol.ExtFTEX {
								nq.ftex |= wishlist & value
							} else if extension == protocol.ExtFTE2 || extension == protocol.ExtMVD1 {
							} else {
								console.Printf("Unknown protocol extension: %08x\n", extension)
							}

							p += 8
							length -= 8
						}
					}

					nq.state.Store(stateSendConnection)
					nq.resendTime = 0
				}
			} else if nq.state.Load() == stateSendConnection {
				if r < 5 || buf[0] != 255 || buf[1] != 255 || buf[2] != 255 || buf[3] != 255 {
					continue
				}

				if buf[4] == protocol.A2CPrint {
					length := r - 5
					p := 5
					for buf[p] != 0 && length != 0 {
						p++
						length--
					}

					buf[p] = 0

					console.Printf("Connectionless message: %s\n", string(buf[5:p]))
				} else if buf[4] == protocol.S2CConnection {
					console.Printf("Connected.\n")

					buf[0] = protocol.ClcStringCmd
					copy(buf[1:], "new\x00")
					nq.AppendReliable(buf[:5])

					nq.lastMoveSendTime = sys.Micros() - uint64(nq.frameMicros)
					nq.moveTimeCounter = 0
					nq.state.Store(stateConnected)
				} else {
					sys.Printf("Unknown packet from server: %d\n", buf[4])
				}
			} else {
				if r < 4 {
					continue
				}

				// OOB packets (0xffffffff prefix) bypass sequenced channel
				if buf[0] == 0xff && buf[1] == 0xff && buf[2] == 0xff && buf[3] == 0xff {
					netpacket := &netPacket{useCount: 1, data: append([]byte(nil), buf[:r]...)}
					nq.queueClientPacket(netpacket)
					continue
				}

				if r < 8 {
					continue
				}

				sequenceNumber := uint32(buf[0])
				sequenceNumber |= uint32(buf[1]) << 8
				sequenceNumber |= uint32(buf[2]) << 16
				sequenceNumber |= uint32(buf[3]&0x7f) << 24

				if sequenceNumber <= nq.incomingSequence {
					continue
				}

				sequenceNumber = uint32(buf[4])
				sequenceNumber |= uint32(buf[5]) << 8
				sequenceNumber |= uint32(buf[6]) << 16
				sequenceNumber |= uint32(buf[7]&0x7f) << 24

				if sequenceNumber >= nq.outgoingSequence {
					continue
				}

				netpacket := &netPacket{useCount: 1, data: append([]byte(nil), buf[:r]...)}
				if nq.lag != 0 && nq.lagEzCheat == 0 {
					netpacket.delayUntil = sys.Micros() + uint64(nq.lag/2)
				} else {
					netpacket.delayUntil = 0
				}

				if netpacket.delayUntil == 0 {
					nq.handlePacket(netpacket)
				} else {
					if nq.internalTail != nil {
						nq.internalTail.internalNext = netpacket
						nq.internalTail = netpacket
					} else {
						nq.internalHead = netpacket
						nq.internalTail = netpacket
					}

					netpacket.useCount++
				}

				nq.queueClientPacket(netpacket)
			}
		}

		if r <= 0 {
			break
		}
	}
}

func (nq *Conn) doSend() {
	const getchallenge = "\xff\xff\xff\xff" + "getchallenge\n"
	buf := &nq.sendBuf

	curtime := sys.Micros()

	// Just to avoid catastrophy with buggy Micros() implementations
	if nq.lastMoveSendTime+1000000 < curtime {
		nq.lastMoveSendTime = curtime
	}

	if nq.state.Load() == stateConnected {
		nq.generateFrames()

		for {
			if nq.framesToSend == 0 {
				break
			}

			i := uint(0)

			binary.LittleEndian.PutUint32(buf[0:], nq.outgoingSequence)
			binary.LittleEndian.PutUint32(buf[4:], nq.incomingSequence)
			i = 8

			buf[7] |= byte(nq.outgoingReliableXor << 7)

			buf[i] = byte(nq.qport)
			buf[i+1] = byte(nq.qport >> 8)
			i += 2

			buf[i] = protocol.ClcMove
			buf[i+1] = 0
			buf[i+2] = nq.packetLoss
			i += 3

			i += writeDeltaUserCmd(buf[i:], &zeroCmd, &nq.frames[(nq.outgoingSequence-2)&protocol.UpdateMask].cmd)
			i += writeDeltaUserCmd(buf[i:], &nq.frames[(nq.outgoingSequence-2)&protocol.UpdateMask].cmd, &nq.frames[(nq.outgoingSequence-1)&protocol.UpdateMask].cmd)
			i += writeDeltaUserCmd(buf[i:], &nq.frames[(nq.outgoingSequence-1)&protocol.UpdateMask].cmd, &nq.frames[nq.outgoingSequence&protocol.UpdateMask].cmd)

			buf[11] = protocol.SequenceCRC(buf[12:], int(i-12), int(nq.outgoingSequence))

			nq.mu.Lock()
			if nq.frames[nq.outgoingSequence&protocol.UpdateMask].deltaSequence != -1 {
				buf[i] = protocol.ClcDelta
				buf[i+1] = byte(nq.frames[nq.outgoingSequence&protocol.UpdateMask].deltaSequence)
				i += 2
			}

			nq.mu.Unlock()

			if nq.sendTeleport != 0 {
				buf[i] = protocol.ClcTMove
				i++
				copy(buf[i:], nq.teleport[:nq.teleportSize])
				i += nq.teleportSize
				nq.sendTeleport = 0
			}

			if nq.reliableSent == 0 {
				// Now append as many reliable buffers as we can fit
				nq.mu.Lock()

				j := uint32(0)
				reliablebuffer := nq.reliableHead
				for reliablebuffer != nil && i+uint(len(reliablebuffer.data)) < 1450 {
					copy(buf[i:], reliablebuffer.data)
					i += uint(len(reliablebuffer.data))
					reliablebuffer = reliablebuffer.next
					j++
				}

				nq.mu.Unlock()

				if j != 0 {
					nq.reliableSent = j
					nq.reliableSequence = nq.outgoingSequence
					nq.incomingReliableXor ^= 1

					buf[3] |= 0x80
				}
			}

			// Drain unreliable buffer (no ack gate)
			{
				nq.mu.Lock()

				for ub := nq.unreliableHead; ub != nil && i+uint(len(ub.data)) < 1450; ub = nq.unreliableHead {
					copy(buf[i:], ub.data)
					i += uint(len(ub.data))
					nq.unreliableHead = ub.next
				}

				if nq.unreliableHead == nil {
					nq.unreliableTail = nil
				}

				nq.mu.Unlock()
			}

			nq.sendPacket(buf[:i], &nq.addr, 0)

			nq.replyReceived[nq.outgoingSequence%packetLossHistory] = 0

			nq.mu.Lock()
			nq.lastSentFrame++
			nq.framesToSend--
			nq.outgoingSequence++
			nq.mu.Unlock()
		}
	} else {
		if nq.resendTime <= curtime {
			if nq.state.Load() == stateSendChallenge {
				nq.socket.Send([]byte(getchallenge), &nq.addr)
			} else {
				s := fmt.Sprintf("\xff\xff\xff\xff"+"connect %d %d %d \"%s\"\n", protocol.Version, nq.qport, nq.challenge, nq.userInfo)

				if nq.huffman != nil {
					s += fmt.Sprintf("0x%08x 0x%08x\n", protocol.ExtHuff, nq.huffmanCRC)
				}

				if nq.ftex != 0 {
					s += fmt.Sprintf("0x%08x 0x%08x\n", protocol.ExtFTEX, nq.ftex)
				}

				if len(s) < len(buf) {
					nq.socket.Send([]byte(s), &nq.addr)
				}
			}

			nq.resendTime = curtime + 3000000
		}
	}
}

func (nq *Conn) run() {
	defer close(nq.done)

	r := nq.initThread()
	if r == 0 {
		nq.failed = 1
	} else {
		for nq.quit.Load() == 0 {
			var waittime uint

			curtime := sys.Micros()

			if nq.state.Load() == stateConnected {
				nq.mu.Lock()

				if nq.lastMoveSendTime+uint64(nq.frameMicros) > curtime {
					waittime = uint((nq.lastMoveSendTime + uint64(nq.frameMicros)) - curtime)
				} else {
					waittime = 0
				}

				nq.mu.Unlock()
			} else {
				if nq.resendTime > curtime {
					waittime = uint(nq.resendTime - curtime)
				} else {
					waittime = 0
				}
			}

			// Mmm, sanity checks...
			if netpacket := nq.internalHead; netpacket != nil && netpacket.delayUntil > curtime+1000000 {
				for ; netpacket != nil; netpacket = netpacket.internalNext {
					netpacket.delayUntil = curtime
				}
			}

			for netpacket := nq.internalHead; netpacket != nil && netpacket.delayUntil <= curtime; netpacket = nq.internalHead {
				nq.handlePacket(netpacket)

				nq.internalHead = netpacket.internalNext
				if nq.internalHead == nil {
					nq.internalTail = nil
				}

				nq.mu.Lock()
				netpacket.useCount--
				nq.mu.Unlock()
			}

			if sendpacket := nq.sendHead; sendpacket != nil && sendpacket.delayUntil > curtime+1000000 {
				for ; sendpacket != nil; sendpacket = sendpacket.next {
					sendpacket.delayUntil = curtime
				}
			}

			for sendpacket := nq.sendHead; sendpacket != nil && sendpacket.delayUntil <= curtime; sendpacket = nq.sendHead {
				nq.socket.Send(sendpacket.data, &nq.addr)

				nq.sendHead = sendpacket.next
				if nq.sendHead == nil {
					nq.sendTail = nil
				}
			}

			if netpacket := nq.internalHead; netpacket != nil {
				if uint(netpacket.delayUntil-curtime) < waittime {
					waittime = uint(netpacket.delayUntil - curtime)
				}
			}

			if sendpacket := nq.sendHead; sendpacket != nil {
				if uint(sendpacket.delayUntil-curtime) < waittime {
					waittime = uint(sendpacket.delayUntil - curtime)
				}
			}

			if waittime != 0 {
				// Because we don't quit from signalling, but polling, and
				// the latency would be too high otherwise
				if waittime > 50000 {
					waittime = 50000
				}

				nq.socket.Wait(time.Duration(waittime) * time.Microsecond)
			}

			nq.doReceive()
			nq.doSend()
		}

		nq.disconnect()

		nq.closeThread()
	}
}

// C falls back to running the connection on the main thread when it cannot
// start one; a goroutine always starts.
func newConn(hoststring, userinfo string, qport uint16, ftex uint32, mouse *input.Mouse) *Conn {
	netqw := &Conn{}

	netqw.qport = qport
	netqw.ftex = ftex
	netqw.mouse = mouse
	netqw.state.Store(stateUninitialized)
	netqw.lastEntityUpdateFrame = -1

	netqw.setFPS(72)

	netqw.hostString = hoststring
	netqw.userInfo = userinfo

	netqw.done = make(chan struct{})
	go netqw.run()

	return netqw
}

func (nq *Conn) close() {
	// Yup, should use proper signalling
	nq.quit.Store(1)

	<-nq.done

	nq.reliableHead = nil
	nq.unreliableHead = nil
	nq.clientHead = nil
	nq.internalHead = nil
}

func (nq *Conn) setFPS(fps uint) {
	if fps != 0 {
		nq.mu.Lock()

		nq.frameMicros = uint32(1000000 / fps)
		if nq.frameMicros < 1000 {
			nq.frameMicros = 1000
		}

		if clampToIntegerMs != 0 {
			nq.frameMicros += 999
			nq.frameMicros -= nq.frameMicros % 1000
		}

		nq.mu.Unlock()
	}
}

func (nq *Conn) frameTime() uint64 {
	return uint64(nq.frameMicros)
}

// AppendReliable queues a message for the reliable stream.
func (nq *Conn) AppendReliable(buffer []byte) int {
	reliablebuffer := &reliableBuffer{data: append([]byte(nil), buffer...)}

	nq.mu.Lock()

	if nq.reliableTail != nil {
		nq.reliableTail.next = reliablebuffer
		nq.reliableTail = reliablebuffer
	} else {
		nq.reliableHead = reliablebuffer
		nq.reliableTail = reliablebuffer
	}

	nq.mu.Unlock()

	return 1
}

func (nq *Conn) appendUnreliable(buffer []byte) int {
	ub := &unreliableBuffer{data: append([]byte(nil), buffer...)}

	nq.mu.Lock()

	if nq.unreliableTail != nil {
		nq.unreliableTail.next = ub
		nq.unreliableTail = ub
	} else {
		nq.unreliableHead = ub
		nq.unreliableTail = ub
	}

	nq.mu.Unlock()

	return 1
}

func (nq *Conn) packetLength() uint {
	var ret uint

	nq.mu.Lock()

	if nq.clientHead != nil && nq.clientHead.delayUntil <= sys.Micros() {
		ret = uint(len(nq.clientHead.data))
	} else {
		ret = 0
	}

	nq.mu.Unlock()

	return ret
}

func (nq *Conn) packetData() []byte {
	var ret []byte

	nq.mu.Lock()

	if nq.clientHead != nil && nq.clientHead.delayUntil <= sys.Micros() {
		ret = nq.clientHead.data
	} else {
		ret = nil
	}

	nq.mu.Unlock()

	return ret
}

func (nq *Conn) freePacket() {
	nq.mu.Lock()

	netpacket := nq.clientHead
	nq.clientHead = netpacket.clientNext
	netpacket.useCount--
	if nq.clientHead == nil {
		nq.clientTail = nil
	}

	nq.mu.Unlock()
}

func (nq *Conn) copyFrames(frames *[protocol.UpdateBackup]Frame, newseqnr *int, startframe, numframes *uint) {
	nq.mu.Lock()

	framecount := uint(0)
	if startframe != nil {
		*startframe = uint((nq.lastCopiedFrame + 1) & protocol.UpdateMask)
	}

	for nq.framesToCopy != 0 {
		nq.lastCopiedFrame = (nq.lastCopiedFrame + 1) & protocol.UpdateMask
		frames[nq.lastCopiedFrame].cmd = nq.frames[nq.lastCopiedFrame].cmd
		frames[nq.lastCopiedFrame].sentTime = nq.frames[nq.lastCopiedFrame].sentTime
		frames[nq.lastCopiedFrame].deltaSequence = nq.frames[nq.lastCopiedFrame].deltaSequence

		nq.framesToCopy--

		framecount++
	}

	if newseqnr != nil {
		*newseqnr = int(nq.outgoingSequence + nq.framesToSend)
	}
	if numframes != nil {
		*numframes = framecount
	}

	nq.mu.Unlock()
}

func (nq *Conn) setDeltaPoint(deltaSequenceNumber int) {
	nq.mu.Lock()

	nq.lastEntityUpdateFrame = deltaSequenceNumber

	nq.mu.Unlock()
}

// setTeleport has the next movement packet move the spectator to
// position, written as floats when the connection has float coordinates.
func (nq *Conn) setTeleport(position qmath.Vec3, floats bool) {
	nq.mu.Lock()

	nq.sendTeleport = 1

	if floats {
		nq.teleportSize = 12
		binary.LittleEndian.PutUint32(nq.teleport[0:], math.Float32bits(position[0]))
		binary.LittleEndian.PutUint32(nq.teleport[4:], math.Float32bits(position[1]))
		binary.LittleEndian.PutUint32(nq.teleport[8:], math.Float32bits(position[2]))
	} else {
		nq.teleportSize = 6
		temp := uint32(int32(position[0] * 8))
		nq.teleport[0] = byte(temp)
		nq.teleport[1] = byte(temp >> 8)

		temp = uint32(int32(position[1] * 8))
		nq.teleport[2] = byte(temp)
		nq.teleport[3] = byte(temp >> 8)

		temp = uint32(int32(position[2] * 8))
		nq.teleport[4] = byte(temp)
		nq.teleport[5] = byte(temp >> 8)
	}

	nq.mu.Unlock()
}

func (nq *Conn) lockMovement() {
	nq.movementLocked = 1
}

func (nq *Conn) unlockMovement() {
	nq.movementLocked = 0
}

func (nq *Conn) setLag(microseconds uint) {
	if microseconds > 500000 {
		microseconds = 500000
	}

	nq.lag = uint32(microseconds)
}

func (nq *Conn) setLagEzCheat(enabled int) {
	nq.lagEzCheat = enabled
}

// SinceLastServerPacket is the time since the server was last heard, in
// microseconds.
func (nq *Conn) SinceLastServerPacket() uint64 {
	return sys.Micros() - nq.lastServerPacketTime
}

func (nq *Conn) negotiatedExtensions(ftex *uint32) bool {
	if nq.state.Load() < stateSendConnection {
		return false
	}

	*ftex = nq.ftex

	return true
}

func (nq *Conn) setForwardSpeed(value float32) {
	nq.forwardSpeed = value
}

func (nq *Conn) setSideSpeed(value float32) {
	nq.sideSpeed = value
}

func (nq *Conn) setUpSpeed(value float32) {
	nq.upSpeed = value
}

func (nq *Conn) buttonDown(button, impulse int) uint {
	if button < 0 || button > 2 {
		return 0
	}

	nq.mu.Lock()
	if impulse != 0 {
		nq.priorityImpulse = byte(impulse)
	}

	nq.onceButtons |= 1 << button

	ret := uint(nq.outgoingSequence)

	nq.currentButtons |= 1 << button

	nq.mu.Unlock()

	return ret
}

func (nq *Conn) buttonUp(button int) {
	if button < 0 || button > 2 {
		return
	}

	nq.currentButtons &^= 1 << button
}

func (nq *Conn) setImpulse(impulse int) {
	nq.mu.Lock()

	nq.normalImpulse = byte(impulse)

	nq.mu.Unlock()
}
