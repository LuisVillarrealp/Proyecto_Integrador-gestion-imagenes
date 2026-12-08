package services

import (
	"math"
	"slices"
	"time"

	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
)

// ResumenOperacion resume los tiempos de una clase de operación (subir, descargar...).
type ResumenOperacion struct {
	Cantidad        int     `json:"cantidad"`
	DuracionMediaMs float64 `json:"duracion_media_ms"`
	DuracionP95Ms   float64 `json:"duracion_p95_ms"` // el 95 % de las operaciones tardó esto o menos
	DuracionMaxMs   float64 `json:"duracion_max_ms"`
}

// Estadisticas es el resultado de procesar el registro de actividad (RF-EST, CU-09).
// Se calcula a partir de los eventos; no guarda nada propio.
type Estadisticas struct {
	TotalEventos      int                         `json:"total_eventos"`
	PorOperacion      map[string]int              `json:"por_operacion"`
	PorResultado      map[string]int              `json:"por_resultado"` // ok, denegado, error
	PorSede           map[string]int              `json:"por_sede"`
	PorCampana        map[string]int              `json:"por_campana"`
	PorUsuario        map[string]int              `json:"por_usuario"`
	BytesSubidos      int64                       `json:"bytes_subidos"`
	BytesBajados      int64                       `json:"bytes_bajados"`
	Tiempos           map[string]ResumenOperacion `json:"tiempos"` // solo operaciones con archivo
	IntentosDenegados int                         `json:"intentos_denegados"`
}

// CalcularEstadisticas recorre los eventos desde la fecha indicada (cero = todos)
// y cuenta por operación, resultado, sede, campaña y usuario, y mide tiempos.
func CalcularEstadisticas(eventos []models.Evento, desde time.Time) Estadisticas {
	resumen := Estadisticas{
		PorOperacion: map[string]int{}, PorResultado: map[string]int{},
		PorSede: map[string]int{}, PorCampana: map[string]int{}, PorUsuario: map[string]int{},
		Tiempos: map[string]ResumenOperacion{},
	}
	duraciones := map[string][]float64{} // operación -> duraciones de las que salieron bien

	for _, evento := range eventos {
		if !desde.IsZero() && evento.Fecha.Before(desde) {
			continue
		}
		resumen.TotalEventos++
		resumen.PorOperacion[evento.Operacion]++
		resumen.PorResultado[evento.Resultado]++
		resumen.PorSede[evento.Sede]++
		resumen.PorUsuario[evento.Usuario]++
		if evento.Campana != "" {
			resumen.PorCampana[evento.Campana]++
		}
		if evento.Resultado == "denegado" {
			resumen.IntentosDenegados++
		}
		if evento.Resultado != "ok" {
			continue // los tiempos y bytes solo cuentan las operaciones exitosas
		}
		switch evento.Operacion {
		case "subir":
			resumen.BytesSubidos += evento.Tamano
			duraciones["subir"] = append(duraciones["subir"], evento.DuracionMs)
		case "descargar":
			resumen.BytesBajados += evento.Tamano
			duraciones["descargar"] = append(duraciones["descargar"], evento.DuracionMs)
		}
	}
	for operacion, lista := range duraciones {
		resumen.Tiempos[operacion] = resumirDuraciones(lista)
	}
	return resumen
}

// resumirDuraciones calcula media, percentil 95 y máximo de una lista no vacía.
func resumirDuraciones(duraciones []float64) ResumenOperacion {
	slices.Sort(duraciones)
	suma := 0.0
	for _, d := range duraciones {
		suma += d
	}
	// Percentil 95 por el método del "rango más cercano".
	posicion := int(math.Ceil(0.95*float64(len(duraciones)))) - 1
	return ResumenOperacion{
		Cantidad:        len(duraciones),
		DuracionMediaMs: redondear(suma / float64(len(duraciones))),
		DuracionP95Ms:   redondear(duraciones[posicion]),
		DuracionMaxMs:   redondear(duraciones[len(duraciones)-1]),
	}
}

// redondear deja 2 decimales.
func redondear(valor float64) float64 { return math.Round(valor*100) / 100 }
