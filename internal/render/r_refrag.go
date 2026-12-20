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

package render

import (
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/sys"
)

// r_refrag.c

const MAX_EFRAGS = 8192

// R_ClearEfrags puts every efrag back on the free list.
func (r *Renderer) R_ClearEfrags() {
	r.r_efrags = [MAX_EFRAGS]efrag_t{}

	// chain them together into a free list
	r.r_free_efrags = &r.r_efrags[0]
	for i := 0; i < MAX_EFRAGS-1; i++ {
		r.r_efrags[i].entnext = &r.r_efrags[i+1]
	}
	r.r_efrags[MAX_EFRAGS-1].entnext = nil
}

// Call when removing an object from the world or moving it to another position
func (r *Renderer) R_RemoveEfrags(ent *Entity_t) {
	ef := ent.efrag

	for ef != nil {
		prev := &r.r_leafefrags[ef.leafnum]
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
		old.entnext = r.r_free_efrags
		r.r_free_efrags = old
	}

	ent.efrag = nil
}

func (r *Renderer) R_SplitEntityOnNode(mod *model.Model, nodenum uint32) {
	// add an efrag if the node is a leaf

	if nodenum >= uint32(mod.NumNodes) {
		leafnum := nodenum - uint32(mod.NumNodes)

		if mod.LeafSolid[leafnum/32]&(1<<(leafnum%32)) != 0 {
			return
		}

		if r.r_pefragtopnode == 0xffffffff {
			r.r_pefragtopnode = nodenum
		}

		// grab an efrag off the free list
		ef := r.r_free_efrags
		if ef == nil {
			console.Printf("Too many efrags!\n")
			return // no free fragments...
		}
		r.r_free_efrags = r.r_free_efrags.entnext

		ef.entity = r.r_addent

		// add the entity link
		*r.lastlink = ef
		r.lastlink = &ef.entnext
		ef.entnext = nil

		// set the leaf links
		ef.leafnum = leafnum
		ef.leafnext = r.r_leafefrags[leafnum]
		r.r_leafefrags[leafnum] = ef

		return
	}

	// NODE_MIXED

	node := &mod.Nodes[nodenum]

	splitplane := &mod.Planes[node.PlaneNum]
	sides := splitplane.BoxSide(r.r_emins, r.r_emaxs)

	if sides == 3 {
		// split on this plane
		// if this is the first splitter of this bmodel, remember it
		if r.r_pefragtopnode == 0xffffffff {
			r.r_pefragtopnode = nodenum
		}
	}

	// recurse down the contacted sides
	if sides&1 != 0 {
		r.R_SplitEntityOnNode(mod, node.Children[0])
	}

	if sides&2 != 0 {
		r.R_SplitEntityOnNode(mod, node.Children[1])
	}
}

func (r *Renderer) R_AddEfrags(ent *Entity_t) {
	if ent.Model == nil {
		return
	}

	r.r_addent = ent

	r.lastlink = &ent.efrag
	r.r_pefragtopnode = 0xffffffff

	entmodel := ent.Model

	for i := 0; i < 3; i++ {
		r.r_emins[i] = ent.Origin[i] + entmodel.Mins[i]
		r.r_emaxs[i] = ent.Origin[i] + entmodel.Maxs[i]
	}

	r.R_SplitEntityOnNode(r.r_worldmodel, 0)

	ent.topnode = r.r_pefragtopnode
}

func (r *Renderer) R_StoreEfrags(pefrag *efrag_t) {
	for ; pefrag != nil; pefrag = pefrag.leafnext {
		pent := pefrag.entity
		mod := pent.Model

		if mod.Hint == model.HintFlame && R_drawflame.Float() == 0 {
			continue
		}

		switch mod.Type {
		case model.TypeAlias, model.TypeBrush, model.TypeSprite:
			if pent.visframe != r.r_framecount {
				r.r_scene.Add(pent)
				pent.visframe = r.r_framecount // mark that we've recorded this entity for this frame
			}

		default:
			sys.Fatalf("R_StoreEfrags: Bad entity type %d", mod.Type)
		}
	}
}
