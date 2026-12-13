// api.js — todo lo que habla con el servidor Go.
//
// - El token va SOLO en la cabecera "Authorization: Bearer ..." (nunca en la
//   URL ni en cookies), igual que en el cliente de consola.
// - Se guarda en sessionStorage: se borra al cerrar la pestaña y no se comparte
//   con otras pestañas.
// - Si el servidor responde 401 con una sesión abierta, se avisa a la
//   aplicación para volver a la pantalla de entrada.

const CLAVE_TOKEN = "pi_token";
const CLAVE_VENCE = "pi_vence";
const CLAVE_SEDE = "pi_sede";

export const SEDES = ["Sede A", "Sede B"];

function leer(clave) {
  try { return sessionStorage.getItem(clave); } catch { return null; }
}
function escribir(clave, valor) {
  try { sessionStorage.setItem(clave, valor); } catch { /* sin almacenamiento: la sesión vive solo en memoria */ }
}
function borrar(clave) {
  try { sessionStorage.removeItem(clave); } catch { /* nada que borrar */ }
}

let tokenEnMemoria = leer(CLAVE_TOKEN);

export const sesion = {
  token: () => tokenEnMemoria,
  /** Momento (ms desde 1970) en que vence el token, o null si no se sabe. */
  vence: () => { const valor = Number(leer(CLAVE_VENCE)); return Number.isFinite(valor) && valor > 0 ? valor : null; },
  guardar(token, segundosDeVida) {
    tokenEnMemoria = token;
    escribir(CLAVE_TOKEN, token);
    if (Number.isFinite(segundosDeVida) && segundosDeVida > 0) escribir(CLAVE_VENCE, String(Date.now() + segundosDeVida * 1000));
    else borrar(CLAVE_VENCE);
  },
  cerrar() { tokenEnMemoria = null; borrar(CLAVE_TOKEN); borrar(CLAVE_VENCE); },
  sede: () => (SEDES.includes(leer(CLAVE_SEDE)) ? leer(CLAVE_SEDE) : SEDES[0]),
  cambiarSede(nombre) { if (SEDES.includes(nombre)) escribir(CLAVE_SEDE, nombre); },
};

export class ErrorApi extends Error {
  constructor(mensaje, estado) {
    super(mensaje);
    this.estado = estado;
  }
}

const MENSAJES_POR_ESTADO = {
  401: "Tu sesión no es válida. Entra de nuevo.",
  403: "No tienes permiso para hacer esto.",
  404: "No se encontró lo que buscabas.",
  409: "Eso ya existe o entra en conflicto con otro dato.",
  413: "El archivo supera el tamaño máximo de 10 MB.",
  415: "Solo se aceptan imágenes JPG o PNG.",
  503: "El servicio de autenticación no responde. Inténtalo en un momento.",
};

function cabeceras(conToken) {
  const cabecerasPeticion = { "X-Sede": sesion.sede() };
  if (conToken && sesion.token()) cabecerasPeticion.Authorization = `Bearer ${sesion.token()}`;
  return cabecerasPeticion;
}

async function errorDeRespuesta(respuesta, conToken) {
  let mensaje = MENSAJES_POR_ESTADO[respuesta.status] || `El servidor respondió ${respuesta.status}.`;
  try {
    const cuerpo = await respuesta.json();
    if (typeof cuerpo.error === "string" && cuerpo.error) mensaje = cuerpo.error;
    else if (typeof cuerpo.detail === "string" && cuerpo.detail) mensaje = cuerpo.detail;
  } catch { /* la respuesta no era JSON: se usa el mensaje por defecto */ }
  if (respuesta.status === 401 && conToken) window.dispatchEvent(new CustomEvent("sesion-vencida"));
  return new ErrorApi(mensaje, respuesta.status);
}

async function enviar(metodo, ruta, { json, formulario, conToken = true } = {}) {
  const cabecerasPeticion = cabeceras(conToken);
  let cuerpo;
  if (json !== undefined) {
    cabecerasPeticion["Content-Type"] = "application/json";
    cuerpo = JSON.stringify(json);
  } else if (formulario) {
    cuerpo = formulario; // el navegador pone el Content-Type con su separador
  }
  let respuesta;
  try {
    respuesta = await fetch(ruta, { method: metodo, headers: cabecerasPeticion, body: cuerpo, redirect: "error", credentials: "omit", cache: "no-store" });
  } catch {
    throw new ErrorApi("No hay conexión con el servidor. Revisa la red e inténtalo otra vez.", 0);
  }
  if (!respuesta.ok) throw await errorDeRespuesta(respuesta, conToken);
  return respuesta;
}

/** Pide JSON al servidor. */
export async function pedirJson(metodo, ruta, opciones) {
  const respuesta = await enviar(metodo, ruta, opciones);
  return respuesta.json();
}

/** Descarga un archivo y devuelve { blob, nombreArchivo }. */
export async function pedirArchivo(ruta) {
  const respuesta = await enviar("GET", ruta);
  const blob = await respuesta.blob();
  return { blob, nombreArchivo: nombreDeContentDisposition(respuesta.headers.get("Content-Disposition")) };
}

/** Saca el nombre de "attachment; filename=..." o de "filename*=utf-8''...". */
function nombreDeContentDisposition(cabecera) {
  if (!cabecera) return null;
  const codificado = /filename\*\s*=\s*[^']*'[^']*'([^;]+)/i.exec(cabecera);
  if (codificado) {
    try { return decodeURIComponent(codificado[1].trim()); } catch { /* se prueba el otro formato */ }
  }
  const simple = /filename\s*=\s*"?([^";]+)"?/i.exec(cabecera);
  return simple ? simple[1].trim() : null;
}

/**
 * Sube un formulario con archivo y avisa el avance (fetch no sabe medir lo que
 * se ha subido, por eso aquí se usa XMLHttpRequest).
 */
export function subirConProgreso(ruta, formulario, alAvanzar) {
  return new Promise((resolver, rechazar) => {
    const peticion = new XMLHttpRequest();
    peticion.open("POST", ruta);
    for (const [nombre, valor] of Object.entries(cabeceras(true))) peticion.setRequestHeader(nombre, valor);
    peticion.upload.addEventListener("progress", (evento) => {
      if (evento.lengthComputable) alAvanzar(evento.loaded / evento.total);
    });
    peticion.addEventListener("load", () => {
      let cuerpo = null;
      try { cuerpo = JSON.parse(peticion.responseText); } catch { /* sin cuerpo JSON */ }
      if (peticion.status >= 200 && peticion.status < 300) { resolver(cuerpo); return; }
      if (peticion.status === 401) window.dispatchEvent(new CustomEvent("sesion-vencida"));
      const mensaje = (cuerpo && cuerpo.error) || MENSAJES_POR_ESTADO[peticion.status] || `El servidor respondió ${peticion.status}.`;
      rechazar(new ErrorApi(mensaje, peticion.status));
    });
    peticion.addEventListener("error", () => rechazar(new ErrorApi("No hay conexión con el servidor. Revisa la red e inténtalo otra vez.", 0)));
    peticion.addEventListener("abort", () => rechazar(new ErrorApi("La subida se canceló.", 0)));
    peticion.send(formulario);
  });
}

/** Datos del servidor que la interfaz necesita antes de entrar (no pide token). */
export async function cargarConfiguracion() {
  try {
    const respuesta = await fetch("/web/config.json", { cache: "no-store" });
    if (respuesta.ok) return await respuesta.json();
  } catch { /* se usa el valor por defecto */ }
  return { login_real: true };
}
