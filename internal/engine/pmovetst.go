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

func (pm *Playermove_t) PM_PointContents(p *qmath.Vec3) int {
	hull := &pm.Physents[0].Model.Hulls[0]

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

func PM_RecursiveHullCheck(hull *model.Hull, num int, p1f, p2f float32, p1, p2 *qmath.Vec3, trace *Pmtrace_t) bool {
	var t1, t2, frac, midf float32
	var mid qmath.Vec3

	// check for empty
	if num < 0 {
		if num != model.ContentsSolid {
			trace.Allsolid = false
			if num == model.ContentsEmpty {
				trace.Inopen = true
			} else {
				trace.Inwater = true
			}
		} else {
			trace.Startsolid = true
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

	if trace.Allsolid {
		return false // never got out of the solid area
	}

	// the other side of the node is solid, this is the impact point
	if side == 0 {
		trace.Plane.Normal = plane.Normal
		trace.Plane.Dist = plane.Dist
	} else {
		trace.Plane.Normal = qmath.Neg(plane.Normal)
		trace.Plane.Dist = -plane.Dist
	}

	trace.Draw_plane = plane

	for PM_HullPointContents(hull, hull.FirstClipNode, &mid) == model.ContentsSolid {
		// shouldn't really happen, but does occasionally
		frac = float32(float64(frac) - 0.1)
		if frac < 0 {
			trace.Fraction = midf
			trace.Endpos = mid
			console.DPrintf("backup past 0\n")
			return false
		}
		midf = p1f + (p2f-p1f)*frac
		for i := 0; i < 3; i++ {
			mid[i] = p1[i] + frac*(p2[i]-p1[i])
		}
	}

	trace.Fraction = midf
	trace.Endpos = mid

	return false
}

// Returns false if the given player position is not valid (in solid)
func (pm *Playermove_t) PM_TestPlayerPosition(pos *qmath.Vec3) bool {
	var mins, maxs, pos_l, offset qmath.Vec3
	var hull *model.Hull

	for i := 0; i < pm.Numphysent; i++ {
		pe := &pm.Physents[i]
		// get the clipping hull
		if pe.Model != nil {
			hull = &pm.Physents[i].Model.Hulls[1]
			offset.SetSub(&hull.ClipMins, &Player_mins)
			offset.SetAdd(&offset, &pe.Origin)
			pos_l.SetSub(pos, &offset)
		} else {
			mins.SetSub(&pe.Mins, &Player_maxs)
			maxs.SetSub(&pe.Maxs, &Player_mins)
			hull = PM_HullForBox(&mins, &maxs)
			pos_l.SetSub(pos, &pe.Origin)
		}

		if PM_HullPointContents(hull, hull.FirstClipNode, &pos_l) == model.ContentsSolid {
			return false
		}
	}

	return true
}

func (pm *Playermove_t) PM_PlayerTrace(start, end *qmath.Vec3) Pmtrace_t {
	var trace, total Pmtrace_t
	var offset, start_l, end_l, mins, maxs qmath.Vec3
	var hull *model.Hull

	// fill in a default trace
	total = Pmtrace_t{}
	total.Fraction = 1
	total.Ent = -1
	total.Endpos = *end

	for i := 0; i < pm.Numphysent; i++ {
		pe := &pm.Physents[i]
		// get the clipping hull
		if pe.Model != nil {
			hull = &pm.Physents[i].Model.Hulls[1]
			offset.SetSub(&hull.ClipMins, &Player_mins)
			offset.SetAdd(&offset, &pe.Origin)
		} else {
			mins.SetSub(&pe.Mins, &Player_maxs)
			maxs.SetSub(&pe.Maxs, &Player_mins)
			hull = PM_HullForBox(&mins, &maxs)
			offset = pe.Origin
		}

		start_l.SetSub(start, &offset)
		end_l.SetSub(end, &offset)

		// fill in a default trace
		trace = Pmtrace_t{}
		trace.Fraction = 1
		trace.Allsolid = true
		trace.Endpos = *end

		// trace a line through the appropriate clipping hull
		PM_RecursiveHullCheck(hull, hull.FirstClipNode, 0, 1, &start_l, &end_l, &trace)

		if trace.Allsolid {
			trace.Startsolid = true
		}
		if trace.Startsolid {
			trace.Fraction = 0
		}

		// did we clip the move?
		if trace.Fraction < total.Fraction {
			// fix trace up by the offset
			trace.Endpos.SetAdd(&trace.Endpos, &offset)
			total = trace
			total.Ent = i
		}
	}

	return total
}

// FIXME: merge with PM_PlayerTrace (PM_Move?)
func (pm *Playermove_t) PM_TraceLine(start, end *qmath.Vec3) Pmtrace_t {
	var trace, total Pmtrace_t
	var offset, start_l, end_l qmath.Vec3
	var hull *model.Hull

	// fill in a default trace
	total = Pmtrace_t{}
	total.Fraction = 1
	total.Ent = -1
	total.Endpos = *end

	for i := 0; i < pm.Numphysent; i++ {
		pe := &pm.Physents[i]
		// get the clipping hull
		if pe.Model != nil {
			hull = &pm.Physents[i].Model.Hulls[0]
		} else {
			hull = PM_HullForBox(&pe.Mins, &pe.Maxs)
		}

		offset = pe.Origin

		start_l.SetSub(start, &offset)
		end_l.SetSub(end, &offset)

		// fill in a default trace
		trace = Pmtrace_t{}
		trace.Fraction = 1
		trace.Allsolid = true
		trace.Endpos = *end

		// trace a line through the apropriate clipping hull
		PM_RecursiveHullCheck(hull, hull.FirstClipNode, 0, 1, &start_l, &end_l, &trace)

		if trace.Allsolid {
			trace.Startsolid = true
		}
		if trace.Startsolid {
			trace.Fraction = 0
		}

		// did we clip the move?
		if trace.Fraction < total.Fraction {
			// fix trace up by the offset
			trace.Endpos.SetAdd(&trace.Endpos, &offset)
			total = trace
			total.Ent = i
		}
	}

	return total
}
