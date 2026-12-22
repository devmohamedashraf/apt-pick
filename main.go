package main

import (
	"embed"
	"encoding/json"
	"log"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var icon []byte

func main() {
	app := &App{}
	// apt-pick-app --dump prints what the window would show. It changes nothing.
	if len(os.Args) > 1 && os.Args[1] == "--dump" {
		up, err := app.Updates()
		in, err2 := app.Installed()
		json.NewEncoder(os.Stdout).Encode(map[string]any{"updates": up, "installed": in, "errors": []any{err, err2}})
		return
	}
	saved := app.Layout()
	err := wails.Run(&options.App{
		Title:            "Apt Pick",
		Width:            saved.Width,
		Height:           saved.Height,
		MinWidth:         420,
		MinHeight:        470,
		Frameless:        true,
		BackgroundColour: &options.RGBA{},
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        app.startup,
		OnBeforeClose:    app.beforeClose,
		Bind:             []any{app},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "apt-pick-51f0c7",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) { app.show() },
		},
		Linux: &linux.Options{Icon: icon, ProgramName: "apt-pick", WindowIsTranslucent: true, WebviewGpuPolicy: linux.WebviewGpuPolicyAlways},
	})
	if err != nil {
		log.Fatal(err)
	}
}
