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
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

const maxLoopback = 4 // must be a power of two

type loopMsg struct {
	data [protocol.MaxMsgLen * 2]byte
	size int
}

type loopback struct {
	msgs      [maxLoopback]loopMsg
	get, send uint32
}

// sockets is the network state between Init and Shutdown, indexed by Side.
type sockets struct {
	loop [2]loopback
	udp  [2]*sys.Socket
}

var socks *sockets

func receiveLoop(side Side, message *protocol.Buffer, from *sys.Addr) bool {
	loop := &socks.loop[side]

	if loop.send-loop.get > maxLoopback {
		loop.get = loop.send - maxLoopback
	}

	if int32(loop.send-loop.get) <= 0 {
		return false
	}

	i := loop.get & (maxLoopback - 1)
	loop.get++

	copy(message.Data, loop.msgs[i].data[:loop.msgs[i].size])
	message.Size = loop.msgs[i].size
	*from = sys.Addr{Type: sys.Loopback}
	return true
}

func sendLoop(side Side, data []byte) {
	loop := &socks.loop[side^1]

	i := loop.send & (maxLoopback - 1)
	loop.send++

	if len(data) > len(loop.msgs[i].data) {
		sys.Fatalf("netchan: loopback packet too long")
	}

	copy(loop.msgs[i].data[:], data)
	loop.msgs[i].size = len(data)
}

// ClearLoopback drops the packets queued between the local client and
// server.
func ClearLoopback() {
	if socks == nil {
		sys.Fatalf("netchan: ClearLoopback before Init")
	}

	socks.loop[0].send = 0
	socks.loop[0].get = 0
	socks.loop[1].send = 0
	socks.loop[1].get = 0
}

// Receive takes the next packet for side, from the loopback queue first
// and then from the socket. It reports false when there is none.
func Receive(side Side, message *protocol.Buffer, from *sys.Addr) bool {
	if receiveLoop(side, message, from) {
		return true
	}

	sock := socks.udp[side]
	if sock == nil {
		return false
	}

	n, err := sock.Receive(message.Data[:message.MaxSize], from)
	if err != nil {
		console.Printf("Network error on receive: %v\n", err)
		return false
	}
	if n == 0 {
		return false
	}

	message.Size = n

	return true
}

// Send sends data from the socket of side. A loopback address queues it
// for the other side instead.
func Send(side Side, data []byte, to *sys.Addr) {
	if to.Type == sys.Loopback {
		sendLoop(side, data)
		return
	}

	sock := socks.udp[side]
	if sock == nil {
		return
	}

	if err := sock.Send(data, to); err != nil {
		console.Printf("Network error on send: %v\n", err)
	}
}

// OpenSocket gives side a new socket of the address type, closing the old
// one.
func OpenSocket(side Side, family sys.AddrType) error {
	if socks.udp[side] != nil {
		socks.udp[side].Close()
		socks.udp[side] = nil
	}

	sock, err := sys.NewSocket(family)
	if err != nil {
		return err
	}
	socks.udp[side] = sock

	return nil
}

// serverConfig opens or closes the server socket.
func serverConfig(enable bool) {
	if socks == nil {
		return
	}

	if enable {
		if socks.udp[ServerSide] == nil {
			port := 0
			i := sys.Param("-port")
			if i != 0 && i+1 < len(sys.Args()) {
				port = qtext.Atoi(sys.Args()[i+1])
			}
			if port == 0 {
				port = protocol.PortServer
			}

			sock, err := sys.NewSocket(sys.IPv4)
			if err != nil {
				console.Printf("WARNING: Couldn't open the server socket: %v\n", err)
				return
			}
			if err := sock.Bind(uint16(port)); err != nil {
				console.Printf("WARNING: Couldn't bind the server socket: %v\n", err)
				sock.Close()
				return
			}
			socks.udp[ServerSide] = sock
		}
	} else {
		if socks.udp[ServerSide] != nil {
			socks.udp[ServerSide].Close()
			socks.udp[ServerSide] = nil
		}
	}
}

// Init sets up the loopback queues. Sockets are opened later, on demand.
func Init() {
	socks = &sockets{}
}

// Shutdown closes the sockets.
func Shutdown() {
	if socks == nil {
		return
	}

	if socks.udp[ClientSide] != nil {
		socks.udp[ClientSide].Close()
	}

	serverConfig(false)

	socks = nil
}
