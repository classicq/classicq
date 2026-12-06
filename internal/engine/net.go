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
	"strings"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

const MAX_LOOPBACK = 4 // must be a power of two

type loopmsg struct {
	data    [protocol.MAX_MSGLEN * 2]byte
	datalen int
}

type loopback struct {
	msgs      [MAX_LOOPBACK]loopmsg
	get, send uint32
}

type NetData struct {
	loopbacks [2]loopback
	sockets   [2]*sys.Socket
}

var netdata *NetData

//=============================================================================

// Returns the number of digits consumed, 0 when the value exceeds maxvalue.
func NET_StringDecToUInt(s string, maxvalue uint32) (int, uint32) {
	n := 0
	var value uint32
	for qtext.At(s, n) >= '0' && qtext.At(s, n) <= '9' && value <= maxvalue {
		value *= 10
		value += uint32(s[n] - '0')
		n++
	}

	if value > maxvalue {
		return 0, value
	}

	return n, value
}

func NET_StringToIPv6(s string, a *sys.Addr) int {
	return 0
}

func NET_StringToIPv4(s string, a *sys.Addr) int {
	pos := 0
	for i := 0; i < 4; i++ {
		r, value := NET_StringDecToUInt(s[pos:], 255)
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

func NET_StringToNetAddrNoPort(s string, a *sys.Addr) int {
	if s == "local" {
		a.Type = sys.Loopback
		return 5
	}

	if n := NET_StringToIPv6(s, a); n != 0 {
		return n
	}

	if n := NET_StringToIPv4(s, a); n != 0 {
		return n
	}

	endofhostname := strings.IndexByte(s, ':')
	if endofhostname < 0 {
		endofhostname = len(s)
	}

	if !sys.ResolveName(s[:endofhostname], a) {
		endofhostname = 0
	}

	return endofhostname
}

func NET_StringToAdr(s string, a *sys.Addr) bool {
	*a = sys.Addr{}

	n := NET_StringToNetAddrNoPort(s, a)
	if n == 0 {
		return false
	}

	s = s[n:]

	var port uint32
	if qtext.At(s, 0) == ':' {
		s = s[1:]
		var n int
		n, port = NET_StringDecToUInt(s, 65535)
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

// The second result is false where C returns NULL.
func NET_GetHostnameForAddress(addr *sys.Addr) (string, bool) {
	return sys.ResolveAddr(addr)
}

/*
=============================================================================
LOOPBACK BUFFERS FOR LOCAL PLAYER
=============================================================================
*/

func NET_GetLoopPacket(sock netsrc, message *protocol.Sizebuf_t, from *sys.Addr) bool {
	loop := &netdata.loopbacks[sock]

	if loop.send-loop.get > MAX_LOOPBACK {
		loop.get = loop.send - MAX_LOOPBACK
	}

	if int32(loop.send-loop.get) <= 0 {
		return false
	}

	i := loop.get & (MAX_LOOPBACK - 1)
	loop.get++

	copy(message.Data, loop.msgs[i].data[:loop.msgs[i].datalen])
	message.Cursize = loop.msgs[i].datalen
	*from = sys.Addr{Type: sys.Loopback}
	return true
}

func NET_SendLoopPacket(sock netsrc, data []byte) {
	loop := &netdata.loopbacks[sock^1]

	i := loop.send & (MAX_LOOPBACK - 1)
	loop.send++

	if len(data) > len(loop.msgs[i].data) {
		sys.Fatalf("NET_SendLoopPacket: length > MAX_UDP_PACKET")
	}

	copy(loop.msgs[i].data[:], data)
	loop.msgs[i].datalen = len(data)
}

//=============================================================================

func NET_ClearLoopback() {
	if netdata == nil {
		sys.Fatalf("NET_ClearLoopback() called before net init\n")
	}

	netdata.loopbacks[0].send = 0
	netdata.loopbacks[0].get = 0
	netdata.loopbacks[1].send = 0
	netdata.loopbacks[1].get = 0
}

func NET_GetPacket(sock netsrc, message *protocol.Sizebuf_t, from *sys.Addr) bool {
	if NET_GetLoopPacket(sock, message, from) {
		return true
	}

	net_socket := netdata.sockets[sock]
	if net_socket == nil {
		return false
	}

	ret := net_socket.Receive(message.Data[:message.Maxsize], from)
	if ret <= 0 {
		if ret < 0 {
			console.Printf("NET_GetPacket: Network error.\n")
		}
		return false
	}

	message.Cursize = ret

	return true
}

//=============================================================================

func NET_SendPacket(sock netsrc, data []byte, to *sys.Addr) {
	if to.Type == sys.Loopback {
		NET_SendLoopPacket(sock, data)
		return
	}

	net_socket := netdata.sockets[sock]
	if net_socket == nil {
		return
	}

	ret := net_socket.Send(data, to)
	if ret < 0 {
		console.Printf("NET_SendPacket: Network error.\n")
	}
}

//=============================================================================

func NET_OpenSocket(socknum netsrc, type_ sys.AddrType) bool {
	if netdata.sockets[socknum] != nil {
		netdata.sockets[socknum].Close()
	}

	netdata.sockets[socknum] = sys.NewSocket(type_)

	return netdata.sockets[socknum] != nil
}

func NET_ServerConfig(enable bool) {
	if netdata == nil {
		return
	}

	if enable {
		if netdata.sockets[NS_SERVER] == nil {
			port := 0
			i := sys.Param("-port")
			if i != 0 && i < len(sys.Args()) {
				port = qtext.Atoi(sys.Args()[i+1])
			}
			if port == 0 {
				port = protocol.PORT_SERVER
			}

			netdata.sockets[NS_SERVER] = sys.NewSocket(sys.IPv4)
			if netdata.sockets[NS_SERVER] == nil {
				console.Printf("WARNING: Couldn't allocate server socket.\n")
			} else {
				if !netdata.sockets[NS_SERVER].Bind(uint16(port)) {
					console.Printf("WARNING: Unable to bind server socket to port.\n")
				} else {
					return
				}

				netdata.sockets[NS_SERVER].Close()
				netdata.sockets[NS_SERVER] = nil
			}
		}
	} else {
		if netdata.sockets[NS_SERVER] != nil {
			netdata.sockets[NS_SERVER].Close()
			netdata.sockets[NS_SERVER] = nil
		}
	}
}

// Sleeps msec or until the server socket is ready; disabled in C as well.
func NET_Sleep(msec int) {
}

func NET_Init() {
	netdata = &NetData{}
}

func NET_Shutdown() {
	if netdata == nil {
		return
	}

	if netdata.sockets[NS_CLIENT] != nil {
		netdata.sockets[NS_CLIENT].Close()
	}

	NET_ServerConfig(false)

	netdata = nil
}
