"use strict";

// Vista de tareas. Todo el texto del servidor se pinta con textContent (el()).

const T = {
  list: null,
  tasks: [],
  filtros: null, // Filtros.vacio() de la lista actual (se guarda por lista)
  busqueda: "", // texto del buscador: no es un filtro y no se guarda
  loading: false,
  editing: null,
  menu: null, // desplegable abierto
};

const prefs = {
  get(k) { try { return localStorage.getItem(k); } catch (e) { return null; } },
  set(k, v) { try { localStorage.setItem(k, v); } catch (e) { /* sin almacenamiento */ } },
};

const PRIORIDADES = [
  { v: 0, t: "Ninguna" }, { v: 1, t: "Alta" }, { v: 5, t: "Media" }, { v: 9, t: "Baja" },
];
const REPETICIONES = [
  { v: "", t: "No se repite" },
  { v: "FREQ=DAILY", t: "Cada día" },
  { v: "FREQ=WEEKLY", t: "Cada semana" },
  { v: "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR", t: "Días laborables" },
  { v: "FREQ=MONTHLY", t: "Cada mes" },
  { v: "FREQ=YEARLY", t: "Cada año" },
  { v: "custom", t: "Personalizada (RRULE)…" },
];

function priorityClass(p) {
  if (p >= 1 && p <= 4) return "alta";
  if (p === 5) return "media";
  if (p >= 6 && p <= 9) return "baja";
  return "";
}

function hoyISO() {
  const d = new Date();
  return d.getFullYear() + "-" + String(d.getMonth() + 1).padStart(2, "0") + "-" + String(d.getDate()).padStart(2, "0");
}

function sumarDias(iso, n) {
  const [y, m, d] = iso.split("-").map(Number);
  const f = new Date(y, m - 1, d + n);
  return f.getFullYear() + "-" + String(f.getMonth() + 1).padStart(2, "0") + "-" + String(f.getDate()).padStart(2, "0");
}

function textoFecha(dv) {
  if (!dv || !dv.date) return "";
  const hoy = hoyISO();
  let t;
  if (dv.date === hoy) t = "hoy";
  else if (dv.date === sumarDias(hoy, 1)) t = "mañana";
  else if (dv.date === sumarDias(hoy, -1)) t = "ayer";
  else {
    const [y, m, d] = dv.date.split("-").map(Number);
    const f = new Date(y, m - 1, d);
    const opts = { day: "numeric", month: "short" };
    if (y !== new Date().getFullYear()) opts.year = "numeric";
    t = f.toLocaleDateString("es-ES", opts);
  }
  return dv.time ? t + " " + dv.time : t;
}

function vencida(task) {
  if (task.completed || !task.due || !task.due.date) return false;
  const hoy = hoyISO();
  if (task.due.date < hoy) return true;
  if (task.due.date > hoy || !task.due.time) return false;
  const ahora = new Date();
  const hhmm = String(ahora.getHours()).padStart(2, "0") + ":" + String(ahora.getMinutes()).padStart(2, "0");
  return task.due.time < hhmm;
}

function listasDeTareas() {
  return ((estado.status && estado.status.collections) || []).filter((c) => c.tasks);
}

function nombreLista(path) {
  const c = listasDeTareas().find((x) => x.path === path);
  return c ? c.name : "";
}

// --- Estructura de la vista ---

function construirVista() {
  const vista = $("view-tareas");
  vista.classList.add("tareas");
  vista.replaceChildren(
    el("aside", { class: "listas panel-filtros", "aria-label": "Listas y filtros" },
      el("div", { class: "listas-titulo", text: "Listas" }),
      el("nav", { id: "t-listas" }),
      el("label", { class: "buscar" },
        iconoSVG("M15.5 14h-.79l-.28-.27a6.5 6.5 0 1 0-.7.7l.27.28v.79l5 4.99L20.49 19l-4.99-5zm-6 0a4.5 4.5 0 1 1 0-9 4.5 4.5 0 0 1 0 9z"),
        el("span", { class: "oculto", text: "Buscar" }),
        el("input", { type: "search", id: "t-buscar", placeholder: "Buscar", spellcheck: "false", oninput: buscar })),
      el("div", { class: "filtros-titulo" },
        el("span", { id: "t-recuento", text: "Filtrar" }),
        el("button", { type: "button", class: "text small", id: "t-quitar", text: "Quitar", onclick: quitarFiltros })),
      desplegable("vencimiento", "Vencimiento"),
      desplegable("prioridad", "Prioridad"),
      desplegable("etiquetas", "Etiquetas"),
      el("label", { class: "check small" },
        el("input", { type: "checkbox", id: "t-completadas", onchange: (e) => cambiarFiltro({ completadas: e.target.checked }) }),
        "Mostrar completadas"),
      el("div", { class: "separador" }),
      desplegable("orden", "Orden")),
    el("div", { class: "tareas-main" },
      el("div", { class: "cabecera-fija" },
        el("form", { id: "t-alta", class: "alta-rapida", onsubmit: altaRapida },
          el("textarea", { id: "t-alta-texto", rows: "1", placeholder: "Nueva tarea  ·  @mañana 17:30  #etiqueta  !!  *semanal  +Lista",
            oninput: vistaPrevia, onkeydown: teclaAlta, spellcheck: "false" }),
          el("button", { class: "icon-button", type: "button", title: "Ayuda de la sintaxis", onclick: () => { $("t-ayuda").hidden = !$("t-ayuda").hidden; } },
            iconoSVG("M11 18h2v-2h-2v2zm1-16a10 10 0 1 0 0 20 10 10 0 0 0 0-20zm0 18a8 8 0 1 1 0-16 8 8 0 0 1 0 16zm0-14a4 4 0 0 0-4 4h2a2 2 0 1 1 4 0c0 2-3 1.75-3 5h2c0-2.25 3-2.5 3-5a4 4 0 0 0-4-4z")),
          el("button", { class: "icon-button", type: "button", title: "Nueva tarea con formulario", onclick: () => abrirEditor(null) },
            iconoSVG("M3 17.25V21h3.75L17.8 9.94l-3.75-3.75zM20.7 7.04a1 1 0 0 0 0-1.41l-2.34-2.34a1 1 0 0 0-1.41 0l-1.83 1.83 3.75 3.75z")),
          el("button", { class: "filled", type: "submit", id: "t-alta-boton", text: "Añadir" })),
        el("div", { id: "t-ayuda", class: "ayuda", hidden: true },
          ["#etiqueta  ·  #(dos palabras)",
            "@hoy  @mañana  @pasado  @lunes  @finde  @3d  @2s  @15/12  @17:30",
            "+Lista  ·  +(Lista con espacios)",
            "!  !!  !!!  (baja, media, alta)  ·  !alta",
            "*diaria  *semanal  *mensual  *anual  *laborables  *lunes,jueves  *2s",
            "\\#texto deja el símbolo en el título  ·  una tarea por línea para crear varias (Mayús+Intro)"]
            .map((t) => el("div", { text: t }))),
        el("div", { id: "t-previa", class: "previa" }),
        el("div", { id: "t-aviso", class: "warning", hidden: true })),
      el("ul", { id: "t-lista", class: "task-list" })));
  document.addEventListener("mousedown", (e) => {
    if (T.menu && !T.menu.parentNode.contains(e.target)) cerrarMenu();
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && T.menu) { e.stopPropagation(); cerrarMenu(); }
  }, true);
}

// --- Filtros (solo la vista; nada va al servidor) ---

function claveFiltros() { return "filtros:" + (T.list || ""); }

function cargarFiltros() {
  let guardado = null;
  try { guardado = JSON.parse(prefs.get(claveFiltros()) || "null"); } catch (e) { guardado = null; }
  T.filtros = Object.assign(Filtros.normalizar(guardado), { texto: "" });
  const c = $("t-completadas");
  if (c) c.checked = T.filtros.completadas;
}

function guardarFiltros() {
  prefs.set(claveFiltros(), JSON.stringify(T.filtros));
}

function cambiarFiltro(cambios) {
  T.filtros = Object.assign({}, T.filtros, cambios);
  guardarFiltros();
  pintar();
}

function quitarFiltros() {
  const orden = T.filtros.orden;
  T.filtros = Object.assign(Filtros.vacio(), { orden });
  $("t-completadas").checked = false;
  guardarFiltros();
  pintar();
}

let buscarTimer = null;
function buscar(e) {
  clearTimeout(buscarTimer);
  const v = e.target.value;
  buscarTimer = setTimeout(() => { T.busqueda = v; pintar(); }, 150);
}

// desplegable crea el botón de un filtro; el menú se construye al abrirlo.
function desplegable(tipo, etiqueta) {
  const boton = el("button", { type: "button", class: "desplegable-boton", id: "t-dd-" + tipo, "aria-haspopup": "true", "aria-expanded": "false",
    onclick: (e) => { e.stopPropagation(); T.menu && T.menu.dataset.tipo === tipo ? cerrarMenu() : abrirMenu(tipo, boton); } },
    el("span", { class: "valor" }), iconoSVG("M10 7l5 5-5 5z"));
  return el("div", { class: "desplegable" }, el("span", { class: "desplegable-etiqueta", text: etiqueta }), boton);
}

function opcionesDe(tipo) {
  const r = Filtros.recuentos(T.tasks, T.filtros, new Date());
  switch (tipo) {
    case "vencimiento": return Filtros.VENCIMIENTO.map((o) => ({ id: o.id, texto: o.texto, n: r.vencimiento[o.id] }));
    case "prioridad": return Filtros.PRIORIDAD.map((o) => ({ id: o.id, texto: o.texto, n: r.prioridad[o.id] }));
    case "etiquetas": {
      const ops = r.etiquetas.map((e) => ({ id: e.nombre, texto: e.nombre, n: e.n }));
      // Una etiqueta elegida que ya no usa ninguna tarea sigue en el menú para poder quitarla.
      for (const e of T.filtros.etiquetas) {
        if (!ops.some((o) => Filtros.sinTildes(o.id) === Filtros.sinTildes(e))) ops.push({ id: e, texto: e, n: 0 });
      }
      return ops;
    }
    case "orden": return Filtros.ORDEN.map((o) => ({ id: o.id, texto: o.texto }));
    default: return [];
  }
}

function elegidas(tipo) {
  if (tipo === "orden") return [T.filtros.orden];
  return T.filtros[tipo];
}

function abrirMenu(tipo, boton) {
  cerrarMenu();
  const multiple = tipo !== "orden";
  const menu = el("div", { class: "menu-filtro", role: multiple ? "group" : "radiogroup", "aria-label": boton.parentNode.firstChild.textContent });
  menu.dataset.tipo = tipo;
  const ops = opcionesDe(tipo);
  if (!ops.length) menu.append(el("p", { class: "hint", text: "Ninguna tarea tiene etiquetas." }));
  for (const o of ops) {
    const marcada = elegidas(tipo).some((x) => tipo === "etiquetas" ? Filtros.sinTildes(x) === Filtros.sinTildes(o.id) : x === o.id);
    const input = el("input", { type: multiple ? "checkbox" : "radio", name: "menu-" + tipo, checked: marcada });
    input.addEventListener("change", () => {
      if (!multiple) {
        cambiarFiltro({ orden: o.id });
        cerrarMenu();
        return;
      }
      const actual = elegidas(tipo).filter((x) => tipo === "etiquetas" ? Filtros.sinTildes(x) !== Filtros.sinTildes(o.id) : x !== o.id);
      if (input.checked) actual.push(o.id);
      cambiarFiltro({ [tipo]: actual });
    });
    menu.append(el("label", { class: "menu-opcion" }, input, el("span", { class: "texto", text: o.texto }),
      o.n === undefined ? null : el("span", { class: "n", text: String(o.n) })));
  }
  if (multiple && elegidas(tipo).length) {
    menu.append(el("button", { type: "button", class: "text small menu-limpiar", text: "Quitar este filtro",
      onclick: () => { cambiarFiltro({ [tipo]: [] }); cerrarMenu(); } }));
  }
  boton.parentNode.append(menu);
  boton.setAttribute("aria-expanded", "true");
  T.menu = menu;
  const primero = menu.querySelector("input");
  if (primero) primero.focus();
}

function cerrarMenu() {
  if (!T.menu) return;
  const boton = T.menu.parentNode && T.menu.parentNode.querySelector(".desplegable-boton");
  if (boton) boton.setAttribute("aria-expanded", "false");
  T.menu.remove();
  T.menu = null;
}

function textoDesplegable(tipo) {
  const sel = elegidas(tipo);
  if (tipo === "orden") return (Filtros.ORDEN.find((o) => o.id === sel[0]) || Filtros.ORDEN[0]).texto;
  if (!sel.length) return "Todas";
  const nombres = tipo === "etiquetas" ? sel.slice()
    : sel.map((id) => ((tipo === "vencimiento" ? Filtros.VENCIMIENTO : Filtros.PRIORIDAD).find((o) => o.id === id) || {}).texto);
  return nombres.join(", ");
}

function pintarFiltros(total, mostradas) {
  for (const tipo of ["vencimiento", "prioridad", "etiquetas", "orden"]) {
    const b = $("t-dd-" + tipo);
    if (!b) continue;
    const texto = textoDesplegable(tipo);
    b.querySelector(".valor").textContent = texto;
    b.title = texto;
    b.classList.toggle("activo", tipo !== "orden" && elegidas(tipo).length > 0);
  }
  const activos = Filtros.activos(T.filtros);
  const buscando = T.busqueda.trim() !== "";
  setText("t-recuento", activos || buscando ? "Filtrar · " + mostradas + " de " + total : "Filtrar");
  $("t-quitar").hidden = !activos && !T.filtros.completadas;
  if (T.menu) {
    // Actualiza los recuentos del menú abierto sin cerrarlo.
    const tipo = T.menu.dataset.tipo;
    const ns = opcionesDe(tipo);
    T.menu.querySelectorAll(".menu-opcion .n").forEach((n, i) => { if (ns[i]) n.textContent = String(ns[i].n); });
  }
}

function iconoSVG(d) {
  const ns = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(ns, "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("aria-hidden", "true");
  const p = document.createElementNS(ns, "path");
  p.setAttribute("d", d);
  svg.append(p);
  return svg;
}

function pintarListas() {
  const nav = $("t-listas");
  if (!nav) return;
  nav.replaceChildren();
  for (const c of listasDeTareas()) {
    nav.append(el("button", {
      class: "lista-item" + (c.path === T.list ? " activa" : ""),
      text: c.name,
      title: c.name,
      onclick: () => { cerrarMenu(); T.list = c.path; prefs.set("lista", c.path); T.tasks = []; cargarFiltros(); pintarListas(); cargar(); },
    }));
  }
  if (!listasDeTareas().length) nav.append(el("p", { class: "hint", text: "El servidor no tiene listas de tareas." }));
}

// --- Carga y pintado ---

async function cargar() {
  if (!T.list || !api) return;
  T.loading = true;
  $("t-lista").classList.add("cargando");
  try {
    const page = await api.LoadTasks(T.list);
    T.tasks = page.tasks || [];
    $("t-aviso").hidden = !page.skipped;
    setText("t-aviso", page.skipped ? page.skipped + " elementos del servidor no se han podido leer y no se muestran." : "");
  } catch (e) {
    avisar(mensajeError(e));
  } finally {
    T.loading = false;
    $("t-lista").classList.remove("cargando");
    pintar();
  }
}

function pintar() {
  const ul = $("t-lista");
  if (!ul || !T.filtros) return;
  ul.replaceChildren();
  const vista = Object.assign({}, T.filtros, { texto: T.busqueda });
  const res = Filtros.aplicar(T.tasks, vista, new Date());
  const filtrando = Filtros.activos(vista) > 0;
  const añadir = (n, nivel) => {
    const t = n.task;
    // Con filtros activos se muestran las subtareas que cumplen aunque el padre esté plegado.
    const plegada = t.collapsed && !filtrando;
    ul.append(fila(t, nivel, n.hijos.length, n.contexto));
    if (!plegada) for (const h of n.hijos) añadir(h, nivel + 1);
  };
  for (const n of res.arbol) añadir(n, 0);
  if (!ul.children.length) {
    let texto = "Elija una lista.";
    if (T.list) texto = filtrando ? (T.busqueda.trim() ? "Ninguna tarea coincide con la búsqueda y los filtros." : "Ninguna tarea cumple los filtros.") : "No hay tareas" + (T.filtros.completadas ? "" : " pendientes") + " en esta lista.";
    ul.append(el("li", { class: "vacia", text: texto }));
  }
  pintarFiltros(res.total, res.mostradas);
}

function fila(t, nivel, numHijos, contexto) {
  const meta = [];
  if (t.due && t.due.date) {
    meta.push(el("span", { class: "chip fecha" + (vencida(t) ? " vencida" : (t.due.date === hoyISO() ? " hoy" : "")), text: textoFecha(t.due) }));
  }
  if (t.rrule) meta.push(el("span", { class: "chip", title: t.rrule, text: "↻ " + textoRepeticion(t.rrule) + (t.repeatFrom === "completion" ? " (desde finalización)" : "") }));
  for (const tag of t.tags || []) meta.push(el("span", { class: "chip etiqueta", text: tag }));
  if (t.notes) meta.push(el("span", { class: "chip", title: t.notes, text: "notas" }));

  const li = el("li", { class: "task " + priorityClass(t.priority) + (t.completed ? " hecha" : "") + (contexto ? " contexto" : "") });
  if (contexto) li.title = "No cumple los filtros: se muestra porque una de sus subtareas sí los cumple";
  if (nivel) li.style.marginLeft = (nivel * 28) + "px";
  const check = el("button", {
    class: "task-check", role: "checkbox", "aria-checked": t.completed ? "true" : "false",
    title: t.completed ? "Reabrir" : (t.rrule ? "Completar (se adelanta a la siguiente fecha)" : "Completar"),
    onclick: (e) => { e.stopPropagation(); completar(t, check); },
  });
  const cuerpo = el("div", { class: "task-body" },
    el("div", { class: "task-title", text: t.title || "(sin título)" }),
    meta.length ? el("div", { class: "task-meta" }, meta) : null);
  li.append(check, cuerpo);
  if (numHijos) {
    li.append(el("button", {
      class: "icon-button small", title: t.collapsed ? "Mostrar subtareas" : "Ocultar subtareas",
      text: (t.collapsed ? "▸ " : "▾ ") + numHijos,
      onclick: (e) => { e.stopPropagation(); plegar(t); },
    }));
  }
  li.addEventListener("click", () => abrirEditor(t));
  return li;
}

function textoRepeticion(r) {
  const p = REPETICIONES.find((x) => x.v === r);
  if (p) return p.t.toLowerCase();
  const m = /FREQ=(\w+)/i.exec(r);
  const i = /INTERVAL=(\d+)/i.exec(r);
  const n = i ? Number(i[1]) : 1;
  const d = /BYDAY=([^;]+)/i.exec(r);
  const dias = { MO: "lu", TU: "ma", WE: "mi", TH: "ju", FR: "vi", SA: "sá", SU: "do" };
  const sufijo = d ? " (" + d[1].split(",").map((x) => dias[x.replace(/^[+-]?\d+/, "").toUpperCase()] || x).join(", ") + ")" : "";
  const nombres = { DAILY: ["día", "días"], WEEKLY: ["semana", "semanas"], MONTHLY: ["mes", "meses"], YEARLY: ["año", "años"] };
  if (m && nombres[m[1].toUpperCase()]) {
    const [s, pl] = nombres[m[1].toUpperCase()];
    return (n > 1 ? "cada " + n + " " + pl : "cada " + s) + sufijo;
  }
  return "personalizada";
}

// --- Acciones ---

async function completar(t, boton) {
  boton.disabled = true;
  try {
    const res = await api.ToggleTask(t.href);
    if (res.advanced) avisar("Siguiente: " + res.newDue);
    await cargar();
  } catch (e) {
    avisar(mensajeError(e));
    await cargar();
  }
}

async function plegar(t) {
  try {
    await api.SaveTask(Object.assign({}, t, { collapsed: !t.collapsed }));
    await cargar();
  } catch (e) {
    avisar(mensajeError(e));
  }
}

function teclaAlta(e) {
  if (e.key === "Enter" && !e.shiftKey) {
    e.preventDefault();
    $("t-alta").requestSubmit();
  }
}

let previaTimer = null;
function vistaPrevia() {
  const ta = $("t-alta-texto");
  ta.rows = Math.min(8, Math.max(1, ta.value.split("\n").length));
  clearTimeout(previaTimer);
  previaTimer = setTimeout(async () => {
    const caja = $("t-previa");
    caja.replaceChildren();
    if (!ta.value.trim() || !api) return;
    const res = await api.PreviewQuickAdd(ta.value);
    if (!res) return;
    if (res.length > 1) caja.append(el("div", { class: "hint", text: "Se crearán " + res.length + " tareas" }));
    for (const r of res.slice(0, 10)) {
      const partes = [el("strong", { text: r.title || "(sin título)" })];
      if (r.date) partes.push(el("span", { class: "chip fecha", text: textoFecha({ date: r.date, time: r.time }) }));
      if (r.rrule) partes.push(el("span", { class: "chip", text: "↻ " + textoRepeticion(r.rrule) }));
      if (r.priority !== null && r.priority !== undefined && r.priority !== 0) partes.push(el("span", { class: "chip", text: "prioridad " + (PRIORIDADES.find((p) => p.v === r.priority) || {}).t }));
      for (const tag of r.tags || []) partes.push(el("span", { class: "chip etiqueta", text: tag }));
      if (r.list) partes.push(el("span", { class: "chip", text: "+" + r.list }));
      caja.append(el("div", { class: "previa-linea" }, partes));
    }
  }, 150);
}

async function altaRapida(e) {
  e.preventDefault();
  const ta = $("t-alta-texto");
  const texto = ta.value;
  if (!texto.trim() || !T.list) return;
  const lineas = texto.split("\n").filter((l) => l.trim()).length;
  if (lineas > 1 && !(await confirmar("Se crearán " + lineas + " tareas.", "Crear"))) return;
  $("t-alta-boton").disabled = true;
  try {
    const res = await api.QuickAdd(texto, T.list);
    ta.value = "";
    vistaPrevia();
    if (res.warnings && res.warnings.length) avisar(res.warnings.join(" · "));
    else avisar(res.created === 1 ? "Tarea creada" : res.created + " tareas creadas");
    await cargar();
  } catch (err) {
    avisar(mensajeError(err));
  } finally {
    $("t-alta-boton").disabled = false;
  }
}

// --- Editor ---

function campo(etiqueta, control) {
  return el("label", { class: "field" }, el("span", { text: etiqueta }), control);
}

function opciones(lista, actual) {
  return lista.map((o) => el("option", { value: String(o.v), selected: String(o.v) === String(actual) }, o.t));
}

function descendientes(uid) {
  const out = new Set([uid]);
  let cambio = true;
  while (cambio) {
    cambio = false;
    for (const t of T.tasks) {
      if (t.parent && out.has(t.parent) && !out.has(t.uid)) { out.add(t.uid); cambio = true; }
    }
  }
  return out;
}

function abrirEditor(t) {
  const nueva = !t;
  t = t || { list: T.list, title: "", notes: "", priority: 0, due: { date: "", time: "" }, start: { date: "", time: "" }, rrule: "", repeatFrom: "due", tags: [], parent: "" };
  T.editing = t;
  const dlg = $("editor-tarea");
  const excluidos = nueva ? new Set() : descendientes(t.uid);
  const padres = [{ v: "", t: "Ninguna" }].concat(
    T.tasks.filter((x) => !excluidos.has(x.uid) && !x.completed).map((x) => ({ v: x.uid, t: x.title })));
  const preset = REPETICIONES.some((r) => r.v === t.rrule) ? t.rrule : "custom";

  const f = {
    title: el("input", { type: "text", value: t.title, required: true }),
    notes: el("textarea", { rows: "3" }),
    list: el("select", {}, listasDeTareas().map((c) => el("option", { value: c.path, selected: c.path === t.list }, c.name))),
    parent: el("select", {}, opciones(padres, t.parent || "")),
    priority: el("select", {}, opciones(PRIORIDADES, priorityClass(t.priority) === "alta" ? 1 : priorityClass(t.priority) === "media" ? 5 : priorityClass(t.priority) === "baja" ? 9 : 0)),
    dueDate: el("input", { type: "date", value: (t.due && t.due.date) || "" }),
    dueTime: el("input", { type: "time", value: (t.due && t.due.time) || "" }),
    startDate: el("input", { type: "date", value: (t.start && t.start.date) || "" }),
    startTime: el("input", { type: "time", value: (t.start && t.start.time) || "" }),
    repeat: el("select", {}, opciones(REPETICIONES, preset)),
    rrule: el("input", { type: "text", value: t.rrule || "", spellcheck: "false", placeholder: "FREQ=MONTHLY;BYMONTHDAY=1" }),
    repeatFrom: el("select", {}, opciones([{ v: "due", t: "Fecha de vencimiento" }, { v: "completion", t: "Fecha de finalización" }], t.repeatFrom || "due")),
    tags: el("input", { type: "text", value: (t.tags || []).join(", "), placeholder: "casa, trabajo" }),
  };
  f.notes.value = t.notes || "";
  const filaRrule = campo("Regla (RRULE)", f.rrule);
  const filaDesde = campo("Repetir desde", f.repeatFrom);
  const actualizarRepeticion = () => {
    filaRrule.hidden = f.repeat.value !== "custom";
    filaDesde.hidden = f.repeat.value === "" || (f.repeat.value === "custom" && !f.rrule.value.trim());
  };
  f.repeat.addEventListener("change", () => {
    if (f.repeat.value !== "custom") f.rrule.value = f.repeat.value;
    actualizarRepeticion();
  });
  f.rrule.addEventListener("input", actualizarRepeticion);
  actualizarRepeticion();
  if (nueva) f.parent.disabled = true;

  const error = el("p", { class: "error", hidden: true });
  const form = el("form", { method: "dialog", class: "editor" },
    el("h2", { text: nueva ? "Nueva tarea" : "Editar tarea" }),
    campo("Título", f.title),
    campo("Notas", f.notes),
    el("div", { class: "fila2" }, campo("Lista", f.list), campo("Subtarea de", f.parent)),
    el("div", { class: "fila2" }, campo("Vence", f.dueDate), campo("Hora", f.dueTime)),
    el("div", { class: "fila2" }, campo("Empieza", f.startDate), campo("Hora", f.startTime)),
    el("div", { class: "fila2" }, campo("Prioridad", f.priority), campo("Repetición", f.repeat)),
    filaRrule, filaDesde,
    campo("Etiquetas (separadas por comas)", f.tags),
    error,
    el("div", { class: "actions" },
      nueva ? null : el("button", { type: "button", class: "text peligro", text: "Borrar", onclick: () => borrar(t) }),
      el("span", { class: "spacer" }),
      el("button", { type: "button", class: "text", text: "Cancelar", onclick: () => dlg.close() }),
      el("button", { type: "submit", class: "filled", text: "Guardar" })));

  form.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    const rrule = f.repeat.value === "custom" ? f.rrule.value.trim() : f.repeat.value;
    const prioridad = Number(f.priority.value);
    const editada = Object.assign({}, t, {
      title: f.title.value.trim(),
      notes: f.notes.value,
      list: f.list.value,
      parent: f.list.value === t.list ? f.parent.value : "",
      priority: priorityClass(t.priority) === priorityClass(prioridad) ? t.priority : prioridad,
      due: { date: f.dueDate.value, time: f.dueDate.value ? f.dueTime.value : "" },
      start: { date: f.startDate.value, time: f.startDate.value ? f.startTime.value : "" },
      rrule: rrule,
      repeatFrom: rrule ? f.repeatFrom.value : "due",
      tags: f.tags.value.split(",").map((s) => s.trim()).filter(Boolean),
    });
    error.hidden = true;
    try {
      await api.SaveTask(editada);
      dlg.close();
      await cargar();
    } catch (e) {
      error.hidden = false;
      error.textContent = mensajeError(e);
      if (/recargado/.test(error.textContent)) await cargar();
    }
  });

  dlg.replaceChildren(form);
  dlg.showModal();
  f.title.focus();
}

async function borrar(t) {
  const subtareas = descendientes(t.uid).size - 1;
  const texto = subtareas ? "Se borrará «" + t.title + "» y " + subtareas + " subtareas." : "Se borrará «" + t.title + "».";
  if (!(await confirmar(texto, "Borrar"))) return;
  try {
    await api.DeleteTask(t.href);
    $("editor-tarea").close();
    await cargar();
  } catch (e) {
    avisar(mensajeError(e));
    await cargar();
  }
}

// --- Registro en la estructura común ---

vistas.tareas = {
  construida: false,
  mostrar() {
    if (!this.construida) { construirVista(); this.construida = true; }
    pintarListas();
    if (!T.list) {
      const guardada = prefs.get("lista");
      const listas = listasDeTareas();
      T.list = (listas.find((c) => c.path === guardada) || listas[0] || {}).path || null;
      cargarFiltros();
      pintarListas();
    }
    if (!T.filtros) cargarFiltros();
    if (T.list && !T.tasks.length && !T.loading) cargar();
    else pintar();
  },
  async sincronizar() { await cargar(); },
  refrescar() { if (this.construida && !T.loading) cargar(); },
  status(st) {
    if (!st.connected) { T.list = null; T.tasks = []; return; }
    if (T.list && !listasDeTareas().some((c) => c.path === T.list)) { T.list = null; T.tasks = []; }
    if (this.construida) pintarListas();
  },
  nueva() { abrirEditor(null); },
};
