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

// netqw.c: the connection to the server runs on its own thread, which
// sends the movement frames at a fixed rate, keeps the reliable stream
// going and hands received packets to the client.

const PLPACKETHISTORYCOUNT = 200

const CLAMPTOINTEGERMS = 1

var zerocmd protocol.UserCmd

const (
	state_uninitialised int32 = iota
	state_sendchallenge
	state_sendconnection
	state_connected
)

type ReliableBuffer struct {
	next *ReliableBuffer
	data []byte
}

// unreliable buffer for fire-and-forget commands (no ack, no retransmit)
type UnreliableBuffer struct {
	next *UnreliableBuffer
	data []byte
}

type NetPacket struct {
	clientnext   *NetPacket
	internalnext *NetPacket
	delayuntil   uint64
	usecount     uint
	data         []byte
}

type SendPacket struct {
	// Like above, but for sent packets
	next       *SendPacket
	delayuntil uint64
	data       []byte
}

type netqwFrame struct {
	cmd            protocol.UserCmd
	senttime       float64
	delta_sequence int
}

type NetQW struct {
	error_     int
	qport      uint16
	ftex       uint32
	challenge  int
	resendtime uint64
	packetloss byte
	hoststring string
	userinfo   string
	addr       sys.Addr
	done       chan struct{} // the thread
	mutex      sync.Mutex
	socket     *sys.Socket
	mouse      *input.Mouse // the view angles of the movement frames

	// QW connection state info
	current_outgoing_sequence_number uint32
	last_incoming_sequence_number    uint32

	reliable_buffers_sent    uint32
	reliable_sequence_number uint32

	outgoing_reliable_xor uint32
	incoming_reliable_xor uint32

	replyreceived [PLPACKETHISTORYCOUNT]byte

	huffcontext *netchan.Huffman
	huffcrc     uint32

	// packet scratch space, only touched by the net thread
	sendbuf     [1500]byte
	compressbuf [1500]byte

	internalnetpackethead *NetPacket
	internalnetpackettail *NetPacket
	sendpackethead        *SendPacket
	sendpackettail        *SendPacket

	// Shared between threads
	quit                 atomic.Int32
	state                atomic.Int32
	microsecondsperframe uint32
	lastmovesendtime     uint64
	movetimecounter      uint64
	send_tmove           int
	movement_locked      int
	tmove                [12]byte // 6 bytes of shorts or 3 floats
	tmove_size           uint
	forwardspeed         float32
	sidespeed            float32
	upspeed              float32
	oncebuttons          byte
	currentbuttons       byte
	priorityimpulse      byte
	normalimpulse        byte
	lag                  uint32
	lag_ezcheat          int
	reliablebufferhead   *ReliableBuffer
	reliablebuffertail   *ReliableBuffer
	unreliablebufferhead *UnreliableBuffer
	unreliablebuffertail *UnreliableBuffer
	clientnetpackethead  *NetPacket
	clientnetpackettail  *NetPacket
	lastserverpackettime uint64

	frames                            [protocol.UpdateBackup]netqwFrame
	lastsentframe                     uint32
	framestosend                      uint32
	lastcopiedframe                   uint32
	framestocopy                      uint32
	last_received_entity_update_frame int
}

/*****/

func WriteAngle16(b []byte, f float32) {
	v := uint16(qmath.Rint(float64(f)*65536.0/360.0) & 65535)

	b[0] = byte(v)
	b[1] = byte(v >> 8)
}

func WriteDeltaUsercmd(buf []byte, from, cmd *protocol.UserCmd) uint {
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
		WriteAngle16(buf[i:], cmd.Angles[0])
		i += 2
	}
	if bits&protocol.CMAngle2 != 0 {
		WriteAngle16(buf[i:], cmd.Angles[1])
		i += 2
	}
	if bits&protocol.CMAngle3 != 0 {
		WriteAngle16(buf[i:], cmd.Angles[2])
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

func NetQW_GenerateFrames(netqw *NetQW) {
	var hej protocol.UserCmd

	curtime := sys.Micros()

	if netqw.state.Load() != state_connected {
		return
	}

	netqw.mutex.Lock()

	for netqw.lastmovesendtime+uint64(netqw.microsecondsperframe) <= curtime {
		netqw.lastmovesendtime += uint64(netqw.microsecondsperframe)
		netqw.movetimecounter += uint64(netqw.microsecondsperframe)

		hej = protocol.UserCmd{}

		hej.ForwardMove = int16(netqw.forwardspeed)
		hej.SideMove = int16(netqw.sidespeed)
		hej.UpMove = int16(netqw.upspeed)

		hej.Buttons = netqw.oncebuttons | netqw.currentbuttons
		netqw.oncebuttons = 0

		if netqw.priorityimpulse != 0 {
			hej.Impulse = netqw.priorityimpulse
			netqw.priorityimpulse = 0
		} else if netqw.normalimpulse != 0 {
			hej.Impulse = netqw.normalimpulse
			netqw.normalimpulse = 0
		}

		for i := 0; i < 3; i++ {
			hej.Angles[i] = float32(float64(qmath.Rint(float64(hej.Angles[i])*65536.0/360.0)&65535) * (360.0 / 65536.0))
		}

		hej.Msec = byte(netqw.movetimecounter / 1000)
		netqw.movetimecounter %= 1000
		hej.Angles = netqw.mouse.Angles()

		framenum := (netqw.lastsentframe + netqw.framestosend + 1) & protocol.UpdateMask

		if netqw.movement_locked != 0 {
			hej.ForwardMove = 0
			hej.SideMove = 0
			hej.UpMove = 0
		}

		netqw.frames[framenum].cmd = hej
		netqw.frames[framenum].senttime = sys.Seconds()
		netqw.frames[framenum].delta_sequence = -1

		if netqw.last_received_entity_update_frame != -1 && netqw.current_outgoing_sequence_number-uint32(netqw.last_received_entity_update_frame) < protocol.UpdateBackup {
			netqw.frames[netqw.current_outgoing_sequence_number&protocol.UpdateMask].delta_sequence = netqw.last_received_entity_update_frame
		}

		netqw.framestosend++
		netqw.framestocopy++
	}

	netqw.mutex.Unlock()
}

func NetQW_Thread_Init(netqw *NetQW) int {
	b := netchan.ResolveAddr(netqw.hoststring, &netqw.addr)
	if !b {
		sys.Printf("Unable to parse/resolve hoststring\n")
	} else {
		netqw.socket = sys.NewSocket(netqw.addr.Type)
		if netqw.socket != nil {
			netqw.resendtime = 0
			netqw.state.Store(state_sendchallenge)
			netqw.current_outgoing_sequence_number = 1
			netqw.last_incoming_sequence_number = 0
			netqw.incoming_reliable_xor = 0
			netqw.outgoing_reliable_xor = 0

			return 1
		}
	}

	return 0
}

func NetQW_Thread_Deinit(netqw *NetQW) {
	netqw.socket.Close()
}

func NetQW_Thread_QueuePacket(netqw *NetQW, buf []byte) {
	sendpacket := &SendPacket{data: append([]byte(nil), buf...)}
	if netqw.lag_ezcheat != 0 {
		sendpacket.delayuntil = sys.Micros() + uint64(netqw.lag)
	} else {
		sendpacket.delayuntil = sys.Micros() + uint64(netqw.lag/2)
	}

	if netqw.sendpackettail != nil {
		netqw.sendpackettail.next = sendpacket
		netqw.sendpackettail = sendpacket
	} else {
		netqw.sendpackethead = sendpacket
		netqw.sendpackettail = sendpacket
	}
}

func NetQW_Thread_SendPacket(netqw *NetQW, buf []byte, to *sys.Addr, force int) {
	compressedbuf := &netqw.compressbuf

	buflen := len(buf)
	if buflen >= len(compressedbuf) {
		return
	}

	if netqw.huffcontext != nil {
		copy(compressedbuf[:10], buf[:10])
		i := netqw.huffcontext.Compress(buf[10:buflen], compressedbuf[10:])
		if i == 0 {
			console.Printf("Huffman coding failed\n")
		} else {
			if netqw.lag != 0 && force == 0 {
				NetQW_Thread_QueuePacket(netqw, compressedbuf[:i+10])
			} else {
				netqw.socket.Send(compressedbuf[:i+10], &netqw.addr)
			}
		}
	} else {
		if netqw.lag != 0 && force == 0 {
			NetQW_Thread_QueuePacket(netqw, buf)
		} else {
			netqw.socket.Send(buf, &netqw.addr)
		}
	}
}

func NetQW_Thread_Disconnect(netqw *NetQW) {
	var disconnectmessage [10 + 6]byte

	if netqw.state.Load() == state_connected {
		for i := 0; i < 3; i++ {
			binary.LittleEndian.PutUint32(disconnectmessage[0:], netqw.current_outgoing_sequence_number)
			binary.LittleEndian.PutUint32(disconnectmessage[4:], netqw.last_incoming_sequence_number)

			disconnectmessage[8] = byte(netqw.qport)
			disconnectmessage[9] = byte(netqw.qport >> 8)

			disconnectmessage[10] = protocol.ClcStringCmd
			copy(disconnectmessage[11:], "drop\x00")

			NetQW_Thread_SendPacket(netqw, disconnectmessage[:16], &netqw.addr, 1)

			netqw.current_outgoing_sequence_number++
		}
	}
}

func NetQW_Thread_HandleReceivedPacket(netqw *NetQW, netpacket *NetPacket) {
	buf := netpacket.data

	sequence_number := uint32(buf[0])
	sequence_number |= uint32(buf[1]) << 8
	sequence_number |= uint32(buf[2]) << 16
	sequence_number |= uint32(buf[3]&0x7f) << 24

	netqw.last_incoming_sequence_number = sequence_number

	if buf[3]&0x80 != 0 {
		netqw.outgoing_reliable_xor ^= 1
	}

	if sequence_number+PLPACKETHISTORYCOUNT > netqw.current_outgoing_sequence_number {
		netqw.replyreceived[sequence_number%PLPACKETHISTORYCOUNT] = 1

		lostpackets := uint32(0)
		j := netqw.current_outgoing_sequence_number
		if j > PLPACKETHISTORYCOUNT {
			j = PLPACKETHISTORYCOUNT
		}

		j -= netqw.current_outgoing_sequence_number - sequence_number + 1

		for i := uint32(0); i < j; i++ {
			if netqw.replyreceived[(sequence_number-i)%PLPACKETHISTORYCOUNT] == 0 {
				lostpackets++
			}
		}

		// svc_chokecount is not taken into account
		netqw.packetloss = byte(((lostpackets * 100) + (PLPACKETHISTORYCOUNT - 1)) / PLPACKETHISTORYCOUNT)
	}

	// A packet the server sends without waiting for one of ours, as on a map
	// change, is numbered past the last one it has seen, so its own sequence
	// number does not tell what it answers.
	acked := binary.LittleEndian.Uint32(buf[4:]) &^ (1 << 31)

	if netqw.reliable_buffers_sent != 0 && acked >= netqw.reliable_sequence_number {
		// The server should have seen our reliable packet by now...

		if (netqw.incoming_reliable_xor == 0) != (buf[7]&0x80 == 0) {
			// ... but it hasn't :/

			netqw.reliable_buffers_sent = 0
			netqw.incoming_reliable_xor ^= 1
		} else {
			// And it has! Great, free up the buffers then.

			for i := uint32(0); i < netqw.reliable_buffers_sent; i++ {
				reliablebuffer := netqw.reliablebufferhead
				netqw.reliablebufferhead = reliablebuffer.next
			}

			if netqw.reliablebufferhead == nil {
				netqw.reliablebuffertail = nil
			}

			netqw.reliable_buffers_sent = 0
		}
	}
}

func netqwQueueClientPacket(netqw *NetQW, netpacket *NetPacket) {
	netqw.mutex.Lock()
	if netqw.clientnetpackettail != nil {
		netqw.clientnetpackettail.clientnext = netpacket
		netqw.clientnetpackettail = netpacket
	} else {
		netqw.clientnetpackethead = netpacket
		netqw.clientnetpackettail = netpacket
	}
	netqw.mutex.Unlock()
}

func NetQW_Thread_DoReceive(netqw *NetQW) {
	var addr sys.Addr
	var buf [1500]byte
	var compressedbuf [1500]byte
	var r int

	for {
		if netqw.state.Load() == state_connected && netqw.huffcontext != nil {
			r = netqw.socket.Receive(compressedbuf[:len(compressedbuf)-1], &addr)

			// OOB packets (0xffffffff prefix) skip decompression
			if r >= 4 && compressedbuf[0] == 0xff && compressedbuf[1] == 0xff && compressedbuf[2] == 0xff && compressedbuf[3] == 0xff {
				if r > len(buf) {
					r = len(buf)
				}
				copy(buf[:r], compressedbuf[:r])
			} else {
				copy(buf[:8], compressedbuf[:8])
				if r > 8 {
					r = int(netqw.huffcontext.Decompress(compressedbuf[8:r], buf[8:len(buf)-1]))
					r += 8
				}
			}
		} else {
			r = netqw.socket.Receive(buf[:len(buf)-1], &addr)
		}

		if r > 0 {
			if !addr.Equal(&netqw.addr) {
				continue
			}

			netqw.lastserverpackettime = sys.Micros()

			if netqw.state.Load() == state_sendchallenge {
				if r < 5 || buf[0] != 255 || buf[1] != 255 || buf[2] != 255 || buf[3] != 255 || buf[4] != protocol.S2CChallenge {
					continue
				}

				len_ := uint(r - 5)

				p := 5
				i := uint(0)
				for buf[p] != 0 && len_ != 0 {
					p++
					i++
					len_--
				}

				if i < 16 {
					// reset wishlist; OR-in per server FTEX advertisement
					ftex_wishlist := netqw.ftex
					netqw.ftex = 0

					netqw.challenge = qtext.Atoi(string(buf[5 : 5+i]))

					if len_ != 0 {
						p++
						len_--

						for len_ >= 8 {
							extension := uint32(buf[p+3])<<24 | uint32(buf[p+2])<<16 | uint32(buf[p+1])<<8 | uint32(buf[p])
							value := uint32(buf[p+7])<<24 | uint32(buf[p+6])<<16 | uint32(buf[p+5])<<8 | uint32(buf[p+4])

							if extension == protocol.ExtHuff {
								console.Printf("Server supports Huffman compression\n")

								netqw.huffcontext = netchan.FindHuffman(value)
								if netqw.huffcontext == nil {
									console.Printf("Unable to initialise Huffman coding\n")
								} else {
									netqw.huffcrc = value
								}
							} else if extension == protocol.ExtFTEX {
								netqw.ftex |= ftex_wishlist & value
							} else if extension == protocol.ExtFTE2 || extension == protocol.ExtMVD1 {
							} else {
								console.Printf("Unknown protocol extension: %08x\n", extension)
							}

							p += 8
							len_ -= 8
						}
					}

					netqw.state.Store(state_sendconnection)
					netqw.resendtime = 0
				}
			} else if netqw.state.Load() == state_sendconnection {
				if r < 5 || buf[0] != 255 || buf[1] != 255 || buf[2] != 255 || buf[3] != 255 {
					continue
				}

				if buf[4] == protocol.A2CPrint {
					len_ := r - 5
					p := 5
					for buf[p] != 0 && len_ != 0 {
						p++
						len_--
					}

					buf[p] = 0

					console.Printf("Connectionless message: %s\n", string(buf[5:p]))
				} else if buf[4] == protocol.S2CConnection {
					console.Printf("Connected.\n")

					buf[0] = protocol.ClcStringCmd
					copy(buf[1:], "new\x00")
					NetQW_AppendReliableBuffer(netqw, buf[:5])

					netqw.lastmovesendtime = sys.Micros() - uint64(netqw.microsecondsperframe)
					netqw.movetimecounter = 0
					netqw.state.Store(state_connected)
				} else {
					sys.Printf("Unknown packet from server: %d\n", buf[4])
				}
			} else {
				if r < 4 {
					continue
				}

				// OOB packets (0xffffffff prefix) bypass sequenced channel
				if buf[0] == 0xff && buf[1] == 0xff && buf[2] == 0xff && buf[3] == 0xff {
					netpacket := &NetPacket{usecount: 1, data: append([]byte(nil), buf[:r]...)}
					netqwQueueClientPacket(netqw, netpacket)
					continue
				}

				if r < 8 {
					continue
				}

				sequence_number := uint32(buf[0])
				sequence_number |= uint32(buf[1]) << 8
				sequence_number |= uint32(buf[2]) << 16
				sequence_number |= uint32(buf[3]&0x7f) << 24

				if sequence_number <= netqw.last_incoming_sequence_number {
					continue
				}

				sequence_number = uint32(buf[4])
				sequence_number |= uint32(buf[5]) << 8
				sequence_number |= uint32(buf[6]) << 16
				sequence_number |= uint32(buf[7]&0x7f) << 24

				if sequence_number >= netqw.current_outgoing_sequence_number {
					continue
				}

				netpacket := &NetPacket{usecount: 1, data: append([]byte(nil), buf[:r]...)}
				if netqw.lag != 0 && netqw.lag_ezcheat == 0 {
					netpacket.delayuntil = sys.Micros() + uint64(netqw.lag/2)
				} else {
					netpacket.delayuntil = 0
				}

				if netpacket.delayuntil == 0 {
					NetQW_Thread_HandleReceivedPacket(netqw, netpacket)
				} else {
					if netqw.internalnetpackettail != nil {
						netqw.internalnetpackettail.internalnext = netpacket
						netqw.internalnetpackettail = netpacket
					} else {
						netqw.internalnetpackethead = netpacket
						netqw.internalnetpackettail = netpacket
					}

					netpacket.usecount++
				}

				netqwQueueClientPacket(netqw, netpacket)
			}
		}

		if r <= 0 {
			break
		}
	}
}

func NetQW_Thread_DoSend(netqw *NetQW) {
	const getchallenge = "\xff\xff\xff\xff" + "getchallenge\n"
	buf := &netqw.sendbuf

	curtime := sys.Micros()

	// Just to avoid catastrophy with buggy Micros() implementations
	if netqw.lastmovesendtime+1000000 < curtime {
		netqw.lastmovesendtime = curtime
	}

	if netqw.state.Load() == state_connected {
		NetQW_GenerateFrames(netqw)

		for {
			if netqw.framestosend == 0 {
				break
			}

			i := uint(0)

			binary.LittleEndian.PutUint32(buf[0:], netqw.current_outgoing_sequence_number)
			binary.LittleEndian.PutUint32(buf[4:], netqw.last_incoming_sequence_number)
			i = 8

			buf[7] |= byte(netqw.outgoing_reliable_xor << 7)

			buf[i] = byte(netqw.qport)
			buf[i+1] = byte(netqw.qport >> 8)
			i += 2

			buf[i] = protocol.ClcMove
			buf[i+1] = 0
			buf[i+2] = netqw.packetloss
			i += 3

			i += WriteDeltaUsercmd(buf[i:], &zerocmd, &netqw.frames[(netqw.current_outgoing_sequence_number-2)&protocol.UpdateMask].cmd)
			i += WriteDeltaUsercmd(buf[i:], &netqw.frames[(netqw.current_outgoing_sequence_number-2)&protocol.UpdateMask].cmd, &netqw.frames[(netqw.current_outgoing_sequence_number-1)&protocol.UpdateMask].cmd)
			i += WriteDeltaUsercmd(buf[i:], &netqw.frames[(netqw.current_outgoing_sequence_number-1)&protocol.UpdateMask].cmd, &netqw.frames[netqw.current_outgoing_sequence_number&protocol.UpdateMask].cmd)

			buf[11] = protocol.SequenceCRC(buf[12:], int(i-12), int(netqw.current_outgoing_sequence_number))

			netqw.mutex.Lock()
			if netqw.frames[netqw.current_outgoing_sequence_number&protocol.UpdateMask].delta_sequence != -1 {
				buf[i] = protocol.ClcDelta
				buf[i+1] = byte(netqw.frames[netqw.current_outgoing_sequence_number&protocol.UpdateMask].delta_sequence)
				i += 2
			}

			netqw.mutex.Unlock()

			if netqw.send_tmove != 0 {
				buf[i] = protocol.ClcTMove
				i++
				copy(buf[i:], netqw.tmove[:netqw.tmove_size])
				i += netqw.tmove_size
				netqw.send_tmove = 0
			}

			if netqw.reliable_buffers_sent == 0 {
				// Now append as many reliable buffers as we can fit
				netqw.mutex.Lock()

				j := uint32(0)
				reliablebuffer := netqw.reliablebufferhead
				for reliablebuffer != nil && i+uint(len(reliablebuffer.data)) < 1450 {
					copy(buf[i:], reliablebuffer.data)
					i += uint(len(reliablebuffer.data))
					reliablebuffer = reliablebuffer.next
					j++
				}

				netqw.mutex.Unlock()

				if j != 0 {
					netqw.reliable_buffers_sent = j
					netqw.reliable_sequence_number = netqw.current_outgoing_sequence_number
					netqw.incoming_reliable_xor ^= 1

					buf[3] |= 0x80
				}
			}

			// Drain unreliable buffer (no ack gate)
			{
				netqw.mutex.Lock()

				for ub := netqw.unreliablebufferhead; ub != nil && i+uint(len(ub.data)) < 1450; ub = netqw.unreliablebufferhead {
					copy(buf[i:], ub.data)
					i += uint(len(ub.data))
					netqw.unreliablebufferhead = ub.next
				}

				if netqw.unreliablebufferhead == nil {
					netqw.unreliablebuffertail = nil
				}

				netqw.mutex.Unlock()
			}

			NetQW_Thread_SendPacket(netqw, buf[:i], &netqw.addr, 0)

			netqw.replyreceived[netqw.current_outgoing_sequence_number%PLPACKETHISTORYCOUNT] = 0

			netqw.mutex.Lock()
			netqw.lastsentframe++
			netqw.framestosend--
			netqw.current_outgoing_sequence_number++
			netqw.mutex.Unlock()
		}
	} else {
		if netqw.resendtime <= curtime {
			if netqw.state.Load() == state_sendchallenge {
				netqw.socket.Send([]byte(getchallenge), &netqw.addr)
			} else {
				s := fmt.Sprintf("\xff\xff\xff\xff"+"connect %d %d %d \"%s\"\n", protocol.Version, netqw.qport, netqw.challenge, netqw.userinfo)

				if netqw.huffcontext != nil {
					s += fmt.Sprintf("0x%08x 0x%08x\n", protocol.ExtHuff, netqw.huffcrc)
				}

				if netqw.ftex != 0 {
					s += fmt.Sprintf("0x%08x 0x%08x\n", protocol.ExtFTEX, netqw.ftex)
				}

				if len(s) < len(buf) {
					netqw.socket.Send([]byte(s), &netqw.addr)
				}
			}

			netqw.resendtime = curtime + 3000000
		}
	}
}

func NetQW_Thread(netqw *NetQW) {
	defer close(netqw.done)

	r := NetQW_Thread_Init(netqw)
	if r == 0 {
		netqw.error_ = 1
	} else {
		for netqw.quit.Load() == 0 {
			var waittime uint

			curtime := sys.Micros()

			if netqw.state.Load() == state_connected {
				netqw.mutex.Lock()

				if netqw.lastmovesendtime+uint64(netqw.microsecondsperframe) > curtime {
					waittime = uint((netqw.lastmovesendtime + uint64(netqw.microsecondsperframe)) - curtime)
				} else {
					waittime = 0
				}

				netqw.mutex.Unlock()
			} else {
				if netqw.resendtime > curtime {
					waittime = uint(netqw.resendtime - curtime)
				} else {
					waittime = 0
				}
			}

			// Mmm, sanity checks...
			if netpacket := netqw.internalnetpackethead; netpacket != nil && netpacket.delayuntil > curtime+1000000 {
				for ; netpacket != nil; netpacket = netpacket.internalnext {
					netpacket.delayuntil = curtime
				}
			}

			for netpacket := netqw.internalnetpackethead; netpacket != nil && netpacket.delayuntil <= curtime; netpacket = netqw.internalnetpackethead {
				NetQW_Thread_HandleReceivedPacket(netqw, netpacket)

				netqw.internalnetpackethead = netpacket.internalnext
				if netqw.internalnetpackethead == nil {
					netqw.internalnetpackettail = nil
				}

				netqw.mutex.Lock()
				netpacket.usecount--
				netqw.mutex.Unlock()
			}

			if sendpacket := netqw.sendpackethead; sendpacket != nil && sendpacket.delayuntil > curtime+1000000 {
				for ; sendpacket != nil; sendpacket = sendpacket.next {
					sendpacket.delayuntil = curtime
				}
			}

			for sendpacket := netqw.sendpackethead; sendpacket != nil && sendpacket.delayuntil <= curtime; sendpacket = netqw.sendpackethead {
				netqw.socket.Send(sendpacket.data, &netqw.addr)

				netqw.sendpackethead = sendpacket.next
				if netqw.sendpackethead == nil {
					netqw.sendpackettail = nil
				}
			}

			if netpacket := netqw.internalnetpackethead; netpacket != nil {
				if uint(netpacket.delayuntil-curtime) < waittime {
					waittime = uint(netpacket.delayuntil - curtime)
				}
			}

			if sendpacket := netqw.sendpackethead; sendpacket != nil {
				if uint(sendpacket.delayuntil-curtime) < waittime {
					waittime = uint(sendpacket.delayuntil - curtime)
				}
			}

			if waittime != 0 {
				// Because we don't quit from signalling, but polling, and
				// the latency would be too high otherwise
				if waittime > 50000 {
					waittime = 50000
				}

				netqw.socket.Wait(time.Duration(waittime) * time.Microsecond)
			}

			NetQW_Thread_DoReceive(netqw)
			NetQW_Thread_DoSend(netqw)
		}

		NetQW_Thread_Disconnect(netqw)

		NetQW_Thread_Deinit(netqw)
	}
}

// C falls back to running the connection on the main thread when it cannot
// start one; a goroutine always starts.
func NetQW_Create(hoststring, userinfo string, qport uint16, ftex uint32, mouse *input.Mouse) *NetQW {
	netqw := &NetQW{}

	netqw.qport = qport
	netqw.ftex = ftex
	netqw.mouse = mouse
	netqw.state.Store(state_uninitialised)
	netqw.last_received_entity_update_frame = -1

	NetQW_SetFPS(netqw, 72)

	netqw.hoststring = hoststring
	netqw.userinfo = userinfo

	netqw.done = make(chan struct{})
	go NetQW_Thread(netqw)

	return netqw
}

func NetQW_Delete(netqw *NetQW) {
	// Yup, should use proper signalling
	netqw.quit.Store(1)

	<-netqw.done

	netqw.reliablebufferhead = nil
	netqw.unreliablebufferhead = nil
	netqw.clientnetpackethead = nil
	netqw.internalnetpackethead = nil
}

func NetQW_Receive(netqw *NetQW) {
}

func NetQW_Send(netqw *NetQW) {
}

func NetQW_SetFPS(netqw *NetQW, fps uint) {
	if fps != 0 {
		netqw.mutex.Lock()

		netqw.microsecondsperframe = uint32(1000000 / fps)
		if netqw.microsecondsperframe < 1000 {
			netqw.microsecondsperframe = 1000
		}

		if CLAMPTOINTEGERMS != 0 {
			netqw.microsecondsperframe += 999
			netqw.microsecondsperframe -= netqw.microsecondsperframe % 1000
		}

		netqw.mutex.Unlock()
	}
}

func NetQW_GetFrameTime(netqw *NetQW) uint64 {
	return uint64(netqw.microsecondsperframe)
}

func NetQW_AppendReliableBuffer(netqw *NetQW, buffer []byte) int {
	reliablebuffer := &ReliableBuffer{data: append([]byte(nil), buffer...)}

	netqw.mutex.Lock()

	if netqw.reliablebuffertail != nil {
		netqw.reliablebuffertail.next = reliablebuffer
		netqw.reliablebuffertail = reliablebuffer
	} else {
		netqw.reliablebufferhead = reliablebuffer
		netqw.reliablebuffertail = reliablebuffer
	}

	netqw.mutex.Unlock()

	return 1
}

func NetQW_AppendUnreliableBuffer(netqw *NetQW, buffer []byte) int {
	ub := &UnreliableBuffer{data: append([]byte(nil), buffer...)}

	netqw.mutex.Lock()

	if netqw.unreliablebuffertail != nil {
		netqw.unreliablebuffertail.next = ub
		netqw.unreliablebuffertail = ub
	} else {
		netqw.unreliablebufferhead = ub
		netqw.unreliablebuffertail = ub
	}

	netqw.mutex.Unlock()

	return 1
}

func NetQW_GetPacketLength(netqw *NetQW) uint {
	var ret uint

	netqw.mutex.Lock()

	if netqw.clientnetpackethead != nil && netqw.clientnetpackethead.delayuntil <= sys.Micros() {
		ret = uint(len(netqw.clientnetpackethead.data))
	} else {
		ret = 0
	}

	netqw.mutex.Unlock()

	return ret
}

func NetQW_GetPacketData(netqw *NetQW) []byte {
	var ret []byte

	netqw.mutex.Lock()

	if netqw.clientnetpackethead != nil && netqw.clientnetpackethead.delayuntil <= sys.Micros() {
		ret = netqw.clientnetpackethead.data
	} else {
		ret = nil
	}

	netqw.mutex.Unlock()

	return ret
}

func NetQW_FreePacket(netqw *NetQW) {
	netqw.mutex.Lock()

	netpacket := netqw.clientnetpackethead
	netqw.clientnetpackethead = netpacket.clientnext
	netpacket.usecount--
	if netqw.clientnetpackethead == nil {
		netqw.clientnetpackettail = nil
	}

	netqw.mutex.Unlock()
}

func NetQW_CopyFrames(netqw *NetQW, frames *[protocol.UpdateBackup]frame_t, newseqnr *int, startframe, numframes *uint) {
	netqw.mutex.Lock()

	framecount := uint(0)
	if startframe != nil {
		*startframe = uint((netqw.lastcopiedframe + 1) & protocol.UpdateMask)
	}

	for netqw.framestocopy != 0 {
		netqw.lastcopiedframe = (netqw.lastcopiedframe + 1) & protocol.UpdateMask
		frames[netqw.lastcopiedframe].cmd = netqw.frames[netqw.lastcopiedframe].cmd
		frames[netqw.lastcopiedframe].senttime = netqw.frames[netqw.lastcopiedframe].senttime
		frames[netqw.lastcopiedframe].delta_sequence = netqw.frames[netqw.lastcopiedframe].delta_sequence

		netqw.framestocopy--

		framecount++
	}

	if newseqnr != nil {
		*newseqnr = int(netqw.current_outgoing_sequence_number + netqw.framestosend)
	}
	if numframes != nil {
		*numframes = framecount
	}

	netqw.mutex.Unlock()
}

func NetQW_SetDeltaPoint(netqw *NetQW, delta_sequence_number int) {
	netqw.mutex.Lock()

	netqw.last_received_entity_update_frame = delta_sequence_number

	netqw.mutex.Unlock()
}

// NetQW_SetTeleport has the next movement packet move the spectator to
// position, written as floats when the connection has float coordinates.
func NetQW_SetTeleport(netqw *NetQW, position qmath.Vec3, floats bool) {
	netqw.mutex.Lock()

	netqw.send_tmove = 1

	if floats {
		netqw.tmove_size = 12
		binary.LittleEndian.PutUint32(netqw.tmove[0:], math.Float32bits(position[0]))
		binary.LittleEndian.PutUint32(netqw.tmove[4:], math.Float32bits(position[1]))
		binary.LittleEndian.PutUint32(netqw.tmove[8:], math.Float32bits(position[2]))
	} else {
		netqw.tmove_size = 6
		temp := uint32(int32(position[0] * 8))
		netqw.tmove[0] = byte(temp)
		netqw.tmove[1] = byte(temp >> 8)

		temp = uint32(int32(position[1] * 8))
		netqw.tmove[2] = byte(temp)
		netqw.tmove[3] = byte(temp >> 8)

		temp = uint32(int32(position[2] * 8))
		netqw.tmove[4] = byte(temp)
		netqw.tmove[5] = byte(temp >> 8)
	}

	netqw.mutex.Unlock()
}

func NetQW_LockMovement(netqw *NetQW) {
	netqw.movement_locked = 1
}

func NetQW_UnlockMovement(netqw *NetQW) {
	netqw.movement_locked = 0
}

func NetQW_SetLag(netqw *NetQW, microseconds uint) {
	if microseconds > 500000 {
		microseconds = 500000
	}

	netqw.lag = uint32(microseconds)
}

func NetQW_SetLagEzcheat(netqw *NetQW, enabled int) {
	netqw.lag_ezcheat = enabled
}

func NetQW_GetTimeSinceLastPacketFromServer(netqw *NetQW) uint64 {
	return sys.Micros() - netqw.lastserverpackettime
}

func NetQW_GetExtensions(netqw *NetQW, ftex *uint32) bool {
	if netqw.state.Load() < state_sendconnection {
		return false
	}

	*ftex = netqw.ftex

	return true
}

func NetQW_SetForwardSpeed(netqw *NetQW, value float32) {
	netqw.forwardspeed = value
}

func NetQW_SetSideSpeed(netqw *NetQW, value float32) {
	netqw.sidespeed = value
}

func NetQW_SetUpSpeed(netqw *NetQW, value float32) {
	netqw.upspeed = value
}

func NetQW_ButtonDown(netqw *NetQW, button, impulse int) uint {
	if button < 0 || button > 2 {
		return 0
	}

	netqw.mutex.Lock()
	if impulse != 0 {
		netqw.priorityimpulse = byte(impulse)
	}

	netqw.oncebuttons |= 1 << button

	ret := uint(netqw.current_outgoing_sequence_number)

	netqw.currentbuttons |= 1 << button

	netqw.mutex.Unlock()

	return ret
}

func NetQW_ButtonUp(netqw *NetQW, button int) {
	if button < 0 || button > 2 {
		return
	}

	netqw.currentbuttons &^= 1 << button
}

func NetQW_SetImpulse(netqw *NetQW, impulse int) {
	netqw.mutex.Lock()

	netqw.normalimpulse = byte(impulse)

	netqw.mutex.Unlock()
}
