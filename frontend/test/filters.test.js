"use strict";
const test = require("node:test");
const assert = require("node:assert/strict");
const F = require("../dist/filters.js");

// 17 de diciembre de 2026, 12:00 hora local.
const ahora = new Date(2026, 11, 17, 12, 0);
const t = (uid, title, o = {}) => Object.assign({ uid, title, notes: "", priority: 0, completed: false, due: { date: "", time: "" }, tags: [], parent: "", order: 0 }, o);
const tareas = [
  t("a", "Presupuesto reforma", { priority: 5, due: { date: "2026-05-29", time: "" }, tags: ["COMERCIAL"] }),
  t("b", "Baja del gimnasio", { priority: 1, due: { date: "2026-12-17", time: "09:00" }, tags: ["INTERNO"] }),
  t("c", "Regar plantas", { due: { date: "2026-12-17", time: "" }, tags: ["PERSONAL"] }),
  t("d", "Fotos del mes", { priority: 5, due: { date: "2026-12-23", time: "" }, tags: ["personal"] }),
  t("e", "Seguro del coche", { priority: 2, due: { date: "2027-01-10", time: "" }, tags: ["PERSONAL"] }),
  t("f", "Leer libro", { priority: 9 }),
  t("g", "Acta de Pitágoras", { due: { date: "2026-12-30", time: "" }, tags: ["PITÁGORAS"], notes: "seguimiento mensual" }),
  t("h", "Hecha", { completed: true, due: { date: "2026-12-01", time: "" } }),
  t("s", "Subtarea urgente", { priority: 1, parent: "f", due: { date: "2026-12-18", time: "" } }),
];
const uids = (res) => {
  const out = [];
  const rec = (n) => { out.push((n.contexto ? "~" : "") + n.task.uid); n.hijos.forEach(rec); };
  res.arbol.forEach(rec);
  return out.join(" ");
};
const con = (o) => Object.assign(F.vacio(), o);

test("sin filtros: pendientes por vencimiento, sin fecha al final, subtareas bajo su padre", () => {
  const r = F.aplicar(tareas, F.vacio(), ahora);
  assert.equal(uids(r), "a b c d g e f s");
  assert.equal(r.total, 8);
  assert.equal(r.mostradas, 8);
});

test("vencimiento: varias opciones se suman", () => {
  assert.equal(uids(F.aplicar(tareas, con({ vencimiento: ["vencidas"] }), ahora)), "a b");
  assert.equal(uids(F.aplicar(tareas, con({ vencimiento: ["vencidas", "hoy"] }), ahora)), "a b c");
  assert.equal(uids(F.aplicar(tareas, con({ vencimiento: ["semana"] }), ahora)), "b c d ~f s");
  assert.equal(uids(F.aplicar(tareas, con({ vencimiento: ["mes"] }), ahora)), "b c d g ~f s");
  assert.equal(uids(F.aplicar(tareas, con({ vencimiento: ["proximo"] }), ahora)), "e");
  assert.equal(uids(F.aplicar(tareas, con({ vencimiento: ["sinfecha"] }), ahora)), "f");
});

test("entre filtros se exigen todos; etiquetas sin distinguir mayúsculas ni tildes", () => {
  const r = F.aplicar(tareas, con({ vencimiento: ["semana", "proximo"], etiquetas: ["PERSONAL"] }), ahora);
  assert.equal(uids(r), "c d e");
  assert.equal(r.mostradas, 3);
  assert.equal(uids(F.aplicar(tareas, con({ etiquetas: ["pitagoras"] }), ahora)), "g");
  assert.equal(uids(F.aplicar(tareas, con({ prioridad: ["alta", "media"], etiquetas: ["interno", "comercial"] }), ahora)), "a b");
});

test("texto: título, notas y etiquetas, sin tildes, todas las palabras", () => {
  assert.equal(uids(F.aplicar(tareas, con({ texto: "pitagoras" }), ahora)), "g");
  assert.equal(uids(F.aplicar(tareas, con({ texto: "SEGUIMIENTO mensual" }), ahora)), "g");
  assert.equal(uids(F.aplicar(tareas, con({ texto: "seguro gimnasio" }), ahora)), "");
});

test("completadas solo si se piden, y al final", () => {
  assert.ok(!uids(F.aplicar(tareas, F.vacio(), ahora)).includes("h"));
  const r = F.aplicar(tareas, con({ completadas: true }), ahora);
  assert.ok(uids(r).endsWith("h"));
  assert.equal(r.total, 9);
});

test("órdenes", () => {
  assert.equal(uids(F.aplicar(tareas, con({ orden: "prioridad" }), ahora)), "b e a d f s c g");
  assert.equal(uids(F.aplicar(tareas, con({ orden: "titulo" }), ahora)).split(" ")[0], "g");
  const manual = [t("x", "X", { order: 30 }), t("y", "Y", { order: 10 }), t("z", "Z")];
  assert.equal(uids(F.aplicar(manual, con({ orden: "manual" }), ahora)), "y x z");
});

test("recuentos por opción", () => {
  const r = F.recuentos(tareas, F.vacio(), ahora);
  assert.equal(r.vencimiento.vencidas, 2);
  assert.equal(r.vencimiento.hoy, 2);
  assert.equal(r.prioridad.alta, 3);
  assert.deepEqual(r.etiquetas.map((e) => e.nombre + ":" + e.n), ["PERSONAL:3", "COMERCIAL:1", "INTERNO:1", "PITÁGORAS:1"]);
});

test("normalizar descarta lo que no existe", () => {
  const f = F.normalizar({ vencimiento: ["hoy", "ayer", 3], prioridad: ["alta", "x"], orden: "raro", texto: 5, completadas: "sí" });
  assert.deepEqual(f, { vencimiento: ["hoy"], prioridad: ["alta"], etiquetas: [], texto: "", orden: "vencimiento", completadas: false });
  assert.deepEqual(F.normalizar(null), F.vacio());
});
