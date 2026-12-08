package cliente

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// Este archivo agrupa lo que el cliente hace con la cuenta: registrarse, iniciar
// sesión y (si es Administrador) gestionar usuarios y ver estadísticas.
// Todas las llamadas van al servidor Go, que las reenvía a FastAPI.

// Sesion es lo que devuelve el inicio de sesión.
type Sesion struct {
	Token    string `json:"token"`
	Tipo     string `json:"tipo"`      // siempre "Bearer"
	ExpiraEn int    `json:"expira_en"` // segundos de vida del token
}

// UsuarioInfo son los datos públicos de una cuenta (nunca incluyen la contraseña).
type UsuarioInfo struct {
	ID       int      `json:"id"`
	Nombre   string   `json:"nombre"`
	Correo   string   `json:"correo"`
	Rol      string   `json:"rol"`
	Estado   string   `json:"estado"` // pendiente, activa o desactivada
	Campanas []string `json:"campanas"`
}

// CambiosUsuario son los cambios que el Administrador puede hacer a una cuenta.
// Los punteros distinguen "no cambiar" (nil) de "dejar en blanco".
type CambiosUsuario struct {
	Estado   *string   `json:"estado,omitempty"`
	Rol      *string   `json:"rol,omitempty"`
	Campanas *[]string `json:"campanas,omitempty"`
}

// enviarJSON hace una petición con cuerpo JSON y decodifica la respuesta en Tipo.
func enviarJSON[Tipo any](cliente *Cliente, metodo, ruta string, cuerpo any) (Tipo, error) {
	var vacio Tipo
	var lector *bytes.Reader
	if cuerpo != nil {
		datos, err := json.Marshal(cuerpo)
		if err != nil {
			return vacio, fmt.Errorf("armar la petición: %w", err)
		}
		lector = bytes.NewReader(datos)
	}
	contexto, cancelar := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelar()
	var respuesta *http.Response
	var err error
	if lector != nil {
		respuesta, err = cliente.enviar(contexto, metodo, ruta, lector, "application/json")
	} else {
		respuesta, err = cliente.enviar(contexto, metodo, ruta, nil, "")
	}
	if err != nil {
		return vacio, err
	}
	return decodificar[Tipo](respuesta)
}

// Registrar crea una cuenta nueva (CU-04). Queda pendiente hasta que un Administrador la active.
func (cliente *Cliente) Registrar(nombre, correo, contrasena string) (UsuarioInfo, error) {
	return enviarJSON[UsuarioInfo](cliente, http.MethodPost, "/auth/registro",
		map[string]string{"nombre": nombre, "correo": correo, "contrasena": contrasena})
}

// IniciarSesion valida las credenciales y devuelve el token (CU-05).
func (cliente *Cliente) IniciarSesion(correo, contrasena string) (Sesion, error) {
	return enviarJSON[Sesion](cliente, http.MethodPost, "/auth/login",
		map[string]string{"correo": correo, "contrasena": contrasena})
}

// Usuarios lista las cuentas (solo Administrador).
func (cliente *Cliente) Usuarios() ([]UsuarioInfo, error) {
	return enviarJSON[[]UsuarioInfo](cliente, http.MethodGet, "/auth/usuarios", nil)
}

// GestionarUsuario cambia estado, rol o campañas de una cuenta (solo Administrador).
func (cliente *Cliente) GestionarUsuario(id int, cambios CambiosUsuario) (UsuarioInfo, error) {
	return enviarJSON[UsuarioInfo](cliente, http.MethodPatch, fmt.Sprintf("/auth/usuarios/%d", id), cambios)
}

// Desbloquear levanta el bloqueo por intentos fallidos de una cuenta (solo Administrador).
func (cliente *Cliente) Desbloquear(id int) error {
	_, err := enviarJSON[map[string]any](cliente, http.MethodPost, fmt.Sprintf("/auth/usuarios/%d/desbloquear", id), nil)
	return err
}

// ResumenTiempos replica los tiempos que calcula el servidor para una operación.
type ResumenTiempos struct {
	Cantidad        int     `json:"cantidad"`
	DuracionMediaMs float64 `json:"duracion_media_ms"`
	DuracionP95Ms   float64 `json:"duracion_p95_ms"`
	DuracionMaxMs   float64 `json:"duracion_max_ms"`
}

// Estadisticas es la respuesta de GET /estadisticas (CU-09).
type Estadisticas struct {
	TotalEventos      int                       `json:"total_eventos"`
	PorOperacion      map[string]int            `json:"por_operacion"`
	PorResultado      map[string]int            `json:"por_resultado"`
	PorSede           map[string]int            `json:"por_sede"`
	PorCampana        map[string]int            `json:"por_campana"`
	PorUsuario        map[string]int            `json:"por_usuario"`
	BytesSubidos      int64                     `json:"bytes_subidos"`
	BytesBajados      int64                     `json:"bytes_bajados"`
	Tiempos           map[string]ResumenTiempos `json:"tiempos"`
	IntentosDenegados int                       `json:"intentos_denegados"`
}

// Estadisticas pide el resumen de actividad (solo Administrador). desde puede ir vacío.
func (cliente *Cliente) Estadisticas(desde string) (Estadisticas, error) {
	ruta := "/estadisticas"
	if desde != "" {
		ruta += "?desde=" + url.QueryEscape(desde)
	}
	return enviarJSON[Estadisticas](cliente, http.MethodGet, ruta, nil)
}
