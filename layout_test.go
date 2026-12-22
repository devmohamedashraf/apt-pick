package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLayoutRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	a := &App{}
	if a.Layout() != defaultLayout {
		t.Error("no file should give the defaults")
	}
	want := Layout{Row: 0.3, Column: 0.7, Stacked: true, Swapped: true, Width: 1000, Height: 700}
	if err := a.SaveLayout(want); err != nil || a.Layout() != want {
		t.Fatalf("%v %+v", err, a.Layout())
	}
	// Maximised: the panels are saved, the window keeps its last real size.
	if err := a.SaveLayout(Layout{Row: 0.4, Column: 0.7}); err != nil {
		t.Fatal(err)
	}
	if l := a.Layout(); l.Row != 0.4 || l.Width != 1000 || l.Height != 700 {
		t.Errorf("%+v", l)
	}
	os.WriteFile(filepath.Join(dir, "apt-pick", "layout.json"), []byte("{broken"), 0o644)
	if a.Layout() != defaultLayout {
		t.Error("a broken file should give the defaults")
	}
}
