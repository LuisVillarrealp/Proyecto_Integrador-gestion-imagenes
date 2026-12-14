package handlers

import (
	"net/http"

	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/services"
)

// maximoDeAccesos es cuántas líneas devuelve "Quién la vio".
const maximoDeAccesos = 12

// accesos atiende GET /imagenes/{id}/accesos: quién vio, descargó o editó esa
// imagen y desde qué sede. Lo pueden pedir el Administrador y la persona que
// subió la imagen; cualquier otra persona recibe 403, porque el registro
// muestra la actividad de otros usuarios.
//
// La imagen se busca entre las que la persona puede ver: si no la puede ver,
// responde 404 igual que si no existiera.
func (api *API) accesos(respuesta http.ResponseWriter, peticion *http.Request, usuario models.Usuario) resultado {
	id := peticion.PathValue("id")
	lector, disponible := api.actividad.(LectorActividad)
	if !disponible {
		return resultado{recurso: id, err: erroDatos("el registro de actividad no permite consultar accesos")}
	}
	var encontrada *models.Imagen
	for _, candidata := range api.servicio.Listar(usuario, models.Filtro{}) {
		if candidata.ID() == id {
			copia := candidata
			encontrada = &copia
			break
		}
	}
	if encontrada == nil {
		return resultado{recurso: id, err: models.ErrNoEncontrado}
	}
	if !usuario.EsAdministrador() && encontrada.Autor() != usuario.ID() {
		return resultado{recurso: id, campana: encontrada.Campana(), err: models.ErrNoAutorizado}
	}
	eventos, err := lector.Leer()
	if err != nil {
		return resultado{recurso: id, err: err}
	}
	EscribirJSON(respuesta, http.StatusOK, services.AccesosDeImagen(eventos, id, maximoDeAccesos))
	return resultado{recurso: id, campana: encontrada.Campana()}
}
