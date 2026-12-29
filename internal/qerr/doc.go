// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

// Package qerr is the way out of a frame that cannot go on: an error that
// ends the game in progress and returns to the main loop, where the client
// keeps running at the console. Errors the process cannot survive go to
// sys.Fatalf instead. Reporting and recovery belong to the host. From
// Host_Error and the host_abort jump of host.c.
package qerr
