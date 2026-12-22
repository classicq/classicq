// Copyright (C) 1996-1997 Id Software, Inc.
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

package client

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/dump"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/pmove"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
	"github.com/classicq/classicq/internal/sys"
)

var svcNames = []string{
	"svc_bad",
	"svc_nop",
	"svc_disconnect",
	"svc_updatestat",
	"svc_version",      // [long] server version
	"svc_setview",      // [short] entity number
	"svc_sound",        // <see code>
	"svc_time",         // [float] server time
	"svc_print",        // [string] null terminated string
	"svc_stufftext",    // [string] stuffed into client's console buffer
	"svc_setangle",     // [vec3] set the view angle to this absolute value
	"svc_serverdata",   // [long] version ...
	"svc_lightstyle",   // [byte] [string]
	"svc_updatename",   // [byte] [string]
	"svc_updatefrags",  // [byte] [short]
	"svc_clientdata",   // <shortbits + data>
	"svc_stopsound",    // <see code>
	"svc_updatecolors", // [byte] [byte]
	"svc_particle",     // [vec3] <variable>
	"svc_damage",       // [byte] impact [byte] blood [vec3] from
	"svc_spawnstatic",
	"OBSOLETE svc_spawnbinary",
	"svc_spawnbaseline",
	"svc_temp_entity", // <variable>
	"svc_setpause",
	"svc_signonnum",
	"svc_centerprint",
	"svc_killedmonster",
	"svc_foundsecret",
	"svc_spawnstaticsound",
	"svc_intermission",
	"svc_finale",
	"svc_cdtrack",
	"svc_sellscreen",
	"svc_smallkick",
	"svc_bigkick",
	"svc_updateping",
	"svc_updateentertime",
	"svc_updatestatlong",
	"svc_muzzleflash",
	"svc_updateuserinfo",
	"svc_download",
	"svc_playerinfo",
	"svc_nails",
	"svc_choke",
	"svc_modellist",
	"svc_soundlist",
	"svc_packetentities",
	"svc_deltapacketentities",
	"svc_maxspeed",
	"svc_entgravity",
	"svc_setinfo",
	"svc_serverinfo",
	"svc_updatepl",
	"svc_nails2",
	"NEW PROTOCOL",
	"NEW PROTOCOL",
	"NEW PROTOCOL",
	"NEW PROTOCOL",
	"NEW PROTOCOL",
	"NEW PROTOCOL",
	"NEW PROTOCOL",
	"NEW PROTOCOL",
	"NEW PROTOCOL",
	"NEW PROTOCOL",
	"NEW PROTOCOL",
	"NEW PROTOCOL",
}

func (c *Client) readCoord() float32 {
	if c.Session.Extensions&protocol.FTEXFloatCoords != 0 {
		return c.netMessage.ReadFloat32()
	}
	return float32(float64(c.netMessage.ReadInt16()) * (1.0 / 8))
}

func (c *Client) readAngle() float32 {
	if c.Session.Extensions&protocol.FTEXFloatCoords != 0 {
		return c.netMessage.ReadAngle16()
	}
	return float32(float64(c.netMessage.ReadInt8()) * (360.0 / 256))
}

// MSG_WriteCoord and MSG_WriteAngle write what MSG_ReadCoord and
// MSG_ReadAngle read back on this connection.
func (c *Client) writeCoord(buf *protocol.Buffer, f float32) {
	if c.Session.Extensions&protocol.FTEXFloatCoords != 0 {
		buf.WriteFloat32(f)
	} else {
		buf.WriteCoord(f)
	}
}

func (c *Client) writeAngle(buf *protocol.Buffer, f float32) {
	if c.Session.Extensions&protocol.FTEXFloatCoords != 0 {
		buf.WriteAngle16(f)
	} else {
		buf.WriteAngle(f)
	}
}

//=============================================================================

func (c *Client) CalcNet() int {
	for i := c.Session.NetChan.OutgoingSequence - protocol.UpdateBackup + 1; i <= c.Session.NetChan.OutgoingSequence; i++ {
		frame := &c.Game.Frames[i&protocol.UpdateMask]
		if frame.receivedTime == -1 {
			c.PacketLatency[i&netTimingsMask] = 9999 // dropped
		} else if frame.receivedTime == -2 {
			c.PacketLatency[i&netTimingsMask] = 10000 // choked
		} else if frame.receivedTime == -3 {
			c.PacketLatency[i&netTimingsMask] = -1 // choked by c2spps
		} else if frame.invalid {
			c.PacketLatency[i&netTimingsMask] = 9998 // invalid delta
		} else {
			c.PacketLatency[i&netTimingsMask] = int((frame.receivedTime - frame.sentTime) * 20)
		}
	}

	lost, packetcount := 0, 0
	for a := 0; a < netTimings; a++ {
		if oldPL.Float() == 0 && a < protocol.UpdateBackup && (c.Session.RealTime-
			c.Game.Frames[(c.Session.NetChan.OutgoingSequence-a)&protocol.UpdateMask].sentTime) < float64(c.Session.latency) {
			continue
		}
		i := (c.Session.NetChan.OutgoingSequence - a) & netTimingsMask
		if c.PacketLatency[i] == 9999 {
			lost++
		}
		if c.PacketLatency[i] != -1 { // don't count packets choked by c2spps
			packetcount++
		}
	}
	if packetcount != 0 {
		return lost * 100 / packetcount
	}
	return 100
}

//=============================================================================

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
		NetQW_AppendReliableBuffer(c.Session.Conn, append([]byte(buf), 0))
		c.Session.downloadNumber++
		return false
	}
	return true
}

func (c *Client) nextModelDownload() {
	if c.Session.downloadNumber == 0 {
		console.Printf("Checking models...\n")
		c.Session.downloadNumber = 1
	}

	c.Session.downloadType = downloadModel
	for ; c.Session.downloadNumber < protocol.MaxModels && c.Game.ModelNames[c.Session.downloadNumber] != ""; c.Session.downloadNumber++ {
		if strings.Contains(c.Game.ModelNames[c.Session.downloadNumber], "*") {
			continue // inline brush model
		}
		if !c.checkOrDownloadFile(c.Game.ModelNames[c.Session.downloadNumber]) {
			return // started a download
		}
	}

	if !c.ServerActive {
		mapnamestr := qtext.TruncateStripExt(qtext.FileName(c.Game.ModelNames[1]), qtext.MaxQPath)
		MapName.ForceSet(mapnamestr)
		c.renderer.PreMapLoad()
	}

	for i := 1; i < protocol.MaxModels; i++ {
		if c.Game.ModelNames[i] == "" {
			break
		}

		c.Game.Models[i] = model.ForName(c.Game.ModelNames[i], false)

		if strings.HasPrefix(c.Game.ModelNames[i], "progs/v_") {
			switch c.Game.ModelNames[i][8:] {
			case "axe.mdl":
				c.Game.weaponModels[0] = i
			case "shot.mdl":
				c.Game.weaponModels[1] = i
			case "shot2.mdl":
				c.Game.weaponModels[2] = i
			case "nail.mdl":
				c.Game.weaponModels[3] = i
			case "nail2.mdl":
				c.Game.weaponModels[4] = i
			case "rock.mdl":
				c.Game.weaponModels[5] = i
			case "rock2.mdl":
				c.Game.weaponModels[6] = i
			case "light.mdl":
				c.Game.weaponModels[7] = i
			}
		}

		if c.Game.Models[i] == nil {
			console.Printf("\nThe required model file '%s' could not be found or downloaded.\n\n", c.Game.ModelNames[i])
			c.EndGame()
			return
		}
	}

	// all done
	c.Game.WorldModel = c.Game.Models[1]
	if c.Game.WorldModel == nil {
		qerr.Errorf("Model_NextDownload: NULL worldmodel")
	}

	c.renderer.NewMap(c.Game.WorldModel, c.Game.Models[:])
	c.teamplayNewMap()
	c.matchNewMap()
	c.statsNewMap()
	c.renderer.FlatNewMap(MapName.String())

	if c.Session.Conn != nil {
		// done with modellist, request first of static signon messages
		buf := fmt.Sprintf("%cprespawn %d 0 %d", protocol.ClcStringCmd, c.Game.serverCount, int32(c.Game.WorldModel.Checksum2))
		if len(buf) < 128 {
			NetQW_AppendReliableBuffer(c.Session.Conn, append([]byte(buf), 0))
		}
	}
}

func (c *Client) nextSoundDownload() {
	if c.Session.downloadNumber == 0 {
		console.Printf("Checking sounds...\n")
		c.Session.downloadNumber = 1
	}

	c.Session.downloadType = downloadSound
	for ; c.Session.downloadNumber < protocol.MaxSounds && c.Game.soundNames[c.Session.downloadNumber] != ""; c.Session.downloadNumber++ {
		s := c.Game.soundNames[c.Session.downloadNumber]
		if !c.checkOrDownloadFile(fmt.Sprintf("sound/%s", s)) {
			return // started a download
		}
	}

	for i := 1; i < protocol.MaxSounds; i++ {
		if c.Game.soundNames[i] == "" {
			break
		}
		c.Game.sounds[i] = c.mixer.Precache(c.Game.soundNames[i])
	}

	// done with sounds, request models now
	c.Game.Models = [protocol.MaxModels]*model.Model{}
	for i := range c.ModelIndices {
		c.ModelIndices[i] = -1
	}

	if c.Session.Conn != nil {
		buf := fmt.Sprintf("%cmodellist %d %d", protocol.ClcStringCmd, c.Game.serverCount, 0)
		if len(buf) < 128 {
			NetQW_AppendReliableBuffer(c.Session.Conn, append([]byte(buf), 0))
		}
	}
}

func (c *Client) requestNextDownload() {
	switch c.Session.downloadType {
	case downloadSingle:
	case downloadModel:
		c.nextModelDownload()
	case downloadSound:
		c.nextSoundDownload()
	default:
		console.DPrintf("Unknown download type.\n")
	}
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
	for i := 0; i < maxChunks; i++ {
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

func (c *Client) sendChunkRequest(chunknum int) {
	if c.Session.Conn == nil {
		return
	}
	buf := fmt.Sprintf("%cnextdl %d %d %d", protocol.ClcStringCmd, chunknum, c.Session.DownloadPercent, c.chunkedDownloadNumber)
	if len(buf) < 64 {
		if chunknum < 0 {
			NetQW_AppendReliableBuffer(c.Session.Conn, append([]byte(buf), 0))
		} else {
			NetQW_AppendUnreliableBuffer(c.Session.Conn, append([]byte(buf), 0))
		}
	}
}

func (c *Client) sendChunkedDownloadRequests() {
	const chunks_per_tick = 30 // matches mvdsv sv_downloadchunksperframe cap

	if c.Session.Download == nil {
		return
	}
	if c.Session.Extensions&protocol.FTEXChunkedDownloads == 0 {
		return
	}

	if c.Session.Conn != nil {
		now := sys.Seconds()
		interval := float64(NetQW_GetFrameTime(c.Session.Conn)) / 1000000.0
		if now-c.chunkedLastPushTime < interval {
			return
		}
		c.chunkedLastPushTime = now
	}

	for j := 0; j < chunks_per_tick; j++ {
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

func (c *Client) chunkedDownloadHeader(filesize int, filename string) {
	if c.Session.Download != nil {
		if filesize != -3 {
			console.Printf("cls.download shouldn't have been set\n")
		}
		c.Session.Download.Close()
		c.Session.Download = nil
		c.Session.DownloadPercent = 0
	}

	if c.Session.DemoPlayback {
		return
	}

	if filesize < 0 {
		switch filesize {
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
	c.chunkedSize = filesize
	c.chunkedReceivedBytes = 0
	c.chunkedFirstBlock = 0
	c.chunkedBlockCycle = -1 // first request asks for block 0
	c.chunkedReceived = [maxChunks]int{}
}

func (c *Client) chunkedDownloadData(chunknum int) {
	var data [chunkSize]byte

	c.netMessage.ReadBytes(data[:])

	if c.Session.Download == nil || c.Session.DemoPlayback {
		return
	}
	if chunknum < c.chunkedFirstBlock {
		return
	}
	if chunknum-c.chunkedFirstBlock >= maxChunks {
		return
	}
	if int64(chunknum)*chunkSize >= int64(c.chunkedSize) {
		return
	}
	if c.chunkedReceived[chunknum&(maxChunks-1)] != 0 {
		return
	}

	c.chunkedReceivedBytes += chunkSize
	c.chunkedReceived[chunknum&(maxChunks-1)] = 1
	for c.chunkedReceived[c.chunkedFirstBlock&(maxChunks-1)] != 0 {
		c.chunkedReceived[c.chunkedFirstBlock&(maxChunks-1)] = 0
		c.chunkedFirstBlock++
	}

	c.Session.Download.Seek(int64(chunknum)*chunkSize, io.SeekStart)
	if c.chunkedSize-chunknum*chunkSize < chunkSize {
		c.Session.Download.Write(data[:c.chunkedSize-chunknum*chunkSize])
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
	chunknum := c.netMessage.ReadInt32()
	if chunknum < 0 {
		filesize := c.netMessage.ReadInt32()
		filename := c.netMessage.ReadString()
		c.chunkedDownloadHeader(filesize, filename)
		return
	}
	c.chunkedDownloadData(chunknum)
}

// OOB chunks (mvdsv burst format)
func (c *Client) parseChunkedDownloadOOB() {
	if c.netMessage.ReadPos+4 > c.netMessage.Size {
		return
	}
	dlnum := c.netMessage.ReadInt32()
	if dlnum != c.chunkedDownloadNumber {
		console.DPrintf("Dropping stale OOB chunk (dlnum %d vs %d)\n", dlnum, c.chunkedDownloadNumber)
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
			NetQW_AppendReliableBuffer(c.Session.Conn, append([]byte(buf), 0))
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

	msg := make([]byte, 0, 4+r)
	msg = append(msg, protocol.ClcUpload)
	msg = binary.LittleEndian.AppendUint16(msg, uint16(r))
	msg = append(msg, byte(percent))
	msg = append(msg, buffer...)
	NetQW_AppendReliableBuffer(c.Session.Conn, msg)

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

	f, size := fs.OpenRead(fmt.Sprintf("%s/%s", fs.BaseDir, filename))
	if size == -1 {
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

/*
=====================================================================
  SERVER CONNECTING MESSAGES
=====================================================================
*/

func (c *Client) parseServerData() {
	cflag := false

	console.DPrintf("Serverdata packet received.\n")

	// wipe the clientState_t struct
	c.clearState()

	c.shiftEmpty = colorShift{} // Tonik

	// parse protocol version number
	// allow 2.2 and 2.29 demos to play
	var protover int
	for {
		protover = c.netMessage.ReadInt32()
		if protover == protocol.ExtFTEX {
			c.Session.Extensions = uint32(c.netMessage.ReadInt32()) & protocol.FTEXSupported
		} else if protover == protocol.ExtFTE2 {
			c.Session.extensions2 = uint32(c.netMessage.ReadInt32()) & protocol.FTE2Supported
		} else if protover == protocol.ExtMVD1 {
			c.Session.mvdExtensions = uint32(c.netMessage.ReadInt32()) & protocol.MVD1Supported
		} else {
			break
		}
	}

	if c.Session.Extensions&protocol.FTEXTrans != 0 {
		console.Printf("Protocol: modern (FTE_PEXT2)\n")
	} else if c.Session.Extensions != 0 {
		console.Printf("Protocol: extended QW\n")
	} else {
		console.Printf("Protocol: vanilla 2.40\n")
	}

	if protover != protocol.Version &&
		!(c.Session.DemoPlayback && (protover == 26 || protover == 27 || protover == 28)) {
		qerr.Errorf("Server returned version %d (0x%08x), not %d\nYou probably need to upgrade.\nCheck https://classicq.github.io/", protover, uint32(protover), protocol.Version)
	}

	c.Game.protoVersion = protover

	c.Game.serverCount = c.netMessage.ReadInt32()

	// game directory
	str := c.netMessage.ReadString()

	c.Game.TeamFortress = qtext.CompareFold(str, "fortress") == 0
	if c.Game.TeamFortress {
		cmd.CurrentBuffer = cmd.ServerBuffer // hack
		idleYawCycle.SetFloat(2)
		idleRollCycle.SetFloat(0.5)
		idlePitchCycle.SetFloat(1)
		idleYawLevel.SetFloat(0.3)
		idleRollLevel.SetFloat(0.1)
		idlePitchLevel.SetFloat(0.3)
		idleScale.SetFloat(0)
	}

	if qtext.CompareFold(c.Session.GameDirFile, str) != 0 {
		// save current config
		c.writeConfiguration()
		c.Session.GameDirFile = qtext.Truncate(str, qtext.MaxQPath)
		c.Session.gameDir = qtext.Truncate(fs.BaseDir+"/"+c.Session.GameDirFile, qtext.MaxOSPath)
		cflag = true
	}

	if !c.ServerActive {
		fs.SetGameDir(str)
	}

	// run config.cfg and frontend.cfg in the gamedir if they exist
	if LegacyExec.Float() != 0 && (cflag || LegacyExec.Float() >= 2) {
		fn := qtext.Truncate(c.Session.gameDir+"/config.cfg", qtext.MaxOSPath)
		cmd.AddText("cl_warncmd 0\n")
		if f, err := os.Open(fn); err == nil {
			f.Close()
			if c.Session.GameDirFile == fs.GameDirName {
				cmd.AddText("exec config.cfg\n")
			} else {
				cmd.AddText(fmt.Sprintf("exec ../%s/config.cfg\n", c.Session.GameDirFile))
			}
		} else if LegacyExec.Float() == 3 && c.Session.gameDir != "qw" {
			if f, err := os.Open("qw/config.cfg"); err == nil {
				f.Close()
				cmd.AddText("exec config.cfg\n")
			}
		}
		fn = qtext.Truncate(c.Session.gameDir+"/frontend.cfg", qtext.MaxOSPath)
		if f, err := os.Open(fn); err == nil {
			f.Close()
			if c.Session.GameDirFile == fs.GameDirName {
				cmd.AddText("exec frontend.cfg\n")
			} else {
				cmd.AddText(fmt.Sprintf("exec ../%s/frontend.cfg\n", c.Session.GameDirFile))
			}
		} else if LegacyExec.Float() == 3 && c.Session.gameDir != "qw" {
			if f, err := os.Open("qw/frontend.cfg"); err == nil {
				f.Close()
				cmd.AddText("exec frontend.cfg\n")
			}
		}
		cmd.AddText("cl_warncmd 1\n")
	}

	// parse player slot, high bit means spectator
	if c.Session.mvdPlayback {
		c.oldDemoTime = c.netMessage.ReadFloat32()
		c.nextDemoTime = c.oldDemoTime
		c.Session.NetChan.LastReceived = c.oldDemoTime
		c.Game.PlayerNum = protocol.MaxClients - 1
		c.Game.Spectator = 1
		for i := 0; i < protocol.UpdateBackup; i++ {
			c.Game.Frames[i].Players[c.Game.PlayerNum].moveType = int(pmove.Spectator)
		}
	} else {
		c.Game.PlayerNum = c.netMessage.ReadUint8()
		if c.Game.PlayerNum&128 != 0 {
			c.Game.Spectator = 1
			c.Game.PlayerNum &^= 128
		}
	}
	c.mixer.ViewEntity = c.Game.PlayerNum + 1

	// get the full level name
	str = c.netMessage.ReadString()
	c.Game.LevelName = qtext.Truncate(str, 40)

	// get the movevars
	c.moveState.Vars.Gravity = c.netMessage.ReadFloat32()
	c.moveState.Vars.StopSpeed = c.netMessage.ReadFloat32()
	c.Game.maxSpeed = c.netMessage.ReadFloat32()
	c.moveState.Vars.SpectatorMaxSpeed = c.netMessage.ReadFloat32()
	c.moveState.Vars.Accelerate = c.netMessage.ReadFloat32()
	c.moveState.Vars.AirAccelerate = c.netMessage.ReadFloat32()
	c.moveState.Vars.WaterAccelerate = c.netMessage.ReadFloat32()
	c.moveState.Vars.Friction = c.netMessage.ReadFloat32()
	c.moveState.Vars.WaterFriction = c.netMessage.ReadFloat32()
	c.Game.entGravity = c.netMessage.ReadFloat32()

	// separate the printfs so the server message can have a color
	console.Printf("%s", "\n\n\x1d"+strings.Repeat("\x1e", 36)+"\x1f\n\n")
	console.Printf("%c%s\n", 2, str)

	if c.Session.Conn != nil {
		// ask for the sound list next
		c.Game.soundNames = [protocol.MaxSounds]string{}
		buf := fmt.Sprintf("%csoundlist %d %d", protocol.ClcStringCmd, c.Game.serverCount, 0)
		if len(buf) < 128 {
			NetQW_AppendReliableBuffer(c.Session.Conn, append([]byte(buf), 0))
		}
	}

	// now waiting for downloads, etc
	c.Session.State = onServer
}

func (c *Client) parseSoundList() {
	// precache sounds
	numsounds := c.netMessage.ReadUint8()

	for {
		str := c.netMessage.ReadString()
		if str == "" {
			break
		}
		numsounds++
		if numsounds == protocol.MaxSounds {
			qerr.Errorf("Server sent too many sound_precache")
		}
		c.Game.soundNames[numsounds] = qtext.Truncate(str, qtext.MaxQPath)
	}

	n := c.netMessage.ReadUint8()

	if n != 0 {
		if c.Session.Conn != nil {
			buf := fmt.Sprintf("%csoundlist %d %d", protocol.ClcStringCmd, c.Game.serverCount, n)
			if len(buf) < 128 {
				NetQW_AppendReliableBuffer(c.Session.Conn, append([]byte(buf), 0))
			}
		}
		return
	}

	c.Session.downloadNumber = 0
	c.Session.downloadType = downloadSound
	c.nextSoundDownload()
}

func (c *Client) parseModelList(extended int) {
	// precache models and note certain default indexes
	var nummodels int
	if extended != 0 {
		nummodels = int(uint16(c.netMessage.ReadInt16()))
	} else {
		nummodels = c.netMessage.ReadUint8()
	}

	for {
		str := c.netMessage.ReadString()
		if str == "" {
			break
		}
		nummodels++
		if nummodels >= protocol.MaxModels {
			qerr.Errorf("Server sent too many model_precache")
		}
		if str[0] == '*' {
			if nummodels == 1 {
				qerr.Errorf("Server sent submodel too soon")
			}
			c.Game.ModelNames[nummodels] = qtext.Truncate(c.Game.ModelNames[1]+str, qtext.MaxQPath)
		} else {
			c.Game.ModelNames[nummodels] = qtext.Truncate(str, qtext.MaxQPath)
			for i := 0; i < int(numKnownModels); i++ {
				if c.modelNames[i] == c.Game.ModelNames[nummodels] {
					c.ModelIndices[i] = nummodels
					break
				}
			}
		}
	}

	if nummodels+1 < protocol.MaxModels {
		c.Game.ModelNames[nummodels+1] = ""
	}

	if n := c.netMessage.ReadUint8(); n != 0 {
		// preserve high byte for MODELDBL resume past 255
		nextIndex := (nummodels & 0xff00) + n
		if c.Session.Conn != nil {
			buf := fmt.Sprintf("%cmodellist %d %d", protocol.ClcStringCmd, c.Game.serverCount, nextIndex)
			if len(buf) < 128 {
				NetQW_AppendReliableBuffer(c.Session.Conn, append([]byte(buf), 0))
			}
		}
		return
	}

	c.Session.downloadNumber = 0
	c.Session.downloadType = downloadModel
	c.nextModelDownload()
}

func (c *Client) parseBaseline(es *protocol.EntityState) {
	es.ModelIndex = c.netMessage.ReadUint8()
	es.Frame = c.netMessage.ReadUint8()
	es.Colormap = c.netMessage.ReadUint8()
	es.SkinNum = c.netMessage.ReadUint8()
	for i := 0; i < 3; i++ {
		es.Origin[i] = c.readCoord()
		es.Angles[i] = c.readAngle()
	}
}

func (c *Client) freeStatics() {
	c.Game.firstStatic = nil
	c.Game.lastStatic = nil
}

func (c *Client) linkStatic(sent *staticEntity) {
	if c.Game.firstStatic == nil {
		c.Game.firstStatic = sent
		c.Game.lastStatic = sent
	} else {
		c.Game.lastStatic.next = sent
		c.Game.lastStatic = sent
	}
}

// Static entities are non-interactive world objects like torches
func (c *Client) parseStatic() bool {
	var es protocol.EntityState

	sent := &staticEntity{}

	c.parseBaseline(&es)

	ent := &sent.entity

	// copy it to the current state
	ent.Model = c.Game.Models[es.ModelIndex]
	ent.Frame = es.Frame
	ent.SkinNum = es.SkinNum

	ent.Origin = es.Origin
	ent.Angles = es.Angles

	c.renderer.AddEfrags(ent)

	c.linkStatic(sent)

	return true
}

func (c *Client) parseStaticSound() {
	var org qmath.Vec3

	for i := 0; i < 3; i++ {
		org[i] = c.readCoord()
	}
	soundNum := c.netMessage.ReadUint8()
	vol := c.netMessage.ReadUint8()
	atten := c.netMessage.ReadUint8()

	if staticSounds.Float() != 0 {
		c.mixer.StartStatic(c.Game.sounds[soundNum], org, float32(vol), float32(atten))
	}
}

/*
=====================================================================
ACTION MESSAGES
=====================================================================
*/

func (c *Client) parseStartSoundPacket() {
	var pos qmath.Vec3

	channel := c.netMessage.ReadInt16()

	volume := protocol.DefaultSoundVolume
	if channel&protocol.SndVolume != 0 {
		volume = c.netMessage.ReadUint8()
	}

	var attenuation float32 = protocol.DefaultSoundAttenuation
	if channel&protocol.SndAttenuation != 0 {
		attenuation = float32(float64(c.netMessage.ReadUint8()) / 64.0)
	}

	soundNum := c.netMessage.ReadUint8()

	for i := 0; i < 3; i++ {
		pos[i] = c.readCoord()
	}

	ent := (channel >> 3) & 1023
	channel &= 7

	if ent > maxEntities {
		qerr.Errorf("CL_ParseStartSoundPacket: ent = %d", ent)
	}

	if c.Session.mvdPlayback {
		tracknum := c.TrackNum()
		if c.Game.Spectator != 0 && tracknum != -1 && ent == tracknum+1 {
			ent = c.Game.PlayerNum + 1
		}
	}

	c.mixer.Start(ent, channel, c.Game.sounds[soundNum], pos, float32(float64(volume)/255.0), attenuation)

	if ent == c.Game.PlayerNum+1 {
		c.checkPickupSound(c.Game.soundNames[soundNum], pos)
	}
}

// Server information pertaining to this client only, sent every frame
func (c *Client) parseClientData() {
	// calculate simulated time of message
	c.oldParseCountMod = c.parseCountMod

	newparsecount := c.Session.NetChan.IncomingAcknowledged
	if c.Session.mvdPlayback {
		c.Game.oldParseCount = newparsecount - 1
	} else {
		c.Game.oldParseCount = c.Game.ParseCount
	}
	c.Game.ParseCount = newparsecount
	c.parseCountMod = c.Game.ParseCount & protocol.UpdateMask
	frame := &c.Game.Frames[c.parseCountMod]

	if c.Session.mvdPlayback {
		frame.sentTime = c.Session.RealTime - c.Session.FrameTime
	}

	c.parseCountTime = c.Game.Frames[c.parseCountMod].sentTime

	frame.receivedTime = c.Session.RealTime

	// calculate latency
	latency := float32(frame.receivedTime - frame.sentTime)

	if latency >= 0 && latency <= 1 {
		// drift the average latency towards the observed latency
		if latency < c.Session.latency {
			c.Session.latency = latency
		} else {
			c.Session.latency = float32(float64(c.Session.latency) + 0.001) // drift up, so correction is needed
		}
	}
}

// allkeys stands for the NULL key of C: everything changed
func (c *Client) processUserInfo(slot int, player *Player, key string, allkeys bool) {
	player.Name = qtext.Truncate(protocol.InfoValue(player.userInfo, "name"), MaxScoreboardName)

	if player.Name == "" && player.userID != 0 && len(player.userInfo) >= protocol.MaxInfoString-17 {
		// somebody's trying to hide himself by overloading userinfo
		player.Name = " "
	}

	player.RealTopColor = byte(qtext.Atoi(protocol.InfoValue(player.userInfo, "topcolor")))
	player.RealBottomColor = byte(qtext.Atoi(protocol.InfoValue(player.userInfo, "bottomcolor")))
	player.Team = protocol.InfoValue(player.userInfo, "team")

	if protocol.InfoValue(player.userInfo, "*spectator") != "" {
		player.Spectator = 1
	} else {
		player.Spectator = 0
	}

	if slot == c.Game.PlayerNum && player.Name != "" {
		c.Game.Spectator = int(player.Spectator)
		if c.Game.Spectator == 0 && c.Session.Conn != nil {
			NetQW_UnlockMovement(c.Session.Conn)
		}
	}

	c.StatusBarUpdates = 0

	colourschanged := allkeys || key == "topcolor" || key == "bottomcolor"
	teamchanged := allkeys || key == "team"

	updateSkin := allkeys ||
		(player.Spectator == 0 && (key == "skin" || colourschanged || teamchanged))

	if (c.Game.Spectator != 0 && c.TrackNum() == slot) || c.Game.PlayerNum == -1 || slot == c.Game.PlayerNum {
		if teamchanged {
			c.recalculateSkins()
			c.recalculateColors()
		}
	} else {
		if updateSkin {
			c.calculateSkinForPlayer(uint(slot))
		}
		if colourschanged || teamchanged {
			c.calculateColorsForPlayer(uint(slot))
		}
	}
}

func (c *Client) slotOf(player *Player) int {
	for i := range c.Game.Players {
		if &c.Game.Players[i] == player {
			return i
		}
	}
	return -1
}

func (c *Client) playerEnterSlot(player *Player) {
	player.ignored = false
	slot := c.slotOf(player)
	c.oldPlayerStates[slot] = PlayerState{}
	c.statsEnterSlot(slot)
}

func playerLeaveSlot(player *Player) {
}

func (c *Client) updateUserInfo() {
	slot := c.netMessage.ReadUint8()
	if slot >= protocol.MaxClients {
		qerr.Errorf("CL_ParseServerMessage: svc_updateuserinfo > MAX_CLIENTS")
	}

	player := &c.Game.Players[slot]

	wasEmptySlot := player.Name == ""

	player.userID = c.netMessage.ReadInt32()
	player.userInfo = qtext.Truncate(c.netMessage.ReadString(), protocol.MaxInfoString)

	c.processUserInfo(slot, player, "", true)

	if player.Name != "" && wasEmptySlot {
		c.playerEnterSlot(player)
	} else if player.Name == "" && !wasEmptySlot {
		playerLeaveSlot(player)
	}
}

func (c *Client) setInfo() {
	slot := c.netMessage.ReadUint8()
	if slot >= protocol.MaxClients {
		qerr.Errorf("CL_ParseServerMessage: svc_setinfo > MAX_CLIENTS")
	}

	player := &c.Game.Players[slot]

	key := qtext.Truncate(c.netMessage.ReadString(), protocol.MaxInfoString)
	value := qtext.Truncate(c.netMessage.ReadString(), protocol.MaxInfoString)

	if !c.Game.TeamFortress { // don't allow cheating in TF
		console.DPrintf("SETINFO %s: %s=%s\n", player.Name, key, value)
	}

	player.userInfo = protocol.InfoSetStar(player.userInfo, key, value, protocol.MaxInfoString)

	c.processUserInfo(slot, player, key, false)
}

// Called by CL_FullServerinfo_f and CL_ParseServerInfoChange
func (c *Client) processServerInfo() {
	var fpd int

	// game type (sbar code checks it) (GAME_DEATHMATCH default)
	if p := protocol.InfoValue(c.Game.ServerInfo, "deathmatch"); p != "" {
		if qtext.Atoi(p) != 0 {
			c.Game.GameType = protocol.GameDeathmatch
		} else {
			c.Game.GameType = protocol.GameCoop
		}
	} else {
		c.Game.GameType = protocol.GameDeathmatch
	}

	// server side fps restriction
	c.Game.maxFPS = qtext.ParseFloat(protocol.InfoValue(c.Game.ServerInfo, "maxfps"))
	maxfps := c.Game.maxFPS
	if maxfps == 0 {
		maxfps = 72
	}
	if netMaxFPS.Float() != 0 && netMaxFPS.Float() < maxfps {
		maxfps = netMaxFPS.Float()
	}
	if maxfps < 30 {
		maxfps = 30
	}
	if c.Session.Conn != nil {
		NetQW_SetFPS(c.Session.Conn, uint(maxfps))
	}

	if c.Session.DemoPlayback {
		c.Game.waterVis = true
		c.Game.allowLumas = true
		c.Game.fullbrightSkins = 1
		c.Game.trueLightning = 1
		fpd = 0
	} else if c.Game.Spectator != 0 {
		c.Game.waterVis = qtext.Atoi(protocol.InfoValue(c.Game.ServerInfo, "watervis")) != 0
		c.Game.allowLumas = true
		c.Game.fullbrightSkins = 1
		c.Game.trueLightning = 1
		fpd = qtext.Atoi(protocol.InfoValue(c.Game.ServerInfo, "fpd"))
	} else {
		c.Game.waterVis = qtext.Atoi(protocol.InfoValue(c.Game.ServerInfo, "watervis")) != 0
		c.Game.allowLumas = protocol.InfoValue(c.Game.ServerInfo, "24bit_fbs") == "1"
		if fbskins := protocol.InfoValue(c.Game.ServerInfo, "fbskins"); fbskins != "" {
			c.Game.fullbrightSkins = qtext.Bound(float32(0), qtext.ParseFloat(fbskins), float32(1))
		} else if c.Game.TeamFortress {
			c.Game.fullbrightSkins = 0
		} else {
			c.Game.fullbrightSkins = 1
		}
		truelightning := protocol.InfoValue(c.Game.ServerInfo, "fakeshaft")
		if truelightning == "" {
			truelightning = protocol.InfoValue(c.Game.ServerInfo, "truelightning")
		}
		if truelightning != "" {
			c.Game.trueLightning = qtext.Bound(float32(0), qtext.ParseFloat(truelightning), float32(1))
		} else {
			c.Game.trueLightning = 1
		}
		fpd = qtext.Atoi(protocol.InfoValue(c.Game.ServerInfo, "fpd"))
	}

	p := protocol.InfoValue(c.Game.ServerInfo, "status")
	standby := qtext.CompareFold(p, "standby") == 0
	countdown := qtext.CompareFold(p, "countdown") == 0

	if (c.Game.Standby || c.Game.Countdown) && !(standby || countdown) {
		c.Game.GameTime = 0
		c.Session.demoTimeOffset = c.Session.actualDemoTime
	}

	c.Game.Standby = standby
	c.Game.Countdown = countdown

	if minlight := protocol.InfoValue(c.Game.ServerInfo, "minlight"); minlight != "" {
		c.Game.minLight = qtext.Bound(0, qtext.ParseInt(minlight), 255)
	} else {
		c.Game.minLight = 4
	}

	// ZQuake extension bits
	c.Game.zExt = qtext.Atoi(protocol.InfoValue(c.Game.ServerInfo, "*z_ext"))

	// movement vars for prediction
	c.Game.bunnySpeedCap = qtext.ParseFloat(protocol.InfoValue(c.Game.ServerInfo, "pm_bunnyspeedcap"))
	c.moveState.Vars.SlideFix = qtext.ParseInt(protocol.InfoValue(c.Game.ServerInfo, "pm_slidefix"))
	c.moveState.Vars.AirStep = qtext.ParseInt(protocol.InfoValue(c.Game.ServerInfo, "pm_airstep"))
	if p := protocol.InfoValue(c.Game.ServerInfo, "pm_ktjump"); p != "" {
		c.moveState.Vars.KTJump = qtext.ParseFloat(p)
	} else if c.Game.TeamFortress {
		c.moveState.Vars.KTJump = 0
	} else {
		c.moveState.Vars.KTJump = 0.5
	}

	// deathmatch and teamplay
	c.Game.deathmatch = qtext.Atoi(protocol.InfoValue(c.Game.ServerInfo, "deathmatch"))
	teamplay := qtext.Atoi(protocol.InfoValue(c.Game.ServerInfo, "teamplay"))

	// update skins if needed
	skinRefresh := (teamplay == 0) != (c.Game.Teamplay == 0) || ((fpd^c.Game.fpd)&(fpdNoForceColor|fpdNoForceSkin)) != 0
	c.Game.Teamplay = teamplay
	c.Game.fpd = fpd
	if skinRefresh {
		c.recalculateColors()
		c.recalculateSkins()
	}
}

func (c *Client) parseServerInfoChange() {
	key := qtext.Truncate(c.netMessage.ReadString(), protocol.MaxInfoString)
	value := qtext.Truncate(c.netMessage.ReadString(), protocol.MaxInfoString)

	console.DPrintf("SERVERINFO: %s=%s\n", key, value)

	c.Game.ServerInfo = protocol.InfoSet(c.Game.ServerInfo, key, value, protocol.MaxServerInfoString)

	c.processServerInfo()
}

// for CL_ParsePrint
func (c *Client) flushPrint(s string, level int, team bool, offset int) {
	if level == protocol.PrintChat {
		console.Printf("%s", parseWhiteText(s, team, offset))
	} else {
		console.Printf("%s", s)
	}

	if level >= 4 {
		return
	}

	if team {
		level = 4
	}

	c.searchForMsgTriggers(s[offset:], level)
	c.statsParsePrint(s, level)
}

// Returns the text from the innermost proxy name on, or false when there is
// no QTV prefix.
func skipQTVProxies(s string) (string, bool) {
	last := ""
	found := false
	i := 0
	for qtext.At(s, i) != 0 {
		if s[i] == '#' && qtext.At(s, i+1) >= '0' && qtext.At(s, i+1) <= '9' {
			i++
			for qtext.At(s, i) >= '0' && qtext.At(s, i) <= '9' {
				i++
			}
			if qtext.At(s, i) == ':' {
				i++
				name := i
				if qtext.At(s, i) != ' ' {
					for qtext.At(s, i) != 0 && s[i] != ':' {
						i++
					}
					if qtext.At(s, i) == ':' {
						last = s[name:]
						found = true
						if qtvSkipChained.Float() == 0 {
							break
						}
						i++
						if qtext.At(s, i) == ' ' {
							i++
						}
						continue
					}
					break
				}
				break
			}
			break
		}
		break
	}
	return last, found
}

func (c *Client) parsePrint() {
	flags := 0
	offset := 0

	level := c.netMessage.ReadUint8()
	s := c.netMessage.ReadString()

	if qtvtmp, ok := skipQTVProxies(s); ok {
		name := ""
		column := qtvtmp
		if col := strings.IndexByte(qtvtmp, ':'); col >= 0 {
			column = qtvtmp[col:]
			name = qtext.Truncate(qtvtmp, qtext.Bound(1, col+1, 1024))
		}

		var qtvstr string
		if strings.HasPrefix(s, "#0:qtv_say_game:") {
			qtvstr = fmt.Sprintf("%s%s%s\n", parseFunChars(qtvGameChatPrefix.String(), false), name, column)
		} else if strings.HasPrefix(s, "#0:qtv_say_team_game:") {
			qtvstr = fmt.Sprintf("%s(%s)%s\n", parseFunChars(qtvGameChatPrefix.String(), false), name, column)
		} else {
			qtvstr = fmt.Sprintf("%s%s%s\n", parseFunChars(qtvChatPrefix.String(), false), name, column)
		}
		s = qtext.Truncate(qtvstr, 2048)
	}

	if level == protocol.PrintChat {
		if c.suppressMessage(&s) {
			return
		}

		flags = c.categorizeMessage(s, &offset)

		c.checkRequest(s)

		if c.ignoreMessage(s, flags, offset) {
			return
		}

		if flags == 2 {
			tail, ok := c.filterMessage(s[offset:])
			s = s[:offset] + tail
			if !ok {
				return
			}
		}

		checkFlood := c.ignoreCheckFlood(s, flags, offset)
		if checkFlood == ignoreNoAdd {
			return
		} else if checkFlood == noIgnoreAdd {
			c.ignoreFloodAdd(s)
		}

		suppressTalksound := false
		if flags == 2 {
			var tail string
			tail, suppressTalksound = c.checkSoundTrigger(s[offset:])
			s = s[:offset] + tail
		}

		if chatSound.Float() == 0 || // no sound at all
			(chatSound.Float() == 2 && flags != 2) { // only play sound in mm2
			suppressTalksound = true
		}

		if !suppressTalksound {
			c.mixer.StartLocal("misc/talk.wav")
		}

		if noFake.Float() == 1 || (noFake.Float() == 2 && flags != 2) {
			b := []byte(s)
			for p := range b {
				if b[p] == 0x0D || (b[p] == 0x0A && p+1 < len(b)) {
					b[p] = ' '
				}
			}
			s = string(b)
		}
	}

	if c.Game.printBuf != "" && (level != c.Game.printLevel || qtext.At(s, 0) == 1 || qtext.At(s, 0) == 2) {
		c.flushPrint(c.Game.printBuf, c.Game.printLevel, false, 0)
		c.Game.printBuf = ""
	}

	if qtext.At(s, 0) == 1 || qtext.At(s, 0) == 2 {
		c.flushPrint(s, level, flags == 2, offset)
		return
	}

	c.Game.printBuf = qtext.Append(c.Game.printBuf, s, 2048)
	c.Game.printLevel = level

	if p := strings.LastIndexByte(c.Game.printBuf, '\n'); p >= 0 {
		str := c.Game.printBuf[:p+1]
		c.Game.printBuf = c.Game.printBuf[p+1:]
		c.flushPrint(str, level, flags == 2, offset)
	}
}

func (c *Client) parseStuffText() {
	s := c.netMessage.ReadString()

	console.DPrintf("stufftext: %s\n", s)

	if strings.HasPrefix(s, "alias _cs") {
		cmd.ServerBuffer.AddText("alias _cs \"wait;+attack;wait;wait;-attack;wait\"\n")
	} else if strings.HasPrefix(s, "alias _y") {
		cmd.ServerBuffer.AddText("alias _y \"wait;-attack;wait;wait;+attack;wait;wait;-attack;wait\"\n")
	} else if s == "cmd snap" || (strings.HasPrefix(s, "r_skyname ") && !strings.Contains(s, "\n")) {
		cmd.ServerBuffer.AddText(fmt.Sprintf("%s\n", s))
	} else {
		cmd.ServerBuffer.AddText(s)
	}

	// Execute stuffed commands immediately when starting a demo
	if c.Session.DemoPlayback && c.Session.State != Active {
		cmd.ServerBuffer.Execute() // FIXME: execute cbuf_main too?
	}
}

// Called for important messages that should stay in the center of the screen for a few moments
func (c *Client) centerPrint(str string) {
	c.CenterString = qtext.Truncate(str, 1024)
	c.CenterTimeOff = CenterTime.Float()
	c.CenterTimeStart = float32(c.Game.Time)

	// count the number of lines for centering
	c.CenterLines = 1
	for i := 0; i < len(str); i++ {
		if str[i] == '\n' {
			c.CenterLines++
		}
	}
}

func (c *Client) setStat(stat int, value int) {
	if stat < 0 || stat >= protocol.MaxStats {
		qerr.Errorf("CL_SetStat: %d is invalid", stat)
	}

	if c.Session.mvdPlayback {
		// C indexes the players array with lastto unchecked
		if c.Session.lastTo >= 0 && c.Session.lastTo < protocol.MaxClients {
			c.Game.Players[c.Session.lastTo].stats[stat] = value
		}
		if c.TrackNum() != c.Session.lastTo {
			return
		}
	}

	c.StatusBarUpdates = 0

	if stat == protocol.StatItems {
		// set flash times
		c.StatusBarUpdates = 0
		for j := 0; j < 32; j++ {
			if value&(1<<j) != 0 && c.Game.Stats[stat]&(1<<j) == 0 {
				c.Game.ItemGetTime[j] = float32(c.Game.Time)
			}
		}
	}

	c.Game.Stats[stat] = value

	if stat == protocol.StatTime && c.Game.zExt&protocol.ZExtServerTime != 0 {
		c.Game.ServerTimeWorks = true
		c.Game.ServerTime = float64(c.Game.Stats[protocol.StatTime]) * 0.001
	}

	c.statChanged(stat, value)
}

func (c *Client) muzzleFlash() {
	var forward qmath.Vec3

	i := c.netMessage.ReadInt16()

	if MuzzleFlash.Float() == 0 {
		return
	}

	if c.Game.ValidSequence == 0 {
		return
	}

	if uint32(i-1) >= protocol.MaxClients {
		// a monster firing
		numEnt := c.Game.Frames[c.Game.ValidSequence&protocol.UpdateMask].packetEntities.Count
		for j := 0; j < numEnt; j++ {
			ent := &c.Game.Frames[c.Game.ValidSequence&protocol.UpdateMask].packetEntities.Entities[j]
			if ent.Number == i {
				dl := c.allocLight(-i)
				qmath.AngleVectors(ent.Angles, &forward, nil, nil)
				dl.Origin = qmath.MA(ent.Origin, 18, forward)
				dl.Radius = float32(200 + (sys.Rand() & 31))
				dl.MinLight = 32
				dl.Die = float32(c.Game.Time + 0.1)
				dl.Type = int(render.LightMuzzleFlash)
				break
			}
		}
		return
	}

	if MuzzleFlash.Float() == 2 && i-1 == c.Game.viewPlayerNum {
		return
	}

	dl := c.allocLight(-i)
	mod := c.parseCountMod
	if c.Session.mvdPlayback {
		mod = c.oldParseCountMod
	}
	state := &c.Game.Frames[mod].Players[i-1]
	qmath.AngleVectors(state.viewAngles, &forward, nil, nil)
	dl.Origin = qmath.MA(state.Origin, 18, forward)
	dl.Radius = float32(200 + (sys.Rand() & 31))
	dl.MinLight = 32
	dl.Die = float32(c.Game.Time + 0.1)
	dl.Type = int(render.LightMuzzleFlash)
}

func (c *Client) parseSpawnBaseline2() {
	bits := uint16(c.netMessage.ReadInt16())
	// entity number is low 9 bits (mask 511)
	c.parseDelta(&nullEntityState, &c.entities[bits&511].baseline, int(bits))
}

func (c *Client) parseSpawnStatic2() {
	bits := uint16(c.netMessage.ReadInt16())
	es := nullEntityState
	c.parseDelta(&nullEntityState, &es, int(bits))

	sent := &staticEntity{}
	ent := &sent.entity
	ent.Model = c.Game.Models[es.ModelIndex]
	ent.Frame = es.Frame
	ent.SkinNum = es.SkinNum
	ent.Origin = es.Origin
	ent.Angles = es.Angles
	c.renderer.AddEfrags(ent)

	c.linkStatic(sent)
}

func (c *Client) parseQizmoVoice() {
	// read the two-byte header
	c.netMessage.ReadUint8() // 10-bit block sequence number, strictly increasing
	c.netMessage.ReadUint8() // 2-bit sample number, 4 unknown bits

	// 32 bytes of voice data follow
	for i := 0; i < 32; i++ {
		c.netMessage.ReadUint8()
	}
}

func (c *Client) showNetLine(x string) {
	if showNet.Float() == 2 {
		console.Printf("%3d:%s\n", c.netMessage.ReadPos-1, x)
	}
}

func (c *Client) parseServerMessage() {
	var i, j int

	prevcmd := -1

	if showNet.Float() == 1 {
		console.Printf("%d ", c.netMessage.Size)
	} else if showNet.Float() == 2 {
		console.Printf("------------------\n")
	}

	c.Session.demoMessage.Size = 0

	dump.Message(c.Session.NetChan.IncomingSequence, c.netMessage.Size)

	c.parseClientData()
	c.clearProjectiles()

	// parse the message
	for {
		if c.netMessage.BadRead {
			qerr.Errorf("CL_ParseServerMessage: Bad server message (while parsing %d)", prevcmd)
			break
		}

		msgSvcStart := c.netMessage.ReadPos
		svc := c.netMessage.ReadUint8()

		if svc == -1 {
			c.netMessage.ReadPos++ // so the EOM showner has the right value
			c.showNetLine("END OF MESSAGE")
			break
		}

		if svc == protocol.SvcQizmoVoice {
			c.showNetLine("svc_qizmovoice")
		} else if svc < len(svcNames) {
			c.showNetLine(svcNames[svc])
		}

		dump.Svc(svc)

		// other commands
		switch svc {
		default:
			qerr.Errorf("CL_ParseServerMessage: Illegible server message %d\n", svc)

		case protocol.SvcNop:

		case protocol.SvcDisconnect:
			if c.Session.State == Connected {
				qerr.Errorf("Server disconnected\n" +
					"Server version may not be compatible")
			} else {
				console.DPrintf("Server disconnected\n")
				c.EndGame() // the server will be killed if it tries to kick the local player
				panic(qerr.Abort{})
			}

		case protocol.SvcTime:
			c.netMessage.ReadFloat32()

		case protocol.SvcPrint:
			c.parsePrint()

		case protocol.SvcCenterPrint:
			c.centerPrint(c.netMessage.ReadString())

		case protocol.SvcStuffText:
			c.parseStuffText()

		case protocol.SvcDamage:
			c.parseDamage()

		case protocol.SvcServerData:
			cmd.ServerBuffer.Execute() // make sure any stuffed commands are done
			c.parseServerData()
			c.renderer.RecalcView = 1 // leave full screen intermission

		case protocol.SvcSetAngle:
			if c.Session.mvdPlayback {
				j = c.netMessage.ReadUint8()
				c.mvdFixAngle |= 1 << uint(j)
				if j != c.TrackNum() {
					for i = 0; i < 3; i++ {
						c.readAngle()
					}
				}
			}
			if !c.Session.mvdPlayback || (c.Session.mvdPlayback && j == c.TrackNum()) {
				for i = 0; i < 3; i++ {
					c.Game.viewAngles[i] = c.readAngle()
				}
				c.mouse.SetAngles(c.Game.viewAngles)
			}

		case protocol.SvcLightStyle:
			i = c.netMessage.ReadUint8()
			if i >= protocol.MaxLightStyles {
				qerr.Errorf("svc_lightstyle > MAX_LIGHTSTYLES")
			}
			c.Scene.LightStyles[i].Map = qtext.Truncate(c.netMessage.ReadString(), protocol.MaxStyleString)
			c.Scene.LightStyles[i].Length = len(c.Scene.LightStyles[i].Map)

		case protocol.SvcSound:
			c.parseStartSoundPacket()

		case protocol.SvcStopSound:
			i = c.netMessage.ReadInt16()
			c.mixer.Stop(i>>3, i&7)

		case protocol.SvcUpdateFrags:
			c.StatusBarUpdates = 0
			i = c.netMessage.ReadUint8()
			if i >= protocol.MaxClients {
				qerr.Errorf("CL_ParseServerMessage: svc_updatefrags > MAX_CLIENTS")
			}
			c.Game.Players[i].Frags = c.netMessage.ReadInt16()

		case protocol.SvcUpdatePing:
			i = c.netMessage.ReadUint8()
			if i >= protocol.MaxClients {
				qerr.Errorf("CL_ParseServerMessage: svc_updateping > MAX_CLIENTS")
			}
			c.Game.Players[i].Ping = c.netMessage.ReadInt16()

		case protocol.SvcUpdatePL:
			i = c.netMessage.ReadUint8()
			if i >= protocol.MaxClients {
				qerr.Errorf("CL_ParseServerMessage: svc_updatepl > MAX_CLIENTS")
			}
			c.Game.Players[i].PacketLoss = byte(c.netMessage.ReadUint8())

		case protocol.SvcUpdateEnterTime:
			// time is sent over as seconds ago
			i = c.netMessage.ReadUint8()
			if i >= protocol.MaxClients {
				qerr.Errorf("CL_ParseServerMessage: svc_updateentertime > MAX_CLIENTS")
			}
			now := c.Session.RealTime
			if c.Session.DemoPlayback {
				now = c.Session.DemoTime
			}
			c.Game.Players[i].EnterTime = float32(now - float64(c.netMessage.ReadFloat32()))

		case protocol.SvcSpawnBaseline:
			i = c.netMessage.ReadInt16()
			if i < 0 || i >= maxEntities {
				qerr.Errorf("CL_ParseServerMessage: svc_spawnbaseline entity %d out of range", i)
			}
			c.parseBaseline(&c.entities[i].baseline)

		case protocol.SvcSpawnStatic:
			if !c.parseStatic() {
				qerr.Errorf("CL_ParseServerMessage: CL_ParseStatic() failed")
			}

		case protocol.SvcTempEntity:
			c.parseTempEntity()

		case protocol.SvcKilledMonster:
			c.Game.Stats[protocol.StatMonsters]++

		case protocol.SvcFoundSecret:
			c.Game.Stats[protocol.StatSecrets]++

		case protocol.SvcUpdateStat:
			i = c.netMessage.ReadUint8()
			j = c.netMessage.ReadUint8()
			c.setStat(i, j)

		case protocol.SvcUpdateStatLong:
			i = c.netMessage.ReadUint8()
			j = c.netMessage.ReadInt32()
			c.setStat(i, j)

		case protocol.SvcSpawnStaticSound:
			c.parseStaticSound()

		case protocol.SvcCDTrack:
			c.Game.cdTrack = c.netMessage.ReadUint8()

		case protocol.SvcIntermission:
			c.Game.Intermission = 1
			if c.Session.DemoPlayback {
				c.Game.CompletedTime = int(c.Session.DemoTime)
			} else {
				c.Game.CompletedTime = int(c.Session.RealTime)
			}
			c.Game.SoloCompletedTime = int(c.Game.ServerTime)
			c.renderer.RecalcView = 1 // go to full screen
			for i = 0; i < 3; i++ {
				c.Game.simOrigin[i] = c.readCoord()
			}
			for i = 0; i < 3; i++ {
				c.Game.simAngles[i] = c.readAngle()
			}
			c.Game.SimVelocity = qmath.Vec3{}
			c.execTrigger("f_mapend")

		case protocol.SvcFinale:
			c.Game.Intermission = 2
			if c.Session.DemoPlayback {
				c.Game.CompletedTime = int(c.Session.DemoTime)
			} else {
				c.Game.CompletedTime = int(c.Session.RealTime)
			}
			c.Game.SoloCompletedTime = int(c.Game.ServerTime)
			c.renderer.RecalcView = 1 // go to full screen
			c.centerPrint(c.netMessage.ReadString())

		case protocol.SvcSellScreen:
			cmd.ExecuteString("help")

		case protocol.SvcSmallKick:
			c.Game.idealPunchAngle = -2

		case protocol.SvcBigKick:
			c.Game.idealPunchAngle = -4

		case protocol.SvcMuzzleFlash:
			c.muzzleFlash()

		case protocol.SvcUpdateUserInfo:
			c.updateUserInfo()

		case protocol.SvcSetInfo:
			c.setInfo()

		case protocol.SvcServerInfo:
			c.parseServerInfoChange()

		case protocol.SvcDownload:
			c.parseDownload()

		case protocol.SvcPlayerInfo:
			c.parsePlayerInfo()

		case protocol.SvcNails:
			c.parseProjectiles(false)

		case protocol.SvcNails2:
			if !c.Session.mvdPlayback {
				qerr.Errorf("CL_ParseServerMessage: svc_nails2 without cls.mvdplayback")
			}
			c.parseProjectiles(true)

		case protocol.SvcChokeCount: // some preceding packets were choked
			i = c.netMessage.ReadUint8()
			for j = c.Session.NetChan.IncomingAcknowledged - 1; i > 0 && j > c.Session.NetChan.OutgoingSequence-protocol.UpdateBackup; j-- {
				if c.Game.Frames[j&protocol.UpdateMask].receivedTime != -3 {
					c.Game.Frames[j&protocol.UpdateMask].receivedTime = -2
					i--
				}
			}

		case protocol.SvcModelList:
			c.parseModelList(0)

		case protocol.SvcFTEModelListShort:
			if c.Session.Extensions&protocol.FTEXModelDouble == 0 {
				qerr.Errorf("Got unexpected svcfte_modellistshort")
			}
			c.parseModelList(1)

		case protocol.SvcSoundList:
			c.parseSoundList()

		case protocol.SvcPacketEntities:
			c.parsePacketEntities(false)

		case protocol.SvcDeltaPacketEntities:
			c.parsePacketEntities(true)

		case protocol.SvcMaxSpeed:
			c.Game.maxSpeed = c.netMessage.ReadFloat32()

		case protocol.SvcEntGravity:
			c.Game.entGravity = c.netMessage.ReadFloat32()

		case protocol.SvcSetPause:
			if c.netMessage.ReadUint8() != 0 {
				c.Game.Paused |= pausedServer
			} else {
				c.Game.Paused &^= pausedServer
			}

		case protocol.SvcFTELightStyleCol:
			if c.Session.Extensions&protocol.FTEXLightStyleColour == 0 {
				qerr.Errorf("Got unexpected svcfte_lightstylecol")
			}
			i = c.netMessage.ReadUint8()
			if i >= protocol.MaxLightStyles {
				qerr.Errorf("svc_lightstyle > MAX_LIGHTSTYLES")
			}
			c.netMessage.ReadUint8() // Discard the colour
			c.Scene.LightStyles[i].Map = qtext.Truncate(c.netMessage.ReadString(), protocol.MaxStyleString)
			c.Scene.LightStyles[i].Length = len(c.Scene.LightStyles[i].Map)

		case protocol.SvcFTESpawnStatic2:
			if c.Session.Extensions&protocol.FTEXSpawnBaseline2 == 0 {
				qerr.Errorf("Got unexpected svcfte_spawnstatic2")
			}
			c.parseSpawnStatic2()

		case protocol.SvcFTESpawnBaseline2:
			if c.Session.Extensions&protocol.FTEXSpawnBaseline2 == 0 {
				qerr.Errorf("Got unexpected svcfte_spawnbaseline2")
			}
			c.parseSpawnBaseline2()

		case protocol.SvcFTEUpdateStatFloat:
			if c.Session.Extensions&protocol.FTEXCSQC == 0 {
				qerr.Errorf("Got unexpected svcfte_updatestatfloat")
			}
			i = c.netMessage.ReadUint8()
			f := c.netMessage.ReadFloat32()
			c.setStat(i, int(f))

		case protocol.SvcQizmoVoice:
			c.parseQizmoVoice()
		}

		// C never updates prevcmd, so the error above always says -1

		if c.Session.demoRecording {
			if c.Session.demoMessage.Size == 0 {
				c.Session.demoMessage.Init(c.Session.demoMessageData[:])
				c.Session.demoMessage.Write(c.netMessage.Data[:8])
			}
			if svc == protocol.SvcDeltaPacketEntities {
				c.writeDemoEntities()
			} else {
				c.Session.demoMessage.Write(c.netMessage.Data[msgSvcStart:c.netMessage.ReadPos])
			}
		}
	}

	if c.Session.demoRecording {
		if c.Session.demoMessage.Size != 0 {
			c.writeDemoMessage(&c.Session.demoMessage)
		}
	}

	c.SetSolidEntities()
}
