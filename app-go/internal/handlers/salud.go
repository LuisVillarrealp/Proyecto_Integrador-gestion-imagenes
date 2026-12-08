package handlers

import (
	// net/http: se usa http.HandlerFunc y http.StatusOK (200).
	"net/http"
)

// RespuestaSalud es el cuerpo de GET /salud. No revela datos del sistema
// (ni cantidad de imágenes ni versiones): solo indica que el servidor responde.
type RespuestaSalud struct {
	Estado string `json:"estado"`
}

// Salud responde GET /salud sin exigir token. Sirve para comprobar que el
// servidor está vivo, para el comando "ping" y para verificar en el navegador
// que el certificado TLS es válido (PS-07).
//
// Responde {"estado":"ok"} con código 200. Se registra aparte, sin pasar por
// el envoltorio "autenticado", por eso no pide token.
func Salud() http.HandlerFunc {
	return func(respuesta http.ResponseWriter, peticion *http.Request) {
		EscribirJSON(respuesta, http.StatusOK, RespuestaSalud{Estado: "ok"})
	}
}
