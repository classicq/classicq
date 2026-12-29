// Copyright (C) 2010 Jürgen Legler
// Copyright (C) 2010 Mark Olsen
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
	"sync"
	"sync/atomic"
	"time"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/netchan"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

type qtvStatus int32

const (
	qtvWaiting qtvStatus = iota
	qtvReplied
	qtvFailed
)

// qtvRequest asks the QTV lookup service for the stream of a server, from
// a goroutine of its own. thread is closed when that ends.
type qtvRequest struct {
	thread chan struct{}
	mu     sync.Mutex

	state atomic.Int32

	result  string
	request string
	server  string

	quit atomic.Int32
}

func (q *qtvRequest) status() qtvStatus {
	return qtvStatus(q.state.Load())
}

// reply returns the stream the service named, false when it named none.
func (q *qtvRequest) reply() (string, bool) {
	ret := ""
	ok := false

	q.mu.Lock()
	if q.status() == qtvReplied {
		ret = q.result
		ok = true
	}
	q.mu.Unlock()

	return ret, ok
}

func (q *qtvRequest) waiting() bool {
	return q.status() == qtvWaiting
}

func (q *qtvRequest) run() {
	var serverAddr sys.Addr

	if !netchan.ResolveAddr(q.server, &serverAddr) {
		console.Printf("QTV: couldn't resolve the server address\n")
	} else {
		socket, err := sys.NewSocket(serverAddr.Type)
		if err != nil {
			console.Printf("QTV: couldn't create a socket: %v\n", err)
		} else {
			socket.Send([]byte(q.request), &serverAddr)

			var buf [128]byte
			var addr sys.Addr
			for q.quit.Load() == 0 {
				socket.Wait(time.Duration(50000) * time.Microsecond)

				if r, _ := socket.Receive(buf[:len(buf)-1], &addr); r > 0 {
					q.mu.Lock()
					q.result = qtext.BufString(buf[:r], 0)
					q.state.Store(int32(qtvReplied))
					q.mu.Unlock()

					break
				}
			}

			socket.Close()
		}
	}

	if q.status() != qtvReplied {
		q.state.Store(int32(qtvFailed))
	}
}

func newQTVRequest(server, request string) *qtvRequest {
	qtvr := &qtvRequest{server: server, request: request}

	qtvr.state.Store(int32(qtvWaiting))

	qtvr.thread = make(chan struct{})
	go func() {
		qtvr.run()
		close(qtvr.thread)
	}()

	return qtvr
}

func (q *qtvRequest) close() {
	q.quit.Store(1)
	<-q.thread
}
