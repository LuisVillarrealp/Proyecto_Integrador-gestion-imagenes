package handlers

import (
	// net/http: biblioteca estándar para servidores y clientes web.
	// Aquí se usan http.Handler (algo que atiende peticiones) y
	// http.HandlerFunc (convierte una función en un Handler).
	"net/http"
)

// CabecerasSeguras agrega cabeceras de protección a todas las respuestas:
// el navegador no debe adivinar tipos, guardar copias en caché ni cargar
// contenido activo desde esta API.
//
// Es un "middleware": envuelve a otro handler (siguiente). Primero agrega las
// cabeceras y luego deja que el handler real atienda la petición.
func CabecerasSeguras(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(respuesta http.ResponseWriter, peticion *http.Request) {
		cabeceras := respuesta.Header()
		// No adivinar el tipo de contenido (evita que un archivo se ejecute
		// como si fuera otra cosa).
		cabeceras.Set("X-Content-Type-Options", "nosniff")
		// Prohíbe guardar las respuestas en caché: las imágenes son confidenciales.
		cabeceras.Set("Cache-Control", "no-store")
		// No enviar de dónde viene el usuario a otros sitios.
		cabeceras.Set("Referrer-Policy", "no-referrer")
		// Prohíbe cargar scripts, imágenes o marcos desde esta API.
		cabeceras.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		// Le indica al navegador que use siempre HTTPS con este servidor (1 año).
		cabeceras.Set("Strict-Transport-Security", "max-age=31536000")
		// Ahora sí, pasa la petición al handler real.
		siguiente.ServeHTTP(respuesta, peticion)
	})
}
