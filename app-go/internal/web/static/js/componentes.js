// componentes.js — piezas de formulario que se repiten en varias pantallas:
// el campo de etiquetas y el selector de confidencialidad.

import { h, icono, NOMBRE_DE_NIVEL } from "./nucleo.js";

const MAXIMO_ETIQUETAS = 20;
const MAXIMO_LARGO_ETIQUETA = 40;

let contadorDeCampos = 0;
export function nuevoId(prefijo) {
  contadorDeCampos += 1;
  return `${prefijo}-${contadorDeCampos}`;
}

/**
 * Campo para escribir etiquetas: se agregan con Enter o coma, y se quitan con
 * la "x" o con Retroceso. Las etiquetas van en minúscula (como las guarda el
 * servidor); para campañas se usa { minusculas: false }.
 * Devuelve { elemento, obtener, id } (id sirve para el <label>).
 */
export function campoEtiquetas(etiquetasIniciales = [], { minusculas = true, ayudaDeEscritura = "Escribe y pulsa Enter" } = {}) {
  const etiquetas = [];
  const id = nuevoId("etiquetas");
  const lista = h("span", { class: "etiquetas" });
  const entrada = h("input", { id, type: "text", autocomplete: "off", placeholder: ayudaDeEscritura, maxlength: MAXIMO_LARGO_ETIQUETA });
  const elemento = h("div", { class: "entrada-etiquetas", onclick: () => entrada.focus() }, lista, entrada);

  function dibujar() {
    lista.replaceChildren(...etiquetas.map((texto) =>
      h("span", { class: "etiqueta" }, texto,
        h("button", { type: "button", "aria-label": `Quitar la etiqueta ${texto}`, onclick: () => quitar(texto) }, icono("cerrar")))));
    lista.hidden = etiquetas.length === 0;
  }
  function agregar(textoCrudo) {
    const recortado = textoCrudo.trim().slice(0, MAXIMO_LARGO_ETIQUETA);
    const texto = minusculas ? recortado.toLowerCase() : recortado;
    if (texto && !etiquetas.includes(texto) && etiquetas.length < MAXIMO_ETIQUETAS) etiquetas.push(texto);
    dibujar();
  }
  function quitar(texto) {
    etiquetas.splice(etiquetas.indexOf(texto), 1);
    dibujar();
    entrada.focus();
  }
  entrada.addEventListener("keydown", (evento) => {
    if (evento.key === "Enter" || evento.key === ",") {
      evento.preventDefault();
      agregar(entrada.value);
      entrada.value = "";
    } else if (evento.key === "Backspace" && entrada.value === "" && etiquetas.length > 0) {
      etiquetas.pop();
      dibujar();
    }
  });
  entrada.addEventListener("blur", () => { agregar(entrada.value); entrada.value = ""; });
  etiquetasIniciales.forEach((texto) => agregar(texto));
  dibujar();

  return {
    elemento,
    id,
    obtener() { agregar(entrada.value); entrada.value = ""; return [...etiquetas]; },
  };
}

const DESCRIPCION_DE_NIVEL = {
  publica: "Lista para publicar en redes.",
  interna: "Uso dentro de la agencia.",
  confidencial: "Material sin publicar, como la nueva camiseta.",
};

/** Tres opciones (pública, interna, confidencial). Devuelve { elemento, obtener }. */
export function selectorDeNivel(nivelInicial = "interna") {
  const nombreDelGrupo = nuevoId("nivel");
  const opciones = Object.keys(NOMBRE_DE_NIVEL).map((nivel) => {
    const id = `${nombreDelGrupo}-${nivel}`;
    return h("div", { class: `nivel-opcion n-${nivel}` },
      h("input", { type: "radio", name: nombreDelGrupo, id, value: nivel, checked: nivel === nivelInicial }),
      h("label", { for: id },
        h("span", { class: `nivel nivel-${nivel}` }, NOMBRE_DE_NIVEL[nivel]),
        h("span", {}, DESCRIPCION_DE_NIVEL[nivel])));
  });
  const elemento = h("fieldset", { class: "niveles" }, h("legend", { class: "solo-lectores" }, "Confidencialidad"), opciones);
  return {
    elemento,
    obtener: () => elemento.querySelector("input:checked")?.value || nivelInicial,
  };
}
