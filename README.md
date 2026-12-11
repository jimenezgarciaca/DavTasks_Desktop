# DavTasks Desktop

Aplicación de escritorio para gestionar tareas (VTODO) y calendario (VEVENT) de un servidor CalDAV como [Davis](https://github.com/tchapi/davis). Compatible con la forma en que DavTasks guarda las tareas en Android.

Estado: versión 0.1, solo la ventana. La conexión con el servidor llega en la 0.2.

## Descarga

Binarios en la release `ultima`: `davtasks-desktop-linux-amd64` y `davtasks-desktop-windows-amd64.exe`.

- Linux: necesita WebKitGTK 4.1 (`sudo apt install libwebkit2gtk-4.1-0`). Compilado en Ubuntu 24.04.

- Windows: necesita WebView2, incluido en Windows 10 y 11 actualizados. El ejecutable no va firmado, así que SmartScreen avisa la primera vez.

## Compilación

Go 1.26 y [Wails v2](https://wails.io), sin la CLI de Wails. Los pasos exactos están en `.github/scripts/build.sh`.

## Licencia

MIT. Ver `LICENSE`.
