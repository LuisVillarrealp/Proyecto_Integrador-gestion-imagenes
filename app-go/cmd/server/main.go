// Comando server: servidor del sistema de gestión de imágenes. Atiende por
// HTTPS las peticiones de los clientes (procesos independientes).
//
// Este archivo solo ARRANCA el servidor: lee la configuración, comprueba que
// sea segura, crea las piezas de internal/ (almacenamiento, servicio,
// autenticador, handlers), las conecta entre sí y se pone a escuchar. La
// lógica real vive en internal/.
//
// Se ejecuta con: go run ./cmd/server (o el binario compilado bin/servidor).
package main

import (
	// context: permite cancelar o poner plazo a una operación. Aquí se usa
	// context.WithTimeout para dar 5 segundos al cierre ordenado.
	"context"
	// crypto/tls: cifrado de la conexión. Se usa tls.Config para exigir TLS
	// 1.2 o superior en el servidor.
	"crypto/tls"
	// errors: errors.New (crear errores) y errors.Join (juntar varios).
	"errors"
	// flag: lee las opciones de la línea de comandos (-addr, -cert, ...).
	"flag"
	// log: escribe mensajes en la terminal. log.Fatalf imprime y termina.
	"log"
	// net/http: el servidor web. Se usa http.Server, http.NewServeMux
	// (enrutador) y http.Handler.
	"net/http"
	// os: acceso al sistema operativo. Aquí solo se usa os.Interrupt (Ctrl+C).
	"os"
	// os/signal: detectar señales del sistema. signal.NotifyContext avisa
	// cuando se presiona Ctrl+C o se pide terminar el programa.
	"os/signal"
	// path/filepath: armar rutas de archivos (filepath.Join).
	"path/filepath"
	// strings: funciones para texto (aquí, HasPrefix para armar la dirección del navegador).
	"strings"
	// syscall: señales del sistema operativo. Se usa syscall.SIGTERM (la
	// orden "terminar" que envía el sistema).
	"syscall"
	// time: duraciones (time.Second) para los tiempos máximos del servidor.
	"time"

	// auth: paquete propio. Identifica al usuario a partir del token.
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/auth"
	// handlers: paquete propio. Capa HTTP (rutas y respuestas).
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/handlers"
	// red: paquete propio. Se usa red.EsLoopback para los candados de seguridad.
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/red"
	// services: paquete propio. Lógica de negocio y permisos.
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/services"
	// storage: paquete propio. Guarda archivos, metadatos y la bitácora.
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/storage"
	// web: la interfaz para el navegador (HTML, CSS y JavaScript metidos en el programa).
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/web"
)

// main es lo primero que Go ejecuta. Solo llama a iniciar y, si devuelve un
// error, lo imprime y termina el programa. La lógica está en iniciar para
// poder devolver errores normalmente.
func main() {
	if err := iniciar(); err != nil {
		log.Fatalf("error: %v", err)
	}
}

// iniciar configura y ejecuta el servidor. Termina cuando se presiona Ctrl+C
// (cierre ordenado) o cuando un servidor falla.
func iniciar() error {
	// ---- 1. Opciones de la línea de comandos ----
	// flag.String(nombre, valorPorDefecto, ayuda) devuelve un PUNTERO al valor
	// (por eso más abajo se usa *direccion). Los valores se llenan con
	// flag.Parse().
	direccion := flag.String("addr", ":8443", "dirección HTTPS donde escucha el servidor (host:puerto)")
	dirDatos := flag.String("data", "data", "directorio de datos (imágenes y metadatos)")
	rutaCertificado := flag.String("cert", "", "certificado TLS del servidor (PEM)")
	rutaClave := flag.String("key", "", "clave privada del certificado (PEM)")
	direccionRedireccion := flag.String("redirect", "", "si se indica (ej. :8080), escucha HTTP solo para redirigir GET/HEAD a HTTPS")
	hostPublico := flag.String("host-publico", "", "host:puerto HTTPS al que redirige -redirect (ej. 10.10.0.50:8443)")
	sinTLS := flag.Bool("sin-tls", false, "SOLO DESARROLLO: HTTP sin cifrar; únicamente en loopback")
	authDev := flag.Bool("auth-dev", false, "SOLO DESARROLLO: tokens de prueba; únicamente en loopback")
	urlAuth := flag.String("auth-url", os.Getenv("PI_AUTH_URL"), "URL HTTPS del servicio de autenticación FastAPI, ej. https://10.10.0.51:9443 [PI_AUTH_URL]")
	caAuth := flag.String("auth-ca", os.Getenv("PI_AUTH_CA"), "certificado de la CA que firmó el certificado de FastAPI (PEM) [PI_AUTH_CA]")
	sinWeb := flag.Bool("sin-web", false, "no sirve la interfaz web: solo la API (para usar únicamente el cliente de consola)")
	usuarios := flag.String("usuarios", "data/usuarios_dev.json", "tokens de prueba (con -auth-dev)")
	flag.Parse()

	// ---- 2. Comprobaciones de seguridad ----
	// Si la configuración es insegura, el servidor NO inicia y explica por qué.
	// Configuración insegura: solo se tolera si el servidor no sale de esta máquina.
	if *sinTLS && !red.EsLoopback(*direccion) {
		return errors.New("-sin-tls solo se permite escuchando en loopback (ej. 127.0.0.1:8443)")
	}
	if !*sinTLS && (*rutaCertificado == "" || *rutaClave == "") {
		return errors.New("falta -cert y -key: el tráfico debe ir cifrado con TLS (RF-SEC-07)")
	}
	if *authDev && *urlAuth != "" {
		return errors.New("use -auth-dev (pruebas) o -auth-url (FastAPI real), no ambos")
	}
	if *authDev && !red.EsLoopback(*direccion) {
		return errors.New("-auth-dev usa tokens públicos de prueba: solo se permite en loopback")
	}
	if !*authDev && *urlAuth == "" {
		return errors.New("falta -auth-url (o PI_AUTH_URL): sin el servicio de autenticación nadie puede entrar")
	}
	if *direccionRedireccion != "" && *hostPublico == "" {
		return errors.New("-redirect requiere -host-publico")
	}

	// ---- 3. Crear las piezas (de abajo hacia arriba) ----
	// Primero el almacenamiento: archivos, metadatos y bitácora. Si algo falta
	// o está mal, el servidor no inicia y lo dice.
	archivos, err := storage.NuevoArchivos(filepath.Join(*dirDatos, "imagenes"))
	if err != nil {
		return err
	}
	metadatos, err := storage.NuevoMetadatos(filepath.Join(*dirDatos, "metadatos.json"))
	if err != nil {
		return err
	}
	actividad, err := storage.NuevaActividad(filepath.Join(*dirDatos, "actividad.jsonl"))
	if err != nil {
		return err
	}
	// defer: cierra el archivo de la bitácora al terminar el programa.
	defer actividad.Cerrar()
	// El autenticador: hoy los tokens de prueba (-auth-dev).
	// Se elige quién valida los tokens: los de prueba o el servicio FastAPI real.
	var autenticador auth.Autenticador
	var servicioAuth *auth.FastAPI
	if *authDev {
		autenticador, err = auth.NuevoDev(*usuarios)
	} else {
		servicioAuth, err = auth.NuevoFastAPI(*urlAuth, *caAuth)
		autenticador = servicioAuth
	}
	if err != nil {
		return err
	}

	servicio := services.NuevoImagenes(metadatos, archivos)
	api := handlers.NuevaAPI(servicio, autenticador, actividad)
	if servicioAuth != nil {
		api.ConAuth(servicioAuth) // activa /auth/registro, /auth/login y la gestión de usuarios
	}

	// ---- 4. Rutas ----
	// El enrutador (ServeMux) decide qué función atiende cada ruta.
	enrutador := http.NewServeMux()
	// GET /salud no pide token (la usa el comando ping).
	enrutador.Handle("GET /salud", handlers.Salud())
	// Las rutas de /imagenes sí exigen token.
	api.Rutas(enrutador)
	// La interfaz web usa estas mismas rutas desde el navegador. No guarda ningún
	// dato: solo entrega la "cáscara"; los permisos los sigue decidiendo la API.
	if !*sinWeb {
		web.Registrar(enrutador, web.Opciones{LoginReal: servicioAuth != nil})
	}

	// ---- 5. Configurar los servidores ----
	// nuevoServidor crea un http.Server con tiempos máximos para que una
	// conexión lenta o abandonada no se quede ocupando recursos.
	nuevoServidor := func(direccionEscucha string, manejador http.Handler) *http.Server {
		return &http.Server{
			Addr:              direccionEscucha,
			Handler:           manejador,
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       60 * time.Second,
			WriteTimeout:      60 * time.Second,
			IdleTimeout:       120 * time.Second,
		}
	}
	// El servidor principal envuelve el enrutador con las cabeceras de seguridad.
	principal := nuevoServidor(*direccion, handlers.CabecerasSeguras(enrutador))
	servidores := []*http.Server{principal}
	if !*sinTLS {
		// Exige TLS 1.2 o superior.
		principal.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	// Si se pidió -redirect, se agrega un segundo servidor HTTP que solo
	// redirige hacia HTTPS.
	if *direccionRedireccion != "" {
		servidores = append(servidores, nuevoServidor(*direccionRedireccion, handlers.RedirigirAHTTPS(*hostPublico)))
	}

	// ---- 6. Arranque y cierre ordenado ----
	// senalDeCierre se activa cuando el usuario presiona Ctrl+C (os.Interrupt)
	// o el sistema pide terminar (SIGTERM).
	senalDeCierre, detenerEscucha := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer detenerEscucha()

	if !*sinWeb {
		esquema, anfitrion := "https", *direccion
		if *sinTLS {
			esquema = "http"
		}
		// ":8443" significa "todas las interfaces": para el navegador se abre en localhost.
		if strings.HasPrefix(anfitrion, ":") {
			anfitrion = "localhost" + anfitrion
		}
		log.Printf("interfaz web: abre %s://%s/ en el navegador", esquema, anfitrion)
	}

	// Un canal (chan) sirve para que las goroutines avisen su resultado.
	erroresDeServidores := make(chan error, len(servidores))
	for _, servidor := range servidores {
		// "go" lanza la función en una goroutine: una tarea que corre en
		// paralelo. Así cada servidor escucha a la vez sin bloquear al otro.
		// ListenAndServe se queda esperando conexiones y solo regresa si falla.
		go func(servidor *http.Server) {
			if servidor == principal && !*sinTLS {
				log.Printf("servidor HTTPS escuchando en %s (datos en %s)", servidor.Addr, *dirDatos)
				erroresDeServidores <- servidor.ListenAndServeTLS(*rutaCertificado, *rutaClave)
				return
			}
			if servidor == principal {
				log.Printf("ATENCIÓN: HTTP sin cifrar en %s (solo desarrollo)", servidor.Addr)
			} else {
				log.Printf("redirección HTTP→HTTPS en %s", servidor.Addr)
			}
			erroresDeServidores <- servidor.ListenAndServe()
		}(servidor)
	}

	// select espera lo PRIMERO que ocurra: un servidor que falla, o Ctrl+C.
	select {
	case err := <-erroresDeServidores:
		return err
	case <-senalDeCierre.Done():
	}

	// Cierre ordenado: Shutdown deja terminar las peticiones en curso, con un
	// plazo máximo de 5 segundos.
	log.Println("cerrando servidor...")
	plazoDeCierre, cancelar := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelar()
	var erroresAlCerrar []error
	for _, servidor := range servidores {
		erroresAlCerrar = append(erroresAlCerrar, servidor.Shutdown(plazoDeCierre))
	}
	return errors.Join(erroresAlCerrar...)
}
