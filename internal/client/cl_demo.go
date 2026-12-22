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

package client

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
	"github.com/classicq/classicq/internal/netchan"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// .qwz playback through qizmo.exe is not supported; the flags keep the
// control flow.
var qwz_unpacking = false
var qwz_playback = false

var Demo_dir = cvar.Var{Name: "demo_dir", Default: "qw/demos", OnChange: OnChange_demo_dir}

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

func usercmdBytes(cmd *protocol.UserCmd) []byte {
	b := make([]byte, sizeof_usercmd_t)
	b[0] = cmd.Msec
	for i := 0; i < 3; i++ {
		binary.LittleEndian.PutUint32(b[4+4*i:], math.Float32bits(cmd.Angles[i]))
	}
	binary.LittleEndian.PutUint16(b[16:], uint16(cmd.ForwardMove))
	binary.LittleEndian.PutUint16(b[18:], uint16(cmd.SideMove))
	binary.LittleEndian.PutUint16(b[20:], uint16(cmd.UpMove))
	b[22] = cmd.Buttons
	b[23] = cmd.Impulse
	return b
}

func usercmdFromBytes(b []byte, cmd *protocol.UserCmd) {
	cmd.Msec = b[0]
	for i := 0; i < 3; i++ {
		cmd.Angles[i] = lef32(b[4+4*i:])
	}
	cmd.ForwardMove = int16(binary.LittleEndian.Uint16(b[16:]))
	cmd.SideMove = int16(binary.LittleEndian.Uint16(b[18:]))
	cmd.UpMove = int16(binary.LittleEndian.Uint16(b[20:]))
	cmd.Buttons = b[22]
	cmd.Impulse = b[23]
}

//=============================================================================
//								DEMO WRITING
//=============================================================================

func (c *Client) DEMORECORDTIME() float32 {
	if c.Cls.Demoplayback {
		return c.playback_recordtime
	}
	return float32(c.Cls.Realtime)
}

const (
	DEMOCACHE_MINSIZE   = 2 * 1024 * 1024
	DEMOCACHE_FLUSHSIZE = 1024 * 1024
)

func (c *Client) CL_Demo_Open(name string) bool {
	if c.democache_available {
		c.democache.Clear()
	}
	f, err := os.Create(name)
	if err != nil {
		return false
	}
	c.recordfile = f
	return true
}

func (c *Client) CL_Demo_Close() {
	if c.democache_available {
		c.recordfile.Write(c.democache.Data[:c.democache.Size])
	}
	c.recordfile.Close()
	c.recordfile = nil
}

func (c *Client) CL_Demo_Write(data []byte) {
	size := len(data)
	if c.democache_available {
		if size > c.democache.MaxSize {
			sys.Fatalf("CL_Demo_Write: size > democache.maxsize")
		} else if size > c.democache.MaxSize-c.democache.Size {
			console.Printf("Warning: democache overflow...flushing\n")
			overflow := size - (c.democache.MaxSize - c.democache.Size)
			if overflow <= DEMOCACHE_FLUSHSIZE {
				overflow = min(DEMOCACHE_FLUSHSIZE, c.democache.Size)
			}
			c.recordfile.Write(c.democache.Data[:overflow])
			copy(c.democache.Data, c.democache.Data[overflow:c.democache.Size])
			c.democache.Size -= overflow
			c.democache.Write(data)
		} else {
			c.democache.Write(data)
		}
	} else {
		c.recordfile.Write(data)
	}
}

// os.File is unbuffered, so fflush has nothing to do here.
func CL_Demo_Flush() {
}

// Writes the current user cmd
func (c *Client) CL_WriteDemoCmd(pcmd *protocol.UserCmd) {
	c.CL_Demo_Write(f32le(c.DEMORECORDTIME()))
	c.CL_Demo_Write([]byte{protocol.DemCmd})

	c.CL_Demo_Write(usercmdBytes(pcmd))

	var t [12]byte
	for i := 0; i < 3; i++ {
		binary.LittleEndian.PutUint32(t[4*i:], math.Float32bits(c.Cl.viewangles[i]))
	}
	c.CL_Demo_Write(t[:])
	CL_Demo_Flush()
}

// Dumps the current net message, prefixed by the length and view angles
func (c *Client) CL_WriteDemoMessage(msg *protocol.Buffer) {
	c.CL_Demo_Write(f32le(c.DEMORECORDTIME()))
	c.CL_Demo_Write([]byte{protocol.DemRead})
	c.CL_Demo_Write(i32le(int32(msg.Size)))
	c.CL_Demo_Write(msg.Data[:msg.Size])
	CL_Demo_Flush()
}

func (c *Client) CL_WriteDemoEntities() {
	c.Cls.demomessage.WriteUint8(protocol.SvcPacketEntities)

	pe := &c.Cl.Frames[c.Cls.Netchan.IncomingSequence&protocol.UpdateMask].packet_entities
	for ent_index := 0; ent_index < pe.Count; ent_index++ {
		ent := &pe.Entities[ent_index]
		// the reader finds the baseline by the low bits of the number
		c.Cls.demomessage.WriteDeltaEntity(&c.cl_entities[ent.Number&511].baseline, ent, true, c.Cls.Ftexsupported)
	}

	c.Cls.demomessage.WriteInt16(0) // end of packetentities
}

func (c *Client) CL_WriteStartupDemoMessage(msg *protocol.Buffer, seq int) {
	if !c.Cls.demorecording {
		return
	}

	c.CL_Demo_Write(f32le(c.DEMORECORDTIME()))
	c.CL_Demo_Write([]byte{protocol.DemRead})
	c.CL_Demo_Write(i32le(int32(msg.Size + 8)))
	c.CL_Demo_Write(i32le(int32(seq)))
	c.CL_Demo_Write(i32le(int32(seq)))
	c.CL_Demo_Write(msg.Data[:msg.Size])
	CL_Demo_Flush()
}

func (c *Client) CL_WriteSetDemoMessage() {
	if !c.Cls.demorecording {
		return
	}

	c.CL_Demo_Write(f32le(c.DEMORECORDTIME()))
	c.CL_Demo_Write([]byte{protocol.DemSet})
	c.CL_Demo_Write(i32le(int32(c.Cls.Netchan.OutgoingSequence)))
	c.CL_Demo_Write(i32le(int32(c.Cls.Netchan.IncomingSequence)))
	CL_Demo_Flush()
}

// write startup data to demo (called when demo started and cls.state == ca_active)
func (c *Client) CL_WriteStartupData() {
	var buf protocol.Buffer
	var buf_data [protocol.MaxMsgLen * 2]byte
	seq := 1

	// send the serverdata
	buf.Init(buf_data[:])

	buf.WriteUint8(protocol.SvcServerData)
	// Unlike C, keep the negotiated extensions: without them playback reads
	// playerinfo and coords in the vanilla layout and the demo is illegible.
	if c.Cls.Ftexsupported != 0 {
		buf.WriteInt32(protocol.ExtFTEX)
		buf.WriteInt32(int(c.Cls.Ftexsupported))
	}
	if c.Cls.fte2supported != 0 {
		buf.WriteInt32(protocol.ExtFTE2)
		buf.WriteInt32(int(c.Cls.fte2supported))
	}
	if c.Cls.mvdprotocolextensions1 != 0 {
		buf.WriteInt32(protocol.ExtMVD1)
		buf.WriteInt32(int(c.Cls.mvdprotocolextensions1))
	}
	buf.WriteInt32(protocol.Version)
	buf.WriteInt32(c.Cl.servercount)
	buf.WriteString(c.Cls.Gamedirfile)

	if c.Cl.Spectator != 0 {
		buf.WriteUint8(c.Cl.Playernum | 128)
	} else {
		buf.WriteUint8(c.Cl.Playernum)
	}

	// send full levelname
	buf.WriteString(c.Cl.Levelname)

	// send the movevars
	buf.WriteFloat32(c.cl_pmove.Vars.Gravity)
	buf.WriteFloat32(c.cl_pmove.Vars.StopSpeed)
	buf.WriteFloat32(c.Cl.maxspeed)
	buf.WriteFloat32(c.cl_pmove.Vars.SpectatorMaxSpeed)
	buf.WriteFloat32(c.cl_pmove.Vars.Accelerate)
	buf.WriteFloat32(c.cl_pmove.Vars.AirAccelerate)
	buf.WriteFloat32(c.cl_pmove.Vars.WaterAccelerate)
	buf.WriteFloat32(c.cl_pmove.Vars.Friction)
	buf.WriteFloat32(c.cl_pmove.Vars.WaterFriction)
	buf.WriteFloat32(c.Cl.entgravity)

	// send music
	buf.WriteUint8(protocol.SvcCDTrack)
	buf.WriteUint8(0) // none in demos

	// send server info string
	buf.WriteUint8(protocol.SvcStuffText)
	buf.WriteString(fmt.Sprintf("fullserverinfo \"%s\"\n", c.Cl.Serverinfo))

	// flush packet
	c.CL_WriteStartupDemoMessage(&buf, seq)
	seq++
	buf.Clear()

	// soundlist
	buf.WriteUint8(protocol.SvcSoundList)
	buf.WriteUint8(0)

	n := 0
	for n+1 < protocol.MaxSounds && c.Cl.sound_name[n+1] != "" {
		buf.WriteString(c.Cl.sound_name[n+1])
		if buf.Size > protocol.MaxMsgLen/2 {
			buf.WriteUint8(0)
			buf.WriteUint8(n)
			c.CL_WriteStartupDemoMessage(&buf, seq)
			seq++
			buf.Clear()
			buf.WriteUint8(protocol.SvcSoundList)
			buf.WriteUint8(n + 1)
		}
		n++
	}

	if buf.Size != 0 {
		buf.WriteUint8(0)
		buf.WriteUint8(0)
		c.CL_WriteStartupDemoMessage(&buf, seq)
		seq++
		buf.Clear()
	}

	// modellist
	buf.WriteUint8(protocol.SvcModelList)
	buf.WriteUint8(0)

	n = 0
	for n+1 < protocol.MaxModels && c.Cl.Model_name[n+1] != "" {
		s := c.Cl.Model_name[n+1]
		// To convert Fodquake's internal "foo.bsp*1" representation back into "*1"
		if s2 := strings.LastIndexByte(s, '*'); s2 >= 0 {
			s = s[s2:]
		}
		buf.WriteString(s)
		if buf.Size > protocol.MaxMsgLen/2 {
			// anything but 0 says that the list goes on
			next := n & 255
			if next == 0 {
				next = 1
			}
			buf.WriteUint8(0)
			buf.WriteUint8(next)
			c.CL_WriteStartupDemoMessage(&buf, seq)
			seq++
			buf.Clear()
			if n+1 > 255 {
				buf.WriteUint8(protocol.SvcFTEModelListShort)
				buf.WriteInt16(n + 1)
			} else {
				buf.WriteUint8(protocol.SvcModelList)
				buf.WriteUint8(n + 1)
			}
		}
		n++
	}

	if buf.Size != 0 {
		buf.WriteUint8(0)
		buf.WriteUint8(0)
		c.CL_WriteStartupDemoMessage(&buf, seq)
		seq++
		buf.Clear()
	}

	// spawnstatic
	for sent := c.Cl.first_static; sent != nil; sent = sent.next {
		ent := &sent.ent

		j := 1
		for ; j < protocol.MaxModels; j++ {
			if ent.Model == c.Cl.Model_precache[j] {
				break
			}
		}
		if j == protocol.MaxModels {
			j = 0
		}

		if j > 255 && c.Cls.Ftexsupported&protocol.FTEXSpawnBaseline2 != 0 {
			// the stock message has a byte for the model
			es := protocol.EntityState{ModelIndex: j, Frame: ent.Frame, SkinNum: ent.SkinNum, Origin: ent.Origin, Angles: ent.Angles}
			buf.WriteUint8(protocol.SvcFTESpawnStatic2)
			buf.WriteDeltaEntity(&nullentitystate, &es, true, c.Cls.Ftexsupported)
		} else {
			buf.WriteUint8(protocol.SvcSpawnStatic)
			buf.WriteUint8(j)
			buf.WriteUint8(ent.Frame)
			buf.WriteUint8(0)
			buf.WriteUint8(ent.SkinNum)
			for k := 0; k < 3; k++ {
				c.MSG_WriteCoord(&buf, ent.Origin[k])
				c.MSG_WriteAngle(&buf, ent.Angles[k])
			}
		}

		if buf.Size > protocol.MaxMsgLen/2 {
			c.CL_WriteStartupDemoMessage(&buf, seq)
			seq++
			buf.Clear()
		}
	}

	// static sounds are skipped in demos, life is hard

	// baselines
	var blankes protocol.EntityState
	for i := 0; i < CL_MAX_EDICTS; i++ {
		es := &c.cl_entities[i].baseline

		if *es != blankes {
			if es.ModelIndex > 255 && i < 512 && c.Cls.Ftexsupported&protocol.FTEXSpawnBaseline2 != 0 {
				e := *es
				e.Number = i
				buf.WriteUint8(protocol.SvcFTESpawnBaseline2)
				buf.WriteDeltaEntity(&nullentitystate, &e, true, c.Cls.Ftexsupported)
			} else {
				buf.WriteUint8(protocol.SvcSpawnBaseline)
				buf.WriteInt16(i)

				buf.WriteUint8(es.ModelIndex)
				buf.WriteUint8(es.Frame)
				buf.WriteUint8(es.Colormap)
				buf.WriteUint8(es.SkinNum)
				for j := 0; j < 3; j++ {
					c.MSG_WriteCoord(&buf, es.Origin[j])
					c.MSG_WriteAngle(&buf, es.Angles[j])
				}
			}

			if buf.Size > protocol.MaxMsgLen/2 {
				c.CL_WriteStartupDemoMessage(&buf, seq)
				seq++
				buf.Clear()
			}
		}
	}

	buf.WriteUint8(protocol.SvcStuffText)
	buf.WriteString(fmt.Sprintf("cmd spawn %d 0\n", c.Cl.servercount))

	if buf.Size != 0 {
		c.CL_WriteStartupDemoMessage(&buf, seq)
		seq++
		buf.Clear()
	}

	// send current status of all other players
	for i := 0; i < protocol.MaxClients; i++ {
		player := &c.Cl.Players[i]

		buf.WriteUint8(protocol.SvcUpdateFrags)
		buf.WriteUint8(i)
		buf.WriteInt16(player.Frags)

		buf.WriteUint8(protocol.SvcUpdatePing)
		buf.WriteUint8(i)
		buf.WriteInt16(player.Ping)

		buf.WriteUint8(protocol.SvcUpdatePL)
		buf.WriteUint8(i)
		buf.WriteUint8(int(player.Pl))

		buf.WriteUint8(protocol.SvcUpdateEnterTime)
		buf.WriteUint8(i)
		buf.WriteFloat32(float32(c.Cls.Realtime - float64(player.Entertime)))

		buf.WriteUint8(protocol.SvcUpdateUserInfo)
		buf.WriteUint8(i)
		buf.WriteInt32(player.userid)
		buf.WriteString(player.userinfo)

		if buf.Size > protocol.MaxMsgLen/2 {
			c.CL_WriteStartupDemoMessage(&buf, seq)
			seq++
			buf.Clear()
		}
	}

	// send all current light styles
	for i := 0; i < protocol.MaxLightStyles; i++ {
		if c.Cl_scene.LightStyles[i].Length == 0 {
			continue // don't send empty lightstyle strings
		}
		buf.WriteUint8(protocol.SvcLightStyle)
		buf.WriteUint8(i)
		buf.WriteString(c.Cl_scene.LightStyles[i].Map)
	}

	for i := 0; i < protocol.MaxStats; i++ {
		if c.Cl.Stats[i] == 0 {
			continue // no need to send zero values
		}
		if c.Cl.Stats[i] >= 0 && c.Cl.Stats[i] <= 255 {
			buf.WriteUint8(protocol.SvcUpdateStat)
			buf.WriteUint8(i)
			buf.WriteUint8(c.Cl.Stats[i])
		} else {
			buf.WriteUint8(protocol.SvcUpdateStatLong)
			buf.WriteUint8(i)
			buf.WriteInt32(c.Cl.Stats[i])
		}
		if buf.Size > protocol.MaxMsgLen/2 {
			c.CL_WriteStartupDemoMessage(&buf, seq)
			seq++
			buf.Clear()
		}
	}

	// get the client to check and download skins
	// when that is completed, a begin command will be issued
	buf.WriteUint8(protocol.SvcStuffText)
	buf.WriteString("skins\n")

	c.CL_WriteStartupDemoMessage(&buf, seq)

	c.CL_WriteSetDemoMessage()
}

//=============================================================================
//								DEMO READING
//=============================================================================

func (c *Client) CL_Demo_Read(buf []byte) {
	if _, err := io.ReadFull(c.playbackfile, buf); err != nil {
		qerr.Errorf("Unexpected end of demo")
	}
}

// When a demo is playing back, all NET_SendMessages are skipped, and
// NET_GetMessages are read from the demo file. Whenever cl.time gets past
// the last received message, another message is read from the demo file.
func (c *Client) CL_GetDemoMessage() bool {
	var demotime float32
	var b4 [4]byte
	var b1 [1]byte

	if qwz_unpacking {
		return false
	}

	if c.Cl.Paused&PAUSED_DEMO != 0 {
		return false
	}

	if c.Cls.mvdplayback {
		if c.demo_prevtime < c.nextdemotime {
			c.demo_prevtime = c.nextdemotime
		}
		if c.Cls.Demotime+1.0 < float64(c.nextdemotime) {
			c.Cls.Demotime = float64(c.nextdemotime) - 1.0
		}
	}

	for {
		// read the time from the packet
		sizeofDemotime := int64(4)
		if c.Cls.mvdplayback {
			sizeofDemotime = 1
			c.CL_Demo_Read(b1[:])
			newtime := b1[0]
			demotime = float32(float64(c.demo_prevtime) + float64(newtime)*0.001)
			if c.Cls.Demotime-float64(c.nextdemotime) > 0.0001 && c.nextdemotime != demotime {
				c.olddemotime = c.nextdemotime
				c.Cls.Netchan.IncomingSequence++
				c.Cls.Netchan.IncomingAcknowledged++
				c.Cls.Netchan.FrameLatency = 0
				c.Cls.Netchan.LastReceived = float32(c.Cls.Demotime) // just to happy timeout check
				c.nextdemotime = demotime
			}
		} else {
			c.CL_Demo_Read(b4[:])
			demotime = lef32(b4[:])
		}

		if c.Cls.realactualfirstdemotimestamp == -1 {
			c.Cls.realactualfirstdemotimestamp = float64(demotime)
		}

		c.Cls.realactualdemotime = float64(demotime) - c.Cls.realactualfirstdemotimestamp

		c.playback_recordtime = demotime

		// decide if it is time to grab the next message
		if c.Cls.timedemo {
			if c.td_lastframe < 0 {
				c.td_lastframe = demotime
			} else if demotime > c.td_lastframe {
				c.td_lastframe = demotime
				c.playbackfile.Seek(-sizeofDemotime, io.SeekCurrent) // rewind back to time
				return false                                         // already read this frame's message
			}
			if c.td_starttime == 0 && c.Cls.State == Ca_active {
				c.td_starttime = float32(sys.Seconds())
				c.td_startframe = c.Cls.Framecount
			}
			c.Cls.Demotime = float64(demotime) // warp
		} else if c.Cl.Paused&PAUSED_SERVER == 0 && c.Cls.State == Ca_active { // always grab until fully connected
			if c.Cls.mvdplayback {
				if c.nextdemotime < demotime {
					c.playbackfile.Seek(-sizeofDemotime, io.SeekCurrent) // rewind back to time
					return false                                         // don't need another message yet
				}
			} else {
				if c.Cls.Demotime < float64(demotime) {
					if c.Cls.Demotime+1.0 < float64(demotime) {
						c.Cls.Demotime = float64(demotime) - 1.0 // too far back
					}
					c.playbackfile.Seek(-sizeofDemotime, io.SeekCurrent) // rewind back to time
					return false                                         // don't need another message yet
				}
			}
		} else {
			c.Cls.Demotime = float64(demotime) // we're warping
		}

		if c.Cls.mvdplayback {
			c.demo_prevtime = demotime
		}

		c.CL_Demo_Read(b1[:]) // get the msg type
		kind := b1[0]

		readit := false
		switch kind & 7 {
		case protocol.DemCmd:
			// user sent input
			i := c.Cls.Netchan.OutgoingSequence & protocol.UpdateMask
			pcmd := &c.Cl.Frames[i].cmd
			var raw [sizeof_usercmd_t]byte
			c.CL_Demo_Read(raw[:])
			usercmdFromBytes(raw[:], pcmd)
			c.Cl.Frames[i].senttime = c.Cls.Realtime
			c.Cl.Frames[i].receivedtime = -1 // we haven't gotten a reply yet
			c.Cls.Netchan.OutgoingSequence++
			var angles [12]byte
			c.CL_Demo_Read(angles[:])
			for j := 0; j < 3; j++ {
				c.Cl.viewangles[j] = lef32(angles[4*j:])
			}
			if c.Cl.Spectator != 0 {
				c.Cam_TryLock()
			}
			if c.Cls.demorecording {
				c.CL_WriteDemoCmd(pcmd)
			}
			continue

		case protocol.DemRead:
			readit = true

		case protocol.DemSet:
			c.CL_Demo_Read(b4[:])
			c.Cls.Netchan.OutgoingSequence = int(lei32(b4[:]))
			c.CL_Demo_Read(b4[:])
			c.Cls.Netchan.IncomingSequence = int(lei32(b4[:]))
			if c.Cls.mvdplayback {
				c.Cls.Netchan.IncomingAcknowledged = c.Cls.Netchan.IncomingSequence
			}
			continue

		case protocol.DemMultiple:
			c.CL_Demo_Read(b4[:])
			c.Cls.lastto = int(lei32(b4[:]))
			c.Cls.lasttype = protocol.DemMultiple
			readit = true

		case protocol.DemSingle:
			c.Cls.lastto = int(kind >> 3)
			c.Cls.lasttype = protocol.DemSingle
			readit = true

		case protocol.DemStats:
			c.Cls.lastto = int(kind >> 3)
			c.Cls.lasttype = protocol.DemStats
			readit = true

		case protocol.DemAll:
			c.Cls.lastto = 0
			c.Cls.lasttype = protocol.DemAll
			readit = true

		default:
			qerr.Errorf("Corrupted demo")
			return false
		}

		if readit {
			// get the next message
			c.CL_Demo_Read(b4[:])
			c.cl_net_message.Size = int(lei32(b4[:]))
			if c.cl_net_message.Size > c.cl_net_message.MaxSize {
				console.DPrintf("CL_GetDemoMessage: cl_net_message.cursize > cl_net_message.maxsize")
				c.Host_EndGame()
				panic(qerr.Abort{})
			}
			if c.cl_net_message.Size < 0 {
				qerr.Errorf("Unexpected end of demo")
			}
			if c.cl_net_message.Size == 0 {
				continue
			}
			c.CL_Demo_Read(c.cl_net_message.Data[:c.cl_net_message.Size])

			if c.Cls.mvdplayback {
				switch c.Cls.lasttype {
				case protocol.DemMultiple:
					tracknum := c.Cam_TrackNum()
					if tracknum == -1 || c.Cls.lastto&(1<<uint(tracknum)) == 0 {
						continue
					}
				case protocol.DemSingle:
					tracknum := c.Cam_TrackNum()
					if tracknum == -1 || c.Cls.lastto != c.Spec_track {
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
func (c *Client) CL_StopRecording() {
	if !c.Cls.demorecording {
		return
	}

	// write a disconnect message to the demo file
	c.cl_net_message.Clear()
	c.cl_net_message.WriteInt32(-1) // -1 sequence means out of band
	c.cl_net_message.WriteUint8(protocol.SvcDisconnect)
	c.cl_net_message.WriteString("EndOfDemo")
	c.CL_WriteDemoMessage(&c.cl_net_message)

	// finish up
	c.CL_Demo_Close()
	c.Cls.demorecording = false
}

func (c *Client) CL_Stop_f() {
	if !c.Cls.demorecording {
		console.Printf("Not recording a demo\n")
		return
	}
	if c.autorecording {
		c.CL_AutoRecord_StopMatch()
	} else {
		c.CL_StopRecording()
		console.Printf("Completed demo\n")
	}
}

func (c *Client) CL_DemoDirectory() string {
	if Demo_dir.String() != "" {
		return qtext.Truncate(fmt.Sprintf("%s/%s", fs.BaseDir, Demo_dir.String()), qtext.MaxOSPath*2)
	}
	return qtext.Truncate(c.Cls.gamedir, qtext.MaxOSPath*2)
}

func (c *Client) CL_Record_f() {
	switch qtext.Argc() {
	case 1:
		if c.autorecording {
			console.Printf("Auto demo recording is in progress\n")
		} else if c.Cls.demorecording {
			console.Printf("Recording to %s\n", c.demoname)
		} else {
			console.Printf("Not recording\n")
		}
	case 2:
		if c.Cls.mvdplayback {
			console.Printf("Cannot record during mvd playback\n")
			return
		}
		if c.Cls.State != Ca_active && c.Cls.State != Ca_disconnected {
			console.Printf("Cannot record whilst connecting\n")
			return
		}
		if c.autorecording {
			console.Printf("Auto demo recording must be stopped first!\n")
			return
		}
		if c.Cls.demorecording {
			c.CL_Stop_f()
		}
		if !qtext.ValidFileName(qtext.Argv(1)) {
			console.Printf("%s", qtext.InvalidFileNameMsg(qtext.Argv(1)))
			return
		}

		// open the demo file
		nameext := qtext.Truncate(qtext.Argv(1), qtext.MaxOSPath*2)
		nameext = qtext.ForceExt(nameext, ".qwd")
		name := qtext.Truncate(c.Cls.gamedir+"/"+nameext, qtext.MaxOSPath*2)
		if !c.CL_Demo_Open(name) {
			console.Printf("Error: Couldn't record to %s. Make sure path exists.\n", name)
			return
		}
		c.Cls.demorecording = true
		if c.Cls.State == Ca_active {
			c.CL_WriteStartupData()
		}
		c.demoname = qtext.Truncate(nameext, 2*qtext.MaxOSPath)
		console.Printf("Recording to %s\n", nameext)
	default:
		console.Printf("Usage: %s [demoname]\n", qtext.Argv(0))
	}
}

func (c *Client) CL_RecordDemo(dir, name string, autorecord bool) bool {
	exts := []string{"qwd", "qwz"}

	if c.Cls.State != Ca_active {
		console.Printf("You must be connected before using easyrecord\n")
		return false
	}
	if c.Cls.mvdplayback {
		console.Printf("Cannot record during mvd playback\n")
		return false
	}
	if c.autorecording {
		console.Printf("Auto demo recording must be stopped first!\n")
		return false
	}
	if c.Cls.demorecording {
		c.CL_Stop_f()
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
	if !c.CL_Demo_Open(fullname) {
		fs.CreatePath(fullname)
		if !c.CL_Demo_Open(fullname) {
			console.Printf("Error: Couldn't open %s\n", fullname)
			return false
		}
	}

	c.Cls.demorecording = true
	c.CL_WriteStartupData()

	if !autorecord {
		console.Printf("Recording to %s\n", extendedname)
		c.demoname = qtext.Truncate(extendedname, 2*qtext.MaxOSPath)
	}

	return true
}

func (c *Client) CL_EasyRecord_f() {
	var name string

	switch qtext.Argc() {
	case 1:
		name = c.MT_MatchName()
	case 2:
		name = qtext.Argv(1)
	default:
		console.Printf("Usage: %s [demoname]\n", qtext.Argv(0))
		return
	}

	c.CL_RecordDemo(c.CL_DemoDirectory(), name, false)
}

//=============================================================================
//							DEMO AUTO RECORDING
//=============================================================================

const TEMP_DEMO_NAME = "_!_temp_!_.qwd"

func (c *Client) CL_AutoRecord_StopMatch() {
	if !c.autorecording {
		return
	}

	c.autorecording = false
	c.CL_StopRecording()
	c.temp_demo_ready = true

	if match_auto_record.Float() == 2 {
		c.CL_AutoRecord_SaveMatch()
	} else {
		console.Printf("Auto demo recording completed\n")
	}
}

func (c *Client) CL_AutoRecord_CancelMatch() {
	if !c.autorecording {
		return
	}

	c.autorecording = false
	c.CL_StopRecording()
	c.temp_demo_ready = true

	if match_auto_record.Float() == 2 {
		if float32(c.Cls.Realtime)-c.auto_starttime > match_auto_minlength.Float() {
			c.CL_AutoRecord_SaveMatch()
		} else {
			console.Printf("Auto demo recording cancelled\n")
		}
	} else {
		console.Printf("Auto demo recording completed\n")
	}
}

func (c *Client) CL_AutoRecord_StartMatch(demoname string) {
	c.temp_demo_ready = false

	if match_auto_record.Float() == 0 {
		return
	}

	if c.Cls.demorecording {
		if c.autorecording {
			c.autorecording = false
			c.CL_StopRecording()
		} else {
			console.Printf("Auto demo recording skipped (already recording)\n")
			return
		}
	}

	c.demo_auto_matchname = qtext.Truncate(demoname, 2*qtext.MaxOSPath)

	if !c.CL_RecordDemo(c.MT_TempDirectory(), TEMP_DEMO_NAME, true) {
		console.Printf("Auto demo recording failed to start!\n")
		return
	}

	c.autorecording = true
	c.auto_starttime = float32(c.Cls.Realtime)
	console.Printf("Auto demo recording commenced\n")
}

func (c *Client) CL_AutoRecord_Status() int {
	if c.temp_demo_ready {
		return 2
	}
	if c.autorecording {
		return 1
	}
	return 0
}

func (c *Client) CL_AutoRecord_SaveMatch() {
	exts := []string{"qwd", "qwz"}

	if !c.temp_demo_ready {
		return
	}

	c.temp_demo_ready = false

	dir := c.CL_DemoDirectory()
	tempname := fmt.Sprintf("%s/%s", c.MT_TempDirectory(), TEMP_DEMO_NAME)
	fullsavedname := fmt.Sprintf("%s/%s", dir, c.demo_auto_matchname)
	num := fs.NextFreeSuffix(fullsavedname, exts)
	if num == -1 {
		console.Printf("Error: no available filenames\n")
		return
	}
	savedname := qtext.Truncate(fmt.Sprintf("%s_%03d.qwd", c.demo_auto_matchname, num), 2*qtext.MaxOSPath)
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

func (c *Client) CL_StopPlayback() {
	if !c.Cls.Demoplayback {
		return
	}

	if c.Movie_IsCapturing() {
		c.Movie_Stop()
	}

	if c.playbackfile != nil {
		c.playbackfile.Close()
	}
	c.playbackfile = nil
	c.Cls.mvdplayback = false
	c.Cls.Demoplayback = false
	c.Cl.Paused &^= PAUSED_DEMO

	dump.Close()

	if c.Cls.timedemo {
		c.Cls.timedemo = false

		frames := c.Cls.Framecount - c.td_startframe - 1
		time := float32(sys.Seconds()) - c.td_starttime
		if time <= 0 {
			time = 1
		}
		console.Printf("%d frames %5.1f seconds %5.1f fps\n", frames, time, float32(frames)/time)
	}
}

func (c *Client) CL_Play_f() {
	ext := []string{".qwd", ".mvd"}

	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <demoname>\n", qtext.Argv(0))
		return
	}

	c.Host_EndGame()

	name := qtext.Truncate(qtext.Argv(1), 2*qtext.MaxOSPath-4)
	if runtime.GOOS == "windows" && len(name) > 4 && qtext.CompareFold(name[len(name)-4:], ".qwz") == 0 {
		PlayQWZDemo()
		if c.playbackfile == nil && !qwz_playback {
			return
		}
	} else {
		for _, e := range ext {
			if c.playbackfile != nil {
				break
			}
			name = qtext.Truncate(qtext.Argv(1), 2*qtext.MaxOSPath-4)
			name = qtext.DefaultExt(name, e, 2*qtext.MaxOSPath)
			if strings.HasPrefix(name, "../") || strings.HasPrefix(name, "..\\") {
				c.playbackfile, _ = os.Open(fmt.Sprintf("%s/%s", fs.BaseDir, name[3:]))
				if c.playbackfile == nil && fs.ReadOnlyDir != "" && fs.ReadOnlyDir != fs.BaseDir {
					c.playbackfile, _ = os.Open(fmt.Sprintf("%s/%s", fs.ReadOnlyDir, name[3:]))
				}
			} else {
				c.playbackfile, _ = fs.Open(name)
			}
		}

		if c.playbackfile == nil {
			console.Printf("Error: Couldn't open %s\n", qtext.Argv(1))
			return
		}

		console.Printf("Playing demo from %s\n", qtext.FileName(name))
	}

	dump.Header(qtext.FileName(name))

	c.Cls.Demoplayback = true
	c.Cls.mvdplayback = qtext.CompareFold(name[len(name)-3:], "mvd") == 0
	c.Cls.State = ca_demostart
	c.Cls.Netchan.Setup(netchan.ClientSide, c.cl_net_from, 0)
	c.Cls.Demotime = 0
	c.Demostarttime = -1.0
	c.Cls.realactualfirstdemotimestamp = -1
	c.Cls.realactualdemotime = 0
	c.olddemotime = 0
	c.nextdemotime = 0
	c.Cls.findtrack = true
	c.Cls.lastto = 0
	c.Cls.lasttype = 0
	c.CL_ClearPredict()

	if c.Cls.mvdplayback && c.Cls.demorecording {
		c.CL_Stop_f()
	}
}

func (c *Client) CL_TimeDemo_f() {
	if qtext.Argc() != 2 {
		console.Printf("timedemo <demoname> : gets demo speeds\n")
		return
	}

	c.CL_Play_f()

	if c.Cls.State != ca_demostart {
		return
	}

	// td_starttime will be grabbed at the second frame of the demo, so all
	// the loading time doesn't get counted
	c.Cls.timedemo = true
	c.td_starttime = 0
	c.td_startframe = c.Cls.Framecount
	c.td_lastframe = -1 // get a new message this frame
	c.Cls.realactualfirstdemotimestamp = -1
	c.Cls.realactualdemotime = 0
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

func (c *Client) CL_Demo_Jump_f() {
	const usage_message = "Usage: %s [+|-][m:]<s> (seconds)\n"
	seconds := 0
	relative := 0

	if !c.Cls.Demoplayback {
		console.Printf("Error: not playing a demo\n")
		return
	}

	if c.Cls.State < Ca_active {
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
		newdemotime = c.Cls.Demotime + float64(relative*seconds)
	} else {
		newdemotime = c.Demostarttime + float64(seconds)
	}

	if newdemotime < c.Cls.Demotime {
		console.Printf("Error: cannot demo_jump backwards\n")
		return
	}

	c.Cls.Demotime = newdemotime
}

func (c *Client) CL_CvarDemoInit() {
	cmd.AddCommand("record", c.CL_Record_f)
	cmd.AddCommand("stop", c.CL_Stop_f)
	cmd.AddCommand("playdemo", c.CL_Play_f)
	cmd.AddCommand("timedemo", c.CL_TimeDemo_f)
	cmd.AddCommand("easyrecord", c.CL_EasyRecord_f)
	cmd.AddCommand("demo_setspeed", CL_Demo_SetSpeed_f)
	cmd.AddCommand("demo_jump", c.CL_Demo_Jump_f)

	cvar.SetGroup(cvar.GroupDemo)
	cvar.Register(&Demo_dir)
	cvar.ResetGroup()
}

func (c *Client) CL_Demo_Init() {
	c.democache_available = false
	if parm := sys.Param("-democache"); parm != 0 && parm+1 < len(sys.Args()) {
		democache_size := qtext.ParseInt(sys.Args()[parm+1]) * 1024
		democache_size = max(democache_size, DEMOCACHE_MINSIZE)
		console.Printf("Democache initialized (%.1fMB)\n", float32(democache_size)/(1024*1024))
		c.democache.Init(make([]byte, democache_size))
		c.democache_available = true
	}
}
