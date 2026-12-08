// Package models define las entidades del sistema de gestión de imágenes
// y los errores de dominio que comparten todas las capas.
//
// En palabras simples: aquí está el "vocabulario" del proyecto. Qué es una
// imagen, qué es un usuario, qué es un evento de la bitácora y qué errores
// pueden ocurrir. Todos los demás paquetes (handlers, services, storage...)
// importan este para hablar el mismo idioma.
package models

import (
	// errors: paquete de la biblioteca estándar para trabajar con errores.
	// Aquí se usa errors.New, que crea un error con un mensaje fijo.
	"errors"
)

// Errores de dominio. Las capas superiores los envuelven con fmt.Errorf("%w")
// para dar contexto, y el paquete handlers los traduce a códigos HTTP.
//
// Se declaran como variables (var) para poder compararlos después con
// errors.Is(err, models.ErrNoEncontrado), aunque el error venga "envuelto"
// con más texto. Cada uno corresponde a un código HTTP:
//
//	ErrNoEncontrado    -> 404
//	ErrNoAutenticado   -> 401
//	ErrNoAutorizado    -> 403
//	ErrFormatoInvalido -> 415
//	ErrTamanoExcedido  -> 413
//	ErrDatosInvalidos  -> 400
var (
	ErrNoEncontrado    = errors.New("recurso no encontrado")
	ErrNoAutenticado   = errors.New("token ausente, inválido o expirado")
	ErrNoAutorizado    = errors.New("acceso denegado: operación no autorizada para este usuario")
	ErrFormatoInvalido = errors.New("formato de archivo no permitido (solo JPG y PNG)")
	ErrTamanoExcedido  = errors.New("el archivo supera el tamaño máximo de 10 MB")
	ErrDatosInvalidos  = errors.New("datos vacíos, incompletos o inválidos")

	// ErrServicioNoDisponible: el servicio de autenticación (FastAPI) no responde.
	// El servidor Go NO deja pasar a nadie en ese caso ("falla cerrado"): se
	// responde 503 y se pide reintentar más tarde.
	ErrServicioNoDisponible = errors.New("servicio de autenticación no disponible, intente más tarde")
	// ErrConflicto: la operación choca con algo que ya existe (ej. correo repetido).
	ErrConflicto = errors.New("el recurso ya existe")
)
