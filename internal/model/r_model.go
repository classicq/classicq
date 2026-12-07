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
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/classicq/classicq/internal/checksum"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qerr"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
	"github.com/classicq/classicq/internal/wad"
)

// r_model.c, r_model.h and bspfile.h -- model loading and caching

// model flags, from the alias model header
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

// bspfile.h
const (
	maxMapHulls = 4
	MaxMapLeafs = 32767

	BSPVersionQ1   = 29
	BSPVersionHL   = 30
	BSPVersion2    = 'B' + 'S'<<8 + 'P'<<16 + '2'<<24
	BSPVersion2PSB = '2' + 'P'<<8 + 'S'<<16 + 'B'<<24

	lumpEntities     = 0
	lumpPlanes       = 1
	lumpTextures     = 2
	lumpVertexes     = 3
	lumpVisibility   = 4
	lumpNodes        = 5
	lumpTexInfo      = 6
	lumpFaces        = 7
	lumpLighting     = 8
	lumpClipNodes    = 9
	lumpLeafs        = 10
	lumpMarkSurfaces = 11
	lumpEdges        = 12
	lumpSurfEdges    = 13
	lumpModels       = 14
	headerLumps      = 15

	PlaneX    = 0
	PlaneY    = 1
	PlaneZ    = 2
	PlaneAnyX = 3
	PlaneAnyY = 4
	PlaneAnyZ = 5

	ContentsEmpty = -1
	ContentsSolid = -2
	ContentsWater = -3
	ContentsSlime = -4
	ContentsLava  = -5
	ContentsSky   = -6

	AmbientWater = 0
	AmbientSky   = 1
	AmbientSlime = 2
	AmbientLava  = 3
	NumAmbients  = 4

	MaxLightmaps = 4
	MipLevels    = 4

	TexSpecial = 1 // sky or slime, no lightmap or 256 subdivision
)

// on-disk sizes of the lump records
const (
	lumpSize            = 8
	headerSize          = 4 + headerLumps*lumpSize
	submodelSize        = 64
	planeSize           = 20
	nodeSize            = 24
	nodeSizeBSP2        = 44
	clipNodeSize        = 8
	clipNodeSizeBSP2    = 12
	leafSize            = 28
	leafSizeBSP2        = 44
	faceSize            = 20
	faceSizeBSP2        = 28
	bspxHeaderSize      = 8
	bspxLumpSize        = 32
	markSurfaceSize     = 2
	markSurfaceSizeBSP2 = 4
)

type lump struct {
	offset, length int32
}

type header struct {
	version int32
	lumps   [headerLumps]lump
}

type submodel struct {
	mins, maxs [3]float32
	origin     [3]float32
	headNode   [maxMapHulls]int32
	visLeafs   int32 // not including the solid leaf 0
	firstFace  int32
	numFaces   int32
}

type bspxLump struct {
	name   string
	offset int32
	length int32
}

type bspxHeader struct {
	numLumps int32
	lumps    []bspxLump
}

// modelgen.h, spritegn.h
const (
	AliasMagic  = 'O'<<24 + 'P'<<16 + 'D'<<8 + 'I'
	spriteMagic = 'P'<<24 + 'S'<<16 + 'D'<<8 + 'I'
)

type syncType int

// r_model.h
const (
	SurfPlaneBack  = 1 << 1
	SurfDrawSky    = 1 << 2
	SurfDrawTurb   = 1 << 3
	SurfDrawTiled  = 1 << 4
	SurfUnderwater = 1 << 6
	SurfDrawAlpha  = 1 << 7
)

type Vertex struct {
	Position qmath.Vec3
}

// pixels holds the mip data of the built-in checkerboard texture, where
// C puts it right after the struct; offsets index into it
type Texture struct {
	Name          string
	Width, Height uint32
	Tex           int
	Fullbright    int // index of fullbright mask or 0
	Chain         [2]*Surface
	ChainTail     [2]**Surface
	AnimTotal     int // total tenths in sequence ( 0 = no)
	AnimMin       int // time for this frame min <=time< max
	AnimMax       int
	AnimNext      *Texture // in the animation sequence
	AltAnims      *Texture // bmodels in frame 1 use these
	offsets       [MipLevels]uint32
	Color         uint32
	IsLuma        int
	pixels        []byte
}

type Edge struct {
	V [2]uint32
}

type TexInfo struct {
	Vecs    [2][4]float32
	Texture *Texture
	Flags   int
}

const WarpVertexSize = 5 // xyz s1t1
const VertexSize = 9     // xyz s1t1 s2t2 s3t3

type WarpPoly struct {
	Next     *WarpPoly
	NumVerts int
	Verts    [][WarpVertexSize]float32
}

type Poly struct {
	FullbrightChain *Poly // next fb poly in chain
	LumaChain       *Poly // next luma poly in chain
	CausticsChain   *Poly // next caustic poly in chain
	DetailChain     *Poly // next detail poly in chain
	NumVerts        int
	FirstIndex      int
	Verts           [][VertexSize]float32
}

type Surface struct {
	Plane     *qmath.Plane
	FirstEdge int // look up in model->surfedges[], negative numbers
	NumEdges  int // are backwards edges

	TextureMins [2]int16
	Extents     [2]int16

	IsDrawFlat int
	Color      [3]float32

	LightS, LightT int // gl lightmap coordinates

	WarpPolys          *WarpPoly
	Polys              *Poly // multiple if warped
	FastPolys          []float32
	ShaderTexCoords    []float32
	FastPolyFirstIndex uint32
	ChainNext          *Surface

	TexInfo *TexInfo

	DlightFrame  int
	DlightBits   int
	LightmapNum  int
	Styles       [MaxLightmaps]byte
	CachedLight  [MaxLightmaps]int // values currently used in lightmap
	CachedDlight bool              // true if dynamic light in cache
	Samples      []byte            // [numstyles*surfsize], into lightdata
}

// Node children and leafs share one index space: a child number at or
// past numnodes is a leaf (NODENUM_TO_NODE in C).
type Node struct {
	VisFrame     int        // node needs to be traversed if current
	MinMaxs      [6]float32 // for bounding box culling
	ParentNum    uint32
	PlaneNum     uint32
	Children     [2]uint32
	FirstSurface uint32
	NumSurfaces  uint32
}

type Leaf struct {
	VisFrame         int        // node needs to be traversed if current
	MinMaxs          [6]float32 // for bounding box culling
	ParentNum        uint32
	Contents         int16 // wil be a negative contents number
	compressedVis    []byte
	FirstMarkSurface uint32
	NumMarkSurfaces  int
	AmbientLevel     [NumAmbients]byte
}

// In-memory clipnode; BSP29 short children are sign-extended to int at load.
type ClipNode struct {
	PlaneNum int
	Children [2]int
}

// clipnodes and planes are the model's whole arrays, indexed by node
// number like the C pointers
type Hull struct {
	ClipNodes     []ClipNode
	Planes        []qmath.Plane
	FirstClipNode int
	LastClipNode  int
	ClipMins      qmath.Vec3
	ClipMaxs      qmath.Vec3
}

type Type int

const (
	TypeBrush Type = iota
	TypeSprite
	TypeAlias
)

type Hint int

const (
	HintNormal Hint = iota
	HintPlayer
	HintEyes
	HintFlame
	HintThunderbolt
	HintBackpack
)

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
	Extra any
}

var noVis [MaxMapLeafs / 8]byte

var firstModel *Model

var texWads wad.Textures

func WadTexture(miptex []byte) []byte {
	return texWads.Load(miptex)
}

// What loading a model needs from the engine above it: the client knows the
// map and its own models, the renderer keeps the textures.
type Host interface {
	// called with every model file before it is parsed
	FileLoaded(name string, data []byte)
	// maps/<name>.bsp is the world
	MapName() string
	// the map whose lit files this one shares, system when the group is built in
	MapGroup(mapname string) (group string, system bool)
	// the texels of a skin of the player model
	PlayerSkin(pixels []byte, width, height int)

	// mt is the miptex record of the texture, offsets the mip offsets read
	// from it, nodata is set when the map has no pixels for it
	LoadTexture(model *Model, tx *Texture, mt []byte, offsets [MipLevels]uint32, nodata int)
	// returns the texture and its fullbright mask, or 0
	LoadSkin(model *Model, identifier string, width, height int, pixels []byte) (texnum, fb_texnum int)
	LoadSpriteFrame(model *Model, identifier string, width, height int, pixels []byte) int
	// the skybox a Half-Life map asks for
	SetSkyName(name string)
	// cuts a sky or water surface into the polygons it is drawn with
	Subdivide(model *Model, surf *Surface)
}

var host Host

// the checkerboard that stands in for a texture a map does not have
var NoTexture = newNoTexture()

func newNoTexture() *Texture {
	tx := &Texture{pixels: make([]byte, 16*16+8*8+4*4+2*2)}
	tx.Name = "notexture"
	tx.Width = 16
	tx.Height = 16
	tx.offsets[0] = 0
	tx.offsets[1] = tx.offsets[0] + 16*16
	tx.offsets[2] = tx.offsets[1] + 8*8
	tx.offsets[3] = tx.offsets[2] + 4*4

	for m := 0; m < 4; m++ {
		dest := tx.offsets[m]
		for y := 0; y < (16 >> m); y++ {
			for x := 0; x < (16 >> m); x++ {
				if (y < (8 >> m)) != (x < (8 >> m)) {
					tx.pixels[dest] = 0
				} else {
					tx.pixels[dest] = 0x0e
				}
				dest++
			}
		}
	}

	return tx
}

// Caches the data if needed
func (m *Model) LoadExtra() any {
	if m.Extra != nil {
		return m.Extra
	}

	m.load(true)

	return m.Extra
}

func (m *Model) PointInLeaf(p qmath.Vec3) *Leaf {
	if m == nil || m.Nodes == nil {
		sys.Fatalf("Mod_PointInLeaf: bad model")
	}

	nodenum := uint32(0)
	for {
		if nodenum >= uint32(m.NumNodes) {
			return &m.Leafs[nodenum-uint32(m.NumNodes)]
		}
		node := &m.Nodes[nodenum]
		plane := &m.Planes[node.PlaneNum]
		d := plane.Diff(p)
		if d > 0 {
			nodenum = node.Children[0]
		} else {
			nodenum = node.Children[1]
		}
	}
}

var decompressed [MaxMapLeafs / 8]byte

func (m *Model) decompressVis(in []byte) []byte {
	row := (m.NumLeafs + 7) >> 3
	out := 0

	if in == nil { // no vis info, so make all visible
		for row > 0 {
			decompressed[out] = 0xff
			out++
			row--
		}
		return decompressed[:]
	}

	for {
		if in[0] != 0 {
			decompressed[out] = in[0]
			out++
			in = in[1:]
		} else {
			c := int(in[1])
			in = in[2:]
			for c > 0 {
				decompressed[out] = 0
				out++
				c--
			}
		}
		if out >= row {
			break
		}
	}

	return decompressed[:]
}

func (m *Model) LeafPVS(leaf *Leaf) []byte {
	if len(m.Leafs) > 0 && leaf == &m.Leafs[0] {
		return noVis[:]
	}
	return m.decompressVis(leaf.compressedVis)
}

// The per-type free functions are memory management and have no Go
// counterpart.
func Clear() {
	firstModel = nil

	texWads.Close()
}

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

// Loads a model into the cache
func (m *Model) load(crash bool) *Model {
	if !m.needLoad {
		if m.Type == TypeAlias {
			if m.Extra != nil {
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

// Loads in a model for the given name
func ForName(name string, crash bool) *Model {
	mod := find(name)
	return mod.load(crash)
}

/*
==============================================================================
BRUSHMODEL LOADING
==============================================================================
*/

var fileBase []byte

func lumpData(l *lump) []byte {
	return fileBase[l.offset : l.offset+l.length]
}

func readHeader(b []byte) header {
	var h header

	h.version = int32(binary.LittleEndian.Uint32(b))
	for i := 0; i < headerLumps; i++ {
		h.lumps[i].offset = int32(binary.LittleEndian.Uint32(b[4+i*8:]))
		h.lumps[i].length = int32(binary.LittleEndian.Uint32(b[8+i*8:]))
	}
	return h
}

func leFloat(b []byte) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b)) }
func leLong(b []byte) int32    { return int32(binary.LittleEndian.Uint32(b)) }
func leShort(b []byte) int16   { return int16(binary.LittleEndian.Uint16(b)) }

func (m *Model) IsTurbTexture(name string) bool {
	return (m.BSPVersion == BSPVersionQ1 && qtext.At(name, 0) == '*') ||
		(m.BSPVersion == BSPVersionHL && qtext.At(name, 0) == '!')
}

func IsSkyTexture(name string) bool {
	return qtext.At(name, 0) == 's' && qtext.At(name, 1) == 'k' && qtext.At(name, 2) == 'y'
}

// '{' prefix = fence-style texture (palette 255 = transparent), all Q1 BSPs
func IsAlphaTexture(name string) bool {
	return qtext.At(name, 0) == '{'
}

// miptex_t: name[16], width, height, offsets[4]
const miptexSize = 40

func (m *Model) loadTextures(l *lump) {
	var anims, altanims [10]*Texture

	if l.length == 0 {
		m.Textures = nil
		return
	}

	data := lumpData(l)
	nummiptex := int(leLong(data))

	if nummiptex < 0 || nummiptex > 4096 {
		qerr.Errorf("Mod_LoadTextures: bogus nummiptex %d in %s", nummiptex, m.Name)
	}

	m.NumTextures = nummiptex

	var txblock []Texture
	if nummiptex != 0 {
		m.Textures = make([]*Texture, nummiptex)
		txblock = make([]Texture, nummiptex)
	}

	for i := 0; i < nummiptex; i++ {
		var offsets [MipLevels]uint32

		dataofs := leLong(data[4+i*4:])
		if dataofs == -1 {
			continue
		}

		nodata := 0
		if uint32(dataofs)&(1<<31) != 0 {
			nodata = 1
			dataofs = int32(uint32(dataofs) &^ (1 << 31))
		}

		mt := data[dataofs:]
		tx := &txblock[i]
		m.Textures[i] = tx

		mtname := qtext.CString(mt[:16])
		tx.Name = mtname
		if tx.Name == "" {
			tx.Name = qtext.Truncate(fmt.Sprintf("unnamed%d", i), 16)
			console.DPrintf("Warning: unnamed texture in %s, renaming to %.16s\n", m.Name, tx.Name)
		}

		tx.Width = uint32(leLong(mt[16:]))
		tx.Height = uint32(leLong(mt[20:]))

		if tx.Width&15 != 0 || tx.Height&15 != 0 {
			qerr.Errorf("Mod_LoadTextures: Texture %.16s is not 16 aligned", mtname)
		}

		if nodata == 0 {
			for j := 0; j < MipLevels; j++ {
				offsets[j] = uint32(leLong(mt[24+j*4:]))
			}
		}

		// HACK HACK HACK
		if mtname == "shot1sid" && tx.Width == 32 && tx.Height == 32 && checksum.CRC(mt[miptexSize:miptexSize+32*32]) == 65393 {
			// This texture in b_shell1.bsp has some of the first 32 pixels painted white.
			// They are invisible in software, but look really ugly in GL. So we just copy
			// 32 pixels from the bottom to make it look nice.
			copy(mt[miptexSize:miptexSize+32], mt[miptexSize+32*31:miptexSize+32*32])
		}

		host.LoadTexture(m, tx, mt, offsets, nodata)
	}

	// sequence the animations
	for i := 0; i < nummiptex; i++ {
		tx := m.Textures[i]
		if tx == nil || qtext.At(tx.Name, 0) != '+' {
			continue
		}
		if tx.AnimNext != nil {
			continue // already sequenced
		}

		// find the number of frames in the animation
		anims = [10]*Texture{}
		altanims = [10]*Texture{}

		max := int(qtext.At(tx.Name, 1))
		altmax := 0
		if max >= 'a' && max <= 'z' {
			max -= 'a' - 'A'
		}
		if max >= '0' && max <= '9' {
			max -= '0'
			altmax = 0
			anims[max] = tx
			max++
		} else if max >= 'A' && max <= 'J' {
			altmax = max - 'A'
			max = 0
			altanims[altmax] = tx
			altmax++
		} else {
			qerr.Errorf("Mod_LoadTextures: Bad animating texture %.16s", tx.Name)
		}

		for j := i + 1; j < nummiptex; j++ {
			tx2 := m.Textures[j]
			if tx2 == nil || qtext.At(tx2.Name, 0) != '+' {
				continue
			}
			if tx2.Name[2:] != tx.Name[2:] {
				continue
			}

			num := int(qtext.At(tx2.Name, 1))
			if num >= 'a' && num <= 'z' {
				num -= 'a' - 'A'
			}
			if num >= '0' && num <= '9' {
				num -= '0'
				anims[num] = tx2
				if num+1 > max {
					max = num + 1
				}
			} else if num >= 'A' && num <= 'J' {
				num = num - 'A'
				altanims[num] = tx2
				if num+1 > altmax {
					altmax = num + 1
				}
			} else {
				qerr.Errorf("Mod_LoadTextures: Bad animating texture %.16s", tx.Name)
			}
		}

		const ANIM_CYCLE = 2
		// link them all together
		for j := 0; j < max; j++ {
			tx2 := anims[j]
			if tx2 == nil {
				qerr.Errorf("Mod_LoadTextures: Missing frame %d of %.16s", j, tx.Name)
			}
			tx2.AnimTotal = max * ANIM_CYCLE
			tx2.AnimMin = j * ANIM_CYCLE
			tx2.AnimMax = (j + 1) * ANIM_CYCLE
			tx2.AnimNext = anims[(j+1)%max]
			if altmax != 0 {
				tx2.AltAnims = altanims[0]
			}
		}
		for j := 0; j < altmax; j++ {
			tx2 := altanims[j]
			if tx2 == nil {
				qerr.Errorf("Mod_LoadTextures: Missing frame %d of %.16s", j, tx.Name)
			}
			tx2.AnimTotal = altmax * ANIM_CYCLE
			tx2.AnimMin = j * ANIM_CYCLE
			tx2.AnimMax = (j + 1) * ANIM_CYCLE
			tx2.AnimNext = altanims[(j+1)%altmax]
			if max != 0 {
				tx2.AltAnims = anims[0]
			}
		}
	}
}

var LoadLitFiles = cvar.Var{Name: "gl_loadlitfiles", Default: "1"}

func loadLitFile(name string, litfilename *string, litlength *int) []byte {
	var data []byte

	if LoadLitFiles.Float() == 0 {
		return nil
	}

	mapname := host.MapName()
	groupname, system := host.MapGroup(mapname)

	if name != fmt.Sprintf("maps/%s.bsp", mapname) {
		return nil
	}

	*litfilename = fmt.Sprintf("maps/lits/%s.lit", mapname)
	f, flen := fs.Open(*litfilename)

	if flen == -1 {
		*litfilename = fmt.Sprintf("maps/%s.lit", mapname)
		f, flen = fs.Open(*litfilename)
	}

	if flen == -1 {
		*litfilename = fmt.Sprintf("lits/%s.lit", mapname)
		f, flen = fs.Open(*litfilename)
	}

	if flen == -1 && groupname != "" && !system {
		*litfilename = fmt.Sprintf("maps/%s.lit", groupname)
		f, flen = fs.Open(*litfilename)
	}

	if flen == -1 && groupname != "" && !system {
		*litfilename = fmt.Sprintf("lits/%s.lit", groupname)
		f, flen = fs.Open(*litfilename)
	}

	if flen != -1 {
		var buf [8]byte

		if _, err := io.ReadFull(f, buf[:]); flen <= 8 || err != nil || string(buf[:4]) != "QLIT" {
			console.Printf("Corrupt .lit file (%s)...ignoring\n", qtext.FileName(*litfilename))
		} else if lit_ver := leLong(buf[4:]); lit_ver != 1 {
			console.Printf("Unknown .lit file version (v%d)\n", lit_ver)
		} else {
			*litlength = flen - 8

			data = make([]byte, flen-8)

			if _, err := io.ReadFull(f, data); err != nil {
				data = nil
			}
		}

		f.Close()
	}

	return data
}

func (m *Model) loadLighting(l *lump, bspx *bspxHeader) {
	var litfilename string
	var litlength int
	var source string

	m.LightData = nil
	if l.length == 0 {
		return
	}

	if m.BSPVersion == BSPVersionHL {
		m.LightData = make([]byte, l.length)
		copy(m.LightData, lumpData(l))
		return
	}

	// check for a .lit file (highest priority for backwards compat)
	data := loadLitFile(m.Name, &litfilename, &litlength)
	if data != nil && int(l.length)*3 != litlength {
		console.Printf("Warning: .lit file (%s) has incorrect size\n", qtext.FileName(litfilename))
		data = nil
	}
	if data != nil {
		source = ".lit"
	} else {
		// check for inline RGBLIGHTING in BSPX
		var bspxsize int
		bspxdata := findBSPXLump(bspx, "RGBLIGHTING", &bspxsize, fileBase)
		if bspxdata != nil && bspxsize == int(l.length)*3 {
			data = make([]byte, bspxsize)
			copy(data, bspxdata)
			source = "BSPX RGBLIGHTING"
		}
	}

	if data != nil {
		if cvar.Developer.Float() != 0 || cvar.WarnCmd.Float() != 0 {
			console.Printf("Static coloured lighting loaded (%s)\n", source)
		}

		m.LightData = data

		in := lumpData(l)
		out := m.LightData
		for i := 0; i < int(l.length); i++ {
			b := max(int(out[3*i]), max(int(out[3*i+1]), int(out[3*i+2])))

			if b == 0 {
				out[3*i] = in[i]
				out[3*i+1] = in[i]
				out[3*i+2] = in[i]
			} else {
				r := float32(in[i]) / float32(b)
				out[3*i+0] = byte(int(r * float32(out[3*i+0])))
				out[3*i+1] = byte(int(r * float32(out[3*i+1])))
				out[3*i+2] = byte(int(r * float32(out[3*i+2])))
			}
		}

		return
	}

	// no colored lighting available, expand the white lighting data to gray RGB
	m.LightData = make([]byte, int(l.length)*3)

	in := lumpData(l)
	out := m.LightData
	for i := 0; i < int(l.length); i++ {
		d := in[i]
		out[3*i] = d
		out[3*i+1] = d
		out[3*i+2] = d
	}
}

func (m *Model) loadVertexes(l *lump) {
	if l.length%12 != 0 {
		qerr.Errorf("Mod_LoadVertexes: funny lump size in %s", m.Name)
	}
	count := int(l.length) / 12
	in := lumpData(l)
	out := make([]Vertex, count)

	m.Vertexes = out
	m.NumVertexes = count

	for i := 0; i < count; i++ {
		out[i].Position[0] = leFloat(in[i*12:])
		out[i].Position[1] = leFloat(in[i*12+4:])
		out[i].Position[2] = leFloat(in[i*12+8:])
	}
}

func (m *Model) loadEdges(l *lump) {
	if l.length%4 != 0 {
		qerr.Errorf("Mod_LoadEdges: funny lump size in %s", m.Name)
	}
	count := int(l.length) / 4
	in := lumpData(l)
	out := make([]Edge, count+1)

	m.Edges = out
	m.NumEdges = count

	for i := 0; i < count; i++ {
		out[i].V[0] = uint32(uint16(leShort(in[i*4:])))
		out[i].V[1] = uint32(uint16(leShort(in[i*4+2:])))
	}
}

func (m *Model) loadEdgesBSP2(l *lump) {
	if l.length%8 != 0 {
		qerr.Errorf("Mod_LoadEdgesBSP2: funny lump size in %s", m.Name)
	}
	count := int(l.length) / 8
	in := lumpData(l)
	out := make([]Edge, count+1)

	m.Edges = out
	m.NumEdges = count

	for i := 0; i < count; i++ {
		out[i].V[0] = uint32(leLong(in[i*8:]))
		out[i].V[1] = uint32(leLong(in[i*8+4:]))
	}
}

const texInfoSize = 40

func (m *Model) loadTexInfo(l *lump) {
	if l.length%texInfoSize != 0 {
		qerr.Errorf("Mod_LoadTexinfo: funny lump size in %s", m.Name)
	}
	count := int(l.length) / texInfoSize
	in := lumpData(l)
	out := make([]TexInfo, count)

	m.texInfo = out
	m.NumTexInfo = count

	for i := 0; i < count; i++ {
		b := in[i*texInfoSize:]
		o := &out[i]
		for j := 0; j < 2; j++ {
			for k := 0; k < 4; k++ {
				o.Vecs[j][k] = leFloat(b[(j*4+k)*4:])
			}
		}

		miptex := int(leLong(b[32:]))
		o.Flags = int(leLong(b[36:]))

		if m.Textures == nil {
			o.Texture = NoTexture
			o.Flags = 0
		} else {
			if miptex >= m.NumTextures {
				qerr.Errorf("Mod_LoadTexinfo: miptex >= model->numtextures")
			}
			o.Texture = m.Textures[miptex]
			if o.Texture == nil {
				o.Texture = NoTexture // texture not found
				o.Flags = 0
			}
		}
	}
}

// Fills in s->texturemins[] and s->extents[]
func (m *Model) calcSurfaceExtents(s *Surface) {
	var mins, maxs [2]float32
	var bmins, bmaxs [2]int
	var v *Vertex

	mins[0], mins[1] = 999999, 999999
	maxs[0], maxs[1] = -99999, -99999

	tex := s.TexInfo

	for i := 0; i < s.NumEdges; i++ {
		e := m.SurfEdges[s.FirstEdge+i]
		if e < 0 {
			if -e >= m.NumEdges {
				qerr.Errorf("CalcSurfaceExtents: Bad surface edge")
			}
		} else if e >= m.NumEdges {
			qerr.Errorf("CalcSurfaceExtents: Bad surface edge")
		}

		if e >= 0 {
			v = &m.Vertexes[m.Edges[e].V[0]]
		} else {
			v = &m.Vertexes[m.Edges[-e].V[1]]
		}

		for j := 0; j < 2; j++ {
			val := v.Position[0]*tex.Vecs[j][0] +
				v.Position[1]*tex.Vecs[j][1] +
				v.Position[2]*tex.Vecs[j][2] +
				tex.Vecs[j][3]
			if val < mins[j] {
				mins[j] = val
			}
			if val > maxs[j] {
				maxs[j] = val
			}
		}
	}

	for i := 0; i < 2; i++ {
		bmins[i] = int(math.Floor(float64(mins[i] / 16)))
		bmaxs[i] = int(math.Ceil(float64(maxs[i] / 16)))

		s.TextureMins[i] = int16(bmins[i] * 16)
		s.Extents[i] = int16((bmaxs[i] - bmins[i]) * 16)
		if tex.Flags&TexSpecial == 0 && s.Extents[i] > 512 /* 256 */ {
			qerr.Errorf("CalcSurfaceExtents: Bad surface extents")
		}
	}
}

// the drawing flags shared by both face loaders
func (m *Model) surfaceFlags(out *Surface, flags byte) byte {
	// set the drawing flags flag
	// sky, turb and alpha should be mutually exclusive

	if IsSkyTexture(out.TexInfo.Texture.Name) { // sky
		flags |= SurfDrawSky | SurfDrawTiled
		host.Subdivide(m, out) // cut up polygon for warps
		return flags
	}

	if m.IsTurbTexture(out.TexInfo.Texture.Name) { // turbulent
		flags |= SurfDrawTurb | SurfDrawTiled
		for i := 0; i < 2; i++ {
			out.Extents[i] = 16384
			out.TextureMins[i] = -8192
		}
		host.Subdivide(m, out) // cut up polygon for warps
		return flags
	}

	if IsAlphaTexture(out.TexInfo.Texture.Name) {
		flags |= SurfDrawAlpha
	}

	return flags
}

func (m *Model) lightSamples(lightofs int32) []byte {
	if lightofs == -1 || m.LightData == nil {
		return nil
	}
	if m.BSPVersion == BSPVersionHL {
		return m.LightData[lightofs:]
	}
	return m.LightData[lightofs*3:]
}

func (m *Model) loadFaces(l *lump) {
	if l.length%faceSize != 0 {
		qerr.Errorf("Mod_LoadFaces: funny lump size in %s", m.Name)
	}
	count := int(l.length) / faceSize

	if count > 65535 {
		sys.Fatalf("Mod_LoadFaces: count > 65535")
	}

	in := lumpData(l)
	out := make([]Surface, count)
	m.SurfVisible = make([]uint32, (count+31)/32)
	m.SurfFlags = make([]byte, count)

	m.Surfaces = out
	m.NumSurfaces = count

	for surfnum := 0; surfnum < count; surfnum++ {
		b := in[surfnum*faceSize:]
		o := &out[surfnum]
		var flags byte

		o.FirstEdge = int(leLong(b[4:]))
		o.NumEdges = int(leShort(b[8:]))

		planenum := int(leShort(b))
		side := leShort(b[2:])
		if side != 0 {
			flags |= SurfPlaneBack
		}

		o.Plane = &m.Planes[planenum]

		o.TexInfo = &m.texInfo[leShort(b[10:])]

		m.calcSurfaceExtents(o)

		// lighting info
		for i := 0; i < MaxLightmaps; i++ {
			o.Styles[i] = b[12+i]
		}
		o.Samples = m.lightSamples(leLong(b[16:]))

		m.SurfFlags[surfnum] = m.surfaceFlags(o, flags)
	}
}

func (m *Model) loadFacesBSP2(l *lump) {
	if l.length%faceSizeBSP2 != 0 {
		qerr.Errorf("Mod_LoadFacesBSP2: funny lump size in %s", m.Name)
	}
	count := int(l.length) / faceSizeBSP2

	in := lumpData(l)
	out := make([]Surface, count)
	m.SurfVisible = make([]uint32, (count+31)/32)
	m.SurfFlags = make([]byte, count)

	m.Surfaces = out
	m.NumSurfaces = count

	for surfnum := 0; surfnum < count; surfnum++ {
		b := in[surfnum*faceSizeBSP2:]
		o := &out[surfnum]
		var flags byte

		o.FirstEdge = int(leLong(b[8:]))
		o.NumEdges = int(leLong(b[12:]))

		planenum := int(leLong(b))
		side := leLong(b[4:])
		if side != 0 {
			flags |= SurfPlaneBack
		}

		o.Plane = &m.Planes[planenum]

		o.TexInfo = &m.texInfo[leLong(b[16:])]

		m.calcSurfaceExtents(o)

		for i := 0; i < MaxLightmaps; i++ {
			o.Styles[i] = b[20+i]
		}
		o.Samples = m.lightSamples(leLong(b[24:]))

		m.SurfFlags[surfnum] = m.surfaceFlags(o, flags)
	}
}

func (m *Model) loadSurfEdges(l *lump) {
	if l.length%4 != 0 {
		qerr.Errorf("Mod_LoadSurfedges: funny lump size in %s", m.Name)
	}
	count := int(l.length) / 4
	in := lumpData(l)
	out := make([]int, count)

	m.SurfEdges = out
	m.NumSurfEdges = count

	for i := 0; i < count; i++ {
		out[i] = int(leLong(in[i*4:]))
	}
}

func (m *Model) loadVisibility(l *lump) {
	if l.length == 0 {
		m.visData = nil
		return
	}

	m.visData = make([]byte, l.length)
	copy(m.visData, lumpData(l))
}

func openEntityWads(data string) {
	var token string
	var ok bool

	texWads.Close()

	if data == "" {
		return
	}
	if token, data, ok = qtext.Parse(data); !ok {
		return
	}

	if qtext.At(token, 0) != '{' {
		return // error
	}

	for {
		if token, data, ok = qtext.Parse(data); !ok {
			return // error
		}

		if qtext.At(token, 0) == '}' {
			break // end of worldspawn
		}

		key := token
		if qtext.At(key, 0) == '_' {
			key = key[1:]
		}
		key = qtext.Truncate(key, 1024)

		for len(key) > 0 && key[len(key)-1] == ' ' { // remove trailing spaces
			key = key[:len(key)-1]
		}

		if token, data, ok = qtext.Parse(data); !ok {
			return // error
		}

		value := qtext.Truncate(token, 1024)

		if key == "sky" || key == "skyname" {
			host.SetSkyName(value)
		}

		if key == "wad" {
			j := 0
			i := 0
			for i = 0; i < len(value); i++ {
				if value[i] != ';' && value[i] != '\\' && value[i] != '/' && value[i] != ':' {
					break
				}
			}
			if qtext.At(value, i) == 0 {
				continue
			}
			for ; i < 1024; i++ {
				// ignore path - the \\ check is for HalfLife... stupid windoze 'programmers'...
				c := qtext.At(value, i)
				if c == '\\' || c == '/' || c == ':' {
					j = i + 1
				} else if c == ';' || c == 0 {
					if j < i {
						texWads.Open(value[j:i])
					}
					j = i + 1
					if c == 0 {
						break
					}
				}
			}
		}
	}
}

func (m *Model) loadEntities(l *lump) {
	if l.length == 0 {
		m.entities = nil
		return
	}
	m.entities = make([]byte, l.length)
	copy(m.entities, lumpData(l))
	if m.BSPVersion == BSPVersionHL {
		openEntityWads(qtext.CString(m.entities))
	}
}

func (m *Model) loadSubmodels(l *lump) []submodel {
	if l.length%submodelSize != 0 {
		qerr.Errorf("Mod_LoadSubmodels: funny lump size in %s", m.Name)
	}
	count := int(l.length) / submodelSize
	if count > protocol.MaxModels {
		qerr.Errorf("Mod_LoadSubmodels : count > MAX_MODELS")
	}

	m.NumSubmodels = count

	if count == 0 {
		return nil
	}

	in := lumpData(l)
	out := make([]submodel, count)

	for i := 0; i < count; i++ {
		b := in[i*submodelSize:]
		o := &out[i]
		for j := 0; j < 3; j++ { // spread the mins / maxs by a pixel
			o.mins[j] = leFloat(b[j*4:]) - 1
			o.maxs[j] = leFloat(b[12+j*4:]) + 1
			o.origin[j] = leFloat(b[24+j*4:])
		}
		for j := 0; j < maxMapHulls; j++ {
			o.headNode[j] = leLong(b[36+j*4:])
		}
		o.visLeafs = leLong(b[52:])
		o.firstFace = leLong(b[56:])
		o.numFaces = leLong(b[60:])
	}

	return out
}

func (m *Model) setParent(nodenum uint32, parentnum uint32) {
	if nodenum >= uint32(m.NumNodes) {
		m.Leafs[nodenum-uint32(m.NumNodes)].ParentNum = parentnum
		return
	}

	node := &m.Nodes[nodenum]
	node.ParentNum = parentnum

	m.setParent(node.Children[0], nodenum)
	m.setParent(node.Children[1], nodenum)
}

func (m *Model) loadNodes(l *lump) {
	if l.length%nodeSize != 0 {
		qerr.Errorf("Mod_LoadNodes: funny lump size in %s", m.Name)
	}
	count := int(l.length) / nodeSize
	in := lumpData(l)
	out := make([]Node, count)

	m.Nodes = out
	m.NumNodes = count

	for i := 0; i < count; i++ {
		b := in[i*nodeSize:]
		o := &out[i]
		for j := 0; j < 3; j++ {
			o.MinMaxs[j] = float32(leShort(b[8+j*2:]))
			o.MinMaxs[3+j] = float32(leShort(b[14+j*2:]))
		}

		o.PlaneNum = uint32(leLong(b))

		o.FirstSurface = uint32(uint16(leShort(b[20:])))
		o.NumSurfaces = uint32(uint16(leShort(b[22:])))

		for j := 0; j < 2; j++ {
			p := int(leShort(b[4+j*2:]))
			if p >= 0 {
				o.Children[j] = uint32(p)
			} else {
				o.Children[j] = uint32(m.NumNodes + (-1 - p))
			}
		}
	}

	m.setParent(0, 0xffffffff) // sets nodes and leafs
}

func (m *Model) loadNodesBSP2(l *lump) {
	if l.length%nodeSizeBSP2 != 0 {
		qerr.Errorf("Mod_LoadNodesBSP2: funny lump size in %s", m.Name)
	}
	count := int(l.length) / nodeSizeBSP2
	in := lumpData(l)
	out := make([]Node, count)

	m.Nodes = out
	m.NumNodes = count

	for i := 0; i < count; i++ {
		b := in[i*nodeSizeBSP2:]
		o := &out[i]
		for j := 0; j < 3; j++ {
			o.MinMaxs[j] = leFloat(b[12+j*4:])
			o.MinMaxs[3+j] = leFloat(b[24+j*4:])
		}

		o.PlaneNum = uint32(leLong(b))

		o.FirstSurface = uint32(leLong(b[36:]))
		o.NumSurfaces = uint32(leLong(b[40:]))

		for j := 0; j < 2; j++ {
			p := int(leLong(b[4+j*4:]))
			if p >= 0 {
				o.Children[j] = uint32(p)
			} else {
				o.Children[j] = uint32(m.NumNodes + (-1 - p))
			}
		}
	}

	m.setParent(0, 0xffffffff) // sets nodes and leafs
}

func (m *Model) loadLeafs(l *lump) {
	if l.length%leafSize != 0 {
		qerr.Errorf("Mod_LoadLeafs: funny lump size in %s", m.Name)
	}
	count := int(l.length) / leafSize
	in := lumpData(l)
	out := make([]Leaf, count)
	m.LeafSolid = make([]uint32, (count+31)/32)

	m.Leafs = out
	m.NumLeafs = count
	for i := 0; i < count; i++ {
		b := in[i*leafSize:]
		o := &out[i]
		for j := 0; j < 3; j++ {
			o.MinMaxs[j] = float32(leShort(b[8+j*2:]))
			o.MinMaxs[3+j] = float32(leShort(b[14+j*2:]))
		}

		p := leLong(b)
		o.Contents = int16(p)

		if p == ContentsSolid {
			m.LeafSolid[i/32] |= 1 << (i % 32)
		}

		o.FirstMarkSurface = uint32(uint16(leShort(b[20:])))
		o.NumMarkSurfaces = int(uint16(leShort(b[22:])))

		p = leLong(b[4:])
		if p == -1 || int(p) >= len(m.visData) {
			o.compressedVis = nil
		} else {
			o.compressedVis = m.visData[p:]
		}

		for j := 0; j < 4; j++ {
			o.AmbientLevel[j] = b[24+j]
		}

		if o.Contents != ContentsEmpty {
			for j := 0; j < o.NumMarkSurfaces; j++ {
				m.SurfFlags[m.MarkSurfaces[o.FirstMarkSurface+uint32(j)]] |= SurfUnderwater
			}
		}
	}
}

func (m *Model) loadLeafsBSP2(l *lump) {
	if l.length%leafSizeBSP2 != 0 {
		qerr.Errorf("Mod_LoadLeafsBSP2: funny lump size in %s", m.Name)
	}
	count := int(l.length) / leafSizeBSP2
	in := lumpData(l)
	out := make([]Leaf, count)
	m.LeafSolid = make([]uint32, (count+31)/32)

	m.Leafs = out
	m.NumLeafs = count
	for i := 0; i < count; i++ {
		b := in[i*leafSizeBSP2:]
		o := &out[i]
		for j := 0; j < 3; j++ {
			o.MinMaxs[j] = leFloat(b[8+j*4:])
			o.MinMaxs[3+j] = leFloat(b[20+j*4:])
		}

		p := leLong(b)
		o.Contents = int16(p)

		if p == ContentsSolid {
			m.LeafSolid[i/32] |= 1 << (i % 32)
		}

		o.FirstMarkSurface = uint32(leLong(b[32:]))
		o.NumMarkSurfaces = int(leLong(b[36:]))

		p = leLong(b[4:])
		if p == -1 || int(p) >= len(m.visData) {
			o.compressedVis = nil
		} else {
			o.compressedVis = m.visData[p:]
		}

		for j := 0; j < 4; j++ {
			o.AmbientLevel[j] = b[40+j]
		}

		if o.Contents != ContentsEmpty {
			for j := 0; j < o.NumMarkSurfaces; j++ {
				m.SurfFlags[m.MarkSurfaces[o.FirstMarkSurface+uint32(j)]] |= SurfUnderwater
			}
		}
	}
}

func (m *Model) setHull(hull *Hull, count int, mins, maxs qmath.Vec3) {
	hull.ClipNodes = m.clipNodes
	hull.FirstClipNode = 0
	hull.LastClipNode = count - 1
	hull.Planes = m.Planes
	hull.ClipMins = mins
	hull.ClipMaxs = maxs
}

func (m *Model) loadClipNodes(l *lump) {
	if l.length%clipNodeSize != 0 {
		qerr.Errorf("Mod_LoadClipnodes: funny lump size in %s", m.Name)
	}
	count := int(l.length) / clipNodeSize
	in := lumpData(l)
	out := make([]ClipNode, count)

	m.clipNodes = out
	m.NumClipNodes = count

	if m.BSPVersion == BSPVersionHL {
		m.setHull(&m.Hulls[1], count, qmath.Vec3{-16, -16, -36}, qmath.Vec3{16, 16, 36})
		m.setHull(&m.Hulls[2], count, qmath.Vec3{-32, -32, -32}, qmath.Vec3{32, 32, 32})
		m.setHull(&m.Hulls[3], count, qmath.Vec3{-16, -16, -18}, qmath.Vec3{16, 16, 18})
	} else {
		m.setHull(&m.Hulls[1], count, qmath.Vec3{-16, -16, -24}, qmath.Vec3{16, 16, 32})
		m.setHull(&m.Hulls[2], count, qmath.Vec3{-32, -32, -24}, qmath.Vec3{32, 32, 64})
	}

	for i := 0; i < count; i++ {
		b := in[i*clipNodeSize:]
		out[i].PlaneNum = int(leLong(b))
		out[i].Children[0] = int(leShort(b[4:]))
		out[i].Children[1] = int(leShort(b[6:]))
	}
}

func (m *Model) loadClipNodesBSP2(l *lump) {
	if l.length%clipNodeSizeBSP2 != 0 {
		qerr.Errorf("Mod_LoadClipnodesBSP2: funny lump size in %s", m.Name)
	}
	count := int(l.length) / clipNodeSizeBSP2
	in := lumpData(l)
	out := make([]ClipNode, count)

	m.clipNodes = out
	m.NumClipNodes = count

	// BSP2 has no HL variant; hull dimensions follow vanilla Q1 values.
	m.setHull(&m.Hulls[1], count, qmath.Vec3{-16, -16, -24}, qmath.Vec3{16, 16, 32})
	m.setHull(&m.Hulls[2], count, qmath.Vec3{-32, -32, -24}, qmath.Vec3{32, 32, 64})

	for i := 0; i < count; i++ {
		b := in[i*clipNodeSizeBSP2:]
		out[i].PlaneNum = int(leLong(b))
		out[i].Children[0] = int(leLong(b[4:]))
		out[i].Children[1] = int(leLong(b[8:]))
	}
}

// Deplicate the drawing hull structure as a clipping hull
func (m *Model) makeHull0() {
	hull := &m.Hulls[0]

	count := m.NumNodes
	out := make([]ClipNode, count)

	hull.ClipNodes = out
	hull.FirstClipNode = 0
	hull.LastClipNode = count - 1
	hull.Planes = m.Planes

	for i := 0; i < count; i++ {
		in := &m.Nodes[i]
		out[i].PlaneNum = int(in.PlaneNum)
		for j := 0; j < 2; j++ {
			if in.Children[j] >= uint32(m.NumNodes) {
				out[i].Children[j] = int(m.Leafs[in.Children[j]-uint32(m.NumNodes)].Contents)
			} else {
				out[i].Children[j] = int(in.Children[j])
			}
		}
	}
}

func (m *Model) loadMarkSurfaces(l *lump) {
	if l.length%markSurfaceSize != 0 {
		qerr.Errorf("Mod_LoadMarksurfaces: funny lump size in %s", m.Name)
	}
	count := int(l.length) / markSurfaceSize
	in := lumpData(l)
	out := make([]uint32, count)

	m.MarkSurfaces = out
	m.numMarkSurfaces = count

	for i := 0; i < count; i++ {
		j := int(uint16(leShort(in[i*2:])))
		if j >= m.NumSurfaces {
			qerr.Errorf("Mod_LoadMarksurfaces: bad surface number")
		}
		out[i] = uint32(j)
	}
}

func (m *Model) loadMarkSurfacesBSP2(l *lump) {
	if l.length%markSurfaceSizeBSP2 != 0 {
		qerr.Errorf("Mod_LoadMarksurfacesBSP2: funny lump size in %s", m.Name)
	}
	count := int(l.length) / markSurfaceSizeBSP2
	in := lumpData(l)
	out := make([]uint32, count)

	m.MarkSurfaces = out
	m.numMarkSurfaces = count

	for i := 0; i < count; i++ {
		j := uint32(leLong(in[i*4:]))
		if int(j) >= m.NumSurfaces {
			qerr.Errorf("Mod_LoadMarksurfacesBSP2: bad surface number")
		}
		out[i] = j
	}
}

func (m *Model) loadPlanes(l *lump) {
	if l.length%planeSize != 0 {
		qerr.Errorf("Mod_LoadPlanes: funny lump size in %s", m.Name)
	}
	count := int(l.length) / planeSize

	if count > 65535 {
		sys.Fatalf("Mod_LoadPlanes: count > 65535")
	}

	in := lumpData(l)
	out := make([]qmath.Plane, count)

	m.Planes = out
	m.numPlanes = count

	for i := 0; i < count; i++ {
		b := in[i*planeSize:]
		o := &out[i]
		bits := 0
		for j := 0; j < 3; j++ {
			o.Normal[j] = leFloat(b[j*4:])
			if o.Normal[j] < 0 {
				bits |= 1 << j
			}
		}

		o.Dist = leFloat(b[12:])
		o.Type = byte(leLong(b[16:]))
		o.SignBits = byte(bits)
	}
}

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

// Returns the data of a named BSPX lump (or nil).
func findBSPXLump(bspx *bspxHeader, lumpName string, plumpsize *int, data []byte) []byte {
	if bspx == nil {
		return nil
	}

	for i := range bspx.lumps {
		lump := &bspx.lumps[i]
		if lump.name == lumpName {
			if plumpsize != nil {
				*plumpsize = int(lump.length)
			}
			return data[lump.offset : lump.offset+lump.length]
		}
	}

	return nil
}

// Locate BSPX header past last BSP lump
func loadBSPX(filesize int, data []byte) *bspxHeader {
	header := readHeader(data)

	xofs := 0
	for i := 0; i < headerLumps; i++ {
		end := int(header.lumps[i].offset + header.lumps[i].length)
		if end > xofs {
			xofs = end
		}
	}

	if xofs+bspxHeaderSize > filesize {
		return nil
	}

	if string(data[xofs:xofs+4]) != "BSPX" {
		return nil
	}

	xheader := &bspxHeader{}
	xheader.numLumps = leLong(data[xofs+4:])
	if xheader.numLumps < 0 || xofs+bspxHeaderSize+int(xheader.numLumps)*bspxLumpSize > filesize {
		return nil
	}

	xheader.lumps = make([]bspxLump, xheader.numLumps)
	for i := range xheader.lumps {
		b := data[xofs+bspxHeaderSize+i*bspxLumpSize:]
		lump := &xheader.lumps[i]
		lump.name = qtext.CString(b[:24])
		lump.offset = leLong(b[24:])
		lump.length = leLong(b[28:])
		if lump.offset < 0 || lump.length < 0 || uint32(lump.offset+lump.length) > uint32(filesize) {
			return nil
		}
	}

	return xheader
}

func (m *Model) loadBrush(buffer []byte) {
	m.Type = TypeBrush

	header := readHeader(buffer)

	m.BSPVersion = int(header.version)

	if m.BSPVersion != BSPVersionQ1 && m.BSPVersion != BSPVersionHL && m.BSPVersion != BSPVersion2 {
		qerr.Errorf("Mod_LoadBrushModel: %s has wrong version number (%d should be %d (Quake), %d (HalfLife) or %d (BSP2))", m.Name, m.BSPVersion, BSPVersionQ1, BSPVersionHL, BSPVersion2)
	}

	m.IsWorld = m.Name == fmt.Sprintf("maps/%s.bsp", host.MapName())

	fileBase = buffer

	bspx := loadBSPX(fs.FileSize, fileBase)
	if bspx != nil {
		console.DPrintf("BSPX header in %s: %d lumps\n", m.Name, bspx.numLumps)
		for j := range bspx.lumps {
			console.DPrintf("  [%d] %s (%d bytes)\n", j, bspx.lumps[j].name, bspx.lumps[j].length)
		}
	}

	if m.IsWorld {
		var bspformat string
		if m.BSPVersion == BSPVersionQ1 {
			bspformat = "BSP29"
		} else if m.BSPVersion == BSPVersionHL {
			bspformat = "BSP30 (HalfLife)"
		} else if m.BSPVersion == BSPVersion2 {
			bspformat = "BSP2"
		} else if m.BSPVersion == BSPVersion2PSB {
			bspformat = "2PSB"
		} else {
			bspformat = "unknown"
		}

		if bspx != nil {
			s := "s"
			if bspx.numLumps == 1 {
				s = ""
			}
			console.Printf("%s: %s + BSPX (%d lump%s)\n", m.Name, bspformat, bspx.numLumps, s)
		} else {
			console.Printf("%s: %s\n", m.Name, bspformat)
		}
	}

	// checksum all of the map, except for entities
	m.checksum = 0
	m.Checksum2 = 0

	for i := 0; i < headerLumps; i++ {
		if i == lumpEntities {
			continue
		}

		checksumvalue := checksum.MD4Fold(lumpData(&header.lumps[i])[:int(header.lumps[i].length)])

		m.checksum ^= checksumvalue

		if i == lumpVisibility || i == lumpLeafs || i == lumpNodes {
			continue
		}

		m.Checksum2 ^= checksumvalue
	}

	// load into heap

	m.loadEntities(&header.lumps[lumpEntities])
	m.loadVertexes(&header.lumps[lumpVertexes])
	if m.BSPVersion == BSPVersion2 {
		m.loadEdgesBSP2(&header.lumps[lumpEdges])
	} else {
		m.loadEdges(&header.lumps[lumpEdges])
	}
	m.loadSurfEdges(&header.lumps[lumpSurfEdges])
	m.loadTextures(&header.lumps[lumpTextures])
	m.loadLighting(&header.lumps[lumpLighting], bspx)
	m.loadPlanes(&header.lumps[lumpPlanes])
	m.loadTexInfo(&header.lumps[lumpTexInfo])
	if m.BSPVersion == BSPVersion2 {
		m.loadFacesBSP2(&header.lumps[lumpFaces])
		m.loadMarkSurfacesBSP2(&header.lumps[lumpMarkSurfaces])
	} else {
		m.loadFaces(&header.lumps[lumpFaces])
		m.loadMarkSurfaces(&header.lumps[lumpMarkSurfaces])
	}
	m.loadVisibility(&header.lumps[lumpVisibility])
	if m.BSPVersion == BSPVersion2 {
		m.loadLeafsBSP2(&header.lumps[lumpLeafs])
		m.loadNodesBSP2(&header.lumps[lumpNodes])
		m.loadClipNodesBSP2(&header.lumps[lumpClipNodes])
	} else {
		m.loadLeafs(&header.lumps[lumpLeafs])
		m.loadNodes(&header.lumps[lumpNodes])
		m.loadClipNodes(&header.lumps[lumpClipNodes])
	}
	subdmodels := m.loadSubmodels(&header.lumps[lumpModels])

	m.makeHull0()

	m.NumFrames = 2 // regular and alternate animation

	if m.NumSubmodels != 0 {
		if m.NumSubmodels > 1 {
			m.Submodels = make([]Model, m.NumSubmodels-1)
		} else {
			m.Submodels = nil
		}

		mainmodel := m

		// set up the submodels (FIXME: this is confusing)
		for i := 0; i < m.NumSubmodels; i++ {
			bm := &subdmodels[i]

			m.Hulls[0].FirstClipNode = int(bm.headNode[0])
			for j := 1; j < maxMapHulls; j++ {
				m.Hulls[j].FirstClipNode = int(bm.headNode[j])
				m.Hulls[j].LastClipNode = m.NumClipNodes - 1
			}

			m.FirstModelSurface = int(bm.firstFace)
			m.NumModelSurfaces = int(bm.numFaces)

			m.Maxs = bm.maxs
			m.Mins = bm.mins

			m.Radius = radiusFromBounds(m.Mins, m.Maxs)

			m.NumLeafs = int(bm.visLeafs)

			if i < m.NumSubmodels-1 {
				// duplicate the basic information

				nextmodel := &m.Submodels[i]
				*nextmodel = *m
				nextmodel.Name = fmt.Sprintf("%s*%d", mainmodel.Name, i+1)
				m = nextmodel
			}
		}
	}
}

/*
==============================================================================
ALIAS MODELS
==============================================================================
*/

// modelgen.h
const (
	aliasVersion = 6
	aliasOnSeam  = 0x0020

	aliasSingle = 0
	aliasGroup  = 1

	aliasSkinSingle = 0
	aliasSkinGroup  = 1

	DTFacesFront = 0x0010

	aliasHeaderSize   = 84
	stVertSize        = 12
	triangleSize      = 16
	triVertexSize     = 4
	aliasFrameSize    = 24
	aliasGroupSize    = 12
	aliasIntervalSize = 4
)

// r_local.h
const (
	maxSkinHeight      = 480
	aliasBaseSizeRatio = 1.0 / 11.0
)

type TriVertex struct {
	V                [3]byte
	LightNormalIndex byte
}

type stVert struct {
	onSeam int
	s      int
	t      int
}

type triangle struct {
	facesFront int
	vertIndex  [3]int
}

type AliasFrame struct {
	FirstPose int
	NumPoses  int
	Interval  float32
	BBoxMin   qmath.Vec3
	BBoxMax   qmath.Vec3
	Radius    float32
	name      string
}

const maxSkins = 32

type Alias struct {
	Scale          qmath.Vec3
	ScaleOrigin    qmath.Vec3
	boundingRadius float32
	eyePosition    qmath.Vec3
	NumSkins       int
	skinWidth      int
	skinHeight     int
	NumVerts       int
	NumTris        int
	NumFrames      int
	size           float32

	// vertex array stuff, filled by R_MakeAliasModelDisplayLists
	TotalVerts   uint16
	Collisions   uint32
	CollisionMap []uint16
	Indices      []uint16
	IndexMin     uint16
	IndexMax     uint16
	TexCoords    []float32
	PoseVerts    []TriVertex // numverts * numposes

	NumPoses int

	Tex        [maxSkins][4]int
	Fullbright [maxSkins][4]int
	Frames     []AliasFrame
}

const (
	maxAliasVerts  = 2048
	maxAliasFrames = 256
	maxAliasTris   = 2048
)

var stVerts [maxAliasVerts]stVert
var triangles [maxAliasTris]triangle

// a pose is a single set of vertexes.  a frame may be
// an animating sequence of poses; each entry is the file data from the
// pose's first trivertx_t on
var poseVerts [maxAliasFrames][]byte
var poseNum int

func (a *Alias) loadFrame(pin []byte, frame *AliasFrame) []byte {
	frame.name = qtext.CString(pin[8:24])
	frame.FirstPose = poseNum
	frame.NumPoses = 1

	for i := 0; i < 3; i++ {
		// these are byte values, so we don't have to worry about endianness
		frame.BBoxMin[i] = float32(pin[i])*a.Scale[i] + a.ScaleOrigin[i]
		frame.BBoxMax[i] = float32(pin[4+i])*a.Scale[i] + a.ScaleOrigin[i]
	}
	frame.Radius = radiusFromBounds(frame.BBoxMin, frame.BBoxMax)

	pinframe := pin[aliasFrameSize:]

	poseVerts[poseNum] = pinframe
	poseNum++

	return pinframe[a.NumVerts*triVertexSize:]
}

func (a *Alias) loadFrameGroup(pin []byte, frame *AliasFrame) []byte {
	numframes := int(leLong(pin))

	frame.FirstPose = poseNum
	frame.NumPoses = numframes

	for i := 0; i < 3; i++ {
		// these are byte values, so we don't have to worry about endianness
		frame.BBoxMin[i] = float32(pin[4+i])*a.Scale[i] + a.ScaleOrigin[i]
		frame.BBoxMax[i] = float32(pin[8+i])*a.Scale[i] + a.ScaleOrigin[i]
	}
	frame.Radius = radiusFromBounds(frame.BBoxMin, frame.BBoxMax)

	pin_intervals := pin[aliasGroupSize:]

	frame.Interval = leFloat(pin_intervals)

	ptemp := pin_intervals[numframes*aliasIntervalSize:]

	for i := 0; i < numframes; i++ {
		poseVerts[poseNum] = ptemp[aliasFrameSize:]
		poseNum++

		ptemp = ptemp[aliasFrameSize+a.NumVerts*triVertexSize:]
	}

	return ptemp
}

//=========================================================

type fillPoint struct {
	x, y int16
}

// must be a power of 2
const fillFifoSize = 0x1000
const fillFifoMask = fillFifoSize - 1

// Fill background pixels so mipmapping doesn't have haloes - Ed
func floodFillSkin(skin []byte, skinwidth, skinheight int) {
	fillcolor := skin[0] // assume this is the pixel to fill
	var fifo [fillFifoSize]fillPoint
	inpt, outpt := 0, 0

	// The search for opaque black in the palette compares against a value
	// no entry has, so the fill has always used colour 0.
	const filledcolor = 0

	// can't fill to filled color or to transparent color (used as visited marker)
	if int(fillcolor) == filledcolor || fillcolor == 255 {
		return
	}

	fifo[inpt].x, fifo[inpt].y = 0, 0
	inpt = (inpt + 1) & fillFifoMask

	for outpt != inpt {
		x, y := int(fifo[outpt].x), int(fifo[outpt].y)
		fdc := filledcolor
		pos := x + skinwidth*y

		outpt = (outpt + 1) & fillFifoMask

		step := func(off, dx, dy int) {
			if skin[pos+off] == fillcolor {
				skin[pos+off] = 255
				fifo[inpt].x, fifo[inpt].y = int16(x+dx), int16(y+dy)
				inpt = (inpt + 1) & fillFifoMask
			} else if skin[pos+off] != 255 {
				fdc = int(skin[pos+off])
			}
		}

		if x > 0 {
			step(-1, -1, 0)
		}
		if x < skinwidth-1 {
			step(1, 1, 0)
		}
		if y > 0 {
			step(-skinwidth, 0, -1)
		}
		if y < skinheight-1 {
			step(skinwidth, 0, 1)
		}
		skin[x+skinwidth*y] = byte(fdc)
	}
}

func (m *Model) loadSkins(pheader *Alias, numskins int, pskintype []byte) []byte {
	var gl_texnum, fb_texnum int

	// the C code takes this once, so every flood fill works on the first skin
	skin := pskintype[4:]

	if numskins < 1 || numskins > maxSkins {
		qerr.Errorf("Mod_LoadAllSkins: Invalid # of skins: %d\n", numskins)
	}

	s := pheader.skinWidth * pheader.skinHeight

	basename := qtext.TruncateStripExt(qtext.FileName(m.Name), 64)

	for i := 0; i < numskins; i++ {
		if leLong(pskintype) == aliasSkinSingle {
			floodFillSkin(skin, pheader.skinWidth, pheader.skinHeight)

			// save 8 bit texels for the player model to remap
			if m.Hint == HintPlayer {
				host.PlayerSkin(pskintype[4:4+s], pheader.skinWidth, pheader.skinHeight)
			}

			identifier := qtext.Truncate(fmt.Sprintf("%s_%d", basename, i), 64)

			gl_texnum, fb_texnum = host.LoadSkin(m, identifier, pheader.skinWidth, pheader.skinHeight, pskintype[4:4+s])

			for k := 0; k < 4; k++ {
				pheader.Tex[i][k] = gl_texnum
				pheader.Fullbright[i][k] = fb_texnum
			}

			pskintype = pskintype[4+s:]
		} else {
			// animating skin group.  yuck.
			pskintype = pskintype[4:]
			groupskins := int(leLong(pskintype))
			pinskinintervals := pskintype[4:]

			pskintype = pinskinintervals[groupskins*4:]

			j := 0
			for j = 0; j < groupskins; j++ {
				floodFillSkin(skin, pheader.skinWidth, pheader.skinHeight)

				identifier := qtext.Truncate(fmt.Sprintf("%s_%d_%d", basename, i, j), 64)

				gl_texnum, fb_texnum = host.LoadSkin(m, identifier, pheader.skinWidth, pheader.skinHeight, pskintype[:s])

				pheader.Tex[i][j&3] = gl_texnum
				pheader.Fullbright[i][j&3] = fb_texnum

				pskintype = pskintype[s:]
			}

			for k := j; j < 4; j++ {
				pheader.Tex[i][j&3] = pheader.Tex[i][j-k]
				pheader.Fullbright[i][j&3] = pheader.Fullbright[i][j-k]
			}
		}
	}

	return pskintype
}

//=========================================================================

func (m *Model) loadAlias(buffer []byte) {
	// some models are special
	if m.Name == "progs/player.mdl" {
		m.Hint = HintPlayer
	} else if m.Name == "progs/eyes.mdl" {
		m.Hint = HintEyes
	} else if m.Name == "progs/flame.mdl" || m.Name == "progs/flame2.mdl" {
		m.Hint = HintFlame
	} else if m.Name == "progs/bolt.mdl" || m.Name == "progs/bolt2.mdl" || m.Name == "progs/bolt3.mdl" {
		m.Hint = HintThunderbolt
	} else if m.Name == "progs/backpack.mdl" {
		m.Hint = HintBackpack
	} else {
		m.Hint = HintNormal
	}

	pinmodel := buffer

	version := int(leLong(pinmodel[4:]))

	if version != aliasVersion {
		qerr.Errorf("Mod_LoadAliasModel: %s has wrong version number (%d should be %d)\n", m.Name, version, aliasVersion)
		return
	}

	numframes := int(leLong(pinmodel[68:]))
	if numframes < 1 || numframes > 65535 {
		qerr.Errorf("Mod_LoadAliasModel: Invalid number of alias frames")
	}

	// allocate space for a working header, plus all the data except the frames, skin and group info
	pheader := &Alias{Frames: make([]AliasFrame, numframes)}

	m.Flags = int(leLong(pinmodel[76:]))

	// endian-adjust and copy the data, starting with the alias model header
	pheader.boundingRadius = leFloat(pinmodel[32:])
	pheader.NumSkins = int(leLong(pinmodel[48:]))
	pheader.skinWidth = int(leLong(pinmodel[52:]))
	pheader.skinHeight = int(leLong(pinmodel[56:]))

	if pheader.skinHeight > maxSkinHeight {
		qerr.Errorf("Mod_LoadAliasModel: model %s has a skin taller than %d", m.Name, maxSkinHeight)
	}

	pheader.NumVerts = int(leLong(pinmodel[60:]))

	if pheader.NumVerts <= 0 {
		qerr.Errorf("Mod_LoadAliasModel: model %s has no vertices", m.Name)
	}

	if pheader.NumVerts > maxAliasVerts {
		qerr.Errorf("Mod_LoadAliasModel: model %s has too many vertices", m.Name)
	}

	pheader.NumTris = int(leLong(pinmodel[64:]))

	if pheader.NumTris <= 0 {
		qerr.Errorf("Mod_LoadAliasModel: model %s has no triangles", m.Name)
	}

	pheader.NumFrames = numframes

	pheader.size = float32(float64(leFloat(pinmodel[80:])) * aliasBaseSizeRatio)
	m.sync = syncType(leLong(pinmodel[72:]))
	m.NumFrames = pheader.NumFrames

	for i := 0; i < 3; i++ {
		pheader.Scale[i] = leFloat(pinmodel[8+i*4:])
		pheader.ScaleOrigin[i] = leFloat(pinmodel[20+i*4:])
		pheader.eyePosition[i] = leFloat(pinmodel[36+i*4:])
	}

	// load the skins
	pskintype := pinmodel[aliasHeaderSize:]
	pskintype = m.loadSkins(pheader, pheader.NumSkins, pskintype)

	// load base s and t vertices
	pinstverts := pskintype

	for i := 0; i < pheader.NumVerts; i++ {
		b := pinstverts[i*stVertSize:]
		stVerts[i].onSeam = int(leLong(b))
		stVerts[i].s = int(leLong(b[4:]))
		stVerts[i].t = int(leLong(b[8:]))
	}

	// load triangle lists
	pintriangles := pinstverts[pheader.NumVerts*stVertSize:]

	for i := 0; i < pheader.NumTris; i++ {
		b := pintriangles[i*triangleSize:]
		triangles[i].facesFront = int(leLong(b))

		for j := 0; j < 3; j++ {
			triangles[i].vertIndex[j] = int(leLong(b[4+j*4:]))
		}
	}

	// load the frames
	poseNum = 0
	pframetype := pintriangles[pheader.NumTris*triangleSize:]

	m.Mins = qmath.Vec3{255, 255, 255}
	m.Maxs = qmath.Vec3{0, 0, 0}

	for i := 0; i < numframes; i++ {
		frametype := leLong(pframetype)

		if frametype == aliasSingle {
			pframetype = pheader.loadFrame(pframetype[4:], &pheader.Frames[i])
		} else {
			pframetype = pheader.loadFrameGroup(pframetype[4:], &pheader.Frames[i])
		}

		for j := 0; j < 3; j++ {
			m.Mins[j] = min(m.Mins[j], pheader.Frames[i].BBoxMin[j])
			m.Maxs[j] = max(m.Maxs[j], pheader.Frames[i].BBoxMax[j])
		}
	}

	m.Radius = radiusFromBounds(m.Mins, m.Maxs)

	pheader.NumPoses = poseNum

	m.Type = TypeAlias

	// build the draw lists
	pheader.buildMesh()

	m.Extra = pheader
}

/*
==============================================================================
SPRITE MODELS
==============================================================================
*/

// spritegn.h
const (
	spriteVersion = 1

	SpriteVPParallelUpright  = 0
	SpriteFacingUpright      = 1
	SpriteVPParallel         = 2
	SpriteOriented           = 3
	SpriteVPParallelOriented = 4

	spriteHeaderSize   = 36
	spriteFrameSize    = 16
	spriteGroupSize    = 4
	spriteIntervalSize = 4
)

type SpriteFrameType int

const (
	SpriteFrameSingle SpriteFrameType = iota
	SpriteFrameGroup
)

type SpriteFrame struct {
	width       int
	height      int
	Up, Down    float32
	Left, Right float32
	Tex         int
}

type SpriteGroup struct {
	NumFrames int
	Intervals []float32
	Frames    []*SpriteFrame
}

// C keeps one pointer and casts it by type; here a group has its own field.
type SpriteFrameDesc struct {
	Type  SpriteFrameType
	Frame *SpriteFrame
	Group *SpriteGroup
}

type Sprite struct {
	Type       int
	maxWidth   int
	maxHeight  int
	NumFrames  int
	beamLength float32 // remove?
	Frames     []SpriteFrameDesc
}

func (m *Model) loadSpriteFrame(pin []byte, ppframe **SpriteFrame, framenum int) []byte {
	var origin [2]int

	basename := qtext.TruncateStripExt(qtext.FileName(m.Name), 64)

	width := int(leLong(pin[8:]))
	height := int(leLong(pin[12:]))
	size := width * height

	pspriteframe := &SpriteFrame{}

	*ppframe = pspriteframe

	pspriteframe.width = width
	pspriteframe.height = height
	origin[0] = int(leLong(pin))
	origin[1] = int(leLong(pin[4:]))

	pspriteframe.Up = float32(origin[1])
	pspriteframe.Down = float32(origin[1] - height)
	pspriteframe.Left = float32(origin[0])
	pspriteframe.Right = float32(width + origin[0])

	identifier := qtext.Truncate(fmt.Sprintf("sprites/%s_%d", basename, framenum), 64)
	pspriteframe.Tex = host.LoadSpriteFrame(m, identifier, width, height, pin[spriteFrameSize:spriteFrameSize+size])

	return pin[spriteFrameSize+size:]
}

func (m *Model) loadSpriteGroup(pin []byte, pgroup **SpriteGroup, framenum int) []byte {
	numframes := int(leLong(pin))
	if numframes < 1 || numframes >= 65536 {
		qerr.Errorf("Invalid number of sprite frames")
	}

	pspritegroup := &SpriteGroup{Frames: make([]*SpriteFrame, numframes)}

	pspritegroup.NumFrames = numframes

	*pgroup = pspritegroup

	pin_intervals := pin[spriteGroupSize:]

	poutintervals := make([]float32, numframes)

	pspritegroup.Intervals = poutintervals

	for i := 0; i < numframes; i++ {
		poutintervals[i] = leFloat(pin_intervals[i*spriteIntervalSize:])
		if poutintervals[i] <= 0.0 {
			qerr.Errorf("Mod_LoadSpriteGroup: interval <= 0")
		}
	}

	ptemp := pin_intervals[numframes*spriteIntervalSize:]

	for i := 0; i < numframes; i++ {
		ptemp = m.loadSpriteFrame(ptemp, &pspritegroup.Frames[i], framenum*100+i)
	}

	return ptemp
}

func (m *Model) loadSprite(buffer []byte) {
	pin := buffer

	version := int(leLong(pin[4:]))

	if version != spriteVersion {
		qerr.Errorf("Mod_LoadSpriteModel: %s has wrong version number (%d should be %d)", m.Name, version, spriteVersion)
		return
	}

	numframes := int(leLong(pin[24:]))

	psprite := &Sprite{}
	if numframes >= 1 {
		psprite.Frames = make([]SpriteFrameDesc, numframes)
	}

	m.Extra = psprite

	psprite.Type = int(leLong(pin[8:]))
	psprite.maxWidth = int(leLong(pin[16:]))
	psprite.maxHeight = int(leLong(pin[20:]))
	psprite.beamLength = leFloat(pin[28:])
	m.sync = syncType(leLong(pin[32:]))
	psprite.NumFrames = numframes

	m.Mins[0] = float32(-psprite.maxWidth / 2)
	m.Mins[1] = m.Mins[0]
	m.Maxs[0] = float32(psprite.maxWidth / 2)
	m.Maxs[1] = m.Maxs[0]
	m.Mins[2] = float32(-psprite.maxHeight / 2)
	m.Maxs[2] = float32(psprite.maxHeight / 2)

	// load the frames
	if numframes < 1 {
		qerr.Errorf("Mod_LoadSpriteModel: Invalid # of frames: %d\n", numframes)
	}

	m.NumFrames = numframes

	pframetype := pin[spriteHeaderSize:]

	for i := 0; i < numframes; i++ {
		frametype := SpriteFrameType(leLong(pframetype))
		psprite.Frames[i].Type = frametype

		if frametype == SpriteFrameSingle {
			pframetype = m.loadSpriteFrame(pframetype[4:], &psprite.Frames[i].Frame, i)
		} else {
			pframetype = m.loadSpriteGroup(pframetype[4:], &psprite.Frames[i].Group, i)
		}
	}

	m.Type = TypeSprite
}

func Init(h Host) {
	host = h

	for i := range noVis {
		noVis[i] = 0xff
	}
}

func Shutdown() {
	Clear()
}
