// app.js — arranque de la interfaz: decide si mostrar la entrada o la
// aplicación, arma el menú lateral y cambia de pantalla según la dirección
// (#/imagenes, #/subir, #/usuarios, #/estadisticas).

import { h, icono } from "./nucleo.js";
import { pedirJson, sesion, cargarConfiguracion, SEDES } from "./api.js";
import { mostrarEntrada } from "./vistas/entrada.js";
import { mostrarImagenes } from "./vistas/imagenes.js";
import { mostrarSubir } from "./vistas/subir.js";
import { mostrarUsuarios } from "./vistas/usuarios.js";
import { mostrarEstadisticas } from "./vistas/estadisticas.js";
import { estadoCompartido } from "./estado.js";

const raiz = document.getElementById("raiz");
let configuracion = { login_real: true };
let temporizadorDeSesion = null;
let limpiezaDePantalla = null;

const PANTALLAS = [
  { ruta: "#/imagenes", texto: "Imágenes", icono: "imagen", dibujar: mostrarImagenes, soloAdmin: false },
  { ruta: "#/subir", texto: "Subir imagen", icono: "subir", dibujar: mostrarSubir, soloAdmin: false },
  { ruta: "#/usuarios", texto: "Usuarios", icono: "usuarios", dibujar: mostrarUsuarios, soloAdmin: true },
  { ruta: "#/estadisticas", texto: "Estadísticas", icono: "grafica", dibujar: mostrarEstadisticas, soloAdmin: true },
];

// ---------- entrada y salida ----------

function irAEntrada(mensaje = "") {
  detenerTemporizador();
  if (limpiezaDePantalla) { limpiezaDePantalla(); limpiezaDePantalla = null; }
  sesion.cerrar();
  estadoCompartido.campanasConocidas.clear();
  history.replaceState(null, "", location.pathname);
  mostrarEntrada(raiz, { loginReal: configuracion.login_real, mensajeInicial: mensaje, alEntrar: entrarALaAplicacion });
}

/** Pregunta al servidor quién es el dueño del token y, si es válido, abre la aplicación. */
async function entrarALaAplicacion() {
  const yo = await pedirJson("GET", "/yo");
  yo.campanas.forEach((campana) => estadoCompartido.campanasConocidas.add(campana));
  dibujarMarco(yo);
  iniciarTemporizador();
  if (!PANTALLAS.some((pantalla) => pantalla.ruta === location.hash)) history.replaceState(null, "", `${location.pathname}#/imagenes`);
  mostrarPantallaActual(yo);
}

window.addEventListener("sesion-vencida", () => {
  if (sesion.token()) irAEntrada("Tu sesión terminó. Entra de nuevo.");
});

// ---------- marco: menú lateral ----------

let yoActual = null;

function dibujarMarco(yo) {
  yoActual = yo;
  const esAdministrador = yo.rol === "Administrador";
  const enlaces = PANTALLAS.filter((pantalla) => !pantalla.soloAdmin || esAdministrador).map((pantalla) =>
    h("a", { class: "enlace-nav", href: pantalla.ruta, "data-ruta": pantalla.ruta,
      // Si ya estás en esa pantalla, la dirección no cambia y el navegador no avisa: se redibuja a mano
      // (por ejemplo, para volver al formulario vacío después de subir una imagen).
      onclick: () => { if (location.hash === pantalla.ruta) mostrarPantallaActual(); } },
      icono(pantalla.icono), h("span", {}, pantalla.texto)));
  const selectorSede = h("select", { class: "seleccion", id: "sede", onchange: (evento) => sesion.cambiarSede(evento.target.value) },
    SEDES.map((sede) => h("option", { value: sede, selected: sede === sesion.sede() }, sede)));

  raiz.replaceChildren(h("div", { class: "aplicacion" },
    h("nav", { class: "riel", "aria-label": "Principal" },
      h("div", { class: "espina", "aria-hidden": "true" }),
      h("div", { class: "marca" }, icono("escudo"), h("span", { class: "marca-texto" }, "Gestión segura", h("br"), "de imágenes")),
      h("div", { class: "navegacion" }, enlaces),
      h("div", { class: "riel-pie" },
        h("div", { class: "perfil" }, h("span", { class: "perfil-nombre" }, yo.nombre), h("span", { class: "perfil-rol" }, yo.rol)),
        h("div", { class: "campo" }, h("label", { for: "sede" }, "Sede de trabajo"), selectorSede),
        h("div", { class: "sesion-tiempo", id: "sesion-tiempo", hidden: true }, icono("reloj"), h("span", { id: "sesion-texto" })),
        h("button", { class: "boton boton-salir", type: "button", onclick: () => irAEntrada() }, icono("salir"), "Cerrar sesión"))),
    h("main", { class: "contenido", id: "contenido", tabindex: "-1" })));
}

// ---------- pantallas ----------

function mostrarPantallaActual(yo = yoActual) {
  if (!yo) return;
  const contenido = document.getElementById("contenido");
  if (!contenido) return;
  let pantalla = PANTALLAS.find((candidata) => candidata.ruta === location.hash) || PANTALLAS[0];
  if (pantalla.soloAdmin && yo.rol !== "Administrador") pantalla = PANTALLAS[0]; // el servidor igual lo negaría
  if (location.hash !== pantalla.ruta) history.replaceState(null, "", `${location.pathname}${pantalla.ruta}`); // la dirección muestra donde estás de verdad
  if (limpiezaDePantalla) { limpiezaDePantalla(); limpiezaDePantalla = null; }
  for (const enlace of document.querySelectorAll(".enlace-nav")) {
    if (enlace.dataset.ruta === pantalla.ruta) enlace.setAttribute("aria-current", "page");
    else enlace.removeAttribute("aria-current");
  }
  document.title = `${pantalla.texto} · Gestión segura de imágenes`;
  limpiezaDePantalla = pantalla.dibujar(contenido, { yo }) || null;
}

window.addEventListener("hashchange", () => mostrarPantallaActual());

// ---------- tiempo que le queda a la sesión ----------

function detenerTemporizador() {
  if (temporizadorDeSesion) { clearInterval(temporizadorDeSesion); temporizadorDeSesion = null; }
}

function iniciarTemporizador() {
  detenerTemporizador();
  const actualizar = () => {
    const vence = sesion.vence();
    const caja = document.getElementById("sesion-tiempo");
    if (!vence || !caja) return;
    const segundosRestantes = Math.round((vence - Date.now()) / 1000);
    if (segundosRestantes <= 0) { irAEntrada("Tu sesión venció. Entra de nuevo."); return; }
    caja.hidden = false;
    caja.dataset.poco = String(segundosRestantes < 300);
    document.getElementById("sesion-texto").textContent = segundosRestantes >= 60
      ? `Sesión: ${Math.ceil(segundosRestantes / 60)} min`
      : `Sesión: ${segundosRestantes} s`;
  };
  actualizar();
  temporizadorDeSesion = setInterval(actualizar, 15000);
}

// ---------- arranque ----------

async function arrancar() {
  configuracion = await cargarConfiguracion();
  if (sesion.token()) {
    const vence = sesion.vence();
    if (vence && vence <= Date.now()) { irAEntrada("Tu sesión venció. Entra de nuevo."); return; }
    try {
      await entrarALaAplicacion();
      return;
    } catch {
      // token inválido o servidor sin respuesta: se vuelve a la entrada
    }
  }
  irAEntrada();
}

arrancar();
