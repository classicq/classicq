// Copyright (C) 2010 Mark Olsen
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

package console

import (
	"fmt"
	"sort"
	"strings"
)

// Table is a list of names printed in as many console columns as fit.
type Table struct {
	sorted bool
	items  []string
}

// NewTable starts a table; a sorted one prints its items in order.
func NewTable(sorted bool) *Table {
	return &Table{sorted: sorted}
}

// Add appends an item.
func (t *Table) Add(item string) {
	t.items = append(t.items, item)
}

// Print lays the items out in columns and prints them.
func (t *Table) Print() {
	if t.sorted {
		sort.Strings(t.items)
	}
	t.print()
}

func (t *Table) print() {
	var columns, perColumn, extra, total uint

	count := uint(len(t.items))
	if count == 0 {
		return
	}

	width := uint(Columns())

	widths := make([]uint, count)
	lengths := make([]uint, count)

	for i := range count {
		lengths[i] = uint(len(t.items[i]))
	}

	for columns = count; columns > 0; columns-- {
		perColumn = count / columns
		extra = count - (perColumn * columns)

		total = 0
		item := uint(0)

		for i := uint(0); i < columns; i++ {
			widths[i] = 0

			n := perColumn
			if i < extra {
				n++
			}
			for j := uint(0); j < n; j++ {
				if lengths[item] > widths[i] {
					widths[i] = lengths[item]
				}

				item++
			}

			total += widths[i] + 2
		}

		if total <= width || columns == 1 {
			break
		}
	}

	item := uint(0)

	for i := uint(0); i < perColumn+1; i++ {
		var row strings.Builder

		for j := uint(0); j < columns && !(i == perColumn && j >= extra); j++ {
			fmt.Fprintf(&row, "%-*s  ", int(widths[j]), t.items[item+j*perColumn+min(j, extra)])
		}

		if row.Len() != 0 {
			s := row.String()
			Print(s[:len(s)-2] + "\n")
		}

		item++
	}
}
