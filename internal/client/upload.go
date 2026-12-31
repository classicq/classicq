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

func (c *Client) nextUpload() {
	if c.uploadData == nil {
		return
	}

	r := min(c.uploadSize-c.uploadPos, 768)
	buffer := c.uploadData[c.uploadPos : c.uploadPos+r]

	c.uploadPos += r
	size := c.uploadSize
	if size == 0 {
		size = 1
	}
	percent := c.uploadPos * 100 / size

	chunk := make([]byte, 0, 4+r)
	chunk = append(chunk, protocol.ClcUpload)
	chunk = binary.LittleEndian.AppendUint16(chunk, uint16(r))
	chunk = append(chunk, byte(percent))
	chunk = append(chunk, buffer...)
	c.Session.Conn.AppendReliable(chunk)

	console.DPrintf("UPLOAD: %6d: %d written\n", c.uploadPos-r, r)

	if c.uploadPos != c.uploadSize {
		return
	}

	console.Printf("Upload completed\n")

	c.uploadData = nil
	c.uploadPos = 0
	c.uploadSize = 0
}

func (c *Client) uploading() bool {
	return c.uploadData != nil
}

func (c *Client) stopUpload() {
	c.uploadData = nil
}

func (c *Client) startUpload(filename string) {
	if c.Session.State < onServer {
		return // gotta be connected
	}

	if c.uploading() {
		c.stopUpload()
	}

	f, size, err := fs.OpenRead(fmt.Sprintf("%s/%s", fs.BaseDir, filename))
	if err != nil {
		return
	}

	console.DPrintf("Upload starting of %d...\n", size)

	c.uploadData = make([]byte, size)
	if n, _ := io.ReadFull(f, c.uploadData); n != size {
		f.Close()
		c.stopUpload()
		return
	}
	f.Close()

	c.uploadSize = size
	c.uploadPos = 0

	c.nextUpload()
}
