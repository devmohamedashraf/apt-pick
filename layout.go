package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Layout is how the user left the window. Row and Column are the share of the space the
// Available panel gets, side by side and stacked.
type Layout struct {
	Row     float64 `json:"row"`
	Column  float64 `json:"column"`
	Stacked bool    `json:"stacked"`
	Swapped bool    `json:"swapped"`
	Width   int     `json:"width"` // 0 when saving a maximised window: keep the last real size
	Height  int     `json:"height"`
}

var defaultLayout = Layout{Row: 0.54, Column: 0.54, Width: 880, Height: 580}

func layoutPath() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "apt-pick", "layout.json"), err
}

// sane replaces anything out of range, so a damaged file can't hide a panel or the window.
func (l Layout) sane(last Layout) Layout {
	if !(l.Row >= 0.05 && l.Row <= 0.95) {
		l.Row = last.Row
	}
	if !(l.Column >= 0.05 && l.Column <= 0.95) {
		l.Column = last.Column
	}
	if l.Width < 420 || l.Height < 470 || l.Width > 10000 || l.Height > 10000 {
		l.Width, l.Height = last.Width, last.Height
	}
	return l
}

func (a *App) Layout() Layout {
	path, err := layoutPath()
	if err != nil {
		return defaultLayout
	}
	data, err := os.ReadFile(path)
	l := defaultLayout
	if err != nil || json.Unmarshal(data, &l) != nil {
		return defaultLayout
	}
	return l.sane(defaultLayout)
}

func (a *App) SaveLayout(l Layout) error {
	path, err := layoutPath()
	if err != nil {
		return err
	}
	data, err := json.Marshal(l.sane(a.Layout()))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path+".new", data, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}
