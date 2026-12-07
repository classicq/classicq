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
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

var box_hull model.Hull
var box_clipnodes [6]model.ClipNode
var box_planes [6]qmath.Plane

// Set up the planes and clipnodes so that the six floats of a bounding box
// can just be stored out and get a proper hull_t structure.
func init() {
	box_hull.ClipNodes = box_clipnodes[:]
	box_hull.Planes = box_planes[:]
	box_hull.FirstClipNode = 0
	box_hull.LastClipNode = 5

	for i := 0; i < 6; i++ {
		box_clipnodes[i].PlaneNum = i

		side := i & 1

		box_clipnodes[i].Children[side] = model.ContentsEmpty
		if i != 5 {
			box_clipnodes[i].Children[side^1] = i + 1
		} else {
			box_clipnodes[i].Children[side^1] = model.ContentsSolid
		}

		box_planes[i].Type = byte(i >> 1)
		box_planes[i].Normal[i>>1] = 1
	}
}

// To keep everything totally uniform, bounding boxes are turned into small
// BSP trees instead of being compared directly.
func PM_HullForBox(mins, maxs *qmath.Vec3) *model.Hull {
	box_planes[0].Dist = maxs[0]
	box_planes[1].Dist = mins[0]
	box_planes[2].Dist = maxs[1]
	box_planes[3].Dist = mins[1]
	box_planes[4].Dist = maxs[2]
	box_planes[5].Dist = mins[2]

	return &box_hull
}

func PM_HullPointContents(hull *model.Hull, num int, p *qmath.Vec3) int {
	for num >= 0 {
		if num < hull.FirstClipNode || num > hull.LastClipNode {
			sys.Fatalf("PM_HullPointContents: bad node number")
		}

		node := &hull.ClipNodes[num]
		plane := &hull.Planes[node.PlaneNum]

		d := plane.Diff(p)
		if d < 0 {
			num = node.Children[1]
		} else {
			num = node.Children[0]
		}
	}

	return num
}

func (pm *playermove_t) PM_PointContents(p *qmath.Vec3) int {
	hull := &pm.physents[0].model.Hulls[0]

	num := hull.FirstClipNode

	for num >= 0 {
		if num < hull.FirstClipNode || num > hull.LastClipNode {
			sys.Fatalf("PM_HullPointContents: bad node number")
		}

		node := &hull.ClipNodes[num]
		plane := &hull.Planes[node.PlaneNum]

		d := plane.Diff(p)
		if d < 0 {
			num = node.Children[1]
		} else {
			num = node.Children[0]
		}
	}

	return num
}

/*
===============================================================================
LINE TESTING IN HULLS
===============================================================================
*/

// 1/32 epsilon to keep floating point happy
const DIST_EPSILON = 0.03125

func PM_RecursiveHullCheck(hull *model.Hull, num int, p1f, p2f float32, p1, p2 *qmath.Vec3, trace *pmtrace_t) bool {
	var t1, t2, frac, midf float32
	var mid qmath.Vec3

	// check for empty
	if num < 0 {
		if num != model.ContentsSolid {
			trace.allsolid = false
			if num == model.ContentsEmpty {
				trace.inopen = true
			} else {
				trace.inwater = true
			}
		} else {
			trace.startsolid = true
		}
		return true // empty
	}

	if num < hull.FirstClipNode || num > hull.LastClipNode {
		sys.Fatalf("PM_RecursiveHullCheck: bad node number")
	}

	// find the point distances
	node := &hull.ClipNodes[num]
	plane := &hull.Planes[node.PlaneNum]

	if plane.Type < 3 {
		t1 = p1[plane.Type] - plane.Dist
		t2 = p2[plane.Type] - plane.Dist
	} else {
		t1 = qmath.Dot(&plane.Normal, p1) - plane.Dist
		t2 = qmath.Dot(&plane.Normal, p2) - plane.Dist
	}

	if t1 >= 0 && t2 >= 0 {
		return PM_RecursiveHullCheck(hull, node.Children[0], p1f, p2f, p1, p2, trace)
	}
	if t1 < 0 && t2 < 0 {
		return PM_RecursiveHullCheck(hull, node.Children[1], p1f, p2f, p1, p2, trace)
	}

	// put the crosspoint DIST_EPSILON pixels on the near side
	if t1 < 0 {
		frac = float32((float64(t1) + DIST_EPSILON) / float64(t1-t2))
	} else {
		frac = float32((float64(t1) - DIST_EPSILON) / float64(t1-t2))
	}
	frac = qtext.Bound(0, frac, 1)

	midf = p1f + (p2f-p1f)*frac
	for i := 0; i < 3; i++ {
		mid[i] = p1[i] + frac*(p2[i]-p1[i])
	}

	side := qmath.Btoi(t1 < 0)

	// move up to the node
	if !PM_RecursiveHullCheck(hull, node.Children[side], p1f, midf, p1, &mid, trace) {
		return false
	}

	if PM_HullPointContents(hull, node.Children[side^1], &mid) != model.ContentsSolid { // go past the node
		return PM_RecursiveHullCheck(hull, node.Children[side^1], midf, p2f, &mid, p2, trace)
	}

	if trace.allsolid {
		return false // never got out of the solid area
	}

	// the other side of the node is solid, this is the impact point
	if side == 0 {
		trace.plane.normal = plane.Normal
		trace.plane.dist = plane.Dist
	} else {
		trace.plane.normal = qmath.Neg(plane.Normal)
		trace.plane.dist = -plane.Dist
	}

	trace.draw_plane = plane

	for PM_HullPointContents(hull, hull.FirstClipNode, &mid) == model.ContentsSolid {
		// shouldn't really happen, but does occasionally
		frac = float32(float64(frac) - 0.1)
		if frac < 0 {
			trace.fraction = midf
			trace.endpos = mid
			console.DPrintf("backup past 0\n")
			return false
		}
		midf = p1f + (p2f-p1f)*frac
		for i := 0; i < 3; i++ {
			mid[i] = p1[i] + frac*(p2[i]-p1[i])
		}
	}

	trace.fraction = midf
	trace.endpos = mid

	return false
}

// Returns false if the given player position is not valid (in solid)
func (pm *playermove_t) PM_TestPlayerPosition(pos *qmath.Vec3) bool {
	var mins, maxs, pos_l, offset qmath.Vec3
	var hull *model.Hull

	for i := 0; i < pm.numphysent; i++ {
		pe := &pm.physents[i]
		// get the clipping hull
		if pe.model != nil {
			hull = &pm.physents[i].model.Hulls[1]
			offset.SetSub(&hull.ClipMins, &player_mins)
			offset.SetAdd(&offset, &pe.origin)
			pos_l.SetSub(pos, &offset)
		} else {
			mins.SetSub(&pe.mins, &player_maxs)
			maxs.SetSub(&pe.maxs, &player_mins)
			hull = PM_HullForBox(&mins, &maxs)
			pos_l.SetSub(pos, &pe.origin)
		}

		if PM_HullPointContents(hull, hull.FirstClipNode, &pos_l) == model.ContentsSolid {
			return false
		}
	}

	return true
}

func (pm *playermove_t) PM_PlayerTrace(start, end *qmath.Vec3) pmtrace_t {
	var trace, total pmtrace_t
	var offset, start_l, end_l, mins, maxs qmath.Vec3
	var hull *model.Hull

	// fill in a default trace
	total = pmtrace_t{}
	total.fraction = 1
	total.ent = -1
	total.endpos = *end

	for i := 0; i < pm.numphysent; i++ {
		pe := &pm.physents[i]
		// get the clipping hull
		if pe.model != nil {
			hull = &pm.physents[i].model.Hulls[1]
			offset.SetSub(&hull.ClipMins, &player_mins)
			offset.SetAdd(&offset, &pe.origin)
		} else {
			mins.SetSub(&pe.mins, &player_maxs)
			maxs.SetSub(&pe.maxs, &player_mins)
			hull = PM_HullForBox(&mins, &maxs)
			offset = pe.origin
		}

		start_l.SetSub(start, &offset)
		end_l.SetSub(end, &offset)

		// fill in a default trace
		trace = pmtrace_t{}
		trace.fraction = 1
		trace.allsolid = true
		trace.endpos = *end

		// trace a line through the appropriate clipping hull
		PM_RecursiveHullCheck(hull, hull.FirstClipNode, 0, 1, &start_l, &end_l, &trace)

		if trace.allsolid {
			trace.startsolid = true
		}
		if trace.startsolid {
			trace.fraction = 0
		}

		// did we clip the move?
		if trace.fraction < total.fraction {
			// fix trace up by the offset
			trace.endpos.SetAdd(&trace.endpos, &offset)
			total = trace
			total.ent = i
		}
	}

	return total
}

// FIXME: merge with PM_PlayerTrace (PM_Move?)
func (pm *playermove_t) PM_TraceLine(start, end *qmath.Vec3) pmtrace_t {
	var trace, total pmtrace_t
	var offset, start_l, end_l qmath.Vec3
	var hull *model.Hull

	// fill in a default trace
	total = pmtrace_t{}
	total.fraction = 1
	total.ent = -1
	total.endpos = *end

	for i := 0; i < pm.numphysent; i++ {
		pe := &pm.physents[i]
		// get the clipping hull
		if pe.model != nil {
			hull = &pm.physents[i].model.Hulls[0]
		} else {
			hull = PM_HullForBox(&pe.mins, &pe.maxs)
		}

		offset = pe.origin

		start_l.SetSub(start, &offset)
		end_l.SetSub(end, &offset)

		// fill in a default trace
		trace = pmtrace_t{}
		trace.fraction = 1
		trace.allsolid = true
		trace.endpos = *end

		// trace a line through the apropriate clipping hull
		PM_RecursiveHullCheck(hull, hull.FirstClipNode, 0, 1, &start_l, &end_l, &trace)

		if trace.allsolid {
			trace.startsolid = true
		}
		if trace.startsolid {
			trace.fraction = 0
		}

		// did we clip the move?
		if trace.fraction < total.fraction {
			// fix trace up by the offset
			trace.endpos.SetAdd(&trace.endpos, &offset)
			total = trace
			total.ent = i
		}
	}

	return total
}
