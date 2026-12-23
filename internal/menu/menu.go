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

package menu

import (
	"fmt"

	"github.com/classicq/classicq/internal/browser"
	"github.com/classicq/classicq/internal/client"
	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/input"
	"github.com/classicq/classicq/internal/render"
	"github.com/classicq/classicq/internal/sound"
)

// Host is what the menu asks of the layers above it.
type Host interface {
	// Quit ends the program.
	Quit()
	// HideConsole takes the console off the screen at once.
	HideConsole()
}

// Menu is the menu: its screens with their cursors and pictures.
type Menu struct {
	host     Host
	renderer *render.Renderer
	mixer    *sound.Mixer
	browser  *browser.Browser

	state      menuState
	topMenu    menuState // set if a submenu was entered via a menu_* command
	enterSound bool      // play after drawing a frame, so caching won't disrupt the sound

	width   int
	height  int
	yOffset int

	multiplayerPage *page
	optionsPage     *page
	fpsPage         *page
	useMouseItem    *item

	mainCursor        int
	optionsFullscreen int
	keysCursor        int
	bindGrab          bool
	teamCommsCursor   int
	teamCommsGrab     bool
	helpPage          int
	quitPrevState     menuState
	wasInMenus        bool

	videoType         uint
	videoWindowCursor uint
	videoWindowBegin  uint

	setupCursor    int
	setupName      string // char[16]
	setupTeam      string
	setupNameShort string
	setupTop       int
	setupBottom    int

	plaquePic         *render.Picture
	mainTitlePic      *render.Picture
	mainMenuPic       *render.Picture
	dotPics           [6]*render.Picture
	optionsTitlePic   *render.Picture
	customizeTitlePic *render.Picture
	videoTitlePic     *render.Picture
	helpPics          [numHelpPages]*render.Picture
	singleTitlePic    *render.Picture
	singleMenuPic     *render.Picture
	multiTitlePic     *render.Picture
	bigBoxPic         *render.Picture
	playerPic         *render.Picture

	demoDir        string
	demoDirInit    bool
	demoPrev       string
	demoCursor     int
	demoBase       int
	demoSort       demoSortType
	demoReverse    bool
	lastDemoName   string
	lastDemoIndex  int
	lastDemoLength int
	lastDemoTime   float32
	demoCount      int
	demoList       [maxDemoFiles]*dirEntry
	demoData       [maxDemoFiles]dirEntry
}

// New returns a menu that draws through r, plays its sounds on mixer and
// opens b from the multiplayer screen. What it needs from above goes through
// host.
func New(host Host, r *render.Renderer, mixer *sound.Mixer, b *browser.Browser) *Menu {
	m := &Menu{
		host:              host,
		renderer:          r,
		mixer:             mixer,
		browser:           b,
		width:             320,
		height:            240,
		optionsFullscreen: 2,
	}
	m.buildPages()

	return m
}

type menuState int

const (
	stateNone menuState = iota
	stateMain
	stateSinglePlayer
	stateMultiplayer
	stateSetup
	stateOptions
	stateVideo
	stateKeys
	stateHelp
	stateQuit
	stateFPS
	stateDemos
	stateTeamComms
)

var scaleMenu = cvar.Var{Name: "scr_scaleMenu", Default: "0"}

var centerMenu = cvar.Var{Name: "scr_centerMenu", Default: "1"}

// Register registers the variables and the commands of the menu.
func (m *Menu) Register() {
	cvar.SetGroup(cvar.GroupScreen)
	cvar.Register(&centerMenu)
	cvar.Register(&scaleMenu)

	cvar.ResetGroup()

	cmd.AddCommand("togglemenu", m.Toggle)

	cmd.AddCommand("menu_main", m.mainCommand)
	cmd.AddCommand("menu_multiplayer", m.multiplayerCommand)
	cmd.AddCommand("menu_setup", m.setupCommand)
	cmd.AddCommand("menu_demos", m.demosCommand)
	cmd.AddCommand("menu_options", m.optionsCommand)
	cmd.AddCommand("menu_keys", m.keysCommand)
	cmd.AddCommand("menu_fps", m.fpsCommand)
	cmd.AddCommand("menu_video", m.videoCommand)
	cmd.AddCommand("help", m.helpCommand)
	cmd.AddCommand("menu_help", m.helpCommand)
	cmd.AddCommand("menu_quit", m.AskQuit)
}

// buildPages makes the pages of the options, fps and multiplayer screens.
func (m *Menu) buildPages() {
	m.useMouseItem = entry("Use mouse", toggle{cvar: &render.GrabWindowedMouse})

	m.optionsPage = newPage(true, stateMain,
		entry("Customize controls", button{m.keysCommand}),
		entry("Customize teamplay", button{m.teamCommsCommand}),
		entry("Go to console", button{m.goToConsole}),
		spacer(),
		entry("Reset to defaults", button{resetToDefaults}),
		&item{label: "Save configuration", white: true, control: button{saveConfiguration}},
		spacer(),
		entry("Sound volume", slider{&sound.Volume, 0, 0.5, 0.05}),
		spacer(),
		entry("Invert mouse", sign{&input.MousePitch}),
		entry("Mouse speed", slider{&input.Sensitivity, 1, 11, 0.5}),
		spacer(),
		entry("In-game view size", slider{&client.ViewSize, 30, 100, 10}),
		entry("Gamma", slider{&client.Gamma, 0.5, 1, -0.05}),
		entry("Contrast", slider{&client.Contrast, 1, 2, 0.1}),
		entry("fps limit", preset{&client.MaxFPS, maxFPSPresets}),
		entry("CRT phosphor", toggle{cvar: &render.CRTPhosphor}),
		entry("CRT dot & bloom", toggle{cvar: &render.CRTDotBloom}),
		entry("Video modes", button{m.videoCommand}),
		m.useMouseItem,
	)

	m.fpsPage = newPage(true, stateOptions,
		entry("Explosions", choice{&render.ExplosionType, explosionTypeValues}),
		entry("Muzzleflashes", choice{&client.MuzzleFlash, muzzleFlashValues}),
		entry("Gib filter", toggle{cvar: &client.GibFilter}),
		entry("Dead body filter", choice{&client.DeadBodyFilter, deadBodyFilterValues}),
		entry("Rocket model", choice{&client.RocketToGrenade, rocketToGrenadeValues}),
		entry("Rocket trail", choice{&client.RocketTrail, rocketTrailValues}),
		entry("Rocket light", toggle{cvar: &client.RocketLight}),
		entry("Damage filter", toggle{cvar: &client.DamageShift, invert: true}),
		entry("Pickup flashes", toggle{cvar: &client.BonusFlash}),
		entry("Powerup glow", choice{&client.PowerupGlow, powerupGlowValues}),
		entry("Draw torches", toggle{cvar: &render.DrawFlame}),
		entry("Fast sky", toggle{cvar: &render.FastSky}),
		entry("Fast lights", sign{&render.FlashBlend}),
		spacer(),
		&item{label: "Fast mode", white: true, control: button{fpsFastMode}},
		&item{label: "High quality", white: true, control: button{fpsHighQuality}},
	)

	m.multiplayerPage = newPage(false, stateMain,
		entry("Server Browser", button{m.openBrowser}),
		entry("Player Setup", button{m.setupCommand}),
		entry("Demos", button{m.demosCommand}),
	)
}

// LoadPictures loads the pictures of the menu. The host calls it when the
// display opens.
func (m *Menu) LoadPictures() {
	var i uint
	var buf string

	m.plaquePic = m.renderer.LoadPicture("gfx/qplaque.lmp", render.DummyFallback)
	m.mainTitlePic = m.renderer.LoadPicture("gfx/ttl_main.lmp", render.DummyFallback)
	m.mainMenuPic = m.renderer.LoadPicture("gfx/mainmenu.lmp", render.DummyFallback)

	for i = 0; i < 6; i++ {
		buf = fmt.Sprintf("gfx/menudot%d.lmp", i+1)
		m.dotPics[i] = m.renderer.LoadPicture(buf, render.DummyFallback)
	}

	m.optionsTitlePic = m.renderer.LoadPicture("gfx/p_option.lmp", render.DummyFallback)

	m.customizeTitlePic = m.renderer.LoadPicture("gfx/ttl_cstm.lmp", render.DummyFallback)

	m.videoTitlePic = m.renderer.LoadPicture("gfx/vidmodes.lmp", render.DummyFallback)

	for i = 0; i < numHelpPages; i++ {
		buf = fmt.Sprintf("gfx/help%d.lmp", i)
		m.helpPics[i] = m.renderer.LoadPicture(buf, render.DummyFallback)
	}

	m.singleTitlePic = m.renderer.LoadPicture("gfx/ttl_sgl.lmp", render.DummyFallback)

	m.singleMenuPic = m.renderer.LoadPicture("gfx/sp_menu.lmp", render.DummyFallback)

	m.multiTitlePic = m.renderer.LoadPicture("gfx/p_multi.lmp", render.DummyFallback)

	m.bigBoxPic = m.renderer.LoadPicture("gfx/bigbox.lmp", render.DummyFallback)

	m.playerPic = m.renderer.LoadPicture("gfx/menuplyr.lmp", render.DummyFallback)
}

// FreePictures frees what LoadPictures loaded.
func (m *Menu) FreePictures() {
	var i uint

	m.renderer.FreePicture(m.playerPic)

	m.renderer.FreePicture(m.bigBoxPic)

	m.renderer.FreePicture(m.multiTitlePic)

	m.renderer.FreePicture(m.singleMenuPic)

	m.renderer.FreePicture(m.singleTitlePic)

	for i = 0; i < numHelpPages; i++ {
		m.renderer.FreePicture(m.helpPics[i])
	}

	m.renderer.FreePicture(m.videoTitlePic)

	m.renderer.FreePicture(m.customizeTitlePic)

	m.renderer.FreePicture(m.optionsTitlePic)

	for i = 0; i < 6; i++ {
		m.renderer.FreePicture(m.dotPics[i])
	}

	m.renderer.FreePicture(m.mainMenuPic)
	m.renderer.FreePicture(m.mainTitlePic)
	m.renderer.FreePicture(m.plaquePic)
}

// Visible reports whether a menu is up and has the keys.
func (m *Menu) Visible() bool {
	return m.state != stateNone && input.KeyDest == input.DestMenu
}

// Draw draws the screen the menu is on. What goes behind it is up to the
// caller.
func (m *Menu) Draw() {
	var oldconwidth int
	var oldconheight int

	if !m.Visible() {
		return
	}

	if scaleMenu.Float() != 0 {
		oldconwidth = int(m.renderer.ConWidth)
		oldconheight = int(m.renderer.ConHeight)

		if float64(m.renderer.ConWidth)/320 > float64(m.renderer.ConHeight)/200 {
			m.width = int(float64(m.renderer.ConWidth) * (200.0 / float64(m.renderer.ConHeight)))
			m.height = 200
		} else {
			m.width = 320
			m.height = int(float64(m.renderer.ConHeight) * (320.0 / float64(m.renderer.ConWidth)))
		}

		m.renderer.ConWidth = uint32(m.width)
		m.renderer.ConHeight = uint32(m.height)
	} else {
		m.width = int(m.renderer.ConWidth)
		m.height = int(m.renderer.ConHeight)
	}

	if centerMenu.Float() != 0 {
		m.yOffset = (m.height-200)/2 - 16
	} else {
		m.yOffset = -16
	}

	switch m.state {
	case stateNone:

	case stateMain:
		m.drawMain()

	case stateSinglePlayer:
		m.drawSinglePlayer()

	case stateMultiplayer:
		m.drawMultiplayer()

	case stateSetup:
		m.drawSetup()

	case stateOptions:
		m.drawOptions()

	case stateKeys:
		m.drawKeys()

	case stateTeamComms:
		m.drawTeamComms()

	case stateFPS:
		m.drawFPS()

	case stateVideo:
		m.drawVideo()

	case stateHelp:
		m.drawHelp()

	case stateQuit:
		m.drawQuit()

	case stateDemos:
		m.drawDemos()
	}

	if scaleMenu.Float() != 0 {
		m.renderer.ConWidth = uint32(oldconwidth)
		m.renderer.ConHeight = uint32(oldconheight)
	}

	if m.enterSound {
		m.mixer.StartLocal("misc/menu2.wav")
		m.enterSound = false
	}
}

// Key handles a key press while the menu has the keys.
func (m *Menu) Key(key input.Key) {
	switch m.state {
	case stateNone:
		return

	case stateMain:
		m.mainKey(key)
		return

	case stateSinglePlayer:
		m.singlePlayerKey(key)
		return

	case stateMultiplayer:
		m.pageKey(m.multiplayerPage, key)
		return

	case stateSetup:
		m.setupKey(key)
		return

	case stateOptions:
		m.pageKey(m.optionsPage, key)
		return

	case stateKeys:
		m.keysKey(key)
		return

	case stateTeamComms:
		m.teamCommsKey(key)
		return

	case stateFPS:
		m.pageKey(m.fpsPage, key)
		return

	case stateVideo:
		m.videoKey(key)
		return

	case stateHelp:
		m.helpKey(key)
		return

	case stateQuit:
		m.quitKey(key)
		return

	case stateDemos:
		m.demosKey(key)
	}
}

// Toggle opens the main menu. From another screen of the menu it goes back
// to the main one, and on the main one it closes the menu.
func (m *Menu) Toggle() {
	m.enterSound = true

	if input.KeyDest == input.DestMenu {
		if m.state != stateMain {
			m.mainCommand()
			return
		}
		input.KeyDest = input.DestGame
		m.state = stateNone
		m.renderer.SetMouseGrab(1)
		return
	} else {
		m.renderer.SetMouseGrab(0)
		m.mainCommand()
	}
}

func (m *Menu) enter(state menuState) {
	if input.KeyDest != input.DestMenu {
		m.topMenu = state
		console.ClearNotify()
		m.host.HideConsole()
	} else {
		m.topMenu = stateNone
	}

	input.KeyDest = input.DestMenu
	m.state = state
	m.enterSound = true
}

func (m *Menu) leave(parent menuState) {
	if m.topMenu == m.state {
		m.state = stateNone
		input.KeyDest = input.DestGame
		m.renderer.SetMouseGrab(1)
	} else {
		m.state = parent
		m.enterSound = true
	}
}

func (m *Menu) drawCharacter(cx, line int, num int) {
	m.renderer.DrawCharacter(cx+((m.width-320)>>1), line+m.yOffset, byte(num))
}

func (m *Menu) print(cx, cy int, str string) {
	m.renderer.DrawAltString(cx+((m.width-320)>>1), cy+m.yOffset, str)
}

func (m *Menu) printWhite(cx, cy int, str string) {
	m.renderer.DrawString(cx+((m.width-320)>>1), cy+m.yOffset, str)
}

func (m *Menu) drawPic(pic *render.Picture, x, y int, width, height int) {
	m.renderer.DrawPicture(pic, x+((m.width-320)>>1), y+m.yOffset, width, height)
}

func (m *Menu) fill(x, y int, width, height int, color int) {
	m.renderer.Fill(x+((m.width-320)>>1), y+m.yOffset, width, height, color)
}

func (m *Menu) drawTextBox(x, y int, width, lines int) {
	m.renderer.DrawTextBox(x+((m.width-320)>>1), y+m.yOffset, width, lines)
}
