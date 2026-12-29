// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

// Package pmove is the QuakeWorld player movement: a move takes the state
// of a player, the solid things around them and a user command, and leaves
// the player where the command takes them. Client prediction runs the same
// moves as the server. The package also has the traces through clipping
// hulls that the movement is built on. From pmove.c and pmovetst.c.
package pmove
