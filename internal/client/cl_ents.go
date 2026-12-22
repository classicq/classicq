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
	"math"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/pmove"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/render"
	"github.com/classicq/classicq/internal/sys"
)

// entity effects
const (
	effectBrightField = 1
	effectMuzzleFlash = 2
	effectBrightLight = 4
	effectDimLight    = 8
	effectFlag1       = 16
	effectFlag2       = 32
	effectBlue        = 64
	effectRed         = 128
)

var nullEntityState protocol.EntityState
var nullCmd protocol.UserCmd // guaranteed to be zero

func IsDead(i int) bool {
	return i >= 41 && i <= 102
}

type predictedPlayer struct {
	flags       int
	active      bool
	origin      qmath.Vec3 // predicted origin
	predict     bool
	oldOrigin   qmath.Vec3
	oldAngles   qmath.Vec3
	oldVelocity qmath.Vec3
	oldState    *PlayerState
}

func (c *Client) initEntities() bool {
	c.modelNames = [numKnownModels]string{}
	c.modelNames[modelSpike] = "progs/spike.mdl"
	c.modelNames[ModelPlayer] = "progs/player.mdl"
	c.modelNames[modelFlag] = "progs/flag.mdl"
	c.modelNames[modelTFFlag] = "progs/tf_flag.mdl"
	c.modelNames[modelTFStan] = "progs/tf_stan.mdl"
	c.modelNames[modelExplod1] = "progs/s_explod.spr"
	c.modelNames[modelExplod2] = "progs/s_expl.spr"
	c.modelNames[ModelHPlayer] = "progs/h_player.mdl"
	c.modelNames[modelGib1] = "progs/gib1.mdl"
	c.modelNames[modelGib2] = "progs/gib2.mdl"
	c.modelNames[modelGib3] = "progs/gib3.mdl"
	c.modelNames[modelRocket] = "progs/missile.mdl"
	c.modelNames[modelGrenade] = "progs/grenade.mdl"
	c.modelNames[modelBubble] = "progs/s_bubble.spr"
	c.modelNames[modelVAxe] = "progs/v_axe.mdl"
	c.modelNames[modelVBio] = "progs/v_bio.mdl"
	c.modelNames[modelVGrap] = "progs/v_grap.mdl"
	c.modelNames[modelVKnife] = "progs/v_knife.mdl"
	c.modelNames[modelVKnife2] = "progs/v_knife2.mdl"
	c.modelNames[modelVMedi] = "progs/v_medi.mdl"
	c.modelNames[modelVSpan] = "progs/v_span.mdl"

	for i := 0; i < int(numKnownModels); i++ {
		if c.modelNames[i] == "" {
			sys.Fatalf("cl_modelnames[%d] not initialized", i)
		}
	}

	c.Scene.FirstPass = make([]render.Entity, 0, 64)
	c.Scene.Entities = make([]render.Entity, 0, 256)
	c.Scene.Alpha = make([]render.Entity, 0, 64)

	c.clearScene()

	return true
}

func (c *Client) shutdownEntities() {
	c.Scene.FirstPass = nil
	c.Scene.Entities = nil
	c.Scene.Alpha = nil
}

func (c *Client) clearScene() {
	c.Scene.FirstPass = c.Scene.FirstPass[:0]
	c.Scene.Entities = c.Scene.Entities[:0]
	c.Scene.Alpha = c.Scene.Alpha[:0]
}

func lightColor(f float32, def render.LightType, random bool) render.LightType {
	colors := [int(render.NumLightTypes) - 4]render.LightType{render.LightRed, render.LightBlue, render.LightRedBlue, render.LightGreen, render.LightWhite}

	switch {
	case int(f) == 1:
		return render.LightRed
	case int(f) == 2:
		return render.LightBlue
	case int(f) == 3:
		return render.LightRedBlue
	case int(f) == 4:
		return render.LightGreen
	case int(f) == 5:
		return render.LightWhite
	case int(f) == int(render.NumLightTypes)-3 && random:
		return colors[sys.Rand()%(int(render.NumLightTypes)-4)]
	}
	return def
}

func (c *Client) allocLight(key int) *render.Light {
	// first look for an exact key match
	if key != 0 {
		for i := 0; i < render.MaxLights; i++ {
			dl := &c.Scene.Lights[i]
			if dl.Key == key {
				*dl = render.Light{}
				dl.Key = key
				c.Scene.ActiveLights[i/32] |= 1 << uint(i%32)
				return dl
			}
		}
	}

	// then look for anything else
	for i := 0; i < render.MaxLights/32; i++ {
		if c.Scene.ActiveLights[i] != 0xffffffff {
			for j := 0; j < 32; j++ {
				if c.Scene.ActiveLights[i]&(1<<uint(j)) == 0 && i*32+j < render.MaxLights {
					dl := &c.Scene.Lights[i*32+j]
					*dl = render.Light{}
					dl.Key = key
					c.Scene.ActiveLights[i] |= 1 << uint(j)
					return dl
				}
			}
		}
	}

	dl := &c.Scene.Lights[0]
	*dl = render.Light{}
	dl.Key = key
	c.Scene.ActiveLights[0] |= 1
	return dl
}

func (c *Client) newLight(key int, origin qmath.Vec3, radius float32, time float32, kind int, bubble int) {
	dl := c.allocLight(key)
	dl.Origin = origin
	dl.Radius = radius
	dl.Die = float32(c.Game.Time + float64(time))
	dl.Type = kind
	dl.Bubble = bubble
}

func (c *Client) decayLights() {
	if c.Session.State < Active {
		return
	}

	for i := 0; i < render.MaxLights/32; i++ {
		if c.Scene.ActiveLights[i] != 0 {
			for j := 0; j < 32; j++ {
				if c.Scene.ActiveLights[i]&(1<<uint(j)) != 0 && i*32+j < render.MaxLights {
					dl := &c.Scene.Lights[i*32+j]
					dl.Radius = float32(float64(dl.Radius) - c.Session.FrameTime*float64(dl.Decay))
					if dl.Radius < 0 {
						dl.Radius = 0
					}
					if float64(dl.Die) < c.Game.Time || dl.Radius == 0 {
						c.Scene.ActiveLights[i] &^= 1 << uint(j)
						continue
					}
				}
			}
		}
	}
}

func (c *Client) setupPacketEntity(number int, state *protocol.EntityState, changed bool) {
	cent := &c.entities[number]

	if c.Game.oldValidSequence == 0 || c.Game.oldValidSequence != cent.sequence ||
		state.ModelIndex != cent.current.ModelIndex ||
		!qmath.L2Compare(state.Origin, cent.current.Origin, 200) {
		cent.startLerp = c.Game.Time
		cent.deltaLerp = -1
		cent.frameTime = -1
		cent.oldSequence = 0
		cent.flags = 0
	} else {
		cent.oldSequence = cent.sequence

		if state.Frame != cent.current.Frame {
			cent.frameTime = c.Game.Time
			cent.oldFrame = cent.current.Frame
		}

		if changed {
			if !(state.Origin == cent.current.Origin) || !(state.Angles == cent.current.Angles) {
				cent.oldOrigin = cent.current.Origin
				cent.oldAngles = cent.current.Angles
				if c.Session.mvdPlayback {
					cent.deltaLerp = float64(c.nextDemoTime - c.oldDemoTime)
					cent.startLerp = c.Session.DemoTime
				} else {
					cent.deltaLerp = c.Game.Time - cent.startLerp
					cent.startLerp = c.Game.Time
				}
			}
		}
	}

	cent.current = *state
	cent.sequence = c.Game.ValidSequence
}

// Can go from either a baseline or a previous packet_entity
func (c *Client) parseDelta(from, to *protocol.EntityState, bits int) {
	var morebits uint16

	// set everything to the state we are delta'ing from
	*to = *from

	to.Number = bits & 511
	bits &^= 511

	if bits&protocol.UMoreBits != 0 { // read in the low order bits
		i := c.netMessage.ReadUint8()
		bits |= i
	}

	if bits&protocol.FTEUEvenMore != 0 {
		morebits = uint16(c.netMessage.ReadUint8())
		if morebits&protocol.FTEU2YetMore != 0 {
			morebits |= uint16(c.netMessage.ReadUint8() << 8)
		}
		if morebits&(protocol.FTEU2Unused1|protocol.FTEU2DrawFlags|protocol.FTEU2AbsLight|protocol.FTEU2DPFlags|protocol.FTEU2TagInfo|protocol.FTEU2Light|protocol.FTEU2Effect16|protocol.FTEU2FarMore) != 0 {
			qerr.Errorf("Unsupported FTE delta morebits 0x%02x\n", morebits)
		}
	} else {
		morebits = 0
	}

	if morebits&protocol.FTEU2EntityDbl != 0 {
		if c.Session.Extensions&protocol.FTEXEntityDbl == 0 {
			qerr.Errorf("Got unexpected FTE_U2_ENTITYDBL")
		}
		to.Number += 512
	}

	if morebits&protocol.FTEU2EntityDbl2 != 0 {
		if c.Session.Extensions&protocol.FTEXEntityDbl2 == 0 {
			qerr.Errorf("Got unexpected FTE_U2_ENTITYDBL2")
		}
		to.Number += 1024
	}

	to.Flags = bits

	if bits&protocol.UModel != 0 {
		to.ModelIndex = c.netMessage.ReadUint8()
	}

	if morebits&protocol.FTEU2ModelDbl != 0 {
		if c.Session.Extensions&protocol.FTEXModelDouble == 0 {
			qerr.Errorf("Got unexpected FTE_U2_MODELDBL bit")
		}
		if bits&protocol.UModel != 0 {
			to.ModelIndex += 256
		} else {
			to.ModelIndex = c.netMessage.ReadInt16()
		}
	}

	if bits&protocol.UFrame != 0 {
		to.Frame = c.netMessage.ReadUint8()
	}

	if bits&protocol.UColormap != 0 {
		to.Colormap = c.netMessage.ReadUint8()
	}

	if bits&protocol.USkin != 0 {
		to.SkinNum = c.netMessage.ReadUint8()
	}

	if bits&protocol.UEffects != 0 {
		to.Effects = c.netMessage.ReadUint8()
	}

	if bits&protocol.UOrigin1 != 0 {
		to.Origin[0] = c.readCoord()
	}

	if bits&protocol.UAngle1 != 0 {
		to.Angles[0] = c.readAngle()
	}

	if bits&protocol.UOrigin2 != 0 {
		to.Origin[1] = c.readCoord()
	}

	if bits&protocol.UAngle2 != 0 {
		to.Angles[1] = c.readAngle()
	}

	if bits&protocol.UOrigin3 != 0 {
		to.Origin[2] = c.readCoord()
	}

	if bits&protocol.UAngle3 != 0 {
		to.Angles[2] = c.readAngle()
	}

	if bits&protocol.USolid != 0 {
		// FIXME
	}

	if morebits&protocol.FTEU2Scale != 0 {
		if c.Session.Extensions&protocol.FTEXScale == 0 {
			qerr.Errorf("Got unexpected FTE_U2_SCALE")
		}
		c.netMessage.ReadUint8()
	}

	if morebits&protocol.FTEU2Trans != 0 {
		if c.Session.Extensions&protocol.FTEXTrans == 0 {
			qerr.Errorf("Got unexpected FTE_U2_TRANS")
		}
		c.netMessage.ReadUint8()
	}

	if morebits&protocol.FTEU2Fatness != 0 {
		if c.Session.Extensions&protocol.FTEXFatness == 0 {
			qerr.Errorf("Got unexpected FTE_U2_FATNESS")
		}
		c.netMessage.ReadUint8()
	}

	if morebits&protocol.FTEU2ColourMod != 0 {
		if c.Session.Extensions&protocol.FTEXColourMod == 0 {
			qerr.Errorf("Got unexpected FTE_U2_COLOURMOD")
		}
		c.netMessage.ReadUint8()
		c.netMessage.ReadUint8()
		c.netMessage.ReadUint8()
	}

	if to.ModelIndex >= protocol.MaxModels {
		qerr.Errorf("Model index %d out of range", to.ModelIndex)
	}
}

func (c *Client) flushEntityPacket() {
	var olde, newe protocol.EntityState

	console.DPrintf("FlushEntityPacket\n")

	c.Game.Frames[c.Session.NetChan.IncomingSequence&protocol.UpdateMask].invalid = true

	// read it all, but ignore it
	for {
		word := int(uint16(c.netMessage.ReadInt16()))
		if c.netMessage.BadRead { // something didn't parse right...
			qerr.Errorf("msg_badread in packetentities")
			return
		}

		if word == 0 {
			break // done
		}

		c.parseDelta(&olde, &newe, word)
	}
}

// An svc_packetentities has just been parsed, deal with the rest of the data stream.
func (c *Client) parsePacketEntities(delta bool) {
	var oldp *protocol.PacketEntities
	var dummy protocol.PacketEntities
	var full bool

	newpacket := c.Session.NetChan.IncomingSequence & protocol.UpdateMask
	newp := &c.Game.Frames[newpacket].packetEntities
	c.Game.Frames[newpacket].invalid = false

	if delta {
		from := byte(c.netMessage.ReadUint8())

		oldpacket := c.Game.Frames[newpacket].deltaSequence
		if c.Session.mvdPlayback {
			oldpacket = c.Session.NetChan.IncomingSequence - 1
			from = byte(oldpacket)
		}

		if c.Session.NetChan.OutgoingSequence-c.Session.NetChan.IncomingSequence >= protocol.UpdateBackup-1 {
			// there are no valid frames left, so drop it
			c.flushEntityPacket()
			c.Game.ValidSequence = 0
			return
		}

		if int(from&protocol.UpdateMask) != oldpacket&protocol.UpdateMask {
			console.DPrintf("WARNING: from mismatch\n")
			c.flushEntityPacket()
			c.Game.ValidSequence = 0
			return
		}

		if c.Session.NetChan.OutgoingSequence-oldpacket >= protocol.UpdateBackup-1 {
			// we can't use this, it is too old
			c.flushEntityPacket()
			// don't clear cl.validsequence, so that frames can still be rendered;
			// it is possible that a fresh packet will be received before
			// (outgoing_sequence - incoming_sequence) exceeds UPDATE_BACKUP - 1
			return
		}

		oldp = &c.Game.Frames[oldpacket&protocol.UpdateMask].packetEntities
		full = false
	} else {
		// this is a full update that we can start delta compressing from now
		oldp = &dummy
		dummy.Count = 0
		full = true
	}

	c.Game.oldValidSequence = c.Game.ValidSequence
	c.Game.ValidSequence = c.Session.NetChan.IncomingSequence
	deltasequence := uint32(c.Game.ValidSequence)

	oldindex := 0
	newindex := 0
	newp.Count = 0

	tooMany := func() bool {
		return newindex >= protocol.MaxMVDPacketEntities || (newindex >= protocol.MaxPacketEntities && !c.Session.mvdPlayback)
	}

	for {
		word := int(uint16(c.netMessage.ReadInt16()))
		if c.netMessage.BadRead {
			// something didn't parse right...
			qerr.Errorf("msg_badread in packetentities")
			return
		}

		if word == 0 {
			for oldindex < oldp.Count {
				// copy all the rest of the entities from the old packet
				if tooMany() {
					qerr.Errorf("CL_ParsePacketEntities: newindex == MAX_PACKET_ENTITIES")
				}
				newp.Entities[newindex] = oldp.Entities[oldindex]
				c.setupPacketEntity(newp.Entities[newindex].Number, &newp.Entities[newindex], false)
				newindex++
				oldindex++
			}
			break
		}

		newnum := word & 511
		oldnum := 9999
		if oldindex < oldp.Count {
			oldnum = oldp.Entities[oldindex].Number
		}

		for newnum > oldnum {
			if full {
				console.Printf("WARNING: oldcopy on full update")
				c.flushEntityPacket()
				c.Game.ValidSequence = 0 // can't render a frame
				return
			}

			// copy one of the old entities over to the new packet unchanged
			if tooMany() {
				qerr.Errorf("CL_ParsePacketEntities: newindex == MAX_PACKET_ENTITIES")
			}
			newp.Entities[newindex] = oldp.Entities[oldindex]
			c.setupPacketEntity(oldnum, &newp.Entities[newindex], word > 511)
			newindex++
			oldindex++
			oldnum = 9999
			if oldindex < oldp.Count {
				oldnum = oldp.Entities[oldindex].Number
			}
		}

		if newnum < oldnum {
			// new from baseline
			if word&protocol.URemove != 0 {
				if full {
					console.Printf("WARNING: U_REMOVE on full update\n")
					c.flushEntityPacket()
					c.Game.ValidSequence = 0 // can't render a frame
					return
				}
				continue
			}

			if tooMany() {
				qerr.Errorf("CL_ParsePacketEntities: newindex == MAX_PACKET_ENTITIES")
			}
			c.parseDelta(&c.entities[newnum].baseline, &newp.Entities[newindex], word)
			c.setupPacketEntity(newnum, &newp.Entities[newindex], word > 511)
			newindex++
			continue
		}

		if newnum == oldnum {
			// delta from previous
			if full {
				c.Game.ValidSequence = 0
				deltasequence = 0
				console.Printf("WARNING: delta on full update")
			}
			if word&protocol.URemove != 0 {
				oldindex++
				continue
			}
			c.parseDelta(&oldp.Entities[oldindex], &newp.Entities[newindex], word)
			c.setupPacketEntity(newnum, &newp.Entities[newindex], word > 511)
			newindex++
			oldindex++
		}
	}

	newp.Count = newindex

	if noDelta.Float() != 0 {
		deltasequence = 0
	}
	if c.Session.Conn != nil {
		if deltasequence != 0 {
			NetQW_SetDeltaPoint(c.Session.Conn, int(deltasequence))
		} else {
			NetQW_SetDeltaPoint(c.Session.Conn, -1)
		}
	}

	if c.Session.State == onServer { // we can now render a frame
		c.makeActive()
	}
}

func (c *Client) linkPacketEntities() {
	var ent render.Entity

	pack := &c.Game.Frames[c.Game.ValidSequence&protocol.UpdateMask].packetEntities

	autorotate := float32(qmath.AngleMod(100 * c.Game.Time))

	for pnum := 0; pnum < pack.Count; pnum++ {
		state := &pack.Entities[pnum]
		cent := &c.entities[state.Number]

		// control powerup glow for bots
		if state.ModelIndex != c.ModelIndices[ModelPlayer] || PowerupGlow.Float() != 0 {
			flicker := 0
			if lightFlicker.Float() != 0 {
				flicker = sys.Rand() & 31
			}
			// spawn light flashes, even ones coming from invisible objects
			if state.Effects&(effectBlue|effectRed) == (effectBlue | effectRed) {
				c.newLight(state.Number, state.Origin, float32(200+flicker), 0.1, int(render.LightRedBlue), 0)
			} else if state.Effects&effectBlue != 0 {
				c.newLight(state.Number, state.Origin, float32(200+flicker), 0.1, int(render.LightBlue), 0)
			} else if state.Effects&effectRed != 0 {
				c.newLight(state.Number, state.Origin, float32(200+flicker), 0.1, int(render.LightRed), 0)
			} else if state.Effects&effectBrightLight != 0 {
				tmp := state.Origin
				tmp[2] += 16
				c.newLight(state.Number, tmp, float32(400+flicker), 0.1, int(render.LightDefault), 0)
			} else if state.Effects&effectDimLight != 0 {
				var dimlightcolor render.LightType
				if c.Game.TeamFortress && (state.ModelIndex == c.ModelIndices[modelTFFlag] || state.ModelIndex == c.ModelIndices[modelTFStan]) {
					dimlightcolor = lightColor(flagColor.Float(), render.LightDefault, false)
				} else if state.ModelIndex == c.ModelIndices[modelFlag] {
					dimlightcolor = lightColor(flagColor.Float(), render.LightDefault, false)
				} else {
					dimlightcolor = render.LightDefault
				}
				c.newLight(state.Number, state.Origin, float32(200+flicker), 0.1, int(dimlightcolor), 0)
			}
		}

		if state.ModelIndex == 0 { // if set to invisible, skip
			continue
		}

		if state.ModelIndex == c.ModelIndices[ModelPlayer] {
			i := state.Frame
			if DeadBodyFilter.Float() == 2 {
				if IsDead(i) {
					continue
				}
			} else if DeadBodyFilter.Float() != 0 {
				if i == 49 || i == 60 || i == 69 || i == 84 || i == 93 || i == 102 {
					continue
				}
			}
		}

		if GibFilter.Float() != 0 && (state.ModelIndex == c.ModelIndices[ModelHPlayer] ||
			state.ModelIndex == c.ModelIndices[modelGib1] || state.ModelIndex == c.ModelIndices[modelGib2] || state.ModelIndex == c.ModelIndices[modelGib3]) {
			continue
		}

		var mod *model.Model
		if state.ModelIndex < 0 || state.ModelIndex >= protocol.MaxModels {
			qerr.Errorf("CL_LinkPacketEntities: bad modelindex")
		}
		if mod = c.Game.Models[state.ModelIndex]; mod == nil {
			qerr.Errorf("CL_LinkPacketEntities: bad modelindex")
		}

		ent.Model = mod
		if state.ModelIndex == c.ModelIndices[modelRocket] {
			if RocketToGrenade.Float() != 0 && c.ModelIndices[modelGrenade] != -1 {
				ent.Model = c.Game.Models[c.ModelIndices[modelGrenade]]
			}
		}
		ent.SkinNum = state.SkinNum

		ent.Frame = state.Frame
		if cent.frameTime >= 0 && cent.frameTime <= c.Game.Time {
			ent.OldFrame = cent.oldFrame
			ent.FrameLerp = float32((c.Game.Time - cent.frameTime) * 10)
		} else {
			ent.OldFrame = ent.Frame
			ent.FrameLerp = -1
		}

		// The skin system works differently these days, so entity colour
		// maps aren't supported anymore.
		if state.Colormap >= 1 && state.Colormap <= protocol.MaxClients && ent.Model.Hint == model.HintPlayer {
			ent.Skin = &c.Game.Players[state.Colormap-1].PlayerSkin
		} else {
			ent.Skin = nil
		}

		var lerp float32
		if (noLerp.Float() != 0 && !c.Session.mvdPlayback) || cent.deltaLerp <= 0 {
			lerp = -1
			ent.Origin = cent.current.Origin
		} else {
			time := c.Game.Time
			if c.Session.mvdPlayback {
				time = c.Session.DemoTime
			}
			lerp = float32((time - cent.startLerp) / cent.deltaLerp)
			lerp = min(lerp, 1)
			ent.Origin = qmath.Lerp(cent.oldOrigin, lerp, cent.current.Origin)
		}

		if ent.Model.Flags&model.FlagRotate != 0 {
			ent.Angles[0] = 0
			ent.Angles[2] = 0
			ent.Angles[1] = autorotate
			if modelBobbing.Float() != 0 {
				ent.Origin[2] = float32(float64(ent.Origin[2]) + math.Sin(float64(autorotate/90)*math.Pi)*5 + 5)
			}
		} else {
			if lerp != -1 {
				ent.Angles = qmath.AngleLerp(cent.oldAngles, lerp, cent.current.Angles)
			} else {
				ent.Angles = cent.current.Angles
			}
		}

		if c.renderer.QMBLoaded {
			if state.ModelIndex == c.ModelIndices[modelExplod1] || state.ModelIndex == c.ModelIndices[modelExplod2] {
				if render.PartInferno.Float() != 0 {
					c.renderer.InfernoFlame(c.Game.Time, c.Session.FrameTime, ent.Origin)
					continue
				}
			}

			if state.ModelIndex == c.ModelIndices[modelBubble] {
				c.renderer.StaticBubble(c.Game.Time, &ent)
				continue
			}
		}

		// add trails
		if mod.Flags&^model.FlagRotate != 0 {
			var oldOrigin qmath.Vec3
			if cent.flags&entityTrailDrawn == 0 || !qmath.L2Compare(cent.trailOrigin, ent.Origin, 140) {
				oldOrigin = ent.Origin // not present last frame or too far away
				cent.flags |= entityTrailDrawn
			} else {
				oldOrigin = cent.trailOrigin
			}

			if mod.Flags&model.FlagRocket != 0 {
				if RocketTrail.Float() != 0 {
					switch RocketTrail.Float() {
					case 2:
						c.renderer.ParticleTrail(c.Game.Time, oldOrigin, ent.Origin, &cent.trailOrigin, render.TrailGrenade)
					case 4:
						c.renderer.ParticleTrail(c.Game.Time, oldOrigin, ent.Origin, &cent.trailOrigin, render.TrailBlood)
					case 5:
						c.renderer.ParticleTrail(c.Game.Time, oldOrigin, ent.Origin, &cent.trailOrigin, render.TrailBigBlood)
					case 6:
						c.renderer.ParticleTrail(c.Game.Time, oldOrigin, ent.Origin, &cent.trailOrigin, render.TrailTracer1)
					case 7:
						c.renderer.ParticleTrail(c.Game.Time, oldOrigin, ent.Origin, &cent.trailOrigin, render.TrailTracer2)
					case 8:
						c.renderer.ParticleTrail(c.Game.Time, oldOrigin, ent.Origin, &cent.trailOrigin, render.TrailVoor)
					case 3:
						c.renderer.ParticleTrail(c.Game.Time, oldOrigin, ent.Origin, &cent.trailOrigin, render.TrailAltRocket)
					default:
						c.renderer.ParticleTrail(c.Game.Time, oldOrigin, ent.Origin, &cent.trailOrigin, render.TrailRocket)
					}
				} else {
					cent.trailOrigin = ent.Origin
				}

				if RocketLight.Float() != 0 {
					rocketlightcolor := lightColor(rocketLightColor.Float(), render.LightRocket, false)
					rocketlightsize := int(100 * (1 + qtext.Bound(float32(0), RocketLight.Float(), float32(1))))
					c.newLight(state.Number, ent.Origin, float32(rocketlightsize), 0.1, int(rocketlightcolor), 1)
				}
			} else if mod.Flags&model.FlagGrenade != 0 {
				if grenadeTrail.Float() != 0 {
					c.renderer.ParticleTrail(c.Game.Time, oldOrigin, ent.Origin, &cent.trailOrigin, render.TrailGrenade)
				} else {
					cent.trailOrigin = ent.Origin
				}
			} else if mod.Flags&model.FlagGib != 0 {
				c.renderer.ParticleTrail(c.Game.Time, oldOrigin, ent.Origin, &cent.trailOrigin, render.TrailBlood)
			} else if mod.Flags&model.FlagZomGib != 0 {
				c.renderer.ParticleTrail(c.Game.Time, oldOrigin, ent.Origin, &cent.trailOrigin, render.TrailBigBlood)
			} else if mod.Flags&model.FlagTracer != 0 {
				c.renderer.ParticleTrail(c.Game.Time, oldOrigin, ent.Origin, &cent.trailOrigin, render.TrailTracer1)
			} else if mod.Flags&model.FlagTracer2 != 0 {
				c.renderer.ParticleTrail(c.Game.Time, oldOrigin, ent.Origin, &cent.trailOrigin, render.TrailTracer2)
			} else if mod.Flags&model.FlagTracer3 != 0 {
				c.renderer.ParticleTrail(c.Game.Time, oldOrigin, ent.Origin, &cent.trailOrigin, render.TrailVoor)
			}
		}

		cent.lerpOrigin = ent.Origin
		c.Scene.Add(&ent)
	}
}

type projectile struct {
	modelIndex int
	origin     qmath.Vec3
	angles     qmath.Vec3
	num        int
}

func (c *Client) clearProjectiles() {
	if c.Session.mvdPlayback {
		if c.projectilesParseCount == c.Game.ParseCount {
			return
		}
		c.projectilesParseCount = c.Game.ParseCount

		c.Game.projectileLerps = [maxProjectiles]projectileLerp{}
		c.numOldProjectiles = c.numProjectiles
		c.oldProjectiles = c.projectiles
	}

	c.numProjectiles = 0
}

// Nails are passed as efficient temporary entities
func (c *Client) parseProjectiles(indexed bool) {
	var bits [6]int

	count := c.netMessage.ReadUint8()

	for i := 0; i < count; i++ {
		num := 0
		if indexed {
			num = c.netMessage.ReadUint8()
		}

		for j := 0; j < 6; j++ {
			bits[j] = c.netMessage.ReadUint8()
		}

		if c.numProjectiles == maxProjectiles {
			continue
		}

		pr := &c.projectiles[c.numProjectiles]
		lerp := &c.Game.projectileLerps[c.numProjectiles]
		c.numProjectiles++

		pr.modelIndex = c.ModelIndices[modelSpike]
		pr.origin[0] = float32(((bits[0] + ((bits[1] & 15) << 8)) << 1) - 4096)
		pr.origin[1] = float32((((bits[1] >> 4) + (bits[2] << 4)) << 1) - 4096)
		pr.origin[2] = float32(((bits[3] + ((bits[4] & 15) << 8)) << 1) - 4096)
		pr.angles[0] = float32(360 * (bits[4] >> 4) / 16)
		pr.angles[1] = float32(360 * bits[5] / 256)

		pr.num = num
		if pr.num == 0 {
			continue
		}

		for j := 0; j < c.numOldProjectiles; j++ {
			if c.oldProjectiles[j].num == num {
				lerp.interpolate = true
				lerp.oldIndex = j
				lerp.origin = pr.origin
				break
			}
		}
	}
}

func (c *Client) linkProjectiles() {
	var ent render.Entity

	for i := 0; i < c.numProjectiles; i++ {
		pr := &c.projectiles[i]
		if pr.modelIndex < 1 {
			continue
		}
		ent.Model = c.Game.Models[pr.modelIndex]
		ent.Origin = pr.origin
		ent.Angles = pr.angles
		c.Scene.Add(&ent)
	}
}

func (c *Client) setupPlayerEntity(num int, state *PlayerState) {
	cent := &c.entities[num]

	if c.Game.oldParseCount == 0 || c.Game.oldParseCount != cent.sequence ||
		state.ModelIndex != cent.current.ModelIndex ||
		!qmath.L2Compare(state.Origin, cent.current.Origin, 200) {
		cent.startLerp = c.Game.Time
		cent.deltaLerp = -1
		cent.frameTime = -1
	} else {
		if state.Frame != cent.current.Frame {
			cent.frameTime = c.Game.Time
			cent.oldFrame = cent.current.Frame
		}

		if !(state.Origin == cent.current.Origin) || !(state.viewAngles == cent.current.Angles) {
			cent.oldOrigin = cent.current.Origin
			cent.oldAngles = cent.current.Angles
			if c.Session.mvdPlayback {
				cent.deltaLerp = float64(c.nextDemoTime - c.oldDemoTime)
				cent.startLerp = c.Session.DemoTime
			} else {
				cent.deltaLerp = c.Game.Time - cent.startLerp
				cent.startLerp = c.Game.Time
			}
		}
	}

	cent.current.Origin = state.Origin
	cent.current.Angles = state.viewAngles
	cent.current.Frame = state.Frame
	cent.sequence = state.MessageNum
	cent.current.ModelIndex = state.ModelIndex
}

func (c *Client) parsePlayerInfo() {
	var dummy PlayerState

	num := c.netMessage.ReadUint8()
	if num >= protocol.MaxClients {
		qerr.Errorf("CL_ParsePlayerinfo: num >= MAX_CLIENTS")
	}

	info := &c.Game.Players[num]
	state := &c.Game.Frames[c.parseCountMod].Players[num]
	cent := &c.entities[num+1]

	if c.Session.mvdPlayback {
		var prevstate *PlayerState
		if c.Game.ParseCount == 0 || cent.sequence > c.Game.ParseCount || c.Game.ParseCount-cent.sequence >= protocol.UpdateBackup-1 {
			prevstate = &dummy
		} else {
			prevstate = &c.Game.Frames[cent.sequence&protocol.UpdateMask].Players[num]
		}

		*state = *prevstate

		if c.Session.findTrack && info.stats[protocol.StatHealth] > 0 {
			c.AutoCam = CamTrack
			c.camLock(num)
			c.idealTrack = num
			c.Session.findTrack = false
		}

		flags := c.netMessage.ReadInt16()
		state.flags = mvdTranslateFlags(flags)

		state.MessageNum = c.Game.ParseCount
		state.command.Msec = 0

		state.Frame = c.netMessage.ReadUint8()

		state.stateTime = c.parseCountTime
		state.command.Msec = 0

		for i := 0; i < 3; i++ {
			if flags&(protocol.DFOrigin<<uint(i)) != 0 {
				state.Origin[i] = c.readCoord()
			}
		}

		for i := 0; i < 3; i++ {
			if flags&(protocol.DFAngles<<uint(i)) != 0 {
				state.command.Angles[i] = c.netMessage.ReadAngle16()
			}
		}

		if flags&protocol.DFModel != 0 {
			state.ModelIndex = c.netMessage.ReadUint8()
		}

		if flags&protocol.DFSkinNum != 0 {
			state.skinNum = c.netMessage.ReadUint8()
		}

		if flags&protocol.DFEffects != 0 {
			state.effects = c.netMessage.ReadUint8()
		}

		if flags&protocol.DFWeaponFrame != 0 {
			state.weaponFrame = c.netMessage.ReadUint8()
		}
	} else {
		flags := int(uint16(c.netMessage.ReadInt16()))
		if c.Session.Extensions&protocol.FTEXTrans != 0 && flags&protocol.PFExtraPFS != 0 {
			flags |= c.netMessage.ReadUint8() << 16
		}
		state.flags = flags

		state.MessageNum = c.Game.ParseCount
		state.Origin[0] = c.readCoord()
		state.Origin[1] = c.readCoord()
		state.Origin[2] = c.readCoord()

		state.Frame = c.netMessage.ReadUint8()

		// the other player's last move was likely some time before the
		// packet was sent out, so accurately track the exact time it was
		// valid at
		if flags&protocol.PFMsec != 0 {
			msec := c.netMessage.ReadUint8()
			state.stateTime = c.parseCountTime - float64(msec)*0.001
		} else {
			state.stateTime = c.parseCountTime
		}

		if flags&protocol.PFCommand != 0 {
			c.netMessage.ReadDeltaUserCmd(&nullCmd, &state.command, c.Game.protoVersion)
		}

		for i := 0; i < 3; i++ {
			if flags&(protocol.PFVelocity1<<uint(i)) != 0 {
				state.Velocity[i] = float32(c.netMessage.ReadInt16())
			} else {
				state.Velocity[i] = 0
			}
		}

		if flags&protocol.PFModel != 0 {
			state.ModelIndex = c.netMessage.ReadUint8()
		} else {
			state.ModelIndex = c.ModelIndices[ModelPlayer]
		}

		if flags&protocol.PFSkinNum != 0 {
			state.skinNum = c.netMessage.ReadUint8()
		} else {
			state.skinNum = 0
		}

		if flags&protocol.PFEffects != 0 {
			state.effects = c.netMessage.ReadUint8()
		} else {
			state.effects = 0
		}

		if flags&protocol.PFWeaponFrame != 0 {
			state.weaponFrame = c.netMessage.ReadUint8()
		} else {
			state.weaponFrame = 0
		}

		if c.Session.Extensions&protocol.FTEXTrans != 0 && flags&protocol.PFTransZ != 0 {
			c.netMessage.ReadUint8()
		}

		guessMoveType := true
		if c.Game.zExt&protocol.ZExtPMType != 0 {
			guessMoveType = false
			moveCode := (flags >> protocol.PFPMCShift) & protocol.PFPMCMask
			if moveCode == protocol.PMCNormal || moveCode == protocol.PMCNormalJumpHeld {
				if flags&protocol.PFDead != 0 {
					state.moveType = int(pmove.Dead)
				} else {
					state.moveType = int(pmove.Normal)
					state.jumpHeld = moveCode == protocol.PMCNormalJumpHeld
				}
			} else if moveCode == protocol.PMCOldSpectator {
				state.moveType = int(pmove.OldSpectator)
			} else if c.Game.zExt&protocol.ZExtPMTypeNew != 0 && moveCode == protocol.PMCSpectator {
				state.moveType = int(pmove.Spectator)
			} else if c.Game.zExt&protocol.ZExtPMTypeNew != 0 && moveCode == protocol.PMCFly {
				state.moveType = int(pmove.Fly)
			} else {
				// future extension?
				guessMoveType = true
			}
		}
		if guessMoveType {
			if c.Game.Players[num].Spectator != 0 {
				state.moveType = int(pmove.OldSpectator)
			} else if flags&protocol.PFDead != 0 {
				state.moveType = int(pmove.Dead)
			} else {
				state.moveType = int(pmove.Normal)
			}
		}
	}

	state.viewAngles = state.command.Angles

	c.watchPlayerInfo(&c.oldPlayerStates[num], state, info)

	c.oldPlayerStates[num] = *state

	c.setupPlayerEntity(num+1, state)
}

// Called when the CTF flags are set
func (c *Client) addFlagModels(ent *render.Entity, team int) {
	var forward, right qmath.Vec3
	var newent render.Entity

	if c.ModelIndices[modelFlag] == -1 {
		return
	}

	var f float32 = 14
	if ent.Frame >= 29 && ent.Frame <= 40 {
		if ent.Frame >= 29 && ent.Frame <= 34 { // axpain
			switch ent.Frame {
			case 29:
				f = f + 2
			case 30:
				f = f + 8
			case 31:
				f = f + 12
			case 32:
				f = f + 11
			case 33:
				f = f + 10
			case 34:
				f = f + 4
			}
		} else if ent.Frame >= 35 && ent.Frame <= 40 { // pain
			switch ent.Frame {
			case 35:
				f = f + 2
			case 36:
				f = f + 10
			case 37:
				f = f + 10
			case 38:
				f = f + 8
			case 39:
				f = f + 4
			case 40:
				f = f + 2
			}
		}
	} else if ent.Frame >= 103 && ent.Frame <= 118 {
		if ent.Frame >= 103 && ent.Frame <= 104 {
			f = f + 6 // nailattack
		} else if ent.Frame >= 105 && ent.Frame <= 106 {
			f = f + 6 // light
		} else if ent.Frame >= 107 && ent.Frame <= 112 {
			f = f + 7 // rocketattack
		} else if ent.Frame >= 112 && ent.Frame <= 118 {
			f = f + 7 // shotattack
		}
	}

	newent.Model = c.Game.Models[c.ModelIndices[modelFlag]]
	newent.SkinNum = team

	qmath.AngleVectors(ent.Angles, &forward, &right, nil)
	forward[2] = -forward[2] // reverse z component
	for i := 0; i < 3; i++ {
		newent.Origin[i] = ent.Origin[i] - f*forward[i] + 22*right[i]
	}
	newent.Origin[2] -= 16

	newent.Angles = ent.Angles
	newent.Angles[2] -= 45

	c.Scene.Add(&newent)
}

// Create visible entities in the correct position for all current players
func (c *Client) linkPlayers() {
	var ent render.Entity
	var exact PlayerState

	playertime := c.Session.RealTime - float64(c.Session.latency) + 0.02
	if playertime > c.Session.RealTime {
		playertime = c.Session.RealTime
	}

	frame := &c.Game.Frames[c.Game.ParseCount&protocol.UpdateMask]

	for j := 0; j < protocol.MaxClients; j++ {
		info := &c.Game.Players[j]
		state := &frame.Players[j]
		cent := &c.entities[j+1]

		if state.MessageNum != c.Game.ParseCount {
			continue // not present this frame
		}

		// spawn light flashes, even ones coming from invisible objects
		if PowerupGlow.Float() != 0 && !(PowerupGlow.Float() == 2 && j == c.Game.viewPlayerNum) {
			org := state.Origin
			if j == c.Game.PlayerNum {
				org = c.Game.simOrigin
			}
			flicker := 0
			if lightFlicker.Float() != 0 {
				flicker = sys.Rand() & 31
			}
			if state.effects&(effectBlue|effectRed) == (effectBlue | effectRed) {
				c.newLight(j+1, org, float32(200+flicker), 0.1, int(render.LightRedBlue), 0)
			} else if state.effects&effectBlue != 0 {
				c.newLight(j+1, org, float32(200+flicker), 0.1, int(render.LightBlue), 0)
			} else if state.effects&effectRed != 0 {
				c.newLight(j+1, org, float32(200+flicker), 0.1, int(render.LightRed), 0)
			} else if state.effects&effectBrightLight != 0 {
				tmp := org
				tmp[2] += 16
				c.newLight(j+1, tmp, float32(400+flicker), 0.1, int(render.LightDefault), 0)
			} else if state.effects&effectDimLight != 0 {
				var dimlightcolor render.LightType
				if c.Game.TeamFortress {
					dimlightcolor = lightColor(flagColor.Float(), render.LightDefault, false)
				} else if state.effects&(effectFlag1|effectFlag2) != 0 {
					dimlightcolor = lightColor(flagColor.Float(), render.LightDefault, false)
				} else {
					dimlightcolor = render.LightDefault
				}
				c.newLight(j+1, org, float32(200+flicker), 0.1, int(dimlightcolor), 0)
			}
		}

		// the player object never gets added
		if j == c.Game.PlayerNum || !c.camDrawPlayer(j) {
			continue
		}

		if state.ModelIndex == 0 {
			continue
		}

		if state.ModelIndex == c.ModelIndices[ModelPlayer] {
			i := state.Frame
			if DeadBodyFilter.Float() == 2 {
				if IsDead(i) {
					continue
				}
			} else if DeadBodyFilter.Float() != 0 {
				if i == 49 || i == 60 || i == 69 || i == 84 || i == 93 || i == 102 {
					continue
				}
			}
		}

		if ent.Model = c.Game.Models[state.ModelIndex]; ent.Model == nil {
			qerr.Errorf("CL_LinkPlayers: bad modelindex")
		}
		ent.SkinNum = state.skinNum
		if state.ModelIndex == c.ModelIndices[ModelPlayer] {
			ent.Skin = &info.PlayerSkin
		} else {
			ent.Skin = nil
		}

		ent.Frame = state.Frame
		if cent.frameTime >= 0 && cent.frameTime <= c.Game.Time {
			ent.OldFrame = cent.oldFrame
			ent.FrameLerp = float32((c.Game.Time - cent.frameTime) * 10)
		} else {
			ent.OldFrame = ent.Frame
			ent.FrameLerp = -1
		}

		// angles
		ent.Angles[qmath.Pitch] = -state.viewAngles[qmath.Pitch] / 3
		ent.Angles[qmath.Yaw] = state.viewAngles[qmath.Yaw]
		ent.Angles[qmath.Roll] = 0
		ent.Angles[qmath.Roll] = 4 * calcRoll(ent.Angles, state.Velocity)

		// only predict half the move to minimize overruns
		msec := int(500 * (playertime - state.stateTime))
		if msec <= 0 || predictPlayers.Float() == 0 || c.Session.mvdPlayback {
			ent.Origin = state.Origin
		} else {
			// predict players movement
			if msec > 255 {
				msec = 255
			}
			state.command.Msec = byte(msec)

			oldphysent := c.moveState.NumPhysEnts
			c.setSolidPlayers(j)
			c.predictUserCmd(state, &exact, &state.command)
			c.moveState.NumPhysEnts = oldphysent
			ent.Origin = exact.Origin
		}

		if state.effects&(effectFlag1|effectFlag2) != 0 {
			c.addFlagModels(&ent, qmath.Btoi(state.effects&effectFlag2 != 0))
		}

		cent.lerpOrigin = ent.Origin
		c.Scene.Add(&ent)
	}
}

// Builds all the pmove physents for the current frame
func (c *Client) SetSolidEntities() {
	c.moveState.PhysEnts[0].Model = c.Game.WorldModel
	c.moveState.PhysEnts[0].Origin = qmath.Vec3{}
	c.moveState.PhysEnts[0].Info = 0
	c.moveState.NumPhysEnts = 1

	frame := &c.Game.Frames[c.parseCountMod]
	pak := &frame.packetEntities

	for i := 0; i < pak.Count; i++ {
		state := &pak.Entities[i]

		if c.moveState.NumPhysEnts == pmove.MaxPhysEnts {
			break
		}

		if state.ModelIndex == 0 {
			continue
		}
		if c.Game.Models[state.ModelIndex] == nil {
			continue
		}
		if c.Game.Models[state.ModelIndex].Hulls[1].FirstClipNode != 0 {
			c.moveState.PhysEnts[c.moveState.NumPhysEnts].Model = c.Game.Models[state.ModelIndex]
			c.moveState.PhysEnts[c.moveState.NumPhysEnts].Origin = state.Origin
			c.moveState.NumPhysEnts++
		}
	}
}

// Calculate the new position of players, without other player clipping
// We do this to set up real player prediction.
// Players are predicted twice, first without clipping other players,
// then with clipping against them.
// This sets up the first phase.
func (c *Client) setUpPlayerPrediction(dopred bool) {
	var exact PlayerState

	playertime := c.Session.RealTime - float64(c.Session.latency) + 0.02
	if playertime > c.Session.RealTime {
		playertime = c.Session.RealTime
	}

	frame := &c.Game.Frames[c.Game.ParseCount&protocol.UpdateMask]

	for j := 0; j < protocol.MaxClients; j++ {
		pplayer := &c.predictedPlayers[j]
		state := &frame.Players[j]

		pplayer.active = false

		if state.MessageNum != c.Game.ParseCount {
			continue // not present this frame
		}

		if state.ModelIndex == 0 {
			continue
		}

		pplayer.active = true
		pplayer.flags = state.flags

		// note that the local player is special, since he moves locally
		// we use his last predicted postition
		if j == c.Game.PlayerNum {
			pplayer.origin = c.Game.Frames[c.Session.NetChan.OutgoingSequence&protocol.UpdateMask].Players[c.Game.PlayerNum].Origin
		} else {
			// only predict half the move to minimize overruns
			msec := int(500 * (playertime - state.stateTime))
			if msec <= 0 || predictPlayers.Float() == 0 || !dopred || c.Session.mvdPlayback {
				pplayer.origin = state.Origin
			} else {
				// predict players movement
				if msec > 255 {
					msec = 255
				}
				state.command.Msec = byte(msec)

				c.predictUserCmd(state, &exact, &state.command)
				pplayer.origin = exact.Origin
			}
		}
	}
}

// Builds all the pmove physents for the current frame.
// Note that CL_SetUpPlayerPrediction() must be called first!
// pmove must be setup with world and solid entity hulls before calling
// (via CL_PredictMove)
func (c *Client) setSolidPlayers(playernum int) {
	if solidPlayers.Float() == 0 {
		return
	}

	for j := 0; j < protocol.MaxClients; j++ {
		pplayer := &c.predictedPlayers[j]

		if c.moveState.NumPhysEnts == pmove.MaxPhysEnts {
			break
		}

		if !pplayer.active {
			continue // not present this frame
		}

		// the player object never gets added
		if j == playernum {
			continue
		}

		if pplayer.flags&protocol.PFDead != 0 {
			continue // dead players aren't solid
		}

		pent := &c.moveState.PhysEnts[c.moveState.NumPhysEnts]
		pent.Model = nil
		pent.Origin = pplayer.origin
		pent.Mins = pmove.PlayerMins
		pent.Maxs = pmove.PlayerMaxs
		c.moveState.NumPhysEnts++
	}
}

// Builds the visedicts array for cl.time
// Made up of: clients, packet_entities, nails, and tents
func (c *Client) emitEntities() {
	if c.Session.State != Active {
		return
	}
	if c.Game.ValidSequence == 0 {
		return
	}

	c.clearScene()

	c.linkPlayers()
	c.linkPacketEntities()
	c.linkProjectiles()
	c.updateTempEntities()
}

func mvdTranslateFlags(src int) int {
	dst := 0

	if src&protocol.DFEffects != 0 {
		dst |= protocol.PFEffects
	}
	if src&protocol.DFSkinNum != 0 {
		dst |= protocol.PFSkinNum
	}
	if src&protocol.DFDead != 0 {
		dst |= protocol.PFDead
	}
	if src&protocol.DFGib != 0 {
		dst |= protocol.PFGib
	}
	if src&protocol.DFWeaponFrame != 0 {
		dst |= protocol.PFWeaponFrame
	}
	if src&protocol.DFModel != 0 {
		dst |= protocol.PFModel
	}

	return dst
}

func mvdAdjustAngle(current, ideal, fraction float32) float32 {
	move := ideal - current
	if move >= 180 {
		move -= 360
	} else if move <= -180 {
		move += 360
	}
	return current + fraction*move
}

func (c *Client) mvdInitInterpolation() {
	var dist qmath.Vec3

	if c.Game.ValidSequence == 0 {
		return
	}

	if c.nextDemoTime <= c.oldDemoTime {
		return
	}

	frame := &c.Game.Frames[c.Game.ParseCount&protocol.UpdateMask]
	oldframe := &c.Game.Frames[c.Game.oldParseCount&protocol.UpdateMask]

	// clients
	for i := 0; i < protocol.MaxClients; i++ {
		pplayer := &c.predictedPlayers[i]
		state := &frame.Players[i]
		oldstate := &oldframe.Players[i]

		if pplayer.predict {
			oldstate.Origin = pplayer.oldOrigin
			oldstate.command.Angles = pplayer.oldAngles
			oldstate.Velocity = pplayer.oldVelocity
		}

		pplayer.predict = false

		tracknum := c.TrackNum()
		if c.mvdFixAngle&(1<<uint(i)) != 0 {
			if i == tracknum {
				state.command.Angles = c.Game.viewAngles
				state.viewAngles = c.Game.viewAngles
			}

			// no angle interpolation
			oldstate.command.Angles = state.command.Angles

			c.mvdFixAngle &^= 1 << uint(i)
		}

		// we dont interpolate ourself if we are spectating
		if i == c.Game.PlayerNum && c.Game.Spectator != 0 {
			continue
		}

		state.Velocity = qmath.Vec3{}

		if state.MessageNum != c.Game.ParseCount {
			continue // not present this frame
		}

		if oldstate.MessageNum != c.Game.oldParseCount || oldstate.MessageNum == 0 {
			continue // not present last frame
		}

		if !IsDead(state.Frame) && IsDead(oldstate.Frame) {
			continue
		}

		dist = qmath.Sub(state.Origin, oldstate.Origin)
		if qmath.Dot(&dist, &dist) > 22500 {
			continue
		}

		pplayer.oldVelocity = qmath.Scale(dist, 1/(c.nextDemoTime-c.oldDemoTime))
		pplayer.oldOrigin = state.Origin
		pplayer.oldAngles = state.command.Angles

		pplayer.oldState = oldstate
		pplayer.predict = true
	}

	// nails
	for i := 0; i < c.numProjectiles; i++ {
		if !c.Game.projectileLerps[i].interpolate {
			continue
		}

		c.projectiles[i].origin = c.Game.projectileLerps[i].origin
	}
}

func (c *Client) mvdInterpolate() {
	self := &c.Game.Frames[c.Game.ParseCount&protocol.UpdateMask].Players[c.Game.PlayerNum]
	oldself := &c.Game.Frames[(c.Session.NetChan.OutgoingSequence-1)&protocol.UpdateMask].Players[c.Game.PlayerNum]

	self.MessageNum = c.Game.ParseCount

	self.Origin = oldself.Origin
	self.Velocity = oldself.Velocity
	self.viewAngles = oldself.viewAngles

	if c.mvdInterpolateOld != c.nextDemoTime {
		c.mvdInterpolateOld = c.nextDemoTime
		c.mvdInitInterpolation()
	}

	c.parseClientData()

	c.Session.NetChan.OutgoingSequence = c.Game.ParseCount + 1

	if c.Game.ValidSequence == 0 {
		return
	}

	if c.nextDemoTime <= c.oldDemoTime {
		return
	}

	frame := &c.Game.Frames[c.Game.ParseCount&protocol.UpdateMask]
	oldframe := &c.Game.Frames[c.Game.oldParseCount&protocol.UpdateMask]

	f := float32(qtext.Bound(0.0, (c.Session.DemoTime-float64(c.oldDemoTime))/float64(c.nextDemoTime-c.oldDemoTime), 1.0))

	// interpolate nails
	for i := 0; i < c.numProjectiles; i++ {
		if !c.Game.projectileLerps[i].interpolate {
			continue
		}

		old := &c.oldProjectiles[c.Game.projectileLerps[i].oldIndex]
		for j := 0; j < 3; j++ {
			c.projectiles[i].origin[j] = old.origin[j] + f*(c.Game.projectileLerps[i].origin[j]-old.origin[j])
		}
	}

	// interpolate clients
	for i := 0; i < protocol.MaxClients; i++ {
		pplayer := &c.predictedPlayers[i]
		state := &frame.Players[i]
		oldstate := &oldframe.Players[i]

		if pplayer.predict {
			for j := 0; j < 3; j++ {
				state.viewAngles[j] = mvdAdjustAngle(oldstate.command.Angles[j], pplayer.oldAngles[j], f)
				state.Origin[j] = oldstate.Origin[j] + f*(pplayer.oldOrigin[j]-oldstate.Origin[j])
				state.Velocity[j] = oldstate.Velocity[j] + f*(pplayer.oldVelocity[j]-oldstate.Velocity[j])
			}
		}
	}
}

func (c *Client) clearPredict() {
	c.predictedPlayers = [protocol.MaxClients]predictedPlayer{}
	c.mvdFixAngle = 0
}
