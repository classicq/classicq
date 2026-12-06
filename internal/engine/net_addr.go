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

type Netaddrtype int

const (
	NA_LOOPBACK Netaddrtype = iota // Only used internally
	NA_IPV4
	NA_IPV6
	NA_NUMTYPES // Not a real type
)

type netaddr_ipv4 struct {
	Address [4]byte
	Port    uint16
}

type netaddr_ipv6 struct {
	Address [16]byte
	Port    uint16
}

// The C union holds one of the two; here both are present and type_ says
// which one counts.
type Netaddr struct {
	Type_ Netaddrtype
	Ipv4  netaddr_ipv4
	Ipv6  netaddr_ipv6
}

const INADDR_LOOPBACK = 0x7f000001

func NET_CompareBaseAdr(a, b *Netaddr) bool {
	if a.Type_ != b.Type_ {
		return false
	}

	if a.Type_ == NA_LOOPBACK {
		return true
	} else if a.Type_ == NA_IPV4 {
		if a.Ipv4.Address == b.Ipv4.Address {
			return true
		}
	} else if a.Type_ == NA_IPV6 {
		if a.Ipv6.Address == b.Ipv6.Address {
			return true
		}
	}

	return false
}

func NET_CompareAdr(a, b *Netaddr) bool {
	if a.Type_ != b.Type_ {
		return false
	}

	if a.Type_ == NA_LOOPBACK {
		return true
	} else if a.Type_ == NA_IPV4 {
		if a.Ipv4 == b.Ipv4 {
			return true
		}
	} else if a.Type_ == NA_IPV6 {
		if a.Ipv6 == b.Ipv6 {
			return true
		}
	}

	return false
}

func NET_IsLocalAddress(a *Netaddr) bool {
	if a.Type_ != NA_IPV4 {
		return false
	}

	if a.Ipv4.Address[0] == (INADDR_LOOPBACK>>24)&0xff &&
		a.Ipv4.Address[1] == (INADDR_LOOPBACK>>16)&0xff &&
		a.Ipv4.Address[2] == (INADDR_LOOPBACK>>8)&0xff &&
		a.Ipv4.Address[3] == (INADDR_LOOPBACK>>0)&0xff {
		return true
	}

	return false
}

// The output never gets near the 64 byte buffer of C, so the size juggling
// is left out.
func NET_IPv6ToString(a *Netaddr, addport bool) string {
	addr := &a.Ipv6.Address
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
		fmt.Fprintf(&s, ":%d", a.Ipv6.Port)
	}

	return s.String()
}

func NET_AdrToString(a *Netaddr) string {
	if a.Type_ == NA_LOOPBACK {
		return "loopback"
	} else if a.Type_ == NA_IPV4 {
		return fmt.Sprintf("%d.%d.%d.%d:%d", a.Ipv4.Address[0], a.Ipv4.Address[1], a.Ipv4.Address[2], a.Ipv4.Address[3], a.Ipv4.Port)
	} else if a.Type_ == NA_IPV6 {
		return NET_IPv6ToString(a, true)
	}
	return ""
}

func NET_BaseAdrToString(a *Netaddr) string {
	if a.Type_ == NA_LOOPBACK {
		return "loopback"
	} else if a.Type_ == NA_IPV4 {
		return fmt.Sprintf("%d.%d.%d.%d", a.Ipv4.Address[0], a.Ipv4.Address[1], a.Ipv4.Address[2], a.Ipv4.Address[3])
	} else if a.Type_ == NA_IPV6 {
		return NET_IPv6ToString(a, false)
	}
	return ""
}
