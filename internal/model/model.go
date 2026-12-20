// Copyright (C) 1996-1997 Id Software, Inc.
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

package model

import (
	"encoding/binary"
	"math"
	"strings"

	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// Flags from the header of an alias model: the trail the client gives an
// entity that uses it, or its spin.
const (
	FlagRocket  = 1
	FlagGrenade = 2
	FlagGib     = 4
	FlagRotate  = 8
	FlagTracer  = 16
	FlagZomGib  = 32
	FlagTracer2 = 64
	FlagTracer3 = 128
)

// The first four bytes of an alias model and of a sprite. Any other file is
// loaded as a map.
const (
	AliasMagic  = 'O'<<24 + 'P'<<16 + 'D'<<8 + 'I'
	spriteMagic = 'P'<<24 + 'S'<<16 + 'D'<<8 + 'I'
)

// syncType is the animation sync field of the alias and sprite headers. It is
// kept as loaded, nothing uses it.
type syncType int

// Type is the kind of a model.
type Type int

// The kinds of models: a map or a part of one, a sprite, an alias model.
const (
	TypeBrush Type = iota
	TypeSprite
	TypeAlias
)

// Hint marks the few models the client and the renderer treat specially.
type Hint int

// The hints, set from the file name of an alias model.
const (
	HintNormal Hint = iota
	HintPlayer
	HintEyes
	HintFlame
	HintThunderbolt
	HintBackpack
)

// Model is a loaded map, alias model or sprite. A map carries its inline
// models in Submodels, the other kinds have their own data behind Alias and
// Sprite.
type Model struct {
	next     *Model
	Name     string
	needLoad bool // bmodels and sprites don't cache normally
	Hint     Hint
	Type     Type

	NumFrames int
	sync      syncType

	Flags int

	// volume occupied by the model graphics
	Mins, Maxs qmath.Vec3
	Radius     float32

	// brush model
	FirstModelSurface, NumModelSurfaces int

	NumSubmodels int
	Submodels    []Model

	numPlanes int
	Planes    []qmath.Plane

	NumLeafs int // number of visible leafs, not counting 0
	Leafs    []Leaf

	NumVertexes int
	Vertexes    []Vertex

	NumEdges int
	Edges    []Edge

	NumNodes int
	Nodes    []Node

	NumTexInfo int
	texInfo    []TexInfo

	NumSurfaces int
	Surfaces    []Surface

	NumSurfEdges int
	SurfEdges    []int

	NumClipNodes int
	clipNodes    []ClipNode

	numMarkSurfaces int
	MarkSurfaces    []uint32

	Hulls [maxMapHulls]Hull

	NumTextures int
	Textures    []*Texture

	visData   []byte
	LightData []byte
	entities  []byte

	checksum  uint32
	Checksum2 uint32

	BSPVersion int
	IsWorld    bool

	SurfVisible []uint32
	SurfFlags   []byte
	LeafSolid   []uint32

	NumVerts uint32

	ColorsDirty bool

	VertCoords []float32
	VertColors []float32

	// additional model data
	alias  *Alias
	sprite *Sprite
}

var firstModel *Model

// Host is what loading a model needs from the engine above it: the client
// knows the map and its own models, the renderer keeps the textures.
type Host interface {
	// FileLoaded is called with every model file before it is parsed.
	FileLoaded(name string, data []byte)
	// MapName is the current map: maps/<name>.bsp is the world.
	MapName() string
	// MapGroup returns the map whose lit files the given one shares, and
	// whether that group is a built-in one.
	MapGroup(mapname string) (group string, system bool)
	// PlayerSkin gets the texels of each skin of the player model.
	PlayerSkin(pixels []byte, width, height int)

	// LoadTexture uploads a texture of a map and sets its texture numbers.
	// miptex is its record in the map, offsets the mip offsets read from
	// it, nodata is set when the map has no pixels for it.
	LoadTexture(m *Model, tx *Texture, miptex []byte, offsets [MipLevels]uint32, nodata int)
	// LoadSkin uploads a skin of an alias model and returns its texture and
	// its fullbright mask, or 0.
	LoadSkin(m *Model, name string, width, height int, pixels []byte) (tex, fullbright int)
	// LoadSpriteFrame uploads a frame of a sprite and returns its texture.
	LoadSpriteFrame(m *Model, name string, width, height int, pixels []byte) int
	// SetSkyName sets the skybox a Half-Life map asks for.
	SetSkyName(name string)
	// Subdivide cuts a sky or water surface into the polygons it is drawn
	// with.
	Subdivide(m *Model, s *Surface)
}

var host Host

// Alias returns the data of an alias model, loading the model first when it
// is not there.
func (m *Model) Alias() *Alias {
	if m.alias == nil {
		m.load(true)
	}

	return m.alias
}

// Sprite returns the data of a sprite, nil for any other model.
func (m *Model) Sprite() *Sprite {
	return m.sprite
}

// Clear forgets all loaded models and closes the texture wads.
func Clear() {
	firstModel = nil

	texWads.Close()
}

// find returns the model of that name, a new one that is yet to be loaded
// when there is none. A * and a number after the name of a loaded map pick
// one of its inline models.
func find(name string) *Model {
	var searchname string

	p := strings.IndexByte(name, '*')
	if p >= 0 {
		searchname = name[:p]
	} else {
		searchname = name
	}

	if searchname == "" {
		sys.Fatalf("Mod_ForName: NULL name")
	}

	// search the currently loaded models
	mod := firstModel
	for mod != nil {
		if mod.Name == searchname {
			break
		}
		mod = mod.next
	}

	if p >= 0 {
		if mod == nil {
			sys.Fatalf("Mod_FindName: Submodel for non-existant model %s requested\n", searchname)
		}

		submodel := qtext.Atoi(name[p+1:])
		if !(submodel > 0 && submodel < mod.NumSubmodels) {
			sys.Fatalf("Mod_FindName: Requested submodel %d out of range\n", submodel)
		}

		mod = &mod.Submodels[submodel-1]
	} else if mod == nil {
		mod = &Model{}
		mod.Name = name
		mod.needLoad = true

		mod.next = firstModel
		firstModel = mod
	}

	return mod
}

// load reads and parses the file of the model, unless that is done. It
// returns nil when the file is missing and crash is not set.
func (m *Model) load(crash bool) *Model {
	if !m.needLoad {
		if m.Type == TypeAlias {
			if m.alias != nil {
				return m
			}
		} else {
			return m // not cached at all
		}
	}

	// load the file
	buf := fs.Load(m.Name)
	if buf == nil {
		if crash {
			qerr.Errorf("Mod_LoadModel: %s not found", m.Name)
		}
		return nil
	}

	host.FileLoaded(m.Name, buf)

	// call the apropriate loader
	m.needLoad = false

	var ident uint32
	if len(buf) >= 4 {
		ident = binary.LittleEndian.Uint32(buf)
	}

	switch ident {
	case AliasMagic:
		m.loadAlias(buf)
	case spriteMagic:
		m.loadSprite(buf)
	default:
		m.loadBrush(buf)
	}

	return m
}

// ForName returns the model of that name, loading it on first use. A missing
// file gives nil, or a host error when crash is set.
func ForName(name string, crash bool) *Model {
	mod := find(name)
	return mod.load(crash)
}

func leFloat(b []byte) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b)) }
func leLong(b []byte) int32    { return int32(binary.LittleEndian.Uint32(b)) }
func leShort(b []byte) int16   { return int16(binary.LittleEndian.Uint16(b)) }

func radiusFromBounds(mins, maxs qmath.Vec3) float32 {
	var corner qmath.Vec3

	for i := 0; i < 3; i++ {
		if math.Abs(float64(mins[i])) > math.Abs(float64(maxs[i])) {
			corner[i] = float32(math.Abs(float64(mins[i])))
		} else {
			corner[i] = float32(math.Abs(float64(maxs[i])))
		}
	}

	return corner.Length()
}

// Init sets the engine the loader calls into.
func Init(h Host) {
	host = h

	for i := range noVis {
		noVis[i] = 0xff
	}
}

// Shutdown forgets all loaded models.
func Shutdown() {
	Clear()
}
