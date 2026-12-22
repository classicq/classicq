// Copyright (C) 2026 classicQ contributors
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

// Package client is the QuakeWorld client. A Client keeps the connection to
// a server or the demo that stands in for one, parses what comes in, predicts
// the player's own movement, follows other players as a spectator, turns the
// player's input into movement commands, and fills the scene the renderer
// draws; around that are the demos, the team messages and the match tools.
// The host owns the one Client and calls it three times a frame. The status
// bar, the menu and the console are not here: they read the client's state.
// From cl_*.c, teamplay.c, match_tools.c, netqw.c, fmod.c, ruleset.c and
// utils.c.
package client
