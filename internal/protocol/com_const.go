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

// common.h
const (
	MAX_MSGLEN   = 1450 // max length of a reliable message
	MAX_DATAGRAM = 1450 // max length of unreliable message

	// per-level limits
	MAX_LIGHTSTYLES = 64
	MAX_MODELS      = 2048 // >256 requires FTEX_MODELDOUBLE on the wire
	MAX_SOUNDS      = 256  // sound index is still a byte everywhere

	SAVEGAME_COMMENT_LENGTH = 39

	MAX_STYLESTRING = 64

	// stats are integers communicated to the client by the server
	MAX_CL_STATS       = 32
	STAT_HEALTH        = 0
	STAT_WEAPON        = 2
	STAT_AMMO          = 3
	STAT_ARMOR         = 4
	STAT_SHELLS        = 6
	STAT_NAILS         = 7
	STAT_ROCKETS       = 8
	STAT_CELLS         = 9
	STAT_ACTIVEWEAPON  = 10
	STAT_TOTALSECRETS  = 11
	STAT_TOTALMONSTERS = 12
	STAT_SECRETS       = 13 // bumped on client side by svc_foundsecret
	STAT_MONSTERS      = 14 // bumped by svc_killedmonster
	STAT_ITEMS         = 15
	STAT_VIEWHEIGHT    = 16 // Z_EXT_VIEWHEIGHT protocol extension
	STAT_TIME          = 17 // Z_EXT_SERVERTIME protocol extension

	// item flags
	IT_SHOTGUN          = 1
	IT_SUPER_SHOTGUN    = 2
	IT_NAILGUN          = 4
	IT_SUPER_NAILGUN    = 8
	IT_GRENADE_LAUNCHER = 16
	IT_ROCKET_LAUNCHER  = 32
	IT_LIGHTNING        = 64
	IT_SUPER_LIGHTNING  = 128
	IT_SHELLS           = 256
	IT_NAILS            = 512
	IT_ROCKETS          = 1024
	IT_CELLS            = 2048
	IT_AXE              = 4096
	IT_ARMOR1           = 8192
	IT_ARMOR2           = 16384
	IT_ARMOR3           = 32768
	IT_SUPERHEALTH      = 65536
	IT_KEY1             = 131072
	IT_KEY2             = 262144
	IT_INVISIBILITY     = 524288
	IT_INVULNERABILITY  = 1048576
	IT_SUIT             = 2097152
	IT_QUAD             = 4194304
	IT_SIGIL1           = 1 << 28
	IT_SIGIL2           = 1 << 29
	IT_SIGIL3           = 1 << 30
	IT_SIGIL4           = 1 << 31

	// print flags
	PRINT_LOW    = 0 // pickup messages
	PRINT_MEDIUM = 1 // death messages
	PRINT_HIGH   = 2 // critical messages
	PRINT_CHAT   = 3 // chat messages

	// game types sent by serverinfo
	GAME_COOP       = 0
	GAME_DEATHMATCH = 1

	MAX_INFO_STRING       = 196
	MAX_SERVERINFO_STRING = 512
	MAX_LOCALINFO_STRING  = 32768
)
