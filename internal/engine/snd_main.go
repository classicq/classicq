// Copyright (C) 1996-1997 Id Software, Inc.
// Copyright (C) 2005-2012 Mark Olsen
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

package engine

import (
	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// snd_dma.c -- main control for any streaming sound output device

const sound_nominal_clip_dist = 1000.0

const MAX_SFX = 512

var bgmvolume = cvar.Var{Name: "bgmvolume", Default: "1", Flags: cvar.Archive}
var s_volume = cvar.Var{Name: "volume", Default: "0.2", Flags: cvar.Archive}
var s_nosound = cvar.Var{Name: "s_nosound", Default: "0"}
var s_precache = cvar.Var{Name: "s_precache", Default: "1"}
var s_loadas8bit = cvar.Var{Name: "s_loadas8bit", Default: "0"}
var s_khz = cvar.Var{Name: "s_khz", Default: "11"}
var s_ambientlevel = cvar.Var{Name: "s_ambientlevel", Default: "1"}
var s_ambientfade = cvar.Var{Name: "s_ambientfade", Default: "100"}
var s_show = cvar.Var{Name: "s_show", Default: "0"}
var s_swapstereo = cvar.Var{Name: "s_swapstereo", Default: "0"}
var s_driver = cvar.Var{Name: "s_driver", Default: "auto"}

type SoundDriver struct {
	name     string
	init     *SoundInitFunc
	cvarinit *SoundCvarInitFunc
}

var SNDSDL_CvarInit SoundCvarInitFunc
var SNDSDL_Init SoundInitFunc

var sounddrivers = [...]SoundDriver{
	{"SDL", &SNDSDL_Init, &SNDSDL_CvarInit},
}

const NUMSOUNDDRIVERS = len(sounddrivers)

// ====================================================================
// User-setable variables
// ====================================================================

func (m *Mixer) S_SoundInfo_f() {
	if m.sound_started == 0 || m.soundcard == nil {
		console.Printf("sound system not started\n")
		return
	}
	console.Printf("%s driver\n", m.soundcard.drivername)
	console.Printf("%5d stereo\n", m.soundcard.channels-1)
	console.Printf("%5d samplebits\n", m.soundcard.samplebits)
	console.Printf("%5d speed\n", m.soundcard.speed)
	console.Printf("%5d total_channels\n", m.total_channels)
}

func (m *Mixer) S_InitDriver() {
	rc := false
	var i int
	var rate uint

	if !m.snd_initialized {
		return
	}

	// -nodisplay runs without SDL (see vid_sdl.go): no driver
	if vid_nodisplay {
		console.ErrorPrintf("Unable to initialise sound output.\n")
		m.sound_started = 0
		return
	}

	m.paintedtime = 0

	if s_khz.Float() == 44 {
		rate = 44100
	} else if s_khz.Float() == 22 {
		rate = 22050
	} else {
		rate = 11025
	}

	m.soundcard = &SoundCard{}
	for i = 0; i < NUMSOUNDDRIVERS; i++ {
		if *sounddrivers[i].init != nil {
			if qtext.CompareFold(s_driver.String(), "auto") != 0 {
				if qtext.CompareFold(sounddrivers[i].name, s_driver.String()) != 0 {
					continue
				}
			}

			*m.soundcard = SoundCard{}
			rc = (*sounddrivers[i].init)(m.soundcard, int(rate), 2, 16)
			if rc {
				m.soundcard.drivername = sounddrivers[i].name
				break
			}
		}
	}

	if i == NUMSOUNDDRIVERS {
		m.soundcard = nil
	}

	if !rc {
		console.ErrorPrintf("Unable to initialise sound output.\n")
		if qtext.CompareFold(s_driver.String(), "auto") != 0 {
			console.Printf("WARNING: You have specified a custom s_driver which may be the cause of failure. Try setting it to \"auto\"\n")
		}
		m.soundcard = nil
		m.sound_started = 0
		return
	}

	m.sound_started = 1
}

func (m *Mixer) S_ShutdownDriver() {
	if m.sound_started == 0 {
		return
	}

	m.sound_started = 0

	m.soundcard.Shutdown(m.soundcard)

	m.soundcard = nil
}

func (m *Mixer) SND_Restart_f() {
	var i int

	m.S_StopAllSounds(true)
	m.S_ShutdownDriver()

	for i = 0; i < m.num_sfx; i++ {
		m.known_sfx[i].sfxcache = nil
	}

	if s_nosound.Float() == 0 {
		m.S_InitDriver()

		for i = 0; i < m.num_sfx; i++ {
			m.S_LoadSound(&m.known_sfx[i])
		}

		m.S_StopAllSounds(true)
	}
}

func (m *Mixer) S_CvarInit() {
	var i int

	cvar.SetGroup(cvar.GroupSound)
	cvar.Register(&bgmvolume)
	cvar.Register(&s_volume)
	cvar.Register(&s_nosound)
	cvar.Register(&s_precache)
	cvar.Register(&s_loadas8bit)
	cvar.Register(&s_khz)
	cvar.Register(&s_ambientlevel)
	cvar.Register(&s_ambientfade)
	cvar.Register(&s_show)
	cvar.Register(&s_swapstereo)
	cvar.Register(&s_driver)

	cvar.ResetGroup()

	// compatibility with old configs
	cmd.AddLegacy("volume", "s_volume")
	cmd.AddLegacy("nosound", "s_nosound")
	cmd.AddLegacy("precache", "s_precache")
	cmd.AddLegacy("loadas8bit", "s_loadas8bit")
	cmd.AddLegacy("ambient_level", "s_ambientlevel")
	cmd.AddLegacy("ambient_fade", "s_ambientfade")
	cmd.AddLegacy("snd_show", "s_show")

	cmd.AddCommand("snd_restart", m.SND_Restart_f)
	cmd.AddCommand("play", m.S_Play_f)
	cmd.AddCommand("playvol", m.S_PlayVol_f)
	cmd.AddCommand("stopsound", m.S_StopAllSounds_f)
	cmd.AddCommand("soundlist", m.S_SoundList_f)
	cmd.AddCommand("soundinfo", m.S_SoundInfo_f)

	for i = 0; i < NUMSOUNDDRIVERS; i++ {
		if *sounddrivers[i].cvarinit != nil {
			(*sounddrivers[i].cvarinit)()
		}
	}

	m.snd_initialized = true
}

func (m *Mixer) S_Init() {
	if s_nosound.Float() == 0 {
		m.S_InitDriver()
	}

	SND_InitScaletable()

	m.known_sfx = make([]sfx_t, MAX_SFX)

	m.num_sfx = 0

	m.ambient_sfx[model.AmbientWater] = m.S_PrecacheSound("ambience/water1.wav")
	m.ambient_sfx[model.AmbientSky] = m.S_PrecacheSound("ambience/wind2.wav")

	m.S_StopAllSounds(true)
}

// =======================================================================
// Shutdown sound engine
// =======================================================================

func (m *Mixer) S_Shutdown() {
	m.S_ShutdownDriver()
	m.known_sfx = nil
}

// =======================================================================
// Load a sound
// =======================================================================

func (m *Mixer) S_FindName(name string) *sfx_t {
	var i int
	var sfx *sfx_t

	if len(name) >= qtext.MaxQPath {
		sys.Fatalf("Sound name too long: %s", name)
	}

	// see if already loaded
	for i = 0; i < m.num_sfx; i++ {
		if m.known_sfx[i].name == name {
			return &m.known_sfx[i]
		}
	}

	if m.num_sfx == MAX_SFX {
		sys.Fatalf("S_FindName: out of sfx_t")
	}

	sfx = &m.known_sfx[i]
	sfx.name = name

	m.num_sfx++

	return sfx
}

func (m *Mixer) S_PrecacheSound(name string) *sfx_t {
	sfx := m.S_FindName(name)

	// cache it in
	if s_precache.Float() != 0 {
		m.S_LoadSound(sfx)
	}

	return sfx
}

//=============================================================================

func (m *Mixer) SND_PickChannel(entnum, entchannel int) *channel_t {
	var ch_idx, first_to_die, life_left int

	// Check for replacement sound, or find the best one to replace
	first_to_die = -1
	life_left = 0x7fffffff
	for ch_idx = model.NumAmbients; ch_idx < model.NumAmbients+MAX_DYNAMIC_CHANNELS; ch_idx++ {
		if entchannel != 0 && // channel 0 never overrides
			m.channels[ch_idx].entnum == entnum &&
			(m.channels[ch_idx].entchannel == entchannel || entchannel == -1) { // always override sound from same entity
			first_to_die = ch_idx
			break
		}

		// don't let monster sounds override player sounds
		if m.channels[ch_idx].entnum == m.ViewEntity && entnum != m.ViewEntity && m.channels[ch_idx].sfx != nil {
			continue
		}

		if m.channels[ch_idx].end-m.paintedtime < life_left {
			life_left = m.channels[ch_idx].end - m.paintedtime
			first_to_die = ch_idx
		}
	}

	if first_to_die == -1 {
		return nil
	}

	if m.channels[first_to_die].sfx != nil {
		m.channels[first_to_die].sfx = nil
	}

	return &m.channels[first_to_die]
}

func (m *Mixer) SND_Spatialize(ch *channel_t) {
	var dot, dist, lscale, rscale, scale float32
	var source_vec qmath.Vec3

	// anything coming from the view entity will always be full volume
	if ch.entnum == m.ViewEntity {
		ch.leftvol = ch.master_vol
		ch.rightvol = ch.master_vol
		return
	}

	// calculate stereo seperation and distance attenuation

	source_vec = qmath.Sub(ch.origin, m.listener_origin)

	dist = source_vec.Normalize() * ch.dist_mult
	dot = qmath.Dot(&m.listener_right, &source_vec)

	if m.soundcard.channels == 1 {
		rscale = 1.0
		lscale = 1.0
	} else {
		rscale = float32(1.0 + float64(dot))
		lscale = float32(1.0 - float64(dot))
	}

	// add in distance effect
	scale = float32((1.0 - float64(dist)) * float64(rscale))
	ch.rightvol = int(float32(ch.master_vol) * scale)
	if ch.rightvol < 0 {
		ch.rightvol = 0
	}

	scale = float32((1.0 - float64(dist)) * float64(lscale))
	ch.leftvol = int(float32(ch.master_vol) * scale)
	if ch.leftvol < 0 {
		ch.leftvol = 0
	}
}

// =======================================================================
// Start a sound effect
// =======================================================================

func (m *Mixer) S_StartSound(entnum, entchannel int, sfx *sfx_t, origin qmath.Vec3, fvol, attenuation float32) {
	var target_chan, check *channel_t
	var sc *sfxcache_t
	var vol, ch_idx, skip int

	if m.sound_started == 0 {
		return
	}

	if sfx == nil {
		return
	}

	if s_nosound.Float() != 0 {
		return
	}

	vol = int(fvol * 255)

	// pick a channel to play on
	target_chan = m.SND_PickChannel(entnum, entchannel)
	if target_chan == nil {
		return
	}

	// spatialize
	*target_chan = channel_t{}
	target_chan.origin = origin
	target_chan.dist_mult = attenuation / sound_nominal_clip_dist
	target_chan.master_vol = vol
	target_chan.entnum = entnum
	target_chan.entchannel = entchannel
	m.SND_Spatialize(target_chan)

	if target_chan.leftvol == 0 && target_chan.rightvol == 0 {
		return // not audible at all
	}

	// new channel
	sc = m.S_LoadSound(sfx)
	if sc == nil {
		target_chan.sfx = nil
		return // couldn't load the sound's data
	}

	target_chan.sfx = sfx
	target_chan.pos = 0
	target_chan.end = m.paintedtime + sc.length

	// if an identical sound has also been started this frame, offset the pos
	// a bit to keep it from just making the first one louder
	for ch_idx = model.NumAmbients; ch_idx < model.NumAmbients+MAX_DYNAMIC_CHANNELS; ch_idx++ {
		check = &m.channels[ch_idx]
		if check == target_chan {
			continue
		}
		if check.sfx == sfx && check.pos == 0 {
			skip = sys.Rand() % int(0.1*float64(m.soundcard.speed))
			if skip >= target_chan.end {
				skip = target_chan.end - 1
			}
			target_chan.pos += skip
			target_chan.end -= skip
			break
		}
	}

}

func (m *Mixer) S_StopSound(entnum, entchannel int) {
	var i int

	for i = 0; i < MAX_DYNAMIC_CHANNELS; i++ {
		if m.channels[i].entnum == entnum && m.channels[i].entchannel == entchannel {
			m.channels[i].end = 0
			m.channels[i].sfx = nil
			break
		}
	}

}

func (m *Mixer) S_StopAllSounds(clear bool) {

	m.total_channels = MAX_DYNAMIC_CHANNELS + model.NumAmbients // no statics

	m.channels = [MAX_CHANNELS]channel_t{}

}

func (m *Mixer) S_StopAllSounds_f() {
	m.S_StopAllSounds(true)
}

func (m *Mixer) S_StaticSound(sfx *sfx_t, origin qmath.Vec3, vol, attenuation float32) {
	var ss *channel_t
	var sc *sfxcache_t

	if sfx == nil {
		return
	}

	if m.total_channels == MAX_CHANNELS {
		console.Printf("total_channels == MAX_CHANNELS\n")
		return
	}

	ss = &m.channels[m.total_channels]
	m.total_channels++

	sc = m.S_LoadSound(sfx)
	if sc == nil {
		return
	}

	if sc.loopstart == -1 {
		console.Printf("Sound %s not looped\n", sfx.name)
		return
	}

	ss.sfx = sfx
	ss.origin = origin
	ss.master_vol = int(vol)
	ss.dist_mult = (attenuation / 64) / sound_nominal_clip_dist
	ss.end = m.paintedtime + sc.length

	m.SND_Spatialize(ss)

}

//=============================================================================

func (m *Mixer) S_UpdateAmbientSounds(world *model.Model, frametime float64) {
	var l *model.Leaf
	var vol float32
	var ambient_channel int
	var chan_ *channel_t

	// calc ambient sound levels
	if world == nil {
		return
	}

	l = world.PointInLeaf(m.listener_origin)
	if l == nil || s_ambientlevel.Float() == 0 {
		for ambient_channel = 0; ambient_channel < model.NumAmbients; ambient_channel++ {
			m.channels[ambient_channel].sfx = nil
		}
		return
	}

	for ambient_channel = 0; ambient_channel < model.NumAmbients; ambient_channel++ {
		chan_ = &m.channels[ambient_channel]
		chan_.sfx = m.ambient_sfx[ambient_channel]

		vol = s_ambientlevel.Float() * float32(l.AmbientLevel[ambient_channel])
		if vol < 8 {
			vol = 0
		}

		// don't adjust volume too fast
		if float32(chan_.master_vol) < vol {
			chan_.master_vol = int(float64(chan_.master_vol) + frametime*float64(s_ambientfade.Float()))
			if float32(chan_.master_vol) > vol {
				chan_.master_vol = int(vol)
			}
		} else if float32(chan_.master_vol) > vol {
			chan_.master_vol = int(float64(chan_.master_vol) - frametime*float64(s_ambientfade.Float()))
			if float32(chan_.master_vol) < vol {
				chan_.master_vol = int(vol)
			}
		}

		chan_.leftvol = chan_.master_vol
		chan_.rightvol = chan_.master_vol
	}
}

// Called once each time through the main loop
func (m *Mixer) S_Update(l *Listener) {
	var i, j, total int
	var ch, combine *channel_t

	if m.sound_started == 0 {
		return
	}

	m.listener_origin = l.Origin
	m.listener_right = l.Right

	// update general area ambient sound sources
	m.S_UpdateAmbientSounds(l.World, l.FrameTime)

	combine = nil

	// update spatialization for static and dynamic sounds
	for i = model.NumAmbients; i < m.total_channels; i++ {
		ch = &m.channels[i]
		if ch.sfx == nil {
			continue
		}
		m.SND_Spatialize(ch) // respatialize channel
		if ch.leftvol == 0 && ch.rightvol == 0 {
			continue
		}

		// try to combine static sounds with a previous channel of the same
		// sound effect so we don't mix five torches every frame

		if i >= MAX_DYNAMIC_CHANNELS+model.NumAmbients {
			// see if it can just use the last one
			if combine != nil && combine.sfx == ch.sfx {
				combine.leftvol += ch.leftvol
				combine.rightvol += ch.rightvol
				ch.leftvol = 0
				ch.rightvol = 0
				continue
			}
			// search for one
			for j = MAX_DYNAMIC_CHANNELS + model.NumAmbients; j < i; j++ {
				if m.channels[j].sfx == ch.sfx {
					break
				}
			}
			combine = &m.channels[j]

			if j == m.total_channels {
				combine = nil
			} else {
				if combine != ch {
					combine.leftvol += ch.leftvol
					combine.rightvol += ch.rightvol
					ch.leftvol = 0
					ch.rightvol = 0
				}
				continue
			}
		}
	}

	// debugging output
	if s_show.Float() != 0 {
		total = 0
		for i = 0; i < m.total_channels; i++ {
			ch = &m.channels[i]
			if ch.sfx != nil && (ch.leftvol != 0 || ch.rightvol != 0) {
				total++
			}
		}

		console.Printf("----(%d)----\n", total)
	}

	if m.soundcard.Update != nil {
		m.soundcard.Update(m)
	}
}

// called by the driver from S_Update, once per frame
func (m *Mixer) S_MixAudio(buf []byte, frames int) {

	if m.sound_started == 0 {
		clear(buf[:frames*m.soundcard.channels*(m.soundcard.samplebits/8)])
		return
	}

	if m.paintedtime > 0x40000000 {
		// time to chop things off to avoid 32 bit limits
		m.total_channels = MAX_DYNAMIC_CHANNELS + model.NumAmbients
		m.channels = [MAX_CHANNELS]channel_t{}
		m.paintedtime = 0
	}

	m.soundcard.buffer = buf
	m.snd_mixbase = m.paintedtime
	m.S_PaintChannels(m.paintedtime + frames)

}

/*
===============================================================================
console functions
===============================================================================
*/

// the play commands give every sound an entity of its own, counting up
const (
	s_play_hash    = 345
	s_playvol_hash = 543
)

func (m *Mixer) S_Play_f() {
	var i int
	var name string
	var sfx *sfx_t

	for i = 1; i < qtext.Argc(); i++ {
		name = qtext.Argv(i)
		if len(name) > 255 {
			name = name[:255]
		}
		name = qtext.DefaultExt(name, ".wav", 256)
		sfx = m.S_PrecacheSound(name)
		m.S_StartSound(s_play_hash+m.plays, 0, sfx, m.listener_origin, 1.0, 0.0)
		m.plays++
	}
}

func (m *Mixer) S_PlayVol_f() {
	var i int
	var vol float32
	var name string
	var sfx *sfx_t

	for i = 1; i+1 < qtext.Argc(); i += 2 {
		name = qtext.Argv(i)
		if len(name) > 255 {
			name = name[:255]
		}
		name = qtext.DefaultExt(name, ".wav", 256)
		sfx = m.S_PrecacheSound(name)
		vol = qtext.ParseFloat(qtext.Argv(i + 1))
		m.S_StartSound(s_playvol_hash+m.volplays, 0, sfx, m.listener_origin, vol, 0.0)
		m.volplays++
	}
}

func (m *Mixer) S_SoundList_f() {
	var i, size, total int
	var sfx *sfx_t
	var sc *sfxcache_t

	total = 0
	for i = 0; i < m.num_sfx; i++ {
		sfx = &m.known_sfx[i]
		sc = sfx.sfxcache
		if sc == nil {
			continue
		}
		size = sc.length * sc.width * (sc.stereo + 1)
		total += size
		if sc.loopstart >= 0 {
			console.Printf("L")
		} else {
			console.Printf(" ")
		}
		console.Printf("(%2db) %6d : %s\n", sc.width*8, size, sfx.name)
	}
	console.Printf("Total resident: %d\n", total)
}

func (m *Mixer) S_LocalSound(sound string) {
	var sfx *sfx_t

	if s_nosound.Float() != 0 {
		return
	}
	if m.sound_started == 0 {
		return
	}

	sfx = m.S_PrecacheSound(sound)
	if sfx == nil {
		console.Printf("S_LocalSound: can't cache %s\n", sound)
		return
	}
	m.S_StartSound(m.ViewEntity, -1, sfx, qmath.Vec3{}, 1, 0)
}
