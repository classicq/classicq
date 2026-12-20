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

package pmove

import (
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
	"github.com/classicq/classicq/internal/sys"
)

// Plane is the surface a trace ran into, facing the start of the trace.
type Plane struct {
	Normal qmath.Vec3
	Dist   float32
}

// Trace is the result of moving a point or a box through the world.
type Trace struct {
	AllSolid   bool // if true, plane is not valid
	StartSolid bool // if true, the initial point was in a solid area
	InOpen     bool
	InWater    bool
	Fraction   float32      // time completed, 1.0 = didn't hit anything
	EndPos     qmath.Vec3   // final position
	Plane      Plane        // surface normal at impact
	Ent        int          // entity the surface is on
	DrawPlane  *qmath.Plane // the plane of the model that was hit
}

var boxHull model.Hull
var boxClipNodes [6]model.ClipNode
var boxPlanes [6]qmath.Plane

// The box hull: six axial planes chained into a hull, so that a bounding box
// only stores its six distances to be traced like a BSP model.
func init() {
	boxHull.ClipNodes = boxClipNodes[:]
	boxHull.Planes = boxPlanes[:]
	boxHull.FirstClipNode = 0
	boxHull.LastClipNode = 5

	for i := 0; i < 6; i++ {
		boxClipNodes[i].PlaneNum = i

		side := i & 1

		boxClipNodes[i].Children[side] = model.ContentsEmpty
		if i != 5 {
			boxClipNodes[i].Children[side^1] = i + 1
		} else {
			boxClipNodes[i].Children[side^1] = model.ContentsSolid
		}

		boxPlanes[i].Type = byte(i >> 1)
		boxPlanes[i].Normal[i>>1] = 1
	}
}

// To keep everything totally uniform, bounding boxes are turned into small
// BSP trees instead of being compared directly.
func hullForBox(mins, maxs *qmath.Vec3) *model.Hull {
	boxPlanes[0].Dist = maxs[0]
	boxPlanes[1].Dist = mins[0]
	boxPlanes[2].Dist = maxs[1]
	boxPlanes[3].Dist = mins[1]
	boxPlanes[4].Dist = maxs[2]
	boxPlanes[5].Dist = mins[2]

	return &boxHull
}

// HullPointContents returns the contents of the hull at p.
func HullPointContents(hull *model.Hull, p *qmath.Vec3) int {
	return hullPointContents(hull, hull.FirstClipNode, p)
}

// hullPointContents looks at the part of the hull below clip node num.
func hullPointContents(hull *model.Hull, num int, p *qmath.Vec3) int {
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

func (pm *State) pointContents(p *qmath.Vec3) int {
	hull := &pm.PhysEnts[0].Model.Hulls[0]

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

// 1/32 epsilon to keep floating point happy
const distEpsilon = 0.03125

// HullCheck traces the line from start to end through the hull into trace,
// which the caller has set up, and reports whether the line ran free.
func HullCheck(hull *model.Hull, start, end *qmath.Vec3, trace *Trace) bool {
	return hullCheck(hull, hull.FirstClipNode, 0, 1, start, end, trace)
}

// hullCheck traces the part of the line from p1 to p2 below clip node num.
// p1f and p2f are the fractions of the whole trace at p1 and p2.
func hullCheck(hull *model.Hull, num int, p1f, p2f float32, p1, p2 *qmath.Vec3, trace *Trace) bool {
	var t1, t2, frac, midf float32
	var mid qmath.Vec3

	// check for empty
	if num < 0 {
		if num != model.ContentsSolid {
			trace.AllSolid = false
			if num == model.ContentsEmpty {
				trace.InOpen = true
			} else {
				trace.InWater = true
			}
		} else {
			trace.StartSolid = true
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
		return hullCheck(hull, node.Children[0], p1f, p2f, p1, p2, trace)
	}
	if t1 < 0 && t2 < 0 {
		return hullCheck(hull, node.Children[1], p1f, p2f, p1, p2, trace)
	}

	// put the crosspoint distEpsilon units on the near side
	if t1 < 0 {
		frac = float32((float64(t1) + distEpsilon) / float64(t1-t2))
	} else {
		frac = float32((float64(t1) - distEpsilon) / float64(t1-t2))
	}
	frac = qtext.Bound(0, frac, 1)

	midf = p1f + (p2f-p1f)*frac
	for i := 0; i < 3; i++ {
		mid[i] = p1[i] + frac*(p2[i]-p1[i])
	}

	side := qmath.Btoi(t1 < 0)

	// move up to the node
	if !hullCheck(hull, node.Children[side], p1f, midf, p1, &mid, trace) {
		return false
	}

	if hullPointContents(hull, node.Children[side^1], &mid) != model.ContentsSolid { // go past the node
		return hullCheck(hull, node.Children[side^1], midf, p2f, &mid, p2, trace)
	}

	if trace.AllSolid {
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

	trace.DrawPlane = plane

	for hullPointContents(hull, hull.FirstClipNode, &mid) == model.ContentsSolid {
		// shouldn't really happen, but does occasionally
		frac = float32(float64(frac) - 0.1)
		if frac < 0 {
			trace.Fraction = midf
			trace.EndPos = mid
			console.DPrintf("backup past 0\n")
			return false
		}
		midf = p1f + (p2f-p1f)*frac
		for i := 0; i < 3; i++ {
			mid[i] = p1[i] + frac*(p2[i]-p1[i])
		}
	}

	trace.Fraction = midf
	trace.EndPos = mid

	return false
}

// Returns false if the given player position is not valid (in solid)
func (pm *State) testPlayerPosition(pos *qmath.Vec3) bool {
	var mins, maxs, localPos, offset qmath.Vec3
	var hull *model.Hull

	for i := 0; i < pm.NumPhysEnts; i++ {
		pe := &pm.PhysEnts[i]
		// get the clipping hull
		if pe.Model != nil {
			hull = &pm.PhysEnts[i].Model.Hulls[1]
			offset.SetSub(&hull.ClipMins, &PlayerMins)
			offset.SetAdd(&offset, &pe.Origin)
			localPos.SetSub(pos, &offset)
		} else {
			mins.SetSub(&pe.Mins, &PlayerMaxs)
			maxs.SetSub(&pe.Maxs, &PlayerMins)
			hull = hullForBox(&mins, &maxs)
			localPos.SetSub(pos, &pe.Origin)
		}

		if hullPointContents(hull, hull.FirstClipNode, &localPos) == model.ContentsSolid {
			return false
		}
	}

	return true
}

// PlayerTrace moves the player's box from start to end against the PhysEnts
// and returns the first thing it hits.
func (pm *State) PlayerTrace(start, end *qmath.Vec3) Trace {
	var trace, total Trace
	var offset, localStart, localEnd, mins, maxs qmath.Vec3
	var hull *model.Hull

	// fill in a default trace
	total = Trace{}
	total.Fraction = 1
	total.Ent = -1
	total.EndPos = *end

	for i := 0; i < pm.NumPhysEnts; i++ {
		pe := &pm.PhysEnts[i]
		// get the clipping hull
		if pe.Model != nil {
			hull = &pm.PhysEnts[i].Model.Hulls[1]
			offset.SetSub(&hull.ClipMins, &PlayerMins)
			offset.SetAdd(&offset, &pe.Origin)
		} else {
			mins.SetSub(&pe.Mins, &PlayerMaxs)
			maxs.SetSub(&pe.Maxs, &PlayerMins)
			hull = hullForBox(&mins, &maxs)
			offset = pe.Origin
		}

		localStart.SetSub(start, &offset)
		localEnd.SetSub(end, &offset)

		// fill in a default trace
		trace = Trace{}
		trace.Fraction = 1
		trace.AllSolid = true
		trace.EndPos = *end

		// trace a line through the appropriate clipping hull
		hullCheck(hull, hull.FirstClipNode, 0, 1, &localStart, &localEnd, &trace)

		if trace.AllSolid {
			trace.StartSolid = true
		}
		if trace.StartSolid {
			trace.Fraction = 0
		}

		// did we clip the move?
		if trace.Fraction < total.Fraction {
			// fix trace up by the offset
			trace.EndPos.SetAdd(&trace.EndPos, &offset)
			total = trace
			total.Ent = i
		}
	}

	return total
}

// TraceLine is PlayerTrace for a point instead of the player's box.
func (pm *State) TraceLine(start, end *qmath.Vec3) Trace {
	var trace, total Trace
	var offset, localStart, localEnd qmath.Vec3
	var hull *model.Hull

	// fill in a default trace
	total = Trace{}
	total.Fraction = 1
	total.Ent = -1
	total.EndPos = *end

	for i := 0; i < pm.NumPhysEnts; i++ {
		pe := &pm.PhysEnts[i]
		// get the clipping hull
		if pe.Model != nil {
			hull = &pm.PhysEnts[i].Model.Hulls[0]
		} else {
			hull = hullForBox(&pe.Mins, &pe.Maxs)
		}

		offset = pe.Origin

		localStart.SetSub(start, &offset)
		localEnd.SetSub(end, &offset)

		// fill in a default trace
		trace = Trace{}
		trace.Fraction = 1
		trace.AllSolid = true
		trace.EndPos = *end

		// trace a line through the apropriate clipping hull
		hullCheck(hull, hull.FirstClipNode, 0, 1, &localStart, &localEnd, &trace)

		if trace.AllSolid {
			trace.StartSolid = true
		}
		if trace.StartSolid {
			trace.Fraction = 0
		}

		// did we clip the move?
		if trace.Fraction < total.Fraction {
			// fix trace up by the offset
			trace.EndPos.SetAdd(&trace.EndPos, &offset)
			total = trace
			total.Ent = i
		}
	}

	return total
}
