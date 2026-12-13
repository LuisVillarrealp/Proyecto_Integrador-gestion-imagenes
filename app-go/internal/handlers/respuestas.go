// Package handlers contiene la capa HTTP del servidor: recibe las peticiones,
// llama a la lógica y devuelve respuestas JSON con códigos HTTP coherentes.
//
// En el ejemplo del banco, es la "recepción": atiende al cliente que llega,
// pero no decide nada de negocio (eso lo hace services).
package handlers

import (
	"fmt"
	// encoding/json: convierte datos de Go a JSON y viceversa.
	// Aquí se usa json.NewEncoder(...).Encode para escribir la respuesta.
	"encoding/json"
	// errors: se usa errors.Is para preguntar "¿este error es de tal tipo?"
	// aunque venga envuelto con más texto.
	"errors"
	// log: escribe mensajes en el registro del servidor (la terminal).
	// Se usa log.Printf para anotar errores internos.
	"log"
	// net/http: servidor web de la biblioteca estándar. Aquí se usan
	// http.ResponseWriter (la respuesta) y las constantes de código
	// (StatusNotFound = 404, etc.).
	"net/http"

	// models: paquete propio con los errores de dominio (ErrNoEncontrado...).
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
)

// respuestaError es la forma del JSON cuando algo falla: {"error": "mensaje"}.
type respuestaError struct {
	Error string `json:"error"`
}

// CodigoHTTP traduce un error de dominio al código HTTP correspondiente.
//
// Este es el ÚNICO lugar donde se decide qué código HTTP corresponde a cada
// error. Las demás capas solo devuelven errores de models y aquí se traducen.
func CodigoHTTP(err error) int {
	// errors.Is recorre la cadena de errores envueltos buscando uno igual.
	switch {
	case errors.Is(err, models.ErrNoEncontrado):
		return http.StatusNotFound // 404
	case errors.Is(err, models.ErrNoAutenticado):
		return http.StatusUnauthorized // 401
	case errors.Is(err, models.ErrNoAutorizado):
		return http.StatusForbidden // 403
	case errors.Is(err, models.ErrFormatoInvalido):
		return http.StatusUnsupportedMediaType // 415
	case errors.Is(err, models.ErrTamanoExcedido):
		return http.StatusRequestEntityTooLarge // 413
	case errors.Is(err, models.ErrConflicto):
		return http.StatusConflict // 409
	case errors.Is(err, models.ErrServicioNoDisponible):
		return http.StatusServiceUnavailable // 503
	case errors.Is(err, models.ErrDatosInvalidos):
		return http.StatusBadRequest // 400
	default:
		// Cualquier otro error es inesperado: 500.
		return http.StatusInternalServerError // 500
	}
}

// EscribirJSON responde con el estado y el cuerpo en JSON.
func EscribirJSON(respuesta http.ResponseWriter, codigoEstado int, cuerpo any) {
	// Avisa al cliente que lo que viene es JSON en UTF-8.
	respuesta.Header().Set("Content-Type", "application/json; charset=utf-8")
	// Escribe el código de estado (200, 404, ...). Debe ir antes del cuerpo.
	respuesta.WriteHeader(codigoEstado)
	// Convierte "cuerpo" a JSON y lo escribe directamente en la respuesta.
	if err := json.NewEncoder(respuesta).Encode(cuerpo); err != nil {
		log.Printf("escribir respuesta: %v", err)
	}
}

// EscribirError responde con el código que corresponde al error. Los errores
// inesperados (500) se registran en el log pero no revelan detalles al cliente.
func EscribirError(respuesta http.ResponseWriter, err error) {
	codigoEstado := CodigoHTTP(err)
	mensaje := err.Error()
	// Seguridad: en un error interno el detalle (rutas, nombres de archivo...)
	// solo va al log del servidor, nunca al cliente.
	if codigoEstado == http.StatusInternalServerError {
		log.Printf("error interno: %v", err)
		mensaje = "error interno del servidor"
	}
	// Lo mismo cuando FastAPI no responde: el error de red trae su IP y puerto
	// internos (VLAN 20), que no deben llegar al navegador de nadie.
	if codigoEstado == http.StatusServiceUnavailable {
		log.Printf("servicio de autenticación no disponible: %v", err)
		mensaje = models.ErrServicioNoDisponible.Error()
	}
	EscribirJSON(respuesta, codigoEstado, respuestaError{Error: mensaje})
}

// erroDatos crea un error de "datos inválidos" (400) con un mensaje claro.
func erroDatos(mensaje string) error {
	return fmt.Errorf("%w: %s", models.ErrDatosInvalidos, mensaje)
}

// sprintf es fmt.Sprintf; se nombra aparte para no repetir el import en archivos que solo lo usan aquí.
func sprintf(formato string, valores ...any) string { return fmt.Sprintf(formato, valores...) }
