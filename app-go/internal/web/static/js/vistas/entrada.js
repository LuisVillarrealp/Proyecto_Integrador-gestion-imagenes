// entrada.js — pantalla de entrada: iniciar sesión y crear cuenta.
//
// Con FastAPI (modo real) pide correo y contraseña. Con -auth-dev (solo
// pruebas en la propia máquina) pide un token de prueba, porque en ese modo no
// existe el servicio de cuentas.

import { h, icono, lineaDeError, textoDeError } from "../nucleo.js";
import { pedirJson, sesion } from "../api.js";

/**
 * Dibuja la pantalla de entrada dentro de `raiz`.
 * alEntrar() se llama cuando ya hay token guardado.
 */
export function mostrarEntrada(raiz, { loginReal, mensajeInicial, alEntrar }) {
  const zonaMensaje = h("div", { "aria-live": "polite" });
  const contenedorFormulario = h("div");

  function mostrarMensaje(nodo) { zonaMensaje.replaceChildren(...(nodo ? [nodo] : [])); }

  // ---------- formulario de entrada con correo y contraseña ----------
  function formularioEntrar(correoInicial = "") {
    const campoCorreo = h("input", { class: "entrada", id: "ent-correo", type: "email", autocomplete: "username", required: true, value: correoInicial, maxlength: 254 });
    const campoClave = h("input", { class: "entrada", id: "ent-clave", type: "password", autocomplete: "current-password", required: true, maxlength: 200 });
    const boton = h("button", { class: "boton boton-primario boton-ancho", type: "submit" }, "Entrar");
    const formulario = h("form", { novalidate: true,
      onsubmit: async (evento) => {
        evento.preventDefault();
        if (!campoCorreo.value.trim() || !campoClave.value) { mostrarMensaje(lineaDeError("Escribe tu correo y tu contraseña.")); return; }
        boton.disabled = true;
        mostrarMensaje(null);
        try {
          const respuesta = await pedirJson("POST", "/auth/login", { json: { correo: campoCorreo.value.trim(), contrasena: campoClave.value }, conToken: false });
          campoClave.value = ""; // la contraseña no se queda en la pantalla
          sesion.guardar(respuesta.token, respuesta.expira_en);
          await alEntrar();
        } catch (error) {
          campoClave.value = "";
          mostrarMensaje(lineaDeError(textoDeError(error)));
          campoClave.focus();
        } finally {
          boton.disabled = false;
        }
      } },
      h("div", { class: "campo" }, h("label", { for: "ent-correo" }, "Correo"), campoCorreo),
      h("div", { class: "campo" }, h("label", { for: "ent-clave" }, "Contraseña"), campoClave),
      boton);
    return formulario;
  }

  // ---------- formulario de registro ----------
  function formularioRegistro() {
    const campoNombre = h("input", { class: "entrada", id: "reg-nombre", type: "text", autocomplete: "name", required: true, minlength: 2, maxlength: 100 });
    const campoCorreo = h("input", { class: "entrada", id: "reg-correo", type: "email", autocomplete: "username", required: true, maxlength: 254 });
    const campoClave = h("input", { class: "entrada", id: "reg-clave", type: "password", autocomplete: "new-password", required: true, maxlength: 200, "aria-describedby": "reg-ayuda" });
    const boton = h("button", { class: "boton boton-primario boton-ancho", type: "submit" }, "Crear cuenta");
    return h("form", { novalidate: true,
      onsubmit: async (evento) => {
        evento.preventDefault();
        if (campoNombre.value.trim().length < 2 || !campoCorreo.value.trim() || campoClave.value.length < 8) {
          mostrarMensaje(lineaDeError("Completa tu nombre, tu correo y una contraseña de al menos 8 caracteres."));
          return;
        }
        boton.disabled = true;
        mostrarMensaje(null);
        try {
          await pedirJson("POST", "/auth/registro", { json: { nombre: campoNombre.value.trim(), correo: campoCorreo.value.trim(), contrasena: campoClave.value }, conToken: false });
          const correoRegistrado = campoCorreo.value.trim();
          cambiarPestana("entrar", correoRegistrado);
          mostrarMensaje(h("p", { class: "mensaje-ok", role: "status" }, icono("check"),
            h("span", {}, "Cuenta creada. Un administrador debe activarla antes de que puedas entrar.")));
        } catch (error) {
          mostrarMensaje(lineaDeError(textoDeError(error)));
        } finally {
          campoClave.value = "";
          boton.disabled = false;
        }
      } },
      h("div", { class: "campo" }, h("label", { for: "reg-nombre" }, "Nombre completo"), campoNombre),
      h("div", { class: "campo" }, h("label", { for: "reg-correo" }, "Correo de la agencia"), campoCorreo),
      h("div", { class: "campo" }, h("label", { for: "reg-clave" }, "Contraseña"), campoClave,
        h("span", { class: "ayuda", id: "reg-ayuda" }, "Mínimo 8 caracteres.")),
      boton);
  }

  // ---------- modo de desarrollo: token de prueba ----------
  function formularioToken() {
    const campoToken = h("input", { class: "entrada", id: "dev-token", type: "password", autocomplete: "off", required: true, maxlength: 200 });
    return h("form", { novalidate: true,
      onsubmit: async (evento) => {
        evento.preventDefault();
        if (!campoToken.value.trim()) { mostrarMensaje(lineaDeError("Escribe un token de prueba.")); return; }
        sesion.guardar(campoToken.value.trim(), 0);
        mostrarMensaje(null);
        try {
          await alEntrar();
        } catch (error) {
          sesion.cerrar();
          mostrarMensaje(lineaDeError(textoDeError(error)));
        } finally {
          campoToken.value = "";
        }
      } },
      h("div", { class: "aviso-desarrollo" }, icono("alerta"),
        h("span", {}, "Modo de desarrollo: no hay servicio de cuentas. Usa un token de prueba, por ejemplo token-dev-admin o token-dev-empleado.")),
      h("div", { class: "campo" }, h("label", { for: "dev-token" }, "Token de prueba"), campoToken),
      h("button", { class: "boton boton-primario boton-ancho", type: "submit" }, "Entrar"));
  }

  function cambiarPestana(nombre, correoInicial = "") {
    mostrarMensaje(null);
    for (const pestana of raiz.querySelectorAll(".pestana")) pestana.setAttribute("aria-selected", String(pestana.dataset.pestana === nombre));
    contenedorFormulario.replaceChildren(nombre === "entrar" ? formularioEntrar(correoInicial) : formularioRegistro());
    contenedorFormulario.querySelector("input")?.focus();
  }

  const pestanas = loginReal
    ? h("div", { class: "pestanas", role: "tablist" },
        h("button", { class: "pestana", type: "button", role: "tab", "data-pestana": "entrar", "aria-selected": "true", onclick: () => cambiarPestana("entrar") }, "Entrar"),
        h("button", { class: "pestana", type: "button", role: "tab", "data-pestana": "registro", "aria-selected": "false", onclick: () => cambiarPestana("registro") }, "Crear cuenta"))
    : null;

  raiz.replaceChildren(
    h("div", { class: "entrada-pagina" },
      h("section", { class: "entrada-marca" },
        h("div", { class: "espina", "aria-hidden": "true" }),
        h("div", { class: "marca" }, icono("escudo"), h("span", { class: "marca-texto" }, "Gestión segura", h("br"), "de imágenes")),
        h("div", {},
          h("h1", { class: "entrada-lema" }, "Las fotos de la camiseta no salen de aquí."),
          h("p", { class: "entrada-detalle" }, "Sube, clasifica y descarga el material de las campañas sin pasarlo por WhatsApp, correo o Drive.")),
        h("ul", { class: "entrada-garantias" },
          h("li", {}, icono("candado"), "Todo el tráfico viaja cifrado."),
          h("li", {}, icono("usuarios"), "Cada persona ve solo las campañas que tiene asignadas."),
          h("li", {}, icono("reloj"), "Cada acceso queda registrado."))),
      h("section", { class: "entrada-formulario" },
        h("div", { class: "entrada-tarjeta" },
          pestanas,
          zonaMensaje,
          contenedorFormulario))));

  if (mensajeInicial) mostrarMensaje(lineaDeError(mensajeInicial));
  if (loginReal) {
    contenedorFormulario.replaceChildren(formularioEntrar());
  } else {
    contenedorFormulario.replaceChildren(formularioToken());
  }
  contenedorFormulario.querySelector("input")?.focus();
}
