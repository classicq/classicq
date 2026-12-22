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
	EF_BRIGHTFIELD = 1
	EF_MUZZLEFLASH = 2
	EF_BRIGHTLIGHT = 4
	EF_DIMLIGHT    = 8
	EF_FLAG1       = 16
	EF_FLAG2       = 32
	EF_BLUE        = 64
	EF_RED         = 128
)

var nullentitystate protocol.EntityState
var nullcmd protocol.UserCmd // guaranteed to be zero

func ISDEAD(i int) bool {
	return i >= 41 && i <= 102
}

type predicted_player struct {
	flags    int
	active   bool
	origin   qmath.Vec3 // predicted origin
	predict  bool
	oldo     qmath.Vec3
	olda     qmath.Vec3
	oldv     qmath.Vec3
	oldstate *player_state_t
}

func (c *Client) CL_InitEnts() bool {
	c.cl_modelnames = [cl_num_modelindices]string{}
	c.cl_modelnames[mi_spike] = "progs/spike.mdl"
	c.cl_modelnames[Mi_player] = "progs/player.mdl"
	c.cl_modelnames[mi_flag] = "progs/flag.mdl"
	c.cl_modelnames[mi_tf_flag] = "progs/tf_flag.mdl"
	c.cl_modelnames[mi_tf_stan] = "progs/tf_stan.mdl"
	c.cl_modelnames[mi_explod1] = "progs/s_explod.spr"
	c.cl_modelnames[mi_explod2] = "progs/s_expl.spr"
	c.cl_modelnames[Mi_h_player] = "progs/h_player.mdl"
	c.cl_modelnames[mi_gib1] = "progs/gib1.mdl"
	c.cl_modelnames[mi_gib2] = "progs/gib2.mdl"
	c.cl_modelnames[mi_gib3] = "progs/gib3.mdl"
	c.cl_modelnames[mi_rocket] = "progs/missile.mdl"
	c.cl_modelnames[mi_grenade] = "progs/grenade.mdl"
	c.cl_modelnames[mi_bubble] = "progs/s_bubble.spr"
	c.cl_modelnames[mi_vaxe] = "progs/v_axe.mdl"
	c.cl_modelnames[mi_vbio] = "progs/v_bio.mdl"
	c.cl_modelnames[mi_vgrap] = "progs/v_grap.mdl"
	c.cl_modelnames[mi_vknife] = "progs/v_knife.mdl"
	c.cl_modelnames[mi_vknife2] = "progs/v_knife2.mdl"
	c.cl_modelnames[mi_vmedi] = "progs/v_medi.mdl"
	c.cl_modelnames[mi_vspan] = "progs/v_span.mdl"

	for i := 0; i < int(cl_num_modelindices); i++ {
		if c.cl_modelnames[i] == "" {
			sys.Fatalf("cl_modelnames[%d] not initialized", i)
		}
	}

	c.Cl_scene.FirstPass = make([]render.Entity, 0, 64)
	c.Cl_scene.Entities = make([]render.Entity, 0, 256)
	c.Cl_scene.Alpha = make([]render.Entity, 0, 64)

	c.CL_ClearScene()

	return true
}

func (c *Client) CL_ShutdownEnts() {
	c.Cl_scene.FirstPass = nil
	c.Cl_scene.Entities = nil
	c.Cl_scene.Alpha = nil
}

func (c *Client) CL_ClearScene() {
	c.Cl_scene.FirstPass = c.Cl_scene.FirstPass[:0]
	c.Cl_scene.Entities = c.Cl_scene.Entities[:0]
	c.Cl_scene.Alpha = c.Cl_scene.Alpha[:0]
}

func dlightColor(f float32, def render.LightType, random bool) render.LightType {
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

func (c *Client) CL_AllocDlight(key int) *render.Light {
	// first look for an exact key match
	if key != 0 {
		for i := 0; i < render.MaxLights; i++ {
			dl := &c.Cl_scene.Lights[i]
			if dl.Key == key {
				*dl = render.Light{}
				dl.Key = key
				c.Cl_scene.ActiveLights[i/32] |= 1 << uint(i%32)
				return dl
			}
		}
	}

	// then look for anything else
	for i := 0; i < render.MaxLights/32; i++ {
		if c.Cl_scene.ActiveLights[i] != 0xffffffff {
			for j := 0; j < 32; j++ {
				if c.Cl_scene.ActiveLights[i]&(1<<uint(j)) == 0 && i*32+j < render.MaxLights {
					dl := &c.Cl_scene.Lights[i*32+j]
					*dl = render.Light{}
					dl.Key = key
					c.Cl_scene.ActiveLights[i] |= 1 << uint(j)
					return dl
				}
			}
		}
	}

	dl := &c.Cl_scene.Lights[0]
	*dl = render.Light{}
	dl.Key = key
	c.Cl_scene.ActiveLights[0] |= 1
	return dl
}

func (c *Client) CL_NewDlight(key int, origin qmath.Vec3, radius float32, time float32, type_ int, bubble int) {
	dl := c.CL_AllocDlight(key)
	dl.Origin = origin
	dl.Radius = radius
	dl.Die = float32(c.Cl.Time + float64(time))
	dl.Type = type_
	dl.Bubble = bubble
}

func (c *Client) CL_DecayLights() {
	if c.Cls.State < Ca_active {
		return
	}

	for i := 0; i < render.MaxLights/32; i++ {
		if c.Cl_scene.ActiveLights[i] != 0 {
			for j := 0; j < 32; j++ {
				if c.Cl_scene.ActiveLights[i]&(1<<uint(j)) != 0 && i*32+j < render.MaxLights {
					dl := &c.Cl_scene.Lights[i*32+j]
					dl.Radius = float32(float64(dl.Radius) - c.Cls.Frametime*float64(dl.Decay))
					if dl.Radius < 0 {
						dl.Radius = 0
					}
					if float64(dl.Die) < c.Cl.Time || dl.Radius == 0 {
						c.Cl_scene.ActiveLights[i] &^= 1 << uint(j)
						continue
					}
				}
			}
		}
	}
}

func (c *Client) CL_SetupPacketEntity(number int, state *protocol.EntityState, changed bool) {
	cent := &c.cl_entities[number]

	if c.Cl.oldvalidsequence == 0 || c.Cl.oldvalidsequence != cent.sequence ||
		state.ModelIndex != cent.current.ModelIndex ||
		!qmath.L2Compare(state.Origin, cent.current.Origin, 200) {
		cent.startlerp = c.Cl.Time
		cent.deltalerp = -1
		cent.frametime = -1
		cent.oldsequence = 0
		cent.flags = 0
	} else {
		cent.oldsequence = cent.sequence

		if state.Frame != cent.current.Frame {
			cent.frametime = c.Cl.Time
			cent.oldframe = cent.current.Frame
		}

		if changed {
			if !(state.Origin == cent.current.Origin) || !(state.Angles == cent.current.Angles) {
				cent.old_origin = cent.current.Origin
				cent.old_angles = cent.current.Angles
				if c.Cls.mvdplayback {
					cent.deltalerp = float64(c.nextdemotime - c.olddemotime)
					cent.startlerp = c.Cls.Demotime
				} else {
					cent.deltalerp = c.Cl.Time - cent.startlerp
					cent.startlerp = c.Cl.Time
				}
			}
		}
	}

	cent.current = *state
	cent.sequence = c.Cl.Validsequence
}

// Can go from either a baseline or a previous packet_entity
func (c *Client) CL_ParseDelta(from, to *protocol.EntityState, bits int) {
	var morebits uint16

	// set everything to the state we are delta'ing from
	*to = *from

	to.Number = bits & 511
	bits &^= 511

	if bits&protocol.UMoreBits != 0 { // read in the low order bits
		i := c.cl_net_message.ReadUint8()
		bits |= i
	}

	if bits&protocol.FTEUEvenMore != 0 {
		morebits = uint16(c.cl_net_message.ReadUint8())
		if morebits&protocol.FTEU2YetMore != 0 {
			morebits |= uint16(c.cl_net_message.ReadUint8() << 8)
		}
		if morebits&(protocol.FTEU2Unused1|protocol.FTEU2DrawFlags|protocol.FTEU2AbsLight|protocol.FTEU2DPFlags|protocol.FTEU2TagInfo|protocol.FTEU2Light|protocol.FTEU2Effect16|protocol.FTEU2FarMore) != 0 {
			qerr.Errorf("Unsupported FTE delta morebits 0x%02x\n", morebits)
		}
	} else {
		morebits = 0
	}

	if morebits&protocol.FTEU2EntityDbl != 0 {
		if c.Cls.Ftexsupported&protocol.FTEXEntityDbl == 0 {
			qerr.Errorf("Got unexpected FTE_U2_ENTITYDBL")
		}
		to.Number += 512
	}

	if morebits&protocol.FTEU2EntityDbl2 != 0 {
		if c.Cls.Ftexsupported&protocol.FTEXEntityDbl2 == 0 {
			qerr.Errorf("Got unexpected FTE_U2_ENTITYDBL2")
		}
		to.Number += 1024
	}

	to.Flags = bits

	if bits&protocol.UModel != 0 {
		to.ModelIndex = c.cl_net_message.ReadUint8()
	}

	if morebits&protocol.FTEU2ModelDbl != 0 {
		if c.Cls.Ftexsupported&protocol.FTEXModelDouble == 0 {
			qerr.Errorf("Got unexpected FTE_U2_MODELDBL bit")
		}
		if bits&protocol.UModel != 0 {
			to.ModelIndex += 256
		} else {
			to.ModelIndex = c.cl_net_message.ReadInt16()
		}
	}

	if bits&protocol.UFrame != 0 {
		to.Frame = c.cl_net_message.ReadUint8()
	}

	if bits&protocol.UColormap != 0 {
		to.Colormap = c.cl_net_message.ReadUint8()
	}

	if bits&protocol.USkin != 0 {
		to.SkinNum = c.cl_net_message.ReadUint8()
	}

	if bits&protocol.UEffects != 0 {
		to.Effects = c.cl_net_message.ReadUint8()
	}

	if bits&protocol.UOrigin1 != 0 {
		to.Origin[0] = c.MSG_ReadCoord()
	}

	if bits&protocol.UAngle1 != 0 {
		to.Angles[0] = c.MSG_ReadAngle()
	}

	if bits&protocol.UOrigin2 != 0 {
		to.Origin[1] = c.MSG_ReadCoord()
	}

	if bits&protocol.UAngle2 != 0 {
		to.Angles[1] = c.MSG_ReadAngle()
	}

	if bits&protocol.UOrigin3 != 0 {
		to.Origin[2] = c.MSG_ReadCoord()
	}

	if bits&protocol.UAngle3 != 0 {
		to.Angles[2] = c.MSG_ReadAngle()
	}

	if bits&protocol.USolid != 0 {
		// FIXME
	}

	if morebits&protocol.FTEU2Scale != 0 {
		if c.Cls.Ftexsupported&protocol.FTEXScale == 0 {
			qerr.Errorf("Got unexpected FTE_U2_SCALE")
		}
		c.cl_net_message.ReadUint8()
	}

	if morebits&protocol.FTEU2Trans != 0 {
		if c.Cls.Ftexsupported&protocol.FTEXTrans == 0 {
			qerr.Errorf("Got unexpected FTE_U2_TRANS")
		}
		c.cl_net_message.ReadUint8()
	}

	if morebits&protocol.FTEU2Fatness != 0 {
		if c.Cls.Ftexsupported&protocol.FTEXFatness == 0 {
			qerr.Errorf("Got unexpected FTE_U2_FATNESS")
		}
		c.cl_net_message.ReadUint8()
	}

	if morebits&protocol.FTEU2ColourMod != 0 {
		if c.Cls.Ftexsupported&protocol.FTEXColourMod == 0 {
			qerr.Errorf("Got unexpected FTE_U2_COLOURMOD")
		}
		c.cl_net_message.ReadUint8()
		c.cl_net_message.ReadUint8()
		c.cl_net_message.ReadUint8()
	}

	if to.ModelIndex >= protocol.MaxModels {
		qerr.Errorf("Model index %d out of range", to.ModelIndex)
	}
}

func (c *Client) FlushEntityPacket() {
	var olde, newe protocol.EntityState

	console.DPrintf("FlushEntityPacket\n")

	c.Cl.Frames[c.Cls.Netchan.IncomingSequence&protocol.UpdateMask].invalid = true

	// read it all, but ignore it
	for {
		word := int(uint16(c.cl_net_message.ReadInt16()))
		if c.cl_net_message.BadRead { // something didn't parse right...
			qerr.Errorf("msg_badread in packetentities")
			return
		}

		if word == 0 {
			break // done
		}

		c.CL_ParseDelta(&olde, &newe, word)
	}
}

// An svc_packetentities has just been parsed, deal with the rest of the data stream.
func (c *Client) CL_ParsePacketEntities(delta bool) {
	var oldp *protocol.PacketEntities
	var dummy protocol.PacketEntities
	var full bool

	newpacket := c.Cls.Netchan.IncomingSequence & protocol.UpdateMask
	newp := &c.Cl.Frames[newpacket].packet_entities
	c.Cl.Frames[newpacket].invalid = false

	if delta {
		from := byte(c.cl_net_message.ReadUint8())

		oldpacket := c.Cl.Frames[newpacket].delta_sequence
		if c.Cls.mvdplayback {
			oldpacket = c.Cls.Netchan.IncomingSequence - 1
			from = byte(oldpacket)
		}

		if c.Cls.Netchan.OutgoingSequence-c.Cls.Netchan.IncomingSequence >= protocol.UpdateBackup-1 {
			// there are no valid frames left, so drop it
			c.FlushEntityPacket()
			c.Cl.Validsequence = 0
			return
		}

		if int(from&protocol.UpdateMask) != oldpacket&protocol.UpdateMask {
			console.DPrintf("WARNING: from mismatch\n")
			c.FlushEntityPacket()
			c.Cl.Validsequence = 0
			return
		}

		if c.Cls.Netchan.OutgoingSequence-oldpacket >= protocol.UpdateBackup-1 {
			// we can't use this, it is too old
			c.FlushEntityPacket()
			// don't clear cl.validsequence, so that frames can still be rendered;
			// it is possible that a fresh packet will be received before
			// (outgoing_sequence - incoming_sequence) exceeds UPDATE_BACKUP - 1
			return
		}

		oldp = &c.Cl.Frames[oldpacket&protocol.UpdateMask].packet_entities
		full = false
	} else {
		// this is a full update that we can start delta compressing from now
		oldp = &dummy
		dummy.Count = 0
		full = true
	}

	c.Cl.oldvalidsequence = c.Cl.Validsequence
	c.Cl.Validsequence = c.Cls.Netchan.IncomingSequence
	deltasequence := uint32(c.Cl.Validsequence)

	oldindex := 0
	newindex := 0
	newp.Count = 0

	tooMany := func() bool {
		return newindex >= protocol.MaxMVDPacketEntities || (newindex >= protocol.MaxPacketEntities && !c.Cls.mvdplayback)
	}

	for {
		word := int(uint16(c.cl_net_message.ReadInt16()))
		if c.cl_net_message.BadRead {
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
				c.CL_SetupPacketEntity(newp.Entities[newindex].Number, &newp.Entities[newindex], false)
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
				c.FlushEntityPacket()
				c.Cl.Validsequence = 0 // can't render a frame
				return
			}

			// copy one of the old entities over to the new packet unchanged
			if tooMany() {
				qerr.Errorf("CL_ParsePacketEntities: newindex == MAX_PACKET_ENTITIES")
			}
			newp.Entities[newindex] = oldp.Entities[oldindex]
			c.CL_SetupPacketEntity(oldnum, &newp.Entities[newindex], word > 511)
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
					c.FlushEntityPacket()
					c.Cl.Validsequence = 0 // can't render a frame
					return
				}
				continue
			}

			if tooMany() {
				qerr.Errorf("CL_ParsePacketEntities: newindex == MAX_PACKET_ENTITIES")
			}
			c.CL_ParseDelta(&c.cl_entities[newnum].baseline, &newp.Entities[newindex], word)
			c.CL_SetupPacketEntity(newnum, &newp.Entities[newindex], word > 511)
			newindex++
			continue
		}

		if newnum == oldnum {
			// delta from previous
			if full {
				c.Cl.Validsequence = 0
				deltasequence = 0
				console.Printf("WARNING: delta on full update")
			}
			if word&protocol.URemove != 0 {
				oldindex++
				continue
			}
			c.CL_ParseDelta(&oldp.Entities[oldindex], &newp.Entities[newindex], word)
			c.CL_SetupPacketEntity(newnum, &newp.Entities[newindex], word > 511)
			newindex++
			oldindex++
		}
	}

	newp.Count = newindex

	if cl_nodelta.Float() != 0 {
		deltasequence = 0
	}
	if c.Cls.Netqw != nil {
		if deltasequence != 0 {
			NetQW_SetDeltaPoint(c.Cls.Netqw, int(deltasequence))
		} else {
			NetQW_SetDeltaPoint(c.Cls.Netqw, -1)
		}
	}

	if c.Cls.State == ca_onserver { // we can now render a frame
		c.CL_MakeActive()
	}
}

func (c *Client) CL_LinkPacketEntities() {
	var ent render.Entity

	pack := &c.Cl.Frames[c.Cl.Validsequence&protocol.UpdateMask].packet_entities

	autorotate := float32(qmath.AngleMod(100 * c.Cl.Time))

	for pnum := 0; pnum < pack.Count; pnum++ {
		state := &pack.Entities[pnum]
		cent := &c.cl_entities[state.Number]

		// control powerup glow for bots
		if state.ModelIndex != c.Cl_modelindices[Mi_player] || R_powerupglow.Float() != 0 {
			flicker := 0
			if r_lightflicker.Float() != 0 {
				flicker = sys.Rand() & 31
			}
			// spawn light flashes, even ones coming from invisible objects
			if state.Effects&(EF_BLUE|EF_RED) == (EF_BLUE | EF_RED) {
				c.CL_NewDlight(state.Number, state.Origin, float32(200+flicker), 0.1, int(render.LightRedBlue), 0)
			} else if state.Effects&EF_BLUE != 0 {
				c.CL_NewDlight(state.Number, state.Origin, float32(200+flicker), 0.1, int(render.LightBlue), 0)
			} else if state.Effects&EF_RED != 0 {
				c.CL_NewDlight(state.Number, state.Origin, float32(200+flicker), 0.1, int(render.LightRed), 0)
			} else if state.Effects&EF_BRIGHTLIGHT != 0 {
				tmp := state.Origin
				tmp[2] += 16
				c.CL_NewDlight(state.Number, tmp, float32(400+flicker), 0.1, int(render.LightDefault), 0)
			} else if state.Effects&EF_DIMLIGHT != 0 {
				var dimlightcolor render.LightType
				if c.Cl.Teamfortress && (state.ModelIndex == c.Cl_modelindices[mi_tf_flag] || state.ModelIndex == c.Cl_modelindices[mi_tf_stan]) {
					dimlightcolor = dlightColor(r_flagcolor.Float(), render.LightDefault, false)
				} else if state.ModelIndex == c.Cl_modelindices[mi_flag] {
					dimlightcolor = dlightColor(r_flagcolor.Float(), render.LightDefault, false)
				} else {
					dimlightcolor = render.LightDefault
				}
				c.CL_NewDlight(state.Number, state.Origin, float32(200+flicker), 0.1, int(dimlightcolor), 0)
			}
		}

		if state.ModelIndex == 0 { // if set to invisible, skip
			continue
		}

		if state.ModelIndex == c.Cl_modelindices[Mi_player] {
			i := state.Frame
			if Cl_deadbodyfilter.Float() == 2 {
				if ISDEAD(i) {
					continue
				}
			} else if Cl_deadbodyfilter.Float() != 0 {
				if i == 49 || i == 60 || i == 69 || i == 84 || i == 93 || i == 102 {
					continue
				}
			}
		}

		if Cl_gibfilter.Float() != 0 && (state.ModelIndex == c.Cl_modelindices[Mi_h_player] ||
			state.ModelIndex == c.Cl_modelindices[mi_gib1] || state.ModelIndex == c.Cl_modelindices[mi_gib2] || state.ModelIndex == c.Cl_modelindices[mi_gib3]) {
			continue
		}

		var mod *model.Model
		if state.ModelIndex < 0 || state.ModelIndex >= protocol.MaxModels {
			qerr.Errorf("CL_LinkPacketEntities: bad modelindex")
		}
		if mod = c.Cl.Model_precache[state.ModelIndex]; mod == nil {
			qerr.Errorf("CL_LinkPacketEntities: bad modelindex")
		}

		ent.Model = mod
		if state.ModelIndex == c.Cl_modelindices[mi_rocket] {
			if Cl_rocket2grenade.Float() != 0 && c.Cl_modelindices[mi_grenade] != -1 {
				ent.Model = c.Cl.Model_precache[c.Cl_modelindices[mi_grenade]]
			}
		}
		ent.SkinNum = state.SkinNum

		ent.Frame = state.Frame
		if cent.frametime >= 0 && cent.frametime <= c.Cl.Time {
			ent.OldFrame = cent.oldframe
			ent.FrameLerp = float32((c.Cl.Time - cent.frametime) * 10)
		} else {
			ent.OldFrame = ent.Frame
			ent.FrameLerp = -1
		}

		// The skin system works differently these days, so entity colour
		// maps aren't supported anymore.
		if state.Colormap >= 1 && state.Colormap <= protocol.MaxClients && ent.Model.Hint == model.HintPlayer {
			ent.Skin = &c.Cl.Players[state.Colormap-1].PlayerSkin
		} else {
			ent.Skin = nil
		}

		var lerp float32
		if (cl_nolerp.Float() != 0 && !c.Cls.mvdplayback) || cent.deltalerp <= 0 {
			lerp = -1
			ent.Origin = cent.current.Origin
		} else {
			time := c.Cl.Time
			if c.Cls.mvdplayback {
				time = c.Cls.Demotime
			}
			lerp = float32((time - cent.startlerp) / cent.deltalerp)
			lerp = min(lerp, 1)
			ent.Origin = qmath.Lerp(cent.old_origin, lerp, cent.current.Origin)
		}

		if ent.Model.Flags&model.FlagRotate != 0 {
			ent.Angles[0] = 0
			ent.Angles[2] = 0
			ent.Angles[1] = autorotate
			if cl_model_bobbing.Float() != 0 {
				ent.Origin[2] = float32(float64(ent.Origin[2]) + math.Sin(float64(autorotate/90)*math.Pi)*5 + 5)
			}
		} else {
			if lerp != -1 {
				ent.Angles = qmath.AngleLerp(cent.old_angles, lerp, cent.current.Angles)
			} else {
				ent.Angles = cent.current.Angles
			}
		}

		if c.renderer.QMBLoaded {
			if state.ModelIndex == c.Cl_modelindices[mi_explod1] || state.ModelIndex == c.Cl_modelindices[mi_explod2] {
				if render.PartInferno.Float() != 0 {
					c.renderer.InfernoFlame(c.Cl.Time, c.Cls.Frametime, ent.Origin)
					continue
				}
			}

			if state.ModelIndex == c.Cl_modelindices[mi_bubble] {
				c.renderer.StaticBubble(c.Cl.Time, &ent)
				continue
			}
		}

		// add trails
		if mod.Flags&^model.FlagRotate != 0 {
			var old_origin qmath.Vec3
			if cent.flags&CENT_TRAILDRAWN == 0 || !qmath.L2Compare(cent.trail_origin, ent.Origin, 140) {
				old_origin = ent.Origin // not present last frame or too far away
				cent.flags |= CENT_TRAILDRAWN
			} else {
				old_origin = cent.trail_origin
			}

			if mod.Flags&model.FlagRocket != 0 {
				if R_rockettrail.Float() != 0 {
					switch R_rockettrail.Float() {
					case 2:
						c.renderer.ParticleTrail(c.Cl.Time, old_origin, ent.Origin, &cent.trail_origin, render.TrailGrenade)
					case 4:
						c.renderer.ParticleTrail(c.Cl.Time, old_origin, ent.Origin, &cent.trail_origin, render.TrailBlood)
					case 5:
						c.renderer.ParticleTrail(c.Cl.Time, old_origin, ent.Origin, &cent.trail_origin, render.TrailBigBlood)
					case 6:
						c.renderer.ParticleTrail(c.Cl.Time, old_origin, ent.Origin, &cent.trail_origin, render.TrailTracer1)
					case 7:
						c.renderer.ParticleTrail(c.Cl.Time, old_origin, ent.Origin, &cent.trail_origin, render.TrailTracer2)
					case 8:
						c.renderer.ParticleTrail(c.Cl.Time, old_origin, ent.Origin, &cent.trail_origin, render.TrailVoor)
					case 3:
						c.renderer.ParticleTrail(c.Cl.Time, old_origin, ent.Origin, &cent.trail_origin, render.TrailAltRocket)
					default:
						c.renderer.ParticleTrail(c.Cl.Time, old_origin, ent.Origin, &cent.trail_origin, render.TrailRocket)
					}
				} else {
					cent.trail_origin = ent.Origin
				}

				if R_rocketlight.Float() != 0 {
					rocketlightcolor := dlightColor(r_rocketlightcolor.Float(), render.LightRocket, false)
					rocketlightsize := int(100 * (1 + qtext.Bound(float32(0), R_rocketlight.Float(), float32(1))))
					c.CL_NewDlight(state.Number, ent.Origin, float32(rocketlightsize), 0.1, int(rocketlightcolor), 1)
				}
			} else if mod.Flags&model.FlagGrenade != 0 {
				if r_grenadetrail.Float() != 0 {
					c.renderer.ParticleTrail(c.Cl.Time, old_origin, ent.Origin, &cent.trail_origin, render.TrailGrenade)
				} else {
					cent.trail_origin = ent.Origin
				}
			} else if mod.Flags&model.FlagGib != 0 {
				c.renderer.ParticleTrail(c.Cl.Time, old_origin, ent.Origin, &cent.trail_origin, render.TrailBlood)
			} else if mod.Flags&model.FlagZomGib != 0 {
				c.renderer.ParticleTrail(c.Cl.Time, old_origin, ent.Origin, &cent.trail_origin, render.TrailBigBlood)
			} else if mod.Flags&model.FlagTracer != 0 {
				c.renderer.ParticleTrail(c.Cl.Time, old_origin, ent.Origin, &cent.trail_origin, render.TrailTracer1)
			} else if mod.Flags&model.FlagTracer2 != 0 {
				c.renderer.ParticleTrail(c.Cl.Time, old_origin, ent.Origin, &cent.trail_origin, render.TrailTracer2)
			} else if mod.Flags&model.FlagTracer3 != 0 {
				c.renderer.ParticleTrail(c.Cl.Time, old_origin, ent.Origin, &cent.trail_origin, render.TrailVoor)
			}
		}

		cent.lerp_origin = ent.Origin
		c.Cl_scene.Add(&ent)
	}
}

type projectile_t struct {
	modelindex int
	origin     qmath.Vec3
	angles     qmath.Vec3
	num        int
}

func (c *Client) CL_ClearProjectiles() {
	if c.Cls.mvdplayback {
		if c.cl_projectiles_parsecount == c.Cl.Parsecount {
			return
		}
		c.cl_projectiles_parsecount = c.Cl.Parsecount

		c.Cl.int_projectiles = [MAX_PROJECTILES]interpolate_t{}
		c.cl_num_oldprojectiles = c.cl_num_projectiles
		c.cl_oldprojectiles = c.cl_projectiles
	}

	c.cl_num_projectiles = 0
}

// Nails are passed as efficient temporary entities
func (c *Client) CL_ParseProjectiles(indexed bool) {
	var bits [6]int

	count := c.cl_net_message.ReadUint8()

	for i := 0; i < count; i++ {
		num := 0
		if indexed {
			num = c.cl_net_message.ReadUint8()
		}

		for j := 0; j < 6; j++ {
			bits[j] = c.cl_net_message.ReadUint8()
		}

		if c.cl_num_projectiles == MAX_PROJECTILES {
			continue
		}

		pr := &c.cl_projectiles[c.cl_num_projectiles]
		int_projectile := &c.Cl.int_projectiles[c.cl_num_projectiles]
		c.cl_num_projectiles++

		pr.modelindex = c.Cl_modelindices[mi_spike]
		pr.origin[0] = float32(((bits[0] + ((bits[1] & 15) << 8)) << 1) - 4096)
		pr.origin[1] = float32((((bits[1] >> 4) + (bits[2] << 4)) << 1) - 4096)
		pr.origin[2] = float32(((bits[3] + ((bits[4] & 15) << 8)) << 1) - 4096)
		pr.angles[0] = float32(360 * (bits[4] >> 4) / 16)
		pr.angles[1] = float32(360 * bits[5] / 256)

		pr.num = num
		if pr.num == 0 {
			continue
		}

		for j := 0; j < c.cl_num_oldprojectiles; j++ {
			if c.cl_oldprojectiles[j].num == num {
				int_projectile.interpolate = true
				int_projectile.oldindex = j
				int_projectile.origin = pr.origin
				break
			}
		}
	}
}

func (c *Client) CL_LinkProjectiles() {
	var ent render.Entity

	for i := 0; i < c.cl_num_projectiles; i++ {
		pr := &c.cl_projectiles[i]
		if pr.modelindex < 1 {
			continue
		}
		ent.Model = c.Cl.Model_precache[pr.modelindex]
		ent.Origin = pr.origin
		ent.Angles = pr.angles
		c.Cl_scene.Add(&ent)
	}
}

func (c *Client) SetupPlayerEntity(num int, state *player_state_t) {
	cent := &c.cl_entities[num]

	if c.Cl.oldparsecount == 0 || c.Cl.oldparsecount != cent.sequence ||
		state.Modelindex != cent.current.ModelIndex ||
		!qmath.L2Compare(state.Origin, cent.current.Origin, 200) {
		cent.startlerp = c.Cl.Time
		cent.deltalerp = -1
		cent.frametime = -1
	} else {
		if state.Frame != cent.current.Frame {
			cent.frametime = c.Cl.Time
			cent.oldframe = cent.current.Frame
		}

		if !(state.Origin == cent.current.Origin) || !(state.viewangles == cent.current.Angles) {
			cent.old_origin = cent.current.Origin
			cent.old_angles = cent.current.Angles
			if c.Cls.mvdplayback {
				cent.deltalerp = float64(c.nextdemotime - c.olddemotime)
				cent.startlerp = c.Cls.Demotime
			} else {
				cent.deltalerp = c.Cl.Time - cent.startlerp
				cent.startlerp = c.Cl.Time
			}
		}
	}

	cent.current.Origin = state.Origin
	cent.current.Angles = state.viewangles
	cent.current.Frame = state.Frame
	cent.sequence = state.Messagenum
	cent.current.ModelIndex = state.Modelindex
}

func (c *Client) CL_ParsePlayerinfo() {
	var dummy player_state_t

	num := c.cl_net_message.ReadUint8()
	if num >= protocol.MaxClients {
		qerr.Errorf("CL_ParsePlayerinfo: num >= MAX_CLIENTS")
	}

	info := &c.Cl.Players[num]
	state := &c.Cl.Frames[c.parsecountmod].Playerstate[num]
	cent := &c.cl_entities[num+1]

	if c.Cls.mvdplayback {
		var prevstate *player_state_t
		if c.Cl.Parsecount == 0 || cent.sequence > c.Cl.Parsecount || c.Cl.Parsecount-cent.sequence >= protocol.UpdateBackup-1 {
			prevstate = &dummy
		} else {
			prevstate = &c.Cl.Frames[cent.sequence&protocol.UpdateMask].Playerstate[num]
		}

		*state = *prevstate

		if c.Cls.findtrack && info.stats[protocol.StatHealth] > 0 {
			c.Autocam = CAM_TRACK
			c.Cam_Lock(num)
			c.ideal_track = num
			c.Cls.findtrack = false
		}

		flags := c.cl_net_message.ReadInt16()
		state.flags = MVD_TranslateFlags(flags)

		state.Messagenum = c.Cl.Parsecount
		state.command.Msec = 0

		state.Frame = c.cl_net_message.ReadUint8()

		state.state_time = c.parsecounttime
		state.command.Msec = 0

		for i := 0; i < 3; i++ {
			if flags&(protocol.DFOrigin<<uint(i)) != 0 {
				state.Origin[i] = c.MSG_ReadCoord()
			}
		}

		for i := 0; i < 3; i++ {
			if flags&(protocol.DFAngles<<uint(i)) != 0 {
				state.command.Angles[i] = c.cl_net_message.ReadAngle16()
			}
		}

		if flags&protocol.DFModel != 0 {
			state.Modelindex = c.cl_net_message.ReadUint8()
		}

		if flags&protocol.DFSkinNum != 0 {
			state.skinnum = c.cl_net_message.ReadUint8()
		}

		if flags&protocol.DFEffects != 0 {
			state.effects = c.cl_net_message.ReadUint8()
		}

		if flags&protocol.DFWeaponFrame != 0 {
			state.weaponframe = c.cl_net_message.ReadUint8()
		}
	} else {
		flags := int(uint16(c.cl_net_message.ReadInt16()))
		if c.Cls.Ftexsupported&protocol.FTEXTrans != 0 && flags&protocol.PFExtraPFS != 0 {
			flags |= c.cl_net_message.ReadUint8() << 16
		}
		state.flags = flags

		state.Messagenum = c.Cl.Parsecount
		state.Origin[0] = c.MSG_ReadCoord()
		state.Origin[1] = c.MSG_ReadCoord()
		state.Origin[2] = c.MSG_ReadCoord()

		state.Frame = c.cl_net_message.ReadUint8()

		// the other player's last move was likely some time before the
		// packet was sent out, so accurately track the exact time it was
		// valid at
		if flags&protocol.PFMsec != 0 {
			msec := c.cl_net_message.ReadUint8()
			state.state_time = c.parsecounttime - float64(msec)*0.001
		} else {
			state.state_time = c.parsecounttime
		}

		if flags&protocol.PFCommand != 0 {
			c.cl_net_message.ReadDeltaUserCmd(&nullcmd, &state.command, c.Cl.protoversion)
		}

		for i := 0; i < 3; i++ {
			if flags&(protocol.PFVelocity1<<uint(i)) != 0 {
				state.Velocity[i] = float32(c.cl_net_message.ReadInt16())
			} else {
				state.Velocity[i] = 0
			}
		}

		if flags&protocol.PFModel != 0 {
			state.Modelindex = c.cl_net_message.ReadUint8()
		} else {
			state.Modelindex = c.Cl_modelindices[Mi_player]
		}

		if flags&protocol.PFSkinNum != 0 {
			state.skinnum = c.cl_net_message.ReadUint8()
		} else {
			state.skinnum = 0
		}

		if flags&protocol.PFEffects != 0 {
			state.effects = c.cl_net_message.ReadUint8()
		} else {
			state.effects = 0
		}

		if flags&protocol.PFWeaponFrame != 0 {
			state.weaponframe = c.cl_net_message.ReadUint8()
		} else {
			state.weaponframe = 0
		}

		if c.Cls.Ftexsupported&protocol.FTEXTrans != 0 && flags&protocol.PFTransZ != 0 {
			c.cl_net_message.ReadUint8()
		}

		guess_pm_type := true
		if c.Cl.z_ext&protocol.ZExtPMType != 0 {
			guess_pm_type = false
			pm_code := (flags >> protocol.PFPMCShift) & protocol.PFPMCMask
			if pm_code == protocol.PMCNormal || pm_code == protocol.PMCNormalJumpHeld {
				if flags&protocol.PFDead != 0 {
					state.pm_type = int(pmove.Dead)
				} else {
					state.pm_type = int(pmove.Normal)
					state.jump_held = pm_code == protocol.PMCNormalJumpHeld
				}
			} else if pm_code == protocol.PMCOldSpectator {
				state.pm_type = int(pmove.OldSpectator)
			} else if c.Cl.z_ext&protocol.ZExtPMTypeNew != 0 && pm_code == protocol.PMCSpectator {
				state.pm_type = int(pmove.Spectator)
			} else if c.Cl.z_ext&protocol.ZExtPMTypeNew != 0 && pm_code == protocol.PMCFly {
				state.pm_type = int(pmove.Fly)
			} else {
				// future extension?
				guess_pm_type = true
			}
		}
		if guess_pm_type {
			if c.Cl.Players[num].Spectator != 0 {
				state.pm_type = int(pmove.OldSpectator)
			} else if flags&protocol.PFDead != 0 {
				state.pm_type = int(pmove.Dead)
			} else {
				state.pm_type = int(pmove.Normal)
			}
		}
	}

	state.viewangles = state.command.Angles

	c.TP_ParsePlayerInfo(&c.oldplayerstates[num], state, info)

	c.oldplayerstates[num] = *state

	c.SetupPlayerEntity(num+1, state)
}

// Called when the CTF flags are set
func (c *Client) CL_AddFlagModels(ent *render.Entity, team int) {
	var v_forward, v_right qmath.Vec3
	var newent render.Entity

	if c.Cl_modelindices[mi_flag] == -1 {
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

	newent.Model = c.Cl.Model_precache[c.Cl_modelindices[mi_flag]]
	newent.SkinNum = team

	qmath.AngleVectors(ent.Angles, &v_forward, &v_right, nil)
	v_forward[2] = -v_forward[2] // reverse z component
	for i := 0; i < 3; i++ {
		newent.Origin[i] = ent.Origin[i] - f*v_forward[i] + 22*v_right[i]
	}
	newent.Origin[2] -= 16

	newent.Angles = ent.Angles
	newent.Angles[2] -= 45

	c.Cl_scene.Add(&newent)
}

// Create visible entities in the correct position for all current players
func (c *Client) CL_LinkPlayers() {
	var ent render.Entity
	var exact player_state_t

	playertime := c.Cls.Realtime - float64(c.Cls.latency) + 0.02
	if playertime > c.Cls.Realtime {
		playertime = c.Cls.Realtime
	}

	frame := &c.Cl.Frames[c.Cl.Parsecount&protocol.UpdateMask]

	for j := 0; j < protocol.MaxClients; j++ {
		info := &c.Cl.Players[j]
		state := &frame.Playerstate[j]
		cent := &c.cl_entities[j+1]

		if state.Messagenum != c.Cl.Parsecount {
			continue // not present this frame
		}

		// spawn light flashes, even ones coming from invisible objects
		if R_powerupglow.Float() != 0 && !(R_powerupglow.Float() == 2 && j == c.Cl.viewplayernum) {
			org := state.Origin
			if j == c.Cl.Playernum {
				org = c.Cl.simorg
			}
			flicker := 0
			if r_lightflicker.Float() != 0 {
				flicker = sys.Rand() & 31
			}
			if state.effects&(EF_BLUE|EF_RED) == (EF_BLUE | EF_RED) {
				c.CL_NewDlight(j+1, org, float32(200+flicker), 0.1, int(render.LightRedBlue), 0)
			} else if state.effects&EF_BLUE != 0 {
				c.CL_NewDlight(j+1, org, float32(200+flicker), 0.1, int(render.LightBlue), 0)
			} else if state.effects&EF_RED != 0 {
				c.CL_NewDlight(j+1, org, float32(200+flicker), 0.1, int(render.LightRed), 0)
			} else if state.effects&EF_BRIGHTLIGHT != 0 {
				tmp := org
				tmp[2] += 16
				c.CL_NewDlight(j+1, tmp, float32(400+flicker), 0.1, int(render.LightDefault), 0)
			} else if state.effects&EF_DIMLIGHT != 0 {
				var dimlightcolor render.LightType
				if c.Cl.Teamfortress {
					dimlightcolor = dlightColor(r_flagcolor.Float(), render.LightDefault, false)
				} else if state.effects&(EF_FLAG1|EF_FLAG2) != 0 {
					dimlightcolor = dlightColor(r_flagcolor.Float(), render.LightDefault, false)
				} else {
					dimlightcolor = render.LightDefault
				}
				c.CL_NewDlight(j+1, org, float32(200+flicker), 0.1, int(dimlightcolor), 0)
			}
		}

		// the player object never gets added
		if j == c.Cl.Playernum || !c.Cam_DrawPlayer(j) {
			continue
		}

		if state.Modelindex == 0 {
			continue
		}

		if state.Modelindex == c.Cl_modelindices[Mi_player] {
			i := state.Frame
			if Cl_deadbodyfilter.Float() == 2 {
				if ISDEAD(i) {
					continue
				}
			} else if Cl_deadbodyfilter.Float() != 0 {
				if i == 49 || i == 60 || i == 69 || i == 84 || i == 93 || i == 102 {
					continue
				}
			}
		}

		if ent.Model = c.Cl.Model_precache[state.Modelindex]; ent.Model == nil {
			qerr.Errorf("CL_LinkPlayers: bad modelindex")
		}
		ent.SkinNum = state.skinnum
		if state.Modelindex == c.Cl_modelindices[Mi_player] {
			ent.Skin = &info.PlayerSkin
		} else {
			ent.Skin = nil
		}

		ent.Frame = state.Frame
		if cent.frametime >= 0 && cent.frametime <= c.Cl.Time {
			ent.OldFrame = cent.oldframe
			ent.FrameLerp = float32((c.Cl.Time - cent.frametime) * 10)
		} else {
			ent.OldFrame = ent.Frame
			ent.FrameLerp = -1
		}

		// angles
		ent.Angles[qmath.Pitch] = -state.viewangles[qmath.Pitch] / 3
		ent.Angles[qmath.Yaw] = state.viewangles[qmath.Yaw]
		ent.Angles[qmath.Roll] = 0
		ent.Angles[qmath.Roll] = 4 * V_CalcRoll(ent.Angles, state.Velocity)

		// only predict half the move to minimize overruns
		msec := int(500 * (playertime - state.state_time))
		if msec <= 0 || cl_predictPlayers.Float() == 0 || c.Cls.mvdplayback {
			ent.Origin = state.Origin
		} else {
			// predict players movement
			if msec > 255 {
				msec = 255
			}
			state.command.Msec = byte(msec)

			oldphysent := c.cl_pmove.NumPhysEnts
			c.CL_SetSolidPlayers(j)
			c.CL_PredictUsercmd(state, &exact, &state.command)
			c.cl_pmove.NumPhysEnts = oldphysent
			ent.Origin = exact.Origin
		}

		if state.effects&(EF_FLAG1|EF_FLAG2) != 0 {
			c.CL_AddFlagModels(&ent, qmath.Btoi(state.effects&EF_FLAG2 != 0))
		}

		cent.lerp_origin = ent.Origin
		c.Cl_scene.Add(&ent)
	}
}

// Builds all the pmove physents for the current frame
func (c *Client) CL_SetSolidEntities() {
	c.cl_pmove.PhysEnts[0].Model = c.Cl.Worldmodel
	c.cl_pmove.PhysEnts[0].Origin = qmath.Vec3{}
	c.cl_pmove.PhysEnts[0].Info = 0
	c.cl_pmove.NumPhysEnts = 1

	frame := &c.Cl.Frames[c.parsecountmod]
	pak := &frame.packet_entities

	for i := 0; i < pak.Count; i++ {
		state := &pak.Entities[i]

		if c.cl_pmove.NumPhysEnts == pmove.MaxPhysEnts {
			break
		}

		if state.ModelIndex == 0 {
			continue
		}
		if c.Cl.Model_precache[state.ModelIndex] == nil {
			continue
		}
		if c.Cl.Model_precache[state.ModelIndex].Hulls[1].FirstClipNode != 0 {
			c.cl_pmove.PhysEnts[c.cl_pmove.NumPhysEnts].Model = c.Cl.Model_precache[state.ModelIndex]
			c.cl_pmove.PhysEnts[c.cl_pmove.NumPhysEnts].Origin = state.Origin
			c.cl_pmove.NumPhysEnts++
		}
	}
}

// Calculate the new position of players, without other player clipping
// We do this to set up real player prediction.
// Players are predicted twice, first without clipping other players,
// then with clipping against them.
// This sets up the first phase.
func (c *Client) CL_SetUpPlayerPrediction(dopred bool) {
	var exact player_state_t

	playertime := c.Cls.Realtime - float64(c.Cls.latency) + 0.02
	if playertime > c.Cls.Realtime {
		playertime = c.Cls.Realtime
	}

	frame := &c.Cl.Frames[c.Cl.Parsecount&protocol.UpdateMask]

	for j := 0; j < protocol.MaxClients; j++ {
		pplayer := &c.predicted_players[j]
		state := &frame.Playerstate[j]

		pplayer.active = false

		if state.Messagenum != c.Cl.Parsecount {
			continue // not present this frame
		}

		if state.Modelindex == 0 {
			continue
		}

		pplayer.active = true
		pplayer.flags = state.flags

		// note that the local player is special, since he moves locally
		// we use his last predicted postition
		if j == c.Cl.Playernum {
			pplayer.origin = c.Cl.Frames[c.Cls.Netchan.OutgoingSequence&protocol.UpdateMask].Playerstate[c.Cl.Playernum].Origin
		} else {
			// only predict half the move to minimize overruns
			msec := int(500 * (playertime - state.state_time))
			if msec <= 0 || cl_predictPlayers.Float() == 0 || !dopred || c.Cls.mvdplayback {
				pplayer.origin = state.Origin
			} else {
				// predict players movement
				if msec > 255 {
					msec = 255
				}
				state.command.Msec = byte(msec)

				c.CL_PredictUsercmd(state, &exact, &state.command)
				pplayer.origin = exact.Origin
			}
		}
	}
}

// Builds all the pmove physents for the current frame.
// Note that CL_SetUpPlayerPrediction() must be called first!
// pmove must be setup with world and solid entity hulls before calling
// (via CL_PredictMove)
func (c *Client) CL_SetSolidPlayers(playernum int) {
	if cl_solidPlayers.Float() == 0 {
		return
	}

	for j := 0; j < protocol.MaxClients; j++ {
		pplayer := &c.predicted_players[j]

		if c.cl_pmove.NumPhysEnts == pmove.MaxPhysEnts {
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

		pent := &c.cl_pmove.PhysEnts[c.cl_pmove.NumPhysEnts]
		pent.Model = nil
		pent.Origin = pplayer.origin
		pent.Mins = pmove.PlayerMins
		pent.Maxs = pmove.PlayerMaxs
		c.cl_pmove.NumPhysEnts++
	}
}

// Builds the visedicts array for cl.time
// Made up of: clients, packet_entities, nails, and tents
func (c *Client) CL_EmitEntities() {
	if c.Cls.State != Ca_active {
		return
	}
	if c.Cl.Validsequence == 0 {
		return
	}

	c.CL_ClearScene()

	c.CL_LinkPlayers()
	c.CL_LinkPacketEntities()
	c.CL_LinkProjectiles()
	c.CL_UpdateTEnts()
}

func MVD_TranslateFlags(src int) int {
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

func MVD_AdjustAngle(current, ideal, fraction float32) float32 {
	move := ideal - current
	if move >= 180 {
		move -= 360
	} else if move <= -180 {
		move += 360
	}
	return current + fraction*move
}

func (c *Client) MVD_InitInterpolation() {
	var dist qmath.Vec3

	if c.Cl.Validsequence == 0 {
		return
	}

	if c.nextdemotime <= c.olddemotime {
		return
	}

	frame := &c.Cl.Frames[c.Cl.Parsecount&protocol.UpdateMask]
	oldframe := &c.Cl.Frames[c.Cl.oldparsecount&protocol.UpdateMask]

	// clients
	for i := 0; i < protocol.MaxClients; i++ {
		pplayer := &c.predicted_players[i]
		state := &frame.Playerstate[i]
		oldstate := &oldframe.Playerstate[i]

		if pplayer.predict {
			oldstate.Origin = pplayer.oldo
			oldstate.command.Angles = pplayer.olda
			oldstate.Velocity = pplayer.oldv
		}

		pplayer.predict = false

		tracknum := c.Cam_TrackNum()
		if c.mvd_fixangle&(1<<uint(i)) != 0 {
			if i == tracknum {
				state.command.Angles = c.Cl.viewangles
				state.viewangles = c.Cl.viewangles
			}

			// no angle interpolation
			oldstate.command.Angles = state.command.Angles

			c.mvd_fixangle &^= 1 << uint(i)
		}

		// we dont interpolate ourself if we are spectating
		if i == c.Cl.Playernum && c.Cl.Spectator != 0 {
			continue
		}

		state.Velocity = qmath.Vec3{}

		if state.Messagenum != c.Cl.Parsecount {
			continue // not present this frame
		}

		if oldstate.Messagenum != c.Cl.oldparsecount || oldstate.Messagenum == 0 {
			continue // not present last frame
		}

		if !ISDEAD(state.Frame) && ISDEAD(oldstate.Frame) {
			continue
		}

		dist = qmath.Sub(state.Origin, oldstate.Origin)
		if qmath.Dot(&dist, &dist) > 22500 {
			continue
		}

		pplayer.oldv = qmath.Scale(dist, 1/(c.nextdemotime-c.olddemotime))
		pplayer.oldo = state.Origin
		pplayer.olda = state.command.Angles

		pplayer.oldstate = oldstate
		pplayer.predict = true
	}

	// nails
	for i := 0; i < c.cl_num_projectiles; i++ {
		if !c.Cl.int_projectiles[i].interpolate {
			continue
		}

		c.cl_projectiles[i].origin = c.Cl.int_projectiles[i].origin
	}
}

func (c *Client) MVD_Interpolate() {
	self := &c.Cl.Frames[c.Cl.Parsecount&protocol.UpdateMask].Playerstate[c.Cl.Playernum]
	oldself := &c.Cl.Frames[(c.Cls.Netchan.OutgoingSequence-1)&protocol.UpdateMask].Playerstate[c.Cl.Playernum]

	self.Messagenum = c.Cl.Parsecount

	self.Origin = oldself.Origin
	self.Velocity = oldself.Velocity
	self.viewangles = oldself.viewangles

	if c.mvd_interpolate_old != c.nextdemotime {
		c.mvd_interpolate_old = c.nextdemotime
		c.MVD_InitInterpolation()
	}

	c.CL_ParseClientdata()

	c.Cls.Netchan.OutgoingSequence = c.Cl.Parsecount + 1

	if c.Cl.Validsequence == 0 {
		return
	}

	if c.nextdemotime <= c.olddemotime {
		return
	}

	frame := &c.Cl.Frames[c.Cl.Parsecount&protocol.UpdateMask]
	oldframe := &c.Cl.Frames[c.Cl.oldparsecount&protocol.UpdateMask]

	f := float32(qtext.Bound(0.0, (c.Cls.Demotime-float64(c.olddemotime))/float64(c.nextdemotime-c.olddemotime), 1.0))

	// interpolate nails
	for i := 0; i < c.cl_num_projectiles; i++ {
		if !c.Cl.int_projectiles[i].interpolate {
			continue
		}

		old := &c.cl_oldprojectiles[c.Cl.int_projectiles[i].oldindex]
		for j := 0; j < 3; j++ {
			c.cl_projectiles[i].origin[j] = old.origin[j] + f*(c.Cl.int_projectiles[i].origin[j]-old.origin[j])
		}
	}

	// interpolate clients
	for i := 0; i < protocol.MaxClients; i++ {
		pplayer := &c.predicted_players[i]
		state := &frame.Playerstate[i]
		oldstate := &oldframe.Playerstate[i]

		if pplayer.predict {
			for j := 0; j < 3; j++ {
				state.viewangles[j] = MVD_AdjustAngle(oldstate.command.Angles[j], pplayer.olda[j], f)
				state.Origin[j] = oldstate.Origin[j] + f*(pplayer.oldo[j]-oldstate.Origin[j])
				state.Velocity[j] = oldstate.Velocity[j] + f*(pplayer.oldv[j]-oldstate.Velocity[j])
			}
		}
	}
}

func (c *Client) CL_ClearPredict() {
	c.predicted_players = [protocol.MaxClients]predicted_player{}
	c.mvd_fixangle = 0
}
