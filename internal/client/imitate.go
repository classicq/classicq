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
	session *Session

	imitatedClientNum int
	imitatedOSNum     int
}

func (im *imitation) imitateClientChanged(v *cvar.Var, str string) bool {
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

	if qtext.CompareFold(str, validClientNames[im.imitatedClientNum]) == 0 {
		return false
	}

	im.imitatedClientNum = i

	im.initClientVersionInfo()

	console.Printf("Client information will be updated after (re)connecting to a server.\n")

	return false
}

func (im *imitation) imitateOSChanged(v *cvar.Var, str string) bool {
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

	im.imitatedOSNum = i

	return false
}

func (im *imitation) initClientVersionInfo() {
	im.session.UserInfo = im.session.UserInfo.Remove("*FuhQuake")
	im.session.UserInfo = im.session.UserInfo.Remove("*client")
	im.session.UserInfo = im.session.UserInfo.Remove("*Fodquake")
	im.session.UserInfo = im.session.UserInfo.Remove("*classicQ")

	if im.imitatedClientNum == clientEzQuake1144 {
		im.session.UserInfo = im.session.UserInfo.SetStar("*client", "ezQuake 1144", protocol.MaxInfoString)
	} else if im.imitatedClientNum == clientEzQuake1517 {
		im.session.UserInfo = im.session.UserInfo.SetStar("*client", "ezQuake 1517", protocol.MaxInfoString)
	} else if im.imitatedClientNum == clientEzQuake182 {
		im.session.UserInfo = im.session.UserInfo.SetStar("*client", "ezQuake 2029", protocol.MaxInfoString)
	} else if im.imitatedClientNum == clientFuhQuake031 {
		im.session.UserInfo = im.session.UserInfo.SetStar("*FuhQuake", "0.31", protocol.MaxInfoString)
	} else {
		im.session.UserInfo = im.session.UserInfo.SetStar("*classicQ", version.Number, protocol.MaxInfoString)
	}
}

func (im *imitation) versionReply() {
	reply := fmt.Sprintf("%s %s:"+version.Arch, versionClientNames[im.imitatedClientNum], versionOSNames[im.imitatedOSNum])
	if im.imitatedClientNum == clientClassicQ {
		// braces make the text white in the chat of the clients that parse them
		reply = "{" + reply + "}"
	}
	cmd.AddText("say " + reply + "\n")
}
