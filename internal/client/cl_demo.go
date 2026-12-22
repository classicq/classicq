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
var qwzUnpacking = false
var qwzPlayback = false

var DemoDir = cvar.Var{Name: "demo_dir", Default: "qw/demos", OnChange: demoDirChanged}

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
const userCmdSize = 24

func userCmdBytes(cmd *protocol.UserCmd) []byte {
	b := make([]byte, userCmdSize)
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

func userCmdFromBytes(b []byte, cmd *protocol.UserCmd) {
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

func (c *Client) demoRecordTime() float32 {
	if c.Session.DemoPlayback {
		return c.playbackRecordTime
	}
	return float32(c.Session.RealTime)
}

const (
	demoCacheMinSize   = 2 * 1024 * 1024
	demoCacheFlushSize = 1024 * 1024
)

func (c *Client) demoOpen(name string) bool {
	if c.demoCacheAvailable {
		c.demoCache.Clear()
	}
	f, err := os.Create(name)
	if err != nil {
		return false
	}
	c.recordFile = f
	return true
}

func (c *Client) demoClose() {
	if c.demoCacheAvailable {
		c.recordFile.Write(c.demoCache.Data[:c.demoCache.Size])
	}
	c.recordFile.Close()
	c.recordFile = nil
}

func (c *Client) demoWrite(data []byte) {
	size := len(data)
	if c.demoCacheAvailable {
		if size > c.demoCache.MaxSize {
			sys.Fatalf("CL_Demo_Write: size > democache.maxsize")
		} else if size > c.demoCache.MaxSize-c.demoCache.Size {
			console.Printf("Warning: democache overflow...flushing\n")
			overflow := size - (c.demoCache.MaxSize - c.demoCache.Size)
			if overflow <= demoCacheFlushSize {
				overflow = min(demoCacheFlushSize, c.demoCache.Size)
			}
			c.recordFile.Write(c.demoCache.Data[:overflow])
			copy(c.demoCache.Data, c.demoCache.Data[overflow:c.demoCache.Size])
			c.demoCache.Size -= overflow
			c.demoCache.Write(data)
		} else {
			c.demoCache.Write(data)
		}
	} else {
		c.recordFile.Write(data)
	}
}

// os.File is unbuffered, so fflush has nothing to do here.
func demoFlush() {
}

// Writes the current user cmd
func (c *Client) writeDemoCmd(pcmd *protocol.UserCmd) {
	c.demoWrite(f32le(c.demoRecordTime()))
	c.demoWrite([]byte{protocol.DemCmd})

	c.demoWrite(userCmdBytes(pcmd))

	var t [12]byte
	for i := 0; i < 3; i++ {
		binary.LittleEndian.PutUint32(t[4*i:], math.Float32bits(c.Game.viewAngles[i]))
	}
	c.demoWrite(t[:])
	demoFlush()
}

// Dumps the current net message, prefixed by the length and view angles
func (c *Client) writeDemoMessage(msg *protocol.Buffer) {
	c.demoWrite(f32le(c.demoRecordTime()))
	c.demoWrite([]byte{protocol.DemRead})
	c.demoWrite(i32le(int32(msg.Size)))
	c.demoWrite(msg.Data[:msg.Size])
	demoFlush()
}

func (c *Client) writeDemoEntities() {
	c.Session.demoMessage.WriteUint8(protocol.SvcPacketEntities)

	pe := &c.Game.Frames[c.Session.NetChan.IncomingSequence&protocol.UpdateMask].packetEntities
	for entIndex := 0; entIndex < pe.Count; entIndex++ {
		ent := &pe.Entities[entIndex]
		// the reader finds the baseline by the low bits of the number
		c.Session.demoMessage.WriteDeltaEntity(&c.entities[ent.Number&511].baseline, ent, true, c.Session.Extensions)
	}

	c.Session.demoMessage.WriteInt16(0) // end of packetentities
}

func (c *Client) writeStartupDemoMessage(msg *protocol.Buffer, seq int) {
	if !c.Session.demoRecording {
		return
	}

	c.demoWrite(f32le(c.demoRecordTime()))
	c.demoWrite([]byte{protocol.DemRead})
	c.demoWrite(i32le(int32(msg.Size + 8)))
	c.demoWrite(i32le(int32(seq)))
	c.demoWrite(i32le(int32(seq)))
	c.demoWrite(msg.Data[:msg.Size])
	demoFlush()
}

func (c *Client) writeSetDemoMessage() {
	if !c.Session.demoRecording {
		return
	}

	c.demoWrite(f32le(c.demoRecordTime()))
	c.demoWrite([]byte{protocol.DemSet})
	c.demoWrite(i32le(int32(c.Session.NetChan.OutgoingSequence)))
	c.demoWrite(i32le(int32(c.Session.NetChan.IncomingSequence)))
	demoFlush()
}

// write startup data to demo (called when demo started and cls.state == ca_active)
func (c *Client) writeStartupData() {
	var buf protocol.Buffer
	var bufData [protocol.MaxMsgLen * 2]byte
	seq := 1

	// send the serverdata
	buf.Init(bufData[:])

	buf.WriteUint8(protocol.SvcServerData)
	// Unlike C, keep the negotiated extensions: without them playback reads
	// playerinfo and coords in the vanilla layout and the demo is illegible.
	if c.Session.Extensions != 0 {
		buf.WriteInt32(protocol.ExtFTEX)
		buf.WriteInt32(int(c.Session.Extensions))
	}
	if c.Session.extensions2 != 0 {
		buf.WriteInt32(protocol.ExtFTE2)
		buf.WriteInt32(int(c.Session.extensions2))
	}
	if c.Session.mvdExtensions != 0 {
		buf.WriteInt32(protocol.ExtMVD1)
		buf.WriteInt32(int(c.Session.mvdExtensions))
	}
	buf.WriteInt32(protocol.Version)
	buf.WriteInt32(c.Game.serverCount)
	buf.WriteString(c.Session.GameDirFile)

	if c.Game.Spectator != 0 {
		buf.WriteUint8(c.Game.PlayerNum | 128)
	} else {
		buf.WriteUint8(c.Game.PlayerNum)
	}

	// send full levelname
	buf.WriteString(c.Game.LevelName)

	// send the movevars
	buf.WriteFloat32(c.moveState.Vars.Gravity)
	buf.WriteFloat32(c.moveState.Vars.StopSpeed)
	buf.WriteFloat32(c.Game.maxSpeed)
	buf.WriteFloat32(c.moveState.Vars.SpectatorMaxSpeed)
	buf.WriteFloat32(c.moveState.Vars.Accelerate)
	buf.WriteFloat32(c.moveState.Vars.AirAccelerate)
	buf.WriteFloat32(c.moveState.Vars.WaterAccelerate)
	buf.WriteFloat32(c.moveState.Vars.Friction)
	buf.WriteFloat32(c.moveState.Vars.WaterFriction)
	buf.WriteFloat32(c.Game.entGravity)

	// send music
	buf.WriteUint8(protocol.SvcCDTrack)
	buf.WriteUint8(0) // none in demos

	// send server info string
	buf.WriteUint8(protocol.SvcStuffText)
	buf.WriteString(fmt.Sprintf("fullserverinfo \"%s\"\n", c.Game.ServerInfo))

	// flush packet
	c.writeStartupDemoMessage(&buf, seq)
	seq++
	buf.Clear()

	// soundlist
	buf.WriteUint8(protocol.SvcSoundList)
	buf.WriteUint8(0)

	n := 0
	for n+1 < protocol.MaxSounds && c.Game.soundNames[n+1] != "" {
		buf.WriteString(c.Game.soundNames[n+1])
		if buf.Size > protocol.MaxMsgLen/2 {
			buf.WriteUint8(0)
			buf.WriteUint8(n)
			c.writeStartupDemoMessage(&buf, seq)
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
		c.writeStartupDemoMessage(&buf, seq)
		seq++
		buf.Clear()
	}

	// modellist
	buf.WriteUint8(protocol.SvcModelList)
	buf.WriteUint8(0)

	n = 0
	for n+1 < protocol.MaxModels && c.Game.ModelNames[n+1] != "" {
		s := c.Game.ModelNames[n+1]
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
			c.writeStartupDemoMessage(&buf, seq)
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
		c.writeStartupDemoMessage(&buf, seq)
		seq++
		buf.Clear()
	}

	// spawnstatic
	for sent := c.Game.firstStatic; sent != nil; sent = sent.next {
		ent := &sent.entity

		j := 1
		for ; j < protocol.MaxModels; j++ {
			if ent.Model == c.Game.Models[j] {
				break
			}
		}
		if j == protocol.MaxModels {
			j = 0
		}

		if j > 255 && c.Session.Extensions&protocol.FTEXSpawnBaseline2 != 0 {
			// the stock message has a byte for the model
			es := protocol.EntityState{ModelIndex: j, Frame: ent.Frame, SkinNum: ent.SkinNum, Origin: ent.Origin, Angles: ent.Angles}
			buf.WriteUint8(protocol.SvcFTESpawnStatic2)
			buf.WriteDeltaEntity(&nullEntityState, &es, true, c.Session.Extensions)
		} else {
			buf.WriteUint8(protocol.SvcSpawnStatic)
			buf.WriteUint8(j)
			buf.WriteUint8(ent.Frame)
			buf.WriteUint8(0)
			buf.WriteUint8(ent.SkinNum)
			for k := 0; k < 3; k++ {
				c.writeCoord(&buf, ent.Origin[k])
				c.writeAngle(&buf, ent.Angles[k])
			}
		}

		if buf.Size > protocol.MaxMsgLen/2 {
			c.writeStartupDemoMessage(&buf, seq)
			seq++
			buf.Clear()
		}
	}

	// static sounds are skipped in demos, life is hard

	// baselines
	var blankes protocol.EntityState
	for i := 0; i < maxEntities; i++ {
		es := &c.entities[i].baseline

		if *es != blankes {
			if es.ModelIndex > 255 && i < 512 && c.Session.Extensions&protocol.FTEXSpawnBaseline2 != 0 {
				e := *es
				e.Number = i
				buf.WriteUint8(protocol.SvcFTESpawnBaseline2)
				buf.WriteDeltaEntity(&nullEntityState, &e, true, c.Session.Extensions)
			} else {
				buf.WriteUint8(protocol.SvcSpawnBaseline)
				buf.WriteInt16(i)

				buf.WriteUint8(es.ModelIndex)
				buf.WriteUint8(es.Frame)
				buf.WriteUint8(es.Colormap)
				buf.WriteUint8(es.SkinNum)
				for j := 0; j < 3; j++ {
					c.writeCoord(&buf, es.Origin[j])
					c.writeAngle(&buf, es.Angles[j])
				}
			}

			if buf.Size > protocol.MaxMsgLen/2 {
				c.writeStartupDemoMessage(&buf, seq)
				seq++
				buf.Clear()
			}
		}
	}

	buf.WriteUint8(protocol.SvcStuffText)
	buf.WriteString(fmt.Sprintf("cmd spawn %d 0\n", c.Game.serverCount))

	if buf.Size != 0 {
		c.writeStartupDemoMessage(&buf, seq)
		seq++
		buf.Clear()
	}

	// send current status of all other players
	for i := 0; i < protocol.MaxClients; i++ {
		player := &c.Game.Players[i]

		buf.WriteUint8(protocol.SvcUpdateFrags)
		buf.WriteUint8(i)
		buf.WriteInt16(player.Frags)

		buf.WriteUint8(protocol.SvcUpdatePing)
		buf.WriteUint8(i)
		buf.WriteInt16(player.Ping)

		buf.WriteUint8(protocol.SvcUpdatePL)
		buf.WriteUint8(i)
		buf.WriteUint8(int(player.PacketLoss))

		buf.WriteUint8(protocol.SvcUpdateEnterTime)
		buf.WriteUint8(i)
		buf.WriteFloat32(float32(c.Session.RealTime - float64(player.EnterTime)))

		buf.WriteUint8(protocol.SvcUpdateUserInfo)
		buf.WriteUint8(i)
		buf.WriteInt32(player.userID)
		buf.WriteString(player.userInfo)

		if buf.Size > protocol.MaxMsgLen/2 {
			c.writeStartupDemoMessage(&buf, seq)
			seq++
			buf.Clear()
		}
	}

	// send all current light styles
	for i := 0; i < protocol.MaxLightStyles; i++ {
		if c.Scene.LightStyles[i].Length == 0 {
			continue // don't send empty lightstyle strings
		}
		buf.WriteUint8(protocol.SvcLightStyle)
		buf.WriteUint8(i)
		buf.WriteString(c.Scene.LightStyles[i].Map)
	}

	for i := 0; i < protocol.MaxStats; i++ {
		if c.Game.Stats[i] == 0 {
			continue // no need to send zero values
		}
		if c.Game.Stats[i] >= 0 && c.Game.Stats[i] <= 255 {
			buf.WriteUint8(protocol.SvcUpdateStat)
			buf.WriteUint8(i)
			buf.WriteUint8(c.Game.Stats[i])
		} else {
			buf.WriteUint8(protocol.SvcUpdateStatLong)
			buf.WriteUint8(i)
			buf.WriteInt32(c.Game.Stats[i])
		}
		if buf.Size > protocol.MaxMsgLen/2 {
			c.writeStartupDemoMessage(&buf, seq)
			seq++
			buf.Clear()
		}
	}

	// get the client to check and download skins
	// when that is completed, a begin command will be issued
	buf.WriteUint8(protocol.SvcStuffText)
	buf.WriteString("skins\n")

	c.writeStartupDemoMessage(&buf, seq)

	c.writeSetDemoMessage()
}

//=============================================================================
//								DEMO READING
//=============================================================================

func (c *Client) demoRead(buf []byte) {
	if _, err := io.ReadFull(c.playbackFile, buf); err != nil {
		qerr.Errorf("Unexpected end of demo")
	}
}

// When a demo is playing back, all NET_SendMessages are skipped, and
// NET_GetMessages are read from the demo file. Whenever cl.time gets past
// the last received message, another message is read from the demo file.
func (c *Client) getDemoMessage() bool {
	var demotime float32
	var b4 [4]byte
	var b1 [1]byte

	if qwzUnpacking {
		return false
	}

	if c.Game.Paused&pausedDemo != 0 {
		return false
	}

	if c.Session.mvdPlayback {
		if c.demoPrevTime < c.nextDemoTime {
			c.demoPrevTime = c.nextDemoTime
		}
		if c.Session.DemoTime+1.0 < float64(c.nextDemoTime) {
			c.Session.DemoTime = float64(c.nextDemoTime) - 1.0
		}
	}

	for {
		// read the time from the packet
		sizeofDemotime := int64(4)
		if c.Session.mvdPlayback {
			sizeofDemotime = 1
			c.demoRead(b1[:])
			newtime := b1[0]
			demotime = float32(float64(c.demoPrevTime) + float64(newtime)*0.001)
			if c.Session.DemoTime-float64(c.nextDemoTime) > 0.0001 && c.nextDemoTime != demotime {
				c.oldDemoTime = c.nextDemoTime
				c.Session.NetChan.IncomingSequence++
				c.Session.NetChan.IncomingAcknowledged++
				c.Session.NetChan.FrameLatency = 0
				c.Session.NetChan.LastReceived = float32(c.Session.DemoTime) // just to happy timeout check
				c.nextDemoTime = demotime
			}
		} else {
			c.demoRead(b4[:])
			demotime = lef32(b4[:])
		}

		if c.Session.firstDemoStamp == -1 {
			c.Session.firstDemoStamp = float64(demotime)
		}

		c.Session.actualDemoTime = float64(demotime) - c.Session.firstDemoStamp

		c.playbackRecordTime = demotime

		// decide if it is time to grab the next message
		if c.Session.timeDemo {
			if c.timeDemoLastFrame < 0 {
				c.timeDemoLastFrame = demotime
			} else if demotime > c.timeDemoLastFrame {
				c.timeDemoLastFrame = demotime
				c.playbackFile.Seek(-sizeofDemotime, io.SeekCurrent) // rewind back to time
				return false                                         // already read this frame's message
			}
			if c.timeDemoStartTime == 0 && c.Session.State == Active {
				c.timeDemoStartTime = float32(sys.Seconds())
				c.timeDemoStartFrame = c.Session.FrameCount
			}
			c.Session.DemoTime = float64(demotime) // warp
		} else if c.Game.Paused&pausedServer == 0 && c.Session.State == Active { // always grab until fully connected
			if c.Session.mvdPlayback {
				if c.nextDemoTime < demotime {
					c.playbackFile.Seek(-sizeofDemotime, io.SeekCurrent) // rewind back to time
					return false                                         // don't need another message yet
				}
			} else {
				if c.Session.DemoTime < float64(demotime) {
					if c.Session.DemoTime+1.0 < float64(demotime) {
						c.Session.DemoTime = float64(demotime) - 1.0 // too far back
					}
					c.playbackFile.Seek(-sizeofDemotime, io.SeekCurrent) // rewind back to time
					return false                                         // don't need another message yet
				}
			}
		} else {
			c.Session.DemoTime = float64(demotime) // we're warping
		}

		if c.Session.mvdPlayback {
			c.demoPrevTime = demotime
		}

		c.demoRead(b1[:]) // get the msg type
		kind := b1[0]

		readit := false
		switch kind & 7 {
		case protocol.DemCmd:
			// user sent input
			i := c.Session.NetChan.OutgoingSequence & protocol.UpdateMask
			pcmd := &c.Game.Frames[i].cmd
			var raw [userCmdSize]byte
			c.demoRead(raw[:])
			userCmdFromBytes(raw[:], pcmd)
			c.Game.Frames[i].sentTime = c.Session.RealTime
			c.Game.Frames[i].receivedTime = -1 // we haven't gotten a reply yet
			c.Session.NetChan.OutgoingSequence++
			var angles [12]byte
			c.demoRead(angles[:])
			for j := 0; j < 3; j++ {
				c.Game.viewAngles[j] = lef32(angles[4*j:])
			}
			if c.Game.Spectator != 0 {
				c.camTryLock()
			}
			if c.Session.demoRecording {
				c.writeDemoCmd(pcmd)
			}
			continue

		case protocol.DemRead:
			readit = true

		case protocol.DemSet:
			c.demoRead(b4[:])
			c.Session.NetChan.OutgoingSequence = int(lei32(b4[:]))
			c.demoRead(b4[:])
			c.Session.NetChan.IncomingSequence = int(lei32(b4[:]))
			if c.Session.mvdPlayback {
				c.Session.NetChan.IncomingAcknowledged = c.Session.NetChan.IncomingSequence
			}
			continue

		case protocol.DemMultiple:
			c.demoRead(b4[:])
			c.Session.lastTo = int(lei32(b4[:]))
			c.Session.lastType = protocol.DemMultiple
			readit = true

		case protocol.DemSingle:
			c.Session.lastTo = int(kind >> 3)
			c.Session.lastType = protocol.DemSingle
			readit = true

		case protocol.DemStats:
			c.Session.lastTo = int(kind >> 3)
			c.Session.lastType = protocol.DemStats
			readit = true

		case protocol.DemAll:
			c.Session.lastTo = 0
			c.Session.lastType = protocol.DemAll
			readit = true

		default:
			qerr.Errorf("Corrupted demo")
			return false
		}

		if readit {
			// get the next message
			c.demoRead(b4[:])
			c.netMessage.Size = int(lei32(b4[:]))
			if c.netMessage.Size > c.netMessage.MaxSize {
				console.DPrintf("CL_GetDemoMessage: cl_net_message.cursize > cl_net_message.maxsize")
				c.EndGame()
				panic(qerr.Abort{})
			}
			if c.netMessage.Size < 0 {
				qerr.Errorf("Unexpected end of demo")
			}
			if c.netMessage.Size == 0 {
				continue
			}
			c.demoRead(c.netMessage.Data[:c.netMessage.Size])

			if c.Session.mvdPlayback {
				switch c.Session.lastType {
				case protocol.DemMultiple:
					tracknum := c.TrackNum()
					if tracknum == -1 || c.Session.lastTo&(1<<uint(tracknum)) == 0 {
						continue
					}
				case protocol.DemSingle:
					tracknum := c.TrackNum()
					if tracknum == -1 || c.Session.lastTo != c.SpecTrack {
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

func demoDirChanged(v *cvar.Var, str string) bool {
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
func (c *Client) stopRecording() {
	if !c.Session.demoRecording {
		return
	}

	// write a disconnect message to the demo file
	c.netMessage.Clear()
	c.netMessage.WriteInt32(-1) // -1 sequence means out of band
	c.netMessage.WriteUint8(protocol.SvcDisconnect)
	c.netMessage.WriteString("EndOfDemo")
	c.writeDemoMessage(&c.netMessage)

	// finish up
	c.demoClose()
	c.Session.demoRecording = false
}

func (c *Client) stopCommand() {
	if !c.Session.demoRecording {
		console.Printf("Not recording a demo\n")
		return
	}
	if c.autoRecording {
		c.autoRecordStopMatch()
	} else {
		c.stopRecording()
		console.Printf("Completed demo\n")
	}
}

func (c *Client) demoDirectory() string {
	if DemoDir.String() != "" {
		return qtext.Truncate(fmt.Sprintf("%s/%s", fs.BaseDir, DemoDir.String()), qtext.MaxOSPath*2)
	}
	return qtext.Truncate(c.Session.gameDir, qtext.MaxOSPath*2)
}

func (c *Client) recordCommand() {
	switch qtext.Argc() {
	case 1:
		if c.autoRecording {
			console.Printf("Auto demo recording is in progress\n")
		} else if c.Session.demoRecording {
			console.Printf("Recording to %s\n", c.demoName)
		} else {
			console.Printf("Not recording\n")
		}
	case 2:
		if c.Session.mvdPlayback {
			console.Printf("Cannot record during mvd playback\n")
			return
		}
		if c.Session.State != Active && c.Session.State != Disconnected {
			console.Printf("Cannot record whilst connecting\n")
			return
		}
		if c.autoRecording {
			console.Printf("Auto demo recording must be stopped first!\n")
			return
		}
		if c.Session.demoRecording {
			c.stopCommand()
		}
		if !qtext.ValidFileName(qtext.Argv(1)) {
			console.Printf("%s", qtext.InvalidFileNameMsg(qtext.Argv(1)))
			return
		}

		// open the demo file
		nameext := qtext.Truncate(qtext.Argv(1), qtext.MaxOSPath*2)
		nameext = qtext.ForceExt(nameext, ".qwd")
		name := qtext.Truncate(c.Session.gameDir+"/"+nameext, qtext.MaxOSPath*2)
		if !c.demoOpen(name) {
			console.Printf("Error: Couldn't record to %s. Make sure path exists.\n", name)
			return
		}
		c.Session.demoRecording = true
		if c.Session.State == Active {
			c.writeStartupData()
		}
		c.demoName = qtext.Truncate(nameext, 2*qtext.MaxOSPath)
		console.Printf("Recording to %s\n", nameext)
	default:
		console.Printf("Usage: %s [demoname]\n", qtext.Argv(0))
	}
}

func (c *Client) recordDemo(dir, name string, autorecord bool) bool {
	exts := []string{"qwd", "qwz"}

	if c.Session.State != Active {
		console.Printf("You must be connected before using easyrecord\n")
		return false
	}
	if c.Session.mvdPlayback {
		console.Printf("Cannot record during mvd playback\n")
		return false
	}
	if c.autoRecording {
		console.Printf("Auto demo recording must be stopped first!\n")
		return false
	}
	if c.Session.demoRecording {
		c.stopCommand()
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
	if !c.demoOpen(fullname) {
		fs.CreatePath(fullname)
		if !c.demoOpen(fullname) {
			console.Printf("Error: Couldn't open %s\n", fullname)
			return false
		}
	}

	c.Session.demoRecording = true
	c.writeStartupData()

	if !autorecord {
		console.Printf("Recording to %s\n", extendedname)
		c.demoName = qtext.Truncate(extendedname, 2*qtext.MaxOSPath)
	}

	return true
}

func (c *Client) easyRecordCommand() {
	var name string

	switch qtext.Argc() {
	case 1:
		name = c.matchName()
	case 2:
		name = qtext.Argv(1)
	default:
		console.Printf("Usage: %s [demoname]\n", qtext.Argv(0))
		return
	}

	c.recordDemo(c.demoDirectory(), name, false)
}

//=============================================================================
//							DEMO AUTO RECORDING
//=============================================================================

const tempDemoName = "_!_temp_!_.qwd"

func (c *Client) autoRecordStopMatch() {
	if !c.autoRecording {
		return
	}

	c.autoRecording = false
	c.stopRecording()
	c.tempDemoReady = true

	if matchAutoRecord.Float() == 2 {
		c.autoRecordSaveMatch()
	} else {
		console.Printf("Auto demo recording completed\n")
	}
}

func (c *Client) autoRecordCancelMatch() {
	if !c.autoRecording {
		return
	}

	c.autoRecording = false
	c.stopRecording()
	c.tempDemoReady = true

	if matchAutoRecord.Float() == 2 {
		if float32(c.Session.RealTime)-c.autoStartTime > matchAutoMinLength.Float() {
			c.autoRecordSaveMatch()
		} else {
			console.Printf("Auto demo recording cancelled\n")
		}
	} else {
		console.Printf("Auto demo recording completed\n")
	}
}

func (c *Client) autoRecordStartMatch(demoname string) {
	c.tempDemoReady = false

	if matchAutoRecord.Float() == 0 {
		return
	}

	if c.Session.demoRecording {
		if c.autoRecording {
			c.autoRecording = false
			c.stopRecording()
		} else {
			console.Printf("Auto demo recording skipped (already recording)\n")
			return
		}
	}

	c.demoAutoMatchName = qtext.Truncate(demoname, 2*qtext.MaxOSPath)

	if !c.recordDemo(c.matchTempDirectory(), tempDemoName, true) {
		console.Printf("Auto demo recording failed to start!\n")
		return
	}

	c.autoRecording = true
	c.autoStartTime = float32(c.Session.RealTime)
	console.Printf("Auto demo recording commenced\n")
}

func (c *Client) autoRecordStatus() int {
	if c.tempDemoReady {
		return 2
	}
	if c.autoRecording {
		return 1
	}
	return 0
}

func (c *Client) autoRecordSaveMatch() {
	exts := []string{"qwd", "qwz"}

	if !c.tempDemoReady {
		return
	}

	c.tempDemoReady = false

	dir := c.demoDirectory()
	tempname := fmt.Sprintf("%s/%s", c.matchTempDirectory(), tempDemoName)
	fullsavedname := fmt.Sprintf("%s/%s", dir, c.demoAutoMatchName)
	num := fs.NextFreeSuffix(fullsavedname, exts)
	if num == -1 {
		console.Printf("Error: no available filenames\n")
		return
	}
	savedname := qtext.Truncate(fmt.Sprintf("%s_%03d.qwd", c.demoAutoMatchName, num), 2*qtext.MaxOSPath)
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

func checkQizmoCompletion() {
}

func playQWZDemo() {
	console.Printf("Error: .qwz playback through qizmo.exe is not available yet\n")
}

//=============================================================================
//							DEMO PLAYBACK
//=============================================================================

func (c *Client) StopPlayback() {
	if !c.Session.DemoPlayback {
		return
	}

	if c.movieCapturing() {
		c.movieStop()
	}

	if c.playbackFile != nil {
		c.playbackFile.Close()
	}
	c.playbackFile = nil
	c.Session.mvdPlayback = false
	c.Session.DemoPlayback = false
	c.Game.Paused &^= pausedDemo

	dump.Close()

	if c.Session.timeDemo {
		c.Session.timeDemo = false

		frames := c.Session.FrameCount - c.timeDemoStartFrame - 1
		time := float32(sys.Seconds()) - c.timeDemoStartTime
		if time <= 0 {
			time = 1
		}
		console.Printf("%d frames %5.1f seconds %5.1f fps\n", frames, time, float32(frames)/time)
	}
}

func (c *Client) playCommand() {
	ext := []string{".qwd", ".mvd"}

	if qtext.Argc() != 2 {
		console.Printf("Usage: %s <demoname>\n", qtext.Argv(0))
		return
	}

	c.EndGame()

	name := qtext.Truncate(qtext.Argv(1), 2*qtext.MaxOSPath-4)
	if runtime.GOOS == "windows" && len(name) > 4 && qtext.CompareFold(name[len(name)-4:], ".qwz") == 0 {
		playQWZDemo()
		if c.playbackFile == nil && !qwzPlayback {
			return
		}
	} else {
		for _, e := range ext {
			if c.playbackFile != nil {
				break
			}
			name = qtext.Truncate(qtext.Argv(1), 2*qtext.MaxOSPath-4)
			name = qtext.DefaultExt(name, e, 2*qtext.MaxOSPath)
			if strings.HasPrefix(name, "../") || strings.HasPrefix(name, "..\\") {
				c.playbackFile, _ = os.Open(fmt.Sprintf("%s/%s", fs.BaseDir, name[3:]))
				if c.playbackFile == nil && fs.ReadOnlyDir != "" && fs.ReadOnlyDir != fs.BaseDir {
					c.playbackFile, _ = os.Open(fmt.Sprintf("%s/%s", fs.ReadOnlyDir, name[3:]))
				}
			} else {
				c.playbackFile, _ = fs.Open(name)
			}
		}

		if c.playbackFile == nil {
			console.Printf("Error: Couldn't open %s\n", qtext.Argv(1))
			return
		}

		console.Printf("Playing demo from %s\n", qtext.FileName(name))
	}

	dump.Header(qtext.FileName(name))

	c.Session.DemoPlayback = true
	c.Session.mvdPlayback = qtext.CompareFold(name[len(name)-3:], "mvd") == 0
	c.Session.State = demoStart
	c.Session.NetChan.Setup(netchan.ClientSide, c.netFrom, 0)
	c.Session.DemoTime = 0
	c.DemoStartTime = -1.0
	c.Session.firstDemoStamp = -1
	c.Session.actualDemoTime = 0
	c.oldDemoTime = 0
	c.nextDemoTime = 0
	c.Session.findTrack = true
	c.Session.lastTo = 0
	c.Session.lastType = 0
	c.clearPredict()

	if c.Session.mvdPlayback && c.Session.demoRecording {
		c.stopCommand()
	}
}

func (c *Client) timeDemoCommand() {
	if qtext.Argc() != 2 {
		console.Printf("timedemo <demoname> : gets demo speeds\n")
		return
	}

	c.playCommand()

	if c.Session.State != demoStart {
		return
	}

	// td_starttime will be grabbed at the second frame of the demo, so all
	// the loading time doesn't get counted
	c.Session.timeDemo = true
	c.timeDemoStartTime = 0
	c.timeDemoStartFrame = c.Session.FrameCount
	c.timeDemoLastFrame = -1 // get a new message this frame
	c.Session.firstDemoStamp = -1
	c.Session.actualDemoTime = 0
}

//=============================================================================
//								DEMO TOOLS
//=============================================================================

func demoSetSpeedCommand() {
	if qtext.Argc() != 2 {
		console.Printf("Usage: %s [speed %%]\n", qtext.Argv(0))
		return
	}
	demoSpeed.SetFloat(float32(qtext.Atof(qtext.Argv(1)) / 100.0))
}

func (c *Client) demoJumpCommand() {
	const usage_message = "Usage: %s [+|-][m:]<s> (seconds)\n"
	seconds := 0
	relative := 0

	if !c.Session.DemoPlayback {
		console.Printf("Error: not playing a demo\n")
		return
	}

	if c.Session.State < Active {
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

	seenCol := 0
	for i := 0; i < len(text); i++ {
		if text[i] == ':' {
			seenCol++
		} else if !qtext.IsDigit(text[i]) {
			console.Printf(usage_message, qtext.Argv(0))
			return
		}
		if seenCol >= 2 {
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
		newdemotime = c.Session.DemoTime + float64(relative*seconds)
	} else {
		newdemotime = c.DemoStartTime + float64(seconds)
	}

	if newdemotime < c.Session.DemoTime {
		console.Printf("Error: cannot demo_jump backwards\n")
		return
	}

	c.Session.DemoTime = newdemotime
}

func (c *Client) RegisterDemo() {
	cmd.AddCommand("record", c.recordCommand)
	cmd.AddCommand("stop", c.stopCommand)
	cmd.AddCommand("playdemo", c.playCommand)
	cmd.AddCommand("timedemo", c.timeDemoCommand)
	cmd.AddCommand("easyrecord", c.easyRecordCommand)
	cmd.AddCommand("demo_setspeed", demoSetSpeedCommand)
	cmd.AddCommand("demo_jump", c.demoJumpCommand)

	cvar.SetGroup(cvar.GroupDemo)
	cvar.Register(&DemoDir)
	cvar.ResetGroup()
}

func (c *Client) initDemo() {
	c.demoCacheAvailable = false
	if parm := sys.Param("-democache"); parm != 0 && parm+1 < len(sys.Args()) {
		democacheSize := qtext.ParseInt(sys.Args()[parm+1]) * 1024
		democacheSize = max(democacheSize, demoCacheMinSize)
		console.Printf("Democache initialized (%.1fMB)\n", float32(democacheSize)/(1024*1024))
		c.demoCache.Init(make([]byte, democacheSize))
		c.demoCacheAvailable = true
	}
}
