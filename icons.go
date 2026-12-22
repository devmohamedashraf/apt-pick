package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/draw"
)

// iconURI finds a launcher icon the way the desktop does, close enough for a 40px row.
func iconURI(name string) string {
	if name == "" {
		return ""
	}
	if filepath.IsAbs(name) {
		return dataURI(name)
	}
	home, _ := os.UserHomeDir()
	var paths []string
	for _, root := range []string{"/usr/share/icons/Yaru", "/usr/share/icons/hicolor", "/var/lib/flatpak/exports/share/icons/hicolor",
		filepath.Join(home, ".local/share/flatpak/exports/share/icons/hicolor"), "/usr/share/icons/Adwaita"} {
		for _, size := range []string{"128x128", "256x256", "scalable", "96x96", "64x64", "512x512", "48x48"} {
			paths = append(paths, filepath.Join(root, size, "apps", name))
		}
	}
	paths = append(paths, "/usr/share/pixmaps/"+name)
	for _, p := range paths {
		for _, ext := range []string{"", ".png", ".svg"} {
			if ext == "" && !strings.HasSuffix(p, ".png") && !strings.HasSuffix(p, ".svg") {
				continue
			}
			if uri := dataURI(p + ext); uri != "" {
				return uri
			}
		}
	}
	return ""
}

func dataURI(path string) string {
	mime := map[string]string{".png": "image/png", ".svg": "image/svg+xml"}[filepath.Ext(path)]
	st, err := os.Stat(path)
	if mime == "" || err != nil || st.Size() > 2<<20 {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	if small := shrink(data); mime == "image/png" && small != nil {
		data = small
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// shrink cuts a big icon down to 96px, sharp at 40px on a 2x screen. Some apps ship
// 1024px icons, which the window would otherwise decode for every one of its rows.
func shrink(data []byte) []byte {
	const side = 96
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil || max(src.Bounds().Dx(), src.Bounds().Dy()) <= side {
		return nil
	}
	b := src.Bounds()
	w, h := side, side
	if b.Dx() > b.Dy() {
		h = max(1, side*b.Dy()/b.Dx())
	} else {
		w = max(1, side*b.Dx()/b.Dy())
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	var out bytes.Buffer
	if png.Encode(&out, dst) != nil {
		return nil
	}
	return out.Bytes()
}
