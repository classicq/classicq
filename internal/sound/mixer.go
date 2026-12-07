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

package sound

import (
	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

const nominalClipDist = 1000.0

const maxEffects = 512

var bgmVolume = cvar.Var{Name: "bgmvolume", Default: "1", Flags: cvar.Archive}

// Volume scales everything the mixer puts out.
var Volume = cvar.Var{Name: "volume", Default: "0.2", Flags: cvar.Archive}

// NoSound turns the sound off: no device is opened and nothing starts.
var NoSound = cvar.Var{Name: "s_nosound", Default: "0"}

var precache = cvar.Var{Name: "s_precache", Default: "1"}
var loadAs8Bit = cvar.Var{Name: "s_loadas8bit", Default: "0"}
var khz = cvar.Var{Name: "s_khz", Default: "11"}
var ambientLevel = cvar.Var{Name: "s_ambientlevel", Default: "1"}
var ambientFade = cvar.Var{Name: "s_ambientfade", Default: "100"}
var show = cvar.Var{Name: "s_show", Default: "0"}
var swapStereo = cvar.Var{Name: "s_swapstereo", Default: "0"}
var driverName = cvar.Var{Name: "s_driver", Default: "auto"}

type driver struct {
	name         string
	open         func(sc *device, rate, channels int) bool
	registerVars func()
}

var drivers = [...]driver{
	{"SDL", sdlOpen, sdlRegisterVars},
}

func (m *Mixer) infoCommand() {
	if !m.started || m.dev == nil {
		console.Printf("sound system not started\n")
		return
	}
	console.Printf("%s driver\n", m.dev.name)
	console.Printf("%5d stereo\n", m.dev.channels-1)
	console.Printf("%5d samplebits\n", sampleBits)
	console.Printf("%5d speed\n", m.dev.speed)
	console.Printf("%5d total_channels\n", m.numChannels)
}

func (m *Mixer) openDevice() {
	rc := false
	var i int
	var rate uint

	if !m.registered {
		return
	}

	if m.NoDevice {
		console.ErrorPrintf("Unable to initialise sound output.\n")
		m.started = false
		return
	}

	m.paintedTime = 0

	if khz.Float() == 44 {
		rate = 44100
	} else if khz.Float() == 22 {
		rate = 22050
	} else {
		rate = 11025
	}

	m.dev = &device{}
	for i = 0; i < len(drivers); i++ {
		if qtext.CompareFold(driverName.String(), "auto") != 0 {
			if qtext.CompareFold(drivers[i].name, driverName.String()) != 0 {
				continue
			}
		}

		*m.dev = device{}
		rc = drivers[i].open(m.dev, int(rate), 2)
		if rc {
			m.dev.name = drivers[i].name
			break
		}
	}

	if i == len(drivers) {
		m.dev = nil
	}

	if !rc {
		console.ErrorPrintf("Unable to initialise sound output.\n")
		if qtext.CompareFold(driverName.String(), "auto") != 0 {
			console.Printf("WARNING: You have specified a custom s_driver which may be the cause of failure. Try setting it to \"auto\"\n")
		}
		m.dev = nil
		m.started = false
		return
	}

	m.started = true
}

func (m *Mixer) closeDevice() {
	if !m.started {
		return
	}

	m.started = false

	m.dev.shutdown(m.dev)

	m.dev = nil
}

func (m *Mixer) restartCommand() {
	var i int

	m.StopAll()
	m.closeDevice()

	for i = 0; i < m.numEffects; i++ {
		m.effects[i].cache = nil
	}

	if NoSound.Float() == 0 {
		m.openDevice()

		for i = 0; i < m.numEffects; i++ {
			m.load(&m.effects[i])
		}

		m.StopAll()
	}
}

// Register adds the sound variables and console commands. It comes before
// Init.
func (m *Mixer) Register() {
	var i int

	cvar.SetGroup(cvar.GroupSound)
	cvar.Register(&bgmVolume)
	cvar.Register(&Volume)
	cvar.Register(&NoSound)
	cvar.Register(&precache)
	cvar.Register(&loadAs8Bit)
	cvar.Register(&khz)
	cvar.Register(&ambientLevel)
	cvar.Register(&ambientFade)
	cvar.Register(&show)
	cvar.Register(&swapStereo)
	cvar.Register(&driverName)

	cvar.ResetGroup()

	// compatibility with old configs
	cmd.AddLegacy("volume", "s_volume")
	cmd.AddLegacy("nosound", "s_nosound")
	cmd.AddLegacy("precache", "s_precache")
	cmd.AddLegacy("loadas8bit", "s_loadas8bit")
	cmd.AddLegacy("ambient_level", "s_ambientlevel")
	cmd.AddLegacy("ambient_fade", "s_ambientfade")
	cmd.AddLegacy("snd_show", "s_show")

	cmd.AddCommand("snd_restart", m.restartCommand)
	cmd.AddCommand("play", m.playCommand)
	cmd.AddCommand("playvol", m.playVolCommand)
	cmd.AddCommand("stopsound", m.stopAllCommand)
	cmd.AddCommand("soundlist", m.listCommand)
	cmd.AddCommand("soundinfo", m.infoCommand)

	for i = 0; i < len(drivers); i++ {
		drivers[i].registerVars()
	}

	m.registered = true
}

// Registered reports whether the variables and commands are registered.
func (m *Mixer) Registered() bool {
	return m.registered
}

// Init opens the device, unless the sound is turned off, and finds the
// ambient sounds.
func (m *Mixer) Init() {
	if NoSound.Float() == 0 {
		m.openDevice()
	}

	initScaleTable()

	m.effects = make([]Effect, maxEffects)

	m.numEffects = 0

	m.ambients[model.AmbientWater] = m.Precache("ambience/water1.wav")
	m.ambients[model.AmbientSky] = m.Precache("ambience/wind2.wav")

	m.StopAll()
}

// Shutdown closes the device and forgets the sounds.
func (m *Mixer) Shutdown() {
	m.closeDevice()
	m.effects = nil
}

func (m *Mixer) find(name string) *Effect {
	var i int
	var sfx *Effect

	if len(name) >= qtext.MaxQPath {
		sys.Fatalf("Sound name too long: %s", name)
	}

	// see if already loaded
	for i = 0; i < m.numEffects; i++ {
		if m.effects[i].name == name {
			return &m.effects[i]
		}
	}

	if m.numEffects == maxEffects {
		sys.Fatalf("S_FindName: out of sfx_t")
	}

	sfx = &m.effects[i]
	sfx.name = name

	m.numEffects++

	return sfx
}

// Precache returns the sound of that name, a path under sound/. With
// s_precache off the file is not read until the sound first plays.
func (m *Mixer) Precache(name string) *Effect {
	sfx := m.find(name)

	// cache it in
	if precache.Float() != 0 {
		m.load(sfx)
	}

	return sfx
}

func (m *Mixer) pickChannel(entity, entChannel int) *channel {
	var idx, firstToDie, lifeLeft int

	// Check for replacement sound, or find the best one to replace
	firstToDie = -1
	lifeLeft = 0x7fffffff
	for idx = model.NumAmbients; idx < model.NumAmbients+maxDynamicChannels; idx++ {
		if entChannel != 0 && // channel 0 never overrides
			m.channels[idx].entity == entity &&
			(m.channels[idx].entChannel == entChannel || entChannel == -1) { // always override sound from same entity
			firstToDie = idx
			break
		}

		// don't let monster sounds override player sounds
		if m.channels[idx].entity == m.ViewEntity && entity != m.ViewEntity && m.channels[idx].sfx != nil {
			continue
		}

		if m.channels[idx].end-m.paintedTime < lifeLeft {
			lifeLeft = m.channels[idx].end - m.paintedTime
			firstToDie = idx
		}
	}

	if firstToDie == -1 {
		return nil
	}

	if m.channels[firstToDie].sfx != nil {
		m.channels[firstToDie].sfx = nil
	}

	return &m.channels[firstToDie]
}

func (m *Mixer) spatialize(ch *channel) {
	var dot, dist, lscale, rscale, scale float32
	var source qmath.Vec3

	// anything coming from the view entity will always be full volume
	if ch.entity == m.ViewEntity {
		ch.leftVol = ch.masterVol
		ch.rightVol = ch.masterVol
		return
	}

	// calculate stereo seperation and distance attenuation

	source = qmath.Sub(ch.origin, m.listenerOrigin)

	dist = source.Normalize() * ch.distMult
	dot = qmath.Dot(&m.listenerRight, &source)

	if m.dev.channels == 1 {
		rscale = 1.0
		lscale = 1.0
	} else {
		rscale = float32(1.0 + float64(dot))
		lscale = float32(1.0 - float64(dot))
	}

	// add in distance effect
	scale = float32((1.0 - float64(dist)) * float64(rscale))
	ch.rightVol = int(float32(ch.masterVol) * scale)
	if ch.rightVol < 0 {
		ch.rightVol = 0
	}

	scale = float32((1.0 - float64(dist)) * float64(lscale))
	ch.leftVol = int(float32(ch.masterVol) * scale)
	if ch.leftVol < 0 {
		ch.leftVol = 0
	}
}

// Start plays a sound at origin for an entity. It takes the place of the
// sound the entity has on that channel: channel 0 never replaces, -1
// replaces any sound of the entity. fvol is 0 to 1, attenuation says how
// fast the sound fades with distance, 0 for not at all.
func (m *Mixer) Start(entity, entChannel int, sfx *Effect, origin qmath.Vec3, fvol, attenuation float32) {
	var target, check *channel
	var sc *cache
	var vol, idx, skip int

	if !m.started {
		return
	}

	if sfx == nil {
		return
	}

	if NoSound.Float() != 0 {
		return
	}

	vol = int(fvol * 255)

	// pick a channel to play on
	target = m.pickChannel(entity, entChannel)
	if target == nil {
		return
	}

	// spatialize
	*target = channel{}
	target.origin = origin
	target.distMult = attenuation / nominalClipDist
	target.masterVol = vol
	target.entity = entity
	target.entChannel = entChannel
	m.spatialize(target)

	if target.leftVol == 0 && target.rightVol == 0 {
		return // not audible at all
	}

	// new channel
	sc = m.load(sfx)
	if sc == nil {
		target.sfx = nil
		return // couldn't load the sound's data
	}

	target.sfx = sfx
	target.pos = 0
	target.end = m.paintedTime + sc.length

	// if an identical sound has also been started this frame, offset the pos
	// a bit to keep it from just making the first one louder
	for idx = model.NumAmbients; idx < model.NumAmbients+maxDynamicChannels; idx++ {
		check = &m.channels[idx]
		if check == target {
			continue
		}
		if check.sfx == sfx && check.pos == 0 {
			skip = sys.Rand() % int(0.1*float64(m.dev.speed))
			if skip >= target.end {
				skip = target.end - 1
			}
			target.pos += skip
			target.end -= skip
			break
		}
	}

}

// Stop ends the sound an entity plays on a channel.
func (m *Mixer) Stop(entity, entChannel int) {
	var i int

	// the scan C does: from the ambient channels on, short of the last
	// dynamic ones
	for i = 0; i < maxDynamicChannels; i++ {
		if m.channels[i].entity == entity && m.channels[i].entChannel == entChannel {
			m.channels[i].end = 0
			m.channels[i].sfx = nil
			break
		}
	}

}

// StopAll silences every channel and drops the static sounds.
func (m *Mixer) StopAll() {

	m.numChannels = maxDynamicChannels + model.NumAmbients // no statics

	m.channels = [maxChannels]channel{}

}

func (m *Mixer) stopAllCommand() {
	m.StopAll()
}

// StartStatic adds a looping sound that belongs to the map, a torch for
// one. It plays until StopAll.
func (m *Mixer) StartStatic(sfx *Effect, origin qmath.Vec3, vol, attenuation float32) {
	var ss *channel
	var sc *cache

	if sfx == nil {
		return
	}

	if m.numChannels == maxChannels {
		console.Printf("total_channels == MAX_CHANNELS\n")
		return
	}

	ss = &m.channels[m.numChannels]
	m.numChannels++

	sc = m.load(sfx)
	if sc == nil {
		return
	}

	if sc.loopStart == -1 {
		console.Printf("Sound %s not looped\n", sfx.name)
		return
	}

	ss.sfx = sfx
	ss.origin = origin
	ss.masterVol = int(vol)
	ss.distMult = (attenuation / 64) / nominalClipDist
	ss.end = m.paintedTime + sc.length

	m.spatialize(ss)

}

func (m *Mixer) updateAmbients(world *model.Model, frametime float64) {
	var l *model.Leaf
	var vol float32
	var amb int
	var ch *channel

	// calc ambient sound levels
	if world == nil {
		return
	}

	l = world.PointInLeaf(m.listenerOrigin)
	if l == nil || ambientLevel.Float() == 0 {
		for amb = 0; amb < model.NumAmbients; amb++ {
			m.channels[amb].sfx = nil
		}
		return
	}

	for amb = 0; amb < model.NumAmbients; amb++ {
		ch = &m.channels[amb]
		ch.sfx = m.ambients[amb]

		vol = ambientLevel.Float() * float32(l.AmbientLevel[amb])
		if vol < 8 {
			vol = 0
		}

		// don't adjust volume too fast
		if float32(ch.masterVol) < vol {
			ch.masterVol = int(float64(ch.masterVol) + frametime*float64(ambientFade.Float()))
			if float32(ch.masterVol) > vol {
				ch.masterVol = int(vol)
			}
		} else if float32(ch.masterVol) > vol {
			ch.masterVol = int(float64(ch.masterVol) - frametime*float64(ambientFade.Float()))
			if float32(ch.masterVol) < vol {
				ch.masterVol = int(vol)
			}
		}

		ch.leftVol = ch.masterVol
		ch.rightVol = ch.masterVol
	}
}

// Update moves the listener, fades the ambient sounds, places every channel
// around the listener again and mixes what the device asks for. The client
// calls it once per frame.
func (m *Mixer) Update(l *Listener) {
	var i, j, total int
	var ch, combine *channel

	if !m.started {
		return
	}

	m.listenerOrigin = l.Origin
	m.listenerRight = l.Right

	// update general area ambient sound sources
	m.updateAmbients(l.World, l.FrameTime)

	combine = nil

	// update spatialization for static and dynamic sounds
	for i = model.NumAmbients; i < m.numChannels; i++ {
		ch = &m.channels[i]
		if ch.sfx == nil {
			continue
		}
		m.spatialize(ch) // respatialize channel
		if ch.leftVol == 0 && ch.rightVol == 0 {
			continue
		}

		// try to combine static sounds with a previous channel of the same
		// sound effect so we don't mix five torches every frame

		if i >= maxDynamicChannels+model.NumAmbients {
			// see if it can just use the last one
			if combine != nil && combine.sfx == ch.sfx {
				combine.leftVol += ch.leftVol
				combine.rightVol += ch.rightVol
				ch.leftVol = 0
				ch.rightVol = 0
				continue
			}
			// search for one
			for j = maxDynamicChannels + model.NumAmbients; j < i; j++ {
				if m.channels[j].sfx == ch.sfx {
					break
				}
			}
			combine = &m.channels[j]

			if j == m.numChannels {
				combine = nil
			} else {
				if combine != ch {
					combine.leftVol += ch.leftVol
					combine.rightVol += ch.rightVol
					ch.leftVol = 0
					ch.rightVol = 0
				}
				continue
			}
		}
	}

	// debugging output
	if show.Float() != 0 {
		total = 0
		for i = 0; i < m.numChannels; i++ {
			ch = &m.channels[i]
			if ch.sfx != nil && (ch.leftVol != 0 || ch.rightVol != 0) {
				total++
			}
		}

		console.Printf("----(%d)----\n", total)
	}

	if m.dev.update != nil {
		m.dev.update(m)
	}
}

// mix paints the next frames sample frames into buf. The device calls it
// from Update.
func (m *Mixer) mix(buf []byte, frames int) {

	if m.paintedTime > 0x40000000 {
		// time to chop things off to avoid 32 bit limits
		m.numChannels = maxDynamicChannels + model.NumAmbients
		m.channels = [maxChannels]channel{}
		m.paintedTime = 0
	}

	m.dev.buffer = buf
	m.mixBase = m.paintedTime
	m.paint(m.paintedTime + frames)

}

// the play commands give every sound an entity of its own, counting up
const (
	playEntity    = 345
	playVolEntity = 543
)

func (m *Mixer) playCommand() {
	var i int
	var name string
	var sfx *Effect

	for i = 1; i < qtext.Argc(); i++ {
		name = qtext.Argv(i)
		if len(name) > 255 {
			name = name[:255]
		}
		name = qtext.DefaultExt(name, ".wav", 256)
		sfx = m.Precache(name)
		m.Start(playEntity+m.plays, 0, sfx, m.listenerOrigin, 1.0, 0.0)
		m.plays++
	}
}

func (m *Mixer) playVolCommand() {
	var i int
	var vol float32
	var name string
	var sfx *Effect

	for i = 1; i+1 < qtext.Argc(); i += 2 {
		name = qtext.Argv(i)
		if len(name) > 255 {
			name = name[:255]
		}
		name = qtext.DefaultExt(name, ".wav", 256)
		sfx = m.Precache(name)
		vol = qtext.ParseFloat(qtext.Argv(i + 1))
		m.Start(playVolEntity+m.volPlays, 0, sfx, m.listenerOrigin, vol, 0.0)
		m.volPlays++
	}
}

func (m *Mixer) listCommand() {
	var i, size, total int
	var sfx *Effect
	var sc *cache

	total = 0
	for i = 0; i < m.numEffects; i++ {
		sfx = &m.effects[i]
		sc = sfx.cache
		if sc == nil {
			continue
		}
		size = sc.length * sc.width * (sc.stereo + 1)
		total += size
		if sc.loopStart >= 0 {
			console.Printf("L")
		} else {
			console.Printf(" ")
		}
		console.Printf("(%2db) %6d : %s\n", sc.width*8, size, sfx.name)
	}
	console.Printf("Total resident: %d\n", total)
}

// StartLocal plays a sound by name at full volume, as the listener's own:
// the menu clicks and the chat beep.
func (m *Mixer) StartLocal(sound string) {
	var sfx *Effect

	if NoSound.Float() != 0 {
		return
	}
	if !m.started {
		return
	}

	sfx = m.Precache(sound)
	if sfx == nil {
		console.Printf("S_LocalSound: can't cache %s\n", sound)
		return
	}
	m.Start(m.ViewEntity, -1, sfx, qmath.Vec3{}, 1, 0)
}
