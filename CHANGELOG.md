# Cambios

## 1.6.0

- Invitados en los eventos, con los correos de los contactos como sugerencia. El servidor envía por correo la invitación, los cambios de fecha o de repetición y la cancelación. La respuesta de cada invitado llega al correo, no al calendario.

- Los eventos que organiza otra persona se muestran sin poder cambiarlos. Un evento con invitados no se puede pasar a otro calendario.

- Se avisa antes de mover o borrar un evento con invitados.

## 1.5.0

- Contactos: libretas CardDAV del mismo servidor, lista con búsqueda por nombre, empresa, correo o teléfono, y ficha con correos, teléfonos, direcciones, cumpleaños y notas. Alta, edición y borrado con `If-Match`.

- Al guardar solo se reescriben las líneas del vCard que cambian; foto, grupos, categorías, etiquetas propias y campos de otras apps se conservan tal cual. Los contactos nuevos se crean en vCard 3.0. Los vCard 2.1 se muestran en solo lectura.

## 1.4.0

- Lectura periódica más ligera: antes de descargar una lista o un calendario se pide su `getctag` (o su `sync-token`); si no ha cambiado, se usa lo ya leído. Sincronizar a mano vuelve a descargarlo todo.

- Los avisos de eventos consultan un intervalo por días enteros, para que no cambie en cada lectura.

- Los eventos que se guardan llevan un `VTIMEZONE` por cada zona que usan, generado con las reglas vigentes de la zona. Si una zona no sigue una regla anual estable, se escribe como antes, solo con el nombre.

## 1.3.1

- Papelera en las tareas completadas (al pasar el ratón) para borrarlas sin abrir el editor, con la misma confirmación.

## 1.3.0

- "Borrar completadas…" en el panel lateral: borra de la lista abierta las completadas hace más de 1 o de 3 meses, tras confirmar cuántas son.

- "Revisar" en el diálogo: lista de las que se borran, con su fecha de finalización, y de las que se conservan con el motivo.

- La antigüedad se mide por `COMPLETED` o, si falta, por `LAST-MODIFIED`; sin ninguna de las dos, no se borra. No se borran repetitivas sin final (`COUNT` o `UNTIL`), ocurrencias sueltas (`RECURRENCE-ID`) ni tareas con subtareas que no se borran.

- Borrado una a una con `If-Match`: lo que cambió en el servidor desde la confirmación no se borra y se cuenta como fallido.

## 1.2.0

- Etiquetas existentes (de todas las listas leídas) como sugerencias en el alta rápida y en el editor; una etiqueta que no existe se crea.

- Alta rápida: al escribir `#`, sugerencias por inicio de palabra; Tab acepta y las flechas eligen. Una variación de mayúsculas o tildes (`#pitagoras`) se guarda con la grafía existente (`PITÁGORAS`); una errata (`#ptagoras`) se marca en la vista previa y se corrige con un clic.

- Editor: etiquetas como fichas, con sugerencias e "Crear etiqueta".

- Los desplegables de filtro se abren por encima del panel lateral: sin doble barra de scroll. El de etiquetas tiene buscador cuando hay más de 15.

## 1.1.1

- Desplegables de filtro: flecha hacia un lado cerrado y hacia abajo abierto; volver a pulsar el botón lo cierra (antes se volvía a abrir).

- El buscador va encima de "Filtrar" y no cuenta como filtro: "Quitar" no lo borra y no se guarda al cerrar la app.

- Etiquetas sin "#" en el filtro.

## 1.1.0

- Filtros de tareas en el panel lateral: búsqueda (título, notas y etiquetas, sin distinguir tildes), vencimiento (vencidas, hoy, próximos 7 días, este mes, próximo mes, sin fecha), prioridad y etiquetas. Cada desplegable admite varias opciones; dentro de un filtro basta una, entre filtros se exigen todas.

- Orden por vencimiento, prioridad, título o el manual de DavTasks, también en el panel.

- El filtro y el orden se recuerdan por lista. Solo cambian la vista: no se escribe nada en el servidor.

- Una tarea que no cumple los filtros se muestra atenuada si alguna de sus subtareas los cumple.

- El cuadro de alta queda fijo arriba y solo la lista hace scroll.

## 1.0.1

- Compilado con Go 1.26.12 en lugar de 1.26.0, con las correcciones de seguridad acumuladas. Sin cambios en la app.

## 1.0.0

- Avisos del sistema con la app abierta: alarmas de eventos (VALARM, por ocurrencia), recordatorios de tareas, tareas con hora de vencimiento y resumen diario a las 9:00 de las tareas de hoy y vencidas. Más de tres avisos a la vez se agrupan en uno.

- Se respetan el pospuesto y el último aviso atendido que escribe DavTasks, para no repetir en el escritorio lo ya atendido en el móvil.

- Lectura del servidor cada 5 minutos, con refresco de la vista abierta.

- Ajustes: activar o desactivar los avisos y probarlos.

- Lista de tareas con más contraste: cada tarea en su tarjeta, prioridad en el color del círculo como en DavTasks, fecha vencida y de hoy resaltadas, etiquetas con #.

## 0.5.0

- Suscripciones a calendarios iCal por URL (https:// o webcal://), en solo lectura: festivos, calendarios compartidos por enlace. Se actualizan cada 30 minutos o al sincronizar.

- La dirección de cada suscripción se guarda en el llavero del sistema; el fichero de configuración solo lleva el nombre y el color.

- http:// solo se admite si el destino está en la red privada. Se rechazan las redirecciones de https a http y los ficheros de más de 20 MB.

- Si una suscripción no se puede descargar, se muestra la última copia y un aviso.

## 0.4.0

- Calendario con vistas de mes, semana, día y agenda (FullCalendar 6.1.22), en español y con la semana empezando en lunes.

- Calendarios que se pueden ocultar; se usa el color del servidor si lo tiene.

- Repeticiones expandidas en la app: RRULE, RDATE, EXDATE y excepciones (RECURRENCE-ID), con la zona horaria de cada evento.

- Crear, editar y borrar eventos. En una serie se elige entre la ocurrencia (crea una excepción o un EXDATE) y la serie entera; al mover la serie desde una ocurrencia se desplazan también sus excepciones.

- Arrastrar y estirar en eventos sin repetición. Las alarmas, asistentes y propiedades de otras apps se conservan.

## 0.3.0

- Tareas: listas, subtareas plegables, prioridad, fechas de inicio y vencimiento con o sin hora, etiquetas, notas y repeticiones.

- Formato compatible con DavTasks para Android: subtareas (RELATED-TO), orden, prioridad, posponer y alarmas se conservan; las propiedades que la app no entiende no se tocan.

- Completar una tarea repetitiva la adelanta a la siguiente fecha con las mismas reglas que DavTasks, incluido "repetir desde la finalización" (X-DAVTASKS-REPEAT-FROM).

- Escrituras condicionales (If-Match): si la tarea ha cambiado en el servidor, no se sobrescribe; se recarga y se avisa.

- Alta rápida con la sintaxis de DavTasks (#etiqueta, @fecha, +Lista, !prioridad, *repetición), vista previa y varias tareas a la vez, una por línea.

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
