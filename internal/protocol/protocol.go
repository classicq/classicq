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

package protocol

import "github.com/classicq/classicq/internal/qmath"

// protocol.h -- communications protocols

const (
	Version   = 28
	CheckHash = 0x5157
)

const (
	PortClient = 27001
	PortMaster = 27000
	PortServer = 27500
)

// out of band message id bytes
// M = master, S = server, C = client, A = any
const (
	S2CChallenge     = 'c'
	S2CConnection    = 'j'
	A2APing          = 'k' // respond with an A2A_ACK
	A2AAck           = 'l' // general acknowledgement without info
	A2ANack          = 'm' // [+ comment] general failure
	A2AEcho          = 'e' // for echoing
	A2CPrint         = 'n' // print a message on client
	S2MHeartbeat     = 'a' // + serverinfo + userlist + fraglist
	A2CClientCommand = 'B' // + command line
	S2MShutdown      = 'C'
)

// server to client
const (
	SvcBad                 = 0
	SvcNop                 = 1
	SvcDisconnect          = 2
	SvcUpdateStat          = 3  // [byte] [byte]
	SvcSetView             = 5  // [short] entity number
	SvcSound               = 6  // <see code>
	SvcTime                = 7  // [float] server time
	SvcPrint               = 8  // [byte] id [string] null terminated string
	SvcStuffText           = 9  // [string] stuffed into client's console buffer
	SvcSetAngle            = 10 // [angle3] set the view angle to this absolute value
	SvcServerData          = 11 // [long] protocol ...
	SvcLightStyle          = 12 // [byte] [string]
	SvcUpdateFrags         = 14 // [byte] [short]
	SvcStopSound           = 16 // <see code>
	SvcDamage              = 19
	SvcSpawnStatic         = 20
	SvcSpawnBaseline       = 22
	SvcTempEntity          = 23 // variable
	SvcSetPause            = 24 // [byte] on / off
	SvcCenterPrint         = 26 // [string] to put in center of the screen
	SvcKilledMonster       = 27
	SvcFoundSecret         = 28
	SvcSpawnStaticSound    = 29 // [coord3] [byte] samp [byte] vol [byte] aten
	SvcIntermission        = 30 // [vec3_t] origin [vec3_t] angle
	SvcFinale              = 31 // [string] text
	SvcCDTrack             = 32 // [byte] track
	SvcSellScreen          = 33
	SvcSmallKick           = 34 // set client punchangle to 2
	SvcBigKick             = 35 // set client punchangle to 4
	SvcUpdatePing          = 36 // [byte] [short]
	SvcUpdateEnterTime     = 37 // [byte] [float]
	SvcUpdateStatLong      = 38 // [byte] [long]
	SvcMuzzleFlash         = 39 // [short] entity
	SvcUpdateUserInfo      = 40 // [byte] slot [long] uid [string] userinfo
	SvcDownload            = 41 // [short] size [size bytes]
	SvcPlayerInfo          = 42 // variable
	SvcNails               = 43 // [byte] num [48 bits] xyzpy 12 12 12 4 8
	SvcChokeCount          = 44 // [byte] packets choked
	SvcModelList           = 45 // [strings]
	SvcSoundList           = 46 // [strings]
	SvcPacketEntities      = 47 // [...]
	SvcDeltaPacketEntities = 48 // [...]
	SvcMaxSpeed            = 49 // maxspeed change, for prediction
	SvcEntGravity          = 50 // gravity change, for prediction
	SvcSetInfo             = 51 // setinfo on a client
	SvcServerInfo          = 52 // serverinfo
	SvcUpdatePL            = 53 // [byte] [byte]
	SvcNails2              = 54
)

// FTE extensions
const (
	SvcFTESpawnStatic2    = 21 // FTEX_SPAWNBASELINE2 (FTE_PEXT_SPAWNSTATIC2)
	SvcFTELightStyleCol   = 57 // FTEX_LIGHTSTYLECOLOUR
	SvcFTEModelListShort  = 60 // FTEX_MODELDOUBLE
	SvcFTESpawnBaseline2  = 66 // FTEX_SPAWNSTATIC2 || FTEX_REPLACEMENTDELTAS
	SvcFTEUpdateStatFloat = 79 // FTEX_CSQC
)

// Qizmo extensions
const SvcQizmoVoice = 83

// client to server
const (
	ClcBad       = 0
	ClcNop       = 1
	ClcMove      = 3 // [[usercmd_t]
	ClcStringCmd = 4 // [string] message
	ClcDelta     = 5 // [byte] sequence number, requests delta compression of message
	ClcTMove     = 6 // teleport request, spectator only
	ClcUpload    = 7 // teleport request, spectator only
)

// playerinfo flags from server
// playerinfo always sends: playernum, flags, origin[] and framenumber
const (
	PFMsec        = 1 << 0
	PFCommand     = 1 << 1
	PFVelocity1   = 1 << 2
	PFVelocity2   = 1 << 3
	PFVelocity3   = 1 << 4
	PFModel       = 1 << 5
	PFSkinNum     = 1 << 6
	PFEffects     = 1 << 7
	PFWeaponFrame = 1 << 8  // only sent for view player
	PFDead        = 1 << 9  // don't block movement any more
	PFGib         = 1 << 10 // offset the view height differently

	// bits 11..13 are player move type bits
	PFPMCShift = 11
	PFPMCMask  = 7

	PFExtraPFS = 1 << 15
	PFTransZ   = 1 << 17
)

// player move types
const (
	PMCNormal         = 0 // normal ground movement
	PMCNormalJumpHeld = 1 // a fake move type for jump debouncing
	PMCOldSpectator   = 2 // fly through walls (QW compatibility mode)
	PMCSpectator      = 3 // fly through walls
	PMCFly            = 4 // fly, bump into walls
)

// if the high bit of the client to server byte is set, the low bits are
// client move cmd bits
// ms and angle2 are always sent, the others are optional
const (
	CMAngle1  = 1 << 0
	CMAngle3  = 1 << 1
	CMForward = 1 << 2
	CMSide    = 1 << 3
	CMUp      = 1 << 4
	CMButtons = 1 << 5
	CMImpulse = 1 << 6
	CMAngle2  = 1 << 7
)

const (
	DFOrigin      = 1
	DFAngles      = 1 << 3
	DFEffects     = 1 << 6
	DFSkinNum     = 1 << 7
	DFDead        = 1 << 8
	DFGib         = 1 << 9
	DFWeaponFrame = 1 << 10
	DFModel       = 1 << 11
)

// the first 16 bits of a packetentities update holds 9 bits of entity number
// and 7 bits of flags
const (
	UOrigin1  = 1 << 9
	UOrigin2  = 1 << 10
	UOrigin3  = 1 << 11
	UAngle2   = 1 << 12
	UFrame    = 1 << 13
	URemove   = 1 << 14 // REMOVE this entity, don't add it
	UMoreBits = 1 << 15

	// if MOREBITS is set, these additional flags are read in next
	UAngle1   = 1 << 0
	UAngle3   = 1 << 1
	UModel    = 1 << 2
	UColormap = 1 << 3
	USkin     = 1 << 4
	UEffects  = 1 << 5
	USolid    = 1 << 6 // the entity should be solid for prediction
)

// FTE extensions
const (
	FTEUEvenMore = 1 << 7

	FTEU2Scale      = 1 << 0
	FTEU2Trans      = 1 << 1
	FTEU2Fatness    = 1 << 2
	FTEU2ModelDbl   = 1 << 3
	FTEU2Unused1    = 1 << 4
	FTEU2EntityDbl  = 1 << 5
	FTEU2EntityDbl2 = 1 << 6
	FTEU2YetMore    = 1 << 7
	FTEU2DrawFlags  = 1 << 8
	FTEU2AbsLight   = 1 << 9
	FTEU2ColourMod  = 1 << 10
	FTEU2DPFlags    = 1 << 11
	FTEU2TagInfo    = 1 << 12
	FTEU2Light      = 1 << 13
	FTEU2Effect16   = 1 << 14
	FTEU2FarMore    = 1 << 15
)

// a sound with no channel is a local only sound
// the sound field has bits 0-2: channel, 3-12: entity
const (
	SndVolume      = 1 << 15 // a byte
	SndAttenuation = 1 << 14 // a byte

	DefaultSoundVolume      = 255
	DefaultSoundAttenuation = 1.0
)

// temp entity events
const (
	TESpike          = 0
	TESuperSpike     = 1
	TEGunshot        = 2
	TEExplosion      = 3
	TETarExplosion   = 4
	TELightning1     = 5
	TELightning2     = 6
	TEWizSpike       = 7
	TEKnightSpike    = 8
	TELightning3     = 9
	TELavaSplash     = 10
	TETeleport       = 11
	TEBlood          = 12
	TELightningBlood = 13
)

// ZQuake protocol extensions (*z_ext serverinfo key)
const (
	ZExtPMType      = 1 << 0
	ZExtPMTypeNew   = 1 << 1
	ZExtServerTime  = 1 << 3
	ZExtJoinObserve = 1 << 5
	ZExtSupported   = ZExtPMType | ZExtPMTypeNew | ZExtServerTime | ZExtJoinObserve
)

const (
	ExtHuff = 0x46465548
	ExtFTEX = 0x58455446
	ExtFTE2 = 0x32455446
	ExtMVD1 = 0x3144564D // 'MVD1' little-endian, mvdsv 2017+
)

// MVD-specific extensions (QW_PROTOEXT_MVD1)
const (
	MVD1FloatCoords       = 1 << 0
	MVD1HighLagTeleport   = 1 << 1
	MVD1ServerSideWeapon  = 1 << 2
	MVD1DebugAntilag      = 1 << 3
	MVD1DebugWeapon       = 1 << 4
	MVD1HiddenMessages    = 1 << 5
	MVD1ServerSideWeapon2 = 1 << 6
	MVD1AntilagClientPos  = 1 << 7
)

const (
	FTEXScale            = 0x00000002
	FTEXLightStyleColour = 0x00000004
	FTEXTrans            = 0x00000008
	FTEXFatness          = 0x00000100
	FTEXModelDouble      = 0x00001000
	FTEXEntityDbl        = 0x00002000
	FTEXEntityDbl2       = 0x00004000
	FTEXFloatCoords      = 0x00008000
	FTEXColourMod        = 0x00080000
	FTEXSpawnBaseline2   = 0x00400000
	FTEXChunkedDownloads = 0x20000000
	FTEXCSQC             = 0x40000000

	FTEXSupported = FTEXFloatCoords |
		FTEXChunkedDownloads |
		FTEXModelDouble |
		FTEXSpawnBaseline2 |
		FTEXTrans |
		FTEXColourMod |
		FTEXScale |
		FTEXFatness |
		FTEXLightStyleColour |
		FTEXEntityDbl |
		FTEXEntityDbl2

	FTE2Supported = 0
	MVD1Supported = 0
)

/*
==========================================================
  ELEMENTS COMMUNICATED ACROSS THE NET
==========================================================
*/

const (
	MaxClients   = 32
	UpdateBackup = 64 // copies of entity_state_t to keep buffered (must be power of two)
	UpdateMask   = UpdateBackup - 1
)

// EntityState is the information conveyed from the server in an update
// message
type EntityState struct {
	Number     int // edict index
	Flags      int // nolerp, etc
	Origin     qmath.Vec3
	Angles     qmath.Vec3
	ModelIndex int
	Frame      int
	Colormap   int
	SkinNum    int
	Effects    int
}

const (
	MaxMVDPacketEntities = 300
	MaxPacketEntities    = 64
)

type PacketEntities struct {
	Count    int
	Entities [MaxMVDPacketEntities]EntityState
}

type UserCmd struct {
	Msec                          byte
	Angles                        qmath.Vec3
	ForwardMove, SideMove, UpMove int16
	Buttons                       byte
	Impulse                       byte
}

// usercmd button bits
const (
	ButtonAttack = 1 << 0
	ButtonJump   = 1 << 1
	ButtonUse    = 1 << 2
)

const (
	DemCmd      = 0
	DemRead     = 1
	DemSet      = 2
	DemMultiple = 3
	DemSingle   = 4
	DemStats    = 5
	DemAll      = 6
)
