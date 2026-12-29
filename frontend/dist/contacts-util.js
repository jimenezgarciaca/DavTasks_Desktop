"use strict";

// Funciones puras de la vista de contactos, probadas con node (frontend/test).

(function (global) {
  function plegar(s) {
    return String(s || "").toLowerCase().normalize("NFD").replace(/[\u0300-\u036f]/g, "");
  }

  // Letra del índice: la inicial sin tilde; la ñ tiene la suya y lo demás va a "#".
  function letra(nombre) {
    const c = String(nombre || "").trim().charAt(0).toLowerCase();
    if (c === "ñ") return "Ñ";
    const p = plegar(c);
    return /[a-z]/.test(p) ? p.toUpperCase() : "#";
  }

  function iniciales(nombre) {
    const partes = String(nombre || "").trim().split(/\s+/).filter((p) => /\p{L}|\p{N}/u.test(p.charAt(0)));
    return partes.slice(0, 2).map((p) => p.charAt(0).toUpperCase()).join("") || "?";
  }

  const digitos = (s) => String(s || "").replace(/\D/g, "");

  // coincide busca en nombre, empresa, correos y teléfonos (estos, por sus cifras).
  function coincide(c, texto) {
    const q = plegar(texto).trim();
    if (!q) return true;
    const campos = [c.name, c.org, c.title, ...(c.emails || []).map((e) => e.value)].map(plegar);
    if (q.split(/\s+/).every((w) => campos.some((f) => f.includes(w)))) return true;
    const d = digitos(q);
    return d.length >= 3 && d.length === q.replace(/[\s+().-]/g, "").length && (c.phones || []).some((p) => digitos(p.value).includes(d));
  }

  // agrupar devuelve [{letra, contactos}] en el orden en que llegan (ya ordenados).
  function agrupar(lista) {
    const out = [];
    for (const c of lista) {
      const l = letra(c.name);
      if (!out.length || out[out.length - 1].letra !== l) out.push({ letra: l, contactos: [] });
      out[out.length - 1].contactos.push(c);
    }
    return out;
  }

  const MESES = ["enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"];

  // cumple pasa "14/03/1980" o "14/03" a "14 de marzo de 1980" o "14 de marzo".
  function cumple(s) {
    const m = /^(\d{1,2})\/(\d{1,2})(?:\/(\d{4}))?$/.exec(String(s || "").trim());
    if (!m || +m[2] < 1 || +m[2] > 12) return String(s || "");
    return +m[1] + " de " + MESES[+m[2] - 1] + (m[3] ? " de " + m[3] : "");
  }

  function direccion(a) {
    const linea2 = [a.postal, a.locality].filter(Boolean).join(" ");
    return [a.street, linea2, a.region, a.country].filter(Boolean);
  }

  const api = { plegar, letra, iniciales, coincide, agrupar, cumple, direccion };
  if (typeof module !== "undefined" && module.exports) module.exports = api;
  else global.ContactosUtil = api;
})(typeof window !== "undefined" ? window : globalThis);
