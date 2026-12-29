// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

// Package browser is the server browser: a screen that lists the QuakeWorld
// servers the master servers know of, in tabs with filters and a list of
// friends, and connects to the one picked, directly or through a QTV proxy.
// Under it a scanner asks the masters, or a list over HTTP when none of them
// answers, and queries and pings every server from a goroutine of its own.
// From server_browser.c, server_browser_qtv.c, serverscanner.c and httplist.c.
package browser
