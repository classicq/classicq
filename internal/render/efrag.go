// Copyright (C) 1996-1997 Id Software, Inc.
// SPDX-License-Identifier: GPL-2.0-or-later

package render

import (
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/sys"
)

const maxEfrags = 8192

// ClearEfrags unlinks every static entity.
func (r *Renderer) ClearEfrags() {
	r.efrags = [maxEfrags]efrag{}

	// chain them together into a free list
	r.freeEfrags = &r.efrags[0]
	for i := range maxEfrags - 1 {
		r.efrags[i].entNext = &r.efrags[i+1]
	}
	r.efrags[maxEfrags-1].entNext = nil
}

func (r *Renderer) splitEntityOnNode(mod *model.Model, nodeNum uint32) {
	// add an efrag if the node is a leaf

	if nodeNum >= uint32(len(mod.Nodes)) {
		leafNum := nodeNum - uint32(len(mod.Nodes))

		if mod.LeafSolid[leafNum/32]&(1<<(leafNum%32)) != 0 {
			return
		}

		if r.addTopNode == 0xffffffff {
			r.addTopNode = nodeNum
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
		ef.leafNum = leafNum
		ef.leafNext = r.leafEfrags[leafNum]
		r.leafEfrags[leafNum] = ef

		return
	}

	// NODE_MIXED

	node := &mod.Nodes[nodeNum]

	splitPlane := &mod.Planes[node.PlaneNum]
	sides := splitPlane.BoxSide(&r.addMins, &r.addMaxs)

	if sides == 3 {
		// split on this plane
		// if this is the first splitter of this bmodel, remember it
		if r.addTopNode == 0xffffffff {
			r.addTopNode = nodeNum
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

// AddEfrags links a static entity into the leafs it touches. It is drawn
// when one of them is in view.
func (r *Renderer) AddEfrags(ent *Entity) {
	if ent.Model == nil {
		return
	}

	r.addEnt = ent

	r.lastLink = &ent.efrag
	r.addTopNode = 0xffffffff

	entModel := ent.Model

	for i := range 3 {
		r.addMins[i] = ent.Origin[i] + entModel.Mins[i]
		r.addMaxs[i] = ent.Origin[i] + entModel.Maxs[i]
	}

	r.splitEntityOnNode(r.world, 0)

	ent.topNode = r.addTopNode
}

func (r *Renderer) storeEfrags(ef *efrag) {
	for ; ef != nil; ef = ef.leafNext {
		ent := ef.entity
		mod := ent.Model

		if mod.Hint == model.HintFlame && DrawFlame.Float() == 0 {
			continue
		}

		switch mod.Type {
		case model.TypeAlias, model.TypeBrush, model.TypeSprite:
			if ent.visFrame != r.frameCount {
				r.scene.Add(ent)
				ent.visFrame = r.frameCount // mark that we've recorded this entity for this frame
			}

		default:
			sys.Fatalf("render: static entity with model type %d", mod.Type)
		}
	}
}
