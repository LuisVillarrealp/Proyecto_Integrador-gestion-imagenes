package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/auth"
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
)

// authFalso registra lo que el servidor le reenvía y responde con lo configurado.
type authFalso struct {
	llamadas []llamadaAuth
	estado   int
	cuerpo   string
	err      error
}

type llamadaAuth struct{ metodo, ruta, cuerpo, token, ip string }

func (a *authFalso) Llamar(_ context.Context, metodo, ruta string, cuerpo []byte, token, ip string) (int, []byte, error) {
	a.llamadas = append(a.llamadas, llamadaAuth{metodo, ruta, string(cuerpo), token, ip})
	if a.err != nil {
		return 0, nil, a.err
	}
	return a.estado, []byte(a.cuerpo), nil
}

func entornoConAuth(t *testing.T, falso *authFalso) *entorno {
	t.Helper()
	e := nuevoEntorno(t)
	// Se arma un mux nuevo con las mismas piezas pero con la integración activa.
	mux := http.NewServeMux()
	api := NuevaAPI(nil, autFalso{
		"t-admin": usuarioDePrueba("u1", "Admin", models.RolAdministrador),
		"t-autor": usuarioDePrueba("u2", "Autor", models.RolEmpleado, "Eliminatorias"),
	}, e.registro).ConAuth(falso)
	api.Rutas(mux)
	e.mux = mux
	return e
}

func TestLoginSeReenviaConLaIPRealYSinToken(t *testing.T) {
	falso := &authFalso{estado: 200, cuerpo: `{"token":"jwt-falso","tipo":"Bearer","expira_en":1800}`}
	e := entornoConAuth(t, falso)

	req := httptest.NewRequest("POST", "/auth/login", strings.NewReader(`{"correo":"a@b.ec","contrasena":"x"}`))
	req.RemoteAddr = "10.10.1.25:51000"
	req.Header.Set("X-Cliente-IP", "1.2.3.4") // un cliente NO puede falsificar su IP
	grabadora := httptest.NewRecorder()
	e.mux.ServeHTTP(grabadora, req)

	if grabadora.Code != 200 || !strings.Contains(grabadora.Body.String(), "jwt-falso") {
		t.Fatalf("respuesta = %d %s", grabadora.Code, grabadora.Body)
	}
	if len(falso.llamadas) != 1 {
		t.Fatalf("llamadas = %d", len(falso.llamadas))
	}
	llamada := falso.llamadas[0]
	if llamada.ruta != "/login" || llamada.ip != "10.10.1.25" || llamada.token != "" {
		t.Errorf("llamada = %+v", llamada)
	}
}

func TestErroresDeFastAPISeTraducenAlCodigoCorrecto(t *testing.T) {
	casos := []struct {
		nombre string
		err    error
		codigo int
	}{
		{"credenciales", &auth.ErrorRemoto{Estado: 401, Detalle: "credenciales inválidas o cuenta no disponible"}, 401},
		{"duplicado", &auth.ErrorRemoto{Estado: 409, Detalle: "ese correo ya está registrado"}, 409},
		{"validación", &auth.ErrorRemoto{Estado: 422, Detalle: "datos inválidos"}, 400},
		{"caído", models.ErrServicioNoDisponible, 503},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			e := entornoConAuth(t, &authFalso{err: caso.err})
			grabadora := e.peticion("POST", "/auth/registro", "", "application/json", strings.NewReader(`{"a":1}`))
			if grabadora.Code != caso.codigo {
				t.Errorf("código = %d, quería %d (%s)", grabadora.Code, caso.codigo, grabadora.Body)
			}
		})
	}
}

func TestRutasAdminExigenTokenValidoYReenvianElToken(t *testing.T) {
	falso := &authFalso{estado: 200, cuerpo: `[]`}
	e := entornoConAuth(t, falso)

	if r := e.peticion("GET", "/auth/usuarios", "", "", nil); r.Code != 401 {
		t.Errorf("sin token: %d", r.Code)
	}
	if r := e.peticion("GET", "/auth/usuarios", "inventado", "", nil); r.Code != 401 {
		t.Errorf("token inválido: %d", r.Code)
	}
	if len(falso.llamadas) != 0 {
		t.Fatal("sin token válido no debe llamarse a FastAPI")
	}
	if r := e.peticion("GET", "/auth/usuarios", "t-admin", "", nil); r.Code != 200 {
		t.Errorf("admin: %d", r.Code)
	}
	if got := falso.llamadas[0]; got.token != "t-admin" || got.ruta != "/usuarios" {
		t.Errorf("llamada = %+v", got)
	}
}

func TestIDDeUsuarioInvalidoNoSeReenvia(t *testing.T) {
	falso := &authFalso{estado: 200, cuerpo: `{}`}
	e := entornoConAuth(t, falso)
	for _, id := range []string{"abc", "1%2F..%2Fauditoria", "1;2", "12345678901"} {
		r := e.peticion("PATCH", "/auth/usuarios/"+id, "t-admin", "application/json", strings.NewReader(`{"estado":"activa"}`))
		if r.Code != 400 && r.Code != 404 {
			t.Errorf("id %q: código %d", id, r.Code)
		}
	}
	if len(falso.llamadas) != 0 {
		t.Errorf("no debía reenviarse nada, pero hubo %d llamadas", len(falso.llamadas))
	}
	if r := e.peticion("PATCH", "/auth/usuarios/5", "t-admin", "application/json", strings.NewReader(`{"estado":"activa"}`)); r.Code != 200 {
		t.Errorf("id válido: %d", r.Code)
	}
	if falso.llamadas[0].ruta != "/usuarios/5" || falso.llamadas[0].metodo != "PATCH" {
		t.Errorf("llamada = %+v", falso.llamadas[0])
	}
}

func TestCuerpoVacioODemasiadoGrandeSeRechaza(t *testing.T) {
	e := entornoConAuth(t, &authFalso{estado: 200, cuerpo: `{}`})
	if r := e.peticion("POST", "/auth/login", "", "application/json", strings.NewReader("")); r.Code != 400 {
		t.Errorf("vacío: %d", r.Code)
	}
	grande := strings.NewReader(`{"x":"` + strings.Repeat("a", maxCuerpoAuth+10) + `"}`)
	if r := e.peticion("POST", "/auth/login", "", "application/json", grande); r.Code != 400 {
		t.Errorf("grande: %d", r.Code)
	}
}

func TestSinConAuthLasRutasNoExisten(t *testing.T) {
	e := nuevoEntorno(t) // modo -auth-dev: sin integración
	if r := e.peticion("POST", "/auth/login", "", "application/json", strings.NewReader(`{}`)); r.Code != 404 {
		t.Errorf("código = %d, quería 404", r.Code)
	}
}

func TestLoginQuedaRegistradoComoAnonimoSinSecretos(t *testing.T) {
	falso := &authFalso{err: &auth.ErrorRemoto{Estado: 401, Detalle: "credenciales inválidas o cuenta no disponible"}}
	e := entornoConAuth(t, falso)
	e.peticion("POST", "/auth/login", "", "application/json", strings.NewReader(`{"correo":"a@b.ec","contrasena":"super-secreta"}`))

	if len(e.registro.eventos) != 1 {
		t.Fatalf("eventos = %d", len(e.registro.eventos))
	}
	evento := e.registro.eventos[0]
	volcado, _ := json.Marshal(evento)
	if evento.Operacion != "login" || evento.Usuario != "anonimo" || evento.Resultado != "denegado" {
		t.Errorf("evento = %+v", evento)
	}
	if strings.Contains(string(volcado), "super-secreta") || strings.Contains(string(volcado), "a@b.ec") {
		t.Errorf("el registro contiene datos sensibles: %s", volcado)
	}
}

func TestErrorRemotoConservaElMensajeParaElUsuario(t *testing.T) {
	e := entornoConAuth(t, &authFalso{err: &auth.ErrorRemoto{Estado: 409, Detalle: "ese correo ya está registrado"}})
	r := e.peticion("POST", "/auth/registro", "", "application/json", strings.NewReader(`{"a":1}`))
	var cuerpo struct{ Error string }
	json.Unmarshal(r.Body.Bytes(), &cuerpo)
	if cuerpo.Error != "ese correo ya está registrado" {
		t.Errorf("mensaje = %q", cuerpo.Error)
	}
	if !errors.Is(&auth.ErrorRemoto{Estado: 403}, models.ErrNoAutorizado) {
		t.Error("403 debe equivaler a ErrNoAutorizado")
	}
}

// ---------- estadísticas ----------

type actividadConLectura struct {
	registroFalso
	eventos []models.Evento
}

func (a *actividadConLectura) Leer() ([]models.Evento, error) { return a.eventos, nil }

func TestEstadisticasSoloAdministrador(t *testing.T) {
	ahora := time.Now().UTC()
	actividad := &actividadConLectura{eventos: []models.Evento{
		{Fecha: ahora, Usuario: "u2", Sede: "sede-a", Operacion: "subir", Campana: "Redes", Resultado: "ok", Tamano: 1000, DuracionMs: 10},
		{Fecha: ahora, Usuario: "u3", Sede: "sede-b", Operacion: "descargar", Campana: "Redes", Resultado: "denegado"},
	}}
	mux := http.NewServeMux()
	NuevaAPI(nil, autFalso{
		"t-admin": usuarioDePrueba("u1", "Admin", models.RolAdministrador),
		"t-autor": usuarioDePrueba("u2", "Autor", models.RolEmpleado),
	}, actividad).Rutas(mux)
	pedir := func(token, ruta string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", ruta, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		g := httptest.NewRecorder()
		mux.ServeHTTP(g, req)
		return g
	}

	if r := pedir("", "/estadisticas"); r.Code != 401 {
		t.Errorf("sin token: %d", r.Code)
	}
	if r := pedir("t-autor", "/estadisticas"); r.Code != 403 {
		t.Errorf("empleado: %d", r.Code)
	}
	r := pedir("t-admin", "/estadisticas")
	if r.Code != 200 {
		t.Fatalf("admin: %d %s", r.Code, r.Body)
	}
	var cuerpo struct {
		TotalEventos      int            `json:"total_eventos"`
		PorSede           map[string]int `json:"por_sede"`
		BytesSubidos      int64          `json:"bytes_subidos"`
		IntentosDenegados int            `json:"intentos_denegados"`
	}
	json.Unmarshal(r.Body.Bytes(), &cuerpo)
	if cuerpo.TotalEventos < 2 || cuerpo.PorSede["sede-b"] != 1 || cuerpo.BytesSubidos != 1000 || cuerpo.IntentosDenegados != 1 {
		t.Errorf("estadísticas = %+v", cuerpo)
	}
	if r := pedir("t-admin", "/estadisticas?desde=ayer"); r.Code != 400 {
		t.Errorf("fecha inválida: %d", r.Code)
	}
}
