# Cambios

## 0.2.0

- Conexión con el servidor CalDAV: descubrimiento estándar (current-user-principal, calendar-home-set), también desde la raíz del servidor con /.well-known/caldav.

- Las colecciones se separan en listas de tareas y calendarios según los componentes que admiten.

- La contraseña se guarda en el llavero del sistema (Administrador de credenciales en Windows, Secret Service en Linux); la dirección y el usuario, en la configuración del usuario.

- Aviso si la dirección usa http:// y el servidor no está en una red privada.

- Informe de diagnóstico exportable, sin dirección, usuario ni contenido.

## 0.1.1

- Windows: el icono de la app aparece también en la barra de título de la ventana (va en el recurso que carga Wails).

## 0.1.0

- Ventana de la aplicación con Wails v2: navegación entre Tareas y Calendario, tema Material 3 claro y oscuro según el sistema.

- Una sola instancia: abrir la app otra vez trae al frente la ventana existente.

- Compilación y publicación en GitHub Actions para Linux y Windows, con escaneo de secretos y prueba de arranque.
