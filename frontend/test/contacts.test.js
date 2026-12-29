"use strict";
const test = require("node:test");
const assert = require("node:assert/strict");
const U = require("../dist/contacts-util.js");

const c = (name, o = {}) => Object.assign({ name, org: "", title: "", emails: [], phones: [] }, o);

test("letra e iniciales", () => {
  assert.equal(U.letra("Álvaro"), "A");
  assert.equal(U.letra("ñu"), "Ñ");
  assert.equal(U.letra("+34 600"), "#");
  assert.equal(U.iniciales("Lucía Martín Ortega"), "LM");
  assert.equal(U.iniciales(""), "?");
  assert.equal(U.iniciales("(Ana) Gil"), "G");
});

test("búsqueda por nombre, empresa, correo y teléfono", () => {
  const x = c("Lucía Martín", { org: "Estudio Norte", emails: [{ value: "lucia@example.com" }], phones: [{ value: "+34 600 000 111" }] });
  assert.ok(U.coincide(x, "lucia"));
  assert.ok(U.coincide(x, "martin estudio"));
  assert.ok(U.coincide(x, "example.com"));
  assert.ok(U.coincide(x, "600 000"));
  assert.ok(U.coincide(x, "000111"));
  assert.ok(!U.coincide(x, "60"));
  assert.ok(!U.coincide(x, "pedro"));
});

test("agrupar y fechas", () => {
  const g = U.agrupar([c("Ana"), c("álvaro"), c("Bruno"), c("Ñu")]);
  assert.deepEqual(g.map((x) => x.letra + x.contactos.length), ["A2", "B1", "Ñ1"]);
  assert.equal(U.cumple("14/03/1980"), "14 de marzo de 1980");
  assert.equal(U.cumple("1/12"), "1 de diciembre");
  assert.deepEqual(U.direccion({ street: "Calle 1", postal: "28000", locality: "Madrid", region: "", country: "España" }), ["Calle 1", "28000 Madrid", "España"]);
});
