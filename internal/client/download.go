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

type downloadKind int

const (
	downloadNone downloadKind = iota
	downloadModel
	downloadSound
	downloadSingle
)

// Download gets the files the client lacks from the server, one at a time.
type Download struct {
	session *Session

	File      *os.File // nil when no file is on its way
	Name      string
	tempName  string
	Percent   int
	Rate      int // KB/s, average since the download started
	startTime float64

	// the list being checked for missing files and the place in it
	kind  downloadKind
	index int

	// chunked downloads
	chunkedNumber        int // bumped per file header, never reset
	chunkedSize          int
	chunkedReceivedBytes int
	chunkedFirstBlock    int
	chunkedBlockCycle    int
	chunkedLastPushTime  float64
	chunkedReceived      [maxChunks]int
}

// Returns true if the file exists, otherwise it attempts to start a download
// from the server.
func (d *Download) check(filename string) bool {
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
		console.Printf("Unable to download %s in record mode.\n", d.Name)
		return true
	}
	// ZOID - can't download when playback
	if d.session.DemoPlayback {
		return true
	}

	d.Name = filename
	console.Printf("Downloading %s...\n", d.Name)
	d.Rate = 0
	d.startTime = sys.Seconds()

	// download to a temp name, and only rename to the real name when done,
	// so if interrupted a runt file wont be left
	d.tempName = qtext.TruncateStripExt(d.Name, qtext.MaxOSPath) + ".tmp"

	buf := fmt.Sprintf("%cdownload %s", protocol.ClcStringCmd, d.Name)
	if len(buf) < 1500 {
		d.session.Conn.AppendReliable(append([]byte(buf), 0))
		d.index++
		return false
	}
	return true
}

func (d *Download) path(name string) string {
	if !strings.HasPrefix(name, "skins/") {
		return d.session.gameDir + "/" + name
	}
	return "qw/" + name
}

func (d *Download) open() bool {
	name := qtext.Truncate(d.path(d.tempName), 1024)
	fs.CreatePath(name)
	f, err := os.Create(name)
	if err == nil {
		d.File = f
		return true
	}
	console.ErrorPrintf("Failed to open output file \"%s\" for writing.\n", name)
	return false
}

// Close download: rename .tmp on completion, else delete.
func (d *Download) close(completed bool) {
	if d.File == nil {
		return
	}
	d.File.Close()
	d.File = nil

	oldn := qtext.Truncate(d.path(d.tempName), qtext.MaxOSPath)

	if completed {
		if d.tempName != d.Name {
			newn := qtext.Truncate(d.path(d.Name), qtext.MaxOSPath)
			if sys.Rename(oldn, newn) != nil {
				console.Printf("failed to rename.\n")
			}
		}
	} else {
		os.Remove(oldn)
	}
	d.Percent = 0
}

const (
	chunkSize = 1024
	maxChunks = 1024 // must be a power of two
)

func (d *Download) nextChunk() int {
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

func (d *Download) requestChunk(chunkNum int) {
	if d.session.Conn == nil {
		return
	}
	buf := fmt.Sprintf("%cnextdl %d %d %d", protocol.ClcStringCmd, chunkNum, d.Percent, d.chunkedNumber)
	if len(buf) < 64 {
		if chunkNum < 0 {
			d.session.Conn.AppendReliable(append([]byte(buf), 0))
		} else {
			d.session.Conn.appendUnreliable(append([]byte(buf), 0))
		}
	}
}

// requestChunks asks for the next chunks of the file and reports whether
// that was the end of it.
func (d *Download) requestChunks() bool {
	const chunksPerTick = 30 // matches mvdsv sv_downloadchunksperframe cap

	if d.File == nil {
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
		i := d.nextChunk()
		if i < 0 {
			d.requestChunk(-1)
			d.Percent = 100
			d.close(true)
			return true
		}
		d.requestChunk(i)
	}
	return false
}

func (d *Download) chunkedHeader(fileSize int, filename string) bool {
	if d.File != nil {
		if fileSize != -3 {
			console.Printf("cls.download shouldn't have been set\n")
		}
		d.File.Close()
		d.File = nil
		d.Percent = 0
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

	if !d.open() {
		return true
	}

	d.Percent = 0
	d.chunkedNumber++
	d.chunkedSize = fileSize
	d.chunkedReceivedBytes = 0
	d.chunkedFirstBlock = 0
	d.chunkedBlockCycle = -1 // first request asks for block 0
	d.chunkedReceived = [maxChunks]int{}
	return false
}

func (d *Download) chunkedData(msg *protocol.Buffer, chunkNum int) {
	var data [chunkSize]byte

	msg.ReadBytes(data[:])

	if d.File == nil || d.session.DemoPlayback {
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

	d.File.Seek(int64(chunkNum)*chunkSize, io.SeekStart)
	if d.chunkedSize-chunkNum*chunkSize < chunkSize {
		d.File.Write(data[:d.chunkedSize-chunkNum*chunkSize])
	} else {
		d.File.Write(data[:])
	}

	if d.chunkedSize > 0 {
		// 64-bit math to avoid int32 wrap on files >21 MB
		d.Percent = int((int64(d.chunkedReceivedBytes) * 100) / int64(d.chunkedSize))
	}
	elapsed := sys.Seconds() - d.startTime
	if elapsed > 0 {
		d.Rate = int(float64(d.chunkedReceivedBytes) / 1024.0 / elapsed)
	}
}

func (d *Download) parseChunked(msg *protocol.Buffer) bool {
	chunkNum := msg.ReadInt32()
	if chunkNum < 0 {
		fileSize := msg.ReadInt32()
		filename := msg.ReadString()
		return d.chunkedHeader(fileSize, filename)
	}
	d.chunkedData(msg, chunkNum)
	return false
}

// OOB chunks (mvdsv burst format)
func (d *Download) parseOOB(msg *protocol.Buffer) bool {
	if msg.ReadPos+4 > msg.Size {
		return false
	}
	number := msg.ReadInt32()
	if number != d.chunkedNumber {
		console.DPrintf("Dropping stale OOB chunk (dlnum %d vs %d)\n", number, d.chunkedNumber)
		return false
	}
	if msg.ReadPos+1 > msg.Size {
		return false
	}
	if msg.ReadUint8() != protocol.SvcDownload {
		return false
	}
	return d.parseChunked(msg)
}

func (d *Download) parseQW(msg *protocol.Buffer) bool {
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
		if d.File != nil {
			console.Printf("cls.download shouldn't have been set\n")
			d.File.Close()
			d.File = nil
		}
		return true
	}

	if size < 0 || msg.ReadPos+size > msg.Size {
		qerr.Errorf("svc_download with a bad size %d", size)
	}

	// open the file if not opened yet
	if d.File == nil {
		if !d.open() {
			msg.ReadPos += size
			console.Printf("Failed to open %s\n", d.tempName)
			return true
		}
	}

	d.File.Write(msg.Data[msg.ReadPos : msg.ReadPos+size])
	msg.ReadPos += size

	elapsed := sys.Seconds() - d.startTime
	bytes, _ := d.File.Seek(0, io.SeekCurrent)
	if elapsed > 0 && bytes > 0 {
		d.Rate = int(float64(bytes) / 1024.0 / elapsed)
	}

	if percent != 100 {
		// request next block
		d.Percent = percent
		buf := fmt.Sprintf("%cnextdl", protocol.ClcStringCmd)
		if len(buf) < 128 {
			d.session.Conn.AppendReliable(append([]byte(buf), 0))
		}
		return false
	}
	d.close(true)
	return true
}

// parse reads a download message. It reports whether the file is over,
// received or not, and the next one can be asked for.
func (d *Download) parse(msg *protocol.Buffer) bool {
	if d.session.Extensions&protocol.FTEXChunkedDownloads != 0 {
		return d.parseChunked(msg)
	}
	return d.parseQW(msg)
}
