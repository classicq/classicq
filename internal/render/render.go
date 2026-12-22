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

package render

import (
	"sync"

	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/sdl"
	"github.com/classicq/classicq/internal/wad"
)

type efrag struct {
	leafNum  uint32
	leafNext *efrag
	entity   *Entity
	entNext  *efrag
}

// The flags of an Entity.
const (
	FlagWeaponModel = 1
	FlagNoShadow    = 2
	FlagLimitLerp   = 4
)

// PlayerSkin is the look a player chose: a skin by name and the colours of
// the shirt and the trousers.
type PlayerSkin struct {
	Skin        string
	TopColor    byte
	BottomColor byte
}

// Entity is one model in the scene: where it stands, which frame and skin it
// shows.
type Entity struct {
	Origin    qmath.Vec3
	Angles    qmath.Vec3
	Model     *model.Model // nil = no model
	SkinNum   int          // for Alias models
	Skin      *PlayerSkin  // nil unless it wears the skin and colours of a player
	Flags     int
	OldFrame  int
	Frame     int
	FrameLerp float32
	efrag     *efrag // linked list of efrags (FIXME)
	visFrame  int    // last frame this entity was found in an active leaf. only used for static objects
	topNode   uint32 // for bmodels, first world node that splits bmodel (index, leafs past numnodes), 0xffffffff if not split
}

// MaxLights is the size of the light table of a Scene.
const MaxLights = 64

// LightType is the colour of a Light.
type LightType int

// The light types, and their count.
const (
	LightDefault LightType = iota
	LightMuzzleFlash
	LightExplosion
	LightRocket
	LightRed
	LightBlue
	LightRedBlue
	LightGreen
	LightWhite
	NumLightTypes
)

// Light is a dynamic light: a sphere that brightens the surfaces and models
// inside it until it dies or has decayed to nothing.
type Light struct {
	Key      int // so entities can reuse same entry
	Origin   qmath.Vec3
	Radius   float32
	Die      float32 // stop lighting after this time
	Decay    float32 // drop this each second
	MinLight float32 // don't add when contributing less
	Type     LightType
	Bubble   int // non zero means no flashblend bubble
}

// LightStyle is the flicker of the lightmaps that carry its number: a letter
// per tenth of a second, from a for dark to z for double bright.
type LightStyle struct {
	Length int
	Map    string
}

// View is where the scene is seen from and the part of the screen it fills.
type View struct {
	Rect       Rect // subwindow in video for refresh
	Origin     qmath.Vec3
	Angles     qmath.Vec3
	FovX, FovY float32
}

// Renderer is the window, the graphics device and everything drawn with
// them. Its tables are large: there is one Renderer and it is never copied.
type Renderer struct {
	// the window
	NoDisplay       bool // -nodisplay: neither a window nor a device
	displayMu       sync.Mutex
	display         *display
	windowTitle     string
	Video               // the display and the 2D canvas
	FrameWidth      int // the frame in pixels
	FrameHeight     int
	justRestarted   int
	mouseGrabWanted int
	mouseGrabbed    int
	conWidthSet     bool
	conHeightSet    bool

	// the device with its targets, pipelines and samplers
	device              *sdl.GPUDevice
	deviceWindow        *sdl.Window
	frameCmd            *sdl.GPUCommandBuffer
	sceneColor          *sdl.GPUTexture
	sceneDepth          *sdl.GPUTexture
	crtTex              [2]*sdl.GPUTexture
	sceneDepthFormat    sdl.GPUTextureFormat
	swapchainFormat     sdl.GPUTextureFormat
	sceneWidth          uint32
	sceneHeight         uint32
	uiPipe              *sdl.GPUGraphicsPipeline
	uiAlphaTestPipe     *sdl.GPUGraphicsPipeline
	postPipe            *sdl.GPUGraphicsPipeline
	crtBloomPipe        *sdl.GPUGraphicsPipeline
	crtPhosphorPipe     *sdl.GPUGraphicsPipeline
	scenePipes          [numPipes]*sdl.GPUGraphicsPipeline
	nearestSampler      *sdl.GPUSampler
	linearSampler       *sdl.GPUSampler
	nearestClampSampler *sdl.GPUSampler
	linearClampSampler  *sdl.GPUSampler
	texSamplers         [12]*sdl.GPUSampler

	// buffers on the device and what feeds them
	indexBuffer       *sdl.GPUBuffer
	indexTransfer     *sdl.GPUTransferBuffer
	dynVertexBuffer   *sdl.GPUBuffer
	dynVertexTransfer *sdl.GPUTransferBuffer
	uiVertexBuffer    *sdl.GPUBuffer
	uiVertexTransfer  *sdl.GPUTransferBuffer
	readbackBuffer    *sdl.GPUTransferBuffer
	readbackSize      uint32
	uploadInFlight    uint32
	sceneUploader     func(copy *sdl.GPUCopyPass)

	// the pass that puts the scene on the screen
	postGamma    float32
	postContrast float32
	postBlend    [4]float32
	crtGamma     float32

	// texture numbers: the next free one, the one bound and the white one
	nextTexNum   int
	boundTexture int
	whiteTexNum  int

	// The game palette. It is the slice the client loaded: checkGamma corrects
	// it in place and the client matches colours against the corrected one.
	gamePalette       []byte
	Gamma             float32 // of the -gamma parameter, 1 without it
	gammaTable        [256]byte
	paletteRGBA       [256]uint32
	paletteRGBABright [256]uint32 // brighter, for the textures of brush models

	// player skins
	defaultSkin []byte
	skinSources *skinSource

	// the scene being drawn and where it is seen from
	scene         *Scene
	ViewOrigin    qmath.Vec3 // where the frame drawn last was seen from
	ViewForward   qmath.Vec3 // and the axes of that view
	ViewRight     qmath.Vec3
	ViewUp        qmath.Vec3
	viewProj      [16]float32
	frustum       [4]qmath.Plane
	frameCount    int
	viewLeaf      *model.Leaf
	oldViewLeaf   *model.Leaf
	viewLeaf2     *model.Leaf // for watervis hack
	oldViewLeaf2  *model.Leaf
	currentEntity *Entity
	aliasPolys    int
	brushPolys    int
	CacheThrash   bool // nothing sets it; the screen code has an icon for it

	// what the frame has recorded so far
	numIndices       uint32
	numDynVerts      uint32
	numBatches       uint32
	viewport         [4]float32
	hasViewport      int
	autoidModelView  [16]float32
	autoidProjection [16]float32
	autoidViewport   [4]int
	autoidValid      int

	// the world of the current map
	world           *model.Model // nil between maps
	worldEntity     Entity
	worldPassEntity Entity
	mapLightMode    int // gl_lightmode as it was when the map loaded
	visFrameCount   int
	modelOrg        qmath.Vec3

	// surfaces of the frame by what draws them
	skyChain        *model.Surface
	skyChainTail    **model.Surface
	waterChain      *model.Surface
	waterChainTail  **model.Surface
	alphaChain      *model.Surface
	flatChain       *model.Surface
	flatChainTail   **model.Surface
	drawFullbrights bool
	drawLumas       bool
	causticsPolys   *model.Poly
	detailPolys     *model.Poly

	// mvp and vertex buffer of the entity whose chains are being drawn
	brushMVP   [16]float32
	currentMVP []float32
	currentVB  *worldVB

	// sky and the textures drawn over the world
	skyInitialised    bool
	solidSkyTexture   int
	alphaSkyTexture   int
	skyboxLoaded      bool
	skyboxTextures    int
	skyMins           [2][6]float32
	skyMaxs           [2][6]float32
	skyClip           [6]skyClipBuf
	underwaterTexture int
	detailTexture     int

	// dynamic lights and the light of surfaces and models
	lightFrameCount int
	lightColor      qmath.Vec3
	lightStyleValue [256]int
	lightList       [MaxLights]lightInfo
	blockLights     [maxLightmapSize * 3]uint32

	// radius of each light whose glow the view is inside of
	glows    [MaxLights]float32
	numGlows int

	// flat colours of walls, of floors and ceilings and of slopes, and the
	// map they are for
	flatColours [3][3]float32
	flatMap     string

	// static entities by the leafs they touch
	freeEfrags *efrag
	leafEfrags []*efrag // by leaf number
	// the entity being split over the leafs; the top node is an index like
	// Entity.topNode: leafs past the nodes, 0xffffffff for none
	addEnt     *Entity
	addMins    qmath.Vec3
	addMaxs    qmath.Vec3
	addTopNode uint32
	lastLink   **efrag

	// the alias model being drawn
	shadeDots    *[162]byte
	shadeLight   float32
	ambientLight float32
	fullLight    bool
	frameLerp    float32
	lerpDistance float32
	// viewmodel batches squash depth to 0..0.3 so the gun doesn't poke into walls
	viewModelPass bool

	// classic particles: a pool threaded into a free and an active list
	particles       []particle
	activeParticles *particle
	freeParticles   *particle
	numParticles    int
	tracerCount     int
	particleTexture int

	// the classic particles of the frame being drawn
	partScale     float32
	partUp        qmath.Vec3
	partRight     qmath.Vec3
	partFirstVert uint32
	partNumVerts  uint32
	partFull      bool

	// QMB particles, a list for each type
	QMBLoaded       bool // the particle font is loaded
	qmbParticles    []qmbParticle
	qmbFree         *qmbParticle
	numQMBParticles int
	qmbTypes        [numPartTypes]qmbType
	qmbTypeIndex    [numPartTypes]int
	qmbTextures     [numPartTextures]qmbTexture
	particleTime    float32
	trailStop       qmath.Vec3

	// the run of quads and fans that share a pipeline and a texture
	runPipe       int
	runTex        int
	runFirstIndex uint32
	runNumIndices uint32

	// 2D quads of the frame
	numUIVerts     uint32
	numUIBatches   uint32
	warnedOverflow int

	// pictures of gfx.wad and the character set
	drawInited   byte
	Wad          *wad.File // gfx.wad, which the client loads
	drawChars    []byte    // 8*8 graphic characters
	charTexture  int
	dummyPicture *Picture
	conBack      *Picture
	backTile     *Picture
	boxTL        *Picture
	boxML        *Picture
	boxBL        *Picture
	boxTM        *Picture
	boxMM        *Picture
	boxMM2       *Picture
	boxBM        *Picture
	boxTR        *Picture
	boxMR        *Picture
	boxBR        *Picture

	// text being drawn
	textRendering int
	colouredText  int
	fontColour    [4]byte

	// crosshair
	crosshairTextures    [numCrosshairs]int
	crosshairTextTexture int
	crosshairPic         *Picture
	customCrosshairData  [64]byte
	customCrosshair      int
	crosshairView        Rect
	crosshairTexNum      int
	crosshairX0          float32
	crosshairY0          float32
	crosshairX1          float32
	crosshairY1          float32
	crosshairRGBA        [4]byte

	// the player picture of the menu in the colours last asked for
	menuPlayerPic    Picture
	menuPlayerW      int
	menuPlayerH      int
	menuPlayerState  int // 0 = untried, 1 = loaded, -1 = missing
	menuPlayerTop    int
	menuPlayerBottom int
	menuPlayerSrc    [8192]byte

	netGraphTexture int
	netGraphTexels  [netGraphHeight][netGraphWidth]byte
	netGraphPixels  [netGraphHeight * netGraphWidth * 4]byte

	// The big tables come last so that everything above keeps a small
	// offset.

	efrags [maxEfrags]efrag

	// fullbright and luma polygons of the frame by texture
	fullbrightUsed  [(maxNamedTextures + 31) / 32]uint32
	lumaUsed        [(maxNamedTextures + 31) / 32]uint32
	fullbrightPolys [maxNamedTextures]*model.Poly
	lumaPolys       [maxNamedTextures]*model.Poly

	// vertex buffers of the brush models
	numWorldVBs int
	worldVBs    [protocol.MaxModels]worldVB

	// the frame as recorded: 2D quads, then the batches of the scene with
	// their vertices and indices
	uiBatches [maxUIBatches]uiBatch
	uiVerts   [maxUIVerts]uiVertex
	batches   [maxBatches]batch
	dynVerts  [maxDynVerts]vertex
	indices   [maxIndices]uint32

	// textures loaded by name
	numNamedTextures int
	namedTextures    [maxNamedTextures]namedTexture

	// what the device has for each texture number
	texTable [maxTextures]texEntry

	// lightmap pages on the device and their copy, RGBA like the pages
	lightmapTransfer  *sdl.GPUTransferBuffer
	lightmapPages     [maxLightmaps]*sdl.GPUTexture
	lightmapModified  [maxLightmaps]bool
	lightmapRects     [maxLightmaps]dirtyRect
	lightmapAllocated [maxLightmaps][blockWidth]int
	lightmaps         [4 * maxLightmaps * blockWidth * blockHeight]byte
}

// Scene is what the client has the renderer draw in a frame.
type Scene struct {
	View View

	Time      float64 // what models, textures and lights animate by
	FrameTime float64 // seconds since the frame before
	Paused    bool
	Gravity   float32 // of the server, for the particles

	ViewPlayer      int     // whose eyes the view is in
	FullbrightSkins float32 // the most the server lets player skins glow
	MinLight        int     // the least light the server lets a model get
	AllowLumas      bool

	Lights       [MaxLights]Light
	ActiveLights [MaxLights / 32]uint32 // a bit for each of Lights that is on
	LightStyles  [protocol.MaxLightStyles]LightStyle

	// The entities of the frame by the pass that draws them. The renderer
	// adds the static entities it finds in view.
	FirstPass []Entity
	Entities  []Entity
	Alpha     []Entity

	// ViewModel is the weapon in the player's hand; without a model there is
	// none to draw.
	ViewModel Entity
}

// Add puts a copy of ent on the list of its pass, unless the list is full.
func (s *Scene) Add(ent *Entity) {
	list := &s.Entities
	if ent.Model.Type == model.TypeSprite {
		list = &s.Alpha
	} else if ent.Model.Hint == model.HintPlayer || ent.Model.Hint == model.HintEyes {
		list = &s.FirstPass
		ent.Flags |= FlagNoShadow
	}

	if len(*list) < cap(*list) {
		*list = append(*list, *ent)
	}
}

// Trail is the kind of particle trail a moving entity leaves behind.
type Trail int

// The kinds of trail.
const (
	TrailRocket Trail = iota
	TrailGrenade
	TrailAltRocket
	TrailBlood
	TrailBigBlood
	TrailTracer1
	TrailTracer2
	TrailVoor
)
