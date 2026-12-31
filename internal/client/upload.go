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

	uploadData []byte
	uploadPos  int
	uploadSize int
}

func (u *upload) nextUpload() {
	if u.uploadData == nil {
		return
	}

	r := min(u.uploadSize-u.uploadPos, 768)
	buffer := u.uploadData[u.uploadPos : u.uploadPos+r]

	u.uploadPos += r
	size := u.uploadSize
	if size == 0 {
		size = 1
	}
	percent := u.uploadPos * 100 / size

	chunk := make([]byte, 0, 4+r)
	chunk = append(chunk, protocol.ClcUpload)
	chunk = binary.LittleEndian.AppendUint16(chunk, uint16(r))
	chunk = append(chunk, byte(percent))
	chunk = append(chunk, buffer...)
	u.session.Conn.AppendReliable(chunk)

	console.DPrintf("UPLOAD: %6d: %d written\n", u.uploadPos-r, r)

	if u.uploadPos != u.uploadSize {
		return
	}

	console.Printf("Upload completed\n")

	u.uploadData = nil
	u.uploadPos = 0
	u.uploadSize = 0
}

func (u *upload) uploading() bool {
	return u.uploadData != nil
}

func (u *upload) stopUpload() {
	u.uploadData = nil
}

func (u *upload) startUpload(filename string) {
	if u.session.State < onServer {
		return // gotta be connected
	}

	if u.uploading() {
		u.stopUpload()
	}

	f, size, err := fs.OpenRead(fmt.Sprintf("%s/%s", fs.BaseDir, filename))
	if err != nil {
		return
	}

	console.DPrintf("Upload starting of %d...\n", size)

	u.uploadData = make([]byte, size)
	if n, _ := io.ReadFull(f, u.uploadData); n != size {
		f.Close()
		u.stopUpload()
		return
	}
	f.Close()

	u.uploadSize = size
	u.uploadPos = 0

	u.nextUpload()
}
