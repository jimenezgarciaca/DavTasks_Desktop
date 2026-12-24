# DavTasks Desktop

Aplicación de escritorio para gestionar tareas (VTODO), calendario (VEVENT) y contactos (vCard) de un servidor CalDAV y CardDAV como [Davis](https://github.com/tchapi/davis). Compatible con la forma en que DavTasks guarda las tareas en Android.

Estado: versión 1.5. Tareas (listas, subtareas, repeticiones, alta rápida, filtros, orden y etiquetas), calendario (mes, semana, día, agenda; eventos con repetición), contactos (libretas CardDAV, vCard 3.0 y 4.0), suscripciones iCal de solo lectura y avisos del sistema con la app abierta.

## Descarga

Binarios en la release `ultima`: `davtasks-desktop-linux-amd64` y `davtasks-desktop-windows-amd64.exe`.

- Linux: necesita WebKitGTK 4.1 (`sudo apt install libwebkit2gtk-4.1-0`). Compilado en Ubuntu 24.04.

- Windows: necesita WebView2, incluido en Windows 10 y 11 actualizados. El ejecutable no va firmado, así que SmartScreen avisa la primera vez.

## Compilación

Go 1.26 y [Wails v2](https://wails.io), sin la CLI de Wails. Los pasos exactos están en `.github/scripts/build.sh`.

## Licencia

MIT. Ver `LICENSE`.

Incluye [FullCalendar](https://fullcalendar.io) 6.1.22 (MIT) en `frontend/dist/vendor/`, con su licencia.
