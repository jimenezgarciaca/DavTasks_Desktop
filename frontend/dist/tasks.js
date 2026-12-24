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
  menuBoton: null,
  etiquetas: [], // [{name, count}] de todas las listas leídas
  sug: null, // sugerencias del alta rápida: { tok, items, sel }
};

async function cargarEtiquetas() {
  try { T.etiquetas = (await api.ListTags()) || []; } catch (e) { T.etiquetas = []; }
}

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
      desplegable("orden", "Orden"),
      el("div", { class: "separador" }),
      el("button", { type: "button", class: "text small peligro limpiar", id: "t-limpiar", text: "Borrar completadas…", onclick: abrirLimpieza })),
    el("div", { class: "tareas-main" },
      el("div", { class: "cabecera-fija" },
        el("form", { id: "t-alta", class: "alta-rapida", onsubmit: altaRapida },
          el("textarea", { id: "t-alta-texto", rows: "1", placeholder: "Nueva tarea  ·  @mañana 17:30  #etiqueta  !!  *semanal  +Lista",
            oninput: () => { vistaPrevia(); sugerirAlta(); }, onkeydown: teclaAlta, onclick: sugerirAlta, spellcheck: "false" }),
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
        el("div", { id: "t-sug", class: "sug-etiquetas", role: "listbox", hidden: true }),
        el("div", { id: "t-previa", class: "previa" }),
        el("div", { id: "t-aviso", class: "warning", hidden: true })),
      el("ul", { id: "t-lista", class: "task-list" })));
  document.addEventListener("mousedown", (e) => {
    if (T.menu && !T.menu.contains(e.target) && !(T.menuBoton && T.menuBoton.contains(e.target))) cerrarMenu();
    if (T.sug && !$("t-sug").contains(e.target) && e.target !== $("t-alta-texto")) cerrarSug();
  });
  vista.querySelector(".panel-filtros").addEventListener("scroll", cerrarMenu);
  window.addEventListener("resize", cerrarMenu);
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
  if (tipo === "etiquetas" && ops.length > 15) {
    const filtro = el("input", { type: "search", class: "menu-buscar", placeholder: "Buscar etiqueta", spellcheck: "false" });
    filtro.addEventListener("input", () => {
      const q = Filtros.sinTildes(filtro.value);
      menu.querySelectorAll(".menu-opcion").forEach((l) => { l.hidden = q !== "" && !Filtros.sinTildes(l.textContent).includes(q); });
    });
    menu.prepend(filtro);
  }
  // El menú se dibuja por encima de todo (position: fixed), así no alarga el
  // panel lateral ni le añade una barra de scroll.
  document.body.append(menu);
  const r = boton.getBoundingClientRect();
  const alto = Math.min(menu.scrollHeight, 280);
  const abajo = window.innerHeight - r.bottom - 8;
  menu.style.left = Math.round(r.left) + "px";
  menu.style.minWidth = Math.round(r.width) + "px";
  if (abajo >= alto || abajo >= r.top) {
    menu.style.top = Math.round(r.bottom + 4) + "px";
    menu.style.maxHeight = Math.max(120, Math.min(280, abajo)) + "px";
  } else {
    menu.style.bottom = Math.round(window.innerHeight - r.top + 4) + "px";
    menu.style.maxHeight = Math.max(120, Math.min(280, r.top - 8)) + "px";
  }
  boton.setAttribute("aria-expanded", "true");
  T.menu = menu;
  T.menuBoton = boton;
  const primero = menu.querySelector("input");
  if (primero) primero.focus();
}

function cerrarMenu() {
  if (!T.menu) return;
  if (T.menuBoton) T.menuBoton.setAttribute("aria-expanded", "false");
  T.menu.remove();
  T.menu = null;
  T.menuBoton = null;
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
    await cargarEtiquetas();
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
  if (t.completed) {
    li.append(el("button", {
      class: "icon-button small papelera", type: "button", title: "Borrar", "aria-label": "Borrar «" + (t.title || "sin título") + "»",
      onclick: (e) => { e.stopPropagation(); borrar(t); },
    }, iconoSVG("M6 19a2 2 0 0 0 2 2h8a2 2 0 0 0 2-2V7H6v12zM19 4h-3.5l-1-1h-5l-1 1H5v2h14V4z")));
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

// --- Sugerencias de etiquetas en el alta rápida ---

function sugerirAlta() {
  const ta = $("t-alta-texto");
  const tok = Etiquetas.tokenEn(ta.value, ta.selectionStart);
  if (!tok || !tok.valor) { cerrarSug(); return; }
  const items = [];
  const b = Etiquetas.buscar(tok.valor, T.etiquetas);
  if (b.tipo === "errata") items.push({ nombre: b.nombre, nota: "¿quería decir?" });
  for (const c of Etiquetas.prefijo(tok.valor, T.etiquetas, 6)) {
    if (!items.some((i) => i.nombre === c.name)) items.push({ nombre: c.name, nota: c.count + (c.count === 1 ? " tarea" : " tareas") });
  }
  if (!items.length) { cerrarSug(); return; }
  T.sug = { tok, items, sel: 0 };
  pintarSug();
}

function pintarSug() {
  const caja = $("t-sug");
  caja.replaceChildren();
  T.sug.items.forEach((it, i) => {
    caja.append(el("button", { type: "button", role: "option", class: "sug-opcion" + (i === T.sug.sel ? " activa" : ""), "aria-selected": i === T.sug.sel ? "true" : "false",
      onmousedown: (e) => e.preventDefault(), onclick: () => aceptarSug(i) },
      el("span", { class: "texto", text: it.nombre }), el("span", { class: "n", text: it.nota }),
      i === T.sug.sel ? el("kbd", { text: "Tab" }) : null));
  });
  caja.hidden = false;
}

function cerrarSug() {
  T.sug = null;
  const caja = $("t-sug");
  if (caja) { caja.hidden = true; caja.replaceChildren(); }
}

function aceptarSug(i) {
  if (!T.sug) return;
  const ta = $("t-alta-texto");
  const { tok } = T.sug;
  const nombre = T.sug.items[i].nombre;
  const marca = /\s/.test(nombre) ? "#(" + nombre + ")" : "#" + nombre;
  const resto = ta.value.slice(tok.fin);
  const sep = resto.startsWith(" ") ? "" : " ";
  ta.value = ta.value.slice(0, tok.ini) + marca + sep + resto;
  const pos = tok.ini + marca.length + 1;
  ta.setSelectionRange(pos, pos);
  ta.focus();
  cerrarSug();
  vistaPrevia();
}

function corregirEtiqueta(vieja, nueva) {
  const ta = $("t-alta-texto");
  ta.value = Etiquetas.reemplazar(ta.value, vieja, nueva);
  vistaPrevia();
}

function teclaAlta(e) {
  if (T.sug) {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      const n = T.sug.items.length;
      T.sug.sel = (T.sug.sel + (e.key === "ArrowDown" ? 1 : n - 1)) % n;
      pintarSug();
      return;
    }
    if (e.key === "Tab") { e.preventDefault(); aceptarSug(T.sug.sel); return; }
    if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); cerrarSug(); return; }
  }
  if (e.key === "Enter" && !e.shiftKey) {
    cerrarSug();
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
      for (const tag of r.tags || []) {
        const b = Etiquetas.buscar(tag, T.etiquetas);
        if (b.tipo === "errata") {
          partes.push(el("button", { type: "button", class: "chip etiqueta sugerida", title: "Pulse para usar la etiqueta existente",
            onclick: () => corregirEtiqueta(tag, b.nombre) }, el("s", { text: tag }), " ¿" + b.nombre + "?"));
        } else {
          partes.push(el("span", { class: "chip etiqueta" + (b.tipo === "nueva" ? " nueva" : ""), title: b.tipo === "nueva" ? "Etiqueta nueva" : "", text: tag }));
        }
      }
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

// campoEtiquetas: etiquetas como fichas, con sugerencias de las existentes.
// Intro o coma añaden la opción marcada; Retroceso con el cuadro vacío quita la última.
function campoEtiquetas(iniciales) {
  const lista = [];
  const caja = el("div", { class: "chips-campo" });
  const input = el("input", { type: "text", class: "chips-input", spellcheck: "false", "aria-label": "Añadir etiqueta", placeholder: "Añadir etiqueta" });
  const menu = el("div", { class: "chips-menu", role: "listbox", hidden: true });
  const nodo = el("div", { class: "chips-envoltura" }, caja, menu);
  let ops = [], sel = 0;

  const pintar = () => {
    caja.replaceChildren();
    for (const g of lista) {
      caja.append(el("span", { class: "ficha" }, g,
        el("button", { type: "button", "aria-label": "Quitar " + g, text: "×", onclick: () => { quitar(g); input.focus(); } })));
    }
    caja.append(input);
  };
  const tiene = (g) => lista.some((x) => Etiquetas.plegar(x) === Etiquetas.plegar(g));
  const añadir = (g) => {
    g = g.trim();
    if (g && !tiene(g)) lista.push(g);
    input.value = "";
    cerrar();
    pintar();
    input.focus();
  };
  const quitar = (g) => { const i = lista.indexOf(g); if (i >= 0) lista.splice(i, 1); pintar(); };
  const cerrar = () => { menu.hidden = true; menu.replaceChildren(); ops = []; };
  const abrir = () => {
    const q = input.value.trim();
    ops = [];
    const b = Etiquetas.buscar(q, T.etiquetas);
    if (q && (b.tipo === "igual" || b.tipo === "errata")) ops.push({ nombre: b.nombre, nota: b.tipo === "errata" ? "¿quería decir?" : "" });
    const cand = q ? Etiquetas.prefijo(q, T.etiquetas, 6) : T.etiquetas.slice(0, 6);
    for (const c of cand) if (!tiene(c.name) && !ops.some((o) => o.nombre === c.name)) ops.push({ nombre: c.name, nota: c.count + (c.count === 1 ? " tarea" : " tareas") });
    if (q && b.tipo !== "igual") ops.push({ nombre: q, nota: "", crear: true });
    ops = ops.filter((o) => o.crear || !tiene(o.nombre));
    sel = 0;
    menu.replaceChildren();
    ops.forEach((o, i) => menu.append(el("button", { type: "button", role: "option", class: "sug-opcion" + (i === sel ? " activa" : "") + (o.crear ? " crear" : ""),
      onmousedown: (e) => e.preventDefault(), onclick: () => añadir(o.nombre) },
      el("span", { class: "texto", text: o.crear ? "Crear etiqueta «" + o.nombre + "»" : o.nombre }), el("span", { class: "n", text: o.nota }))));
    menu.hidden = !ops.length;
  };
  const marcar = () => menu.querySelectorAll(".sug-opcion").forEach((b, i) => b.classList.toggle("activa", i === sel));
  input.addEventListener("input", abrir);
  input.addEventListener("focus", abrir);
  input.addEventListener("blur", () => setTimeout(cerrar, 100));
  input.addEventListener("keydown", (e) => {
    if ((e.key === "Enter" || e.key === ",") && (ops.length || input.value.trim())) {
      e.preventDefault();
      añadir(ops.length ? ops[sel].nombre : input.value);
    } else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      if (!ops.length) return;
      e.preventDefault();
      sel = (sel + (e.key === "ArrowDown" ? 1 : ops.length - 1)) % ops.length;
      marcar();
    } else if (e.key === "Escape" && !menu.hidden) {
      e.preventDefault(); e.stopPropagation(); cerrar();
    } else if (e.key === "Backspace" && !input.value && lista.length) {
      quitar(lista[lista.length - 1]);
    }
  });
  caja.addEventListener("click", (e) => { if (e.target === caja) input.focus(); });
  for (const g of iniciales) if (!tiene(g)) lista.push(g);
  pintar();
  // Lo escrito sin confirmar también cuenta al guardar.
  return { nodo, valor: () => (input.value.trim() && !tiene(input.value) ? lista.concat([input.value.trim()]) : lista.slice()) };
}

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
    tags: campoEtiquetas(t.tags || []),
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
    el("div", { class: "field" }, el("span", { text: "Etiquetas" }), f.tags.nodo),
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
      tags: f.tags.valor(),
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

// --- Borrado de completadas antiguas ---

function fechaCorta(iso) {
  const [a, m, d] = iso.split("-");
  return d + "/" + m + "/" + a;
}

function listaRevision(titulo, items, conMotivo) {
  return el("details", { class: "revision" },
    el("summary", { text: titulo }),
    el("ul", {}, items.map((it) => el("li", {},
      el("span", { class: "revision-titulo", title: it.title, text: it.title || "(sin título)" }),
      el("span", { class: "revision-fecha", text: conMotivo ? fechaCorta(it.done) + " · " + it.reason : fechaCorta(it.done) })))));
}

async function abrirLimpieza() {
  if (!T.list) return;
  let dlg = $("limpieza");
  if (!dlg) {
    dlg = el("dialog", { id: "limpieza", class: "dialog" });
    document.body.append(dlg);
  }
  const L = { meses: 3, plan: null, ocupado: false };
  const texto = el("p", { class: "limpieza-texto", text: "Calculando…" });
  const revisar = el("div", { class: "limpieza-revisar" });
  const borrarBtn = el("button", { type: "button", class: "filled peligro", text: "Borrar", disabled: true });
  const periodo = (meses, etiqueta) => el("label", { class: "check" },
    el("input", { type: "radio", name: "lim-meses", value: String(meses), checked: meses === L.meses,
      onchange: () => { L.meses = meses; calcular(); } }),
    etiqueta);
  async function calcular() {
    const pedido = L.meses;
    L.plan = null;
    borrarBtn.disabled = true;
    borrarBtn.textContent = "Borrar";
    texto.textContent = "Calculando…";
    revisar.replaceChildren();
    try {
      const plan = await api.PlanCleanup(T.list, pedido);
      if (pedido !== L.meses) return;
      L.plan = plan;
      const n = plan.hrefs.length;
      texto.textContent = n
        ? "Se borrarán " + n + (n === 1 ? " tarea completada" : " tareas completadas") + " antes del " + fechaCorta(plan.before) + "."
        : "No hay tareas completadas antes del " + fechaCorta(plan.before) + ".";
      revisar.replaceChildren(
        n ? listaRevision("Revisar (" + n + ")", plan.items, false) : "",
        plan.keptItems.length ? listaRevision("Se conservan (" + plan.keptItems.length + ")", plan.keptItems, true) : "");
      borrarBtn.disabled = n === 0;
      if (n) borrarBtn.textContent = "Borrar " + n;
    } catch (e) {
      texto.textContent = mensajeError(e);
    }
  }
  borrarBtn.onclick = async () => {
    if (!L.plan || L.ocupado) return;
    L.ocupado = true;
    borrarBtn.disabled = true;
    texto.textContent = "Borrando…";
    try {
      const r = await api.CleanupTasks(T.list, L.plan.months, L.plan.hrefs);
      dlg.close();
      avisar("Borradas " + r.deleted + (r.deleted === 1 ? " tarea" : " tareas") +
        (r.failed ? "; " + r.failed + " no se han borrado porque cambiaron en el servidor o hubo un error" : "") + ".");
    } catch (e) {
      dlg.close();
      avisar(mensajeError(e));
    }
    L.ocupado = false;
    await cargar();
  };
  dlg.replaceChildren(
    el("h2", { text: "Borrar completadas" }),
    el("p", { class: "limpieza-lista", text: "Lista «" + nombreLista(T.list) + "»" }),
    periodo(1, "Completadas hace más de 1 mes"),
    periodo(3, "Completadas hace más de 3 meses"),
    texto,
    revisar,
    el("p", { class: "limpieza-nota", text: "No se puede deshacer: el servidor no tiene papelera y el móvil también las borrará al sincronizar." }),
    el("div", { class: "actions" },
      el("button", { type: "button", class: "text", text: "Cancelar", onclick: () => dlg.close() }),
      borrarBtn));
  dlg.oncancel = (e) => { if (L.ocupado) e.preventDefault(); };
  dlg.showModal();
  calcular();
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
