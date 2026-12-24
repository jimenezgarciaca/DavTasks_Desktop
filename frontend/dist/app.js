"use strict";

// Estructura común: navegación, conexión, ajustes, avisos y confirmaciones.
// Todo el texto que llega de Go o del servidor se pinta con textContent.

const api = (window.go && window.go.main && window.go.main.App) || null;
const $ = (id) => document.getElementById(id);

const estado = { status: null, vista: "tareas" };
const vistas = {}; // tareas y calendario se registran desde sus ficheros

function el(tag, attrs, ...children) {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === undefined || v === null || v === false) continue;
    if (k === "class") node.className = v;
    else if (k === "text") node.textContent = v;
    else if (k.startsWith("on")) node.addEventListener(k.slice(2), v);
    else node.setAttribute(k, v === true ? "" : String(v));
  }
  for (const c of children.flat()) {
    if (c === null || c === undefined || c === false) continue;
    node.append(c instanceof Node ? c : document.createTextNode(String(c)));
  }
  return node;
}

function setText(id, value) {
  $(id).textContent = value;
}

let snackTimer = null;
function avisar(texto) {
  const sb = $("snackbar");
  sb.textContent = texto;
  sb.hidden = false;
  clearTimeout(snackTimer);
  snackTimer = setTimeout(() => { sb.hidden = true; }, 5000);
}

function mensajeError(e) {
  if (typeof e === "string") return e;
  if (e && e.message) return e.message;
  return "Error desconocido";
}

function confirmar(texto, aceptar = "Aceptar") {
  const dlg = $("confirmar");
  setText("confirmar-texto", texto);
  setText("confirmar-si", aceptar);
  return new Promise((resolve) => {
    const fin = (v) => {
      dlg.close();
      $("confirmar-si").onclick = null;
      $("confirmar-no").onclick = null;
      resolve(v);
    };
    $("confirmar-si").onclick = () => fin(true);
    $("confirmar-no").onclick = () => fin(false);
    dlg.oncancel = () => fin(false);
    dlg.showModal();
  });
}

const titulos = { tareas: "Tareas", calendario: "Calendario", contactos: "Contactos", ajustes: "Ajustes" };

function mostrar(vista) {
  estado.vista = vista;
  for (const b of document.querySelectorAll(".rail-item")) {
    if (b.dataset.view === vista) b.setAttribute("aria-current", "page");
    else b.removeAttribute("aria-current");
  }
  const conectado = estado.status && estado.status.connected;
  const necesitaConexion = !conectado && vista !== "ajustes";
  $("view-conexion").hidden = !necesitaConexion;
  for (const v of ["tareas", "calendario", "contactos", "ajustes"]) {
    $("view-" + v).hidden = necesitaConexion || v !== vista;
  }
  setText("titulo", necesitaConexion ? "Conexión" : titulos[vista]);
  $("btn-sync").hidden = !conectado || vista === "ajustes";
  if (!necesitaConexion && vistas[vista] && vistas[vista].mostrar) {
    vistas[vista].mostrar();
  }
}

function aplicarStatus(st) {
  estado.status = st;
  setText("estado-conexion", st.connected ? "Conectado" : (st.configured ? "Sin conexión" : ""));
  setText("aj-url", st.serverURL || "—");
  setText("aj-user", st.username || "—");
  setText("aj-pass", st.remembered ? "Guardada en el llavero del sistema" : "No guardada");
  setText("aj-estado", st.connected ? "Conectado" : "Sin conexión");
  $("aj-aviso").hidden = !st.warning;
  setText("aj-aviso", st.warning || "");

  const lista = $("aj-colecciones");
  lista.replaceChildren();
  for (const c of st.collections || []) {
    const tipo = [c.tasks ? "tareas" : null, c.events ? "eventos" : null].filter(Boolean).join(" y ");
    lista.append(el("li", {}, el("strong", { text: c.name }), " · " + tipo));
  }
  if (!(st.collections || []).length) lista.append(el("li", { text: "Ninguna" }));

  // Sin módulo propio todavía: se listan las colecciones encontradas.
  for (const [v, campo] of [["tareas", "tasks"], ["calendario", "events"]]) {
    if (vistas[v]) continue;
    const cols = (st.collections || []).filter((c) => c[campo]);
    $("view-" + v).replaceChildren(el("div", { class: "card" },
      el("h2", { text: v === "tareas" ? "Listas de tareas" : "Calendarios" }),
      el("ul", { class: "plain-list" }, cols.length ? cols.map((c) => el("li", { text: c.name })) : el("li", { text: "Ninguna" }))));
  }

  if (st.serverURL && !$("cx-url").value) $("cx-url").value = st.serverURL;
  if (st.username && !$("cx-user").value) $("cx-user").value = st.username;
  for (const v of Object.values(vistas)) if (v.status) v.status(st);
  mostrar(estado.vista);
}

async function comprobarURL() {
  const url = $("cx-url").value.trim();
  if (!url) { $("cx-aviso").hidden = true; return; }
  try {
    const aviso = await api.CheckURL(url);
    $("cx-aviso").hidden = !aviso;
    setText("cx-aviso", aviso || "");
  } catch (e) {
    $("cx-aviso").hidden = false;
    setText("cx-aviso", mensajeError(e));
  }
}

async function conectar(ev) {
  ev.preventDefault();
  const boton = $("cx-enviar");
  boton.disabled = true;
  setText("cx-enviar", "Conectando…");
  $("cx-error").hidden = true;
  try {
    const st = await api.Connect($("cx-url").value, $("cx-user").value, $("cx-pass").value, $("cx-recordar").checked);
    $("cx-pass").value = "";
    aplicarStatus(st);
    if (st.warning) avisar(st.warning);
  } catch (e) {
    $("cx-error").hidden = false;
    setText("cx-error", mensajeError(e));
  } finally {
    boton.disabled = false;
    setText("cx-enviar", "Conectar");
  }
}

async function olvidar() {
  if (!(await confirmar("Se borrarán la dirección, el usuario y la contraseña guardados en este equipo. Los datos del servidor no se tocan.", "Olvidar"))) return;
  try {
    aplicarStatus(await api.Forget());
    $("cx-url").value = "";
    $("cx-user").value = "";
    avisar("Conexión olvidada");
  } catch (e) {
    avisar(mensajeError(e));
  }
}

async function exportarDiagnostico() {
  try {
    const ruta = await api.ExportDiagnostics();
    if (ruta) avisar("Informe guardado");
  } catch (e) {
    avisar(mensajeError(e));
  }
}

async function sincronizar() {
  const boton = $("btn-sync");
  boton.disabled = true;
  try {
    aplicarStatus(await api.Refresh());
    const v = vistas[estado.vista];
    if (v && v.sincronizar) await v.sincronizar();
  } catch (e) {
    avisar(mensajeError(e));
  } finally {
    boton.disabled = false;
  }
}

function pintarAvisos(st) {
  $("aj-avisos").checked = !!st.enabled;
  $("aj-avisos").disabled = !st.available;
  $("aj-avisos-prueba").disabled = !st.available || !st.enabled;
  $("aj-avisos-no").hidden = !!st.available;
}

async function iniciar() {
  for (const b of document.querySelectorAll(".rail-item")) {
    b.addEventListener("click", () => mostrar(b.dataset.view));
  }
  $("form-conexion").addEventListener("submit", conectar);
  $("cx-url").addEventListener("change", comprobarURL);
  $("aj-olvidar").addEventListener("click", olvidar);
  $("aj-diag").addEventListener("click", exportarDiagnostico);
  $("btn-sync").addEventListener("click", sincronizar);
  $("aj-avisos").addEventListener("change", async (e) => {
    pintarAvisos(await api.SetNotifications(e.target.checked));
  });
  $("aj-avisos-prueba").addEventListener("click", async () => {
    try {
      await api.TestNotification();
    } catch (e) {
      avisar(mensajeError(e));
    }
  });

  // Sin menú contextual del navegador ni recarga con F5.
  document.addEventListener("contextmenu", (e) => e.preventDefault());
  document.addEventListener("keydown", (e) => {
    if (e.key === "F5" || (e.ctrlKey && e.key.toLowerCase() === "r")) e.preventDefault();
  });

  if (!api) {
    setText("version", "DavTasks Desktop (sin conexión con Go)");
    mostrar("tareas");
    return;
  }
  api.Version().then((v) => setText("version", v)).catch(() => {});
  try {
    await api.SetTimeZone(Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC");
  } catch (e) { /* se queda la zona local de Go */ }
  api.NotificationStatus().then(pintarAvisos).catch(() => {});
  // Lectura periódica del servidor (cada 5 minutos, desde Go): se refresca la
  // vista abierta si no hay un diálogo abierto.
  if (window.runtime && window.runtime.EventsOn) {
    window.runtime.EventsOn("sincronizado", () => {
      if (document.querySelector("dialog[open]")) return;
      const v = vistas[estado.vista];
      if (estado.status && estado.status.connected && v && v.refrescar) v.refrescar();
    });
  }
  setText("estado-conexion", "Conectando…");
  try {
    aplicarStatus(await api.Start());
  } catch (e) {
    avisar(mensajeError(e));
    mostrar("tareas");
  }
}

document.addEventListener("DOMContentLoaded", iniciar);
