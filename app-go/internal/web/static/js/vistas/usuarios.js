// usuarios.js — gestión de usuarios, roles y campañas (CU-06). Solo Administrador.
//
// Go reenvía estas operaciones a FastAPI, que vuelve a comprobar que quien las
// pide sea Administrador. Aquí solo se dibuja lo que responde.

import { h, icono, reemplazarHijos, avisar, confirmar, abrirDialogo, textoDeError, lineaDeError } from "../nucleo.js";
import { pedirJson } from "../api.js";
import { campoEtiquetas } from "../componentes.js";

const ORDEN_DE_ESTADO = { pendiente: 0, activa: 1, desactivada: 2 };
const NOMBRE_DE_ESTADO = { pendiente: "Pendiente", activa: "Activa", desactivada: "Desactivada" };

export function mostrarUsuarios(contenedor, { yo }) {
  let usuarios = [];
  const zonaAviso = h("div");
  const zonaTabla = h("div", { class: "panel tabla-usuarios" });

  contenedor.replaceChildren(
    h("div", { class: "encabezado" }, h("div", {}, h("h1", { class: "titulo" }, "Usuarios"),
      h("p", { class: "subtitulo" }, "Activa cuentas nuevas, cambia roles y asigna las campañas que cada persona puede ver."))),
    zonaAviso, zonaTabla);

  async function cargar() {
    reemplazarHijos(zonaTabla, h("p", { class: "cargando" }, "Cargando usuarios…"));
    try {
      const recibidos = await pedirJson("GET", "/auth/usuarios");
      usuarios = (Array.isArray(recibidos) ? recibidos : []).sort((a, b) => (ORDEN_DE_ESTADO[a.estado] - ORDEN_DE_ESTADO[b.estado]) || a.nombre.localeCompare(b.nombre, "es"));
      dibujar();
    } catch (error) {
      reemplazarHijos(zonaTabla, h("div", { class: "vacio" }, icono("alerta"), h("h2", {}, "No se pudieron cargar los usuarios"), lineaDeError(textoDeError(error)),
        h("button", { class: "boton", type: "button", onclick: cargar }, "Reintentar")));
    }
  }

  /** Aplica un cambio (estado, rol o campañas) y refresca la fila con lo que responde FastAPI. */
  async function cambiar(usuario, cambios, mensajeOk) {
    try {
      const actualizado = await pedirJson("PATCH", `/auth/usuarios/${encodeURIComponent(usuario.id)}`, { json: cambios });
      usuarios = usuarios.map((otro) => (otro.id === actualizado.id ? actualizado : otro))
        .sort((a, b) => (ORDEN_DE_ESTADO[a.estado] - ORDEN_DE_ESTADO[b.estado]) || a.nombre.localeCompare(b.nombre, "es"));
      avisar(mensajeOk);
    } catch (error) {
      avisar(textoDeError(error), "error");
    }
    dibujar();
  }

  async function desbloquear(usuario) {
    try {
      await pedirJson("POST", `/auth/usuarios/${encodeURIComponent(usuario.id)}/desbloquear`);
      avisar(`Se quitaron los bloqueos de ${usuario.nombre}.`);
    } catch (error) {
      avisar(textoDeError(error), "error");
    }
  }

  async function cambiarRol(usuario, nuevoRol, selector) {
    if (nuevoRol === "Administrador") {
      const aceptado = await confirmar({ titulo: "¿Dar acceso de administrador?", texto: `${usuario.nombre} podrá ver todas las imágenes, gestionar usuarios y ver las estadísticas.`, textoConfirmar: "Hacer administrador" });
      if (!aceptado) { selector.value = usuario.rol; return; }
    }
    await cambiar(usuario, { rol: nuevoRol }, "Rol actualizado.");
  }

  function editarCampanas(usuario) {
    const campos = campoEtiquetas(usuario.campanas || [], { minusculas: false, ayudaDeEscritura: "Nombre de la campaña y Enter" });
    const botonGuardar = h("button", { class: "boton boton-primario", type: "submit" }, "Guardar campañas");
    const { cerrar } = abrirDialogo(h("form", { novalidate: true,
      onsubmit: async (evento) => {
        evento.preventDefault();
        botonGuardar.disabled = true;
        // Las campañas distinguen mayúsculas: se conservan tal como se escriben.
        cerrar();
        await cambiar(usuario, { campanas: campos.obtener() }, "Campañas actualizadas.");
      } },
      h("div", { class: "dialogo-cuerpo" },
        h("h2", { class: "dialogo-titulo" }, `Campañas de ${usuario.nombre}`),
        h("p", { class: "nota" }, "Solo verá y podrá subir imágenes de estas campañas. Escribe cada una y pulsa Enter."),
        h("div", { class: "campo" }, h("label", { for: campos.id }, "Campañas"), campos.elemento)),
      h("div", { class: "dialogo-pie" }, h("button", { class: "boton", type: "button", onclick: () => cerrar() }, "Cancelar"), botonGuardar)));
  }

  function dibujar() {
    const pendientes = usuarios.filter((usuario) => usuario.estado === "pendiente").length;
    reemplazarHijos(zonaAviso, pendientes > 0
      ? h("div", { class: "aviso-pendientes", role: "status" }, icono("alerta"), `${pendientes} ${pendientes === 1 ? "cuenta espera" : "cuentas esperan"} aprobación.`)
      : null);
    if (usuarios.length === 0) {
      reemplazarHijos(zonaTabla, h("div", { class: "vacio" }, icono("usuarios"), h("h2", {}, "No hay usuarios todavía"), h("p", {}, "Las cuentas nuevas aparecerán aquí para que las apruebes.")));
      return;
    }
    reemplazarHijos(zonaTabla, h("table", { class: "tabla" },
      h("caption", { class: "solo-lectores" }, "Usuarios del sistema"),
      h("thead", {}, h("tr", {}, ["Persona", "Rol", "Estado", "Campañas", "Acciones"].map((titulo) => h("th", { scope: "col" }, titulo)))),
      h("tbody", {}, usuarios.map(filaDe))));
  }

  function filaDe(usuario) {
    const soyYo = String(usuario.id) === String(yo.id);
    const selectorRol = h("select", { class: "seleccion", "aria-label": `Rol de ${usuario.nombre}`, disabled: soyYo, onchange: (evento) => cambiarRol(usuario, evento.target.value, evento.target) },
      ["Empleado", "Administrador"].map((rol) => h("option", { value: rol, selected: rol === usuario.rol }, rol)));
    const botonesDeEstado = [];
    if (usuario.estado === "pendiente") {
      botonesDeEstado.push(h("button", { class: "boton boton-chico boton-primario", type: "button", onclick: () => cambiar(usuario, { estado: "activa" }, `${usuario.nombre} ya puede entrar.`) }, icono("check"), "Aprobar"));
      botonesDeEstado.push(h("button", { class: "boton boton-chico boton-peligro", type: "button", onclick: () => cambiar(usuario, { estado: "desactivada" }, "Cuenta rechazada.") }, "Rechazar"));
    } else if (usuario.estado === "activa" && !soyYo) {
      botonesDeEstado.push(h("button", { class: "boton boton-chico", type: "button", onclick: async () => {
        if (await confirmar({ titulo: "¿Desactivar la cuenta?", texto: `${usuario.nombre} perderá el acceso de inmediato, aunque tenga la sesión abierta.`, textoConfirmar: "Desactivar", peligro: true })) cambiar(usuario, { estado: "desactivada" }, "Cuenta desactivada.");
      } }, "Desactivar"));
    } else if (usuario.estado === "desactivada") {
      botonesDeEstado.push(h("button", { class: "boton boton-chico", type: "button", onclick: () => cambiar(usuario, { estado: "activa" }, "Cuenta activada.") }, "Activar"));
    }
    return h("tr", { class: usuario.estado === "pendiente" ? "pendiente" : "" },
      h("td", {}, h("strong", {}, usuario.nombre, soyYo ? " (tú)" : ""), h("div", { class: "nota" }, usuario.correo)),
      h("td", {}, selectorRol),
      h("td", {}, h("span", { class: `estado estado-${usuario.estado}` }, NOMBRE_DE_ESTADO[usuario.estado] || usuario.estado)),
      h("td", {}, (usuario.campanas || []).length
        ? h("div", { class: "etiquetas" }, usuario.campanas.map((campana) => h("span", { class: "etiqueta" }, campana)))
        : h("span", { class: "nota" }, usuario.rol === "Administrador" ? "Ve todas" : "Ninguna")),
      h("td", {}, h("div", { class: "acciones" }, botonesDeEstado,
        h("button", { class: "boton boton-chico", type: "button", onclick: () => editarCampanas(usuario) }, icono("editar"), "Campañas"),
        h("button", { class: "boton boton-chico boton-texto", type: "button", title: "Quita el bloqueo por intentos fallidos", onclick: () => desbloquear(usuario) }, icono("desbloquear"), "Desbloquear"))));
  }

  cargar();
}
