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

// tableprint.c: a list of names printed in as many console columns as fit

type Table struct {
	sorted bool
	items  []string
}

// NewTable starts a table; a sorted one prints its items in order.
func NewTable(sorted bool) *Table {
	return &Table{sorted: sorted}
}

// Add appends an item.
func (t *Table) Add(txt string) {
	t.items = append(t.items, txt)
}

// Print lays the items out in columns and prints them.
func (t *Table) Print() {
	if t.sorted {
		sort.Strings(t.items)
	}
	t.print()
}

func (t *Table) print() {
	var numcolumns, itemspercolumn, extraitems, totalwidth uint

	numitems := uint(len(t.items))
	if numitems == 0 {
		return
	}

	textcolumns := uint(columns())

	widths := make([]uint, numitems)
	stringlengths := make([]uint, numitems)

	for i := uint(0); i < numitems; i++ {
		stringlengths[i] = uint(len(t.items[i]))
	}

	for numcolumns = numitems; numcolumns > 0; numcolumns-- {
		itemspercolumn = numitems / numcolumns
		extraitems = numitems - (itemspercolumn * numcolumns)

		totalwidth = 0
		item := uint(0)

		for i := uint(0); i < numcolumns; i++ {
			widths[i] = 0

			n := itemspercolumn
			if i < extraitems {
				n++
			}
			for j := uint(0); j < n; j++ {
				if stringlengths[item] > widths[i] {
					widths[i] = stringlengths[item]
				}

				item++
			}

			totalwidth += widths[i] + 2
		}

		if totalwidth <= textcolumns || numcolumns == 1 {
			break
		}
	}

	item := uint(0)

	for i := uint(0); i < itemspercolumn+1; i++ {
		var tempstr strings.Builder

		for j := uint(0); j < numcolumns && !(i == itemspercolumn && j >= extraitems); j++ {
			fmt.Fprintf(&tempstr, "%-*s  ", int(widths[j]), t.items[item+j*itemspercolumn+min(j, extraitems)])
		}

		if tempstr.Len() != 0 {
			s := tempstr.String()
			Print(s[:len(s)-2] + "\n")
		}

		item++
	}
}
