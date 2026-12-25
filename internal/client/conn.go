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

func (cn *Conn) generateFrames() {
	var hej protocol.UserCmd

	curtime := sys.Micros()

	if cn.state.Load() != stateConnected {
		return
	}

	cn.mu.Lock()

	for cn.lastMoveSendTime+uint64(cn.frameMicros) <= curtime {
		cn.lastMoveSendTime += uint64(cn.frameMicros)
		cn.moveTimeCounter += uint64(cn.frameMicros)

		hej = protocol.UserCmd{}

		hej.ForwardMove = int16(cn.forwardSpeed)
		hej.SideMove = int16(cn.sideSpeed)
		hej.UpMove = int16(cn.upSpeed)

		hej.Buttons = cn.onceButtons | cn.currentButtons
		cn.onceButtons = 0

		if cn.priorityImpulse != 0 {
			hej.Impulse = cn.priorityImpulse
			cn.priorityImpulse = 0
		} else if cn.normalImpulse != 0 {
			hej.Impulse = cn.normalImpulse
			cn.normalImpulse = 0
		}

		for i := range 3 {
			hej.Angles[i] = float32(float64(qmath.Rint(float64(hej.Angles[i])*65536.0/360.0)&65535) * (360.0 / 65536.0))
		}

		hej.Msec = byte(cn.moveTimeCounter / 1000)
		cn.moveTimeCounter %= 1000
		hej.Angles = cn.mouse.Angles()

		framenum := (cn.lastSentFrame + cn.framesToSend + 1) & protocol.UpdateMask

		if cn.movementLocked != 0 {
			hej.ForwardMove = 0
			hej.SideMove = 0
			hej.UpMove = 0
		}

		cn.frames[framenum].cmd = hej
		cn.frames[framenum].sentTime = sys.Seconds()
		cn.frames[framenum].deltaSequence = -1

		if cn.lastEntityUpdateFrame != -1 && cn.outgoingSequence-uint32(cn.lastEntityUpdateFrame) < protocol.UpdateBackup {
			cn.frames[cn.outgoingSequence&protocol.UpdateMask].deltaSequence = cn.lastEntityUpdateFrame
		}

		cn.framesToSend++
		cn.framesToCopy++
	}

	cn.mu.Unlock()
}

func (cn *Conn) initThread() int {
	b := netchan.ResolveAddr(cn.hostString, &cn.addr)
	if !b {
		sys.Printf("Unable to parse/resolve hoststring\n")
	} else {
		cn.socket = sys.NewSocket(cn.addr.Type)
		if cn.socket != nil {
			cn.resendTime = 0
			cn.state.Store(stateSendChallenge)
			cn.outgoingSequence = 1
			cn.incomingSequence = 0
			cn.incomingReliableXor = 0
			cn.outgoingReliableXor = 0

			return 1
		}
	}

	return 0
}

func (cn *Conn) closeThread() {
	cn.socket.Close()
}

func (cn *Conn) queuePacket(buf []byte) {
	sendpacket := &sendPacket{data: append([]byte(nil), buf...)}
	if cn.lagEzCheat != 0 {
		sendpacket.delayUntil = sys.Micros() + uint64(cn.lag)
	} else {
		sendpacket.delayUntil = sys.Micros() + uint64(cn.lag/2)
	}

	if cn.sendTail != nil {
		cn.sendTail.next = sendpacket
		cn.sendTail = sendpacket
	} else {
		cn.sendHead = sendpacket
		cn.sendTail = sendpacket
	}
}

func (cn *Conn) sendPacket(buf []byte, to *sys.Addr, force int) {
	compressedbuf := &cn.compressBuf

	buflen := len(buf)
	if buflen >= len(compressedbuf) {
		return
	}

	if cn.huffman != nil {
		copy(compressedbuf[:10], buf[:10])
		i := cn.huffman.Compress(buf[10:buflen], compressedbuf[10:])
		if i == 0 {
			console.Printf("Huffman coding failed\n")
		} else {
			if cn.lag != 0 && force == 0 {
				cn.queuePacket(compressedbuf[:i+10])
			} else {
				cn.socket.Send(compressedbuf[:i+10], &cn.addr)
			}
		}
	} else {
		if cn.lag != 0 && force == 0 {
			cn.queuePacket(buf)
		} else {
			cn.socket.Send(buf, &cn.addr)
		}
	}
}

func (cn *Conn) disconnect() {
	var disconnectmessage [10 + 6]byte

	if cn.state.Load() == stateConnected {
		for range 3 {
			binary.LittleEndian.PutUint32(disconnectmessage[0:], cn.outgoingSequence)
			binary.LittleEndian.PutUint32(disconnectmessage[4:], cn.incomingSequence)

			disconnectmessage[8] = byte(cn.qport)
			disconnectmessage[9] = byte(cn.qport >> 8)

			disconnectmessage[10] = protocol.ClcStringCmd
			copy(disconnectmessage[11:], "drop\x00")

			cn.sendPacket(disconnectmessage[:16], &cn.addr, 1)

			cn.outgoingSequence++
		}
	}
}

func (cn *Conn) handlePacket(netpacket *netPacket) {
	buf := netpacket.data

	sequenceNumber := uint32(buf[0])
	sequenceNumber |= uint32(buf[1]) << 8
	sequenceNumber |= uint32(buf[2]) << 16
	sequenceNumber |= uint32(buf[3]&0x7f) << 24

	cn.incomingSequence = sequenceNumber

	if buf[3]&0x80 != 0 {
		cn.outgoingReliableXor ^= 1
	}

	if sequenceNumber+packetLossHistory > cn.outgoingSequence {
		cn.replyReceived[sequenceNumber%packetLossHistory] = 1

		lostpackets := uint32(0)
		j := min(cn.outgoingSequence, packetLossHistory)

		j -= cn.outgoingSequence - sequenceNumber + 1

		for i := uint32(0); i < j; i++ {
			if cn.replyReceived[(sequenceNumber-i)%packetLossHistory] == 0 {
				lostpackets++
			}
		}

		// svc_chokecount is not taken into account
		cn.packetLoss = byte(((lostpackets * 100) + (packetLossHistory - 1)) / packetLossHistory)
	}

	// A packet the server sends without waiting for one of ours, as on a map
	// change, is numbered past the last one it has seen, so its own sequence
	// number does not tell what it answers.
	acked := binary.LittleEndian.Uint32(buf[4:]) &^ (1 << 31)

	if cn.reliableSent != 0 && acked >= cn.reliableSequence {
		// The server should have seen our reliable packet by now...

		if (cn.incomingReliableXor == 0) != (buf[7]&0x80 == 0) {
			// ... but it hasn't :/

			cn.reliableSent = 0
			cn.incomingReliableXor ^= 1
		} else {
			// And it has! Great, free up the buffers then.

			for i := uint32(0); i < cn.reliableSent; i++ {
				reliablebuffer := cn.reliableHead
				cn.reliableHead = reliablebuffer.next
			}

			if cn.reliableHead == nil {
				cn.reliableTail = nil
			}

			cn.reliableSent = 0
		}
	}
}

func (cn *Conn) queueClientPacket(netpacket *netPacket) {
	cn.mu.Lock()
	if cn.clientTail != nil {
		cn.clientTail.clientNext = netpacket
		cn.clientTail = netpacket
	} else {
		cn.clientHead = netpacket
		cn.clientTail = netpacket
	}
	cn.mu.Unlock()
}

func (cn *Conn) doReceive() {
	var addr sys.Addr
	var buf [1500]byte
	var compressedbuf [1500]byte
	var r int

	for {
		if cn.state.Load() == stateConnected && cn.huffman != nil {
			r = cn.socket.Receive(compressedbuf[:len(compressedbuf)-1], &addr)

			// OOB packets (0xffffffff prefix) skip decompression
			if r >= 4 && compressedbuf[0] == 0xff && compressedbuf[1] == 0xff && compressedbuf[2] == 0xff && compressedbuf[3] == 0xff {
				if r > len(buf) {
					r = len(buf)
				}
				copy(buf[:r], compressedbuf[:r])
			} else {
				copy(buf[:8], compressedbuf[:8])
				if r > 8 {
					r = int(cn.huffman.Decompress(compressedbuf[8:r], buf[8:len(buf)-1]))
					r += 8
				}
			}
		} else {
			r = cn.socket.Receive(buf[:len(buf)-1], &addr)
		}

		if r > 0 {
			if !addr.Equal(&cn.addr) {
				continue
			}

			cn.lastServerPacketTime = sys.Micros()

			if cn.state.Load() == stateSendChallenge {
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
					wishlist := cn.ftex
					cn.ftex = 0

					cn.challenge = qtext.Atoi(string(buf[5 : 5+i]))

					if length != 0 {
						p++
						length--

						for length >= 8 {
							extension := uint32(buf[p+3])<<24 | uint32(buf[p+2])<<16 | uint32(buf[p+1])<<8 | uint32(buf[p])
							value := uint32(buf[p+7])<<24 | uint32(buf[p+6])<<16 | uint32(buf[p+5])<<8 | uint32(buf[p+4])

							if extension == protocol.ExtHuff {
								console.Printf("Server supports Huffman compression\n")

								cn.huffman = netchan.FindHuffman(value)
								if cn.huffman == nil {
									console.Printf("Unable to initialise Huffman coding\n")
								} else {
									cn.huffmanCRC = value
								}
							} else if extension == protocol.ExtFTEX {
								cn.ftex |= wishlist & value
							} else if extension == protocol.ExtFTE2 || extension == protocol.ExtMVD1 {
							} else {
								console.Printf("Unknown protocol extension: %08x\n", extension)
							}

							p += 8
							length -= 8
						}
					}

					cn.state.Store(stateSendConnection)
					cn.resendTime = 0
				}
			} else if cn.state.Load() == stateSendConnection {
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
					cn.AppendReliable(buf[:5])

					cn.lastMoveSendTime = sys.Micros() - uint64(cn.frameMicros)
					cn.moveTimeCounter = 0
					cn.state.Store(stateConnected)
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
					cn.queueClientPacket(netpacket)
					continue
				}

				if r < 8 {
					continue
				}

				sequenceNumber := uint32(buf[0])
				sequenceNumber |= uint32(buf[1]) << 8
				sequenceNumber |= uint32(buf[2]) << 16
				sequenceNumber |= uint32(buf[3]&0x7f) << 24

				if sequenceNumber <= cn.incomingSequence {
					continue
				}

				sequenceNumber = uint32(buf[4])
				sequenceNumber |= uint32(buf[5]) << 8
				sequenceNumber |= uint32(buf[6]) << 16
				sequenceNumber |= uint32(buf[7]&0x7f) << 24

				if sequenceNumber >= cn.outgoingSequence {
					continue
				}

				netpacket := &netPacket{useCount: 1, data: append([]byte(nil), buf[:r]...)}
				if cn.lag != 0 && cn.lagEzCheat == 0 {
					netpacket.delayUntil = sys.Micros() + uint64(cn.lag/2)
				} else {
					netpacket.delayUntil = 0
				}

				if netpacket.delayUntil == 0 {
					cn.handlePacket(netpacket)
				} else {
					if cn.internalTail != nil {
						cn.internalTail.internalNext = netpacket
						cn.internalTail = netpacket
					} else {
						cn.internalHead = netpacket
						cn.internalTail = netpacket
					}

					netpacket.useCount++
				}

				cn.queueClientPacket(netpacket)
			}
		}

		if r <= 0 {
			break
		}
	}
}

func (cn *Conn) doSend() {
	const getchallenge = "\xff\xff\xff\xff" + "getchallenge\n"
	buf := &cn.sendBuf

	curtime := sys.Micros()

	// Just to avoid catastrophy with buggy Micros() implementations
	if cn.lastMoveSendTime+1000000 < curtime {
		cn.lastMoveSendTime = curtime
	}

	if cn.state.Load() == stateConnected {
		cn.generateFrames()

		for {
			if cn.framesToSend == 0 {
				break
			}

			i := uint(0)

			binary.LittleEndian.PutUint32(buf[0:], cn.outgoingSequence)
			binary.LittleEndian.PutUint32(buf[4:], cn.incomingSequence)
			i = 8

			buf[7] |= byte(cn.outgoingReliableXor << 7)

			buf[i] = byte(cn.qport)
			buf[i+1] = byte(cn.qport >> 8)
			i += 2

			buf[i] = protocol.ClcMove
			buf[i+1] = 0
			buf[i+2] = cn.packetLoss
			i += 3

			i += writeDeltaUserCmd(buf[i:], &zeroCmd, &cn.frames[(cn.outgoingSequence-2)&protocol.UpdateMask].cmd)
			i += writeDeltaUserCmd(buf[i:], &cn.frames[(cn.outgoingSequence-2)&protocol.UpdateMask].cmd, &cn.frames[(cn.outgoingSequence-1)&protocol.UpdateMask].cmd)
			i += writeDeltaUserCmd(buf[i:], &cn.frames[(cn.outgoingSequence-1)&protocol.UpdateMask].cmd, &cn.frames[cn.outgoingSequence&protocol.UpdateMask].cmd)

			buf[11] = protocol.SequenceCRC(buf[12:], int(i-12), int(cn.outgoingSequence))

			cn.mu.Lock()
			if cn.frames[cn.outgoingSequence&protocol.UpdateMask].deltaSequence != -1 {
				buf[i] = protocol.ClcDelta
				buf[i+1] = byte(cn.frames[cn.outgoingSequence&protocol.UpdateMask].deltaSequence)
				i += 2
			}

			cn.mu.Unlock()

			if cn.sendTeleport != 0 {
				buf[i] = protocol.ClcTMove
				i++
				copy(buf[i:], cn.teleport[:cn.teleportSize])
				i += cn.teleportSize
				cn.sendTeleport = 0
			}

			if cn.reliableSent == 0 {
				// Now append as many reliable buffers as we can fit
				cn.mu.Lock()

				j := uint32(0)
				reliablebuffer := cn.reliableHead
				for reliablebuffer != nil && i+uint(len(reliablebuffer.data)) < 1450 {
					copy(buf[i:], reliablebuffer.data)
					i += uint(len(reliablebuffer.data))
					reliablebuffer = reliablebuffer.next
					j++
				}

				cn.mu.Unlock()

				if j != 0 {
					cn.reliableSent = j
					cn.reliableSequence = cn.outgoingSequence
					cn.incomingReliableXor ^= 1

					buf[3] |= 0x80
				}
			}

			// Drain unreliable buffer (no ack gate)
			{
				cn.mu.Lock()

				for ub := cn.unreliableHead; ub != nil && i+uint(len(ub.data)) < 1450; ub = cn.unreliableHead {
					copy(buf[i:], ub.data)
					i += uint(len(ub.data))
					cn.unreliableHead = ub.next
				}

				if cn.unreliableHead == nil {
					cn.unreliableTail = nil
				}

				cn.mu.Unlock()
			}

			cn.sendPacket(buf[:i], &cn.addr, 0)

			cn.replyReceived[cn.outgoingSequence%packetLossHistory] = 0

			cn.mu.Lock()
			cn.lastSentFrame++
			cn.framesToSend--
			cn.outgoingSequence++
			cn.mu.Unlock()
		}
	} else {
		if cn.resendTime <= curtime {
			if cn.state.Load() == stateSendChallenge {
				cn.socket.Send([]byte(getchallenge), &cn.addr)
			} else {
				s := fmt.Sprintf("\xff\xff\xff\xff"+"connect %d %d %d \"%s\"\n", protocol.Version, cn.qport, cn.challenge, cn.userInfo)

				if cn.huffman != nil {
					s += fmt.Sprintf("0x%08x 0x%08x\n", protocol.ExtHuff, cn.huffmanCRC)
				}

				if cn.ftex != 0 {
					s += fmt.Sprintf("0x%08x 0x%08x\n", protocol.ExtFTEX, cn.ftex)
				}

				if len(s) < len(buf) {
					cn.socket.Send([]byte(s), &cn.addr)
				}
			}

			cn.resendTime = curtime + 3000000
		}
	}
}

func (cn *Conn) run() {
	defer close(cn.done)

	r := cn.initThread()
	if r == 0 {
		cn.failed = 1
	} else {
		for cn.quit.Load() == 0 {
			var waittime uint

			curtime := sys.Micros()

			if cn.state.Load() == stateConnected {
				cn.mu.Lock()

				if cn.lastMoveSendTime+uint64(cn.frameMicros) > curtime {
					waittime = uint((cn.lastMoveSendTime + uint64(cn.frameMicros)) - curtime)
				} else {
					waittime = 0
				}

				cn.mu.Unlock()
			} else {
				if cn.resendTime > curtime {
					waittime = uint(cn.resendTime - curtime)
				} else {
					waittime = 0
				}
			}

			// Mmm, sanity checks...
			if netpacket := cn.internalHead; netpacket != nil && netpacket.delayUntil > curtime+1000000 {
				for ; netpacket != nil; netpacket = netpacket.internalNext {
					netpacket.delayUntil = curtime
				}
			}

			for netpacket := cn.internalHead; netpacket != nil && netpacket.delayUntil <= curtime; netpacket = cn.internalHead {
				cn.handlePacket(netpacket)

				cn.internalHead = netpacket.internalNext
				if cn.internalHead == nil {
					cn.internalTail = nil
				}

				cn.mu.Lock()
				netpacket.useCount--
				cn.mu.Unlock()
			}

			if sendpacket := cn.sendHead; sendpacket != nil && sendpacket.delayUntil > curtime+1000000 {
				for ; sendpacket != nil; sendpacket = sendpacket.next {
					sendpacket.delayUntil = curtime
				}
			}

			for sendpacket := cn.sendHead; sendpacket != nil && sendpacket.delayUntil <= curtime; sendpacket = cn.sendHead {
				cn.socket.Send(sendpacket.data, &cn.addr)

				cn.sendHead = sendpacket.next
				if cn.sendHead == nil {
					cn.sendTail = nil
				}
			}

			if netpacket := cn.internalHead; netpacket != nil {
				if uint(netpacket.delayUntil-curtime) < waittime {
					waittime = uint(netpacket.delayUntil - curtime)
				}
			}

			if sendpacket := cn.sendHead; sendpacket != nil {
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

				cn.socket.Wait(time.Duration(waittime) * time.Microsecond)
			}

			cn.doReceive()
			cn.doSend()
		}

		cn.disconnect()

		cn.closeThread()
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

func (cn *Conn) close() {
	// Yup, should use proper signalling
	cn.quit.Store(1)

	<-cn.done

	cn.reliableHead = nil
	cn.unreliableHead = nil
	cn.clientHead = nil
	cn.internalHead = nil
}

func (cn *Conn) setFPS(fps uint) {
	if fps != 0 {
		cn.mu.Lock()

		cn.frameMicros = max(uint32(1000000/fps), 1000)

		if clampToIntegerMs != 0 {
			cn.frameMicros += 999
			cn.frameMicros -= cn.frameMicros % 1000
		}

		cn.mu.Unlock()
	}
}

func (cn *Conn) frameTime() uint64 {
	return uint64(cn.frameMicros)
}

// AppendReliable queues a message for the reliable stream.
func (cn *Conn) AppendReliable(buffer []byte) int {
	reliablebuffer := &reliableBuffer{data: append([]byte(nil), buffer...)}

	cn.mu.Lock()

	if cn.reliableTail != nil {
		cn.reliableTail.next = reliablebuffer
		cn.reliableTail = reliablebuffer
	} else {
		cn.reliableHead = reliablebuffer
		cn.reliableTail = reliablebuffer
	}

	cn.mu.Unlock()

	return 1
}

func (cn *Conn) appendUnreliable(buffer []byte) int {
	ub := &unreliableBuffer{data: append([]byte(nil), buffer...)}

	cn.mu.Lock()

	if cn.unreliableTail != nil {
		cn.unreliableTail.next = ub
		cn.unreliableTail = ub
	} else {
		cn.unreliableHead = ub
		cn.unreliableTail = ub
	}

	cn.mu.Unlock()

	return 1
}

func (cn *Conn) packetLength() uint {
	var ret uint

	cn.mu.Lock()

	if cn.clientHead != nil && cn.clientHead.delayUntil <= sys.Micros() {
		ret = uint(len(cn.clientHead.data))
	} else {
		ret = 0
	}

	cn.mu.Unlock()

	return ret
}

func (cn *Conn) packetData() []byte {
	var ret []byte

	cn.mu.Lock()

	if cn.clientHead != nil && cn.clientHead.delayUntil <= sys.Micros() {
		ret = cn.clientHead.data
	} else {
		ret = nil
	}

	cn.mu.Unlock()

	return ret
}

func (cn *Conn) freePacket() {
	cn.mu.Lock()

	netpacket := cn.clientHead
	cn.clientHead = netpacket.clientNext
	netpacket.useCount--
	if cn.clientHead == nil {
		cn.clientTail = nil
	}

	cn.mu.Unlock()
}

func (cn *Conn) copyFrames(frames *[protocol.UpdateBackup]Frame, newseqnr *int, startframe, numframes *uint) {
	cn.mu.Lock()

	framecount := uint(0)
	if startframe != nil {
		*startframe = uint((cn.lastCopiedFrame + 1) & protocol.UpdateMask)
	}

	for cn.framesToCopy != 0 {
		cn.lastCopiedFrame = (cn.lastCopiedFrame + 1) & protocol.UpdateMask
		frames[cn.lastCopiedFrame].cmd = cn.frames[cn.lastCopiedFrame].cmd
		frames[cn.lastCopiedFrame].sentTime = cn.frames[cn.lastCopiedFrame].sentTime
		frames[cn.lastCopiedFrame].deltaSequence = cn.frames[cn.lastCopiedFrame].deltaSequence

		cn.framesToCopy--

		framecount++
	}

	if newseqnr != nil {
		*newseqnr = int(cn.outgoingSequence + cn.framesToSend)
	}
	if numframes != nil {
		*numframes = framecount
	}

	cn.mu.Unlock()
}

func (cn *Conn) setDeltaPoint(deltaSequenceNumber int) {
	cn.mu.Lock()

	cn.lastEntityUpdateFrame = deltaSequenceNumber

	cn.mu.Unlock()
}

// setTeleport has the next movement packet move the spectator to
// position, written as floats when the connection has float coordinates.
func (cn *Conn) setTeleport(position qmath.Vec3, floats bool) {
	cn.mu.Lock()

	cn.sendTeleport = 1

	if floats {
		cn.teleportSize = 12
		binary.LittleEndian.PutUint32(cn.teleport[0:], math.Float32bits(position[0]))
		binary.LittleEndian.PutUint32(cn.teleport[4:], math.Float32bits(position[1]))
		binary.LittleEndian.PutUint32(cn.teleport[8:], math.Float32bits(position[2]))
	} else {
		cn.teleportSize = 6
		temp := uint32(int32(position[0] * 8))
		cn.teleport[0] = byte(temp)
		cn.teleport[1] = byte(temp >> 8)

		temp = uint32(int32(position[1] * 8))
		cn.teleport[2] = byte(temp)
		cn.teleport[3] = byte(temp >> 8)

		temp = uint32(int32(position[2] * 8))
		cn.teleport[4] = byte(temp)
		cn.teleport[5] = byte(temp >> 8)
	}

	cn.mu.Unlock()
}

func (cn *Conn) lockMovement() {
	cn.movementLocked = 1
}

func (cn *Conn) unlockMovement() {
	cn.movementLocked = 0
}

func (cn *Conn) setLag(microseconds uint) {
	if microseconds > 500000 {
		microseconds = 500000
	}

	cn.lag = uint32(microseconds)
}

func (cn *Conn) setLagEzCheat(enabled int) {
	cn.lagEzCheat = enabled
}

// SinceLastServerPacket is the time since the server was last heard, in
// microseconds.
func (cn *Conn) SinceLastServerPacket() uint64 {
	return sys.Micros() - cn.lastServerPacketTime
}

func (cn *Conn) negotiatedExtensions(ftex *uint32) bool {
	if cn.state.Load() < stateSendConnection {
		return false
	}

	*ftex = cn.ftex

	return true
}

func (cn *Conn) setForwardSpeed(value float32) {
	cn.forwardSpeed = value
}

func (cn *Conn) setSideSpeed(value float32) {
	cn.sideSpeed = value
}

func (cn *Conn) setUpSpeed(value float32) {
	cn.upSpeed = value
}

func (cn *Conn) buttonDown(button, impulse int) uint {
	if button < 0 || button > 2 {
		return 0
	}

	cn.mu.Lock()
	if impulse != 0 {
		cn.priorityImpulse = byte(impulse)
	}

	cn.onceButtons |= 1 << button

	ret := uint(cn.outgoingSequence)

	cn.currentButtons |= 1 << button

	cn.mu.Unlock()

	return ret
}

func (cn *Conn) buttonUp(button int) {
	if button < 0 || button > 2 {
		return
	}

	cn.currentButtons &^= 1 << button
}

func (cn *Conn) setImpulse(impulse int) {
	cn.mu.Lock()

	cn.normalImpulse = byte(impulse)

	cn.mu.Unlock()
}
