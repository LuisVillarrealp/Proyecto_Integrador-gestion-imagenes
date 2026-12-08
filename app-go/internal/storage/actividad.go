package storage

import (
	"bufio"
	"bytes"
	// encoding/json: se usa json.NewEncoder para escribir cada evento como
	// una línea de JSON.
	"encoding/json"
	// fmt: se usa fmt.Errorf (con %w) para dar contexto a los errores.
	"fmt"
	// log: anota en la terminal del servidor si no se pudo registrar algo.
	"log"
	// os: manejo de archivos. Se usa os.MkdirAll (crear carpetas),
	// os.OpenFile (abrir/crear el archivo) y os.File.
	"os"
	// path/filepath: manejo de rutas. Se usa filepath.Dir para obtener la
	// carpeta donde va el archivo.
	"path/filepath"
	// sync: herramientas para varios procesos a la vez. Se usa sync.Mutex,
	// un candado que deja pasar de a uno.
	"sync"

	// models: paquete propio. Se usa models.Evento (la línea de la bitácora).
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
)

// Actividad guarda el registro de actividad como líneas JSON (una por evento)
// en un archivo al que solo se agrega. Es la fuente de datos del análisis
// estadístico (RF-SW-09).
type Actividad struct {
	// candado evita que dos peticiones escriban a la vez y mezclen líneas.
	candado     sync.Mutex
	ruta        string // se guarda para poder releer el registro (Leer)
	archivo     *os.File
	codificador *json.Encoder
}

// NuevaActividad abre (o crea) el archivo de registro.
func NuevaActividad(rutaArchivo string) (*Actividad, error) {
	// Crea la carpeta si no existe. 0o750 son los permisos (dueño y grupo).
	if err := os.MkdirAll(filepath.Dir(rutaArchivo), 0o750); err != nil {
		return nil, fmt.Errorf("crear directorio del registro: %w", err)
	}
	// O_APPEND: solo agrega al final (nunca borra lo anterior).
	// O_CREATE: lo crea si no existe. O_WRONLY: solo escritura.
	archivo, err := os.OpenFile(rutaArchivo, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o640)
	if err != nil {
		return nil, fmt.Errorf("abrir registro de actividad: %w", err)
	}
	return &Actividad{ruta: rutaArchivo, archivo: archivo, codificador: json.NewEncoder(archivo)}, nil
}

// Registrar agrega un evento. Un fallo al registrar se anota en el log del
// servidor pero nunca hace fallar la petición del usuario.
func (actividad *Actividad) Registrar(evento models.Evento) {
	// Lock bloquea el candado: si otra petición está escribiendo, espera.
	actividad.candado.Lock()
	// defer ejecuta Unlock al terminar la función, pase lo que pase.
	defer actividad.candado.Unlock()
	// Encode escribe el evento como una línea JSON terminada en salto de línea.
	if err := actividad.codificador.Encode(evento); err != nil {
		log.Printf("registro de actividad: %v", err)
	}
}

// Cerrar libera el archivo.
func (actividad *Actividad) Cerrar() error {
	actividad.candado.Lock()
	defer actividad.candado.Unlock()
	return actividad.archivo.Close()
}

// Leer devuelve todos los eventos guardados en el registro (para las estadísticas).
// Lee el archivo desde el inicio con una conexión nueva, sin molestar a Registrar.
// Las líneas dañadas (por ejemplo, una escritura cortada por un apagón) se saltan.
func (actividad *Actividad) Leer() ([]models.Evento, error) {
	archivo, err := os.Open(actividad.ruta)
	if err != nil {
		return nil, fmt.Errorf("abrir registro de actividad: %w", err)
	}
	defer archivo.Close()

	var eventos []models.Evento
	lector := bufio.NewReaderSize(archivo, 64<<10)
	for {
		linea, err := lector.ReadBytes('\n')
		if len(bytes.TrimSpace(linea)) > 0 {
			var evento models.Evento
			if json.Unmarshal(linea, &evento) == nil {
				eventos = append(eventos, evento)
			}
		}
		if err != nil { // io.EOF u otro: se terminó el archivo
			break
		}
	}
	return eventos, nil
}
