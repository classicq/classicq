// Copyright (C) 1996-1997 Id Software, Inc.
// Copyright (C) 2001-2002 A Nourai
// SPDX-License-Identifier: GPL-2.0-or-later

package client

import (
	"fmt"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/protocol"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/version"
)

const (
	clientClassicQ = iota
	clientEzQuake1144
	clientEzQuake1517
	clientEzQuake182
	clientFuhQuake031
)

var validClientNames = []string{
	"none",
	"ezquake-1144",
	"ezquake-1517",
	"ezquake-1.8.2",
	"FuhQuake-0.31-675",
}

var versionClientNames = []string{
	"classicQ v" + version.Number,
	"ezQuake version 1144",
	"ezQuake version 1517",
	"ezQuake 1.8.2 stable (build 2029)",
	"FuhQuake version 0.31 (build 675)",
}

var validOSNames = []string{
	"none",
	"Cygwin",
	"Linux",
	"MorphOS",
	"Win32",
}

var versionOSNames = []string{
	version.Platform,
	"Cygwin",
	"Linux",
	"MorphOS",
	"Win32",
}

// imitation is the client and the system this one claims to be.
type imitation struct {
	imitatedClientNum int
	imitatedOSNum     int
}

func (c *Client) imitateClientChanged(v *cvar.Var, str string) bool {
	i := 0
	for ; i < len(validClientNames); i++ {
		if qtext.CompareFold(validClientNames[i], str) == 0 {
			break
		}
	}

	if i == len(validClientNames) {
		console.Printf("Client name \"%s\" is invalid. Valid client names are:\n", str)
		for i := range validClientNames {
			console.Printf(" - %s\n", validClientNames[i])
		}
		return true
	}

	if qtext.CompareFold(str, validClientNames[c.imitation.imitatedClientNum]) == 0 {
		return false
	}

	c.imitation.imitatedClientNum = i

	c.initClientVersionInfo()

	console.Printf("Client information will be updated after (re)connecting to a server.\n")

	return false
}

func (c *Client) imitateOSChanged(v *cvar.Var, str string) bool {
	i := 0
	for ; i < len(validOSNames); i++ {
		if qtext.CompareFold(validOSNames[i], str) == 0 {
			break
		}
	}

	if i == len(validOSNames) {
		console.Printf("OS name \"%s\" is invalid. Valid OS names are:\n", str)
		for i := range validOSNames {
			console.Printf(" - %s\n", validOSNames[i])
		}
		return true
	}

	c.imitation.imitatedOSNum = i

	return false
}

func (c *Client) initClientVersionInfo() {
	c.Session.UserInfo = c.Session.UserInfo.Remove("*FuhQuake")
	c.Session.UserInfo = c.Session.UserInfo.Remove("*client")
	c.Session.UserInfo = c.Session.UserInfo.Remove("*Fodquake")
	c.Session.UserInfo = c.Session.UserInfo.Remove("*classicQ")

	if c.imitation.imitatedClientNum == clientEzQuake1144 {
		c.Session.UserInfo = c.Session.UserInfo.SetStar("*client", "ezQuake 1144", protocol.MaxInfoString)
	} else if c.imitation.imitatedClientNum == clientEzQuake1517 {
		c.Session.UserInfo = c.Session.UserInfo.SetStar("*client", "ezQuake 1517", protocol.MaxInfoString)
	} else if c.imitation.imitatedClientNum == clientEzQuake182 {
		c.Session.UserInfo = c.Session.UserInfo.SetStar("*client", "ezQuake 2029", protocol.MaxInfoString)
	} else if c.imitation.imitatedClientNum == clientFuhQuake031 {
		c.Session.UserInfo = c.Session.UserInfo.SetStar("*FuhQuake", "0.31", protocol.MaxInfoString)
	} else {
		c.Session.UserInfo = c.Session.UserInfo.SetStar("*classicQ", version.Number, protocol.MaxInfoString)
	}
}

func (c *Client) versionReply() {
	reply := fmt.Sprintf("%s %s:"+version.Arch, versionClientNames[c.imitation.imitatedClientNum], versionOSNames[c.imitation.imitatedOSNum])
	if c.imitation.imitatedClientNum == clientClassicQ {
		// braces make the text white in the chat of the clients that parse them
		reply = "{" + reply + "}"
	}
	cmd.AddText("say " + reply + "\n")
}
