// imagenes.js — galería de imágenes con filtros y visor (CU-02, 03, 07, 08).
//
// La galería muestra UNA imagen grande (el "escenario"), una tira de miniaturas
// y la ficha de la imagen elegida. Todo sale de MINIATURAS livianas
// (GET /imagenes/{id}/miniatura): se piden con el token en la cabecera, de a
// pocas a la vez y solo cuando entran en pantalla. Sobre la vista grande va una
// marca de agua con tu nombre, tu sede y la hora (disuade la foto de pantalla).
// "Ampliar" abre el visor con el archivo completo, y eso sí queda registrado
// como descarga.
//
// Qué puede hacer cada persona lo decide el servidor: aquí solo se ocultan los
// botones que no le servirían (por ejemplo, Eliminar en una imagen ajena). Si
// alguien los forzara, el servidor igual respondería 403.

import { h, icono, reemplazarHijos, formatearTamano, formatearFecha, chipDeNivel, NOMBRE_DE_NIVEL, avisar, confirmar, abrirDialogo, textoDeError, lineaDeError } from "../nucleo.js";
import { pedirJson, pedirArchivo, sesion } from "../api.js";
import { campoEtiquetas, selectorDeNivel, nuevoId } from "../componentes.js";
import { estadoCompartido } from "../estado.js";

const MINIATURAS_A_LA_VEZ = 4;
const LINEAS_DE_MARCA_DE_AGUA = 9;

export function mostrarImagenes(contenedor, { yo }) {
  const filtros = { campana: "", nivel: "", etiqueta: "", desde: "", texto: "" };
  let imagenes = [];
  let cargando = true;
  let errorDeCarga = "";
  let pantallaViva = true;
  let seleccionId = null; // imagen que se ve en el escenario

  // ---------- miniaturas: cola con pocas peticiones a la vez ----------
  const direccionesDeMiniatura = new Map(); // id -> dirección "blob:"
  const miniaturasFallidas = new Set();
  const colaDeMiniaturas = [];
  let miniaturasEnCurso = 0;
  let observador = null;

  function pedirMiniatura(id, alTerminar, alFallar = () => {}) {
    if (direccionesDeMiniatura.has(id)) { alTerminar(direccionesDeMiniatura.get(id)); return; }
    if (miniaturasFallidas.has(id)) { alFallar(); return; }
    colaDeMiniaturas.push({ id, alTerminar, alFallar });
    avanzarCola();
  }

  function avanzarCola() {
    while (pantallaViva && miniaturasEnCurso < MINIATURAS_A_LA_VEZ && colaDeMiniaturas.length > 0) {
      const { id, alTerminar, alFallar } = colaDeMiniaturas.shift();
      if (direccionesDeMiniatura.has(id)) { alTerminar(direccionesDeMiniatura.get(id)); continue; }
      miniaturasEnCurso += 1;
      pedirArchivo(`/imagenes/${encodeURIComponent(id)}/miniatura`)
        .then(({ blob }) => {
          if (!pantallaViva) return;
          const direccion = URL.createObjectURL(blob);
          direccionesDeMiniatura.set(id, direccion);
          alTerminar(direccion);
        })
        .catch(() => { miniaturasFallidas.add(id); if (pantallaViva) alFallar(); })
        .finally(() => { miniaturasEnCurso -= 1; avanzarCola(); });
    }
  }

  // ---------- estructura de la pantalla ----------
  const zonaFiltros = h("div", { class: "filtros" });
  const zonaGaleria = h("div");
  const zonaEscenario = h("div");
  const zonaFicha = h("div", { class: "ficha-lateral" });
  let botonesDeTira = new Map(); // id -> botón de la tira
  const subtituloConteo = h("p", { class: "conteo" });

  contenedor.replaceChildren(h("h1", { class: "solo-lectores" }, "Galería"), zonaFiltros, zonaGaleria);

  // ---------- puedo modificar esta imagen? (solo para mostrar u ocultar botones) ----------
  const puedeModificar = (imagen) => yo.rol === "Administrador" || (imagen.autor === yo.id && yo.campanas.includes(imagen.campana));

  // ---------- carga ----------
  async function cargar() {
    cargando = true;
    errorDeCarga = "";
    dibujarGaleria();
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
    } catch (error) {
      imagenes = [];
      errorDeCarga = textoDeError(error);
    }
    if (!pantallaViva) return;
    cargando = false;
    dibujarFiltros();
    dibujarGaleria();
  }

  // ---------- filtros ----------
  function dibujarFiltros() {
    const campanas = [...new Set([...yo.campanas, ...estadoCompartido.campanasConocidas])].sort((a, b) => a.localeCompare(b, "es"));
    const botonesNivel = [["", "Todos"], ["publica", "Pública"], ["interna", "Interna"], ["confidencial", "Confidencial"]].map(([valor, texto]) =>
      h("button", { class: "segmento", type: "button", "aria-pressed": String(filtros.nivel === valor), onclick: () => { filtros.nivel = valor; cargar(); } }, texto));

    const entradaTexto = h("input", { class: "entrada", id: "f-texto", type: "search", placeholder: "Nombre, etiqueta o autor", value: filtros.texto,
      oninput: (evento) => { filtros.texto = evento.target.value; dibujarGaleria(); } });
    const selectorCampana = h("select", { class: "seleccion", id: "f-campana", onchange: (evento) => { filtros.campana = evento.target.value; cargar(); } },
      h("option", { value: "" }, "Todas"), campanas.map((nombre) => h("option", { value: nombre, selected: nombre === filtros.campana }, nombre)));
    const entradaFecha = h("input", { class: "entrada", id: "f-desde", type: "date", value: filtros.desde, onchange: (evento) => { filtros.desde = evento.target.value; cargar(); } });

    reemplazarHijos(zonaFiltros,
      h("div", { class: "campo campo-busqueda" }, h("label", { for: "f-texto" }, "Buscar"), h("div", { class: "campo-icono" }, icono("buscar"), entradaTexto)),
      h("div", { class: "campo" }, h("label", { for: "f-campana" }, "Campaña"), selectorCampana),
      h("div", { class: "campo" }, h("span", { class: "rotulo" }, "Confidencialidad"), h("div", { class: "segmentos", role: "group", "aria-label": "Confidencialidad" }, botonesNivel)),
      h("div", { class: "campo" }, h("label", { for: "f-desde" }, "Subidas desde"), entradaFecha),
      subtituloConteo);
  }

  function imagenesVisibles() {
    const texto = filtros.texto.trim().toLowerCase();
    if (!texto) return imagenes;
    return imagenes.filter((imagen) => [imagen.nombre, imagen.autor, imagen.campana, ...(imagen.etiquetas || [])].some((valor) => String(valor).toLowerCase().includes(texto)));
  }

  // ---------- galería ----------
  function dibujarGaleria() {
    if (observador) { observador.disconnect(); observador = null; }
    colaDeMiniaturas.length = 0; // las que ya no se ven no hace falta pedirlas
    const visibles = imagenesVisibles();
    subtituloConteo.textContent = cargando ? "Cargando…" : `${visibles.length} ${visibles.length === 1 ? "imagen" : "imágenes"}${imagenes.length !== visibles.length ? ` de ${imagenes.length}` : ""}`;

    if (cargando) { reemplazarHijos(zonaGaleria, h("p", { class: "cargando" }, "Cargando imágenes…")); return; }
    if (errorDeCarga) { reemplazarHijos(zonaGaleria, h("div", { class: "vacio" }, icono("alerta"), h("h2", {}, "No se pudieron cargar las imágenes"), lineaDeError(errorDeCarga),
      h("button", { class: "boton", type: "button", onclick: cargar }, "Reintentar"))); return; }
    if (visibles.length === 0) {
      const hayFiltros = Object.values(filtros).some(Boolean);
      reemplazarHijos(zonaGaleria, h("div", { class: "vacio" }, icono("imagen"),
        h("h2", {}, hayFiltros ? "Ninguna imagen coincide" : "Todavía no hay imágenes"),
        h("p", {}, hayFiltros ? "Prueba con otra campaña, otro nivel o quita algún filtro." : "Sube la primera imagen de tu campaña para verla aquí."),
        hayFiltros ? null : h("a", { class: "boton boton-primario", href: "#/subir" }, icono("subir"), "Subir imagen")));
      return;
    }

    observador = typeof IntersectionObserver === "function"
      ? new IntersectionObserver((entradas) => {
        for (const entrada of entradas) {
          if (!entrada.isIntersecting) continue;
          observador.unobserve(entrada.target);
          entrada.target.cargarMiniatura();
        }
      }, { rootMargin: "300px" })
      : null;

    botonesDeTira = new Map();
    if (!visibles.some((imagen) => imagen.id === seleccionId)) seleccionId = visibles[0].id;
    reemplazarHijos(zonaGaleria, h("div", { class: "boveda" },
      h("div", { class: "boveda-principal" },
        zonaEscenario,
        h("div", { class: "tira", role: "group", "aria-label": "Imágenes de la galería", onkeydown: moverConFlechas },
          visibles.map((imagen) => elementoDeTira(imagen)))),
      zonaFicha));
    pintarSeleccion();
  }

  /** Una miniatura de la tira: al elegirla, pasa al escenario. */
  function elementoDeTira(imagen) {
    const figura = h("span", { class: "tira-foto" }, h("span", { class: "tira-vacia", "aria-hidden": "true" }, icono("imagen")));
    // Cada figura sabe cargar su miniatura; el observador la llama al acercarse a la pantalla.
    figura.cargarMiniatura = () => pedirMiniatura(imagen.id, (direccion) => {
      const foto = h("img", { src: direccion, alt: "", decoding: "async" });
      foto.addEventListener("load", () => foto.classList.add("lista"), { once: true });
      figura.append(foto);
    });
    if (observador) observador.observe(figura); else figura.cargarMiniatura();

    const boton = h("button", {
      class: `tira-item tira-${imagen.confidencialidad}`, type: "button", "aria-current": "false",
      "aria-label": `${imagen.nombre}, ${NOMBRE_DE_NIVEL[imagen.confidencialidad] || imagen.confidencialidad}`,
      onclick: () => seleccionar(imagen.id),
    }, figura, h("span", { class: "tira-nombre" }, imagen.nombre));
    botonesDeTira.set(imagen.id, boton);
    return boton;
  }

  function seleccionar(id) {
    seleccionId = id;
    pintarSeleccion();
  }

  /** Flechas ← → sobre la tira: cambian la imagen del escenario. */
  function moverConFlechas(evento) {
    if (evento.key !== "ArrowRight" && evento.key !== "ArrowLeft") return;
    const lista = imagenesVisibles();
    const destino = lista.findIndex((imagen) => imagen.id === seleccionId) + (evento.key === "ArrowRight" ? 1 : -1);
    if (destino < 0 || destino >= lista.length) return;
    evento.preventDefault();
    seleccionar(lista[destino].id);
    const boton = botonesDeTira.get(lista[destino].id);
    if (boton) boton.focus();
  }

  function pintarSeleccion() {
    const imagen = imagenesVisibles().find((otra) => otra.id === seleccionId);
    if (!imagen) return;
    for (const [id, boton] of botonesDeTira) boton.setAttribute("aria-current", String(id === seleccionId));
    pintarEscenario(imagen);
    pintarFicha(imagen);
    pedirAccesos(imagen);
  }

  // ---------- escenario: la imagen elegida, en grande ----------
  function pintarEscenario(imagen) {
    const estado = h("div", { class: "escenario-vacio" }, icono("imagen"), h("span", {}, "Cargando vista…"));
    const aCadaLinea = `${yo.nombre} · ${sesion.sede()} · ${formatearFecha(new Date().toISOString())} · ACCESO REGISTRADO`;
    const lineaDeMarca = `${aCadaLinea}      `.repeat(3);
    const lienzo = h("div", { class: "escenario-lienzo" }, estado,
      h("div", { class: "marca-agua", "aria-hidden": "true" },
        Array.from({ length: LINEAS_DE_MARCA_DE_AGUA }, () => h("span", {}, lineaDeMarca))));

    const modificable = puedeModificar(imagen);
    const pie = h("div", { class: "escenario-pie" },
      h("div", { class: "escenario-titulo" },
        h("h2", { class: "escenario-nombre" }, imagen.nombre),
        h("div", { class: "escenario-datos" },
          h("span", { class: `pildora pildora-${imagen.confidencialidad}` }, NOMBRE_DE_NIVEL[imagen.confidencialidad] || imagen.confidencialidad),
          h("span", {}, `${imagen.campana} · ${imagen.formato.toUpperCase()} · ${formatearTamano(imagen.tamano)}`))),
      h("div", { class: "escenario-acciones" },
        h("button", { class: "boton", type: "button", onclick: () => abrirVisor(imagen) }, icono("imagen"), "Ampliar"),
        h("button", { class: "boton boton-primario", type: "button", onclick: () => descargar(imagen) }, icono("descargar"), "Descargar"),
        modificable ? h("button", { class: "boton", type: "button", onclick: () => editar(imagen) }, icono("editar"), "Editar") : null,
        modificable ? h("button", { class: "boton boton-peligro", type: "button", onclick: () => eliminar(imagen) }, icono("papelera"), "Eliminar") : null));

    reemplazarHijos(zonaEscenario, h("div", { class: "escenario" }, lienzo, pie));
    pedirMiniatura(imagen.id,
      (direccion) => {
        if (seleccionId !== imagen.id || !lienzo.isConnected) return;
        const foto = h("img", { src: direccion, alt: `Vista de ${imagen.nombre}`, decoding: "async" });
        estado.replaceWith(foto);
        pedirAccesos(imagen); // ya se registró que la viste: aparece en la lista
      },
      () => {
        if (seleccionId !== imagen.id || !lienzo.isConnected) return;
        reemplazarHijos(estado, icono("alerta"), h("span", {}, "No se pudo cargar la vista."));
        pedirAccesos(imagen);
      });
  }

  // ---------- ficha y "Quién la vio" ----------
  const OPERACION_DE_ACCESO = { subir: "La subió", miniatura: "La vio", descargar: "La descargó", actualizar: "La editó" };
  const puedeVerAccesos = (imagen) => yo.rol === "Administrador" || imagen.autor === yo.id;
  let nombresDeUsuario = null; // id -> nombre; solo lo puede leer un Administrador

  function pintarFicha(imagen) {
    const autorMostrado = imagen.autor === yo.id ? "Tú" : /^\d+$/.test(imagen.autor) ? `Usuario ${imagen.autor}` : imagen.autor;
    zonaAccesos = h("div", { class: "accesos-lista", "aria-live": "polite" });
    reemplazarHijos(zonaFicha,
      h("section", { class: "ficha-caja", "aria-label": "Datos de la imagen" },
        h("h2", {}, "Ficha"),
        h("dl", { class: "datos" },
          h("dt", {}, "Campaña"), h("dd", {}, imagen.campana),
          h("dt", {}, "Archivo"), h("dd", {}, `${imagen.formato.toUpperCase()} · ${formatearTamano(imagen.tamano)}`),
          h("dt", {}, "Subida por"), h("dd", {}, autorMostrado),
          h("dt", {}, "Fecha"), h("dd", {}, formatearFecha(imagen.fecha)),
          h("dt", {}, "Código"), h("dd", { class: "codigo" }, imagen.id)),
        (imagen.etiquetas || []).length ? h("div", { class: "etiquetas" }, imagen.etiquetas.map((etiqueta) => h("span", { class: "etiqueta" }, etiqueta))) : null),
      h("section", { class: "ficha-caja", "aria-label": "Quién la vio" },
        h("h2", {}, "Quién la vio"),
        h("p", { class: "nota" }, "Cada acceso queda registrado."),
        zonaAccesos));
    if (!puedeVerAccesos(imagen)) {
      reemplazarHijos(zonaAccesos, h("p", { class: "nota" }, "Solo quien subió la imagen y los administradores ven esta lista."));
    }
  }

  let zonaAccesos = null;

  /** Pide el registro de la imagen elegida y lo dibuja (si el servidor lo permite). */
  async function pedirAccesos(imagen) {
    if (!puedeVerAccesos(imagen) || !zonaAccesos) return;
    const destino = zonaAccesos;
    try {
      // El servidor anota cada acceso justo después de responder: una pausa corta evita
      // pedir la lista antes de que quede anotada la vista que acabas de abrir.
      await new Promise((seguir) => setTimeout(seguir, 250));
      const [lista, nombres] = await Promise.all([pedirJson("GET", `/imagenes/${encodeURIComponent(imagen.id)}/accesos`), cargarNombres()]);
      if (!pantallaViva || seleccionId !== imagen.id || destino !== zonaAccesos) return;
      const accesos = Array.isArray(lista) ? lista : [];
      if (accesos.length === 0) { reemplazarHijos(destino, h("p", { class: "nota" }, "Nadie la ha abierto todavía.")); return; }
      reemplazarHijos(destino, h("ul", { class: "accesos" }, accesos.map((acceso) =>
        h("li", { class: "acceso" },
          h("span", { class: "acceso-quien" }, acceso.usuario === yo.id ? "Tú" : nombres.get(acceso.usuario) || `Usuario ${acceso.usuario}`),
          h("span", { class: "acceso-detalle" }, `${OPERACION_DE_ACCESO[acceso.operacion] || acceso.operacion} · ${acceso.sede && acceso.sede !== "no-indicada" ? acceso.sede : "sede sin indicar"} · ${formatearFecha(acceso.fecha)}`)))));
    } catch (error) {
      if (!pantallaViva || destino !== zonaAccesos) return;
      reemplazarHijos(destino, h("p", { class: "nota" }, "No se pudo cargar la lista."));
    }
  }

  /** Nombres de las personas, para mostrar "Ana Pérez" y no un número. Solo un Administrador puede pedirlos. */
  async function cargarNombres() {
    if (nombresDeUsuario) return nombresDeUsuario;
    nombresDeUsuario = new Map();
    if (yo.rol !== "Administrador") return nombresDeUsuario;
    try {
      const usuarios = await pedirJson("GET", "/auth/usuarios");
      for (const usuario of Array.isArray(usuarios) ? usuarios : []) nombresDeUsuario.set(String(usuario.id), usuario.nombre);
    } catch {
      // sin servicio de cuentas (modo de desarrollo): se muestra el número
    }
    return nombresDeUsuario;
  }

  // ---------- visor ----------
  function abrirVisor(imagenElegida) {
    let lista = imagenesVisibles().slice();
    let posicion = Math.max(0, lista.findIndex((imagen) => imagen.id === imagenElegida.id));
    let direccionCompleta = null; // dirección "blob:" de la imagen completa
    let numeroDeSolicitud = 0; // para ignorar imágenes que llegan tarde
    const lienzo = h("div", { class: "visor-lienzo" });
    const ficha = h("aside", { class: "visor-ficha", "aria-label": "Datos de la imagen" });
    const { cerrar, dialogo } = abrirDialogo([lienzo, ficha], { clase: "visor" });
    dialogo.setAttribute("aria-label", "Visor de imágenes");

    function liberarCompleta() {
      numeroDeSolicitud += 1;
      if (direccionCompleta) { URL.revokeObjectURL(direccionCompleta); direccionCompleta = null; }
    }
    dialogo.addEventListener("close", liberarCompleta);
    dialogo.addEventListener("keydown", (evento) => {
      if (evento.target instanceof HTMLInputElement || evento.target instanceof HTMLSelectElement) return;
      if (evento.key === "ArrowLeft") { evento.preventDefault(); ir(-1); }
      if (evento.key === "ArrowRight") { evento.preventDefault(); ir(1); }
    });

    function ir(salto) {
      const destino = posicion + salto;
      if (destino < 0 || destino >= lista.length) return;
      posicion = destino;
      mostrar();
    }

    async function mostrar() {
      liberarCompleta();
      const imagen = lista[posicion];
      const miSolicitud = numeroDeSolicitud;
      const miniatura = direccionesDeMiniatura.get(imagen.id);
      const estado = h("div", { class: "visor-estado" }, icono("imagen"), h("span", {}, "Cargando imagen…"));
      reemplazarHijos(lienzo,
        miniatura ? h("img", { class: "visor-borrosa", src: miniatura, alt: "" }) : null,
        estado,
        h("button", { class: "visor-flecha visor-anterior", type: "button", "aria-label": "Imagen anterior", disabled: posicion === 0, onclick: () => ir(-1) }, "‹"),
        h("button", { class: "visor-flecha visor-siguiente", type: "button", "aria-label": "Imagen siguiente", disabled: posicion === lista.length - 1, onclick: () => ir(1) }, "›"),
        h("span", { class: "visor-contador" }, `${posicion + 1} de ${lista.length}`));
      dibujarFicha(imagen);
      try {
        const { blob } = await pedirArchivo(`/imagenes/${encodeURIComponent(imagen.id)}`);
        if (miSolicitud !== numeroDeSolicitud) return; // ya se eligió otra imagen o se cerró
        direccionCompleta = URL.createObjectURL(blob);
        const completa = h("img", { src: direccionCompleta, alt: `Imagen: ${imagen.nombre}`, title: "Ampliar", onclick: () => ampliar(imagen, direccionCompleta) });
        const anterior = lienzo.querySelector("img");
        estado.remove();
        if (anterior) anterior.replaceWith(completa); else lienzo.prepend(completa);
      } catch (error) {
        if (miSolicitud !== numeroDeSolicitud) return;
        reemplazarHijos(estado, icono("alerta"), h("span", {}, textoDeError(error)));
      }
    }

    function dibujarFicha(imagen) {
      const autorMostrado = imagen.autor === yo.id ? "Tú" : /^\d+$/.test(imagen.autor) ? `Usuario ${imagen.autor}` : imagen.autor;
      reemplazarHijos(ficha,
        h("button", { class: "cerrar-visor", type: "button", "aria-label": "Cerrar el visor", onclick: () => cerrar() }, icono("cerrar")),
        chipDeNivel(imagen.confidencialidad),
        h("h2", { class: "visor-nombre" }, imagen.nombre),
        h("dl", { class: "datos" },
          h("dt", {}, "Campaña"), h("dd", {}, imagen.campana),
          h("dt", {}, "Subida por"), h("dd", {}, autorMostrado),
          h("dt", {}, "Fecha"), h("dd", {}, formatearFecha(imagen.fecha)),
          h("dt", {}, "Archivo"), h("dd", {}, `${imagen.formato.toUpperCase()} · ${formatearTamano(imagen.tamano)}`),
          h("dt", {}, "Código"), h("dd", { class: "codigo" }, imagen.id)),
        (imagen.etiquetas || []).length ? h("div", { class: "etiquetas" }, imagen.etiquetas.map((etiqueta) => h("span", { class: "etiqueta" }, etiqueta))) : null,
        h("div", { class: "detalle-acciones" },
          h("button", { class: "boton boton-primario", type: "button", onclick: () => descargar(imagen) }, icono("descargar"), "Descargar"),
          puedeModificar(imagen) ? h("button", { class: "boton", type: "button", onclick: () => editar(imagen, (actualizada) => { lista[posicion] = actualizada; dibujarFicha(actualizada); }) }, icono("editar"), "Editar") : null,
          puedeModificar(imagen) ? h("button", { class: "boton boton-peligro", type: "button", onclick: async () => { if (await eliminar(imagen)) cerrar(); } }, icono("papelera"), "Eliminar") : null),
        h("p", { class: "nota" }, "Abrir la imagen completa y descargarla quedan registradas como descargas."));
    }

    mostrar();
  }

  function ampliar(imagen, direccion) {
    const { cerrar } = abrirDialogo([
      h("button", { class: "cerrar-detalle", type: "button", "aria-label": "Cerrar", onclick: () => cerrar() }, icono("cerrar")),
      h("img", { src: direccion, alt: `Imagen ampliada: ${imagen.nombre}` }),
    ], { clase: "dialogo-imagen" });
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

  /** Devuelve true si la imagen quedó eliminada. */
  async function eliminar(imagen) {
    const aceptado = await confirmar({ titulo: "¿Eliminar esta imagen?", texto: `«${imagen.nombre}» se borra del servidor y no se puede recuperar.`, textoConfirmar: "Eliminar imagen", peligro: true });
    if (!aceptado) return false;
    try {
      await pedirJson("DELETE", `/imagenes/${encodeURIComponent(imagen.id)}`);
      imagenes = imagenes.filter((otra) => otra.id !== imagen.id);
      const direccion = direccionesDeMiniatura.get(imagen.id);
      if (direccion) { URL.revokeObjectURL(direccion); direccionesDeMiniatura.delete(imagen.id); }
      dibujarGaleria();
      avisar("Imagen eliminada.");
      return true;
    } catch (error) {
      avisar(textoDeError(error), "error");
      return false;
    }
  }

  function editar(imagen, despuesDeGuardar) {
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
          dibujarFiltros();
          dibujarGaleria();
          if (despuesDeGuardar) despuesDeGuardar(actualizada);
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

  // Al salir de la pantalla se liberan las miniaturas que estaban en memoria.
  return () => {
    pantallaViva = false;
    if (observador) observador.disconnect();
    colaDeMiniaturas.length = 0;
    for (const direccion of direccionesDeMiniatura.values()) URL.revokeObjectURL(direccion);
    direccionesDeMiniatura.clear();
  };
}
