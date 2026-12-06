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

package netchan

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

type Side int

const (
	ClientSide Side = iota
	ServerSide
)

// net_chan.h

const (
	oldAvg    = 0.99 // total = oldtotal*OLD_AVG + new*(1-OLD_AVG)
	maxLatent = 32
)

type Chan struct {
	side Side

	dropped int // between last packet and previous

	LastReceived float32 // for timeouts

	// the statistics are cleared at each client begin, because
	// the server connecting process gives a bogus picture of the data
	FrameLatency float32 // rolling average
	frameRate    float32

	dropCount int // dropped packets, cleared each level
	goodCount int // cleared each level

	addr  sys.Addr
	qport int

	// bandwidth estimator
	clearTime float64 // if curtime > nc->cleartime, free to go
	rate      float64 // seconds / byte

	// sequencing variables
	IncomingSequence             int
	IncomingAcknowledged         int
	incomingReliableAcknowledged int // single bit

	incomingReliableSequence int // single bit, maintained local

	OutgoingSequence     int
	reliableSequence     int // single bit
	lastReliableSequence int // sequence number of last send

	// reliable staging and holding areas
	Message    protocol.Buffer // writing buffer to send to server
	messageBuf [protocol.MaxMsgLen]byte

	reliableLength int
	reliableBuf    [protocol.MaxMsgLen]byte // unacked reliable message

	// time and size data to calculate bandwidth
	outgoingSize [maxLatent]int
	outgoingTime [maxLatent]float64

	// Anything below here is not cleared by Netchan_Setup
	huffman *Huffman
}

// net_chan.c

const headerSize = 8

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

var showPackets = cvar.Var{Name: "showpackets", Default: "0"}
var showDrop = cvar.Var{Name: "showdrop", Default: "0"}
var clientQport = cvar.Var{Name: "qport", Default: "0"}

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

func (h *Huffman) decompressBuffer(msg *protocol.Buffer, offset int) {
	var buf [protocol.MaxMsgLen + 1]byte

	if msg.Size > len(buf) || msg.Size < offset+1 {
		return
	}

	n := copy(buf[:], msg.Data[offset:msg.Size])
	msg.Size = int(h.Decompress(buf[:n], msg.Data[offset:msg.MaxSize])) + offset
}

func RegisterVars() {
	var b [2]byte
	sys.RandomBytes(b[:])
	port := binary.LittleEndian.Uint16(b[:])

	cvar.SetGroup(cvar.GroupScreen)
	cvar.Register(&showPackets)
	cvar.Register(&showDrop)
	cvar.SetGroup(cvar.GroupNone)
	cvar.Register(&clientQport)
	cvar.ResetGroup()

	clientQport.SetFloat(float32(port))
}

// Sends an out-of-band datagram
func OutOfBand(side Side, addr sys.Addr, data []byte) {
	var send protocol.Buffer
	var sendBuf [protocol.MaxMsgLen + headerSize]byte

	// write the packet header
	send.Init(sendBuf[:])

	send.WriteInt32(-1) // -1 sequence means out of band
	send.Write(data)

	// send the datagram
	Send(side, send.Data[:send.Size], &addr)
}

// Sends a text message in an out-of-band datagram
func OutOfBandPrintf(side Side, addr sys.Addr, format string, a ...any) {
	str := qtext.Truncate(fmt.Sprintf(format, a...), 8192)
	OutOfBand(side, addr, []byte(str))
}

// called to open a channel to a remote system
func (c *Chan) Setup(side Side, addr sys.Addr, qport int) {
	huffman := c.huffman
	*c = Chan{}
	c.huffman = huffman

	c.side = side
	c.addr = addr
	c.qport = qport
	c.LastReceived = float32(sys.CurTime)

	c.Message.Init(c.messageBuf[:])
	c.Message.AllowOverflow = true

	c.rate = 1.0 / 2500
}

const maxBackup = 200

// Returns true if the bandwidth choke isn't active
func (c *Chan) CanPacket() bool {
	if c.addr.Type == sys.Loopback {
		return true // unlimited bandwidth for local client
	}

	if c.clearTime < sys.CurTime+maxBackup*c.rate {
		return true
	}
	return false
}

// Returns true if the bandwidth choke isn't
func (c *Chan) CanReliable() bool {
	if c.reliableLength != 0 {
		return false // waiting for ack
	}
	return c.CanPacket()
}

var lastOverflowTime float64

// tries to send an unreliable message to a connection, and handles the
// transmition / retransmition of the reliable messages.
// A 0 length will still generate a packet and deal with the reliable messages.
func (c *Chan) Transmit(data []byte) {
	var send protocol.Buffer
	var sendBuf [protocol.MaxMsgLen + headerSize]byte

	if c.Message.Overflowed { // check for message overflow
		now := sys.Seconds()

		if lastOverflowTime-now > 5 || cvar.Developer.Float() != 0 {
			console.Printf("%s:Outgoing message overflow\n", c.addr.String())
			lastOverflowTime = now
		}
		return
	}

	// if the remote side dropped the last reliable message, resend it
	sendReliable := false

	if c.IncomingAcknowledged > c.lastReliableSequence && c.incomingReliableAcknowledged != c.reliableSequence {
		sendReliable = true
	}

	// if the reliable transmit buffer is empty, copy the current message out
	if c.reliableLength == 0 && c.Message.Size != 0 {
		copy(c.reliableBuf[:], c.messageBuf[:c.Message.Size])
		c.reliableLength = c.Message.Size
		c.Message.Size = 0
		c.reliableSequence ^= 1
		sendReliable = true
	}

	// write the packet header
	send.Init(sendBuf[:])

	w1 := uint32(c.OutgoingSequence) | uint32(qmath.Btoi(sendReliable))<<31
	w2 := uint32(c.IncomingSequence) | uint32(c.incomingReliableSequence)<<31

	c.OutgoingSequence++

	send.WriteInt32(int(int32(w1)))
	send.WriteInt32(int(int32(w2)))

	// send the qport if we are a client
	if c.side == ClientSide {
		send.WriteInt16(c.qport)
	}

	// copy the reliable message to the packet first
	if sendReliable {
		send.Write(c.reliableBuf[:c.reliableLength])
		c.lastReliableSequence = c.OutgoingSequence
	}

	// add the unreliable part if space is available
	if send.MaxSize-send.Size >= len(data) {
		send.Write(data)
	}

	// send the datagram
	i := c.OutgoingSequence & (maxLatent - 1)
	c.outgoingSize[i] = send.Size
	c.outgoingTime[i] = sys.CurTime

	if c.huffman != nil {
		offset := 8
		if c.side == ClientSide {
			offset = 10
		}
		c.huffman.compressBuffer(&send, offset)
	}
	Send(c.side, send.Data[:send.Size], &c.addr)

	if c.clearTime < sys.CurTime {
		c.clearTime = sys.CurTime + float64(send.Size)*c.rate
	} else {
		c.clearTime += float64(send.Size) * c.rate
	}

	if showPackets.Float() != 0 {
		console.Printf("--> s=%d(%d) a=%d(%d) %d\n",
			c.OutgoingSequence,
			qmath.Btoi(sendReliable),
			c.IncomingSequence,
			c.incomingReliableSequence,
			send.Size)
	}
}

// called when the current net_message is from remote_address
// modifies net_message so that it points to the packet payload
func (c *Chan) Process(message *protocol.Buffer) bool {
	// get sequence numbers
	message.BeginReading()
	sequence := uint32(message.ReadInt32())
	sequenceAck := uint32(message.ReadInt32())

	// read the qport if we are a server
	if c.side == ServerSide {
		message.ReadInt16()
	}

	reliableMessage := sequence >> 31
	reliableAck := sequenceAck >> 31

	sequence &^= 1 << 31
	sequenceAck &^= 1 << 31

	if showPackets.Float() != 0 {
		console.Printf("<-- s=%d(%d) a=%d(%d) %d\n",
			sequence,
			reliableMessage,
			sequenceAck,
			reliableAck,
			message.Size)
	}

	// discard stale or duplicated packets
	if sequence <= uint32(c.IncomingSequence) {
		if showDrop.Float() != 0 {
			console.Printf("%s:Out of order packet %d at %d\n",
				c.addr.String(),
				sequence,
				c.IncomingSequence)
		}
		return false
	}

	// dropped packets don't keep the message from being used
	c.dropped = int(int32(sequence - uint32(c.IncomingSequence+1)))
	if c.dropped > 0 {
		c.dropCount += 1

		if showDrop.Float() != 0 {
			console.Printf("%s:Dropped %d packets at %d\n",
				c.addr.String(),
				c.dropped,
				sequence)
		}
	}

	// if the current outgoing reliable message has been acknowledged
	// clear the buffer to make way for the next
	if reliableAck == uint32(c.reliableSequence) {
		c.reliableLength = 0 // it has been received
	}

	// if this message contains a reliable message, bump incoming_reliable_sequence
	c.IncomingSequence = int(sequence)
	c.IncomingAcknowledged = int(sequenceAck)
	c.incomingReliableAcknowledged = int(reliableAck)
	if reliableMessage != 0 {
		c.incomingReliableSequence ^= 1
	}

	// the message can now be read from the current message pointer
	// update statistics counters
	c.FrameLatency = float32(float64(c.FrameLatency)*oldAvg +
		float64(uint32(c.OutgoingSequence)-sequenceAck)*(1.0-oldAvg))
	c.frameRate = float32(float64(c.frameRate)*oldAvg +
		(sys.CurTime-float64(c.LastReceived))*(1.0-oldAvg))
	c.goodCount += 1

	c.LastReceived = float32(sys.CurTime)

	if c.huffman != nil {
		offset := 8
		if c.side == ServerSide {
			offset = 10
		}
		c.huffman.decompressBuffer(message, offset)
	}

	return true
}
