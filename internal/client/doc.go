// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

// Package client is the QuakeWorld client. A Client keeps the connection to
// a server or the demo that stands in for one, parses what comes in, predicts
// the player's own movement, follows other players as a spectator, turns the
// player's input into movement commands, and fills the scene the renderer
// draws. Around that are the demos, the team messages and the match tools.
// The host owns the one Client and calls it three times a frame. The status
// bar, the menu and the console are not here: they read the client's state.
// From cl_*.c, teamplay.c, match_tools.c, netqw.c, fmod.c, ruleset.c and
// utils.c.
package client
