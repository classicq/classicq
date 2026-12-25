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

// Stats are integers the server keeps the client informed of.
const (
	MaxStats          = 32
	StatHealth        = 0
	StatWeapon        = 2
	StatAmmo          = 3
	StatArmor         = 4
	StatShells        = 6
	StatNails         = 7
	StatRockets       = 8
	StatCells         = 9
	StatActiveWeapon  = 10
	StatTotalSecrets  = 11
	StatTotalMonsters = 12
	StatSecrets       = 13 // bumped by the client on SvcFoundSecret
	StatMonsters      = 14 // bumped by the client on SvcKilledMonster
	StatItems         = 15
	StatViewHeight    = 16 // sent with the view height extension
	StatTime          = 17 // sent with ZExtServerTime
)

// Item bits of StatItems.
const (
	ItemShotgun         = 1
	ItemSuperShotgun    = 2
	ItemNailgun         = 4
	ItemSuperNailgun    = 8
	ItemGrenadeLauncher = 16
	ItemRocketLauncher  = 32
	ItemLightning       = 64
	ItemSuperLightning  = 128
	ItemShells          = 256
	ItemNails           = 512
	ItemRockets         = 1024
	ItemCells           = 2048
	ItemAxe             = 4096
	ItemArmor1          = 8192
	ItemArmor2          = 16384
	ItemArmor3          = 32768
	ItemSuperHealth     = 65536
	ItemKey1            = 131072
	ItemKey2            = 262144
	ItemInvisibility    = 524288
	ItemInvulnerability = 1048576
	ItemSuit            = 2097152
	ItemQuad            = 4194304
	ItemSigil1          = 1 << 28
	ItemSigil2          = 1 << 29
	ItemSigil3          = 1 << 30
	ItemSigil4          = 1 << 31
)
