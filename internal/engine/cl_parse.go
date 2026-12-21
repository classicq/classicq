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
	if cls.ftexsupported&protocol.FTEXFloatCoords != 0 {
		return c.cl_net_message.ReadFloat32()
	}
	return float32(float64(c.cl_net_message.ReadInt16()) * (1.0 / 8))
}

func (c *Client) MSG_ReadAngle() float32 {
	if cls.ftexsupported&protocol.FTEXFloatCoords != 0 {
		return c.cl_net_message.ReadAngle16()
	}
	return float32(float64(c.cl_net_message.ReadInt8()) * (360.0 / 256))
}

// MSG_WriteCoord and MSG_WriteAngle write what MSG_ReadCoord and
// MSG_ReadAngle read back on this connection.
func MSG_WriteCoord(buf *protocol.Buffer, f float32) {
	if cls.ftexsupported&protocol.FTEXFloatCoords != 0 {
		buf.WriteFloat32(f)
	} else {
		buf.WriteCoord(f)
	}
}

func MSG_WriteAngle(buf *protocol.Buffer, f float32) {
	if cls.ftexsupported&protocol.FTEXFloatCoords != 0 {
		buf.WriteAngle16(f)
	} else {
		buf.WriteAngle(f)
	}
}

//=============================================================================

func (c *Client) CL_CalcNet() int {
	for i := cls.netchan.OutgoingSequence - protocol.UpdateBackup + 1; i <= cls.netchan.OutgoingSequence; i++ {
		frame := &cl.frames[i&protocol.UpdateMask]
		if frame.receivedtime == -1 {
			c.packet_latency[i&NET_TIMINGSMASK] = 9999 // dropped
		} else if frame.receivedtime == -2 {
			c.packet_latency[i&NET_TIMINGSMASK] = 10000 // choked
		} else if frame.receivedtime == -3 {
			c.packet_latency[i&NET_TIMINGSMASK] = -1 // choked by c2spps
		} else if frame.invalid {
			c.packet_latency[i&NET_TIMINGSMASK] = 9998 // invalid delta
		} else {
			c.packet_latency[i&NET_TIMINGSMASK] = int((frame.receivedtime - frame.senttime) * 20)
		}
	}

	lost, packetcount := 0, 0
	for a := 0; a < NET_TIMINGS; a++ {
		if cl_oldPL.Float() == 0 && a < protocol.UpdateBackup && (cls.realtime-
			cl.frames[(cls.netchan.OutgoingSequence-a)&protocol.UpdateMask].senttime) < float64(cls.latency) {
			continue
		}
		i := (cls.netchan.OutgoingSequence - a) & NET_TIMINGSMASK
		if c.packet_latency[i] == 9999 {
			lost++
		}
		if c.packet_latency[i] != -1 { // don't count packets choked by c2spps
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
func CL_CheckOrDownloadFile(filename string) bool {
	if strings.Contains(filename, "..") {
		console.Printf("Refusing to download a path with ..\n")
		return true
	}

	if fs.Exists(filename) {
		// it exists, no need to download
		return true
	}

	// ZOID - can't download when recording
	if cls.demorecording {
		console.Printf("Unable to download %s in record mode.\n", cls.downloadname)
		return true
	}
	// ZOID - can't download when playback
	if cls.demoplayback {
		return true
	}

	cls.downloadname = filename
	console.Printf("Downloading %s...\n", cls.downloadname)
	cls.downloadrate = 0
	cls.downloadstarttime = sys.Seconds()

	// download to a temp name, and only rename to the real name when done,
	// so if interrupted a runt file wont be left
	cls.downloadtempname = qtext.TruncateStripExt(cls.downloadname, qtext.MaxOSPath) + ".tmp"

	buf := fmt.Sprintf("%cdownload %s", protocol.ClcStringCmd, cls.downloadname)
	if len(buf) < 1500 {
		NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
		cls.downloadnumber++
		return false
	}
	return true
}

func (c *Client) Model_NextDownload() {
	if cls.downloadnumber == 0 {
		console.Printf("Checking models...\n")
		cls.downloadnumber = 1
	}

	cls.downloadtype = dl_model
	for ; cls.downloadnumber < protocol.MaxModels && cl.model_name[cls.downloadnumber] != ""; cls.downloadnumber++ {
		if strings.Contains(cl.model_name[cls.downloadnumber], "*") {
			continue // inline brush model
		}
		if !CL_CheckOrDownloadFile(cl.model_name[cls.downloadnumber]) {
			return // started a download
		}
	}

	if !c.com_serveractive {
		mapnamestr := qtext.TruncateStripExt(qtext.FileName(cl.model_name[1]), qtext.MaxQPath)
		mapname.ForceSet(mapnamestr)
		c.renderer.PreMapLoad()
	}

	for i := 1; i < protocol.MaxModels; i++ {
		if cl.model_name[i] == "" {
			break
		}

		cl.model_precache[i] = model.ForName(cl.model_name[i], false)

		if strings.HasPrefix(cl.model_name[i], "progs/v_") {
			switch cl.model_name[i][8:] {
			case "axe.mdl":
				cl.weapon_to_model_index[0] = i
			case "shot.mdl":
				cl.weapon_to_model_index[1] = i
			case "shot2.mdl":
				cl.weapon_to_model_index[2] = i
			case "nail.mdl":
				cl.weapon_to_model_index[3] = i
			case "nail2.mdl":
				cl.weapon_to_model_index[4] = i
			case "rock.mdl":
				cl.weapon_to_model_index[5] = i
			case "rock2.mdl":
				cl.weapon_to_model_index[6] = i
			case "light.mdl":
				cl.weapon_to_model_index[7] = i
			}
		}

		if cl.model_precache[i] == nil {
			console.Printf("\nThe required model file '%s' could not be found or downloaded.\n\n", cl.model_name[i])
			c.Host_EndGame()
			return
		}
	}

	// all done
	cl.worldmodel = cl.model_precache[1]
	if cl.worldmodel == nil {
		qerr.Errorf("Model_NextDownload: NULL worldmodel")
	}

	c.renderer.NewMap(cl.worldmodel, cl.model_precache[:])
	c.TP_NewMap()
	c.MT_NewMap()
	c.Stats_NewMap()
	c.renderer.FlatNewMap(mapname.String())

	if cls.netqw != nil {
		// done with modellist, request first of static signon messages
		buf := fmt.Sprintf("%cprespawn %d 0 %d", protocol.ClcStringCmd, cl.servercount, int32(cl.worldmodel.Checksum2))
		if len(buf) < 128 {
			NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
		}
	}
}

func (c *Client) Sound_NextDownload() {
	if cls.downloadnumber == 0 {
		console.Printf("Checking sounds...\n")
		cls.downloadnumber = 1
	}

	cls.downloadtype = dl_sound
	for ; cls.downloadnumber < protocol.MaxSounds && cl.sound_name[cls.downloadnumber] != ""; cls.downloadnumber++ {
		s := cl.sound_name[cls.downloadnumber]
		if !CL_CheckOrDownloadFile(fmt.Sprintf("sound/%s", s)) {
			return // started a download
		}
	}

	for i := 1; i < protocol.MaxSounds; i++ {
		if cl.sound_name[i] == "" {
			break
		}
		cl.sound_precache[i] = c.mixer.Precache(cl.sound_name[i])
	}

	// done with sounds, request models now
	cl.model_precache = [protocol.MaxModels]*model.Model{}
	for i := range c.cl_modelindices {
		c.cl_modelindices[i] = -1
	}

	if cls.netqw != nil {
		buf := fmt.Sprintf("%cmodellist %d %d", protocol.ClcStringCmd, cl.servercount, 0)
		if len(buf) < 128 {
			NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
		}
	}
}

func (c *Client) CL_RequestNextDownload() {
	switch cls.downloadtype {
	case dl_single:
	case dl_model:
		c.Model_NextDownload()
	case dl_sound:
		c.Sound_NextDownload()
	default:
		console.DPrintf("Unknown download type.\n")
	}
}

func cl_downloadPath(name string) string {
	if !strings.HasPrefix(name, "skins/") {
		return cls.gamedir + "/" + name
	}
	return "qw/" + name
}

func CL_OpenDownloadFile() bool {
	name := qtext.Truncate(cl_downloadPath(cls.downloadtempname), 1024)
	fs.CreatePath(name)
	f, err := os.Create(name)
	if err == nil {
		cls.download = f
		return true
	}
	console.ErrorPrintf("Failed to open output file \"%s\" for writing.\n", name)
	return false
}

// Close download: rename .tmp on completion, else delete.
func CL_CleanupActiveDownload(completed bool) {
	if cls.download == nil {
		return
	}
	cls.download.Close()
	cls.download = nil

	oldn := qtext.Truncate(cl_downloadPath(cls.downloadtempname), qtext.MaxOSPath)

	if completed {
		if cls.downloadtempname != cls.downloadname {
			newn := qtext.Truncate(cl_downloadPath(cls.downloadname), qtext.MaxOSPath)
			if sys.Rename(oldn, newn) != nil {
				console.Printf("failed to rename.\n")
			}
		}
	} else {
		os.Remove(oldn)
	}
	cls.downloadpercent = 0
}

func (c *Client) CL_FinishDownloadFile() {
	CL_CleanupActiveDownload(true)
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
	if cls.netqw == nil {
		return
	}
	buf := fmt.Sprintf("%cnextdl %d %d %d", protocol.ClcStringCmd, chunknum, cls.downloadpercent, c.chunked_download_number)
	if len(buf) < 64 {
		if chunknum < 0 {
			NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
		} else {
			NetQW_AppendUnreliableBuffer(cls.netqw, append([]byte(buf), 0))
		}
	}
}

func (c *Client) CL_SendChunkedDownloadRequests() {
	const chunks_per_tick = 30 // matches mvdsv sv_downloadchunksperframe cap

	if cls.download == nil {
		return
	}
	if cls.ftexsupported&protocol.FTEXChunkedDownloads == 0 {
		return
	}

	if cls.netqw != nil {
		now := sys.Seconds()
		interval := float64(NetQW_GetFrameTime(cls.netqw)) / 1000000.0
		if now-c.chunked_last_push_time < interval {
			return
		}
		c.chunked_last_push_time = now
	}

	for j := 0; j < chunks_per_tick; j++ {
		i := c.CL_NextChunkToRequest()
		if i < 0 {
			c.CL_SendChunkRequest(-1)
			cls.downloadpercent = 100
			c.CL_FinishDownloadFile()
			return
		}
		c.CL_SendChunkRequest(i)
	}
}

func (c *Client) CL_ChunkedDownloadHeader(filesize int, filename string) {
	if cls.download != nil {
		if filesize != -3 {
			console.Printf("cls.download shouldn't have been set\n")
		}
		cls.download.Close()
		cls.download = nil
		cls.downloadpercent = 0
	}

	if cls.demoplayback {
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

	if !CL_OpenDownloadFile() {
		c.CL_RequestNextDownload()
		return
	}

	cls.downloadpercent = 0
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

	if cls.download == nil || cls.demoplayback {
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

	cls.download.Seek(int64(chunknum)*FTECHUNKSIZE, io.SeekStart)
	if c.chunked_size-chunknum*FTECHUNKSIZE < FTECHUNKSIZE {
		cls.download.Write(data[:c.chunked_size-chunknum*FTECHUNKSIZE])
	} else {
		cls.download.Write(data[:])
	}

	if c.chunked_size > 0 {
		// 64-bit math to avoid int32 wrap on files >21 MB
		cls.downloadpercent = int((int64(c.chunked_received_bytes) * 100) / int64(c.chunked_size))
	}
	elapsed := sys.Seconds() - cls.downloadstarttime
	if elapsed > 0 {
		cls.downloadrate = int(float64(c.chunked_received_bytes) / 1024.0 / elapsed)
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

	if cls.demoplayback {
		if size > 0 {
			c.cl_net_message.ReadPos += size
		}
		return // not in demo playback
	}

	if size == -1 {
		console.Printf("File not found.\n")
		if cls.download != nil {
			console.Printf("cls.download shouldn't have been set\n")
			cls.download.Close()
			cls.download = nil
		}
		c.CL_RequestNextDownload()
		return
	}

	// open the file if not opened yet
	if cls.download == nil {
		if !CL_OpenDownloadFile() {
			c.cl_net_message.ReadPos += size
			console.Printf("Failed to open %s\n", cls.downloadtempname)
			c.CL_RequestNextDownload()
			return
		}
	}

	cls.download.Write(c.cl_net_message.Data[c.cl_net_message.ReadPos : c.cl_net_message.ReadPos+size])
	c.cl_net_message.ReadPos += size

	elapsed := sys.Seconds() - cls.downloadstarttime
	bytes, _ := cls.download.Seek(0, io.SeekCurrent)
	if elapsed > 0 && bytes > 0 {
		cls.downloadrate = int(float64(bytes) / 1024.0 / elapsed)
	}

	if percent != 100 {
		// request next block
		cls.downloadpercent = percent
		buf := fmt.Sprintf("%cnextdl", protocol.ClcStringCmd)
		if len(buf) < 128 {
			NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
		}
	} else {
		c.CL_FinishDownloadFile()
	}
}

func (c *Client) CL_ParseDownload() {
	if cls.ftexsupported&protocol.FTEXChunkedDownloads != 0 {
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
	NetQW_AppendReliableBuffer(cls.netqw, msg)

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
	if cls.state < ca_onserver {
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
			cls.ftexsupported = uint32(c.cl_net_message.ReadInt32()) & protocol.FTEXSupported
		} else if protover == protocol.ExtFTE2 {
			cls.fte2supported = uint32(c.cl_net_message.ReadInt32()) & protocol.FTE2Supported
		} else if protover == protocol.ExtMVD1 {
			cls.mvdprotocolextensions1 = uint32(c.cl_net_message.ReadInt32()) & protocol.MVD1Supported
		} else {
			break
		}
	}

	if cls.ftexsupported&protocol.FTEXTrans != 0 {
		console.Printf("Protocol: modern (FTE_PEXT2)\n")
	} else if cls.ftexsupported != 0 {
		console.Printf("Protocol: extended QW\n")
	} else {
		console.Printf("Protocol: vanilla 2.40\n")
	}

	if protover != protocol.Version &&
		!(cls.demoplayback && (protover == 26 || protover == 27 || protover == 28)) {
		qerr.Errorf("Server returned version %d (0x%08x), not %d\nYou probably need to upgrade.\nCheck https://classicq.github.io/", protover, uint32(protover), protocol.Version)
	}

	cl.protoversion = protover

	cl.servercount = c.cl_net_message.ReadInt32()

	// game directory
	str := c.cl_net_message.ReadString()

	cl.teamfortress = qtext.CompareFold(str, "fortress") == 0
	if cl.teamfortress {
		cmd.CurrentBuffer = cmd.ServerBuffer // hack
		v_iyaw_cycle.SetFloat(2)
		v_iroll_cycle.SetFloat(0.5)
		v_ipitch_cycle.SetFloat(1)
		v_iyaw_level.SetFloat(0.3)
		v_iroll_level.SetFloat(0.1)
		v_ipitch_level.SetFloat(0.3)
		v_idlescale.SetFloat(0)
	}

	if qtext.CompareFold(cls.gamedirfile, str) != 0 {
		// save current config
		CL_WriteConfiguration()
		cls.gamedirfile = qtext.Truncate(str, qtext.MaxQPath)
		cls.gamedir = qtext.Truncate(fs.BaseDir+"/"+cls.gamedirfile, qtext.MaxOSPath)
		cflag = true
	}

	if !c.com_serveractive {
		fs.SetGameDir(str)
	}

	// run config.cfg and frontend.cfg in the gamedir if they exist
	if cfg_legacy_exec.Float() != 0 && (cflag || cfg_legacy_exec.Float() >= 2) {
		fn := qtext.Truncate(cls.gamedir+"/config.cfg", qtext.MaxOSPath)
		cmd.AddText("cl_warncmd 0\n")
		if f, err := os.Open(fn); err == nil {
			f.Close()
			if cls.gamedirfile == fs.GameDirName {
				cmd.AddText("exec config.cfg\n")
			} else {
				cmd.AddText(fmt.Sprintf("exec ../%s/config.cfg\n", cls.gamedirfile))
			}
		} else if cfg_legacy_exec.Float() == 3 && cls.gamedir != "qw" {
			if f, err := os.Open("qw/config.cfg"); err == nil {
				f.Close()
				cmd.AddText("exec config.cfg\n")
			}
		}
		fn = qtext.Truncate(cls.gamedir+"/frontend.cfg", qtext.MaxOSPath)
		if f, err := os.Open(fn); err == nil {
			f.Close()
			if cls.gamedirfile == fs.GameDirName {
				cmd.AddText("exec frontend.cfg\n")
			} else {
				cmd.AddText(fmt.Sprintf("exec ../%s/frontend.cfg\n", cls.gamedirfile))
			}
		} else if cfg_legacy_exec.Float() == 3 && cls.gamedir != "qw" {
			if f, err := os.Open("qw/frontend.cfg"); err == nil {
				f.Close()
				cmd.AddText("exec frontend.cfg\n")
			}
		}
		cmd.AddText("cl_warncmd 1\n")
	}

	// parse player slot, high bit means spectator
	if cls.mvdplayback {
		c.olddemotime = c.cl_net_message.ReadFloat32()
		c.nextdemotime = c.olddemotime
		cls.netchan.LastReceived = c.olddemotime
		cl.playernum = protocol.MaxClients - 1
		cl.spectator = 1
		for i := 0; i < protocol.UpdateBackup; i++ {
			cl.frames[i].playerstate[cl.playernum].pm_type = int(pmove.Spectator)
		}
	} else {
		cl.playernum = c.cl_net_message.ReadUint8()
		if cl.playernum&128 != 0 {
			cl.spectator = 1
			cl.playernum &^= 128
		}
	}
	c.mixer.ViewEntity = cl.playernum + 1

	// get the full level name
	str = c.cl_net_message.ReadString()
	cl.levelname = qtext.Truncate(str, 40)

	// get the movevars
	c.cl_pmove.Vars.Gravity = c.cl_net_message.ReadFloat32()
	c.cl_pmove.Vars.StopSpeed = c.cl_net_message.ReadFloat32()
	cl.maxspeed = c.cl_net_message.ReadFloat32()
	c.cl_pmove.Vars.SpectatorMaxSpeed = c.cl_net_message.ReadFloat32()
	c.cl_pmove.Vars.Accelerate = c.cl_net_message.ReadFloat32()
	c.cl_pmove.Vars.AirAccelerate = c.cl_net_message.ReadFloat32()
	c.cl_pmove.Vars.WaterAccelerate = c.cl_net_message.ReadFloat32()
	c.cl_pmove.Vars.Friction = c.cl_net_message.ReadFloat32()
	c.cl_pmove.Vars.WaterFriction = c.cl_net_message.ReadFloat32()
	cl.entgravity = c.cl_net_message.ReadFloat32()

	// separate the printfs so the server message can have a color
	console.Printf("%s", "\n\n\x1d"+strings.Repeat("\x1e", 36)+"\x1f\n\n")
	console.Printf("%c%s\n", 2, str)

	if cls.netqw != nil {
		// ask for the sound list next
		cl.sound_name = [protocol.MaxSounds]string{}
		buf := fmt.Sprintf("%csoundlist %d %d", protocol.ClcStringCmd, cl.servercount, 0)
		if len(buf) < 128 {
			NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
		}
	}

	// now waiting for downloads, etc
	cls.state = ca_onserver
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
		cl.sound_name[numsounds] = qtext.Truncate(str, qtext.MaxQPath)
	}

	n := c.cl_net_message.ReadUint8()

	if n != 0 {
		if cls.netqw != nil {
			buf := fmt.Sprintf("%csoundlist %d %d", protocol.ClcStringCmd, cl.servercount, n)
			if len(buf) < 128 {
				NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
			}
		}
		return
	}

	cls.downloadnumber = 0
	cls.downloadtype = dl_sound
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
			cl.model_name[nummodels] = qtext.Truncate(cl.model_name[1]+str, qtext.MaxQPath)
		} else {
			cl.model_name[nummodels] = qtext.Truncate(str, qtext.MaxQPath)
			for i := 0; i < int(cl_num_modelindices); i++ {
				if c.cl_modelnames[i] == cl.model_name[nummodels] {
					c.cl_modelindices[i] = nummodels
					break
				}
			}
		}
	}

	if nummodels+1 < protocol.MaxModels {
		cl.model_name[nummodels+1] = ""
	}

	if n := c.cl_net_message.ReadUint8(); n != 0 {
		// preserve high byte for MODELDBL resume past 255
		next_index := (nummodels & 0xff00) + n
		if cls.netqw != nil {
			buf := fmt.Sprintf("%cmodellist %d %d", protocol.ClcStringCmd, cl.servercount, next_index)
			if len(buf) < 128 {
				NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
			}
		}
		return
	}

	cls.downloadnumber = 0
	cls.downloadtype = dl_model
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

func CL_FreeStatics() {
	cl.first_static = nil
	cl.last_static = nil
}

func cl_linkStatic(sent *static_entity) {
	if cl.first_static == nil {
		cl.first_static = sent
		cl.last_static = sent
	} else {
		cl.last_static.next = sent
		cl.last_static = sent
	}
}

// Static entities are non-interactive world objects like torches
func (c *Client) CL_ParseStatic() bool {
	var es protocol.EntityState

	sent := &static_entity{}

	c.CL_ParseBaseline(&es)

	ent := &sent.ent

	// copy it to the current state
	ent.Model = cl.model_precache[es.ModelIndex]
	ent.Frame = es.Frame
	ent.SkinNum = es.SkinNum

	ent.Origin = es.Origin
	ent.Angles = es.Angles

	c.renderer.AddEfrags(ent)

	cl_linkStatic(sent)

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
		c.mixer.StartStatic(cl.sound_precache[sound_num], org, float32(vol), float32(atten))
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

	if cls.mvdplayback {
		tracknum := c.Cam_TrackNum()
		if cl.spectator != 0 && tracknum != -1 && ent == tracknum+1 {
			ent = cl.playernum + 1
		}
	}

	c.mixer.Start(ent, channel, cl.sound_precache[sound_num], pos, float32(float64(volume)/255.0), attenuation)

	if ent == cl.playernum+1 {
		c.TP_CheckPickupSound(cl.sound_name[sound_num], pos)
	}
}

// Server information pertaining to this client only, sent every frame
func (c *Client) CL_ParseClientdata() {
	// calculate simulated time of message
	c.oldparsecountmod = c.parsecountmod

	newparsecount := cls.netchan.IncomingAcknowledged
	if cls.mvdplayback {
		cl.oldparsecount = newparsecount - 1
	} else {
		cl.oldparsecount = cl.parsecount
	}
	cl.parsecount = newparsecount
	c.parsecountmod = cl.parsecount & protocol.UpdateMask
	frame := &cl.frames[c.parsecountmod]

	if cls.mvdplayback {
		frame.senttime = cls.realtime - cls.frametime
	}

	c.parsecounttime = cl.frames[c.parsecountmod].senttime

	frame.receivedtime = cls.realtime

	// calculate latency
	latency := float32(frame.receivedtime - frame.senttime)

	if latency >= 0 && latency <= 1 {
		// drift the average latency towards the observed latency
		if latency < cls.latency {
			cls.latency = latency
		} else {
			cls.latency = float32(float64(cls.latency) + 0.001) // drift up, so correction is needed
		}
	}
}

// allkeys stands for the NULL key of C: everything changed
func (c *Client) CL_ProcessUserInfo(slot int, player *player_info_t, key string, allkeys bool) {
	player.name = qtext.Truncate(protocol.InfoValue(player.userinfo, "name"), MAX_SCOREBOARDNAME)

	if player.name == "" && player.userid != 0 && len(player.userinfo) >= protocol.MaxInfoString-17 {
		// somebody's trying to hide himself by overloading userinfo
		player.name = " "
	}

	player.real_topcolor = byte(qtext.Atoi(protocol.InfoValue(player.userinfo, "topcolor")))
	player.real_bottomcolor = byte(qtext.Atoi(protocol.InfoValue(player.userinfo, "bottomcolor")))
	player.team = protocol.InfoValue(player.userinfo, "team")

	if protocol.InfoValue(player.userinfo, "*spectator") != "" {
		player.spectator = 1
	} else {
		player.spectator = 0
	}

	if slot == cl.playernum && player.name != "" {
		cl.spectator = int(player.spectator)
		if cl.spectator == 0 && cls.netqw != nil {
			NetQW_UnlockMovement(cls.netqw)
		}
	}

	c.sb_updates = 0

	colourschanged := allkeys || key == "topcolor" || key == "bottomcolor"
	teamchanged := allkeys || key == "team"

	update_skin := allkeys ||
		(player.spectator == 0 && (key == "skin" || colourschanged || teamchanged))

	if (cl.spectator != 0 && c.Cam_TrackNum() == slot) || cl.playernum == -1 || slot == cl.playernum {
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

func cl_playerSlot(player *player_info_t) int {
	for i := range cl.players {
		if &cl.players[i] == player {
			return i
		}
	}
	return -1
}

func (c *Client) CL_PlayerEnterSlot(player *player_info_t) {
	player.ignored = false
	slot := cl_playerSlot(player)
	c.oldplayerstates[slot] = player_state_t{}
	c.Stats_EnterSlot(slot)
}

func CL_PlayerLeaveSlot(player *player_info_t) {
}

func (c *Client) CL_UpdateUserinfo() {
	slot := c.cl_net_message.ReadUint8()
	if slot >= protocol.MaxClients {
		qerr.Errorf("CL_ParseServerMessage: svc_updateuserinfo > MAX_CLIENTS")
	}

	player := &cl.players[slot]

	was_empty_slot := player.name == ""

	player.userid = c.cl_net_message.ReadInt32()
	player.userinfo = qtext.Truncate(c.cl_net_message.ReadString(), protocol.MaxInfoString)

	c.CL_ProcessUserInfo(slot, player, "", true)

	if player.name != "" && was_empty_slot {
		c.CL_PlayerEnterSlot(player)
	} else if player.name == "" && !was_empty_slot {
		CL_PlayerLeaveSlot(player)
	}
}

func (c *Client) CL_SetInfo() {
	slot := c.cl_net_message.ReadUint8()
	if slot >= protocol.MaxClients {
		qerr.Errorf("CL_ParseServerMessage: svc_setinfo > MAX_CLIENTS")
	}

	player := &cl.players[slot]

	key := qtext.Truncate(c.cl_net_message.ReadString(), protocol.MaxInfoString)
	value := qtext.Truncate(c.cl_net_message.ReadString(), protocol.MaxInfoString)

	if !cl.teamfortress { // don't allow cheating in TF
		console.DPrintf("SETINFO %s: %s=%s\n", player.name, key, value)
	}

	player.userinfo = protocol.InfoSetStar(player.userinfo, key, value, protocol.MaxInfoString)

	c.CL_ProcessUserInfo(slot, player, key, false)
}

// Called by CL_FullServerinfo_f and CL_ParseServerInfoChange
func (c *Client) CL_ProcessServerInfo() {
	var fpd int

	// game type (sbar code checks it) (GAME_DEATHMATCH default)
	if p := protocol.InfoValue(cl.serverinfo, "deathmatch"); p != "" {
		if qtext.Atoi(p) != 0 {
			cl.gametype = protocol.GameDeathmatch
		} else {
			cl.gametype = protocol.GameCoop
		}
	} else {
		cl.gametype = protocol.GameDeathmatch
	}

	// server side fps restriction
	cl.maxfps = qtext.ParseFloat(protocol.InfoValue(cl.serverinfo, "maxfps"))
	maxfps := cl.maxfps
	if maxfps == 0 {
		maxfps = 72
	}
	if net_maxfps.Float() != 0 && net_maxfps.Float() < maxfps {
		maxfps = net_maxfps.Float()
	}
	if maxfps < 30 {
		maxfps = 30
	}
	if cls.netqw != nil {
		NetQW_SetFPS(cls.netqw, uint(maxfps))
	}

	if cls.demoplayback {
		cl.watervis = true
		cl.allow_lumas = true
		cl.fbskins = 1
		cl.truelightning = 1
		fpd = 0
	} else if cl.spectator != 0 {
		cl.watervis = qtext.Atoi(protocol.InfoValue(cl.serverinfo, "watervis")) != 0
		cl.allow_lumas = true
		cl.fbskins = 1
		cl.truelightning = 1
		fpd = qtext.Atoi(protocol.InfoValue(cl.serverinfo, "fpd"))
	} else {
		cl.watervis = qtext.Atoi(protocol.InfoValue(cl.serverinfo, "watervis")) != 0
		cl.allow_lumas = protocol.InfoValue(cl.serverinfo, "24bit_fbs") == "1"
		if fbskins := protocol.InfoValue(cl.serverinfo, "fbskins"); fbskins != "" {
			cl.fbskins = qtext.Bound(float32(0), qtext.ParseFloat(fbskins), float32(1))
		} else if cl.teamfortress {
			cl.fbskins = 0
		} else {
			cl.fbskins = 1
		}
		truelightning := protocol.InfoValue(cl.serverinfo, "fakeshaft")
		if truelightning == "" {
			truelightning = protocol.InfoValue(cl.serverinfo, "truelightning")
		}
		if truelightning != "" {
			cl.truelightning = qtext.Bound(float32(0), qtext.ParseFloat(truelightning), float32(1))
		} else {
			cl.truelightning = 1
		}
		fpd = qtext.Atoi(protocol.InfoValue(cl.serverinfo, "fpd"))
	}

	p := protocol.InfoValue(cl.serverinfo, "status")
	standby := qtext.CompareFold(p, "standby") == 0
	countdown := qtext.CompareFold(p, "countdown") == 0

	if (cl.standby || cl.countdown) && !(standby || countdown) {
		cl.gametime = 0
		cls.demotimeoffset = cls.realactualdemotime
	}

	cl.standby = standby
	cl.countdown = countdown

	if minlight := protocol.InfoValue(cl.serverinfo, "minlight"); minlight != "" {
		cl.minlight = qtext.Bound(0, qtext.ParseInt(minlight), 255)
	} else {
		cl.minlight = 4
	}

	// ZQuake extension bits
	cl.z_ext = qtext.Atoi(protocol.InfoValue(cl.serverinfo, "*z_ext"))

	// movement vars for prediction
	cl.bunnyspeedcap = qtext.ParseFloat(protocol.InfoValue(cl.serverinfo, "pm_bunnyspeedcap"))
	c.cl_pmove.Vars.SlideFix = qtext.ParseInt(protocol.InfoValue(cl.serverinfo, "pm_slidefix"))
	c.cl_pmove.Vars.AirStep = qtext.ParseInt(protocol.InfoValue(cl.serverinfo, "pm_airstep"))
	if p := protocol.InfoValue(cl.serverinfo, "pm_ktjump"); p != "" {
		c.cl_pmove.Vars.KTJump = qtext.ParseFloat(p)
	} else if cl.teamfortress {
		c.cl_pmove.Vars.KTJump = 0
	} else {
		c.cl_pmove.Vars.KTJump = 0.5
	}

	// deathmatch and teamplay
	cl.deathmatch = qtext.Atoi(protocol.InfoValue(cl.serverinfo, "deathmatch"))
	teamplay := qtext.Atoi(protocol.InfoValue(cl.serverinfo, "teamplay"))

	// update skins if needed
	skin_refresh := (teamplay == 0) != (cl.teamplay == 0) || ((fpd^cl.fpd)&(FPD_NO_FORCE_COLOR|FPD_NO_FORCE_SKIN)) != 0
	cl.teamplay = teamplay
	cl.fpd = fpd
	if skin_refresh {
		c.TP_RecalculateColours()
		c.TP_RecalculateSkins()
	}
}

func (c *Client) CL_ParseServerInfoChange() {
	key := qtext.Truncate(c.cl_net_message.ReadString(), protocol.MaxInfoString)
	value := qtext.Truncate(c.cl_net_message.ReadString(), protocol.MaxInfoString)

	console.DPrintf("SERVERINFO: %s=%s\n", key, value)

	cl.serverinfo = protocol.InfoSet(cl.serverinfo, key, value, protocol.MaxServerInfoString)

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
		if TP_SuppressMessage(&s) {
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

	if cl.sprint_buf != "" && (level != cl.sprint_level || qtext.At(s, 0) == 1 || qtext.At(s, 0) == 2) {
		c.FlushString(cl.sprint_buf, cl.sprint_level, false, 0)
		cl.sprint_buf = ""
	}

	if qtext.At(s, 0) == 1 || qtext.At(s, 0) == 2 {
		c.FlushString(s, level, flags == 2, offset)
		return
	}

	cl.sprint_buf = qtext.Append(cl.sprint_buf, s, 2048)
	cl.sprint_level = level

	if p := strings.LastIndexByte(cl.sprint_buf, '\n'); p >= 0 {
		str := cl.sprint_buf[:p+1]
		cl.sprint_buf = cl.sprint_buf[p+1:]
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
	if cls.demoplayback && cls.state != ca_active {
		cmd.ServerBuffer.Execute() // FIXME: execute cbuf_main too?
	}
}

// Called for important messages that should stay in the center of the screen for a few moments
func (c *Client) SCR_CenterPrint(str string) {
	c.scr_centerstring = qtext.Truncate(str, 1024)
	c.scr_centertime_off = scr_centertime.Float()
	c.scr_centertime_start = float32(cl.time)

	// count the number of lines for centering
	c.scr_center_lines = 1
	for i := 0; i < len(str); i++ {
		if str[i] == '\n' {
			c.scr_center_lines++
		}
	}
}

func (c *Client) CL_SetStat(stat int, value int) {
	if stat < 0 || stat >= protocol.MaxStats {
		qerr.Errorf("CL_SetStat: %d is invalid", stat)
	}

	if cls.mvdplayback {
		// C indexes the players array with lastto unchecked
		if cls.lastto >= 0 && cls.lastto < protocol.MaxClients {
			cl.players[cls.lastto].stats[stat] = value
		}
		if c.Cam_TrackNum() != cls.lastto {
			return
		}
	}

	c.sb_updates = 0

	if stat == protocol.StatItems {
		// set flash times
		c.sb_updates = 0
		for j := 0; j < 32; j++ {
			if value&(1<<j) != 0 && cl.stats[stat]&(1<<j) == 0 {
				cl.item_gettime[j] = float32(cl.time)
			}
		}
	}

	cl.stats[stat] = value

	if stat == protocol.StatTime && cl.z_ext&protocol.ZExtServerTime != 0 {
		cl.servertime_works = true
		cl.servertime = float64(cl.stats[protocol.StatTime]) * 0.001
	}

	c.TP_StatChanged(stat, value)
}

func (c *Client) CL_MuzzleFlash() {
	var forward qmath.Vec3

	i := c.cl_net_message.ReadInt16()

	if cl_muzzleflash.Float() == 0 {
		return
	}

	if cl.validsequence == 0 {
		return
	}

	if uint32(i-1) >= protocol.MaxClients {
		// a monster firing
		num_ent := cl.frames[cl.validsequence&protocol.UpdateMask].packet_entities.Count
		for j := 0; j < num_ent; j++ {
			ent := &cl.frames[cl.validsequence&protocol.UpdateMask].packet_entities.Entities[j]
			if ent.Number == i {
				dl := c.CL_AllocDlight(-i)
				qmath.AngleVectors(ent.Angles, &forward, nil, nil)
				dl.Origin = qmath.MA(ent.Origin, 18, forward)
				dl.Radius = float32(200 + (sys.Rand() & 31))
				dl.MinLight = 32
				dl.Die = float32(cl.time + 0.1)
				dl.Type = int(render.LightMuzzleFlash)
				break
			}
		}
		return
	}

	if cl_muzzleflash.Float() == 2 && i-1 == cl.viewplayernum {
		return
	}

	dl := c.CL_AllocDlight(-i)
	mod := c.parsecountmod
	if cls.mvdplayback {
		mod = c.oldparsecountmod
	}
	state := &cl.frames[mod].playerstate[i-1]
	qmath.AngleVectors(state.viewangles, &forward, nil, nil)
	dl.Origin = qmath.MA(state.origin, 18, forward)
	dl.Radius = float32(200 + (sys.Rand() & 31))
	dl.MinLight = 32
	dl.Die = float32(cl.time + 0.1)
	dl.Type = int(render.LightMuzzleFlash)
}

func (c *Client) CL_ParseFTESpawnBaseLine2() {
	bits := uint16(c.cl_net_message.ReadInt16())
	// entity number is low 9 bits (mask 511)
	c.CL_ParseDelta(&nullentitystate, &cl_entities[bits&511].baseline, int(bits))
}

func (c *Client) CL_ParseFTESpawnStatic2() {
	bits := uint16(c.cl_net_message.ReadInt16())
	es := nullentitystate
	c.CL_ParseDelta(&nullentitystate, &es, int(bits))

	sent := &static_entity{}
	ent := &sent.ent
	ent.Model = cl.model_precache[es.ModelIndex]
	ent.Frame = es.Frame
	ent.SkinNum = es.SkinNum
	ent.Origin = es.Origin
	ent.Angles = es.Angles
	c.renderer.AddEfrags(ent)

	cl_linkStatic(sent)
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

	cls.demomessage.Size = 0

	dump.Message(cls.netchan.IncomingSequence, c.cl_net_message.Size)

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
			if cls.state == ca_connected {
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
			if cls.mvdplayback {
				j = c.cl_net_message.ReadUint8()
				c.mvd_fixangle |= 1 << uint(j)
				if j != c.Cam_TrackNum() {
					for i = 0; i < 3; i++ {
						c.MSG_ReadAngle()
					}
				}
			}
			if !cls.mvdplayback || (cls.mvdplayback && j == c.Cam_TrackNum()) {
				for i = 0; i < 3; i++ {
					cl.viewangles[i] = c.MSG_ReadAngle()
				}
				c.mouse.SetAngles(cl.viewangles)
			}

		case protocol.SvcLightStyle:
			i = c.cl_net_message.ReadUint8()
			if i >= protocol.MaxLightStyles {
				qerr.Errorf("svc_lightstyle > MAX_LIGHTSTYLES")
			}
			c.cl_scene.LightStyles[i].Map = qtext.Truncate(c.cl_net_message.ReadString(), protocol.MaxStyleString)
			c.cl_scene.LightStyles[i].Length = len(c.cl_scene.LightStyles[i].Map)

		case protocol.SvcSound:
			c.CL_ParseStartSoundPacket()

		case protocol.SvcStopSound:
			i = c.cl_net_message.ReadInt16()
			c.mixer.Stop(i>>3, i&7)

		case protocol.SvcUpdateFrags:
			c.sb_updates = 0
			i = c.cl_net_message.ReadUint8()
			if i >= protocol.MaxClients {
				qerr.Errorf("CL_ParseServerMessage: svc_updatefrags > MAX_CLIENTS")
			}
			cl.players[i].frags = c.cl_net_message.ReadInt16()

		case protocol.SvcUpdatePing:
			i = c.cl_net_message.ReadUint8()
			if i >= protocol.MaxClients {
				qerr.Errorf("CL_ParseServerMessage: svc_updateping > MAX_CLIENTS")
			}
			cl.players[i].ping = c.cl_net_message.ReadInt16()

		case protocol.SvcUpdatePL:
			i = c.cl_net_message.ReadUint8()
			if i >= protocol.MaxClients {
				qerr.Errorf("CL_ParseServerMessage: svc_updatepl > MAX_CLIENTS")
			}
			cl.players[i].pl = byte(c.cl_net_message.ReadUint8())

		case protocol.SvcUpdateEnterTime:
			// time is sent over as seconds ago
			i = c.cl_net_message.ReadUint8()
			if i >= protocol.MaxClients {
				qerr.Errorf("CL_ParseServerMessage: svc_updateentertime > MAX_CLIENTS")
			}
			now := cls.realtime
			if cls.demoplayback {
				now = cls.demotime
			}
			cl.players[i].entertime = float32(now - float64(c.cl_net_message.ReadFloat32()))

		case protocol.SvcSpawnBaseline:
			i = c.cl_net_message.ReadInt16()
			if i < 0 || i >= CL_MAX_EDICTS {
				qerr.Errorf("CL_ParseServerMessage: svc_spawnbaseline entity %d out of range", i)
			}
			c.CL_ParseBaseline(&cl_entities[i].baseline)

		case protocol.SvcSpawnStatic:
			if !c.CL_ParseStatic() {
				qerr.Errorf("CL_ParseServerMessage: CL_ParseStatic() failed")
			}

		case protocol.SvcTempEntity:
			c.CL_ParseTEnt()

		case protocol.SvcKilledMonster:
			cl.stats[protocol.StatMonsters]++

		case protocol.SvcFoundSecret:
			cl.stats[protocol.StatSecrets]++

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
			cl.cdtrack = c.cl_net_message.ReadUint8()

		case protocol.SvcIntermission:
			cl.intermission = 1
			if cls.demoplayback {
				cl.completed_time = int(cls.demotime)
			} else {
				cl.completed_time = int(cls.realtime)
			}
			cl.solo_completed_time = int(cl.servertime)
			c.renderer.RecalcView = 1 // go to full screen
			for i = 0; i < 3; i++ {
				cl.simorg[i] = c.MSG_ReadCoord()
			}
			for i = 0; i < 3; i++ {
				cl.simangles[i] = c.MSG_ReadAngle()
			}
			cl.simvel = qmath.Vec3{}
			c.TP_ExecTrigger("f_mapend")

		case protocol.SvcFinale:
			cl.intermission = 2
			if cls.demoplayback {
				cl.completed_time = int(cls.demotime)
			} else {
				cl.completed_time = int(cls.realtime)
			}
			cl.solo_completed_time = int(cl.servertime)
			c.renderer.RecalcView = 1 // go to full screen
			c.SCR_CenterPrint(c.cl_net_message.ReadString())

		case protocol.SvcSellScreen:
			cmd.ExecuteString("help")

		case protocol.SvcSmallKick:
			cl.ideal_punchangle = -2

		case protocol.SvcBigKick:
			cl.ideal_punchangle = -4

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
			if !cls.mvdplayback {
				qerr.Errorf("CL_ParseServerMessage: svc_nails2 without cls.mvdplayback")
			}
			c.CL_ParseProjectiles(true)

		case protocol.SvcChokeCount: // some preceding packets were choked
			i = c.cl_net_message.ReadUint8()
			for j = cls.netchan.IncomingAcknowledged - 1; i > 0 && j > cls.netchan.OutgoingSequence-protocol.UpdateBackup; j-- {
				if cl.frames[j&protocol.UpdateMask].receivedtime != -3 {
					cl.frames[j&protocol.UpdateMask].receivedtime = -2
					i--
				}
			}

		case protocol.SvcModelList:
			c.CL_ParseModellist(0)

		case protocol.SvcFTEModelListShort:
			if cls.ftexsupported&protocol.FTEXModelDouble == 0 {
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
			cl.maxspeed = c.cl_net_message.ReadFloat32()

		case protocol.SvcEntGravity:
			cl.entgravity = c.cl_net_message.ReadFloat32()

		case protocol.SvcSetPause:
			if c.cl_net_message.ReadUint8() != 0 {
				cl.paused |= PAUSED_SERVER
			} else {
				cl.paused &^= PAUSED_SERVER
			}

		case protocol.SvcFTELightStyleCol:
			if cls.ftexsupported&protocol.FTEXLightStyleColour == 0 {
				qerr.Errorf("Got unexpected svcfte_lightstylecol")
			}
			i = c.cl_net_message.ReadUint8()
			if i >= protocol.MaxLightStyles {
				qerr.Errorf("svc_lightstyle > MAX_LIGHTSTYLES")
			}
			c.cl_net_message.ReadUint8() // Discard the colour
			c.cl_scene.LightStyles[i].Map = qtext.Truncate(c.cl_net_message.ReadString(), protocol.MaxStyleString)
			c.cl_scene.LightStyles[i].Length = len(c.cl_scene.LightStyles[i].Map)

		case protocol.SvcFTESpawnStatic2:
			if cls.ftexsupported&protocol.FTEXSpawnBaseline2 == 0 {
				qerr.Errorf("Got unexpected svcfte_spawnstatic2")
			}
			c.CL_ParseFTESpawnStatic2()

		case protocol.SvcFTESpawnBaseline2:
			if cls.ftexsupported&protocol.FTEXSpawnBaseline2 == 0 {
				qerr.Errorf("Got unexpected svcfte_spawnbaseline2")
			}
			c.CL_ParseFTESpawnBaseLine2()

		case protocol.SvcFTEUpdateStatFloat:
			if cls.ftexsupported&protocol.FTEXCSQC == 0 {
				qerr.Errorf("Got unexpected svcfte_updatestatfloat")
			}
			i = c.cl_net_message.ReadUint8()
			f := c.cl_net_message.ReadFloat32()
			c.CL_SetStat(i, int(f))

		case protocol.SvcQizmoVoice:
			c.CL_ParseQizmoVoice()
		}

		// C never updates prevcmd, so the error above always says -1

		if cls.demorecording {
			if cls.demomessage.Size == 0 {
				cls.demomessage.Init(cls.demomessage_data[:])
				cls.demomessage.Write(c.cl_net_message.Data[:8])
			}
			if svc == protocol.SvcDeltaPacketEntities {
				CL_WriteDemoEntities()
			} else {
				cls.demomessage.Write(c.cl_net_message.Data[msg_svc_start:c.cl_net_message.ReadPos])
			}
		}
	}

	if cls.demorecording {
		if cls.demomessage.Size != 0 {
			c.CL_WriteDemoMessage(&cls.demomessage)
		}
	}

	c.CL_SetSolidEntities()
}
