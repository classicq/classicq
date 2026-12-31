// Copyright (C) 2002-2003 A Nourai
// SPDX-License-Identifier: GPL-2.0-or-later

package client

import (
	"fmt"
	"io"

	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/qtext"
)

const maxGroupMembers = 36

type mapGroup struct {
	name       string
	members    [maxGroupMembers]string
	next, prev *mapGroup
	system     bool
	numMembers int
}

// MapGroups are named sets of maps that share files such as textures and
// locations.
type MapGroups struct {
	first       *mapGroup
	lastSystem  *mapGroup
	systemAdded bool
}

func (g *MapGroups) firstUser() *mapGroup {
	if g.lastSystem != nil {
		return g.lastSystem.next
	}
	return g.first
}

func (g *MapGroups) byName(groupName string) *mapGroup {
	for node := g.first; node != nil; node = node.next {
		if qtext.CompareFold(node.name, groupName) == 0 {
			return node
		}
	}
	return nil
}

func (g *MapGroups) withMember(member string) *mapGroup {
	for node := g.first; node != nil; node = node.next {
		for j := 0; j < node.numMembers; j++ {
			if qtext.CompareFold(node.members[j], member) == 0 {
				return node
			}
		}
	}
	return nil
}

func (g *MapGroups) remove(group *mapGroup) {
	if group == nil {
		return
	}

	if group.prev != nil {
		group.prev.next = group.next
	}
	if group.next != nil {
		group.next.prev = group.prev
	}

	if group == g.first {
		g.first = g.first.next
		if group == g.lastSystem {
			g.lastSystem = nil
		}
	} else if group == g.lastSystem {
		g.lastSystem = g.lastSystem.prev
	}
}

func resetGroupMembers(group *mapGroup) {
	if group == nil {
		return
	}

	for i := 0; i < group.numMembers; i++ {
		group.members[i] = ""
	}

	group.numMembers = 0
}

func deleteGroupMember(group *mapGroup, member string) {
	if group == nil {
		return
	}

	i := 0
	for ; i < group.numMembers; i++ {
		if qtext.CompareFold(member, group.members[i]) == 0 {
			break
		}
	}

	if i == group.numMembers {
		return
	}

	if i < group.numMembers-1 {
		copy(group.members[i:], group.members[i+1:group.numMembers])
	}

	group.numMembers--
}

func addGroupMember(group *mapGroup, member string) {
	if group == nil || group.numMembers == maxGroupMembers {
		return
	}

	for i := 0; i < group.numMembers; i++ {
		if qtext.CompareFold(member, group.members[i]) == 0 {
			return
		}
	}

	group.members[group.numMembers] = qtext.Truncate(member, qtext.MaxQPath)
	group.numMembers++
}

func (g *MapGroups) command() {
	removeFlag := false

	argc := qtext.Argc()
	if argc == 1 {
		if g.firstUser() == nil {
			console.Printf("No map groups defined\n")
		} else {
			for node := g.firstUser(); node != nil; node = node.next {
				console.Printf("\x02%s: ", node.name)
				for j := 0; j < node.numMembers; j++ {
					console.Printf("%s ", node.members[j])
				}
				console.Printf("\n")
			}
		}
		return
	}

	groupName := qtext.Argv(1)

	if argc == 2 && qtext.CompareFold(groupName, "clear") == 0 {
		var tempNode *mapGroup
		for node := g.firstUser(); node != nil; node = tempNode {
			tempNode = node.next
			g.remove(node)
		}
		return
	}

	if !qtext.ValidFileName(groupName) {
		console.Printf("Error: %s is not a valid map group name\n", groupName)
		return
	}

	group := g.byName(groupName)

	if argc == 2 {
		if group == nil {
			console.Printf("No map group named \"%s\"\n", groupName)
		} else {
			console.Printf("\x02%s: ", groupName)
			for j := 0; j < group.numMembers; j++ {
				console.Printf("%s ", group.members[j])
			}
			console.Printf("\n")
		}
		return
	}

	if group != nil && group.system {
		console.Printf("Cannot modify system group \"%s\"\n", groupName)
		return
	}

	if argc == 3 && qtext.CompareFold(qtext.Argv(2), "clear") == 0 {
		if group == nil {
			console.Printf("\"%s\" is not a map group name\n", groupName)
		} else {
			g.remove(group)
		}
		return
	}

	if group == nil {
		group = &mapGroup{}
		group.name = qtext.Truncate(groupName, qtext.MaxQPath)
		group.system = !g.systemAdded
		if g.first != nil {
			tempNode := g.first
			for ; tempNode.next != nil; tempNode = tempNode.next {
			}
			tempNode.next = group
			group.prev = tempNode
		} else {
			g.first = group
		}
	} else {
		member := qtext.Argv(2)
		if qtext.At(member, 0) != '+' && qtext.At(member, 0) != '-' {
			resetGroupMembers(group)
		}
	}

	for i := 2; i < argc; i++ {
		member := qtext.Argv(i)
		if qtext.At(member, 0) == '+' {
			removeFlag = false
			member = member[1:]
		} else if qtext.At(member, 0) == '-' {
			removeFlag = true
			member = member[1:]
		}

		if !removeFlag {
			if tempNode := g.withMember(member); tempNode != nil && tempNode != group {
				if cvar.WarnCmd.Float() != 0 || cvar.Developer.Float() != 0 {
					console.Printf("Warning: \"%s\" is already a member of group \"%s\"...ignoring\n", member, tempNode.name)
				}
				continue
			}
		}

		if removeFlag {
			deleteGroupMember(group, member)
		} else {
			addGroupMember(group, member)
		}
	}

	if group.numMembers == 0 {
		g.remove(group)
	}
}

func (g *MapGroups) addSystem() {
	qtext.Tokenize("mapgroup exmy start e1m1 e1m2 e1m3 e1m4 e1m5 e1m6 e1m7 e1m8 e2m1 e2m2 e2m3 e2m4 e2m5 e2m6 e2m7 e3m1 e3m2 e3m3 e3m4 e3m5 e3m6 e3m7 e4m1 e4m2 e4m3 e4m4 e4m5 e4m6 e4m7 e4m8")
	g.command()

	tempNode := g.first
	for ; tempNode.next != nil; tempNode = tempNode.next {
	}
	g.lastSystem = tempNode

	g.systemAdded = true
}

// Name returns the group a map belongs to, or "", and whether that group is
// a built-in one.
func (g *MapGroups) Name(mapName string) (name string, system bool) {
	group := g.withMember(mapName)
	if group != nil && mapName != group.name {
		return group.name, group.system
	}
	return "", false
}

// Write writes the map groups of the user as commands, for the
// configuration file.
func (g *MapGroups) Write(f io.Writer) {
	if g.firstUser() == nil {
		fmt.Fprintf(f, "mapgroup clear\n")
		return
	}
	for node := g.firstUser(); node != nil; node = node.next {
		fmt.Fprintf(f, "mapgroup %s ", node.name)
		for j := 0; j < node.numMembers; j++ {
			fmt.Fprintf(f, "%s ", node.members[j])
		}
		fmt.Fprintf(f, "\n")
	}
}
