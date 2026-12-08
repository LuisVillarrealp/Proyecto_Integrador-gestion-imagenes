package auth

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/red"
)

// FastAPI es el Autenticador real: en cada petición le pregunta al servicio de
// autenticación (FastAPI) quién es el dueño del token (POST /verificar).
//
// Ventaja de preguntar siempre en vez de verificar el JWT por nuestra cuenta:
// si el Administrador desactiva a alguien o le cambia las campañas, el cambio
// vale de inmediato aunque el token siga sin vencer.
//
// Librerías usadas (todas de la biblioteca estándar de Go):
//   - net/http: cliente HTTP para llamar a FastAPI.
//   - crypto/tls y crypto/x509: confiar en la CA del proyecto (certificado propio).
//   - encoding/json: leer la respuesta {id, nombre, rol, campanas}.
//   - context: poner un plazo máximo a cada llamada.
type FastAPI struct {
	base    string // URL base, sin "/" al final (ej. https://10.10.0.51:9443)
	cliente *http.Client
}

var _ Autenticador = (*FastAPI)(nil)

// plazoLlamada es el tiempo máximo que se espera a FastAPI. Si no responde,
// la petición del usuario falla con 503 en vez de quedarse colgada.
const plazoLlamada = 5 * time.Second

// maxRespuesta limita cuánto leemos de FastAPI (defensa ante respuestas enormes).
const maxRespuesta = 1 << 20

// NuevoFastAPI crea el cliente del servicio de autenticación.
// urlBase debe ser https://..., salvo en loopback (solo desarrollo).
// rutaCA es el certificado de la CA del proyecto (PEM); vacío = CAs del sistema.
func NuevoFastAPI(urlBase, rutaCA string) (*FastAPI, error) {
	urlBase = strings.TrimSuffix(strings.TrimSpace(urlBase), "/")
	analizada, err := url.Parse(urlBase)
	if err != nil || analizada.Host == "" {
		return nil, fmt.Errorf("-auth-url inválida: %q", urlBase)
	}
	switch analizada.Scheme {
	case "https":
	case "http":
		// Sin cifrar solo se acepta hacia la propia máquina (pruebas).
		if !red.EsLoopback(analizada.Host) {
			return nil, errors.New("-auth-url debe ser https (http solo en loopback): los tokens no pueden viajar sin cifrar")
		}
	default:
		return nil, fmt.Errorf("-auth-url debe empezar con https://: %q", urlBase)
	}

	configuracionTLS := &tls.Config{MinVersion: tls.VersionTLS12}
	if rutaCA != "" {
		certificadoPEM, err := os.ReadFile(rutaCA)
		if err != nil {
			return nil, fmt.Errorf("leer la CA del servicio de autenticación: %w", err)
		}
		autoridades := x509.NewCertPool()
		if !autoridades.AppendCertsFromPEM(certificadoPEM) {
			return nil, fmt.Errorf("el archivo %s no contiene un certificado PEM válido", rutaCA)
		}
		configuracionTLS.RootCAs = autoridades
	}
	return &FastAPI{
		base: urlBase,
		cliente: &http.Client{
			Timeout:   plazoLlamada,
			Transport: &http.Transport{TLSClientConfig: configuracionTLS},
			// Nunca se siguen redirecciones: el token no debe viajar a otro destino.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// ErrorRemoto es un rechazo "normal" de FastAPI (400, 401, 403, 404, 409, 422).
// Se traduce a los errores de dominio para que el resto del programa los trate igual.
type ErrorRemoto struct {
	Estado  int    // código HTTP que devolvió FastAPI
	Detalle string // mensaje legible
}

func (e *ErrorRemoto) Error() string { return e.Detalle }

// Unwrap conecta el código HTTP con un error de dominio: así errors.Is(err, models.ErrNoAutorizado)
// funciona y CodigoHTTP devuelve el código correcto.
func (e *ErrorRemoto) Unwrap() error {
	switch e.Estado {
	case http.StatusUnauthorized:
		return models.ErrNoAutenticado
	case http.StatusForbidden:
		return models.ErrNoAutorizado
	case http.StatusNotFound:
		return models.ErrNoEncontrado
	case http.StatusConflict:
		return models.ErrConflicto
	default:
		return models.ErrDatosInvalidos
	}
}

// Llamar envía una petición a FastAPI y devuelve (código, cuerpo). Si FastAPI
// responde 2xx se devuelve el cuerpo tal cual; si rechaza (4xx) se devuelve *ErrorRemoto;
// si no responde o falla (red, timeout, 5xx) se devuelve ErrServicioNoDisponible.
//
// token: si no está vacío se reenvía como "Authorization: Bearer".
// ipCliente: IP real de quien llama, para el bloqueo por IP de FastAPI (RF-SEC-06).
func (f *FastAPI) Llamar(contexto context.Context, metodo, ruta string, cuerpo []byte, token, ipCliente string) (int, []byte, error) {
	contexto, cancelar := context.WithTimeout(contexto, plazoLlamada)
	defer cancelar()

	var lector io.Reader
	if cuerpo != nil {
		lector = bytes.NewReader(cuerpo)
	}
	peticion, err := http.NewRequestWithContext(contexto, metodo, f.base+ruta, lector)
	if err != nil {
		return 0, nil, fmt.Errorf("armar la petición al servicio de autenticación: %w", err)
	}
	if cuerpo != nil {
		peticion.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		peticion.Header.Set("Authorization", "Bearer "+token)
	}
	if ipCliente != "" {
		peticion.Header.Set("X-Cliente-IP", ipCliente)
	}

	respuesta, err := f.cliente.Do(peticion)
	if err != nil {
		// No se incluye el error de red completo en lo que ve el usuario (puede traer IPs internas).
		return 0, nil, fmt.Errorf("%w: %v", models.ErrServicioNoDisponible, sinURL(err))
	}
	defer respuesta.Body.Close()
	datos, err := io.ReadAll(io.LimitReader(respuesta.Body, maxRespuesta))
	if err != nil {
		return 0, nil, fmt.Errorf("%w: lectura interrumpida", models.ErrServicioNoDisponible)
	}

	switch {
	case respuesta.StatusCode >= 200 && respuesta.StatusCode < 300:
		return respuesta.StatusCode, datos, nil
	case respuesta.StatusCode >= 400 && respuesta.StatusCode < 500:
		return respuesta.StatusCode, nil, &ErrorRemoto{Estado: respuesta.StatusCode, Detalle: detalleDe(datos, respuesta.StatusCode)}
	default: // 3xx inesperado o 5xx
		return respuesta.StatusCode, nil, fmt.Errorf("%w: respondió %d", models.ErrServicioNoDisponible, respuesta.StatusCode)
	}
}

// sinURL deja solo la causa del error de red (sin repetir la URL).
func sinURL(err error) error {
	var errorDeURL *url.Error
	if errors.As(err, &errorDeURL) {
		return errorDeURL.Err
	}
	return err
}

// detalleDe saca el mensaje del cuerpo de error de FastAPI.
// FastAPI usa {"detail": "texto"}; para errores de validación (422) "detail" es
// una lista y se resume en una frase.
func detalleDe(cuerpo []byte, estado int) string {
	var datos struct {
		Detalle any `json:"detail"`
	}
	if json.Unmarshal(cuerpo, &datos) == nil {
		switch valor := datos.Detalle.(type) {
		case string:
			if valor != "" {
				return valor
			}
		case []any:
			if estado == http.StatusUnprocessableEntity {
				return "datos inválidos: revise el formato de los campos enviados"
			}
		}
	}
	return http.StatusText(estado)
}

// Validar implementa Autenticador: pregunta a FastAPI quién es el dueño del token.
func (f *FastAPI) Validar(token string) (models.Usuario, error) {
	contexto := context.Background()
	_, cuerpo, err := f.Llamar(contexto, http.MethodPost, "/verificar", nil, token, "")
	if err != nil {
		var rechazo *ErrorRemoto
		if errors.As(err, &rechazo) && rechazo.Estado == http.StatusUnauthorized {
			return models.Usuario{}, models.ErrNoAutenticado
		}
		if errors.Is(err, models.ErrServicioNoDisponible) {
			return models.Usuario{}, err
		}
		// Cualquier otro rechazo inesperado (ej. 403, 404): se trata como no autenticado.
		return models.Usuario{}, models.ErrNoAutenticado
	}
	var datos struct {
		ID       string     `json:"id"`
		Nombre   string     `json:"nombre"`
		Rol      models.Rol `json:"rol"`
		Campanas []string   `json:"campanas"`
	}
	if err := json.Unmarshal(cuerpo, &datos); err != nil {
		return models.Usuario{}, fmt.Errorf("%w: respuesta no válida", models.ErrServicioNoDisponible)
	}
	usuario, err := models.NuevoUsuario(datos.ID, datos.Nombre, datos.Rol, datos.Campanas...)
	if err != nil {
		// FastAPI respondió algo incoherente (rol desconocido...): no se deja pasar.
		return models.Usuario{}, fmt.Errorf("%w: usuario inválido", models.ErrServicioNoDisponible)
	}
	return usuario, nil
}
