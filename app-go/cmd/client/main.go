// Comando client: cliente de consola del sistema de gestión de imágenes.
// Se ejecuta como un proceso independiente del servidor y se comunica con él
// por la red (HTTPS).
//
// Este archivo (main.go) lee lo que escribe el usuario, identifica el comando
// (ping, subir, listar, ...) y llama a la función que lo atiende. Esas
// funciones están en comandos.go. El trabajo de hablar con el servidor lo hace
// internal/cliente.
//
// Ejemplo: bin/cliente -token ABC -ca certs/ca.pem listar
package main

import (
	// errors: errors.Is / errors.As para reconocer tipos de error, y
	// errors.New para crear uno.
	"errors"
	// flag: lee las opciones de la línea de comandos (-addr, -token, ...).
	"flag"
	// fmt: imprime textos (fmt.Fprintln, fmt.Errorf).
	"fmt"
	// io: io.Reader (de dónde leer) e io.Writer (dónde escribir). Se usan
	// para poder probar el programa sin teclado ni pantalla reales.
	"io"
	// net/http: aquí solo se usan las constantes de código (401, 413).
	"net/http"
	// os: acceso al sistema: argumentos (os.Args), variables de entorno
	// (os.Getenv), teclado/pantalla (Stdin, Stdout, Stderr) y os.Exit.
	"os"

	// cliente: paquete propio que habla con el servidor por la red.
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/cliente"
	// models: paquete propio. Aquí se usa models.ErrTamanoExcedido.
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
)

// main es lo primero que Go ejecuta. Llama a ejecutar con lo que escribió el
// usuario y decide cómo terminar el programa según el resultado.
func main() {
	// os.Args[1:] es lo que se escribió después del nombre del programa;
	// os.Stdin es el teclado y os.Stdout la pantalla.
	if err := ejecutar(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		// Si se pidió ayuda (-h), no es un error real: termina sin quejarse.
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		// Los errores van a la salida de errores (Stderr), con una pista útil.
		fmt.Fprintln(os.Stderr, "error:", err)
		mostrarPista(err)
		// El código 1 le avisa al sistema (y a scripts como demo.sh) que falló.
		os.Exit(1)
	}
}

// mostrarPista agrega una sugerencia para los errores más comunes.
func mostrarPista(err error) {
	var rechazoDelServidor *cliente.ErrorAPI
	// errors.As comprueba si el error es un rechazo del servidor y lo guarda
	// en la variable para poder leer su código.
	switch {
	case errors.As(err, &rechazoDelServidor) && rechazoDelServidor.Estado == http.StatusUnauthorized:
		fmt.Fprintln(os.Stderr, "pista: revise el token (opción -token o variable PI_TOKEN) o inicie sesión con «login»; si falló el login, las credenciales son inválidas o la cuenta no está activa/está bloqueada")
	case errors.Is(err, models.ErrTamanoExcedido),
		errors.As(err, &rechazoDelServidor) && rechazoDelServidor.Estado == http.StatusRequestEntityTooLarge:
		fmt.Fprintln(os.Stderr, "pista: reduzca o comprima la imagen; el máximo permitido es 10 MB")
	}
}

// valorDeEntorno devuelve el valor de una variable de entorno (por ejemplo
// PI_ADDR) o, si no existe o está vacía, el valor por defecto.
func valorDeEntorno(nombreVariable, valorPorDefecto string) string {
	if valor := os.Getenv(nombreVariable); valor != "" {
		return valor
	}
	return valorPorDefecto
}

// mostrarUso imprime la ayuda: los comandos disponibles y las opciones globales.
func mostrarUso(salida io.Writer, opcionesGlobales *flag.FlagSet) {
	fmt.Fprintln(salida, "Uso: cliente [opciones globales] <comando> [opciones del comando]")
	fmt.Fprintln(salida, "\nComandos:")
	fmt.Fprintln(salida, "  ping         comprueba la conexión con el servidor")
	fmt.Fprintln(salida, "  registro     crea una cuenta (queda pendiente hasta que un Administrador la active)")
	fmt.Fprintln(salida, "  login        inicia sesión y entrega el token (contraseña por PI_CONTRASENA o Enter)")
	fmt.Fprintln(salida, "  subir        sube una imagen (JPG o PNG, hasta 10 MB)")
	fmt.Fprintln(salida, "  listar       lista las imágenes a las que tiene acceso")
	fmt.Fprintln(salida, "  descargar    descarga una imagen")
	fmt.Fprintln(salida, "  actualizar   cambia nombre, campaña, etiquetas o confidencialidad")
	fmt.Fprintln(salida, "  eliminar     elimina una imagen (pide confirmación)")
	fmt.Fprintln(salida, "\nSolo Administrador:")
	fmt.Fprintln(salida, "  usuarios     lista las cuentas")
	fmt.Fprintln(salida, "  gestionar    activa/desactiva, cambia rol o campañas de una cuenta")
	fmt.Fprintln(salida, "  desbloquear  levanta el bloqueo por intentos fallidos")
	fmt.Fprintln(salida, "  estadisticas muestra la actividad del sistema")
	fmt.Fprintln(salida, "\nOpciones globales (van ANTES del comando):")
	// PrintDefaults imprime automáticamente cada opción con su ayuda.
	opcionesGlobales.SetOutput(salida)
	opcionesGlobales.PrintDefaults()
	fmt.Fprintln(salida, "\nAyuda de un comando: cliente <comando> -h")
}

// ejecutar es la función principal del cliente. Recibe los argumentos, el
// teclado (entrada) y la pantalla (salida) como parámetros, para poder
// probarla en main_test.go sin usar la terminal real.
//
// Pasos: 1) leer las opciones globales, 2) separar el comando, 3) validar,
// 4) crear la conexión, 5) llamar a la función del comando.
func ejecutar(argumentos []string, entrada io.Reader, salida io.Writer) error {
	// 1. Opciones globales. Si no se escribe la opción, se usa la variable de
	// entorno (PI_ADDR, PI_TOKEN, PI_SEDE, PI_CA) o el valor por defecto.
	opcionesGlobales := flag.NewFlagSet("cliente", flag.ContinueOnError)
	direccion := opcionesGlobales.String("addr", valorDeEntorno("PI_ADDR", "localhost:8443"), "dirección del servidor (host:puerto) [PI_ADDR]")
	token := opcionesGlobales.String("token", os.Getenv("PI_TOKEN"), "token de acceso [PI_TOKEN]")
	sede := opcionesGlobales.String("sede", os.Getenv("PI_SEDE"), "sede de origen, por ejemplo sede-a [PI_SEDE]")
	rutaCA := opcionesGlobales.String("ca", os.Getenv("PI_CA"), "certificado de la CA del proyecto (PEM) [PI_CA]")
	sinTLS := opcionesGlobales.Bool("sin-tls", false, "SOLO DESARROLLO: HTTP sin cifrar hacia loopback")
	// Silencia los mensajes automáticos de flag: el programa imprime los suyos.
	opcionesGlobales.SetOutput(io.Discard)
	opcionesGlobales.Usage = func() {}
	// Parse lee los argumentos y llena las variables anteriores.
	if err := opcionesGlobales.Parse(argumentos); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			mostrarUso(os.Stderr, opcionesGlobales)
		}
		return err
	}
	// 2. NArg es la cantidad de argumentos que NO son opciones. Si es 0, no
	// se escribió ningún comando.
	if opcionesGlobales.NArg() == 0 {
		mostrarUso(os.Stderr, opcionesGlobales)
		return errors.New("falta el comando")
	}

	// El primer argumento es el comando; el resto son sus opciones.
	comando, argumentosDelComando := opcionesGlobales.Arg(0), opcionesGlobales.Args()[1:]
	// 3. Primer switch: ¿el comando existe? (Los comandos no vienen con Go:
	// los definimos nosotros; si se escribe otro, da "comando desconocido".)
	switch comando {
	case "ping", "registro", "login", "subir", "listar", "descargar", "actualizar", "eliminar",
		"usuarios", "gestionar", "desbloquear", "estadisticas":
	case "ayuda":
		mostrarUso(salida, opcionesGlobales)
		return nil
	default:
		return fmt.Errorf("comando desconocido %q (use «ayuda» para ver los comandos)", comando)
	}
	// Todos los comandos, menos ping, necesitan token.
	// ping, registro y login se hacen antes de tener token.
	if comando != "ping" && comando != "registro" && comando != "login" && *token == "" {
		return errors.New("falta el token: use la opción -token o la variable de entorno PI_TOKEN")
	}

	// 4. Crea la conexión al servidor (aquí se carga la CA si se indicó -ca).
	conexion, err := cliente.Nuevo(*direccion, *token, *sede, cliente.Opciones{CA: *rutaCA, SinTLS: *sinTLS})
	if err != nil {
		return err
	}
	// 5. Segundo switch: conecta cada palabra con la función que la atiende
	// (están en comandos.go).
	switch comando {
	case "ping":
		return cmdPing(conexion, *direccion, salida)
	case "registro":
		return cmdRegistro(conexion, argumentosDelComando, entrada, salida)
	case "login":
		return cmdLogin(conexion, argumentosDelComando, entrada, salida)
	case "usuarios":
		return cmdUsuarios(conexion, argumentosDelComando, salida)
	case "gestionar":
		return cmdGestionar(conexion, argumentosDelComando, salida)
	case "desbloquear":
		return cmdDesbloquear(conexion, argumentosDelComando, salida)
	case "estadisticas":
		return cmdEstadisticas(conexion, argumentosDelComando, salida)
	case "subir":
		return cmdSubir(conexion, argumentosDelComando, salida)
	case "listar":
		return cmdListar(conexion, argumentosDelComando, salida)
	case "descargar":
		return cmdDescargar(conexion, argumentosDelComando, salida)
	case "actualizar":
		return cmdActualizar(conexion, argumentosDelComando, salida)
	default:
		return cmdEliminar(conexion, argumentosDelComando, entrada, salida)
	}
}
