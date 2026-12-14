package handlers

import (
	// encoding/json: se usa json.NewDecoder para leer el cuerpo JSON de
	// la petición PATCH (actualizar).
	"encoding/json"
	// errors: errors.Is y errors.As para reconocer tipos de error.
	"errors"
	// fmt: fmt.Errorf (con %w) para errores con contexto.
	"fmt"
	// io: io.Reader, io.ReadCloser e io.Copy (copiar el archivo a la respuesta).
	"io"
	// log: anota mensajes en la terminal del servidor.
	"log"
	// mime: arma la cabecera Content-Disposition con el nombre del archivo
	// de forma segura (mime.FormatMediaType).
	"mime"
	// net/http: el servidor web. Se usan http.ServeMux (enrutador),
	// HandleFunc (conectar ruta y función), http.Request, ResponseWriter,
	// MaxBytesReader (limitar el tamaño) y los códigos de estado.
	"net/http"
	// strconv: convierte números a texto (strconv.FormatInt).
	"strconv"
	// strings: funciones de texto (Split, TrimSpace).
	"strings"
	// time: medir cuánto tarda cada operación y leer fechas del filtro.
	"time"

	// auth: paquete propio con la interfaz Autenticador y TokenDeCabecera.
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/auth"
	// models: paquete propio con Usuario, Imagen, Filtro, Evento y errores.
	"github.com/LuisVillarrealp/Proyecto_Integrador-gestion-imagenes/app-go/internal/models"
)

// ServicioImagenes es lo que la capa HTTP necesita de la lógica de negocio.
// Es una interfaz para poder probar los handlers sin disco real: en las
// pruebas se usa un servicio falso que cumple estos mismos métodos.
type ServicioImagenes interface {
	Subir(usuario models.Usuario, meta models.MetaImagen, datosArchivo io.Reader) (models.Imagen, error)
	Listar(usuario models.Usuario, filtro models.Filtro) []models.Imagen
	Descargar(usuario models.Usuario, id string) (models.Imagen, io.ReadCloser, error)
	Miniatura(usuario models.Usuario, id string) (models.Imagen, []byte, error)
	Actualizar(usuario models.Usuario, id string, nuevaMeta models.MetaImagen) (models.Imagen, error)
	Eliminar(usuario models.Usuario, id string) error
}

// Registrador recibe los eventos del registro de actividad.
// Es una interfaz pequeña: así los handlers no dependen del archivo real.
type Registrador interface {
	Registrar(evento models.Evento)
}

// API agrupa las rutas de gestión de imágenes.
// Guarda las tres piezas que necesita: el servicio (qué hacer), el
// autenticador (quién eres) y el registrador (anotar lo ocurrido).
type API struct {
	servicio     ServicioImagenes
	autenticador auth.Autenticador
	actividad    Registrador
	auth         ServicioAuth // opcional: solo con FastAPI real (ver ConAuth)
}

// NuevaAPI crea la capa HTTP. actividad puede ser nil para no registrar.
func NuevaAPI(servicio ServicioImagenes, autenticador auth.Autenticador, actividad Registrador) *API {
	return &API{servicio: servicio, autenticador: autenticador, actividad: actividad}
}

// Rutas registra las rutas de imágenes. Todas exigen "Authorization: Bearer <token>".
//
// HandleFunc(patron, funcion) le dice al enrutador: "cuando llegue una
// petición con este método y esta ruta, ejecuta esta función". {id} es un
// espacio que se llena con el ID real y se lee luego con PathValue("id").
// Cada función pasa por "autenticado", que verifica el token y registra.
func (api *API) Rutas(enrutador *http.ServeMux) {
	enrutador.HandleFunc("POST /imagenes", api.autenticado("subir", api.subir))
	enrutador.HandleFunc("GET /imagenes", api.autenticado("listar", api.listar))
	enrutador.HandleFunc("GET /imagenes/{id}", api.autenticado("descargar", api.descargar))
	enrutador.HandleFunc("GET /imagenes/{id}/miniatura", api.autenticado("miniatura", api.miniatura))
	enrutador.HandleFunc("GET /imagenes/{id}/accesos", api.autenticado("accesos", api.accesos))
	enrutador.HandleFunc("PATCH /imagenes/{id}", api.autenticado("actualizar", api.actualizar))
	enrutador.HandleFunc("DELETE /imagenes/{id}", api.autenticado("eliminar", api.eliminar))
	enrutador.HandleFunc("GET /estadisticas", api.autenticado("estadisticas", api.estadisticas))
	enrutador.HandleFunc("GET /yo", api.autenticado("yo", api.yo))
	api.rutasAuth(enrutador)
}

// resultado es lo que devuelve cada operación para que el envoltorio responda
// los errores y registre la actividad en un solo lugar.
//
// Cada operación devuelve un "resultado" en vez de escribir el error ella
// misma: así el manejo de errores y el registro están en un solo lugar.
type resultado struct {
	recurso string
	campana string // campaña de la imagen (para las estadísticas por campaña)
	tamano  int64
	err     error
	escrito bool // ya se empezó a escribir la respuesta: no escribir otro error
}

// operacion es el tipo de función que atiende cada ruta (subir, listar, ...).
type operacion func(respuesta http.ResponseWriter, peticion *http.Request, usuario models.Usuario) resultado

// autenticado valida el token, ejecuta la operación, responde el error si lo
// hubo y registra el evento con su tiempo de respuesta.
//
// Es un ENVOLTORIO (wrapper): recibe la función real y devuelve otra que hace
// los pasos comunes alrededor. Como TODAS las rutas pasan por aquí, ninguna
// puede olvidarse de verificar el token ni de registrar el evento.
func (api *API) autenticado(nombreOperacion string, ejecutar operacion) http.HandlerFunc {
	return func(respuesta http.ResponseWriter, peticion *http.Request) {
		// 1. Anota la hora de inicio para medir la duración.
		inicio := time.Now()
		var resultadoOperacion resultado
		// 2. ¿Quién eres? Valida el token. Si falla, no se ejecuta la operación.
		usuario, err := api.usuarioDe(peticion)
		if err != nil {
			resultadoOperacion.err = err
		} else {
			// 3. Ejecuta la operación real (subir, listar, ...).
			resultadoOperacion = ejecutar(respuesta, peticion, usuario)
		}
		// 4. Si hubo error y aún no se escribió respuesta, la escribe aquí.
		if resultadoOperacion.err != nil && !resultadoOperacion.escrito {
			EscribirError(respuesta, resultadoOperacion.err)
		}
		// 5. Siempre registra el evento, haya salido bien o mal.
		api.registrar(peticion, usuario, nombreOperacion, resultadoOperacion, inicio)
	}
}

// usuarioDe obtiene el usuario de la petición: extrae el token de la cabecera
// Authorization y le pregunta al autenticador a quién pertenece.
func (api *API) usuarioDe(peticion *http.Request) (models.Usuario, error) {
	token, err := auth.TokenDeCabecera(peticion.Header.Get("Authorization"))
	if err != nil {
		return models.Usuario{}, err
	}
	return api.autenticador.Validar(token)
}

// registrar arma el Evento (quién, qué, desde dónde, resultado, duración) y
// se lo entrega al registro de actividad.
func (api *API) registrar(peticion *http.Request, usuario models.Usuario, nombreOperacion string, resultadoOperacion resultado, inicio time.Time) {
	if api.actividad == nil {
		return
	}
	// Si no hubo autenticación, el usuario queda como "anonimo".
	idUsuario := usuario.ID()
	if idUsuario == "" {
		idUsuario = "anonimo"
	}
	evento := models.Evento{
		Fecha:     inicio.UTC(),
		Usuario:   idUsuario,
		Sede:      sedeDe(peticion),
		Operacion: nombreOperacion,
		Recurso:   resultadoOperacion.recurso,
		Campana:   resultadoOperacion.campana,
		Resultado: resultadoDe(resultadoOperacion.err),
		Tamano:    resultadoOperacion.tamano,
		// Duración en milisegundos (con decimales) desde que empezó la petición.
		DuracionMs: float64(time.Since(inicio).Microseconds()) / 1000,
	}
	if resultadoOperacion.err != nil {
		evento.Detalle = resultadoOperacion.err.Error()
	}
	api.actividad.Registrar(evento)
}

// resultadoDe clasifica el resultado para la bitácora: ok, denegado o error.
func resultadoDe(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, models.ErrNoAutorizado), errors.Is(err, models.ErrNoAutenticado):
		return "denegado"
	default:
		return "error"
	}
}

// sedeDe lee la sede de origen que informa el cliente (cabecera X-Sede).
// Limita su largo a 40 caracteres para que nadie llene la bitácora de basura.
func sedeDe(peticion *http.Request) string {
	const largoMaximo = 40
	sede := []rune(strings.TrimSpace(peticion.Header.Get("X-Sede")))
	if len(sede) == 0 {
		return "no-indicada"
	}
	if len(sede) > largoMaximo {
		sede = sede[:largoMaximo]
	}
	return string(sede)
}

// POST /imagenes — multipart con el archivo en "archivo" y los campos
// nombre, campana, etiquetas (separadas por coma) y confidencialidad.
func (api *API) subir(respuesta http.ResponseWriter, peticion *http.Request, usuario models.Usuario) resultado {
	const margenFormulario = 1 << 20 // 1 MB extra para los campos de texto
	// MaxBytesReader corta la lectura si el cuerpo supera el límite
	// (10 MB + margen), así nadie puede enviar archivos gigantes.
	peticion.Body = http.MaxBytesReader(respuesta, peticion.Body, models.TamanoMaximo+margenFormulario)
	// Lee el formulario multipart (campos de texto + archivo).
	if err := peticion.ParseMultipartForm(margenFormulario); err != nil {
		return resultado{err: errorDeFormulario(err)}
	}
	// Al terminar, borra los archivos temporales que Go haya creado.
	defer peticion.MultipartForm.RemoveAll()

	// Obtiene el archivo subido (campo "archivo").
	archivo, _, err := peticion.FormFile("archivo")
	if err != nil {
		return resultado{err: fmt.Errorf("%w: falta el campo «archivo»", models.ErrDatosInvalidos)}
	}
	defer archivo.Close()

	// Arma los metadatos con los campos de texto del formulario.
	meta := models.MetaImagen{
		Nombre:           peticion.FormValue("nombre"),
		Campana:          peticion.FormValue("campana"),
		Etiquetas:        strings.Split(peticion.FormValue("etiquetas"), ","),
		Confidencialidad: models.Confidencialidad(peticion.FormValue("confidencialidad")),
	}
	// Le pasa todo al servicio, que aplica las reglas y guarda.
	imagen, err := api.servicio.Subir(usuario, meta, archivo)
	if err != nil {
		return resultado{err: err}
	}
	// 201 Created: la imagen se creó. Devuelve sus metadatos (incluido el ID).
	EscribirJSON(respuesta, http.StatusCreated, imagen)
	return resultado{recurso: imagen.ID(), campana: imagen.Campana(), tamano: imagen.Tamano()}
}

// errorDeFormulario traduce un fallo al leer el formulario: si fue por pasar
// el límite de tamaño es ErrTamanoExcedido (413); si no, datos inválidos (400).
func errorDeFormulario(err error) error {
	var limiteSuperado *http.MaxBytesError
	// errors.As busca dentro del error uno de ese tipo concreto.
	if errors.As(err, &limiteSuperado) {
		return models.ErrTamanoExcedido
	}
	return fmt.Errorf("%w: formulario multipart inválido", models.ErrDatosInvalidos)
}

// GET /imagenes?campana=&etiqueta=&confidencialidad=&desde=
func (api *API) listar(respuesta http.ResponseWriter, peticion *http.Request, usuario models.Usuario) resultado {
	// Los filtros vienen en la URL: /imagenes?campana=Redes&etiqueta=...
	parametros := peticion.URL.Query()
	filtro := models.Filtro{Campana: parametros.Get("campana"), Etiqueta: parametros.Get("etiqueta")}
	if nivelTexto := parametros.Get("confidencialidad"); nivelTexto != "" {
		nivel, err := models.ParseConfidencialidad(nivelTexto)
		if err != nil {
			return resultado{err: err}
		}
		filtro.Confidencialidad = nivel
	}
	if fechaTexto := parametros.Get("desde"); fechaTexto != "" {
		fecha, err := parseFecha(fechaTexto)
		if err != nil {
			return resultado{err: err}
		}
		filtro.Desde = fecha
	}
	// Pide al servicio la lista (solo lo que el usuario puede ver) y la responde.
	EscribirJSON(respuesta, http.StatusOK, api.servicio.Listar(usuario, filtro))
	return resultado{}
}

// parseFecha acepta "2026-11-01" o el formato completo RFC 3339.
func parseFecha(fechaTexto string) (time.Time, error) {
	for _, formato := range []string{time.RFC3339, "2006-01-02"} {
		if fecha, err := time.Parse(formato, fechaTexto); err == nil {
			return fecha, nil
		}
	}
	return time.Time{}, fmt.Errorf("%w: fecha %q no válida (use AAAA-MM-DD o RFC 3339)", models.ErrDatosInvalidos, fechaTexto)
}

// GET /imagenes/{id} — entrega el archivo.
func (api *API) descargar(respuesta http.ResponseWriter, peticion *http.Request, usuario models.Usuario) resultado {
	// PathValue lee el {id} de la ruta /imagenes/{id}.
	id := peticion.PathValue("id")
	imagen, contenido, err := api.servicio.Descargar(usuario, id)
	if err != nil {
		return resultado{recurso: id, err: err}
	}
	// Cierra el archivo al terminar.
	defer contenido.Close()

	// Decide el tipo de contenido según el formato validado al subir.
	tipoContenido := "image/png"
	if imagen.Formato() == models.FormatoJPG {
		tipoContenido = "image/jpeg"
	}
	// Nombre con el que el cliente guardará el archivo (Content-Disposition).
	nombreSugerido := imagen.Nombre() + "." + imagen.Formato()
	disposicion := mime.FormatMediaType("attachment", map[string]string{"filename": nombreSugerido})
	if disposicion == "" {
		disposicion = "attachment"
	}
	// Cabeceras de la respuesta: tipo, tamaño y nombre sugerido.
	respuesta.Header().Set("Content-Type", tipoContenido)
	respuesta.Header().Set("Content-Length", strconv.FormatInt(imagen.Tamano(), 10))
	respuesta.Header().Set("Content-Disposition", disposicion)
	respuesta.WriteHeader(http.StatusOK)

	// Copia el archivo del disco directamente a la respuesta, sin cargarlo todo.
	if _, err := io.Copy(respuesta, contenido); err != nil {
		log.Printf("descarga de %s interrumpida: %v", id, err)
		return resultado{recurso: id, tamano: imagen.Tamano(), err: err, escrito: true}
	}
	return resultado{recurso: id, campana: imagen.Campana(), tamano: imagen.Tamano()}
}

// GET /imagenes/{id}/miniatura — versión liviana (JPEG de hasta 480 px) para la
// galería. Tiene las mismas reglas de visibilidad que la descarga, pero se
// registra como "miniatura" y no como "descargar", para que ver la galería no
// infle las estadísticas de descargas.
func (api *API) miniatura(respuesta http.ResponseWriter, peticion *http.Request, usuario models.Usuario) resultado {
	id := peticion.PathValue("id")
	imagen, contenido, err := api.servicio.Miniatura(usuario, id)
	if err != nil {
		return resultado{recurso: id, err: err}
	}
	respuesta.Header().Set("Content-Type", "image/jpeg")
	respuesta.Header().Set("Content-Length", strconv.Itoa(len(contenido)))
	// Sin Content-Disposition: es para mostrarse, no para guardarse.
	respuesta.Header().Set("Cache-Control", "private, no-store")
	respuesta.WriteHeader(http.StatusOK)
	if _, err := respuesta.Write(contenido); err != nil {
		log.Printf("miniatura de %s interrumpida: %v", id, err)
		return resultado{recurso: id, err: err, escrito: true}
	}
	return resultado{recurso: id, campana: imagen.Campana()}
}

// PATCH /imagenes/{id} — cuerpo JSON con nombre, campana, etiquetas y confidencialidad.
func (api *API) actualizar(respuesta http.ResponseWriter, peticion *http.Request, usuario models.Usuario) resultado {
	id := peticion.PathValue("id")
	var nuevaMeta models.MetaImagen
	// Lee el JSON del cuerpo con un límite de 1 MB.
	decodificador := json.NewDecoder(http.MaxBytesReader(respuesta, peticion.Body, 1<<20))
	// Rechaza campos que no existen (evita que se cuelen datos inesperados).
	decodificador.DisallowUnknownFields()
	if err := decodificador.Decode(&nuevaMeta); err != nil {
		return resultado{recurso: id, err: fmt.Errorf("%w: cuerpo JSON inválido", models.ErrDatosInvalidos)}
	}
	// El servicio valida permisos y datos, y guarda el cambio.
	imagen, err := api.servicio.Actualizar(usuario, id, nuevaMeta)
	if err != nil {
		return resultado{recurso: id, err: err}
	}
	EscribirJSON(respuesta, http.StatusOK, imagen)
	return resultado{recurso: id}
}

// DELETE /imagenes/{id}
func (api *API) eliminar(respuesta http.ResponseWriter, peticion *http.Request, usuario models.Usuario) resultado {
	id := peticion.PathValue("id")
	// El servicio valida permisos y borra archivo y metadatos.
	if err := api.servicio.Eliminar(usuario, id); err != nil {
		return resultado{recurso: id, err: err}
	}
	EscribirJSON(respuesta, http.StatusOK, map[string]string{"mensaje": "imagen eliminada", "id": id})
	return resultado{recurso: id}
}
