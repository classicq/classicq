// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

// Package netchan is the QuakeWorld network channel: packets with sequence
// numbers and acknowledgements, one reliable message in flight at a time,
// and the optional Huffman compression of the payload. It also holds the
// client and server sockets with the loopback between them and turns text
// into addresses. From net.c, net_chan.c and huffman.c.
package netchan
