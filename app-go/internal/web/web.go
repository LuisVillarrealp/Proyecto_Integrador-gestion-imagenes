// Package web sirve la interfaz web (HTML, CSS, JavaScript, fuentes e iconos)
// desde el propio servidor Go.
//
// En el ejemplo del banco, es la "ventanilla con pantalla": la misma puerta
// del servidor, pero con una cara bonita para quien no quiere escribir
// comandos. No decide nada de negocio: el navegador usa las mismas rutas de la
// API (/imagenes, /auth/login...) con el mismo token en la cabecera
// Authorization, así que los permisos los sigue decidiendo el servidor.
//
// Todos los archivos viajan DENTRO del programa compilado (go:embed): no hay
// que copiar carpetas ni instalar nada aparte, y no se carga nada de internet
// (sin CDN), así que también funciona en la red cerrada de las sedes.
package web

import (
	// embed: mete los archivos de la carpeta static dentro del ejecutable.
	"embed"
	"encoding/json"
	"net/http"
	"path"
	"strings"
)

// archivosEstaticos contiene la carpeta static/ tal como estaba al compilar.
// La línea que empieza con "//go:embed" no es un comentario normal: es una
// instrucción para el compilador.
//
//go:embed static
var archivosEstaticos embed.FS

// Opciones son los datos que la interfaz necesita saber del servidor.
type Opciones struct {
	// LoginReal es true cuando el servidor usa FastAPI (correo y contraseña).
	// Con -auth-dev es false y la interfaz pide un token de prueba.
	LoginReal bool
}

// politicaDeContenido es la regla de seguridad (CSP) que el navegador aplica a
// la interfaz: solo se ejecuta JavaScript y se carga CSS que vengan de este
// mismo servidor, y no se permite hablar con ningún otro sitio. Si alguien
// lograra colar un <script> en un campo de texto, el navegador lo bloquearía.
//
// img-src incluye "blob:" porque las imágenes confidenciales se piden con el
// token en la cabecera y se muestran desde la memoria del navegador (un <img>
// normal no puede enviar cabeceras, y el token nunca debe ir en la URL).
const politicaDeContenido = "default-src 'none'; " +
	"script-src 'self'; style-src 'self'; img-src 'self' blob:; font-src 'self'; " +
	"connect-src 'self'; form-action 'none'; base-uri 'none'; frame-ancestors 'none'"

// tiposDeContenido dice qué "Content-Type" corresponde a cada extensión.
// Se declara a mano (en vez de dejar que Go lo adivine) porque en Windows Go lo
// lee del registro del sistema y a veces entrega ".js" como texto plano, y con
// "nosniff" el navegador se negaría a ejecutarlo. Solo se sirven estas extensiones.
var tiposDeContenido = map[string]string{
	".html":  "text/html; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".svg":   "image/svg+xml",
	".woff2": "font/woff2",
	".txt":   "text/plain; charset=utf-8",
}

// Registrar agrega al enrutador las rutas de la interfaz:
//
//	GET /                  la página principal
//	GET /web/config.json   datos del servidor que la interfaz necesita
//	GET /web/...           CSS, JavaScript, fuentes e iconos
//
// Ninguna de estas rutas exige token: son solo la "cáscara" de la aplicación y
// no contienen datos. Todo lo confidencial sigue detrás de /imagenes y /auth.
func Registrar(enrutador *http.ServeMux, opciones Opciones) {
	// "{$}" significa "exactamente la raíz": sin eso "/" atraparía todas las rutas.
	enrutador.HandleFunc("GET /{$}", func(respuesta http.ResponseWriter, peticion *http.Request) {
		entregarArchivo(respuesta, "static/index.html")
	})
	enrutador.HandleFunc("GET /web/config.json", func(respuesta http.ResponseWriter, peticion *http.Request) {
		respuesta.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(respuesta).Encode(map[string]bool{"login_real": opciones.LoginReal})
	})
	// {ruta...} atrapa el resto de la dirección, con subcarpetas incluidas.
	enrutador.HandleFunc("GET /web/{ruta...}", func(respuesta http.ResponseWriter, peticion *http.Request) {
		entregarArchivo(respuesta, "static/"+peticion.PathValue("ruta"))
	})
}

// entregarArchivo responde con un archivo de static/, o con 404 si no existe,
// si es una carpeta o si su extensión no está en la lista de permitidas.
func entregarArchivo(respuesta http.ResponseWriter, rutaEnPaquete string) {
	// path.Clean quita "../" y "//". Además embed.FS solo contiene lo
	// embebido, así que no hay forma de salir de static/.
	rutaLimpia := path.Clean(rutaEnPaquete)
	if !strings.HasPrefix(rutaLimpia, "static/") {
		http.NotFound(respuesta, nil)
		return
	}
	tipo, permitido := tiposDeContenido[strings.ToLower(path.Ext(rutaLimpia))]
	if !permitido {
		http.NotFound(respuesta, nil)
		return
	}
	contenido, err := archivosEstaticos.ReadFile(rutaLimpia)
	if err != nil {
		http.NotFound(respuesta, nil)
		return
	}
	cabeceras := respuesta.Header()
	cabeceras.Set("Content-Type", tipo)
	// La política de seguridad se pone aquí porque CabecerasSeguras (que envuelve
	// a todo el servidor) usa "default-src 'none'", que bloquearía la propia interfaz.
	cabeceras.Set("Content-Security-Policy", politicaDeContenido)
	// Las fuentes casi nunca cambian: el navegador puede guardarlas una semana.
	// El resto (HTML, CSS, JS) conserva "no-store" para ver siempre la última versión.
	if strings.HasSuffix(rutaLimpia, ".woff2") {
		cabeceras.Set("Cache-Control", "public, max-age=604800")
	}
	respuesta.WriteHeader(http.StatusOK)
	_, _ = respuesta.Write(contenido)
}
