// Copyright (C) 2001-2002       A Nourai
// Copyright (C) 2007, 2010-2011 Mark Olsen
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
// See the included (GNU.txt) GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program; if not, write to the Free Software
// Foundation, Inc., 59 Temple Place - Suite 330, Boston, MA  02111-1307, USA.

package client

import (
	"runtime"

	"github.com/classicq/classicq/internal/sys"
)

// modules.c: registry of the optional image libraries. PNG comes from the
// standard library, so the registry only says what is available.

var QLIB_LIBRARY_EXTENSION = map[bool]string{true: ".dll", false: ".so"}[runtime.GOOS == "windows"]

type moduleID int

const (
	modulePNG moduleID = iota
	moduleJPEG
	numModules
)

type moduleShutdown func()

const QLIB_ERROR_MODULE_MISSING_PROC = -2

type registeredModule struct {
	id       moduleID
	loaded   bool
	shutdown moduleShutdown
}

func (c *Client) InitModules() {
	for i := moduleID(0); i < numModules; i++ {
		c.registeredModules[i].id = i
		c.registeredModules[i].loaded = false
		c.registeredModules[i].shutdown = nil
	}
}

func (c *Client) ShutdownModules() {
	for i := moduleID(0); i < numModules; i++ {
		if c.registeredModules[i].loaded {
			c.registeredModules[i].shutdown()
			c.registeredModules[i].loaded = false
		}
	}
}

func (c *Client) registerModule(module moduleID, shutdown moduleShutdown) {
	if module < 0 || module >= numModules {
		sys.Fatalf("QLib_isModuleLoaded: bad module %d", module)
	}

	c.registeredModules[module].loaded = true
	c.registeredModules[module].shutdown = shutdown
}

// image/png needs no loading, the module is simply registered
func (c *Client) initImages() {
	c.registerModule(modulePNG, func() {})
}

func (c *Client) QLib_isModuleLoaded(module moduleID) bool {
	if module < 0 || module >= numModules {
		sys.Fatalf("QLib_isModuleLoaded: bad module %d", module)
	}

	return c.registeredModules[module].loaded
}

// QLib_ProcessProcdef resolves symbols of a loaded shared library; nothing
// is loaded dynamically here.

func QLib_MissingModuleError(errortype int, libname, cmdline, features string) {
	switch errortype {
	case QLIB_ERROR_MODULE_MISSING_PROC:
		sys.Fatalf("Broken \"%s"+QLIB_LIBRARY_EXTENSION+"\" library - required function missing.", libname)
	default:
		sys.Fatalf("QLib_MissingModuleError: unknown error type (%d)", errortype)
	}
}
