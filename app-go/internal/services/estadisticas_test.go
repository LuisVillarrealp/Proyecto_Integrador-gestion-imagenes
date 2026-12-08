package services

import (
	"testing"
	"time"

	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
)

func TestCalcularEstadisticas(t *testing.T) {
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	eventos := []models.Evento{
		{Fecha: base, Usuario: "u1", Sede: "sede-a", Operacion: "subir", Campana: "Redes", Resultado: "ok", Tamano: 2000, DuracionMs: 100},
		{Fecha: base, Usuario: "u1", Sede: "sede-a", Operacion: "subir", Campana: "Redes", Resultado: "ok", Tamano: 1000, DuracionMs: 300},
		{Fecha: base, Usuario: "u2", Sede: "sede-b", Operacion: "descargar", Campana: "Camiseta", Resultado: "ok", Tamano: 500, DuracionMs: 50},
		{Fecha: base, Usuario: "u2", Sede: "sede-b", Operacion: "descargar", Campana: "Camiseta", Resultado: "denegado"},
		{Fecha: base, Usuario: "anonimo", Sede: "sede-b", Operacion: "login", Resultado: "denegado"},
		{Fecha: base.AddDate(0, 0, -30), Usuario: "u9", Sede: "sede-a", Operacion: "subir", Resultado: "ok", Tamano: 99, DuracionMs: 1},
	}
	r := CalcularEstadisticas(eventos, base.AddDate(0, 0, -1))

	if r.TotalEventos != 5 { // el evento de hace 30 días queda fuera
		t.Errorf("TotalEventos = %d", r.TotalEventos)
	}
	if r.PorOperacion["subir"] != 2 || r.PorSede["sede-b"] != 3 || r.PorCampana["Redes"] != 2 || r.PorUsuario["u2"] != 2 {
		t.Errorf("conteos = %+v", r)
	}
	if r.PorCampana[""] != 0 {
		t.Error("los eventos sin campaña no deben contarse como campaña vacía")
	}
	if r.IntentosDenegados != 2 || r.PorResultado["ok"] != 3 {
		t.Errorf("resultados = %+v", r.PorResultado)
	}
	if r.BytesSubidos != 3000 || r.BytesBajados != 500 {
		t.Errorf("bytes = %d / %d", r.BytesSubidos, r.BytesBajados)
	}
	subir := r.Tiempos["subir"]
	if subir.Cantidad != 2 || subir.DuracionMediaMs != 200 || subir.DuracionMaxMs != 300 || subir.DuracionP95Ms != 300 {
		t.Errorf("tiempos subir = %+v", subir)
	}
	if r.Tiempos["descargar"].Cantidad != 1 { // la denegada no cuenta en los tiempos
		t.Errorf("tiempos descargar = %+v", r.Tiempos["descargar"])
	}
}

func TestCalcularEstadisticasSinEventos(t *testing.T) {
	r := CalcularEstadisticas(nil, time.Time{})
	if r.TotalEventos != 0 || len(r.Tiempos) != 0 || r.PorOperacion == nil {
		t.Errorf("r = %+v", r)
	}
}

func TestPercentil95(t *testing.T) {
	duraciones := make([]float64, 100)
	for i := range duraciones {
		duraciones[i] = float64(i + 1)
	}
	if p95 := resumirDuraciones(duraciones).DuracionP95Ms; p95 != 95 {
		t.Errorf("p95 = %v, quería 95", p95)
	}
}
