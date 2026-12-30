// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

// Package classicq embeds the compiled shaders.
package classicq

import "embed"

// Shaders holds the compiled shader blobs.
//
//go:embed shaders/compiled/*.spv shaders/compiled/*.dxil shaders/compiled/*.msl
var Shaders embed.FS
