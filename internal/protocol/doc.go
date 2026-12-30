// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

// Package protocol is the QuakeWorld wire format: message and extension
// ids, the limits both sides agree on, the message buffer with its typed
// writes and reads, delta coding of user commands and entities, info
// strings and the checksum of a move. Coordinates and angles of a server
// message are read by the client, because their width depends on the
// extensions of the connection. From protocol.h, com_msg.c and the sizebuf
// and info string parts of common.c.
package protocol
