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

package engine

import (
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/sys"
)

// r_refrag.c

// node index like entity_t.topnode: leafs past numnodes, 0xffffffff for none
var r_pefragtopnode uint32

// the efrags of each leaf of the world, by leaf number
var r_leafefrags []*efrag_t

var lastlink **efrag_t
var r_emins, r_emaxs qmath.Vec3
var r_addent *entity_t

// Call when removing an object from the world or moving it to another position
func R_RemoveEfrags(ent *entity_t) {
	ef := ent.efrag

	for ef != nil {
		prev := &r_leafefrags[ef.leafnum]
		for {
			walk := *prev
			if walk == nil {
				break
			}
			if walk == ef {
				// remove this fragment
				*prev = ef.leafnext
				break
			} else {
				prev = &walk.leafnext
			}
		}

		old := ef
		ef = ef.entnext

		// put it on the free list
		old.entnext = cl.free_efrags
		cl.free_efrags = old
	}

	ent.efrag = nil
}

func R_SplitEntityOnNode(mod *model.Model_t, nodenum uint32) {
	// add an efrag if the node is a leaf

	if nodenum >= uint32(mod.Numnodes) {
		leafnum := nodenum - uint32(mod.Numnodes)

		if mod.Leafsolid[leafnum/32]&(1<<(leafnum%32)) != 0 {
			return
		}

		if r_pefragtopnode == 0xffffffff {
			r_pefragtopnode = nodenum
		}

		// grab an efrag off the free list
		ef := cl.free_efrags
		if ef == nil {
			console.Printf("Too many efrags!\n")
			return // no free fragments...
		}
		cl.free_efrags = cl.free_efrags.entnext

		ef.entity = r_addent

		// add the entity link
		*lastlink = ef
		lastlink = &ef.entnext
		ef.entnext = nil

		// set the leaf links
		ef.leafnum = leafnum
		ef.leafnext = r_leafefrags[leafnum]
		r_leafefrags[leafnum] = ef

		return
	}

	// NODE_MIXED

	node := &mod.Nodes[nodenum]

	splitplane := &mod.Planes[node.Planenum]
	sides := splitplane.BoxSide(r_emins, r_emaxs)

	if sides == 3 {
		// split on this plane
		// if this is the first splitter of this bmodel, remember it
		if r_pefragtopnode == 0xffffffff {
			r_pefragtopnode = nodenum
		}
	}

	// recurse down the contacted sides
	if sides&1 != 0 {
		R_SplitEntityOnNode(mod, node.Childrennum[0])
	}

	if sides&2 != 0 {
		R_SplitEntityOnNode(mod, node.Childrennum[1])
	}
}

func R_AddEfrags(ent *entity_t) {
	if ent.model == nil {
		return
	}

	r_addent = ent

	lastlink = &ent.efrag
	r_pefragtopnode = 0xffffffff

	entmodel := ent.model

	for i := 0; i < 3; i++ {
		r_emins[i] = ent.origin[i] + entmodel.Mins[i]
		r_emaxs[i] = ent.origin[i] + entmodel.Maxs[i]
	}

	R_SplitEntityOnNode(cl.worldmodel, 0)

	ent.topnode = r_pefragtopnode
}

func R_StoreEfrags(pefrag *efrag_t) {
	for ; pefrag != nil; pefrag = pefrag.leafnext {
		pent := pefrag.entity
		mod := pent.model

		if mod.Modhint == model.MOD_FLAME && r_drawflame.Float() == 0 {
			continue
		}

		switch mod.Type_ {
		case model.Mod_alias, model.Mod_brush, model.Mod_sprite:
			if pent.visframe != r_framecount {
				CL_AddEntity(pent)
				pent.visframe = r_framecount // mark that we've recorded this entity for this frame
			}

		default:
			sys.Fatalf("R_StoreEfrags: Bad entity type %d", mod.Type_)
		}
	}
}
