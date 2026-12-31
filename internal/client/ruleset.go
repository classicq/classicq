// Copyright (C) 2009 Mark Olsen
// SPDX-License-Identifier: GPL-2.0-or-later

package client

import (
	"slices"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
)

// ruleset is what a league lets the client do.
type ruleset struct {
	name string

	rjScripts       bool
	timeRefresh     bool
	packetCmd       bool
	msgTriggers     bool
	movementScripts bool

	lockedCvars []string // cannot be changed while the ruleset is in effect
	noFTriggers []string // f_ triggers that are not run

	init func() // runs before the ruleset takes effect
}

var rulesetDefault = ruleset{
	name:            "default",
	rjScripts:       true,
	timeRefresh:     true,
	packetCmd:       true,
	msgTriggers:     true,
	movementScripts: true,
}

var rulesetEQL = ruleset{
	name:        "eql",
	lockedCvars: []string{"r_aliasstats", "cl_imitate_client", "cl_imitate_os"},
	noFTriggers: []string{"f_took", "f_respawn", "f_death", "f_flagdeath"},
	init: func() {
		imitateClient.Set("none")
		imitateOS.Set("none")
	},
}

var rulesets = []*ruleset{
	&rulesetDefault,
	&rulesetEQL,
}

// AllowTimeRefresh reports whether the ruleset in effect lets timerefresh run.
func (c *Client) AllowTimeRefresh() bool {
	return c.ruleset.timeRefresh
}

func (c *Client) validateCvarChange(v *cvar.Var, newString string, newFloat float32) bool {
	return !slices.Contains(c.ruleset.lockedCvars, v.Name)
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
			if r.init != nil {
				r.init()
			}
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
