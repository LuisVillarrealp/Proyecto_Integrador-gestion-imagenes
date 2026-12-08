package handlers

import (
	"net/http"
	"time"

	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/services"
)

// LectorActividad es la parte del registro que sirve para las estadísticas.
// *storage.Actividad la cumple; si el Registrador no la tiene, no hay estadísticas.
type LectorActividad interface {
	Leer() ([]models.Evento, error)
}

// estadisticas atiende GET /estadisticas?desde=AAAA-MM-DD (CU-09).
// Solo el Administrador puede verlas: muestran la actividad de todos los usuarios.
func (api *API) estadisticas(respuesta http.ResponseWriter, peticion *http.Request, usuario models.Usuario) resultado {
	if !usuario.EsAdministrador() {
		return resultado{err: models.ErrNoAutorizado}
	}
	lector, disponible := api.actividad.(LectorActividad)
	if !disponible {
		return resultado{err: erroDatos("el registro de actividad no permite estadísticas")}
	}
	var desde time.Time
	if texto := peticion.URL.Query().Get("desde"); texto != "" {
		fecha, err := parseFecha(texto)
		if err != nil {
			return resultado{err: err}
		}
		desde = fecha
	}
	eventos, err := lector.Leer()
	if err != nil {
		return resultado{err: err}
	}
	EscribirJSON(respuesta, http.StatusOK, services.CalcularEstadisticas(eventos, desde))
	return resultado{}
}
