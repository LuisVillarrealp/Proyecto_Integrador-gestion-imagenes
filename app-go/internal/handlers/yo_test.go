package handlers

import (
	"encoding/json"
	"net/http"
	"testing"
)

// GET /yo devuelve los datos del dueño del token, con la lista de campañas
// siempre presente (nunca null), y exige token como el resto de rutas.
func TestYoDevuelveElUsuarioDelToken(t *testing.T) {
	entornoDePrueba := nuevoEntorno(t)

	respuesta := entornoDePrueba.peticion(http.MethodGet, "/yo", "t-autor", "", nil)
	if respuesta.Code != http.StatusOK {
		t.Fatalf("GET /yo con token válido: código %d, se esperaba 200", respuesta.Code)
	}
	var datos struct {
		ID       string   `json:"id"`
		Nombre   string   `json:"nombre"`
		Rol      string   `json:"rol"`
		Campanas []string `json:"campanas"`
	}
	if err := json.Unmarshal(respuesta.Body.Bytes(), &datos); err != nil {
		t.Fatalf("respuesta no es JSON válido: %v", err)
	}
	if datos.ID != "u2" || datos.Nombre != "Autor" || datos.Rol != "Empleado" {
		t.Errorf("datos inesperados: %+v", datos)
	}
	if len(datos.Campanas) != 1 || datos.Campanas[0] != "Eliminatorias" {
		t.Errorf("campañas inesperadas: %v", datos.Campanas)
	}
}

func TestYoDelAdministradorTraListaVaciaYNoNull(t *testing.T) {
	entornoDePrueba := nuevoEntorno(t)
	respuesta := entornoDePrueba.peticion(http.MethodGet, "/yo", "t-admin", "", nil)
	if respuesta.Code != http.StatusOK {
		t.Fatalf("código %d, se esperaba 200", respuesta.Code)
	}
	var datos map[string]any
	if err := json.Unmarshal(respuesta.Body.Bytes(), &datos); err != nil {
		t.Fatal(err)
	}
	campanas, existe := datos["campanas"].([]any)
	if !existe || len(campanas) != 0 {
		t.Errorf("campanas debe ser una lista vacía, llegó %#v", datos["campanas"])
	}
}

func TestYoSinTokenEsRechazado(t *testing.T) {
	entornoDePrueba := nuevoEntorno(t)
	for _, token := range []string{"", "token-inventado"} {
		respuesta := entornoDePrueba.peticion(http.MethodGet, "/yo", token, "", nil)
		if respuesta.Code != http.StatusUnauthorized {
			t.Errorf("GET /yo con token %q: código %d, se esperaba 401", token, respuesta.Code)
		}
	}
}
