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

package engine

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

var svc_strings = []string{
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

func (c *Client) MSG_ReadCoord() float32 {
	if c.Cls.Ftexsupported&protocol.FTEXFloatCoords != 0 {
		return c.cl_net_message.ReadFloat32()
	}
	return float32(float64(c.cl_net_message.ReadInt16()) * (1.0 / 8))
}

func (c *Client) MSG_ReadAngle() float32 {
	if c.Cls.Ftexsupported&protocol.FTEXFloatCoords != 0 {
		return c.cl_net_message.ReadAngle16()
	}
	return float32(float64(c.cl_net_message.ReadInt8()) * (360.0 / 256))
}

// MSG_WriteCoord and MSG_WriteAngle write what MSG_ReadCoord and
// MSG_ReadAngle read back on this connection.
func (c *Client) MSG_WriteCoord(buf *protocol.Buffer, f float32) {
	if c.Cls.Ftexsupported&protocol.FTEXFloatCoords != 0 {
		buf.WriteFloat32(f)
	} else {
		buf.WriteCoord(f)
	}
}

func (c *Client) MSG_WriteAngle(buf *protocol.Buffer, f float32) {
	if c.Cls.Ftexsupported&protocol.FTEXFloatCoords != 0 {
		buf.WriteAngle16(f)
	} else {
		buf.WriteAngle(f)
	}
}

//=============================================================================

func (c *Client) CL_CalcNet() int {
	for i := c.Cls.Netchan.OutgoingSequence - protocol.UpdateBackup + 1; i <= c.Cls.Netchan.OutgoingSequence; i++ {
		frame := &c.Cl.Frames[i&protocol.UpdateMask]
		if frame.receivedtime == -1 {
			c.Packet_latency[i&NET_TIMINGSMASK] = 9999 // dropped
		} else if frame.receivedtime == -2 {
			c.Packet_latency[i&NET_TIMINGSMASK] = 10000 // choked
		} else if frame.receivedtime == -3 {
			c.Packet_latency[i&NET_TIMINGSMASK] = -1 // choked by c2spps
		} else if frame.invalid {
			c.Packet_latency[i&NET_TIMINGSMASK] = 9998 // invalid delta
		} else {
			c.Packet_latency[i&NET_TIMINGSMASK] = int((frame.receivedtime - frame.senttime) * 20)
		}
	}

	lost, packetcount := 0, 0
	for a := 0; a < NET_TIMINGS; a++ {
		if cl_oldPL.Float() == 0 && a < protocol.UpdateBackup && (c.Cls.Realtime-
			c.Cl.Frames[(c.Cls.Netchan.OutgoingSequence-a)&protocol.UpdateMask].senttime) < float64(c.Cls.latency) {
			continue
		}
		i := (c.Cls.Netchan.OutgoingSequence - a) & NET_TIMINGSMASK
		if c.Packet_latency[i] == 9999 {
			lost++
		}
		if c.Packet_latency[i] != -1 { // don't count packets choked by c2spps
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
func (c *Client) CL_CheckOrDownloadFile(filename string) bool {
	if strings.Contains(filename, "..") {
		console.Printf("Refusing to download a path with ..\n")
		return true
	}

	if fs.Exists(filename) {
		// it exists, no need to download
		return true
	}

	// ZOID - can't download when recording
	if c.Cls.demorecording {
		console.Printf("Unable to download %s in record mode.\n", c.Cls.Downloadname)
		return true
	}
	// ZOID - can't download when playback
	if c.Cls.Demoplayback {
		return true
	}

	c.Cls.Downloadname = filename
	console.Printf("Downloading %s...\n", c.Cls.Downloadname)
	c.Cls.Downloadrate = 0
	c.Cls.downloadstarttime = sys.Seconds()

	// download to a temp name, and only rename to the real name when done,
	// so if interrupted a runt file wont be left
	c.Cls.downloadtempname = qtext.TruncateStripExt(c.Cls.Downloadname, qtext.MaxOSPath) + ".tmp"

	buf := fmt.Sprintf("%cdownload %s", protocol.ClcStringCmd, c.Cls.Downloadname)
	if len(buf) < 1500 {
		NetQW_AppendReliableBuffer(c.Cls.Netqw, append([]byte(buf), 0))
		c.Cls.downloadnumber++
		return false
	}
	return true
}

func (c *Client) Model_NextDownload() {
	if c.Cls.downloadnumber == 0 {
		console.Printf("Checking models...\n")
		c.Cls.downloadnumber = 1
	}

	c.Cls.downloadtype = dl_model
	for ; c.Cls.downloadnumber < protocol.MaxModels && c.Cl.Model_name[c.Cls.downloadnumber] != ""; c.Cls.downloadnumber++ {
		if strings.Contains(c.Cl.Model_name[c.Cls.downloadnumber], "*") {
			continue // inline brush model
		}
		if !c.CL_CheckOrDownloadFile(c.Cl.Model_name[c.Cls.downloadnumber]) {
			return // started a download
		}
	}

	if !c.Com_serveractive {
		mapnamestr := qtext.TruncateStripExt(qtext.FileName(c.Cl.Model_name[1]), qtext.MaxQPath)
		Mapname.ForceSet(mapnamestr)
		c.renderer.PreMapLoad()
	}

	for i := 1; i < protocol.MaxModels; i++ {
		if c.Cl.Model_name[i] == "" {
			break
		}

		c.Cl.Model_precache[i] = model.ForName(c.Cl.Model_name[i], false)

		if strings.HasPrefix(c.Cl.Model_name[i], "progs/v_") {
			switch c.Cl.Model_name[i][8:] {
			case "axe.mdl":
				c.Cl.weapon_to_model_index[0] = i
			case "shot.mdl":
				c.Cl.weapon_to_model_index[1] = i
			case "shot2.mdl":
				c.Cl.weapon_to_model_index[2] = i
			case "nail.mdl":
				c.Cl.weapon_to_model_index[3] = i
			case "nail2.mdl":
				c.Cl.weapon_to_model_index[4] = i
			case "rock.mdl":
				c.Cl.weapon_to_model_index[5] = i
			case "rock2.mdl":
				c.Cl.weapon_to_model_index[6] = i
			case "light.mdl":
				c.Cl.weapon_to_model_index[7] = i
			}
		}

		if c.Cl.Model_precache[i] == nil {
			console.Printf("\nThe required model file '%s' could not be found or downloaded.\n\n", c.Cl.Model_name[i])
			c.Host_EndGame()
			return
		}
	}

	// all done
	c.Cl.Worldmodel = c.Cl.Model_precache[1]
	if c.Cl.Worldmodel == nil {
		qerr.Errorf("Model_NextDownload: NULL worldmodel")
	}

	c.renderer.NewMap(c.Cl.Worldmodel, c.Cl.Model_precache[:])
	c.TP_NewMap()
	c.MT_NewMap()
	c.Stats_NewMap()
	c.renderer.FlatNewMap(Mapname.String())

	if c.Cls.Netqw != nil {
		// done with modellist, request first of static signon messages
		buf := fmt.Sprintf("%cprespawn %d 0 %d", protocol.ClcStringCmd, c.Cl.servercount, int32(c.Cl.Worldmodel.Checksum2))
		if len(buf) < 128 {
			NetQW_AppendReliableBuffer(c.Cls.Netqw, append([]byte(buf), 0))
		}
	}
}

func (c *Client) Sound_NextDownload() {
	if c.Cls.downloadnumber == 0 {
		console.Printf("Checking sounds...\n")
		c.Cls.downloadnumber = 1
	}

	c.Cls.downloadtype = dl_sound
	for ; c.Cls.downloadnumber < protocol.MaxSounds && c.Cl.sound_name[c.Cls.downloadnumber] != ""; c.Cls.downloadnumber++ {
		s := c.Cl.sound_name[c.Cls.downloadnumber]
		if !c.CL_CheckOrDownloadFile(fmt.Sprintf("sound/%s", s)) {
			return // started a download
		}
	}

	for i := 1; i < protocol.MaxSounds; i++ {
		if c.Cl.sound_name[i] == "" {
			break
		}
		c.Cl.sound_precache[i] = c.mixer.Precache(c.Cl.sound_name[i])
	}

	// done with sounds, request models now
	c.Cl.Model_precache = [protocol.MaxModels]*model.Model{}
	for i := range c.Cl_modelindices {
		c.Cl_modelindices[i] = -1
	}

	if c.Cls.Netqw != nil {
		buf := fmt.Sprintf("%cmodellist %d %d", protocol.ClcStringCmd, c.Cl.servercount, 0)
		if len(buf) < 128 {
			NetQW_AppendReliableBuffer(c.Cls.Netqw, append([]byte(buf), 0))
		}
	}
}

func (c *Client) CL_RequestNextDownload() {
	switch c.Cls.downloadtype {
	case dl_single:
	case dl_model:
		c.Model_NextDownload()
	case dl_sound:
		c.Sound_NextDownload()
	default:
		console.DPrintf("Unknown download type.\n")
	}
}

func (c *Client) cl_downloadPath(name string) string {
	if !strings.HasPrefix(name, "skins/") {
		return c.Cls.gamedir + "/" + name
	}
	return "qw/" + name
}

func (c *Client) CL_OpenDownloadFile() bool {
	name := qtext.Truncate(c.cl_downloadPath(c.Cls.downloadtempname), 1024)
	fs.CreatePath(name)
	f, err := os.Create(name)
	if err == nil {
		c.Cls.Download = f
		return true
	}
	console.ErrorPrintf("Failed to open output file \"%s\" for writing.\n", name)
	return false
}

// Close download: rename .tmp on completion, else delete.
func (c *Client) CL_CleanupActiveDownload(completed bool) {
	if c.Cls.Download == nil {
		return
	}
	c.Cls.Download.Close()
	c.Cls.Download = nil

	oldn := qtext.Truncate(c.cl_downloadPath(c.Cls.downloadtempname), qtext.MaxOSPath)

	if completed {
		if c.Cls.downloadtempname != c.Cls.Downloadname {
			newn := qtext.Truncate(c.cl_downloadPath(c.Cls.Downloadname), qtext.MaxOSPath)
			if sys.Rename(oldn, newn) != nil {
				console.Printf("failed to rename.\n")
			}
		}
	} else {
		os.Remove(oldn)
	}
	c.Cls.Downloadpercent = 0
}

func (c *Client) CL_FinishDownloadFile() {
	c.CL_CleanupActiveDownload(true)
	c.CL_RequestNextDownload()
}

const (
	FTECHUNKSIZE = 1024
	FTEMAXBLOCKS = 1024 // must be a power of two
)

func (c *Client) CL_NextChunkToRequest() int {
	total_blocks := (c.chunked_size + FTECHUNKSIZE - 1) / FTECHUNKSIZE
	for i := 0; i < FTEMAXBLOCKS; i++ {
		c.chunked_block_cycle++
		b := (c.chunked_block_cycle & (FTEMAXBLOCKS - 1)) + c.chunked_first_block
		if b >= total_blocks {
			continue
		}
		if c.chunked_received[b&(FTEMAXBLOCKS-1)] == 0 {
			return b
		}
	}
	return -1
}

func (c *Client) CL_SendChunkRequest(chunknum int) {
	if c.Cls.Netqw == nil {
		return
	}
	buf := fmt.Sprintf("%cnextdl %d %d %d", protocol.ClcStringCmd, chunknum, c.Cls.Downloadpercent, c.chunked_download_number)
	if len(buf) < 64 {
		if chunknum < 0 {
			NetQW_AppendReliableBuffer(c.Cls.Netqw, append([]byte(buf), 0))
		} else {
			NetQW_AppendUnreliableBuffer(c.Cls.Netqw, append([]byte(buf), 0))
		}
	}
}

func (c *Client) CL_SendChunkedDownloadRequests() {
	const chunks_per_tick = 30 // matches mvdsv sv_downloadchunksperframe cap

	if c.Cls.Download == nil {
		return
	}
	if c.Cls.Ftexsupported&protocol.FTEXChunkedDownloads == 0 {
		return
	}

	if c.Cls.Netqw != nil {
		now := sys.Seconds()
		interval := float64(NetQW_GetFrameTime(c.Cls.Netqw)) / 1000000.0
		if now-c.chunked_last_push_time < interval {
			return
		}
		c.chunked_last_push_time = now
	}

	for j := 0; j < chunks_per_tick; j++ {
		i := c.CL_NextChunkToRequest()
		if i < 0 {
			c.CL_SendChunkRequest(-1)
			c.Cls.Downloadpercent = 100
			c.CL_FinishDownloadFile()
			return
		}
		c.CL_SendChunkRequest(i)
	}
}

func (c *Client) CL_ChunkedDownloadHeader(filesize int, filename string) {
	if c.Cls.Download != nil {
		if filesize != -3 {
			console.Printf("cls.download shouldn't have been set\n")
		}
		c.Cls.Download.Close()
		c.Cls.Download = nil
		c.Cls.Downloadpercent = 0
	}

	if c.Cls.Demoplayback {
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
		c.CL_RequestNextDownload()
		return
	}

	if !c.CL_OpenDownloadFile() {
		c.CL_RequestNextDownload()
		return
	}

	c.Cls.Downloadpercent = 0
	c.chunked_download_number++
	c.chunked_size = filesize
	c.chunked_received_bytes = 0
	c.chunked_first_block = 0
	c.chunked_block_cycle = -1 // first request asks for block 0
	c.chunked_received = [FTEMAXBLOCKS]int{}
}

func (c *Client) CL_ChunkedDownloadData(chunknum int) {
	var data [FTECHUNKSIZE]byte

	c.cl_net_message.ReadBytes(data[:])

	if c.Cls.Download == nil || c.Cls.Demoplayback {
		return
	}
	if chunknum < c.chunked_first_block {
		return
	}
	if chunknum-c.chunked_first_block >= FTEMAXBLOCKS {
		return
	}
	if int64(chunknum)*FTECHUNKSIZE >= int64(c.chunked_size) {
		return
	}
	if c.chunked_received[chunknum&(FTEMAXBLOCKS-1)] != 0 {
		return
	}

	c.chunked_received_bytes += FTECHUNKSIZE
	c.chunked_received[chunknum&(FTEMAXBLOCKS-1)] = 1
	for c.chunked_received[c.chunked_first_block&(FTEMAXBLOCKS-1)] != 0 {
		c.chunked_received[c.chunked_first_block&(FTEMAXBLOCKS-1)] = 0
		c.chunked_first_block++
	}

	c.Cls.Download.Seek(int64(chunknum)*FTECHUNKSIZE, io.SeekStart)
	if c.chunked_size-chunknum*FTECHUNKSIZE < FTECHUNKSIZE {
		c.Cls.Download.Write(data[:c.chunked_size-chunknum*FTECHUNKSIZE])
	} else {
		c.Cls.Download.Write(data[:])
	}

	if c.chunked_size > 0 {
		// 64-bit math to avoid int32 wrap on files >21 MB
		c.Cls.Downloadpercent = int((int64(c.chunked_received_bytes) * 100) / int64(c.chunked_size))
	}
	elapsed := sys.Seconds() - c.Cls.downloadstarttime
	if elapsed > 0 {
		c.Cls.Downloadrate = int(float64(c.chunked_received_bytes) / 1024.0 / elapsed)
	}
}

func (c *Client) CL_ParseFTEChunkedDownload() {
	chunknum := c.cl_net_message.ReadInt32()
	if chunknum < 0 {
		filesize := c.cl_net_message.ReadInt32()
		filename := c.cl_net_message.ReadString()
		c.CL_ChunkedDownloadHeader(filesize, filename)
		return
	}
	c.CL_ChunkedDownloadData(chunknum)
}

// OOB chunks (mvdsv burst format)
func (c *Client) CL_ParseChunkedDownloadOOB() {
	if c.cl_net_message.ReadPos+4 > c.cl_net_message.Size {
		return
	}
	dlnum := c.cl_net_message.ReadInt32()
	if dlnum != c.chunked_download_number {
		console.DPrintf("Dropping stale OOB chunk (dlnum %d vs %d)\n", dlnum, c.chunked_download_number)
		return
	}
	if c.cl_net_message.ReadPos+1 > c.cl_net_message.Size {
		return
	}
	if c.cl_net_message.ReadUint8() != protocol.SvcDownload {
		return
	}
	c.CL_ParseFTEChunkedDownload()
}

func (c *Client) CL_ParseQWDownload() {
	// read the data
	size := c.cl_net_message.ReadInt16()
	percent := c.cl_net_message.ReadUint8()

	if c.Cls.Demoplayback {
		if size > 0 {
			c.cl_net_message.ReadPos += size
		}
		return // not in demo playback
	}

	if size == -1 {
		console.Printf("File not found.\n")
		if c.Cls.Download != nil {
			console.Printf("cls.download shouldn't have been set\n")
			c.Cls.Download.Close()
			c.Cls.Download = nil
		}
		c.CL_RequestNextDownload()
		return
	}

	// open the file if not opened yet
	if c.Cls.Download == nil {
		if !c.CL_OpenDownloadFile() {
			c.cl_net_message.ReadPos += size
			console.Printf("Failed to open %s\n", c.Cls.downloadtempname)
			c.CL_RequestNextDownload()
			return
		}
	}

	c.Cls.Download.Write(c.cl_net_message.Data[c.cl_net_message.ReadPos : c.cl_net_message.ReadPos+size])
	c.cl_net_message.ReadPos += size

	elapsed := sys.Seconds() - c.Cls.downloadstarttime
	bytes, _ := c.Cls.Download.Seek(0, io.SeekCurrent)
	if elapsed > 0 && bytes > 0 {
		c.Cls.Downloadrate = int(float64(bytes) / 1024.0 / elapsed)
	}

	if percent != 100 {
		// request next block
		c.Cls.Downloadpercent = percent
		buf := fmt.Sprintf("%cnextdl", protocol.ClcStringCmd)
		if len(buf) < 128 {
			NetQW_AppendReliableBuffer(c.Cls.Netqw, append([]byte(buf), 0))
		}
	} else {
		c.CL_FinishDownloadFile()
	}
}

func (c *Client) CL_ParseDownload() {
	if c.Cls.Ftexsupported&protocol.FTEXChunkedDownloads != 0 {
		c.CL_ParseFTEChunkedDownload()
	} else {
		c.CL_ParseQWDownload()
	}
}

func (c *Client) CL_NextUpload() {
	if c.upload_data == nil {
		return
	}

	r := min(c.upload_size-c.upload_pos, 768)
	buffer := c.upload_data[c.upload_pos : c.upload_pos+r]

	c.upload_pos += r
	size := c.upload_size
	if size == 0 {
		size = 1
	}
	percent := c.upload_pos * 100 / size

	msg := make([]byte, 0, 4+r)
	msg = append(msg, protocol.ClcUpload)
	msg = binary.LittleEndian.AppendUint16(msg, uint16(r))
	msg = append(msg, byte(percent))
	msg = append(msg, buffer...)
	NetQW_AppendReliableBuffer(c.Cls.Netqw, msg)

	console.DPrintf("UPLOAD: %6d: %d written\n", c.upload_pos-r, r)

	if c.upload_pos != c.upload_size {
		return
	}

	console.Printf("Upload completed\n")

	c.upload_data = nil
	c.upload_pos = 0
	c.upload_size = 0
}

func (c *Client) CL_IsUploading() bool {
	return c.upload_data != nil
}

func (c *Client) CL_StopUpload() {
	c.upload_data = nil
}

func (c *Client) CL_StartUpload(filename string) {
	if c.Cls.State < ca_onserver {
		return // gotta be connected
	}

	if c.CL_IsUploading() {
		c.CL_StopUpload()
	}

	f, size := fs.OpenRead(fmt.Sprintf("%s/%s", fs.BaseDir, filename))
	if size == -1 {
		return
	}

	console.DPrintf("Upload starting of %d...\n", size)

	c.upload_data = make([]byte, size)
	if n, _ := io.ReadFull(f, c.upload_data); n != size {
		f.Close()
		c.CL_StopUpload()
		return
	}
	f.Close()

	c.upload_size = size
	c.upload_pos = 0

	c.CL_NextUpload()
}

/*
=====================================================================
  SERVER CONNECTING MESSAGES
=====================================================================
*/

func (c *Client) CL_ParseServerData() {
	cflag := false

	console.DPrintf("Serverdata packet received.\n")

	// wipe the clientState_t struct
	c.CL_ClearState()

	c.cshift_empty = cshift_t{} // Tonik

	// parse protocol version number
	// allow 2.2 and 2.29 demos to play
	var protover int
	for {
		protover = c.cl_net_message.ReadInt32()
		if protover == protocol.ExtFTEX {
			c.Cls.Ftexsupported = uint32(c.cl_net_message.ReadInt32()) & protocol.FTEXSupported
		} else if protover == protocol.ExtFTE2 {
			c.Cls.fte2supported = uint32(c.cl_net_message.ReadInt32()) & protocol.FTE2Supported
		} else if protover == protocol.ExtMVD1 {
			c.Cls.mvdprotocolextensions1 = uint32(c.cl_net_message.ReadInt32()) & protocol.MVD1Supported
		} else {
			break
		}
	}

	if c.Cls.Ftexsupported&protocol.FTEXTrans != 0 {
		console.Printf("Protocol: modern (FTE_PEXT2)\n")
	} else if c.Cls.Ftexsupported != 0 {
		console.Printf("Protocol: extended QW\n")
	} else {
		console.Printf("Protocol: vanilla 2.40\n")
	}

	if protover != protocol.Version &&
		!(c.Cls.Demoplayback && (protover == 26 || protover == 27 || protover == 28)) {
		qerr.Errorf("Server returned version %d (0x%08x), not %d\nYou probably need to upgrade.\nCheck https://classicq.github.io/", protover, uint32(protover), protocol.Version)
	}

	c.Cl.protoversion = protover

	c.Cl.servercount = c.cl_net_message.ReadInt32()

	// game directory
	str := c.cl_net_message.ReadString()

	c.Cl.Teamfortress = qtext.CompareFold(str, "fortress") == 0
	if c.Cl.Teamfortress {
		cmd.CurrentBuffer = cmd.ServerBuffer // hack
		v_iyaw_cycle.SetFloat(2)
		v_iroll_cycle.SetFloat(0.5)
		v_ipitch_cycle.SetFloat(1)
		v_iyaw_level.SetFloat(0.3)
		v_iroll_level.SetFloat(0.1)
		v_ipitch_level.SetFloat(0.3)
		v_idlescale.SetFloat(0)
	}

	if qtext.CompareFold(c.Cls.Gamedirfile, str) != 0 {
		// save current config
		c.CL_WriteConfiguration()
		c.Cls.Gamedirfile = qtext.Truncate(str, qtext.MaxQPath)
		c.Cls.gamedir = qtext.Truncate(fs.BaseDir+"/"+c.Cls.Gamedirfile, qtext.MaxOSPath)
		cflag = true
	}

	if !c.Com_serveractive {
		fs.SetGameDir(str)
	}

	// run config.cfg and frontend.cfg in the gamedir if they exist
	if Cfg_legacy_exec.Float() != 0 && (cflag || Cfg_legacy_exec.Float() >= 2) {
		fn := qtext.Truncate(c.Cls.gamedir+"/config.cfg", qtext.MaxOSPath)
		cmd.AddText("cl_warncmd 0\n")
		if f, err := os.Open(fn); err == nil {
			f.Close()
			if c.Cls.Gamedirfile == fs.GameDirName {
				cmd.AddText("exec config.cfg\n")
			} else {
				cmd.AddText(fmt.Sprintf("exec ../%s/config.cfg\n", c.Cls.Gamedirfile))
			}
		} else if Cfg_legacy_exec.Float() == 3 && c.Cls.gamedir != "qw" {
			if f, err := os.Open("qw/config.cfg"); err == nil {
				f.Close()
				cmd.AddText("exec config.cfg\n")
			}
		}
		fn = qtext.Truncate(c.Cls.gamedir+"/frontend.cfg", qtext.MaxOSPath)
		if f, err := os.Open(fn); err == nil {
			f.Close()
			if c.Cls.Gamedirfile == fs.GameDirName {
				cmd.AddText("exec frontend.cfg\n")
			} else {
				cmd.AddText(fmt.Sprintf("exec ../%s/frontend.cfg\n", c.Cls.Gamedirfile))
			}
		} else if Cfg_legacy_exec.Float() == 3 && c.Cls.gamedir != "qw" {
			if f, err := os.Open("qw/frontend.cfg"); err == nil {
				f.Close()
				cmd.AddText("exec frontend.cfg\n")
			}
		}
		cmd.AddText("cl_warncmd 1\n")
	}

	// parse player slot, high bit means spectator
	if c.Cls.mvdplayback {
		c.olddemotime = c.cl_net_message.ReadFloat32()
		c.nextdemotime = c.olddemotime
		c.Cls.Netchan.LastReceived = c.olddemotime
		c.Cl.Playernum = protocol.MaxClients - 1
		c.Cl.Spectator = 1
		for i := 0; i < protocol.UpdateBackup; i++ {
			c.Cl.Frames[i].Playerstate[c.Cl.Playernum].pm_type = int(pmove.Spectator)
		}
	} else {
		c.Cl.Playernum = c.cl_net_message.ReadUint8()
		if c.Cl.Playernum&128 != 0 {
			c.Cl.Spectator = 1
			c.Cl.Playernum &^= 128
		}
	}
	c.mixer.ViewEntity = c.Cl.Playernum + 1

	// get the full level name
	str = c.cl_net_message.ReadString()
	c.Cl.Levelname = qtext.Truncate(str, 40)

	// get the movevars
	c.cl_pmove.Vars.Gravity = c.cl_net_message.ReadFloat32()
	c.cl_pmove.Vars.StopSpeed = c.cl_net_message.ReadFloat32()
	c.Cl.maxspeed = c.cl_net_message.ReadFloat32()
	c.cl_pmove.Vars.SpectatorMaxSpeed = c.cl_net_message.ReadFloat32()
	c.cl_pmove.Vars.Accelerate = c.cl_net_message.ReadFloat32()
	c.cl_pmove.Vars.AirAccelerate = c.cl_net_message.ReadFloat32()
	c.cl_pmove.Vars.WaterAccelerate = c.cl_net_message.ReadFloat32()
	c.cl_pmove.Vars.Friction = c.cl_net_message.ReadFloat32()
	c.cl_pmove.Vars.WaterFriction = c.cl_net_message.ReadFloat32()
	c.Cl.entgravity = c.cl_net_message.ReadFloat32()

	// separate the printfs so the server message can have a color
	console.Printf("%s", "\n\n\x1d"+strings.Repeat("\x1e", 36)+"\x1f\n\n")
	console.Printf("%c%s\n", 2, str)

	if c.Cls.Netqw != nil {
		// ask for the sound list next
		c.Cl.sound_name = [protocol.MaxSounds]string{}
		buf := fmt.Sprintf("%csoundlist %d %d", protocol.ClcStringCmd, c.Cl.servercount, 0)
		if len(buf) < 128 {
			NetQW_AppendReliableBuffer(c.Cls.Netqw, append([]byte(buf), 0))
		}
	}

	// now waiting for downloads, etc
	c.Cls.State = ca_onserver
}

func (c *Client) CL_ParseSoundlist() {
	// precache sounds
	numsounds := c.cl_net_message.ReadUint8()

	for {
		str := c.cl_net_message.ReadString()
		if str == "" {
			break
		}
		numsounds++
		if numsounds == protocol.MaxSounds {
			qerr.Errorf("Server sent too many sound_precache")
		}
		c.Cl.sound_name[numsounds] = qtext.Truncate(str, qtext.MaxQPath)
	}

	n := c.cl_net_message.ReadUint8()

	if n != 0 {
		if c.Cls.Netqw != nil {
			buf := fmt.Sprintf("%csoundlist %d %d", protocol.ClcStringCmd, c.Cl.servercount, n)
			if len(buf) < 128 {
				NetQW_AppendReliableBuffer(c.Cls.Netqw, append([]byte(buf), 0))
			}
		}
		return
	}

	c.Cls.downloadnumber = 0
	c.Cls.downloadtype = dl_sound
	c.Sound_NextDownload()
}

func (c *Client) CL_ParseModellist(extended int) {
	// precache models and note certain default indexes
	var nummodels int
	if extended != 0 {
		nummodels = int(uint16(c.cl_net_message.ReadInt16()))
	} else {
		nummodels = c.cl_net_message.ReadUint8()
	}

	for {
		str := c.cl_net_message.ReadString()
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
			c.Cl.Model_name[nummodels] = qtext.Truncate(c.Cl.Model_name[1]+str, qtext.MaxQPath)
		} else {
			c.Cl.Model_name[nummodels] = qtext.Truncate(str, qtext.MaxQPath)
			for i := 0; i < int(cl_num_modelindices); i++ {
				if c.cl_modelnames[i] == c.Cl.Model_name[nummodels] {
					c.Cl_modelindices[i] = nummodels
					break
				}
			}
		}
	}

	if nummodels+1 < protocol.MaxModels {
		c.Cl.Model_name[nummodels+1] = ""
	}

	if n := c.cl_net_message.ReadUint8(); n != 0 {
		// preserve high byte for MODELDBL resume past 255
		next_index := (nummodels & 0xff00) + n
		if c.Cls.Netqw != nil {
			buf := fmt.Sprintf("%cmodellist %d %d", protocol.ClcStringCmd, c.Cl.servercount, next_index)
			if len(buf) < 128 {
				NetQW_AppendReliableBuffer(c.Cls.Netqw, append([]byte(buf), 0))
			}
		}
		return
	}

	c.Cls.downloadnumber = 0
	c.Cls.downloadtype = dl_model
	c.Model_NextDownload()
}

func (c *Client) CL_ParseBaseline(es *protocol.EntityState) {
	es.ModelIndex = c.cl_net_message.ReadUint8()
	es.Frame = c.cl_net_message.ReadUint8()
	es.Colormap = c.cl_net_message.ReadUint8()
	es.SkinNum = c.cl_net_message.ReadUint8()
	for i := 0; i < 3; i++ {
		es.Origin[i] = c.MSG_ReadCoord()
		es.Angles[i] = c.MSG_ReadAngle()
	}
}

func (c *Client) CL_FreeStatics() {
	c.Cl.first_static = nil
	c.Cl.last_static = nil
}

func (c *Client) cl_linkStatic(sent *static_entity) {
	if c.Cl.first_static == nil {
		c.Cl.first_static = sent
		c.Cl.last_static = sent
	} else {
		c.Cl.last_static.next = sent
		c.Cl.last_static = sent
	}
}

// Static entities are non-interactive world objects like torches
func (c *Client) CL_ParseStatic() bool {
	var es protocol.EntityState

	sent := &static_entity{}

	c.CL_ParseBaseline(&es)

	ent := &sent.ent

	// copy it to the current state
	ent.Model = c.Cl.Model_precache[es.ModelIndex]
	ent.Frame = es.Frame
	ent.SkinNum = es.SkinNum

	ent.Origin = es.Origin
	ent.Angles = es.Angles

	c.renderer.AddEfrags(ent)

	c.cl_linkStatic(sent)

	return true
}

func (c *Client) CL_ParseStaticSound() {
	var org qmath.Vec3

	for i := 0; i < 3; i++ {
		org[i] = c.MSG_ReadCoord()
	}
	sound_num := c.cl_net_message.ReadUint8()
	vol := c.cl_net_message.ReadUint8()
	atten := c.cl_net_message.ReadUint8()

	if cl_staticsounds.Float() != 0 {
		c.mixer.StartStatic(c.Cl.sound_precache[sound_num], org, float32(vol), float32(atten))
	}
}

/*
=====================================================================
ACTION MESSAGES
=====================================================================
*/

func (c *Client) CL_ParseStartSoundPacket() {
	var pos qmath.Vec3

	channel := c.cl_net_message.ReadInt16()

	volume := protocol.DefaultSoundVolume
	if channel&protocol.SndVolume != 0 {
		volume = c.cl_net_message.ReadUint8()
	}

	var attenuation float32 = protocol.DefaultSoundAttenuation
	if channel&protocol.SndAttenuation != 0 {
		attenuation = float32(float64(c.cl_net_message.ReadUint8()) / 64.0)
	}

	sound_num := c.cl_net_message.ReadUint8()

	for i := 0; i < 3; i++ {
		pos[i] = c.MSG_ReadCoord()
	}

	ent := (channel >> 3) & 1023
	channel &= 7

	if ent > CL_MAX_EDICTS {
		qerr.Errorf("CL_ParseStartSoundPacket: ent = %d", ent)
	}

	if c.Cls.mvdplayback {
		tracknum := c.Cam_TrackNum()
		if c.Cl.Spectator != 0 && tracknum != -1 && ent == tracknum+1 {
			ent = c.Cl.Playernum + 1
		}
	}

	c.mixer.Start(ent, channel, c.Cl.sound_precache[sound_num], pos, float32(float64(volume)/255.0), attenuation)

	if ent == c.Cl.Playernum+1 {
		c.TP_CheckPickupSound(c.Cl.sound_name[sound_num], pos)
	}
}

// Server information pertaining to this client only, sent every frame
func (c *Client) CL_ParseClientdata() {
	// calculate simulated time of message
	c.oldparsecountmod = c.parsecountmod

	newparsecount := c.Cls.Netchan.IncomingAcknowledged
	if c.Cls.mvdplayback {
		c.Cl.oldparsecount = newparsecount - 1
	} else {
		c.Cl.oldparsecount = c.Cl.Parsecount
	}
	c.Cl.Parsecount = newparsecount
	c.parsecountmod = c.Cl.Parsecount & protocol.UpdateMask
	frame := &c.Cl.Frames[c.parsecountmod]

	if c.Cls.mvdplayback {
		frame.senttime = c.Cls.Realtime - c.Cls.Frametime
	}

	c.parsecounttime = c.Cl.Frames[c.parsecountmod].senttime

	frame.receivedtime = c.Cls.Realtime

	// calculate latency
	latency := float32(frame.receivedtime - frame.senttime)

	if latency >= 0 && latency <= 1 {
		// drift the average latency towards the observed latency
		if latency < c.Cls.latency {
			c.Cls.latency = latency
		} else {
			c.Cls.latency = float32(float64(c.Cls.latency) + 0.001) // drift up, so correction is needed
		}
	}
}

// allkeys stands for the NULL key of C: everything changed
func (c *Client) CL_ProcessUserInfo(slot int, player *Player_info_t, key string, allkeys bool) {
	player.Name = qtext.Truncate(protocol.InfoValue(player.userinfo, "name"), MAX_SCOREBOARDNAME)

	if player.Name == "" && player.userid != 0 && len(player.userinfo) >= protocol.MaxInfoString-17 {
		// somebody's trying to hide himself by overloading userinfo
		player.Name = " "
	}

	player.Real_topcolor = byte(qtext.Atoi(protocol.InfoValue(player.userinfo, "topcolor")))
	player.Real_bottomcolor = byte(qtext.Atoi(protocol.InfoValue(player.userinfo, "bottomcolor")))
	player.Team = protocol.InfoValue(player.userinfo, "team")

	if protocol.InfoValue(player.userinfo, "*spectator") != "" {
		player.Spectator = 1
	} else {
		player.Spectator = 0
	}

	if slot == c.Cl.Playernum && player.Name != "" {
		c.Cl.Spectator = int(player.Spectator)
		if c.Cl.Spectator == 0 && c.Cls.Netqw != nil {
			NetQW_UnlockMovement(c.Cls.Netqw)
		}
	}

	c.Sb_updates = 0

	colourschanged := allkeys || key == "topcolor" || key == "bottomcolor"
	teamchanged := allkeys || key == "team"

	update_skin := allkeys ||
		(player.Spectator == 0 && (key == "skin" || colourschanged || teamchanged))

	if (c.Cl.Spectator != 0 && c.Cam_TrackNum() == slot) || c.Cl.Playernum == -1 || slot == c.Cl.Playernum {
		if teamchanged {
			c.TP_RecalculateSkins()
			c.TP_RecalculateColours()
		}
	} else {
		if update_skin {
			c.TP_CalculateSkinForPlayer(uint(slot))
		}
		if colourschanged || teamchanged {
			c.TP_CalculateColoursForPlayer(uint(slot))
		}
	}
}

func (c *Client) cl_playerSlot(player *Player_info_t) int {
	for i := range c.Cl.Players {
		if &c.Cl.Players[i] == player {
			return i
		}
	}
	return -1
}

func (c *Client) CL_PlayerEnterSlot(player *Player_info_t) {
	player.ignored = false
	slot := c.cl_playerSlot(player)
	c.oldplayerstates[slot] = player_state_t{}
	c.Stats_EnterSlot(slot)
}

func CL_PlayerLeaveSlot(player *Player_info_t) {
}

func (c *Client) CL_UpdateUserinfo() {
	slot := c.cl_net_message.ReadUint8()
	if slot >= protocol.MaxClients {
		qerr.Errorf("CL_ParseServerMessage: svc_updateuserinfo > MAX_CLIENTS")
	}

	player := &c.Cl.Players[slot]

	was_empty_slot := player.Name == ""

	player.userid = c.cl_net_message.ReadInt32()
	player.userinfo = qtext.Truncate(c.cl_net_message.ReadString(), protocol.MaxInfoString)

	c.CL_ProcessUserInfo(slot, player, "", true)

	if player.Name != "" && was_empty_slot {
		c.CL_PlayerEnterSlot(player)
	} else if player.Name == "" && !was_empty_slot {
		CL_PlayerLeaveSlot(player)
	}
}

func (c *Client) CL_SetInfo() {
	slot := c.cl_net_message.ReadUint8()
	if slot >= protocol.MaxClients {
		qerr.Errorf("CL_ParseServerMessage: svc_setinfo > MAX_CLIENTS")
	}

	player := &c.Cl.Players[slot]

	key := qtext.Truncate(c.cl_net_message.ReadString(), protocol.MaxInfoString)
	value := qtext.Truncate(c.cl_net_message.ReadString(), protocol.MaxInfoString)

	if !c.Cl.Teamfortress { // don't allow cheating in TF
		console.DPrintf("SETINFO %s: %s=%s\n", player.Name, key, value)
	}

	player.userinfo = protocol.InfoSetStar(player.userinfo, key, value, protocol.MaxInfoString)

	c.CL_ProcessUserInfo(slot, player, key, false)
}

// Called by CL_FullServerinfo_f and CL_ParseServerInfoChange
func (c *Client) CL_ProcessServerInfo() {
	var fpd int

	// game type (sbar code checks it) (GAME_DEATHMATCH default)
	if p := protocol.InfoValue(c.Cl.Serverinfo, "deathmatch"); p != "" {
		if qtext.Atoi(p) != 0 {
			c.Cl.Gametype = protocol.GameDeathmatch
		} else {
			c.Cl.Gametype = protocol.GameCoop
		}
	} else {
		c.Cl.Gametype = protocol.GameDeathmatch
	}

	// server side fps restriction
	c.Cl.maxfps = qtext.ParseFloat(protocol.InfoValue(c.Cl.Serverinfo, "maxfps"))
	maxfps := c.Cl.maxfps
	if maxfps == 0 {
		maxfps = 72
	}
	if net_maxfps.Float() != 0 && net_maxfps.Float() < maxfps {
		maxfps = net_maxfps.Float()
	}
	if maxfps < 30 {
		maxfps = 30
	}
	if c.Cls.Netqw != nil {
		NetQW_SetFPS(c.Cls.Netqw, uint(maxfps))
	}

	if c.Cls.Demoplayback {
		c.Cl.watervis = true
		c.Cl.allow_lumas = true
		c.Cl.fbskins = 1
		c.Cl.truelightning = 1
		fpd = 0
	} else if c.Cl.Spectator != 0 {
		c.Cl.watervis = qtext.Atoi(protocol.InfoValue(c.Cl.Serverinfo, "watervis")) != 0
		c.Cl.allow_lumas = true
		c.Cl.fbskins = 1
		c.Cl.truelightning = 1
		fpd = qtext.Atoi(protocol.InfoValue(c.Cl.Serverinfo, "fpd"))
	} else {
		c.Cl.watervis = qtext.Atoi(protocol.InfoValue(c.Cl.Serverinfo, "watervis")) != 0
		c.Cl.allow_lumas = protocol.InfoValue(c.Cl.Serverinfo, "24bit_fbs") == "1"
		if fbskins := protocol.InfoValue(c.Cl.Serverinfo, "fbskins"); fbskins != "" {
			c.Cl.fbskins = qtext.Bound(float32(0), qtext.ParseFloat(fbskins), float32(1))
		} else if c.Cl.Teamfortress {
			c.Cl.fbskins = 0
		} else {
			c.Cl.fbskins = 1
		}
		truelightning := protocol.InfoValue(c.Cl.Serverinfo, "fakeshaft")
		if truelightning == "" {
			truelightning = protocol.InfoValue(c.Cl.Serverinfo, "truelightning")
		}
		if truelightning != "" {
			c.Cl.truelightning = qtext.Bound(float32(0), qtext.ParseFloat(truelightning), float32(1))
		} else {
			c.Cl.truelightning = 1
		}
		fpd = qtext.Atoi(protocol.InfoValue(c.Cl.Serverinfo, "fpd"))
	}

	p := protocol.InfoValue(c.Cl.Serverinfo, "status")
	standby := qtext.CompareFold(p, "standby") == 0
	countdown := qtext.CompareFold(p, "countdown") == 0

	if (c.Cl.Standby || c.Cl.Countdown) && !(standby || countdown) {
		c.Cl.Gametime = 0
		c.Cls.demotimeoffset = c.Cls.realactualdemotime
	}

	c.Cl.Standby = standby
	c.Cl.Countdown = countdown

	if minlight := protocol.InfoValue(c.Cl.Serverinfo, "minlight"); minlight != "" {
		c.Cl.minlight = qtext.Bound(0, qtext.ParseInt(minlight), 255)
	} else {
		c.Cl.minlight = 4
	}

	// ZQuake extension bits
	c.Cl.z_ext = qtext.Atoi(protocol.InfoValue(c.Cl.Serverinfo, "*z_ext"))

	// movement vars for prediction
	c.Cl.bunnyspeedcap = qtext.ParseFloat(protocol.InfoValue(c.Cl.Serverinfo, "pm_bunnyspeedcap"))
	c.cl_pmove.Vars.SlideFix = qtext.ParseInt(protocol.InfoValue(c.Cl.Serverinfo, "pm_slidefix"))
	c.cl_pmove.Vars.AirStep = qtext.ParseInt(protocol.InfoValue(c.Cl.Serverinfo, "pm_airstep"))
	if p := protocol.InfoValue(c.Cl.Serverinfo, "pm_ktjump"); p != "" {
		c.cl_pmove.Vars.KTJump = qtext.ParseFloat(p)
	} else if c.Cl.Teamfortress {
		c.cl_pmove.Vars.KTJump = 0
	} else {
		c.cl_pmove.Vars.KTJump = 0.5
	}

	// deathmatch and teamplay
	c.Cl.deathmatch = qtext.Atoi(protocol.InfoValue(c.Cl.Serverinfo, "deathmatch"))
	teamplay := qtext.Atoi(protocol.InfoValue(c.Cl.Serverinfo, "teamplay"))

	// update skins if needed
	skin_refresh := (teamplay == 0) != (c.Cl.Teamplay == 0) || ((fpd^c.Cl.fpd)&(FPD_NO_FORCE_COLOR|FPD_NO_FORCE_SKIN)) != 0
	c.Cl.Teamplay = teamplay
	c.Cl.fpd = fpd
	if skin_refresh {
		c.TP_RecalculateColours()
		c.TP_RecalculateSkins()
	}
}

func (c *Client) CL_ParseServerInfoChange() {
	key := qtext.Truncate(c.cl_net_message.ReadString(), protocol.MaxInfoString)
	value := qtext.Truncate(c.cl_net_message.ReadString(), protocol.MaxInfoString)

	console.DPrintf("SERVERINFO: %s=%s\n", key, value)

	c.Cl.Serverinfo = protocol.InfoSet(c.Cl.Serverinfo, key, value, protocol.MaxServerInfoString)

	c.CL_ProcessServerInfo()
}

// for CL_ParsePrint
func (c *Client) FlushString(s string, level int, team bool, offset int) {
	if level == protocol.PrintChat {
		console.Printf("%s", TP_ParseWhiteText(s, team, offset))
	} else {
		console.Printf("%s", s)
	}

	if level >= 4 {
		return
	}

	if team {
		level = 4
	}

	c.TP_SearchForMsgTriggers(s[offset:], level)
	c.Stats_ParsePrint(s, level)
}

// Returns the text from the innermost proxy name on, or false when there is
// no QTV prefix.
func SkipQTVLeadingProxies(s string) (string, bool) {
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
						if qtv_skipchained.Float() == 0 {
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

func (c *Client) CL_ParsePrint() {
	flags := 0
	offset := 0

	level := c.cl_net_message.ReadUint8()
	s := c.cl_net_message.ReadString()

	if qtvtmp, ok := SkipQTVLeadingProxies(s); ok {
		name := ""
		column := qtvtmp
		if col := strings.IndexByte(qtvtmp, ':'); col >= 0 {
			column = qtvtmp[col:]
			name = qtext.Truncate(qtvtmp, qtext.Bound(1, col+1, 1024))
		}

		var qtvstr string
		if strings.HasPrefix(s, "#0:qtv_say_game:") {
			qtvstr = fmt.Sprintf("%s%s%s\n", TP_ParseFunChars(qtv_gamechatprefix.String(), false), name, column)
		} else if strings.HasPrefix(s, "#0:qtv_say_team_game:") {
			qtvstr = fmt.Sprintf("%s(%s)%s\n", TP_ParseFunChars(qtv_gamechatprefix.String(), false), name, column)
		} else {
			qtvstr = fmt.Sprintf("%s%s%s\n", TP_ParseFunChars(qtv_chatprefix.String(), false), name, column)
		}
		s = qtext.Truncate(qtvstr, 2048)
	}

	if level == protocol.PrintChat {
		if c.TP_SuppressMessage(&s) {
			return
		}

		flags = c.TP_CategorizeMessage(s, &offset)

		c.FChecks_CheckRequest(s)

		if c.Ignore_Message(s, flags, offset) {
			return
		}

		if flags == 2 {
			tail, ok := c.TP_FilterMessage(s[offset:])
			s = s[:offset] + tail
			if !ok {
				return
			}
		}

		check_flood := c.Ignore_Check_Flood(s, flags, offset)
		if check_flood == IGNORE_NO_ADD {
			return
		} else if check_flood == NO_IGNORE_ADD {
			c.Ignore_Flood_Add(s)
		}

		suppress_talksound := false
		if flags == 2 {
			var tail string
			tail, suppress_talksound = c.TP_CheckSoundTrigger(s[offset:])
			s = s[:offset] + tail
		}

		if cl_chatsound.Float() == 0 || // no sound at all
			(cl_chatsound.Float() == 2 && flags != 2) { // only play sound in mm2
			suppress_talksound = true
		}

		if !suppress_talksound {
			c.mixer.StartLocal("misc/talk.wav")
		}

		if cl_nofake.Float() == 1 || (cl_nofake.Float() == 2 && flags != 2) {
			b := []byte(s)
			for p := range b {
				if b[p] == 0x0D || (b[p] == 0x0A && p+1 < len(b)) {
					b[p] = ' '
				}
			}
			s = string(b)
		}
	}

	if c.Cl.sprint_buf != "" && (level != c.Cl.sprint_level || qtext.At(s, 0) == 1 || qtext.At(s, 0) == 2) {
		c.FlushString(c.Cl.sprint_buf, c.Cl.sprint_level, false, 0)
		c.Cl.sprint_buf = ""
	}

	if qtext.At(s, 0) == 1 || qtext.At(s, 0) == 2 {
		c.FlushString(s, level, flags == 2, offset)
		return
	}

	c.Cl.sprint_buf = qtext.Append(c.Cl.sprint_buf, s, 2048)
	c.Cl.sprint_level = level

	if p := strings.LastIndexByte(c.Cl.sprint_buf, '\n'); p >= 0 {
		str := c.Cl.sprint_buf[:p+1]
		c.Cl.sprint_buf = c.Cl.sprint_buf[p+1:]
		c.FlushString(str, level, flags == 2, offset)
	}
}

func (c *Client) CL_ParseStufftext() {
	s := c.cl_net_message.ReadString()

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
	if c.Cls.Demoplayback && c.Cls.State != Ca_active {
		cmd.ServerBuffer.Execute() // FIXME: execute cbuf_main too?
	}
}

// Called for important messages that should stay in the center of the screen for a few moments
func (c *Client) SCR_CenterPrint(str string) {
	c.Scr_centerstring = qtext.Truncate(str, 1024)
	c.Scr_centertime_off = Scr_centertime.Float()
	c.Scr_centertime_start = float32(c.Cl.Time)

	// count the number of lines for centering
	c.Scr_center_lines = 1
	for i := 0; i < len(str); i++ {
		if str[i] == '\n' {
			c.Scr_center_lines++
		}
	}
}

func (c *Client) CL_SetStat(stat int, value int) {
	if stat < 0 || stat >= protocol.MaxStats {
		qerr.Errorf("CL_SetStat: %d is invalid", stat)
	}

	if c.Cls.mvdplayback {
		// C indexes the players array with lastto unchecked
		if c.Cls.lastto >= 0 && c.Cls.lastto < protocol.MaxClients {
			c.Cl.Players[c.Cls.lastto].stats[stat] = value
		}
		if c.Cam_TrackNum() != c.Cls.lastto {
			return
		}
	}

	c.Sb_updates = 0

	if stat == protocol.StatItems {
		// set flash times
		c.Sb_updates = 0
		for j := 0; j < 32; j++ {
			if value&(1<<j) != 0 && c.Cl.Stats[stat]&(1<<j) == 0 {
				c.Cl.Item_gettime[j] = float32(c.Cl.Time)
			}
		}
	}

	c.Cl.Stats[stat] = value

	if stat == protocol.StatTime && c.Cl.z_ext&protocol.ZExtServerTime != 0 {
		c.Cl.Servertime_works = true
		c.Cl.Servertime = float64(c.Cl.Stats[protocol.StatTime]) * 0.001
	}

	c.TP_StatChanged(stat, value)
}

func (c *Client) CL_MuzzleFlash() {
	var forward qmath.Vec3

	i := c.cl_net_message.ReadInt16()

	if Cl_muzzleflash.Float() == 0 {
		return
	}

	if c.Cl.Validsequence == 0 {
		return
	}

	if uint32(i-1) >= protocol.MaxClients {
		// a monster firing
		num_ent := c.Cl.Frames[c.Cl.Validsequence&protocol.UpdateMask].packet_entities.Count
		for j := 0; j < num_ent; j++ {
			ent := &c.Cl.Frames[c.Cl.Validsequence&protocol.UpdateMask].packet_entities.Entities[j]
			if ent.Number == i {
				dl := c.CL_AllocDlight(-i)
				qmath.AngleVectors(ent.Angles, &forward, nil, nil)
				dl.Origin = qmath.MA(ent.Origin, 18, forward)
				dl.Radius = float32(200 + (sys.Rand() & 31))
				dl.MinLight = 32
				dl.Die = float32(c.Cl.Time + 0.1)
				dl.Type = int(render.LightMuzzleFlash)
				break
			}
		}
		return
	}

	if Cl_muzzleflash.Float() == 2 && i-1 == c.Cl.viewplayernum {
		return
	}

	dl := c.CL_AllocDlight(-i)
	mod := c.parsecountmod
	if c.Cls.mvdplayback {
		mod = c.oldparsecountmod
	}
	state := &c.Cl.Frames[mod].Playerstate[i-1]
	qmath.AngleVectors(state.viewangles, &forward, nil, nil)
	dl.Origin = qmath.MA(state.Origin, 18, forward)
	dl.Radius = float32(200 + (sys.Rand() & 31))
	dl.MinLight = 32
	dl.Die = float32(c.Cl.Time + 0.1)
	dl.Type = int(render.LightMuzzleFlash)
}

func (c *Client) CL_ParseFTESpawnBaseLine2() {
	bits := uint16(c.cl_net_message.ReadInt16())
	// entity number is low 9 bits (mask 511)
	c.CL_ParseDelta(&nullentitystate, &c.cl_entities[bits&511].baseline, int(bits))
}

func (c *Client) CL_ParseFTESpawnStatic2() {
	bits := uint16(c.cl_net_message.ReadInt16())
	es := nullentitystate
	c.CL_ParseDelta(&nullentitystate, &es, int(bits))

	sent := &static_entity{}
	ent := &sent.ent
	ent.Model = c.Cl.Model_precache[es.ModelIndex]
	ent.Frame = es.Frame
	ent.SkinNum = es.SkinNum
	ent.Origin = es.Origin
	ent.Angles = es.Angles
	c.renderer.AddEfrags(ent)

	c.cl_linkStatic(sent)
}

func (c *Client) CL_ParseQizmoVoice() {
	// read the two-byte header
	c.cl_net_message.ReadUint8() // 10-bit block sequence number, strictly increasing
	c.cl_net_message.ReadUint8() // 2-bit sample number, 4 unknown bits

	// 32 bytes of voice data follow
	for i := 0; i < 32; i++ {
		c.cl_net_message.ReadUint8()
	}
}

func (c *Client) SHOWNET(x string) {
	if cl_shownet.Float() == 2 {
		console.Printf("%3d:%s\n", c.cl_net_message.ReadPos-1, x)
	}
}

func (c *Client) CL_ParseServerMessage() {
	var i, j int

	prevcmd := -1

	if cl_shownet.Float() == 1 {
		console.Printf("%d ", c.cl_net_message.Size)
	} else if cl_shownet.Float() == 2 {
		console.Printf("------------------\n")
	}

	c.Cls.demomessage.Size = 0

	dump.Message(c.Cls.Netchan.IncomingSequence, c.cl_net_message.Size)

	c.CL_ParseClientdata()
	c.CL_ClearProjectiles()

	// parse the message
	for {
		if c.cl_net_message.BadRead {
			qerr.Errorf("CL_ParseServerMessage: Bad server message (while parsing %d)", prevcmd)
			break
		}

		msg_svc_start := c.cl_net_message.ReadPos
		svc := c.cl_net_message.ReadUint8()

		if svc == -1 {
			c.cl_net_message.ReadPos++ // so the EOM showner has the right value
			c.SHOWNET("END OF MESSAGE")
			break
		}

		if svc == protocol.SvcQizmoVoice {
			c.SHOWNET("svc_qizmovoice")
		} else if svc < len(svc_strings) {
			c.SHOWNET(svc_strings[svc])
		}

		dump.Svc(svc)

		// other commands
		switch svc {
		default:
			qerr.Errorf("CL_ParseServerMessage: Illegible server message %d\n", svc)

		case protocol.SvcNop:

		case protocol.SvcDisconnect:
			if c.Cls.State == Ca_connected {
				qerr.Errorf("Server disconnected\n" +
					"Server version may not be compatible")
			} else {
				console.DPrintf("Server disconnected\n")
				c.Host_EndGame() // the server will be killed if it tries to kick the local player
				panic(qerr.Abort{})
			}

		case protocol.SvcTime:
			c.cl_net_message.ReadFloat32()

		case protocol.SvcPrint:
			c.CL_ParsePrint()

		case protocol.SvcCenterPrint:
			c.SCR_CenterPrint(c.cl_net_message.ReadString())

		case protocol.SvcStuffText:
			c.CL_ParseStufftext()

		case protocol.SvcDamage:
			c.V_ParseDamage()

		case protocol.SvcServerData:
			cmd.ServerBuffer.Execute() // make sure any stuffed commands are done
			c.CL_ParseServerData()
			c.renderer.RecalcView = 1 // leave full screen intermission

		case protocol.SvcSetAngle:
			if c.Cls.mvdplayback {
				j = c.cl_net_message.ReadUint8()
				c.mvd_fixangle |= 1 << uint(j)
				if j != c.Cam_TrackNum() {
					for i = 0; i < 3; i++ {
						c.MSG_ReadAngle()
					}
				}
			}
			if !c.Cls.mvdplayback || (c.Cls.mvdplayback && j == c.Cam_TrackNum()) {
				for i = 0; i < 3; i++ {
					c.Cl.viewangles[i] = c.MSG_ReadAngle()
				}
				c.mouse.SetAngles(c.Cl.viewangles)
			}

		case protocol.SvcLightStyle:
			i = c.cl_net_message.ReadUint8()
			if i >= protocol.MaxLightStyles {
				qerr.Errorf("svc_lightstyle > MAX_LIGHTSTYLES")
			}
			c.Cl_scene.LightStyles[i].Map = qtext.Truncate(c.cl_net_message.ReadString(), protocol.MaxStyleString)
			c.Cl_scene.LightStyles[i].Length = len(c.Cl_scene.LightStyles[i].Map)

		case protocol.SvcSound:
			c.CL_ParseStartSoundPacket()

		case protocol.SvcStopSound:
			i = c.cl_net_message.ReadInt16()
			c.mixer.Stop(i>>3, i&7)

		case protocol.SvcUpdateFrags:
			c.Sb_updates = 0
			i = c.cl_net_message.ReadUint8()
			if i >= protocol.MaxClients {
				qerr.Errorf("CL_ParseServerMessage: svc_updatefrags > MAX_CLIENTS")
			}
			c.Cl.Players[i].Frags = c.cl_net_message.ReadInt16()

		case protocol.SvcUpdatePing:
			i = c.cl_net_message.ReadUint8()
			if i >= protocol.MaxClients {
				qerr.Errorf("CL_ParseServerMessage: svc_updateping > MAX_CLIENTS")
			}
			c.Cl.Players[i].Ping = c.cl_net_message.ReadInt16()

		case protocol.SvcUpdatePL:
			i = c.cl_net_message.ReadUint8()
			if i >= protocol.MaxClients {
				qerr.Errorf("CL_ParseServerMessage: svc_updatepl > MAX_CLIENTS")
			}
			c.Cl.Players[i].Pl = byte(c.cl_net_message.ReadUint8())

		case protocol.SvcUpdateEnterTime:
			// time is sent over as seconds ago
			i = c.cl_net_message.ReadUint8()
			if i >= protocol.MaxClients {
				qerr.Errorf("CL_ParseServerMessage: svc_updateentertime > MAX_CLIENTS")
			}
			now := c.Cls.Realtime
			if c.Cls.Demoplayback {
				now = c.Cls.Demotime
			}
			c.Cl.Players[i].Entertime = float32(now - float64(c.cl_net_message.ReadFloat32()))

		case protocol.SvcSpawnBaseline:
			i = c.cl_net_message.ReadInt16()
			if i < 0 || i >= CL_MAX_EDICTS {
				qerr.Errorf("CL_ParseServerMessage: svc_spawnbaseline entity %d out of range", i)
			}
			c.CL_ParseBaseline(&c.cl_entities[i].baseline)

		case protocol.SvcSpawnStatic:
			if !c.CL_ParseStatic() {
				qerr.Errorf("CL_ParseServerMessage: CL_ParseStatic() failed")
			}

		case protocol.SvcTempEntity:
			c.CL_ParseTEnt()

		case protocol.SvcKilledMonster:
			c.Cl.Stats[protocol.StatMonsters]++

		case protocol.SvcFoundSecret:
			c.Cl.Stats[protocol.StatSecrets]++

		case protocol.SvcUpdateStat:
			i = c.cl_net_message.ReadUint8()
			j = c.cl_net_message.ReadUint8()
			c.CL_SetStat(i, j)

		case protocol.SvcUpdateStatLong:
			i = c.cl_net_message.ReadUint8()
			j = c.cl_net_message.ReadInt32()
			c.CL_SetStat(i, j)

		case protocol.SvcSpawnStaticSound:
			c.CL_ParseStaticSound()

		case protocol.SvcCDTrack:
			c.Cl.cdtrack = c.cl_net_message.ReadUint8()

		case protocol.SvcIntermission:
			c.Cl.Intermission = 1
			if c.Cls.Demoplayback {
				c.Cl.Completed_time = int(c.Cls.Demotime)
			} else {
				c.Cl.Completed_time = int(c.Cls.Realtime)
			}
			c.Cl.Solo_completed_time = int(c.Cl.Servertime)
			c.renderer.RecalcView = 1 // go to full screen
			for i = 0; i < 3; i++ {
				c.Cl.simorg[i] = c.MSG_ReadCoord()
			}
			for i = 0; i < 3; i++ {
				c.Cl.simangles[i] = c.MSG_ReadAngle()
			}
			c.Cl.Simvel = qmath.Vec3{}
			c.TP_ExecTrigger("f_mapend")

		case protocol.SvcFinale:
			c.Cl.Intermission = 2
			if c.Cls.Demoplayback {
				c.Cl.Completed_time = int(c.Cls.Demotime)
			} else {
				c.Cl.Completed_time = int(c.Cls.Realtime)
			}
			c.Cl.Solo_completed_time = int(c.Cl.Servertime)
			c.renderer.RecalcView = 1 // go to full screen
			c.SCR_CenterPrint(c.cl_net_message.ReadString())

		case protocol.SvcSellScreen:
			cmd.ExecuteString("help")

		case protocol.SvcSmallKick:
			c.Cl.ideal_punchangle = -2

		case protocol.SvcBigKick:
			c.Cl.ideal_punchangle = -4

		case protocol.SvcMuzzleFlash:
			c.CL_MuzzleFlash()

		case protocol.SvcUpdateUserInfo:
			c.CL_UpdateUserinfo()

		case protocol.SvcSetInfo:
			c.CL_SetInfo()

		case protocol.SvcServerInfo:
			c.CL_ParseServerInfoChange()

		case protocol.SvcDownload:
			c.CL_ParseDownload()

		case protocol.SvcPlayerInfo:
			c.CL_ParsePlayerinfo()

		case protocol.SvcNails:
			c.CL_ParseProjectiles(false)

		case protocol.SvcNails2:
			if !c.Cls.mvdplayback {
				qerr.Errorf("CL_ParseServerMessage: svc_nails2 without cls.mvdplayback")
			}
			c.CL_ParseProjectiles(true)

		case protocol.SvcChokeCount: // some preceding packets were choked
			i = c.cl_net_message.ReadUint8()
			for j = c.Cls.Netchan.IncomingAcknowledged - 1; i > 0 && j > c.Cls.Netchan.OutgoingSequence-protocol.UpdateBackup; j-- {
				if c.Cl.Frames[j&protocol.UpdateMask].receivedtime != -3 {
					c.Cl.Frames[j&protocol.UpdateMask].receivedtime = -2
					i--
				}
			}

		case protocol.SvcModelList:
			c.CL_ParseModellist(0)

		case protocol.SvcFTEModelListShort:
			if c.Cls.Ftexsupported&protocol.FTEXModelDouble == 0 {
				qerr.Errorf("Got unexpected svcfte_modellistshort")
			}
			c.CL_ParseModellist(1)

		case protocol.SvcSoundList:
			c.CL_ParseSoundlist()

		case protocol.SvcPacketEntities:
			c.CL_ParsePacketEntities(false)

		case protocol.SvcDeltaPacketEntities:
			c.CL_ParsePacketEntities(true)

		case protocol.SvcMaxSpeed:
			c.Cl.maxspeed = c.cl_net_message.ReadFloat32()

		case protocol.SvcEntGravity:
			c.Cl.entgravity = c.cl_net_message.ReadFloat32()

		case protocol.SvcSetPause:
			if c.cl_net_message.ReadUint8() != 0 {
				c.Cl.Paused |= PAUSED_SERVER
			} else {
				c.Cl.Paused &^= PAUSED_SERVER
			}

		case protocol.SvcFTELightStyleCol:
			if c.Cls.Ftexsupported&protocol.FTEXLightStyleColour == 0 {
				qerr.Errorf("Got unexpected svcfte_lightstylecol")
			}
			i = c.cl_net_message.ReadUint8()
			if i >= protocol.MaxLightStyles {
				qerr.Errorf("svc_lightstyle > MAX_LIGHTSTYLES")
			}
			c.cl_net_message.ReadUint8() // Discard the colour
			c.Cl_scene.LightStyles[i].Map = qtext.Truncate(c.cl_net_message.ReadString(), protocol.MaxStyleString)
			c.Cl_scene.LightStyles[i].Length = len(c.Cl_scene.LightStyles[i].Map)

		case protocol.SvcFTESpawnStatic2:
			if c.Cls.Ftexsupported&protocol.FTEXSpawnBaseline2 == 0 {
				qerr.Errorf("Got unexpected svcfte_spawnstatic2")
			}
			c.CL_ParseFTESpawnStatic2()

		case protocol.SvcFTESpawnBaseline2:
			if c.Cls.Ftexsupported&protocol.FTEXSpawnBaseline2 == 0 {
				qerr.Errorf("Got unexpected svcfte_spawnbaseline2")
			}
			c.CL_ParseFTESpawnBaseLine2()

		case protocol.SvcFTEUpdateStatFloat:
			if c.Cls.Ftexsupported&protocol.FTEXCSQC == 0 {
				qerr.Errorf("Got unexpected svcfte_updatestatfloat")
			}
			i = c.cl_net_message.ReadUint8()
			f := c.cl_net_message.ReadFloat32()
			c.CL_SetStat(i, int(f))

		case protocol.SvcQizmoVoice:
			c.CL_ParseQizmoVoice()
		}

		// C never updates prevcmd, so the error above always says -1

		if c.Cls.demorecording {
			if c.Cls.demomessage.Size == 0 {
				c.Cls.demomessage.Init(c.Cls.demomessage_data[:])
				c.Cls.demomessage.Write(c.cl_net_message.Data[:8])
			}
			if svc == protocol.SvcDeltaPacketEntities {
				c.CL_WriteDemoEntities()
			} else {
				c.Cls.demomessage.Write(c.cl_net_message.Data[msg_svc_start:c.cl_net_message.ReadPos])
			}
		}
	}

	if c.Cls.demorecording {
		if c.Cls.demomessage.Size != 0 {
			c.CL_WriteDemoMessage(&c.Cls.demomessage)
		}
	}

	c.CL_SetSolidEntities()
}
