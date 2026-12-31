// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

package client

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// Returns true if the file exists, otherwise it attempts to start a download
// from the server.
func (c *Client) checkOrDownloadFile(filename string) bool {
	if strings.Contains(filename, "..") {
		console.Printf("Refusing to download a path with ..\n")
		return true
	}

	if fs.Exists(filename) {
		// it exists, no need to download
		return true
	}

	// ZOID - can't download when recording
	if c.Session.demoRecording {
		console.Printf("Unable to download %s in record mode.\n", c.Session.DownloadName)
		return true
	}
	// ZOID - can't download when playback
	if c.Session.DemoPlayback {
		return true
	}

	c.Session.DownloadName = filename
	console.Printf("Downloading %s...\n", c.Session.DownloadName)
	c.Session.DownloadRate = 0
	c.Session.downloadStartTime = sys.Seconds()

	// download to a temp name, and only rename to the real name when done,
	// so if interrupted a runt file wont be left
	c.Session.downloadTempName = qtext.TruncateStripExt(c.Session.DownloadName, qtext.MaxOSPath) + ".tmp"

	buf := fmt.Sprintf("%cdownload %s", protocol.ClcStringCmd, c.Session.DownloadName)
	if len(buf) < 1500 {
		c.Session.Conn.AppendReliable(append([]byte(buf), 0))
		c.Session.downloadNumber++
		return false
	}
	return true
}

func (c *Client) downloadPath(name string) string {
	if !strings.HasPrefix(name, "skins/") {
		return c.Session.gameDir + "/" + name
	}
	return "qw/" + name
}

func (c *Client) openDownloadFile() bool {
	name := qtext.Truncate(c.downloadPath(c.Session.downloadTempName), 1024)
	fs.CreatePath(name)
	f, err := os.Create(name)
	if err == nil {
		c.Session.Download = f
		return true
	}
	console.ErrorPrintf("Failed to open output file \"%s\" for writing.\n", name)
	return false
}

// Close download: rename .tmp on completion, else delete.
func (c *Client) cleanupActiveDownload(completed bool) {
	if c.Session.Download == nil {
		return
	}
	c.Session.Download.Close()
	c.Session.Download = nil

	oldn := qtext.Truncate(c.downloadPath(c.Session.downloadTempName), qtext.MaxOSPath)

	if completed {
		if c.Session.downloadTempName != c.Session.DownloadName {
			newn := qtext.Truncate(c.downloadPath(c.Session.DownloadName), qtext.MaxOSPath)
			if sys.Rename(oldn, newn) != nil {
				console.Printf("failed to rename.\n")
			}
		}
	} else {
		os.Remove(oldn)
	}
	c.Session.DownloadPercent = 0
}

func (c *Client) finishDownloadFile() {
	c.cleanupActiveDownload(true)
	c.requestNextDownload()
}

const (
	chunkSize = 1024
	maxChunks = 1024 // must be a power of two
)

func (c *Client) nextChunkToRequest() int {
	totalBlocks := (c.chunkedSize + chunkSize - 1) / chunkSize
	for range maxChunks {
		c.chunkedBlockCycle++
		b := (c.chunkedBlockCycle & (maxChunks - 1)) + c.chunkedFirstBlock
		if b >= totalBlocks {
			continue
		}
		if c.chunkedReceived[b&(maxChunks-1)] == 0 {
			return b
		}
	}
	return -1
}

func (c *Client) sendChunkRequest(chunkNum int) {
	if c.Session.Conn == nil {
		return
	}
	buf := fmt.Sprintf("%cnextdl %d %d %d", protocol.ClcStringCmd, chunkNum, c.Session.DownloadPercent, c.chunkedDownloadNumber)
	if len(buf) < 64 {
		if chunkNum < 0 {
			c.Session.Conn.AppendReliable(append([]byte(buf), 0))
		} else {
			c.Session.Conn.appendUnreliable(append([]byte(buf), 0))
		}
	}
}

func (c *Client) sendChunkedDownloadRequests() {
	const chunksPerTick = 30 // matches mvdsv sv_downloadchunksperframe cap

	if c.Session.Download == nil {
		return
	}
	if c.Session.Extensions&protocol.FTEXChunkedDownloads == 0 {
		return
	}

	if c.Session.Conn != nil {
		now := sys.Seconds()
		interval := float64(c.Session.Conn.frameTime()) / 1000000.0
		if now-c.chunkedLastPushTime < interval {
			return
		}
		c.chunkedLastPushTime = now
	}

	for range chunksPerTick {
		i := c.nextChunkToRequest()
		if i < 0 {
			c.sendChunkRequest(-1)
			c.Session.DownloadPercent = 100
			c.finishDownloadFile()
			return
		}
		c.sendChunkRequest(i)
	}
}

func (c *Client) chunkedDownloadHeader(fileSize int, filename string) {
	if c.Session.Download != nil {
		if fileSize != -3 {
			console.Printf("cls.download shouldn't have been set\n")
		}
		c.Session.Download.Close()
		c.Session.Download = nil
		c.Session.DownloadPercent = 0
	}

	if c.Session.DemoPlayback {
		return
	}

	if fileSize < 0 {
		switch fileSize {
		case -3:
			console.DPrintf("Server cancelled download of \"%s\"\n", filename)
		case -2:
			console.Printf("Server refused upload of \"%s\"\n", filename)
		default:
			console.Printf("\"%s\" not found on server\n", filename)
		}
		c.requestNextDownload()
		return
	}

	if !c.openDownloadFile() {
		c.requestNextDownload()
		return
	}

	c.Session.DownloadPercent = 0
	c.chunkedDownloadNumber++
	c.chunkedSize = fileSize
	c.chunkedReceivedBytes = 0
	c.chunkedFirstBlock = 0
	c.chunkedBlockCycle = -1 // first request asks for block 0
	c.chunkedReceived = [maxChunks]int{}
}

func (c *Client) chunkedDownloadData(chunkNum int) {
	var data [chunkSize]byte

	c.netMessage.ReadBytes(data[:])

	if c.Session.Download == nil || c.Session.DemoPlayback {
		return
	}
	if chunkNum < c.chunkedFirstBlock {
		return
	}
	if chunkNum-c.chunkedFirstBlock >= maxChunks {
		return
	}
	if int64(chunkNum)*chunkSize >= int64(c.chunkedSize) {
		return
	}
	if c.chunkedReceived[chunkNum&(maxChunks-1)] != 0 {
		return
	}

	c.chunkedReceivedBytes += chunkSize
	c.chunkedReceived[chunkNum&(maxChunks-1)] = 1
	for c.chunkedReceived[c.chunkedFirstBlock&(maxChunks-1)] != 0 {
		c.chunkedReceived[c.chunkedFirstBlock&(maxChunks-1)] = 0
		c.chunkedFirstBlock++
	}

	c.Session.Download.Seek(int64(chunkNum)*chunkSize, io.SeekStart)
	if c.chunkedSize-chunkNum*chunkSize < chunkSize {
		c.Session.Download.Write(data[:c.chunkedSize-chunkNum*chunkSize])
	} else {
		c.Session.Download.Write(data[:])
	}

	if c.chunkedSize > 0 {
		// 64-bit math to avoid int32 wrap on files >21 MB
		c.Session.DownloadPercent = int((int64(c.chunkedReceivedBytes) * 100) / int64(c.chunkedSize))
	}
	elapsed := sys.Seconds() - c.Session.downloadStartTime
	if elapsed > 0 {
		c.Session.DownloadRate = int(float64(c.chunkedReceivedBytes) / 1024.0 / elapsed)
	}
}

func (c *Client) parseChunkedDownload() {
	chunkNum := c.netMessage.ReadInt32()
	if chunkNum < 0 {
		fileSize := c.netMessage.ReadInt32()
		filename := c.netMessage.ReadString()
		c.chunkedDownloadHeader(fileSize, filename)
		return
	}
	c.chunkedDownloadData(chunkNum)
}

// OOB chunks (mvdsv burst format)
func (c *Client) parseChunkedDownloadOOB() {
	if c.netMessage.ReadPos+4 > c.netMessage.Size {
		return
	}
	number := c.netMessage.ReadInt32()
	if number != c.chunkedDownloadNumber {
		console.DPrintf("Dropping stale OOB chunk (dlnum %d vs %d)\n", number, c.chunkedDownloadNumber)
		return
	}
	if c.netMessage.ReadPos+1 > c.netMessage.Size {
		return
	}
	if c.netMessage.ReadUint8() != protocol.SvcDownload {
		return
	}
	c.parseChunkedDownload()
}

func (c *Client) parseQWDownload() {
	// read the data
	size := c.netMessage.ReadInt16()
	percent := c.netMessage.ReadUint8()

	if c.Session.DemoPlayback {
		if size > 0 {
			c.netMessage.ReadPos += size
		}
		return // not in demo playback
	}

	if size == -1 {
		console.Printf("File not found.\n")
		if c.Session.Download != nil {
			console.Printf("cls.download shouldn't have been set\n")
			c.Session.Download.Close()
			c.Session.Download = nil
		}
		c.requestNextDownload()
		return
	}

	if size < 0 || c.netMessage.ReadPos+size > c.netMessage.Size {
		qerr.Errorf("svc_download with a bad size %d", size)
	}

	// open the file if not opened yet
	if c.Session.Download == nil {
		if !c.openDownloadFile() {
			c.netMessage.ReadPos += size
			console.Printf("Failed to open %s\n", c.Session.downloadTempName)
			c.requestNextDownload()
			return
		}
	}

	c.Session.Download.Write(c.netMessage.Data[c.netMessage.ReadPos : c.netMessage.ReadPos+size])
	c.netMessage.ReadPos += size

	elapsed := sys.Seconds() - c.Session.downloadStartTime
	bytes, _ := c.Session.Download.Seek(0, io.SeekCurrent)
	if elapsed > 0 && bytes > 0 {
		c.Session.DownloadRate = int(float64(bytes) / 1024.0 / elapsed)
	}

	if percent != 100 {
		// request next block
		c.Session.DownloadPercent = percent
		buf := fmt.Sprintf("%cnextdl", protocol.ClcStringCmd)
		if len(buf) < 128 {
			c.Session.Conn.AppendReliable(append([]byte(buf), 0))
		}
	} else {
		c.finishDownloadFile()
	}
}

func (c *Client) parseDownload() {
	if c.Session.Extensions&protocol.FTEXChunkedDownloads != 0 {
		c.parseChunkedDownload()
	} else {
		c.parseQWDownload()
	}
}
