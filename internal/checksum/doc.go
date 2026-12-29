// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

// Package checksum has the two checksums the QuakeWorld protocol uses: the
// 16 bit CRC of the network code and the MD4 of the maps, folded to 32 bits
// the way the client reports it. From crc.c and mdfour.c.
package checksum
