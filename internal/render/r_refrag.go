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

const maxEfrags = 8192

// ClearEfrags puts every efrag back on the free list.
func (r *Renderer) ClearEfrags() {
	r.efrags = [maxEfrags]efrag{}

	// chain them together into a free list
	r.freeEfrags = &r.efrags[0]
	for i := 0; i < maxEfrags-1; i++ {
		r.efrags[i].entNext = &r.efrags[i+1]
	}
	r.efrags[maxEfrags-1].entNext = nil
}

// Call when removing an object from the world or moving it to another position
func (r *Renderer) RemoveEfrags(ent *Entity) {
	ef := ent.efrag

	for ef != nil {
		prev := &r.leafEfrags[ef.leafNum]
		for {
			walk := *prev
			if walk == nil {
				break
			}
			if walk == ef {
				// remove this fragment
				*prev = ef.leafNext
				break
			} else {
				prev = &walk.leafNext
			}
		}

		old := ef
		ef = ef.entNext

		// put it on the free list
		old.entNext = r.freeEfrags
		r.freeEfrags = old
	}

	ent.efrag = nil
}

func (r *Renderer) splitEntityOnNode(mod *model.Model, nodenum uint32) {
	// add an efrag if the node is a leaf

	if nodenum >= uint32(mod.NumNodes) {
		leafnum := nodenum - uint32(mod.NumNodes)

		if mod.LeafSolid[leafnum/32]&(1<<(leafnum%32)) != 0 {
			return
		}

		if r.addTopNode == 0xffffffff {
			r.addTopNode = nodenum
		}

		// grab an efrag off the free list
		ef := r.freeEfrags
		if ef == nil {
			console.Printf("Too many efrags!\n")
			return // no free fragments...
		}
		r.freeEfrags = r.freeEfrags.entNext

		ef.entity = r.addEnt

		// add the entity link
		*r.lastLink = ef
		r.lastLink = &ef.entNext
		ef.entNext = nil

		// set the leaf links
		ef.leafNum = leafnum
		ef.leafNext = r.leafEfrags[leafnum]
		r.leafEfrags[leafnum] = ef

		return
	}

	// NODE_MIXED

	node := &mod.Nodes[nodenum]

	splitplane := &mod.Planes[node.PlaneNum]
	sides := splitplane.BoxSide(r.addMins, r.addMaxs)

	if sides == 3 {
		// split on this plane
		// if this is the first splitter of this bmodel, remember it
		if r.addTopNode == 0xffffffff {
			r.addTopNode = nodenum
		}
	}

	// recurse down the contacted sides
	if sides&1 != 0 {
		r.splitEntityOnNode(mod, node.Children[0])
	}

	if sides&2 != 0 {
		r.splitEntityOnNode(mod, node.Children[1])
	}
}

func (r *Renderer) AddEfrags(ent *Entity) {
	if ent.Model == nil {
		return
	}

	r.addEnt = ent

	r.lastLink = &ent.efrag
	r.addTopNode = 0xffffffff

	entmodel := ent.Model

	for i := 0; i < 3; i++ {
		r.addMins[i] = ent.Origin[i] + entmodel.Mins[i]
		r.addMaxs[i] = ent.Origin[i] + entmodel.Maxs[i]
	}

	r.splitEntityOnNode(r.world, 0)

	ent.topNode = r.addTopNode
}

func (r *Renderer) storeEfrags(pefrag *efrag) {
	for ; pefrag != nil; pefrag = pefrag.leafNext {
		pent := pefrag.entity
		mod := pent.Model

		if mod.Hint == model.HintFlame && DrawFlame.Float() == 0 {
			continue
		}

		switch mod.Type {
		case model.TypeAlias, model.TypeBrush, model.TypeSprite:
			if pent.visFrame != r.frameCount {
				r.scene.Add(pent)
				pent.visFrame = r.frameCount // mark that we've recorded this entity for this frame
			}

		default:
			sys.Fatalf("R_StoreEfrags: Bad entity type %d", mod.Type)
		}
	}
}
