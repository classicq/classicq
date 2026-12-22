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

// client.h

const MAX_PROJECTILES = 32

// player_state_t is the information needed by a player entity
// to do move prediction and to generate a drawable entity
type player_state_t struct {
	Messagenum int // all players won't be updated each frame

	state_time float64          // not the same as the packet time, because player commands come asyncronously
	command    protocol.UserCmd // last command for prediction

	Origin     qmath.Vec3
	viewangles qmath.Vec3 // only for demos, not from server
	Velocity   qmath.Vec3

	weaponframe int

	Modelindex int
	Frame      int
	skinnum    int
	effects    int

	flags int // dead, gib, etc

	pm_type       int
	waterjumptime float32
	onground      bool
	jump_held     bool
	jump_msec     int // fix bunny-hop flickering
}

const MAX_SCOREBOARDNAME = 16

type Player_info_t struct {
	userid int

	// scoreboard information
	Name      string
	Entertime float32
	Frags     int
	Ping      int
	Pl        byte
	Spectator byte

	// skin information
	render.PlayerSkin
	Real_topcolor    byte
	Real_bottomcolor byte

	ignored bool // for ignore

	stats [protocol.MaxStats]int

	userinfo string
	Team     string
}

type interpolate_t struct {
	interpolate bool
	origin      qmath.Vec3
	oldindex    int
}

type frame_t struct {
	// generated on client side
	cmd            protocol.UserCmd // cmd that generated the frame
	senttime       float64          // time cmd was sent off
	delta_sequence int              // sequence number to delta from, -1 = full update

	// received from server
	receivedtime    float64                             // time message was received, or -1
	Playerstate     [protocol.MaxClients]player_state_t // message received that reflects performing the usercmd
	packet_entities protocol.PacketEntities
	invalid         bool // true if the packet_entities delta was invalid
}

type centity_t struct {
	baseline     protocol.EntityState
	current      protocol.EntityState
	lerp_origin  qmath.Vec3
	trail_origin qmath.Vec3
	flags        int
	old_origin   qmath.Vec3
	old_angles   qmath.Vec3
	oldframe     int
	sequence     int
	oldsequence  int
	startlerp    float64
	deltalerp    float64
	frametime    float64
}

const CENT_TRAILDRAWN = 1

type cshift_t struct {
	destcolor [3]int
	percent   int // 0-256
}

const (
	CSHIFT_CONTENTS = 0
	CSHIFT_DAMAGE   = 1
	CSHIFT_BONUS    = 2
	CSHIFT_POWERUP  = 3
	NUM_CSHIFTS     = 4
)

type static_entity struct {
	next *static_entity
	ent  render.Entity
}

const (
	MAX_DEMOS    = 8
	MAX_DEMONAME = 16
)

type Cactive_t int

const (
	Ca_disconnected Cactive_t = iota // full screen console with no connection
	ca_demostart                     // starting up a demo
	Ca_connected                     // netchan_t established, waiting for svc_serverdata
	ca_onserver                      // processing data lists, donwloading, etc
	Ca_active                        // everything is in, so frames can be rendered
)

type dltype_t int // download type

const (
	dl_none dltype_t = iota
	dl_model
	dl_sound
	dl_single
)

// the clientPersistent_t structure is persistent through an arbitrary number
// of server connections
type clientPersistent_t struct {
	// connection information
	State Cactive_t

	Framecount     int     // incremented every frame, never reset
	Realtime       float64 // scaled by cl_demospeed
	Demotime       float64 // scaled by cl_demospeed, reset when starting a demo
	demotimeoffset float64 // demotime-demotimeoffset=gametime
	Trueframetime  float64 // time since last frame
	Frametime      float64 // time since last frame, scaled by cl_demospeed
	Framedev       float64

	// Let's clear the air with unpolluted, although more, time variables
	realactualfirstdemotimestamp float64 // the first timestamp present in the demo file. -1 before the first frame has been parsed.
	realactualdemotime           float64 // the time in the demo we have most recently read from. 0 is the first frame of the demo.

	// network stuff
	Netchan    netchan.Chan
	servername string // name of server from original connect
	server_adr sys.Addr

	Netqw *NetQW

	// private userinfo for sending to masterless servers
	Userinfo string

	// on a local server these may differ from com_gamedirfile and com_gamedir
	Gamedirfile string
	gamedir     string

	Download          *os.File // file transfer from server
	downloadtempname  string
	Downloadname      string
	downloadnumber    int
	downloadtype      dltype_t
	Downloadpercent   int
	Downloadrate      int // KB/s, average since downloadstarttime
	downloadstarttime float64

	// demo recording info must be here, because record is started before
	// entering a map (and clearing clientState_t)
	demorecording    bool
	Demoplayback     bool
	timedemo         bool
	demomessage_data [protocol.MaxMsgLen * 2]byte
	demomessage      protocol.Buffer

	latency float32 // rolling average

	mvdplayback bool // playing mvd
	lastto      int
	lasttype    int
	findtrack   bool

	Ftexsupported          uint32
	fte2supported          uint32
	mvdprotocolextensions1 uint32
	extensionsqueried      bool
}

// cl.paused flags
const (
	PAUSED_SERVER = 1
	PAUSED_DEMO   = 2
)

// the clientState_t structure is wiped completely at every server signon
type clientState_t struct {
	servercount int // server identification for prespawns

	Serverinfo string

	// some important serverinfo keys are mirrored here:
	deathmatch   int
	Teamplay     int
	Gametype     int  // GAME_COOP or GAME_DEATHMATCH
	Teamfortress bool // true if gamedir is "fortress"
	fpd          int  // FAQ proxy flags
	z_ext        int  // ZQuake protocol extensions flags
	maxfps       float32

	Parsecount       int // server message counter
	oldparsecount    int
	Validsequence    int // this is the sequence number of the last good packetentity_t we got. If this is 0, we can't render a frame yet
	oldvalidsequence int

	Spectator int

	Last_ping_request float64 // while showing scoreboard

	// sentcmds[cl.netchan.outgoing_sequence & UPDATE_MASK] = cmd
	Frames [protocol.UpdateBackup]frame_t

	// information for local display
	Stats        [protocol.MaxStats]int // health, etc
	Item_gettime [32]float32            // cl.time of acquiring item, for blinking
	Faceanimtime float32                // use anim frame if cl.time < this

	cshifts [NUM_CSHIFTS]cshift_t // color shifts for damage, powerups and content types

	// the client maintains its own idea of view angles, which are
	// sent to the server each frame. And only reset at level change
	// and teleport times
	viewangles qmath.Vec3

	// the client simulates or interpolates movement to get these values
	Time             float64 // this is the time value that the client is rendering at. always <= realtime
	Servertime       float64
	Servertime_works bool
	Gametime         float64
	simorg           qmath.Vec3
	Simvel           qmath.Vec3
	simangles        qmath.Vec3

	// pitch drifting vars

	onground bool
	crouch   float32 // local amount for smoothing stepups

	Paused int // a combination of PAUSED_SERVER and PAUSED_DEMO flags

	ideal_punchangle float32 // temporary view kick from weapon firing
	punchangle       float32 // drifts towards ideal_punchangle
	rollangle        float32 // smooth out rollangle changes when strafing

	Intermission        int // don't change view angle, full screen, etc
	Completed_time      int // latched from time at intermission start
	Solo_completed_time int // to draw on intermission screen

	// information that is static for the entire time connected to a server
	Model_name     [protocol.MaxModels]string
	sound_name     [protocol.MaxSounds]string
	Model_precache [protocol.MaxModels]*model.Model
	sound_precache [protocol.MaxSounds]*sound.Effect

	Levelname     string // for display on solo scoreboard
	Playernum     int
	viewplayernum int // either playernum or spec_track (in chase camera mode)

	// refresh related state
	Worldmodel   *model.Model // cl_entitites[0].model
	first_static *static_entity
	last_static  *static_entity

	cdtrack int // cd audio

	viewent centity_t // weapon model

	// all player information
	Players [protocol.MaxClients]Player_info_t

	// sprint buffer
	sprint_level int
	sprint_buf   string

	// localized movement vars
	entgravity    float32
	maxspeed      float32
	bunnyspeedcap float32

	waterlevel int

	whensaid     [10]float64 // For floodprots
	whensaidhead int         // Head value for floodprots

	Standby   bool
	Countdown bool

	fbskins       float32
	truelightning float32
	minlight      int
	watervis      bool
	allow_lumas   bool

	int_projectiles [MAX_PROJECTILES]interpolate_t

	protoversion int

	weapon_to_model_index [8]int
}

// Client is the game as this program sees it: the connection, what the
// server last said and what is made of that for the screen.
type Client struct {
	// the host and what it owns
	host     clientHost
	renderer *render.Renderer
	mixer    *sound.Mixer
	mouse    *input.Mouse

	// the connection
	Cls clientPersistent_t

	// frame
	Movementkey       int
	host_skipframe    bool // used in demo playback
	Fps_count         int
	Cl_vidinitialised bool
	cl_extratime      float64
	allowremotecmd    bool
	imitatedclientnum int
	imitatedosnum     int
	Com_serveractive  bool
	// sb_updates counts the frames the status bar was drawn in since it last
	// changed; past the number of video pages it is left alone.
	Sb_updates int

	// player input
	Cl_preselectedweapon     int
	In_forward               Kbutton_t
	In_back                  Kbutton_t
	In_moveleft              Kbutton_t
	In_moveright             Kbutton_t
	In_use                   Kbutton_t
	In_jump                  Kbutton_t
	In_attack                Kbutton_t
	In_up                    Kbutton_t
	In_down                  Kbutton_t
	in_impulse               int
	in_otherimpulse          int
	idleweaponlist           [8]byte
	attack_outgoing_sequence uint
	cl_extramsec             float64

	// movement prediction
	crouch_oldorigin   qmath.Vec3
	crouch_oldz        float32
	crouch_extracrouch float32
	crouch_crouchspeed float32
	lerp_last_seq      int
	lerp_times         [3]float64
	lerp_origin        [3]qmath.Vec3
	lerp_nolerp        [2]bool
	lerp_nolerp_next   bool
	lerp_latency       float64

	// the spectator camera
	desired_position qmath.Vec3 // where the camera wants to be
	cam_locked       bool
	oldbuttons       int
	cam_lastviewtime float64
	Spec_track       int // player# of who we are tracking
	Autocam          int
	ideal_track      int
	last_lock        float32
	cam_lastlocktime float32

	// packet being read
	cl_net_from    sys.Addr
	cl_net_message protocol.Buffer

	// server messages and downloads
	oldparsecountmod        int
	parsecountmod           int
	parsecounttime          float64
	chunked_download_number int // bumped per file header, never reset
	chunked_size            int
	chunked_received_bytes  int
	chunked_first_block     int
	chunked_block_cycle     int
	chunked_last_push_time  float64
	upload_data             []byte
	upload_pos              int
	upload_size             int
	Scr_centerstring        string
	Scr_centertime_start    float32 // for slow victory printing
	Scr_centertime_off      float32
	Scr_center_lines        int

	// entities
	cl_modelnames             [cl_num_modelindices]string
	Cl_modelindices           [cl_num_modelindices]int // model numbers, typed as the enum in C
	cl_num_projectiles        int
	cl_num_oldprojectiles     int
	cl_projectiles_parsecount int
	mvd_fixangle              int
	mvd_interpolate_old       float32

	// temporary entities
	playerbeam_end         qmath.Vec3
	cl_explosions_headnode explosion_t
	cl_free_explosions     *explosion_t // the free ones, linked
	cl_explo_mod           *model.Model
	cl_bolt1_mod           *model.Model
	cl_bolt2_mod           *model.Model
	cl_bolt3_mod           *model.Model
	cl_sfx_wizhit          *sound.Effect
	cl_sfx_knighthit       *sound.Effect
	cl_sfx_tink1           *sound.Effect
	cl_sfx_ric1            *sound.Effect
	cl_sfx_ric2            *sound.Effect
	cl_sfx_ric3            *sound.Effect
	cl_sfx_r_exp3          *sound.Effect

	// view
	v_dmg_time   float32
	v_dmg_roll   float32
	v_dmg_pitch  float32
	cshift_empty cshift_t
	V_blend      [4]float32 // rgba 0.0 - 1.0
	old_gamma    float32
	old_contrast float32
	// gfx/rgbmap: a palette, then a bit count, box counts and the colours of
	// each box
	rgbmapcounts      []byte
	rgbmapoffsets     []uint32
	rgbmapcolours     []byte
	v_bobtime         float64
	v_bob             float32
	v_prev_blend      [4]float32
	v_old_hwblend     float32
	v_have_last_ramps bool
	// The player's clipping box goes from (-16 -16 -24) to (16 16 32) from
	// the entity origin, so any view position inside that will be valid
	view_frame    *frame_t
	view_message  *player_state_t
	host_basepal  []byte
	host_colormap []byte

	// demo playback and recording
	olddemotime         float32
	nextdemotime        float32
	td_lastframe        float32 // to meter out one message a frame
	td_startframe       int     // cls.framecount at start
	td_starttime        float32 // realtime at second frame of timedemo
	recordfile          *os.File
	playback_recordtime float32
	democache           protocol.Buffer
	democache_available bool
	playbackfile        *os.File
	demo_prevtime       float32
	demoname            string
	autorecording       bool
	temp_demo_ready     bool
	demo_auto_matchname string // cl_screen.c has its own auto_matchname
	auto_starttime      float32
	Demostarttime       float64

	// demo capture
	movie_is_capturing bool
	movie_first_frame  bool
	movie_start_time   float64
	movie_len          float64
	movie_frame_count  int
	image_ext          string // 3 chars
	movie_start_date   time.Time

	// teamplay
	suppress                   bool
	vars                       tvars_t
	macro_buf                  string
	countnearby_lastframecount int
	ourlastplayernum           int
	Cl_teamtopcolor            int
	Cl_teambottomcolor         int
	Cl_enemytopcolor           int
	Cl_enemybottomcolor        int
	locdata                    *locdata_t
	tp_locationname_recursive  bool

	// teamplay items and triggers
	msg_triggers        *msg_trigger_t
	tp_last_map         string
	pkflags             int
	tookflags           int
	pointflags          int
	tp_last_weaponmodel *model.Model
	filter_strings      [8]string
	num_filters         int

	// match tools
	mt_matchinfo            matchinfo_t
	matchstate              mt_matchstate_t
	mt_tempdir              string
	Scr_autosshot_countdown int
	Auto_matchname          string
	mapgroups               *mapgroup_t
	last_system_mapgroup    *mapgroup_t
	mapgroups_init          bool

	// match log
	logfile            *os.File
	logwriter          *bufio.Writer // stdio buffering
	logfilename        string
	autologging        bool
	log_auto_matchname string
	temp_log_ready     bool
	log_auto_starttime float32

	// frag messages
	num_wclasses       int
	fragmsg1_indexes   [26]int
	flag_dropped       bool
	flag_touched       bool
	flag_captured      bool
	stats_last_gamedir string

	// ignore lists
	ignoreteamlist [MAX_TEAMIGNORELIST]string // 16 chars each
	floodlist      [FLOODLIST_SIZE]flood_t
	floodindex     int
	// C pushes each name at the head of a list, so the replay runs newest first
	ignored_names []string

	// f_ replies and file checks
	f_ruleset_reply_time float32
	f_mod_reply_time     float32
	f_version_reply_time float32
	f_skins_reply_time   float32
	f_server_reply_time  float32
	fmod_warn_time       float32
	fmod_checks          [CHECKEDFILESCOUNT]fileCheck

	ruleset           *ruleset_s
	registeredModules [qlib_nummodules]registeredModule_t

	// The large tables come last, so that what the frame reads most sits at
	// small offsets.

	// cl_scene is what the client has the renderer draw, filled in place from
	// frame to frame.
	Cl_scene render.Scene
	// The client's one movement state: prediction, the chase camera and the
	// line traces all run on it.
	cl_pmove              pmove.State
	predicted_players     [protocol.MaxClients]predicted_player
	oldplayerstates       [protocol.MaxClients]player_state_t
	cl_projectiles        [MAX_PROJECTILES]projectile_t
	cl_oldprojectiles     [MAX_PROJECTILES]projectile_t
	cl_beams              [MAX_BEAMS]beam_t
	cl_explosions         [MAX_EXPLOSIONS]explosion_t
	cl_net_message_buffer [protocol.MaxMsgLen * 2]byte
	Packet_latency        [NET_TIMINGS]int
	chunked_received      [FTEMAXBLOCKS]int
	Ramps                 [3][256]uint16
	v_last_ramps          [3][256]uint16
	model2item            [protocol.MaxModels]*item_t
	wclasses              [MAX_WEAPON_CLASSES]wclass_t
	fragdefs              fragdef_t
	fragstats             [protocol.MaxClients]fragstats_t

	// the game, wiped at every server signon, and its entities
	Cl          clientState_t
	cl_entities [CL_MAX_EDICTS]centity_t
}

// Setup hands the client what the host owns and puts the state that does
// not start at zero in place. It comes before any other call.
func (c *Client) Setup(host clientHost, renderer *render.Renderer, mixer *sound.Mixer, mouse *input.Mouse) {
	c.host = host
	c.renderer = renderer
	c.mixer = mixer
	c.mouse = mouse

	c.crouch_crouchspeed = 100
	c.lerp_latency = 0.01
	c.cshift_empty = cshift_t{destcolor: [3]int{130, 80, 50}}
	c.countnearby_lastframecount = -1
	c.ourlastplayernum = -1
	c.Cl_teamtopcolor = -1
	c.Cl_enemytopcolor = -1
	c.pkflags = default_pkflags
	c.tookflags = default_tookflags
	c.pointflags = default_pointflags
	c.allowremotecmd = true
	c.cl_extratime = 0.001
	c.ruleset = &ruleset_default
}

// clientHost is what the client asks of the layers above it.
type clientHost interface {
	// Quit ends the program, after a question from the menu when the user
	// wants one.
	Quit()
	// Screenshot writes the frame on the screen to the named file.
	Screenshot(name string) int
}

var Mapname = cvar.Var{Name: "mapname", Default: "", Flags: cvar.ROM}

const CL_MAX_EDICTS = 2048

// cl_parse.c
const (
	NET_TIMINGS     = 256
	NET_TIMINGSMASK = 255
)

// cl_ents.c
type cl_modelindex_t int

const (
	mi_spike cl_modelindex_t = iota
	Mi_player
	mi_flag
	mi_tf_flag
	mi_tf_stan
	mi_explod1
	mi_explod2
	Mi_h_player
	mi_gib1
	mi_gib2
	mi_gib3
	mi_rocket
	mi_grenade
	mi_bubble
	mi_vaxe
	mi_vbio
	mi_vgrap
	mi_vknife
	mi_vknife2
	mi_vmedi
	mi_vspan
	cl_num_modelindices
)

// cl_cam.c
const (
	CAM_NONE  = 0
	CAM_TRACK = 1
)

const (
	RSSHOT_WIDTH  = 320
	RSSHOT_HEIGHT = 200
)
