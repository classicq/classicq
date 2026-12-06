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
	"fmt"
	"strings"
)

// sys_net.h

type netaddrtype int

const (
	NA_LOOPBACK netaddrtype = iota // Only used internally
	NA_IPV4
	NA_IPV6
	NA_NUMTYPES // Not a real type
)

type netaddr_ipv4 struct {
	address [4]byte
	port    uint16
}

type netaddr_ipv6 struct {
	address [16]byte
	port    uint16
}

// The C union holds one of the two; here both are present and type_ says
// which one counts.
type netaddr struct {
	type_ netaddrtype
	ipv4  netaddr_ipv4
	ipv6  netaddr_ipv6
}

const INADDR_LOOPBACK = 0x7f000001

func NET_CompareBaseAdr(a, b *netaddr) bool {
	if a.type_ != b.type_ {
		return false
	}

	if a.type_ == NA_LOOPBACK {
		return true
	} else if a.type_ == NA_IPV4 {
		if a.ipv4.address == b.ipv4.address {
			return true
		}
	} else if a.type_ == NA_IPV6 {
		if a.ipv6.address == b.ipv6.address {
			return true
		}
	}

	return false
}

func NET_CompareAdr(a, b *netaddr) bool {
	if a.type_ != b.type_ {
		return false
	}

	if a.type_ == NA_LOOPBACK {
		return true
	} else if a.type_ == NA_IPV4 {
		if a.ipv4 == b.ipv4 {
			return true
		}
	} else if a.type_ == NA_IPV6 {
		if a.ipv6 == b.ipv6 {
			return true
		}
	}

	return false
}

func NET_IsLocalAddress(a *netaddr) bool {
	if a.type_ != NA_IPV4 {
		return false
	}

	if a.ipv4.address[0] == (INADDR_LOOPBACK>>24)&0xff &&
		a.ipv4.address[1] == (INADDR_LOOPBACK>>16)&0xff &&
		a.ipv4.address[2] == (INADDR_LOOPBACK>>8)&0xff &&
		a.ipv4.address[3] == (INADDR_LOOPBACK>>0)&0xff {
		return true
	}

	return false
}

// The output never gets near the 64 byte buffer of C, so the size juggling
// is left out.
func NET_IPv6ToString(a *netaddr, addport bool) string {
	addr := &a.ipv6.address
	biggestzeroblockstart := -1
	biggestzeroblocksize := 0

	for i := 0; i < len(addr); i += 2 {
		if addr[i] == 0 && addr[i+1] == 0 {
			j := 2
			for ; j+i < len(addr); j += 2 {
				if addr[i+j] != 0 || addr[i+j+1] != 0 {
					break
				}
			}

			if j > biggestzeroblocksize {
				biggestzeroblocksize = j
				biggestzeroblockstart = i
			}
		}
	}

	var s strings.Builder
	s.WriteByte('[')

	for i := 0; i < len(addr); i += 2 {
		if i == biggestzeroblockstart {
			s.WriteByte(':')
			i += biggestzeroblocksize - 2
		} else {
			if i != 0 {
				s.WriteByte(':')
			}
			fmt.Fprintf(&s, "%x", int(addr[i])<<8|int(addr[i+1]))
		}
	}

	s.WriteByte(']')

	if addport {
		fmt.Fprintf(&s, ":%d", a.ipv6.port)
	}

	return s.String()
}

func NET_AdrToString(a *netaddr) string {
	if a.type_ == NA_LOOPBACK {
		return "loopback"
	} else if a.type_ == NA_IPV4 {
		return fmt.Sprintf("%d.%d.%d.%d:%d", a.ipv4.address[0], a.ipv4.address[1], a.ipv4.address[2], a.ipv4.address[3], a.ipv4.port)
	} else if a.type_ == NA_IPV6 {
		return NET_IPv6ToString(a, true)
	}
	return ""
}

func NET_BaseAdrToString(a *netaddr) string {
	if a.type_ == NA_LOOPBACK {
		return "loopback"
	} else if a.type_ == NA_IPV4 {
		return fmt.Sprintf("%d.%d.%d.%d", a.ipv4.address[0], a.ipv4.address[1], a.ipv4.address[2], a.ipv4.address[3])
	} else if a.type_ == NA_IPV6 {
		return NET_IPv6ToString(a, false)
	}
	return ""
}
