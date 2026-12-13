// subir.js — subir una imagen (CU-01): arrastrar y soltar, datos de la imagen,
// barra de avance y tiempo que tardó.
//
// Las comprobaciones de aquí (formato y 10 MB) solo evitan esperar para nada:
// el servidor las vuelve a hacer y además revisa el contenido real del archivo,
// así que renombrar un .exe a .jpg no sirve.

import { h, icono, formatearTamano, lineaDeError, textoDeError, formatearNumero } from "../nucleo.js";
import { subirConProgreso } from "../api.js";
import { campoEtiquetas, selectorDeNivel } from "../componentes.js";
import { estadoCompartido } from "../estado.js";

const TAMANO_MAXIMO = 10 * 1024 * 1024;
const TIPOS_ACEPTADOS = ["image/jpeg", "image/png"];

export function mostrarSubir(contenedor, { yo }) {
  let archivo = null;
  let urlDeLaPrevia = null;
  let subiendo = false;

  const esAdministrador = yo.rol === "Administrador";
  const sinCampanas = !esAdministrador && yo.campanas.length === 0;

  const entradaArchivo = h("input", { type: "file", id: "sub-archivo", class: "solo-lectores", accept: "image/jpeg,image/png", tabindex: "-1" });
  const zona = h("div", { class: "zona", role: "button", tabindex: "0", "aria-label": "Elegir una imagen JPG o PNG" });
  const zonaArchivo = h("div", {}, zona);
  const campoNombre = h("input", { class: "entrada", id: "sub-nombre", type: "text", required: true, maxlength: 120, autocomplete: "off" });
  const campoCampana = esAdministrador
    ? h("input", { class: "entrada", id: "sub-campana", type: "text", required: true, maxlength: 120, list: "sub-lista-campanas", autocomplete: "off" })
    : h("select", { class: "seleccion", id: "sub-campana", required: true }, yo.campanas.map((nombre) => h("option", { value: nombre }, nombre)));
  const etiquetas = campoEtiquetas();
  const nivel = selectorDeNivel("interna");
  const zonaMensaje = h("div", { "aria-live": "polite" });
  const barra = h("div", {});
  const progreso = h("div", { class: "progreso", role: "progressbar", "aria-valuemin": "0", "aria-valuemax": "100", "aria-valuenow": "0", hidden: true }, barra);
  const botonSubir = h("button", { class: "boton boton-primario boton-ancho", type: "submit", disabled: sinCampanas }, icono("subir"), "Subir imagen");

  function dibujarZona() {
    if (!archivo) {
      zona.className = "zona";
      zona.replaceChildren(icono("subir"), h("span", { class: "zona-titulo" }, "Arrastra una imagen aquí"),
        h("span", { class: "nota" }, "o haz clic para elegirla. JPG o PNG, hasta 10 MB."));
      return;
    }
    zona.className = "zona zona-previa";
    zona.replaceChildren(h("img", { src: urlDeLaPrevia, alt: `Vista previa local de ${archivo.name}` }));
    zonaArchivo.querySelector(".archivo-elegido")?.remove();
    zonaArchivo.append(h("div", { class: "archivo-elegido" }, icono("archivo"),
      h("span", { class: "codigo" }, `${archivo.name} · ${formatearTamano(archivo.size)}`),
      h("button", { class: "boton boton-chico boton-texto", type: "button", onclick: () => elegir(null) }, "Quitar")));
  }

  function elegir(nuevo) {
    zonaMensaje.replaceChildren();
    zonaArchivo.querySelector(".archivo-elegido")?.remove();
    if (urlDeLaPrevia) { URL.revokeObjectURL(urlDeLaPrevia); urlDeLaPrevia = null; }
    archivo = null;
    if (nuevo) {
      if (!TIPOS_ACEPTADOS.includes(nuevo.type)) { zonaMensaje.replaceChildren(lineaDeError("Solo se aceptan imágenes JPG o PNG.")); }
      else if (nuevo.size > TAMANO_MAXIMO) { zonaMensaje.replaceChildren(lineaDeError(`La imagen pesa ${formatearTamano(nuevo.size)} y el máximo es 10 MB.`)); }
      else if (nuevo.size === 0) { zonaMensaje.replaceChildren(lineaDeError("El archivo está vacío.")); }
      else {
        archivo = nuevo;
        urlDeLaPrevia = URL.createObjectURL(nuevo);
        if (!campoNombre.value.trim()) campoNombre.value = nuevo.name.replace(/\.[^.]+$/, "").slice(0, 120);
      }
    }
    entradaArchivo.value = "";
    dibujarZona();
  }

  zona.addEventListener("click", () => entradaArchivo.click());
  zona.addEventListener("keydown", (evento) => { if (evento.key === "Enter" || evento.key === " ") { evento.preventDefault(); entradaArchivo.click(); } });
  zona.addEventListener("dragover", (evento) => { evento.preventDefault(); zona.classList.add("arrastrando"); });
  zona.addEventListener("dragleave", () => zona.classList.remove("arrastrando"));
  zona.addEventListener("drop", (evento) => { evento.preventDefault(); zona.classList.remove("arrastrando"); elegir(evento.dataTransfer.files[0] || null); });
  entradaArchivo.addEventListener("change", () => elegir(entradaArchivo.files[0] || null));

  const formulario = h("form", { novalidate: true,
    onsubmit: async (evento) => {
      evento.preventDefault();
      if (subiendo) return;
      zonaMensaje.replaceChildren();
      if (!archivo) { zonaMensaje.replaceChildren(lineaDeError("Elige primero una imagen.")); return; }
      if (!campoNombre.value.trim() || !campoCampana.value.trim()) { zonaMensaje.replaceChildren(lineaDeError("El nombre y la campaña son obligatorios.")); return; }

      const datos = new FormData();
      datos.append("nombre", campoNombre.value.trim());
      datos.append("campana", campoCampana.value.trim());
      datos.append("etiquetas", etiquetas.obtener().join(","));
      datos.append("confidencialidad", nivel.obtener());
      datos.append("archivo", archivo, archivo.name);

      subiendo = true;
      botonSubir.disabled = true;
      progreso.hidden = false;
      const inicio = performance.now();
      try {
        const imagen = await subirConProgreso("/imagenes", datos, (fraccion) => {
          const porcentaje = Math.round(fraccion * 100);
          barra.style.width = `${porcentaje}%`;
          progreso.setAttribute("aria-valuenow", String(porcentaje));
        });
        const segundos = (performance.now() - inicio) / 1000;
        estadoCompartido.campanasConocidas.add(imagen.campana);
        mostrarResultado(imagen, segundos);
      } catch (error) {
        zonaMensaje.replaceChildren(lineaDeError(textoDeError(error)));
        botonSubir.disabled = false;
      } finally {
        subiendo = false;
        progreso.hidden = true;
        barra.style.width = "0%";
      }
    } },
    h("div", { class: "campo" }, h("label", { for: "sub-nombre" }, "Nombre"), campoNombre),
    h("div", { class: "campo" }, h("label", { for: "sub-campana" }, "Campaña"), campoCampana,
      esAdministrador ? h("datalist", { id: "sub-lista-campanas" }, [...estadoCompartido.campanasConocidas].map((nombre) => h("option", { value: nombre }))) : null,
      sinCampanas ? lineaDeError("Todavía no tienes campañas asignadas. Pide a un administrador que te asigne una.") : null),
    h("div", { class: "campo" }, h("label", { for: etiquetas.id }, "Etiquetas"), etiquetas.elemento, h("span", { class: "ayuda" }, "Ayudan a buscar después, por ejemplo: camiseta, frente.")),
    h("div", { class: "campo" }, h("span", { class: "rotulo" }, "Confidencialidad"), nivel.elemento),
    zonaMensaje, progreso, botonSubir);

  function mostrarResultado(imagen, segundos) {
    contenedor.replaceChildren(
      h("div", { class: "encabezado" }, h("div", {}, h("h1", { class: "titulo" }, "Imagen subida"), h("p", { class: "subtitulo" }, "Ya está guardada en el servidor de la agencia."))),
      h("div", { class: "panel panel-relleno" },
        h("div", { class: "resultado-subida" },
          h("strong", {}, imagen.nombre),
          h("span", {}, `${formatearTamano(imagen.tamano)} subidos en ${formatearNumero(segundos)} s`),
          h("span", { class: "codigo" }, `Código ${imagen.id}`)),
        h("div", { class: "detalle-acciones" },
          h("a", { class: "boton boton-primario", href: "#/imagenes" }, icono("imagen"), "Ver imágenes"),
          h("button", { class: "boton", type: "button", onclick: () => mostrarSubir(contenedor, { yo }) }, icono("mas"), "Subir otra"))));
  }

  contenedor.replaceChildren(
    h("div", { class: "encabezado" }, h("div", {}, h("h1", { class: "titulo" }, "Subir imagen"),
      h("p", { class: "subtitulo" }, "Elige la imagen y dile al sistema de qué campaña es y qué tan confidencial."))),
    h("div", { class: "subir-columnas" }, h("div", {}, entradaArchivo, zonaArchivo), h("div", { class: "panel panel-relleno" }, formulario)));
  dibujarZona();

  return () => { if (urlDeLaPrevia) URL.revokeObjectURL(urlDeLaPrevia); };
}
