// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

package client

import (
	"fmt"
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

func (s *Session) readCoord(buf *protocol.Buffer) float32 {
	if s.Extensions&protocol.FTEXFloatCoords != 0 {
		return buf.ReadFloat32()
	}
	return float32(float64(buf.ReadInt16()) * (1.0 / 8))
}

func (c *Client) readCoord() float32 {
	return c.Session.readCoord(&c.netMessage)
}

func (c *Client) readAngle() float32 {
	if c.Session.Extensions&protocol.FTEXFloatCoords != 0 {
		return c.netMessage.ReadAngle16()
	}
	return float32(float64(c.netMessage.ReadInt8()) * (360.0 / 256))
}

// writeCoord and writeAngle write what readCoord and
// readAngle read back on this connection.
func (s *Session) writeCoord(buf *protocol.Buffer, f float32) {
	if s.Extensions&protocol.FTEXFloatCoords != 0 {
		buf.WriteFloat32(f)
	} else {
		buf.WriteCoord(f)
	}
}

func (s *Session) writeAngle(buf *protocol.Buffer, f float32) {
	if s.Extensions&protocol.FTEXFloatCoords != 0 {
		buf.WriteAngle16(f)
	} else {
		buf.WriteAngle(f)
	}
}

// CalcNet works out the latency of the last packets for the net graph and
// returns the packet loss in percent.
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

	lost, packetCount := 0, 0
	for a := range netTimings {
		if oldPL.Float() == 0 && a < protocol.UpdateBackup && (c.Session.RealTime-
			c.Game.Frames[(c.Session.NetChan.OutgoingSequence-a)&protocol.UpdateMask].sentTime) < float64(c.Session.latency) {
			continue
		}
		i := (c.Session.NetChan.OutgoingSequence - a) & netTimingsMask
		if c.PacketLatency[i] == 9999 {
			lost++
		}
		if c.PacketLatency[i] != -1 { // don't count packets choked by c2spps
			packetCount++
		}
	}
	if packetCount != 0 {
		return lost * 100 / packetCount
	}
	return 100
}

func (c *Client) nextModelDownload() {
	if c.Download.index == 0 {
		console.Printf("Checking models...\n")
		c.Download.index = 1
	}

	c.Download.kind = downloadModel
	for ; c.Download.index < protocol.MaxModels && c.Game.ModelNames[c.Download.index] != ""; c.Download.index++ {
		if strings.Contains(c.Game.ModelNames[c.Download.index], "*") {
			continue // inline brush model
		}
		if !c.Download.check(c.Game.ModelNames[c.Download.index]) {
			return // started a download
		}
	}

	if !c.ServerActive {
		base := qtext.TruncateStripExt(qtext.FileName(c.Game.ModelNames[1]), qtext.MaxQPath)
		MapName.ForceSet(base)
		c.renderer.PreMapLoad()
	}

	for i := 1; i < protocol.MaxModels; i++ {
		if c.Game.ModelNames[i] == "" {
			break
		}

		mod, err := model.ForName(c.Game.ModelNames[i])
		if err != nil {
			console.Printf("\nCouldn't load a required model: %v\n\n", err)
			c.EndGame()
			return
		}
		c.Game.Models[i] = mod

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
	}

	// all done
	c.Game.WorldModel = c.Game.Models[1]
	if c.Game.WorldModel == nil {
		qerr.Errorf("no world model")
	}
	if c.Game.WorldModel.Type != model.TypeBrush {
		qerr.Errorf("the world model %s is not a map", c.Game.ModelNames[1])
	}

	c.renderer.NewMap(c.Game.WorldModel, c.Game.Models[:])
	c.teamplayNewMap()
	c.Match.newMap()
	c.FragStats.newMap()
	c.renderer.FlatNewMap(MapName.String())

	if c.Session.Conn != nil {
		// done with modellist, request first of static signon messages
		buf := fmt.Sprintf("%cprespawn %d 0 %d", protocol.ClcStringCmd, c.Game.serverCount, int32(c.Game.WorldModel.Checksum2))
		if len(buf) < 128 {
			c.Session.Conn.AppendReliable(append([]byte(buf), 0))
		}
	}
}

// ReloadModels loads the models of the map again after a video restart has
// freed them.
func (c *Client) ReloadModels() error {
	for i := 1; i < protocol.MaxModels; i++ {
		if c.Game.ModelNames[i] == "" {
			break
		}

		mod, err := model.ForName(c.Game.ModelNames[i])
		if err != nil {
			return err
		}
		c.Game.Models[i] = mod
	}

	if c.Game.Models[1] != nil {
		c.Game.WorldModel = c.Game.Models[1]
		c.renderer.NewMap(c.Game.WorldModel, c.Game.Models[:])
		c.renderer.FlatNewMap(MapName.String())
		c.SetSolidEntities() // they still point at the freed models
	}

	c.TempEntities.Clear() // so do the beams and explosions
	return nil
}

func (c *Client) nextSoundDownload() {
	if c.Download.index == 0 {
		console.Printf("Checking sounds...\n")
		c.Download.index = 1
	}

	c.Download.kind = downloadSound
	for ; c.Download.index < protocol.MaxSounds && c.Game.soundNames[c.Download.index] != ""; c.Download.index++ {
		s := c.Game.soundNames[c.Download.index]
		if !c.Download.check(fmt.Sprintf("sound/%s", s)) {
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
			c.Session.Conn.AppendReliable(append([]byte(buf), 0))
		}
	}
}

func (c *Client) requestNextDownload() {
	switch c.Download.kind {
	case downloadSingle:
	case downloadModel:
		c.nextModelDownload()
	case downloadSound:
		c.nextSoundDownload()
	default:
		console.DPrintf("Unknown download type.\n")
	}
}

/*
=====================================================================
  SERVER CONNECTING MESSAGES
=====================================================================
*/

func (c *Client) parseServerData() {
	gameDirChanged := false

	console.DPrintf("Serverdata packet received.\n")

	// wipe the Game struct
	c.clearState()

	c.shiftEmpty = colorShift{} // Tonik

	// parse protocol version number
	// allow 2.2 and 2.29 demos to play
	var protoVer int
	for {
		protoVer = c.netMessage.ReadInt32()
		if protoVer == protocol.ExtFTEX {
			c.Session.Extensions = uint32(c.netMessage.ReadInt32()) & protocol.FTEXSupported
		} else if protoVer == protocol.ExtFTE2 {
			c.Session.extensions2 = uint32(c.netMessage.ReadInt32()) & protocol.FTE2Supported
		} else if protoVer == protocol.ExtMVD1 {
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

	if protoVer != protocol.Version &&
		!(c.Session.DemoPlayback && (protoVer == 26 || protoVer == 27 || protoVer == 28)) {
		qerr.Errorf("Server returned version %d (0x%08x), not %d\nYou probably need to upgrade.\nCheck https://classicq.github.io/", protoVer, uint32(protoVer), protocol.Version)
	}

	c.Game.protoVersion = protoVer

	c.Game.serverCount = c.netMessage.ReadInt32()

	// game directory
	str := c.netMessage.ReadString()
	if !fs.ValidGameDir(str) {
		qerr.Errorf("server sent a bad game directory")
	}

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
		gameDirChanged = true
	}

	if !c.ServerActive {
		fs.SetGameDir(str)
	}

	// run config.cfg and frontend.cfg in the gamedir if they exist
	if LegacyExec.Float() != 0 && (gameDirChanged || LegacyExec.Float() >= 2) {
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
		c.Playback.oldTime = c.netMessage.ReadFloat32()
		c.Playback.nextTime = c.Playback.oldTime
		c.Session.NetChan.LastReceived = c.Playback.oldTime
		c.Game.PlayerNum = protocol.MaxClients - 1
		c.Game.Spectator = 1
		for i := range protocol.UpdateBackup {
			c.Game.Frames[i].Players[c.Game.PlayerNum].moveType = pmove.Spectator
		}
	} else {
		num := c.netMessage.ReadUint8()
		if num&128 != 0 {
			c.Game.Spectator = 1
			num &^= 128
		}
		if uint(num) >= protocol.MaxClients {
			qerr.Errorf("svc_serverdata with a bad player number")
		}
		c.Game.PlayerNum = num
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
			c.Session.Conn.AppendReliable(append([]byte(buf), 0))
		}
	}

	// now waiting for downloads, etc
	c.Session.State = onServer
}

func (c *Client) parseSoundList() {
	// precache sounds
	numSounds := c.netMessage.ReadUint8()

	for {
		str := c.netMessage.ReadString()
		if str == "" {
			break
		}
		numSounds++
		if numSounds == protocol.MaxSounds {
			qerr.Errorf("server sent too many sound_precache")
		}
		c.Game.soundNames[numSounds] = qtext.Truncate(str, qtext.MaxQPath)
	}

	n := c.netMessage.ReadUint8()

	if n != 0 {
		if c.Session.Conn != nil {
			buf := fmt.Sprintf("%csoundlist %d %d", protocol.ClcStringCmd, c.Game.serverCount, n)
			if len(buf) < 128 {
				c.Session.Conn.AppendReliable(append([]byte(buf), 0))
			}
		}
		return
	}

	c.Download.index = 0
	c.Download.kind = downloadSound
	c.nextSoundDownload()
}

func (c *Client) parseModelList(extended int) {
	// precache models and note certain default indexes
	var numModels int
	if extended != 0 {
		numModels = int(uint16(c.netMessage.ReadInt16()))
	} else {
		numModels = c.netMessage.ReadUint8()
	}

	for {
		str := c.netMessage.ReadString()
		if str == "" {
			break
		}
		numModels++
		if numModels >= protocol.MaxModels {
			qerr.Errorf("server sent too many model_precache")
		}
		if str[0] == '*' {
			if numModels == 1 {
				qerr.Errorf("server sent submodel too soon")
			}
			c.Game.ModelNames[numModels] = qtext.Truncate(c.Game.ModelNames[1]+str, qtext.MaxQPath)
		} else {
			c.Game.ModelNames[numModels] = qtext.Truncate(str, qtext.MaxQPath)
			for i := range int(numKnownModels) {
				if c.modelNames[i] == c.Game.ModelNames[numModels] {
					c.ModelIndices[i] = numModels
					break
				}
			}
		}
	}

	if numModels+1 < protocol.MaxModels {
		c.Game.ModelNames[numModels+1] = ""
	}

	if n := c.netMessage.ReadUint8(); n != 0 {
		// preserve high byte for MODELDBL resume past 255
		nextIndex := (numModels & 0xff00) + n
		if c.Session.Conn != nil {
			buf := fmt.Sprintf("%cmodellist %d %d", protocol.ClcStringCmd, c.Game.serverCount, nextIndex)
			if len(buf) < 128 {
				c.Session.Conn.AppendReliable(append([]byte(buf), 0))
			}
		}
		return
	}

	c.Download.index = 0
	c.Download.kind = downloadModel
	c.nextModelDownload()
}

func (c *Client) parseBaseline(es *protocol.EntityState) {
	es.ModelIndex = c.netMessage.ReadUint8()
	es.Frame = c.netMessage.ReadUint8()
	es.Colormap = c.netMessage.ReadUint8()
	es.SkinNum = c.netMessage.ReadUint8()
	for i := range 3 {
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
func (c *Client) parseStatic() {
	var es protocol.EntityState

	sent := &staticEntity{}

	c.parseBaseline(&es)
	if c.netMessage.BadRead {
		qerr.Errorf("svc_spawnstatic cut short")
	}

	ent := &sent.entity

	// copy it to the current state
	ent.Model = c.Game.Models[es.ModelIndex]
	ent.Frame = es.Frame
	ent.SkinNum = es.SkinNum

	ent.Origin = es.Origin
	ent.Angles = es.Angles

	c.renderer.AddEfrags(ent)

	c.linkStatic(sent)
}

func (c *Client) parseStaticSound() {
	var org qmath.Vec3

	for i := range 3 {
		org[i] = c.readCoord()
	}
	soundNum := c.netMessage.ReadUint8()
	vol := c.netMessage.ReadUint8()
	atten := c.netMessage.ReadUint8()
	if c.netMessage.BadRead {
		qerr.Errorf("svc_spawnstaticsound cut short")
	}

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

	var pos qmath.Vec3
	for i := range 3 {
		pos[i] = c.readCoord()
	}
	if c.netMessage.BadRead {
		qerr.Errorf("svc_sound cut short")
	}

	ent := (channel >> 3) & 1023
	channel &= 7

	if ent > maxEntities {
		qerr.Errorf("sound on a bad entity number %d", ent)
	}

	if c.Session.mvdPlayback {
		trackNum := c.Camera.TrackNum()
		if c.Game.Spectator != 0 && trackNum != -1 && ent == trackNum+1 {
			ent = c.Game.PlayerNum + 1
		}
	}

	c.mixer.Start(ent, channel, c.Game.sounds[soundNum], pos, float32(float64(volume)/255.0), attenuation)

	if ent == c.Game.PlayerNum+1 {
		c.Teamplay.checkPickupSound(c.Game.soundNames[soundNum], pos)
	}
}

// Server information pertaining to this client only, sent every frame
func (c *Client) parseClientData() {
	// calculate simulated time of message
	c.oldParseCountMod = c.parseCountMod

	newParseCount := c.Session.NetChan.IncomingAcknowledged
	if c.Session.mvdPlayback {
		c.Game.oldParseCount = newParseCount - 1
	} else {
		c.Game.oldParseCount = c.Game.ParseCount
	}
	c.Game.ParseCount = newParseCount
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
			c.Session.latency = float32(float64(c.Session.latency) + 0.001) // drift up until a correction is needed
		}
	}
}

// allKeys is set when every key changed, whatever key holds.
func (c *Client) processUserInfo(slot int, player *Player, key string, allKeys bool) {
	player.Name = qtext.Truncate(player.userInfo.Value("name"), MaxScoreboardName)

	if player.Name == "" && player.userID != 0 && len(player.userInfo) >= protocol.MaxInfoString-17 {
		// somebody's trying to hide himself by overloading userinfo
		player.Name = " "
	}

	player.RealTopColor = byte(qtext.Atoi(player.userInfo.Value("topcolor")))
	player.RealBottomColor = byte(qtext.Atoi(player.userInfo.Value("bottomcolor")))
	player.Team = player.userInfo.Value("team")

	if player.userInfo.Value("*spectator") != "" {
		player.Spectator = 1
	} else {
		player.Spectator = 0
	}

	if slot == c.Game.PlayerNum && player.Name != "" {
		c.Game.Spectator = int(player.Spectator)
		if c.Game.Spectator == 0 && c.Session.Conn != nil {
			c.Session.Conn.unlockMovement()
		}
	}

	c.StatusBarChanges++

	colorsChanged := allKeys || key == "topcolor" || key == "bottomcolor"
	teamChanged := allKeys || key == "team"

	updateSkin := allKeys ||
		(player.Spectator == 0 && (key == "skin" || colorsChanged || teamChanged))

	if (c.Game.Spectator != 0 && c.Camera.TrackNum() == slot) || c.Game.PlayerNum == -1 || slot == c.Game.PlayerNum {
		if teamChanged {
			c.TeamSkins.recalculateSkins()
			c.TeamSkins.recalculateColors()
		}
	} else {
		if updateSkin {
			c.TeamSkins.calculateSkin(uint(slot))
		}
		if colorsChanged || teamChanged {
			c.TeamSkins.calculateColors(uint(slot))
		}
	}
}

func (c *Client) playerEnterSlot(player *Player) {
	player.ignored = false
	slot := c.Game.slotOf(player)
	c.oldPlayerStates[slot] = PlayerState{}
	c.FragStats.enterSlot(slot)
}

func playerLeaveSlot(player *Player) {
}

func (c *Client) updateUserInfo() {
	slot := c.netMessage.ReadUint8()
	if uint(slot) >= protocol.MaxClients {
		qerr.Errorf("svc_updateuserinfo for a bad player number")
	}

	player := &c.Game.Players[slot]

	wasEmptySlot := player.Name == ""

	player.userID = c.netMessage.ReadInt32()
	player.userInfo = protocol.Info(qtext.Truncate(c.netMessage.ReadString(), protocol.MaxInfoString))

	c.processUserInfo(slot, player, "", true)

	if player.Name != "" && wasEmptySlot {
		c.playerEnterSlot(player)
	} else if player.Name == "" && !wasEmptySlot {
		playerLeaveSlot(player)
	}
}

func (c *Client) setInfo() {
	slot := c.netMessage.ReadUint8()
	if uint(slot) >= protocol.MaxClients {
		qerr.Errorf("svc_setinfo for a bad player number")
	}

	player := &c.Game.Players[slot]

	key := qtext.Truncate(c.netMessage.ReadString(), protocol.MaxInfoString)
	value := qtext.Truncate(c.netMessage.ReadString(), protocol.MaxInfoString)

	if !c.Game.TeamFortress { // don't allow cheating in TF
		console.DPrintf("SETINFO %s: %s=%s\n", player.Name, key, value)
	}

	player.userInfo = player.userInfo.SetStar(key, value, protocol.MaxInfoString)

	c.processUserInfo(slot, player, key, false)
}

// Called by fullServerInfoCommand and parseServerInfoChange
func (c *Client) processServerInfo() {
	// the status bar checks the game type, deathmatch unless the key says no
	if p := c.Game.ServerInfo.Value("deathmatch"); p != "" {
		if qtext.Atoi(p) != 0 {
			c.Game.GameType = protocol.GameDeathmatch
		} else {
			c.Game.GameType = protocol.GameCoop
		}
	} else {
		c.Game.GameType = protocol.GameDeathmatch
	}

	// server side fps restriction
	c.Game.maxFPS = qtext.ParseFloat(c.Game.ServerInfo.Value("maxfps"))
	maxFPS := c.Game.maxFPS
	if maxFPS == 0 {
		maxFPS = 72
	}
	if netMaxFPS.Float() != 0 && netMaxFPS.Float() < maxFPS {
		maxFPS = netMaxFPS.Float()
	}
	if maxFPS < 30 {
		maxFPS = 30
	}
	if c.Session.Conn != nil {
		c.Session.Conn.setFPS(uint(maxFPS))
	}

	var fpd int
	if c.Session.DemoPlayback {
		c.Game.waterVis = true
		c.Game.allowLumas = true
		c.Game.fullbrightSkins = 1
		c.Game.trueLightning = 1
		fpd = 0
	} else if c.Game.Spectator != 0 {
		c.Game.waterVis = qtext.Atoi(c.Game.ServerInfo.Value("watervis")) != 0
		c.Game.allowLumas = true
		c.Game.fullbrightSkins = 1
		c.Game.trueLightning = 1
		fpd = qtext.Atoi(c.Game.ServerInfo.Value("fpd"))
	} else {
		c.Game.waterVis = qtext.Atoi(c.Game.ServerInfo.Value("watervis")) != 0
		c.Game.allowLumas = c.Game.ServerInfo.Value("24bit_fbs") == "1"
		if fbSkins := c.Game.ServerInfo.Value("fbskins"); fbSkins != "" {
			c.Game.fullbrightSkins = qtext.Bound(float32(0), qtext.ParseFloat(fbSkins), float32(1))
		} else if c.Game.TeamFortress {
			c.Game.fullbrightSkins = 0
		} else {
			c.Game.fullbrightSkins = 1
		}
		value := c.Game.ServerInfo.Value("fakeshaft")
		if value == "" {
			value = c.Game.ServerInfo.Value("truelightning")
		}
		if value != "" {
			c.Game.trueLightning = qtext.Bound(float32(0), qtext.ParseFloat(value), float32(1))
		} else {
			c.Game.trueLightning = 1
		}
		fpd = qtext.Atoi(c.Game.ServerInfo.Value("fpd"))
	}

	p := c.Game.ServerInfo.Value("status")
	standby := qtext.CompareFold(p, "standby") == 0
	countdown := qtext.CompareFold(p, "countdown") == 0

	if (c.Game.Standby || c.Game.Countdown) && !(standby || countdown) {
		c.Game.GameTime = 0
		c.Session.demoTimeOffset = c.Session.actualDemoTime
	}

	c.Game.Standby = standby
	c.Game.Countdown = countdown

	if minLight := c.Game.ServerInfo.Value("minlight"); minLight != "" {
		c.Game.minLight = qtext.Bound(0, qtext.ParseInt(minLight), 255)
	} else {
		c.Game.minLight = 4
	}

	// ZQuake extension bits
	c.Game.zExt = qtext.Atoi(c.Game.ServerInfo.Value("*z_ext"))

	// movement vars for prediction
	c.Game.bunnySpeedCap = qtext.ParseFloat(c.Game.ServerInfo.Value("pm_bunnyspeedcap"))
	c.moveState.Vars.SlideFix = qtext.ParseInt(c.Game.ServerInfo.Value("pm_slidefix"))
	c.moveState.Vars.AirStep = qtext.ParseInt(c.Game.ServerInfo.Value("pm_airstep"))
	if p := c.Game.ServerInfo.Value("pm_ktjump"); p != "" {
		c.moveState.Vars.KTJump = qtext.ParseFloat(p)
	} else if c.Game.TeamFortress {
		c.moveState.Vars.KTJump = 0
	} else {
		c.moveState.Vars.KTJump = 0.5
	}

	// deathmatch and teamplay
	c.Game.deathmatch = qtext.Atoi(c.Game.ServerInfo.Value("deathmatch"))
	teamplay := qtext.Atoi(c.Game.ServerInfo.Value("teamplay"))

	// update skins if needed
	skinRefresh := (teamplay == 0) != (c.Game.Teamplay == 0) || ((fpd^c.Game.fpd)&(fpdNoForceColor|fpdNoForceSkin)) != 0
	c.Game.Teamplay = teamplay
	c.Game.fpd = fpd
	if skinRefresh {
		c.TeamSkins.recalculateColors()
		c.TeamSkins.recalculateSkins()
	}
}

func (c *Client) parseServerInfoChange() {
	key := qtext.Truncate(c.netMessage.ReadString(), protocol.MaxInfoString)
	value := qtext.Truncate(c.netMessage.ReadString(), protocol.MaxInfoString)

	console.DPrintf("SERVERINFO: %s=%s\n", key, value)

	c.Game.ServerInfo = c.Game.ServerInfo.Set(key, value, protocol.MaxServerInfoString)

	c.processServerInfo()
}

// for parsePrint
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

	c.Triggers.search(s[offset:], level)
	c.FragStats.parsePrint(s, level)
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

		var line string
		if strings.HasPrefix(s, "#0:qtv_say_game:") {
			line = fmt.Sprintf("%s%s%s\n", parseFunChars(qtvGameChatPrefix.String(), false), name, column)
		} else if strings.HasPrefix(s, "#0:qtv_say_team_game:") {
			line = fmt.Sprintf("%s(%s)%s\n", parseFunChars(qtvGameChatPrefix.String(), false), name, column)
		} else {
			line = fmt.Sprintf("%s%s%s\n", parseFunChars(qtvChatPrefix.String(), false), name, column)
		}
		s = qtext.Truncate(line, 2048)
	}

	if level == protocol.PrintChat {
		if c.Teamplay.suppressMessage(&s) {
			return
		}

		flags = c.Teamplay.categorize(s, &offset)

		c.checks.request(s, flags, offset)

		if c.ignore.matches(s, flags, offset) {
			return
		}

		if flags == 2 {
			tail, ok := c.MsgFilters.filter(s[offset:])
			s = s[:offset] + tail
			if !ok {
				return
			}
		}

		checkFlood := c.ignore.checkFlood(s, flags, offset)
		if checkFlood == ignoreNoAdd {
			return
		} else if checkFlood == noIgnoreAdd {
			c.ignore.addFlood(s)
		}

		suppressTalksound := false
		if flags == 2 {
			var tail string
			tail, suppressTalksound = c.Triggers.checkSound(s[offset:])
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

// AdvanceCenterPrint takes the time of the frame off the time the center
// print has left.
func (c *Client) AdvanceCenterPrint() {
	c.CenterTimeOff = float32(float64(c.CenterTimeOff) - c.Session.FrameTime)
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
		qerr.Errorf("bad stat number %d", stat)
	}
	if stat == protocol.StatWeapon && uint(value) >= protocol.MaxModels {
		qerr.Errorf("bad weapon model %d", value)
	}

	if c.Session.mvdPlayback {
		if c.Session.lastTo >= 0 && c.Session.lastTo < protocol.MaxClients {
			c.Game.Players[c.Session.lastTo].stats[stat] = value
		}
		if c.Camera.TrackNum() != c.Session.lastTo {
			return
		}
	}

	c.StatusBarChanges++

	if stat == protocol.StatItems {
		// set flash times
		for j := range 32 {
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

	c.Teamplay.statChanged(stat, value)
}

func (c *Client) muzzleFlash() {
	i := c.netMessage.ReadInt16()

	if MuzzleFlash.Float() == 0 {
		return
	}

	if c.Game.ValidSequence == 0 {
		return
	}

	var forward qmath.Vec3
	if uint32(i-1) >= protocol.MaxClients {
		// a monster firing
		numEnt := c.Game.Frames[c.Game.ValidSequence&protocol.UpdateMask].packetEntities.Count
		for j := range numEnt {
			ent := &c.Game.Frames[c.Game.ValidSequence&protocol.UpdateMask].packetEntities.Entities[j]
			if ent.Number == i {
				dl := allocLight(&c.Scene, -i)
				qmath.AngleVectors(ent.Angles, &forward, nil, nil)
				dl.Origin = qmath.MA(ent.Origin, 18, forward)
				dl.Radius = float32(200 + (sys.Rand() & 31))
				dl.MinLight = 32
				dl.Die = float32(c.Game.Time + 0.1)
				dl.Type = render.LightMuzzleFlash
				break
			}
		}
		return
	}

	if MuzzleFlash.Float() == 2 && i-1 == c.Game.viewPlayerNum {
		return
	}

	dl := allocLight(&c.Scene, -i)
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
	dl.Type = render.LightMuzzleFlash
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
	for range 32 {
		c.netMessage.ReadUint8()
	}
}

func (c *Client) showNetLine(x string) {
	if showNet.Float() == 2 {
		console.Printf("%3d:%s\n", c.netMessage.ReadPos-1, x)
	}
}

func (c *Client) parseServerMessage() {
	prevCmd := -1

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
	var i, j int
	for {
		if c.netMessage.BadRead {
			qerr.Errorf("bad server message (while parsing %d)", prevCmd)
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
			qerr.Errorf("illegible server message %d", svc)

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
			c.renderer.RecalcView = true // leave full screen intermission

		case protocol.SvcSetAngle:
			if c.Session.mvdPlayback {
				j = c.netMessage.ReadUint8()
				c.mvdFixAngle |= 1 << uint(j)
				if j != c.Camera.TrackNum() {
					for i = range 3 {
						c.readAngle()
					}
				}
			}
			if !c.Session.mvdPlayback || (c.Session.mvdPlayback && j == c.Camera.TrackNum()) {
				for i = range 3 {
					c.Game.viewAngles[i] = c.readAngle()
				}
				c.mouse.SetAngles(c.Game.viewAngles)
			}

		case protocol.SvcLightStyle:
			i = c.netMessage.ReadUint8()
			if uint(i) >= protocol.MaxLightStyles {
				qerr.Errorf("svc_lightstyle for a bad style number")
			}
			c.Scene.LightStyles[i].Map = qtext.Truncate(c.netMessage.ReadString(), protocol.MaxStyleString)
			c.Scene.LightStyles[i].Length = len(c.Scene.LightStyles[i].Map)

		case protocol.SvcSound:
			c.parseStartSoundPacket()

		case protocol.SvcStopSound:
			i = c.netMessage.ReadInt16()
			c.mixer.Stop(i>>3, i&7)

		case protocol.SvcUpdateFrags:
			c.StatusBarChanges++
			i = c.netMessage.ReadUint8()
			if uint(i) >= protocol.MaxClients {
				qerr.Errorf("svc_updatefrags for a bad player number")
			}
			c.Game.Players[i].Frags = c.netMessage.ReadInt16()

		case protocol.SvcUpdatePing:
			i = c.netMessage.ReadUint8()
			if uint(i) >= protocol.MaxClients {
				qerr.Errorf("svc_updateping for a bad player number")
			}
			c.Game.Players[i].Ping = c.netMessage.ReadInt16()

		case protocol.SvcUpdatePL:
			i = c.netMessage.ReadUint8()
			if uint(i) >= protocol.MaxClients {
				qerr.Errorf("svc_updatepl for a bad player number")
			}
			c.Game.Players[i].PacketLoss = byte(c.netMessage.ReadUint8())

		case protocol.SvcUpdateEnterTime:
			// time is sent over as seconds ago
			i = c.netMessage.ReadUint8()
			if uint(i) >= protocol.MaxClients {
				qerr.Errorf("svc_updateentertime for a bad player number")
			}
			now := c.Session.RealTime
			if c.Session.DemoPlayback {
				now = c.Session.DemoTime
			}
			c.Game.Players[i].EnterTime = float32(now - float64(c.netMessage.ReadFloat32()))

		case protocol.SvcSpawnBaseline:
			i = c.netMessage.ReadInt16()
			if i < 0 || i >= maxEntities {
				qerr.Errorf("svc_spawnbaseline for entity %d out of range", i)
			}
			c.parseBaseline(&c.entities[i].baseline)

		case protocol.SvcSpawnStatic:
			c.parseStatic()

		case protocol.SvcTempEntity:
			c.TempEntities.parse(&c.netMessage)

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
			c.renderer.RecalcView = true // go to full screen
			for i = 0; i < 3; i++ {
				c.Game.simOrigin[i] = c.readCoord()
			}
			for i = range 3 {
				c.Game.simAngles[i] = c.readAngle()
			}
			c.Game.SimVelocity = qmath.Vec3{}
			c.Triggers.exec("f_mapend")

		case protocol.SvcFinale:
			c.Game.Intermission = 2
			if c.Session.DemoPlayback {
				c.Game.CompletedTime = int(c.Session.DemoTime)
			} else {
				c.Game.CompletedTime = int(c.Session.RealTime)
			}
			c.Game.SoloCompletedTime = int(c.Game.ServerTime)
			c.renderer.RecalcView = true // go to full screen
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
			if c.Download.parse(&c.netMessage) {
				c.requestNextDownload()
			}

		case protocol.SvcPlayerInfo:
			c.parsePlayerInfo()

		case protocol.SvcNails:
			c.parseProjectiles(false)

		case protocol.SvcNails2:
			if !c.Session.mvdPlayback {
				qerr.Errorf("svc_nails2 outside MVD playback")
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
				qerr.Errorf("unexpected svcfte_modellistshort")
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
				qerr.Errorf("unexpected svcfte_lightstylecol")
			}
			i = c.netMessage.ReadUint8()
			if uint(i) >= protocol.MaxLightStyles {
				qerr.Errorf("svc_lightstyle for a bad style number")
			}
			c.netMessage.ReadUint8() // Discard the color
			c.Scene.LightStyles[i].Map = qtext.Truncate(c.netMessage.ReadString(), protocol.MaxStyleString)
			c.Scene.LightStyles[i].Length = len(c.Scene.LightStyles[i].Map)

		case protocol.SvcFTESpawnStatic2:
			if c.Session.Extensions&protocol.FTEXSpawnBaseline2 == 0 {
				qerr.Errorf("unexpected svcfte_spawnstatic2")
			}
			c.parseSpawnStatic2()

		case protocol.SvcFTESpawnBaseline2:
			if c.Session.Extensions&protocol.FTEXSpawnBaseline2 == 0 {
				qerr.Errorf("unexpected svcfte_spawnbaseline2")
			}
			c.parseSpawnBaseline2()

		case protocol.SvcFTEUpdateStatFloat:
			if c.Session.Extensions&protocol.FTEXCSQC == 0 {
				qerr.Errorf("unexpected svcfte_updatestatfloat")
			}
			i = c.netMessage.ReadUint8()
			f := c.netMessage.ReadFloat32()
			c.setStat(i, int(f))

		case protocol.SvcQizmoVoice:
			c.parseQizmoVoice()
		}

		// prevCmd is never updated and the error above always says -1

		if c.Session.demoRecording {
			if c.Session.demoMessage.Size == 0 {
				c.Session.demoMessage.Init(c.Session.demoMessageData[:])
				c.Session.demoMessage.Write(c.netMessage.Data[:8])
			}
			if svc == protocol.SvcDeltaPacketEntities {
				c.recorder.writeEntities()
			} else {
				c.Session.demoMessage.Write(c.netMessage.Data[msgSvcStart:c.netMessage.ReadPos])
			}
		}
	}

	if c.Session.demoRecording {
		if c.Session.demoMessage.Size != 0 {
			c.recorder.writeMessage(&c.Session.demoMessage)
		}
	}

	c.SetSolidEntities()
}
