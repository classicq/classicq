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

// Package browser is the server browser: a screen that lists the QuakeWorld
// servers the master servers know of, in tabs with filters and a list of
// friends, and connects to the one picked, directly or through a QTV proxy.
// Under it a scanner asks the masters, or a list over HTTP when none of them
// answers, and queries and pings every server from a goroutine of its own.
// From server_browser.c, server_browser_qtv.c, serverscanner.c and httplist.c.
package browser
