"use strict";

// Filtros y orden de la lista de tareas. Solo cambian la vista: no se escribe
// nada en el servidor. Funciones puras, probadas con node (frontend/test).

(function (global) {
  const VENCIMIENTO = [
    { id: "vencidas", texto: "Vencidas" },
    { id: "hoy", texto: "Hoy" },
    { id: "semana", texto: "Próximos 7 días" },
    { id: "mes", texto: "Este mes" },
    { id: "proximo", texto: "Próximo mes" },
    { id: "sinfecha", texto: "Sin fecha" },
  ];
  const PRIORIDAD = [
    { id: "alta", texto: "Alta" },
    { id: "media", texto: "Media" },
    { id: "baja", texto: "Baja" },
    { id: "ninguna", texto: "Sin prioridad" },
  ];
  const ORDEN = [
    { id: "vencimiento", texto: "Vencimiento" },
    { id: "prioridad", texto: "Prioridad" },
    { id: "titulo", texto: "Título" },
    { id: "manual", texto: "Manual (DavTasks)" },
  ];

  function vacio() {
    return { vencimiento: [], prioridad: [], etiquetas: [], texto: "", orden: "vencimiento", completadas: false };
  }

  // normalizar lee lo guardado y descarta valores que ya no existen.
  function normalizar(f) {
    const v = vacio();
    if (!f || typeof f !== "object") return v;
    const ids = (lista) => new Set(lista.map((x) => x.id));
    const vale = (arr, set) => (Array.isArray(arr) ? arr.filter((x) => typeof x === "string" && (!set || set.has(x))) : []);
    v.vencimiento = vale(f.vencimiento, ids(VENCIMIENTO));
    v.prioridad = vale(f.prioridad, ids(PRIORIDAD));
    v.etiquetas = vale(f.etiquetas, null).slice(0, 50);
    v.texto = typeof f.texto === "string" ? f.texto.slice(0, 200) : "";
    v.orden = ids(ORDEN).has(f.orden) ? f.orden : "vencimiento";
    v.completadas = f.completadas === true;
    return v;
  }

  function activos(f) {
    return f.vencimiento.length + f.prioridad.length + f.etiquetas.length + (f.texto.trim() ? 1 : 0);
  }

  // sinTildes pasa a minúsculas y quita las tildes para comparar textos.
  function sinTildes(s) {
    return String(s || "").normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase();
  }

  function claseP(p) {
    if (p >= 1 && p <= 4) return "alta";
    if (p === 5) return "media";
    if (p >= 6 && p <= 9) return "baja";
    return "ninguna";
  }

  function iso(d) {
    return d.getFullYear() + "-" + String(d.getMonth() + 1).padStart(2, "0") + "-" + String(d.getDate()).padStart(2, "0");
  }

  // rangos calcula las fechas de referencia a partir de "ahora".
  function rangos(ahora) {
    const hoy = iso(ahora);
    const semana = iso(new Date(ahora.getFullYear(), ahora.getMonth(), ahora.getDate() + 6));
    const mes = hoy.slice(0, 7);
    const sig = new Date(ahora.getFullYear(), ahora.getMonth() + 1, 1);
    const hhmm = String(ahora.getHours()).padStart(2, "0") + ":" + String(ahora.getMinutes()).padStart(2, "0");
    return { hoy, semana, mes, proximo: iso(sig).slice(0, 7), hhmm };
  }

  function vencida(t, r) {
    if (t.completed || !t.due || !t.due.date) return false;
    if (t.due.date < r.hoy) return true;
    return t.due.date === r.hoy && !!t.due.time && t.due.time < r.hhmm;
  }

  function cumpleFecha(t, id, r) {
    const d = t.due && t.due.date;
    switch (id) {
      case "vencidas": return vencida(t, r);
      case "hoy": return d === r.hoy;
      case "semana": return !!d && d >= r.hoy && d <= r.semana;
      case "mes": return !!d && d.slice(0, 7) === r.mes;
      case "proximo": return !!d && d.slice(0, 7) === r.proximo;
      case "sinfecha": return !d;
      default: return false;
    }
  }

  // cumple: dentro de un filtro basta una opción; entre filtros, todos.
  function cumple(t, f, r) {
    if (!f.completadas && t.completed) return false;
    if (f.vencimiento.length && !f.vencimiento.some((id) => cumpleFecha(t, id, r))) return false;
    if (f.prioridad.length && !f.prioridad.includes(claseP(t.priority))) return false;
    if (f.etiquetas.length) {
      const mias = new Set((t.tags || []).map(sinTildes));
      if (!f.etiquetas.some((e) => mias.has(sinTildes(e)))) return false;
    }
    const q = sinTildes(f.texto).trim();
    if (q) {
      const texto = sinTildes([t.title, t.notes].concat(t.tags || []).join(" "));
      if (!q.split(/\s+/).every((p) => texto.includes(p))) return false;
    }
    return true;
  }

  const RANGO_P = { alta: 0, media: 1, baja: 2, ninguna: 3 };

  function comparador(orden) {
    const fecha = (t) => (t.due && t.due.date ? t.due.date + " " + (t.due.time || "99:99") : "");
    const porFecha = (a, b) => {
      const fa = fecha(a), fb = fecha(b);
      if (!fa !== !fb) return fa ? -1 : 1;
      return fa < fb ? -1 : fa > fb ? 1 : 0;
    };
    const porPrio = (a, b) => RANGO_P[claseP(a.priority)] - RANGO_P[claseP(b.priority)];
    const porTitulo = (a, b) => sinTildes(a.title).localeCompare(sinTildes(b.title), "es");
    const porManual = (a, b) => {
      const oa = Number.isFinite(a.order) && a.order !== 0 ? a.order : null;
      const ob = Number.isFinite(b.order) && b.order !== 0 ? b.order : null;
      if (oa === null && ob === null) return 0;
      if (oa === null) return 1;
      if (ob === null) return -1;
      return oa - ob;
    };
    const cadena = {
      vencimiento: [porFecha, porPrio, porTitulo],
      prioridad: [porPrio, porFecha, porTitulo],
      titulo: [porTitulo, porFecha],
      manual: [porManual, porFecha, porPrio, porTitulo],
    }[orden] || [porFecha, porPrio, porTitulo];
    return (a, b) => {
      if (!!a.completed !== !!b.completed) return a.completed ? 1 : -1;
      for (const c of cadena) {
        const r = c(a, b);
        if (r) return r;
      }
      return 0;
    };
  }

  // aplicar devuelve el árbol a pintar: cada nodo es { task, contexto, hijos }.
  // Una tarea que no cumple el filtro aparece como contexto (atenuada) si
  // alguna de sus subtareas lo cumple, para no perder dónde está.
  function aplicar(tasks, f, ahora) {
    const r = rangos(ahora);
    const porUID = new Map(tasks.map((t) => [t.uid, t]));
    const hijos = new Map();
    const raices = [];
    for (const t of tasks) {
      const padre = t.parent && t.parent !== t.uid && porUID.has(t.parent) ? t.parent : "";
      if (padre) {
        if (!hijos.has(padre)) hijos.set(padre, []);
        hijos.get(padre).push(t);
      } else {
        raices.push(t);
      }
    }
    const cmp = comparador(f.orden);
    const visto = new Set();
    let total = 0;
    let mostradas = 0;
    const construir = (t) => {
      if (visto.has(t.uid)) return null;
      visto.add(t.uid);
      if (f.completadas || !t.completed) total++;
      const ok = cumple(t, f, r);
      if (ok) mostradas++;
      const subs = (hijos.get(t.uid) || []).slice().sort(cmp).map(construir).filter(Boolean);
      if (!ok && !subs.length) return null;
      return { task: t, contexto: !ok, hijos: subs };
    };
    const arbol = raices.slice().sort(cmp).map(construir).filter(Boolean);
    return { arbol, total, mostradas };
  }

  // recuentos: cuántas tareas pendientes (o todas, si se muestran las
  // completadas) cumplen cada opción, sin contar los demás filtros.
  function recuentos(tasks, f, ahora) {
    const r = rangos(ahora);
    const base = tasks.filter((t) => f.completadas || !t.completed);
    const venc = {};
    for (const o of VENCIMIENTO) venc[o.id] = base.filter((t) => cumpleFecha(t, o.id, r)).length;
    const prio = {};
    for (const o of PRIORIDAD) prio[o.id] = base.filter((t) => claseP(t.priority) === o.id).length;
    const tags = new Map();
    for (const t of base) {
      for (const g of t.tags || []) {
        const k = sinTildes(g);
        const e = tags.get(k) || { nombre: g, n: 0 };
        e.n++;
        tags.set(k, e);
      }
    }
    const etiquetas = [...tags.values()].sort((a, b) => b.n - a.n || sinTildes(a.nombre).localeCompare(sinTildes(b.nombre), "es"));
    return { vencimiento: venc, prioridad: prio, etiquetas };
  }

  const api = { VENCIMIENTO, PRIORIDAD, ORDEN, vacio, normalizar, activos, aplicar, recuentos, cumple, rangos, sinTildes };
  if (typeof module !== "undefined" && module.exports) module.exports = api;
  else global.Filtros = api;
})(typeof window !== "undefined" ? window : globalThis);
