package sys

import (
	"errors"
	"io"
	"net"
	"runtime"
	"strings"
	"sync"
	"time"
)

// sys_net.h on top of the Go net package. net_win32.c and net_posix.c use
// nonblocking BSD sockets and select; here every UDP socket has a reader
// goroutine that feeds a channel, Receive takes from the channel
// without blocking and Wait waits on it.

type packet struct {
	data []byte // nil marks a receive error, C returns -1 then
	from Addr
}

const packetBuf = 2048

// packet buffers recycled by Sys_Net_Receive, bigger packets get their own
var packetPool = sync.Pool{New: func() any { return new([packetBuf]byte) }}

type Socket struct {
	Conn       *net.UDPConn
	domain     AddrType
	packets    chan packet
	closed     chan struct{}
	pending    *packet // taken by Sys_Net_Wait, handed out by the next receive
	pendingbuf packet
	timer      *time.Timer // reused by Sys_Net_Wait
}

type TCPSocket struct {
	conn    net.Conn
	timeout time.Duration // SO_RCVTIMEO and SO_SNDTIMEO of C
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

func udpAddr(address *Addr) *net.UDPAddr {
	if address.Type == IPv4 {
		return &net.UDPAddr{IP: net.IP(address.V4.IP[:]), Port: int(address.V4.Port)}
	}
	return &net.UDPAddr{IP: net.IP(address.V6.IP[:]), Port: int(address.V6.Port)}
}

// the first address getaddrinfo returns, whatever its family
func ResolveName(name string, address *Addr) bool {
	ips, err := net.LookupIP(name)
	if err != nil || len(ips) == 0 {
		return false
	}

	addrFromIP(ips[0], 0, address)
	return true
}

// The second result is false where C returns false. net_win32.c has the
// getnameinfo call commented out, so Windows never resolves.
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

func readPackets(s *Socket, conn *net.UDPConn) {
	buf := make([]byte, 65536)
	for {
		n, from, err := conn.ReadFromUDP(buf)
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
			addrFromIP(from.IP, from.Port, &p.from)
		}

		select {
		case s.packets <- p:
		case <-s.closed:
			return
		}
	}
}

func listen(s *Socket, port int) bool {
	network := "udp4"
	if s.domain == IPv6 {
		network = "udp6"
	}

	conn, err := net.ListenUDP(network, &net.UDPAddr{Port: port})
	if err != nil {
		return false
	}

	s.Conn = conn
	s.packets = make(chan packet, 256)
	s.closed = make(chan struct{})
	s.pending = nil
	go readPackets(s, conn)

	return true
}

func closeSocket(s *Socket) {
	if s.Conn != nil {
		close(s.closed)
		s.Conn.Close()
		s.Conn = nil
	}
}

func NewSocket(addrtype AddrType) *Socket {
	if addrtype != IPv4 && addrtype != IPv6 {
		return nil
	}

	s := &Socket{domain: addrtype}
	if !listen(s, 0) {
		return nil
	}

	return s
}

func (s *Socket) Close() {
	closeSocket(s)
}

// C binds the existing socket; a Go socket is bound when it is opened, so
// it is opened again on the port.
func (s *Socket) Bind(port uint16) bool {
	closeSocket(s)
	return listen(s, int(port))
}

func (s *Socket) Send(data []byte, to *Addr) int {
	if s.Conn == nil || to == nil {
		return -1
	}

	r, err := s.Conn.WriteToUDP(data, udpAddr(to))
	if err != nil {
		return -1
	}

	return r
}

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
		s.pendingbuf = p
		s.pending = &s.pendingbuf
	case <-s.timer.C:
	}
}

func DialTCP(address *Addr, timeout time.Duration) *TCPSocket {
	if address.Type != IPv4 && address.Type != IPv6 {
		return nil
	}

	conn, err := net.DialTimeout("tcp", udpAddr(address).String(), timeout)
	if err != nil {
		return nil
	}

	return &TCPSocket{conn: conn, timeout: timeout}
}

func (s *TCPSocket) Close() {
	s.conn.Close()
}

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

// 0 at the end of the stream, -1 on an error or timeout, like recv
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
