package handlers

import (
	"net/http"

	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
)

// respuestaYo es el cuerpo de GET /yo: quién es el dueño del token, tal como lo
// ve el servidor en este momento.
type respuestaYo struct {
	ID       string     `json:"id"`
	Nombre   string     `json:"nombre"`
	Rol      models.Rol `json:"rol"`
	Campanas []string   `json:"campanas"`
}

// yo atiende GET /yo. Sirve para que la interfaz web sepa a quién mostrarle
// qué (por ejemplo, el menú de administración) sin tener que abrir el token.
//
// Es solo informativo: aunque alguien cambiara lo que muestra la pantalla, cada
// ruta del servidor vuelve a comprobar el rol y la campaña por su cuenta.
func (api *API) yo(respuesta http.ResponseWriter, peticion *http.Request, usuario models.Usuario) resultado {
	campanas := usuario.Campanas()
	if campanas == nil {
		// Un JSON "null" obligaría al navegador a revisar cada vez; una lista vacía no.
		campanas = []string{}
	}
	EscribirJSON(respuesta, http.StatusOK, respuestaYo{
		ID: usuario.ID(), Nombre: usuario.Nombre(), Rol: usuario.Rol(), Campanas: campanas,
	})
	return resultado{}
}
