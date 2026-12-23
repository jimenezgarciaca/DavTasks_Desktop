"use strict";

// Sugerencias de etiquetas: grafía existente para variaciones de mayúsculas
// o tildes, y sugerencia ante erratas. Funciones puras, probadas con node.

(function (global) {
  function plegar(s) {
    return String(s || "").normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase().trim();
  }

  // distancia de edición con transposiciones (Damerau-Levenshtein restringida).
  function distancia(a, b) {
    a = Array.from(a); b = Array.from(b);
    const m = a.length, n = b.length;
    const d = Array.from({ length: m + 1 }, (_, i) => [i].concat(new Array(n).fill(0)));
    for (let j = 1; j <= n; j++) d[0][j] = j;
    for (let i = 1; i <= m; i++) {
      for (let j = 1; j <= n; j++) {
        const c = a[i - 1] === b[j - 1] ? 0 : 1;
        d[i][j] = Math.min(d[i - 1][j] + 1, d[i][j - 1] + 1, d[i - 1][j - 1] + c);
        if (i > 1 && j > 1 && a[i - 1] === b[j - 2] && a[i - 2] === b[j - 1]) d[i][j] = Math.min(d[i][j], d[i - 2][j - 2] + 1);
      }
    }
    return d[m][n];
  }

  // tolerancia: 1 en etiquetas de 5 letras o más, 2 en las de 8 o más.
  function tolerancia(len) {
    if (len >= 8) return 2;
    if (len >= 5) return 1;
    return 0;
  }

  // buscar devuelve { tipo: "igual" | "errata" | "nueva", nombre } para una
  // etiqueta escrita, frente a las conocidas ([{name, count}]).
  function buscar(escrita, conocidas) {
    const k = plegar(escrita);
    if (!k) return { tipo: "nueva", nombre: escrita };
    let mejor = null;
    for (const c of conocidas) {
      const kc = plegar(c.name);
      if (kc === k) return { tipo: "igual", nombre: c.name };
      const tol = tolerancia(Math.min(Array.from(k).length, Array.from(kc).length));
      if (!tol) continue;
      const dist = distancia(k, kc);
      if (dist <= tol && (!mejor || dist < mejor.dist || (dist === mejor.dist && c.count > mejor.count))) {
        mejor = { dist, count: c.count, nombre: c.name };
      }
    }
    return mejor ? { tipo: "errata", nombre: mejor.nombre } : { tipo: "nueva", nombre: escrita };
  }

  // prefijo: etiquetas conocidas que empiezan por lo escrito (sin tildes),
  // por uso, como mucho "max".
  function prefijo(escrito, conocidas, max) {
    const k = plegar(escrito);
    return conocidas.filter((c) => plegar(c.name).startsWith(k) && plegar(c.name) !== k).slice(0, max || 6);
  }

  // tokenEn devuelve la etiqueta "#..." que contiene la posición del cursor,
  // o null. No cuenta "\#" ni las etiquetas entre paréntesis.
  function tokenEn(texto, pos) {
    let ini = pos;
    while (ini > 0 && !/\s/.test(texto[ini - 1])) ini--;
    let fin = pos;
    while (fin < texto.length && !/\s/.test(texto[fin])) fin++;
    const tok = texto.slice(ini, fin);
    if (!tok.startsWith("#") || tok.startsWith("#(")) return null;
    return { ini, fin, valor: tok.slice(1) };
  }

  // reemplazar cambia la etiqueta "#vieja" (palabra suelta) por "#nueva".
  function reemplazar(texto, vieja, nueva) {
    const esc = vieja.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    const re = new RegExp("(^|\\s)#" + esc + "(?=\\s|$)", "g");
    const destino = /\s/.test(nueva) ? "#(" + nueva + ")" : "#" + nueva;
    return texto.replace(re, (m, pre) => pre + destino);
  }

  const api = { plegar, distancia, buscar, prefijo, tokenEn, reemplazar };
  if (typeof module !== "undefined" && module.exports) module.exports = api;
  else global.Etiquetas = api;
})(typeof window !== "undefined" ? window : globalThis);
