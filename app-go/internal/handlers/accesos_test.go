package handlers

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/services"
)

// registroLegible es un registro de prueba que además sabe leer lo que anotó,
// como hace el archivo real de actividad.
type registroLegible struct{ *registroFalso }

func (r registroLegible) Leer() ([]models.Evento, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]models.Evento(nil), r.eventos...), nil
}

func TestAccesosDeUnaImagen(t *testing.T) {
	e := nuevoEntornoCon(t, func(r *registroFalso) Registrador { return registroLegible{r} })
	rec := subir(t, e, "t-autor", "foto.png", pngDePrueba(t), "publica")
	if rec.Code != http.StatusCreated {
		t.Fatalf("subir: %d %s", rec.Code, rec.Body)
	}
	var creada models.Imagen
	if err := json.Unmarshal(rec.Body.Bytes(), &creada); err != nil {
		t.Fatal(err)
	}
	// El administrador mira la miniatura: debe aparecer como "miniatura".
	if rec := e.peticion(http.MethodGet, "/imagenes/"+creada.ID()+"/miniatura", "t-admin", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("miniatura: %d", rec.Code)
	}
	ruta := "/imagenes/" + creada.ID() + "/accesos"

	if rec := e.peticion(http.MethodGet, ruta, "", "", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("sin token: %d", rec.Code)
	}
	// Alguien de la misma campaña ve la imagen, pero no la subió ni es administrador: 403.
	if rec := e.peticion(http.MethodGet, ruta, "t-companero", "", nil); rec.Code != http.StatusForbidden {
		t.Errorf("compañero: %d", rec.Code)
	}
	// Alguien de otra campaña ni siquiera puede ver la imagen: se responde como si no existiera.
	if rec := e.peticion(http.MethodGet, ruta, "t-otro", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("otra campaña: %d", rec.Code)
	}
	if rec := e.peticion(http.MethodGet, "/imagenes/no-existe/accesos", "t-admin", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("inexistente: %d", rec.Code)
	}
	for _, token := range []string{"t-autor", "t-admin"} {
		rec := e.peticion(http.MethodGet, ruta, token, "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", token, rec.Code, rec.Body)
		}
		var accesos []services.Acceso
		if err := json.Unmarshal(rec.Body.Bytes(), &accesos); err != nil {
			t.Fatal(err)
		}
		vistas := map[string]string{}
		for _, acceso := range accesos {
			vistas[acceso.Operacion] = acceso.Usuario
			if acceso.Sede != "sede-a" {
				t.Errorf("la sede no se registró: %+v", acceso)
			}
		}
		if vistas["subir"] != "u2" || vistas["miniatura"] != "u1" {
			t.Errorf("%s: accesos inesperados: %+v", token, accesos)
		}
	}
}

func TestAccesosSinRegistroLegibleDaError(t *testing.T) {
	e := nuevoEntorno(t) // el registrador de prueba común no sabe leer
	rec := subir(t, e, "t-autor", "foto.png", pngDePrueba(t), "publica")
	var creada models.Imagen
	if err := json.Unmarshal(rec.Body.Bytes(), &creada); err != nil {
		t.Fatal(err)
	}
	if rec := e.peticion(http.MethodGet, "/imagenes/"+creada.ID()+"/accesos", "t-admin", "", nil); rec.Code != http.StatusBadRequest {
		t.Errorf("esperaba 400, obtuve %d", rec.Code)
	}
}
