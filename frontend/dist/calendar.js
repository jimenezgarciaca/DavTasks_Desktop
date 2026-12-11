"use strict";

// Vista de calendario con FullCalendar (MIT, vendor/). Usa prefs, campo y
// opciones de tasks.js.

const C = {
  cal: null,
  ocultos: new Set(),
  editando: null,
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

function colores() {
  // Color del servidor si lo tiene; si no, uno de la paleta que no use otro.
  const out = new Map();
  const usados = new Set();
  const sinColor = [];
  for (const c of calendarios()) {
    const m = /^#([0-9a-f]{6})/i.exec(c.color || "");
    if (m) { out.set(c.path, "#" + m[1]); usados.add("#" + m[1].toLowerCase()); } else sinColor.push(c);
  }
  const libres = PALETA.filter((p) => !usados.has(p));
  sinColor.forEach((c, i) => out.set(c.path, (libres.length ? libres : PALETA)[i % (libres.length || PALETA.length)]));
  return out;
}

function visibles() {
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
    eventClick: (info) => abrirEvento(info.event.extendedProps.ev),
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
}

async function cargarEventos(info, ok, fallo) {
  const cals = visibles();
  if (!api || !cals.length) { ok([]); return; }
  try {
    const page = await api.LoadEvents(cals, info.startStr, info.endStr);
    $("c-aviso").hidden = !page.skipped;
    setText("c-aviso", page.skipped ? page.skipped + " elementos del servidor no se han podido leer y no se muestran." : "");
    const col = colores();
    ok((page.events || []).map((ev) => ({
      id: ev.id,
      title: ev.title || "(sin título)",
      start: ev.start,
      end: ev.end,
      allDay: ev.allDay,
      color: col.get(ev.calendar),
      editable: !ev.recurring,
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
  try {
    await api.SaveEvent(edit);
    C.cal.refetchEvents();
  } catch (err) {
    info.revert();
    avisar(mensajeError(err));
    C.cal.refetchEvents();
  }
}

// --- Editor ---

function abrirEvento(ev, seleccion) {
  const nuevo = !ev;
  const dlg = $("editor-evento");
  const cals = calendarios();
  let inicio, fin, todoDia;
  if (nuevo) {
    const porDefecto = visibles()[0] || (cals[0] && cals[0].path) || "";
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

  const actualizar = () => {
    const ocurrencia = ev.recurring && f.scope.value === "occurrence";
    f.startTime.hidden = f.endTime.hidden = f.allDay.checked;
    filaRrule.hidden = f.repeat.value !== "custom" || ocurrencia;
    filaRepeticion.hidden = ocurrencia;
    f.calendar.disabled = ocurrencia;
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
    campo("Notas", f.notes),
    error,
    el("div", { class: "actions" },
      nuevo ? null : el("button", { type: "button", class: "text peligro", text: "Borrar", onclick: () => borrarEvento(ev, f.scope.value) }),
      el("span", { class: "spacer" }),
      el("button", { type: "button", class: "text", text: "Cancelar", onclick: () => dlg.close() }),
      el("button", { type: "submit", class: "filled", text: "Guardar" })));

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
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
      rrule: ocurrencia ? ev.rrule : (f.repeat.value === "custom" ? f.rrule.value.trim() : f.repeat.value),
    };
    if (!edit.calendar) {
      error.hidden = false;
      error.textContent = "No hay ningún calendario.";
      return;
    }
    error.hidden = true;
    try {
      await api.SaveEvent(edit);
      dlg.close();
      C.cal.refetchEvents();
    } catch (err) {
      error.hidden = false;
      error.textContent = mensajeError(err);
      if (/recargado/.test(error.textContent)) C.cal.refetchEvents();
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
  if (!(await confirmar(texto, "Borrar"))) return;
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
  mostrar() {
    const primera = !this.construida;
    if (primera) { construirCalendario(); this.construida = true; }
    pintarCalendarios();
    if (primera) C.cal.render();
    else { C.cal.updateSize(); C.cal.refetchEvents(); }
  },
  async sincronizar() { if (C.cal) C.cal.refetchEvents(); },
  status() {
    if (this.construida) pintarCalendarios();
  },
};
