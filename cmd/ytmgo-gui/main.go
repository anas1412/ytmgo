//go:build windows || (linux && webkit2_41)

package main

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"os"
	goruntime "runtime"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"ytmgo/internal/db"
	"ytmgo/internal/gui"
)

//go:embed all:frontend
var frontend embed.FS

//go:embed build/appicon.png
var icon []byte

func main() {
	assets, err := fs.Sub(frontend, "frontend")
	if err != nil {
		log.Fatal(err)
	}
	d, err := db.Open()
	if err != nil {
		log.Fatal(err)
	}
	app := gui.New(d)
	if goruntime.GOOS == "windows" {
		args := os.Getenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS")
		os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", strings.TrimSpace(args+" --enable-features=HardwareMediaKeyHandling"))
	}
	if err := gui.ServeMedia(app); err != nil {
		log.Fatal(err)
	}
	var ctx context.Context
	err = wails.Run(&options.App{
		Title:            "ytmgo",
		Width:            1200,
		Height:           760,
		MinWidth:         800,
		MinHeight:        520,
		Frameless:        true,
		BackgroundColour: &options.RGBA{R: 0x11, G: 0x11, B: 0x18, A: 255},
		AssetServer:      &assetserver.Options{Assets: assets},
		Bind:             []interface{}{app},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "ytmgo-6f1c2a8e-gui",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) {
				runtime.WindowUnminimise(ctx)
				runtime.Show(ctx)
			},
		},
		OnStartup: func(c context.Context) {
			ctx = c
			gui.Attach(app, gui.Host{
				Emit: func(event string, data any) { runtime.EventsEmit(ctx, event, data) },
				PickFolder: func(title string) (string, error) {
					return runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{Title: title})
				},
				Quit: func() { runtime.Quit(ctx) },
			})
		},
		OnShutdown: func(context.Context) {
			gui.Close(app)
			d.Close()
		},
		Linux: &linux.Options{Icon: icon},
	})
	if err != nil {
		log.Fatal(err)
	}
}
