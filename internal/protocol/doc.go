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

// Package protocol is the QuakeWorld wire format: message and extension
// ids, the limits both sides agree on, the message buffer with its typed
// writes and reads, delta coding of user commands and entities, info
// strings and the checksum of a move. Coordinates and angles of a server
// message are read by the client, because their width depends on the
// extensions of the connection. From protocol.h, com_msg.c and the sizebuf
// and info string parts of common.c.
package protocol
