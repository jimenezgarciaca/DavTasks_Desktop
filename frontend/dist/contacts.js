"use strict";

// Vista de contactos (CardDAV): libretas y búsqueda a la izquierda, lista en
// medio y ficha a la derecha, que se edita en el mismo sitio.
// Los contactos son datos de terceros: no se guardan en localStorage.

const U = window.ContactosUtil;
const K = { libretas: null, libro: null, lista: [], sel: null, borrador: null, cambiado: false, busqueda: "", cargando: false, error: "" };

const TIPOS = {
  emails: [["home", "personal"], ["work", "trabajo"], ["other", "otro"]],
  phones: [["cell", "móvil"], ["home", "casa"], ["work", "trabajo"], ["other", "otro"]],
  addresses: [["home", "casa"], ["work", "trabajo"], ["other", "otro"]],
};

function libroActual() {
  return (K.libretas || []).find((b) => b.path === K.libro) || null;
}

function construirContactos() {
  const vista = $("view-contactos");
  vista.classList.add("contactos");
  vista.replaceChildren(
    el("aside", { class: "panel-contactos", "aria-label": "Libretas" },
      el("label", { class: "buscar" },
        iconoSVG("M15.5 14h-.79l-.28-.27a6.5 6.5 0 1 0-.7.7l.27.28v.79l5 4.99L20.49 19l-4.99-5zm-6 0a4.5 4.5 0 1 1 0-9 4.5 4.5 0 0 1 0 9z"),
        el("span", { class: "oculto", text: "Buscar" }),
        el("input", { type: "search", id: "k-buscar", placeholder: "Buscar", spellcheck: "false",
          oninput: (e) => { K.busqueda = e.target.value; pintarListaContactos(); } })),
      el("div", { class: "listas-titulo k-titulo", text: "Libretas" }),
      el("nav", { id: "k-libros", class: "k-libros" }),
      el("button", { type: "button", class: "filled k-nuevo", id: "k-nuevo", text: "Nuevo contacto", onclick: nuevoContacto })),
    el("section", { class: "k-lista", id: "k-lista", "aria-label": "Contactos" }),
    el("div", { class: "k-ficha", id: "k-ficha" }));
}

async function descartar() {
  if (!K.borrador || !K.cambiado) return true;
  return confirmar("Hay cambios sin guardar en el contacto. ¿Descartarlos?", "Descartar");
}

function pintarLibros() {
  const nav = $("k-libros");
  if (!nav) return;
  nav.replaceChildren();
  for (const b of K.libretas || []) {
    const activa = b.path === K.libro;
    nav.append(el("button", {
      class: "lista-item k-libro" + (activa ? " activa" : ""), title: b.name,
      onclick: async () => {
        if (activa || !(await descartar())) return;
        K.libro = b.path; prefs.set("libreta", b.path);
        K.sel = null; K.borrador = null; K.lista = [];
        pintarLibros(); cargarContactos();
      },
    }, el("span", { text: b.name }), activa && !K.cargando ? el("span", { class: "k-num", text: String(K.lista.length) }) : null));
  }
  const libro = libroActual();
  $("k-nuevo").disabled = !libro || libro.readOnly;
  $("k-nuevo").title = libro && libro.readOnly ? "Libreta de solo lectura" : "";
}

async function cargarLibretas() {
  if (!api) return;
  K.error = "";
  try {
    K.libretas = await api.ListAddressBooks();
  } catch (e) {
    K.libretas = [];
    K.error = mensajeError(e);
  }
  if (!K.libretas.some((b) => b.path === K.libro)) {
    const guardada = prefs.get("libreta");
    K.libro = (K.libretas.find((b) => b.path === guardada) || K.libretas[0] || {}).path || null;
  }
  pintarLibros();
  await cargarContactos();
}

async function cargarContactos() {
  if (!K.libro) { K.lista = []; pintarContactos(); return; }
  K.cargando = true;
  $("k-lista").classList.add("cargando");
  try {
    const r = await api.LoadContacts(K.libro);
    K.lista = r.contacts || [];
    if (r.skipped) avisar(r.skipped === 1 ? "Un contacto no se ha podido leer." : r.skipped + " contactos no se han podido leer.");
    if (K.sel && !K.lista.some((c) => c.href === K.sel)) K.sel = null;
  } catch (e) {
    K.lista = [];
    avisar(mensajeError(e));
  }
  K.cargando = false;
  $("k-lista").classList.remove("cargando");
  pintarLibros();
  pintarContactos();
}

function pintarContactos() {
  pintarListaContactos();
  pintarFicha();
}

function pintarListaContactos() {
  const cont = $("k-lista");
  if (!cont) return;
  cont.replaceChildren();
  if (K.error) { cont.append(el("p", { class: "hint k-vacio", text: K.error })); return; }
  if (K.libretas && !K.libretas.length) { cont.append(el("p", { class: "hint k-vacio", text: "El servidor no tiene libretas de contactos." })); return; }
  const visibles = K.lista.filter((c) => U.coincide(c, K.busqueda));
  if (!visibles.length) {
    cont.append(el("p", { class: "hint k-vacio", text: K.cargando ? "Cargando…" : (K.busqueda ? "Ningún contacto coincide." : "La libreta está vacía.") }));
    return;
  }
  for (const g of U.agrupar(visibles)) {
    cont.append(el("div", { class: "k-letra", text: g.letra }));
    for (const c of g.contactos) {
      const sub = (c.emails[0] && c.emails[0].value) || (c.phones[0] && c.phones[0].value) || c.org || "";
      cont.append(el("button", {
        type: "button", class: "k-fila" + (c.href === K.sel ? " activa" : ""),
        onclick: async () => {
          if (c.href === K.sel && !K.borrador) return;
          if (!(await descartar())) return;
          K.sel = c.href; K.borrador = null; pintarContactos();
        },
      },
      el("span", { class: "k-avatar", "aria-hidden": "true", text: U.iniciales(c.name) }),
      el("span", { class: "k-fila-texto" },
        el("span", { class: "k-nombre", text: c.name || "(sin nombre)" }),
        sub ? el("span", { class: "k-sub", text: sub }) : null)));
    }
  }
}

function filaDato(etiqueta, valores, tipo) {
  return el("div", { class: "k-dato" },
    el("span", { class: "k-dato-etiqueta", text: etiqueta }),
    el("span", { class: "k-dato-valor" },
      ...valores.map((v) => el("span", { class: "k-copiable", text: v })),
      tipo ? el("span", { class: "k-dato-tipo", text: tipo }) : null));
}

function pintarFicha() {
  const f = $("k-ficha");
  if (!f) return;
  if (K.borrador) { f.replaceChildren(formulario(K.borrador)); return; }
  const c = K.lista.find((x) => x.href === K.sel);
  if (!c) {
    f.replaceChildren(el("p", { class: "hint k-vacio", text: K.lista.length ? "Elija un contacto de la lista." : "" }));
    return;
  }
  const sub = [c.title, c.org].filter(Boolean).join(" · ");
  const datos = [];
  for (const e of c.emails) datos.push(filaDato("Correo", [e.value], e.label));
  for (const p of c.phones) datos.push(filaDato("Teléfono", [p.value], p.label));
  for (const a of c.addresses) datos.push(filaDato("Dirección", U.direccion(a), a.label));
  if (c.birthday) datos.push(filaDato("Cumpleaños", [U.cumple(c.birthday)]));
  if (c.note) datos.push(filaDato("Notas", [c.note]));
  f.replaceChildren(
    el("div", { class: "k-cabecera" },
      el("span", { class: "k-avatar grande", "aria-hidden": "true", text: U.iniciales(c.name) }),
      el("div", { class: "k-cabecera-texto" },
        el("h2", { class: "k-copiable", text: c.name || "(sin nombre)" }),
        sub ? el("div", { class: "k-sub k-copiable", text: sub }) : null),
      c.readOnly ? el("span", { class: "k-solo", text: "Solo lectura" })
        : el("button", { type: "button", class: "outlined", text: "Editar", onclick: () => editar(c) })),
    el("div", { class: "k-datos" }, datos.length ? datos : el("p", { class: "hint", text: "Sin datos." })),
    c.photo ? el("p", { class: "hint k-nota", text: "Tiene foto: se conserva al editar, pero la app no la muestra." }) : null,
    c.readOnly ? null : el("div", { class: "k-pie" },
      el("button", { type: "button", class: "text peligro", text: "Borrar contacto", onclick: () => borrarContacto(c) })));
}

const copia = (x) => JSON.parse(JSON.stringify(x));

function editar(c) {
  K.borrador = copia(c);
  K.cambiado = false;
  pintarFicha();
  const n = $("k-given");
  if (n) n.focus();
}

function nuevoContacto() {
  const libro = libroActual();
  if (!libro || libro.readOnly) return;
  descartar().then((ok) => {
    if (!ok) return;
    K.borrador = { href: "", book: libro.path, name: "", given: "", family: "", org: "", title: "", note: "", birthday: "",
      emails: [{ id: "", kind: "home", label: "", value: "" }], phones: [{ id: "", kind: "cell", label: "", value: "" }], addresses: [] };
    K.cambiado = false;
    pintarContactos();
    $("k-given").focus();
  });
}

function marcar() { K.cambiado = true; }

function entrada(texto, valor, alCambiar, extra = {}) {
  const input = el(extra.multilinea ? "textarea" : "input", Object.assign({ type: extra.multilinea ? undefined : (extra.tipo || "text"),
    spellcheck: "false", placeholder: extra.placeholder, id: extra.id, rows: extra.multilinea ? "3" : undefined }, {}));
  input.value = valor || "";
  input.addEventListener("input", () => { alCambiar(input.value); marcar(); });
  return el("label", { class: "field" + (extra.clase ? " " + extra.clase : "") }, texto ? el("span", { text: texto }) : null, input);
}

// selectorTipo muestra los tipos estándar; una etiqueta propia (de DAVx5 o
// Apple) aparece como opción y se conserva mientras no se cambie.
function selectorTipo(grupo, e) {
  const sel = el("select", { class: "k-tipo", "aria-label": "Tipo" });
  const estandar = TIPOS[grupo].find(([k]) => k === e.kind);
  if (e.id && e.label && (!estandar || estandar[1] !== e.label)) {
    sel.append(el("option", { value: "keep", text: e.label }));
  }
  for (const [k, t] of TIPOS[grupo]) sel.append(el("option", { value: k, text: t }));
  const original = e.kind;
  sel.value = sel.querySelector('option[value="keep"]') ? "keep" : e.kind;
  sel.addEventListener("change", () => { e.kind = sel.value === "keep" ? original : sel.value; marcar(); });
  return sel;
}

function bloqueEntradas(grupo, titulo, textoAnadir, d) {
  const cont = el("div", { class: "k-bloque" }, el("span", { class: "k-bloque-titulo", text: titulo }));
  const quitar = (i) => el("button", { type: "button", class: "icon-button small", title: "Quitar", "aria-label": "Quitar",
    onclick: () => { d[grupo].splice(i, 1); marcar(); pintarFicha(); } }, "×");
  d[grupo].forEach((e, i) => {
    if (grupo === "addresses") {
      cont.append(el("div", { class: "k-direccion" },
        el("div", { class: "k-linea" }, selectorTipo(grupo, e),
          entrada("", e.street, (v) => { e.street = v; }, { placeholder: "Calle y número", clase: "crece" }), quitar(i)),
        el("div", { class: "k-linea k-sangria" },
          entrada("", e.postal, (v) => { e.postal = v; }, { placeholder: "Código postal", clase: "corto" }),
          entrada("", e.locality, (v) => { e.locality = v; }, { placeholder: "Localidad", clase: "crece" }),
          entrada("", e.region, (v) => { e.region = v; }, { placeholder: "Provincia", clase: "crece" }),
          entrada("", e.country, (v) => { e.country = v; }, { placeholder: "País", clase: "crece" }))));
    } else {
      cont.append(el("div", { class: "k-linea" }, selectorTipo(grupo, e),
        entrada("", e.value, (v) => { e.value = v; }, { tipo: grupo === "emails" ? "email" : "tel", clase: "crece" }), quitar(i)));
    }
  });
  cont.append(el("button", { type: "button", class: "text small k-anadir", text: "+ " + textoAnadir, onclick: () => {
    d[grupo].push({ id: "", kind: TIPOS[grupo][0][0], label: "", value: "", street: "", postal: "", locality: "", region: "", country: "" });
    marcar(); pintarFicha();
  } }));
  return cont;
}

function formulario(d) {
  const form = el("form", { class: "k-form", onsubmit: (e) => { e.preventDefault(); guardarContacto(); } },
    el("div", { class: "k-rejilla" },
      entrada("Nombre", d.given, (v) => { d.given = v; }, { id: "k-given" }),
      entrada("Apellidos", d.family, (v) => { d.family = v; }),
      entrada("Empresa", d.org, (v) => { d.org = v; }),
      entrada("Cargo", d.title, (v) => { d.title = v; })),
    bloqueEntradas("emails", "Correos", "Añadir correo", d),
    bloqueEntradas("phones", "Teléfonos", "Añadir teléfono", d),
    bloqueEntradas("addresses", "Direcciones", "Añadir dirección", d),
    el("div", { class: "k-rejilla k-rejilla-12" },
      entrada("Cumpleaños", d.birthday, (v) => { d.birthday = v; }, { placeholder: "14/03 o 14/03/1980" }),
      entrada("Notas", d.note, (v) => { d.note = v; }, { multilinea: true })),
    el("div", { class: "actions" },
      el("button", { type: "button", class: "text", text: "Cancelar", onclick: async () => {
        if (!(await descartar())) return;
        K.borrador = null; pintarContactos();
      } }),
      el("button", { type: "submit", class: "filled", id: "k-guardar", text: "Guardar" })));
  form.addEventListener("keydown", (e) => {
    if (e.key === "Escape") { e.preventDefault(); form.querySelector(".actions .text").click(); }
  });
  return form;
}

async function guardarContacto() {
  const d = K.borrador;
  if (!d) return;
  const boton = $("k-guardar");
  boton.disabled = true;
  try {
    const c = await api.SaveContact(d);
    const i = K.lista.findIndex((x) => x.href === c.href);
    if (i >= 0) K.lista[i] = c; else K.lista.push(c);
    K.lista.sort((a, b) => U.plegar(a.name).localeCompare(U.plegar(b.name), "es"));
    K.sel = c.href; K.borrador = null; K.cambiado = false;
    pintarLibros();
    pintarContactos();
    avisar("Contacto guardado.");
  } catch (e) {
    avisar(mensajeError(e));
    boton.disabled = false;
    if (/cambiado en el servidor|ya no existe/.test(mensajeError(e))) {
      K.borrador = null; K.cambiado = false;
      await cargarContactos();
    }
  }
}

async function borrarContacto(c) {
  const ok = await confirmar("Se borrará «" + (c.name || "sin nombre") + "». No se puede deshacer y el móvil también lo borrará al sincronizar.", "Borrar");
  if (!ok) return;
  try {
    await api.DeleteContact(c.href);
    K.lista = K.lista.filter((x) => x.href !== c.href);
    K.sel = null;
    pintarLibros();
    pintarContactos();
    avisar("Contacto borrado.");
  } catch (e) {
    avisar(mensajeError(e));
    await cargarContactos();
  }
}

vistas.contactos = {
  construida: false,
  mostrar() {
    if (!this.construida) { construirContactos(); this.construida = true; }
    if (K.libretas === null) cargarLibretas();
    else { pintarLibros(); pintarContactos(); }
  },
  async sincronizar() {
    if (!(await descartar())) return;
    K.borrador = null;
    await cargarLibretas();
  },
  status(st) {
    if (!st.connected) {
      Object.assign(K, { libretas: null, libro: null, lista: [], sel: null, borrador: null, cambiado: false, error: "" });
      if (this.construida) { pintarLibros(); pintarContactos(); }
    }
  },
};
