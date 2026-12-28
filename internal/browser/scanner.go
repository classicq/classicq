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

// playerInfo is a player of a status reply. A string the server did not
// send is nil.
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
	hostname      *string // the hostname key of the serverinfo, not a DNS name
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

// scanner asks the master servers for the server list, then queries and
// pings every server from a goroutine of its own. The lists are behind mu
// and the state is atomic; the servers handed out are read without a lock.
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

	httpSources   string // "" when there are none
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

func (s *scanner) lookUpMasters() {
	for i := range s.masters {
		if !netchan.ResolveAddr(s.masters[i].hostname, &s.masters[i].addr) {
			s.numValidMasters--
		}
	}
}

func (s *scanner) openSockets() {
	for i := range s.masters {
		family := s.masters[i].addr.Type

		if family == sys.Loopback {
			continue
		}

		if s.sockets[family] == nil {
			s.sockets[family], _ = sys.NewSocket(family)
		}

		if s.sockets[family] == nil {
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
	queryString := []byte("c\n\x00")

	for i := range s.masters {
		if s.sockets[s.masters[i].addr.Type] != nil {
			s.sockets[s.masters[i].addr.Type].Send(queryString, &s.masters[i].addr)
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

// parseStatusReply fills the server from the reply to a status request.
func (s *scanner) parseStatusReply(scanned *scannedServer, data []byte) {
	var name, team [32]*string
	var spectator [32]bool
	var frags, playTime [32]int32
	var ping, topColour, bottomColour [32]uint32

	scanned.info.status = serverFailed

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
			scanned.info.maxClients = uint32(qtext.ParseUint(v, 0))
		case "maxspectators":
			scanned.info.maxSpectators = uint32(qtext.ParseUint(v, 0))
		case "teamplay":
			scanned.info.teamplay = uint32(qtext.ParseUint(v, 0))
		case "map":
			s := v
			scanned.info.mapName = &s
		case "hostname":
			s := v
			scanned.info.hostname = &s
		case "gamedir":
			s := v
			scanned.info.gameDir = &s
		}
	}

	if p < 0 {
		return
	}

	if p >= len(data) {
		return
	}

	data = data[p+1:]

	if unwantedServer(&scanned.info) {
		scanned.info.mapName = nil
		scanned.info.hostname = nil
		scanned.info.gameDir = nil
		return
	}

	scanned.info.status = serverDone

	numPlayers := uint32(0)
	numSpectators := uint32(0)

	i := 0
	for {
		if numPlayers+numSpectators >= 32 {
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
		nameAt := p2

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

		topColour[i] = uint32(int32(qtext.Atoi(qtext.BufString(data, p2))))

		p2 = qtext.BufIndexByte(data, p2, ' ')
		if p2 < 0 {
			break
		}

		p2++
		bottomColour[i] = uint32(int32(qtext.Atoi(qtext.BufString(data, p2))))

		p2 = qtext.BufIndexByte(data, p2, ' ')
		if p2 >= 0 {
			p2++
		}

		if p2 >= 0 && qtext.BufAt(data, p2) == '"' {
			p2++
			teamAt := p2

			p2 = qtext.BufIndexByte(data, p2, '"')
			if p2 < 0 {
				break
			}

			data[p2] = 0
			t := qtext.BufString(data, teamAt)
			team[i] = &t
		} else {
			team[i] = nil
		}

		n := qtext.BufString(data, nameAt)
		if strings.HasPrefix(n, "\\s\\") {
			numSpectators++
			spectator[i] = true
			playTime[i] = -playTime[i]
			n = n[3:]
		} else {
			numPlayers++
			spectator[i] = false
		}
		name[i] = &n

		data = data[p+1:]

		i++
	}

	qwPlayers := make([]playerInfo, 0, numPlayers)
	qwSpectators := make([]spectatorInfo, 0, numSpectators)

	for i := uint32(0); i < numPlayers+numSpectators; i++ {
		if spectator[i] {
			qwSpectators = append(qwSpectators, spectatorInfo{
				name: name[i],
				team: team[i],
				time: uint32(playTime[i]),
				ping: ping[i],
			})
		} else {
			qwPlayers = append(qwPlayers, playerInfo{
				name:        name[i],
				team:        team[i],
				frags:       uint32(frags[i]),
				time:        uint32(playTime[i]),
				ping:        ping[i],
				topColor:    topColour[i],
				bottomColor: bottomColour[i],
			})
		}
	}

	scanned.info.players = qwPlayers
	scanned.info.numPlayers = numPlayers
	scanned.info.spectators = qwSpectators
	scanned.info.numSpectators = numSpectators
}

func (s *scanner) sendStatusRequest(scanned *scannedServer) {
	queryString := []byte("\xff\xff\xff\xffstatus 23\n\x00")

	scanned.sendTime = sys.Micros()
	s.sockets[sys.IPv4].Send(queryString, &scanned.info.addr)
	if scanned.info.status != serverRequestSent {
		scanned.info.status = serverRequestSent
		s.numScanning++
		scanned.nextScanning = s.scanning
		s.scanning = scanned
	}
}

func (s *scanner) sendPingRequest(scanned *scannedServer) {
	queryString := []byte("\xff\xff\xff\xffk\x00")

	now := sys.Micros()

	scanned.sendTime = now
	s.sockets[sys.IPv4].Send(queryString, &scanned.info.addr)

	s.numPinging++
	scanned.nextPinging = s.pinging
	s.pinging = scanned

	s.lastPingTime = now
}

/* Caller must hold the mutex */
func (s *scanner) addServer(newAddr *sys.Addr) *scannedServer {
	if s.numServers > 10000 {
		return nil
	}

	for scanned := s.servers; scanned != nil; scanned = scanned.next {
		if newAddr.Equal(&scanned.info.addr) {
			return nil
		}
	}

	scanned := &scannedServer{}

	scanned.info.addr = *newAddr
	scanned.info.status = serverWaiting

	scanned.next = s.servers
	s.servers = scanned
	s.numServers++

	return scanned
}

func (s *scanner) runHTTP() {
	deadline := sys.Micros() + httpFetchDeadline

	numAddrs := uint(0)
	addrs := make([]sys.Addr, maxHTTPAddrs)

	p := s.httpSources
	for len(p) > 0 && s.quit.Load() == 0 && numAddrs < maxHTTPAddrs && sys.Micros() < deadline {
		p2 := strings.IndexByte(p, ' ')
		if p2 < 0 {
			p2 = len(p)
		}

		if p2 != 0 && p2 < 512 {
			url := p[:p2]

			urlAddrs := fetchHTTPList(url, addrs[numAddrs:], &s.quit, deadline)
			numAddrs += urlAddrs

			if debug.Float() != 0 {
				console.Printf("SB: t=%dms    http source %s: %d addresses\n", s.debugElapsedMs(), url, urlAddrs)
			}
		}

		p = p[p2:]
		if len(p) > 0 {
			p = p[1:]
		}
	}

	s.mu.Lock()

	s.httpAddrs = addrs
	s.numHTTPAddrs = numAddrs
	s.httpDone = true

	s.mu.Unlock()
}

func (s *scanner) handlePacket(data []byte, addr *sys.Addr) {
	var newAddr sys.Addr

	if len(data) > 0 && data[0] == 'l' {
		var prev *scannedServer
		for scanned := s.pinging; scanned != nil; scanned = scanned.nextPinging {
			if scanned.info.addr.Equal(addr) {
				s.mu.Lock()

				scanned.info.pingTime = uint32(sys.Micros() - scanned.sendTime)

				s.updated = true

				s.mu.Unlock()

				if prev != nil {
					prev.nextPinging = scanned.nextPinging
				} else {
					s.pinging = scanned.nextPinging
				}

				scanned.nextPinging = nil
				s.numPinging--

				return
			}

			prev = scanned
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
				newAddr = sys.Addr{}
				newAddr.Type = sys.IPv4
				newAddr.V4.IP[0] = data[i+0]
				newAddr.V4.IP[1] = data[i+1]
				newAddr.V4.IP[2] = data[i+2]
				newAddr.V4.IP[3] = data[i+3]
				newAddr.V4.Port = uint16(data[i+4])<<8 | uint16(data[i+5])

				scanned := s.addServer(&newAddr)
				if scanned != nil {
					if s.numScanning < maxConcurrentScans {
						s.sendStatusRequest(scanned)
					} else {
						scanned.nextScanWaiting = s.scanWaiting
						s.scanWaiting = scanned
					}
				}
			}

			s.updated = true

			s.mu.Unlock()

			return
		}
	}

	var prev *scannedServer
	for scanned := s.scanning; scanned != nil; scanned = scanned.nextScanning {
		if scanned.info.addr.Equal(addr) && scanned.info.status == serverRequestSent {
			if !s.debugFirstStatus && debug.Float() != 0 {
				console.Printf("SB: t=%dms    first status reply\n", s.debugElapsedMs())
				s.debugFirstStatus = true
			}

			s.mu.Lock()

			s.updated = true

			s.parseStatusReply(scanned, data)

			s.mu.Unlock()

			if prev != nil {
				prev.nextScanning = scanned.nextScanning
			} else {
				s.scanning = scanned.nextScanning
			}

			scanned.nextScanning = nil
			s.numScanning--

			scanned.nextPingWaiting = s.pingWaiting
			s.pingWaiting = scanned

			return
		}

		prev = scanned
	}
}

func (s *scanner) checkTimeouts() {
	now := sys.Micros()

	var prev *scannedServer
	for scanned := s.scanning; scanned != nil; scanned = scanned.nextScanning {
		if scanned.sendTime+serverTimeout <= now {
			scanned.info.status = serverFailed

			if prev != nil {
				prev.nextScanning = scanned.nextScanning
			} else {
				s.scanning = scanned.nextScanning
			}

			s.numScanning--
		} else {
			prev = scanned
		}
	}

	prev = nil
	for scanned := s.pinging; scanned != nil; scanned = scanned.nextPinging {
		if scanned.sendTime+serverTimeout <= now {
			scanned.info.pingTime = 999999
			scanned.info.status = serverFailed

			if prev != nil {
				prev.nextPinging = scanned.nextPinging
			} else {
				s.pinging = scanned.nextPinging
			}

			s.numPinging--
		} else {
			prev = scanned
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
		s.lookUpMasters()
		s.openSockets()

		if s.httpSources != "" && s.sockets[sys.IPv4] == nil {
			s.sockets[sys.IPv4], _ = sys.NewSocket(sys.IPv4)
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
			r, _ := s.sockets[i].Receive(buf[:], &addr)
			if r == 0 {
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
				scanned := s.addServer(&s.httpAddrs[i])
				if scanned != nil {
					scanned.nextScanWaiting = s.scanWaiting
					s.scanWaiting = scanned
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

	now := sys.Micros()

	for s.status() == scannerScanning && s.numScanning < maxConcurrentScans && s.scanWaiting != nil {
		scanned := s.scanWaiting
		s.sendStatusRequest(scanned)
		s.scanWaiting = scanned.nextScanWaiting
		scanned.nextScanWaiting = nil
	}

	for s.status() == scannerPinging && s.numPinging < maxConcurrentPings && s.pingWaiting != nil && s.lastPingTime+pingInterval <= now {
		scanned := s.pingWaiting
		s.sendPingRequest(scanned)
		s.pingWaiting = scanned.nextPingWaiting
		scanned.nextPingWaiting = nil
	}

	timeout := uint(50000)
	if s.status() == scannerScanning {
		for scanned := s.scanning; scanned != nil; scanned = scanned.nextScanning {
			if scanned.sendTime+serverTimeout >= now && uint(scanned.sendTime+serverTimeout-now) < timeout {
				timeout = uint(scanned.sendTime + serverTimeout - now)
			}
		}
	} else if s.status() == scannerPinging {
		for scanned := s.pinging; scanned != nil; scanned = scanned.nextPinging {
			if scanned.sendTime+serverTimeout >= now && uint(scanned.sendTime+serverTimeout-now) < timeout {
				timeout = uint(scanned.sendTime + serverTimeout - now)
			}
		}

		if s.pingWaiting != nil && s.lastPingTime+pingInterval >= now {
			if uint(s.lastPingTime+pingInterval-now) < timeout {
				timeout = uint(s.lastPingTime + pingInterval - now)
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
}

func newScanner(masters, httpSources string) *scanner {
	numMasters := uint(0)
	p := masters
	for len(p) > 0 {
		p2 := strings.IndexByte(p, ' ')
		if p2 < 0 {
			p2 = len(p)
		}

		if p2 != 0 {
			numMasters++
		}

		p = p[p2:]
		if len(p) > 0 {
			p = p[1:]
		}
	}

	if numMasters == 0 {
		return nil
	}

	if numMasters > 1000 {
		return nil
	}

	sc := &scanner{}

	sc.httpSources = httpSources

	sc.masters = make([]masterServer, numMasters)

	p = masters
	for i := uint(0); i < numMasters; {
		p2 := strings.IndexByte(p, ' ')
		if p2 < 0 {
			p2 = len(p)
		}

		if p2 != 0 {
			sc.masters[i].hostname = p[:p2]
			i++
		}

		p = p[p2:]
		if len(p) > 0 {
			p = p[1:]
		}
	}

	sc.setStatus(scannerScanning)
	sc.numMasters = numMasters
	sc.numValidMasters = numMasters

	sc.thread = make(chan struct{})
	go func() {
		sc.run()
		close(sc.thread)
	}()

	return sc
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

// serverList returns the servers that answered and clears the update flag.
// Past 10000 known servers it returns nothing and leaves numservers alone.
func (s *scanner) serverList(numServers *uint) []*serverInfo {
	var servers []*serverInfo

	s.mu.Lock()

	if s.numServers <= 10000 {
		servers = make([]*serverInfo, 0, s.numServers)

		scanned := s.servers
		for i := uint(0); i < s.numServers; i++ {
			if scanned.info.status == serverDone && scanned.info.hostname != nil && scanned.info.mapName != nil {
				servers = append(servers, &scanned.info)
			}

			scanned = scanned.next
		}

		*numServers = uint(len(servers))

		s.updated = false
	}

	s.mu.Unlock()

	return servers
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
