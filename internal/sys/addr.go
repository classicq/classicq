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

package sys

import (
	"fmt"
	"strings"
)

// AddrType is the address family of an Addr.
type AddrType int

// Address families.
const (
	Loopback AddrType = iota // packets queued in memory, no socket
	IPv4
	IPv6
	NumAddrTypes // the number of families
)

// AddrV4 is the IPv4 form of an Addr.
type AddrV4 struct {
	IP   [4]byte
	Port uint16
}

// AddrV6 is the IPv6 form of an Addr.
type AddrV6 struct {
	IP   [16]byte
	Port uint16
}

// Addr is a network address. Only the part named by Type counts.
type Addr struct {
	Type AddrType
	V4   AddrV4
	V6   AddrV6
}

const loopbackIP = 0x7f000001

// EqualBase reports whether a and b are the same host, whatever the port.
func (a *Addr) EqualBase(b *Addr) bool {
	if a.Type != b.Type {
		return false
	}

	if a.Type == Loopback {
		return true
	} else if a.Type == IPv4 {
		if a.V4.IP == b.V4.IP {
			return true
		}
	} else if a.Type == IPv6 {
		if a.V6.IP == b.V6.IP {
			return true
		}
	}

	return false
}

// Equal reports whether a and b are the same host and port.
func (a *Addr) Equal(b *Addr) bool {
	if a.Type != b.Type {
		return false
	}

	if a.Type == Loopback {
		return true
	} else if a.Type == IPv4 {
		if a.V4 == b.V4 {
			return true
		}
	} else if a.Type == IPv6 {
		if a.V6 == b.V6 {
			return true
		}
	}

	return false
}

// IsLocal reports whether a is the IPv4 loopback address.
func (a *Addr) IsLocal() bool {
	if a.Type != IPv4 {
		return false
	}

	if a.V4.IP[0] == (loopbackIP>>24)&0xff &&
		a.V4.IP[1] == (loopbackIP>>16)&0xff &&
		a.V4.IP[2] == (loopbackIP>>8)&0xff &&
		a.V4.IP[3] == (loopbackIP>>0)&0xff {
		return true
	}

	return false
}

func (a *Addr) ipv6String(addport bool) string {
	addr := &a.V6.IP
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
		fmt.Fprintf(&s, ":%d", a.V6.Port)
	}

	return s.String()
}

// String returns the address with its port.
func (a *Addr) String() string {
	if a.Type == Loopback {
		return "loopback"
	} else if a.Type == IPv4 {
		return fmt.Sprintf("%d.%d.%d.%d:%d", a.V4.IP[0], a.V4.IP[1], a.V4.IP[2], a.V4.IP[3], a.V4.Port)
	} else if a.Type == IPv6 {
		return a.ipv6String(true)
	}
	return ""
}

// BaseString returns the address without the port.
func (a *Addr) BaseString() string {
	if a.Type == Loopback {
		return "loopback"
	} else if a.Type == IPv4 {
		return fmt.Sprintf("%d.%d.%d.%d", a.V4.IP[0], a.V4.IP[1], a.V4.IP[2], a.V4.IP[3])
	} else if a.Type == IPv6 {
		return a.ipv6String(false)
	}
	return ""
}
