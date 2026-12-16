package ui

import (
	"strings"
	"testing"
)

func TestTable(t *testing.T) {
	setUseColor(t, false)
	rows := [][]Cell{
		{{Text: "stg_orders"}, {Text: "models/staging", Color: "DarkGray"}},
		{{Text: "café"}, {Text: "models/marts", Color: "Cyan"}},
	}
	got := captureStdout(t, func() {
		Table("Models", []string{"Model", "Directory"}, rows, true)
	})
	separator := strings.Repeat("-", 30)
	want := "\n" +
		"Models\n" +
		separator + "\n" +
		"ID  Model       Directory\n" +
		separator + "\n" +
		"1   stg_orders  models/staging\n" +
		"2   café        models/marts\n" +
		separator + "\n"
	if got != want {
		t.Errorf("Table() printed:\n%s\nwant:\n%s", got, want)
	}
}

func TestTableWithoutTitleOrIndex(t *testing.T) {
	setUseColor(t, false)
	got := captureStdout(t, func() {
		Table("", []string{"Name"}, [][]Cell{{{Text: "main"}}}, false)
	})
	want := "----\nName\n----\nmain\n----\n"
	if got != want {
		t.Errorf("Table() printed %q, want %q", got, want)
	}
}

func TestTableWithNoRowsPrintsNothing(t *testing.T) {
	got := captureStdout(t, func() { Table("Models", []string{"Name"}, nil, true) })
	if got != "" {
		t.Errorf("Table() with no rows printed %q, want nothing", got)
	}
}
