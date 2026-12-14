package services

import (
	// bytes: trabajar con arreglos de bytes. Se usa bytes.NewReader para
	// tratar el contenido ya leído en memoria como si fuera un archivo.
	"bytes"
	// errors: se usa errors.Is para reconocer un error aunque venga envuelto.
	"errors"
	// fmt: se usa fmt.Errorf (con %w) para errores con contexto.
	"fmt"
	// image: lectura de imágenes. Se usa image.DecodeConfig, que lee SOLO la
	// cabecera (tipo y dimensiones) sin decodificar todos los píxeles.
	"image"
	// image/jpeg e image/png se importan con "_" (import en blanco): no se
	// llama a ninguna de sus funciones, solo sirven para REGISTRAR sus
	// decodificadores en el paquete image. Sin ellos DecodeConfig no sabría
	// leer JPG ni PNG.
	_ "image/jpeg" // registra el decodificador JPEG para image.DecodeConfig
	_ "image/png"  // registra el decodificador PNG para image.DecodeConfig
	// io: interfaces de lectura. Se usa io.Reader, io.ReadCloser,
	// io.ReadAll (leer todo) e io.LimitReader (leer como máximo N bytes).
	"io"
	// net/http: aquí solo se usa http.DetectContentType, que adivina el tipo
	// de un archivo mirando sus primeros bytes (su "firma").
	"net/http"
	// time: se usa time.Time y time.Now para la fecha de subida.
	"time"

	// models: paquete propio con Imagen, Usuario, MetaImagen y los errores.
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
	// storage: paquete propio que guarda archivos y metadatos en disco.
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/storage"
)

// Imagenes implementa las operaciones del sistema sobre las imágenes.
// Por composición usa dos almacenes distintos: uno para los metadatos y otro
// para los archivos (el enunciado pide gestionarlos por separado).
//
// COMPOSICIÓN: en vez de heredar, el servicio "tiene" un Metadatos y un
// Archivos y les delega el trabajo de guardar.
type Imagenes struct {
	metadatos *storage.Metadatos
	archivos  *storage.Archivos
	reloj     func() time.Time // se reemplaza en las pruebas para fijar la hora
	// miniaturas guarda en memoria las miniaturas ya generadas (ver miniatura.go).
	miniaturas almacenMiniaturas
}

// NuevoImagenes crea el servicio con su almacenamiento.
func NuevoImagenes(metadatos *storage.Metadatos, archivos *storage.Archivos) *Imagenes {
	return &Imagenes{metadatos: metadatos, archivos: archivos, reloj: time.Now}
}

// puedeVer aplica RF-SEC-03 de la Fase 2: el Administrador ve todo y un
// Empleado solo ve imágenes de las campañas que tiene asignadas, sea cual sea
// su nivel de confidencialidad. Todo lo demás se niega por defecto.
func puedeVer(usuario models.Usuario, imagen models.Imagen) bool {
	// Administrador: pasa siempre. Empleado: solo si la campaña le fue asignada.
	return usuario.EsAdministrador() || usuario.TieneCampana(imagen.Campana())
}

// puedeModificar: el Administrador, o el autor mientras la campaña siga
// asignada a él.
func puedeModificar(usuario models.Usuario, imagen models.Imagen) bool {
	// Debe ser quien subió la imagen Y la campaña debe seguir asignada.
	esAutor := imagen.Autor() == usuario.ID()
	return usuario.EsAdministrador() || (esAutor && usuario.TieneCampana(imagen.Campana()))
}

// exigirCampana impide que un Empleado suba o mueva imágenes a una campaña
// que no tiene asignada.
func exigirCampana(usuario models.Usuario, campana string) error {
	// nil significa "sin error": puede continuar.
	if usuario.EsAdministrador() || usuario.TieneCampana(campana) {
		return nil
	}
	// Si no, devuelve ErrNoAutorizado, que el handler convierte en 403.
	return fmt.Errorf("%w: no tiene asignada la campaña %q", models.ErrNoAutorizado, campana)
}

// detectarFormato verifica el formato por el CONTENIDO del archivo, no por su
// nombre ni extensión: primero la firma de bytes y luego la cabecera de imagen.
// Devuelve "png" o "jpg".
func detectarFormato(contenido []byte) (string, error) {
	// Paso 1: ver la "firma" del archivo (sus primeros bytes). Un PNG real
	// empieza con bytes distintos a los de un texto renombrado a .png.
	var formatoPorFirma string
	switch http.DetectContentType(contenido) { // mira solo los primeros 512 bytes
	case "image/png":
		formatoPorFirma = models.FormatoPNG
	case "image/jpeg":
		formatoPorFirma = models.FormatoJPG
	default:
		return "", models.ErrFormatoInvalido
	}

	// Paso 2: comprobar que además tenga una cabecera de imagen válida. Solo
	// lee la cabecera, no toda la imagen.
	_, formatoDecodificado, err := image.DecodeConfig(bytes.NewReader(contenido))
	if err != nil {
		return "", fmt.Errorf("%w: el contenido no es una imagen válida", models.ErrFormatoInvalido)
	}
	// El paquete image lo llama "jpeg"; el proyecto usa "jpg".
	if formatoDecodificado == "jpeg" {
		formatoDecodificado = models.FormatoJPG
	}
	// Paso 3: las dos comprobaciones deben coincidir.
	if formatoDecodificado != formatoPorFirma {
		return "", fmt.Errorf("%w: el contenido no coincide con su formato", models.ErrFormatoInvalido)
	}
	return formatoPorFirma, nil
}

// Subir valida y guarda una imagen. Si cualquier validación falla no se
// guarda nada (RF-SW-02). El archivo y sus metadatos se almacenan por separado.
//
// Pasos, en orden (si uno falla, se corta y no se guarda nada):
// 1) validar metadatos, 2) ¿tiene la campaña asignada?, 3) leer con límite de
// 10 MB, 4) rechazar vacío, 5) validar formato por contenido, 6) generar ID,
// 7) guardar el archivo, 8) guardar los metadatos.
func (servicio *Imagenes) Subir(usuario models.Usuario, meta models.MetaImagen, datosArchivo io.Reader) (models.Imagen, error) {
	// 1. Limpia y valida los datos que mandó el cliente.
	metaValidada, err := meta.Normalizar()
	if err != nil {
		return models.Imagen{}, err
	}
	// 2. Un empleado solo sube a campañas que tiene asignadas.
	if err := exigirCampana(usuario, metaValidada.Campana); err != nil {
		return models.Imagen{}, err
	}

	// 3. Se lee un byte de más para distinguir "exactamente 10 MB" de "más de 10 MB".
	contenido, err := io.ReadAll(io.LimitReader(datosArchivo, models.TamanoMaximo+1))
	if err != nil {
		return models.Imagen{}, fmt.Errorf("leer archivo: %w", err)
	}
	tamanoArchivo := int64(len(contenido))
	if tamanoArchivo > models.TamanoMaximo {
		return models.Imagen{}, models.ErrTamanoExcedido
	}
	// 4. Un archivo vacío no sirve.
	if tamanoArchivo == 0 {
		return models.Imagen{}, fmt.Errorf("%w: el archivo está vacío", models.ErrDatosInvalidos)
	}

	// 5. Valida que sea PNG o JPG de verdad (por contenido).
	formato, err := detectarFormato(contenido)
	if err != nil {
		return models.Imagen{}, err
	}
	// 6. Genera el identificador aleatorio.
	idNuevo, err := models.NuevoID()
	if err != nil {
		return models.Imagen{}, fmt.Errorf("generar id: %w", err)
	}
	// Construye la Imagen (el constructor vuelve a validar todo).
	imagen, err := models.NuevaImagen(idNuevo, metaValidada, usuario.ID(), formato, tamanoArchivo, servicio.reloj())
	if err != nil {
		return models.Imagen{}, err
	}

	// 7. Guarda el archivo en disco (data/imagenes/<id>.<ext>).
	if _, err := servicio.archivos.Guardar(imagen.NombreArchivo(), bytes.NewReader(contenido)); err != nil {
		return models.Imagen{}, fmt.Errorf("guardar archivo: %w", err)
	}
	// 8. Guarda los metadatos. Si falla, borra el archivo recién guardado.
	if err := servicio.metadatos.Crear(imagen); err != nil {
		_ = servicio.archivos.Eliminar(imagen.NombreArchivo()) // no dejar un archivo huérfano
		return models.Imagen{}, fmt.Errorf("guardar metadatos: %w", err)
	}
	return imagen, nil
}

// Listar devuelve solo los metadatos de las imágenes que el usuario puede ver.
func (servicio *Imagenes) Listar(usuario models.Usuario, filtro models.Filtro) []models.Imagen {
	// Primero aplica el filtro de búsqueda y luego se queda solo con lo que
	// este usuario tiene permitido ver.
	coincidencias := servicio.metadatos.Listar(filtro)
	imagenesVisibles := make([]models.Imagen, 0, len(coincidencias))
	for _, imagen := range coincidencias {
		if puedeVer(usuario, imagen) {
			imagenesVisibles = append(imagenesVisibles, imagen)
		}
	}
	return imagenesVisibles
}

// Descargar devuelve los metadatos y el contenido de una imagen.
// Quien lo llama debe cerrar el io.ReadCloser.
func (servicio *Imagenes) Descargar(usuario models.Usuario, id string) (models.Imagen, io.ReadCloser, error) {
	// Busca los metadatos (404 si no existe).
	imagen, err := servicio.metadatos.Obtener(id)
	if err != nil {
		return models.Imagen{}, nil, err
	}
	// ¿Le toca? Si no, 403.
	if !puedeVer(usuario, imagen) {
		return models.Imagen{}, nil, models.ErrNoAutorizado
	}
	// Abre el archivo del disco para leerlo.
	archivoAbierto, err := servicio.archivos.Abrir(imagen.NombreArchivo())
	if err != nil {
		return models.Imagen{}, nil, err
	}
	return imagen, archivoAbierto, nil
}

// Actualizar reemplaza los metadatos editables de una imagen (RF-SW-04).
func (servicio *Imagenes) Actualizar(usuario models.Usuario, id string, nuevaMeta models.MetaImagen) (models.Imagen, error) {
	imagen, err := servicio.metadatos.Obtener(id)
	if err != nil {
		return models.Imagen{}, err
	}
	// Solo el administrador o el autor pueden modificar.
	if !puedeModificar(usuario, imagen) {
		return models.Imagen{}, models.ErrNoAutorizado
	}
	// Cambia los metadatos (valida; si son inválidos no cambia nada).
	if err := imagen.CambiarMeta(nuevaMeta); err != nil {
		return models.Imagen{}, err
	}
	// Si cambió de campaña, la nueva también debe estar asignada al usuario.
	if err := exigirCampana(usuario, imagen.Campana()); err != nil {
		return models.Imagen{}, err
	}
	// Guarda los metadatos nuevos.
	if err := servicio.metadatos.Actualizar(imagen); err != nil {
		return models.Imagen{}, err
	}
	return imagen, nil
}

// Eliminar borra el archivo y luego sus metadatos (RF-SW-06). Si el borrado
// del archivo falla no se confirma la eliminación.
func (servicio *Imagenes) Eliminar(usuario models.Usuario, id string) error {
	imagen, err := servicio.metadatos.Obtener(id)
	if err != nil {
		return err
	}
	if !puedeModificar(usuario, imagen) {
		return models.ErrNoAutorizado
	}
	// Primero borra el archivo del disco (si ya no estaba, se ignora ese caso).
	if err := servicio.archivos.Eliminar(imagen.NombreArchivo()); err != nil && !errors.Is(err, models.ErrNoEncontrado) {
		return fmt.Errorf("eliminar archivo: %w", err)
	}
	// La miniatura guardada ya no corresponde a nada.
	servicio.miniaturas.olvidar(id)
	// Luego borra los metadatos.
	return servicio.metadatos.Eliminar(id)
}
