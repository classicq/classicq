// Copyright (C) 2026 classicQ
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

package browser

import (
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"time"

	"github.com/classicq/classicq/internal/netchan"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

const httpListTimeout = 1500000
const httpListMaxResponse = 256 * 1024

// parseIPv4 parses a.b.c.d:port. It never resolves a name.
func parseIPv4(token string, addr *sys.Addr) bool {
	*addr = sys.Addr{}

	p := 0
	digit := func() bool { return p < len(token) && token[p] >= '0' && token[p] <= '9' }

	for i := range 4 {
		if !digit() {
			return false
		}

		value := uint(0)
		for digit() {
			value = value*10 + uint(token[p]-'0')
			if value > 255 {
				return false
			}
			p++
		}

		addr.V4.IP[i] = byte(value)

		if i < 3 {
			if p >= len(token) || token[p] != '.' {
				return false
			}
			p++
		}
	}

	if p >= len(token) || token[p] != ':' {
		return false
	}

	p++
	if !digit() {
		return false
	}

	value := uint(0)
	for digit() {
		value = value*10 + uint(token[p]-'0')
		if value > 65535 {
			return false
		}
		p++
	}

	if p != len(token) || value == 0 {
		return false
	}

	addr.Type = sys.IPv4
	addr.V4.Port = uint16(value)

	return true
}

// parseHTTPList collects the a.b.c.d:port entries of body, quoted or one a
// line, into addrs and returns their number.
func parseHTTPList(body string, addrs []sys.Addr) uint {
	var addr sys.Addr
	count := uint(0)
	maxAddrs := uint(len(addrs))

	p := 0
	for p < len(body) && count < maxAddrs {
		for p < len(body) && !(body[p] >= '0' && body[p] <= '9') {
			p++
		}

		start := p
		for p < len(body) && ((body[p] >= '0' && body[p] <= '9') || body[p] == '.' || body[p] == ':') {
			p++
		}

		if l := p - start; l >= 9 && l < 24 {
			if parseIPv4(body[start:p], &addr) {
				i := uint(0)
				for ; i < count; i++ {
					if addrs[i].Equal(&addr) {
						break
					}
				}

				if i == count {
					addrs[count] = addr
					count++
				}
			}
		}
	}

	return count
}

func fetchHTTPList(url string, addrs []sys.Addr, quit *atomic.Uint32, deadline uint64) uint {
	var hostAddr sys.Addr

	if !strings.HasPrefix(url, "http://") {
		return 0
	}

	url = url[7:]

	path := "/"
	hostLen := len(url)
	if i := strings.IndexByte(url, '/'); i >= 0 {
		hostLen = i
		if i+1 < len(url) {
			path = url[i:]
		}
	}

	if hostLen == 0 || hostLen >= 256 {
		return 0
	}

	host := url[:hostLen]

	var resolveHost string
	if strings.IndexByte(host, ':') >= 0 {
		resolveHost = qtext.Snprintf(264, "%s", host)
	} else {
		resolveHost = qtext.Snprintf(264, "%s:80", host)
	}

	if quit.Load() != 0 || sys.Micros() >= deadline {
		return 0
	}

	if !netchan.ResolveAddr(resolveHost, &hostAddr) {
		return 0
	}

	if quit.Load() != 0 || sys.Micros() >= deadline {
		return 0
	}

	s, err := sys.DialTCP(&hostAddr, time.Duration(httpListTimeout)*time.Microsecond)
	if err != nil {
		return 0
	}

	count := uint(0)

	request := qtext.Snprintf(512, "GET %s HTTP/1.0\r\nHost: %s\r\nUser-Agent: classicQ\r\nConnection: close\r\n\r\n", path, host)

	if s.Send([]byte(request)) == nil {
		response := make([]byte, httpListMaxResponse+1)
		total := 0
		closed := false
		for total < httpListMaxResponse && quit.Load() == 0 && sys.Micros() < deadline {
			r, err := s.Receive(response[total:httpListMaxResponse])
			total += r
			if err != nil {
				closed = errors.Is(err, io.EOF)
				break
			}
		}

		// the text ends at the first zero byte
		text := string(response[:total])
		if i := strings.IndexByte(text, 0); i >= 0 {
			text = text[:i]
		}

		if total > 12 && strings.HasPrefix(text, "HTTP/1.") {
			sp := strings.IndexByte(text, ' ')
			bodyAt := strings.Index(text, "\r\n\r\n")
			if sp >= 0 && strings.HasPrefix(text[sp+1:], "200") && bodyAt >= 0 {
				headers := text[:bodyAt]
				body := text[bodyAt+4:]

				haveContentLength := false
				contentLength := uint64(0)
				if i := qtext.IndexFold(headers, "\ncontent-length:"); i >= 0 {
					haveContentLength = true
					contentLength = qtext.ParseUint(headers[i+16:], 10)
				}

				complete := closed
				if haveContentLength {
					complete = uint64(total-(bodyAt+4)) == contentLength
				}
				if complete {
					count = parseHTTPList(body, addrs)
				}
			}
		}
	}

	s.Close()

	return count
}
