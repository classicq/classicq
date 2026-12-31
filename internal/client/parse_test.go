// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

package client

import (
	"testing"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/netchan"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/render"
	"github.com/classicq/classicq/internal/sound"
	"github.com/classicq/classicq/internal/window"
)

var (
	fuzzRenderer render.Renderer
	fuzzWindow   window.Window
	fuzzMixer    = sound.Mixer{NoDevice: true}
	fuzzMouse    input.Mouse
)

// A server message is data from another machine. Parsing it ends in a host
// error at worst, whatever the bytes are, and never in a panic.
func FuzzServerMessage(f *testing.F) {
	// Every command cut off after its first byte: a read past the end gives
	// -1, and that must not become an index.
	for svc := range 256 {
		f.Add(uint32(0), []byte{byte(svc)})
		f.Add(uint32(protocol.FTEXSupported), []byte{byte(svc)})
	}
	// a block of a download with a negative size
	f.Add(uint32(0), []byte{protocol.SvcDownload, 0xfb, 0xff, 0})
	// a static entity with a negative model index
	f.Add(uint32(protocol.FTEXSupported), []byte{protocol.SvcFTESpawnStatic2, 0, protocol.UMoreBits >> 8,
		protocol.FTEUEvenMore, protocol.FTEU2ModelDbl, 0xfb, 0xff})

	c := new(Client)
	c.Setup(nil, &fuzzRenderer, &fuzzWindow, &fuzzMixer, &fuzzMouse)
	c.initEntities()
	fuzzMixer.Init()

	// The message may start a download, stuff commands and end the game: the
	// files go to a temporary directory, the commands nowhere and the
	// goodbye into a closed socket.
	dir := f.TempDir()
	oldDir, oldError, oldCommand := fs.BaseDir, qerr.OnError, cmd.ServerCommand
	fs.BaseDir = dir
	qerr.OnError = func(string) {}
	cmd.ServerCommand = func() bool { return true }
	ownBuffers := cmd.MainBuffer == nil
	if ownBuffers {
		cmd.InitBuffers()
	}
	netchan.Init()
	f.Cleanup(func() {
		c.Download.cleanupActiveDownload(false)
		netchan.Shutdown()
		if ownBuffers {
			cmd.ShutdownBuffers()
		}
		fs.BaseDir, qerr.OnError, cmd.ServerCommand = oldDir, oldError, oldCommand
	})

	f.Fuzz(func(t *testing.T, extensions uint32, data []byte) {
		if len(data) > len(c.netMessageBuffer) {
			t.Skip()
		}

		// a connection that waits for the server data, with no thread
		// behind it
		conn := &Conn{done: make(chan struct{})}
		close(conn.done)
		conn.state.Store(stateConnected)
		c.clearState()
		c.Download = Download{session: &c.Session}
		c.Session = Session{State: Connected, Conn: conn, Extensions: extensions & protocol.FTEXSupported, GameDirFile: "qw", gameDir: dir + "/qw"}
		c.Session.NetChan.IncomingSequence = 1
		c.Session.NetChan.IncomingAcknowledged = 1

		defer func() {
			if r := recover(); r != nil {
				if _, ok := r.(qerr.Abort); !ok {
					panic(r)
				}
			}
		}()
		c.netMessage.Init(c.netMessageBuffer[:])
		c.netMessage.Size = copy(c.netMessageBuffer[:], data)
		c.parseServerMessage()
	})
}
