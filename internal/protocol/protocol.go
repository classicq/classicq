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

// Version is the protocol version the client speaks.
const Version = 28

// Default UDP ports.
const (
	PortClient = 27001
	PortMaster = 27000
	PortServer = 27500
)

// Sizes the protocol fixes.
const (
	MaxClients   = 32
	UpdateBackup = 64 // updates kept for delta coding, a power of two
	UpdateMask   = UpdateBackup - 1
)

// Message size limits.
const (
	MaxMsgLen   = 1450 // max length of a reliable message
	MaxDatagram = 1450 // max length of unreliable message
)

// Limits of one level.
const (
	MaxLightStyles = 64
	MaxModels      = 2048 // above 256 needs FTEXModelDouble
	MaxSounds      = 256  // sound index is still a byte everywhere
	MaxStyleString = 64   // longest light style
)

// Ids of out of band messages, the byte after the -1 sequence.
// M is a master, S a server, C a client, A any of them.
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

// Server to client message ids.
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
	SvcIntermission        = 30 // [coord3] origin [angle3] angles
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

// Message ids of the FTE extensions, with the FTEX bit that turns each on.
const (
	SvcFTESpawnStatic2    = 21 // FTEXSpawnBaseline2
	SvcFTELightStyleCol   = 57 // FTEXLightStyleColour
	SvcFTEModelListShort  = 60 // FTEXModelDouble
	SvcFTESpawnBaseline2  = 66 // FTEXSpawnBaseline2
	SvcFTEUpdateStatFloat = 79 // FTEXCSQC
)

// SvcQizmoVoice is voice data relayed by a Qizmo proxy.
const SvcQizmoVoice = 83

// Client to server message ids.
const (
	ClcBad       = 0
	ClcNop       = 1
	ClcMove      = 3 // [byte] checksum [byte] lost packets [UserCmd] the last three
	ClcStringCmd = 4 // [string] message
	ClcDelta     = 5 // [byte] sequence number, requests delta compression of message
	ClcTMove     = 6 // teleport request, spectator only
	ClcUpload    = 7 // a piece of a file for the server
)

// Flags of SvcPlayerInfo, one for each optional field. The player number,
// the flags, the origin and the frame are always sent.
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

// Player move types, three bits of the playerinfo flags.
const (
	PMCNormal         = 0 // normal ground movement
	PMCNormalJumpHeld = 1 // a fake move type for jump debouncing
	PMCOldSpectator   = 2 // fly through walls (QW compatibility mode)
	PMCSpectator      = 3 // fly through walls
	PMCFly            = 4 // fly, bump into walls
)

// Fields present in the player delta of an MVD demo.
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

// Flags of SvcSound. The word they sit in has the channel in bits 0-2 and
// the entity in bits 3-12. A sound with no channel is a local one.
const (
	SndVolume      = 1 << 15 // a byte
	SndAttenuation = 1 << 14 // a byte

	DefaultSoundVolume      = 255
	DefaultSoundAttenuation = 1.0
)

// Temp entity events of SvcTempEntity.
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

// Print levels of SvcPrint.
const (
	PrintLow    = 0 // pickup messages
	PrintMedium = 1 // death messages
	PrintHigh   = 2 // critical messages
	PrintChat   = 3 // chat messages
)

// GameType is the kind of game a server runs, told by its deathmatch key.
type GameType int

// The game types.
const (
	GameCoop GameType = iota
	GameDeathmatch
)

// ZQuake protocol extensions, the bits of the *z_ext serverinfo key.
const (
	ZExtPMType      = 1 << 0
	ZExtPMTypeNew   = 1 << 1
	ZExtServerTime  = 1 << 3
	ZExtJoinObserve = 1 << 5
	ZExtSupported   = ZExtPMType | ZExtPMTypeNew | ZExtServerTime | ZExtJoinObserve
)

// Ids of the protocol extensions a server lists in its challenge.
const (
	ExtHuff = 0x46465548
	ExtFTEX = 0x58455446
	ExtFTE2 = 0x32455446
	ExtMVD1 = 0x3144564D // 'MVD1' little-endian, mvdsv 2017+
)

// Bits of the ExtMVD1 extension.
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

// Bits of the ExtFTEX extension, and what this client asks for.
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

// Kinds of records in a demo file. From DemMultiple on they are MVD only.
const (
	DemCmd      = 0
	DemRead     = 1
	DemSet      = 2
	DemMultiple = 3
	DemSingle   = 4
	DemStats    = 5
	DemAll      = 6
)
