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
	"strings"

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

type sockets struct {
	loop [2]loopback
	udp  [2]*sys.Socket
}

var socks *sockets

//=============================================================================

// Returns the number of digits consumed, 0 when the value exceeds limit.
func parseDecimal(s string, limit uint32) (int, uint32) {
	n := 0
	var value uint32
	for qtext.At(s, n) >= '0' && qtext.At(s, n) <= '9' && value <= limit {
		value *= 10
		value += uint32(s[n] - '0')
		n++
	}

	if value > limit {
		return 0, value
	}

	return n, value
}

func parseIPv4(s string, a *sys.Addr) int {
	pos := 0
	for i := 0; i < 4; i++ {
		r, value := parseDecimal(s[pos:], 255)
		if r == 0 {
			return 0
		}

		pos += r

		if i == 3 {
			if qtext.At(s, pos) != 0 && qtext.At(s, pos) != ':' {
				return 0
			}
		} else {
			if qtext.At(s, pos) != '.' {
				return 0
			}
			pos++
		}

		a.V4.IP[i] = byte(value)
	}

	a.Type = sys.IPv4

	return pos
}

func resolveHost(s string, a *sys.Addr) int {
	if s == "local" {
		a.Type = sys.Loopback
		return 5
	}

	if n := parseIPv4(s, a); n != 0 {
		return n
	}

	end := strings.IndexByte(s, ':')
	if end < 0 {
		end = len(s)
	}

	if !sys.ResolveName(s[:end], a) {
		end = 0
	}

	return end
}

func ResolveAddr(s string, a *sys.Addr) bool {
	*a = sys.Addr{}

	n := resolveHost(s, a)
	if n == 0 {
		return false
	}

	s = s[n:]

	var port uint32
	if qtext.At(s, 0) == ':' {
		s = s[1:]
		var n int
		n, port = parseDecimal(s, 65535)
		if n == 0 {
			return false
		}
		s = s[n:]
	} else {
		port = 27500
	}

	if s != "" {
		return false
	}

	if a.Type == sys.IPv4 {
		a.V4.Port = uint16(port)
	} else if a.Type == sys.IPv6 {
		a.V6.Port = uint16(port)
	} else if port != 27500 {
		return false
	}

	return true
}

/*
=============================================================================
LOOPBACK BUFFERS FOR LOCAL PLAYER
=============================================================================
*/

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
		sys.Fatalf("NET_SendLoopPacket: length > MAX_UDP_PACKET")
	}

	copy(loop.msgs[i].data[:], data)
	loop.msgs[i].size = len(data)
}

//=============================================================================

func ClearLoopback() {
	if socks == nil {
		sys.Fatalf("NET_ClearLoopback() called before net init\n")
	}

	socks.loop[0].send = 0
	socks.loop[0].get = 0
	socks.loop[1].send = 0
	socks.loop[1].get = 0
}

func Receive(side Side, message *protocol.Buffer, from *sys.Addr) bool {
	if receiveLoop(side, message, from) {
		return true
	}

	sock := socks.udp[side]
	if sock == nil {
		return false
	}

	ret := sock.Receive(message.Data[:message.MaxSize], from)
	if ret <= 0 {
		if ret < 0 {
			console.Printf("NET_GetPacket: Network error.\n")
		}
		return false
	}

	message.Size = ret

	return true
}

//=============================================================================

func Send(side Side, data []byte, to *sys.Addr) {
	if to.Type == sys.Loopback {
		sendLoop(side, data)
		return
	}

	sock := socks.udp[side]
	if sock == nil {
		return
	}

	ret := sock.Send(data, to)
	if ret < 0 {
		console.Printf("NET_SendPacket: Network error.\n")
	}
}

//=============================================================================

func OpenSocket(side Side, typ sys.AddrType) bool {
	if socks.udp[side] != nil {
		socks.udp[side].Close()
	}

	socks.udp[side] = sys.NewSocket(typ)

	return socks.udp[side] != nil
}

func serverConfig(enable bool) {
	if socks == nil {
		return
	}

	if enable {
		if socks.udp[ServerSide] == nil {
			port := 0
			i := sys.Param("-port")
			if i != 0 && i < len(sys.Args()) {
				port = qtext.Atoi(sys.Args()[i+1])
			}
			if port == 0 {
				port = protocol.PortServer
			}

			socks.udp[ServerSide] = sys.NewSocket(sys.IPv4)
			if socks.udp[ServerSide] == nil {
				console.Printf("WARNING: Couldn't allocate server socket.\n")
			} else {
				if !socks.udp[ServerSide].Bind(uint16(port)) {
					console.Printf("WARNING: Unable to bind server socket to port.\n")
				} else {
					return
				}

				socks.udp[ServerSide].Close()
				socks.udp[ServerSide] = nil
			}
		}
	} else {
		if socks.udp[ServerSide] != nil {
			socks.udp[ServerSide].Close()
			socks.udp[ServerSide] = nil
		}
	}
}

func Init() {
	socks = &sockets{}
}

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
