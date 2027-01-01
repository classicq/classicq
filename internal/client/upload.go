// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

package client

import (
	"encoding/binary"
	"fmt"
	"io"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/protocol"
)

type upload struct {
	session *Session

	data []byte
	pos  int
	size int
}

func (u *upload) next() {
	if u.data == nil {
		return
	}

	r := min(u.size-u.pos, 768)
	buffer := u.data[u.pos : u.pos+r]

	u.pos += r
	size := u.size
	if size == 0 {
		size = 1
	}
	percent := u.pos * 100 / size

	chunk := make([]byte, 0, 4+r)
	chunk = append(chunk, protocol.ClcUpload)
	chunk = binary.LittleEndian.AppendUint16(chunk, uint16(r))
	chunk = append(chunk, byte(percent))
	chunk = append(chunk, buffer...)
	u.session.Conn.appendReliable(chunk)

	console.DPrintf("UPLOAD: %6d: %d written\n", u.pos-r, r)

	if u.pos != u.size {
		return
	}

	console.Printf("Upload completed\n")

	u.data = nil
	u.pos = 0
	u.size = 0
}

func (u *upload) active() bool {
	return u.data != nil
}

func (u *upload) stop() {
	u.data = nil
}

func (u *upload) start(filename string) {
	if u.session.State < onServer {
		return // gotta be connected
	}

	if u.active() {
		u.stop()
	}

	f, size, err := fs.OpenRead(fmt.Sprintf("%s/%s", fs.BaseDir, filename))
	if err != nil {
		return
	}

	console.DPrintf("Upload starting of %d...\n", size)

	u.data = make([]byte, size)
	if n, _ := io.ReadFull(f, u.data); n != size {
		f.Close()
		u.stop()
		return
	}
	f.Close()

	u.size = size
	u.pos = 0

	u.next()
}
