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
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

const MAX_LOOPBACK = 4 // must be a power of two

type loopmsg struct {
	data    [MAX_MSGLEN * 2]byte
	datalen int
}

type loopback struct {
	msgs      [MAX_LOOPBACK]loopmsg
	get, send uint32
}

type NetData struct {
	sysnetdata *sys.SysNetData
	loopbacks  [2]loopback
	sockets    [2]*sys.SysSocket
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

func NET_StringToIPv6(s string, a *sys.Netaddr) int {
	return 0
}

func NET_StringToIPv4(s string, a *sys.Netaddr) int {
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

		a.Ipv4.Address[i] = byte(value)
	}

	a.Type_ = sys.NA_IPV4

	return pos
}

func NET_StringToNetAddrNoPort(sysnetdata *sys.SysNetData, s string, a *sys.Netaddr) int {
	if sysnetdata == nil {
		sysnetdata = netdata.sysnetdata
	}

	if s == "local" {
		a.Type_ = sys.NA_LOOPBACK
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

	if !sys.Sys_Net_ResolveName(sysnetdata, s[:endofhostname], a) {
		endofhostname = 0
	}

	return endofhostname
}

func NET_StringToAdr(sysnetdata *sys.SysNetData, s string, a *sys.Netaddr) bool {
	if sysnetdata == nil {
		sysnetdata = netdata.sysnetdata
	}

	*a = sys.Netaddr{}

	n := NET_StringToNetAddrNoPort(sysnetdata, s, a)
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

	if a.Type_ == sys.NA_IPV4 {
		a.Ipv4.Port = uint16(port)
	} else if a.Type_ == sys.NA_IPV6 {
		a.Ipv6.Port = uint16(port)
	} else if port != 27500 {
		return false
	}

	return true
}

// The second result is false where C returns NULL.
func NET_GetHostnameForAddress(addr *sys.Netaddr) (string, bool) {
	return sys.Sys_Net_ResolveAddress(netdata.sysnetdata, addr)
}

/*
=============================================================================
LOOPBACK BUFFERS FOR LOCAL PLAYER
=============================================================================
*/

func NET_GetLoopPacket(sock netsrc, message *sizebuf_t, from *sys.Netaddr) bool {
	loop := &netdata.loopbacks[sock]

	if loop.send-loop.get > MAX_LOOPBACK {
		loop.get = loop.send - MAX_LOOPBACK
	}

	if int32(loop.send-loop.get) <= 0 {
		return false
	}

	i := loop.get & (MAX_LOOPBACK - 1)
	loop.get++

	copy(message.data, loop.msgs[i].data[:loop.msgs[i].datalen])
	message.cursize = loop.msgs[i].datalen
	*from = sys.Netaddr{Type_: sys.NA_LOOPBACK}
	return true
}

func NET_SendLoopPacket(sock netsrc, data []byte) {
	loop := &netdata.loopbacks[sock^1]

	i := loop.send & (MAX_LOOPBACK - 1)
	loop.send++

	if len(data) > len(loop.msgs[i].data) {
		sys.Sys_Error("NET_SendLoopPacket: length > MAX_UDP_PACKET")
	}

	copy(loop.msgs[i].data[:], data)
	loop.msgs[i].datalen = len(data)
}

//=============================================================================

func NET_ClearLoopback() {
	if netdata == nil {
		sys.Sys_Error("NET_ClearLoopback() called before net init\n")
	}

	netdata.loopbacks[0].send = 0
	netdata.loopbacks[0].get = 0
	netdata.loopbacks[1].send = 0
	netdata.loopbacks[1].get = 0
}

func NET_GetPacket(sock netsrc, message *sizebuf_t, from *sys.Netaddr) bool {
	if NET_GetLoopPacket(sock, message, from) {
		return true
	}

	net_socket := netdata.sockets[sock]
	if net_socket == nil {
		return false
	}

	ret := sys.Sys_Net_Receive(netdata.sysnetdata, net_socket, message.data[:message.maxsize], from)
	if ret <= 0 {
		if ret < 0 {
			console.Com_Printf("NET_GetPacket: Network error.\n")
		}
		return false
	}

	message.cursize = ret

	return true
}

//=============================================================================

func NET_SendPacket(sock netsrc, data []byte, to *sys.Netaddr) {
	if to.Type_ == sys.NA_LOOPBACK {
		NET_SendLoopPacket(sock, data)
		return
	}

	net_socket := netdata.sockets[sock]
	if net_socket == nil {
		return
	}

	ret := sys.Sys_Net_Send(netdata.sysnetdata, net_socket, data, to)
	if ret < 0 {
		console.Com_Printf("NET_SendPacket: Network error.\n")
	}
}

//=============================================================================

func NET_OpenSocket(socknum netsrc, type_ sys.Netaddrtype) bool {
	if netdata.sockets[socknum] != nil {
		sys.Sys_Net_DeleteSocket(netdata.sysnetdata, netdata.sockets[socknum])
	}

	netdata.sockets[socknum] = sys.Sys_Net_CreateSocket(netdata.sysnetdata, type_)

	return netdata.sockets[socknum] != nil
}

func NET_ServerConfig(enable bool) {
	if netdata == nil {
		return
	}

	if enable {
		if netdata.sockets[NS_SERVER] == nil {
			port := 0
			i := sys.COM_CheckParm("-port")
			if i != 0 && i < sys.Com_argc {
				port = qtext.Atoi(sys.Com_argv[i+1])
			}
			if port == 0 {
				port = PORT_SERVER
			}

			netdata.sockets[NS_SERVER] = sys.Sys_Net_CreateSocket(netdata.sysnetdata, sys.NA_IPV4)
			if netdata.sockets[NS_SERVER] == nil {
				console.Com_Printf("WARNING: Couldn't allocate server socket.\n")
			} else {
				if !sys.Sys_Net_Bind(netdata.sysnetdata, netdata.sockets[NS_SERVER], uint16(port)) {
					console.Com_Printf("WARNING: Unable to bind server socket to port.\n")
				} else {
					return
				}

				sys.Sys_Net_DeleteSocket(netdata.sysnetdata, netdata.sockets[NS_SERVER])
				netdata.sockets[NS_SERVER] = nil
			}
		}
	} else {
		if netdata.sockets[NS_SERVER] != nil {
			sys.Sys_Net_DeleteSocket(netdata.sysnetdata, netdata.sockets[NS_SERVER])
			netdata.sockets[NS_SERVER] = nil
		}
	}
}

// Sleeps msec or until the server socket is ready; disabled in C as well.
func NET_Sleep(msec int) {
}

func NET_Init() {
	netdata = &NetData{}
	netdata.sysnetdata = sys.Sys_Net_Init()
	if netdata.sysnetdata == nil {
		console.Com_Printf("Failed to initialise networking\n")
	}
}

func NET_Shutdown() {
	if netdata == nil {
		return
	}

	if netdata.sockets[NS_CLIENT] != nil {
		sys.Sys_Net_DeleteSocket(netdata.sysnetdata, netdata.sockets[NS_CLIENT])
	}

	NET_ServerConfig(false)

	sys.Sys_Net_Shutdown(netdata.sysnetdata)

	netdata = nil
}
