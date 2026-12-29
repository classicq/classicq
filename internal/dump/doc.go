// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

// Package dump writes the state dump that the parity harness compares
// between the Go client and the C reference: one record per line, floats as
// the hex of their bits. The records that read the client state are written
// by the client; this package has the file, the header and the records
// that need no client state. It costs nothing while no dump is open.
package dump
