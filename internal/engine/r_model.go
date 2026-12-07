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

package engine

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
	EF_ROCKET  = 1
	EF_GRENADE = 2
	EF_GIB     = 4
	EF_ROTATE  = 8
	EF_TRACER  = 16
	EF_ZOMGIB  = 32
	EF_TRACER2 = 64
	EF_TRACER3 = 128
)

// bspfile.h
const (
	MAX_MAP_HULLS = 4
	MAX_MAP_LEAFS = 32767

	Q1_BSPVERSION    = 29
	HL_BSPVERSION    = 30
	Q1_BSPVERSION2   = 'B' + 'S'<<8 + 'P'<<16 + '2'<<24
	Q1_BSPVERSION29a = '2' + 'P'<<8 + 'S'<<16 + 'B'<<24

	LUMP_ENTITIES     = 0
	LUMP_PLANES       = 1
	LUMP_TEXTURES     = 2
	LUMP_VERTEXES     = 3
	LUMP_VISIBILITY   = 4
	LUMP_NODES        = 5
	LUMP_TEXINFO      = 6
	LUMP_FACES        = 7
	LUMP_LIGHTING     = 8
	LUMP_CLIPNODES    = 9
	LUMP_LEAFS        = 10
	LUMP_MARKSURFACES = 11
	LUMP_EDGES        = 12
	LUMP_SURFEDGES    = 13
	LUMP_MODELS       = 14
	HEADER_LUMPS      = 15

	PLANE_X    = 0
	PLANE_Y    = 1
	PLANE_Z    = 2
	PLANE_ANYX = 3
	PLANE_ANYY = 4
	PLANE_ANYZ = 5

	CONTENTS_EMPTY = -1
	CONTENTS_SOLID = -2
	CONTENTS_WATER = -3
	CONTENTS_SLIME = -4
	CONTENTS_LAVA  = -5
	CONTENTS_SKY   = -6

	AMBIENT_WATER = 0
	AMBIENT_SKY   = 1
	AMBIENT_SLIME = 2
	AMBIENT_LAVA  = 3
	NUM_AMBIENTS  = 4

	MAXLIGHTMAPS = 4
	MIPLEVELS    = 4

	TEX_SPECIAL = 1 // sky or slime, no lightmap or 256 subdivision
)

// on-disk sizes of the lump records
const (
	sizeof_lump_t          = 8
	sizeof_dheader_t       = 4 + HEADER_LUMPS*sizeof_lump_t
	sizeof_dmodel_t        = 64
	sizeof_dplane_t        = 20
	sizeof_dnode_t         = 24
	sizeof_dnode_bsp2_t    = 44
	sizeof_dclipnode_t     = 8
	sizeof_dclipnode29a_t  = 12
	sizeof_dleaf_t         = 28
	sizeof_dleaf_bsp2_t    = 44
	sizeof_dface_t         = 20
	sizeof_dface29a_t      = 28
	sizeof_bspx_header_t   = 8
	sizeof_bspx_lump_t     = 32
	sizeof_dmarksurface    = 2
	sizeof_dmarksurface29a = 4
)

type lump_t struct {
	fileofs, filelen int32
}

type dheader_t struct {
	version int32
	lumps   [HEADER_LUMPS]lump_t
}

type dmodel_t struct {
	mins, maxs [3]float32
	origin     [3]float32
	headnode   [MAX_MAP_HULLS]int32
	visleafs   int32 // not including the solid leaf 0
	firstface  int32
	numfaces   int32
}

type bspx_lump_t struct {
	lumpname string
	fileofs  int32
	filelen  int32
}

type bspx_header_t struct {
	numlumps int32
	lumps    []bspx_lump_t
}

// modelgen.h, spritegn.h
const (
	IDPOLYHEADER   = 'O'<<24 + 'P'<<16 + 'D'<<8 + 'I'
	IDSPRITEHEADER = 'P'<<24 + 'S'<<16 + 'D'<<8 + 'I'
)

type synctype_t int

const (
	ST_SYNC synctype_t = iota
	ST_RAND
)

// r_model.h
const (
	SURF_PLANEBACK  = 1 << 1
	SURF_DRAWSKY    = 1 << 2
	SURF_DRAWTURB   = 1 << 3
	SURF_DRAWTILED  = 1 << 4
	SURF_UNDERWATER = 1 << 6
	SURF_DRAWALPHA  = 1 << 7
)

type Mvertex_t struct {
	Position qmath.Vec3
}

// pixels holds the mip data of the built-in checkerboard texture, where
// C puts it right after the struct; offsets index into it
type Texture_t struct {
	Name              string
	Width, Height     uint32
	Gl_texturenum     int
	Fb_texturenum     int // index of fullbright mask or 0
	Texturechain      [2]*Msurface_t
	Texturechain_tail [2]**Msurface_t
	Anim_total        int // total tenths in sequence ( 0 = no)
	Anim_min          int // time for this frame min <=time< max
	Anim_max          int
	Anim_next         *Texture_t // in the animation sequence
	Alternate_anims   *Texture_t // bmodels in frame 1 use these
	offsets           [MIPLEVELS]uint32
	Colour            uint32
	IsLumaTexture     int
	pixels            []byte
}

type medge_t struct {
	V [2]uint32
}

type mtexinfo_t struct {
	Vecs    [2][4]float32
	Texture *Texture_t
	Flags   int
}

const WARPVERTEXSIZE = 5 // xyz s1t1
const VERTEXSIZE = 9     // xyz s1t1 s2t2 s3t3

type Glwarppoly struct {
	Next     *Glwarppoly
	Numverts int
	Verts    [][WARPVERTEXSIZE]float32
}

type Glpoly_t struct {
	Fb_chain       *Glpoly_t // next fb poly in chain
	Luma_chain     *Glpoly_t // next luma poly in chain
	Caustics_chain *Glpoly_t // next caustic poly in chain
	Detail_chain   *Glpoly_t // next detail poly in chain
	Numverts       int
	Firstindex     int
	Verts          [][VERTEXSIZE]float32
}

type Msurface_t struct {
	Plane     *qmath.Plane
	Firstedge int // look up in model->surfedges[], negative numbers
	Numedges  int // are backwards edges

	Texturemins [2]int16
	Extents     [2]int16

	Is_drawflat int
	Color       [3]float32

	Light_s, Light_t int // gl lightmap coordinates

	Warppolys          *Glwarppoly
	Polys              *Glpoly_t // multiple if warped
	Fastpolys          []float32
	Shadertexcoords    []float32
	Fastpolyfirstindex uint32
	Texturechain       *Msurface_t

	Texinfo *mtexinfo_t

	Dlightframe        int
	Dlightbits         int
	Lightmaptexturenum int
	Styles             [MAXLIGHTMAPS]byte
	Cached_light       [MAXLIGHTMAPS]int // values currently used in lightmap
	Cached_dlight      bool              // true if dynamic light in cache
	Samples            []byte            // [numstyles*surfsize], into lightdata
}

// Node children and leafs share one index space: a child number at or
// past numnodes is a leaf (NODENUM_TO_NODE in C).
type Mnode_t struct {
	Visframe     int        // node needs to be traversed if current
	Minmaxs      [6]float32 // for bounding box culling
	Parentnum    uint32
	Planenum     uint32
	Childrennum  [2]uint32
	Firstsurface uint32
	Numsurfaces  uint32
}

type Mleaf_t struct {
	Visframe            int        // node needs to be traversed if current
	Minmaxs             [6]float32 // for bounding box culling
	Parentnum           uint32
	Contents            int16 // wil be a negative contents number
	compressed_vis      []byte
	Firstmarksurfacenum uint32
	Nummarksurfaces     int
	Ambient_sound_level [NUM_AMBIENTS]byte
}

// In-memory clipnode; BSP29 short children are sign-extended to int at load.
type Mclipnode_t struct {
	Planenum int
	Children [2]int
}

// clipnodes and planes are the model's whole arrays, indexed by node
// number like the C pointers
type Hull_t struct {
	Clipnodes     []Mclipnode_t
	Planes        []qmath.Plane
	Firstclipnode int
	Lastclipnode  int
	Clip_mins     qmath.Vec3
	clip_maxs     qmath.Vec3
}

type modtype_t int

const (
	Mod_brush modtype_t = iota
	Mod_sprite
	Mod_alias
)

type modhint_t int

const (
	MOD_NORMAL modhint_t = iota
	MOD_PLAYER
	MOD_EYES
	MOD_FLAME
	MOD_THUNDERBOLT
	MOD_BACKPACK
)

type Model_t struct {
	next     *Model_t
	Name     string
	needload bool // bmodels and sprites don't cache normally
	Modhint  modhint_t
	Type_    modtype_t

	Numframes int
	synctype  synctype_t

	Flags int

	// volume occupied by the model graphics
	Mins, Maxs qmath.Vec3
	Radius     float32

	// brush model
	Firstmodelsurface, Nummodelsurfaces int

	Numsubmodels int
	Submodels    []Model_t

	numplanes int
	Planes    []qmath.Plane

	Numleafs int // number of visible leafs, not counting 0
	Leafs    []Mleaf_t

	Numvertexes int
	Vertexes    []Mvertex_t

	Numedges int
	Edges    []medge_t

	Numnodes int
	Nodes    []Mnode_t

	Numtexinfo int
	texinfo    []mtexinfo_t

	Numsurfaces int
	Surfaces    []Msurface_t

	Numsurfedges int
	Surfedges    []int

	Numclipnodes int
	clipnodes    []Mclipnode_t

	nummarksurfaces int
	Marksurfaces    []uint32

	Hulls [MAX_MAP_HULLS]Hull_t

	Numtextures int
	Textures    []*Texture_t

	visdata   []byte
	Lightdata []byte
	entities  []byte

	checksum  uint32
	Checksum2 uint32

	Bspversion   int
	Isworldmodel bool

	Surfvisible []uint32
	Surfflags   []byte
	Leafsolid   []uint32

	Num_vertices uint32

	Surface_colours_dirty bool

	Vertcoords  []float32
	Vertcolours []float32

	// additional model data
	Extradata any
}

var mod_novis [MAX_MAP_LEAFS / 8]byte

var firstmodel *Model_t

var Mod_texwads wad.Textures

// What loading a model needs from the engine above it: the client knows the
// map and its own models, the renderer keeps the textures.
type modhost_t interface {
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
	LoadTexture(model *Model_t, tx *Texture_t, mt []byte, offsets [MIPLEVELS]uint32, nodata int)
	// returns the texture and its fullbright mask, or 0
	LoadSkin(model *Model_t, identifier string, width, height int, pixels []byte) (texnum, fb_texnum int)
	LoadSpriteFrame(model *Model_t, identifier string, width, height int, pixels []byte) int
	// the skybox a Half-Life map asks for
	SetSkyName(name string)
	// cuts a sky or water surface into the polygons it is drawn with
	Subdivide(model *Model_t, surf *Msurface_t)
}

var mod_host modhost_t

// the checkerboard that stands in for a texture a map does not have
var Mod_notexture = mod_makeNoTexture()

func mod_makeNoTexture() *Texture_t {
	tx := &Texture_t{pixels: make([]byte, 16*16+8*8+4*4+2*2)}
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
func Mod_Extradata(mod *Model_t) any {
	if mod.Extradata != nil {
		return mod.Extradata
	}

	Mod_LoadModel(mod, true)

	return mod.Extradata
}

func Mod_PointInLeaf(p qmath.Vec3, model *Model_t) *Mleaf_t {
	if model == nil || model.Nodes == nil {
		sys.Fatalf("Mod_PointInLeaf: bad model")
	}

	nodenum := uint32(0)
	for {
		if nodenum >= uint32(model.Numnodes) {
			return &model.Leafs[nodenum-uint32(model.Numnodes)]
		}
		node := &model.Nodes[nodenum]
		plane := &model.Planes[node.Planenum]
		d := plane.Diff(p)
		if d > 0 {
			nodenum = node.Childrennum[0]
		} else {
			nodenum = node.Childrennum[1]
		}
	}
}

var mod_decompressed [MAX_MAP_LEAFS / 8]byte

func Mod_DecompressVis(in []byte, model *Model_t) []byte {
	row := (model.Numleafs + 7) >> 3
	out := 0

	if in == nil { // no vis info, so make all visible
		for row > 0 {
			mod_decompressed[out] = 0xff
			out++
			row--
		}
		return mod_decompressed[:]
	}

	for {
		if in[0] != 0 {
			mod_decompressed[out] = in[0]
			out++
			in = in[1:]
		} else {
			c := int(in[1])
			in = in[2:]
			for c > 0 {
				mod_decompressed[out] = 0
				out++
				c--
			}
		}
		if out >= row {
			break
		}
	}

	return mod_decompressed[:]
}

func Mod_LeafPVS(leaf *Mleaf_t, model *Model_t) []byte {
	if len(model.Leafs) > 0 && leaf == &model.Leafs[0] {
		return mod_novis[:]
	}
	return Mod_DecompressVis(leaf.compressed_vis, model)
}

// The per-type free functions are memory management and have no Go
// counterpart.
func Mod_ClearAll() {
	firstmodel = nil

	Mod_texwads.Close()
}

func Mod_FindName(name string) *Model_t {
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
	mod := firstmodel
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
		if !(submodel > 0 && submodel < mod.Numsubmodels) {
			sys.Fatalf("Mod_FindName: Requested submodel %d out of range\n", submodel)
		}

		mod = &mod.Submodels[submodel-1]
	} else if mod == nil {
		mod = &Model_t{}
		mod.Name = name
		mod.needload = true

		mod.next = firstmodel
		firstmodel = mod
	}

	return mod
}

// Loads a model into the cache
func Mod_LoadModel(mod *Model_t, crash bool) *Model_t {
	if !mod.needload {
		if mod.Type_ == Mod_alias {
			if mod.Extradata != nil {
				return mod
			}
		} else {
			return mod // not cached at all
		}
	}

	// load the file
	buf := fs.Load(mod.Name)
	if buf == nil {
		if crash {
			qerr.Errorf("Mod_LoadModel: %s not found", mod.Name)
		}
		return nil
	}

	mod_host.FileLoaded(mod.Name, buf)

	// call the apropriate loader
	mod.needload = false

	var ident uint32
	if len(buf) >= 4 {
		ident = binary.LittleEndian.Uint32(buf)
	}

	switch ident {
	case IDPOLYHEADER:
		Mod_LoadAliasModel(mod, buf)
	case IDSPRITEHEADER:
		Mod_LoadSpriteModel(mod, buf)
	default:
		Mod_LoadBrushModel(mod, buf)
	}

	return mod
}

// Loads in a model for the given name
func Mod_ForName(name string, crash bool) *Model_t {
	mod := Mod_FindName(name)
	return Mod_LoadModel(mod, crash)
}

/*
==============================================================================
BRUSHMODEL LOADING
==============================================================================
*/

var mod_base []byte

func lumpData(l *lump_t) []byte {
	return mod_base[l.fileofs : l.fileofs+l.filelen]
}

func readHeader(b []byte) dheader_t {
	var h dheader_t

	h.version = int32(binary.LittleEndian.Uint32(b))
	for i := 0; i < HEADER_LUMPS; i++ {
		h.lumps[i].fileofs = int32(binary.LittleEndian.Uint32(b[4+i*8:]))
		h.lumps[i].filelen = int32(binary.LittleEndian.Uint32(b[8+i*8:]))
	}
	return h
}

func leFloat(b []byte) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b)) }
func leLong(b []byte) int32    { return int32(binary.LittleEndian.Uint32(b)) }
func leShort(b []byte) int16   { return int16(binary.LittleEndian.Uint16(b)) }

func ISTURBTEX(model *Model_t, name string) bool {
	return (model.Bspversion == Q1_BSPVERSION && qtext.At(name, 0) == '*') ||
		(model.Bspversion == HL_BSPVERSION && qtext.At(name, 0) == '!')
}

func ISSKYTEX(name string) bool {
	return qtext.At(name, 0) == 's' && qtext.At(name, 1) == 'k' && qtext.At(name, 2) == 'y'
}

// '{' prefix = fence-style texture (palette 255 = transparent), all Q1 BSPs
func ISALPHATEX(model *Model_t, name string) bool {
	return qtext.At(name, 0) == '{'
}

// miptex_t: name[16], width, height, offsets[4]
const sizeof_miptex_t = 40

func Mod_LoadTextures(model *Model_t, l *lump_t) {
	var anims, altanims [10]*Texture_t

	if l.filelen == 0 {
		model.Textures = nil
		return
	}

	m := lumpData(l)
	nummiptex := int(leLong(m))

	if nummiptex < 0 || nummiptex > 4096 {
		qerr.Errorf("Mod_LoadTextures: bogus nummiptex %d in %s", nummiptex, model.Name)
	}

	model.Numtextures = nummiptex

	var txblock []Texture_t
	if nummiptex != 0 {
		model.Textures = make([]*Texture_t, nummiptex)
		txblock = make([]Texture_t, nummiptex)
	}

	for i := 0; i < nummiptex; i++ {
		var offsets [MIPLEVELS]uint32

		dataofs := leLong(m[4+i*4:])
		if dataofs == -1 {
			continue
		}

		nodata := 0
		if uint32(dataofs)&(1<<31) != 0 {
			nodata = 1
			dataofs = int32(uint32(dataofs) &^ (1 << 31))
		}

		mt := m[dataofs:]
		tx := &txblock[i]
		model.Textures[i] = tx

		mtname := qtext.CString(mt[:16])
		tx.Name = mtname
		if tx.Name == "" {
			tx.Name = qtext.Truncate(fmt.Sprintf("unnamed%d", i), 16)
			console.DPrintf("Warning: unnamed texture in %s, renaming to %.16s\n", model.Name, tx.Name)
		}

		tx.Width = uint32(leLong(mt[16:]))
		tx.Height = uint32(leLong(mt[20:]))

		if tx.Width&15 != 0 || tx.Height&15 != 0 {
			qerr.Errorf("Mod_LoadTextures: Texture %.16s is not 16 aligned", mtname)
		}

		if nodata == 0 {
			for j := 0; j < MIPLEVELS; j++ {
				offsets[j] = uint32(leLong(mt[24+j*4:]))
			}
		}

		// HACK HACK HACK
		if mtname == "shot1sid" && tx.Width == 32 && tx.Height == 32 && checksum.CRC(mt[sizeof_miptex_t:sizeof_miptex_t+32*32]) == 65393 {
			// This texture in b_shell1.bsp has some of the first 32 pixels painted white.
			// They are invisible in software, but look really ugly in GL. So we just copy
			// 32 pixels from the bottom to make it look nice.
			copy(mt[sizeof_miptex_t:sizeof_miptex_t+32], mt[sizeof_miptex_t+32*31:sizeof_miptex_t+32*32])
		}

		mod_host.LoadTexture(model, tx, mt, offsets, nodata)
	}

	// sequence the animations
	for i := 0; i < nummiptex; i++ {
		tx := model.Textures[i]
		if tx == nil || qtext.At(tx.Name, 0) != '+' {
			continue
		}
		if tx.Anim_next != nil {
			continue // already sequenced
		}

		// find the number of frames in the animation
		anims = [10]*Texture_t{}
		altanims = [10]*Texture_t{}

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
			tx2 := model.Textures[j]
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
			tx2.Anim_total = max * ANIM_CYCLE
			tx2.Anim_min = j * ANIM_CYCLE
			tx2.Anim_max = (j + 1) * ANIM_CYCLE
			tx2.Anim_next = anims[(j+1)%max]
			if altmax != 0 {
				tx2.Alternate_anims = altanims[0]
			}
		}
		for j := 0; j < altmax; j++ {
			tx2 := altanims[j]
			if tx2 == nil {
				qerr.Errorf("Mod_LoadTextures: Missing frame %d of %.16s", j, tx.Name)
			}
			tx2.Anim_total = altmax * ANIM_CYCLE
			tx2.Anim_min = j * ANIM_CYCLE
			tx2.Anim_max = (j + 1) * ANIM_CYCLE
			tx2.Anim_next = altanims[(j+1)%altmax]
			if max != 0 {
				tx2.Alternate_anims = anims[0]
			}
		}
	}
}

var Gl_loadlitfiles = cvar.Var{Name: "gl_loadlitfiles", Default: "1"}

func LoadColoredLighting(name string, litfilename *string, litlength *int) []byte {
	var data []byte

	if Gl_loadlitfiles.Float() == 0 {
		return nil
	}

	mapname := mod_host.MapName()
	groupname, system := mod_host.MapGroup(mapname)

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

func Mod_LoadLighting(model *Model_t, l *lump_t, bspx *bspx_header_t) {
	var litfilename string
	var litlength int
	var source string

	model.Lightdata = nil
	if l.filelen == 0 {
		return
	}

	if model.Bspversion == HL_BSPVERSION {
		model.Lightdata = make([]byte, l.filelen)
		copy(model.Lightdata, lumpData(l))
		return
	}

	// check for a .lit file (highest priority for backwards compat)
	data := LoadColoredLighting(model.Name, &litfilename, &litlength)
	if data != nil && int(l.filelen)*3 != litlength {
		console.Printf("Warning: .lit file (%s) has incorrect size\n", qtext.FileName(litfilename))
		data = nil
	}
	if data != nil {
		source = ".lit"
	} else {
		// check for inline RGBLIGHTING in BSPX
		var bspxsize int
		bspxdata := Mod_BSPX_FindLump(bspx, "RGBLIGHTING", &bspxsize, mod_base)
		if bspxdata != nil && bspxsize == int(l.filelen)*3 {
			data = make([]byte, bspxsize)
			copy(data, bspxdata)
			source = "BSPX RGBLIGHTING"
		}
	}

	if data != nil {
		if cvar.Developer.Float() != 0 || cvar.WarnCmd.Float() != 0 {
			console.Printf("Static coloured lighting loaded (%s)\n", source)
		}

		model.Lightdata = data

		in := lumpData(l)
		out := model.Lightdata
		for i := 0; i < int(l.filelen); i++ {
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
	model.Lightdata = make([]byte, int(l.filelen)*3)

	in := lumpData(l)
	out := model.Lightdata
	for i := 0; i < int(l.filelen); i++ {
		d := in[i]
		out[3*i] = d
		out[3*i+1] = d
		out[3*i+2] = d
	}
}

func Mod_LoadVertexes(model *Model_t, l *lump_t) {
	if l.filelen%12 != 0 {
		qerr.Errorf("Mod_LoadVertexes: funny lump size in %s", model.Name)
	}
	count := int(l.filelen) / 12
	in := lumpData(l)
	out := make([]Mvertex_t, count)

	model.Vertexes = out
	model.Numvertexes = count

	for i := 0; i < count; i++ {
		out[i].Position[0] = leFloat(in[i*12:])
		out[i].Position[1] = leFloat(in[i*12+4:])
		out[i].Position[2] = leFloat(in[i*12+8:])
	}
}

func Mod_LoadEdges(model *Model_t, l *lump_t) {
	if l.filelen%4 != 0 {
		qerr.Errorf("Mod_LoadEdges: funny lump size in %s", model.Name)
	}
	count := int(l.filelen) / 4
	in := lumpData(l)
	out := make([]medge_t, count+1)

	model.Edges = out
	model.Numedges = count

	for i := 0; i < count; i++ {
		out[i].V[0] = uint32(uint16(leShort(in[i*4:])))
		out[i].V[1] = uint32(uint16(leShort(in[i*4+2:])))
	}
}

func Mod_LoadEdgesBSP2(model *Model_t, l *lump_t) {
	if l.filelen%8 != 0 {
		qerr.Errorf("Mod_LoadEdgesBSP2: funny lump size in %s", model.Name)
	}
	count := int(l.filelen) / 8
	in := lumpData(l)
	out := make([]medge_t, count+1)

	model.Edges = out
	model.Numedges = count

	for i := 0; i < count; i++ {
		out[i].V[0] = uint32(leLong(in[i*8:]))
		out[i].V[1] = uint32(leLong(in[i*8+4:]))
	}
}

const sizeof_texinfo_t = 40

func Mod_LoadTexinfo(model *Model_t, l *lump_t) {
	if l.filelen%sizeof_texinfo_t != 0 {
		qerr.Errorf("Mod_LoadTexinfo: funny lump size in %s", model.Name)
	}
	count := int(l.filelen) / sizeof_texinfo_t
	in := lumpData(l)
	out := make([]mtexinfo_t, count)

	model.texinfo = out
	model.Numtexinfo = count

	for i := 0; i < count; i++ {
		b := in[i*sizeof_texinfo_t:]
		o := &out[i]
		for j := 0; j < 2; j++ {
			for k := 0; k < 4; k++ {
				o.Vecs[j][k] = leFloat(b[(j*4+k)*4:])
			}
		}

		miptex := int(leLong(b[32:]))
		o.Flags = int(leLong(b[36:]))

		if model.Textures == nil {
			o.Texture = Mod_notexture
			o.Flags = 0
		} else {
			if miptex >= model.Numtextures {
				qerr.Errorf("Mod_LoadTexinfo: miptex >= model->numtextures")
			}
			o.Texture = model.Textures[miptex]
			if o.Texture == nil {
				o.Texture = Mod_notexture // texture not found
				o.Flags = 0
			}
		}
	}
}

// Fills in s->texturemins[] and s->extents[]
func CalcSurfaceExtents(model *Model_t, s *Msurface_t) {
	var mins, maxs [2]float32
	var bmins, bmaxs [2]int
	var v *Mvertex_t

	mins[0], mins[1] = 999999, 999999
	maxs[0], maxs[1] = -99999, -99999

	tex := s.Texinfo

	for i := 0; i < s.Numedges; i++ {
		e := model.Surfedges[s.Firstedge+i]
		if e < 0 {
			if -e >= model.Numedges {
				qerr.Errorf("CalcSurfaceExtents: Bad surface edge")
			}
		} else if e >= model.Numedges {
			qerr.Errorf("CalcSurfaceExtents: Bad surface edge")
		}

		if e >= 0 {
			v = &model.Vertexes[model.Edges[e].V[0]]
		} else {
			v = &model.Vertexes[model.Edges[-e].V[1]]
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

		s.Texturemins[i] = int16(bmins[i] * 16)
		s.Extents[i] = int16((bmaxs[i] - bmins[i]) * 16)
		if tex.Flags&TEX_SPECIAL == 0 && s.Extents[i] > 512 /* 256 */ {
			qerr.Errorf("CalcSurfaceExtents: Bad surface extents")
		}
	}
}

// the drawing flags shared by both face loaders
func mod_surfaceFlags(model *Model_t, out *Msurface_t, flags byte) byte {
	// set the drawing flags flag
	// sky, turb and alpha should be mutually exclusive

	if ISSKYTEX(out.Texinfo.Texture.Name) { // sky
		flags |= SURF_DRAWSKY | SURF_DRAWTILED
		mod_host.Subdivide(model, out) // cut up polygon for warps
		return flags
	}

	if ISTURBTEX(model, out.Texinfo.Texture.Name) { // turbulent
		flags |= SURF_DRAWTURB | SURF_DRAWTILED
		for i := 0; i < 2; i++ {
			out.Extents[i] = 16384
			out.Texturemins[i] = -8192
		}
		mod_host.Subdivide(model, out) // cut up polygon for warps
		return flags
	}

	if ISALPHATEX(model, out.Texinfo.Texture.Name) {
		flags |= SURF_DRAWALPHA
	}

	return flags
}

func mod_lightSamples(model *Model_t, lightofs int32) []byte {
	if lightofs == -1 || model.Lightdata == nil {
		return nil
	}
	if model.Bspversion == HL_BSPVERSION {
		return model.Lightdata[lightofs:]
	}
	return model.Lightdata[lightofs*3:]
}

func Mod_LoadFaces(model *Model_t, l *lump_t) {
	if l.filelen%sizeof_dface_t != 0 {
		qerr.Errorf("Mod_LoadFaces: funny lump size in %s", model.Name)
	}
	count := int(l.filelen) / sizeof_dface_t

	if count > 65535 {
		sys.Fatalf("Mod_LoadFaces: count > 65535")
	}

	in := lumpData(l)
	out := make([]Msurface_t, count)
	model.Surfvisible = make([]uint32, (count+31)/32)
	model.Surfflags = make([]byte, count)

	model.Surfaces = out
	model.Numsurfaces = count

	for surfnum := 0; surfnum < count; surfnum++ {
		b := in[surfnum*sizeof_dface_t:]
		o := &out[surfnum]
		var flags byte

		o.Firstedge = int(leLong(b[4:]))
		o.Numedges = int(leShort(b[8:]))

		planenum := int(leShort(b))
		side := leShort(b[2:])
		if side != 0 {
			flags |= SURF_PLANEBACK
		}

		o.Plane = &model.Planes[planenum]

		o.Texinfo = &model.texinfo[leShort(b[10:])]

		CalcSurfaceExtents(model, o)

		// lighting info
		for i := 0; i < MAXLIGHTMAPS; i++ {
			o.Styles[i] = b[12+i]
		}
		o.Samples = mod_lightSamples(model, leLong(b[16:]))

		model.Surfflags[surfnum] = mod_surfaceFlags(model, o, flags)
	}
}

func Mod_LoadFacesBSP2(model *Model_t, l *lump_t) {
	if l.filelen%sizeof_dface29a_t != 0 {
		qerr.Errorf("Mod_LoadFacesBSP2: funny lump size in %s", model.Name)
	}
	count := int(l.filelen) / sizeof_dface29a_t

	in := lumpData(l)
	out := make([]Msurface_t, count)
	model.Surfvisible = make([]uint32, (count+31)/32)
	model.Surfflags = make([]byte, count)

	model.Surfaces = out
	model.Numsurfaces = count

	for surfnum := 0; surfnum < count; surfnum++ {
		b := in[surfnum*sizeof_dface29a_t:]
		o := &out[surfnum]
		var flags byte

		o.Firstedge = int(leLong(b[8:]))
		o.Numedges = int(leLong(b[12:]))

		planenum := int(leLong(b))
		side := leLong(b[4:])
		if side != 0 {
			flags |= SURF_PLANEBACK
		}

		o.Plane = &model.Planes[planenum]

		o.Texinfo = &model.texinfo[leLong(b[16:])]

		CalcSurfaceExtents(model, o)

		for i := 0; i < MAXLIGHTMAPS; i++ {
			o.Styles[i] = b[20+i]
		}
		o.Samples = mod_lightSamples(model, leLong(b[24:]))

		model.Surfflags[surfnum] = mod_surfaceFlags(model, o, flags)
	}
}

func Mod_LoadSurfedges(model *Model_t, l *lump_t) {
	if l.filelen%4 != 0 {
		qerr.Errorf("Mod_LoadSurfedges: funny lump size in %s", model.Name)
	}
	count := int(l.filelen) / 4
	in := lumpData(l)
	out := make([]int, count)

	model.Surfedges = out
	model.Numsurfedges = count

	for i := 0; i < count; i++ {
		out[i] = int(leLong(in[i*4:]))
	}
}

func Mod_LoadVisibility(model *Model_t, l *lump_t) {
	if l.filelen == 0 {
		model.visdata = nil
		return
	}

	model.visdata = make([]byte, l.filelen)
	copy(model.visdata, lumpData(l))
}

func Mod_ParseWadsFromEntityLump(data string) {
	var token string
	var ok bool

	Mod_texwads.Close()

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
			mod_host.SetSkyName(value)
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
						Mod_texwads.Open(value[j:i])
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

func Mod_LoadEntities(model *Model_t, l *lump_t) {
	if l.filelen == 0 {
		model.entities = nil
		return
	}
	model.entities = make([]byte, l.filelen)
	copy(model.entities, lumpData(l))
	if model.Bspversion == HL_BSPVERSION {
		Mod_ParseWadsFromEntityLump(qtext.CString(model.entities))
	}
}

func Mod_LoadSubmodels(model *Model_t, l *lump_t) []dmodel_t {
	if l.filelen%sizeof_dmodel_t != 0 {
		qerr.Errorf("Mod_LoadSubmodels: funny lump size in %s", model.Name)
	}
	count := int(l.filelen) / sizeof_dmodel_t
	if count > protocol.MaxModels {
		qerr.Errorf("Mod_LoadSubmodels : count > MAX_MODELS")
	}

	model.Numsubmodels = count

	if count == 0 {
		return nil
	}

	in := lumpData(l)
	out := make([]dmodel_t, count)

	for i := 0; i < count; i++ {
		b := in[i*sizeof_dmodel_t:]
		o := &out[i]
		for j := 0; j < 3; j++ { // spread the mins / maxs by a pixel
			o.mins[j] = leFloat(b[j*4:]) - 1
			o.maxs[j] = leFloat(b[12+j*4:]) + 1
			o.origin[j] = leFloat(b[24+j*4:])
		}
		for j := 0; j < MAX_MAP_HULLS; j++ {
			o.headnode[j] = leLong(b[36+j*4:])
		}
		o.visleafs = leLong(b[52:])
		o.firstface = leLong(b[56:])
		o.numfaces = leLong(b[60:])
	}

	return out
}

func Mod_SetParent(model *Model_t, nodenum uint32, parentnum uint32) {
	if nodenum >= uint32(model.Numnodes) {
		model.Leafs[nodenum-uint32(model.Numnodes)].Parentnum = parentnum
		return
	}

	node := &model.Nodes[nodenum]
	node.Parentnum = parentnum

	Mod_SetParent(model, node.Childrennum[0], nodenum)
	Mod_SetParent(model, node.Childrennum[1], nodenum)
}

func Mod_LoadNodes(model *Model_t, l *lump_t) {
	if l.filelen%sizeof_dnode_t != 0 {
		qerr.Errorf("Mod_LoadNodes: funny lump size in %s", model.Name)
	}
	count := int(l.filelen) / sizeof_dnode_t
	in := lumpData(l)
	out := make([]Mnode_t, count)

	model.Nodes = out
	model.Numnodes = count

	for i := 0; i < count; i++ {
		b := in[i*sizeof_dnode_t:]
		o := &out[i]
		for j := 0; j < 3; j++ {
			o.Minmaxs[j] = float32(leShort(b[8+j*2:]))
			o.Minmaxs[3+j] = float32(leShort(b[14+j*2:]))
		}

		o.Planenum = uint32(leLong(b))

		o.Firstsurface = uint32(uint16(leShort(b[20:])))
		o.Numsurfaces = uint32(uint16(leShort(b[22:])))

		for j := 0; j < 2; j++ {
			p := int(leShort(b[4+j*2:]))
			if p >= 0 {
				o.Childrennum[j] = uint32(p)
			} else {
				o.Childrennum[j] = uint32(model.Numnodes + (-1 - p))
			}
		}
	}

	Mod_SetParent(model, 0, 0xffffffff) // sets nodes and leafs
}

func Mod_LoadNodesBSP2(model *Model_t, l *lump_t) {
	if l.filelen%sizeof_dnode_bsp2_t != 0 {
		qerr.Errorf("Mod_LoadNodesBSP2: funny lump size in %s", model.Name)
	}
	count := int(l.filelen) / sizeof_dnode_bsp2_t
	in := lumpData(l)
	out := make([]Mnode_t, count)

	model.Nodes = out
	model.Numnodes = count

	for i := 0; i < count; i++ {
		b := in[i*sizeof_dnode_bsp2_t:]
		o := &out[i]
		for j := 0; j < 3; j++ {
			o.Minmaxs[j] = leFloat(b[12+j*4:])
			o.Minmaxs[3+j] = leFloat(b[24+j*4:])
		}

		o.Planenum = uint32(leLong(b))

		o.Firstsurface = uint32(leLong(b[36:]))
		o.Numsurfaces = uint32(leLong(b[40:]))

		for j := 0; j < 2; j++ {
			p := int(leLong(b[4+j*4:]))
			if p >= 0 {
				o.Childrennum[j] = uint32(p)
			} else {
				o.Childrennum[j] = uint32(model.Numnodes + (-1 - p))
			}
		}
	}

	Mod_SetParent(model, 0, 0xffffffff) // sets nodes and leafs
}

func Mod_LoadLeafs(model *Model_t, l *lump_t) {
	if l.filelen%sizeof_dleaf_t != 0 {
		qerr.Errorf("Mod_LoadLeafs: funny lump size in %s", model.Name)
	}
	count := int(l.filelen) / sizeof_dleaf_t
	in := lumpData(l)
	out := make([]Mleaf_t, count)
	model.Leafsolid = make([]uint32, (count+31)/32)

	model.Leafs = out
	model.Numleafs = count
	for i := 0; i < count; i++ {
		b := in[i*sizeof_dleaf_t:]
		o := &out[i]
		for j := 0; j < 3; j++ {
			o.Minmaxs[j] = float32(leShort(b[8+j*2:]))
			o.Minmaxs[3+j] = float32(leShort(b[14+j*2:]))
		}

		p := leLong(b)
		o.Contents = int16(p)

		if p == CONTENTS_SOLID {
			model.Leafsolid[i/32] |= 1 << (i % 32)
		}

		o.Firstmarksurfacenum = uint32(uint16(leShort(b[20:])))
		o.Nummarksurfaces = int(uint16(leShort(b[22:])))

		p = leLong(b[4:])
		if p == -1 || int(p) >= len(model.visdata) {
			o.compressed_vis = nil
		} else {
			o.compressed_vis = model.visdata[p:]
		}

		for j := 0; j < 4; j++ {
			o.Ambient_sound_level[j] = b[24+j]
		}

		if o.Contents != CONTENTS_EMPTY {
			for j := 0; j < o.Nummarksurfaces; j++ {
				model.Surfflags[model.Marksurfaces[o.Firstmarksurfacenum+uint32(j)]] |= SURF_UNDERWATER
			}
		}
	}
}

func Mod_LoadLeafsBSP2(model *Model_t, l *lump_t) {
	if l.filelen%sizeof_dleaf_bsp2_t != 0 {
		qerr.Errorf("Mod_LoadLeafsBSP2: funny lump size in %s", model.Name)
	}
	count := int(l.filelen) / sizeof_dleaf_bsp2_t
	in := lumpData(l)
	out := make([]Mleaf_t, count)
	model.Leafsolid = make([]uint32, (count+31)/32)

	model.Leafs = out
	model.Numleafs = count
	for i := 0; i < count; i++ {
		b := in[i*sizeof_dleaf_bsp2_t:]
		o := &out[i]
		for j := 0; j < 3; j++ {
			o.Minmaxs[j] = leFloat(b[8+j*4:])
			o.Minmaxs[3+j] = leFloat(b[20+j*4:])
		}

		p := leLong(b)
		o.Contents = int16(p)

		if p == CONTENTS_SOLID {
			model.Leafsolid[i/32] |= 1 << (i % 32)
		}

		o.Firstmarksurfacenum = uint32(leLong(b[32:]))
		o.Nummarksurfaces = int(leLong(b[36:]))

		p = leLong(b[4:])
		if p == -1 || int(p) >= len(model.visdata) {
			o.compressed_vis = nil
		} else {
			o.compressed_vis = model.visdata[p:]
		}

		for j := 0; j < 4; j++ {
			o.Ambient_sound_level[j] = b[40+j]
		}

		if o.Contents != CONTENTS_EMPTY {
			for j := 0; j < o.Nummarksurfaces; j++ {
				model.Surfflags[model.Marksurfaces[o.Firstmarksurfacenum+uint32(j)]] |= SURF_UNDERWATER
			}
		}
	}
}

func mod_setHull(hull *Hull_t, model *Model_t, count int, mins, maxs qmath.Vec3) {
	hull.Clipnodes = model.clipnodes
	hull.Firstclipnode = 0
	hull.Lastclipnode = count - 1
	hull.Planes = model.Planes
	hull.Clip_mins = mins
	hull.clip_maxs = maxs
}

func Mod_LoadClipnodes(model *Model_t, l *lump_t) {
	if l.filelen%sizeof_dclipnode_t != 0 {
		qerr.Errorf("Mod_LoadClipnodes: funny lump size in %s", model.Name)
	}
	count := int(l.filelen) / sizeof_dclipnode_t
	in := lumpData(l)
	out := make([]Mclipnode_t, count)

	model.clipnodes = out
	model.Numclipnodes = count

	if model.Bspversion == HL_BSPVERSION {
		mod_setHull(&model.Hulls[1], model, count, qmath.Vec3{-16, -16, -36}, qmath.Vec3{16, 16, 36})
		mod_setHull(&model.Hulls[2], model, count, qmath.Vec3{-32, -32, -32}, qmath.Vec3{32, 32, 32})
		mod_setHull(&model.Hulls[3], model, count, qmath.Vec3{-16, -16, -18}, qmath.Vec3{16, 16, 18})
	} else {
		mod_setHull(&model.Hulls[1], model, count, qmath.Vec3{-16, -16, -24}, qmath.Vec3{16, 16, 32})
		mod_setHull(&model.Hulls[2], model, count, qmath.Vec3{-32, -32, -24}, qmath.Vec3{32, 32, 64})
	}

	for i := 0; i < count; i++ {
		b := in[i*sizeof_dclipnode_t:]
		out[i].Planenum = int(leLong(b))
		out[i].Children[0] = int(leShort(b[4:]))
		out[i].Children[1] = int(leShort(b[6:]))
	}
}

func Mod_LoadClipnodesBSP2(model *Model_t, l *lump_t) {
	if l.filelen%sizeof_dclipnode29a_t != 0 {
		qerr.Errorf("Mod_LoadClipnodesBSP2: funny lump size in %s", model.Name)
	}
	count := int(l.filelen) / sizeof_dclipnode29a_t
	in := lumpData(l)
	out := make([]Mclipnode_t, count)

	model.clipnodes = out
	model.Numclipnodes = count

	// BSP2 has no HL variant; hull dimensions follow vanilla Q1 values.
	mod_setHull(&model.Hulls[1], model, count, qmath.Vec3{-16, -16, -24}, qmath.Vec3{16, 16, 32})
	mod_setHull(&model.Hulls[2], model, count, qmath.Vec3{-32, -32, -24}, qmath.Vec3{32, 32, 64})

	for i := 0; i < count; i++ {
		b := in[i*sizeof_dclipnode29a_t:]
		out[i].Planenum = int(leLong(b))
		out[i].Children[0] = int(leLong(b[4:]))
		out[i].Children[1] = int(leLong(b[8:]))
	}
}

// Deplicate the drawing hull structure as a clipping hull
func Mod_MakeHull0(model *Model_t) {
	hull := &model.Hulls[0]

	count := model.Numnodes
	out := make([]Mclipnode_t, count)

	hull.Clipnodes = out
	hull.Firstclipnode = 0
	hull.Lastclipnode = count - 1
	hull.Planes = model.Planes

	for i := 0; i < count; i++ {
		in := &model.Nodes[i]
		out[i].Planenum = int(in.Planenum)
		for j := 0; j < 2; j++ {
			if in.Childrennum[j] >= uint32(model.Numnodes) {
				out[i].Children[j] = int(model.Leafs[in.Childrennum[j]-uint32(model.Numnodes)].Contents)
			} else {
				out[i].Children[j] = int(in.Childrennum[j])
			}
		}
	}
}

func Mod_LoadMarksurfaces(model *Model_t, l *lump_t) {
	if l.filelen%sizeof_dmarksurface != 0 {
		qerr.Errorf("Mod_LoadMarksurfaces: funny lump size in %s", model.Name)
	}
	count := int(l.filelen) / sizeof_dmarksurface
	in := lumpData(l)
	out := make([]uint32, count)

	model.Marksurfaces = out
	model.nummarksurfaces = count

	for i := 0; i < count; i++ {
		j := int(uint16(leShort(in[i*2:])))
		if j >= model.Numsurfaces {
			qerr.Errorf("Mod_LoadMarksurfaces: bad surface number")
		}
		out[i] = uint32(j)
	}
}

func Mod_LoadMarksurfacesBSP2(model *Model_t, l *lump_t) {
	if l.filelen%sizeof_dmarksurface29a != 0 {
		qerr.Errorf("Mod_LoadMarksurfacesBSP2: funny lump size in %s", model.Name)
	}
	count := int(l.filelen) / sizeof_dmarksurface29a
	in := lumpData(l)
	out := make([]uint32, count)

	model.Marksurfaces = out
	model.nummarksurfaces = count

	for i := 0; i < count; i++ {
		j := uint32(leLong(in[i*4:]))
		if int(j) >= model.Numsurfaces {
			qerr.Errorf("Mod_LoadMarksurfacesBSP2: bad surface number")
		}
		out[i] = j
	}
}

func Mod_LoadPlanes(model *Model_t, l *lump_t) {
	if l.filelen%sizeof_dplane_t != 0 {
		qerr.Errorf("Mod_LoadPlanes: funny lump size in %s", model.Name)
	}
	count := int(l.filelen) / sizeof_dplane_t

	if count > 65535 {
		sys.Fatalf("Mod_LoadPlanes: count > 65535")
	}

	in := lumpData(l)
	out := make([]qmath.Plane, count)

	model.Planes = out
	model.numplanes = count

	for i := 0; i < count; i++ {
		b := in[i*sizeof_dplane_t:]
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

func RadiusFromBounds(mins, maxs qmath.Vec3) float32 {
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
func Mod_BSPX_FindLump(bspx *bspx_header_t, name string, plumpsize *int, mod_base []byte) []byte {
	if bspx == nil {
		return nil
	}

	for i := range bspx.lumps {
		lump := &bspx.lumps[i]
		if lump.lumpname == name {
			if plumpsize != nil {
				*plumpsize = int(lump.filelen)
			}
			return mod_base[lump.fileofs : lump.fileofs+lump.filelen]
		}
	}

	return nil
}

// Locate BSPX header past last BSP lump
func Mod_LoadBSPX(filesize int, mod_base []byte) *bspx_header_t {
	header := readHeader(mod_base)

	xofs := 0
	for i := 0; i < HEADER_LUMPS; i++ {
		end := int(header.lumps[i].fileofs + header.lumps[i].filelen)
		if end > xofs {
			xofs = end
		}
	}

	if xofs+sizeof_bspx_header_t > filesize {
		return nil
	}

	if string(mod_base[xofs:xofs+4]) != "BSPX" {
		return nil
	}

	xheader := &bspx_header_t{}
	xheader.numlumps = leLong(mod_base[xofs+4:])
	if xheader.numlumps < 0 || xofs+sizeof_bspx_header_t+int(xheader.numlumps)*sizeof_bspx_lump_t > filesize {
		return nil
	}

	xheader.lumps = make([]bspx_lump_t, xheader.numlumps)
	for i := range xheader.lumps {
		b := mod_base[xofs+sizeof_bspx_header_t+i*sizeof_bspx_lump_t:]
		lump := &xheader.lumps[i]
		lump.lumpname = qtext.CString(b[:24])
		lump.fileofs = leLong(b[24:])
		lump.filelen = leLong(b[28:])
		if lump.fileofs < 0 || lump.filelen < 0 || uint32(lump.fileofs+lump.filelen) > uint32(filesize) {
			return nil
		}
	}

	return xheader
}

func Mod_LoadBrushModel(mod *Model_t, buffer []byte) {
	mod.Type_ = Mod_brush

	header := readHeader(buffer)

	mod.Bspversion = int(header.version)

	if mod.Bspversion != Q1_BSPVERSION && mod.Bspversion != HL_BSPVERSION && mod.Bspversion != Q1_BSPVERSION2 {
		qerr.Errorf("Mod_LoadBrushModel: %s has wrong version number (%d should be %d (Quake), %d (HalfLife) or %d (BSP2))", mod.Name, mod.Bspversion, Q1_BSPVERSION, HL_BSPVERSION, Q1_BSPVERSION2)
	}

	mod.Isworldmodel = mod.Name == fmt.Sprintf("maps/%s.bsp", mod_host.MapName())

	mod_base = buffer

	bspx := Mod_LoadBSPX(fs.FileSize, mod_base)
	if bspx != nil {
		console.DPrintf("BSPX header in %s: %d lumps\n", mod.Name, bspx.numlumps)
		for j := range bspx.lumps {
			console.DPrintf("  [%d] %s (%d bytes)\n", j, bspx.lumps[j].lumpname, bspx.lumps[j].filelen)
		}
	}

	if mod.Isworldmodel {
		var bspformat string
		if mod.Bspversion == Q1_BSPVERSION {
			bspformat = "BSP29"
		} else if mod.Bspversion == HL_BSPVERSION {
			bspformat = "BSP30 (HalfLife)"
		} else if mod.Bspversion == Q1_BSPVERSION2 {
			bspformat = "BSP2"
		} else if mod.Bspversion == Q1_BSPVERSION29a {
			bspformat = "2PSB"
		} else {
			bspformat = "unknown"
		}

		if bspx != nil {
			s := "s"
			if bspx.numlumps == 1 {
				s = ""
			}
			console.Printf("%s: %s + BSPX (%d lump%s)\n", mod.Name, bspformat, bspx.numlumps, s)
		} else {
			console.Printf("%s: %s\n", mod.Name, bspformat)
		}
	}

	// checksum all of the map, except for entities
	mod.checksum = 0
	mod.Checksum2 = 0

	for i := 0; i < HEADER_LUMPS; i++ {
		if i == LUMP_ENTITIES {
			continue
		}

		checksumvalue := checksum.MD4Fold(lumpData(&header.lumps[i])[:int(header.lumps[i].filelen)])

		mod.checksum ^= checksumvalue

		if i == LUMP_VISIBILITY || i == LUMP_LEAFS || i == LUMP_NODES {
			continue
		}

		mod.Checksum2 ^= checksumvalue
	}

	// load into heap

	Mod_LoadEntities(mod, &header.lumps[LUMP_ENTITIES])
	Mod_LoadVertexes(mod, &header.lumps[LUMP_VERTEXES])
	if mod.Bspversion == Q1_BSPVERSION2 {
		Mod_LoadEdgesBSP2(mod, &header.lumps[LUMP_EDGES])
	} else {
		Mod_LoadEdges(mod, &header.lumps[LUMP_EDGES])
	}
	Mod_LoadSurfedges(mod, &header.lumps[LUMP_SURFEDGES])
	Mod_LoadTextures(mod, &header.lumps[LUMP_TEXTURES])
	Mod_LoadLighting(mod, &header.lumps[LUMP_LIGHTING], bspx)
	Mod_LoadPlanes(mod, &header.lumps[LUMP_PLANES])
	Mod_LoadTexinfo(mod, &header.lumps[LUMP_TEXINFO])
	if mod.Bspversion == Q1_BSPVERSION2 {
		Mod_LoadFacesBSP2(mod, &header.lumps[LUMP_FACES])
		Mod_LoadMarksurfacesBSP2(mod, &header.lumps[LUMP_MARKSURFACES])
	} else {
		Mod_LoadFaces(mod, &header.lumps[LUMP_FACES])
		Mod_LoadMarksurfaces(mod, &header.lumps[LUMP_MARKSURFACES])
	}
	Mod_LoadVisibility(mod, &header.lumps[LUMP_VISIBILITY])
	if mod.Bspversion == Q1_BSPVERSION2 {
		Mod_LoadLeafsBSP2(mod, &header.lumps[LUMP_LEAFS])
		Mod_LoadNodesBSP2(mod, &header.lumps[LUMP_NODES])
		Mod_LoadClipnodesBSP2(mod, &header.lumps[LUMP_CLIPNODES])
	} else {
		Mod_LoadLeafs(mod, &header.lumps[LUMP_LEAFS])
		Mod_LoadNodes(mod, &header.lumps[LUMP_NODES])
		Mod_LoadClipnodes(mod, &header.lumps[LUMP_CLIPNODES])
	}
	subdmodels := Mod_LoadSubmodels(mod, &header.lumps[LUMP_MODELS])

	Mod_MakeHull0(mod)

	mod.Numframes = 2 // regular and alternate animation

	if mod.Numsubmodels != 0 {
		if mod.Numsubmodels > 1 {
			mod.Submodels = make([]Model_t, mod.Numsubmodels-1)
		} else {
			mod.Submodels = nil
		}

		mainmodel := mod

		// set up the submodels (FIXME: this is confusing)
		for i := 0; i < mod.Numsubmodels; i++ {
			bm := &subdmodels[i]

			mod.Hulls[0].Firstclipnode = int(bm.headnode[0])
			for j := 1; j < MAX_MAP_HULLS; j++ {
				mod.Hulls[j].Firstclipnode = int(bm.headnode[j])
				mod.Hulls[j].Lastclipnode = mod.Numclipnodes - 1
			}

			mod.Firstmodelsurface = int(bm.firstface)
			mod.Nummodelsurfaces = int(bm.numfaces)

			mod.Maxs = bm.maxs
			mod.Mins = bm.mins

			mod.Radius = RadiusFromBounds(mod.Mins, mod.Maxs)

			mod.Numleafs = int(bm.visleafs)

			if i < mod.Numsubmodels-1 {
				// duplicate the basic information

				nextmodel := &mod.Submodels[i]
				*nextmodel = *mod
				nextmodel.Name = fmt.Sprintf("%s*%d", mainmodel.Name, i+1)
				mod = nextmodel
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
	ALIAS_VERSION = 6
	ALIAS_ONSEAM  = 0x0020

	ALIAS_SINGLE = 0
	ALIAS_GROUP  = 1

	ALIAS_SKIN_SINGLE = 0
	ALIAS_SKIN_GROUP  = 1

	DT_FACES_FRONT = 0x0010

	sizeof_mdl_t          = 84
	sizeof_stvert_t       = 12
	sizeof_dtriangle_t    = 16
	sizeof_trivertx_t     = 4
	sizeof_daliasframe_t  = 24
	sizeof_daliasgroup_t  = 12
	sizeof_daliasinterval = 4
)

// r_local.h
const (
	MAX_LBM_HEIGHT        = 480
	ALIAS_BASE_SIZE_RATIO = 1.0 / 11.0
)

type trivertx_t struct {
	V                [3]byte
	Lightnormalindex byte
}

type stvert_t struct {
	onseam int
	s      int
	t      int
}

type mtriangle_t struct {
	facesfront int
	vertindex  [3]int
}

type maliasframedesc_t struct {
	Firstpose int
	Numposes  int
	Interval  float32
	Bboxmin   qmath.Vec3
	Bboxmax   qmath.Vec3
	Radius    float32
	name      string
}

const MAX_SKINS = 32

type Aliashdr_t struct {
	Scale          qmath.Vec3
	Scale_origin   qmath.Vec3
	boundingradius float32
	eyeposition    qmath.Vec3
	Numskins       int
	skinwidth      int
	skinheight     int
	Numverts       int
	Numtris        int
	Numframes      int
	size           float32

	// vertex array stuff, filled by R_MakeAliasModelDisplayLists
	Totalverts    uint16
	Collisions    uint32
	Collisionmap  []uint16
	Indices       []uint16
	Indexmin      uint16
	Indexmax      uint16
	Texcoords     []float32
	Realposeverts []trivertx_t // numverts * numposes

	Numposes int

	Gl_texturenum [MAX_SKINS][4]int
	Fb_texturenum [MAX_SKINS][4]int
	Frames        []maliasframedesc_t
}

const (
	MAXALIASVERTS  = 2048
	MAXALIASFRAMES = 256
	MAXALIASTRIS   = 2048
)

var stverts [MAXALIASVERTS]stvert_t
var triangles [MAXALIASTRIS]mtriangle_t

// a pose is a single set of vertexes.  a frame may be
// an animating sequence of poses; each entry is the file data from the
// pose's first trivertx_t on
var poseverts [MAXALIASFRAMES][]byte
var posenum int

func Mod_LoadAliasFrame(pheader *Aliashdr_t, pin []byte, frame *maliasframedesc_t) []byte {
	frame.name = qtext.CString(pin[8:24])
	frame.Firstpose = posenum
	frame.Numposes = 1

	for i := 0; i < 3; i++ {
		// these are byte values, so we don't have to worry about endianness
		frame.Bboxmin[i] = float32(pin[i])*pheader.Scale[i] + pheader.Scale_origin[i]
		frame.Bboxmax[i] = float32(pin[4+i])*pheader.Scale[i] + pheader.Scale_origin[i]
	}
	frame.Radius = RadiusFromBounds(frame.Bboxmin, frame.Bboxmax)

	pinframe := pin[sizeof_daliasframe_t:]

	poseverts[posenum] = pinframe
	posenum++

	return pinframe[pheader.Numverts*sizeof_trivertx_t:]
}

func Mod_LoadAliasGroup(pheader *Aliashdr_t, pin []byte, frame *maliasframedesc_t) []byte {
	numframes := int(leLong(pin))

	frame.Firstpose = posenum
	frame.Numposes = numframes

	for i := 0; i < 3; i++ {
		// these are byte values, so we don't have to worry about endianness
		frame.Bboxmin[i] = float32(pin[4+i])*pheader.Scale[i] + pheader.Scale_origin[i]
		frame.Bboxmax[i] = float32(pin[8+i])*pheader.Scale[i] + pheader.Scale_origin[i]
	}
	frame.Radius = RadiusFromBounds(frame.Bboxmin, frame.Bboxmax)

	pin_intervals := pin[sizeof_daliasgroup_t:]

	frame.Interval = leFloat(pin_intervals)

	ptemp := pin_intervals[numframes*sizeof_daliasinterval:]

	for i := 0; i < numframes; i++ {
		poseverts[posenum] = ptemp[sizeof_daliasframe_t:]
		posenum++

		ptemp = ptemp[sizeof_daliasframe_t+pheader.Numverts*sizeof_trivertx_t:]
	}

	return ptemp
}

//=========================================================

type floodfill_t struct {
	x, y int16
}

// must be a power of 2
const FLOODFILL_FIFO_SIZE = 0x1000
const FLOODFILL_FIFO_MASK = FLOODFILL_FIFO_SIZE - 1

// Fill background pixels so mipmapping doesn't have haloes - Ed
func Mod_FloodFillSkin(skin []byte, skinwidth, skinheight int) {
	fillcolor := skin[0] // assume this is the pixel to fill
	var fifo [FLOODFILL_FIFO_SIZE]floodfill_t
	inpt, outpt := 0, 0

	// The search for opaque black in the palette compares against a value
	// no entry has, so the fill has always used colour 0.
	const filledcolor = 0

	// can't fill to filled color or to transparent color (used as visited marker)
	if int(fillcolor) == filledcolor || fillcolor == 255 {
		return
	}

	fifo[inpt].x, fifo[inpt].y = 0, 0
	inpt = (inpt + 1) & FLOODFILL_FIFO_MASK

	for outpt != inpt {
		x, y := int(fifo[outpt].x), int(fifo[outpt].y)
		fdc := filledcolor
		pos := x + skinwidth*y

		outpt = (outpt + 1) & FLOODFILL_FIFO_MASK

		step := func(off, dx, dy int) {
			if skin[pos+off] == fillcolor {
				skin[pos+off] = 255
				fifo[inpt].x, fifo[inpt].y = int16(x+dx), int16(y+dy)
				inpt = (inpt + 1) & FLOODFILL_FIFO_MASK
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

func Mod_LoadAllSkins(model *Model_t, pheader *Aliashdr_t, numskins int, pskintype []byte) []byte {
	var gl_texnum, fb_texnum int

	// the C code takes this once, so every flood fill works on the first skin
	skin := pskintype[4:]

	if numskins < 1 || numskins > MAX_SKINS {
		qerr.Errorf("Mod_LoadAllSkins: Invalid # of skins: %d\n", numskins)
	}

	s := pheader.skinwidth * pheader.skinheight

	basename := qtext.TruncateStripExt(qtext.FileName(model.Name), 64)

	for i := 0; i < numskins; i++ {
		if leLong(pskintype) == ALIAS_SKIN_SINGLE {
			Mod_FloodFillSkin(skin, pheader.skinwidth, pheader.skinheight)

			// save 8 bit texels for the player model to remap
			if model.Modhint == MOD_PLAYER {
				mod_host.PlayerSkin(pskintype[4:4+s], pheader.skinwidth, pheader.skinheight)
			}

			identifier := qtext.Truncate(fmt.Sprintf("%s_%d", basename, i), 64)

			gl_texnum, fb_texnum = mod_host.LoadSkin(model, identifier, pheader.skinwidth, pheader.skinheight, pskintype[4:4+s])

			for k := 0; k < 4; k++ {
				pheader.Gl_texturenum[i][k] = gl_texnum
				pheader.Fb_texturenum[i][k] = fb_texnum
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
				Mod_FloodFillSkin(skin, pheader.skinwidth, pheader.skinheight)

				identifier := qtext.Truncate(fmt.Sprintf("%s_%d_%d", basename, i, j), 64)

				gl_texnum, fb_texnum = mod_host.LoadSkin(model, identifier, pheader.skinwidth, pheader.skinheight, pskintype[:s])

				pheader.Gl_texturenum[i][j&3] = gl_texnum
				pheader.Fb_texturenum[i][j&3] = fb_texnum

				pskintype = pskintype[s:]
			}

			for k := j; j < 4; j++ {
				pheader.Gl_texturenum[i][j&3] = pheader.Gl_texturenum[i][j-k]
				pheader.Fb_texturenum[i][j&3] = pheader.Fb_texturenum[i][j-k]
			}
		}
	}

	return pskintype
}

//=========================================================================

func Mod_LoadAliasModel(mod *Model_t, buffer []byte) {
	// some models are special
	if mod.Name == "progs/player.mdl" {
		mod.Modhint = MOD_PLAYER
	} else if mod.Name == "progs/eyes.mdl" {
		mod.Modhint = MOD_EYES
	} else if mod.Name == "progs/flame.mdl" || mod.Name == "progs/flame2.mdl" {
		mod.Modhint = MOD_FLAME
	} else if mod.Name == "progs/bolt.mdl" || mod.Name == "progs/bolt2.mdl" || mod.Name == "progs/bolt3.mdl" {
		mod.Modhint = MOD_THUNDERBOLT
	} else if mod.Name == "progs/backpack.mdl" {
		mod.Modhint = MOD_BACKPACK
	} else {
		mod.Modhint = MOD_NORMAL
	}

	pinmodel := buffer

	version := int(leLong(pinmodel[4:]))

	if version != ALIAS_VERSION {
		qerr.Errorf("Mod_LoadAliasModel: %s has wrong version number (%d should be %d)\n", mod.Name, version, ALIAS_VERSION)
		return
	}

	numframes := int(leLong(pinmodel[68:]))
	if numframes < 1 || numframes > 65535 {
		qerr.Errorf("Mod_LoadAliasModel: Invalid number of alias frames")
	}

	// allocate space for a working header, plus all the data except the frames, skin and group info
	pheader := &Aliashdr_t{Frames: make([]maliasframedesc_t, numframes)}

	mod.Flags = int(leLong(pinmodel[76:]))

	// endian-adjust and copy the data, starting with the alias model header
	pheader.boundingradius = leFloat(pinmodel[32:])
	pheader.Numskins = int(leLong(pinmodel[48:]))
	pheader.skinwidth = int(leLong(pinmodel[52:]))
	pheader.skinheight = int(leLong(pinmodel[56:]))

	if pheader.skinheight > MAX_LBM_HEIGHT {
		qerr.Errorf("Mod_LoadAliasModel: model %s has a skin taller than %d", mod.Name, MAX_LBM_HEIGHT)
	}

	pheader.Numverts = int(leLong(pinmodel[60:]))

	if pheader.Numverts <= 0 {
		qerr.Errorf("Mod_LoadAliasModel: model %s has no vertices", mod.Name)
	}

	if pheader.Numverts > MAXALIASVERTS {
		qerr.Errorf("Mod_LoadAliasModel: model %s has too many vertices", mod.Name)
	}

	pheader.Numtris = int(leLong(pinmodel[64:]))

	if pheader.Numtris <= 0 {
		qerr.Errorf("Mod_LoadAliasModel: model %s has no triangles", mod.Name)
	}

	pheader.Numframes = numframes

	pheader.size = float32(float64(leFloat(pinmodel[80:])) * ALIAS_BASE_SIZE_RATIO)
	mod.synctype = synctype_t(leLong(pinmodel[72:]))
	mod.Numframes = pheader.Numframes

	for i := 0; i < 3; i++ {
		pheader.Scale[i] = leFloat(pinmodel[8+i*4:])
		pheader.Scale_origin[i] = leFloat(pinmodel[20+i*4:])
		pheader.eyeposition[i] = leFloat(pinmodel[36+i*4:])
	}

	// load the skins
	pskintype := pinmodel[sizeof_mdl_t:]
	pskintype = Mod_LoadAllSkins(mod, pheader, pheader.Numskins, pskintype)

	// load base s and t vertices
	pinstverts := pskintype

	for i := 0; i < pheader.Numverts; i++ {
		b := pinstverts[i*sizeof_stvert_t:]
		stverts[i].onseam = int(leLong(b))
		stverts[i].s = int(leLong(b[4:]))
		stverts[i].t = int(leLong(b[8:]))
	}

	// load triangle lists
	pintriangles := pinstverts[pheader.Numverts*sizeof_stvert_t:]

	for i := 0; i < pheader.Numtris; i++ {
		b := pintriangles[i*sizeof_dtriangle_t:]
		triangles[i].facesfront = int(leLong(b))

		for j := 0; j < 3; j++ {
			triangles[i].vertindex[j] = int(leLong(b[4+j*4:]))
		}
	}

	// load the frames
	posenum = 0
	pframetype := pintriangles[pheader.Numtris*sizeof_dtriangle_t:]

	mod.Mins = qmath.Vec3{255, 255, 255}
	mod.Maxs = qmath.Vec3{0, 0, 0}

	for i := 0; i < numframes; i++ {
		frametype := leLong(pframetype)

		if frametype == ALIAS_SINGLE {
			pframetype = Mod_LoadAliasFrame(pheader, pframetype[4:], &pheader.Frames[i])
		} else {
			pframetype = Mod_LoadAliasGroup(pheader, pframetype[4:], &pheader.Frames[i])
		}

		for j := 0; j < 3; j++ {
			mod.Mins[j] = min(mod.Mins[j], pheader.Frames[i].Bboxmin[j])
			mod.Maxs[j] = max(mod.Maxs[j], pheader.Frames[i].Bboxmax[j])
		}
	}

	mod.Radius = RadiusFromBounds(mod.Mins, mod.Maxs)

	pheader.Numposes = posenum

	mod.Type_ = Mod_alias

	// build the draw lists
	R_MakeAliasModelDisplayLists(mod, pheader)

	mod.Extradata = pheader
}

/*
==============================================================================
SPRITE MODELS
==============================================================================
*/

// spritegn.h
const (
	SPRITE_VERSION = 1

	SPR_VP_PARALLEL_UPRIGHT  = 0
	SPR_FACING_UPRIGHT       = 1
	SPR_VP_PARALLEL          = 2
	SPR_ORIENTED             = 3
	SPR_VP_PARALLEL_ORIENTED = 4

	sizeof_dsprite_t         = 36
	sizeof_dspriteframe_t    = 16
	sizeof_dspritegroup_t    = 4
	sizeof_dspriteinterval_t = 4
)

type spriteframetype_t int

const (
	SPR_SINGLE spriteframetype_t = iota
	SPR_GROUP
)

type Mspriteframe_t struct {
	width         int
	height        int
	Up, Down      float32
	Left, Right   float32
	Gl_texturenum int
}

type mspritegroup_t struct {
	Numframes int
	Intervals []float32
	Frames    []*Mspriteframe_t
}

// C keeps one pointer and casts it by type; here a group has its own field.
type mspriteframedesc_t struct {
	Type_    spriteframetype_t
	Frameptr *Mspriteframe_t
	Group    *mspritegroup_t
}

type Msprite_t struct {
	Type_      int
	maxwidth   int
	maxheight  int
	Numframes  int
	beamlength float32 // remove?
	Frames     []mspriteframedesc_t
}

func Mod_LoadSpriteFrame(model *Model_t, pin []byte, ppframe **Mspriteframe_t, framenum int) []byte {
	var origin [2]int

	basename := qtext.TruncateStripExt(qtext.FileName(model.Name), 64)

	width := int(leLong(pin[8:]))
	height := int(leLong(pin[12:]))
	size := width * height

	pspriteframe := &Mspriteframe_t{}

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
	pspriteframe.Gl_texturenum = mod_host.LoadSpriteFrame(model, identifier, width, height, pin[sizeof_dspriteframe_t:sizeof_dspriteframe_t+size])

	return pin[sizeof_dspriteframe_t+size:]
}

func Mod_LoadSpriteGroup(model *Model_t, pin []byte, pgroup **mspritegroup_t, framenum int) []byte {
	numframes := int(leLong(pin))
	if numframes < 1 || numframes >= 65536 {
		qerr.Errorf("Invalid number of sprite frames")
	}

	pspritegroup := &mspritegroup_t{Frames: make([]*Mspriteframe_t, numframes)}

	pspritegroup.Numframes = numframes

	*pgroup = pspritegroup

	pin_intervals := pin[sizeof_dspritegroup_t:]

	poutintervals := make([]float32, numframes)

	pspritegroup.Intervals = poutintervals

	for i := 0; i < numframes; i++ {
		poutintervals[i] = leFloat(pin_intervals[i*sizeof_dspriteinterval_t:])
		if poutintervals[i] <= 0.0 {
			qerr.Errorf("Mod_LoadSpriteGroup: interval <= 0")
		}
	}

	ptemp := pin_intervals[numframes*sizeof_dspriteinterval_t:]

	for i := 0; i < numframes; i++ {
		ptemp = Mod_LoadSpriteFrame(model, ptemp, &pspritegroup.Frames[i], framenum*100+i)
	}

	return ptemp
}

func Mod_LoadSpriteModel(mod *Model_t, buffer []byte) {
	pin := buffer

	version := int(leLong(pin[4:]))

	if version != SPRITE_VERSION {
		qerr.Errorf("Mod_LoadSpriteModel: %s has wrong version number (%d should be %d)", mod.Name, version, SPRITE_VERSION)
		return
	}

	numframes := int(leLong(pin[24:]))

	psprite := &Msprite_t{}
	if numframes >= 1 {
		psprite.Frames = make([]mspriteframedesc_t, numframes)
	}

	mod.Extradata = psprite

	psprite.Type_ = int(leLong(pin[8:]))
	psprite.maxwidth = int(leLong(pin[16:]))
	psprite.maxheight = int(leLong(pin[20:]))
	psprite.beamlength = leFloat(pin[28:])
	mod.synctype = synctype_t(leLong(pin[32:]))
	psprite.Numframes = numframes

	mod.Mins[0] = float32(-psprite.maxwidth / 2)
	mod.Mins[1] = mod.Mins[0]
	mod.Maxs[0] = float32(psprite.maxwidth / 2)
	mod.Maxs[1] = mod.Maxs[0]
	mod.Mins[2] = float32(-psprite.maxheight / 2)
	mod.Maxs[2] = float32(psprite.maxheight / 2)

	// load the frames
	if numframes < 1 {
		qerr.Errorf("Mod_LoadSpriteModel: Invalid # of frames: %d\n", numframes)
	}

	mod.Numframes = numframes

	pframetype := pin[sizeof_dsprite_t:]

	for i := 0; i < numframes; i++ {
		frametype := spriteframetype_t(leLong(pframetype))
		psprite.Frames[i].Type_ = frametype

		if frametype == SPR_SINGLE {
			pframetype = Mod_LoadSpriteFrame(mod, pframetype[4:], &psprite.Frames[i].Frameptr, i)
		} else {
			pframetype = Mod_LoadSpriteGroup(mod, pframetype[4:], &psprite.Frames[i].Group, i)
		}
	}

	mod.Type_ = Mod_sprite
}

func Mod_Init(host modhost_t) {
	mod_host = host

	for i := range mod_novis {
		mod_novis[i] = 0xff
	}
}

func Mod_Shutdown() {
	Mod_ClearAll()
}
