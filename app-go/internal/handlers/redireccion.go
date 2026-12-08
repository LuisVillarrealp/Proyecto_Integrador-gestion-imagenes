package handlers

import (
	// net/http: se usan http.Handler, http.HandlerFunc, http.Redirect, las
	// constantes de métodos (MethodGet, MethodHead) y de estado
	// (StatusUpgradeRequired = 426, StatusPermanentRedirect = 308).
	"net/http"
)

// RedirigirAHTTPS atiende el puerto HTTP (RF-SEC-07, PS-07): una petición GET
// o HEAD se redirige al mismo recurso por HTTPS. Cualquier otro método se
// rechaza SIN procesar: redirigir un POST ya enviado habría expuesto el
// cuerpo y el token en claro. El destino sale de la configuración
// (hostPublico), nunca de la cabecera Host, para evitar redirecciones abiertas.
//
// Se activa con la opción -redirect del servidor.
func RedirigirAHTTPS(hostPublico string) http.Handler {
	return http.HandlerFunc(func(respuesta http.ResponseWriter, peticion *http.Request) {
		// Solo GET y HEAD (consultas) se redirigen. Un POST o DELETE por HTTP
		// ya mandó sus datos sin cifrar, así que se rechaza con 426.
		if peticion.Method != http.MethodGet && peticion.Method != http.MethodHead {
			EscribirJSON(respuesta, http.StatusUpgradeRequired, map[string]string{"error": "use HTTPS"})
			return
		}
		// 308 = redirección permanente: el navegador repite lo mismo por HTTPS.
		http.Redirect(respuesta, peticion, "https://"+hostPublico+peticion.URL.RequestURI(), http.StatusPermanentRedirect)
	})
}
