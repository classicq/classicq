// Copyright (C) 2009 Mark Olsen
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
	"bytes"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/netchan"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// serverscanner.c: asks the master servers for the server list, then
// queries and pings every server from its own thread. The thread is a
// goroutine, the mutex a sync.Mutex; the fields C marks volatile are atomic,
// the others are shared without locks as in C.

type scannerStatus int32

const (
	scannerScanning scannerStatus = iota
	scannerPinging
	scannerIdle
	scannerError
)

type serverStatus int

const (
	serverWaiting serverStatus = iota
	serverRequestSent
	serverDone
	serverFailed
)

// The string pointers are nil where C has null pointers.
type playerInfo struct {
	name        *string
	team        *string
	frags       uint32
	time        uint32
	ping        uint32
	topColor    uint32
	bottomColor uint32
}

type spectatorInfo struct {
	name *string
	team *string
	time uint32
	ping uint32
}

type serverInfo struct {
	addr          sys.Addr
	status        serverStatus
	pingTime      uint32  // In microseconds
	hostname      *string // Note, this is the _QW_ text 'hostname'
	gameDir       *string
	maxClients    uint32
	maxSpectators uint32
	teamplay      uint32
	mapName       *string
	players       []playerInfo
	numPlayers    uint32
	spectators    []spectatorInfo
	numSpectators uint32
}

const maxConcurrentScans = 64
const maxConcurrentPings = 32
const pingInterval = 5000
const serverTimeout = 750000
const httpFallbackDelay = 500000
const httpFetchDeadline = 5000000
const maxHTTPAddrs = 4096

type masterServer struct {
	hostname string
	addr     sys.Addr
}

type scannedServer struct {
	next            *scannedServer
	nextScanning    *scannedServer
	nextScanWaiting *scannedServer
	nextPinging     *scannedServer
	nextPingWaiting *scannedServer
	sendTime        uint64
	info            serverInfo
}

type scanner struct {
	sockets         [sys.NumAddrTypes]*sys.Socket
	thread          chan struct{} // closed when the thread has ended
	mu              sync.Mutex
	initialDone     bool
	startTime       uint64
	masters         []masterServer
	servers         *scannedServer
	scanning        *scannedServer
	scanWaiting     *scannedServer
	pinging         *scannedServer
	pingWaiting     *scannedServer
	quit            atomic.Uint32
	numMasters      uint
	numValidMasters uint
	numServers      uint
	numScanning     uint
	numPinging      uint
	lastPingTime    uint64
	state           atomic.Int32
	updated         bool

	httpSources   string // "" is C's null pointer
	httpThread    chan struct{}
	httpAddrs     []sys.Addr
	numHTTPAddrs  uint
	httpStarted   bool
	httpDone      bool
	httpChecked   bool
	masterReplied bool

	debugStart       uint64
	debugFirstMaster bool
	debugFirstStatus bool
	debugIdle        bool
}

func (s *scanner) status() scannerStatus {
	return scannerStatus(s.state.Load())
}

func (s *scanner) setStatus(status scannerStatus) {
	s.state.Store(int32(status))
}

func (s *scanner) debugElapsedMs() uint64 {
	return (sys.Micros() - s.debugStart) / 1000
}

func (s *scanner) initThread() bool {
	return true
}

func (s *scanner) closeThread() {
}

func (s *scanner) lookUpMasters() {
	for i := range s.masters {
		if !netchan.ResolveAddr(s.masters[i].hostname, &s.masters[i].addr) {
			s.numValidMasters--
		}
	}
}

func (s *scanner) openSockets() {
	for i := range s.masters {
		addrtype := s.masters[i].addr.Type

		if addrtype == sys.Loopback {
			continue
		}

		if s.sockets[addrtype] == nil {
			s.sockets[addrtype] = sys.NewSocket(addrtype)
		}

		if s.sockets[addrtype] == nil {
			s.numValidMasters--
		}
	}
}

func (s *scanner) closeSockets() {
	for i := range s.sockets {
		if s.sockets[i] != nil {
			s.sockets[i].Close()
		}
	}
}

func (s *scanner) queryMasters() {
	querystring := []byte("c\n\x00")

	for i := range s.masters {
		if s.sockets[s.masters[i].addr.Type] != nil {
			s.sockets[s.masters[i].addr.Type].Send(querystring, &s.masters[i].addr)
		}
	}
}

// Drop TeamFortress, QWFWD proxies, QTV streamers
func unwantedServer(server *serverInfo) bool {
	if server.gameDir != nil && qtext.CompareFold(*server.gameDir, "fortress") == 0 {
		return true
	}
	if server.hostname != nil {
		if qtext.IndexFold(*server.hostname, "qwfwd") >= 0 {
			return true
		}
		if qtext.IndexFold(*server.hostname, "qtv") >= 0 {
			return true
		}
	}
	return false
}

// The reply is parsed in place like C does with its NUL terminators; the
// buffer ends where the packet ends.
func (s *scanner) parseStatusReply(qwserver *scannedServer, data []byte) {
	var name, team [32]*string
	var spectator [32]bool
	var frags, playTime [32]int32
	var ping, topcolour, bottomcolour [32]uint32

	qwserver.info.status = serverFailed

	if len(data) < 2 || data[0] != 'n' {
		return
	}

	data = data[1:]

	p := bytes.IndexByte(data, '\n')
	if p < 0 {
		return
	}

	if p2 := bytes.IndexByte(data, 0); p2 >= 0 && p2 < p {
		return
	}

	data[p] = 0

	p = 1
	for qtext.BufAt(data, p) != 0 {
		key := p

		p = qtext.BufIndexByte(data, key, '\\')
		if p < 0 {
			break
		}

		data[p] = 0
		value := p + 1

		p = qtext.BufIndexByte(data, value, '\\')
		if p >= 0 {
			data[p] = 0
			p++
		} else {
			p = qtext.BufEnd(data, value)
		}

		k := qtext.BufString(data, key)
		v := qtext.BufString(data, value)

		k = strings.TrimPrefix(k, "*")
		switch k {
		case "maxclients":
			qwserver.info.maxClients = uint32(qtext.ParseUint(v, 0))
		case "maxspectators":
			qwserver.info.maxSpectators = uint32(qtext.ParseUint(v, 0))
		case "teamplay":
			qwserver.info.teamplay = uint32(qtext.ParseUint(v, 0))
		case "map":
			s := v
			qwserver.info.mapName = &s
		case "hostname":
			s := v
			qwserver.info.hostname = &s
		case "gamedir":
			s := v
			qwserver.info.gameDir = &s
		}
	}

	if p < 0 {
		return
	}

	if p >= len(data) {
		return
	}

	data = data[p+1:]

	if unwantedServer(&qwserver.info) {
		qwserver.info.mapName = nil
		qwserver.info.hostname = nil
		qwserver.info.gameDir = nil
		return
	}

	qwserver.info.status = serverDone

	numplayers := uint32(0)
	numspectators := uint32(0)

	i := 0
	for {
		if numplayers+numspectators >= 32 {
			break
		}

		p = bytes.IndexByte(data, '\n')
		if p < 0 {
			break
		}

		if p2 := bytes.IndexByte(data, 0); p2 >= 0 && p2 < p {
			break
		}

		data[p] = 0

		p2 := qtext.BufIndexByte(data, 0, ' ')
		if p2 < 0 {
			break
		}

		p2++
		frags[i] = int32(qtext.Atoi(qtext.BufString(data, p2)))

		p2 = qtext.BufIndexByte(data, p2, ' ')
		if p2 < 0 {
			break
		}

		p2++
		playTime[i] = int32(qtext.Atoi(qtext.BufString(data, p2)))

		p2 = qtext.BufIndexByte(data, p2, ' ')
		if p2 < 0 {
			break
		}

		p2++
		ping[i] = uint32(int32(qtext.Atoi(qtext.BufString(data, p2))))

		p2 = qtext.BufIndexByte(data, p2, ' ')
		if p2 < 0 {
			break
		}

		p2++
		if qtext.BufAt(data, p2) != '"' {
			break
		}

		p2++
		nameat := p2

		p2 = qtext.BufIndexByte(data, p2, '"')
		if p2 < 0 {
			break
		}

		data[p2] = 0
		p2++
		if qtext.BufAt(data, p2) != ' ' {
			break
		}

		p2++

		if qtext.BufAt(data, p2) != '"' {
			break
		}

		p2++

		p2 = qtext.BufIndexByte(data, p2, '"')
		if p2 < 0 {
			break
		}

		p2++
		if qtext.BufAt(data, p2) != 0 {
			p2++
		}

		topcolour[i] = uint32(int32(qtext.Atoi(qtext.BufString(data, p2))))

		p2 = qtext.BufIndexByte(data, p2, ' ')
		if p2 < 0 {
			break
		}

		p2++
		bottomcolour[i] = uint32(int32(qtext.Atoi(qtext.BufString(data, p2))))

		p2 = qtext.BufIndexByte(data, p2, ' ')
		if p2 >= 0 {
			p2++
		}

		if p2 >= 0 && qtext.BufAt(data, p2) == '"' {
			p2++
			teamat := p2

			p2 = qtext.BufIndexByte(data, p2, '"')
			if p2 < 0 {
				break
			}

			data[p2] = 0
			t := qtext.BufString(data, teamat)
			team[i] = &t
		} else {
			team[i] = nil
		}

		n := qtext.BufString(data, nameat)
		if strings.HasPrefix(n, "\\s\\") {
			numspectators++
			spectator[i] = true
			playTime[i] = -playTime[i]
			n = n[3:]
		} else {
			numplayers++
			spectator[i] = false
		}
		name[i] = &n

		data = data[p+1:]

		i++
	}

	qwplayers := make([]playerInfo, 0, numplayers)
	qwspectators := make([]spectatorInfo, 0, numspectators)

	for i := uint32(0); i < numplayers+numspectators; i++ {
		if spectator[i] {
			qwspectators = append(qwspectators, spectatorInfo{
				name: name[i],
				team: team[i],
				time: uint32(playTime[i]),
				ping: ping[i],
			})
		} else {
			qwplayers = append(qwplayers, playerInfo{
				name:        name[i],
				team:        team[i],
				frags:       uint32(frags[i]),
				time:        uint32(playTime[i]),
				ping:        ping[i],
				topColor:    topcolour[i],
				bottomColor: bottomcolour[i],
			})
		}
	}

	qwserver.info.players = qwplayers
	qwserver.info.numPlayers = numplayers
	qwserver.info.spectators = qwspectators
	qwserver.info.numSpectators = numspectators
}

func (s *scanner) sendStatusRequest(qwserver *scannedServer) {
	querystring := []byte("\xff\xff\xff\xffstatus 23\n\x00")

	qwserver.sendTime = sys.Micros()
	s.sockets[sys.IPv4].Send(querystring, &qwserver.info.addr)
	if qwserver.info.status != serverRequestSent {
		qwserver.info.status = serverRequestSent
		s.numScanning++
		qwserver.nextScanning = s.scanning
		s.scanning = qwserver
	}
}

func (s *scanner) sendPingRequest(qwserver *scannedServer) {
	querystring := []byte("\xff\xff\xff\xffk\x00")

	curtime := sys.Micros()

	qwserver.sendTime = curtime
	s.sockets[sys.IPv4].Send(querystring, &qwserver.info.addr)

	s.numPinging++
	qwserver.nextPinging = s.pinging
	s.pinging = qwserver

	s.lastPingTime = curtime
}

/* Caller must hold the mutex */
func (s *scanner) addServer(newaddr *sys.Addr) *scannedServer {
	if s.numServers > 10000 {
		return nil
	}

	// a linear scan, as in C
	for qwserver := s.servers; qwserver != nil; qwserver = qwserver.next {
		if newaddr.Equal(&qwserver.info.addr) {
			return nil
		}
	}

	qwserver := &scannedServer{}

	qwserver.info.addr = *newaddr
	qwserver.info.status = serverWaiting

	qwserver.next = s.servers
	s.servers = qwserver
	s.numServers++

	return qwserver
}

func (s *scanner) runHTTP() {
	deadline := sys.Micros() + httpFetchDeadline

	numaddrs := uint(0)
	addrs := make([]sys.Addr, maxHTTPAddrs)

	p := s.httpSources
	for len(p) > 0 && s.quit.Load() == 0 && numaddrs < maxHTTPAddrs && sys.Micros() < deadline {
		p2 := strings.IndexByte(p, ' ')
		if p2 < 0 {
			p2 = len(p)
		}

		if p2 != 0 && p2 < 512 {
			url := p[:p2]

			urladdrs := fetchHTTPList(url, addrs[numaddrs:], &s.quit, deadline)
			numaddrs += urladdrs

			if debug.Float() != 0 {
				console.Printf("SB: t=%dms    http source %s: %d addresses\n", s.debugElapsedMs(), url, urladdrs)
			}
		}

		p = p[p2:]
		if len(p) > 0 {
			p = p[1:]
		}
	}

	s.mu.Lock()

	s.httpAddrs = addrs
	s.numHTTPAddrs = numaddrs
	s.httpDone = true

	s.mu.Unlock()
}

func (s *scanner) handlePacket(data []byte, addr *sys.Addr) {
	var newaddr sys.Addr

	if len(data) > 0 && data[0] == 'l' {
		var prevqwserver *scannedServer
		for qwserver := s.pinging; qwserver != nil; qwserver = qwserver.nextPinging {
			if qwserver.info.addr.Equal(addr) {
				s.mu.Lock()

				qwserver.info.pingTime = uint32(sys.Micros() - qwserver.sendTime)

				s.updated = true

				s.mu.Unlock()

				if prevqwserver != nil {
					prevqwserver.nextPinging = qwserver.nextPinging
				} else {
					s.pinging = qwserver.nextPinging
				}

				qwserver.nextPinging = nil
				s.numPinging--

				return
			}

			prevqwserver = qwserver
		}

		return
	}

	if len(data) < 4 || data[0] != 255 || data[1] != 255 || data[2] != 255 || data[3] != 255 {
		return
	}

	data = data[4:]

	for i := range s.masters {
		if s.masters[i].addr.Equal(addr) {
			if len(data) < 2 || data[0] != 'd' || data[1] != '\n' {
				return
			}

			data = data[2:]

			if len(data)%6 != 0 {
				return
			}

			if !s.debugFirstMaster && debug.Float() != 0 {
				console.Printf("SB: t=%dms    first master reply (%d records, %d known)\n",
					s.debugElapsedMs(), len(data)/6, s.numServers)
				s.debugFirstMaster = true
			}

			s.mu.Lock()

			s.masterReplied = true

			for i := 0; i < len(data); i += 6 {
				newaddr = sys.Addr{}
				newaddr.Type = sys.IPv4
				newaddr.V4.IP[0] = data[i+0]
				newaddr.V4.IP[1] = data[i+1]
				newaddr.V4.IP[2] = data[i+2]
				newaddr.V4.IP[3] = data[i+3]
				newaddr.V4.Port = uint16(data[i+4])<<8 | uint16(data[i+5])

				qwserver := s.addServer(&newaddr)
				if qwserver != nil {
					if s.numScanning < maxConcurrentScans {
						s.sendStatusRequest(qwserver)
					} else {
						qwserver.nextScanWaiting = s.scanWaiting
						s.scanWaiting = qwserver
					}
				}
			}

			s.updated = true

			s.mu.Unlock()

			return
		}
	}

	var prevqwserver *scannedServer
	for qwserver := s.scanning; qwserver != nil; qwserver = qwserver.nextScanning {
		if qwserver.info.addr.Equal(addr) && qwserver.info.status == serverRequestSent {
			if !s.debugFirstStatus && debug.Float() != 0 {
				console.Printf("SB: t=%dms    first status reply\n", s.debugElapsedMs())
				s.debugFirstStatus = true
			}

			s.mu.Lock()

			s.updated = true

			s.parseStatusReply(qwserver, data)

			s.mu.Unlock()

			if prevqwserver != nil {
				prevqwserver.nextScanning = qwserver.nextScanning
			} else {
				s.scanning = qwserver.nextScanning
			}

			qwserver.nextScanning = nil
			s.numScanning--

			qwserver.nextPingWaiting = s.pingWaiting
			s.pingWaiting = qwserver

			return
		}

		prevqwserver = qwserver
	}
}

func (s *scanner) checkTimeouts() {
	curtime := sys.Micros()

	var prevqwserver *scannedServer
	for qwserver := s.scanning; qwserver != nil; qwserver = qwserver.nextScanning {
		if qwserver.sendTime+serverTimeout <= curtime {
			qwserver.info.status = serverFailed

			if prevqwserver != nil {
				prevqwserver.nextScanning = qwserver.nextScanning
			} else {
				s.scanning = qwserver.nextScanning
			}

			s.numScanning--
		} else {
			prevqwserver = qwserver
		}
	}

	prevqwserver = nil
	for qwserver := s.pinging; qwserver != nil; qwserver = qwserver.nextPinging {
		if qwserver.sendTime+serverTimeout <= curtime {
			qwserver.info.pingTime = 999999
			qwserver.info.status = serverFailed

			if prevqwserver != nil {
				prevqwserver.nextPinging = qwserver.nextPinging
			} else {
				s.pinging = qwserver.nextPinging
			}

			s.numPinging--
		} else {
			prevqwserver = qwserver
		}
	}
}

func (s *scanner) step() uint {
	var buf [65536]byte
	var addr sys.Addr

	if s.status() == scannerError || s.status() == scannerIdle {
		return 50000
	}

	if !s.initialDone {
		if !s.initThread() {
			s.setStatus(scannerError)
			return 50000
		}

		s.lookUpMasters()
		s.openSockets()

		if s.httpSources != "" && s.sockets[sys.IPv4] == nil {
			s.sockets[sys.IPv4] = sys.NewSocket(sys.IPv4)
		}

		if s.numValidMasters == 0 && s.sockets[sys.IPv4] == nil {
			s.setStatus(scannerError)
			return 50000
		}

		s.startTime = sys.Micros()
		s.debugStart = s.startTime

		if debug.Float() != 0 {
			console.Printf("SB: t=0ms       scanner querying %d master(s)\n", s.numValidMasters)
		}

		s.queryMasters()

		s.initialDone = true
	}

	for i := 1; i < int(sys.NumAddrTypes); i++ {
		if s.sockets[i] == nil {
			continue
		}

		for {
			r := s.sockets[i].Receive(buf[:], &addr)
			if r <= 0 {
				break
			}
			s.handlePacket(buf[:r], &addr)
		}
	}

	s.mu.Lock()

	s.checkTimeouts()

	if s.httpSources != "" && !s.httpStarted && !s.masterReplied &&
		sys.Micros() >= s.startTime+httpFallbackDelay {
		s.httpStarted = true
		s.httpThread = make(chan struct{})
		go func() {
			s.runHTTP()
			close(s.httpThread)
		}()
		if debug.Float() != 0 {
			console.Printf("SB: t=%dms    no master reply, trying http fallback\n", s.debugElapsedMs())
		}
	}

	if s.httpStarted && !s.httpChecked && s.httpDone {
		s.httpChecked = true

		if s.numServers == 0 && s.numHTTPAddrs != 0 {
			for i := uint(0); i < s.numHTTPAddrs; i++ {
				qwserver := s.addServer(&s.httpAddrs[i])
				if qwserver != nil {
					qwserver.nextScanWaiting = s.scanWaiting
					s.scanWaiting = qwserver
				}
			}

			s.updated = true

			if debug.Float() != 0 {
				console.Printf("SB: t=%dms    http fallback added %d servers\n", s.debugElapsedMs(), s.numServers)
			}
		}

		s.httpAddrs = nil
	}

	if s.status() == scannerScanning {
		if s.scanWaiting == nil && s.scanning == nil &&
			!(s.httpStarted && !s.httpChecked && s.numServers == 0) &&
			(s.numServers > 0 || sys.Micros() > s.startTime+2000000) {
			s.setStatus(scannerPinging)
		}
	}

	if s.status() == scannerPinging {
		if s.pingWaiting == nil && s.pinging == nil {
			if s.scanWaiting != nil {
				s.setStatus(scannerScanning)
			} else {
				s.setStatus(scannerIdle)
				if !s.debugIdle && debug.Float() != 0 {
					alive := uint(0)
					dead := uint(0)
					for p := s.servers; p != nil; p = p.next {
						if p.info.status == serverDone {
							alive++
						} else if p.info.status == serverFailed {
							dead++
						}
					}
					console.Printf("SB: t=%dms   scanner idle (%d known, %d alive, %d dead)\n",
						s.debugElapsedMs(), s.numServers, alive, dead)
					s.debugIdle = true
				}
			}
		}
	}

	curtime := sys.Micros()

	for s.status() == scannerScanning && s.numScanning < maxConcurrentScans && s.scanWaiting != nil {
		qwserver := s.scanWaiting
		s.sendStatusRequest(qwserver)
		s.scanWaiting = qwserver.nextScanWaiting
		qwserver.nextScanWaiting = nil
	}

	for s.status() == scannerPinging && s.numPinging < maxConcurrentPings && s.pingWaiting != nil && s.lastPingTime+pingInterval <= curtime {
		qwserver := s.pingWaiting
		s.sendPingRequest(qwserver)
		s.pingWaiting = qwserver.nextPingWaiting
		qwserver.nextPingWaiting = nil
	}

	timeout := uint(50000)
	if s.status() == scannerScanning {
		for qwserver := s.scanning; qwserver != nil; qwserver = qwserver.nextScanning {
			if qwserver.sendTime+serverTimeout >= curtime && uint(qwserver.sendTime+serverTimeout-curtime) < timeout {
				timeout = uint(qwserver.sendTime + serverTimeout - curtime)
			}
		}
	} else if s.status() == scannerPinging {
		for qwserver := s.pinging; qwserver != nil; qwserver = qwserver.nextPinging {
			if qwserver.sendTime+serverTimeout >= curtime && uint(qwserver.sendTime+serverTimeout-curtime) < timeout {
				timeout = uint(qwserver.sendTime + serverTimeout - curtime)
			}
		}

		if s.pingWaiting != nil && s.lastPingTime+pingInterval >= curtime {
			if uint(s.lastPingTime+pingInterval-curtime) < timeout {
				timeout = uint(s.lastPingTime + pingInterval - curtime)
			}
		}
	}

	s.mu.Unlock()

	return timeout
}

func (s *scanner) run() {
	for s.quit.Load() == 0 {
		timeout := s.step()

		if s.sockets[sys.IPv4] != nil {
			s.sockets[sys.IPv4].Wait(time.Duration(timeout) * time.Microsecond)
		} else {
			sys.Sleep(time.Duration(timeout) * time.Microsecond)
		}
	}

	if s.httpThread != nil {
		<-s.httpThread
		s.httpThread = nil
	}

	s.closeSockets()

	s.closeThread()
}

func newScanner(masters, httpsources string) *scanner {
	nummasterservers := uint(0)
	p := masters
	for len(p) > 0 {
		p2 := strings.IndexByte(p, ' ')
		if p2 < 0 {
			p2 = len(p)
		}

		if p2 != 0 {
			nummasterservers++
		}

		p = p[p2:]
		if len(p) > 0 {
			p = p[1:]
		}
	}

	if nummasterservers == 0 {
		return nil
	}

	if nummasterservers > 1000 {
		return nil
	}

	serverscanner := &scanner{}

	serverscanner.httpSources = httpsources

	serverscanner.masters = make([]masterServer, nummasterservers)

	p = masters
	for i := uint(0); i < nummasterservers; {
		p2 := strings.IndexByte(p, ' ')
		if p2 < 0 {
			p2 = len(p)
		}

		if p2 != 0 {
			serverscanner.masters[i].hostname = p[:p2]
			i++
		}

		p = p[p2:]
		if len(p) > 0 {
			p = p[1:]
		}
	}

	serverscanner.setStatus(scannerScanning)
	serverscanner.numMasters = nummasterservers
	serverscanner.numValidMasters = nummasterservers

	serverscanner.thread = make(chan struct{})
	go func() {
		serverscanner.run()
		close(serverscanner.thread)
	}()

	return serverscanner
}

func (s *scanner) close() {
	s.quit.Store(1)

	if s.thread != nil {
		<-s.thread
	} else {
		if s.httpThread != nil {
			<-s.httpThread
		}

		s.closeSockets()
	}
}

func (s *scanner) poll() {
	if s.thread == nil {
		s.step()
	}
}

func (s *scanner) dataUpdated() bool {
	s.mu.Lock()

	ret := s.updated

	s.mu.Unlock()

	return ret
}

// numservers is left alone where C does not allocate the array
func (s *scanner) serverList(numservers *uint) []*serverInfo {
	var servers []*serverInfo

	s.mu.Lock()

	if s.numServers <= 10000 {
		servers = make([]*serverInfo, 0, s.numServers)

		qwserver := s.servers
		for i := uint(0); i < s.numServers; i++ {
			if qwserver.info.status == serverDone && qwserver.info.hostname != nil && qwserver.info.mapName != nil {
				servers = append(servers, &qwserver.info)
			}

			qwserver = qwserver.next
		}

		*numservers = uint(len(servers))

		s.updated = false
	}

	s.mu.Unlock()

	return servers
}

func (s *scanner) freeServers(servers []*serverInfo) {
}

func (s *scanner) rescanServer(server *serverInfo) {
	if s == nil || server == nil {
		return
	}

	s.mu.Lock()

	priv := s.servers
	for ; priv != nil; priv = priv.next {
		if &priv.info == server {
			break
		}
	}

	if priv != nil && priv.info.status == serverDone {
		priv.info.status = serverWaiting
		priv.nextScanWaiting = s.scanWaiting
		s.scanWaiting = priv
		if s.status() == scannerIdle || s.status() == scannerPinging {
			s.setStatus(scannerScanning)
		}
		s.updated = true
	}

	s.mu.Unlock()
}

func (s *scanner) rescanAll() {
	if s == nil {
		return
	}

	s.mu.Lock()

	for priv := s.servers; priv != nil; priv = priv.next {
		if priv.info.status == serverDone {
			priv.info.status = serverWaiting
			priv.nextScanWaiting = s.scanWaiting
			s.scanWaiting = priv
		}
	}

	if s.status() == scannerIdle || s.status() == scannerPinging {
		s.setStatus(scannerScanning)
	}
	s.updated = true

	s.mu.Unlock()
}
