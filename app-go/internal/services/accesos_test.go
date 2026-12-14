package services

import (
	"testing"
	"time"

	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
)

func TestAccesosDeImagenResumePorPersonaYOperacion(t *testing.T) {
	base := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	en := func(minutos int) time.Time { return base.Add(time.Duration(minutos) * time.Minute) }
	eventos := []models.Evento{
		{Fecha: en(0), Usuario: "u2", Sede: "Sede A", Operacion: "subir", Recurso: "img1", Resultado: "ok"},
		{Fecha: en(5), Usuario: "u3", Sede: "Sede B", Operacion: "miniatura", Recurso: "img1", Resultado: "ok"},
		{Fecha: en(9), Usuario: "u3", Sede: "Sede B", Operacion: "miniatura", Recurso: "img1", Resultado: "ok"}, // repetida: queda la última
		{Fecha: en(12), Usuario: "u3", Sede: "Sede B", Operacion: "descargar", Recurso: "img1", Resultado: "ok"},
		{Fecha: en(13), Usuario: "u4", Sede: "Sede A", Operacion: "descargar", Recurso: "img1", Resultado: "denegado"}, // rechazada: no cuenta
		{Fecha: en(14), Usuario: "u5", Sede: "Sede A", Operacion: "listar", Recurso: "img1", Resultado: "ok"},          // no cuenta
		{Fecha: en(15), Usuario: "u2", Sede: "Sede A", Operacion: "miniatura", Recurso: "otra", Resultado: "ok"},       // otra imagen
	}
	accesos := AccesosDeImagen(eventos, "img1", 0)
	if len(accesos) != 3 {
		t.Fatalf("esperaba 3 accesos, obtuve %d: %+v", len(accesos), accesos)
	}
	if accesos[0].Operacion != "descargar" || accesos[0].Usuario != "u3" {
		t.Errorf("el más reciente debía ser la descarga de u3: %+v", accesos[0])
	}
	if !accesos[1].Fecha.Equal(en(9)) || accesos[1].Operacion != "miniatura" {
		t.Errorf("de las vistas repetidas debía quedar la última: %+v", accesos[1])
	}
	if accesos[2].Operacion != "subir" {
		t.Errorf("el último debía ser la subida: %+v", accesos[2])
	}
	if recortados := AccesosDeImagen(eventos, "img1", 2); len(recortados) != 2 {
		t.Errorf("el máximo no se respetó: %d", len(recortados))
	}
	if vacios := AccesosDeImagen(eventos, "no-existe", 10); len(vacios) != 0 {
		t.Errorf("una imagen sin actividad no debe tener accesos: %+v", vacios)
	}
}
