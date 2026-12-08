package models

import (
	// time: fechas y horas. Aquí se usa time.Time para guardar el momento
	// exacto en que ocurrió cada operación.
	"time"
)

// Evento es una línea del registro de actividad (RF-SW-09): quién hizo qué,
// desde qué sede, con qué resultado y cuánto tardó.
//
// Cada operación del servidor (subir, listar, descargar...) genera un Evento
// que se guarda en data/actividad.jsonl, incluso si fue rechazada. De ahí
// saldrán las estadísticas (CU-09).
//
// Las etiquetas `json:"..."` le dicen al paquete encoding/json cómo se llama
// cada campo en el archivo. "omitempty" significa: si el campo está vacío,
// no lo escribas.
type Evento struct {
	Fecha     time.Time `json:"fecha"`
	Usuario   string    `json:"usuario"`   // ID del usuario, o "anonimo" si no se autenticó
	Sede      string    `json:"sede"`      // sede de origen, informada por el cliente
	Operacion string    `json:"operacion"` // subir, listar, descargar, actualizar, eliminar
	Recurso   string    `json:"recurso,omitempty"`
	// Campana permite las estadísticas por campaña (RF-EST). Vacía si la operación no aplica.
	Campana    string  `json:"campana,omitempty"`
	Resultado  string  `json:"resultado"` // ok, denegado o error
	Detalle    string  `json:"detalle,omitempty"`
	Tamano     int64   `json:"tamano,omitempty"` // bytes del archivo, si aplica
	DuracionMs float64 `json:"duracion_ms"`
}
