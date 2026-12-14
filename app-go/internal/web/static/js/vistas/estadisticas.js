// estadisticas.js — estadísticas de uso dentro de la aplicación (CU-09, RF-EST).
// Solo Administrador. Los números salen del registro de actividad del servidor.
//
// Cada gráfica es una lista de barras con su valor escrito al lado: nadie
// depende del color para leerla. Las barras de resultado usan además el nombre
// ("Correctas", "Denegadas", "Con error").

import { h, icono, reemplazarHijos, formatearNumero, formatearTamano, textoDeError, lineaDeError } from "../nucleo.js";
import { pedirJson } from "../api.js";

const NOMBRE_DE_OPERACION = {
  subir: "Subidas", miniatura: "Miniaturas de la galería", accesos: "Consultas de quién la vio", listar: "Consultas de la lista", descargar: "Descargas", actualizar: "Cambios de datos", eliminar: "Eliminaciones",
  login: "Inicios de sesión", registro: "Registros de cuenta", usuarios: "Listados de usuarios", "gestionar-usuario": "Gestión de usuarios",
  desbloquear: "Desbloqueos", estadisticas: "Consultas de estadísticas", yo: "Verificaciones de sesión",
};
const NOMBRE_DE_RESULTADO = { ok: "Correctas", denegado: "Denegadas", error: "Con error" };
const LIMITE_DE_SUBIDA_MS = 10000; // RNF-SW-02: una imagen de 10 MB debe subir en menos de 10 s
const MAXIMO_DE_BARRAS = 8;

function nombreDeUsuario(identificador) {
  if (identificador === "anonimo") return "Sin sesión";
  return /^\d+$/.test(identificador) ? `Usuario ${identificador}` : identificador;
}

/** Lista de barras horizontales ordenadas de mayor a menor. */
function barras(entradas, { claseDeBarra = () => "", nombreDe = (clave) => clave } = {}) {
  const ordenadas = Object.entries(entradas).sort((a, b) => b[1] - a[1]);
  if (ordenadas.length === 0) return h("p", { class: "nota" }, "Sin datos en este periodo.");
  let visibles = ordenadas.slice(0, MAXIMO_DE_BARRAS);
  if (ordenadas.length > MAXIMO_DE_BARRAS) {
    const resto = ordenadas.slice(MAXIMO_DE_BARRAS).reduce((suma, [, valor]) => suma + valor, 0);
    visibles = [...visibles, [`Otros (${ordenadas.length - MAXIMO_DE_BARRAS})`, resto]];
  }
  const mayor = Math.max(...visibles.map(([, valor]) => valor), 1);
  return h("ul", { class: "barras" }, visibles.map(([clave, valor]) => {
    const relleno = h("div", { class: `barra-relleno ${claseDeBarra(clave)}`.trim() });
    relleno.style.width = `${(valor / mayor) * 100}%`;
    return h("li", { class: "barra", title: `${nombreDe(clave)}: ${valor}` },
      h("span", { class: "barra-nombre" }, nombreDe(clave)),
      h("div", { class: "barra-pista", "aria-hidden": "true" }, relleno),
      h("span", { class: "barra-valor" }, formatearNumero(valor)));
  }));
}

function tarjeta(titulo, contenido, { anchoCompleto = false } = {}) {
  return h("section", { class: `panel panel-relleno${anchoCompleto ? " ancho-completo" : ""}` }, h("h2", { class: "subtitulo-seccion" }, titulo), contenido);
}

function indicador(valor, unidad, nombre) {
  return h("div", { class: "panel indicador" },
    h("div", { class: "indicador-valor" }, valor, unidad ? h("small", {}, unidad) : null),
    h("div", { class: "indicador-nombre" }, nombre));
}

function partesDeTamano(bytes) {
  const texto = formatearTamano(bytes);
  const posicion = texto.lastIndexOf(" ");
  return [texto.slice(0, posicion), texto.slice(posicion + 1)];
}

export function mostrarEstadisticas(contenedor) {
  let desde = "";
  const zonaContenido = h("div");
  const campoDesde = h("input", { class: "entrada", id: "est-desde", type: "date", onchange: (evento) => { desde = evento.target.value; cargar(); } });

  contenedor.replaceChildren(
    h("div", { class: "encabezado" },
      h("div", {}, h("h1", { class: "titulo" }, "Estadísticas"), h("p", { class: "subtitulo" }, "Uso del sistema por operación, sede, campaña y persona.")),
      h("div", { class: "campo" }, h("label", { for: "est-desde" }, "Desde"), campoDesde)),
    zonaContenido);

  async function cargar() {
    reemplazarHijos(zonaContenido, h("p", { class: "cargando" }, "Calculando estadísticas…"));
    try {
      const datos = await pedirJson("GET", desde ? `/estadisticas?desde=${encodeURIComponent(desde)}` : "/estadisticas");
      dibujar(datos);
    } catch (error) {
      reemplazarHijos(zonaContenido, h("div", { class: "vacio" }, icono("alerta"), h("h2", {}, "No se pudieron calcular las estadísticas"), lineaDeError(textoDeError(error)),
        h("button", { class: "boton", type: "button", onclick: cargar }, "Reintentar")));
    }
  }

  function dibujar(datos) {
    if (!datos.total_eventos) {
      reemplazarHijos(zonaContenido, h("div", { class: "panel vacio" }, icono("grafica"), h("h2", {}, "Todavía no hay actividad"),
        h("p", {}, desde ? "No hay eventos desde esa fecha. Prueba con una fecha anterior." : "Cuando se suban, consulten o descarguen imágenes, aquí verás los números.")));
      return;
    }
    const [subidoValor, subidoUnidad] = partesDeTamano(datos.bytes_subidos || 0);
    const [bajadoValor, bajadoUnidad] = partesDeTamano(datos.bytes_bajados || 0);
    const tiempos = Object.entries(datos.tiempos || {}).sort((a, b) => b[1].cantidad - a[1].cantidad);

    reemplazarHijos(zonaContenido,
      h("div", { class: "indicadores" },
        indicador(formatearNumero(datos.total_eventos), "", "Eventos registrados"),
        indicador(formatearNumero((datos.por_operacion || {}).subir || 0), "", "Subidas"),
        indicador(subidoValor, subidoUnidad, "Datos subidos"),
        indicador(bajadoValor, bajadoUnidad, "Datos descargados"),
        indicador(formatearNumero(datos.intentos_denegados || 0), "", "Accesos denegados")),
      h("div", { class: "rejilla-graficas" },
        tarjeta("Operaciones", barras(datos.por_operacion || {}, { nombreDe: (clave) => NOMBRE_DE_OPERACION[clave] || clave })),
        tarjeta("Resultados", barras(datos.por_resultado || {}, { claseDeBarra: (clave) => clave, nombreDe: (clave) => NOMBRE_DE_RESULTADO[clave] || clave })),
        tarjeta("Por sede", barras(datos.por_sede || {}, { nombreDe: (clave) => (clave === "no-indicada" ? "Sede no indicada" : clave) })),
        tarjeta("Por campaña", barras(datos.por_campana || {})),
        tarjeta("Por persona", barras(datos.por_usuario || {}, { nombreDe: nombreDeUsuario })),
        tarjeta("Tiempos de respuesta", tablaDeTiempos(tiempos), { anchoCompleto: true })));
  }

  function tablaDeTiempos(tiempos) {
    if (tiempos.length === 0) return h("p", { class: "nota" }, "Aún no hay operaciones con archivo.");
    const encabezados = ["Cantidad", "Media (ms)", "P95 (ms)", "Máx. (ms)"].map((titulo) => h("th", { scope: "col", class: "numero" }, titulo));
    const filas = tiempos.map(([operacion, resumen]) => h("tr", {},
      h("td", {}, NOMBRE_DE_OPERACION[operacion] || operacion),
      h("td", { class: "numero" }, formatearNumero(resumen.cantidad)),
      h("td", { class: "numero" }, formatearNumero(resumen.duracion_media_ms)),
      h("td", { class: "numero" }, formatearNumero(resumen.duracion_p95_ms)),
      h("td", { class: "numero" }, formatearNumero(resumen.duracion_max_ms))));

    // Veredicto sobre la meta de las subidas (solo si hay subidas registradas).
    let veredicto = null;
    const subida = tiempos.find(([operacion]) => operacion === "subir");
    if (subida) {
      const cumple = subida[1].duracion_p95_ms < LIMITE_DE_SUBIDA_MS;
      veredicto = h("span", { class: cumple ? "limite-cumple" : "limite-falla" }, cumple ? " Las subidas cumplen la meta." : " Las subidas NO cumplen la meta.");
    }
    return h("div", {},
      h("div", { class: "tabla-usuarios" }, h("table", { class: "tabla tabla-tiempos" },
        h("thead", {}, h("tr", {}, h("th", { scope: "col" }, "Operación"), encabezados)),
        h("tbody", {}, filas))),
      h("p", { class: "nota" }, "P95: el 95 % de las operaciones tardó esto o menos. Meta del proyecto: una imagen de 10 MB se sube en menos de 10 s.", veredicto));
  }

  cargar();
}
