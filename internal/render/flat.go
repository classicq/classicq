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
	"fmt"
	"os"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/console"
	"github.com/classicq/classicq/internal/cvar"
	"github.com/classicq/classicq/internal/fs"
	"github.com/classicq/classicq/internal/model"
	"github.com/classicq/classicq/internal/pmove"
	"github.com/classicq/classicq/internal/qmath"
	"github.com/classicq/classicq/internal/qtext"
)

// The flat colours: the switch, then the colour of the walls, of the floors
// and ceilings and of the slopes, each "r g b" or "off". The client registers
// them.
var (
	FlatEnable         = cvar.Var{Name: "r_drawflat_enable", Default: "0", OnChange: onFlatEnable}
	FlatWalls          = cvar.Var{Name: "r_drawflat_walls", Default: "off"}
	FlatFloorsCeilings = cvar.Var{Name: "r_drawflat_floors_ceilings", Default: "off"}
	FlatSlopes         = cvar.Var{Name: "r_drawflat_slopes", Default: "off"}
)

func pointOnSurface(points []qmath.Vec3, count int, point qmath.Vec3) int {
	var temp3, temp4, p, q qmath.Vec3

	temp3 = qmath.Sub(points[count-1], point)
	temp4 = qmath.Sub(points[0], point)

	p = qmath.Cross(temp3, temp4)

	for i := 0; i < count-1; i++ {
		temp3 = qmath.Sub(points[i], point)
		temp4 = qmath.Sub(points[i+1], point)
		q = qmath.Cross(temp3, temp4)
		if qmath.Dot(&p, &q) < 0 {
			return 0
		}
	}

	return 1
}

func onFlatEnable(v *cvar.Var, str string) bool {
	return false
}

func (r *Renderer) onFlatWalls(v *cvar.Var, str string) bool {
	ts := qtext.Split(str)
	if ts == nil {
		return true
	}

	if len(ts) != 1 && len(ts) != 3 {
		console.Printf("usage: %s [r] [g] [b] or off, colors should be in the range of 0 to 1.\n", v.Name)
		return true
	}

	if len(ts) == 1 {
		if ts[0] != "off" {
			console.Printf("usage: %s [r] [g] [b] or off, colors should be in the range of 0 to 1.\n", v.Name)
			return true
		}
		r.flatByNormal(-1, 1, -1, 1, 0, 0, 0, 0, 0, true)
		return false
	}

	if len(ts) == 3 {
		red := float32(qtext.Bound(0, qtext.Atof(ts[0]), 1))
		green := float32(qtext.Bound(0, qtext.Atof(ts[1]), 1))
		blue := float32(qtext.Bound(0, qtext.Atof(ts[2]), 1))

		r.flatColours[0][0] = red
		r.flatColours[0][1] = green
		r.flatColours[0][2] = blue

		r.flatByNormal(-1, 1, -1, 1, 0, 0, red, green, blue, false)
		return false
	}

	return true
}

func (r *Renderer) onFlatFloorsCeilings(v *cvar.Var, str string) bool {
	ts := qtext.Split(str)
	if ts == nil {
		return true
	}

	if len(ts) != 1 && len(ts) != 3 {
		console.Printf("usage: %s [r] [g] [b] or off, colors should be in the range of 0 to 1.\n", v.Name)
		return true
	}

	if len(ts) == 1 {
		if ts[0] != "off" {
			console.Printf("usage: %s [r] [g] [b] or off, colors should be in the range of 0 to 1.\n", v.Name)
			return true
		}
		r.flatByNormal(-1, 1, -1, 1, -1, -1, 0, 0, 0, true)
		r.flatByNormal(-1, 1, -1, 1, 1, 1, 0, 0, 0, true)
		return false
	}

	if len(ts) == 3 {
		red := float32(qtext.Bound(0, qtext.Atof(ts[0]), 1))
		green := float32(qtext.Bound(0, qtext.Atof(ts[1]), 1))
		blue := float32(qtext.Bound(0, qtext.Atof(ts[2]), 1))

		r.flatColours[1][0] = red
		r.flatColours[1][1] = green
		r.flatColours[1][2] = blue

		r.flatByNormal(-1, 1, -1, 1, -1, -1, red, green, blue, false)
		r.flatByNormal(-1, 1, -1, 1, 1, 1, red, green, blue, false)
		return false
	}

	return true
}

func (r *Renderer) onFlatSlopes(v *cvar.Var, str string) bool {
	ts := qtext.Split(str)
	if ts == nil {
		return true
	}

	if len(ts) != 1 && len(ts) != 3 {
		console.Printf("usage: %s [r] [g] [b] or off, colors should be in the range of 0 to 1.\n", v.Name)
		return true
	}

	if len(ts) == 1 {
		if ts[0] != "off" {
			console.Printf("usage: %s [r] [g] [b] or off, colors should be in the range of 0 to 1.\n", v.Name)
			return true
		}
		r.flatByNormal(-1, 1, -1, 1, -0.99999, -0.00001, 0, 0, 0, true)
		r.flatByNormal(-1, 1, -1, 1, 0.00001, 0.99999, 0, 0, 0, true)
		return false
	}

	if len(ts) == 3 {
		red := float32(qtext.Bound(0, qtext.Atof(ts[0]), 1))
		green := float32(qtext.Bound(0, qtext.Atof(ts[1]), 1))
		blue := float32(qtext.Bound(0, qtext.Atof(ts[2]), 1))

		r.flatColours[2][0] = red
		r.flatColours[2][1] = green
		r.flatColours[2][2] = blue

		r.flatByNormal(-1, 1, -1, 1, -0.99999, -0.00001, red, green, blue, false)
		r.flatByNormal(-1, 1, -1, 1, 0.00001, 0.99999, red, green, blue, false)
		return false
	}

	return true
}

// UpdateFlatSurface takes the flat colour of a surface into the vertex colours
// of its model.
func UpdateFlatSurface(mod *model.Model, surface *model.Surface) {
	if mod.VertColors != nil {
		if surface.Polys != nil {
			for i := surface.Polys.FirstIndex; i < surface.Polys.FirstIndex+surface.Polys.NumVerts; i++ {
				mod.VertColors[i*3+0] = surface.Color[0]
				mod.VertColors[i*3+1] = surface.Color[1]
				mod.VertColors[i*3+2] = surface.Color[2]
			}

			mod.ColorsDirty = true
		}
	}
}

// FlatShotSurfaces calls hit for the surface the trace ended on, the way the
// two shoot commands pick theirs.
func FlatShotSurfaces(mod *model.Model, trace *pmove.Trace, hit func(*model.Surface)) {
	leaf := mod.PointInLeaf(trace.EndPos)

	if leaf == nil {
		console.Printf("no leaf returned\n")
		return
	}

	marksurface := leaf.FirstMarkSurface
	for i := 0; i < leaf.NumMarkSurfaces; i, marksurface = i+1, marksurface+1 {
		surface := &mod.Surfaces[mod.MarkSurfaces[marksurface]]

		points := make([]qmath.Vec3, surface.NumEdges)
		for x := 0; x < surface.NumEdges; x++ {
			e := mod.SurfEdges[surface.FirstEdge+x]
			if ae := e; (ae < 0 && -ae >= mod.NumEdges) || ae >= mod.NumEdges {
				return
			}

			var vertex *model.Vertex
			if e >= 0 {
				vertex = &mod.Vertexes[mod.Edges[e].V[0]]
			} else {
				vertex = &mod.Vertexes[mod.Edges[-e].V[1]]
			}
			points[x] = vertex.Position
		}

		if pointOnSurface(points, surface.NumEdges, trace.EndPos) != 0 && trace.DrawPlane == surface.Plane {
			hit(surface)
		}
	}
}

func (r *Renderer) flatByNormal(xMin, xMax, yMin, yMax, zMin, zMax, red, green, blue float32, unset bool) {
	if r.world == nil {
		return
	}

	mod := r.world

	for i := 0; i < mod.NumSurfaces; i++ {
		vec := mod.Surfaces[i].Plane.Normal
		vec.Normalize()
		if vec[2] <= zMax && vec[2] >= zMin &&
			vec[1] <= yMax && vec[1] >= yMin &&
			vec[0] <= xMax && vec[0] >= xMin {
			if unset {
				mod.Surfaces[i].IsDrawFlat = 0
			} else {
				mod.Surfaces[i].IsDrawFlat = 1
				mod.Surfaces[i].Color[0] = red
				mod.Surfaces[i].Color[1] = green
				mod.Surfaces[i].Color[2] = blue
			}

			UpdateFlatSurface(mod, &mod.Surfaces[i])
		}
	}
}

// FlatCommand is r_drawflat: it colours the surfaces whose normal lies within
// the given limits.
func (r *Renderer) FlatCommand() {
	var limit [6]float32
	var color [3]float32

	if qtext.Argc() != 10 {
		console.Printf("Usage: r_drawflat [x_lower_limit] [x_upper_limit] [y_lower_limit] [y_upper_limit] [z_lower_limit] [z_upper_limit] [r] [g] [b], limits go from -1 to 1, colors should be in the range of 0 to 1.\n")
		return
	}

	limit[0] = float32(qtext.Atof(qtext.Argv(1)))
	limit[1] = float32(qtext.Atof(qtext.Argv(2)))
	limit[2] = float32(qtext.Atof(qtext.Argv(3)))
	limit[3] = float32(qtext.Atof(qtext.Argv(4)))
	limit[4] = float32(qtext.Atof(qtext.Argv(5)))
	limit[5] = float32(qtext.Atof(qtext.Argv(6)))
	color[0] = float32(qtext.Bound(0, qtext.Atof(qtext.Argv(7)), 1))
	color[1] = float32(qtext.Bound(0, qtext.Atof(qtext.Argv(8)), 1))
	color[2] = float32(qtext.Bound(0, qtext.Atof(qtext.Argv(9)), 1))

	r.flatByNormal(limit[0], limit[1], limit[2], limit[3], limit[4], limit[5], color[0], color[1], color[2], true)
}

// FlatSetCommand is r_drawflat_set: it colours one surface by number.
func (r *Renderer) FlatSetCommand() {
	if qtext.Argc() != 5 {
		console.Printf("Usage: r_drawflat_set [surface] [r] [g] [b], colors should be in range of 0 to 1\n")
		return
	}

	if r.world == nil {
		console.Printf("No map loaded, can't set surface color\n")
		return
	}

	mod := r.world

	surface := qtext.Atoi(qtext.Argv(1))
	red := float32(qtext.Bound(0, qtext.Atof(qtext.Argv(2)), 1))
	green := float32(qtext.Bound(0, qtext.Atof(qtext.Argv(3)), 1))
	blue := float32(qtext.Bound(0, qtext.Atof(qtext.Argv(4)), 1))

	if surface < 0 || surface >= mod.NumSurfaces {
		console.Printf("Surface out of range.\n")
		return
	}

	mod.Surfaces[surface].IsDrawFlat = 1
	mod.Surfaces[surface].Color[0] = red
	mod.Surfaces[surface].Color[1] = green
	mod.Surfaces[surface].Color[2] = blue

	UpdateFlatSurface(mod, &mod.Surfaces[surface])
}

// FlatUnsetCommand is r_drawflat_unset: it takes the colour off one surface.
func (r *Renderer) FlatUnsetCommand() {
	if r.world == nil {
		return
	}

	if qtext.Argc() != 2 {
		console.Printf("Usage: r_drawflat_unset [surface number]\n")
		return
	}

	mod := r.world

	surface := qtext.Atoi(qtext.Argv(1))

	if surface < 0 || surface >= mod.NumSurfaces {
		console.Printf("Surface out of range.\n")
		return
	}

	mod.Surfaces[surface].IsDrawFlat = 0
}

// FlatWriteConfig is r_drawflat_writeconfig: it writes the coloured surfaces
// of the map to its config.
func (r *Renderer) FlatWriteConfig() {
	if r.world == nil {
		return
	}

	mod := r.world

	file := fmt.Sprintf("%s/qw/%s.dfcfg", fs.BaseDir, r.flatMap)

	if f, err := os.Open(file); err == nil {
		f.Close()
		if qtext.Argc() != 2 {
			console.Printf("File \"%s\" exists. Please use \"r_drawflat_writeconfig overwrite\" to overwrite the old file.\n", r.flatMap)
			return
		} else {
			if qtext.Argv(1) != "overwrite" {
				console.Printf("If you really want to overwrite please spell overwrite right.\n")
				return
			}
		}
	}

	f, err := os.Create(file)
	if err != nil {
		return
	}

	for i := 0; i < mod.NumSurfaces; i++ {
		if mod.Surfaces[i].IsDrawFlat == 1 {
			fmt.Fprintf(f, "r_drawflat_set %d %f %f %f\n", i, mod.Surfaces[i].Color[0], mod.Surfaces[i].Color[1], mod.Surfaces[i].Color[2])
		}
	}
	f.Close()
}

// FlatNewMap colours the surfaces of the new map; mapname names the config
// with the colours of single surfaces.
func (r *Renderer) FlatNewMap(mapname string) {
	r.flatMap = mapname

	if FlatEnable.Float() != 1 {
		return
	}

	if FlatWalls.String() != "off" {
		r.flatByNormal(-1, 1, -1, 1, 0, 0, r.flatColours[0][0], r.flatColours[0][1], r.flatColours[0][2], false)
	}

	if FlatFloorsCeilings.String() != "off" {
		r.flatByNormal(-1, 1, -1, 1, -1, -1, r.flatColours[1][0], r.flatColours[1][1], r.flatColours[1][2], false)
		r.flatByNormal(-1, 1, -1, 1, 1, 1, r.flatColours[1][0], r.flatColours[1][1], r.flatColours[1][2], false)
	}

	if FlatSlopes.String() != "off" {
		r.flatByNormal(-1, 1, -1, 1, -0.99999, -0.00001, r.flatColours[2][0], r.flatColours[2][1], r.flatColours[2][2], false)
		r.flatByNormal(-1, 1, -1, 1, 0.00001, 0.99999, r.flatColours[2][0], r.flatColours[2][1], r.flatColours[2][2], false)
	}

	cmd.AddText(fmt.Sprintf("exec %s.dfcfg\n", mapname))
}
