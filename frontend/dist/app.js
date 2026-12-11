"use strict";

// Texto que llega del servidor o de Go: siempre como texto, nunca como HTML.
function setText(id, value) {
  document.getElementById(id).textContent = value;
}

const vistas = {
  tareas: { titulo: "Tareas", mensaje: "La conexión con el servidor CalDAV llega en la versión 0.2." },
  calendario: { titulo: "Calendario", mensaje: "El calendario llega en la versión 0.4." },
};

for (const boton of document.querySelectorAll(".rail-item")) {
  boton.addEventListener("click", () => {
    for (const otro of document.querySelectorAll(".rail-item")) {
      otro.removeAttribute("aria-current");
    }
    boton.setAttribute("aria-current", "page");
    const vista = vistas[boton.dataset.view];
    setText("titulo", vista.titulo);
    setText("mensaje", vista.mensaje);
  });
}

const app = window.go && window.go.main && window.go.main.App;
if (app) {
  app.Version()
    .then((v) => setText("version", v))
    .catch(() => setText("version", "DavTasks Desktop (versión no disponible)"));
}

// Sin menú contextual del navegador ni recarga con F5.
document.addEventListener("contextmenu", (e) => e.preventDefault());
document.addEventListener("keydown", (e) => {
  if (e.key === "F5" || (e.ctrlKey && e.key.toLowerCase() === "r")) {
    e.preventDefault();
  }
});
