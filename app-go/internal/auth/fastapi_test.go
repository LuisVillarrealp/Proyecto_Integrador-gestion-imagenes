package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
)

// fastapiFalso imita al servicio real: /verificar acepta un solo token.
func fastapiFalso(t *testing.T) *httptest.Server {
	t.Helper()
	enrutador := http.NewServeMux()
	enrutador.HandleFunc("POST /verificar", func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Authorization") {
		case "Bearer token-bueno":
			json.NewEncoder(w).Encode(map[string]any{"id": "7", "nombre": "Ana", "rol": "Empleado", "campanas": []string{"Redes"}})
		case "Bearer token-rol-raro":
			json.NewEncoder(w).Encode(map[string]any{"id": "8", "nombre": "X", "rol": "Superusuario", "campanas": []string{}})
		case "Bearer token-roto":
			w.Write([]byte("no es json"))
		default:
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"detail":"token inválido o expirado"}`))
		}
	})
	enrutador.HandleFunc("GET /caido", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) })
	enrutador.HandleFunc("POST /validacion", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(422)
		w.Write([]byte(`{"detail":[{"loc":["body","correo"],"msg":"x"}]}`))
	})
	enrutador.HandleFunc("GET /redir", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://otro.invalid/", http.StatusFound)
	})
	enrutador.HandleFunc("GET /lento", func(w http.ResponseWriter, r *http.Request) { time.Sleep(300 * time.Millisecond) })
	servidor := httptest.NewTLSServer(enrutador)
	t.Cleanup(servidor.Close)
	return servidor
}

// clienteHacia crea un FastAPI que confía en el certificado del servidor falso.
func clienteHacia(t *testing.T, servidor *httptest.Server) *FastAPI {
	t.Helper()
	rutaCA := filepath.Join(t.TempDir(), "ca.pem")
	pem := certificadoPEM(servidor)
	if err := os.WriteFile(rutaCA, pem, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := NuevoFastAPI(servidor.URL, rutaCA)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestFastAPIValidar(t *testing.T) {
	f := clienteHacia(t, fastapiFalso(t))

	usuario, err := f.Validar("token-bueno")
	if err != nil || usuario.ID() != "7" || usuario.Rol() != models.RolEmpleado || !usuario.TieneCampana("redes") {
		t.Fatalf("usuario = %+v, err = %v", usuario, err)
	}
	if _, err := f.Validar("cualquiera"); !errors.Is(err, models.ErrNoAutenticado) {
		t.Errorf("token desconocido: err = %v, quería ErrNoAutenticado", err)
	}
	// Respuestas incoherentes de FastAPI: NO se deja pasar a nadie.
	for _, token := range []string{"token-rol-raro", "token-roto"} {
		if _, err := f.Validar(token); !errors.Is(err, models.ErrServicioNoDisponible) {
			t.Errorf("%s: err = %v, quería ErrServicioNoDisponible", token, err)
		}
	}
}

func TestFastAPICaidoDaServicioNoDisponible(t *testing.T) {
	servidor := fastapiFalso(t)
	f := clienteHacia(t, servidor)
	servidor.Close() // se "cae" el servicio de autenticación

	if _, err := f.Validar("token-bueno"); !errors.Is(err, models.ErrServicioNoDisponible) {
		t.Fatalf("err = %v, quería ErrServicioNoDisponible", err)
	}
	// Y nunca se confunde una caída con un token inválido.
	if _, err := f.Validar("token-bueno"); errors.Is(err, models.ErrNoAutenticado) {
		t.Fatal("una caída no debe tratarse como token inválido")
	}
}

func TestFastAPILlamarTraduceErrores(t *testing.T) {
	f := clienteHacia(t, fastapiFalso(t))
	contexto := context.Background()

	if _, _, err := f.Llamar(contexto, http.MethodGet, "/caido", nil, "", ""); !errors.Is(err, models.ErrServicioNoDisponible) {
		t.Errorf("5xx: err = %v", err)
	}
	_, _, err := f.Llamar(contexto, http.MethodPost, "/validacion", []byte(`{}`), "", "")
	var rechazo *ErrorRemoto
	if !errors.As(err, &rechazo) || rechazo.Estado != 422 || !errors.Is(err, models.ErrDatosInvalidos) {
		t.Errorf("422: err = %v", err)
	}
	if _, _, err := f.Llamar(contexto, http.MethodGet, "/redir", nil, "token-bueno", ""); !errors.Is(err, models.ErrServicioNoDisponible) {
		t.Errorf("una redirección no debe seguirse: err = %v", err)
	}
}

func TestFastAPITiempoAgotado(t *testing.T) {
	f := clienteHacia(t, fastapiFalso(t))
	contexto, cancelar := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancelar()
	if _, _, err := f.Llamar(contexto, http.MethodGet, "/lento", nil, "", ""); !errors.Is(err, models.ErrServicioNoDisponible) {
		t.Fatalf("err = %v, quería ErrServicioNoDisponible", err)
	}
}

func TestFastAPICertificadoNoConfiableSeRechaza(t *testing.T) {
	servidor := fastapiFalso(t)
	f, err := NuevoFastAPI(servidor.URL, "") // sin la CA del servidor falso
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Validar("token-bueno"); !errors.Is(err, models.ErrServicioNoDisponible) {
		t.Fatalf("un certificado desconocido debe rechazarse: err = %v", err)
	}
}

func TestNuevoFastAPIValidaLaURL(t *testing.T) {
	casos := map[string]bool{ // URL -> debe ser aceptada
		"https://10.10.0.51:9443": true,
		"http://127.0.0.1:9000":   true, // http solo en loopback
		"http://localhost:9000":   true,
		"http://10.10.0.51:9000":  false,
		"ftp://10.10.0.51":        false,
		"10.10.0.51:9443":         false,
		"":                        false,
	}
	for url, aceptada := range casos {
		_, err := NuevoFastAPI(url, "")
		if (err == nil) != aceptada {
			t.Errorf("NuevoFastAPI(%q): err = %v, aceptada esperada = %v", url, err, aceptada)
		}
	}
	if _, err := NuevoFastAPI("https://10.10.0.51:9443", "/no/existe.pem"); err == nil {
		t.Error("una CA inexistente debe dar error")
	}
}
