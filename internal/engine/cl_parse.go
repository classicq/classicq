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
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/dump"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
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

func MSG_ReadCoord() float32 {
	if cls.ftexsupported&protocol.FTEX_FLOATCOORDS != 0 {
		return protocol.MSG_ReadFloat(&cl_net_message)
	}
	return float32(float64(protocol.MSG_ReadShort(&cl_net_message)) * (1.0 / 8))
}

func MSG_ReadAngle() float32 {
	if cls.ftexsupported&protocol.FTEX_FLOATCOORDS != 0 {
		return protocol.MSG_ReadAngle16(&cl_net_message)
	}
	return float32(float64(protocol.MSG_ReadChar(&cl_net_message)) * (360.0 / 256))
}

var oldparsecountmod int
var parsecountmod int
var parsecounttime float64

//=============================================================================

var packet_latency [NET_TIMINGS]int

func CL_CalcNet() int {
	for i := cls.netchan.outgoing_sequence - protocol.UPDATE_BACKUP + 1; i <= cls.netchan.outgoing_sequence; i++ {
		frame := &cl.frames[i&protocol.UPDATE_MASK]
		if frame.receivedtime == -1 {
			packet_latency[i&NET_TIMINGSMASK] = 9999 // dropped
		} else if frame.receivedtime == -2 {
			packet_latency[i&NET_TIMINGSMASK] = 10000 // choked
		} else if frame.receivedtime == -3 {
			packet_latency[i&NET_TIMINGSMASK] = -1 // choked by c2spps
		} else if frame.invalid {
			packet_latency[i&NET_TIMINGSMASK] = 9998 // invalid delta
		} else {
			packet_latency[i&NET_TIMINGSMASK] = int((frame.receivedtime - frame.senttime) * 20)
		}
	}

	lost, packetcount := 0, 0
	for a := 0; a < NET_TIMINGS; a++ {
		if cl_oldPL.Float() == 0 && a < protocol.UPDATE_BACKUP && (cls.realtime-
			cl.frames[(cls.netchan.outgoing_sequence-a)&protocol.UPDATE_MASK].senttime) < float64(cls.latency) {
			continue
		}
		i := (cls.netchan.outgoing_sequence - a) & NET_TIMINGSMASK
		if packet_latency[i] == 9999 {
			lost++
		}
		if packet_latency[i] != -1 { // don't count packets choked by c2spps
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

	buf := fmt.Sprintf("%cdownload %s", protocol.Clc_stringcmd, cls.downloadname)
	if len(buf) < 1500 {
		NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
		cls.downloadnumber++
		return false
	}
	return true
}

func Model_NextDownload() {
	if cls.downloadnumber == 0 {
		console.Printf("Checking models...\n")
		cls.downloadnumber = 1
	}

	cls.downloadtype = dl_model
	for ; cls.downloadnumber < protocol.MAX_MODELS && cl.model_name[cls.downloadnumber] != ""; cls.downloadnumber++ {
		if strings.Contains(cl.model_name[cls.downloadnumber], "*") {
			continue // inline brush model
		}
		if !CL_CheckOrDownloadFile(cl.model_name[cls.downloadnumber]) {
			return // started a download
		}
	}

	if !com_serveractive {
		mapnamestr := qtext.TruncateStripExt(qtext.FileName(cl.model_name[1]), qtext.MaxQPath)
		mapname.ForceSet(mapnamestr)
		R_PreMapLoad()
	}

	for i := 1; i < protocol.MAX_MODELS; i++ {
		if cl.model_name[i] == "" {
			break
		}

		cl.model_precache[i] = Mod_ForName(cl.model_name[i], false)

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
			Host_EndGame()
			return
		}
	}

	// all done
	cl.worldmodel = cl.model_precache[1]
	if cl.worldmodel == nil {
		Host_Error("Model_NextDownload: NULL worldmodel")
	}

	// Clear out leaf efrag stuff
	for i := 1; i < cl.worldmodel.numleafs+1; i++ {
		cl.worldmodel.leafs[i].efrags = nil
	}

	R_NewMap()
	TP_NewMap()
	MT_NewMap()
	Stats_NewMap()
	R_DrawFlat_NewMap()

	if cls.netqw != nil {
		// done with modellist, request first of static signon messages
		buf := fmt.Sprintf("%cprespawn %d 0 %d", protocol.Clc_stringcmd, cl.servercount, int32(cl.worldmodel.checksum2))
		if len(buf) < 128 {
			NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
		}
	}
}

func Sound_NextDownload() {
	if cls.downloadnumber == 0 {
		console.Printf("Checking sounds...\n")
		cls.downloadnumber = 1
	}

	cls.downloadtype = dl_sound
	for ; cls.downloadnumber < protocol.MAX_SOUNDS && cl.sound_name[cls.downloadnumber] != ""; cls.downloadnumber++ {
		s := cl.sound_name[cls.downloadnumber]
		if !CL_CheckOrDownloadFile(fmt.Sprintf("sound/%s", s)) {
			return // started a download
		}
	}

	for i := 1; i < protocol.MAX_SOUNDS; i++ {
		if cl.sound_name[i] == "" {
			break
		}
		cl.sound_precache[i] = S_PrecacheSound(cl.sound_name[i])
	}

	// done with sounds, request models now
	cl.model_precache = [protocol.MAX_MODELS]*model_t{}
	for i := range cl_modelindices {
		cl_modelindices[i] = -1
	}

	if cls.netqw != nil {
		buf := fmt.Sprintf("%cmodellist %d %d", protocol.Clc_stringcmd, cl.servercount, 0)
		if len(buf) < 128 {
			NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
		}
	}
}

func CL_RequestNextDownload() {
	switch cls.downloadtype {
	case dl_single:
	case dl_model:
		Model_NextDownload()
	case dl_sound:
		Sound_NextDownload()
	default:
		Com_DPrintf("Unknown download type.\n")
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

func CL_FinishDownloadFile() {
	CL_CleanupActiveDownload(true)
	CL_RequestNextDownload()
}

const (
	FTECHUNKSIZE = 1024
	FTEMAXBLOCKS = 1024 // must be a power of two
)

var chunked_download_number int // bumped per file header, never reset
var chunked_size int
var chunked_received_bytes int
var chunked_received [FTEMAXBLOCKS]int
var chunked_first_block int
var chunked_block_cycle int

func CL_NextChunkToRequest() int {
	total_blocks := (chunked_size + FTECHUNKSIZE - 1) / FTECHUNKSIZE
	for i := 0; i < FTEMAXBLOCKS; i++ {
		chunked_block_cycle++
		b := (chunked_block_cycle & (FTEMAXBLOCKS - 1)) + chunked_first_block
		if b >= total_blocks {
			continue
		}
		if chunked_received[b&(FTEMAXBLOCKS-1)] == 0 {
			return b
		}
	}
	return -1
}

func CL_SendChunkRequest(chunknum int) {
	if cls.netqw == nil {
		return
	}
	buf := fmt.Sprintf("%cnextdl %d %d %d", protocol.Clc_stringcmd, chunknum, cls.downloadpercent, chunked_download_number)
	if len(buf) < 64 {
		if chunknum < 0 {
			NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
		} else {
			NetQW_AppendUnreliableBuffer(cls.netqw, append([]byte(buf), 0))
		}
	}
}

var chunked_last_push_time float64

func CL_SendChunkedDownloadRequests() {
	const chunks_per_tick = 30 // matches mvdsv sv_downloadchunksperframe cap

	if cls.download == nil {
		return
	}
	if cls.ftexsupported&protocol.FTEX_CHUNKEDDOWNLOADS == 0 {
		return
	}

	if cls.netqw != nil {
		now := sys.Seconds()
		interval := float64(NetQW_GetFrameTime(cls.netqw)) / 1000000.0
		if now-chunked_last_push_time < interval {
			return
		}
		chunked_last_push_time = now
	}

	for j := 0; j < chunks_per_tick; j++ {
		i := CL_NextChunkToRequest()
		if i < 0 {
			CL_SendChunkRequest(-1)
			cls.downloadpercent = 100
			CL_FinishDownloadFile()
			return
		}
		CL_SendChunkRequest(i)
	}
}

func CL_ChunkedDownloadHeader(filesize int, filename string) {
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
			Com_DPrintf("Server cancelled download of \"%s\"\n", filename)
		case -2:
			console.Printf("Server refused upload of \"%s\"\n", filename)
		default:
			console.Printf("\"%s\" not found on server\n", filename)
		}
		CL_RequestNextDownload()
		return
	}

	if !CL_OpenDownloadFile() {
		CL_RequestNextDownload()
		return
	}

	cls.downloadpercent = 0
	chunked_download_number++
	chunked_size = filesize
	chunked_received_bytes = 0
	chunked_first_block = 0
	chunked_block_cycle = -1 // first request asks for block 0
	chunked_received = [FTEMAXBLOCKS]int{}
}

func CL_ChunkedDownloadData(chunknum int) {
	var data [FTECHUNKSIZE]byte

	protocol.MSG_ReadData(&cl_net_message, data[:])

	if cls.download == nil || cls.demoplayback {
		return
	}
	if chunknum < chunked_first_block {
		return
	}
	if chunknum-chunked_first_block >= FTEMAXBLOCKS {
		return
	}
	if int64(chunknum)*FTECHUNKSIZE >= int64(chunked_size) {
		return
	}
	if chunked_received[chunknum&(FTEMAXBLOCKS-1)] != 0 {
		return
	}

	chunked_received_bytes += FTECHUNKSIZE
	chunked_received[chunknum&(FTEMAXBLOCKS-1)] = 1
	for chunked_received[chunked_first_block&(FTEMAXBLOCKS-1)] != 0 {
		chunked_received[chunked_first_block&(FTEMAXBLOCKS-1)] = 0
		chunked_first_block++
	}

	cls.download.Seek(int64(chunknum)*FTECHUNKSIZE, io.SeekStart)
	if chunked_size-chunknum*FTECHUNKSIZE < FTECHUNKSIZE {
		cls.download.Write(data[:chunked_size-chunknum*FTECHUNKSIZE])
	} else {
		cls.download.Write(data[:])
	}

	if chunked_size > 0 {
		// 64-bit math to avoid int32 wrap on files >21 MB
		cls.downloadpercent = int((int64(chunked_received_bytes) * 100) / int64(chunked_size))
	}
	elapsed := sys.Seconds() - cls.downloadstarttime
	if elapsed > 0 {
		cls.downloadrate = int(float64(chunked_received_bytes) / 1024.0 / elapsed)
	}
}

func CL_ParseFTEChunkedDownload() {
	chunknum := protocol.MSG_ReadLong(&cl_net_message)
	if chunknum < 0 {
		filesize := protocol.MSG_ReadLong(&cl_net_message)
		filename := protocol.MSG_ReadString(&cl_net_message)
		CL_ChunkedDownloadHeader(filesize, filename)
		return
	}
	CL_ChunkedDownloadData(chunknum)
}

// OOB chunks (mvdsv burst format)
func CL_ParseChunkedDownloadOOB() {
	if cl_net_message.Readcount+4 > cl_net_message.Cursize {
		return
	}
	dlnum := protocol.MSG_ReadLong(&cl_net_message)
	if dlnum != chunked_download_number {
		Com_DPrintf("Dropping stale OOB chunk (dlnum %d vs %d)\n", dlnum, chunked_download_number)
		return
	}
	if cl_net_message.Readcount+1 > cl_net_message.Cursize {
		return
	}
	if protocol.MSG_ReadByte(&cl_net_message) != protocol.Svc_download {
		return
	}
	CL_ParseFTEChunkedDownload()
}

func CL_ParseQWDownload() {
	// read the data
	size := protocol.MSG_ReadShort(&cl_net_message)
	percent := protocol.MSG_ReadByte(&cl_net_message)

	if cls.demoplayback {
		if size > 0 {
			cl_net_message.Readcount += size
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
		CL_RequestNextDownload()
		return
	}

	// open the file if not opened yet
	if cls.download == nil {
		if !CL_OpenDownloadFile() {
			cl_net_message.Readcount += size
			console.Printf("Failed to open %s\n", cls.downloadtempname)
			CL_RequestNextDownload()
			return
		}
	}

	cls.download.Write(cl_net_message.Data[cl_net_message.Readcount : cl_net_message.Readcount+size])
	cl_net_message.Readcount += size

	elapsed := sys.Seconds() - cls.downloadstarttime
	bytes, _ := cls.download.Seek(0, io.SeekCurrent)
	if elapsed > 0 && bytes > 0 {
		cls.downloadrate = int(float64(bytes) / 1024.0 / elapsed)
	}

	if percent != 100 {
		// request next block
		cls.downloadpercent = percent
		buf := fmt.Sprintf("%cnextdl", protocol.Clc_stringcmd)
		if len(buf) < 128 {
			NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
		}
	} else {
		CL_FinishDownloadFile()
	}
}

func CL_ParseDownload() {
	if cls.ftexsupported&protocol.FTEX_CHUNKEDDOWNLOADS != 0 {
		CL_ParseFTEChunkedDownload()
	} else {
		CL_ParseQWDownload()
	}
}

var upload_data []byte
var upload_pos int
var upload_size int

func CL_NextUpload() {
	if upload_data == nil {
		return
	}

	r := min(upload_size-upload_pos, 768)
	buffer := upload_data[upload_pos : upload_pos+r]

	protocol.MSG_WriteByte(&cls.netchan.message, protocol.Clc_upload)
	protocol.MSG_WriteShort(&cls.netchan.message, r)

	upload_pos += r
	size := upload_size
	if size == 0 {
		size = 1
	}
	percent := upload_pos * 100 / size
	protocol.MSG_WriteByte(&cls.netchan.message, percent)
	protocol.SZ_Write(&cls.netchan.message, buffer)

	Com_DPrintf("UPLOAD: %6d: %d written\n", upload_pos-r, r)

	if upload_pos != upload_size {
		return
	}

	console.Printf("Upload completed\n")

	upload_data = nil
	upload_pos = 0
	upload_size = 0
}

func CL_IsUploading() bool {
	return upload_data != nil
}

func CL_StopUpload() {
	upload_data = nil
}

func CL_StartUpload(filename string) {
	if cls.state < ca_onserver {
		return // gotta be connected
	}

	if CL_IsUploading() {
		CL_StopUpload()
	}

	f, size := fs.OpenRead(fmt.Sprintf("%s/%s", fs.BaseDir, filename))
	if size == -1 {
		return
	}

	Com_DPrintf("Upload starting of %d...\n", size)

	upload_data = make([]byte, size)
	if n, _ := io.ReadFull(f, upload_data); n != size {
		f.Close()
		CL_StopUpload()
		return
	}
	f.Close()

	upload_size = size
	upload_pos = 0

	CL_NextUpload()
}

/*
=====================================================================
  SERVER CONNECTING MESSAGES
=====================================================================
*/

func CL_ParseServerData() {
	cflag := false

	Com_DPrintf("Serverdata packet received.\n")

	// wipe the clientState_t struct
	CL_ClearState()

	cshift_empty = cshift_t{} // Tonik

	// parse protocol version number
	// allow 2.2 and 2.29 demos to play
	var protover int
	for {
		protover = protocol.MSG_ReadLong(&cl_net_message)
		if protover == protocol.QW_PROTOEXT_FTEX {
			cls.ftexsupported = uint32(protocol.MSG_ReadLong(&cl_net_message)) & protocol.FTEX_SUPPORTED
		} else if protover == protocol.QW_PROTOEXT_FTE2 {
			cls.fte2supported = uint32(protocol.MSG_ReadLong(&cl_net_message)) & protocol.FTE2_SUPPORTED
		} else if protover == protocol.QW_PROTOEXT_MVD1 {
			cls.mvdprotocolextensions1 = uint32(protocol.MSG_ReadLong(&cl_net_message)) & protocol.MVD1_SUPPORTED
		} else {
			break
		}
	}

	if cls.ftexsupported&protocol.FTEX_TRANS != 0 {
		console.Printf("Protocol: modern (FTE_PEXT2)\n")
	} else if cls.ftexsupported != 0 {
		console.Printf("Protocol: extended QW\n")
	} else {
		console.Printf("Protocol: vanilla 2.40\n")
	}

	if protover != protocol.PROTOCOL_VERSION &&
		!(cls.demoplayback && (protover == 26 || protover == 27 || protover == 28)) {
		Host_Error("Server returned version %d (0x%08x), not %d\nYou probably need to upgrade.\nCheck https://classicq.github.io/", protover, uint32(protover), protocol.PROTOCOL_VERSION)
	}

	cl.protoversion = protover

	cl.servercount = protocol.MSG_ReadLong(&cl_net_message)

	// game directory
	str := protocol.MSG_ReadString(&cl_net_message)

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

	if !com_serveractive {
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
		olddemotime = protocol.MSG_ReadFloat(&cl_net_message)
		nextdemotime = olddemotime
		cls.netchan.last_received = olddemotime
		cl.playernum = protocol.MAX_CLIENTS - 1
		cl.spectator = 1
		for i := 0; i < protocol.UPDATE_BACKUP; i++ {
			cl.frames[i].playerstate[cl.playernum].pm_type = int(PM_SPECTATOR)
		}
	} else {
		cl.playernum = protocol.MSG_ReadByte(&cl_net_message)
		if cl.playernum&128 != 0 {
			cl.spectator = 1
			cl.playernum &^= 128
		}
	}

	// get the full level name
	str = protocol.MSG_ReadString(&cl_net_message)
	cl.levelname = qtext.Truncate(str, 40)

	// get the movevars
	movevars.gravity = protocol.MSG_ReadFloat(&cl_net_message)
	movevars.stopspeed = protocol.MSG_ReadFloat(&cl_net_message)
	cl.maxspeed = protocol.MSG_ReadFloat(&cl_net_message)
	movevars.spectatormaxspeed = protocol.MSG_ReadFloat(&cl_net_message)
	movevars.accelerate = protocol.MSG_ReadFloat(&cl_net_message)
	movevars.airaccelerate = protocol.MSG_ReadFloat(&cl_net_message)
	movevars.wateraccelerate = protocol.MSG_ReadFloat(&cl_net_message)
	movevars.friction = protocol.MSG_ReadFloat(&cl_net_message)
	movevars.waterfriction = protocol.MSG_ReadFloat(&cl_net_message)
	cl.entgravity = protocol.MSG_ReadFloat(&cl_net_message)

	// separate the printfs so the server message can have a color
	console.Printf("%s", "\n\n\x1d"+strings.Repeat("\x1e", 36)+"\x1f\n\n")
	console.Printf("%c%s\n", 2, str)

	if cls.netqw != nil {
		// ask for the sound list next
		cl.sound_name = [protocol.MAX_SOUNDS]string{}
		buf := fmt.Sprintf("%csoundlist %d %d", protocol.Clc_stringcmd, cl.servercount, 0)
		if len(buf) < 128 {
			NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
		}
	}

	// now waiting for downloads, etc
	cls.state = ca_onserver
}

func CL_ParseSoundlist() {
	// precache sounds
	numsounds := protocol.MSG_ReadByte(&cl_net_message)

	for {
		str := protocol.MSG_ReadString(&cl_net_message)
		if str == "" {
			break
		}
		numsounds++
		if numsounds == protocol.MAX_SOUNDS {
			Host_Error("Server sent too many sound_precache")
		}
		cl.sound_name[numsounds] = qtext.Truncate(str, qtext.MaxQPath)
	}

	n := protocol.MSG_ReadByte(&cl_net_message)

	if n != 0 {
		if cls.netqw != nil {
			buf := fmt.Sprintf("%csoundlist %d %d", protocol.Clc_stringcmd, cl.servercount, n)
			if len(buf) < 128 {
				NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
			}
		}
		return
	}

	cls.downloadnumber = 0
	cls.downloadtype = dl_sound
	Sound_NextDownload()
}

func CL_ParseModellist(extended int) {
	// precache models and note certain default indexes
	var nummodels int
	if extended != 0 {
		nummodels = int(uint16(protocol.MSG_ReadShort(&cl_net_message)))
	} else {
		nummodels = protocol.MSG_ReadByte(&cl_net_message)
	}

	for {
		str := protocol.MSG_ReadString(&cl_net_message)
		if str == "" {
			break
		}
		nummodels++
		if nummodels >= protocol.MAX_MODELS {
			Host_Error("Server sent too many model_precache")
		}
		if str[0] == '*' {
			if nummodels == 1 {
				Host_Error("Server sent submodel too soon")
			}
			cl.model_name[nummodels] = qtext.Truncate(cl.model_name[1]+str, qtext.MaxQPath)
		} else {
			cl.model_name[nummodels] = qtext.Truncate(str, qtext.MaxQPath)
			for i := 0; i < int(cl_num_modelindices); i++ {
				if cl_modelnames[i] == cl.model_name[nummodels] {
					cl_modelindices[i] = nummodels
					break
				}
			}
		}
	}

	if nummodels+1 < protocol.MAX_MODELS {
		cl.model_name[nummodels+1] = ""
	}

	if n := protocol.MSG_ReadByte(&cl_net_message); n != 0 {
		// preserve high byte for MODELDBL resume past 255
		next_index := (nummodels & 0xff00) + n
		if cls.netqw != nil {
			buf := fmt.Sprintf("%cmodellist %d %d", protocol.Clc_stringcmd, cl.servercount, next_index)
			if len(buf) < 128 {
				NetQW_AppendReliableBuffer(cls.netqw, append([]byte(buf), 0))
			}
		}
		return
	}

	cls.downloadnumber = 0
	cls.downloadtype = dl_model
	Model_NextDownload()
}

func CL_ParseBaseline(es *protocol.Entity_state_t) {
	es.Modelindex = protocol.MSG_ReadByte(&cl_net_message)
	es.Frame = protocol.MSG_ReadByte(&cl_net_message)
	es.Colormap = protocol.MSG_ReadByte(&cl_net_message)
	es.Skinnum = protocol.MSG_ReadByte(&cl_net_message)
	for i := 0; i < 3; i++ {
		es.Origin[i] = MSG_ReadCoord()
		es.Angles[i] = MSG_ReadAngle()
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
func CL_ParseStatic() bool {
	var es protocol.Entity_state_t

	sent := &static_entity{}

	CL_ParseBaseline(&es)

	ent := &sent.ent

	// copy it to the current state
	ent.model = cl.model_precache[es.Modelindex]
	ent.frame = es.Frame
	ent.skinnum = es.Skinnum

	ent.origin = es.Origin
	ent.angles = es.Angles

	R_AddEfrags(ent)

	cl_linkStatic(sent)

	return true
}

func CL_ParseStaticSound() {
	var org qmath.Vec3

	for i := 0; i < 3; i++ {
		org[i] = MSG_ReadCoord()
	}
	sound_num := protocol.MSG_ReadByte(&cl_net_message)
	vol := protocol.MSG_ReadByte(&cl_net_message)
	atten := protocol.MSG_ReadByte(&cl_net_message)

	if cl_staticsounds.Float() != 0 {
		S_StaticSound(cl.sound_precache[sound_num], org, float32(vol), float32(atten))
	}
}

/*
=====================================================================
ACTION MESSAGES
=====================================================================
*/

func CL_ParseStartSoundPacket() {
	var pos qmath.Vec3

	channel := protocol.MSG_ReadShort(&cl_net_message)

	volume := protocol.DEFAULT_SOUND_PACKET_VOLUME
	if channel&protocol.SND_VOLUME != 0 {
		volume = protocol.MSG_ReadByte(&cl_net_message)
	}

	var attenuation float32 = protocol.DEFAULT_SOUND_PACKET_ATTENUATION
	if channel&protocol.SND_ATTENUATION != 0 {
		attenuation = float32(float64(protocol.MSG_ReadByte(&cl_net_message)) / 64.0)
	}

	sound_num := protocol.MSG_ReadByte(&cl_net_message)

	for i := 0; i < 3; i++ {
		pos[i] = MSG_ReadCoord()
	}

	ent := (channel >> 3) & 1023
	channel &= 7

	if ent > CL_MAX_EDICTS {
		Host_Error("CL_ParseStartSoundPacket: ent = %d", ent)
	}

	if cls.mvdplayback {
		tracknum := Cam_TrackNum()
		if cl.spectator != 0 && tracknum != -1 && ent == tracknum+1 {
			ent = cl.playernum + 1
		}
	}

	S_StartSound(ent, channel, cl.sound_precache[sound_num], pos, float32(float64(volume)/255.0), attenuation)

	if ent == cl.playernum+1 {
		TP_CheckPickupSound(cl.sound_name[sound_num], pos)
	}
}

// Server information pertaining to this client only, sent every frame
func CL_ParseClientdata() {
	// calculate simulated time of message
	oldparsecountmod = parsecountmod

	newparsecount := cls.netchan.incoming_acknowledged
	if cls.mvdplayback {
		cl.oldparsecount = newparsecount - 1
	} else {
		cl.oldparsecount = cl.parsecount
	}
	cl.parsecount = newparsecount
	parsecountmod = cl.parsecount & protocol.UPDATE_MASK
	frame := &cl.frames[parsecountmod]

	if cls.mvdplayback {
		frame.senttime = cls.realtime - cls.frametime
	}

	parsecounttime = cl.frames[parsecountmod].senttime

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
func CL_ProcessUserInfo(slot int, player *player_info_t, key string, allkeys bool) {
	player.name = qtext.Truncate(protocol.Info_ValueForKey(player.userinfo, "name"), MAX_SCOREBOARDNAME)

	if player.name == "" && player.userid != 0 && len(player.userinfo) >= protocol.MAX_INFO_STRING-17 {
		// somebody's trying to hide himself by overloading userinfo
		player.name = " "
	}

	player.real_topcolor = byte(qtext.Atoi(protocol.Info_ValueForKey(player.userinfo, "topcolor")))
	player.real_bottomcolor = byte(qtext.Atoi(protocol.Info_ValueForKey(player.userinfo, "bottomcolor")))
	player.team = protocol.Info_ValueForKey(player.userinfo, "team")

	if protocol.Info_ValueForKey(player.userinfo, "*spectator") != "" {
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

	Sbar_Changed()

	colourschanged := allkeys || key == "topcolor" || key == "bottomcolor"
	teamchanged := allkeys || key == "team"

	update_skin := allkeys ||
		(player.spectator == 0 && (key == "skin" || colourschanged || teamchanged))

	if (cl.spectator != 0 && Cam_TrackNum() == slot) || cl.playernum == -1 || slot == cl.playernum {
		if teamchanged {
			TP_RecalculateSkins()
			TP_RecalculateColours()
		}
	} else {
		if update_skin {
			TP_CalculateSkinForPlayer(uint(slot))
		}
		if colourschanged || teamchanged {
			TP_CalculateColoursForPlayer(uint(slot))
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

func CL_PlayerEnterSlot(player *player_info_t) {
	player.ignored = false
	slot := cl_playerSlot(player)
	oldplayerstates[slot] = player_state_t{}
	Stats_EnterSlot(slot)
}

func CL_PlayerLeaveSlot(player *player_info_t) {
}

func CL_UpdateUserinfo() {
	slot := protocol.MSG_ReadByte(&cl_net_message)
	if slot >= protocol.MAX_CLIENTS {
		Host_Error("CL_ParseServerMessage: svc_updateuserinfo > MAX_CLIENTS")
	}

	player := &cl.players[slot]

	was_empty_slot := player.name == ""

	player.userid = protocol.MSG_ReadLong(&cl_net_message)
	player.userinfo = qtext.Truncate(protocol.MSG_ReadString(&cl_net_message), protocol.MAX_INFO_STRING)

	CL_ProcessUserInfo(slot, player, "", true)

	if player.name != "" && was_empty_slot {
		CL_PlayerEnterSlot(player)
	} else if player.name == "" && !was_empty_slot {
		CL_PlayerLeaveSlot(player)
	}
}

func CL_SetInfo() {
	slot := protocol.MSG_ReadByte(&cl_net_message)
	if slot >= protocol.MAX_CLIENTS {
		Host_Error("CL_ParseServerMessage: svc_setinfo > MAX_CLIENTS")
	}

	player := &cl.players[slot]

	key := qtext.Truncate(protocol.MSG_ReadString(&cl_net_message), protocol.MAX_INFO_STRING)
	value := qtext.Truncate(protocol.MSG_ReadString(&cl_net_message), protocol.MAX_INFO_STRING)

	if !cl.teamfortress { // don't allow cheating in TF
		Com_DPrintf("SETINFO %s: %s=%s\n", player.name, key, value)
	}

	player.userinfo = protocol.Info_SetValueForStarKey(player.userinfo, key, value, protocol.MAX_INFO_STRING)

	CL_ProcessUserInfo(slot, player, key, false)
}

// Called by CL_FullServerinfo_f and CL_ParseServerInfoChange
func CL_ProcessServerInfo() {
	var fpd int

	// game type (sbar code checks it) (GAME_DEATHMATCH default)
	if p := protocol.Info_ValueForKey(cl.serverinfo, "deathmatch"); p != "" {
		if qtext.Atoi(p) != 0 {
			cl.gametype = protocol.GAME_DEATHMATCH
		} else {
			cl.gametype = protocol.GAME_COOP
		}
	} else {
		cl.gametype = protocol.GAME_DEATHMATCH
	}

	// server side fps restriction
	cl.maxfps = qtext.ParseFloat(protocol.Info_ValueForKey(cl.serverinfo, "maxfps"))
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
		cl.watervis = qtext.Atoi(protocol.Info_ValueForKey(cl.serverinfo, "watervis")) != 0
		cl.allow_lumas = true
		cl.fbskins = 1
		cl.truelightning = 1
		fpd = qtext.Atoi(protocol.Info_ValueForKey(cl.serverinfo, "fpd"))
	} else {
		cl.watervis = qtext.Atoi(protocol.Info_ValueForKey(cl.serverinfo, "watervis")) != 0
		cl.allow_lumas = protocol.Info_ValueForKey(cl.serverinfo, "24bit_fbs") == "1"
		if fbskins := protocol.Info_ValueForKey(cl.serverinfo, "fbskins"); fbskins != "" {
			cl.fbskins = qtext.Bound(float32(0), qtext.ParseFloat(fbskins), float32(1))
		} else if cl.teamfortress {
			cl.fbskins = 0
		} else {
			cl.fbskins = 1
		}
		truelightning := protocol.Info_ValueForKey(cl.serverinfo, "fakeshaft")
		if truelightning == "" {
			truelightning = protocol.Info_ValueForKey(cl.serverinfo, "truelightning")
		}
		if truelightning != "" {
			cl.truelightning = qtext.Bound(float32(0), qtext.ParseFloat(truelightning), float32(1))
		} else {
			cl.truelightning = 1
		}
		fpd = qtext.Atoi(protocol.Info_ValueForKey(cl.serverinfo, "fpd"))
	}

	p := protocol.Info_ValueForKey(cl.serverinfo, "status")
	standby := qtext.CompareFold(p, "standby") == 0
	countdown := qtext.CompareFold(p, "countdown") == 0

	if (cl.standby || cl.countdown) && !(standby || countdown) {
		cl.gametime = 0
		cls.demotimeoffset = cls.realactualdemotime
	}

	cl.standby = standby
	cl.countdown = countdown

	if minlight := protocol.Info_ValueForKey(cl.serverinfo, "minlight"); minlight != "" {
		cl.minlight = qtext.Bound(0, qtext.ParseInt(minlight), 255)
	} else {
		cl.minlight = 4
	}

	// ZQuake extension bits
	cl.z_ext = qtext.Atoi(protocol.Info_ValueForKey(cl.serverinfo, "*z_ext"))

	// movement vars for prediction
	cl.bunnyspeedcap = qtext.ParseFloat(protocol.Info_ValueForKey(cl.serverinfo, "pm_bunnyspeedcap"))
	movevars.slidefix = qtext.ParseInt(protocol.Info_ValueForKey(cl.serverinfo, "pm_slidefix"))
	movevars.airstep = qtext.ParseInt(protocol.Info_ValueForKey(cl.serverinfo, "pm_airstep"))
	if p := protocol.Info_ValueForKey(cl.serverinfo, "pm_ktjump"); p != "" {
		movevars.ktjump = qtext.ParseFloat(p)
	} else if cl.teamfortress {
		movevars.ktjump = 0
	} else {
		movevars.ktjump = 0.5
	}

	// deathmatch and teamplay
	cl.deathmatch = qtext.Atoi(protocol.Info_ValueForKey(cl.serverinfo, "deathmatch"))
	teamplay := qtext.Atoi(protocol.Info_ValueForKey(cl.serverinfo, "teamplay"))

	// update skins if needed
	skin_refresh := (teamplay == 0) != (cl.teamplay == 0) || ((fpd^cl.fpd)&(FPD_NO_FORCE_COLOR|FPD_NO_FORCE_SKIN)) != 0
	cl.teamplay = teamplay
	cl.fpd = fpd
	if skin_refresh {
		TP_RecalculateColours()
		TP_RecalculateSkins()
	}
}

func CL_ParseServerInfoChange() {
	key := qtext.Truncate(protocol.MSG_ReadString(&cl_net_message), protocol.MAX_INFO_STRING)
	value := qtext.Truncate(protocol.MSG_ReadString(&cl_net_message), protocol.MAX_INFO_STRING)

	Com_DPrintf("SERVERINFO: %s=%s\n", key, value)

	cl.serverinfo = protocol.Info_SetValueForKey(cl.serverinfo, key, value, protocol.MAX_SERVERINFO_STRING)

	CL_ProcessServerInfo()
}

// for CL_ParsePrint
func FlushString(s string, level int, team bool, offset int) {
	if level == protocol.PRINT_CHAT {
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

	TP_SearchForMsgTriggers(s[offset:], level)
	Stats_ParsePrint(s, level)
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

func CL_ParsePrint() {
	flags := 0
	offset := 0

	level := protocol.MSG_ReadByte(&cl_net_message)
	s := protocol.MSG_ReadString(&cl_net_message)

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

	if level == protocol.PRINT_CHAT {
		if TP_SuppressMessage(&s) {
			return
		}

		flags = TP_CategorizeMessage(s, &offset)

		FChecks_CheckRequest(s)

		if Ignore_Message(s, flags, offset) {
			return
		}

		if flags == 2 {
			tail, ok := TP_FilterMessage(s[offset:])
			s = s[:offset] + tail
			if !ok {
				return
			}
		}

		check_flood := Ignore_Check_Flood(s, flags, offset)
		if check_flood == IGNORE_NO_ADD {
			return
		} else if check_flood == NO_IGNORE_ADD {
			Ignore_Flood_Add(s)
		}

		suppress_talksound := false
		if flags == 2 {
			var tail string
			tail, suppress_talksound = TP_CheckSoundTrigger(s[offset:])
			s = s[:offset] + tail
		}

		if cl_chatsound.Float() == 0 || // no sound at all
			(cl_chatsound.Float() == 2 && flags != 2) { // only play sound in mm2
			suppress_talksound = true
		}

		if !suppress_talksound {
			S_LocalSound("misc/talk.wav")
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
		FlushString(cl.sprint_buf, cl.sprint_level, false, 0)
		cl.sprint_buf = ""
	}

	if qtext.At(s, 0) == 1 || qtext.At(s, 0) == 2 {
		FlushString(s, level, flags == 2, offset)
		return
	}

	cl.sprint_buf = qtext.Append(cl.sprint_buf, s, 2048)
	cl.sprint_level = level

	if p := strings.LastIndexByte(cl.sprint_buf, '\n'); p >= 0 {
		str := cl.sprint_buf[:p+1]
		cl.sprint_buf = cl.sprint_buf[p+1:]
		FlushString(str, level, flags == 2, offset)
	}
}

func CL_ParseStufftext() {
	s := protocol.MSG_ReadString(&cl_net_message)

	Com_DPrintf("stufftext: %s\n", s)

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

func CL_SetStat(stat int, value int) {
	if stat < 0 || stat >= protocol.MAX_CL_STATS {
		Host_Error("CL_SetStat: %d is invalid", stat)
	}

	if cls.mvdplayback {
		// C indexes the players array with lastto unchecked
		if cls.lastto >= 0 && cls.lastto < protocol.MAX_CLIENTS {
			cl.players[cls.lastto].stats[stat] = value
		}
		if Cam_TrackNum() != cls.lastto {
			return
		}
	}

	Sbar_Changed()

	if stat == protocol.STAT_ITEMS {
		// set flash times
		Sbar_Changed()
		for j := 0; j < 32; j++ {
			if value&(1<<j) != 0 && cl.stats[stat]&(1<<j) == 0 {
				cl.item_gettime[j] = float32(cl.time)
			}
		}
	}

	cl.stats[stat] = value

	if stat == protocol.STAT_TIME && cl.z_ext&protocol.Z_EXT_SERVERTIME != 0 {
		cl.servertime_works = true
		cl.servertime = float64(cl.stats[protocol.STAT_TIME]) * 0.001
	}

	TP_StatChanged(stat, value)
}

func CL_MuzzleFlash() {
	var forward qmath.Vec3

	i := protocol.MSG_ReadShort(&cl_net_message)

	if cl_muzzleflash.Float() == 0 {
		return
	}

	if cl.validsequence == 0 {
		return
	}

	if uint32(i-1) >= protocol.MAX_CLIENTS {
		// a monster firing
		num_ent := cl.frames[cl.validsequence&protocol.UPDATE_MASK].packet_entities.Num_entities
		for j := 0; j < num_ent; j++ {
			ent := &cl.frames[cl.validsequence&protocol.UPDATE_MASK].packet_entities.Entities[j]
			if ent.Number == i {
				dl := CL_AllocDlight(-i)
				qmath.AngleVectors(ent.Angles, &forward, nil, nil)
				dl.origin = qmath.MA(ent.Origin, 18, forward)
				dl.radius = float32(200 + (sys.Rand() & 31))
				dl.minlight = 32
				dl.die = float32(cl.time + 0.1)
				dl.type_ = int(lt_muzzleflash)
				break
			}
		}
		return
	}

	if cl_muzzleflash.Float() == 2 && i-1 == cl.viewplayernum {
		return
	}

	dl := CL_AllocDlight(-i)
	mod := parsecountmod
	if cls.mvdplayback {
		mod = oldparsecountmod
	}
	state := &cl.frames[mod].playerstate[i-1]
	qmath.AngleVectors(state.viewangles, &forward, nil, nil)
	dl.origin = qmath.MA(state.origin, 18, forward)
	dl.radius = float32(200 + (sys.Rand() & 31))
	dl.minlight = 32
	dl.die = float32(cl.time + 0.1)
	dl.type_ = int(lt_muzzleflash)
}

func CL_ParseFTESpawnBaseLine2() {
	bits := uint16(protocol.MSG_ReadShort(&cl_net_message))
	// entity number is low 9 bits (mask 511)
	CL_ParseDelta(&nullentitystate, &cl_entities[bits&511].baseline, int(bits))
}

func CL_ParseFTESpawnStatic2() {
	bits := uint16(protocol.MSG_ReadShort(&cl_net_message))
	es := nullentitystate
	CL_ParseDelta(&nullentitystate, &es, int(bits))

	sent := &static_entity{}
	ent := &sent.ent
	ent.model = cl.model_precache[es.Modelindex]
	ent.frame = es.Frame
	ent.skinnum = es.Skinnum
	ent.origin = es.Origin
	ent.angles = es.Angles
	R_AddEfrags(ent)

	cl_linkStatic(sent)
}

func CL_ParseQizmoVoice() {
	// read the two-byte header
	protocol.MSG_ReadByte(&cl_net_message) // 10-bit block sequence number, strictly increasing
	protocol.MSG_ReadByte(&cl_net_message) // 2-bit sample number, 4 unknown bits

	// 32 bytes of voice data follow
	for i := 0; i < 32; i++ {
		protocol.MSG_ReadByte(&cl_net_message)
	}
}

func SHOWNET(x string) {
	if cl_shownet.Float() == 2 {
		console.Printf("%3d:%s\n", cl_net_message.Readcount-1, x)
	}
}

func CL_ParseServerMessage() {
	var i, j int

	prevcmd := -1

	if cl_shownet.Float() == 1 {
		console.Printf("%d ", cl_net_message.Cursize)
	} else if cl_shownet.Float() == 2 {
		console.Printf("------------------\n")
	}

	cls.demomessage.Cursize = 0

	dump.Message(cls.netchan.incoming_sequence, cl_net_message.Cursize)

	CL_ParseClientdata()
	CL_ClearProjectiles()

	// parse the message
	for {
		if cl_net_message.Badread {
			Host_Error("CL_ParseServerMessage: Bad server message (while parsing %d)", prevcmd)
			break
		}

		msg_svc_start := cl_net_message.Readcount
		svc := protocol.MSG_ReadByte(&cl_net_message)

		if svc == -1 {
			cl_net_message.Readcount++ // so the EOM showner has the right value
			SHOWNET("END OF MESSAGE")
			break
		}

		if svc == protocol.Svc_qizmovoice {
			SHOWNET("svc_qizmovoice")
		} else if svc < len(svc_strings) {
			SHOWNET(svc_strings[svc])
		}

		dump.Svc(svc)

		// other commands
		switch svc {
		default:
			Host_Error("CL_ParseServerMessage: Illegible server message %d\n", svc)

		case protocol.Svc_nop:

		case protocol.Svc_disconnect:
			if cls.state == ca_connected {
				Host_Error("Server disconnected\n" +
					"Server version may not be compatible")
			} else {
				Com_DPrintf("Server disconnected\n")
				Host_EndGame() // the server will be killed if it tries to kick the local player
				Host_Abort()
			}

		case protocol.Svc_time:
			protocol.MSG_ReadFloat(&cl_net_message)

		case protocol.Svc_print:
			CL_ParsePrint()

		case protocol.Svc_centerprint:
			SCR_CenterPrint(protocol.MSG_ReadString(&cl_net_message))

		case protocol.Svc_stufftext:
			CL_ParseStufftext()

		case protocol.Svc_damage:
			V_ParseDamage()

		case protocol.Svc_serverdata:
			cmd.ServerBuffer.Execute() // make sure any stuffed commands are done
			CL_ParseServerData()
			vid.recalc_refdef = 1 // leave full screen intermission

		case protocol.Svc_setangle:
			if cls.mvdplayback {
				j = protocol.MSG_ReadByte(&cl_net_message)
				mvd_fixangle |= 1 << uint(j)
				if j != Cam_TrackNum() {
					for i = 0; i < 3; i++ {
						MSG_ReadAngle()
					}
				}
			}
			if !cls.mvdplayback || (cls.mvdplayback && j == Cam_TrackNum()) {
				for i = 0; i < 3; i++ {
					cl.viewangles[i] = MSG_ReadAngle()
				}
				Mouse_SetViewAngles(cl.viewangles)
			}

		case protocol.Svc_lightstyle:
			i = protocol.MSG_ReadByte(&cl_net_message)
			if i >= protocol.MAX_LIGHTSTYLES {
				Host_Error("svc_lightstyle > MAX_LIGHTSTYLES")
			}
			cl_lightstyle[i].map_ = qtext.Truncate(protocol.MSG_ReadString(&cl_net_message), protocol.MAX_STYLESTRING)
			cl_lightstyle[i].length = len(cl_lightstyle[i].map_)

		case protocol.Svc_sound:
			CL_ParseStartSoundPacket()

		case protocol.Svc_stopsound:
			i = protocol.MSG_ReadShort(&cl_net_message)
			S_StopSound(i>>3, i&7)

		case protocol.Svc_updatefrags:
			Sbar_Changed()
			i = protocol.MSG_ReadByte(&cl_net_message)
			if i >= protocol.MAX_CLIENTS {
				Host_Error("CL_ParseServerMessage: svc_updatefrags > MAX_CLIENTS")
			}
			cl.players[i].frags = protocol.MSG_ReadShort(&cl_net_message)

		case protocol.Svc_updateping:
			i = protocol.MSG_ReadByte(&cl_net_message)
			if i >= protocol.MAX_CLIENTS {
				Host_Error("CL_ParseServerMessage: svc_updateping > MAX_CLIENTS")
			}
			cl.players[i].ping = protocol.MSG_ReadShort(&cl_net_message)

		case protocol.Svc_updatepl:
			i = protocol.MSG_ReadByte(&cl_net_message)
			if i >= protocol.MAX_CLIENTS {
				Host_Error("CL_ParseServerMessage: svc_updatepl > MAX_CLIENTS")
			}
			cl.players[i].pl = byte(protocol.MSG_ReadByte(&cl_net_message))

		case protocol.Svc_updateentertime:
			// time is sent over as seconds ago
			i = protocol.MSG_ReadByte(&cl_net_message)
			if i >= protocol.MAX_CLIENTS {
				Host_Error("CL_ParseServerMessage: svc_updateentertime > MAX_CLIENTS")
			}
			now := cls.realtime
			if cls.demoplayback {
				now = cls.demotime
			}
			cl.players[i].entertime = float32(now - float64(protocol.MSG_ReadFloat(&cl_net_message)))

		case protocol.Svc_spawnbaseline:
			i = protocol.MSG_ReadShort(&cl_net_message)
			if i < 0 || i >= CL_MAX_EDICTS {
				Host_Error("CL_ParseServerMessage: svc_spawnbaseline entity %d out of range", i)
			}
			CL_ParseBaseline(&cl_entities[i].baseline)

		case protocol.Svc_spawnstatic:
			if !CL_ParseStatic() {
				Host_Error("CL_ParseServerMessage: CL_ParseStatic() failed")
			}

		case protocol.Svc_temp_entity:
			CL_ParseTEnt()

		case protocol.Svc_killedmonster:
			cl.stats[protocol.STAT_MONSTERS]++

		case protocol.Svc_foundsecret:
			cl.stats[protocol.STAT_SECRETS]++

		case protocol.Svc_updatestat:
			i = protocol.MSG_ReadByte(&cl_net_message)
			j = protocol.MSG_ReadByte(&cl_net_message)
			CL_SetStat(i, j)

		case protocol.Svc_updatestatlong:
			i = protocol.MSG_ReadByte(&cl_net_message)
			j = protocol.MSG_ReadLong(&cl_net_message)
			CL_SetStat(i, j)

		case protocol.Svc_spawnstaticsound:
			CL_ParseStaticSound()

		case protocol.Svc_cdtrack:
			cl.cdtrack = protocol.MSG_ReadByte(&cl_net_message)
			CDAudio_Play(byte(cl.cdtrack), true)

		case protocol.Svc_intermission:
			cl.intermission = 1
			if cls.demoplayback {
				cl.completed_time = int(cls.demotime)
			} else {
				cl.completed_time = int(cls.realtime)
			}
			cl.solo_completed_time = int(cl.servertime)
			vid.recalc_refdef = 1 // go to full screen
			for i = 0; i < 3; i++ {
				cl.simorg[i] = MSG_ReadCoord()
			}
			for i = 0; i < 3; i++ {
				cl.simangles[i] = MSG_ReadAngle()
			}
			cl.simvel = qmath.Vec3{}
			TP_ExecTrigger("f_mapend")

		case protocol.Svc_finale:
			cl.intermission = 2
			if cls.demoplayback {
				cl.completed_time = int(cls.demotime)
			} else {
				cl.completed_time = int(cls.realtime)
			}
			cl.solo_completed_time = int(cl.servertime)
			vid.recalc_refdef = 1 // go to full screen
			SCR_CenterPrint(protocol.MSG_ReadString(&cl_net_message))

		case protocol.Svc_sellscreen:
			cmd.ExecuteString("help")

		case protocol.Svc_smallkick:
			cl.ideal_punchangle = -2

		case protocol.Svc_bigkick:
			cl.ideal_punchangle = -4

		case protocol.Svc_muzzleflash:
			CL_MuzzleFlash()

		case protocol.Svc_updateuserinfo:
			CL_UpdateUserinfo()

		case protocol.Svc_setinfo:
			CL_SetInfo()

		case protocol.Svc_serverinfo:
			CL_ParseServerInfoChange()

		case protocol.Svc_download:
			CL_ParseDownload()

		case protocol.Svc_playerinfo:
			CL_ParsePlayerinfo()

		case protocol.Svc_nails:
			CL_ParseProjectiles(false)

		case protocol.Svc_nails2:
			if !cls.mvdplayback {
				Host_Error("CL_ParseServerMessage: svc_nails2 without cls.mvdplayback")
			}
			CL_ParseProjectiles(true)

		case protocol.Svc_chokecount: // some preceding packets were choked
			i = protocol.MSG_ReadByte(&cl_net_message)
			for j = cls.netchan.incoming_acknowledged - 1; i > 0 && j > cls.netchan.outgoing_sequence-protocol.UPDATE_BACKUP; j-- {
				if cl.frames[j&protocol.UPDATE_MASK].receivedtime != -3 {
					cl.frames[j&protocol.UPDATE_MASK].receivedtime = -2
					i--
				}
			}

		case protocol.Svc_modellist:
			CL_ParseModellist(0)

		case protocol.Svcfte_modellistshort:
			if cls.ftexsupported&protocol.FTEX_MODELDOUBLE == 0 {
				Host_Error("Got unexpected svcfte_modellistshort")
			}
			CL_ParseModellist(1)

		case protocol.Svc_soundlist:
			CL_ParseSoundlist()

		case protocol.Svc_packetentities:
			CL_ParsePacketEntities(false)

		case protocol.Svc_deltapacketentities:
			CL_ParsePacketEntities(true)

		case protocol.Svc_maxspeed:
			cl.maxspeed = protocol.MSG_ReadFloat(&cl_net_message)

		case protocol.Svc_entgravity:
			cl.entgravity = protocol.MSG_ReadFloat(&cl_net_message)

		case protocol.Svc_setpause:
			if protocol.MSG_ReadByte(&cl_net_message) != 0 {
				cl.paused |= PAUSED_SERVER
			} else {
				cl.paused &^= PAUSED_SERVER
			}
			if cl.paused != 0 {
				CDAudio_Pause()
			} else {
				CDAudio_Resume()
			}

		case protocol.Svcfte_lightstylecol:
			if cls.ftexsupported&protocol.FTEX_LIGHTSTYLECOLOUR == 0 {
				Host_Error("Got unexpected svcfte_lightstylecol")
			}
			i = protocol.MSG_ReadByte(&cl_net_message)
			if i >= protocol.MAX_LIGHTSTYLES {
				Host_Error("svc_lightstyle > MAX_LIGHTSTYLES")
			}
			protocol.MSG_ReadByte(&cl_net_message) // Discard the colour
			cl_lightstyle[i].map_ = qtext.Truncate(protocol.MSG_ReadString(&cl_net_message), protocol.MAX_STYLESTRING)
			cl_lightstyle[i].length = len(cl_lightstyle[i].map_)

		case protocol.Svcfte_spawnstatic2:
			if cls.ftexsupported&protocol.FTEX_SPAWNBASELINE2 == 0 {
				Host_Error("Got unexpected svcfte_spawnstatic2")
			}
			CL_ParseFTESpawnStatic2()

		case protocol.Svcfte_spawnbaseline2:
			if cls.ftexsupported&protocol.FTEX_SPAWNBASELINE2 == 0 {
				Host_Error("Got unexpected svcfte_spawnbaseline2")
			}
			CL_ParseFTESpawnBaseLine2()

		case protocol.Svcfte_updatestatfloat:
			if cls.ftexsupported&protocol.FTEX_CSQC == 0 {
				Host_Error("Got unexpected svcfte_updatestatfloat")
			}
			i = protocol.MSG_ReadByte(&cl_net_message)
			f := protocol.MSG_ReadFloat(&cl_net_message)
			CL_SetStat(i, int(f))

		case protocol.Svc_qizmovoice:
			CL_ParseQizmoVoice()
		}

		// C never updates prevcmd, so the error above always says -1

		if cls.demorecording {
			if cls.demomessage.Cursize == 0 {
				protocol.SZ_Init(&cls.demomessage, cls.demomessage_data[:], len(cls.demomessage_data))
				protocol.SZ_Write(&cls.demomessage, cl_net_message.Data[:8])
			}
			if svc == protocol.Svc_deltapacketentities {
				CL_WriteDemoEntities()
			} else {
				protocol.SZ_Write(&cls.demomessage, cl_net_message.Data[msg_svc_start:cl_net_message.Readcount])
			}
		}
	}

	if cls.demorecording {
		if cls.demomessage.Cursize != 0 {
			CL_WriteDemoMessage(&cls.demomessage)
		}
	}

	CL_SetSolidEntities()
}
