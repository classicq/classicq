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

type downloadType int // download type

const (
	downloadNone downloadType = iota
	downloadModel
	downloadSound
	downloadSingle
)

// Download is the transfer of a file from the server and the place in the
// list of files being checked.
type Download struct {
	Download          *os.File // file transfer from server
	downloadTempName  string
	DownloadName      string
	downloadNumber    int
	downloadType      downloadType
	DownloadPercent   int
	DownloadRate      int // KB/s, average since the download started
	downloadStartTime float64

	chunkedDownloadNumber int // bumped per file header, never reset
	chunkedSize           int
	chunkedReceivedBytes  int
	chunkedFirstBlock     int
	chunkedBlockCycle     int
	chunkedLastPushTime   float64
	chunkedReceived       [maxChunks]int
}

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
		console.Printf("Unable to download %s in record mode.\n", c.Download.DownloadName)
		return true
	}
	// ZOID - can't download when playback
	if c.Session.DemoPlayback {
		return true
	}

	c.Download.DownloadName = filename
	console.Printf("Downloading %s...\n", c.Download.DownloadName)
	c.Download.DownloadRate = 0
	c.Download.downloadStartTime = sys.Seconds()

	// download to a temp name, and only rename to the real name when done,
	// so if interrupted a runt file wont be left
	c.Download.downloadTempName = qtext.TruncateStripExt(c.Download.DownloadName, qtext.MaxOSPath) + ".tmp"

	buf := fmt.Sprintf("%cdownload %s", protocol.ClcStringCmd, c.Download.DownloadName)
	if len(buf) < 1500 {
		c.Session.Conn.AppendReliable(append([]byte(buf), 0))
		c.Download.downloadNumber++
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
	name := qtext.Truncate(c.downloadPath(c.Download.downloadTempName), 1024)
	fs.CreatePath(name)
	f, err := os.Create(name)
	if err == nil {
		c.Download.Download = f
		return true
	}
	console.ErrorPrintf("Failed to open output file \"%s\" for writing.\n", name)
	return false
}

// Close download: rename .tmp on completion, else delete.
func (c *Client) cleanupActiveDownload(completed bool) {
	if c.Download.Download == nil {
		return
	}
	c.Download.Download.Close()
	c.Download.Download = nil

	oldn := qtext.Truncate(c.downloadPath(c.Download.downloadTempName), qtext.MaxOSPath)

	if completed {
		if c.Download.downloadTempName != c.Download.DownloadName {
			newn := qtext.Truncate(c.downloadPath(c.Download.DownloadName), qtext.MaxOSPath)
			if sys.Rename(oldn, newn) != nil {
				console.Printf("failed to rename.\n")
			}
		}
	} else {
		os.Remove(oldn)
	}
	c.Download.DownloadPercent = 0
}

const (
	chunkSize = 1024
	maxChunks = 1024 // must be a power of two
)

func (c *Client) nextChunkToRequest() int {
	totalBlocks := (c.Download.chunkedSize + chunkSize - 1) / chunkSize
	for range maxChunks {
		c.Download.chunkedBlockCycle++
		b := (c.Download.chunkedBlockCycle & (maxChunks - 1)) + c.Download.chunkedFirstBlock
		if b >= totalBlocks {
			continue
		}
		if c.Download.chunkedReceived[b&(maxChunks-1)] == 0 {
			return b
		}
	}
	return -1
}

func (c *Client) sendChunkRequest(chunkNum int) {
	if c.Session.Conn == nil {
		return
	}
	buf := fmt.Sprintf("%cnextdl %d %d %d", protocol.ClcStringCmd, chunkNum, c.Download.DownloadPercent, c.Download.chunkedDownloadNumber)
	if len(buf) < 64 {
		if chunkNum < 0 {
			c.Session.Conn.AppendReliable(append([]byte(buf), 0))
		} else {
			c.Session.Conn.appendUnreliable(append([]byte(buf), 0))
		}
	}
}

// sendChunkedDownloadRequests asks for the next chunks of the file and
// reports whether that was the end of it.
func (c *Client) sendChunkedDownloadRequests() bool {
	const chunksPerTick = 30 // matches mvdsv sv_downloadchunksperframe cap

	if c.Download.Download == nil {
		return false
	}
	if c.Session.Extensions&protocol.FTEXChunkedDownloads == 0 {
		return false
	}

	if c.Session.Conn != nil {
		now := sys.Seconds()
		interval := float64(c.Session.Conn.frameTime()) / 1000000.0
		if now-c.Download.chunkedLastPushTime < interval {
			return false
		}
		c.Download.chunkedLastPushTime = now
	}

	for range chunksPerTick {
		i := c.nextChunkToRequest()
		if i < 0 {
			c.sendChunkRequest(-1)
			c.Download.DownloadPercent = 100
			c.cleanupActiveDownload(true)
			return true
		}
		c.sendChunkRequest(i)
	}
	return false
}

func (c *Client) chunkedDownloadHeader(fileSize int, filename string) bool {
	if c.Download.Download != nil {
		if fileSize != -3 {
			console.Printf("cls.download shouldn't have been set\n")
		}
		c.Download.Download.Close()
		c.Download.Download = nil
		c.Download.DownloadPercent = 0
	}

	if c.Session.DemoPlayback {
		return false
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
		return true
	}

	if !c.openDownloadFile() {
		return true
	}

	c.Download.DownloadPercent = 0
	c.Download.chunkedDownloadNumber++
	c.Download.chunkedSize = fileSize
	c.Download.chunkedReceivedBytes = 0
	c.Download.chunkedFirstBlock = 0
	c.Download.chunkedBlockCycle = -1 // first request asks for block 0
	c.Download.chunkedReceived = [maxChunks]int{}
	return false
}

func (c *Client) chunkedDownloadData(msg *protocol.Buffer, chunkNum int) {
	var data [chunkSize]byte

	msg.ReadBytes(data[:])

	if c.Download.Download == nil || c.Session.DemoPlayback {
		return
	}
	if chunkNum < c.Download.chunkedFirstBlock {
		return
	}
	if chunkNum-c.Download.chunkedFirstBlock >= maxChunks {
		return
	}
	if int64(chunkNum)*chunkSize >= int64(c.Download.chunkedSize) {
		return
	}
	if c.Download.chunkedReceived[chunkNum&(maxChunks-1)] != 0 {
		return
	}

	c.Download.chunkedReceivedBytes += chunkSize
	c.Download.chunkedReceived[chunkNum&(maxChunks-1)] = 1
	for c.Download.chunkedReceived[c.Download.chunkedFirstBlock&(maxChunks-1)] != 0 {
		c.Download.chunkedReceived[c.Download.chunkedFirstBlock&(maxChunks-1)] = 0
		c.Download.chunkedFirstBlock++
	}

	c.Download.Download.Seek(int64(chunkNum)*chunkSize, io.SeekStart)
	if c.Download.chunkedSize-chunkNum*chunkSize < chunkSize {
		c.Download.Download.Write(data[:c.Download.chunkedSize-chunkNum*chunkSize])
	} else {
		c.Download.Download.Write(data[:])
	}

	if c.Download.chunkedSize > 0 {
		// 64-bit math to avoid int32 wrap on files >21 MB
		c.Download.DownloadPercent = int((int64(c.Download.chunkedReceivedBytes) * 100) / int64(c.Download.chunkedSize))
	}
	elapsed := sys.Seconds() - c.Download.downloadStartTime
	if elapsed > 0 {
		c.Download.DownloadRate = int(float64(c.Download.chunkedReceivedBytes) / 1024.0 / elapsed)
	}
}

func (c *Client) parseChunkedDownload(msg *protocol.Buffer) bool {
	chunkNum := msg.ReadInt32()
	if chunkNum < 0 {
		fileSize := msg.ReadInt32()
		filename := msg.ReadString()
		return c.chunkedDownloadHeader(fileSize, filename)
	}
	c.chunkedDownloadData(msg, chunkNum)
	return false
}

// OOB chunks (mvdsv burst format)
func (c *Client) parseChunkedDownloadOOB(msg *protocol.Buffer) bool {
	if msg.ReadPos+4 > msg.Size {
		return false
	}
	number := msg.ReadInt32()
	if number != c.Download.chunkedDownloadNumber {
		console.DPrintf("Dropping stale OOB chunk (dlnum %d vs %d)\n", number, c.Download.chunkedDownloadNumber)
		return false
	}
	if msg.ReadPos+1 > msg.Size {
		return false
	}
	if msg.ReadUint8() != protocol.SvcDownload {
		return false
	}
	return c.parseChunkedDownload(msg)
}

func (c *Client) parseQWDownload(msg *protocol.Buffer) bool {
	// read the data
	size := msg.ReadInt16()
	percent := msg.ReadUint8()

	if c.Session.DemoPlayback {
		if size > 0 {
			msg.ReadPos += size
		}
		return false // not in demo playback
	}

	if size == -1 {
		console.Printf("File not found.\n")
		if c.Download.Download != nil {
			console.Printf("cls.download shouldn't have been set\n")
			c.Download.Download.Close()
			c.Download.Download = nil
		}
		return true
	}

	if size < 0 || msg.ReadPos+size > msg.Size {
		qerr.Errorf("svc_download with a bad size %d", size)
	}

	// open the file if not opened yet
	if c.Download.Download == nil {
		if !c.openDownloadFile() {
			msg.ReadPos += size
			console.Printf("Failed to open %s\n", c.Download.downloadTempName)
			return true
		}
	}

	c.Download.Download.Write(msg.Data[msg.ReadPos : msg.ReadPos+size])
	msg.ReadPos += size

	elapsed := sys.Seconds() - c.Download.downloadStartTime
	bytes, _ := c.Download.Download.Seek(0, io.SeekCurrent)
	if elapsed > 0 && bytes > 0 {
		c.Download.DownloadRate = int(float64(bytes) / 1024.0 / elapsed)
	}

	if percent != 100 {
		// request next block
		c.Download.DownloadPercent = percent
		buf := fmt.Sprintf("%cnextdl", protocol.ClcStringCmd)
		if len(buf) < 128 {
			c.Session.Conn.AppendReliable(append([]byte(buf), 0))
		}
		return false
	}
	c.cleanupActiveDownload(true)
	return true
}

// parseDownload reads a download message. It reports whether the file is
// over, received or not, and the next one can be asked for.
func (c *Client) parseDownload(msg *protocol.Buffer) bool {
	if c.Session.Extensions&protocol.FTEXChunkedDownloads != 0 {
		return c.parseChunkedDownload(msg)
	}
	return c.parseQWDownload(msg)
}
