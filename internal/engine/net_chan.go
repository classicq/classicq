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

import (
	"encoding/binary"
	"fmt"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// net.h

type netsrc int

const (
	NS_CLIENT netsrc = iota
	NS_SERVER
)

// net_chan.h

const (
	OLD_AVG    = 0.99 // total = oldtotal*OLD_AVG + new*(1-OLD_AVG)
	MAX_LATENT = 32
)

type netchan_t struct {
	fatal_error bool

	sock netsrc

	dropped int // between last packet and previous

	last_received float32 // for timeouts

	// the statistics are cleared at each client begin, because
	// the server connecting process gives a bogus picture of the data
	frame_latency float32 // rolling average
	frame_rate    float32

	drop_count int // dropped packets, cleared each level
	good_count int // cleared each level

	remote_address sys.Addr
	qport          int

	// bandwidth estimator
	cleartime float64 // if curtime > nc->cleartime, free to go
	rate      float64 // seconds / byte

	// sequencing variables
	incoming_sequence              int
	incoming_acknowledged          int
	incoming_reliable_acknowledged int // single bit

	incoming_reliable_sequence int // single bit, maintained local

	outgoing_sequence      int
	reliable_sequence      int // single bit
	last_reliable_sequence int // sequence number of last send

	// reliable staging and holding areas
	message     protocol.Sizebuf_t // writing buffer to send to server
	message_buf [protocol.MAX_MSGLEN]byte

	reliable_length int
	reliable_buf    [protocol.MAX_MSGLEN]byte // unacked reliable message

	// time and size data to calculate bandwidth
	outgoing_size [MAX_LATENT]int
	outgoing_time [MAX_LATENT]float64

	// Anything below here is not cleared by Netchan_Setup
	huffcontext *HuffContext
}

// net_chan.c

const PACKET_HEADER = 8

/*
packet header
-------------
31	sequence
1	does this message contain a reliable payload
31	acknowledge sequence
1	acknowledge receipt of even/odd message
16  qport

The remote connection never knows if it missed a reliable message, the
local side detects that it has been dropped by seeing a sequence acknowledge
higher than the last reliable sequence, but without the correct even/odd
bit for the reliable set.

If the sender notices that a reliable message has been dropped, it will be
retransmitted. It will not be retransmitted again until a message after
the retransmit has been acknowledged and the reliable still failed to get there.

if the sequence number is -1, the packet should be handled without a netcon

The qport field is a workaround for bad address translating routers that
sometimes remap the client's source port on a packet during gameplay.
*/

var showpackets = cvar.Var{Name: "showpackets", Default: "0"}
var showdrop = cvar.Var{Name: "showdrop", Default: "0"}
var qport = cvar.Var{Name: "qport", Default: "0"}

func Huff_CompressPacketSizebuf(huffcontext *HuffContext, msg *protocol.Sizebuf_t, offset int) {
	var buf [protocol.MAX_MSGLEN + 1]byte

	if offset > msg.Cursize {
		return
	}

	newlen := int(Huff_CompressPacket(huffcontext, msg.Data[offset:msg.Cursize], buf[:]))
	if newlen+offset > msg.Maxsize {
		return
	}

	copy(msg.Data[offset:], buf[:newlen])
	msg.Cursize = newlen + offset
}

func Huff_DecompressPacketSizebuf(huffcontext *HuffContext, msg *protocol.Sizebuf_t, offset int) {
	var buf [protocol.MAX_MSGLEN + 1]byte

	if msg.Cursize > len(buf) || msg.Cursize < offset+1 {
		return
	}

	n := copy(buf[:], msg.Data[offset:msg.Cursize])
	msg.Cursize = int(Huff_DecompressPacket(huffcontext, buf[:n], msg.Data[offset:msg.Maxsize])) + offset
}

func Netchan_CvarInit() {
	var b [2]byte
	sys.RandomBytes(b[:])
	port := binary.LittleEndian.Uint16(b[:])

	cvar.SetGroup(cvar.GroupScreen)
	cvar.Register(&showpackets)
	cvar.Register(&showdrop)
	cvar.SetGroup(cvar.GroupNone)
	cvar.Register(&qport)
	cvar.ResetGroup()

	qport.SetFloat(float32(port))
}

// Sends an out-of-band datagram
func Netchan_OutOfBand(sock netsrc, adr sys.Addr, data []byte) {
	var send protocol.Sizebuf_t
	var send_buf [protocol.MAX_MSGLEN + PACKET_HEADER]byte

	// write the packet header
	protocol.SZ_Init(&send, send_buf[:], len(send_buf))

	protocol.MSG_WriteLong(&send, -1) // -1 sequence means out of band
	protocol.SZ_Write(&send, data)

	// send the datagram
	// zoid, no input in demo playback mode
	if !cls.demoplayback {
		NET_SendPacket(sock, send.Data[:send.Cursize], &adr)
	}
}

// Sends a text message in an out-of-band datagram
func Netchan_OutOfBandPrint(sock netsrc, adr sys.Addr, format string, a ...any) {
	str := qtext.Truncate(fmt.Sprintf(format, a...), 8192)
	Netchan_OutOfBand(sock, adr, []byte(str))
}

// called to open a channel to a remote system
func Netchan_Setup(sock netsrc, chann *netchan_t, adr sys.Addr, qport int) {
	huffcontext := chann.huffcontext
	*chann = netchan_t{}
	chann.huffcontext = huffcontext

	chann.sock = sock
	chann.remote_address = adr
	chann.qport = qport
	chann.last_received = float32(sys.CurTime)

	protocol.SZ_Init(&chann.message, chann.message_buf[:], len(chann.message_buf))
	chann.message.Allowoverflow = true

	chann.rate = 1.0 / 2500
}

const MAX_BACKUP = 200

// Returns true if the bandwidth choke isn't active
func Netchan_CanPacket(chann *netchan_t) bool {
	if chann.remote_address.Type == sys.Loopback {
		return true // unlimited bandwidth for local client
	}

	if chann.cleartime < sys.CurTime+MAX_BACKUP*chann.rate {
		return true
	}
	return false
}

// Returns true if the bandwidth choke isn't
func Netchan_CanReliable(chann *netchan_t) bool {
	if chann.reliable_length != 0 {
		return false // waiting for ack
	}
	return Netchan_CanPacket(chann)
}

var netchan_last_error_time float64

// tries to send an unreliable message to a connection, and handles the
// transmition / retransmition of the reliable messages.
// A 0 length will still generate a packet and deal with the reliable messages.
func Netchan_Transmit(chann *netchan_t, data []byte) {
	var send protocol.Sizebuf_t
	var send_buf [protocol.MAX_MSGLEN + PACKET_HEADER]byte

	if chann.message.Overflowed { // check for message overflow
		current_time := sys.Seconds()

		chann.fatal_error = true // FIXME: THIS DOES NOTHING

		if netchan_last_error_time-current_time > 5 || cvar.Developer.Float() != 0 {
			console.Printf("%s:Outgoing message overflow\n", chann.remote_address.String())
			netchan_last_error_time = current_time
		}
		return
	}

	// if the remote side dropped the last reliable message, resend it
	send_reliable := false

	if chann.incoming_acknowledged > chann.last_reliable_sequence && chann.incoming_reliable_acknowledged != chann.reliable_sequence {
		send_reliable = true
	}

	// if the reliable transmit buffer is empty, copy the current message out
	if chann.reliable_length == 0 && chann.message.Cursize != 0 {
		copy(chann.reliable_buf[:], chann.message_buf[:chann.message.Cursize])
		chann.reliable_length = chann.message.Cursize
		chann.message.Cursize = 0
		chann.reliable_sequence ^= 1
		send_reliable = true
	}

	// write the packet header
	protocol.SZ_Init(&send, send_buf[:], len(send_buf))

	w1 := uint32(chann.outgoing_sequence) | uint32(qmath.Btoi(send_reliable))<<31
	w2 := uint32(chann.incoming_sequence) | uint32(chann.incoming_reliable_sequence)<<31

	chann.outgoing_sequence++

	protocol.MSG_WriteLong(&send, int(int32(w1)))
	protocol.MSG_WriteLong(&send, int(int32(w2)))

	// send the qport if we are a client
	if chann.sock == NS_CLIENT {
		protocol.MSG_WriteShort(&send, chann.qport)
	}

	// copy the reliable message to the packet first
	if send_reliable {
		protocol.SZ_Write(&send, chann.reliable_buf[:chann.reliable_length])
		chann.last_reliable_sequence = chann.outgoing_sequence
	}

	// add the unreliable part if space is available
	if send.Maxsize-send.Cursize >= len(data) {
		protocol.SZ_Write(&send, data)
	}

	// send the datagram
	i := chann.outgoing_sequence & (MAX_LATENT - 1)
	chann.outgoing_size[i] = send.Cursize
	chann.outgoing_time[i] = sys.CurTime

	// zoid, no input in demo playback mode
	if !cls.demoplayback {
		if cls.netchan.huffcontext != nil {
			offset := 8
			if chann.sock == NS_CLIENT {
				offset = 10
			}
			Huff_CompressPacketSizebuf(chann.huffcontext, &send, offset)
		}
		NET_SendPacket(chann.sock, send.Data[:send.Cursize], &chann.remote_address)
	}

	if chann.cleartime < sys.CurTime {
		chann.cleartime = sys.CurTime + float64(send.Cursize)*chann.rate
	} else {
		chann.cleartime += float64(send.Cursize) * chann.rate
	}

	if showpackets.Float() != 0 {
		console.Printf("--> s=%d(%d) a=%d(%d) %d\n",
			chann.outgoing_sequence,
			qmath.Btoi(send_reliable),
			chann.incoming_sequence,
			chann.incoming_reliable_sequence,
			send.Cursize)
	}
}

// called when the current net_message is from remote_address
// modifies net_message so that it points to the packet payload
func Netchan_Process(chann *netchan_t, message *protocol.Sizebuf_t) bool {
	// get sequence numbers
	protocol.MSG_BeginReading(message)
	sequence := uint32(protocol.MSG_ReadLong(message))
	sequence_ack := uint32(protocol.MSG_ReadLong(message))

	// read the qport if we are a server
	if chann.sock == NS_SERVER {
		protocol.MSG_ReadShort(message)
	}

	reliable_message := sequence >> 31
	reliable_ack := sequence_ack >> 31

	sequence &^= 1 << 31
	sequence_ack &^= 1 << 31

	if showpackets.Float() != 0 {
		console.Printf("<-- s=%d(%d) a=%d(%d) %d\n",
			sequence,
			reliable_message,
			sequence_ack,
			reliable_ack,
			message.Cursize)
	}

	// discard stale or duplicated packets
	if sequence <= uint32(chann.incoming_sequence) {
		if showdrop.Float() != 0 {
			console.Printf("%s:Out of order packet %d at %d\n",
				chann.remote_address.String(),
				sequence,
				chann.incoming_sequence)
		}
		return false
	}

	// dropped packets don't keep the message from being used
	chann.dropped = int(int32(sequence - uint32(chann.incoming_sequence+1)))
	if chann.dropped > 0 {
		chann.drop_count += 1

		if showdrop.Float() != 0 {
			console.Printf("%s:Dropped %d packets at %d\n",
				chann.remote_address.String(),
				chann.dropped,
				sequence)
		}
	}

	// if the current outgoing reliable message has been acknowledged
	// clear the buffer to make way for the next
	if reliable_ack == uint32(chann.reliable_sequence) {
		chann.reliable_length = 0 // it has been received
	}

	// if this message contains a reliable message, bump incoming_reliable_sequence
	chann.incoming_sequence = int(sequence)
	chann.incoming_acknowledged = int(sequence_ack)
	chann.incoming_reliable_acknowledged = int(reliable_ack)
	if reliable_message != 0 {
		chann.incoming_reliable_sequence ^= 1
	}

	// the message can now be read from the current message pointer
	// update statistics counters
	chann.frame_latency = float32(float64(chann.frame_latency)*OLD_AVG +
		float64(uint32(chann.outgoing_sequence)-sequence_ack)*(1.0-OLD_AVG))
	chann.frame_rate = float32(float64(chann.frame_rate)*OLD_AVG +
		(sys.CurTime-float64(chann.last_received))*(1.0-OLD_AVG))
	chann.good_count += 1

	chann.last_received = float32(sys.CurTime)

	if chann.huffcontext != nil {
		offset := 8
		if chann.sock == NS_SERVER {
			offset = 10
		}
		Huff_DecompressPacketSizebuf(chann.huffcontext, message, offset)
	}

	return true
}
