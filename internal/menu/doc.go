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

// Package menu is the menu of the client: the main screen and the screens
// under it for the options, the key bindings, the video mode, the player
// setup, the demo list, help and quitting. It changes settings through the
// variables it shows and acts through the command buffer; what it needs from
// the layers above it comes in as a Host, and the server browser it opens as
// a pointer. From menu.c.
package menu
