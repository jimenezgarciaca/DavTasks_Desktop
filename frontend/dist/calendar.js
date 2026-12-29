"use strict";

// Vista de calendario con FullCalendar (MIT, vendor/). Usa prefs, campo y
// opciones de tasks.js.

const C = {
  cal: null,
  ocultos: new Set(),
  editando: null,
  suscripciones: [],
  contactos: null,
};

const PALETA = ["#6750a4", "#0b57d0", "#146c2e", "#b3261e", "#7d5260", "#8e4e00", "#006a6a", "#5d5f5f"];

const REPETICIONES_EV = [
  { v: "", t: "No se repite" },
  { v: "FREQ=DAILY", t: "Cada día" },
  { v: "FREQ=WEEKLY", t: "Cada semana" },
  { v: "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR", t: "Días laborables" },
  { v: "FREQ=MONTHLY", t: "Cada mes" },
  { v: "FREQ=YEARLY", t: "Cada año" },
  { v: "custom", t: "Personalizada (RRULE)…" },
];

function calendarios() {
  return ((estado.status && estado.status.collections) || []).filter((c) => c.events);
}

// fuentes: calendarios del servidor y suscripciones, con path y name.
function fuentes() {
  return calendarios().concat(C.suscripciones.map((x) => ({ path: x.id, name: x.name, color: x.color, readOnly: true })));
}

function nombreFuente(path) {
  const f = fuentes().find((x) => x.path === path);
  return f ? f.name : "";
}

function colores() {
  // Color del servidor si lo tiene; si no, uno de la paleta que no use otro.
  const out = new Map();
  const usados = new Set();
  const sinColor = [];
  for (const c of fuentes()) {
    const m = /^#([0-9a-f]{6})/i.exec(c.color || "");
    if (m) { out.set(c.path, "#" + m[1]); usados.add("#" + m[1].toLowerCase()); } else sinColor.push(c);
  }
  const libres = PALETA.filter((p) => !usados.has(p));
  sinColor.forEach((c, i) => out.set(c.path, (libres.length ? libres : PALETA)[i % (libres.length || PALETA.length)]));
  return out;
}

function visibles() {
  return fuentes().map((c) => c.path).filter((p) => !C.ocultos.has(p));
}

function editablesVisibles() {
  return calendarios().map((c) => c.path).filter((p) => !C.ocultos.has(p));
}

function guardarOcultos() {
  prefs.set("calendarios-ocultos", JSON.stringify([...C.ocultos]));
}

function cargarOcultos() {
  try {
    C.ocultos = new Set(JSON.parse(prefs.get("calendarios-ocultos") || "[]"));
  } catch (e) {
    C.ocultos = new Set();
  }
}

// --- Fechas ---

const pad = (n) => String(n).padStart(2, "0");
function fechaISO(d) { return d.getFullYear() + "-" + pad(d.getMonth() + 1) + "-" + pad(d.getDate()); }
function horaISO(d) { return pad(d.getHours()) + ":" + pad(d.getMinutes()); }
function local(iso) {
  // "AAAA-MM-DD" o "AAAA-MM-DDTHH:MM:SS" en hora local.
  const [f, h] = iso.split("T");
  const [y, m, d] = f.split("-").map(Number);
  const [hh, mm] = (h || "00:00").split(":").map(Number);
  return new Date(y, m - 1, d, hh, mm);
}
function masDias(d, n) { const r = new Date(d); r.setDate(r.getDate() + n); return r; }

// --- Estructura ---

function construirCalendario() {
  const vista = $("view-calendario");
  vista.classList.add("calendario");
  cargarOcultos();
  vista.replaceChildren(
    el("aside", { class: "listas", "aria-label": "Calendarios" },
      el("div", { class: "listas-titulo", text: "Calendarios" }),
      el("div", { id: "c-lista" }),
      el("div", { class: "listas-titulo subs-titulo" },
        el("span", { text: "Suscripciones" }),
        el("button", { class: "icon-button small", type: "button", title: "Añadir suscripción", text: "+", onclick: abrirSuscripcion })),
      el("div", { id: "c-subs" }),
      el("button", { class: "tonal nuevo-evento", type: "button", text: "Nuevo evento", onclick: () => abrirEvento(null) })),
    el("div", { class: "cal-main" },
      el("div", { id: "c-aviso", class: "warning", hidden: true }),
      el("div", { id: "c-cal" })));

  C.cal = new FullCalendar.Calendar($("c-cal"), {
    locale: "es",
    firstDay: 1,
    height: "100%",
    expandRows: true,
    initialView: prefs.get("vista-calendario") || "dayGridMonth",
    headerToolbar: { left: "prev,next today", center: "title", right: "dayGridMonth,timeGridWeek,timeGridDay,listMonth" },
    buttonText: { listMonth: "Agenda" },
    nowIndicator: true,
    dayMaxEvents: true,
    weekNumbers: false,
    navLinks: true,
    selectable: true,
    selectMirror: true,
    eventTimeFormat: { hour: "2-digit", minute: "2-digit", hour12: false },
    slotLabelFormat: { hour: "2-digit", minute: "2-digit", hour12: false },
    scrollTime: "08:00:00",
    events: cargarEventos,
    select: (info) => {
      C.cal.unselect();
      abrirEvento(null, info);
    },
    eventClick: (info) => {
      const ev = info.event.extendedProps.ev;
      if (ev.readOnly || ev.invited) verEvento(ev); else abrirEvento(ev);
    },
    eventDrop: moverEvento,
    eventResize: moverEvento,
    datesSet: (info) => prefs.set("vista-calendario", info.view.type),
  });
}

function pintarCalendarios() {
  const caja = $("c-lista");
  if (!caja) return;
  caja.replaceChildren();
  const col = colores();
  for (const c of calendarios()) {
    const check = el("input", { type: "checkbox", checked: !C.ocultos.has(c.path) });
    check.style.accentColor = col.get(c.path);
    check.addEventListener("change", () => {
      if (check.checked) C.ocultos.delete(c.path); else C.ocultos.add(c.path);
      guardarOcultos();
      C.cal.refetchEvents();
    });
    caja.append(el("label", { class: "check cal-item", title: c.name }, check, el("span", { text: c.name })));
  }
  if (!calendarios().length) caja.append(el("p", { class: "hint", text: "El servidor no tiene calendarios." }));

  const subs = $("c-subs");
  subs.replaceChildren();
  for (const x of C.suscripciones) {
    const check = el("input", { type: "checkbox", checked: !C.ocultos.has(x.id) });
    check.style.accentColor = col.get(x.id);
    check.addEventListener("change", () => {
      if (check.checked) C.ocultos.delete(x.id); else C.ocultos.add(x.id);
      guardarOcultos();
      C.cal.refetchEvents();
    });
    subs.append(el("div", { class: "sub-item" },
      el("label", { class: "check cal-item", title: x.name + " (solo lectura)" }, check, el("span", { text: x.name })),
      el("button", { class: "icon-button small", type: "button", title: "Quitar suscripción", text: "×", onclick: () => quitarSuscripcion(x) })));
  }
  if (!C.suscripciones.length) subs.append(el("p", { class: "hint", text: "Calendarios iCal de solo lectura." }));
}

async function cargarSuscripciones() {
  try {
    C.suscripciones = (await api.ListSubscriptions()) || [];
  } catch (e) {
    C.suscripciones = [];
  }
}

function abrirSuscripcion() {
  const dlg = $("editor-evento");
  const nombre = el("input", { type: "text", required: true, placeholder: "Festivos" });
  const url = el("input", { type: "url", required: true, spellcheck: "false", placeholder: "https://example.com/calendario.ics" });
  const error = el("p", { class: "error", hidden: true });
  const guardar = el("button", { type: "submit", class: "filled", text: "Añadir" });
  const form = el("form", { method: "dialog", class: "editor" },
    el("h2", { text: "Añadir suscripción" }),
    el("p", { class: "hint", text: "Calendario iCal publicado en una dirección (https:// o webcal://). Se muestra en solo lectura y se actualiza cada 30 minutos o al sincronizar. La dirección se guarda en el llavero del sistema porque suele llevar una clave privada." }),
    campo("Nombre", nombre),
    campo("Dirección", url),
    error,
    el("div", { class: "actions" },
      el("span", { class: "spacer" }),
      el("button", { type: "button", class: "text", text: "Cancelar", onclick: () => dlg.close() }),
      guardar));
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    error.hidden = true;
    guardar.disabled = true;
    guardar.textContent = "Comprobando…";
    try {
      const usados = new Set([...colores().values()].map((c) => c.toLowerCase()));
      const color = PALETA.find((p) => !usados.has(p)) || PALETA[C.suscripciones.length % PALETA.length];
      await api.AddSubscription(nombre.value.trim(), url.value.trim(), color);
      dlg.close();
      await cargarSuscripciones();
      pintarCalendarios();
      C.cal.refetchEvents();
    } catch (err) {
      error.hidden = false;
      error.textContent = mensajeError(err);
    } finally {
      guardar.disabled = false;
      guardar.textContent = "Añadir";
    }
  });
  dlg.replaceChildren(form);
  dlg.showModal();
  nombre.focus();
}

async function quitarSuscripcion(x) {
  if (!(await confirmar("Se quitará la suscripción «" + x.name + "». El calendario original no cambia.", "Quitar"))) return;
  try {
    await api.RemoveSubscription(x.id);
  } catch (e) {
    avisar(mensajeError(e));
  }
  C.ocultos.delete(x.id);
  guardarOcultos();
  await cargarSuscripciones();
  pintarCalendarios();
  C.cal.refetchEvents();
}

function verEvento(ev) {
  const dlg = $("editor-evento");
  const inicio = local(ev.start);
  const fin = ev.allDay ? masDias(local(ev.end), -1) : local(ev.end);
  const fecha = (d) => d.toLocaleDateString("es-ES", { weekday: "long", day: "numeric", month: "long", year: "numeric" });
  let cuando;
  if (ev.allDay) cuando = fechaISO(inicio) === fechaISO(fin) ? fecha(inicio) : fecha(inicio) + " – " + fecha(fin);
  else if (fechaISO(inicio) === fechaISO(fin)) cuando = fecha(inicio) + ", " + horaISO(inicio) + " – " + horaISO(fin);
  else cuando = fecha(inicio) + " " + horaISO(inicio) + " – " + fecha(fin) + " " + horaISO(fin);
  const filas = [["Cuándo", cuando], ["Calendario", nombreFuente(ev.calendar) + (ev.readOnly ? " (solo lectura)" : "")]];
  if (ev.recurring) filas.push(["Repetición", "Se repite"]);
  if (ev.location) filas.push(["Lugar", ev.location]);
  if (ev.invited) filas.push(["Organiza", ev.organizer], ["Asistentes", (ev.guests || []).map(textoInvitado).join("\n")]);
  if (ev.notes) filas.push(["Notas", ev.notes]);
  const dl = el("dl", { class: "datos" });
  for (const [k, v] of filas) dl.append(el("dt", { text: k }), el("dd", { class: "multilinea", text: v }));
  dlg.replaceChildren(el("form", { method: "dialog", class: "editor" },
    el("h2", { text: ev.title || "(sin título)" }),
    dl,
    ev.invited ? el("p", { class: "hint", text: "Lo organiza otra persona: aquí no se puede cambiar. Responde a la invitación desde el correo." }) : null,
    el("div", { class: "actions" },
      ev.invited ? el("button", { type: "button", class: "text peligro", text: "Borrar", onclick: () => borrarEvento(ev, "series") }) : null,
      el("span", { class: "spacer" }),
      el("button", { type: "submit", class: "filled", text: "Cerrar" }))));
  dlg.showModal();
}

async function cargarEventos(info, ok, fallo) {
  const cals = visibles();
  if (!api || !cals.length) { ok([]); return; }
  try {
    const page = await api.LoadEvents(cals, info.startStr, info.endStr);
    const avisos = (page.warnings || []).slice();
    if (page.skipped) avisos.push(page.skipped + " elementos no se han podido leer y no se muestran.");
    $("c-aviso").hidden = !avisos.length;
    setText("c-aviso", avisos.join(" · "));
    const col = colores();
    ok((page.events || []).map((ev) => ({
      id: ev.id,
      title: ev.title || "(sin título)",
      start: ev.start,
      end: ev.end,
      allDay: ev.allDay,
      color: col.get(ev.calendar),
      editable: !ev.recurring && !ev.readOnly && !ev.invited,
      extendedProps: { ev },
    })));
  } catch (e) {
    avisar(mensajeError(e));
    fallo(e);
  }
}

// Arrastrar o estirar: solo para eventos que no se repiten.
async function moverEvento(info) {
  const ev = info.event.extendedProps.ev;
  const e = info.event;
  const fin = e.end || (e.allDay ? masDias(e.start, 1) : new Date(e.start.getTime() + 3600000));
  const edit = {
    href: ev.href, calendar: ev.calendar, scope: "series",
    title: ev.title, location: ev.location, notes: ev.notes, rrule: ev.rrule,
    allDay: e.allDay,
    start: e.allDay ? fechaISO(e.start) : fechaISO(e.start) + "T" + horaISO(e.start),
    end: e.allDay ? fechaISO(fin) : fechaISO(fin) + "T" + horaISO(fin),
  };
  const n = (ev.guests || []).length;
  if (n && !(await confirmar("Se enviará el cambio por correo a " + cuantos(n) + ".", "Mover y enviar"))) {
    info.revert();
    return;
  }
  try {
    await api.SaveEvent(edit);
    C.cal.refetchEvents();
  } catch (err) {
    info.revert();
    avisar(mensajeError(err));
    C.cal.refetchEvents();
  }
}

// --- Invitados ---

const RESPUESTAS = { accepted: "acepta", declined: "no asiste", tentative: "quizá" };

function cuantos(n) { return n === 1 ? "1 invitado" : n + " invitados"; }

function textoInvitado(g) {
  const quien = g.name && g.name !== g.email ? g.name + " (" + g.email + ")" : g.email;
  return quien + (g.failed ? " · correo no enviado" : RESPUESTAS[g.status] ? " · " + RESPUESTAS[g.status] : "");
}

// Correos de los contactos, para sugerirlos. Se leen la primera vez que hacen falta.
function correosContactos() {
  if (!C.contactos) {
    C.contactos = (async () => {
      const out = [];
      for (const libro of (await api.ListAddressBooks()) || []) {
        const page = await api.LoadContacts(libro.path);
        for (const c of page.contacts || []) for (const m of c.emails || []) out.push({ name: c.name, email: m.value });
      }
      return out;
    })().catch(() => { C.contactos = null; return []; });
  }
  return C.contactos;
}

// campoInvitados devuelve la fila y una función que da la lista, o null si no se puede editar.
function campoInvitados(ev, alCambiar) {
  const lista = (ev.guests || []).slice();
  const caja = el("div", { class: "invitados" });
  const sugerencias = el("datalist", { id: "correos-contactos" });
  const entrada = el("input", { type: "text", list: "correos-contactos", spellcheck: "false", autocomplete: "off", placeholder: "correo@example.com" });
  const anadir = el("button", { type: "button", class: "tonal", text: "Añadir" });
  const fila = el("div", { class: "fila-invitado" }, entrada, anadir, sugerencias);
  const nota = el("p", { class: "hint" });
  let conocidos = [];

  const pintar = () => {
    caja.replaceChildren(...lista.map((g, i) => el("div", { class: "invitado" + (g.failed ? " fallo" : "") },
      el("span", { text: textoInvitado(g) }),
      el("button", { type: "button", class: "icon-button small", title: "Quitar a " + g.email, text: "×", onclick: () => { lista.splice(i, 1); pintar(); } }))));
    alCambiar(lista.length);
  };
  // Devuelve si lo escrito era válido (o no había nada).
  const incluir = () => {
    const email = entrada.value.trim();
    if (!email) return true;
    if (!/^[^\s@<>"(),;:]+@[^\s@<>"(),;:]+$/.test(email)) {
      nota.textContent = "«" + email + "» no es un correo válido.";
      return false;
    }
    if (!lista.some((g) => g.email.toLowerCase() === email.toLowerCase())) {
      const c = conocidos.find((x) => x.email.toLowerCase() === email.toLowerCase());
      lista.push({ email, name: c ? c.name : "" });
    }
    entrada.value = "";
    explicar();
    pintar();
    return true;
  };
  const explicar = () => {
    nota.textContent = "El servidor envía la invitación al guardar, y un aviso si cambian la fecha o la repetición. Las respuestas llegan a tu correo.";
  };
  anadir.addEventListener("click", incluir);
  entrada.addEventListener("keydown", (e) => {
    if (e.key === "Enter") { e.preventDefault(); incluir(); }
  });
  explicar();
  pintar();
  api.OwnAddress().then((yo) => {
    if (yo) return;
    fila.hidden = true;
    nota.textContent = "Para invitar, tu usuario necesita un correo en el panel de Davis.";
  });
  correosContactos().then((cs) => {
    conocidos = cs;
    sugerencias.replaceChildren(...cs.map((c) => el("option", { value: c.email }, c.name)));
  });
  // Sin <label>: al pulsar el título se activaría el primer botón de quitar.
  return { nodo: el("div", { class: "field" }, el("span", { text: "Invitados" }), caja, fila, nota), incluir, lista: () => lista.map((g) => ({ email: g.email, name: g.name || "" })) };
}

// --- Editor ---

function abrirEvento(ev, seleccion) {
  const nuevo = !ev;
  const dlg = $("editor-evento");
  const cals = calendarios();
  let inicio, fin, todoDia;
  if (nuevo) {
    const porDefecto = editablesVisibles()[0] || (cals[0] && cals[0].path) || "";
    if (seleccion) {
      inicio = seleccion.start; fin = seleccion.end; todoDia = seleccion.allDay;
    } else {
      const ahora = new Date();
      inicio = new Date(ahora.getFullYear(), ahora.getMonth(), ahora.getDate(), ahora.getHours() + 1, 0);
      fin = new Date(inicio.getTime() + 3600000);
      todoDia = false;
    }
    ev = { calendar: porDefecto, title: "", location: "", notes: "", rrule: "", recurring: false };
  } else {
    inicio = local(ev.start);
    fin = local(ev.end);
    todoDia = ev.allDay;
  }
  // En pantalla, el último día incluido; iCalendar guarda el día siguiente.
  const finVisible = todoDia ? masDias(fin, -1) : fin;

  const f = {
    title: el("input", { type: "text", value: ev.title, required: true }),
    calendar: el("select", {}, cals.map((c) => el("option", { value: c.path, selected: c.path === ev.calendar }, c.name))),
    allDay: el("input", { type: "checkbox", checked: todoDia }),
    startDate: el("input", { type: "date", value: fechaISO(inicio), required: true }),
    startTime: el("input", { type: "time", value: horaISO(inicio) }),
    endDate: el("input", { type: "date", value: fechaISO(finVisible < inicio ? inicio : finVisible), required: true }),
    endTime: el("input", { type: "time", value: horaISO(fin) }),
    repeat: el("select", {}, opciones(REPETICIONES_EV, REPETICIONES_EV.some((r) => r.v === ev.rrule) ? ev.rrule : "custom")),
    rrule: el("input", { type: "text", value: ev.rrule || "", spellcheck: "false", placeholder: "FREQ=MONTHLY;BYDAY=1MO" }),
    location: el("input", { type: "text", value: ev.location || "" }),
    notes: el("textarea", { rows: "3" }),
    scope: el("select", {}, opciones([{ v: "occurrence", t: "Solo esta ocurrencia" }, { v: "series", t: "Toda la serie" }], "occurrence")),
  };
  f.notes.value = ev.notes || "";
  const filaRrule = campo("Regla (RRULE)", f.rrule);
  const filaScope = campo("Aplicar a", f.scope);
  filaScope.hidden = !ev.recurring;
  const filaRepeticion = campo("Repetición", f.repeat);
  const filaCalendario = campo("Calendario", f.calendar);
  const guardar = el("button", { type: "submit", class: "filled", text: "Guardar" });
  const teniaInvitados = (ev.guests || []).length > 0;
  const inv = campoInvitados(ev, (n) => { guardar.textContent = n || teniaInvitados ? "Guardar y enviar" : "Guardar"; });

  const actualizar = () => {
    const ocurrencia = ev.recurring && f.scope.value === "occurrence";
    f.startTime.hidden = f.endTime.hidden = f.allDay.checked;
    filaRrule.hidden = f.repeat.value !== "custom" || ocurrencia;
    filaRepeticion.hidden = ocurrencia;
    // Con invitados no se cambia de calendario: recibirían una cancelación.
    f.calendar.disabled = ocurrencia || teniaInvitados;
    // Los invitados son de toda la serie.
    inv.nodo.hidden = ocurrencia;
    // Cambiar entre día completo y con hora solo en eventos sin repetición.
    f.allDay.disabled = ev.recurring;
  };
  f.repeat.addEventListener("change", () => {
    if (f.repeat.value !== "custom") f.rrule.value = f.repeat.value;
    actualizar();
  });
  f.scope.addEventListener("change", actualizar);
  f.allDay.addEventListener("change", actualizar);
  f.startDate.addEventListener("change", () => {
    if (f.endDate.value < f.startDate.value) f.endDate.value = f.startDate.value;
  });
  actualizar();

  const error = el("p", { class: "error", hidden: true });
  const form = el("form", { method: "dialog", class: "editor" },
    el("h2", { text: nuevo ? "Nuevo evento" : "Editar evento" }),
    filaScope,
    campo("Título", f.title),
    filaCalendario,
    el("label", { class: "check" }, f.allDay, "Todo el día"),
    el("div", { class: "fila2" }, campo("Empieza", el("div", { class: "fecha-hora" }, f.startDate, f.startTime)),
      campo("Termina", el("div", { class: "fecha-hora" }, f.endDate, f.endTime))),
    filaRepeticion, filaRrule,
    campo("Lugar", f.location),
    inv.nodo,
    campo("Notas", f.notes),
    error,
    el("div", { class: "actions" },
      nuevo ? null : el("button", { type: "button", class: "text peligro", text: "Borrar", onclick: () => borrarEvento(ev, f.scope.value) }),
      el("span", { class: "spacer" }),
      el("button", { type: "button", class: "text", text: "Cancelar", onclick: () => dlg.close() }),
      guardar));

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    if (!inv.nodo.hidden && !inv.incluir()) return;
    const allDay = f.allDay.checked;
    let start, end;
    if (allDay) {
      start = f.startDate.value;
      end = fechaISO(masDias(local(f.endDate.value), 1));
    } else {
      start = f.startDate.value + "T" + (f.startTime.value || "00:00");
      end = f.endDate.value + "T" + (f.endTime.value || f.startTime.value || "00:00");
    }
    if (local(end) < local(start)) {
      error.hidden = false;
      error.textContent = "El fin es anterior al inicio.";
      return;
    }
    const ocurrencia = ev.recurring && f.scope.value === "occurrence";
    const edit = {
      href: ev.href || "",
      calendar: f.calendar.value,
      scope: ev.recurring ? f.scope.value : "series",
      recurrenceId: ev.recurrenceId || "",
      occurrenceStart: ev.recurring && !ocurrencia ? ev.start : "",
      title: f.title.value.trim(),
      location: f.location.value.trim(),
      notes: f.notes.value,
      allDay,
      start,
      end,
      guests: ocurrencia ? null : inv.lista(),
      rrule: ocurrencia ? ev.rrule : (f.repeat.value === "custom" ? f.rrule.value.trim() : f.repeat.value),
    };
    if (!edit.calendar) {
      error.hidden = false;
      error.textContent = "No hay ningún calendario.";
      return;
    }
    error.hidden = true;
    guardar.disabled = true;
    try {
      await api.SaveEvent(edit);
      dlg.close();
      C.cal.refetchEvents();
    } catch (err) {
      error.hidden = false;
      error.textContent = mensajeError(err);
      if (/recargado/.test(error.textContent)) C.cal.refetchEvents();
    } finally {
      guardar.disabled = false;
    }
  });

  dlg.replaceChildren(form);
  dlg.showModal();
  f.title.focus();
}

async function borrarEvento(ev, scope) {
  const ocurrencia = ev.recurring && scope === "occurrence";
  const texto = ocurrencia ? "Se borrará esta ocurrencia de «" + ev.title + "»."
    : ev.recurring ? "Se borrará la serie completa de «" + ev.title + "»." : "Se borrará «" + ev.title + "».";
  const n = (ev.guests || []).length;
  const correo = ev.invited ? " El servidor avisará a quien lo organiza de que no asistes."
    : n ? " El servidor enviará la cancelación por correo a " + cuantos(n) + "." : "";
  if (!(await confirmar(texto + correo, "Borrar"))) return;
  try {
    await api.DeleteEvent(ev.href, ocurrencia ? "occurrence" : "series", ocurrencia ? ev.recurrenceId : "");
    $("editor-evento").close();
  } catch (e) {
    avisar(mensajeError(e));
  }
  C.cal.refetchEvents();
}

// --- Registro ---

vistas.calendario = {
  construida: false,
  listo: null,
  async mostrar() {
    if (!this.listo) {
      // FullCalendar pide los eventos al crearse: antes hay que tener las suscripciones.
      this.listo = cargarSuscripciones().then(() => {
        construirCalendario();
        this.construida = true;
        pintarCalendarios();
        C.cal.render();
      });
      return this.listo;
    }
    await this.listo;
    pintarCalendarios();
    C.cal.updateSize();
    C.cal.refetchEvents();
  },
  async sincronizar() {
    await api.RefreshSubscriptions();
    if (C.cal) C.cal.refetchEvents();
  },
  status() {
    if (this.construida) pintarCalendarios();
  },
  refrescar() { if (this.construida) C.cal.refetchEvents(); },
};
