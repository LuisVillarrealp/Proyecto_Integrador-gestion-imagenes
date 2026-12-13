// imagenes.js — lista de imágenes con filtros y panel de detalle (CU-02, 03, 07, 08).
//
// Qué puede hacer cada persona lo decide el servidor: aquí solo se ocultan los
// botones que no le servirían (por ejemplo, Eliminar en una imagen ajena). Si
// alguien los forzara, el servidor igual respondería 403.

import { h, icono, reemplazarHijos, formatearTamano, formatearFecha, chipDeNivel, avisar, confirmar, abrirDialogo, textoDeError, lineaDeError } from "../nucleo.js";
import { pedirJson, pedirArchivo } from "../api.js";
import { campoEtiquetas, selectorDeNivel, nuevoId } from "../componentes.js";
import { estadoCompartido } from "../estado.js";

export function mostrarImagenes(contenedor, { yo }) {
  const filtros = { campana: "", nivel: "", etiqueta: "", desde: "", texto: "" };
  let imagenes = [];
  let seleccionada = null;
  let urlDeVistaPrevia = null; // dirección "blob:" de la imagen que se está mostrando
  let numeroDeSolicitud = 0; // para ignorar vistas previas que llegan tarde
  let cargando = true;
  let errorDeCarga = "";

  const zonaFiltros = h("div", { class: "filtros" });
  const zonaLista = h("div", { class: "lista panel" });
  const zonaDetalle = h("aside", { class: "detalle panel", "aria-label": "Detalle de la imagen", hidden: true });
  const espacio = h("div", { class: "espacio" }, h("div", {}, zonaLista), zonaDetalle);
  const subtituloConteo = h("p", { class: "subtitulo" });

  contenedor.replaceChildren(
    h("div", { class: "encabezado" },
      h("div", {}, h("h1", { class: "titulo" }, "Imágenes"), subtituloConteo),
      h("a", { class: "boton boton-primario", href: "#/subir" }, icono("subir"), "Subir imagen")),
    zonaFiltros, espacio);

  // ---------- puedo modificar esta imagen? (solo para mostrar u ocultar botones) ----------
  const puedeModificar = (imagen) => yo.rol === "Administrador" || (imagen.autor === yo.id && yo.campanas.includes(imagen.campana));

  // ---------- carga ----------
  async function cargar() {
    cargando = true;
    errorDeCarga = "";
    dibujarLista();
    const parametros = new URLSearchParams();
    if (filtros.campana) parametros.set("campana", filtros.campana);
    if (filtros.nivel) parametros.set("confidencialidad", filtros.nivel);
    if (filtros.etiqueta.trim()) parametros.set("etiqueta", filtros.etiqueta.trim().toLowerCase());
    if (filtros.desde) parametros.set("desde", filtros.desde);
    try {
      const consulta = parametros.toString();
      const recibidas = await pedirJson("GET", consulta ? `/imagenes?${consulta}` : "/imagenes");
      imagenes = (Array.isArray(recibidas) ? recibidas : []).sort((a, b) => new Date(b.fecha) - new Date(a.fecha));
      imagenes.forEach((imagen) => estadoCompartido.campanasConocidas.add(imagen.campana));
      if (seleccionada && !imagenes.some((imagen) => imagen.id === seleccionada.id)) cerrarDetalle();
    } catch (error) {
      imagenes = [];
      errorDeCarga = textoDeError(error);
    }
    cargando = false;
    dibujarFiltros();
    dibujarLista();
  }

  // ---------- filtros ----------
  function dibujarFiltros() {
    const campanas = [...new Set([...yo.campanas, ...estadoCompartido.campanasConocidas])].sort((a, b) => a.localeCompare(b, "es"));
    const botonesNivel = [["", "Todos"], ["publica", "Pública"], ["interna", "Interna"], ["confidencial", "Confidencial"]].map(([valor, texto]) =>
      h("button", { class: "segmento", type: "button", "aria-pressed": String(filtros.nivel === valor), onclick: () => { filtros.nivel = valor; cargar(); } }, texto));

    const entradaTexto = h("input", { class: "entrada", id: "f-texto", type: "search", placeholder: "Nombre, etiqueta o autor", value: filtros.texto,
      oninput: (evento) => { filtros.texto = evento.target.value; dibujarLista(); } });
    const selectorCampana = h("select", { class: "seleccion", id: "f-campana", onchange: (evento) => { filtros.campana = evento.target.value; cargar(); } },
      h("option", { value: "" }, "Todas"), campanas.map((nombre) => h("option", { value: nombre, selected: nombre === filtros.campana }, nombre)));
    const entradaFecha = h("input", { class: "entrada", id: "f-desde", type: "date", value: filtros.desde, onchange: (evento) => { filtros.desde = evento.target.value; cargar(); } });

    reemplazarHijos(zonaFiltros,
      h("div", { class: "campo campo-busqueda" }, h("label", { for: "f-texto" }, "Buscar"), h("div", { class: "campo-icono" }, icono("buscar"), entradaTexto)),
      h("div", { class: "campo" }, h("label", { for: "f-campana" }, "Campaña"), selectorCampana),
      h("div", { class: "campo" }, h("span", { class: "rotulo" }, "Confidencialidad"), h("div", { class: "segmentos", role: "group", "aria-label": "Confidencialidad" }, botonesNivel)),
      h("div", { class: "campo" }, h("label", { for: "f-desde" }, "Subidas desde"), entradaFecha));
  }

  function imagenesVisibles() {
    const texto = filtros.texto.trim().toLowerCase();
    if (!texto) return imagenes;
    return imagenes.filter((imagen) => [imagen.nombre, imagen.autor, imagen.campana, ...(imagen.etiquetas || [])].some((valor) => String(valor).toLowerCase().includes(texto)));
  }

  // ---------- lista ----------
  function dibujarLista() {
    const visibles = imagenesVisibles();
    subtituloConteo.textContent = cargando ? "Cargando…" : `${visibles.length} ${visibles.length === 1 ? "imagen" : "imágenes"}${imagenes.length !== visibles.length ? ` de ${imagenes.length}` : ""}`;
    zonaLista.classList.toggle("compacta", Boolean(seleccionada));

    if (cargando) { reemplazarHijos(zonaLista, h("p", { class: "cargando" }, "Cargando imágenes…")); return; }
    if (errorDeCarga) { reemplazarHijos(zonaLista, h("div", { class: "vacio" }, icono("alerta"), h("h2", {}, "No se pudieron cargar las imágenes"), lineaDeError(errorDeCarga),
      h("button", { class: "boton", type: "button", onclick: cargar }, "Reintentar"))); return; }
    if (visibles.length === 0) {
      const hayFiltros = Object.values(filtros).some(Boolean);
      reemplazarHijos(zonaLista, h("div", { class: "vacio" }, icono("imagen"),
        h("h2", {}, hayFiltros ? "Ninguna imagen coincide" : "Todavía no hay imágenes"),
        h("p", {}, hayFiltros ? "Prueba con otra campaña, otro nivel o quita algún filtro." : "Sube la primera imagen de tu campaña para verla aquí."),
        hayFiltros ? null : h("a", { class: "boton boton-primario", href: "#/subir" }, icono("subir"), "Subir imagen")));
      return;
    }
    reemplazarHijos(zonaLista,
      h("div", { class: "fila fila-cabecera", role: "presentation" },
        h("span", {}, "Nombre"), h("span", { class: "col-campana" }, "Campaña"), h("span", {}, "Nivel"),
        h("span", { class: "col-extra" }, "Etiquetas"), h("span", { class: "col-extra numero" }, "Tamaño"), h("span", { class: "col-extra" }, "Subida")),
      visibles.map((imagen) => h("button", {
        class: `fila nivel-borde-${imagen.confidencialidad}`, type: "button", "aria-pressed": String(Boolean(seleccionada) && seleccionada.id === imagen.id),
        onclick: () => seleccionar(imagen),
      },
        h("span", { class: "celda-nombre" }, h("strong", {}, imagen.nombre), h("span", {}, `${imagen.formato.toUpperCase()} · ${formatearTamano(imagen.tamano)}`)),
        h("span", { class: "celda-texto col-campana" }, imagen.campana),
        chipDeNivel(imagen.confidencialidad),
        h("span", { class: "etiquetas col-extra" }, (imagen.etiquetas || []).slice(0, 3).map((etiqueta) => h("span", { class: "etiqueta" }, etiqueta))),
        h("span", { class: "numero col-extra" }, formatearTamano(imagen.tamano)),
        h("span", { class: "celda-texto col-extra" }, formatearFecha(imagen.fecha).split(",")[0]))));
  }

  // ---------- detalle ----------
  function liberarVistaPrevia() {
    numeroDeSolicitud += 1;
    if (urlDeVistaPrevia) { URL.revokeObjectURL(urlDeVistaPrevia); urlDeVistaPrevia = null; }
  }

  function cerrarDetalle() {
    liberarVistaPrevia();
    seleccionada = null;
    zonaDetalle.hidden = true;
    espacio.classList.remove("con-detalle");
    dibujarLista();
  }

  async function seleccionar(imagen) {
    liberarVistaPrevia();
    seleccionada = imagen;
    espacio.classList.add("con-detalle");
    zonaDetalle.hidden = false;
    dibujarLista();
    dibujarDetalle();
    const miSolicitud = numeroDeSolicitud;
    try {
      const { blob } = await pedirArchivo(`/imagenes/${encodeURIComponent(imagen.id)}`);
      if (miSolicitud !== numeroDeSolicitud) return; // ya se eligió otra imagen
      urlDeVistaPrevia = URL.createObjectURL(blob);
      ponerVistaPrevia(imagenDeVistaPrevia(imagen));
    } catch (error) {
      if (miSolicitud !== numeroDeSolicitud) return;
      ponerVistaPrevia(h("div", { class: "vista-previa-estado" }, icono("alerta"), h("span", {}, textoDeError(error))));
    }
  }

  let nodoVistaPrevia = null;
  function imagenDeVistaPrevia(imagen) {
    return h("img", { src: urlDeVistaPrevia, alt: `Vista previa de ${imagen.nombre}`, title: "Ampliar", onclick: () => ampliar(imagen) });
  }
  function ponerVistaPrevia(nodo) { if (nodoVistaPrevia) reemplazarHijos(nodoVistaPrevia, nodo); }

  function ampliar(imagen) {
    if (!urlDeVistaPrevia) return;
    const { cerrar } = abrirDialogo([
      h("button", { class: "cerrar-detalle", type: "button", "aria-label": "Cerrar", onclick: () => cerrar() }, icono("cerrar")),
      h("img", { src: urlDeVistaPrevia, alt: `Imagen ampliada: ${imagen.nombre}` }),
    ], { clase: "dialogo-imagen" });
  }

  function dibujarDetalle() {
    const imagen = seleccionada;
    if (!imagen) return;
    nodoVistaPrevia = h("div", { class: "vista-previa" },
      urlDeVistaPrevia ? imagenDeVistaPrevia(imagen) : h("div", { class: "vista-previa-estado" }, icono("imagen"), h("span", {}, "Cargando vista previa…")));
    const autorMostrado = imagen.autor === yo.id ? "Tú" : /^\d+$/.test(imagen.autor) ? `Usuario ${imagen.autor}` : imagen.autor;
    reemplazarHijos(zonaDetalle,
      nodoVistaPrevia,
      h("div", { class: "detalle-cuerpo" },
        h("div", {}, h("h2", { class: "detalle-titulo" }, imagen.nombre), chipDeNivel(imagen.confidencialidad)),
        h("dl", { class: "datos" },
          h("dt", {}, "Campaña"), h("dd", {}, imagen.campana),
          h("dt", {}, "Subida por"), h("dd", {}, autorMostrado),
          h("dt", {}, "Fecha"), h("dd", {}, formatearFecha(imagen.fecha)),
          h("dt", {}, "Archivo"), h("dd", {}, `${imagen.formato.toUpperCase()} · ${formatearTamano(imagen.tamano)}`),
          h("dt", {}, "Código"), h("dd", { class: "codigo" }, imagen.id)),
        (imagen.etiquetas || []).length ? h("div", { class: "etiquetas" }, imagen.etiquetas.map((etiqueta) => h("span", { class: "etiqueta" }, etiqueta))) : null,
        h("div", { class: "detalle-acciones" },
          h("button", { class: "boton boton-primario", type: "button", onclick: () => descargar(imagen) }, icono("descargar"), "Descargar"),
          puedeModificar(imagen) ? h("button", { class: "boton", type: "button", onclick: () => editar(imagen) }, icono("editar"), "Editar") : null,
          puedeModificar(imagen) ? h("button", { class: "boton boton-peligro", type: "button", onclick: () => eliminar(imagen) }, icono("papelera"), "Eliminar") : null),
        h("p", { class: "nota" }, "Mostrar la vista previa y descargar quedan registrados como descargas.")),
      h("button", { class: "cerrar-detalle", type: "button", "aria-label": "Cerrar el detalle", onclick: cerrarDetalle }, icono("cerrar")));
  }

  async function descargar(imagen) {
    try {
      const { blob, nombreArchivo } = await pedirArchivo(`/imagenes/${encodeURIComponent(imagen.id)}`);
      const direccion = URL.createObjectURL(blob);
      const enlace = h("a", { href: direccion, download: nombreArchivo || `${imagen.nombre}.${imagen.formato}` });
      document.body.append(enlace);
      enlace.click();
      enlace.remove();
      setTimeout(() => URL.revokeObjectURL(direccion), 10000);
      avisar("Imagen descargada.");
    } catch (error) {
      avisar(textoDeError(error), "error");
    }
  }

  async function eliminar(imagen) {
    const aceptado = await confirmar({ titulo: "¿Eliminar esta imagen?", texto: `«${imagen.nombre}» se borra del servidor y no se puede recuperar.`, textoConfirmar: "Eliminar imagen", peligro: true });
    if (!aceptado) return;
    try {
      await pedirJson("DELETE", `/imagenes/${encodeURIComponent(imagen.id)}`);
      imagenes = imagenes.filter((otra) => otra.id !== imagen.id);
      cerrarDetalle();
      avisar("Imagen eliminada.");
    } catch (error) {
      avisar(textoDeError(error), "error");
    }
  }

  function editar(imagen) {
    const idNombre = nuevoId("ed-nombre");
    const idCampana = nuevoId("ed-campana");
    const campoNombre = h("input", { class: "entrada", id: idNombre, type: "text", required: true, maxlength: 120, value: imagen.nombre });
    const opcionesDeCampana = yo.rol === "Administrador" ? null : yo.campanas;
    const campoCampana = opcionesDeCampana
      ? h("select", { class: "seleccion", id: idCampana }, opcionesDeCampana.map((nombre) => h("option", { value: nombre, selected: nombre === imagen.campana }, nombre)))
      : h("input", { class: "entrada", id: idCampana, type: "text", required: true, maxlength: 120, value: imagen.campana, list: "lista-campanas" });
    const listaCampanas = h("datalist", { id: "lista-campanas" }, [...estadoCompartido.campanasConocidas].map((nombre) => h("option", { value: nombre })));
    const etiquetas = campoEtiquetas(imagen.etiquetas || []);
    const nivel = selectorDeNivel(imagen.confidencialidad);
    const zonaError = h("div", { "aria-live": "polite" });
    const botonGuardar = h("button", { class: "boton boton-primario", type: "submit" }, "Guardar cambios");

    const formulario = h("form", { novalidate: true,
      onsubmit: async (evento) => {
        evento.preventDefault();
        if (!campoNombre.value.trim() || !campoCampana.value.trim()) { zonaError.replaceChildren(lineaDeError("El nombre y la campaña son obligatorios.")); return; }
        botonGuardar.disabled = true;
        try {
          const actualizada = await pedirJson("PATCH", `/imagenes/${encodeURIComponent(imagen.id)}`, {
            json: { nombre: campoNombre.value.trim(), campana: campoCampana.value.trim(), etiquetas: etiquetas.obtener(), confidencialidad: nivel.obtener() } });
          imagenes = imagenes.map((otra) => (otra.id === actualizada.id ? actualizada : otra));
          estadoCompartido.campanasConocidas.add(actualizada.campana);
          cerrar();
          seleccionada = actualizada;
          dibujarFiltros();
          dibujarLista();
          dibujarDetalle();
          avisar("Cambios guardados.");
        } catch (error) {
          zonaError.replaceChildren(lineaDeError(textoDeError(error)));
          botonGuardar.disabled = false;
        }
      } },
      h("div", { class: "dialogo-cuerpo" },
        h("h2", { class: "dialogo-titulo" }, "Editar imagen"),
        h("div", { class: "campo" }, h("label", { for: idNombre }, "Nombre"), campoNombre),
        h("div", { class: "campo" }, h("label", { for: idCampana }, "Campaña"), campoCampana, listaCampanas),
        h("div", { class: "campo" }, h("label", { for: etiquetas.id }, "Etiquetas"), etiquetas.elemento),
        h("div", { class: "campo" }, h("span", { class: "rotulo" }, "Confidencialidad"), nivel.elemento),
        zonaError),
      h("div", { class: "dialogo-pie" }, h("button", { class: "boton", type: "button", onclick: () => cerrar() }, "Cancelar"), botonGuardar));
    const { cerrar } = abrirDialogo(formulario);
    campoNombre.focus();
  }

  dibujarFiltros();
  cargar();

  // Al salir de la pantalla se libera la imagen que estaba en memoria.
  return () => { liberarVistaPrevia(); };
}
