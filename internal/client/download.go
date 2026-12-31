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
	session *Session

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
func (d *Download) checkOrDownloadFile(filename string) bool {
	if strings.Contains(filename, "..") {
		console.Printf("Refusing to download a path with ..\n")
		return true
	}

	if fs.Exists(filename) {
		// it exists, no need to download
		return true
	}

	// ZOID - can't download when recording
	if d.session.demoRecording {
		console.Printf("Unable to download %s in record mode.\n", d.DownloadName)
		return true
	}
	// ZOID - can't download when playback
	if d.session.DemoPlayback {
		return true
	}

	d.DownloadName = filename
	console.Printf("Downloading %s...\n", d.DownloadName)
	d.DownloadRate = 0
	d.downloadStartTime = sys.Seconds()

	// download to a temp name, and only rename to the real name when done,
	// so if interrupted a runt file wont be left
	d.downloadTempName = qtext.TruncateStripExt(d.DownloadName, qtext.MaxOSPath) + ".tmp"

	buf := fmt.Sprintf("%cdownload %s", protocol.ClcStringCmd, d.DownloadName)
	if len(buf) < 1500 {
		d.session.Conn.AppendReliable(append([]byte(buf), 0))
		d.downloadNumber++
		return false
	}
	return true
}

func (d *Download) downloadPath(name string) string {
	if !strings.HasPrefix(name, "skins/") {
		return d.session.gameDir + "/" + name
	}
	return "qw/" + name
}

func (d *Download) openDownloadFile() bool {
	name := qtext.Truncate(d.downloadPath(d.downloadTempName), 1024)
	fs.CreatePath(name)
	f, err := os.Create(name)
	if err == nil {
		d.Download = f
		return true
	}
	console.ErrorPrintf("Failed to open output file \"%s\" for writing.\n", name)
	return false
}

// Close download: rename .tmp on completion, else delete.
func (d *Download) cleanupActiveDownload(completed bool) {
	if d.Download == nil {
		return
	}
	d.Download.Close()
	d.Download = nil

	oldn := qtext.Truncate(d.downloadPath(d.downloadTempName), qtext.MaxOSPath)

	if completed {
		if d.downloadTempName != d.DownloadName {
			newn := qtext.Truncate(d.downloadPath(d.DownloadName), qtext.MaxOSPath)
			if sys.Rename(oldn, newn) != nil {
				console.Printf("failed to rename.\n")
			}
		}
	} else {
		os.Remove(oldn)
	}
	d.DownloadPercent = 0
}

const (
	chunkSize = 1024
	maxChunks = 1024 // must be a power of two
)

func (d *Download) nextChunkToRequest() int {
	totalBlocks := (d.chunkedSize + chunkSize - 1) / chunkSize
	for range maxChunks {
		d.chunkedBlockCycle++
		b := (d.chunkedBlockCycle & (maxChunks - 1)) + d.chunkedFirstBlock
		if b >= totalBlocks {
			continue
		}
		if d.chunkedReceived[b&(maxChunks-1)] == 0 {
			return b
		}
	}
	return -1
}

func (d *Download) sendChunkRequest(chunkNum int) {
	if d.session.Conn == nil {
		return
	}
	buf := fmt.Sprintf("%cnextdl %d %d %d", protocol.ClcStringCmd, chunkNum, d.DownloadPercent, d.chunkedDownloadNumber)
	if len(buf) < 64 {
		if chunkNum < 0 {
			d.session.Conn.AppendReliable(append([]byte(buf), 0))
		} else {
			d.session.Conn.appendUnreliable(append([]byte(buf), 0))
		}
	}
}

// sendChunkedDownloadRequests asks for the next chunks of the file and
// reports whether that was the end of it.
func (d *Download) sendChunkedDownloadRequests() bool {
	const chunksPerTick = 30 // matches mvdsv sv_downloadchunksperframe cap

	if d.Download == nil {
		return false
	}
	if d.session.Extensions&protocol.FTEXChunkedDownloads == 0 {
		return false
	}

	if d.session.Conn != nil {
		now := sys.Seconds()
		interval := float64(d.session.Conn.frameTime()) / 1000000.0
		if now-d.chunkedLastPushTime < interval {
			return false
		}
		d.chunkedLastPushTime = now
	}

	for range chunksPerTick {
		i := d.nextChunkToRequest()
		if i < 0 {
			d.sendChunkRequest(-1)
			d.DownloadPercent = 100
			d.cleanupActiveDownload(true)
			return true
		}
		d.sendChunkRequest(i)
	}
	return false
}

func (d *Download) chunkedDownloadHeader(fileSize int, filename string) bool {
	if d.Download != nil {
		if fileSize != -3 {
			console.Printf("cls.download shouldn't have been set\n")
		}
		d.Download.Close()
		d.Download = nil
		d.DownloadPercent = 0
	}

	if d.session.DemoPlayback {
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

	if !d.openDownloadFile() {
		return true
	}

	d.DownloadPercent = 0
	d.chunkedDownloadNumber++
	d.chunkedSize = fileSize
	d.chunkedReceivedBytes = 0
	d.chunkedFirstBlock = 0
	d.chunkedBlockCycle = -1 // first request asks for block 0
	d.chunkedReceived = [maxChunks]int{}
	return false
}

func (d *Download) chunkedDownloadData(msg *protocol.Buffer, chunkNum int) {
	var data [chunkSize]byte

	msg.ReadBytes(data[:])

	if d.Download == nil || d.session.DemoPlayback {
		return
	}
	if chunkNum < d.chunkedFirstBlock {
		return
	}
	if chunkNum-d.chunkedFirstBlock >= maxChunks {
		return
	}
	if int64(chunkNum)*chunkSize >= int64(d.chunkedSize) {
		return
	}
	if d.chunkedReceived[chunkNum&(maxChunks-1)] != 0 {
		return
	}

	d.chunkedReceivedBytes += chunkSize
	d.chunkedReceived[chunkNum&(maxChunks-1)] = 1
	for d.chunkedReceived[d.chunkedFirstBlock&(maxChunks-1)] != 0 {
		d.chunkedReceived[d.chunkedFirstBlock&(maxChunks-1)] = 0
		d.chunkedFirstBlock++
	}

	d.Download.Seek(int64(chunkNum)*chunkSize, io.SeekStart)
	if d.chunkedSize-chunkNum*chunkSize < chunkSize {
		d.Download.Write(data[:d.chunkedSize-chunkNum*chunkSize])
	} else {
		d.Download.Write(data[:])
	}

	if d.chunkedSize > 0 {
		// 64-bit math to avoid int32 wrap on files >21 MB
		d.DownloadPercent = int((int64(d.chunkedReceivedBytes) * 100) / int64(d.chunkedSize))
	}
	elapsed := sys.Seconds() - d.downloadStartTime
	if elapsed > 0 {
		d.DownloadRate = int(float64(d.chunkedReceivedBytes) / 1024.0 / elapsed)
	}
}

func (d *Download) parseChunkedDownload(msg *protocol.Buffer) bool {
	chunkNum := msg.ReadInt32()
	if chunkNum < 0 {
		fileSize := msg.ReadInt32()
		filename := msg.ReadString()
		return d.chunkedDownloadHeader(fileSize, filename)
	}
	d.chunkedDownloadData(msg, chunkNum)
	return false
}

// OOB chunks (mvdsv burst format)
func (d *Download) parseChunkedDownloadOOB(msg *protocol.Buffer) bool {
	if msg.ReadPos+4 > msg.Size {
		return false
	}
	number := msg.ReadInt32()
	if number != d.chunkedDownloadNumber {
		console.DPrintf("Dropping stale OOB chunk (dlnum %d vs %d)\n", number, d.chunkedDownloadNumber)
		return false
	}
	if msg.ReadPos+1 > msg.Size {
		return false
	}
	if msg.ReadUint8() != protocol.SvcDownload {
		return false
	}
	return d.parseChunkedDownload(msg)
}

func (d *Download) parseQWDownload(msg *protocol.Buffer) bool {
	// read the data
	size := msg.ReadInt16()
	percent := msg.ReadUint8()

	if d.session.DemoPlayback {
		if size > 0 {
			msg.ReadPos += size
		}
		return false // not in demo playback
	}

	if size == -1 {
		console.Printf("File not found.\n")
		if d.Download != nil {
			console.Printf("cls.download shouldn't have been set\n")
			d.Download.Close()
			d.Download = nil
		}
		return true
	}

	if size < 0 || msg.ReadPos+size > msg.Size {
		qerr.Errorf("svc_download with a bad size %d", size)
	}

	// open the file if not opened yet
	if d.Download == nil {
		if !d.openDownloadFile() {
			msg.ReadPos += size
			console.Printf("Failed to open %s\n", d.downloadTempName)
			return true
		}
	}

	d.Download.Write(msg.Data[msg.ReadPos : msg.ReadPos+size])
	msg.ReadPos += size

	elapsed := sys.Seconds() - d.downloadStartTime
	bytes, _ := d.Download.Seek(0, io.SeekCurrent)
	if elapsed > 0 && bytes > 0 {
		d.DownloadRate = int(float64(bytes) / 1024.0 / elapsed)
	}

	if percent != 100 {
		// request next block
		d.DownloadPercent = percent
		buf := fmt.Sprintf("%cnextdl", protocol.ClcStringCmd)
		if len(buf) < 128 {
			d.session.Conn.AppendReliable(append([]byte(buf), 0))
		}
		return false
	}
	d.cleanupActiveDownload(true)
	return true
}

// parseDownload reads a download message. It reports whether the file is
// over, received or not, and the next one can be asked for.
func (d *Download) parseDownload(msg *protocol.Buffer) bool {
	if d.session.Extensions&protocol.FTEXChunkedDownloads != 0 {
		return d.parseChunkedDownload(msg)
	}
	return d.parseQWDownload(msg)
}
