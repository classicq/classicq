// Copyright (C) 2026 classicQ contributors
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

package qtext

import "testing"

func TestParseInt(t *testing.T) {
	tests := []struct {
		in   string
		want int
	}{
		{"123", 123},
		{"-45", -45},
		{"0x1F", 31},
		{"0XfF", 255},
		{"'a'", 97},
		{"-'a", -97},
		{"12abc", 12},
		{"  7", 0},
		{"abc", 0},
		{"-", 0},
		{"", 0},
	}
	for _, tt := range tests {
		if got := ParseInt(tt.in); got != tt.want {
			t.Errorf("ParseInt(%q) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestParseFloat(t *testing.T) {
	tests := []struct {
		in   string
		want float32
	}{
		{"1.5", 1.5},
		{"-2.25", -2.25},
		{".5", 0.5},
		{"3.", 3},
		{"0x10", 16},
		{"'A", 65},
		{"1e5", 1},        // no exponents
		{"12.5.3", 125.3}, // the last dot counts
		{"", 0},
	}
	for _, tt := range tests {
		if got := ParseFloat(tt.in); got != tt.want {
			t.Errorf("ParseFloat(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestAtof(t *testing.T) {
	tests := []struct {
		in   string
		want float64
	}{
		{"1.5", 1.5},
		{" -2", -2},
		{"+.25", 0.25},
		{"1e2", 100},
		{"1e", 1},
		{"3abc", 3},
		{".5x", 0.5},
		{"abc", 0},
		{"", 0},
	}
	for _, tt := range tests {
		if got := Atof(tt.in); got != tt.want {
			t.Errorf("Atof(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestParse(t *testing.T) {
	data := "foo \"bar baz\" // comment\n\tqux\r\n\"\" last"
	for _, want := range []string{"foo", "bar baz", "qux", "", "last"} {
		token, rest, ok := Parse(data)
		if !ok || token != want {
			t.Fatalf("Parse(%q) = %q, %v, want %q", data, token, ok, want)
		}
		data = rest
	}
	if token, _, ok := Parse(data); ok {
		t.Errorf("Parse(%q) = %q, want the end of the data", data, token)
	}

	// an open quote runs to the end
	if token, rest, ok := Parse(`"open`); !ok || token != "open" || rest != "" {
		t.Errorf(`Parse("open) = %q, %q, %v`, token, rest, ok)
	}

	// only white space ends a word
	if token, rest, ok := Parse("a/b;c d"); !ok || token != "a/b;c" || rest != " d" {
		t.Errorf("Parse(a/b;c d) = %q, %q, %v", token, rest, ok)
	}
}
