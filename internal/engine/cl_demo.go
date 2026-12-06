// Copyright (C) 1996-1997 Id Software, Inc.
// Copyright (C) 2005-2011 Mark Olsen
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
// See the included (GNU.txt) GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program; if not, write to the Free Software
// Foundation, Inc., 59 Temple Place - Suite 330, Boston, MA  02111-1307, USA.

package engine

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"runtime"
	"strings"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/dump"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

var olddemotime, nextdemotime float32

var td_lastframe float32 // to meter out one message a frame
var td_startframe int    // cls.framecount at start
var td_starttime float32 // realtime at second frame of timedemo

// .qwz playback through qizmo.exe is not supported; the flags keep the
// control flow.
var qwz_unpacking = false
var qwz_playback = false

var demo_dir = cvar.Var{Name: "demo_dir", Default: "qw/demos", OnChange: OnChange_demo_dir}

// little endian scalars as the demo files store them
func f32le(f float32) []byte {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], math.Float32bits(f))
	return b[:]
}

func i32le(i int32) []byte {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], uint32(i))
	return b[:]
}

func lef32(b []byte) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b)) }
func lei32(b []byte) int32   { return int32(binary.LittleEndian.Uint32(b)) }

// usercmd_t as C lays it out in memory: msec, three bytes of padding,
// angles, the three shorts, buttons and impulse. Demos store it raw.
const sizeof_usercmd_t = 24

func usercmdBytes(cmd *protocol.Usercmd_t) []byte {
	b := make([]byte, sizeof_usercmd_t)
	b[0] = cmd.Msec
	for i := 0; i < 3; i++ {
		binary.LittleEndian.PutUint32(b[4+4*i:], math.Float32bits(cmd.Angles[i]))
	}
	binary.LittleEndian.PutUint16(b[16:], uint16(cmd.Forwardmove))
	binary.LittleEndian.PutUint16(b[18:], uint16(cmd.Sidemove))
	binary.LittleEndian.PutUint16(b[20:], uint16(cmd.Upmove))
	b[22] = cmd.Buttons
	b[23] = cmd.Impulse
	return b
}

func usercmdFromBytes(b []byte, cmd *protocol.Usercmd_t) {
	cmd.Msec = b[0]
	for i := 0; i < 3; i++ {
		cmd.Angles[i] = lef32(b[4+4*i:])
	}
	cmd.Forwardmove = int16(binary.LittleEndian.Uint16(b[16:]))
	cmd.Sidemove = int16(binary.LittleEndian.Uint16(b[18:]))
	cmd.Upmove = int16(binary.LittleEndian.Uint16(b[20:]))
	cmd.Buttons = b[22]
	cmd.Impulse = b[23]
}

//=============================================================================
//								DEMO WRITING
//=============================================================================

var recordfile *os.File

var playback_recordtime float32

func DEMORECORDTIME() float32 {
	if cls.demoplayback {
		return playback_recordtime
	}
	return float32(cls.realtime)
}

const (
	DEMOCACHE_MINSIZE   = 2 * 1024 * 1024
	DEMOCACHE_FLUSHSIZE = 1024 * 1024
)

var democache protocol.Sizebuf_t
var democache_available = false

func CL_Demo_Open(name string) bool {
	if democache_available {
		protocol.SZ_Clear(&democache)
	}
	f, err := os.Create(name)
	if err != nil {
		return false
	}
	recordfile = f
	return true
}

func CL_Demo_Close() {
	if democache_available {
		recordfile.Write(democache.Data[:democache.Cursize])
	}
	recordfile.Close()
	recordfile = nil
}

func CL_Demo_Write(data []byte) {
	size := len(data)
	if democache_available {
		if size > democache.Maxsize {
			sys.Fatalf("CL_Demo_Write: size > democache.maxsize")
		} else if size > democache.Maxsize-democache.Cursize {
			console.Printf("Warning: democache overflow...flushing\n")
			overflow := size - (democache.Maxsize - democache.Cursize)
			if overflow <= DEMOCACHE_FLUSHSIZE {
				overflow = min(DEMOCACHE_FLUSHSIZE, democache.Cursize)
			}
			recordfile.Write(democache.Data[:overflow])
			copy(democache.Data, democache.Data[overflow:democache.Cursize])
			democache.Cursize -= overflow
			protocol.SZ_Write(&democache, data)
		} else {
			protocol.SZ_Write(&democache, data)
		}
	} else {
		recordfile.Write(data)
	}
}

// os.File is unbuffered, so fflush has nothing to do here.
func CL_Demo_Flush() {
}

// Writes the current user cmd
func CL_WriteDemoCmd(pcmd *protocol.Usercmd_t) {
	CL_Demo_Write(f32le(DEMORECORDTIME()))
	CL_Demo_Write([]byte{protocol.Dem_cmd})

	CL_Demo_Write(usercmdBytes(pcmd))

	var t [12]byte
	for i := 0; i < 3; i++ {
		binary.LittleEndian.PutUint32(t[4*i:], math.Float32bits(cl.viewangles[i]))
	}
	CL_Demo_Write(t[:])
	CL_Demo_Flush()
}

// Dumps the current net message, prefixed by the length and view angles
func CL_WriteDemoMessage(msg *protocol.Sizebuf_t) {
	CL_Demo_Write(f32le(DEMORECORDTIME()))
	CL_Demo_Write([]byte{protocol.Dem_read})
	CL_Demo_Write(i32le(int32(msg.Cursize)))
	CL_Demo_Write(msg.Data[:msg.Cursize])
	CL_Demo_Flush()
}

func CL_WriteDemoEntities() {
	protocol.MSG_WriteByte(&cls.demomessage, protocol.Svc_packetentities)

	pe := &cl.frames[cls.netchan.incoming_sequence&protocol.UPDATE_MASK].packet_entities
	for ent_index := 0; ent_index < pe.Num_entities; ent_index++ {
		ent := &pe.Entities[ent_index]
		protocol.MSG_WriteDeltaEntity(&cl_entities[ent.Number].baseline, ent, &cls.demomessage, true)
	}

	protocol.MSG_WriteShort(&cls.demomessage, 0) // end of packetentities
}

func CL_WriteStartupDemoMessage(msg *protocol.Sizebuf_t, seq int) {
	if !cls.demorecording {
		return
	}

	CL_Demo_Write(f32le(DEMORECORDTIME()))
	CL_Demo_Write([]byte{protocol.Dem_read})
	CL_Demo_Write(i32le(int32(msg.Cursize + 8)))
	CL_Demo_Write(i32le(int32(seq)))
	CL_Demo_Write(i32le(int32(seq)))
	CL_Demo_Write(msg.Data[:msg.Cursize])
	CL_Demo_Flush()
}

func CL_WriteSetDemoMessage() {
	if !cls.demorecording {
		return
	}

	CL_Demo_Write(f32le(DEMORECORDTIME()))
	CL_Demo_Write([]byte{protocol.Dem_set})
	CL_Demo_Write(i32le(int32(cls.netchan.outgoing_sequence)))
	CL_Demo_Write(i32le(int32(cls.netchan.incoming_sequence)))
	CL_Demo_Flush()
}

// write startup data to demo (called when demo started and cls.state == ca_active)
func CL_WriteStartupData() {
	var buf protocol.Sizebuf_t
	var buf_data [protocol.MAX_MSGLEN * 2]byte
	seq := 1

	// send the serverdata
	protocol.SZ_Init(&buf, buf_data[:], len(buf_data))

	protocol.MSG_WriteByte(&buf, protocol.Svc_serverdata)
	// Unlike C, keep the negotiated extensions: without them playback reads
	// playerinfo and coords in the vanilla layout and the demo is illegible.
	if cls.ftexsupported != 0 {
		protocol.MSG_WriteLong(&buf, protocol.QW_PROTOEXT_FTEX)
		protocol.MSG_WriteLong(&buf, int(cls.ftexsupported))
	}
	if cls.fte2supported != 0 {
		protocol.MSG_WriteLong(&buf, protocol.QW_PROTOEXT_FTE2)
		protocol.MSG_WriteLong(&buf, int(cls.fte2supported))
	}
	if cls.mvdprotocolextensions1 != 0 {
		protocol.MSG_WriteLong(&buf, protocol.QW_PROTOEXT_MVD1)
		protocol.MSG_WriteLong(&buf, int(cls.mvdprotocolextensions1))
	}
	protocol.MSG_WriteLong(&buf, protocol.PROTOCOL_VERSION)
	protocol.MSG_WriteLong(&buf, cl.servercount)
	protocol.MSG_WriteString(&buf, cls.gamedirfile)

	if cl.spectator != 0 {
		protocol.MSG_WriteByte(&buf, cl.playernum|128)
	} else {
		protocol.MSG_WriteByte(&buf, cl.playernum)
	}

	// send full levelname
	protocol.MSG_WriteString(&buf, cl.levelname)

	// send the movevars
	protocol.MSG_WriteFloat(&buf, movevars.gravity)
	protocol.MSG_WriteFloat(&buf, movevars.stopspeed)
	protocol.MSG_WriteFloat(&buf, cl.maxspeed)
	protocol.MSG_WriteFloat(&buf, movevars.spectatormaxspeed)
	protocol.MSG_WriteFloat(&buf, movevars.accelerate)
	protocol.MSG_WriteFloat(&buf, movevars.airaccelerate)
	protocol.MSG_WriteFloat(&buf, movevars.wateraccelerate)
	protocol.MSG_WriteFloat(&buf, movevars.friction)
	protocol.MSG_WriteFloat(&buf, movevars.waterfriction)
	protocol.MSG_WriteFloat(&buf, cl.entgravity)

	// send music
	protocol.MSG_WriteByte(&buf, protocol.Svc_cdtrack)
	protocol.MSG_WriteByte(&buf, 0) // none in demos

	// send server info string
	protocol.MSG_WriteByte(&buf, protocol.Svc_stufftext)
	protocol.MSG_WriteString(&buf, fmt.Sprintf("fullserverinfo \"%s\"\n", cl.serverinfo))

	// flush packet
	CL_WriteStartupDemoMessage(&buf, seq)
	seq++
	protocol.SZ_Clear(&buf)

	// soundlist
	protocol.MSG_WriteByte(&buf, protocol.Svc_soundlist)
	protocol.MSG_WriteByte(&buf, 0)

	n := 0
	for n+1 < protocol.MAX_SOUNDS && cl.sound_name[n+1] != "" {
		protocol.MSG_WriteString(&buf, cl.sound_name[n+1])
		if buf.Cursize > protocol.MAX_MSGLEN/2 {
			protocol.MSG_WriteByte(&buf, 0)
			protocol.MSG_WriteByte(&buf, n)
			CL_WriteStartupDemoMessage(&buf, seq)
			seq++
			protocol.SZ_Clear(&buf)
			protocol.MSG_WriteByte(&buf, protocol.Svc_soundlist)
			protocol.MSG_WriteByte(&buf, n+1)
		}
		n++
	}

	if buf.Cursize != 0 {
		protocol.MSG_WriteByte(&buf, 0)
		protocol.MSG_WriteByte(&buf, 0)
		CL_WriteStartupDemoMessage(&buf, seq)
		seq++
		protocol.SZ_Clear(&buf)
	}

	// modellist
	protocol.MSG_WriteByte(&buf, protocol.Svc_modellist)
	protocol.MSG_WriteByte(&buf, 0)

	n = 0
	for n+1 < protocol.MAX_MODELS && cl.model_name[n+1] != "" {
		s := cl.model_name[n+1]
		// To convert Fodquake's internal "foo.bsp*1" representation back into "*1"
		if s2 := strings.LastIndexByte(s, '*'); s2 >= 0 {
			s = s[s2:]
		}
		protocol.MSG_WriteString(&buf, s)
		if buf.Cursize > protocol.MAX_MSGLEN/2 {
			protocol.MSG_WriteByte(&buf, 0)
			protocol.MSG_WriteByte(&buf, n)
			CL_WriteStartupDemoMessage(&buf, seq)
			seq++
			protocol.SZ_Clear(&buf)
			protocol.MSG_WriteByte(&buf, protocol.Svc_modellist)
			protocol.MSG_WriteByte(&buf, n+1)
		}
		n++
	}

	if buf.Cursize != 0 {
		protocol.MSG_WriteByte(&buf, 0)
		protocol.MSG_WriteByte(&buf, 0)
		CL_WriteStartupDemoMessage(&buf, seq)
		seq++
		protocol.SZ_Clear(&buf)
	}

	// spawnstatic
	for sent := cl.first_static; sent != nil; sent = sent.next {
		ent := &sent.ent

		protocol.MSG_WriteByte(&buf, protocol.Svc_spawnstatic)

		j := 1
		for ; j < protocol.MAX_MODELS; j++ {
			if ent.model == cl.model_precache[j] {
				break
			}
		}
		if j == protocol.MAX_MODELS {
			protocol.MSG_WriteByte(&buf, 0)
		} else {
			protocol.MSG_WriteByte(&buf, j)
		}

		protocol.MSG_WriteByte(&buf, ent.frame)
		protocol.MSG_WriteByte(&buf, 0)
		protocol.MSG_WriteByte(&buf, ent.skinnum)
		for j := 0; j < 3; j++ {
			protocol.MSG_WriteCoord(&buf, ent.origin[j])
			protocol.MSG_WriteAngle(&buf, ent.angles[j])
		}

		if buf.Cursize > protocol.MAX_MSGLEN/2 {
			CL_WriteStartupDemoMessage(&buf, seq)
			seq++
			protocol.SZ_Clear(&buf)
		}
	}

	// static sounds are skipped in demos, life is hard

	// baselines
	var blankes protocol.Entity_state_t
	for i := 0; i < CL_MAX_EDICTS; i++ {
		es := &cl_entities[i].baseline

		if *es != blankes {
			protocol.MSG_WriteByte(&buf, protocol.Svc_spawnbaseline)
			protocol.MSG_WriteShort(&buf, i)

			protocol.MSG_WriteByte(&buf, es.Modelindex)
			protocol.MSG_WriteByte(&buf, es.Frame)
			protocol.MSG_WriteByte(&buf, es.Colormap)
			protocol.MSG_WriteByte(&buf, es.Skinnum)
			for j := 0; j < 3; j++ {
				protocol.MSG_WriteCoord(&buf, es.Origin[j])
				protocol.MSG_WriteAngle(&buf, es.Angles[j])
			}

			if buf.Cursize > protocol.MAX_MSGLEN/2 {
				CL_WriteStartupDemoMessage(&buf, seq)
				seq++
				protocol.SZ_Clear(&buf)
			}
		}
	}

	protocol.MSG_WriteByte(&buf, protocol.Svc_stufftext)
	protocol.MSG_WriteString(&buf, fmt.Sprintf("cmd spawn %d 0\n", cl.servercount))

	if buf.Cursize != 0 {
		CL_WriteStartupDemoMessage(&buf, seq)
		seq++
		protocol.SZ_Clear(&buf)
	}

	// send current status of all other players
	for i := 0; i < protocol.MAX_CLIENTS; i++ {
		player := &cl.players[i]

		protocol.MSG_WriteByte(&buf, protocol.Svc_updatefrags)
		protocol.MSG_WriteByte(&buf, i)
		protocol.MSG_WriteShort(&buf, player.frags)

		protocol.MSG_WriteByte(&buf, protocol.Svc_updateping)
		protocol.MSG_WriteByte(&buf, i)
		protocol.MSG_WriteShort(&buf, player.ping)

		protocol.MSG_WriteByte(&buf, protocol.Svc_updatepl)
		protocol.MSG_WriteByte(&buf, i)
		protocol.MSG_WriteByte(&buf, int(player.pl))

		protocol.MSG_WriteByte(&buf, protocol.Svc_updateentertime)
		protocol.MSG_WriteByte(&buf, i)
		protocol.MSG_WriteFloat(&buf, float32(cls.realtime-float64(player.entertime)))

		protocol.MSG_WriteByte(&buf, protocol.Svc_updateuserinfo)
		protocol.MSG_WriteByte(&buf, i)
		protocol.MSG_WriteLong(&buf, player.userid)
		protocol.MSG_WriteString(&buf, player.userinfo)

		if buf.Cursize > protocol.MAX_MSGLEN/2 {
			CL_WriteStartupDemoMessage(&buf, seq)
			seq++
			protocol.SZ_Clear(&buf)
		}
	}

	// send all current light styles
	for i := 0; i < protocol.MAX_LIGHTSTYLES; i++ {
		if cl_lightstyle[i].length == 0 {
			continue // don't send empty lightstyle strings
		}
		protocol.MSG_WriteByte(&buf, protocol.Svc_lightstyle)
		protocol.MSG_WriteByte(&buf, i)
		protocol.MSG_WriteString(&buf, cl_lightstyle[i].map_)
	}

	for i := 0; i < protocol.MAX_CL_STATS; i++ {
		if cl.stats[i] == 0 {
			continue // no need to send zero values
		}
		if cl.stats[i] >= 0 && cl.stats[i] <= 255 {
			protocol.MSG_WriteByte(&buf, protocol.Svc_updatestat)
			protocol.MSG_WriteByte(&buf, i)
			protocol.MSG_WriteByte(&buf, cl.stats[i])
		} else {
			protocol.MSG_WriteByte(&buf, protocol.Svc_updatestatlong)
			protocol.MSG_WriteByte(&buf, i)
			protocol.MSG_WriteLong(&buf, cl.stats[i])
		}
		if buf.Cursize > protocol.MAX_MSGLEN/2 {
			CL_WriteStartupDemoMessage(&buf, seq)
			seq++
			protocol.SZ_Clear(&buf)
		}
	}

	// get the client to check and download skins
	// when that is completed, a begin command will be issued
	protocol.MSG_WriteByte(&buf, protocol.Svc_stufftext)
	protocol.MSG_WriteString(&buf, "skins\n")

	CL_WriteStartupDemoMessage(&buf, seq)

	CL_WriteSetDemoMessage()
}

//=============================================================================
//								DEMO READING
//=============================================================================

var playbackfile *os.File

func CL_Demo_Read(buf []byte) {
	if _, err := io.ReadFull(playbackfile, buf); err != nil {
		Host_Error("Unexpected end of demo")
	}
}

var demo_prevtime float32

// When a demo is playing back, all NET_SendMessages are skipped, and
// NET_GetMessages are read from the demo file. Whenever cl.time gets past
// the last received message, another message is read from the demo file.
func CL_GetDemoMessage() bool {
	var demotime float32
	var b4 [4]byte
	var b1 [1]byte

	if qwz_unpacking {
		return false
	}

	if cl.paused&PAUSED_DEMO != 0 {
		return false
	}

	if cls.mvdplayback {
		if demo_prevtime < nextdemotime {
			demo_prevtime = nextdemotime
		}
		if cls.demotime+1.0 < float64(nextdemotime) {
			cls.demotime = float64(nextdemotime) - 1.0
		}
	}

	for {
		// read the time from the packet
		sizeofDemotime := int64(4)
		if cls.mvdplayback {
			sizeofDemotime = 1
			CL_Demo_Read(b1[:])
			newtime := b1[0]
			demotime = float32(float64(demo_prevtime) + float64(newtime)*0.001)
			if cls.demotime-float64(nextdemotime) > 0.0001 && nextdemotime != demotime {
				olddemotime = nextdemotime
				cls.netchan.incoming_sequence++
				cls.netchan.incoming_acknowledged++
				cls.netchan.frame_latency = 0
				cls.netchan.last_received = float32(cls.demotime) // just to happy timeout check
				nextdemotime = demotime
			}
		} else {
			CL_Demo_Read(b4[:])
			demotime = lef32(b4[:])
		}

		if cls.realactualfirstdemotimestamp == -1 {
			cls.realactualfirstdemotimestamp = float64(demotime)
		}

		cls.realactualdemotime = float64(demotime) - cls.realactualfirstdemotimestamp

		playback_recordtime = demotime

		// decide if it is time to grab the next message
		if cls.timedemo {
			if td_lastframe < 0 {
				td_lastframe = demotime
			} else if demotime > td_lastframe {
				td_lastframe = demotime
				playbackfile.Seek(-sizeofDemotime, io.SeekCurrent) // rewind back to time
				return false                                       // already read this frame's message
			}
			if td_starttime == 0 && cls.state == ca_active {
				td_starttime = float32(sys.Seconds())
				td_startframe = cls.framecount
			}
			cls.demotime = float64(demotime) // warp
		} else if cl.paused&PAUSED_SERVER == 0 && cls.state == ca_active { // always grab until fully connected
			if cls.mvdplayback {
				if nextdemotime < demotime {
					playbackfile.Seek(-sizeofDemotime, io.SeekCurrent) // rewind back to time
					return false                                       // don't need another message yet
				}
			} else {
				if cls.demotime < float64(demotime) {
					if cls.demotime+1.0 < float64(demotime) {
						cls.demotime = float64(demotime) - 1.0 // too far back
					}
					playbackfile.Seek(-sizeofDemotime, io.SeekCurrent) // rewind back to time
					return false                                       // don't need another message yet
				}
			}
		} else {
			cls.demotime = float64(demotime) // we're warping
		}

		if cls.mvdplayback {
			demo_prevtime = demotime
		}

		CL_Demo_Read(b1[:]) // get the msg type
		c := b1[0]

		readit := false
		switch c & 7 {
		case protocol.Dem_cmd:
			// user sent input
			i := cls.netchan.outgoing_sequence & protocol.UPDATE_MASK
			pcmd := &cl.frames[i].cmd
			var raw [sizeof_usercmd_t]byte
			CL_Demo_Read(raw[:])
			usercmdFromBytes(raw[:], pcmd)
			cl.frames[i].senttime = cls.realtime
			cl.frames[i].receivedtime = -1 // we haven't gotten a reply yet
			cls.netchan.outgoing_sequence++
			var angles [12]byte
			CL_Demo_Read(angles[:])
			for j := 0; j < 3; j++ {
				cl.viewangles[j] = lef32(angles[4*j:])
			}
			if cl.spectator != 0 {
				Cam_TryLock()
			}
			if cls.demorecording {
				CL_WriteDemoCmd(pcmd)
			}
			continue

		case protocol.Dem_read:
			readit = true

		case protocol.Dem_set:
			CL_Demo_Read(b4[:])
			cls.netchan.outgoing_sequence = int(lei32(b4[:]))
			CL_Demo_Read(b4[:])
			cls.netchan.incoming_sequence = int(lei32(b4[:]))
			if cls.mvdplayback {
				cls.netchan.incoming_acknowledged = cls.netchan.incoming_sequence
			}
			continue

		case protocol.Dem_multiple:
			CL_Demo_Read(b4[:])
			cls.lastto = int(lei32(b4[:]))
			cls.lasttype = protocol.Dem_multiple
			readit = true

		case protocol.Dem_single:
			cls.lastto = int(c >> 3)
			cls.lasttype = protocol.Dem_single
			readit = true

		case protocol.Dem_stats:
			cls.lastto = int(c >> 3)
			cls.lasttype = protocol.Dem_stats
			readit = true

		case protocol.Dem_all:
			cls.lastto = 0
			cls.lasttype = protocol.Dem_all
			readit = true

		default:
			Host_Error("Corrupted demo")
			return false
		}

		if readit {
			// get the next message
			CL_Demo_Read(b4[:])
			cl_net_message.Cursize = int(lei32(b4[:]))
			if cl_net_message.Cursize > cl_net_message.Maxsize {
				Com_DPrintf("CL_GetDemoMessage: cl_net_message.cursize > cl_net_message.maxsize")
				Host_EndGame()
				Host_Abort()
			}
			if cl_net_message.Cursize < 0 {
				Host_Error("Unexpected end of demo")
			}
			if cl_net_message.Cursize == 0 {
				continue
			}
			CL_Demo_Read(cl_net_message.Data[:cl_net_message.Cursize])

			if cls.mvdplayback {
				switch cls.lasttype {
				case protocol.Dem_multiple:
					tracknum := Cam_TrackNum()
					if tracknum == -1 || cls.lastto&(1<<uint(tracknum)) == 0 {
						continue
					}
				case protocol.Dem_single:
					tracknum := Cam_TrackNum()
					if tracknum == -1 || cls.lastto != spec_track {
						continue
					}
				}
			}
			return true
		}
	}
}

//=============================================================================
//								DEMO RECORDING
//=============================================================================

var demoname string
var autorecording = false

func OnChange_demo_dir(v *cvar.Var, str string) bool {
	if str == "" {
		return false
	}

	// C cleans the incoming string in place; here the cleaned value goes
	// in through a nested Cvar_Set, which skips OnChange, and the original
	// is vetoed.
	processed := qtext.CleanFileName(str)

	if !qtext.ValidFileName(processed) {
		console.Printf("%s", qtext.InvalidFileNameMsg(v.Name))
		return true
	}

	if processed != str {
		v.Set(processed)
		return true
	}

	return false
}

// stop recording a demo
func CL_StopRecording() {
	if !cls.demorecording {
		return
	}

	// write a disconnect message to the demo file
	protocol.SZ_Clear(&cl_net_message)
	protocol.MSG_WriteLong(&cl_net_message, -1) // -1 sequence means out of band
	protocol.MSG_WriteByte(&cl_net_message, protocol.Svc_disconnect)
	protocol.MSG_WriteString(&cl_net_message, "EndOfDemo")
	CL_WriteDemoMessage(&cl_net_message)

	// finish up
	CL_Demo_Close()
	cls.demorecording = false
}

func CL_Stop_f() {
	if !cls.demorecording {
		console.Printf("Not recording a demo\n")
		return
	}
	if autorecording {
		CL_AutoRecord_StopMatch()
	} else {
		CL_StopRecording()
		console.Printf("Completed demo\n")
	}
}

func CL_DemoDirectory() string {
	if demo_dir.String() != "" {
		return qtext.Truncate(fmt.Sprintf("%s/%s", fs.BaseDir, demo_dir.String()), qtext.MaxOSPath*2)
	}
	return qtext.Truncate(cls.gamedir, qtext.MaxOSPath*2)
}

func CL_Record_f() {
	switch qtext.Argc() {
	case 1:
		if autorecording {
			console.Printf("Auto demo recording is in progress\n")
		} else if cls.demorecording {
			console.Printf("Recording to %s\n", demoname)
		} else {
			console.Printf("Not recording\n")
		}
	case 2:
		if cls.mvdplayback {
			console.Printf("Cannot record during mvd playback\n")
			return
		}
		if cls.state != ca_active && cls.state != ca_disconnected {
			console.Printf("Cannot record whilst connecting\n")
			return
		}
		if autorecording {
			console.Printf("Auto demo recording must be stopped first!\n")
			return
		}
		if cls.demorecording {
			CL_Stop_f()
		}
		if !qtext.ValidFileName(qtext.Argv(1)) {
			console.Printf("%s", qtext.InvalidFileNameMsg(qtext.Argv(1)))
			return
		}

		// open the demo file
		nameext := qtext.Truncate(qtext.Argv(1), qtext.MaxOSPath*2)
		nameext = qtext.ForceExt(nameext, ".qwd")
		name := qtext.Truncate(cls.gamedir+"/"+nameext, qtext.MaxOSPath*2)
		if !CL_Demo_Open(name) {
			console.Printf("Error: Couldn't record to %s. Make sure path exists.\n", name)
			return
		}
		cls.demorecording = true
		if cls.state == ca_active {
			CL_WriteStartupData()
		}
		demoname = qtext.Truncate(nameext, 2*qtext.MaxOSPath)
		console.Printf("Recording to %s\n", nameext)
	default:
		console.Printf("Usage: %s [demoname]\n", qtext.Argv(0))
	}
}

func CL_RecordDemo(dir, name string, autorecord bool) bool {
	exts := []string{"qwd", "qwz"}

	if cls.state != ca_active {
		console.Printf("You must be connected before using easyrecord\n")
		return false
	}
	if cls.mvdplayback {
		console.Printf("Cannot record during mvd playback\n")
		return false
	}
	if autorecording {
		console.Printf("Auto demo recording must be stopped first!\n")
		return false
	}
	if cls.demorecording {
		CL_Stop_f()
	}
	if !qtext.ValidFileName(name) {
		console.Printf("%s", qtext.InvalidFileNameMsg(name))
		return false
	}

	name = qtext.ForceExt(name, ".qwd")

	var extendedname string
	if autorecord {
		extendedname = qtext.Truncate(name, qtext.MaxOSPath*2)
	} else {
		strippedname := qtext.TruncateStripExt(name, qtext.MaxOSPath*2)
		fullname := fmt.Sprintf("%s/%s", dir, strippedname)
		num := fs.NextFreeSuffix(fullname, exts)
		if num == -1 {
			console.Printf("Error: no available filenames\n")
			return false
		}
		extendedname = qtext.Truncate(fmt.Sprintf("%s_%03d.qwd", strippedname, num), qtext.MaxOSPath*2)
	}

	fullname := fmt.Sprintf("%s/%s", dir, extendedname)

	// open the demo file
	if !CL_Demo_Open(fullname) {
		fs.CreatePath(fullname)
		if !CL_Demo_Open(fullname) {
			console.Printf("Error: Couldn't open %s\n", fullname)
			return false
		}
	}

	cls.demorecording = true
	CL_WriteStartupData()

	if !autorecord {
		console.Printf("Recording to %s\n", extendedname)
		demoname = qtext.Truncate(extendedname, 2*qtext.MaxOSPath)
	}

	return true
}

func CL_EasyRecord_f() {
	var name string

	switch qtext.Argc() {
	case 1:
		name = MT_MatchName()
	case 2:
		name = qtext.Argv(1)
	default:
		console.Printf("Usage: %s [demoname]\n", qtext.Argv(0))
		return
	}

	CL_RecordDemo(CL_DemoDirectory(), name, false)
}

//=============================================================================
//							DEMO AUTO RECORDING
//=============================================================================

var temp_demo_ready = false
var demo_auto_matchname string // cl_screen.c has its own auto_matchname
var auto_starttime float32

const TEMP_DEMO_NAME = "_!_temp_!_.qwd"

func CL_AutoRecord_StopMatch() {
	if !autorecording {
		return
	}

	autorecording = false
	CL_StopRecording()
	temp_demo_ready = true

	if match_auto_record.Float() == 2 {
		CL_AutoRecord_SaveMatch()
	} else {
		console.Printf("Auto demo recording completed\n")
	}
}

func CL_AutoRecord_CancelMatch() {
	if !autorecording {
		return
	}

	autorecording = false
	CL_StopRecording()
	temp_demo_ready = true

	if match_auto_record.Float() == 2 {
		if float32(cls.realtime)-auto_starttime > match_auto_minlength.Float() {
			CL_AutoRecord_SaveMatch()
		} else {
			console.Printf("Auto demo recording cancelled\n")
		}
	} else {
		console.Printf("Auto demo recording completed\n")
	}
}

func CL_AutoRecord_StartMatch(demoname string) {
	temp_demo_ready = false

	if match_auto_record.Float() == 0 {
		return
	}

	if cls.demorecording {
		if autorecording {
			autorecording = false
			CL_StopRecording()
		} else {
			console.Printf("Auto demo recording skipped (already recording)\n")
			return
		}
	}

	demo_auto_matchname = qtext.Truncate(demoname, 2*qtext.MaxOSPath)

	if !CL_RecordDemo(MT_TempDirectory(), TEMP_DEMO_NAME, true) {
		console.Printf("Auto demo recording failed to start!\n")
		return
	}

	autorecording = true
	auto_starttime = float32(cls.realtime)
	console.Printf("Auto demo recording commenced\n")
}

func CL_AutoRecord_Status() int {
	if temp_demo_ready {
		return 2
	}
	if autorecording {
		return 1
	}
	return 0
}

func CL_AutoRecord_SaveMatch() {
	exts := []string{"qwd", "qwz"}

	if !temp_demo_ready {
		return
	}

	temp_demo_ready = false

	dir := CL_DemoDirectory()
	tempname := fmt.Sprintf("%s/%s", MT_TempDirectory(), TEMP_DEMO_NAME)
	fullsavedname := fmt.Sprintf("%s/%s", dir, demo_auto_matchname)
	num := fs.NextFreeSuffix(fullsavedname, exts)
	if num == -1 {
		console.Printf("Error: no available filenames\n")
		return
	}
	savedname := qtext.Truncate(fmt.Sprintf("%s_%03d.qwd", demo_auto_matchname, num), 2*qtext.MaxOSPath)
	fullsavedname = fmt.Sprintf("%s/%s", dir, savedname)

	f, err := os.Open(tempname)
	if err != nil {
		return
	}
	f.Close()

	if err = sys.Rename(tempname, fullsavedname); err != nil {
		fs.CreatePath(fullsavedname)
		err = sys.Rename(tempname, fullsavedname)
	}

	if err == nil {
		console.Printf("Match demo saved to %s\n", savedname)
	}
}

//=============================================================================
//							QIZMO COMPRESSION
//=============================================================================

func CL_CheckQizmoCompletion() {
}

func PlayQWZDemo() {
	console.Printf("Error: .qwz playback through qizmo.exe is not available yet\n")
}

//=============================================================================
//							DEMO PLAYBACK
//=============================================================================

var demostarttime float64

func CL_StopPlayback() {
	if !cls.demoplayback {
		return
	}

	if Movie_IsCapturing() {
		Movie_Stop()
	}

	if playbackfile != nil {
		playbackfile.Close()
	}
	playbackfile = nil
	cls.mvdplayback = false
	cls.demoplayback = false
	cl.paused &^= PAUSED_DEMO

	dump.Close()

	if cls.timedemo {
		cls.timedemo = false

		frames := cls.framecount - td_startframe - 1
		time := float32(sys.Seconds()) - td_starttime
		if time <= 0 {
			time = 1
		}
		console.Printf("%d frames %5.1f seconds %5.1f fps\n", frames, time, float32(frames)/time)
	}
}

func CL_Play_f() {
	ext := []string{".qwd", ".mvd"}

	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <demoname>\n", qtext.Argv(0))
		return
	}

	Host_EndGame()

	name := qtext.Truncate(qtext.Argv(1), 2*qtext.MaxOSPath-4)
	if runtime.GOOS == "windows" && len(name) > 4 && qtext.CompareFold(name[len(name)-4:], ".qwz") == 0 {
		PlayQWZDemo()
		if playbackfile == nil && !qwz_playback {
			return
		}
	} else {
		for _, e := range ext {
			if playbackfile != nil {
				break
			}
			name = qtext.Truncate(qtext.Argv(1), 2*qtext.MaxOSPath-4)
			name = qtext.DefaultExt(name, e, 2*qtext.MaxOSPath)
			if strings.HasPrefix(name, "../") || strings.HasPrefix(name, "..\\") {
				playbackfile, _ = os.Open(fmt.Sprintf("%s/%s", fs.BaseDir, name[3:]))
				if playbackfile == nil && fs.ReadOnlyDir != "" && fs.ReadOnlyDir != fs.BaseDir {
					playbackfile, _ = os.Open(fmt.Sprintf("%s/%s", fs.ReadOnlyDir, name[3:]))
				}
			} else {
				playbackfile, _ = fs.Open(name)
			}
		}

		if playbackfile == nil {
			console.Printf("Error: Couldn't open %s\n", qtext.Argv(1))
			return
		}

		console.Printf("Playing demo from %s\n", qtext.FileName(name))
	}

	dump.Header(qtext.FileName(name))

	cls.demoplayback = true
	cls.mvdplayback = qtext.CompareFold(name[len(name)-3:], "mvd") == 0
	cls.state = ca_demostart
	Netchan_Setup(NS_CLIENT, &cls.netchan, cl_net_from, 0)
	cls.demotime = 0
	demostarttime = -1.0
	cls.realactualfirstdemotimestamp = -1
	cls.realactualdemotime = 0
	olddemotime = 0
	nextdemotime = 0
	cls.findtrack = true
	cls.lastto = 0
	cls.lasttype = 0
	CL_ClearPredict()

	if cls.mvdplayback && cls.demorecording {
		CL_Stop_f()
	}
}

func CL_TimeDemo_f() {
	if qtext.Argc() != 2 {
		console.Printf("timedemo <demoname> : gets demo speeds\n")
		return
	}

	CL_Play_f()

	if cls.state != ca_demostart {
		return
	}

	// td_starttime will be grabbed at the second frame of the demo, so all
	// the loading time doesn't get counted
	cls.timedemo = true
	td_starttime = 0
	td_startframe = cls.framecount
	td_lastframe = -1 // get a new message this frame
	cls.realactualfirstdemotimestamp = -1
	cls.realactualdemotime = 0
}

//=============================================================================
//								DEMO TOOLS
//=============================================================================

func CL_Demo_SetSpeed_f() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s [speed %%]\n", qtext.Argv(0))
		return
	}
	cl_demospeed.SetFloat(float32(qtext.Atof(qtext.Argv(1)) / 100.0))
}

func CL_Demo_Jump_f() {
	const usage_message = "Usage: %s [+|-][m:]<s> (seconds)\n"
	seconds := 0
	relative := 0

	if !cls.demoplayback {
		console.Printf("Error: not playing a demo\n")
		return
	}

	if cls.state < ca_active {
		console.Printf("Error: demo must be active first\n")
		return
	}

	if qtext.Argc() != 2 {
		console.Printf(usage_message, qtext.Argv(0))
		return
	}

	text := qtext.Argv(1)
	if qtext.At(text, 0) == '-' {
		text = text[1:]
		relative = -1
	} else if qtext.At(text, 0) == '+' {
		text = text[1:]
		relative = 1
	} else if !qtext.IsDigit(qtext.At(text, 0)) {
		console.Printf(usage_message, qtext.Argv(0))
		return
	}

	seen_col := 0
	for i := 0; i < len(text); i++ {
		if text[i] == ':' {
			seen_col++
		} else if !qtext.IsDigit(text[i]) {
			console.Printf(usage_message, qtext.Argv(0))
			return
		}
		if seen_col >= 2 {
			console.Printf(usage_message, qtext.Argv(0))
			return
		}
	}

	if col := strings.IndexByte(text, ':'); col >= 0 {
		seconds += 60 * qtext.Atoi(text)
		text = text[col+1:]
	}
	seconds += qtext.Atoi(text)

	var newdemotime float64
	if relative != 0 {
		newdemotime = cls.demotime + float64(relative*seconds)
	} else {
		newdemotime = demostarttime + float64(seconds)
	}

	if newdemotime < cls.demotime {
		console.Printf("Error: cannot demo_jump backwards\n")
		return
	}

	cls.demotime = newdemotime
}

func CL_CvarDemoInit() {
	cmd.AddCommand("record", CL_Record_f)
	cmd.AddCommand("stop", CL_Stop_f)
	cmd.AddCommand("playdemo", CL_Play_f)
	cmd.AddCommand("timedemo", CL_TimeDemo_f)
	cmd.AddCommand("easyrecord", CL_EasyRecord_f)
	cmd.AddCommand("demo_setspeed", CL_Demo_SetSpeed_f)
	cmd.AddCommand("demo_jump", CL_Demo_Jump_f)

	cvar.SetGroup(cvar.GroupDemo)
	cvar.Register(&demo_dir)
	cvar.ResetGroup()
}

func CL_Demo_Init() {
	democache_available = false
	if parm := sys.Param("-democache"); parm != 0 && parm+1 < len(sys.Args()) {
		democache_size := qtext.ParseInt(sys.Args()[parm+1]) * 1024
		democache_size = max(democache_size, DEMOCACHE_MINSIZE)
		console.Printf("Democache initialized (%.1fMB)\n", float32(democache_size)/(1024*1024))
		protocol.SZ_Init(&democache, make([]byte, democache_size), democache_size)
		democache_available = true
	}
}
