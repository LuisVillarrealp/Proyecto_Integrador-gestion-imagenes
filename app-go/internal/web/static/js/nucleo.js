// nucleo.js — piezas pequeñas que usan todas las pantallas: crear elementos,
// íconos, formatos de fecha y tamaño, avisos y diálogos.
//
// REGLA DE SEGURIDAD: aquí nunca se arma HTML a partir de texto. Todo texto que viene del
// servidor (nombres, etiquetas, campañas...) entra como texto, así que aunque
// alguien guarde "<script>" como nombre de una imagen, se muestra tal cual y
// no se ejecuta. (Además la política CSP del servidor lo bloquearía.)

/**
 * h("div", { class: "caja", onclick: funcion }, "texto", otroElemento)
 * Crea un elemento HTML. Los hijos pueden ser texto, elementos o listas.
 */
export function h(etiqueta, atributos = {}, ...hijos) {
  const elemento = document.createElement(etiqueta);
  for (const [nombre, valor] of Object.entries(atributos || {})) {
    if (valor === null || valor === undefined || valor === false) continue;
    if (nombre === "class") elemento.className = valor;
    else if (nombre.startsWith("on") && typeof valor === "function") elemento.addEventListener(nombre.slice(2), valor);
    else if (nombre === "value") elemento.value = valor;
    else if (nombre === "checked" || nombre === "disabled" || nombre === "selected") elemento[nombre] = Boolean(valor);
    else if (valor === true) elemento.setAttribute(nombre, "");
    else elemento.setAttribute(nombre, String(valor));
  }
  agregarHijos(elemento, hijos);
  return elemento;
}

function agregarHijos(elemento, hijos) {
  for (const hijo of hijos.flat(Infinity)) {
    if (hijo === null || hijo === undefined || hijo === false) continue;
    elemento.append(hijo instanceof Node ? hijo : document.createTextNode(String(hijo)));
  }
}

/** Vacía un elemento y le pone hijos nuevos. */
export function reemplazarHijos(elemento, ...hijos) {
  elemento.replaceChildren();
  agregarHijos(elemento, hijos);
}

/** Ícono (ver las clases i-* en estilos.css). Es decorativo: se oculta a lectores de pantalla. */
export function icono(nombre) {
  return h("span", { class: `icono i-${nombre}`, "aria-hidden": "true" });
}

// ---------- formatos ----------

const formatoDeNumero = new Intl.NumberFormat("es-EC", { maximumFractionDigits: 1 });
const formatoDeFecha = new Intl.DateTimeFormat("es-EC", { dateStyle: "medium", timeStyle: "short" });

export function formatearTamano(bytes) {
  if (!Number.isFinite(bytes)) return "—";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${formatoDeNumero.format(bytes / 1024)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${formatoDeNumero.format(bytes / (1024 * 1024))} MB`;
  return `${formatoDeNumero.format(bytes / (1024 * 1024 * 1024))} GB`;
}

export function formatearFecha(textoIso) {
  const fecha = new Date(textoIso);
  return Number.isNaN(fecha.getTime()) ? "—" : formatoDeFecha.format(fecha);
}

export function formatearNumero(numero) {
  return Number.isFinite(numero) ? formatoDeNumero.format(numero) : "—";
}

export const NOMBRE_DE_NIVEL = { publica: "Pública", interna: "Interna", confidencial: "Confidencial" };

/** Etiqueta de nivel: color + texto (nunca solo color). */
export function chipDeNivel(nivel) {
  return h("span", { class: `nivel nivel-${nivel}` }, NOMBRE_DE_NIVEL[nivel] || nivel);
}

// ---------- avisos (toasts) ----------

export function avisar(texto, tipo = "ok") {
  const contenedor = document.getElementById("avisos");
  const aviso = h("div", { class: `aviso aviso-${tipo}`, role: tipo === "error" ? "alert" : "status" },
    icono(tipo === "error" ? "alerta" : "check"), h("span", {}, texto));
  contenedor.append(aviso);
  setTimeout(() => aviso.remove(), tipo === "error" ? 8000 : 4500);
}

// ---------- diálogos ----------

/**
 * Abre un <dialog> modal con el contenido dado. Devuelve { cerrar, dialogo }.
 * El navegador se encarga de atrapar el foco y de cerrar con Escape.
 */
export function abrirDialogo(contenido, { clase = "" } = {}) {
  const dialogo = h("dialog", { class: clase }, contenido);
  document.body.append(dialogo);
  const cerrar = () => dialogo.close();
  dialogo.addEventListener("close", () => dialogo.remove());
  dialogo.showModal();
  return { cerrar, dialogo };
}

/** Pregunta "¿seguro?" y devuelve una promesa con true (sí) o false (no). */
export function confirmar({ titulo, texto, textoConfirmar, peligro = false }) {
  return new Promise((resolver) => {
    let decision = false;
    const botonSi = h("button", { class: `boton ${peligro ? "boton-peligro-fuerte" : "boton-primario"}`, type: "button",
      onclick: () => { decision = true; cerrar(); } }, textoConfirmar);
    const botonNo = h("button", { class: "boton", type: "button", onclick: () => cerrar() }, "Cancelar");
    const { cerrar, dialogo } = abrirDialogo([
      h("div", { class: "dialogo-cuerpo" }, h("h2", { class: "dialogo-titulo" }, titulo), h("p", {}, texto)),
      h("div", { class: "dialogo-pie" }, botonNo, botonSi),
    ]);
    dialogo.addEventListener("close", () => resolver(decision));
    botonNo.focus();
  });
}

/** Texto de error para mostrar en pantalla, a partir de cualquier excepción. */
export function textoDeError(error) {
  return error && error.message ? error.message : "Ocurrió un error inesperado.";
}

/** Línea de error con ícono, para formularios. */
export function lineaDeError(texto) {
  return h("p", { class: "mensaje-error", role: "alert" }, icono("alerta"), h("span", {}, texto));
}
