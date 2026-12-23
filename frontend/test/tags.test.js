"use strict";
const test = require("node:test");
const assert = require("node:assert/strict");
const E = require("../dist/tags.js");

const conocidas = [
  { name: "PERSONAL", count: 11 }, { name: "PITÁGORAS", count: 3 }, { name: "casa", count: 2 }, { name: "INTERNO", count: 6 },
];

test("mayúsculas y tildes: la grafía existente", () => {
  for (const s of ["pitagoras", "PITAGORAS", "Pitágoras", "pitágoras"]) assert.deepEqual(E.buscar(s, conocidas), { tipo: "igual", nombre: "PITÁGORAS" });
});

test("erratas según la longitud", () => {
  assert.deepEqual(E.buscar("ptagoras", conocidas), { tipo: "errata", nombre: "PITÁGORAS" });
  assert.deepEqual(E.buscar("pitagorsa", conocidas), { tipo: "errata", nombre: "PITÁGORAS" });
  assert.deepEqual(E.buscar("intrno", conocidas), { tipo: "errata", nombre: "INTERNO" });
  assert.equal(E.buscar("cosa", conocidas).tipo, "nueva");
  assert.equal(E.buscar("persnl", conocidas).tipo, "nueva");
  assert.equal(E.buscar("trabajo", conocidas).tipo, "nueva");
});

test("prefijos", () => {
  assert.deepEqual(E.prefijo("p", conocidas).map((c) => c.name), ["PERSONAL", "PITÁGORAS"]);
  assert.deepEqual(E.prefijo("pita", conocidas).map((c) => c.name), ["PITÁGORAS"]);
  assert.deepEqual(E.prefijo("pitagoras", conocidas), []);
});

test("token bajo el cursor y reemplazo", () => {
  const t = "Revisar #ptagoras @mañana";
  assert.deepEqual(E.tokenEn(t, 12), { ini: 8, fin: 17, valor: "ptagoras" });
  assert.equal(E.tokenEn(t, 3), null);
  assert.equal(E.tokenEn("a \\#b", 4), null);
  assert.equal(E.reemplazar(t, "ptagoras", "PITÁGORAS"), "Revisar #PITÁGORAS @mañana");
  assert.equal(E.reemplazar("#ab #abc", "ab", "X"), "#X #abc");
  assert.equal(E.reemplazar("x #ab", "ab", "dos palabras"), "x #(dos palabras)");
});
