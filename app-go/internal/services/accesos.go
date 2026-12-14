package services

import (
	"sort"
	"time"

	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
)

// Acceso es una línea de "Quién la vio": qué hizo una persona con una imagen,
// desde qué sede y cuándo fue la última vez.
type Acceso struct {
	Fecha     time.Time `json:"fecha"`
	Usuario   string    `json:"usuario"`
	Sede      string    `json:"sede"`
	Operacion string    `json:"operacion"` // subir, miniatura (la vio), descargar o actualizar
}

// operacionesDeAcceso son las operaciones que cuentan como "tocar" una imagen.
// Listar, estadísticas y demás no se anotan por imagen.
var operacionesDeAcceso = map[string]bool{"subir": true, "miniatura": true, "descargar": true, "actualizar": true}

// AccesosDeImagen resume el registro de actividad para UNA imagen: la última
// vez que cada persona hizo cada operación, de la más reciente a la más antigua.
// Solo cuentan las operaciones que salieron bien; los intentos rechazados no
// son "haberla visto". maximo <= 0 significa sin límite.
func AccesosDeImagen(eventos []models.Evento, idImagen string, maximo int) []Acceso {
	ultimos := make(map[string]Acceso) // clave: persona + operación
	for _, evento := range eventos {
		if evento.Recurso != idImagen || evento.Resultado != "ok" || !operacionesDeAcceso[evento.Operacion] {
			continue
		}
		clave := evento.Usuario + "\x00" + evento.Operacion
		if previo, existe := ultimos[clave]; existe && !evento.Fecha.After(previo.Fecha) {
			continue
		}
		ultimos[clave] = Acceso{Fecha: evento.Fecha, Usuario: evento.Usuario, Sede: evento.Sede, Operacion: evento.Operacion}
	}
	lista := make([]Acceso, 0, len(ultimos))
	for _, acceso := range ultimos {
		lista = append(lista, acceso)
	}
	sort.Slice(lista, func(i, j int) bool { return lista[i].Fecha.After(lista[j].Fecha) })
	if maximo > 0 && len(lista) > maximo {
		lista = lista[:maximo]
	}
	return lista
}
