// Copyright (C) 2009 Mark Olsen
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
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
)

type ruleset struct {
	name                 string
	init                 func()
	allowRJScripts       func() bool
	allowTimeRefresh     func() bool
	allowPacketCmd       func() bool
	validateCvarChange   func(cvar *cvar.Var, newstringvalue string, newfloatvalue float32) bool
	allowFTrigger        func(triggername string) bool
	allowMsgTriggers     func() bool
	allowMovementScripts func() bool
}

/* --- Default ruleset */

func defaultInit() {
}

func defaultAllowRJScripts() bool {
	return true
}

func defaultAllowTimeRefresh() bool {
	return true
}

func defaultAllowPacketCmd() bool {
	return true
}

func defaultValidateCvarChange(cvar *cvar.Var, newstringvalue string, newfloatvalue float32) bool {
	return true
}

func defaultAllowFTrigger(triggername string) bool {
	return true
}

func defaultAllowMsgTriggers() bool {
	return true
}

func defaultAllowMovementScripts() bool {
	return true
}

var rulesetDefault = ruleset{
	"default",
	defaultInit,
	defaultAllowRJScripts,
	defaultAllowTimeRefresh,
	defaultAllowPacketCmd,
	defaultValidateCvarChange,
	defaultAllowFTrigger,
	defaultAllowMsgTriggers,
	defaultAllowMovementScripts,
}

/* --- EQL ruleset */

func eqlInit() {
	imitateClient.Set("none")
	imitateOS.Set("none")
}

func eqlAllowRJScripts() bool {
	return false
}

func eqlAllowTimeRefresh() bool {
	return false
}

func eqlAllowPacketCmd() bool {
	return false
}

func eqlValidateCvarChange(cvar *cvar.Var, newstringvalue string, newfloatvalue float32) bool {
	if cvar.Name == "r_aliasstats" ||
		cvar.Name == "cl_imitate_client" ||
		cvar.Name == "cl_imitate_os" {
		return false
	}
	return true
}

func eqlAllowFTrigger(triggername string) bool {
	if triggername == "f_took" ||
		triggername == "f_respawn" ||
		triggername == "f_death" ||
		triggername == "f_flagdeath" {
		return false
	}
	return true
}

func eqlAllowMsgTriggers() bool {
	return false
}

func eqlAllowMovementScripts() bool {
	return false
}

var rulesetEQL = ruleset{
	"eql",
	eqlInit,
	eqlAllowRJScripts,
	eqlAllowTimeRefresh,
	eqlAllowPacketCmd,
	eqlValidateCvarChange,
	eqlAllowFTrigger,
	eqlAllowMsgTriggers,
	eqlAllowMovementScripts,
}

/* --- */

func (c *Client) rulesetName() string {
	return c.ruleset.name
}

func (c *Client) allowRJScripts() bool {
	return c.ruleset.allowRJScripts()
}

// AllowTimeRefresh reports whether the ruleset in effect lets timerefresh run.
func (c *Client) AllowTimeRefresh() bool {
	return c.ruleset.allowTimeRefresh()
}

func (c *Client) allowPacketCmd() bool {
	return c.ruleset.allowPacketCmd()
}

func (c *Client) validateCvarChange(cvar *cvar.Var, newstringvalue string, newfloatvalue float32) bool {
	return c.ruleset.validateCvarChange(cvar, newstringvalue, newfloatvalue)
}

func (c *Client) allowFTrigger(triggername string) bool {
	return c.ruleset.allowFTrigger(triggername)
}

func (c *Client) allowMsgTriggers() bool {
	return c.ruleset.allowMsgTriggers()
}

func (c *Client) allowMovementScripts() bool {
	return c.ruleset.allowMovementScripts()
}

/* --- */

var rulesets = []*ruleset{
	&rulesetDefault,
	&rulesetEQL,
}

func rulesetChanged(v *cvar.Var, str string) bool {
	for _, r := range rulesets {
		if r.name == str {
			return false
		}
	}
	console.Printf("Invalid ruleset name. Available rulesets are:\n")
	for _, r := range rulesets {
		console.Printf("%s\n", r.name)
	}
	return true
}

var wantedRuleset = cvar.Var{Name: "cl_ruleset", Default: "eql"}

func (c *Client) activateRuleset() {
	c.ruleset = &rulesetDefault
	for _, r := range rulesets {
		if r.name == wantedRuleset.String() {
			r.init()
			c.ruleset = r
			break
		}
	}
}

// RegisterRuleset registers the cl_ruleset variable.
func RegisterRuleset() {
	wantedRuleset.OnChange = rulesetChanged
	cvar.Register(&wantedRuleset)
}
