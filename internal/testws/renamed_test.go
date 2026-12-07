package testws

import (
	"slices"
	"testing"
)

func TestRenamedRegistryUsesTheNewNames(t *testing.T) {
	reg := RenamedRegistry(t)
	row, err := reg.Find("shopping_row")
	if err != nil {
		t.Fatal(err)
	}
	if row.Where != "shopping" {
		t.Errorf("Where = %q, want shopping", row.Where)
	}
	if k := row.Subrecords["options_list"]; k == nil || !slices.Equal(k.AtMostOne, []string{"chosen"}) {
		t.Errorf("options_list kind = %+v, want AtMostOne [chosen]", k)
	}
	widget, err := reg.Find("widget")
	if err != nil {
		t.Fatal(err)
	}
	if got := widget.StatusName(); got != "supply" {
		t.Errorf("StatusName = %q, want supply", got)
	}
	if _, err := reg.Find("bom_line"); err == nil {
		t.Error("bom_line still exists")
	}
}
