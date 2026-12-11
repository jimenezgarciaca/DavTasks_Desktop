package main

import (
	"embed"
	"log"
	_ "time/tzdata" // zonas horarias también en Windows, que no trae la base de datos

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/appinfo"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var icon []byte

func main() {
	app := NewApp()

	err := wails.Run(&options.App{
		Title:     appinfo.Name,
		Width:     1100,
		Height:    760,
		MinWidth:  720,
		MinHeight: 480,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 254, G: 247, B: 255, A: 255},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		Bind: []interface{}{
			app,
		},
		// Una sola ventana: abrir la app otra vez no crea una segunda instancia.
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "io.github.jimenezgarciaca.davtasks-desktop",
			OnSecondInstanceLaunch: app.onSecondInstance,
		},
		Linux: &linux.Options{
			Icon:        icon,
			ProgramName: "davtasks-desktop",
			// Valor que Wails aplica por defecto por problemas de algunas gráficas
			// (wailsapp/wails#2977). Se fija explícitamente.
			WebviewGpuPolicy: linux.WebviewGpuPolicyNever,
		},
		Windows: &windows.Options{
			Theme: windows.SystemDefault,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
