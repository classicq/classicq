// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

// Package sound plays the sound effects of the game. A Mixer loads wav
// files from the search path, keeps the channels they play on, places each
// around the listener and mixes them into 16 bit samples for an SDL audio
// stream. It tops up the stream from the main thread once per frame. There
// is no music and no format other than wav. From snd_main.c, snd_mem.c,
// snd_mix.c and snd_sdl.c.
package sound
