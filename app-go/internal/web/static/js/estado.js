// estado.js — datos que comparten varias pantallas durante la sesión.
// Las campañas se van aprendiendo de las imágenes que llegan del servidor y
// sirven para sugerir nombres al subir o editar (el servidor valida igual).
export const estadoCompartido = {
  campanasConocidas: new Set(),
};
