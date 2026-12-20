package main

import (
	"context"
	"embed"
	"os"
	"prisma/internal/database"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// Create an instance of the app structure
	app := NewApp()

	// Create application with options
	err := wails.Run(&options.App{
		Title:  "prisma",
		Width:  1024,
		Height: 768,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 30, G: 41, B: 59, A: 255},
		OnStartup: func(ctx context.Context) {
			app.startup(ctx, database.NewRepository)
		},
		OnDomReady: func(ctx context.Context) {
			app.reportStartupFailure(ctx, runtime.MessageDialog, runtime.Quit)
		},
		OnShutdown: app.shutdown,
		Bind: []interface{}{
			app,
		},
		WindowStartState: options.Maximised,
	})

	if err != nil {
		println("Error:", err.Error())
	}
	select {
	case <-app.startupDone:
		if app.startupErr != nil {
			os.Exit(1)
		}
	default:
	}
}
