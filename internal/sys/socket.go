package sys

import (
	"errors"
	"io"
	"net"
	"net/netip"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Every UDP socket has a reader goroutine that feeds a channel; Receive
// takes from the channel without blocking and Wait waits on it.

type packet struct {
	data []byte // nil marks a receive error
	from Addr
}

const packetBuf = 2048

// packet buffers recycled by Receive, bigger packets get their own
var packetPool = sync.Pool{New: func() any { return new([packetBuf]byte) }}

// Socket is a UDP socket that never blocks on receive.
type Socket struct {
	conn       *net.UDPConn
	domain     AddrType
	packets    chan packet
	closed     chan struct{}
	pending    *packet // taken by Wait, handed out by the next Receive
	pendingBuf packet
	timer      *time.Timer // reused by Wait
}

// TCPSocket is a TCP connection with one timeout for reads and writes.
type TCPSocket struct {
	conn    net.Conn
	timeout time.Duration
}

func addrFromIP(ip net.IP, port int, address *Addr) {
	*address = Addr{}
	if ip4 := ip.To4(); ip4 != nil {
		address.Type = IPv4
		copy(address.V4.IP[:], ip4)
		address.V4.Port = uint16(port)
		return
	}
	address.Type = IPv6
	copy(address.V6.IP[:], ip.To16())
	address.V6.Port = uint16(port)
}

func (a *Addr) addrPort() netip.AddrPort {
	if a.Type == IPv4 {
		return netip.AddrPortFrom(netip.AddrFrom4(a.V4.IP), a.V4.Port)
	}
	return netip.AddrPortFrom(netip.AddrFrom16(a.V6.IP), a.V6.Port)
}

func addrFromAddrPort(ap netip.AddrPort) Addr {
	// a socket bound to any address can hand out IPv4 as mapped IPv6
	ip := ap.Addr().Unmap()
	if ip.Is4() {
		return Addr{Type: IPv4, V4: AddrV4{IP: ip.As4(), Port: ap.Port()}}
	}
	return Addr{Type: IPv6, V6: AddrV6{IP: ip.As16(), Port: ap.Port()}}
}

// ResolveName looks up a host name and stores the first address found,
// whatever its family. The port is left zero.
func ResolveName(name string, address *Addr) bool {
	ips, err := net.LookupIP(name)
	if err != nil || len(ips) == 0 {
		return false
	}

	addrFromIP(ips[0], 0, address)
	return true
}

// ResolveAddr returns the host name of an address. It never resolves on
// Windows: the C client had the lookup disabled there.
func ResolveAddr(address *Addr) (string, bool) {
	if runtime.GOOS == "windows" {
		return "", false
	}

	var ip net.IP
	if address.Type == IPv4 {
		ip = net.IP(address.V4.IP[:])
	} else if address.Type == IPv6 {
		ip = net.IP(address.V6.IP[:])
	} else {
		return "", false
	}

	names, err := net.LookupAddr(ip.String())
	if err != nil || len(names) == 0 {
		return "", false
	}

	return strings.TrimSuffix(names[0], "."), true
}

// readPackets hands what arrives on conn to Receive until the socket closes.
func (s *Socket) readPackets(conn *net.UDPConn) {
	buf := make([]byte, 65536)
	for {
		n, from, err := conn.ReadFromUDPAddrPort(buf)
		var p packet
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			// recvfrom failed, for instance after an ICMP port unreachable
		} else {
			if n <= packetBuf {
				p.data = packetPool.Get().(*[packetBuf]byte)[:n]
			} else {
				p.data = make([]byte, n)
			}
			copy(p.data, buf[:n])
			p.from = addrFromAddrPort(from)
		}

		select {
		case s.packets <- p:
		case <-s.closed:
			return
		}
	}
}

func (s *Socket) listen(port int) bool {
	network := "udp4"
	if s.domain == IPv6 {
		network = "udp6"
	}

	conn, err := net.ListenUDP(network, &net.UDPAddr{Port: port})
	if err != nil {
		return false
	}

	s.conn = conn
	s.packets = make(chan packet, 256)
	s.closed = make(chan struct{})
	s.pending = nil
	go s.readPackets(conn)

	return true
}

// NewSocket opens a UDP socket on any free port, nil on failure.
func NewSocket(family AddrType) *Socket {
	if family != IPv4 && family != IPv6 {
		return nil
	}

	s := &Socket{domain: family}
	if !s.listen(0) {
		return nil
	}

	return s
}

// Close closes the socket and stops its reader.
func (s *Socket) Close() {
	if s.conn != nil {
		close(s.closed)
		s.conn.Close()
		s.conn = nil
	}
}

// Bind moves the socket to the given port. A Go socket is bound when it is
// opened, so it is opened again.
func (s *Socket) Bind(port uint16) bool {
	s.Close()
	return s.listen(int(port))
}

// Send sends one packet and returns the bytes sent, -1 on error.
func (s *Socket) Send(data []byte, to *Addr) int {
	if s.conn == nil || to == nil {
		return -1
	}

	r, err := s.conn.WriteToUDPAddrPort(data, to.addrPort())
	if err != nil {
		return -1
	}

	return r
}

// Receive copies the next waiting packet into data and returns its size,
// 0 when nothing waits, -1 on error.
func (s *Socket) Receive(data []byte, from *Addr) int {
	var p packet

	if s.pending != nil {
		p = *s.pending
		s.pending = nil
	} else if s.packets == nil {
		return -1
	} else {
		select {
		case p = <-s.packets:
		default:
			return 0
		}
	}

	if p.data == nil {
		return -1
	}

	if from != nil {
		*from = p.from
	}

	r := copy(data, p.data)
	if cap(p.data) == packetBuf {
		packetPool.Put((*[packetBuf]byte)(p.data[:packetBuf]))
	}

	return r
}

// Wait blocks until a packet arrives or the timeout passes.
func (s *Socket) Wait(timeout time.Duration) {
	if s.pending != nil || s.packets == nil {
		return
	}

	d := timeout
	if s.timer == nil {
		s.timer = time.NewTimer(d)
	} else {
		s.timer.Reset(d)
	}

	select {
	case p := <-s.packets:
		s.timer.Stop()
		s.pendingBuf = p
		s.pending = &s.pendingBuf
	case <-s.timer.C:
	}
}

// DialTCP connects to address, nil on failure. The timeout also applies
// to every later read and write.
func DialTCP(address *Addr, timeout time.Duration) *TCPSocket {
	if address.Type != IPv4 && address.Type != IPv6 {
		return nil
	}

	ap := address.addrPort()
	conn, err := net.DialTimeout("tcp", netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port()).String(), timeout)
	if err != nil {
		return nil
	}

	return &TCPSocket{conn: conn, timeout: timeout}
}

// Close closes the connection.
func (s *TCPSocket) Close() {
	s.conn.Close()
}

// Send writes all of data and returns its length, -1 on error or timeout.
func (s *TCPSocket) Send(data []byte) int {
	sent := 0
	for sent < len(data) {
		s.conn.SetWriteDeadline(time.Now().Add(s.timeout))
		r, err := s.conn.Write(data[sent:])
		if err != nil || r <= 0 {
			return -1
		}

		sent += r
	}

	return sent
}

// Receive reads into data and returns the bytes read, 0 at the end of the
// stream, -1 on error or timeout.
func (s *TCPSocket) Receive(data []byte) int {
	s.conn.SetReadDeadline(time.Now().Add(s.timeout))
	r, err := s.conn.Read(data)
	if err != nil {
		if r > 0 {
			return r
		}
		if errors.Is(err, io.EOF) {
			return 0
		}
		return -1
	}
	return r
}
