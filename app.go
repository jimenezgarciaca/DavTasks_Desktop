package main

import (
	"context"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/jimenezgarciaca/DavTasks_Desktop/internal/appinfo"
)

// App expone a la interfaz los métodos de Go. Todo lo que se añada aquí queda
// al alcance del código JavaScript de la ventana.
type App struct {
	ctx context.Context
}

// NewApp crea la aplicación.
func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// onSecondInstance trae al frente la ventana abierta cuando se lanza la app otra vez.
func (a *App) onSecondInstance(_ options.SecondInstanceData) {
	if a.ctx == nil {
		return
	}
	runtime.WindowUnminimise(a.ctx)
	runtime.WindowShow(a.ctx)
}

// Version devuelve el nombre y la versión para mostrarlos en la interfaz.
func (a *App) Version() string {
	return appinfo.Display()
}
