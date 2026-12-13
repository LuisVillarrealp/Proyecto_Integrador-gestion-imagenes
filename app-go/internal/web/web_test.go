package web

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/handlers"
)

// servidorDePrueba arma el enrutador igual que cmd/server: la interfaz web
// envuelta con las cabeceras de seguridad de toda la API.
func servidorDePrueba(opciones Opciones) http.Handler {
	enrutador := http.NewServeMux()
	Registrar(enrutador, opciones)
	return handlers.CabecerasSeguras(enrutador)
}

func pedir(servidor http.Handler, metodo, ruta string) *httptest.ResponseRecorder {
	grabadora := httptest.NewRecorder()
	servidor.ServeHTTP(grabadora, httptest.NewRequest(metodo, ruta, nil))
	return grabadora
}

// archivosDeTexto recorre lo embebido y llama a revisar con cada HTML, CSS y JS.
func archivosDeTexto(t *testing.T, revisar func(ruta, contenido string)) {
	t.Helper()
	err := fs.WalkDir(archivosEstaticos, "static", func(ruta string, entrada fs.DirEntry, err error) error {
		if err != nil || entrada.IsDir() {
			return err
		}
		extension := path.Ext(ruta)
		if extension != ".html" && extension != ".css" && extension != ".js" {
			return nil
		}
		contenido, err := archivosEstaticos.ReadFile(ruta)
		if err != nil {
			return err
		}
		revisar(ruta, string(contenido))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestLaPaginaPrincipalSeSirveConLaPoliticaDeSeguridad(t *testing.T) {
	respuesta := pedir(servidorDePrueba(Opciones{LoginReal: true}), http.MethodGet, "/")
	if respuesta.Code != http.StatusOK {
		t.Fatalf("GET /: código %d, se esperaba 200", respuesta.Code)
	}
	if tipo := respuesta.Header().Get("Content-Type"); !strings.HasPrefix(tipo, "text/html") {
		t.Errorf("Content-Type = %q, se esperaba text/html", tipo)
	}
	politica := respuesta.Header().Get("Content-Security-Policy")
	// La política de la interfaz debe reemplazar a la de la API ("default-src 'none'"),
	// que bloquearía el propio JavaScript.
	for _, exigido := range []string{"script-src 'self'", "style-src 'self'", "connect-src 'self'", "frame-ancestors 'none'", "base-uri 'none'", "form-action 'none'"} {
		if !strings.Contains(politica, exigido) {
			t.Errorf("la política CSP no contiene %q: %s", exigido, politica)
		}
	}
	if strings.Contains(politica, "unsafe-inline") || strings.Contains(politica, "unsafe-eval") || strings.Contains(politica, "http") {
		t.Errorf("la política CSP es demasiado abierta: %s", politica)
	}
	// Las cabeceras de la API siguen aplicando a la interfaz.
	if respuesta.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("falta X-Content-Type-Options: nosniff")
	}
	if respuesta.Header().Get("Cache-Control") != "no-store" {
		t.Error("la página principal no debe guardarse en caché")
	}
	if !strings.Contains(respuesta.Body.String(), `<script type="module" src="/web/js/app.js">`) {
		t.Error("index.html no carga /web/js/app.js")
	}
}

func TestSoloLaRaizEntregaLaPagina(t *testing.T) {
	servidor := servidorDePrueba(Opciones{})
	for _, ruta := range []string{"/otra", "/index.html", "/imagenes-falsas"} {
		if codigo := pedir(servidor, http.MethodGet, ruta).Code; codigo != http.StatusNotFound {
			t.Errorf("GET %s: código %d, se esperaba 404", ruta, codigo)
		}
	}
}

func TestConfiguracionIndicaElTipoDeEntrada(t *testing.T) {
	for _, caso := range []struct {
		opciones Opciones
		esperado string
	}{
		{Opciones{LoginReal: true}, `{"login_real":true}`},
		{Opciones{LoginReal: false}, `{"login_real":false}`},
	} {
		respuesta := pedir(servidorDePrueba(caso.opciones), http.MethodGet, "/web/config.json")
		if respuesta.Code != http.StatusOK || strings.TrimSpace(respuesta.Body.String()) != caso.esperado {
			t.Errorf("config.json = %d %q, se esperaba %s", respuesta.Code, respuesta.Body.String(), caso.esperado)
		}
		if tipo := respuesta.Header().Get("Content-Type"); !strings.HasPrefix(tipo, "application/json") {
			t.Errorf("config.json con Content-Type %q", tipo)
		}
	}
}

func TestLosArchivosTienenElTipoDeContenidoCorrecto(t *testing.T) {
	servidor := servidorDePrueba(Opciones{})
	casos := map[string]string{
		"/web/js/app.js":         "text/javascript",
		"/web/css/estilos.css":   "text/css",
		"/web/iconos/escudo.svg": "image/svg+xml",
		"/web/fuentes/ibm-plex-sans-latin-400-normal.woff2": "font/woff2",
	}
	for ruta, esperado := range casos {
		respuesta := pedir(servidor, http.MethodGet, ruta)
		if respuesta.Code != http.StatusOK {
			t.Errorf("GET %s: código %d", ruta, respuesta.Code)
			continue
		}
		if tipo := respuesta.Header().Get("Content-Type"); !strings.HasPrefix(tipo, esperado) {
			t.Errorf("GET %s: Content-Type %q, se esperaba %s", ruta, tipo, esperado)
		}
	}
}

func TestRutasInvalidasDanNoEncontrado(t *testing.T) {
	servidor := servidorDePrueba(Opciones{})
	for _, ruta := range []string{
		"/web/no-existe.js",
		"/web/js/",                      // una carpeta no se lista
		"/web/js",                       // tampoco sin la barra final
		"/web/js/app.js.map",            // extensión no permitida
		"/web/js/..%2f..%2f..%2fgo.mod", // intento de salir de la carpeta
		"/web/%2e%2e/web.go",
	} {
		if codigo := pedir(servidor, http.MethodGet, ruta).Code; codigo == http.StatusOK {
			t.Errorf("GET %s respondió 200: no debería entregar nada", ruta)
		}
	}
}

func TestLaInterfazSoloAceptaGET(t *testing.T) {
	servidor := servidorDePrueba(Opciones{})
	for _, ruta := range []string{"/", "/web/js/app.js", "/web/config.json"} {
		if codigo := pedir(servidor, http.MethodPost, ruta).Code; codigo != http.StatusMethodNotAllowed {
			t.Errorf("POST %s: código %d, se esperaba 405", ruta, codigo)
		}
	}
}

// Todo lo que la interfaz referencia con "/web/..." debe existir de verdad:
// así un ícono o una fuente mal escritos se detectan aquí y no en el navegador.
func TestTodasLasReferenciasInternasExisten(t *testing.T) {
	servidor := servidorDePrueba(Opciones{})
	referencia := regexp.MustCompile(`/web/[A-Za-z0-9_./-]+\.[a-z0-9]+`)
	revisadas := 0
	archivosDeTexto(t, func(ruta, contenido string) {
		for _, direccion := range referencia.FindAllString(contenido, -1) {
			revisadas++
			if codigo := pedir(servidor, http.MethodGet, direccion).Code; codigo != http.StatusOK {
				t.Errorf("%s referencia %s, que responde %d", ruta, direccion, codigo)
			}
		}
	})
	if revisadas < 20 {
		t.Errorf("solo se revisaron %d referencias: ¿cambió el formato de las rutas?", revisadas)
	}
}

// La interfaz no puede cargar nada de internet: la red de las sedes es cerrada,
// y un recurso externo sería una puerta de salida para datos confidenciales.
func TestNoHayRecursosExternos(t *testing.T) {
	externo := regexp.MustCompile(`(?i)(https?:)?//[a-z0-9-]+\.[a-z]{2,}`)
	archivosDeTexto(t, func(ruta, contenido string) {
		if encontrado := externo.FindString(contenido); encontrado != "" {
			t.Errorf("%s referencia un recurso externo: %q", ruta, encontrado)
		}
	})
}

// Reglas de código que sostienen la política CSP y evitan XSS: nada de HTML
// armado con texto del servidor, ni código ni estilos en línea.
func TestElCodigoNoUsaConstruccionesInseguras(t *testing.T) {
	prohibidas := []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "document.write", "eval(", "new Function", "javascript:", "setAttribute(\"style\"", "localStorage"}
	atributoEnLinea := regexp.MustCompile(`(?i)<[^>]+\s(on[a-z]+|style)\s*=`)
	archivosDeTexto(t, func(ruta, contenido string) {
		if path.Ext(ruta) == ".js" {
			for _, patron := range prohibidas {
				if strings.Contains(contenido, patron) {
					t.Errorf("%s usa %q, que está prohibido en la interfaz", ruta, patron)
				}
			}
		}
		if path.Ext(ruta) == ".html" {
			if atributoEnLinea.MatchString(contenido) {
				t.Errorf("%s tiene atributos style/on* en línea, que la política CSP bloquea", ruta)
			}
			// Todo <script> debe tener src: un script en línea no se ejecutaría.
			for _, etiqueta := range regexp.MustCompile(`(?i)<script[^>]*>`).FindAllString(contenido, -1) {
				if !strings.Contains(etiqueta, "src=") {
					t.Errorf("%s tiene un <script> en línea: %s", ruta, etiqueta)
				}
			}
		}
	})
}
