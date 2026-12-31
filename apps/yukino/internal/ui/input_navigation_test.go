package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestInputNavigation(t *testing.T) {
	check := func(t *testing.T, e inputEditor, want ...string) []inputRow {
		t.Helper()
		rows := layoutInputRows(e.lines, e.width, e.pastes)
		var got []string
		for _, row := range rows {
			var b strings.Builder
			for _, cell := range row.cells {
				if !utf8.ValidString(cell.text) || inputBoundary(e.lines[row.line], cell.offset, "clamp", e.pastes) != cell.offset {
					t.Fatalf("split editable atom %+v", cell)
				}
				b.WriteString(cell.text)
			}
			if row.width > e.width || visibleWidth(b.String()) != row.width {
				t.Fatalf("row %q exceeds %d", b.String(), e.width)
			}
			got = append(got, b.String())
		}
		if want != nil && !slices.Equal(got, want) {
			t.Fatalf("%q want %q", got, want)
		}
		return rows
	}
	move := func(t *testing.T, e *inputEditor, direction, line, col, preferred int) {
		t.Helper()
		if !e.moveVertical(direction) || e.line != line || e.col != col || e.preferredColumn != preferred {
			t.Fatalf("got %+v want (%d,%d) column %d", e, line, col, preferred)
		}
	}
	t.Run("tabs", func(t *testing.T) {
		e := newInputEditor()
		e.SetValue("\t\tx\na\tb\n中\tb")
		rows := check(t, e, "    x ", "a b ", "中  b ")
		for i, n := range []int{4, 2, 4} {
			if locateInputCursor(rows, i, 2).column != n {
				t.Fatal(rows)
			}
		}
		e.SetWidth(3)
		e.SetValue("abc\tX")
		check(t, e, "abc", " X ")
	})
	t.Run("preferred column", func(t *testing.T) {
		e := newInputEditor()
		e.SetValue("abcdef\nx\nabcdef")
		e.col = 5
		move(t, &e, -1, 1, 1, 5)
		move(t, &e, -1, 0, 5, 5)
		move(t, &e, 1, 1, 1, 5)
		move(t, &e, 1, 2, 5, 5)
	})
	t.Run("boundaries", func(t *testing.T) {
		e := newInputEditor()
		e.SetValue("abc\n\nxyz")
		e.col = 2
		if e.moveVertical(1) {
			t.Fatal(e)
		}
		e.line = 0
		if e.moveVertical(-1) {
			t.Fatal(e)
		}
		move(t, &e, 1, 1, 0, 2)
	})
	t.Run("wide and combining", func(t *testing.T) {
		e := newInputEditor()
		e.SetValue("ab中😁éz\n中\nabcdefg")
		for column, col := range map[int]int{5: 3, 6: 4, 7: 6} {
			e.line, e.col, e.preferredColumn, e.preferredWidth = 1, 1, column, e.width
			move(t, &e, -1, 0, col, column)
		}
		e.col = 4
		e.preferredColumn = -1
		move(t, &e, 1, 1, 1, 6)
	})
	t.Run("soft wrap", func(t *testing.T) {
		e := newInputEditor()
		e.SetWidth(4)
		e.SetValue("abcdefghi")
		rows := check(t, e, "abcd", "efgh", "i ")
		if p := locateInputCursor(rows, 0, 9); p != (inputPosition{2, 1, 1}) {
			t.Fatal(p)
		}
		move(t, &e, -1, 0, 5, 1)
		move(t, &e, -1, 0, 1, 1)
		move(t, &e, 1, 0, 5, 1)
		move(t, &e, 1, 0, 9, 1)
		if e.Value() != "abcdefghi" {
			t.Fatal(e)
		}
	})
	t.Run("full line", func(t *testing.T) {
		e := newInputEditor()
		e.SetWidth(4)
		e.SetValue("abcd")
		if p := locateInputCursor(check(t, e, "abcd", " "), 0, 4); p != (inputPosition{1, 0, 0}) {
			t.Fatal(p)
		}
		move(t, &e, -1, 0, 0, 0)
		move(t, &e, 1, 0, 4, 0)
	})
	t.Run("atomic paste", func(t *testing.T) {
		e := newInputEditor()
		e.SetWidth(4)
		e.SetValue("ab")
		e.paste(strings.Repeat("x", 1001), false)
		end := e.col
		e.InsertString("cd")
		check(t, e, "ab", "[pa…", "cd ")
		move(t, &e, -1, 0, 2, 2)
		e.preferredColumn = -1
		move(t, &e, 1, 0, end, 0)
	})
	for _, w := range []int{1, 20, 40, 80} {
		t.Run(fmt.Sprint(w), func(t *testing.T) {
			e := newInputEditor()
			e.SetWidth(w)
			e.SetValue(strings.Repeat("中😁é ", 25))
			e.paste(strings.Repeat("x", 1001), false)
			rows := check(t, e)
			if locateInputCursor(rows, 0, e.col).row != len(rows)-1 {
				t.Fatal("lost end caret")
			}
		})
	}
	t.Run("resize", func(t *testing.T) {
		e := newInputEditor()
		e.SetValue("abcdefghijk")
		for w, want := range map[int]inputPosition{20: {0, 9, 9}, 4: {2, 1, 1}, 1: {9, 0, 0}} {
			e.SetWidth(w)
			if p := locateInputCursor(check(t, e), 0, 9); p != want || e.Value() != "abcdefghijk" {
				t.Fatal(w, p)
			}
		}
	})
	t.Run("ANSI", func(t *testing.T) {
		e := newInputEditor()
		e.SetWidth(3)
		e.SetValue("plain\n\x1b[31m中a\x1b[0m")
		rows := check(t, e, "pla", "in ", "中a", " ")
		if locateInputCursor(rows, 1, 0) != (inputPosition{2, 0, 0}) || locateInputCursor(rows, 1, 6) != (inputPosition{2, 1, 2}) {
			t.Fatal(rows)
		}
	})
}
