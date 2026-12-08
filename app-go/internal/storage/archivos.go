// Package storage guarda por separado los archivos de imagen (en disco) y sus
// metadatos (en un JSON), como pide el enunciado del entregable.
//
// En el ejemplo del banco, es la "bóveda y el cuaderno": la bóveda guarda las
// imágenes (archivos.go) y el cuaderno anota sus datos (metadatos.go) y lo
// que ocurre (actividad.go).
package storage

import (
	// errors: se usa errors.Is para reconocer "el archivo no existe".
	"errors"
	// fmt: se usa fmt.Errorf (con %w) para dar contexto a los errores.
	"fmt"
	// io: interfaces de lectura y escritura. Se usa io.Reader (cualquier
	// cosa de la que se pueda leer) e io.Copy (copiar de un lado a otro).
	"io"
	// os: manejo de archivos. Se usa MkdirAll, CreateTemp, Open, Remove,
	// Rename y os.ErrNotExist.
	"os"
	// path/filepath: manejo de rutas. Se usa Join (armar rutas) y Base
	// (quedarse solo con el nombre, sin carpetas).
	"path/filepath"

	// models: paquete propio. Se usan los errores ErrDatosInvalidos y
	// ErrNoEncontrado.
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
)

// Archivos gestiona los archivos de imagen dentro de un directorio.
type Archivos struct {
	directorio string
}

// NuevoArchivos crea el directorio si no existe y devuelve el gestor.
func NuevoArchivos(directorio string) (*Archivos, error) {
	// MkdirAll crea la carpeta (y las intermedias) si no existe.
	if err := os.MkdirAll(directorio, 0o750); err != nil {
		return nil, fmt.Errorf("crear directorio de imágenes %s: %w", directorio, err)
	}
	return &Archivos{directorio: directorio}, nil
}

// rutaSegura devuelve la ruta completa de un archivo, rechazando cualquier
// nombre que intente salir del directorio (por ejemplo "../../etc/passwd").
func (archivos *Archivos) rutaSegura(nombreArchivo string) (string, error) {
	// filepath.Base quita cualquier carpeta del nombre. Si el resultado es
	// distinto del original, el nombre traía carpetas ("../x") y se rechaza.
	if nombreArchivo == "" || nombreArchivo == "." || nombreArchivo == ".." || nombreArchivo != filepath.Base(nombreArchivo) {
		return "", fmt.Errorf("%w: nombre de archivo no válido", models.ErrDatosInvalidos)
	}
	return filepath.Join(archivos.directorio, nombreArchivo), nil
}

// Guardar escribe el contenido en un archivo temporal y lo renombra al final,
// de modo que nunca queda un archivo a medio escribir. Devuelve los bytes guardados.
func (archivos *Archivos) Guardar(nombreArchivo string, contenido io.Reader) (int64, error) {
	rutaDestino, err := archivos.rutaSegura(nombreArchivo)
	if err != nil {
		return 0, err
	}
	// Crea un archivo temporal en la misma carpeta (subida-123.tmp).
	archivoTemporal, err := os.CreateTemp(archivos.directorio, "subida-*.tmp")
	if err != nil {
		return 0, fmt.Errorf("crear archivo temporal: %w", err)
	}
	defer os.Remove(archivoTemporal.Name()) // si ya se renombró, falla sin consecuencias

	// Copia el contenido recibido al archivo temporal.
	bytesEscritos, err := io.Copy(archivoTemporal, contenido)
	// Cierra el archivo; si la copia no falló pero el cierre sí, ese es el error.
	if errorAlCerrar := archivoTemporal.Close(); err == nil {
		err = errorAlCerrar
	}
	if err != nil {
		return 0, fmt.Errorf("escribir archivo: %w", err)
	}
	// Rename es atómico: el archivo aparece completo o no aparece.
	if err := os.Rename(archivoTemporal.Name(), rutaDestino); err != nil {
		return 0, fmt.Errorf("guardar archivo: %w", err)
	}
	return bytesEscritos, nil
}

// Abrir abre un archivo para lectura. Quien lo llama debe cerrarlo.
func (archivos *Archivos) Abrir(nombreArchivo string) (*os.File, error) {
	ruta, err := archivos.rutaSegura(nombreArchivo)
	if err != nil {
		return nil, err
	}
	archivoAbierto, err := os.Open(ruta)
	// Si el archivo no existe, se traduce al error de dominio (-> 404).
	if errors.Is(err, os.ErrNotExist) {
		return nil, models.ErrNoEncontrado
	}
	if err != nil {
		return nil, fmt.Errorf("abrir archivo: %w", err)
	}
	return archivoAbierto, nil
}

// Eliminar borra el archivo del disco.
func (archivos *Archivos) Eliminar(nombreArchivo string) error {
	ruta, err := archivos.rutaSegura(nombreArchivo)
	if err != nil {
		return err
	}
	err = os.Remove(ruta)
	if errors.Is(err, os.ErrNotExist) {
		return models.ErrNoEncontrado
	}
	if err != nil {
		return fmt.Errorf("eliminar archivo: %w", err)
	}
	return nil
}
