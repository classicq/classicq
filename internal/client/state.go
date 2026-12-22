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

package client

import (
	"bufio"
	"os"
	"time"

	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/netchan"
	"github.com/classicq/classicq/internal/pmove"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/render"
	"github.com/classicq/classicq/internal/sound"
	"github.com/classicq/classicq/internal/sys"
)

const maxProjectiles = 32

// PlayerState is the information needed by a player entity
// to do move prediction and to generate a drawable entity
type PlayerState struct {
	MessageNum int // all players won't be updated each frame

	stateTime float64          // not the same as the packet time, because player commands come asyncronously
	command   protocol.UserCmd // last command for prediction

	Origin     qmath.Vec3
	viewAngles qmath.Vec3 // only for demos, not from server
	Velocity   qmath.Vec3

	weaponFrame int

	ModelIndex int
	Frame      int
	skinNum    int
	effects    int

	flags int // dead, gib, etc

	moveType      pmove.Type
	waterJumpTime float32
	onGround      bool
	jumpHeld      bool
	jumpMsec      int // fix bunny-hop flickering
}

// MaxScoreboardName is the length a player name is cut to.
const MaxScoreboardName = 16

// Player is one slot of the scoreboard.
type Player struct {
	userID int

	// scoreboard information
	Name       string
	EnterTime  float32
	Frags      int
	Ping       int
	PacketLoss byte
	Spectator  byte

	// skin information
	render.PlayerSkin
	RealTopColor    byte
	RealBottomColor byte

	ignored bool // for ignore

	stats [protocol.MaxStats]int

	userInfo protocol.Info
	Team     string
}

type projectileLerp struct {
	interpolate bool
	origin      qmath.Vec3
	oldIndex    int
}

// Frame is what the client knows about one packet sequence: the command it
// sent and the update the server answered with.
type Frame struct {
	// generated on client side
	cmd           protocol.UserCmd // cmd that generated the frame
	sentTime      float64          // time cmd was sent off
	deltaSequence int              // sequence number to delta from, -1 = full update

	// received from server
	receivedTime   float64                          // time message was received, or -1
	Players        [protocol.MaxClients]PlayerState // message received that reflects performing the usercmd
	packetEntities protocol.PacketEntities
	invalid        bool // true if the packetEntities delta was invalid
}

type entity struct {
	baseline    protocol.EntityState
	current     protocol.EntityState
	lerpOrigin  qmath.Vec3
	trailOrigin qmath.Vec3
	flags       int
	oldOrigin   qmath.Vec3
	oldAngles   qmath.Vec3
	oldFrame    int
	sequence    int
	oldSequence int
	startLerp   float64
	deltaLerp   float64
	frameTime   float64
}

const entityTrailDrawn = 1

type colorShift struct {
	destColor [3]int
	percent   int // 0-256
}

const (
	shiftContents = 0
	shiftDamage   = 1
	shiftBonus    = 2
	shiftPowerup  = 3
	numShifts     = 4
)

type staticEntity struct {
	next   *staticEntity
	entity render.Entity
}

// State is how far the connection has got.
type State int

const (
	Disconnected State = iota // full screen console with no connection
	demoStart                 // starting up a demo
	Connected                 // netchan_t established, waiting for svc_serverdata
	onServer                  // processing data lists, donwloading, etc
	Active                    // everything is in, so frames can be rendered
)

type downloadType int // download type

const (
	downloadNone downloadType = iota
	downloadModel
	downloadSound
	downloadSingle
)

// Session is what lasts through any number of connections: the connection
// itself, the clocks, the download and the demo in progress.
type Session struct {
	// connection information
	State State

	FrameCount     int     // incremented every frame, never reset
	RealTime       float64 // scaled by demoSpeed
	DemoTime       float64 // scaled by demoSpeed, reset when starting a demo
	demoTimeOffset float64 // demotime-demotimeoffset=gametime
	TrueFrameTime  float64 // time since last frame
	FrameTime      float64 // time since last frame, scaled by demoSpeed
	FrameDev       float64

	// Let's clear the air with unpolluted, although more, time variables
	firstDemoStamp float64 // the first timestamp present in the demo file. -1 before the first frame has been parsed.
	actualDemoTime float64 // the time in the demo we have most recently read from. 0 is the first frame of the demo.

	// network stuff
	NetChan    netchan.Chan
	serverName string // name of server from original connect
	serverAddr sys.Addr

	Conn *Conn

	// private userinfo for sending to masterless servers
	UserInfo protocol.Info

	// on a local server these may differ from com_gamedirfile and com_gamedir
	GameDirFile string
	gameDir     string

	Download          *os.File // file transfer from server
	downloadTempName  string
	DownloadName      string
	downloadNumber    int
	downloadType      downloadType
	DownloadPercent   int
	DownloadRate      int // KB/s, average since downloadstarttime
	downloadStartTime float64

	// demo recording info must be here, because record is started before
	// entering a map (and clearing Game)
	demoRecording   bool
	DemoPlayback    bool
	timeDemo        bool
	demoMessageData [protocol.MaxMsgLen * 2]byte
	demoMessage     protocol.Buffer

	latency float32 // rolling average

	mvdPlayback bool // playing mvd
	lastTo      int
	lastType    int
	findTrack   bool

	Extensions        uint32
	extensions2       uint32
	mvdExtensions     uint32
	extensionsQueried bool
}

// flags of Game.Paused
const (
	pausedServer = 1
	pausedDemo   = 2
)

// Game is what the client knows about the level being played. It is wiped at
// every server signon.
type Game struct {
	serverCount int // server identification for prespawns

	ServerInfo protocol.Info

	// some important serverinfo keys are mirrored here:
	deathmatch   int
	Teamplay     int
	GameType     protocol.GameType
	TeamFortress bool // true if gamedir is "fortress"
	fpd          int  // FAQ proxy flags
	zExt         int  // ZQuake protocol extensions flags
	maxFPS       float32

	ParseCount       int // server message counter
	oldParseCount    int
	ValidSequence    int // this is the sequence number of the last good packetentity_t we got. If this is 0, we can't render a frame yet
	oldValidSequence int

	Spectator int

	LastPingRequest float64 // while showing scoreboard

	Frames [protocol.UpdateBackup]Frame

	// information for local display
	Stats        [protocol.MaxStats]int // health, etc
	ItemGetTime  [32]float32            // game time of acquiring item, for blinking
	FaceAnimTime float32                // use anim frame if the game time < this

	colorShifts [numShifts]colorShift // color shifts for damage, powerups and content types

	// the client maintains its own idea of view angles, which are
	// sent to the server each frame. And only reset at level change
	// and teleport times
	viewAngles qmath.Vec3

	// the client simulates or interpolates movement to get these values
	Time            float64 // this is the time value that the client is rendering at. always <= realtime
	ServerTime      float64
	ServerTimeWorks bool
	GameTime        float64
	simOrigin       qmath.Vec3
	SimVelocity     qmath.Vec3
	simAngles       qmath.Vec3

	// pitch drifting vars

	onGround bool
	crouch   float32 // local amount for smoothing stepups

	Paused int // a combination of pausedServer and pausedDemo flags

	idealPunchAngle float32 // temporary view kick from weapon firing
	punchAngle      float32 // drifts towards idealPunchAngle
	rollAngle       float32 // smooth out rollangle changes when strafing

	Intermission      int // don't change view angle, full screen, etc
	CompletedTime     int // latched from time at intermission start
	SoloCompletedTime int // to draw on intermission screen

	// information that is static for the entire time connected to a server
	ModelNames [protocol.MaxModels]string
	soundNames [protocol.MaxSounds]string
	Models     [protocol.MaxModels]*model.Model
	sounds     [protocol.MaxSounds]*sound.Effect

	LevelName     string // for display on solo scoreboard
	PlayerNum     int
	viewPlayerNum int // either playernum or spec_track (in chase camera mode)

	// refresh related state
	WorldModel  *model.Model // the model of entity 0
	firstStatic *staticEntity
	lastStatic  *staticEntity

	cdTrack int // cd audio

	viewEntity entity // weapon model

	// all player information
	Players [protocol.MaxClients]Player

	// sprint buffer
	printLevel int
	printBuf   string

	// localized movement vars
	entGravity    float32
	maxSpeed      float32
	bunnySpeedCap float32

	waterLevel int

	whenSaid     [10]float64 // For floodprots
	whenSaidHead int         // Head value for floodprots

	Standby   bool
	Countdown bool

	fullbrightSkins float32
	trueLightning   float32
	minLight        int
	waterVis        bool
	allowLumas      bool

	projectileLerps [maxProjectiles]projectileLerp

	protoVersion int

	weaponModels [8]int
}

// Client is the game as this program sees it: the connection, what the
// server last said and what is made of that for the screen.
type Client struct {
	// the host and what it owns
	host     Host
	renderer *render.Renderer
	mixer    *sound.Mixer
	mouse    *input.Mouse

	// the connection
	Session Session

	// frame
	MovementKey       int
	skipFrame         bool // used in demo playback
	FPSCount          int
	VideoInitialized  bool
	extraTime         float64
	allowRemoteCmd    bool
	imitatedClientNum int
	imitatedOSNum     int
	ServerActive      bool
	// sb_updates counts the frames the status bar was drawn in since it last
	// changed; past the number of video pages it is left alone.
	StatusBarUpdates int

	// player input
	PreselectedWeapon      int
	ForwardButton          Button
	BackButton             Button
	MoveLeftButton         Button
	MoveRightButton        Button
	UseButton              Button
	JumpButton             Button
	AttackButton           Button
	UpButton               Button
	DownButton             Button
	impulse                int
	otherImpulse           int
	idleWeaponList         [8]byte
	attackOutgoingSequence uint
	extraMsec              float64

	// movement prediction
	crouchOldOrigin qmath.Vec3
	crouchOldZ      float32
	crouchExtra     float32
	crouchSpeed     float32
	lerpLastSeq     int
	lerpTimes       [3]float64
	lerpOrigin      [3]qmath.Vec3
	lerpOff         [2]bool
	lerpOffNext     bool
	lerpLatency     float64

	// the spectator camera
	desiredPosition qmath.Vec3 // where the camera wants to be
	camLocked       bool
	oldButtons      int
	camLastViewTime float64
	SpecTrack       int // player# of who we are tracking
	AutoCam         int
	idealTrack      int
	lastLock        float32
	camLastLockTime float32

	// packet being read
	netFrom    sys.Addr
	netMessage protocol.Buffer

	// server messages and downloads
	oldParseCountMod      int
	parseCountMod         int
	parseCountTime        float64
	chunkedDownloadNumber int // bumped per file header, never reset
	chunkedSize           int
	chunkedReceivedBytes  int
	chunkedFirstBlock     int
	chunkedBlockCycle     int
	chunkedLastPushTime   float64
	uploadData            []byte
	uploadPos             int
	uploadSize            int
	CenterString          string
	CenterTimeStart       float32 // for slow victory printing
	CenterTimeOff         float32
	CenterLines           int

	// entities
	modelNames            [numKnownModels]string
	ModelIndices          [numKnownModels]int // model numbers, typed as the enum in C
	numProjectiles        int
	numOldProjectiles     int
	projectilesParseCount int
	mvdFixAngle           int
	mvdInterpolateOld     float32

	// temporary entities
	playerBeamEnd  qmath.Vec3
	explosionsHead explosion
	freeExplosions *explosion // the free ones, linked
	explosionModel *model.Model
	bolt1Model     *model.Model
	bolt2Model     *model.Model
	bolt3Model     *model.Model
	sfxWizHit      *sound.Effect
	sfxKnightHit   *sound.Effect
	sfxTink1       *sound.Effect
	sfxRic1        *sound.Effect
	sfxRic2        *sound.Effect
	sfxRic3        *sound.Effect
	sfxExplosion   *sound.Effect

	// view
	damageTime  float32
	damageRoll  float32
	damagePitch float32
	shiftEmpty  colorShift
	Blend       [4]float32 // rgba 0.0 - 1.0
	oldGamma    float32
	oldContrast float32
	// gfx/rgbmap: a palette, then a bit count, box counts and the colours of
	// each box
	rgbMapCounts  []byte
	rgbMapOffsets []uint32
	rgbMapColors  []byte
	bobTime       float64
	bob           float32
	prevBlend     [4]float32
	oldHWBlend    float32
	haveLastRamps bool
	// The player's clipping box goes from (-16 -16 -24) to (16 16 32) from
	// the entity origin, so any view position inside that will be valid
	viewFrame   *Frame
	viewMessage *PlayerState
	basePalette []byte
	colormap    []byte

	// demo playback and recording
	oldDemoTime        float32
	nextDemoTime       float32
	timeDemoLastFrame  float32 // to meter out one message a frame
	timeDemoStartFrame int     // frame count at start
	timeDemoStartTime  float32 // realtime at second frame of timedemo
	recordFile         *os.File
	playbackRecordTime float32
	demoCache          protocol.Buffer
	demoCacheAvailable bool
	playbackFile       *os.File
	demoScratch        [userCmdSize]byte // a local array would escape through the file
	demoPrevTime       float32
	demoName           string
	autoRecording      bool
	tempDemoReady      bool
	demoAutoMatchName  string
	autoStartTime      float32
	DemoStartTime      float64

	// demo capture
	capturing       bool
	movieFirstFrame bool
	movieStartTime  float64
	movieLen        float64
	movieFrameCount int
	imageExt        string // 3 chars
	movieStartDate  time.Time

	// teamplay
	suppress              bool
	teamVars              teamVars
	macroBuf              string
	nearbyFrameCount      int
	ourLastPlayerNum      int
	TeamTopColor          int
	TeamBottomColor       int
	EnemyTopColor         int
	EnemyBottomColor      int
	locations             *location
	locationNameRecursive bool

	// teamplay items and triggers
	msgTriggers     *msgTrigger
	lastMap         string
	pickupFlags     int
	tookFlags       int
	pointFlags      int
	lastWeaponModel *model.Model
	filterStrings   [8]string
	numFilters      int

	// match tools
	matchInfo          matchInfo
	matchState         matchState
	matchTempDir       string
	AutoShotCountdown  int
	AutoMatchName      string
	mapGroups          *mapGroup
	lastSystemMapGroup *mapGroup
	mapGroupsInit      bool

	// match log
	logFile          *os.File
	logWriter        *bufio.Writer // stdio buffering
	logFilename      string
	autoLogging      bool
	logAutoMatchName string
	tempLogReady     bool
	logAutoStartTime float32

	// frag messages
	numWeaponClasses int
	fragMsgIndexes   [26]int
	flagDropped      bool
	flagTouched      bool
	flagCaptured     bool
	statsLastGameDir string

	// ignore lists
	ignoreTeamList [maxTeamIgnoreList]string // 16 chars each
	floodList      [floodListSize]floodEntry
	floodIndex     int
	// C pushes each name at the head of a list, so the replay runs newest first
	ignoredNames []string

	// f_ replies and file checks
	rulesetReplyTime float32
	modReplyTime     float32
	versionReplyTime float32
	skinsReplyTime   float32
	serverReplyTime  float32
	fileWarnTime     float32
	fileChecks       [numCheckedFiles]fileCheck

	ruleset *ruleset

	// The large tables come last, so that what the frame reads most sits at
	// small offsets.

	// Scene is what the client has the renderer draw, filled in place from
	// frame to frame.
	Scene render.Scene
	// The client's one movement state: prediction, the chase camera and the
	// line traces all run on it.
	moveState        pmove.State
	predictedPlayers [protocol.MaxClients]predictedPlayer
	oldPlayerStates  [protocol.MaxClients]PlayerState
	projectiles      [maxProjectiles]projectile
	oldProjectiles   [maxProjectiles]projectile
	beams            [maxBeams]beam
	explosions       [maxExplosions]explosion
	netMessageBuffer [protocol.MaxMsgLen * 2]byte
	PacketLatency    [netTimings]int
	chunkedReceived  [maxChunks]int
	Ramps            [3][256]uint16
	lastRamps        [3][256]uint16
	modelItems       [protocol.MaxModels]*item
	weaponClasses    [maxWeaponClasses]weaponClass
	fragFile         fragFile
	fragStats        [protocol.MaxClients]fragStats

	// the game, wiped at every server signon, and its entities
	Game     Game
	entities [maxEntities]entity
}

// Setup hands the client what the host owns and puts the state that does
// not start at zero in place. It comes before any other call.
func (c *Client) Setup(host Host, renderer *render.Renderer, mixer *sound.Mixer, mouse *input.Mouse) {
	c.host = host
	c.renderer = renderer
	c.mixer = mixer
	c.mouse = mouse

	c.crouchSpeed = 100
	c.lerpLatency = 0.01
	c.shiftEmpty = colorShift{destColor: [3]int{130, 80, 50}}
	c.nearbyFrameCount = -1
	c.ourLastPlayerNum = -1
	c.TeamTopColor = -1
	c.EnemyTopColor = -1
	c.pickupFlags = defaultPickupFlags
	c.tookFlags = defaultTookFlags
	c.pointFlags = defaultPointFlags
	c.allowRemoteCmd = true
	c.extraTime = 0.001
	c.ruleset = &rulesetDefault
}

// Host is what the client asks of the layers above it.
type Host interface {
	// Quit ends the program, after a question from the menu when the user
	// wants one.
	Quit()
	// Screenshot writes the frame on the screen to the named file.
	Screenshot(name string) int
}

// MapName is the mapname variable: the map being played, without directory
// or extension.
var MapName = cvar.Var{Name: "mapname", Default: "", Flags: cvar.ROM}

const maxEntities = 2048

const (
	netTimings     = 256
	netTimingsMask = 255
)

type knownModel int

// The models the client treats specially, as indexes of ModelIndices.
const (
	modelSpike knownModel = iota
	ModelPlayer
	modelFlag
	modelTFFlag
	modelTFStan
	modelExplod1
	modelExplod2
	ModelHPlayer
	modelGib1
	modelGib2
	modelGib3
	modelRocket
	modelGrenade
	modelBubble
	modelVAxe
	modelVBio
	modelVGrap
	modelVKnife
	modelVKnife2
	modelVMedi
	modelVSpan
	numKnownModels
)

// The modes of the spectator camera, the values of AutoCam.
const (
	CamNone  = 0
	CamTrack = 1
)
