package handlers

import (
	"context"
	"io"
	"net"
	"net/http"
	"regexp"
	"time"

	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/auth"
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
)

// ServicioAuth es lo que el servidor necesita del servicio de autenticación
// para reenviarle registro, login y gestión de usuarios. Es una interfaz para
// poder probar los handlers con un FastAPI falso (*auth.FastAPI la cumple).
type ServicioAuth interface {
	Llamar(contexto context.Context, metodo, ruta string, cuerpo []byte, token, ipCliente string) (int, []byte, error)
}

// ConAuth activa las rutas /auth/*. Sin llamarla (modo -auth-dev) esas rutas
// no existen. Devuelve la misma API para poder encadenar la llamada.
func (api *API) ConAuth(servicio ServicioAuth) *API {
	api.auth = servicio
	return api
}

// Cuerpo máximo que se acepta en las rutas de auth: son solo unos campos de texto.
const maxCuerpoAuth = 64 << 10

// soloDigitos valida el {id} de la URL antes de reenviarlo: así nadie puede
// colar "../" ni otros caracteres en la ruta que se llama en FastAPI.
var soloDigitos = regexp.MustCompile(`^[0-9]{1,9}$`)

// rutasAuth registra las rutas /auth/*. Go no decide nada de contraseñas ni
// roles: solo reenvía a FastAPI (que sí lo decide) y deja registro de la actividad.
func (api *API) rutasAuth(enrutador *http.ServeMux) {
	if api.auth == nil {
		return
	}
	// Públicas: no hay token todavía.
	enrutador.HandleFunc("POST /auth/registro", api.publico("registro", api.reenviarPublica("/registro")))
	enrutador.HandleFunc("POST /auth/login", api.publico("login", api.reenviarPublica("/login")))
	// Gestión (CU-06): Go valida el token y FastAPI exige que sea Administrador.
	enrutador.HandleFunc("GET /auth/usuarios", api.autenticado("usuarios", api.reenviarAdmin(http.MethodGet, func(*http.Request) (string, bool) { return "/usuarios", true })))
	enrutador.HandleFunc("PATCH /auth/usuarios/{id}", api.autenticado("gestionar-usuario", api.reenviarAdmin(http.MethodPatch, rutaConID("/usuarios/%s"))))
	enrutador.HandleFunc("POST /auth/usuarios/{id}/desbloquear", api.autenticado("desbloquear", api.reenviarAdmin(http.MethodPost, rutaConID("/usuarios/%s/desbloquear"))))
}

// rutaConID arma la ruta de FastAPI con el {id} de la URL, si es válido.
func rutaConID(plantilla string) func(*http.Request) (string, bool) {
	return func(peticion *http.Request) (string, bool) {
		id := peticion.PathValue("id")
		if !soloDigitos.MatchString(id) {
			return "", false
		}
		return sprintf(plantilla, id), true
	}
}

// publico es como "autenticado" pero para rutas que no llevan token (registro y login).
// Registra el evento con usuario "anonimo".
func (api *API) publico(nombreOperacion string, ejecutar func(http.ResponseWriter, *http.Request) resultado) http.HandlerFunc {
	return func(respuesta http.ResponseWriter, peticion *http.Request) {
		inicio := time.Now()
		resultadoOperacion := ejecutar(respuesta, peticion)
		if resultadoOperacion.err != nil && !resultadoOperacion.escrito {
			EscribirError(respuesta, resultadoOperacion.err)
		}
		api.registrar(peticion, models.Usuario{}, nombreOperacion, resultadoOperacion, inicio)
	}
}

// reenviarPublica reenvía el JSON recibido a FastAPI y devuelve su respuesta tal cual.
func (api *API) reenviarPublica(rutaFastAPI string) func(http.ResponseWriter, *http.Request) resultado {
	return func(respuesta http.ResponseWriter, peticion *http.Request) resultado {
		cuerpo, err := leerCuerpoAuth(respuesta, peticion)
		if err != nil {
			return resultado{err: err}
		}
		estado, datos, err := api.auth.Llamar(peticion.Context(), http.MethodPost, rutaFastAPI, cuerpo, "", ipDe(peticion))
		if err != nil {
			return resultado{err: err}
		}
		escribirCrudo(respuesta, estado, datos)
		return resultado{}
	}
}

// reenviarAdmin reenvía una operación de gestión de usuarios, añadiendo el token del usuario.
func (api *API) reenviarAdmin(metodo string, ruta func(*http.Request) (string, bool)) operacion {
	return func(respuesta http.ResponseWriter, peticion *http.Request, usuario models.Usuario) resultado {
		rutaFastAPI, valida := ruta(peticion)
		if !valida {
			return resultado{err: erroDatos("identificador de usuario inválido")}
		}
		var cuerpo []byte
		if metodo == http.MethodPatch {
			leido, err := leerCuerpoAuth(respuesta, peticion)
			if err != nil {
				return resultado{recurso: rutaFastAPI, err: err}
			}
			cuerpo = leido
		}
		// El token ya fue validado por "autenticado"; se reenvía para que FastAPI
		// compruebe el rol de Administrador por su cuenta (doble control).
		token, _ := auth.TokenDeCabecera(peticion.Header.Get("Authorization"))
		estado, datos, err := api.auth.Llamar(peticion.Context(), metodo, rutaFastAPI, cuerpo, token, ipDe(peticion))
		if err != nil {
			return resultado{recurso: rutaFastAPI, err: err}
		}
		escribirCrudo(respuesta, estado, datos)
		return resultado{recurso: rutaFastAPI}
	}
}

// leerCuerpoAuth lee el cuerpo con un tope de tamaño.
func leerCuerpoAuth(respuesta http.ResponseWriter, peticion *http.Request) ([]byte, error) {
	cuerpo, err := io.ReadAll(http.MaxBytesReader(respuesta, peticion.Body, maxCuerpoAuth))
	if err != nil || len(cuerpo) == 0 {
		return nil, erroDatos("cuerpo JSON ausente o demasiado grande")
	}
	return cuerpo, nil
}

// escribirCrudo devuelve al cliente el JSON de FastAPI sin reinterpretarlo.
func escribirCrudo(respuesta http.ResponseWriter, estado int, datos []byte) {
	respuesta.Header().Set("Content-Type", "application/json; charset=utf-8")
	respuesta.WriteHeader(estado)
	_, _ = respuesta.Write(datos)
}

// ipDe devuelve la IP de quien se conectó (sin puerto). Se toma de la conexión
// real y NUNCA de una cabecera enviada por el cliente, que podría falsificarse.
func ipDe(peticion *http.Request) string {
	host, _, err := net.SplitHostPort(peticion.RemoteAddr)
	if err != nil {
		return ""
	}
	return host
}
