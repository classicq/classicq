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
	"sync"

	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/sdl"
	"github.com/classicq/classicq/internal/wad"
)

// render.h -- public interface to refresh functions

const (
	TOP_RANGE    = 16 // soldier uniform colors
	BOTTOM_RANGE = 96
)

type efrag_t struct {
	leafnum  uint32
	leafnext *efrag_t
	entity   *Entity_t
	entnext  *efrag_t
}

const (
	RF_WEAPONMODEL = 1
	RF_NOSHADOW    = 2
	RF_LIMITLERP   = 4
)

// PlayerSkin is the look a player chose: a skin by name and the colours of
// the shirt and the trousers.
type PlayerSkin struct {
	Skin        string
	Topcolor    byte
	Bottomcolor byte
}

type Entity_t struct {
	Origin     qmath.Vec3
	Angles     qmath.Vec3
	Model      *model.Model // nil = no model
	Skinnum    int          // for Alias models
	Playerskin *PlayerSkin  // nil unless it wears the skin and colours of a player
	Flags      int
	Oldframe   int
	Frame      int
	Framelerp  float32
	efrag      *efrag_t // linked list of efrags (FIXME)
	visframe   int      // last frame this entity was found in an active leaf. only used for static objects
	topnode    uint32   // for bmodels, first world node that splits bmodel (index, leafs past numnodes), 0xffffffff if not split
}

const MAX_DLIGHTS = 64

type Dlighttype_t int

const (
	Lt_default Dlighttype_t = iota
	Lt_muzzleflash
	Lt_explosion
	Lt_rocket
	Lt_red
	Lt_blue
	Lt_redblue
	Lt_green
	Lt_white
	NUM_DLIGHTTYPES
)

type Dlight_t struct {
	Key      int // so entities can reuse same entry
	Origin   qmath.Vec3
	Radius   float32
	Die      float32 // stop lighting after this time
	Decay    float32 // drop this each second
	Minlight float32 // don't add when contributing less
	Type_    int
	Bubble   int // non zero means no flashblend bubble
}

type Lightstyle_t struct {
	Length int
	Map_   string
}

type refdef_t struct {
	Vrect        Vrect_t // subwindow in video for refresh
	Vieworg      qmath.Vec3
	Viewangles   qmath.Vec3
	Fov_x, Fov_y float32
}

// Renderer is the window, the graphics device and everything drawn with
// them. Its tables are large: there is one Renderer and it is never copied.
type Renderer struct {
	// the window
	Vid_nodisplay      bool // -nodisplay: neither a window nor a device
	display_mutex      sync.Mutex
	display            *sdldisplay
	windowtitle        string
	Vid                viddef_t
	Glwidth            int // the frame in pixels
	Glheight           int
	vid_restarted      int
	mouse_grab_wanted  int
	mouse_grabbed      int
	conwidth_user_set  bool
	conheight_user_set bool

	// the device with its targets, pipelines and samplers
	gpu_device         *sdl.GPUDevice
	gpu_window         *sdl.Window
	frame_cmdbuf       *sdl.GPUCommandBuffer
	scene_color        *sdl.GPUTexture
	scene_depth        *sdl.GPUTexture
	crt_tex            [2]*sdl.GPUTexture
	scene_depth_format sdl.GPUTextureFormat
	swapchain_format   sdl.GPUTextureFormat
	scene_width        uint32
	scene_height       uint32
	pipe_ui            *sdl.GPUGraphicsPipeline
	pipe_ui_alphatest  *sdl.GPUGraphicsPipeline
	pipe_post          *sdl.GPUGraphicsPipeline
	pipe_crt_bloom     *sdl.GPUGraphicsPipeline
	pipe_crt_phosphor  *sdl.GPUGraphicsPipeline
	pipe_scene         [SCENE_PIPE_COUNT]*sdl.GPUGraphicsPipeline
	samp_nearest       *sdl.GPUSampler
	samp_linear        *sdl.GPUSampler
	samp_nearest_clamp *sdl.GPUSampler
	samp_linear_clamp  *sdl.GPUSampler
	samp_tex           [12]*sdl.GPUSampler

	// buffers on the device and what feeds them
	scene_ibuf            *sdl.GPUBuffer
	scene_itbuf           *sdl.GPUTransferBuffer
	scene_dynvbuf         *sdl.GPUBuffer
	scene_dyntbuf         *sdl.GPUTransferBuffer
	ui_vbuf               *sdl.GPUBuffer
	ui_tbuf               *sdl.GPUTransferBuffer
	readback_buffer       *sdl.GPUTransferBuffer
	readback_size         uint32
	upload_inflight_bytes uint32
	scene_uploader        func(copy *sdl.GPUCopyPass)

	// the pass that puts the scene on the screen
	post_gamma     float32
	post_contrast  float32
	post_blend     [4]float32
	crt_comp_gamma float32

	// texture numbers: the next free one, the one bound and the white one
	texture_extension_number int
	currenttexture           int
	white_texnum             int

	// The game palette. It is the slice the client loaded: Check_Gamma corrects
	// it in place and the client matches colours against the corrected one.
	vid_pal         []byte
	Vid_gamma       float32
	vid_gamma_table [256]byte
	d_8to24table    [256]uint32
	d_8to24table2   [256]uint32 // brighter, for the textures of brush models

	// player skins
	defaultskin []byte
	skinsources *SkinSource

	// the scene being drawn and where it is seen from
	r_scene        *Scene
	R_origin       qmath.Vec3
	Vpn            qmath.Vec3
	Vright         qmath.Vec3
	Vup            qmath.Vec3
	r_viewproj     [16]float32
	frustum        [4]qmath.Plane
	r_framecount   int
	r_viewleaf     *model.Leaf
	r_oldviewleaf  *model.Leaf
	r_viewleaf2    *model.Leaf // for watervis hack
	r_oldviewleaf2 *model.Leaf
	currententity  *Entity_t
	c_alias_polys  int
	c_brush_polys  int
	R_cache_thrash bool

	// what the frame has recorded so far
	scene_numindices   uint32
	scene_numdynverts  uint32
	scene_numbatches   uint32
	scene_viewport     [4]float32
	scene_has_viewport int
	autoid_modelview   [16]float32
	autoid_projection  [16]float32
	autoid_viewport    [4]int
	autoid_valid       int

	// the world of the current map
	r_worldmodel    *model.Model // nil between maps
	r_worldentity   Entity_t
	r_worldent      Entity_t
	lightmode       int // gl_lightmode as it was when the map loaded
	r_visframecount int
	modelorg        qmath.Vec3

	// surfaces of the frame by what draws them
	skychain           *model.Surface
	skychain_tail      **model.Surface
	waterchain         *model.Surface
	waterchain_tail    **model.Surface
	alphachain         *model.Surface
	drawflatchain      *model.Surface
	drawflatchain_tail **model.Surface
	drawfullbrights    bool
	drawlumas          bool
	caustics_polys     *model.Poly
	detail_polys       *model.Poly

	// mvp and vertex buffer of the entity whose chains are being drawn
	brush_mvp   [16]float32
	current_mvp []float32
	current_vb  *worldvb_t

	// sky and the textures drawn over the world
	sky_initialised   bool
	solidskytexture   int
	alphaskytexture   int
	r_skyboxloaded    bool
	skyboxtextures    int
	skymins           [2][6]float32
	skymaxs           [2][6]float32
	sky_clip_scratch  [6]skyClipScratch
	underwatertexture int
	detailtexture     int

	// dynamic lights and the light of surfaces and models
	r_dlightframecount int
	lightcolor         qmath.Vec3
	d_lightstylevalue  [256]int
	dlightlist         [MAX_DLIGHTS]dlightinfo_t
	blocklights        [MAX_LIGHTMAP_SIZE * 3]uint32

	// radius of each light whose glow the view is inside of
	r_glows    [MAX_DLIGHTS]float32
	r_numglows int

	// flat colours of walls, of floors and ceilings and of slopes, and the
	// map they are for
	draw_flat     [3][3]float32
	draw_flat_map string

	// static entities by the leafs they touch
	r_free_efrags *efrag_t
	r_leafefrags  []*efrag_t // by leaf number
	// the entity being split over the leafs; the top node is an index like
	// entity_t.topnode: leafs past numnodes, 0xffffffff for none
	r_addent        *Entity_t
	r_emins         qmath.Vec3
	r_emaxs         qmath.Vec3
	r_pefragtopnode uint32
	lastlink        **efrag_t

	// the alias model being drawn
	shadedots      *[162]byte
	shadelight     float32
	ambientlight   float32
	full_light     bool
	r_framelerp    float32
	r_lerpdistance float32
	// viewmodel batches squash depth to 0..0.3 so the gun doesn't poke into walls
	r_viewmodelpass bool

	// classic particles: a pool threaded into a free and an active list
	particles           []particle_t
	active_particles    *particle_t
	free_particles      *particle_t
	r_numparticles      int
	classic_tracercount int
	particletexture     int

	// the classic particles of the frame being drawn
	r_partscale    float32
	part_up        qmath.Vec3
	part_right     qmath.Vec3
	part_firstvert uint32
	part_numverts  uint32
	part_full      bool

	// QMB particles, a list for each type
	Qmb_initialized     bool // the particle font is loaded
	qmb_particles       []qmb_particle_t
	qmb_free_particles  *qmb_particle_t
	qmb_numparticles    int
	particle_types      [num_particletypes]particle_type_t
	particle_type_index [num_particletypes]int
	particle_textures   [num_particletextures]particle_texture_t
	particle_time       float32
	trail_stop          qmath.Vec3

	// the run of quads and fans that share a pipeline and a texture
	run_pipe       int
	run_tex        int
	run_firstindex uint32
	run_numindices uint32

	// 2D quads of the frame
	draw2d_numverts   uint32
	draw2d_numbatches uint32
	warned_overflow   int

	// pictures of gfx.wad and the character set
	drawgl_inited byte
	Draw_wad      *wad.File
	draw_chars    []byte // 8*8 graphic characters
	char_texture  int
	dummypicture  *Picture
	conbackpic    *Picture
	backtilepic   *Picture
	box_tlpic     *Picture
	box_mlpic     *Picture
	box_blpic     *Picture
	box_tmpic     *Picture
	box_mmpic     *Picture
	box_mm2pic    *Picture
	box_bmpic     *Picture
	box_trpic     *Picture
	box_mrpic     *Picture
	box_brpic     *Picture

	// text being drawn
	textrenderingenabled  int
	colouredtextrendering int
	fontcolour            [4]byte

	// crosshair
	crosshairtextures      [NUMCROSSHAIRS]int
	crosshairtexture_txt   int
	crosshairpic           *Picture
	customcrosshairdata    [64]byte
	customcrosshair_loaded int
	crosshair_view         Vrect_t
	crosshairtexnum        int
	crosshair_x0           float32
	crosshair_y0           float32
	crosshair_x1           float32
	crosshair_y1           float32
	crosshaircolour        [4]byte

	// the player picture of the menu in the colours last asked for
	menuplyr_pic          Picture
	menuplyr_src_w        uint
	menuplyr_src_h        uint
	menuplyr_src_state    int // 0 = untried, 1 = loaded, -1 = missing
	menuplyr_top_cache    int
	menuplyr_bottom_cache int
	menuplyr_src          [8192]byte

	netgraphtexture int
	ngraph_texels   [NET_GRAPHHEIGHT][NET_GRAPHWIDTH]byte
	ngraph_pixels   [NET_GRAPHHEIGHT * NET_GRAPHWIDTH * 4]byte

	// The big tables come last so that everything above keeps a small
	// offset.

	r_efrags [MAX_EFRAGS]efrag_t

	// fullbright and luma polygons of the frame by texture
	fullbright_polys_used [(MAX_GLTEXTURES + 31) / 32]uint32
	luma_polys_used       [(MAX_GLTEXTURES + 31) / 32]uint32
	fullbright_polys      [MAX_GLTEXTURES]*model.Poly
	luma_polys            [MAX_GLTEXTURES]*model.Poly

	// vertex buffers of the brush models
	num_worldvbs int
	worldvbs     [protocol.MaxModels]worldvb_t

	// the frame as recorded: 2D quads, then the batches of the scene with
	// their vertices and indices
	draw2d_batches [MAX_BATCHES]ui_batch_t
	draw2d_verts   [GPU_UI_MAX_VERTS]ui_vert_t
	scene_batches  [GPU_SCENE_MAX_BATCHES]scene_batch_t
	scene_dynverts [GPU_SCENE_MAX_DYNVERTS]scene_vert_t
	scene_indices  [GPU_SCENE_MAX_INDICES]uint32

	// textures loaded by name
	numgltextures int
	gltextures    [MAX_GLTEXTURES]gltexture_t

	// what the device has for each texture number
	textable [MAX_GPUTEXTURES]texentry

	// lightmap pages on the device and their copy, RGBA like the pages
	lightmap_transfer   *sdl.GPUTransferBuffer
	lightmap_pages      [MAX_LIGHTMAPS]*sdl.GPUTexture
	lightmap_modified   [MAX_LIGHTMAPS]bool
	lightmap_rectchange [MAX_LIGHTMAPS]glRect_t
	allocated           [MAX_LIGHTMAPS][BLOCK_WIDTH]int
	lightmaps           [4 * MAX_LIGHTMAPS * BLOCK_WIDTH * BLOCK_HEIGHT]byte
}

// Scene is what the client has the renderer draw in a frame.
type Scene struct {
	View refdef_t

	Time      float64 // what models, textures and lights animate by
	FrameTime float64 // seconds since the frame before
	Paused    bool
	Gravity   float32 // of the server, for the particles

	ViewPlayer      int     // whose eyes the view is in
	FullbrightSkins float32 // the most the server lets player skins glow
	MinLight        int     // the least light the server lets a model get
	AllowLumas      bool

	Lights       [MAX_DLIGHTS]Dlight_t
	ActiveLights [MAX_DLIGHTS / 32]uint32 // a bit for each of Lights that is on
	LightStyles  [protocol.MaxLightStyles]Lightstyle_t

	// The entities of the frame by the pass that draws them. The renderer
	// adds the static entities it finds in view.
	FirstPass []Entity_t
	Entities  []Entity_t
	Alpha     []Entity_t

	// ViewModel is the weapon in the player's hand; without a model there is
	// none to draw.
	ViewModel Entity_t
}

// Add puts a copy of ent on the list of its pass, unless the list is full.
func (s *Scene) Add(ent *Entity_t) {
	list := &s.Entities
	if ent.Model.Type == model.TypeSprite {
		list = &s.Alpha
	} else if ent.Model.Hint == model.HintPlayer || ent.Model.Hint == model.HintEyes {
		list = &s.FirstPass
		ent.Flags |= RF_NOSHADOW
	}

	if len(*list) < cap(*list) {
		*list = append(*list, *ent)
	}
}

type trail_type_t int

const (
	ROCKET_TRAIL trail_type_t = iota
	GRENADE_TRAIL
	ALT_ROCKET_TRAIL
	BLOOD_TRAIL
	BIG_BLOOD_TRAIL
	TRACER1_TRAIL
	TRACER2_TRAIL
	VOOR_TRAIL
)
